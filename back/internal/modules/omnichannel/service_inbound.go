package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// InboundService orquestra o webhook inbound PROVIDER-AGNOSTICO: resolve a conta pelo slug,
// autentica via provider.VerifyWebhook, traduz o payload em eventos canonicos
// (provider.ParseWebhook), deduplica pelo banco e persiste a mensagem. NAO conhece HTTP
// (o handler cuida das protecoes de transporte); NAO conhece o provider concreto (so a
// interface channel.Provider).
type InboundService struct {
	store     *Store
	registry  *channel.Registry
	secretBox *secretbox.Box
	publisher Publisher
	qr        *qrCache
	// domain owns the FSM used by provider-device takeover. enqueueAutomation
	// means the durable worker path is available; nil domain in narrow unit
	// tests keeps persistence and realtime independent from automation.
	domain            *Service
	enqueueAutomation bool
	logger            *slog.Logger
	groupNames        groupNameCache // nome oficial dos grupos (group_name_cache.go)
}

// NewInboundService monta o service do webhook. publisher nil vira no-op (realtime e F5). O
// qrCache e COMPARTILHADO com o SessionService (module.go): o QR que a Evolution empurra por
// webhook (QRCODE_UPDATED) vai para o mesmo cache que o endpoint /qrcode le. nil = sem cache
// de QR por webhook (o evento vira ignored).
func NewInboundService(store *Store, registry *channel.Registry, box *secretbox.Box, publisher Publisher, qr *qrCache, domain *Service, logger *slog.Logger) *InboundService {
	if publisher == nil {
		publisher = noopPublisher{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &InboundService{
		store: store, registry: registry, secretBox: box, publisher: publisher, qr: qr,
		domain: domain, enqueueAutomation: domain != nil, logger: logger,
	}
}

// InboundStatus e o resultado agregado do processamento, mapeado a HTTP no handler.
type InboundStatus string

const (
	inboundAccepted  InboundStatus = "accepted"
	inboundDuplicate InboundStatus = "duplicate"
	inboundIgnored   InboundStatus = "ignored"
)

// ResolveAccount resolve o accountID do slug publico. slug inexistente / conta inativa /
// modulo desabilitado => ErrNotFound (404). Provider sem adapter => ErrNotFound tambem
// (nao revelar que o endpoint existe para um provider que nao servimos).
func (s *InboundService) ResolveAccount(ctx context.Context, providerKey, slug string) (string, error) {
	if !s.registry.Has(providerKey) {
		return "", ErrNotFound
	}
	accountID, err := s.store.ResolveWebhookAccount(ctx, strings.TrimSpace(slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return accountID, nil
}

// Ingest traduz o payload e persiste os eventos. Assume conta ja resolvida e requisicao ja
// autenticada. Retorna o status agregado: se QUALQUER evento novo foi aceito => accepted;
// se todos ja existiam => duplicate; se nada era de dominio => ignored.
func (s *InboundService) Ingest(ctx context.Context, accountID, providerKey string, hdr http.Header, body []byte) (InboundStatus, error) {
	provider, err := s.registry.Get(providerKey)
	if err != nil {
		return inboundIgnored, ErrNotFound
	}
	events, err := provider.ParseWebhook(ctx, hdr, body)
	if err != nil {
		// ParseWebhook nunca embute o body no erro; ainda assim nao o repassamos ao cliente.
		return inboundIgnored, ErrInvalidBody
	}

	anyAccepted, anyDuplicate := false, false
	for i := range events {
		status, err := s.ingestOne(ctx, accountID, providerKey, body, events[i])
		if err != nil {
			return inboundIgnored, err
		}
		switch status {
		case inboundAccepted:
			anyAccepted = true
		case inboundDuplicate:
			anyDuplicate = true
		}
	}

	switch {
	case anyAccepted:
		return inboundAccepted, nil
	case anyDuplicate:
		return inboundDuplicate, nil
	default:
		return inboundIgnored, nil
	}
}

// ingestOne processa um evento canonico. Eventos sem instancia conhecida ou nao-de-dominio
// sao IGNORADOS (nunca auto-criam instancia — armadilha 1).
func (s *InboundService) ingestOne(ctx context.Context, accountID, providerKey string, body []byte, ev channel.Event) (InboundStatus, error) {
	if ev.Kind == channel.EventIgnored || ev.ExternalEventID == "" {
		return inboundIgnored, nil
	}

	// Eventos de SESSAO (QR/conexao) chegam por webhook async e NAO viram dominio: alimentam
	// o qrCache que o painel le em /qrcode. Sem isto, o QR que a Evolution empurra
	// (QRCODE_UPDATED) se perde e o pareamento nunca aparece. Cache e escopado por
	// (accountID ja validado, instanceName) — a mesma chave do SessionService.
	switch ev.Kind {
	case channel.EventQRUpdated:
		if s.qr != nil && ev.Session != nil && strings.TrimSpace(ev.Session.QRCode) != "" {
			s.qr.set(accountID, ev.InstanceName, ev.Session.QRCode)
			return inboundAccepted, nil
		}
		return inboundIgnored, nil
	case channel.EventSessionStatus:
		// Conectou => limpa o QR pendente (o mesmo que o SessionService faz ao parear).
		if s.qr != nil && ev.Session != nil && ev.Session.Connected {
			s.qr.set(accountID, ev.InstanceName, "")
		}
		// Grava o estado para o monitor (desconexao vira alerta sem consultar o provider).
		if ev.Session != nil && s.store != nil {
			if instanceID, found, err := s.store.FindInstanceIDByName(ctx, accountID, providerKey, ev.InstanceName); err == nil && found {
				if err := s.store.RecordInstanceConnection(ctx, accountID, instanceID, ev.Session.Connected, connectionSourceWebhook); err != nil && s.logger != nil {
					s.logger.Warn("omnichannel_connection_state_record_failed", "account_id", accountID, "instance_id", instanceID)
				}
			}
		}
		return inboundIgnored, nil
	}

	if ev.Kind != channel.EventMessageReceived && ev.Kind != channel.EventMessageStatus &&
		ev.Kind != channel.EventMessageReaction {
		return inboundIgnored, nil
	}
	if ev.Kind == channel.EventMessageReceived && ev.Message == nil {
		return inboundIgnored, nil
	}
	if ev.Kind == channel.EventMessageStatus && ev.Status == nil {
		return inboundIgnored, nil
	}
	if ev.Kind == channel.EventMessageReaction && ev.Reaction == nil {
		return inboundIgnored, nil
	}

	instanceID, found, err := s.store.FindInstanceIDByName(ctx, accountID, providerKey, ev.InstanceName)
	if err != nil {
		return inboundIgnored, err
	}
	if !found {
		// Instancia desconhecida: 202 ignored + audit. NAO auto-criar (input nao-confiavel).
		s.logger.Warn("omnichannel_webhook_unknown_instance",
			"account_id", accountID, "provider", providerKey, "instance", ev.InstanceName)
		return inboundIgnored, nil
	}
	// A Meta identifica o numero pelo phone_number_id; o dominio usa o NOME da instancia como
	// instance_scope_key. Normalizar aqui mantem a mesma conversa quando o numero troca de
	// provider (Evolution <-> Cloud) e faz o envio/janela acharem a instancia pelo nome.
	if instanceID != "" {
		if name, nameErr := s.store.InstanceNameByID(ctx, accountID, instanceID); nameErr == nil && name != "" {
			ev.InstanceName = name
		}
	}

	if ev.Message != nil && isWhatsAppGroupExternalID(ev.Message.ContactExternalID) {
		if name := s.groupName(ctx, accountID, providerKey, body, ev.InstanceName, ev.Message.ContactExternalID); name != "" {
			ev.Message.ContactName = name
		}
	}

	write := inboundWrite{
		AccountID:       accountID,
		Provider:        providerKey,
		ExternalEventID: ev.ExternalEventID,
		EventKind:       string(ev.Kind),
		InstanceName:    ev.InstanceName,
		InstanceID:      instanceID,
		PayloadMasked:   maskEvent(providerKey, ev),
		EnqueueAutomation: ev.Message != nil && !ev.Message.FromMe &&
			s.enqueueAutomation,
	}
	if ev.Message != nil {
		write.Message = &inboundMessageWrite{
			ExternalMessageID:    ev.Message.ExternalMessageID,
			Channel:              normalizeChannel(ev.Message.Channel),
			ContactExternalID:    firstNonEmpty(ev.Message.ContactExternalID, ev.Message.ContactPhone),
			ContactPhone:         ev.Message.ContactPhone,
			ContactName:          ev.Message.ContactName,
			ContactAvatarURL:     ev.Message.ContactAvatarURL,
			MessageType:          normalizeMessageType(ev.Message.MessageType),
			Content:              ev.Message.Content,
			MediaURL:             ev.Message.MediaURL,
			MediaMimeType:        ev.Message.MediaMimeType,
			MediaFileName:        ev.Message.MediaFileName,
			MediaCaption:         ev.Message.MediaCaption,
			OccurredAt:           ev.OccurredAt,
			FromMe:               ev.Message.FromMe,
			Reply:                ev.Message.Reply,
			SocialEventKind:      ev.Message.SocialEventKind,
			SocialContentID:      ev.Message.SocialContentID,
			SocialMediaID:        ev.Message.SocialMediaID,
			SocialParentID:       ev.Message.SocialParentID,
			SocialIsLive:         ev.Message.SocialIsLive,
			SocialReplyExpiresAt: ev.Message.SocialReplyExpiresAt,
			AdReferral:           ev.Message.AdReferral,
		}
	}
	if ev.Status != nil {
		write.Status = &inboundStatusWrite{
			ExternalMessageID: ev.Status.ExternalMessageID,
			Status:            ev.Status.Status,
			ErrorCode:         ev.Status.ErrorCode,
			OccurredAt:        ev.OccurredAt,
		}
	}

	if ev.Reaction != nil {
		write.Reaction = &inboundReactionWrite{
			TargetExternalMessageID: ev.Reaction.TargetExternalMessageID,
			ActorExternalID:         ev.Reaction.ActorExternalID,
			FromMe:                  ev.Reaction.FromMe,
			Emoji:                   ev.Reaction.Emoji,
			OccurredAt:              ev.OccurredAt,
		}
	}

	var res inboundResult
	if write.Message != nil && s.domain != nil {
		event := EventMsgOutboundHuman
		hasActiveAgent := false
		if !write.Message.FromMe {
			event = EventMsgInbound
			if s.store.AIDispatchV2Enabled() &&
				!isWhatsAppGroupExternalID(write.Message.ContactExternalID) {
				_, hasActiveAgent, err = s.store.ActiveAgentForInstance(
					ctx, accountID, write.InstanceID,
				)
				if err != nil {
					// Agent resolution is an optional automation gate. A lookup
					// failure must not lose the customer message: fail open to
					// deterministic human routing in the same transaction.
					s.logger.Error(
						"omnichannel_inbound_agent_lookup_failed",
						"account_id", accountID,
						"instance_id", write.InstanceID,
					)
					hasActiveAgent = false
				}
			}
		}
		res, err = s.store.PersistInboundWithTransition(
			ctx,
			write,
			func(snap convSnapshot) (stateUpdate, *decisionRecord, error) {
				if event == EventMsgInbound {
					return s.domain.decideTransitionWithContext(
						ctx,
						accountID,
						event,
						TransitionPayload{},
						snap,
						TransitionContext{
							HasActiveAgent: hasActiveAgent,
							HasQueue:       snap.QueueID != nil,
						},
					)
				}
				return s.domain.decideTransition(
					ctx, accountID, event, TransitionPayload{}, snap,
				)
			},
		)
	} else {
		res, err = s.store.PersistInbound(ctx, write)
	}
	if err != nil {
		return inboundIgnored, err
	}
	if res.Duplicate {
		return inboundDuplicate, nil
	}
	if write.Reaction != nil {
		if res.ReactionChanged {
			if strings.TrimSpace(res.MessageID) != "" {
				s.publisher.PublishOmnichannelEvent(ctx, messageChangedEvent(accountID, "", res.MessageID))
			} else {
				s.publisher.PublishOmnichannelEvent(ctx, newInvalidationSignal(
					accountID, RealtimeInvalidationReasonMessageChanged, time.Now(),
				))
			}
		}
		return inboundAccepted, nil
	}
	if write.Status != nil {
		if res.StatusChanged && res.MessageID != "" {
			payload := minimalUpdatePayload(res.MessageID, res.ProviderStatus, "", res.MessageID)
			payload["updatedAt"] = res.ProviderStatusAt.UTC().Format(time.RFC3339)
			if res.ProviderErrorCode != "" {
				payload["providerErrorCode"] = res.ProviderErrorCode
			}
			s.publisher.PublishOmnichannelEvent(ctx, RealtimeEvent{
				Type:       RealtimeEventMessageUpdated,
				AccountID:  accountID,
				ResourceID: res.MessageID,
				Payload:    payload,
			})
		}
		return inboundAccepted, nil
	}
	if !res.MessageCreated && res.StatusChanged && res.MessageID != "" {
		payload := minimalUpdatePayload(res.MessageID, res.ProviderStatus, "", res.MessageID)
		payload["updatedAt"] = res.ProviderStatusAt.UTC().Format(time.RFC3339)
		if res.ProviderErrorCode != "" {
			payload["providerErrorCode"] = res.ProviderErrorCode
		}
		s.publisher.PublishOmnichannelEvent(ctx, RealtimeEvent{
			Type: RealtimeEventMessageUpdated, AccountID: accountID,
			ResourceID: res.MessageID, Payload: payload,
		})
	}
	// fromMe deduplicado devolve MessageID vazio (a plataforma ja registrou esse envio, ou
	// re-entrega): nao republica nem dispara IA.
	if !res.MessageCreated {
		return inboundDuplicate, nil
	}
	if res.HistorySuppressed {
		// O evento atrasado permanece na trilha duravel, mas nao pode transportar o
		// conteudo oculto no realtime nem acionar FSM, IA ou midia.
		s.publisher.PublishOmnichannelEvent(ctx, newInvalidationSignal(
			accountID, RealtimeInvalidationReasonMessageChanged, time.Now(),
		))
		return inboundAccepted, nil
	}
	// Realtime (F5): fora da transacao (persiste -> commita -> publica). O call-site monta o
	// subconjunto `message.created` do webhook com o id INTERNO persistido; a midia data: e
	// sanitizada (nunca base64 no WS). Publisher no-op quando o canal esta desligado. Vale tambem
	// para o fromMe (OUTBOUND): o painel mostra ao vivo a mensagem enviada pelo aparelho.
	s.publishInboundMessage(ctx, accountID, res, write.Message)
	// O intento F5->F9->F8 ja foi commitado com a mensagem. O worker pode
	// reexecuta-lo de forma idempotente sem depender do contexto do webhook.
	return inboundAccepted, nil
}

// groupName devolve o nome oficial do grupo, do cache ou do provedor (3 s no máximo).
// Vazio = sem nome agora (o front mostra "Grupo sem nome"); falha não para o webhook.
func (s *InboundService) groupName(ctx context.Context, accountID, providerKey string, body []byte, instance, groupJID string) string {
	key := groupNameKey(accountID, providerKey, instance, groupJID)
	if name, ok := s.groupNames.get(key, time.Now()); ok {
		return name
	}
	groupProvider, ok := providerForGroupMetadata(s.registry, providerKey)
	if !ok {
		return ""
	}
	metadataCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cred, err := s.resolveCredentials(metadataCtx, accountID, providerKey, body)
	if err != nil {
		return ""
	}
	metadata, err := groupProvider.FetchGroupMetadata(metadataCtx, cred, instance, groupJID)
	if err != nil {
		s.logger.Debug("omnichannel_group_metadata_unavailable", "account_id", accountID, "provider", providerKey, "instance", instance)
		s.groupNames.put(key, "", time.Now())
		return ""
	}
	name := strings.TrimSpace(metadata.Name)
	s.groupNames.put(key, name, time.Now())
	return name
}

func providerForGroupMetadata(registry *channel.Registry, providerKey string) (channel.GroupMetadataProvider, bool) {
	provider, err := registry.Get(providerKey)
	if err != nil {
		return nil, false
	}
	groupProvider, ok := provider.(channel.GroupMetadataProvider)
	return groupProvider, ok
}

// triageEventFor mapeia o desfecho do Dispatch para o evento que TIRA a conversa de ai_active.
// So `triaged` (LLM rodou, saida valida) e sucesso; todo desfecho degradado (no_agent/
// provider_error/schema_invalid/limit_exceeded/blocked) falha OPEN para routing — a IA nunca
// aprisiona a conversa: o motor deterministico da F8 ainda decide a fila.
func triageEventFor(outcome DispatchOutcome) Event {
	if outcome == dispatchTriaged {
		return EventAITriageDone
	}
	return EventAITriageFailed
}

// maskEvent produz o payload_masked (triagem): telefone -> ultimos 4, corpo OMITIDO. Nunca
// o body cru (canonico §10).
func maskEvent(providerKey string, ev channel.Event) json.RawMessage {
	masked := map[string]any{
		"provider": providerKey,
		"instance": ev.InstanceName,
		"kind":     string(ev.Kind),
	}
	if ev.Message != nil {
		masked["externalMessageId"] = ev.Message.ExternalMessageID
		masked["messageType"] = ev.Message.MessageType
		masked["contactPhoneLast4"] = last4(ev.Message.ContactPhone)
	}
	raw, err := json.Marshal(masked)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func last4(phone string) string {
	phone = strings.TrimSpace(phone)
	if len(phone) <= 4 {
		return phone
	}
	return phone[len(phone)-4:]
}

func normalizeChannel(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "INSTAGRAM" {
		return "INSTAGRAM"
	}
	return "WHATSAPP"
}

func normalizeMessageType(t string) string {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case "IMAGE", "AUDIO", "VIDEO", "DOCUMENT":
		return strings.ToUpper(strings.TrimSpace(t))
	default:
		return "TEXT"
	}
}
