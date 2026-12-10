package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Regras do omnichannel. Leem a amostra de 60 s gravada pelo coletor do modulo
// (obs.system_samples source='omnichannel', formato em observability/SPEC.md). Nenhuma
// consulta extra ao messaging.*: o retrato ja vem pronto na amostra.

// omniSample e uma amostra source='omnichannel' (somente os campos que as regras leem).
type omniSample struct {
	At      time.Time
	Metrics omniSampleMetrics
}

type omniSampleMetrics struct {
	Realtime struct {
		Enabled          bool    `json:"enabled"`
		Connections      int     `json:"connections"`
		QueueDepth       int     `json:"queueDepth"`
		QueueFull        int64   `json:"queueFull"`
		ProjectionErrors int64   `json:"projectionErrors"`
		Dropped          int64   `json:"dropped"`
		AvgLatencyMS     float64 `json:"avgLatencyMs"`
		MaxLatencyMS     int64   `json:"maxLatencyMs"`
	} `json:"realtime"`
	Health *struct {
		AI struct {
			Runs15m         int        `json:"runs15m"`
			RunsOK15m       int        `json:"runsOk15m"`
			RunsError15m    int        `json:"runsError15m"`
			ConsecErrors    int        `json:"consecutiveErrors"`
			LastErrorAt     *time.Time `json:"lastErrorAt"`
			LastOKAt        *time.Time `json:"lastOkAt"`
			DispatchStuck   int        `json:"dispatchStuck"`
			DispatchFailed1 int        `json:"dispatchFailed1h"`
			Unanswered      int        `json:"unanswered"`
		} `json:"ai"`
		WhatsApp struct {
			Disconnected             int `json:"disconnected"`
			UsersOnDisconnected      int `json:"usersOnDisconnected"`
			AccountsWithoutConnected int `json:"accountsWithoutConnected"`
			DisconnectedList         []struct {
				AccountID       string    `json:"accountId"`
				InstanceID      string    `json:"instanceId"`
				Since           time.Time `json:"since"`
				UsersWithAccess int       `json:"usersWithAccess"`
			} `json:"disconnectedList"`
		} `json:"whatsapp"`
		Outbox struct {
			PendingLate int `json:"pendingLate"`
			Dead1h      int `json:"dead1h"`
		} `json:"outbox"`
		Cloud struct {
			Instances          int `json:"instances"`
			SendFailed1h       int `json:"sendFailed1h"`
			AuthErrors1h       int `json:"authErrors1h"`
			NumberRestricted1h int `json:"numberRestricted1h"`
			RateLimited1h      int `json:"rateLimited1h"`
			WindowClosed1h     int `json:"windowClosed1h"`
			TemplatesRejected  int `json:"templatesRejected"`
			NumberIssues       []struct {
				AccountID        string     `json:"accountId"`
				InstanceID       string     `json:"instanceId"`
				Quality          string     `json:"quality"`
				PreviousQuality  string     `json:"previousQuality"`
				NumberStatus     string     `json:"numberStatus"`
				CheckErrorCode   string     `json:"checkErrorCode"`
				QualityChangedAt *time.Time `json:"qualityChangedAt"`
				FailingSince     *time.Time `json:"failingSince"`
			} `json:"numberIssues"`
			WebhookSilent []struct {
				AccountID   string    `json:"accountId"`
				InstanceID  string    `json:"instanceId"`
				Unconfirmed int       `json:"unconfirmed"`
				FirstSentAt time.Time `json:"firstSentAt"`
			} `json:"webhookSilent"`
		} `json:"cloud"`
	} `json:"health"`
	HealthError string `json:"healthError"`
}

// omnichannelSamples devolve as amostras desde `from`, mais recente primeiro.
func (s *Store) omnichannelSamples(ctx context.Context, from time.Time) ([]omniSample, error) {
	rows, err := s.pool.Query(quiet(ctx), `
		select occurred_at, metrics from obs.system_samples
		where source = 'omnichannel' and occurred_at >= $1
		order by occurred_at desc limit 30`, from)
	if err != nil {
		return nil, fmt.Errorf("alert metrics omnichannel samples: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (omniSample, error) {
		var sample omniSample
		var raw []byte
		if err := row.Scan(&sample.At, &raw); err != nil {
			return sample, err
		}
		_ = json.Unmarshal(raw, &sample.Metrics) // JSON inesperado vira zeros
		return sample, nil
	})
}

// lastOmnichannelSample e o horario da ultima amostra (nil = coletor nunca rodou: deploy
// anterior ao coletor, nao alerta).
func (s *Store) lastOmnichannelSample(ctx context.Context) (*time.Time, error) {
	var at *time.Time
	if err := s.pool.QueryRow(quiet(ctx), `
		select max(occurred_at) from obs.system_samples
		where source = 'omnichannel' and occurred_at >= now() - interval '1 day'`).Scan(&at); err != nil {
		return nil, fmt.Errorf("alert metrics omnichannel last: %w", err)
	}
	return at, nil
}

func ruleOmnichannel(m alertMetrics) []condition {
	var out []condition
	if m.LastOmniAt != nil && m.Now.Sub(*m.LastOmniAt) > 5*time.Minute {
		out = append(out, condition{Rule: "omni_collector_silent", Severity: sevHigh, Area: "omnichannel",
			Title:    "Monitor do omnichannel parado",
			Measured: fmt.Sprintf("última amostra há %.0f min", m.Now.Sub(*m.LastOmniAt).Minutes()),
			Detail:   map[string]any{}})
	}
	if len(m.OmniSamples) == 0 || m.Now.Sub(m.OmniSamples[0].At) > 5*time.Minute {
		return out
	}
	latest := m.OmniSamples[0].Metrics
	out = append(out, omniHealthErrors(m)...)
	if latest.Health != nil {
		out = append(out, omniAIRules(m, latest)...)
		out = append(out, omniWhatsAppRules(m, latest)...)
		out = append(out, omniCloudRules(m, latest)...)
	}
	out = append(out, omniRealtimeRules(m)...)
	return out
}

// omniHealthErrors: o retrato do banco falhou nas 3 ultimas amostras (consulta quebrada ou
// banco lento): as demais regras do modulo ficam cegas.
func omniHealthErrors(m alertMetrics) []condition {
	recent := firstNOmni(m.OmniSamples, 3)
	if recent == nil {
		return nil
	}
	for _, sample := range recent {
		if sample.Metrics.HealthError == "" {
			return nil
		}
	}
	return []condition{{Rule: "omni_health_error", Severity: sevMedium, Area: "omnichannel",
		Title:    "Monitor do omnichannel sem dados do banco",
		Measured: "3 amostras seguidas com erro: " + recent[0].Metrics.HealthError,
		Detail:   map[string]any{"error": recent[0].Metrics.HealthError}}}
}

func omniAIRules(m alertMetrics, latest omniSampleMetrics) []condition {
	var out []condition
	ai := latest.Health.AI
	// Falhas seguidas desde o ultimo ok (ultima hora): dispara na 2a falha, sem esperar janela.
	// Resolve sozinho na primeira resposta ok.
	if ai.ConsecErrors >= int(m.threshold("omni_ai_down")) {
		lastOK := "nenhuma resposta ok nos últimos 7 dias"
		if ai.LastOKAt != nil {
			lastOK = fmt.Sprintf("última resposta ok há %.0f min", m.Now.Sub(*ai.LastOKAt).Minutes())
		}
		out = append(out, condition{Rule: "omni_ai_down", Severity: sevCritical, Area: "omnichannel",
			Title:    "IA do atendimento fora do ar",
			Measured: fmt.Sprintf("%d falhas seguidas de provider/modelo sem nenhuma resposta ok (%s)", ai.ConsecErrors, lastOK),
			Detail:   map[string]any{"consecutiveErrors": ai.ConsecErrors, "lastErrorAt": ai.LastErrorAt, "lastOkAt": ai.LastOKAt}})
	}
	// Cliente esperando a IA: exige 2 amostras seguidas para nao disparar no meio de um
	// processamento normal (o retrato ja ignora os ultimos 5 min).
	if recent := firstNOmni(m.OmniSamples, 2); recent != nil {
		limit := int(m.threshold("omni_ai_unanswered"))
		waiting := true
		for _, sample := range recent {
			if sample.Metrics.Health == nil || sample.Metrics.Health.AI.Unanswered < limit {
				waiting = false
			}
		}
		if waiting {
			out = append(out, condition{Rule: "omni_ai_unanswered", Severity: sevHigh, Area: "omnichannel",
				Title:    "Clientes sem resposta com a IA ligada",
				Measured: fmt.Sprintf("%d conversas em atendimento por IA com a última mensagem do cliente há mais de 5 min", ai.Unanswered),
				Detail:   map[string]any{"unanswered": ai.Unanswered}})
		}
	}
	stuck := ai.DispatchStuck + latest.Health.Outbox.PendingLate
	if stuck > 0 || ai.DispatchFailed1 > 0 || latest.Health.Outbox.Dead1h > 0 {
		out = append(out, condition{Rule: "omni_ai_queue", Severity: sevHigh, Area: "omnichannel",
			Title: "Fila de respostas da IA travada",
			Measured: fmt.Sprintf("%d despachos parados, %d jobs atrasados, %d despachos falhos e %d jobs mortos na última hora",
				ai.DispatchStuck, latest.Health.Outbox.PendingLate, ai.DispatchFailed1, latest.Health.Outbox.Dead1h),
			Detail: map[string]any{"dispatchStuck": ai.DispatchStuck, "outboxLate": latest.Health.Outbox.PendingLate,
				"dispatchFailed1h": ai.DispatchFailed1, "outboxDead1h": latest.Health.Outbox.Dead1h}})
	}
	return out
}

// omniWhatsAppRules: um alerta por instancia desconectada que tem usuario com acesso,
// depois de N minutos (queda curta de reconexao nao alerta).
func omniWhatsAppRules(m alertMetrics, latest omniSampleMetrics) []condition {
	var out []condition
	minutes := m.threshold("omni_whatsapp_disconnected")
	// Numero da API oficial fora do ar ja gera omni_cloud_number_offline com o motivo da Meta:
	// nao repete o mesmo numero aqui.
	cloudOffline := map[string]bool{}
	for _, issue := range latest.Health.Cloud.NumberIssues {
		if cloudIssueOffline(issue.NumberStatus, issue.CheckErrorCode) {
			cloudOffline[issue.InstanceID] = true
		}
	}
	for _, item := range latest.Health.WhatsApp.DisconnectedList {
		down := m.Now.Sub(item.Since)
		if item.UsersWithAccess == 0 || down.Minutes() < minutes || cloudOffline[item.InstanceID] {
			continue
		}
		severity := sevMedium
		if down > 2*time.Hour {
			severity = sevHigh
		}
		out = append(out, condition{Rule: "omni_whatsapp_disconnected", Target: item.InstanceID, Severity: severity, Area: "omnichannel",
			Title:    "WhatsApp desconectado com usuários com acesso",
			Measured: fmt.Sprintf("desconectado há %.0f min; %d usuários com acesso a este número", down.Minutes(), item.UsersWithAccess),
			Detail: map[string]any{"accountId": item.AccountID, "instanceId": item.InstanceID,
				"since": item.Since, "usersWithAccess": item.UsersWithAccess}})
	}
	return out
}

// omniCloudRules: API oficial (Meta Cloud). Token invalido para TODOS os envios; bloqueio ou
// spam pede parar e revisar antes que a Meta derrube o numero. Contagens da ultima hora.
func omniCloudRules(m alertMetrics, latest omniSampleMetrics) []condition {
	cloud := latest.Health.Cloud
	if cloud.Instances == 0 {
		return nil
	}
	var out []condition
	if cloud.AuthErrors1h > 0 {
		out = append(out, condition{Rule: "omni_cloud_token_invalid", Severity: sevCritical, Area: "omnichannel",
			Title:    "API oficial do WhatsApp com token inválido",
			Measured: fmt.Sprintf("%d envios recusados por token na última hora (código 190)", cloud.AuthErrors1h),
			Detail:   map[string]any{"authErrors1h": cloud.AuthErrors1h}})
	}
	if cloud.NumberRestricted1h > 0 {
		out = append(out, condition{Rule: "omni_cloud_number_restricted", Severity: sevCritical, Area: "omnichannel",
			Title:    "Número da API oficial bloqueado ou limitado pela Meta",
			Measured: fmt.Sprintf("%d envios recusados por bloqueio/spam na última hora", cloud.NumberRestricted1h),
			Detail:   map[string]any{"numberRestricted1h": cloud.NumberRestricted1h}})
	}
	if limit := int(m.threshold("omni_cloud_send_failures")); limit > 0 && cloud.SendFailed1h >= limit {
		out = append(out, condition{Rule: "omni_cloud_send_failures", Severity: sevHigh, Area: "omnichannel",
			Title: "Envios falhando na API oficial do WhatsApp",
			Measured: fmt.Sprintf("%d envios com falha na última hora (%d por limite de envio, %d fora da janela de 24 h)",
				cloud.SendFailed1h, cloud.RateLimited1h, cloud.WindowClosed1h),
			Detail: map[string]any{"sendFailed1h": cloud.SendFailed1h, "rateLimited1h": cloud.RateLimited1h,
				"windowClosed1h": cloud.WindowClosed1h}})
	}
	out = append(out, omniCloudNumberRules(m, latest)...)
	if cloud.TemplatesRejected > 0 {
		out = append(out, condition{Rule: "omni_cloud_templates_rejected", Severity: sevLow, Area: "omnichannel",
			Title:    "Modelos do WhatsApp recusados ou pausados",
			Measured: fmt.Sprintf("%d modelos recusados, pausados ou desativados pela Meta", cloud.TemplatesRejected),
			Detail:   map[string]any{"templatesRejected": cloud.TemplatesRejected}})
	}
	return out
}

// cloudIssueOffline: o numero nao envia (status diferente de CONNECTED ou verificacao falhando).
func cloudIssueOffline(numberStatus, checkErrorCode string) bool {
	return checkErrorCode != "" || (numberStatus != "" && numberStatus != "CONNECTED")
}

// cloudOfflineHint traduz o motivo para quem recebe o alerta.
func cloudOfflineHint(numberStatus, checkErrorCode string) string {
	switch {
	case checkErrorCode == "meta_190":
		return "token da Meta inválido ou expirado: gere outro e salve em Configurar > Números"
	case checkErrorCode != "":
		return "a Meta não respondeu à verificação (" + checkErrorCode + ")"
	case numberStatus == "FLAGGED" || numberStatus == "RESTRICTED" || numberStatus == "BANNED":
		return "a Meta marcou o número (" + numberStatus + "): revise o Gerenciador do WhatsApp"
	default:
		return "status do número na Meta: " + numberStatus
	}
}

// omniCloudNumberRules: um alerta por numero (Target = instancia). Qualidade amarela pede
// atencao (proximo passo da Meta e limitar envios); vermelha e fora do ar sao urgentes.
// Webhook silencioso: envios aceitos sem nenhum retorno, a inbox para de receber.
func omniCloudNumberRules(m alertMetrics, latest omniSampleMetrics) []condition {
	var out []condition
	cloud := latest.Health.Cloud
	for _, issue := range cloud.NumberIssues {
		detail := map[string]any{"accountId": issue.AccountID, "instanceId": issue.InstanceID,
			"quality": issue.Quality, "previousQuality": issue.PreviousQuality,
			"numberStatus": issue.NumberStatus, "checkErrorCode": issue.CheckErrorCode}
		if cloudIssueOffline(issue.NumberStatus, issue.CheckErrorCode) {
			out = append(out, condition{Rule: "omni_cloud_number_offline", Target: issue.InstanceID,
				Severity: sevHigh, Area: "omnichannel",
				Title:    "Número da API oficial fora do ar na Meta",
				Measured: cloudOfflineHint(issue.NumberStatus, issue.CheckErrorCode),
				Detail:   detail})
		}
		if issue.Quality == "YELLOW" || issue.Quality == "RED" {
			severity, label := sevMedium, "amarela"
			if issue.Quality == "RED" {
				severity, label = sevHigh, "vermelha"
			}
			measured := "qualidade " + label + " na Meta: reduza envios e revise as mensagens antes que a Meta limite o número"
			if issue.PreviousQuality != "" && issue.PreviousQuality != issue.Quality {
				measured = fmt.Sprintf("qualidade caiu de %s para %s: reduza envios e revise as mensagens",
					strings.ToLower(issue.PreviousQuality), label)
			}
			out = append(out, condition{Rule: "omni_cloud_quality_low", Target: issue.InstanceID,
				Severity: severity, Area: "omnichannel",
				Title:    "Qualidade do número da API oficial caiu",
				Measured: measured, Detail: detail})
		}
	}
	for _, item := range cloud.WebhookSilent {
		out = append(out, condition{Rule: "omni_cloud_webhook_silent", Target: item.InstanceID,
			Severity: sevHigh, Area: "omnichannel",
			Title: "Webhook da API oficial parou de chegar",
			Measured: fmt.Sprintf("%d envios aceitos pela Meta sem nenhum retorno do webhook há %.0f min; confira o webhook em Configurar > Números",
				item.Unconfirmed, m.Now.Sub(item.FirstSentAt).Minutes()),
			Detail: map[string]any{"accountId": item.AccountID, "instanceId": item.InstanceID,
				"unconfirmed": item.Unconfirmed, "firstSentAt": item.FirstSentAt}})
	}
	return out
}

// omniRealtimeRules: realtime descartando ou lento nos ultimos 5 min. Descarte nao perde
// dado (o cliente faz refresh suave), mas indica cliente lento, fila cheia ou projecao falhando.
func omniRealtimeRules(m alertMetrics) []condition {
	var dropped, queueFull, projectionErrors, maxLatency int64
	for _, sample := range m.OmniSamples {
		if m.Now.Sub(sample.At) > 5*time.Minute {
			break
		}
		rt := sample.Metrics.Realtime
		dropped += rt.Dropped
		queueFull += rt.QueueFull
		projectionErrors += rt.ProjectionErrors
		if rt.MaxLatencyMS > maxLatency {
			maxLatency = rt.MaxLatencyMS
		}
	}
	problems := dropped + queueFull + projectionErrors
	if problems < int64(m.threshold("omni_realtime_degraded")) && maxLatency < 5000 {
		return nil
	}
	return []condition{{Rule: "omni_realtime_degraded", Severity: sevMedium, Area: "omnichannel",
		Title: "Tempo real do inbox degradado",
		Measured: fmt.Sprintf("em 5 min: %d frames descartados, %d mudanças com fila cheia, %d falhas de projeção, latência máx. %d ms",
			dropped, queueFull, projectionErrors, maxLatency),
		Detail: map[string]any{"dropped": dropped, "queueFull": queueFull, "projectionErrors": projectionErrors, "maxLatencyMs": maxLatency}}}
}

func firstNOmni(samples []omniSample, n int) []omniSample {
	if len(samples) < n {
		return nil
	}
	return samples[:n]
}
