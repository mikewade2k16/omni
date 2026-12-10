package observability

import (
	"fmt"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/aihealth"
)

// ruleAIDown: IA fora do ar em qualquer uso fora do omnichannel (que tem omni_ai_down).
// Um alerta por fonte (fingerprint ai_down:<fonte>). Sinal = falhas seguidas desde a ultima
// resposta ok, so na ultima hora (decisao de 2026-12-09 em observability/AGENT.md): uma
// falha isolada nao alerta e a primeira resposta ok resolve.
func ruleAIDown(m alertMetrics) []condition {
	limit := int(m.threshold("ai_down"))
	if limit < 1 {
		limit = 1
	}
	var out []condition
	for _, source := range m.AISources {
		// Dado velho nao alimenta: a ultima falha tem de estar dentro da janela.
		if source.LastErrorAt == nil || m.Now.Sub(*source.LastErrorAt) > aihealth.Window {
			continue
		}
		if source.ConsecutiveErrors < limit {
			continue
		}
		lastOK := "nenhuma resposta ok registrada"
		if source.LastOKAt != nil {
			lastOK = fmt.Sprintf("última resposta ok há %.0f min", m.Now.Sub(*source.LastOKAt).Minutes())
		}
		label := aihealth.Label(source.Source)
		out = append(out, condition{Rule: "ai_down", Target: source.Source, Severity: sevCritical, Area: "api",
			Title:    "IA fora do ar: " + label,
			Measured: fmt.Sprintf("%d falhas seguidas sem nenhuma resposta ok (%s)", source.ConsecutiveErrors, lastOK),
			Detail: map[string]any{"source": source.Source, "label": label, "origin": source.Origin,
				"consecutiveErrors": source.ConsecutiveErrors, "lastErrorAt": source.LastErrorAt, "lastOkAt": source.LastOKAt}})
	}
	return out
}
