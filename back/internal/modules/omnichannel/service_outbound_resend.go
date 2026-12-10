package omnichannel

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

// ResendFailedMessage devolve ao outbox uma mensagem humana que falhou de vez (o "toque para
// reenviar" do WhatsApp). A midia ja esta gravada no servidor: o arquivo nao sobe de novo.
// Escopo e permissao sao os mesmos do envio; mensagem fora do escopo, de outra conversa, nao
// FAILED ou nao humana responde 404.
func (s *SendService) ResendFailedMessage(ctx context.Context, accountID string, principal auth.Principal, conversationID, messageID string) (MessageView, error) {
	if err := s.scope.requirePermission(ctx, accountID, principal, "omnichannel.conversations.reply"); err != nil {
		return MessageView{}, err
	}
	if _, err := s.resolveConversationForSend(ctx, accountID, principal.UserID, conversationID); err != nil {
		return MessageView{}, err
	}
	view, err := s.store.RequeueFailedOutbound(ctx, accountID, conversationID, messageID, deriveIdempotencyKey())
	if err != nil {
		return MessageView{}, translate(err)
	}
	s.publishMessageUpdated(ctx, accountID, view.ID, view.Status, "")
	s.audit(ctx, accountID, principal.UserID, conversationID, view.ID, "MESSAGE_OUTBOUND_REQUEUED")
	return view, nil
}

// RequeueFailedOutbound volta a mensagem para PENDING e cria um job novo no outbox na mesma
// transacao. O `status = 'FAILED'` no update torna o reenvio idempotente: dois cliques
// simultaneos geram um unico job (o segundo nao acha a linha => ErrNoRows => 404).
func (s *Store) RequeueFailedOutbound(ctx context.Context, accountID, conversationID, messageID, idempotencyKey string) (MessageView, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MessageView{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var requeuedID string
	if err := tx.QueryRow(ctx, `update messaging.messages
		set status = 'PENDING', provider_error_code = '', provider_status_at = null, updated_at = now()
		where account_id = $1::uuid and conversation_id = $2::uuid and id = $3::uuid
		  and direction = 'OUTBOUND' and status = 'FAILED' and origin = 'human'
		returning id::text`, accountID, conversationID, messageID).Scan(&requeuedID); err != nil {
		return MessageView{}, err
	}
	payload, err := json.Marshal(outboundJobPayload{MessageID: requeuedID, ConversationID: conversationID})
	if err != nil {
		return MessageView{}, err
	}
	if _, err := tx.Exec(ctx, `insert into messaging.outbox
		(account_id, ordering_key, idempotency_key, kind, payload, max_attempts)
		values ($1::uuid, $2::text, $3, $4, $5::jsonb, 5)`, accountID,
		conversationID, idempotencyKey, OutboundJobKind, string(payload)); err != nil {
		return MessageView{}, err
	}
	view, err := scanMessage(tx.QueryRow(ctx, `select `+messageColsNoReply+` from messaging.messages m
		where m.account_id = $1::uuid and m.id = $2::uuid`, accountID, requeuedID))
	if err != nil {
		return MessageView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return MessageView{}, err
	}
	return view, nil
}

func handleResendMessage(svc *SendService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, principal, ok := sendPrincipalScope(w, r)
		if !ok {
			return
		}
		view, err := svc.ResendFailedMessage(r.Context(), accountID, principal,
			r.PathValue("cid"), r.PathValue("mid"))
		if err != nil {
			writeSendError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusAccepted, view)
	}
}
