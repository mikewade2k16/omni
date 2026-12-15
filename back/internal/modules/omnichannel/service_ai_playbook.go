package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
)

// Simulador do cerebro hibrido (POST /v1/omnichannel/agents/{id}/playbook-simulate).
// Mesmos portoes do simulador classico (permissao, escopo, chave, limite mensal) e mesmo
// registro de uso em ai_runs. NUNCA cria conversa, card ou mensagem: a ficha do lead vai e
// volta pelo painel a cada turno. O painel pode mandar um livro ainda nao publicado para
// testar uma mudanca antes de salvar a versao.

type PlaybookSimulateInput struct {
	VersionID string          `json:"versionId"`
	Messages  []SimMessage    `json:"messages"`
	Lead      *PlaybookLead   `json:"lead"`
	Playbook  json.RawMessage `json:"playbook"`
}

type PlaybookSimulateView struct {
	Reply   string        `json:"reply"`
	Replies []string      `json:"replies"`
	Status  string        `json:"status"`
	Lead    PlaybookLead  `json:"lead"`
	Trace   PlaybookTrace `json:"trace"`
	Usage   SimUsage      `json:"usage"`
}

const (
	playbookSimMaxMessages = 60
	playbookSimMaxText     = 4000
)

func (s *AIService) SimulatePlaybook(ctx context.Context, accountID string, p auth.Principal, agentID string, in PlaybookSimulateInput) (PlaybookSimulateView, error) {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return PlaybookSimulateView{}, err
	}
	agent, err := s.assertAgentScope(ctx, accountID, agentID)
	if err != nil {
		return PlaybookSimulateView{}, err
	}
	version, err := s.resolveSimVersion(ctx, accountID, agent, in.VersionID)
	if err != nil {
		return PlaybookSimulateView{}, err
	}
	if err := validatePlaybookSimMessages(in.Messages); err != nil {
		return PlaybookSimulateView{}, err
	}
	cfg, err := playbookForSimulation(version, in.Playbook)
	if err != nil {
		return PlaybookSimulateView{}, err
	}
	apiKey, keyErr := s.versionAPIKey(ctx, accountID, agent, version)
	if version.Provider == "" || version.Model == "" || keyErr != nil || apiKey == "" {
		return PlaybookSimulateView{}, ErrAIProviderNotConfigured
	}
	count, err := s.store.CountRunsThisMonth(ctx, accountID)
	if err != nil {
		return PlaybookSimulateView{}, err
	}
	if err := s.limits.Check(ctx, accountID, aiRunModuleID, monthlyAIRunsKey, count); err != nil {
		return PlaybookSimulateView{}, err
	}
	var catalog CatalogSearcher
	var store CatalogStore
	if cfg.CatalogSourceID != "" {
		catalog, store, err = s.catalogSource(ctx, accountID, cfg.CatalogSourceID)
		if err != nil {
			return PlaybookSimulateView{}, fmt.Errorf("%w: catalogo do livro de regras nao encontrado", ErrValidation)
		}
	}

	engine := playbookEngine{complete: s.llm.Complete}
	res, runErr := engine.Run(ctx, playbookRunInput{
		Cfg: cfg, Version: version, APIKey: apiKey, AccountID: accountID,
		History: in.Messages, Lead: normalizeLead(in.Lead), Catalog: catalog, Store: store,
		HasPhone: true, // o simulador do painel nao tem canal: nao exige telefone
	})
	params := triageParams{AccountID: accountID, Agent: agent, Version: version}
	masked := playbookMaskedInput(len(in.Messages))
	if runErr != nil {
		status := runProviderError
		if errors.Is(runErr, errPlaybookReading) {
			status = runSchemaInvalid
		}
		s.persistRun(ctx, params, status, masked, nil, res.Usage, res.LatencyMs, 0, truncateRunes(runErr.Error(), 300))
		if status == runSchemaInvalid {
			return PlaybookSimulateView{}, fmt.Errorf("%w: a IA nao devolveu uma leitura valida; tente de novo", ErrValidation)
		}
		return PlaybookSimulateView{}, ErrAIProviderNotConfigured
	}
	cost := s.cost(ctx, version.Provider, version.Model, res.Usage)
	s.persistRun(ctx, params, runOK, masked, playbookMaskedOutput(res), res.Usage, res.LatencyMs, cost, "")
	return PlaybookSimulateView{
		Reply: res.Reply, Replies: res.Replies, Status: res.Status, Lead: res.Lead, Trace: res.Trace,
		Usage: SimUsage{PromptTokens: res.Usage.PromptTokens, CompletionTokens: res.Usage.CompletionTokens,
			TotalTokens: res.Usage.TotalTokens, CostUSD: cost},
	}, nil
}

// playbookForSimulation usa o livro enviado pelo painel (rascunho) ou o da versao.
// No simulador o livro roda mesmo desligado: testar antes de ligar e o objetivo.
func playbookForSimulation(version versionRow, draft json.RawMessage) (PlaybookConfig, error) {
	raw := version.Playbook
	if len(draft) > 0 && string(draft) != "null" {
		normalized, err := normalizePlaybook(draft)
		if err != nil {
			return PlaybookConfig{}, err
		}
		raw = normalized
	}
	cfg := parsePlaybook(raw)
	if string(playbookOrEmpty(raw)) == "{}" {
		cfg = defaultPlaybook()
	}
	cfg.Enabled = true
	return cfg, nil
}

func validatePlaybookSimMessages(messages []SimMessage) error {
	if len(messages) == 0 || len(messages) > playbookSimMaxMessages {
		return fmt.Errorf("%w: envie de 1 a %d mensagens", ErrValidation, playbookSimMaxMessages)
	}
	for _, m := range messages {
		if len([]rune(m.Text)) > playbookSimMaxText || (m.Role != "contact" && m.Role != "agent") {
			return fmt.Errorf("%w: mensagem invalida", ErrValidation)
		}
	}
	if messages[len(messages)-1].Role != "contact" || strings.TrimSpace(messages[len(messages)-1].Text) == "" {
		return fmt.Errorf("%w: a ultima mensagem precisa ser do cliente", ErrValidation)
	}
	return nil
}

// ai_runs guarda so a estrutura (sem texto da conversa nem dados do cliente).
func playbookMaskedInput(messages int) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"mode": "playbook_simulate", "messages": messages}) //nolint:errchkjson // mapa simples
	return raw
}

func playbookMaskedOutput(res playbookRunResult) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{ //nolint:errchkjson // mapa simples
		"intent": res.Trace.Reading.Intent, "rule": res.Trace.Decision.Rule, "action": res.Trace.Decision.Action,
		"level": res.Trace.Level, "status": res.Status, "score": res.Lead.Score, "temperature": res.Lead.Temperature,
	})
	return raw
}

// DefaultPlaybook devolve o livro padrao (o fluxograma aprovado) para o painel comecar.
func (s *AIService) DefaultPlaybook(ctx context.Context, accountID string, p auth.Principal) (PlaybookConfig, error) {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return PlaybookConfig{}, err
	}
	return defaultPlaybook(), nil
}

// PlaybookStyleDefaults devolve os textos padrao de estilo e de descoberta (o painel mostra
// para editar; livro com o campo vazio usa sempre o padrao atual do sistema).
func (s *AIService) PlaybookStyleDefaults(ctx context.Context, accountID string, p auth.Principal) (PlaybookStyle, error) {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return PlaybookStyle{}, err
	}
	return PlaybookStyle{Writing: playbookWritingStyle, Elicitation: playbookElicitation}, nil
}
