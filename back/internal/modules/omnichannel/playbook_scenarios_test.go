package omnichannel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Conversas da loja de motos (testdata/conversas-motos.json) pelo motor inteiro e pelo
// conector HTTP de verdade (API fake com nomes de campo proprios). A IA e roteirizada: cada
// turno traz o que ela devolveria (consultas, decisoes erradas e corrigidas). O teste prova
// o que o CODIGO faz com isso: executa as consultas, recusa a decisao fora das regras e
// devolve o motivo, atualiza a ficha. A qualidade da conversa real se testa no Simulador.
// Rodar com -v para ver a conversa turno a turno.

const motosAPIKey = "chave-de-teste-local"

// newMotosAPI sobe a API fake: GET /v1/motos/busca?q=&limite=, exige X-Api-Key e responde
// em {"resultado":{"motos":[...]}} com os registros originais da loja.
func newMotosAPI(t *testing.T) *httptest.Server {
	t.Helper()
	raw, err := os.ReadFile("testdata/catalogo-motos-api.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Motos []map[string]any `json:"motos"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	items, err := mapCatalogResponse(raw, motosFixtureConfig())
	if err != nil || len(items) != len(file.Motos) {
		t.Fatalf("fixture: %v", err)
	}
	byID := map[string]map[string]any{}
	for _, m := range file.Motos {
		byID[fmt.Sprint(m["codigo"])] = m
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != motosAPIKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		found, _ := staticCatalog{items: items}.Search(r.Context(), r.URL.Query().Get("q"), 50)
		out := []map[string]any{}
		for _, it := range found {
			out = append(out, byID[it.ID])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total": len(out), "resultado": map[string]any{"motos": out}})
	}))
}

func motosHTTPCatalog(srv *httptest.Server) httpCatalog {
	cfg := motosFixtureConfig()
	cfg.SearchURL = srv.URL + "/v1/motos/busca?q={query}&limite={limit}"
	cfg.AuthHeader = "X-Api-Key"
	cfg.ItemsPath = "resultado.motos"
	return httpCatalog{cfg: cfg, secret: motosAPIKey, client: srv.Client(), validate: func(context.Context, string) error { return nil }}
}

type brainScenario struct {
	ID          string              `json:"id"`
	Title       string              `json:"title"`
	NoPhone     bool                `json:"semTelefone"`
	Team        []string            `json:"equipe"`
	Turns       []brainScenarioTurn `json:"turns"`
	Description string              `json:"description"`
}

type brainScenarioTurn struct {
	Say    string            `json:"say"`
	AI     []json.RawMessage `json:"ai"`
	Expect struct {
		Action    string   `json:"action"`
		State     string   `json:"state"`
		Status    string   `json:"status"`
		Items     []string `json:"items"`
		Rewritten bool     `json:"rewritten"`
		ReplyHas  string   `json:"replyHas"`
		ReplyNot  string   `json:"replyNot"`
		Messages  int      `json:"messages"`
	} `json:"expect"`
}

func TestMotosConversas(t *testing.T) {
	raw, err := os.ReadFile("testdata/conversas-motos.json")
	if err != nil {
		t.Fatal(err)
	}
	var scenarios []brainScenario
	if err := json.Unmarshal(raw, &scenarios); err != nil || len(scenarios) == 0 {
		t.Fatalf("roteiros: %v", err)
	}
	srv := newMotosAPI(t)
	defer srv.Close()
	catalog := motosHTTPCatalog(srv)
	for _, sc := range scenarios {
		t.Run(sc.ID, func(t *testing.T) { runBrainScenario(t, sc, catalog) })
	}
}

func runBrainScenario(t *testing.T, sc brainScenario, catalog CatalogSearcher) {
	cfg := defaultPlaybook()
	cfg.Enabled = true
	lead := normalizeLead(nil)
	history := []SimMessage{}
	for i, turn := range sc.Turns {
		history = append(history, SimMessage{Role: "contact", Text: turn.Say})
		answers := make([]string, 0, len(turn.AI))
		for _, a := range turn.AI {
			answers = append(answers, string(a))
		}
		complete, _ := scriptedBrain(t, answers...)
		team := sc.Team
		res, err := playbookEngine{complete: complete}.Run(context.Background(), playbookRunInput{
			Cfg: cfg, Version: versionRow{Provider: "openai", Model: "roteiro"}, History: history, Lead: lead,
			Catalog: catalog, Store: CatalogStore{Name: "Moto Center", Segment: "Royal Enfield"}, HasPhone: !sc.NoPhone,
			Team: func(context.Context) ([]string, error) { return team, nil },
		})
		if err != nil {
			t.Fatalf("turno %d: %v", i+1, err)
		}
		d := res.Trace.Decision
		ids := []string{}
		for _, it := range d.Items {
			ids = append(ids, it.ID)
		}
		t.Logf("%d. cliente: %q\n   consultas=%v\n   recusas=%v\n   IA -> %s itens=%v estado=%s status=%s\n   resposta: %s",
			i+1, turn.Say, res.Trace.Tools, res.Trace.Problems, d.Action, ids, res.Lead.State, res.Status, res.Reply)
		exp := turn.Expect
		check := func(ok bool, format string, args ...any) {
			if !ok {
				t.Errorf("turno %d (%q): "+format, append([]any{i + 1, turn.Say}, args...)...)
			}
		}
		check(exp.Action == "" || d.Action == exp.Action, "acao %s, esperado %s", d.Action, exp.Action)
		check(exp.State == "" || res.Lead.State == exp.State, "estado %s, esperado %s", res.Lead.State, exp.State)
		check(res.Status == orDefault(exp.Status, playbookReplyReady), "status %s", res.Status)
		check(!exp.Rewritten || res.Trace.Rewritten, "a IA deveria ter sido corrigida pela guarda")
		check(len(exp.Items) == 0 || strings.Join(ids, ",") == strings.Join(exp.Items, ","), "itens %v, esperado %v", ids, exp.Items)
		check(exp.ReplyHas == "" || strings.Contains(res.Reply, exp.ReplyHas), "resposta sem %q: %s", exp.ReplyHas, res.Reply)
		check(exp.ReplyNot == "" || !strings.Contains(res.Reply, exp.ReplyNot), "resposta com %q: %s", exp.ReplyNot, res.Reply)
		check(exp.Messages == 0 || len(res.Replies) == exp.Messages, "%d mensagens, esperado %d", len(res.Replies), exp.Messages)
		lead = res.Lead
		history = append(history, SimMessage{Role: "agent", Text: res.Reply})
	}
}

// motosFixtureConfig e o mapa de campos da API fake de motos (testdata/catalogo-motos-api.json).
func motosFixtureConfig() CatalogHTTPConfig {
	return CatalogHTTPConfig{ItemsPath: "motos", Fields: map[string]string{
		"id": "codigo", "name": "modelo", "category": "segmento", "price": "preco.a_vista",
		"stock": "estoque", "description": "resumo", "url": "link",
	}}
}

func TestMotosAPIExigeChave(t *testing.T) {
	srv := newMotosAPI(t)
	defer srv.Close()
	c := motosHTTPCatalog(srv)
	c.secret = "errada"
	if _, err := c.Search(context.Background(), "hunter", 3); err == nil {
		t.Fatal("chave errada deveria falhar")
	}
}
