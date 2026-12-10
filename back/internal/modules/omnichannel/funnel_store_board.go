package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Kanban: leitura com a MESMA visibilidade do inbox (conversa visivel ao usuario) e acoes
// manuais. Toda acao manual grava manual_at, sobe a revision e escreve evento com o usuario.

const leadBoardLimit = 500

// LeadCardView e o card servido ao front.
type LeadCardView struct {
	ID                string                      `json:"id"`
	ContactID         string                      `json:"contactId"`
	ConversationID    string                      `json:"conversationId"`
	AgentID           string                      `json:"agentId"`
	StageKey          string                      `json:"stageKey"`
	Status            string                      `json:"status"`
	Fields            map[string]FunnelFieldValue `json:"fields"`
	AIReason          string                      `json:"aiReason"`
	OutcomeNote       string                      `json:"outcomeNote"`
	Source            string                      `json:"source"`
	OwnerUserID       string                      `json:"ownerUserId"`
	ManualAt          *time.Time                  `json:"manualAt"`
	StageEnteredAt    time.Time                   `json:"stageEnteredAt"`
	LastAIAt          *time.Time                  `json:"lastAiAt"`
	ClosedAt          *time.Time                  `json:"closedAt"`
	Revision          int                         `json:"revision"`
	CreatedAt         time.Time                   `json:"createdAt"`
	UpdatedAt         time.Time                   `json:"updatedAt"`
	ContactName       string                      `json:"contactName"`
	ContactPhone      string                      `json:"contactPhone"`
	ConversationState string                      `json:"conversationState"`
	LastMessageAt     *time.Time                  `json:"lastMessageAt"`
}

func leadCardViewFrom(card leadCardRow) LeadCardView {
	return LeadCardView{
		ID: card.ID, ContactID: card.ContactID, ConversationID: card.ConversationID, AgentID: card.AgentID,
		StageKey: card.StageKey, Status: card.Status, Fields: card.Fields, AIReason: card.AIReason,
		OutcomeNote: card.OutcomeNote, Source: card.Source, OwnerUserID: card.OwnerUserID, ManualAt: card.ManualAt,
		StageEnteredAt: card.StageEnteredAt, LastAIAt: card.LastAIAt, ClosedAt: card.ClosedAt,
		Revision: card.Revision, CreatedAt: card.CreatedAt, UpdatedAt: card.UpdatedAt,
	}
}

// LeadBoardFilter e o filtro do kanban.
type LeadBoardFilter struct {
	AgentID string
	Status  string // open | closed | all
	Search  string
}

const leadCardJoinCols = `, coalesce(c.contact_name, ''), coalesce(c.contact_phone, ''), c.state, c.last_message_at`

func scanLeadCardView(row rowScanner) (LeadCardView, error) {
	var name, phone, state string
	var lastMessageAt *time.Time
	card, err := scanLeadCard(row, &name, &phone, &state, &lastMessageAt)
	if err != nil {
		return LeadCardView{}, err
	}
	view := leadCardViewFrom(card)
	view.ContactName, view.ContactPhone, view.ConversationState, view.LastMessageAt = name, phone, state, lastMessageAt
	return view, nil
}

// ListLeadCards devolve os cards do funil visiveis ao usuario.
func (s *Store) ListLeadCards(ctx context.Context, accountID string, scope VisibilityScope, f LeadBoardFilter) ([]LeadCardView, error) {
	query := `select ` + leadCardCols + leadCardJoinCols + `
		from messaging.lead_cards lc
		join messaging.conversations c on c.account_id=lc.account_id and c.id=lc.conversation_id
		where lc.account_id=$1::uuid and lc.agent_id=$2::uuid` + visibleConversationFilter
	args := []any{accountID, f.AgentID}
	switch f.Status {
	case "closed":
		query += ` and lc.status<>'open'`
	case "all":
	default:
		query += ` and lc.status='open'`
	}
	if search := strings.TrimSpace(f.Search); search != "" {
		args = append(args, "%"+strings.ToLower(search)+"%")
		pos := strconv.Itoa(len(args))
		query += ` and (lower(coalesce(c.contact_name,'')) like $` + pos + ` or coalesce(c.contact_phone,'') like $` + pos +
			` or lower(lc.fields::text) like $` + pos + `)`
	}
	query, args = appendConversationVisibility(query, args, "c", scope)
	query += ` order by lc.updated_at desc limit ` + strconv.Itoa(leadBoardLimit)
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LeadCardView, 0)
	for rows.Next() {
		view, scanErr := scanLeadCardView(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, view)
	}
	return out, rows.Err()
}

// GetVisibleLeadCard carrega um card cuja conversa o usuario enxerga.
func (s *Store) GetVisibleLeadCard(ctx context.Context, accountID string, scope VisibilityScope, cardID string) (LeadCardView, error) {
	query := `select ` + leadCardCols + leadCardJoinCols + `
		from messaging.lead_cards lc
		join messaging.conversations c on c.account_id=lc.account_id and c.id=lc.conversation_id
		where lc.account_id=$1::uuid and lc.id=$2::uuid` + visibleConversationFilter
	args := []any{accountID, cardID}
	query, args = appendConversationVisibility(query, args, "c", scope)
	view, err := scanLeadCardView(s.pool.QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return LeadCardView{}, ErrNotFound
	}
	return view, err
}

// LeadCardEventView e um item da linha do tempo.
type LeadCardEventView struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	ActorType   string          `json:"actorType"`
	ActorUserID string          `json:"actorUserId"`
	ActorName   string          `json:"actorName"`
	FromStage   string          `json:"fromStage"`
	ToStage     string          `json:"toStage"`
	Payload     json.RawMessage `json:"payload"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// ListLeadCardEvents devolve a linha do tempo (o caller ja validou a visibilidade do card).
func (s *Store) ListLeadCardEvents(ctx context.Context, accountID, cardID string) ([]LeadCardEventView, error) {
	rows, err := s.pool.Query(ctx, `select e.id::text, e.kind, e.actor_type, coalesce(e.actor_user_id::text,''),
			coalesce(u.display_name, ''), coalesce(e.from_stage,''), coalesce(e.to_stage,''), e.payload, e.created_at
		from messaging.lead_card_events e
		left join core.users u on u.id=e.actor_user_id
		where e.account_id=$1::uuid and e.card_id=$2::uuid
		order by e.created_at desc limit 200`, accountID, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LeadCardEventView, 0)
	for rows.Next() {
		var ev LeadCardEventView
		if err := rows.Scan(&ev.ID, &ev.Kind, &ev.ActorType, &ev.ActorUserID, &ev.ActorName,
			&ev.FromStage, &ev.ToStage, &ev.Payload, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// manualCardAction e uma acao humana sobre um card ja autorizado.
type manualCardAction struct {
	AccountID        string
	CardID           string
	UserID           string
	ExpectedRevision int
	Config           FunnelConfig
}

// lockManualCard trava o card e confere a revision esperada (concorrencia do kanban).
func lockManualCard(ctx context.Context, tx pgx.Tx, in manualCardAction) (leadCardRow, error) {
	card, err := scanLeadCard(tx.QueryRow(ctx, `select `+leadCardCols+` from messaging.lead_cards lc
		where lc.account_id=$1::uuid and lc.id=$2::uuid for update`, in.AccountID, in.CardID))
	if errors.Is(err, pgx.ErrNoRows) {
		return leadCardRow{}, ErrNotFound
	}
	if err != nil {
		return leadCardRow{}, err
	}
	if in.ExpectedRevision > 0 && card.Revision != in.ExpectedRevision {
		return leadCardRow{}, ErrConflict
	}
	return card, nil
}

// MoveLeadCardManual move (ou encerra/reabre) um card por acao humana.
func (s *Store) MoveLeadCardManual(ctx context.Context, in manualCardAction, stageKey, note string) error {
	stage, ok := in.Config.stage(stageKey)
	if !ok {
		return ErrValidation
	}
	return s.inTx(ctx, func(tx pgx.Tx) error {
		card, err := lockManualCard(ctx, tx, in)
		if err != nil {
			return err
		}
		if card.StageKey == stage.Key && (card.Status == "open") == (stage.Kind == FunnelStageOpen) {
			return nil
		}
		if card.Status != "open" && stage.Kind == FunnelStageOpen {
			// Reabrir: o indice garante um unico card aberto por contato.
			if err := insertLeadCardEvent(ctx, tx, in.AccountID, card.ID, leadCardEvent{
				Kind: "reopened", ActorType: "user", ActorUserID: in.UserID, FromStage: card.StageKey, ToStage: stage.Key,
			}); err != nil {
				return err
			}
		}
		if err := moveLeadCardTx(ctx, tx, in.AccountID, &card, stage, "user", in.UserID, note); err != nil {
			return mapUniqueToConflict(err)
		}
		if note != "" && stage.Kind != FunnelStageOpen {
			_, err = tx.Exec(ctx, `update messaging.lead_cards set outcome_note=$3 where account_id=$1::uuid and id=$2::uuid`,
				in.AccountID, card.ID, truncateRunes(note, 1000))
		}
		return err
	})
}

// SetLeadCardFieldsManual grava campos por acao humana (valor vazio remove o campo).
func (s *Store) SetLeadCardFieldsManual(ctx context.Context, in manualCardAction, values map[string]string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		card, err := lockManualCard(ctx, tx, in)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		keys := make([]string, 0, len(values))
		for key, value := range values {
			if _, ok := in.Config.field(key); !ok {
				return ErrValidation
			}
			value = truncateRunes(strings.TrimSpace(value), funnelFieldValueMax)
			if value == "" {
				delete(card.Fields, key)
			} else {
				card.Fields[key] = FunnelFieldValue{Value: value, Source: "user", At: now}
			}
			keys = append(keys, key)
		}
		raw, err := json.Marshal(card.Fields)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update messaging.lead_cards set fields=$3::jsonb, manual_at=now(),
			updated_at=now(), revision=revision+1 where account_id=$1::uuid and id=$2::uuid`,
			in.AccountID, card.ID, string(raw)); err != nil {
			return err
		}
		return insertLeadCardEvent(ctx, tx, in.AccountID, card.ID, leadCardEvent{
			Kind: "fields_set", ActorType: "user", ActorUserID: in.UserID, Payload: map[string]any{"keys": keys},
		})
	})
}

// AddLeadCardNote registra uma anotacao humana na linha do tempo.
func (s *Store) AddLeadCardNote(ctx context.Context, in manualCardAction, note string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		card, err := lockManualCard(ctx, tx, manualCardAction{AccountID: in.AccountID, CardID: in.CardID})
		if err != nil {
			return err
		}
		return insertLeadCardEvent(ctx, tx, in.AccountID, card.ID, leadCardEvent{
			Kind: "note", ActorType: "user", ActorUserID: in.UserID, Payload: map[string]any{"note": truncateRunes(note, 2000)},
		})
	})
}

// StartLeadCardManual inicia (ou reinicia) o funil de uma conversa por acao humana. Se o
// contato tiver card aberto em outro estagio, ele e encerrado como "reiniciado" antes.
func (s *Store) StartLeadCardManual(ctx context.Context, accountID, agentID, conversationID, userID, stageKey string, cfg FunnelConfig) (string, error) {
	stage, ok := cfg.stage(stageKey)
	if !ok || stage.Kind != FunnelStageOpen {
		return "", ErrValidation
	}
	var cardID string
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var openID string
		err := tx.QueryRow(ctx, `select lc.id::text from messaging.lead_cards lc
			join messaging.conversations c on c.account_id=lc.account_id and c.contact_id=lc.contact_id
			where lc.account_id=$1::uuid and c.id=$2::uuid and lc.status='open' for update of lc`,
			accountID, conversationID).Scan(&openID)
		switch {
		case err == nil:
			if _, err := tx.Exec(ctx, `update messaging.lead_cards set status='lost', closed_at=now(),
				outcome_note='Reiniciado manualmente', manual_at=now(), updated_at=now(), revision=revision+1
				where account_id=$1::uuid and id=$2::uuid`, accountID, openID); err != nil {
				return err
			}
			if err := insertLeadCardEvent(ctx, tx, accountID, openID, leadCardEvent{
				Kind: "restarted", ActorType: "user", ActorUserID: userID,
			}); err != nil {
				return err
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		card, err := createLeadCardTx(ctx, tx, accountID, agentID, conversationID, stage.Key, "manual", userID, "")
		cardID = card.ID
		return err
	})
	return cardID, err
}

func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mapUniqueToConflict(err error) error {
	if err != nil && strings.Contains(err.Error(), "messaging_lead_cards_open_contact_uidx") {
		return ErrConflict
	}
	return err
}

// LatestLeadCardForConversation devolve o card aberto (ou o ultimo) do contato da conversa.
func (s *Store) LatestLeadCardForConversation(ctx context.Context, accountID string, scope VisibilityScope, conversationID string) (*LeadCardView, error) {
	query := `select ` + leadCardCols + leadCardJoinCols + `
		from messaging.conversations target
		join messaging.lead_cards lc on lc.account_id=target.account_id and lc.contact_id=target.contact_id
		join messaging.conversations c on c.account_id=lc.account_id and c.id=lc.conversation_id
		where target.account_id=$1::uuid and target.id=$2::uuid` + visibleConversationFilter
	args := []any{accountID, conversationID}
	query, args = appendConversationVisibility(query, args, "c", scope)
	query += ` order by (lc.status='open') desc, lc.updated_at desc limit 1`
	view, err := scanLeadCardView(s.pool.QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &view, nil
}
