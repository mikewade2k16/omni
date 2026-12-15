package omnichannel

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

func TestNormalizePromptSituationsValidatesPanelInput(t *testing.T) {
	out, err := normalizePromptSituations(json.RawMessage(`{"items":[{"key":"lead-novo","name":" Lead novo ","enabled":true,
		"when":{"channels":["whatsapp"],"keywords":[" preço ",""]},"instructions":" Apresente o catalogo. "}]}`))
	if err != nil {
		t.Fatalf("situacao valida rejeitada: %v", err)
	}
	cfg := parsePromptSituations(out)
	item := cfg.Items[0]
	if item.Name != "Lead novo" || item.When.Contact != SituationContactAny || item.When.Channels[0] != "WHATSAPP" ||
		len(item.When.Keywords) != 1 || item.When.Keywords[0] != "preço" || item.Instructions != "Apresente o catalogo." {
		t.Fatalf("normalizacao inesperada: %#v", item)
	}
	for _, raw := range []string{
		`{"items":[{"key":"Bad Key","name":"x","instructions":"y"}]}`,
		`{"items":[{"key":"a","name":"","instructions":"y"}]}`,
		`{"items":[{"key":"a","name":"x","instructions":""}]}`,
		`{"items":[{"key":"a","name":"x","instructions":"y"},{"key":"a","name":"z","instructions":"w"}]}`,
		`{"items":[{"key":"a","name":"x","instructions":"y","when":{"contact":"vip"}}]}`,
		`{"items":[{"key":"a","name":"x","instructions":"y","when":{"channels":["SMS"]}}]}`,
		`{"items":[],"extra":true}`,
	} {
		if _, err := normalizePromptSituations(json.RawMessage(raw)); !errors.Is(err, ErrValidation) {
			t.Fatalf("entrada invalida aceita: %s", raw)
		}
	}
	empty, err := normalizePromptSituations(nil)
	if err != nil || string(empty) != `{"items":[]}` {
		t.Fatalf("vazio deveria virar lista vazia: %s %v", empty, err)
	}
}

func TestMatchPromptSituationsAppliesOnlyMatchingContext(t *testing.T) {
	cfg := PromptSituationsConfig{Items: []PromptSituation{
		{Key: "novo", Name: "Novo", Enabled: true, When: PromptSituationWhen{Contact: SituationContactNew}, Instructions: "a"},
		{Key: "volta", Name: "Volta", Enabled: true, When: PromptSituationWhen{Contact: SituationContactReturning}, Instructions: "b"},
		{Key: "preco", Name: "Preco", Enabled: true, When: PromptSituationWhen{Keywords: []string{"preço"}}, Instructions: "c"},
		{Key: "insta", Name: "Insta", Enabled: true, When: PromptSituationWhen{Channels: []string{"INSTAGRAM"}}, Instructions: "d"},
		{Key: "etapa", Name: "Etapa", Enabled: true, When: PromptSituationWhen{FunnelStages: []string{"proposta"}}, Instructions: "e"},
		{Key: "off", Name: "Off", Enabled: false, Instructions: "f"},
	}}
	got := situationKeys(matchPromptSituations(cfg, promptSituationContext{
		Channel: "WHATSAPP", LastContactMsg: "Qual o PREÇO?", FunnelStageKey: "proposta",
	}))
	if strings.Join(got, ",") != "novo,preco,etapa" {
		t.Fatalf("situacoes inesperadas: %v", got)
	}
	got = situationKeys(matchPromptSituations(cfg, promptSituationContext{Channel: "INSTAGRAM", ReturningLead: true}))
	if strings.Join(got, ",") != "volta,insta" {
		t.Fatalf("situacoes inesperadas para recorrente: %v", got)
	}
}

func TestMatchPromptSituationsCapsAppliedPerTurn(t *testing.T) {
	cfg := PromptSituationsConfig{}
	for _, key := range []string{"a", "b", "c", "d"} {
		cfg.Items = append(cfg.Items, PromptSituation{Key: key, Name: key, Enabled: true, Instructions: key})
	}
	if got := matchPromptSituations(cfg, promptSituationContext{}); len(got) != maxPromptSituationsApplied {
		t.Fatalf("teto por turno ignorado: %d", len(got))
	}
}

func TestAppendPromptSituationsAddsSectionTen(t *testing.T) {
	prompt := appendPromptSituations("base", []PromptSituation{{Name: "Lead novo", Instructions: "Apresente o catalogo."}})
	for _, want := range []string{"base", "## 10. Situacao atual do atendimento", "### Lead novo", "Apresente o catalogo."} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt sem %q: %s", want, prompt)
		}
	}
	if appendPromptSituations("base", nil) != "base" {
		t.Fatal("sem situacao o prompt nao muda")
	}
}

func TestSituationContextUsesLastContactMessage(t *testing.T) {
	ctx := situationContextFor(triageParams{Channel: "whatsapp", History: []SimMessage{
		{Role: "contact", Text: "primeira"}, {Role: "agent", Text: "resposta"}, {Role: "contact", Text: "ultima"},
	}, ContactIntelligence: &ContactIntelligenceView{InteractionCount: 3}}, &FunnelPromptState{StageKey: "s1"})
	if ctx.Channel != "WHATSAPP" || ctx.LastContactMsg != "ultima" || !ctx.ReturningLead || ctx.FunnelStageKey != "s1" {
		t.Fatalf("contexto inesperado: %#v", ctx)
	}
}

func TestWithMaskedSituationsRecordsOnlyKeys(t *testing.T) {
	raw := withMaskedSituations(json.RawMessage(`{"messages":2}`), []PromptSituation{{Key: "lead-novo", Instructions: "segredo do prompt"}})
	if !strings.Contains(string(raw), `"situations":["lead-novo"]`) || strings.Contains(string(raw), "segredo") {
		t.Fatalf("input mascarado inesperado: %s", raw)
	}
}

func TestNormalizeMediaAnalysisResultMatchesKindShape(t *testing.T) {
	cases := map[string]llm.MediaResponse{
		MediaAnalysisKindTranscription: {Text: "ola", DurationSeconds: 9999},
		MediaAnalysisKindVision:        {Text: "uma camisa azul"},
		MediaAnalysisKindVideo:         {Text: "cena"},
		MediaAnalysisKindDocument:      {Text: strings.Repeat("x", 5000)},
	}
	for kind, response := range cases {
		text, raw, ok := normalizeMediaAnalysisResult(kind, response)
		if !ok || text == "" || validateMediaAnalysisShape(kind, raw) != nil {
			t.Fatalf("%s: resultado invalido %s", kind, raw)
		}
	}
	if _, _, ok := normalizeMediaAnalysisResult(MediaAnalysisKindVision, llm.MediaResponse{Text: "  "}); ok {
		t.Fatal("texto vazio nao pode virar analise concluida")
	}
}
