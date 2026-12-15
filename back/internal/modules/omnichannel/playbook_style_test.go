package omnichannel

import (
	"strings"
	"testing"
)

func TestConversationRulesNameAndPrice(t *testing.T) {
	cfg := defaultPlaybook()
	history := []SimMessage{
		{Role: "contact", Text: "oi sou o joao"},
		{Role: "agent", Text: "Prazer, Joao! A Hunter sai por R$ 21.990"},
		{Role: "contact", Text: "qual a diferenca?"},
	}
	lead := PlaybookLead{Facts: PlaybookFacts{Name: "Joao", Need: "cidade"}}
	in := playbookGuardInput{Cfg: cfg, Lead: lead, History: history,
		Call: playbookBrainCall{Leitura: PlaybookReading{Intent: "duvida"}, Mensagens: []string{"Joao, a Hunter de R$ 21.990 e mais leve"}}}
	got := strings.Join(conversationProblems(in), "; ")
	if !strings.Contains(got, "nome") || !strings.Contains(got, "ja foi dito") {
		t.Fatalf("nome e preco repetidos devem voltar para a IA: %s", got)
	}
	in.Call.Mensagens = []string{"A Hunter e mais leve e baixa"}
	if p := conversationProblems(in); len(p) != 0 {
		t.Fatalf("resposta sem repeticao deve passar: %v", p)
	}
	in.Call.Leitura.Intent = "preco"
	in.Call.Mensagens = []string{"Joao, ela sai por R$ 21.990"}
	if p := strings.Join(conversationProblems(in), "; "); strings.Contains(p, "ja foi dito") {
		t.Fatalf("se a pessoa pergunta o preco, repetir vale: %s", p)
	}
}

func TestPriceApproachValueFirst(t *testing.T) {
	cfg := defaultPlaybook()
	in := playbookGuardInput{Cfg: cfg, Lead: PlaybookLead{},
		Call: playbookBrainCall{Leitura: PlaybookReading{Intent: "produto"}, Mensagens: []string{"A Hunter sai por R$ 21.990"}}}
	if p := strings.Join(conversationProblems(in), "; "); !strings.Contains(p, "necessidade") {
		t.Fatalf("gerar valor: preco antes de saber a necessidade volta para a IA: %s", p)
	}
	in.Lead.Facts.Need = "trabalho"
	if p := conversationProblems(in); len(p) != 0 {
		t.Fatalf("com a necessidade conhecida o preco vale: %v", p)
	}
	cfg.PriceApproach = priceWhenAsked
	in.Cfg = cfg
	if p := conversationProblems(in); len(p) == 0 {
		t.Fatal("quando_perguntar: preco sem a pessoa perguntar volta para a IA")
	}
	cfg.PriceApproach = priceDirect
	in.Cfg, in.Lead = cfg, PlaybookLead{}
	if p := conversationProblems(in); len(p) != 0 {
		t.Fatalf("direto: preco junto com o produto vale: %v", p)
	}
}

func TestWaitOnlyOnSilenceTurn(t *testing.T) {
	cfg := defaultPlaybook()
	call := playbookBrainCall{Acao: actWait}
	if p := checkBrainDecision(playbookGuardInput{Cfg: cfg, Call: call}); len(p) == 0 {
		t.Fatal("aguardar fora da retomada deve voltar para a IA")
	}
	if p := checkBrainDecision(playbookGuardInput{Cfg: cfg, Call: call, Silence: true}); len(p) != 0 {
		t.Fatalf("aguardar na retomada vale: %v", p)
	}
	if !strings.Contains(playbookBrainUserPrompt(nil, nil, nil, 90), "RETOMADA") {
		t.Fatal("o turno de retomada precisa avisar a IA")
	}
}

func TestAttachmentsCheckedAndNotRepeated(t *testing.T) {
	media := map[string][]CatalogMediaRef{"re-hunter-350": {
		{ID: "m1", ItemID: "re-hunter-350", Kind: catalogMediaImage},
		{ID: "m2", ItemID: "re-hunter-350", Kind: catalogMediaDocument},
	}}
	calls := []playbookAttachCall{{Item: "re-hunter-350", Tipo: "foto"}, {Item: "re-classic-350", Tipo: "foto"}}
	if p := attachProblems(calls, media, 2); len(p) != 1 {
		t.Fatalf("anexo de item sem foto consultada deve voltar: %v", p)
	}
	got := resolveAttachments([]playbookAttachCall{{Item: "re-hunter-350", Tipo: "foto"}, {Item: "re-hunter-350", Tipo: "ficha"}}, media, []string{"m1"}, 2)
	if len(got) != 1 || got[0].ID != "m2" {
		t.Fatalf("foto ja mandada nao repete; ficha vai: %+v", got)
	}
	if text := mediaToolText(media["re-hunter-350"]); !strings.Contains(text, "foto e ficha") {
		t.Fatalf("a consulta mostra o que da para mandar: %s", text)
	}
}
