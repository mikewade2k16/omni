package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

func intPtr(n int) *int { return &n }

func testCatalog() staticCatalog {
	return staticCatalog{items: []CatalogItem{
		{ID: "t1", Name: "Tenis Corrida Leve", Category: "Calcados", Price: 299.9, Stock: intPtr(4)},
		{ID: "t2", Name: "Tenis Corrida Pro", Category: "Calcados", Price: 499.9, Stock: intPtr(0)},
		{ID: "t3", Name: "Tênis Caminhada", Category: "Calçados", Price: 199.9, Stock: intPtr(2)},
		{ID: "c1", Name: "Camiseta Dry", Category: "Roupas", Price: 79.9},
	}}
}

func TestNormalizePlaybookDefaultsAndValidation(t *testing.T) {
	raw, err := normalizePlaybook(json.RawMessage(`{}`))
	if err != nil || string(raw) != "{}" {
		t.Fatalf("vazio deve continuar vazio: %s %v", raw, err)
	}
	raw, err = normalizePlaybook(json.RawMessage(`{"enabled":true,"maxAttempts":4}`))
	if err != nil {
		t.Fatalf("livro minimo deveria valer: %v", err)
	}
	cfg := parsePlaybook(raw)
	if !cfg.active() || cfg.MaxAttempts != 4 || len(cfg.Priorities) != len(playbookRules) || cfg.Actions[actPresent].Instruction == "" {
		t.Fatalf("defaults nao aplicados: %+v", cfg)
	}
	bad := []string{
		`{"enabled":true,"campoNovo":1}`,
		`{"priorities":["estagio","parar"]}`,
		`{"scoring":{"bands":{"cold":50,"warm":40,"hot":70}}}`,
		`{"actions":{"confirmar_parada":{"level":0,"template":""}}}`,
		`{"actions":{"acao_inventada":{"level":1}}}`,
		`{"catalogSourceId":"nao-uuid"}`,
	}
	for _, item := range bad {
		if _, err := normalizePlaybook(json.RawMessage(item)); !errors.Is(err, ErrValidation) {
			t.Errorf("deveria recusar %s: %v", item, err)
		}
	}
	if parsePlaybook(json.RawMessage(`{lixo`)).active() {
		t.Fatal("livro ilegivel deve cair no cerebro classico")
	}
}

func TestScoreAndTemperatureAreComputedByCode(t *testing.T) {
	cfg := defaultPlaybook()
	lead := PlaybookLead{KnowsProduct: true, Facts: PlaybookFacts{Deadline: "7_dias", BudgetMax: 350, AskedPrice: true}}
	score, reasons := scoreLead(cfg, playbookSignalValues(lead, 299.9))
	// 20 sabe + 20 orcamento + 25 prazo + 15 preco = 80
	if score != 80 || len(reasons) != 4 || temperatureFor(cfg, score, lead.Facts) != tempHot {
		t.Fatalf("nota %d %v", score, reasons)
	}
	browsing := PlaybookFacts{JustBrowsing: true}
	score, _ = scoreLead(cfg, playbookSignalValues(PlaybookLead{Facts: browsing}, 0))
	if score != 0 || temperatureFor(cfg, score, browsing) != tempCurious {
		t.Fatalf("so olhando deveria ser curioso: %d", score)
	}
	if temperatureFor(cfg, 0, PlaybookFacts{}) != tempCold {
		t.Fatal("lead novo sem sinais e frio, nao curioso")
	}
}

func TestMergeFactsNeverErases(t *testing.T) {
	got := mergeFacts(PlaybookFacts{Name: "Ana", BudgetMax: 300, AskedPrice: true}, PlaybookFacts{City: "Aracaju"})
	if got.Name != "Ana" || got.BudgetMax != 300 || !got.AskedPrice || got.City != "Aracaju" {
		t.Fatalf("merge apagou dado: %+v", got)
	}
}

func TestStaticCatalogIgnoresAccents(t *testing.T) {
	items, err := testCatalog().Search(context.Background(), "tênis de caminhada", 3)
	if err != nil || len(items) == 0 || items[0].ID != "t3" {
		t.Fatalf("busca sem acento falhou: %+v %v", items, err)
	}
	none, _ := testCatalog().Search(context.Background(), "de para", 3)
	if len(none) != 0 {
		t.Fatal("palavras vazias nao devem achar nada")
	}
}

func TestHTTPCatalogMapsFields(t *testing.T) {
	var gotAuth, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotQuery = r.Header.Get("X-Api-Key"), r.URL.Query().Get("q")
		_, _ = w.Write([]byte(`{"data":{"produtos":[
			{"sku":"A1","titulo":"Sofa 3 lugares","preco":{"valor":"1.299,90"},"estoque":2},
			{"sku":"","titulo":"sem id"},
			{"sku":"A2","titulo":"Poltrona","preco":{"valor":450},"estoque":0}]}}`))
	}))
	defer srv.Close()
	c := httpCatalog{
		cfg: CatalogHTTPConfig{SearchURL: srv.URL + "/busca?q={query}&n={limit}", AuthHeader: "X-Api-Key", ItemsPath: "data.produtos",
			Fields: map[string]string{"id": "sku", "name": "titulo", "price": "preco.valor", "stock": "estoque"}},
		secret: "segredo-teste", client: srv.Client(), validate: func(context.Context, string) error { return nil },
	}
	items, err := c.Search(context.Background(), "sofá cama", 5)
	if err != nil || len(items) != 2 {
		t.Fatalf("mapeamento: %+v %v", items, err)
	}
	if items[0].Price != 1299.9 || items[0].Stock == nil || *items[0].Stock != 2 || items[1].available() {
		t.Fatalf("campos errados: %+v", items)
	}
	if gotAuth != "segredo-teste" || gotQuery != "sofá cama" {
		t.Fatalf("cabecalho/consulta: %q %q", gotAuth, gotQuery)
	}
	c.validate = validatePublicURL
	c.cfg.SearchURL = "http://127.0.0.1/x?q={query}"
	if _, err := c.Search(context.Background(), "x", 1); err == nil {
		t.Fatal("endereco interno deveria ser bloqueado (SSRF)")
	}
}

// ---------------------------------------------------------------- cerebro (IA decide)

// scriptedBrain devolve, em ordem, as respostas roteirizadas da IA e guarda os pedidos.
func scriptedBrain(t *testing.T, answers ...string) (func(context.Context, llm.Request) (llm.Response, error), *[]llm.Request) {
	t.Helper()
	calls := []llm.Request{}
	return func(_ context.Context, req llm.Request) (llm.Response, error) {
		calls = append(calls, req)
		if len(calls) > len(answers) {
			t.Fatalf("a IA foi chamada %d vezes; o roteiro tem %d respostas", len(calls), len(answers))
		}
		return llm.Response{JSON: json.RawMessage(answers[len(calls)-1]), Usage: llm.Usage{TotalTokens: 10}}, nil
	}, &calls
}

func brainInput(cfg PlaybookConfig, say string) playbookRunInput {
	return playbookRunInput{Cfg: cfg, Version: versionRow{Provider: "openai", Model: "m"},
		History: []SimMessage{{Role: "contact", Text: say}}, Lead: normalizeLead(nil), Catalog: testCatalog(), HasPhone: true}
}

func TestBrainPromptCarriesRulesStoreAndIdentity(t *testing.T) {
	cfg := defaultPlaybook()
	cfg.Personality = "descolado"
	in := brainInput(cfg, "oi")
	in.Store = CatalogStore{Name: "Moto Center", Attendant: "Bia", Segment: "motos", Payment: "Pix, cartao em 12x"}
	in.HasPhone = false
	got := buildPlaybookBrainPrompt(in, PlaybookLead{BuyerType: "inseguro"})
	for _, want := range []string{"time de vendas", "Loja: Moto Center", "Pagamento: Pix", "cerebro deste atendimento",
		"Pedir para falar com alguem NAO basta", "nao tem outros setores", "telefone", toolSearchCatalog, toolTeam, "inseguro",
		"Apresente-se como Bia, da Moto Center", "Como escrever no WhatsApp", "sem interrogatorio", "girias leves", `"mensagens"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("prompt sem %q:\n%s", want, got)
		}
	}
	own := buildPlaybookBrainPrompt(playbookRunInput{Cfg: cfg, Version: versionRow{Layers: json.RawMessage(`{"identity":"Voce e o Fulano."}`)}}, PlaybookLead{})
	if !strings.HasPrefix(own, "Voce e o Fulano.") {
		t.Fatalf("identidade da versao deve ser respeitada: %s", own[:80])
	}
}

func TestGuardPricesAcceptInstallmentsAndRejectInvented(t *testing.T) {
	consult := map[string]CatalogItem{"re-classic-350": {ID: "re-classic-350", Price: 24990}}
	if bad := pricesOutsideCatalog("Sai por R$ 24.990 a vista ou 12x de R$ 2.082,50.", consult, 0); len(bad) != 0 {
		t.Fatalf("preco e parcela do catalogo devem valer: %v", bad)
	}
	if bad := pricesOutsideCatalog("Faco por R$ 19.990.", consult, 0); len(bad) != 1 {
		t.Fatalf("preco inventado deve ser apontado: %v", bad)
	}
	if got := stripUncheckedPrices("Temos a Classic. Faco por R$ 19.990. Quer ver?", consult, 0); got != "Temos a Classic. Quer ver?" {
		t.Fatalf("so a frase com o valor sai: %q", got)
	}
}

func TestGuardHandoffNeedsTheBookCriteria(t *testing.T) {
	cfg := defaultPlaybook()
	ask := func(lead PlaybookLead, r PlaybookReading, hasPhone bool) []string {
		return checkBrainDecision(playbookGuardInput{Cfg: cfg, Lead: lead, HasPhone: hasPhone,
			Call: playbookBrainCall{Acao: actHandoff, Resposta: "Vou chamar alguem.", Leitura: r}})
	}
	if p := ask(PlaybookLead{}, PlaybookReading{Intent: "humano"}, true); len(p) == 0 || !strings.Contains(p[0], "o nome") {
		t.Fatalf("pedir pessoa sem nome e motivo nao basta: %v", p)
	}
	known := PlaybookLead{Facts: PlaybookFacts{Name: "Joao", Need: "financiar"}}
	if p := ask(known, PlaybookReading{Intent: "humano"}, true); len(p) != 0 {
		t.Fatalf("com nome e motivo pode passar: %v", p)
	}
	if p := ask(known, PlaybookReading{Intent: "humano"}, false); len(p) == 0 || !strings.Contains(p[0], "telefone") {
		t.Fatalf("contato sem numero: pede o telefone antes: %v", p)
	}
	if p := ask(PlaybookLead{}, PlaybookReading{Intent: "reclamacao"}, true); len(p) != 0 {
		t.Fatalf("reclamacao seria pode passar: %v", p)
	}
	if p := ask(PlaybookLead{Attempts: cfg.MaxAttempts}, PlaybookReading{Intent: "objecao"}, true); len(p) != 0 {
		t.Fatalf("tentativas esgotadas pode passar: %v", p)
	}
	sector := checkBrainDecision(playbookGuardInput{Cfg: cfg, Call: playbookBrainCall{Acao: actRouteSector, Setor: "pizzaria", Resposta: "x"}})
	if len(sector) == 0 {
		t.Fatal("setor que nao existe deve ser recusado")
	}
	person := checkBrainDecision(playbookGuardInput{Cfg: cfg, Lead: known, Team: []string{"Ana"}, TeamSeen: true,
		Call: playbookBrainCall{Acao: actHandoff, Pessoa: "Carlos", Resposta: "x", Leitura: PlaybookReading{Intent: "humano"}}})
	if len(person) == 0 || !strings.Contains(strings.Join(person, ";"), "Carlos") {
		t.Fatalf("pessoa que nao atende aqui deve ser recusada: %v", person)
	}
}

func TestEngineFeedsViolationBackToTheAI(t *testing.T) {
	complete, calls := scriptedBrain(t,
		`{"acao":"passar_vendedor","resposta":"Vou chamar um atendente.","leitura":{"intent":"produto"}}`,
		`{"consultas":[{"ferramenta":"buscar_catalogo","texto":"tenis corrida"}]}`,
		`{"entendimento":"quer um tenis para correr","acao":"sugerir_opcoes","itens":["t1"],"estado":"em_apresentacao",
		  "resposta":"Tenho o Tenis Corrida Leve por R$ 299,90. Voce corre na rua ou na esteira?",
		  "leitura":{"intent":"produto","productQuery":"tenis corrida","facts":{"need":"correr"}}}`)
	res, err := playbookEngine{complete: complete}.Run(context.Background(), brainInput(defaultPlaybook(), "quero um tenis bom, tanto faz"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != playbookReplyReady || res.Trace.Decision.Action != actSuggest || !res.Trace.Rewritten || len(res.Trace.Tools) != 1 {
		t.Fatalf("a IA deveria decidir de novo depois do aviso: %+v", res.Trace)
	}
	if res.Lead.State != leadPresenting || res.Lead.Offered[0] != "t1" || res.Lead.Facts.Need != "correr" {
		t.Fatalf("ficha: %+v", res.Lead)
	}
	if !strings.Contains((*calls)[1].UserPrompt, "ainda nao pode passar para uma pessoa") {
		t.Fatalf("o motivo da recusa deve voltar para a IA:\n%s", (*calls)[1].UserPrompt)
	}
	if !strings.Contains((*calls)[2].UserPrompt, "Tenis Corrida Leve") {
		t.Fatal("o resultado da consulta deve chegar a IA")
	}
}

func TestEngineDraftWhenTheAIKeepsBreakingRules(t *testing.T) {
	bad := `{"acao":"oferecer_desconto","resposta":"Te dou 15% de desconto!","leitura":{"intent":"desconto"}}`
	complete, _ := scriptedBrain(t, bad, bad, bad)
	res, err := playbookEngine{complete: complete}.Run(context.Background(), brainInput(defaultPlaybook(), "tem desconto?"))
	if err != nil || res.Status != playbookReplyDraft || len(res.Trace.Problems) == 0 {
		t.Fatalf("desconto proibido insistente vira rascunho: %+v %v", res, err)
	}
}

func TestEngineLevelZeroUsesTemplate(t *testing.T) {
	complete, _ := scriptedBrain(t, `{"acao":"confirmar_parada","resposta":"","leitura":{"intent":"parar"}}`)
	res, err := playbookEngine{complete: complete}.Run(context.Background(), brainInput(defaultPlaybook(), "para de me mandar mensagem"))
	if err != nil || !strings.HasPrefix(res.Reply, "Combinado") || res.Lead.State != leadDoNotReach {
		t.Fatalf("parada usa o texto pronto: %+v %v", res, err)
	}
}

func TestHighlightsFollowStorePriority(t *testing.T) {
	cat := testCatalog()
	cat.items[2].Attributes = map[string]string{"destaque": "sim"}
	items, err := highlightItems(context.Background(), cat, CatalogStore{}, []string{"destaque", "estoque"}, 3)
	if err != nil || len(items) == 0 || items[0].ID != "t3" {
		t.Fatalf("destaque primeiro: %+v %v", items, err)
	}
	for _, it := range items {
		if !it.available() {
			t.Fatalf("sem estoque nao entra nos destaques: %+v", it)
		}
	}
}

func TestStyleGuardAndCleanup(t *testing.T) {
	good := []string{"Boa noite! Aqui e a Bia, da Moto Center", "Com quem eu falo?"}
	if p := styleProblems(good, 600, 3, 240); len(p) != 0 {
		t.Fatalf("mensagens curtas e limpas devem passar: %v", p)
	}
	bad := []string{"Haha 😂 (brincadeira)", "\"Temos\":\n1. Hunter\n2. Classic", "a", "b"}
	p := strings.Join(styleProblems(bad, 600, 3, 240), "; ")
	for _, want := range []string{"no maximo 3", "emojis", "aspas", "parenteses", "listas"} {
		if !strings.Contains(p, want) {
			t.Fatalf("faltou apontar %q: %s", want, p)
		}
	}
	clean := sanitizeStyle([]string{"Haha 😂 (brincadeira) **oi**", strings.Repeat("Frase curta aqui. ", 30)}, 2, 160)
	if len(clean) > 2 || len(styleProblems(clean, 0, 2, 160)) != 0 {
		t.Fatalf("limpeza deve deixar o estilo valido: %q %v", clean, styleProblems(clean, 0, 2, 160))
	}
	if got := brainMessages(nil, " oi "); len(got) != 1 || got[0] != "oi" {
		t.Fatalf("resposta antiga vira uma mensagem: %q", got)
	}
}

func TestPlaybookPersonalityValidation(t *testing.T) {
	cfg := defaultPlaybook()
	cfg.Personality = "sarcastico"
	if err := validatePlaybook(cfg); err == nil {
		t.Fatal("temperamento fora da lista deve ser recusado")
	}
	for _, key := range []string{"", "serio", "engracado"} {
		cfg.Personality = key
		if err := validatePlaybook(cfg); err != nil {
			t.Fatalf("%q deve valer: %v", key, err)
		}
	}
}
