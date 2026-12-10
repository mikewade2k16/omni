package omnichannel

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Projecao do realtime por usuario (docs/omnichannel/REALTIME_POR_USUARIO.md).
//
// O transporte (modulo realtime) nunca decide visibilidade: ele pede aqui, para cada
// assinante, a MESMA leitura que o REST faz (VisibilityScope + GetVisible*). Assim a regra de
// acesso tem uma fonte so e o WS nunca entrega o que o REST esconderia.

// RealtimeChangeTarget sao os dados da mudanca resolvidos UMA vez por evento (nao por
// assinante): a conversa, a instancia e o canal. Servem so para descartar em memoria quem
// nao pode ver; a decisao final continua sendo a consulta visivel por usuario.
type RealtimeChangeTarget struct {
	ConversationID   string
	InstanceScopeKey string
	Channel          string
}

// RealtimeVisibility resolve o escopo de leitura do usuario. ok=false quando ele nao pode
// ver conversas (sem membership/permissao): o assinante nao recebe nada.
func (s *Service) RealtimeVisibility(ctx context.Context, accountID, userID string) (VisibilityScope, bool, error) {
	visibility, err := s.resolveConversationVisibility(ctx, accountID, userID,
		"omnichannel.conversations.view", InstanceGrantView)
	if errors.Is(err, ErrForbidden) || errors.Is(err, ErrNotFound) {
		return VisibilityScope{}, false, nil
	}
	if err != nil {
		return VisibilityScope{}, false, err
	}
	return visibility, true, nil
}

// RealtimeResolveTarget descobre conversa/instancia/canal de uma mudanca. conversationID
// pode vir vazio (ACK de status so traz a mensagem). found=false: nada a entregar.
func (s *Service) RealtimeResolveTarget(ctx context.Context, accountID, conversationID, messageID string) (RealtimeChangeTarget, bool, error) {
	conversationID = strings.TrimSpace(conversationID)
	messageID = strings.TrimSpace(messageID)
	var target RealtimeChangeTarget
	var err error
	if conversationID == "" && messageID != "" {
		err = s.store.pool.QueryRow(ctx, `select c.id::text, c.instance_scope_key, c.channel
			from messaging.messages m
			join messaging.conversations c on c.account_id=m.account_id and c.id=m.conversation_id
			where m.account_id=$1::uuid and m.id=$2::uuid`, accountID, messageID).
			Scan(&target.ConversationID, &target.InstanceScopeKey, &target.Channel)
	} else {
		err = s.store.pool.QueryRow(ctx, `select c.id::text, c.instance_scope_key, c.channel
			from messaging.conversations c where c.account_id=$1::uuid and c.id=$2::uuid`,
			accountID, conversationID).Scan(&target.ConversationID, &target.InstanceScopeKey, &target.Channel)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return RealtimeChangeTarget{}, false, nil
	}
	if err != nil {
		return RealtimeChangeTarget{}, false, err
	}
	return target, true, nil
}

// RealtimeMayInclude e o pre-filtro em memoria. Conversa de WhatsApp so pode ser vista por
// quem alcanca a instancia (mesmo predicado de appendConversationVisibility). Devolver true
// nao autoriza nada: so significa "vale consultar".
func RealtimeMayInclude(visibility VisibilityScope, target RealtimeChangeTarget) bool {
	if target.Channel != "WHATSAPP" {
		return true
	}
	for _, key := range visibility.InstanceScopeKeys {
		if key == target.InstanceScopeKey {
			return true
		}
	}
	return false
}

// RealtimeProjectConversation devolve a conversa como o inbox do usuario a ve, ou nil se
// ele nao a ve. Mesma view do REST, com mediaUrl data: removido.
func (s *Service) RealtimeProjectConversation(ctx context.Context, accountID string, visibility VisibilityScope, conversationID string) (*ConversationView, error) {
	row, err := s.store.GetVisibleConversation(ctx, accountID, visibility, conversationID)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	view, err := conversationView(row)
	if err != nil {
		return nil, err
	}
	if view.LastMessage != nil && view.LastMessage.MediaURL != nil {
		if clean := sanitizeMediaURLForRealtime(*view.LastMessage.MediaURL); clean == "" {
			view.LastMessage.MediaURL = nil
		}
	}
	return &view, nil
}

// RealtimeProjectMessage devolve a mensagem como o historico do usuario a ve (inclui
// "apagar para mim" e corte de historico), ou nil.
func (s *Service) RealtimeProjectMessage(ctx context.Context, accountID string, visibility VisibilityScope, conversationID, messageID string) (*MessageView, error) {
	message, err := s.store.GetVisibleMessage(ctx, accountID, conversationID, messageID, visibility)
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if message.MediaURL != nil {
		if clean := sanitizeMediaURLForRealtime(*message.MediaURL); clean == "" {
			message.MediaURL = nil
		}
	}
	return &message, nil
}
