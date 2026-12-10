package omnichannel

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// Foto de perfil das conversas WhatsApp (contato e grupo). O webhook da Evolution nao traz a
// foto, entao o agendador consulta o provedor em lotes pequenos. So LEITURA: nada e enviado
// ao contato. A URL do CDN expira em dias; por isso cada conversa e reconsultada a cada 24 h.
// Provider sem ProfilePictureProvider (API oficial da Meta) e ignorado: a UI mostra iniciais.
const (
	avatarRefreshInterval  = 3 * time.Minute
	avatarRefreshBatch     = 15
	avatarRefreshMaxAge    = 24 * time.Hour
	avatarRefreshRetryWait = time.Hour
	avatarFetchTimeout     = 10 * time.Second
)

type avatarCandidate struct {
	AccountID            string
	ConversationID       string
	InstanceScopeKey     string
	ExternalID           string
	Provider             string
	CredentialCiphertext string
	CredentialConfig     map[string]string
}

// ListAvatarRefreshCandidates devolve conversas WhatsApp de instancias ativas que nunca tiveram
// a foto consultada ou cuja consulta passou de maxAge, mais recentes primeiro.
func (s *Store) ListAvatarRefreshCandidates(ctx context.Context, maxAge time.Duration, limit int) ([]avatarCandidate, error) {
	rows, err := s.pool.Query(ctx, `select c.account_id::text, c.id::text, c.instance_scope_key,
			c.external_id, i.provider, coalesce(i.credentials_ciphertext, ''),
			coalesce(i.provider_config, '{}'::jsonb)
		from messaging.conversations c
		join messaging.whatsapp_instances i on i.id = c.instance_id and i.account_id = c.account_id
		where c.channel = 'WHATSAPP' and i.is_active
		  and btrim(c.external_id) <> ''
		  and (c.contact_avatar_checked_at is null
		       or c.contact_avatar_checked_at < now() - make_interval(secs => $1))
		order by c.contact_avatar_checked_at nulls first, c.last_message_at desc nulls last
		limit $2`, maxAge.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []avatarCandidate
	for rows.Next() {
		var c avatarCandidate
		if err := rows.Scan(&c.AccountID, &c.ConversationID, &c.InstanceScopeKey, &c.ExternalID,
			&c.Provider, &c.CredentialCiphertext, &c.CredentialConfig); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetConversationAvatar grava o resultado da consulta. url vazio = sem foto (ou privada).
func (s *Store) SetConversationAvatar(ctx context.Context, accountID, conversationID, url string) error {
	_, err := s.pool.Exec(ctx, `update messaging.conversations
		set contact_avatar_url = nullif($3, ''), contact_avatar_checked_at = now()
		where account_id = $1::uuid and id = $2::uuid`, accountID, conversationID, url)
	return err
}

// PostponeConversationAvatar adia a proxima consulta depois de uma falha do provedor, sem
// apagar a foto atual: volta a tentar em ~retryAfter, nao no proximo ciclo.
func (s *Store) PostponeConversationAvatar(ctx context.Context, accountID, conversationID string, maxAge, retryAfter time.Duration) error {
	_, err := s.pool.Exec(ctx, `update messaging.conversations
		set contact_avatar_checked_at = now() - make_interval(secs => $3)
		where account_id = $1::uuid and id = $2::uuid`, accountID, conversationID, (maxAge - retryAfter).Seconds())
	return err
}

type avatarRefresher struct {
	store     *Store
	registry  *channel.Registry
	secretBox *secretbox.Box
	logger    *slog.Logger
}

// StartAvatarRefresher roda o ciclo em background ate ctx terminar.
func StartAvatarRefresher(ctx context.Context, store *Store, registry *channel.Registry, box *secretbox.Box, logger *slog.Logger) {
	if store == nil || registry == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	r := &avatarRefresher{store: store, registry: registry, secretBox: box, logger: logger}
	go func() {
		r.runOnce(ctx)
		ticker := time.NewTicker(avatarRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.runOnce(ctx)
			}
		}
	}()
}

func (r *avatarRefresher) runOnce(ctx context.Context) {
	candidates, err := r.store.ListAvatarRefreshCandidates(ctx, avatarRefreshMaxAge, avatarRefreshBatch)
	if err != nil {
		r.logger.Error("omnichannel_avatar_refresh_list_failed", "error", err.Error())
		return
	}
	updated := 0
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return
		}
		if r.refresh(ctx, candidate) {
			updated++
		}
	}
	if updated > 0 {
		r.logger.Info("omnichannel_avatar_refreshed", "count", updated)
	}
}

// refresh consulta uma conversa. Devolve true quando gravou o resultado.
func (r *avatarRefresher) refresh(ctx context.Context, candidate avatarCandidate) bool {
	provider, err := r.registry.Get(candidate.Provider)
	if err != nil {
		return r.markWithoutPicture(ctx, candidate)
	}
	fetcher, ok := provider.(channel.ProfilePictureProvider)
	if !ok {
		// Provedor sem foto de contato (Meta Cloud): marca como consultado para nao repetir.
		return r.markWithoutPicture(ctx, candidate)
	}
	cred, err := r.credentials(candidate)
	if err != nil {
		r.postpone(ctx, candidate)
		return false
	}
	fetchCtx, cancel := context.WithTimeout(ctx, avatarFetchTimeout)
	defer cancel()
	url, err := fetcher.FetchProfilePicture(fetchCtx, cred, candidate.InstanceScopeKey, candidate.ExternalID)
	if err != nil {
		r.logger.Warn("omnichannel_avatar_fetch_failed", "account_id", candidate.AccountID,
			"conversation_id", candidate.ConversationID, "provider", candidate.Provider)
		r.postpone(ctx, candidate)
		return false
	}
	if err := r.store.SetConversationAvatar(ctx, candidate.AccountID, candidate.ConversationID, url); err != nil {
		r.logger.Error("omnichannel_avatar_store_failed", "conversation_id", candidate.ConversationID)
		return false
	}
	return strings.TrimSpace(url) != ""
}

func (r *avatarRefresher) markWithoutPicture(ctx context.Context, candidate avatarCandidate) bool {
	if err := r.store.SetConversationAvatar(ctx, candidate.AccountID, candidate.ConversationID, ""); err != nil {
		r.logger.Error("omnichannel_avatar_store_failed", "conversation_id", candidate.ConversationID)
	}
	return false
}

func (r *avatarRefresher) postpone(ctx context.Context, candidate avatarCandidate) {
	if err := r.store.PostponeConversationAvatar(ctx, candidate.AccountID, candidate.ConversationID,
		avatarRefreshMaxAge, avatarRefreshRetryWait); err != nil {
		r.logger.Error("omnichannel_avatar_postpone_failed", "conversation_id", candidate.ConversationID)
	}
}

func (r *avatarRefresher) credentials(candidate avatarCandidate) (channel.Credentials, error) {
	cred := channel.Credentials{Config: candidate.CredentialConfig}
	if strings.TrimSpace(candidate.CredentialCiphertext) == "" || r.secretBox == nil {
		return cred, nil
	}
	token, err := r.secretBox.Decrypt(candidate.CredentialCiphertext)
	if err != nil {
		return channel.Credentials{}, err
	}
	cred.Token = token
	return cred, nil
}
