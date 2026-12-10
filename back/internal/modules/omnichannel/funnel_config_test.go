package omnichannel

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func testFunnelConfigJSON() string {
	return `{"enabled":true,"inactivityHours":24,"inactivityStageKey":"sem_resposta",
	"stages":[
	 {"key":"novo","name":"Novo","kind":"open","color":"sky","goal":"Entender o que o lead procura",
	  "extract":[{"key":"interesse","label":"Interesse","description":"produto desejado","required":true}]},
	 {"key":"qualificado","name":"Qualificado","kind":"open","goal":"Confirmar orcamento",
	  "advanceWhen":"interesse e orcamento conhecidos",
	  "extract":[{"key":"orcamento","label":"Orcamento","required":true},{"key":"prazo","label":"Prazo"}]},
	 {"key":"ganho","name":"Venda","kind":"won","goal":"Cliente fechou"},
	 {"key":"sem_perfil","name":"Sem perfil","kind":"lost","goal":"Fora do publico"},
	 {"key":"sem_resposta","name":"Sem resposta","kind":"lost"}],
	"objections":[{"objection":"esta caro","response":"parcelamos em 10x"}]}`
}

func mustFunnel(t *testing.T) FunnelConfig {
	t.Helper()
	raw, err := normalizeFunnelConfig(json.RawMessage(testFunnelConfigJSON()))
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return parseFunnelConfig(raw)
}

func TestNormalizeFunnelConfig_ValidAndEmpty(t *testing.T) {
	cfg := mustFunnel(t)
	if !cfg.active() || len(cfg.Stages) != 5 || cfg.firstStage().Key != "novo" {
		t.Fatalf("cfg = %+v", cfg)
	}
	for _, raw := range []string{"", "null", "{}"} {
		out, err := normalizeFunnelConfig(json.RawMessage(raw))
		if err != nil || string(out) != "{}" {
			t.Fatalf("vazio %q => %s %v", raw, out, err)
		}
	}
}

func TestNormalizeFunnelConfig_RejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"etapa repetida":      `{"enabled":true,"stages":[{"key":"a","name":"A","kind":"open"},{"key":"a","name":"B","kind":"open"}]}`,
		"chave invalida":      `{"enabled":true,"stages":[{"key":"A B","name":"A","kind":"open"}]}`,
		"primeira terminal":   `{"enabled":true,"stages":[{"key":"a","name":"A","kind":"won"}]}`,
		"tipo desconhecido":   `{"enabled":true,"stages":[{"key":"a","name":"A","kind":"talvez"}]}`,
		"campo repetido":      `{"enabled":true,"stages":[{"key":"a","name":"A","kind":"open","extract":[{"key":"x","label":"X"}]},{"key":"b","name":"B","kind":"open","extract":[{"key":"x","label":"X"}]}]}`,
		"inatividade aberta":  `{"enabled":true,"inactivityHours":5,"inactivityStageKey":"a","stages":[{"key":"a","name":"A","kind":"open"}]}`,
		"campo desconhecido":  `{"enabled":true,"script":"x","stages":[{"key":"a","name":"A","kind":"open"}]}`,
		"ligado sem etapas":   `{"enabled":true,"stages":[]}`,
		"objecao sem reposta": `{"enabled":true,"stages":[{"key":"a","name":"A","kind":"open"}],"objections":[{"objection":"x","response":""}]}`,
		"cor fora da paleta":  `{"enabled":true,"stages":[{"key":"a","name":"A","kind":"open","color":"#ff0000"}]}`,
	}
	for name, raw := range cases {
		if _, err := normalizeFunnelConfig(json.RawMessage(raw)); !errors.Is(err, ErrValidation) {
			t.Errorf("%s: err = %v, queria ErrValidation", name, err)
		}
	}
}

func TestAppendFunnelInstructions_DescribesStagesStateAndObjections(t *testing.T) {
	cfg := mustFunnel(t)
	prompt := appendFunnelInstructions("BASE", cfg, &FunnelPromptState{
		StageKey: "qualificado", Status: "open",
		Fields: map[string]FunnelFieldValue{"interesse": {Value: "anel de noivado", Source: "ai"}},
	})
	for _, want := range []string{"BASE", "etapa `qualificado` (Qualificado)", "anel de noivado",
		"Extrair `orcamento`", "encerra como GANHO", "esta caro", "parcelamos em 10x", "nunca um questionario"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt sem %q", want)
		}
	}
	closed := appendFunnelInstructions("BASE", cfg, &FunnelPromptState{StageKey: "ganho", Status: "won"})
	if !strings.Contains(closed, "ENCERRADO") {
		t.Error("card encerrado deve ser informado a IA")
	}
	if appendFunnelInstructions("BASE", FunnelConfig{}, nil) != "BASE" {
		t.Error("sem funil o prompt nao muda")
	}
}

func TestWithFunnelOutputSchema_OnlyWhenActive(t *testing.T) {
	cfg := mustFunnel(t)
	withFunnel := withFunnelOutputSchema(defaultOutputSchema(), cfg)
	if !strings.Contains(string(withFunnel), `"funnel"`) {
		t.Fatal("schema sem funnel")
	}
	if strings.Contains(string(withFunnelOutputSchema(defaultOutputSchema(), FunnelConfig{})), `"funnel"`) {
		t.Fatal("agente sem funil nao muda o contrato")
	}
}

func TestFunnelProposal_FiltersAgainstTraining(t *testing.T) {
	cfg := mustFunnel(t)
	var out triageOutputJSON
	raw := `{"intent":"compra","confidence":0.9,"extracted_fields":{},"needs_human":false,"human_requested":false,
	  "sensitive_topic":false,"close_requested":false,
	  "funnel":{"stage_key":"qualificado","stage_reason":"tem orcamento",
	    "fields":{"orcamento":{"value":5000,"evidence":"uns 5 mil"},"prazo":"dezembro","inventado":"x","interesse":{"value":""}}}}`
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	proposal := out.Funnel.toProposal(cfg)
	if proposal.StageKey != "qualificado" || proposal.Reason != "tem orcamento" {
		t.Fatalf("proposal = %+v", proposal)
	}
	if proposal.Fields["orcamento"].Value != "5000" || proposal.Fields["orcamento"].Evidence != "uns 5 mil" ||
		proposal.Fields["prazo"].Value != "dezembro" {
		t.Fatalf("fields = %+v", proposal.Fields)
	}
	if _, ok := proposal.Fields["inventado"]; ok {
		t.Fatal("campo fora do treinamento deve ser descartado")
	}
	if _, ok := proposal.Fields["interesse"]; ok {
		t.Fatal("valor vazio nao vira campo")
	}
	if len(proposal.Rejected) != 1 || proposal.Rejected[0] != "campo:inventado" {
		t.Fatalf("rejected = %v", proposal.Rejected)
	}
	bad := "etapa_que_nao_existe"
	if p := (&funnelOutputJSON{StageKey: &bad}).toProposal(cfg); p.StageKey != "" || len(p.Rejected) != 1 {
		t.Fatalf("etapa invalida deve ser rejeitada: %+v", p)
	}
}

func TestMergeAIFields_NeverOverwritesHuman(t *testing.T) {
	current := map[string]FunnelFieldValue{
		"orcamento": {Value: "8000", Source: "user"},
		"prazo":     {Value: "janeiro", Source: "ai"},
	}
	keys := mergeAIFields(current, map[string]FunnelFieldValue{
		"orcamento": {Value: "5000"}, "prazo": {Value: "dezembro"}, "interesse": {Value: "anel"},
	})
	if current["orcamento"].Value != "8000" || current["prazo"].Value != "dezembro" || current["interesse"].Value != "anel" {
		t.Fatalf("current = %+v", current)
	}
	if len(keys) != 2 {
		t.Fatalf("keys = %v", keys)
	}
}
