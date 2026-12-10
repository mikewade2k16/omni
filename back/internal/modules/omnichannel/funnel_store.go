package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Persistencia do funil (messaging.lead_cards / lead_card_events). Toda escrita grava um
// evento append-only na mesma transacao. Regra central: acao manual sempre prevalece — a IA
// nao muda etapa de um card mexido por humano depois que a execucao dela comecou, e nunca
// sobrescreve um campo gravado por humano.

const leadCardCols = `lc.id::text, lc.contact_id::text, lc.conversation_id::text, lc.agent_id::text,
	coalesce(lc.client_account_id::text, ''), lc.stage_key, lc.status, lc.fields, lc.ai_reason, lc.outcome_note,
	lc.source, coalesce(lc.owner_user_id::text, ''), lc.manual_at, lc.stage_entered_at, lc.last_ai_at,
	lc.closed_at, lc.revision, lc.created_at, lc.updated_at`

type leadCardRow struct {
	ID              string
	ContactID       string
	ConversationID  string
	AgentID         string
	ClientAccountID string
	StageKey        string
	Status          string
	Fields          map[string]FunnelFieldValue
	AIReason        string
	OutcomeNote     string
	Source          string
	OwnerUserID     string
	ManualAt        *time.Time
	StageEnteredAt  time.Time
	LastAIAt        *time.Time
	ClosedAt        *time.Time
	Revision        int
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func scanLeadCard(row rowScanner, extra ...any) (leadCardRow, error) {
	var card leadCardRow
	var fields []byte
	dest := []any{&card.ID, &card.ContactID, &card.ConversationID, &card.AgentID, &card.ClientAccountID,
		&card.StageKey, &card.Status, &fields, &card.AIReason, &card.OutcomeNote, &card.Source, &card.OwnerUserID,
		&card.ManualAt, &card.StageEnteredAt, &card.LastAIAt, &card.ClosedAt, &card.Revision, &card.CreatedAt, &card.UpdatedAt}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return leadCardRow{}, err
	}
	card.Fields = map[string]FunnelFieldValue{}
	if len(fields) > 0 {
		_ = json.Unmarshal(fields, &card.Fields)
	}
	return card, nil
}

// leadCardEvent e uma linha da linha do tempo.
type leadCardEvent struct {
	Kind        string
	ActorType   string
	ActorUserID string
	FromStage   string
	ToStage     string
	Payload     map[string]any
}

func insertLeadCardEvent(ctx context.Context, tx pgx.Tx, accountID, cardID string, ev leadCardEvent) error {
	payload, err := json.Marshal(ev.Payload)
	if err != nil || ev.Payload == nil {
		payload = []byte(`{}`)
	}
	_, err = tx.Exec(ctx, `insert into messaging.lead_card_events
		(account_id, card_id, kind, actor_type, actor_user_id, from_stage, to_stage, payload)
		values ($1::uuid, $2::uuid, $3, $4, nullif($5,'')::uuid, nullif($6,''), nullif($7,''), $8::jsonb)`,
		accountID, cardID, ev.Kind, ev.ActorType, ev.ActorUserID, ev.FromStage, ev.ToStage, string(payload))
	return err
}

// FunnelPromptStateForContact devolve o estado que a IA ve: card aberto, ou o ultimo encerrado
// (a IA nao reabre), ou nil quando o contato nunca entrou no funil deste agente.
func (s *Store) FunnelPromptStateForContact(ctx context.Context, accountID, agentID, contactID string) (*FunnelPromptState, error) {
	card, err := scanLeadCard(s.pool.QueryRow(ctx, `select `+leadCardCols+` from messaging.lead_cards lc
		where lc.account_id=$1::uuid and lc.agent_id=$2::uuid and lc.contact_id=$3::uuid
		order by (lc.status='open') desc, lc.updated_at desc limit 1`, accountID, agentID, contactID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &FunnelPromptState{StageKey: card.StageKey, Status: card.Status, Fields: card.Fields}, nil
}

// aiFunnelApply e o que uma execucao da IA quer gravar.
type aiFunnelApply struct {
	AccountID      string
	AgentID        string
	ContactID      string
	ConversationID string
	Config         FunnelConfig
	Proposal       *FunnelProposal
	StartedAt      time.Time
}

// ApplyAIFunnel cria o card do lead novo e aplica a proposta da IA sob lock do card.
// Contato com card encerrado nao ganha card novo automaticamente: reiniciar e acao humana.
func (s *Store) ApplyAIFunnel(ctx context.Context, in aiFunnelApply) error {
	if !in.Config.active() || in.ContactID == "" || in.ConversationID == "" {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	card, err := scanLeadCard(tx.QueryRow(ctx, `select `+leadCardCols+` from messaging.lead_cards lc
		where lc.account_id=$1::uuid and lc.contact_id=$2::uuid and lc.status='open'
		for update`, in.AccountID, in.ContactID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		var hasHistory bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from messaging.lead_cards
			where account_id=$1::uuid and contact_id=$2::uuid and agent_id=$3::uuid)`,
			in.AccountID, in.ContactID, in.AgentID).Scan(&hasHistory); err != nil {
			return err
		}
		if hasHistory {
			return nil
		}
		card, err = createLeadCardTx(ctx, tx, in.AccountID, in.AgentID, in.ConversationID,
			in.Config.firstStage().Key, "ai", "", "")
		if err != nil {
			return err
		}
	case err != nil:
		return err
	}
	if card.AgentID != in.AgentID {
		// O lead esta no funil de outro agente: este nao mexe.
		return tx.Commit(ctx)
	}

	changed := false
	if in.Proposal != nil {
		fieldKeys := mergeAIFields(card.Fields, in.Proposal.Fields)
		if len(fieldKeys) > 0 {
			changed = true
			if err := insertLeadCardEvent(ctx, tx, in.AccountID, card.ID, leadCardEvent{
				Kind: "fields_set", ActorType: "ai", Payload: map[string]any{"keys": fieldKeys},
			}); err != nil {
				return err
			}
		}
		target := in.Proposal.StageKey
		if target != "" && target != card.StageKey {
			if card.ManualAt != nil && card.ManualAt.After(in.StartedAt) {
				if err := insertLeadCardEvent(ctx, tx, in.AccountID, card.ID, leadCardEvent{
					Kind: "ai_rejected", ActorType: "ai", FromStage: card.StageKey, ToStage: target,
					Payload: map[string]any{"reason": "alteracao_manual_recente"},
				}); err != nil {
					return err
				}
			} else if stage, ok := in.Config.stage(target); ok {
				if err := moveLeadCardTx(ctx, tx, in.AccountID, &card, stage, "ai", "", in.Proposal.Reason); err != nil {
					return err
				}
				changed = true
			}
		}
	}
	fields, err := json.Marshal(card.Fields)
	if err != nil {
		return err
	}
	reason := card.AIReason
	if in.Proposal != nil && in.Proposal.Reason != "" {
		reason = in.Proposal.Reason
	}
	revisionBump := 0
	if changed {
		revisionBump = 1
	}
	if _, err := tx.Exec(ctx, `update messaging.lead_cards set fields=$3::jsonb, ai_reason=$4,
		conversation_id=$5::uuid, last_ai_at=now(), updated_at=now(), revision=revision+$6
		where account_id=$1::uuid and id=$2::uuid`,
		in.AccountID, card.ID, string(fields), reason, in.ConversationID, revisionBump); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// mergeAIFields grava os campos propostos, sem nunca sobrescrever um valor de humano.
func mergeAIFields(current, proposed map[string]FunnelFieldValue) []string {
	keys := make([]string, 0, len(proposed))
	now := time.Now().UTC().Format(time.RFC3339)
	for key, value := range proposed {
		existing, ok := current[key]
		if ok && (existing.Source == "user" || existing.Value == value.Value) {
			continue
		}
		value.Source = "ai"
		value.At = now
		current[key] = value
		keys = append(keys, key)
	}
	return keys
}

// createLeadCardTx abre um card na etapa informada, herdando contato/cliente da conversa.
func createLeadCardTx(ctx context.Context, tx pgx.Tx, accountID, agentID, conversationID, stageKey, source, actorUserID, note string) (leadCardRow, error) {
	actor := "ai"
	manual := "null"
	if source == "manual" {
		actor = "user"
		manual = "now()"
	}
	card, err := scanLeadCard(tx.QueryRow(ctx, `insert into messaging.lead_cards as lc
		(account_id, client_account_id, contact_id, conversation_id, agent_id, stage_key, source, manual_at)
		select c.account_id, c.client_account_id, c.contact_id, c.id, $3::uuid, $4, $5, `+manual+`
		from messaging.conversations c
		where c.account_id=$1::uuid and c.id=$2::uuid and c.contact_id is not null
		returning `+leadCardCols, accountID, conversationID, agentID, stageKey, source))
	if errors.Is(err, pgx.ErrNoRows) {
		return leadCardRow{}, ErrNotFound
	}
	if err != nil {
		return leadCardRow{}, err
	}
	payload := map[string]any{}
	if note != "" {
		payload["note"] = note
	}
	return card, insertLeadCardEvent(ctx, tx, accountID, card.ID, leadCardEvent{
		Kind: "created", ActorType: actor, ActorUserID: actorUserID, ToStage: stageKey, Payload: payload,
	})
}

// moveLeadCardTx troca a etapa (ou encerra, se a etapa e terminal) e grava o evento.
func moveLeadCardTx(ctx context.Context, tx pgx.Tx, accountID string, card *leadCardRow, stage FunnelStage, actorType, actorUserID, reason string) error {
	status := "open"
	kind := "stage_changed"
	if stage.Kind == FunnelStageWon || stage.Kind == FunnelStageLost {
		status = stage.Kind
		kind = "closed"
	}
	manualExpr := "manual_at"
	if actorType == "user" {
		manualExpr = "now()"
	}
	var closedAt *time.Time
	if err := tx.QueryRow(ctx, `update messaging.lead_cards set stage_key=$3, status=$4,
		closed_at=case when $4='open' then null else now() end, stage_entered_at=now(),
		manual_at=`+manualExpr+`, updated_at=now(), revision=revision+1
		where account_id=$1::uuid and id=$2::uuid returning closed_at`,
		accountID, card.ID, stage.Key, status).Scan(&closedAt); err != nil {
		return err
	}
	from := card.StageKey
	card.StageKey, card.Status, card.ClosedAt = stage.Key, status, closedAt
	payload := map[string]any{}
	if reason != "" {
		payload["reason"] = reason
	}
	return insertLeadCardEvent(ctx, tx, accountID, card.ID, leadCardEvent{
		Kind: kind, ActorType: actorType, ActorUserID: actorUserID, FromStage: from, ToStage: stage.Key, Payload: payload,
	})
}

// activeFunnelConfig devolve o funil da versao ATIVA do agente.
func (s *Store) activeFunnelConfig(ctx context.Context, accountID, agentID string) (FunnelConfig, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `select coalesce(v.funnel_config, '{}'::jsonb)
		from messaging.ai_agents a
		join messaging.ai_agent_versions v on v.account_id=a.account_id and v.id=a.active_version_id
		where a.account_id=$1::uuid and a.id=$2::uuid`, accountID, agentID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return FunnelConfig{}, ErrNotFound
	}
	if err != nil {
		return FunnelConfig{}, err
	}
	return parseFunnelConfig(raw), nil
}

// FunnelAgentRef e um funil disponivel no kanban (agente com funil ativo na versao vigente).
type FunnelAgentRef struct {
	AgentID string       `json:"agentId"`
	Name    string       `json:"name"`
	Enabled bool         `json:"enabled"`
	Config  FunnelConfig `json:"config"`
}

// ListFunnelAgents lista os agentes cuja versao ativa tem funil.
func (s *Store) ListFunnelAgents(ctx context.Context, accountID string) ([]FunnelAgentRef, error) {
	rows, err := s.pool.Query(ctx, `select a.id::text, a.name, a.enabled, v.funnel_config
		from messaging.ai_agents a
		join messaging.ai_agent_versions v on v.account_id=a.account_id and v.id=a.active_version_id
		where a.account_id=$1::uuid and coalesce((v.funnel_config->>'enabled')::boolean, false)
		order by a.name`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FunnelAgentRef, 0)
	for rows.Next() {
		var ref FunnelAgentRef
		var raw []byte
		if err := rows.Scan(&ref.AgentID, &ref.Name, &ref.Enabled, &raw); err != nil {
			return nil, err
		}
		ref.Config = parseFunnelConfig(raw)
		out = append(out, ref)
	}
	return out, rows.Err()
}
