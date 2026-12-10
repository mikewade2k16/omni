package omnichannel

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

// cloudInstanceRef identifica um numero ativo na API oficial (job de sistema, todas as contas).
type cloudInstanceRef struct {
	AccountID  string
	InstanceID string
}

// ListActiveCloudInstances lista os numeros ativos na API oficial. Usado so pelo verificador
// periodico de saude (processo interno, sem Principal); cada leitura seguinte filtra por conta.
func (s *Store) ListActiveCloudInstances(ctx context.Context) ([]cloudInstanceRef, error) {
	rows, err := s.pool.Query(ctx, `select account_id::text, id::text
		from messaging.whatsapp_instances
		where is_active and provider = 'meta_whatsapp_cloud'
		order by account_id, id`)
	if err != nil {
		return nil, fmt.Errorf("list cloud instances: %w", err)
	}
	defer rows.Close()
	var out []cloudInstanceRef
	for rows.Next() {
		var ref cloudInstanceRef
		if err := rows.Scan(&ref.AccountID, &ref.InstanceID); err != nil {
			return nil, fmt.Errorf("scan cloud instance: %w", err)
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// RecordCloudNumberHealth grava a ultima leitura de saude do numero. Guarda a qualidade
// anterior e quando ela mudou (o alerta diz "caiu de verde para amarelo"), e desde quando a
// verificacao falha (uma falha isolada da Graph nao vira alerta).
func (s *Store) RecordCloudNumberHealth(ctx context.Context, accountID, instanceID string, health channel.NumberHealth, errorCode string) error {
	ok := errorCode == ""
	quality := strings.ToUpper(strings.TrimSpace(health.QualityRating))
	_, err := s.pool.Exec(ctx, `insert into messaging.whatsapp_cloud_number_health as h
		(account_id, instance_id, check_ok, check_error_code, quality_rating, number_status,
		 messaging_limit_tier, name_status, checked_at, failing_since)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, now(), case when $3 then null else now() end)
		on conflict (account_id, instance_id) do update set
			check_ok = excluded.check_ok,
			check_error_code = excluded.check_error_code,
			-- Falha na leitura nao apaga a ultima qualidade conhecida.
			quality_rating = case when excluded.check_ok then excluded.quality_rating else h.quality_rating end,
			previous_quality = case when excluded.check_ok and excluded.quality_rating <> h.quality_rating
				then h.quality_rating else h.previous_quality end,
			quality_changed_at = case when excluded.check_ok and excluded.quality_rating <> h.quality_rating
				then now() else h.quality_changed_at end,
			number_status = case when excluded.check_ok then excluded.number_status else h.number_status end,
			messaging_limit_tier = case when excluded.check_ok then excluded.messaging_limit_tier else h.messaging_limit_tier end,
			name_status = case when excluded.check_ok then excluded.name_status else h.name_status end,
			checked_at = now(),
			failing_since = case when excluded.check_ok then null else coalesce(h.failing_since, now()) end`,
		accountID, instanceID, ok, errorCode, quality,
		strings.ToUpper(strings.TrimSpace(health.Status)),
		strings.TrimSpace(health.MessagingLimitTier), strings.TrimSpace(health.NameStatus))
	if err != nil {
		return fmt.Errorf("record cloud number health: %w", err)
	}
	return nil
}

// ConversationChannelWindow devolve o provider do numero da conversa e o fim da janela de
// atendimento de 24 h (nil = nunca abriu). Sempre filtrado pela conta.
func (s *Store) ConversationChannelWindow(ctx context.Context, accountID, conversationID string) (string, *time.Time, error) {
	var provider string
	var expiresAt *time.Time
	err := s.pool.QueryRow(ctx, `select coalesce(i.provider, case when c.channel='INSTAGRAM' then 'instagram' else '' end),
			w.expires_at
		from messaging.conversations c
		left join messaging.whatsapp_instances i on i.id = c.instance_id and i.account_id = c.account_id
		left join messaging.channel_windows w on w.account_id = c.account_id and w.conversation_id = c.id
			and w.provider = i.provider and w.window_kind = 'customer_service'
		where c.account_id = $1::uuid and c.id = $2::uuid`, accountID, conversationID).
		Scan(&provider, &expiresAt)
	return provider, expiresAt, err
}
