package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

// Cerebro hibrido no atendimento real (dispatch do inbound). Quando a versao ativa do agente
// tem o livro de regras LIGADO, o turno roda pelo motor (ler -> decidir -> escrever) em vez
// do prompt classico. O resto do caminho e o mesmo: ai_runs, extracted_fields da conversa,
// card do funil, rollout, handoff e envio pela outbox. Livro desligado = caminho classico
// intocado (o Tony continua igual).
//
// A ficha do lead (estado, nota, tentativas, fatos, ofertas) mora no card aberto do contato
// (lead_cards.playbook_lead). A etapa do card segue o estado da ficha quando o funil da
// versao tem uma etapa com a mesma chave.

func playbookActive(version versionRow) bool {
	return parsePlaybook(version.Playbook).Enabled
}

func (s *AIService) runPlaybookTriage(ctx context.Context, p triageParams) (triageExec, error) {
	cfg := parsePlaybook(p.Version.Playbook)
	funnelCfg := parseFunnelConfig(p.Version.FunnelConfig)
	masked := playbookDispatchMaskedInput(len(p.History))
	empty := json.RawMessage(`{}`)
	startedAt := time.Now()

	apiKey, err := s.versionAPIKey(ctx, p.AccountID, p.Agent, p.Version)
	if err != nil || apiKey == "" {
		run := s.persistRun(ctx, p, runProviderError, masked, empty, llm.Usage{}, 0, 0, "chave indisponivel")
		return triageExec{Outcome: dispatchProviderError, RunID: run}, nil
	}
	var catalog CatalogSearcher
	var store CatalogStore
	if cfg.CatalogSourceID != "" {
		catalog, store, err = s.catalogSource(ctx, p.AccountID, cfg.CatalogSourceID)
		if err != nil {
			// Catalogo removido/desligado: o motor segue sem catalogo e a conferencia barra
			// preco inventado. O run registra o motivo.
			s.logger.Warn("omnichannel_playbook_catalog_unavailable", "account_id", p.AccountID)
			catalog = nil
		}
	}
	lead := PlaybookLead{}
	if p.ContactID != "" {
		lead, err = s.store.PlaybookLeadForContact(ctx, p.AccountID, p.Agent.ID, p.ContactID)
		if err != nil {
			return triageExec{}, err
		}
	}

	engine := playbookEngine{complete: s.llm.Complete}
	res, runErr := engine.Run(ctx, playbookRunInput{
		Cfg: cfg, Version: p.Version, APIKey: apiKey, AccountID: p.AccountID,
		History: p.History, Lead: normalizeLead(&lead), Catalog: catalog, Store: store,
		HasPhone: strings.TrimSpace(p.ContactPhone) != "", Silence: p.Silence,
		Media: func(ctx context.Context, itemIDs []string) ([]CatalogMediaRef, error) {
			if catalog == nil {
				return nil, nil
			}
			return s.store.CatalogMediaForItems(ctx, p.AccountID, cfg.CatalogSourceID, itemIDs)
		},
		Team: func(ctx context.Context) ([]string, error) {
			return s.store.TeamNamesForInstance(ctx, p.AccountID, p.InstanceID)
		},
	})
	if runErr != nil {
		if errors.Is(runErr, errPlaybookReading) {
			run := s.persistRun(ctx, p, runSchemaInvalid, masked, empty, res.Usage, res.LatencyMs, 0, truncateRunes(runErr.Error(), 300))
			return triageExec{Outcome: dispatchSchemaInvalid, RunID: run, OutputJSON: empty,
				ValidationErrors: []string{"leitura invalida"}}, nil
		}
		run := s.persistRun(ctx, p, runProviderError, masked, empty, res.Usage, res.LatencyMs, 0, truncateRunes(runErr.Error(), 300))
		return triageExec{Outcome: dispatchProviderError, RunID: run}, nil
	}

	out := playbookTriageOutput(res, funnelCfg)
	outputJSON := playbookMaskedOutput(res)
	cost := s.cost(ctx, p.Version.Provider, p.Version.Model, res.Usage)
	run := s.persistRun(ctx, p, runOK, masked, outputJSON, res.Usage, res.LatencyMs, cost, "")
	if res.Status != playbookReplyReady {
		// A IA nao decidiu dentro das regras nem depois do aviso: nada e enviado e a conversa
		// NAO vai para a fila humana; a proxima mensagem do cliente tenta de novo.
		return triageExec{Outcome: dispatchNoReply, RunID: run}, nil
	}
	run, out, committed, err := s.applyExtracted(ctx, p, run, out)
	if err != nil {
		return triageExec{}, err
	}
	if !committed {
		return triageExec{Outcome: dispatchBlocked, RunID: run}, nil
	}
	s.applyFunnelAfterRun(ctx, p, funnelCfg, out.Funnel, startedAt)
	if p.MergeToConv && p.ContactID != "" {
		if err := s.store.SavePlaybookLead(ctx, p.AccountID, p.Agent.ID, p.ContactID, res.Lead); err != nil {
			s.logger.Warn("omnichannel_playbook_lead_save_failed", "account_id", p.AccountID, "error", err.Error())
		}
		// Nome aprendido na conversa vira o nome do contato quando o canal nao trouxe nenhum
		// (simulador, Instagram sem nome, site). Nunca sobrescreve um nome existente.
		if name, ok := likelyPersonalName(res.Lead.Facts.Name); ok && p.ConversationID != nil {
			if err := s.store.FillContactNameIfEmpty(ctx, p.AccountID, *p.ConversationID, name); err != nil {
				s.logger.Warn("omnichannel_playbook_contact_name_failed", "account_id", p.AccountID, "error", err.Error())
			}
		}
	}
	if res.Trace.Decision.Action == actWait || len(out.ReplyParts) == 0 && !out.NeedsHuman {
		// A IA preferiu continuar esperando (retomada): nada sai e ninguem e chamado.
		return triageExec{Outcome: dispatchNoReply, RunID: run}, nil
	}
	if cfg.Silence.Enabled && !out.NeedsHuman {
		out.SilenceAfter, out.SilenceMaxNudges = cfg.Silence.Seconds, cfg.Silence.MaxNudges
	}
	return triageExec{
		Outcome: dispatchTriaged, Output: out, OutputJSON: outputJSON, Valid: true,
		Usage: res.Usage, CostUSD: cost, RunID: run,
	}, nil
}

// playbookTriageOutput traduz o turno do motor para o contrato do dispatch.
//   - passar_vendedor / encaminhar_setor: handoff (o texto escrito vira o aviso ao cliente).
//     A guarda so deixa a IA escolher esses movimentos quando o criterio do livro vale.
//   - decisao fora das regras (rascunho): nada e enviado e ninguem e chamado.
//   - Confidence 1: a decisao e da IA dentro das regras conferidas; o portao de confianca do
//     prompt classico nao se aplica.
func playbookTriageOutput(res playbookRunResult, funnelCfg FunnelConfig) TriageOutput {
	reading := res.Trace.Reading
	action := res.Trace.Decision.Action
	out := TriageOutput{
		Intent: reading.Intent, Sentiment: reading.Sentiment, Confidence: 1,
		ExtractedFields: playbookExtractedFields(res.Lead),
		ReplyDraft:      strings.TrimSpace(res.Reply),
		ReplyParts:      res.Replies,
		ReplyMedia:      res.Attachments,
	}
	switch {
	case res.Status != playbookReplyReady:
		out.ReplyDraft, out.ReplyParts, out.ReplyMedia = "", nil, nil
	case action == actHandoff || action == actRouteSector:
		out.NeedsHuman = true
		out.HumanRequested = reading.Intent == "humano"
		out.HandoffReason = "model_handoff"
		out.HandoffSummary = playbookHandoffSummary(res)
	}
	out.Funnel = playbookFunnelProposal(res, funnelCfg)
	return out
}

func playbookHandoffSummary(res playbookRunResult) string {
	f := res.Lead.Facts
	parts := []string{"Motivo da IA: " + res.Trace.Decision.Reason}
	if f.Need != "" {
		parts = append(parts, "procura: "+f.Need)
	}
	if res.Lead.LastQuery != "" {
		parts = append(parts, "ultimo interesse: "+res.Lead.LastQuery)
	}
	parts = append(parts, fmt.Sprintf("nota %d (%s)", res.Lead.Score, res.Lead.Temperature))
	return truncateRunes(strings.Join(parts, "; "), 500)
}

// playbookExtractedFields alimenta extracted_fields da conversa (o inbox mostra).
func playbookExtractedFields(lead PlaybookLead) map[string]any {
	out := map[string]any{}
	for key, value := range playbookLeadValues(lead) {
		out[key] = value
	}
	return out
}

// playbookLeadValues e a ficha em texto, com chaves estaveis usadas no funil do vendedor.
func playbookLeadValues(lead PlaybookLead) map[string]string {
	f := lead.Facts
	values := map[string]string{
		"nome": f.Name, "telefone": f.Phone, "cidade": f.City, "origem": f.Origin, "necessidade": f.Need,
		"prazo": f.Deadline, "produto_interesse": lead.LastQuery, "tipo_cliente": lead.BuyerType,
		"temperatura": lead.Temperature,
	}
	if f.BudgetMax > 0 {
		values["orcamento"] = fmt.Sprintf("até R$ %.0f", f.BudgetMax)
	}
	if lead.Score > 0 {
		values["nota"] = fmt.Sprint(lead.Score)
	}
	for key, value := range values {
		if strings.TrimSpace(value) == "" {
			delete(values, key)
		}
	}
	return values
}

// playbookFunnelProposal: etapa = estado da ficha (se o funil tiver essa chave); campos so os
// que o funil declara. Sem funil ativo, nada (o card nao existe).
func playbookFunnelProposal(res playbookRunResult, cfg FunnelConfig) *FunnelProposal {
	if !cfg.active() {
		return nil
	}
	proposal := &FunnelProposal{Fields: map[string]FunnelFieldValue{}, Reason: truncateRunes(res.Trace.Decision.Reason, funnelReasonMax)}
	if _, ok := cfg.stage(res.Lead.State); ok {
		proposal.StageKey = res.Lead.State
	}
	for key, value := range playbookLeadValues(res.Lead) {
		if _, ok := cfg.field(key); ok {
			proposal.Fields[key] = FunnelFieldValue{Value: truncateRunes(value, funnelFieldValueMax), Source: "ai"}
		}
	}
	return proposal
}

func playbookDispatchMaskedInput(messages int) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"mode": "playbook", "messages": messages}) //nolint:errchkjson // mapa simples
	return raw
}
