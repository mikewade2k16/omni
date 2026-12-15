package observability

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Infra fora do omnichannel: imagem defasada (agente de host) e WhatsApp do robô da
// Automação (sessão da WAHA, coletor da API). Caso real de 2026-12-12: a WAHA ficou na
// imagem de julho, a WhatsApp recusou o cliente e o robô parou sem nenhum alerta.

const (
	infraSampleMaxAge   = 5 * time.Minute
	infraMaxItemsKept   = 50
	automationWorking   = "WORKING"
	automationFailed    = "FAILED"
	automationNoSession = "unreachable"
)

type infraMetrics struct {
	ImageDrift []imageDriftMetric // última amostra do agente (nil = sem divergência ou sem dado)
	Automation []automationSessionMetric
}

type imageDriftMetric struct {
	Container string
	Service   string
	Running   string
	Expected  string
	Since     time.Time
}

type automationSessionMetric struct {
	Session         string
	RobotOn         bool
	Status          string
	CheckError      string
	NotWorkingSince *time.Time
}

// parseImageDrift lê metrics.imageDrift de forma tolerante (formato inesperado = nada).
func parseImageDrift(raw []byte) []imageDriftMetric {
	var items []struct {
		Container, Service, Running, Expected string
		Since                                 time.Time
	}
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	out := []imageDriftMetric{}
	for _, item := range items {
		if strings.TrimSpace(item.Container) == "" || item.Expected == "" || item.Since.IsZero() {
			continue
		}
		out = append(out, imageDriftMetric(item))
		if len(out) == infraMaxItemsKept {
			break
		}
	}
	return out
}

// parseAutomationSessions lê metrics.sessions da amostra source='automation'.
func parseAutomationSessions(raw []byte) []automationSessionMetric {
	var items []struct {
		Session         string     `json:"session"`
		RobotOn         bool       `json:"robotOn"`
		Status          string     `json:"status"`
		CheckError      string     `json:"checkError"`
		NotWorkingSince *time.Time `json:"notWorkingSince"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	out := []automationSessionMetric{}
	for _, item := range items {
		if strings.TrimSpace(item.Session) == "" {
			continue
		}
		out = append(out, automationSessionMetric(item))
		if len(out) == infraMaxItemsKept {
			break
		}
	}
	return out
}

func ruleInfra(m alertMetrics) []condition {
	return append(ruleImageDrift(m), ruleAutomationWhatsApp(m)...)
}

// ruleImageDrift: container rodando imagem diferente da do compose há >= limite (padrão
// 15 min, para não acusar o intervalo normal de um deploy).
func ruleImageDrift(m alertMetrics) []condition {
	minutes := m.threshold("image_drift")
	var out []condition
	for _, item := range m.Infra.ImageDrift {
		age := m.Now.Sub(item.Since)
		if age.Minutes() < minutes {
			continue
		}
		out = append(out, condition{Rule: "image_drift", Target: item.Container, Severity: sevMedium, Area: "containers",
			Title:    "Container com imagem defasada: " + item.Container,
			Measured: fmt.Sprintf("roda %s; o compose pede %s (há %.0f min)", item.Running, item.Expected, age.Minutes()),
			Detail: map[string]any{"container": item.Container, "service": item.Service, "running": item.Running,
				"expected": item.Expected, "hint": "Recriar o serviço: docker compose pull " + item.Service +
					" && docker compose up -d --no-deps " + item.Service}})
	}
	return out
}

// ruleAutomationWhatsApp: sessão da WAHA fora de WORKING há >= limite (padrão 5 min).
// Robô ligado = high (ninguém é atendido). Robô desligado só alerta quando a sessão
// quebrou (FAILED ou WAHA inacessível); parada ou esperando QR com o robô desligado é
// escolha do usuário.
func ruleAutomationWhatsApp(m alertMetrics) []condition {
	minutes := m.threshold("automation_whatsapp_down")
	var out []condition
	for _, item := range m.Infra.Automation {
		if item.Status == automationWorking || item.NotWorkingSince == nil {
			continue
		}
		age := m.Now.Sub(*item.NotWorkingSince)
		broken := item.Status == automationFailed || item.CheckError != ""
		if age.Minutes() < minutes || (!item.RobotOn && !broken) {
			continue
		}
		severity := sevMedium
		if item.RobotOn {
			severity = sevHigh
		}
		status := item.Status
		if item.CheckError != "" {
			status = automationNoSession
		}
		out = append(out, condition{Rule: "automation_whatsapp_down", Target: item.Session, Severity: severity, Area: "automation",
			Title:    "WhatsApp do robô da Automação fora do ar",
			Measured: fmt.Sprintf("sessão %s em %s há %.0f min", item.Session, status, age.Minutes()),
			Detail: map[string]any{"session": item.Session, "status": status, "robotOn": item.RobotOn,
				"hint": automationHint(status)}})
	}
	return out
}

func automationHint(status string) string {
	switch status {
	case automationFailed:
		return "Ver os logs da WAHA. \"Client outdated\" = atualizar a imagem da WAHA; QR expirado = clicar em Conectar e ler o QR."
	case automationNoSession:
		return "A API não alcança a WAHA: conferir o container waha."
	case "SCAN_QR_CODE":
		return "O número saiu: clicar em Conectar na Automação e ler o QR."
	}
	return "Conectar de novo na tela da Automação."
}
