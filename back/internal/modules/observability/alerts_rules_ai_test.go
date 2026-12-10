package observability

import (
	"testing"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/aihealth"
)

func aiSource(source string, errors int, lastErrorAgo time.Duration) aihealth.Status {
	status := aihealth.Status{Source: source, Origin: aihealth.OriginMemory, ConsecutiveErrors: errors}
	if errors > 0 {
		status.LastErrorAt = ptr(t0.Add(-lastErrorAgo))
	}
	return status
}

func TestAIDownConsecutiveFailures(t *testing.T) {
	m := baseMetrics()
	// 1 falha isolada nao alerta (soluco do provider).
	m.AISources = []aihealth.Status{aiSource(aihealth.SourceCalendarChat, 1, time.Minute)}
	if findRule(evaluateRules(m), "ai_down", aihealth.SourceCalendarChat) != nil {
		t.Fatal("uma falha so nao e IA fora do ar")
	}
	// 2 falhas seguidas sem ok: alerta critico, com alvo = fonte.
	m.AISources = []aihealth.Status{aiSource(aihealth.SourceCalendarChat, 2, time.Minute)}
	c := findRule(evaluateRules(m), "ai_down", aihealth.SourceCalendarChat)
	if c == nil || c.Severity != sevCritical {
		t.Fatalf("2 falhas seguidas nao alertaram: %+v", c)
	}
	if c.Title != "IA fora do ar: "+aihealth.Label(aihealth.SourceCalendarChat) {
		t.Fatalf("titulo inesperado: %q", c.Title)
	}
	// Resposta ok zera a sequencia (a fonte devolve 0) e o alerta resolve.
	ok := aiSource(aihealth.SourceCalendarChat, 0, 0)
	ok.LastOKAt = ptr(t0)
	m.AISources = []aihealth.Status{ok}
	if findRule(evaluateRules(m), "ai_down", aihealth.SourceCalendarChat) != nil {
		t.Fatal("depois de um ok nao e IA fora do ar")
	}
}

func TestAIDownOneAlertPerSource(t *testing.T) {
	m := baseMetrics()
	m.AISources = []aihealth.Status{
		aiSource(aihealth.SourceFinancePlus, 3, time.Minute),
		aiSource(aihealth.SourceQueueTranscription, 1, time.Minute),
		aiSource(aihealth.SourceIntelligenceRuntime, 5, 2*time.Minute),
	}
	conds := evaluateRules(m)
	if findRule(conds, "ai_down", aihealth.SourceFinancePlus) == nil || findRule(conds, "ai_down", aihealth.SourceIntelligenceRuntime) == nil {
		t.Fatal("fontes com falhas seguidas nao alertaram")
	}
	if findRule(conds, "ai_down", aihealth.SourceQueueTranscription) != nil {
		t.Fatal("fonte com 1 falha nao deveria alertar")
	}
}

func TestAIDownIgnoresStaleData(t *testing.T) {
	m := baseMetrics()
	// Ultima falha ha mais de 1 h: dado velho nao alimenta o alerta.
	m.AISources = []aihealth.Status{aiSource(aihealth.SourceAutomationOmniChat, 9, 61*time.Minute)}
	if findRule(evaluateRules(m), "ai_down", aihealth.SourceAutomationOmniChat) != nil {
		t.Fatal("falha com mais de 1 h nao pode alertar")
	}
	m.AISources = []aihealth.Status{{Source: aihealth.SourceAutomationOmniChat, ConsecutiveErrors: 9}}
	if findRule(evaluateRules(m), "ai_down", aihealth.SourceAutomationOmniChat) != nil {
		t.Fatal("sem horario da ultima falha nao alerta")
	}
}

func TestAIDownThresholdFromPanel(t *testing.T) {
	m := baseMetrics()
	m.AISources = []aihealth.Status{aiSource(aihealth.SourceQueueAnalysis, 3, time.Minute)}
	conds := evaluateRulesWith(m, map[string]RuleSetting{"ai_down": {Threshold: ptr(4.0)}})
	if findRule(conds, "ai_down", aihealth.SourceQueueAnalysis) != nil {
		t.Fatal("limite 4 do painel nao respeitado")
	}
	conds = evaluateRulesWith(m, map[string]RuleSetting{"ai_down": {Threshold: ptr(3.0)}})
	if findRule(conds, "ai_down", aihealth.SourceQueueAnalysis) == nil {
		t.Fatal("limite 3 do painel deveria alertar com 3 falhas")
	}
}
