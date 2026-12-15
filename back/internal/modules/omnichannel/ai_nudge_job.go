package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/jobs"
)

// Retomada depois do silencio (livro de regras, 2026-12-15, pedido do usuario): a IA responde
// o que a pessoa perguntou e espera. Se a pessoa ficar `silence.seconds` sem responder, este
// job chama a IA de novo, que decide se manda UMA mensagem curta para retomar ou se continua
// esperando (acao aguardar). Desligado por padrao no livro.
//
// Travas (nada sai fora de hora):
//   - a geracao da IA na conversa precisa ser a mesma do agendamento: qualquer mensagem nova
//     da pessoa, takeover humano ou reset muda a geracao e o job vira no-op;
//   - a ultima mensagem visivel da conversa precisa ser da IA;
//   - o rollout precisa permitir envio automatico;
//   - a retomada nunca passa para humano nem encerra: so responde ou espera;
//   - o envio usa CreateAIOutboundMessage, que confere estado e geracao na mesma transacao.

const AINudgeJobKind = "omnichannel.ai_nudge"

type aiNudgePayload struct {
	ConversationID string `json:"conversationId"`
	Generation     int64  `json:"generation"`
	Step           int    `json:"step"`
	Seconds        int    `json:"seconds"`
}

type aiNudgeHandler struct {
	store  *Store
	ai     *AIService
	send   *SendService
	logger *slog.Logger
}

func newAINudgeHandler(store *Store, ai *AIService, send *SendService, logger *slog.Logger) jobs.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return aiNudgeHandler{store: store, ai: ai, send: send, logger: logger}
}

func (h aiNudgeHandler) Handle(ctx context.Context, job jobs.Job) error {
	var p aiNudgePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || strings.TrimSpace(p.ConversationID) == "" || p.Step < 1 {
		return &jobs.StatusError{StatusCode: 422, Unrecoverable: true, Err: errors.New("omnichannel: invalid ai nudge payload")}
	}
	if h.ai == nil || h.send == nil {
		return nil
	}
	conv, err := h.store.ConvTriageContext(ctx, job.AccountID, p.ConversationID)
	if err != nil {
		return err
	}
	if !conv.Found || conv.State != string(StateAIActive) || conv.AIGeneration != p.Generation {
		return nil
	}
	lastIsAI, err := h.store.LastVisibleMessageIsAI(ctx, job.AccountID, p.ConversationID)
	if err != nil || !lastIsAI {
		return err
	}
	rollout, err := h.store.EvaluateAIRollout(ctx, job.AccountID, p.ConversationID)
	if err != nil {
		return err
	}
	if !rollout.RunAI || !rollout.AutoSend {
		return nil
	}
	result, err := h.ai.Dispatch(ctx, TriageInput{AccountID: job.AccountID, ConversationID: p.ConversationID, Silence: p.Seconds})
	if err != nil {
		return err
	}
	out := result.Output
	if result.Outcome != dispatchTriaged || out.NeedsHuman || out.CloseRequested || len(out.ReplyParts) == 0 {
		return nil
	}
	if err := h.send.SendAIMessages(ctx, job.AccountID, p.ConversationID, out.ReplyParts, result.RunID, "", p.Generation); err != nil {
		if errors.Is(err, ErrAILeaseInvalid) {
			return nil
		}
		return err
	}
	if len(out.ReplyMedia) > 0 {
		if err := h.send.SendAIAttachments(ctx, job.AccountID, p.ConversationID, out.ReplyMedia, result.RunID, "", p.Generation); err != nil && !errors.Is(err, ErrAILeaseInvalid) {
			h.logger.Warn("omnichannel_ai_attachment_failed", "account_id", job.AccountID, "error", err.Error())
		}
	}
	if p.Step < out.SilenceMaxNudges && out.SilenceAfter > 0 {
		return h.store.ScheduleAINudge(ctx, job.AccountID, p.ConversationID, p.Generation, p.Step+1, out.SilenceAfter)
	}
	return nil
}

// ScheduleAINudge agenda a retomada. Fila propria por conversa (nao segura o outbound) e
// chave idempotente por geracao e passo: repetir o agendamento nao duplica.
func (s *Store) ScheduleAINudge(ctx context.Context, accountID, conversationID string, generation int64, step, seconds int) error {
	if seconds <= 0 {
		return nil
	}
	payload, err := json.Marshal(aiNudgePayload{ConversationID: conversationID, Generation: generation, Step: step, Seconds: seconds})
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `insert into messaging.outbox
		(account_id, ordering_key, idempotency_key, kind, payload, max_attempts, run_after)
		values ($1::uuid, $2, $3, $4, $5::jsonb, 3, $6)
		on conflict (account_id, idempotency_key) do nothing`,
		accountID, "ai-nudge:"+conversationID,
		fmt.Sprintf("ai-nudge:%s:%d:%d", conversationID, generation, step),
		AINudgeJobKind, payload, time.Now().Add(time.Duration(seconds)*time.Second))
	return err
}

// LastVisibleMessageIsAI diz se a ultima mensagem visivel da conversa saiu da IA.
func (s *Store) LastVisibleMessageIsAI(ctx context.Context, accountID, conversationID string) (bool, error) {
	var direction, origin string
	err := s.pool.QueryRow(ctx, `select message.direction, coalesce(message.origin, '')
		from messaging.messages message
		join messaging.conversations conversation
		  on conversation.account_id = message.account_id and conversation.id = message.conversation_id
		where message.account_id = $1::uuid and message.conversation_id = $2::uuid`+
		s.historyVisibleMessagePredicate("message", "conversation")+`
		order by message.created_at desc, message.id desc limit 1`, accountID, conversationID).Scan(&direction, &origin)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return direction == "OUTBOUND" && origin == "ai", nil
}
