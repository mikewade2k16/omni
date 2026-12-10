package omnichannel

import (
	"context"
	"strings"
)

// Regras do funil para o kanban. Ler exige ver a conversa (omnichannel.conversations.view);
// mudar exige poder responder nela (omnichannel.conversations.reply). A visibilidade por
// numero/fila e a mesma do inbox: um card so aparece se a conversa dele aparece.

const funnelStatsMaxDays = 365

// FunnelBoardView e o kanban de um funil.
type FunnelBoardView struct {
	Funnel FunnelAgentRef `json:"funnel"`
	Cards  []LeadCardView `json:"cards"`
}

// LeadCardDetailView e o card aberto no painel lateral.
type LeadCardDetailView struct {
	Card   LeadCardView        `json:"card"`
	Funnel FunnelAgentRef      `json:"funnel"`
	Events []LeadCardEventView `json:"events"`
}

// LeadCardMoveInput move, encerra ou reabre um card.
type LeadCardMoveInput struct {
	StageKey string `json:"stageKey"`
	Note     string `json:"note"`
	Revision int    `json:"revision"`
}

// LeadCardFieldsInput edita campos (valor vazio remove).
type LeadCardFieldsInput struct {
	Fields   map[string]string `json:"fields"`
	Revision int               `json:"revision"`
}

// LeadCardStartInput inicia ou reinicia o funil de uma conversa.
type LeadCardStartInput struct {
	ConversationID string `json:"conversationId"`
	AgentID        string `json:"agentId"`
	StageKey       string `json:"stageKey"`
}

func (s *Service) funnelViewScope(ctx context.Context, accountID string, caller Caller) (VisibilityScope, error) {
	return s.resolveConversationVisibility(ctx, accountID, caller.UserID, "omnichannel.conversations.view", InstanceGrantView)
}

func (s *Service) funnelWriteScope(ctx context.Context, accountID string, caller Caller) (VisibilityScope, error) {
	return s.resolveConversationVisibility(ctx, accountID, caller.UserID, "omnichannel.conversations.reply", InstanceGrantReply)
}

// ListFunnels devolve os funis (agentes com funil ativo) da conta.
func (s *Service) ListFunnels(ctx context.Context, accountID string, caller Caller) ([]FunnelAgentRef, error) {
	if _, err := s.funnelViewScope(ctx, accountID, caller); err != nil {
		return nil, err
	}
	return s.store.ListFunnelAgents(ctx, accountID)
}

func (s *Service) funnelRef(ctx context.Context, accountID, agentID string) (FunnelAgentRef, error) {
	if !omnichannelUUIDPattern.MatchString(agentID) {
		return FunnelAgentRef{}, ErrNotFound
	}
	funnels, err := s.store.ListFunnelAgents(ctx, accountID)
	if err != nil {
		return FunnelAgentRef{}, err
	}
	for _, ref := range funnels {
		if ref.AgentID == agentID {
			return ref, nil
		}
	}
	return FunnelAgentRef{}, ErrNotFound
}

// FunnelBoard devolve o kanban de um funil.
func (s *Service) FunnelBoard(ctx context.Context, accountID string, caller Caller, f LeadBoardFilter) (FunnelBoardView, error) {
	visibility, err := s.funnelViewScope(ctx, accountID, caller)
	if err != nil {
		return FunnelBoardView{}, err
	}
	ref, err := s.funnelRef(ctx, accountID, f.AgentID)
	if err != nil {
		return FunnelBoardView{}, err
	}
	cards, err := s.store.ListLeadCards(ctx, accountID, visibility, f)
	if err != nil {
		return FunnelBoardView{}, err
	}
	return FunnelBoardView{Funnel: ref, Cards: cards}, nil
}

// LeadCardDetail devolve card + linha do tempo + funil.
func (s *Service) LeadCardDetail(ctx context.Context, accountID string, caller Caller, cardID string) (LeadCardDetailView, error) {
	visibility, err := s.funnelViewScope(ctx, accountID, caller)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	card, err := s.visibleCard(ctx, accountID, visibility, cardID)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	events, err := s.store.ListLeadCardEvents(ctx, accountID, card.ID)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	ref, err := s.funnelRef(ctx, accountID, card.AgentID)
	if err != nil {
		// Funil desligado depois: o card continua legivel, sem etapas para mover.
		ref = FunnelAgentRef{AgentID: card.AgentID}
	}
	return LeadCardDetailView{Card: card, Funnel: ref, Events: events}, nil
}

func (s *Service) visibleCard(ctx context.Context, accountID string, visibility VisibilityScope, cardID string) (LeadCardView, error) {
	if !omnichannelUUIDPattern.MatchString(strings.TrimSpace(cardID)) {
		return LeadCardView{}, ErrNotFound
	}
	return s.store.GetVisibleLeadCard(ctx, accountID, visibility, cardID)
}

// writableCard resolve o card para uma acao humana e o funil vigente dele.
func (s *Service) writableCard(ctx context.Context, accountID string, caller Caller, cardID string) (LeadCardView, FunnelConfig, error) {
	visibility, err := s.funnelWriteScope(ctx, accountID, caller)
	if err != nil {
		return LeadCardView{}, FunnelConfig{}, err
	}
	card, err := s.visibleCard(ctx, accountID, visibility, cardID)
	if err != nil {
		return LeadCardView{}, FunnelConfig{}, err
	}
	cfg, err := s.store.activeFunnelConfig(ctx, accountID, card.AgentID)
	if err != nil {
		return LeadCardView{}, FunnelConfig{}, err
	}
	if !cfg.active() {
		return LeadCardView{}, FunnelConfig{}, ErrValidation
	}
	return card, cfg, nil
}

// MoveLeadCard move/encerra/reabre por acao humana (sempre prevalece sobre a IA).
func (s *Service) MoveLeadCard(ctx context.Context, accountID string, caller Caller, cardID string, in LeadCardMoveInput) (LeadCardDetailView, error) {
	card, cfg, err := s.writableCard(ctx, accountID, caller, cardID)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	action := manualCardAction{AccountID: accountID, CardID: card.ID, UserID: caller.UserID, ExpectedRevision: in.Revision, Config: cfg}
	if err := s.store.MoveLeadCardManual(ctx, action, strings.TrimSpace(in.StageKey), strings.TrimSpace(in.Note)); err != nil {
		return LeadCardDetailView{}, err
	}
	return s.LeadCardDetail(ctx, accountID, caller, card.ID)
}

// SetLeadCardFields grava campos por acao humana (a IA nunca sobrescreve depois).
func (s *Service) SetLeadCardFields(ctx context.Context, accountID string, caller Caller, cardID string, in LeadCardFieldsInput) (LeadCardDetailView, error) {
	if len(in.Fields) == 0 || len(in.Fields) > funnelMaxFieldsTotal {
		return LeadCardDetailView{}, ErrValidation
	}
	card, cfg, err := s.writableCard(ctx, accountID, caller, cardID)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	action := manualCardAction{AccountID: accountID, CardID: card.ID, UserID: caller.UserID, ExpectedRevision: in.Revision, Config: cfg}
	if err := s.store.SetLeadCardFieldsManual(ctx, action, in.Fields); err != nil {
		return LeadCardDetailView{}, err
	}
	return s.LeadCardDetail(ctx, accountID, caller, card.ID)
}

// AddLeadCardNote anota o card.
func (s *Service) AddLeadCardNote(ctx context.Context, accountID string, caller Caller, cardID, note string) (LeadCardDetailView, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return LeadCardDetailView{}, ErrValidation
	}
	visibility, err := s.funnelWriteScope(ctx, accountID, caller)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	card, err := s.visibleCard(ctx, accountID, visibility, cardID)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	if err := s.store.AddLeadCardNote(ctx, manualCardAction{AccountID: accountID, CardID: card.ID, UserID: caller.UserID}, note); err != nil {
		return LeadCardDetailView{}, err
	}
	return s.LeadCardDetail(ctx, accountID, caller, card.ID)
}

// StartLeadCard inicia (ou reinicia) o funil de uma conversa visivel ao usuario.
func (s *Service) StartLeadCard(ctx context.Context, accountID string, caller Caller, in LeadCardStartInput) (LeadCardDetailView, error) {
	visibility, err := s.funnelWriteScope(ctx, accountID, caller)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	conversationID := strings.TrimSpace(in.ConversationID)
	if !omnichannelUUIDPattern.MatchString(conversationID) {
		return LeadCardDetailView{}, ErrNotFound
	}
	conversation, err := s.store.GetVisibleConversation(ctx, accountID, visibility, conversationID)
	if err != nil {
		return LeadCardDetailView{}, translate(err)
	}
	if conversation.ContactID == nil || strings.TrimSpace(*conversation.ContactID) == "" {
		return LeadCardDetailView{}, ErrValidation
	}
	ref, err := s.funnelRef(ctx, accountID, strings.TrimSpace(in.AgentID))
	if err != nil {
		return LeadCardDetailView{}, err
	}
	stageKey := strings.TrimSpace(in.StageKey)
	if stageKey == "" {
		stageKey = ref.Config.firstStage().Key
	}
	cardID, err := s.store.StartLeadCardManual(ctx, accountID, ref.AgentID, conversationID, caller.UserID, stageKey, ref.Config)
	if err != nil {
		return LeadCardDetailView{}, err
	}
	return s.LeadCardDetail(ctx, accountID, caller, cardID)
}

// LeadCardForConversation devolve o card mais recente do contato da conversa (chip do inbox).
func (s *Service) LeadCardForConversation(ctx context.Context, accountID string, caller Caller, conversationID string) (*LeadCardView, error) {
	visibility, err := s.funnelViewScope(ctx, accountID, caller)
	if err != nil {
		return nil, err
	}
	if !omnichannelUUIDPattern.MatchString(strings.TrimSpace(conversationID)) {
		return nil, ErrNotFound
	}
	if _, err := s.store.GetVisibleConversation(ctx, accountID, visibility, conversationID); err != nil {
		return nil, translate(err)
	}
	return s.store.LatestLeadCardForConversation(ctx, accountID, visibility, conversationID)
}

// FunnelStats devolve as metricas do funil no periodo.
func (s *Service) FunnelStats(ctx context.Context, accountID string, caller Caller, agentID string, days int) (FunnelStats, error) {
	visibility, err := s.funnelViewScope(ctx, accountID, caller)
	if err != nil {
		return FunnelStats{}, err
	}
	if _, err := s.funnelRef(ctx, accountID, agentID); err != nil {
		return FunnelStats{}, err
	}
	if days <= 0 {
		days = 30
	}
	if days > funnelStatsMaxDays {
		days = funnelStatsMaxDays
	}
	return s.store.FunnelStatsFor(ctx, accountID, visibility, agentID, days)
}
