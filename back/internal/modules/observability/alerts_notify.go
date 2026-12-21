package observability

import (
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/emailview"
)

const (
	reasonOpened    = "opened"
	reasonEscalated = "escalated"
	reasonRenotify  = "renotify"
	reasonResolved  = "resolved"

	// retryAfterFailure evita reenviar a cada rodada quando o SMTP falhou.
	retryAfterFailure = 5 * time.Minute
)

// notifyState é o estado de notificação guardado em detail._notify.
type notifyState struct {
	Severity  string     `json:"severity,omitempty"`
	AttemptAt *time.Time `json:"attemptAt,omitempty"`
}

func notifyStateFrom(detail map[string]any) notifyState {
	var state notifyState
	raw, ok := detail["_notify"].(map[string]any)
	if !ok {
		return state
	}
	state.Severity, _ = raw["severity"].(string)
	if text, ok := raw["attemptAt"].(string); ok {
		if parsed, err := time.Parse(time.RFC3339Nano, text); err == nil {
			state.AttemptAt = &parsed
		}
	}
	return state
}

// silencedAt: o alerta está silenciado em `now` (nenhum e-mail até silenced_until).
func silencedAt(row alertRow, now time.Time) bool {
	return row.SilencedUntil != nil && row.SilencedUntil.After(now)
}

// notifyReason decide se um alerta aberto deve ser notificado agora (anti-spam):
// ao abrir, ao subir de severidade e, no máximo, a cada `renotify` enquanto aberto.
// `row` é o estado anterior; `severity` é a severidade atual da condição.
// Silenciado: nada até silenced_until. Reconhecido: não reavisa nem avisa a abertura
// pendente, mas uma subida de severidade ainda avisa.
func notifyReason(row alertRow, severity string, now time.Time, renotify time.Duration) string {
	if silencedAt(row, now) {
		return ""
	}
	state := notifyStateFrom(row.Detail)
	if row.NotifiedAt == nil {
		if row.AcknowledgedAt != nil {
			return ""
		}
		if state.AttemptAt != nil && now.Sub(*state.AttemptAt) < retryAfterFailure {
			return ""
		}
		return reasonOpened
	}
	notified := state.Severity
	if notified == "" {
		notified = row.Severity
	}
	if severityRank(severity) > severityRank(notified) {
		return reasonEscalated
	}
	if row.AcknowledgedAt != nil {
		return ""
	}
	if now.Sub(*row.NotifiedAt) >= renotify {
		return reasonRenotify
	}
	return ""
}

// notifyResolved: avisa a resolução só se o alerta chegou a ser notificado e não está
// silenciado. Reconhecer não suprime a resolução.
func notifyResolved(row alertRow, now time.Time) bool {
	return row.NotifiedAt != nil && !silencedAt(row, now)
}

type notifyItem struct {
	Alert  alertRow
	Reason string
}

var brt = time.FixedZone("BRT", -3*60*60)

func severityLabel(severity string) string {
	switch severity {
	case sevCritical:
		return "CRITICO"
	case sevHigh:
		return "ALTO"
	case sevMedium:
		return "MEDIO"
	}
	return "BAIXO"
}

func filterReason(items []notifyItem, reason string) []notifyItem {
	var out []notifyItem
	for _, item := range items {
		if item.Reason == reason {
			out = append(out, item)
		}
	}
	return out
}

// testEmail é o e-mail de teste (POST /alerts/test), no mesmo layout dos avisos.
func testEmail(prefix, link string, now time.Time) outgoingEmail {
	m := emailview.Message{
		Preheader: "Se chegou, o canal de e-mail está funcionando.",
		Tone:      emailview.ToneOK,
		Badge:     "Teste",
		Title:     "Os avisos do Omni estão chegando",
		Intro:     "Este é um e-mail de teste, enviado em " + now.In(brt).Format("02/01/2006 às 15:04") + ". Se você o recebeu, o canal de e-mail está funcionando.",
		Blocks: []emailview.Block{{Heading: "O que você vai receber", Steps: []string{
			"Na hora: só problemas urgentes, que afetam clientes agora.",
			"Quando um problema se repete: um aviso por semana, no máximo.",
			"Toda semana: um resumo com tudo o que aconteceu.",
		}}},
		Footer: "Monitoramento do Omni.",
	}
	if link != "" {
		m.Primary = &emailview.Link{Label: "Abrir no painel", URL: link}
	}
	return renderEmail(prefix, composedEmail{Subject: "Teste de avisos", Message: m})
}
