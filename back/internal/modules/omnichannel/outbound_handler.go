package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/jobs"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// Handler do job de envio (spec F6 §2). Consumido pelo WORKER da F3 (platform/jobs): resolve
// a instancia/credencial, chama channel.Provider.SendMessage, transiciona SENT/FAILED e publica
// message.updated. NAO reimplementa fila — o claim/retry/dead-letter/FIFO sao do engine.
//
// Erro devolvido ao engine e CLASSIFICADO por jobs.Classify: transitorio/429/5xx reagenda com
// backoff (mensagem segue PENDING), 401/403/404/405/400/422 e esgotamento vao a dead-letter.
// Quando a falha e TERMINAL, o handler marca a mensagem FAILED + audita ANTES de devolver o erro
// (o engine so conhece o outbox, nao messaging.messages). Idempotente: um re-run sobre uma
// mensagem ja SENT nao reenvia.

// outboundStore e a fatia de persistencia que o handler consome (interface pequena — DI e
// testabilidade). *Store satisfaz.
type outboundStore interface {
	DispatchOutbound(ctx context.Context, accountID, messageID string,
		send func(outboundSendData) (string, error)) (outboundDispatchResult, error)
	MarkMessageFailed(ctx context.Context, accountID, messageID, errorCode string) (time.Time, error)
	InsertAudit(ctx context.Context, accountID, actorUserID, conversationID, messageID, eventType string, payload json.RawMessage) error
}

// OutboundHandler implementa jobs.Handler para o kind OutboundJobKind.
type OutboundHandler struct {
	store     outboundStore
	registry  *channel.Registry
	secretBox *secretbox.Box
	publisher Publisher
	logger    *slog.Logger
	// mediaBaseURL e a base interna da API alcancavel pelo provider (OMNI_INTERNAL_API_BASE_URL).
	// Com ela, midia em disco vai ao provider como URL assinada (outbound_media_gateway.go).
	mediaBaseURL string
}

// WithMediaBaseURL liga a entrega de midia por URL interna assinada.
func (h *OutboundHandler) WithMediaBaseURL(baseURL string) *OutboundHandler {
	h.mediaBaseURL = strings.TrimSpace(baseURL)
	return h
}

// NewOutboundHandler monta o handler. publisher nil => no-op; secretBox nil => sem credencial
// decifrada (o mock nao precisa). Registrar no worker: w.Register(OutboundJobKind, handler).
func NewOutboundHandler(store outboundStore, registry *channel.Registry, box *secretbox.Box, publisher Publisher, logger *slog.Logger) *OutboundHandler {
	if publisher == nil {
		publisher = noopPublisher{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &OutboundHandler{store: store, registry: registry, secretBox: box, publisher: publisher, logger: logger}
}

// Handle processa um job de envio. Devolve nil quando nao ha o que fazer (mensagem sumiu ou ja
// SENT) ou quando o envio deu certo; devolve erro para o engine reagendar/dead-letter.
func (h *OutboundHandler) Handle(ctx context.Context, job jobs.Job) error {
	var p outboundJobPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil || strings.TrimSpace(p.MessageID) == "" {
		// Payload malformado: reprocessar nao resolve. Dead-letter direto.
		return &jobs.StatusError{Unrecoverable: true, Err: errors.New("outbound: payload invalido")}
	}

	result, sendErr := h.store.DispatchOutbound(ctx, job.AccountID, p.MessageID,
		func(data outboundSendData) (string, error) {
			return h.dispatch(ctx, job.AccountID, data)
		})
	if sendErr == nil {
		if result.Dispatched {
			h.publishUpdated(ctx, job.AccountID, result.MessageID, result.Status,
				result.ExternalMessageID, result.UpdatedAt)
			auditEvent := "MESSAGE_OUTBOUND_SENT"
			if result.Status == "FAILED" {
				auditEvent = "MESSAGE_OUTBOUND_FAILED"
			}
			if aErr := h.store.InsertAudit(ctx, job.AccountID, "", result.ConversationID,
				result.MessageID, auditEvent, nil); aErr != nil {
				h.logger.Error("omnichannel_outbound_audit", "account_id", job.AccountID,
					"event", auditEvent)
			}
		}
		return nil
	}
	if errors.Is(sendErr, ErrAILeaseInvalid) {
		// ApplyTransition ja marcou mensagem/job como cancelados. Devolver unrecoverable impede
		// o worker de sobrescrever o job com done e nao duplica audit/FAILED.
		return &jobs.StatusError{Unrecoverable: true, Err: ErrAILeaseInvalid}
	}
	if errors.Is(sendErr, ErrHistoryResetInvalidated) {
		return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
	}
	if isTerminalJobError(sendErr, job) {
		h.settleFailed(ctx, job.AccountID, result.MessageID, result.ConversationID, failureCode(sendErr))
	}
	return sendErr
}

// failureCode e o codigo curto gravado em provider_error_code quando o envio falha de vez:
// a UI explica o motivo e a observabilidade conta por tipo (token, bloqueio, janela...).
func failureCode(err error) string {
	switch {
	case errors.Is(err, ErrWhatsAppWindowClosed):
		return "window_closed"
	case errors.Is(err, ErrWhatsAppTemplateNotApproved):
		return "template_not_approved"
	case errors.Is(err, errOutboundNoInstance):
		return "no_instance"
	case errors.Is(err, errOutboundNoDestination):
		return "no_destination"
	}
	if code := channel.ErrorProviderCode(err); code != "" {
		return code
	}
	// Falha terminal sem codigo do provider ainda precisa de motivo na tela: FAILED com
	// provider_error_code vazio vira um X mudo no inbox.
	return "send_failed"
}

var (
	errOutboundNoInstance    = errors.New("outbound: instancia ou provider ausente")
	errOutboundNoDestination = errors.New("outbound: destino ausente")
)

// metaStopCodes: a Meta bloqueou/limitou o numero por politica ou spam. Repetir o envio
// piora a reputacao do numero, entao a falha e terminal na primeira tentativa.
var metaStopCodes = map[string]bool{"meta_368": true, "meta_131031": true, "meta_131048": true,
	"meta_131047": true, "meta_131030": true, "meta_190": true}

// providerJobError da ao engine de retry o status HTTP do provider (sem ele, todo erro vira
// "sem status" e repete 4 vezes) e corta de vez os codigos que nao podem ser repetidos.
func providerJobError(err error) error {
	var statusErr *jobs.StatusError
	if err == nil || errors.As(err, &statusErr) {
		return err
	}
	status, ok := channel.ErrorHTTPStatus(err)
	if !ok {
		return err
	}
	return &jobs.StatusError{StatusCode: status, Unrecoverable: metaStopCodes[channel.ErrorProviderCode(err)], Err: err}
}

// dispatch resolve provider + credencial e chama SendMessage; no sucesso marca SENT, publica
// message.updated e audita. Erros de envio/config sobem para a classificacao do engine.
func (h *OutboundHandler) dispatch(ctx context.Context, accountID string, data outboundSendData) (string, error) {
	// Sem instancia resolvida ou sem destino: correcao humana, nao tempo. Grupo e Instagram nao
	// tem telefone: o destino e o id externo da conversa (JID @g.us / IGSID).
	if data.Provider == "" {
		return "", &jobs.StatusError{Unrecoverable: true, Err: errOutboundNoInstance}
	}
	if strings.TrimSpace(deref(data.ToPhone)) == "" && strings.TrimSpace(data.ToExternalID) == "" {
		return "", &jobs.StatusError{Unrecoverable: true, Err: errOutboundNoDestination}
	}
	provider, err := h.registry.Get(data.Provider)
	if err != nil {
		return "", &jobs.StatusError{Unrecoverable: true, Err: errOutboundNoInstance}
	}
	cred, err := h.resolveCredentials(data)
	if err != nil {
		return "", err
	}

	// media_url guarda o endpoint autenticado do painel, que o provider nao consegue chamar.
	// Midia gravada em disco vai como URL interna assinada, valida por poucos minutos.
	mediaURL := deref(data.MediaURL)
	mediaPrivate := false
	if strings.TrimSpace(deref(data.MediaStorageKey)) != "" {
		if signed := outboundMediaURL(h.secretBox, h.mediaBaseURL, accountID, data.MessageID); signed != "" {
			mediaURL, mediaPrivate = signed, true
		}
	}
	result, err := provider.SendMessage(ctx, cred, channel.OutboundMessage{
		InstanceName:      data.InstanceScopeKey,
		ToPhone:           deref(data.ToPhone),
		ToExternalID:      data.ToExternalID,
		MessageType:       data.MessageType,
		Content:           data.Content,
		MediaURL:          mediaURL,
		MediaMimeType:     deref(data.MediaMimeType),
		MediaFileName:     deref(data.MediaFileName),
		MediaCaption:      deref(data.MediaCaption),
		MediaPrivate:      mediaPrivate,
		IdempotencyKey:    data.MessageID, // estavel por mensagem => dedup no provider em re-run
		ConversationExtID: data.ConversationExt,
		Reply: func() *channel.ReplyReference {
			if strings.TrimSpace(deref(data.ReplyExternalID)) == "" {
				return nil
			}
			return &channel.ReplyReference{
				ExternalMessageID: deref(data.ReplyExternalID),
				Content:           deref(data.ReplyContent),
				MessageType:       deref(data.ReplyMessageType),
			}
		}(),
		TemplateName: data.TemplateName, TemplateLanguage: data.TemplateLanguage,
		TemplateParameters: data.TemplateParameters,
	})
	if err != nil {
		return "", providerJobError(err)
	}
	return result.ExternalMessageID, nil
}

// settleFailed marca a mensagem FAILED, publica o minimo e audita — chamado so quando a falha
// e terminal (o engine vai mandar o job para a dead-letter em seguida).
func (h *OutboundHandler) settleFailed(ctx context.Context, accountID, messageID, conversationID, errorCode string) {
	if strings.TrimSpace(messageID) == "" {
		return
	}
	if _, err := h.store.MarkMessageFailed(ctx, accountID, messageID, errorCode); err != nil {
		h.logger.Error("omnichannel_outbound_mark_failed", "account_id", accountID, "message_id", messageID)
		return
	}
	h.publishUpdated(ctx, accountID, messageID, "FAILED", "", time.Now().UTC())
	if err := h.store.InsertAudit(ctx, accountID, "", conversationID, messageID, "MESSAGE_OUTBOUND_FAILED", nil); err != nil {
		h.logger.Error("omnichannel_outbound_audit", "account_id", accountID, "event", "MESSAGE_OUTBOUND_FAILED")
	}
}

// resolveCredentials monta as Credentials de (conta, provider): ciphertext decifrado pelo
// secretbox + provider_config nao-secreto. Sem ciphertext (mock) => Credentials vazio. A chave
// crua NUNCA vai a log (canonico §10).
func (h *OutboundHandler) resolveCredentials(data outboundSendData) (channel.Credentials, error) {
	cred := channel.Credentials{Config: data.CredentialConfig}
	if strings.TrimSpace(data.CredentialCiphertext) == "" || h.secretBox == nil {
		return cred, nil
	}
	token, err := h.secretBox.Decrypt(data.CredentialCiphertext)
	if err != nil {
		h.logger.Error("omnichannel_credential_decrypt_failed", "provider", data.Provider)
		return channel.Credentials{}, err
	}
	cred.Token = token
	return cred, nil
}

// publishUpdated emite o message.updated MINIMO (spec F4 §2, call-site do worker):
// {id, status, externalMessageId, updatedAt, correlationId}. correlationId = id da mensagem.
func (h *OutboundHandler) publishUpdated(ctx context.Context, accountID, messageID, status, externalID string, updatedAt time.Time) {
	payload := minimalUpdatePayload(messageID, status, externalID, messageID)
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	payload["updatedAt"] = updatedAt.UTC().Format(time.RFC3339)
	h.publisher.PublishOmnichannelEvent(ctx, RealtimeEvent{
		Type:       RealtimeEventMessageUpdated,
		AccountID:  accountID,
		ResourceID: messageID,
		Payload:    payload,
	})
}

// isTerminalJobError espelha jobs.Worker.settleFailure: classe unrecoverable OU tentativas
// esgotadas => o engine vai para a dead-letter, entao a mensagem tem de virar FAILED agora.
// job.Attempts ja vem incrementado pelo claim (1 = primeira tentativa).
func isTerminalJobError(err error, job jobs.Job) bool {
	class := jobs.Classify(err)
	limit := class.MaxAttempts
	if job.MaxAttempts > 0 && job.MaxAttempts < limit {
		limit = job.MaxAttempts
	}
	return class.Unrecoverable || job.Attempts >= limit
}
