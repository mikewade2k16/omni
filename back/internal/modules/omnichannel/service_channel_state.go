package omnichannel

import (
	"context"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

// ConversationChannelState e o que o composer precisa para nao mentir: qual API atende a
// conversa, o que ela suporta e, na API oficial, se a janela de 24 h esta aberta. Fora da
// janela a tela troca o campo de texto pelo seletor de modelos aprovados.
type ConversationChannelState struct {
	Provider        string               `json:"provider"`
	Capabilities    channel.Capabilities `json:"capabilities"`
	WindowOpen      bool                 `json:"windowOpen"`
	WindowExpiresAt *time.Time           `json:"windowExpiresAt"`
}

// ConversationTemplateView e o modelo aprovado oferecido no composer (somente APPROVED).
type ConversationTemplateView struct {
	Name       string `json:"name"`
	Language   string `json:"language"`
	Category   string `json:"category"`
	Body       string `json:"body"`
	Parameters int    `json:"parameters"`
}

// SetRegistry liga o registry de providers (capacidades por numero). Opcional: sem ele o
// estado devolve capacidades vazias.
func (s *SendService) SetRegistry(registry *channel.Registry) { s.registry = registry }

func (s *SendService) ChannelState(ctx context.Context, accountID string, principal auth.Principal, conversationID string) (ConversationChannelState, error) {
	if err := s.scope.requirePermission(ctx, accountID, principal, "omnichannel.conversations.view"); err != nil {
		return ConversationChannelState{}, err
	}
	if _, err := s.resolveConversationForSend(ctx, accountID, principal.UserID, conversationID); err != nil {
		return ConversationChannelState{}, err
	}
	var out ConversationChannelState
	provider, expiresAt, err := s.store.ConversationChannelWindow(ctx, accountID, conversationID)
	if err != nil {
		return ConversationChannelState{}, translate(err)
	}
	out.Provider, out.WindowExpiresAt = provider, expiresAt
	if s.registry != nil && out.Provider != "" {
		if provider, perr := s.registry.Get(out.Provider); perr == nil {
			out.Capabilities = provider.Capabilities()
		}
	}
	out.WindowOpen = !out.Capabilities.Requires24hWindow ||
		(out.WindowExpiresAt != nil && out.WindowExpiresAt.After(time.Now()))
	return out, nil
}

// ConversationTemplates lista os modelos APROVADOS do numero da conversa para quem pode
// responder. A sincronizacao com a Meta continua restrita a quem gerencia o numero.
func (s *SendService) ConversationTemplates(ctx context.Context, accountID string, principal auth.Principal, conversationID string) ([]ConversationTemplateView, error) {
	if err := s.scope.requirePermission(ctx, accountID, principal, "omnichannel.conversations.reply"); err != nil {
		return nil, err
	}
	row, err := s.resolveConversationForSend(ctx, accountID, principal.UserID, conversationID)
	if err != nil {
		return nil, err
	}
	out := make([]ConversationTemplateView, 0)
	if row.InstanceID == nil || strings.TrimSpace(*row.InstanceID) == "" {
		return out, nil
	}
	items, err := s.store.ListWhatsAppTemplates(ctx, accountID, *row.InstanceID)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.Status != "APPROVED" {
			continue
		}
		body, params := templateBody(item.Components)
		out = append(out, ConversationTemplateView{Name: item.Name, Language: item.Language,
			Category: item.Category, Body: body, Parameters: params})
	}
	return out, nil
}
