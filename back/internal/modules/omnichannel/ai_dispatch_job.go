package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/jobs"
)

// AIDispatchJobKind is the durable worker job for the Omnichannel AI brain.
// The payload contains identifiers only; prompt, credentials and provider data stay in PostgreSQL.
const AIDispatchJobKind = "omnichannel.ai_dispatch"

type aiDispatchJobPayload struct {
	DispatchID string `json:"dispatchId"`
	Generation int64  `json:"generation"`
}

type aiDispatchHandler struct {
	store  *Store
	ai     *AIService
	domain *Service
	send   *SendService
	logger *slog.Logger
}

func newAIDispatchHandler(
	store *Store,
	ai *AIService,
	domain *Service,
	send *SendService,
	logger *slog.Logger,
) jobs.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return aiDispatchHandler{
		store: store, ai: ai, domain: domain, send: send, logger: logger,
	}
}

func (h aiDispatchHandler) Handle(ctx context.Context, job jobs.Job) error {
	var p aiDispatchJobPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || strings.TrimSpace(p.DispatchID) == "" || p.Generation < 0 {
		return &jobs.StatusError{StatusCode: 422, Unrecoverable: true, Err: errors.New("omnichannel: invalid ai dispatch payload")}
	}

	dispatch, err := h.store.GetAIDispatch(ctx, job.AccountID, p.DispatchID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if dispatch.Status == AIDispatchCompleted {
		return nil
	}
	if dispatch.Status == AIDispatchCancelled || dispatch.Status == AIDispatchFailed {
		if dispatch.Status == AIDispatchCancelled && dispatch.LastError == "history_reset" {
			return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
		}
		if dispatch.Status == AIDispatchCancelled &&
			dispatch.LastError == "superseded_by_inbound" {
			return nil
		}
		return h.failOpenToHuman(ctx, job.AccountID, dispatch.ConversationID)
	}
	if dispatch.Generation != p.Generation {
		// A newer inbound message superseded this generation. The newer job owns execution.
		return nil
	}
	conv, err := h.store.ConvTriageContext(ctx, job.AccountID, dispatch.ConversationID)
	if err != nil {
		return err
	}
	if !conv.Found || isWhatsAppGroupExternalID(conv.ExternalID) {
		_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "group_or_missing_conversation")
		return nil
	}
	if conv.AIGeneration != dispatch.Generation {
		_, _ = h.store.CancelAIDispatch(
			ctx, job.AccountID, p.DispatchID, "superseded_by_inbound",
		)
		return nil
	}
	rollout, err := h.store.EvaluateAIRollout(ctx, job.AccountID, dispatch.ConversationID)
	if err != nil {
		return err
	}
	if !rollout.RunAI {
		_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "rollout_"+rollout.Mode)
		return h.failOpenToHuman(ctx, job.AccountID, dispatch.ConversationID)
	}
	agent, enabled, err := h.store.ActiveAgentForInstance(ctx, job.AccountID, deref(conv.InstanceID))
	if err != nil {
		return err
	}
	if !enabled || agent.ActiveVersionID == nil || *agent.ActiveVersionID != dispatch.AgentVersionID {
		_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "automation_disabled")
		return h.failOpenToHuman(ctx, job.AccountID, dispatch.ConversationID)
	}
	if h.domain == nil {
		return &jobs.StatusError{
			StatusCode: 503,
			Err:        errors.New("omnichannel: ai domain service unavailable"),
		}
	}
	if len(dispatch.MessageIDs) == 0 || h.ai == nil {
		_, _ = h.store.FailAIDispatch(ctx, job.AccountID, p.DispatchID, "executor_unavailable")
		return h.failOpenToHuman(ctx, job.AccountID, dispatch.ConversationID)
	}
	if wait, waitErr := h.store.MediaFollowUpWait(ctx, dispatch, time.Now()); waitErr != nil {
		return waitErr
	} else if wait > 0 {
		// Foto/arquivo sem texto: da tempo da pessoa explicar (audio ou texto) antes de responder.
		return h.store.DeferAIDispatchForMedia(ctx, dispatch, wait+time.Second)
	}
	if shouldWaitForMedia(dispatch, time.Now()) {
		pending, mediaErr := h.store.MediaPendingForMessages(ctx, job.AccountID, dispatch.MessageIDs)
		if mediaErr != nil {
			return mediaErr
		}
		if pending {
			// Audio/foto/arquivo ainda sendo lido: responde quando a leitura chegar.
			return h.store.DeferAIDispatchForMedia(ctx, dispatch, aiMediaWaitStep)
		}
	}
	started, err := h.store.StartAIDispatch(ctx, job.AccountID, p.DispatchID, p.Generation)
	if err != nil {
		return err
	}
	if !started && job.Attempts > 1 {
		// The generic outbox monitor only retries a job that was left
		// processing after a worker crash. Recover the paired dispatch row too;
		// normal handler failures already requeue it before returning.
		recovered, recoverErr := h.store.RequeueAIDispatch(
			ctx, job.AccountID, p.DispatchID, "worker_retry_recovery",
		)
		if recoverErr != nil {
			return recoverErr
		}
		if recovered {
			started, err = h.store.StartAIDispatch(
				ctx, job.AccountID, p.DispatchID, p.Generation,
			)
			if err != nil {
				return err
			}
		}
	}
	if !started {
		return nil
	}
	allowed, err := h.store.AIDispatchExternalEffectAllowed(ctx, job.AccountID, p.DispatchID, p.Generation)
	if err != nil {
		return err
	}
	if !allowed {
		return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
	}

	operatorForcedReply := isOperatorReplyDispatch(dispatch)
	messageID := dispatch.MessageIDs[len(dispatch.MessageIDs)-1]
	result, err := h.ai.Dispatch(ctx, TriageInput{
		AccountID: job.AccountID, ConversationID: dispatch.ConversationID,
		MessageID: messageID, DispatchID: p.DispatchID, ForceReply: operatorForcedReply,
	})
	if err != nil {
		if errors.Is(err, ErrHistoryResetInvalidated) {
			return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
		}
		if isTerminalJobError(err, job) {
			_, _ = h.store.FailAIDispatch(ctx, job.AccountID, p.DispatchID, "dispatch_terminal_error")
			return h.failOpenToHuman(ctx, job.AccountID, dispatch.ConversationID)
		}
		_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "dispatch_infra_error")
		return err
	}
	latest, err := h.store.GetAIDispatch(ctx, job.AccountID, p.DispatchID)
	if err != nil {
		return err
	}
	if latest.Status == AIDispatchCancelled && latest.LastError == "history_reset" {
		return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
	}
	if latest.Generation != p.Generation || latest.Status == AIDispatchCancelled {
		// A message arrived while the model was running. Release the row so the newer
		// outbox generation can execute after this FIFO job settles.
		_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "superseded_generation")
		return nil
	}
	rollout, err = h.store.EvaluateAIRollout(ctx, job.AccountID, dispatch.ConversationID)
	if err != nil {
		return err
	}
	if !rollout.RunAI {
		_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "rollout_"+rollout.Mode)
		return h.failOpenToHuman(ctx, job.AccountID, dispatch.ConversationID)
	}
	if !rollout.AutoSend {
		if rollout.Mode == RolloutModeAssist && result.Outcome == dispatchTriaged &&
			strings.TrimSpace(result.Output.ReplyDraft) != "" {
			_, saved, saveErr := h.store.CompleteAIDispatchWithReplyDraft(
				ctx, job.AccountID, p.DispatchID, p.Generation,
				result.RunID, result.Output.ReplyDraft,
			)
			if saveErr != nil {
				return saveErr
			}
			if saved {
				if h.send != nil {
					h.send.publishAIReplyDraftChanged(ctx, job.AccountID)
				}
				return nil
			}
		}
		return h.complete(ctx, job.AccountID, p.DispatchID, p.Generation, result.RunID)
	}

	if result.Outcome == dispatchBlocked {
		_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "conversation_not_ai_active")
		return nil
	}
	if result.Outcome == dispatchNoReply {
		return h.complete(ctx, job.AccountID, p.DispatchID, p.Generation, result.RunID)
	}
	// The operator command is a one-reply policy override. Technical gates were
	// already enforced by Dispatch and the output still needs a valid reply.
	if operatorForcedReply {
		result = applyOperatorForcedReply(result)
	}
	if result.Outcome == dispatchTriaged && result.Output.NeedsHuman {
		return h.handoff(ctx, job.AccountID, dispatch, p, result,
			normalizeAIHandoffReason(result.Output.HandoffReason, result.Output.HumanRequested))
	}
	if result.Outcome == dispatchTriaged && result.Output.CloseRequested {
		closeRequest := AutoCloseRequest{
			Proposal: AutoCloseProposal{
				Requested: true, Confidence: result.Output.Confidence,
				HumanRequested: result.Output.HumanRequested, SensitiveTopic: result.Output.SensitiveTopic,
				Reason: result.Output.CloseReason,
			},
			AIRunID: result.RunID, IdempotencyKey: "ai-close:" + p.DispatchID + ":" + fmt.Sprint(p.Generation),
			CapturedGeneration: p.Generation, FinalReply: result.Output.ReplyDraft,
			ReplyIdempotencyKey: "ai-reply:" + firstNonEmpty(result.RunID, messageID),
		}
		decision, closeErr := h.domain.SystemTryAutoClose(
			ctx, job.AccountID, dispatch.ConversationID, closeRequest,
		)
		if closeErr != nil {
			if errors.Is(closeErr, ErrAILeaseInvalid) || errors.Is(closeErr, ErrConflict) || errors.Is(closeErr, ErrNotFound) {
				_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "conversation_state_changed")
				return nil
			}
			_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "auto_close_error")
			return closeErr
		}
		if decision.Accepted {
			if h.send != nil {
				h.send.PublishAIAutoCloseResult(ctx, job.AccountID, dispatch.ConversationID, decision)
			}
			return nil
		}
		// During the pilot a blocked close fails safe to a human. The persisted
		// evaluation explains which configurable gate blocked it.
		return h.handoff(ctx, job.AccountID, dispatch, p, result,
			normalizeAIHandoffReason(firstNonEmpty(result.Output.HandoffReason, result.Output.CloseReason), result.Output.HumanRequested))
	}
	if result.Outcome == dispatchTriaged && strings.TrimSpace(result.Output.ReplyDraft) != "" && h.send != nil {
		moderated, moderationErr := h.store.IsInstagramModeratedMessage(ctx, job.AccountID, messageID)
		if moderationErr != nil && !errors.Is(moderationErr, ErrNotFound) {
			_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "moderation_lookup_error")
			return moderationErr
		}
		if moderated {
			if err := h.store.SaveInstagramAIDraft(ctx, job.AccountID, messageID, result.Output.ReplyDraft); err != nil {
				_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "moderation_draft_error")
				return err
			}
		} else if err := h.send.SendAIMessages(ctx, job.AccountID, dispatch.ConversationID, replyPartsOf(result.Output), result.RunID, messageID, result.AIGeneration); err != nil {
			if errors.Is(err, ErrAILeaseInvalid) {
				_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "conversation_takeover")
				return nil
			}
			_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "reply_enqueue_error")
			return err
		}
		if !moderated && len(result.Output.ReplyMedia) > 0 {
			// Foto/ficha do produto depois do texto. Falha aqui nao desfaz a resposta.
			if err := h.send.SendAIAttachments(ctx, job.AccountID, dispatch.ConversationID, result.Output.ReplyMedia, result.RunID, messageID, result.AIGeneration); err != nil && !errors.Is(err, ErrAILeaseInvalid) {
				h.logger.Warn("omnichannel_ai_attachment_failed", "account_id", job.AccountID, "error", err.Error())
			}
		}
		if !moderated && !result.Output.NeedsHuman && result.Output.SilenceAfter > 0 {
			// Livro de regras: responde e espera; sem resposta, a IA decide se retoma.
			if err := h.store.ScheduleAINudge(ctx, job.AccountID, dispatch.ConversationID, result.AIGeneration, 1, result.Output.SilenceAfter); err != nil {
				h.logger.Warn("omnichannel_ai_nudge_schedule_failed", "account_id", job.AccountID, "error", err.Error())
			}
		}
		if !result.Output.NeedsHuman {
			return h.complete(ctx, job.AccountID, p.DispatchID, p.Generation, result.RunID)
		}
	}
	if result.Outcome != dispatchTriaged {
		return h.handoff(ctx, job.AccountID, dispatch, p, result, handoffReasonForResult(result))
	}

	event := triageEventFor(result.Outcome)
	state, err := h.domain.SystemTransition(ctx, job.AccountID, dispatch.ConversationID, event, TransitionPayload{})
	if err != nil {
		if errors.Is(err, ErrAILeaseInvalid) || errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) {
			_, _ = h.store.CancelAIDispatch(ctx, job.AccountID, p.DispatchID, "conversation_state_changed")
			return nil
		}
		_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "transition_error")
		return err
	}
	if state == StateRouting {
		if _, err := h.domain.SystemRoute(ctx, job.AccountID, dispatch.ConversationID); err != nil {
			_, _ = h.store.RequeueAIDispatch(ctx, job.AccountID, p.DispatchID, "routing_error")
			return err
		}
	}
	return h.complete(ctx, job.AccountID, p.DispatchID, p.Generation, result.RunID)
}

func (h aiDispatchHandler) failOpenToHuman(
	ctx context.Context,
	accountID string,
	conversationID string,
) error {
	if h.domain == nil {
		return &jobs.StatusError{
			StatusCode: 503,
			Err:        errors.New("omnichannel: ai domain service unavailable"),
		}
	}
	state, err := h.domain.SystemTransition(
		ctx,
		accountID,
		conversationID,
		EventAITriageFailed,
		TransitionPayload{},
	)
	if err != nil {
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidTransition) {
			return nil
		}
		return err
	}
	if state != StateRouting {
		return nil
	}
	_, err = h.domain.SystemRoute(ctx, accountID, conversationID)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidTransition) {
		return nil
	}
	return err
}

func (h aiDispatchHandler) handoff(
	ctx context.Context,
	accountID string,
	dispatch AIDispatchRecord,
	p aiDispatchJobPayload,
	result DispatchResult,
	reason string,
) error {
	fields, err := json.Marshal(result.Output.ExtractedFields)
	if err != nil || len(fields) == 0 || string(fields) == "null" {
		fields = json.RawMessage(`{}`)
	}
	summary := strings.TrimSpace(firstNonEmpty(result.Output.HandoffSummary, result.Output.CloseReason))
	if summary == "" {
		summary = defaultAIHandoffSummary(reason)
	}
	notice := strings.TrimSpace(result.Output.ReplyDraft)
	if notice == "" {
		notice = defaultAIHandoffCustomerNotice(reason)
	}
	request := HandoffRequest{
		ReasonCode: reason, Summary: summary, CollectedFields: fields,
		IdempotencyKey: "ai-handoff:" + p.DispatchID + ":" + fmt.Sprint(p.Generation),
		CustomerNotice: notice, AIRunID: result.RunID, CapturedGeneration: p.Generation,
		NoticeIdempotencyKey: "ai-handoff-notice:" + p.DispatchID + ":" + fmt.Sprint(p.Generation),
	}
	handoff, err := h.domain.SystemRequestHandoff(ctx, accountID, dispatch.ConversationID, request)
	if err == nil {
		if h.send != nil {
			h.send.PublishAIHandoffResult(ctx, accountID, dispatch.ConversationID, handoff)
		}
		return nil
	}
	if errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrAILeaseInvalid) {
		_, _ = h.store.CancelAIDispatch(ctx, accountID, p.DispatchID, "conversation_state_changed")
		return nil
	}
	_, _ = h.store.RequeueAIDispatch(ctx, accountID, p.DispatchID, "handoff_error")
	return err
}

func defaultAIHandoffCustomerNotice(reason string) string {
	if reason == HandoffReasonError || reason == HandoffReasonToolFailed {
		return "Tive uma dificuldade técnica e não consegui concluir isso agora. Vou chamar um atendente para continuar com você."
	}
	return "Não consegui concluir isso com segurança. Vou chamar um atendente para continuar com você."
}

func defaultAIHandoffSummary(reason string) string {
	switch reason {
	case HandoffReasonModel:
		return "A IA solicitou apoio humano antes de continuar."
	case HandoffReasonLowConfidence:
		return "A IA interrompeu o atendimento por baixa confianca."
	case HandoffReasonMaxTurns:
		return "A IA atingiu o maximo de respostas automaticas configurado para esta conversa."
	case HandoffReasonError:
		return "A IA interrompeu o atendimento por uma falha tecnica."
	default:
		return "Atendimento transferido pela automacao."
	}
}

func handoffReasonForResult(result DispatchResult) string {
	if validHandoffReason(result.ReasonCode) {
		return result.ReasonCode
	}
	switch result.Outcome {
	case dispatchLimitExceeded:
		return HandoffReasonPolicy
	case dispatchProviderError, dispatchSchemaInvalid:
		return HandoffReasonError
	default:
		return HandoffReasonPolicy
	}
}

func applyOperatorForcedReply(result DispatchResult) DispatchResult {
	if result.Outcome != dispatchTriaged || strings.TrimSpace(result.Output.ReplyDraft) == "" {
		return result
	}
	result.Output.NeedsHuman = false
	result.Output.HandoffReason = ""
	result.Output.HandoffSummary = ""
	result.Output.CloseRequested = false
	result.Output.CloseReason = ""
	return result
}

func (h aiDispatchHandler) complete(ctx context.Context, accountID, dispatchID string, generation int64, runID string) error {
	var run *string
	if strings.TrimSpace(runID) != "" {
		run = &runID
	}
	completed, err := h.store.CompleteAIDispatch(ctx, accountID, dispatchID, generation, run)
	if err != nil {
		return err
	}
	if !completed {
		h.logger.Info("omnichannel_ai_dispatch_stale_completion", "account_id", accountID, "dispatch_id", dispatchID)
	}
	return nil
}

var _ jobs.Handler = aiDispatchHandler{}

// replyPartsOf: as mensagens curtas do livro de regras, ou a resposta inteira numa so.
func replyPartsOf(out TriageOutput) []string {
	if len(out.ReplyParts) > 0 {
		return out.ReplyParts
	}
	return []string{out.ReplyDraft}
}
