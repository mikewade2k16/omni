package omnichannel

import (
	"context"
	"fmt"
	"time"
)

// CloudHealth e o retrato da API oficial (WhatsApp Cloud): falhas de envio por motivo na
// ultima hora e modelos recusados. Sinais que protegem o numero: token expirado para de
// enviar tudo; bloqueio/spam exige parar e revisar antes que a Meta derrube o numero.
type CloudHealth struct {
	Instances          int `json:"instances"`          // numeros ativos na API oficial
	SendFailed1h       int `json:"sendFailed1h"`       // envios que falharam de vez
	AuthErrors1h       int `json:"authErrors1h"`       // meta_190: token invalido/expirado
	NumberRestricted1h int `json:"numberRestricted1h"` // meta_368/131031/131048: bloqueio/spam
	RateLimited1h      int `json:"rateLimited1h"`      // limites de envio da Meta
	WindowClosed1h     int `json:"windowClosed1h"`     // tentativas fora da janela de 24 h
	TemplatesRejected  int `json:"templatesRejected"`  // modelos recusados/pausados/desativados
	// NumberIssues: numeros com qualidade amarela/vermelha, status que nao envia (FLAGGED,
	// RESTRICTED...) ou verificacao falhando ha 30 min (cloud_health_checker.go).
	NumberIssues []CloudNumberIssue `json:"numberIssues"`
	// WebhookSilent: a Meta aceitou >= 3 envios ha mais de 10 min e nenhum evento de webhook
	// chegou desde o primeiro. Sem envio nao ha como saber, entao nao alerta (sem falso positivo
	// em numero parado).
	WebhookSilent []CloudWebhookSilence `json:"webhookSilent"`
}

// CloudNumberIssue identifica o numero por ids (o painel resolve o nome).
type CloudNumberIssue struct {
	AccountID        string     `json:"accountId"`
	InstanceID       string     `json:"instanceId"`
	Quality          string     `json:"quality"`
	PreviousQuality  string     `json:"previousQuality"`
	NumberStatus     string     `json:"numberStatus"`
	CheckErrorCode   string     `json:"checkErrorCode"`
	QualityChangedAt *time.Time `json:"qualityChangedAt,omitempty"`
	FailingSince     *time.Time `json:"failingSince,omitempty"`
}

// CloudWebhookSilence: envios aceitos sem nenhum retorno de webhook.
type CloudWebhookSilence struct {
	AccountID   string    `json:"accountId"`
	InstanceID  string    `json:"instanceId"`
	Unconfirmed int       `json:"unconfirmed"`
	FirstSentAt time.Time `json:"firstSentAt"`
}

const cloudHealthListMax = 20

func (s *Store) cloudHealth(ctx context.Context, out *CloudHealth) error {
	if err := s.pool.QueryRow(ctx, `
		select count(*) from messaging.whatsapp_instances
		 where is_active and provider = 'meta_whatsapp_cloud'`).Scan(&out.Instances); err != nil {
		return fmt.Errorf("omnichannel health cloud instances: %w", err)
	}
	if out.Instances == 0 {
		return nil
	}
	// Usa o indice parcial de falhas de saida (migration 0341): so linhas FAILED recentes.
	if err := s.pool.QueryRow(ctx, `
		select count(*),
		       count(*) filter (where m.provider_error_code = 'meta_190'),
		       count(*) filter (where m.provider_error_code in ('meta_368','meta_131031','meta_131048')),
		       count(*) filter (where m.provider_error_code in ('meta_130429','meta_131056','meta_80007')),
		       count(*) filter (where m.provider_error_code in ('meta_131047','window_closed'))
		  from messaging.messages m
		  join messaging.whatsapp_instances i on i.id = m.instance_id and i.account_id = m.account_id
		 where m.status = 'FAILED' and m.direction = 'OUTBOUND'
		   and m.updated_at >= now() - interval '1 hour'
		   and i.provider = 'meta_whatsapp_cloud'`).Scan(&out.SendFailed1h, &out.AuthErrors1h,
		&out.NumberRestricted1h, &out.RateLimited1h, &out.WindowClosed1h); err != nil {
		return fmt.Errorf("omnichannel health cloud failures: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*) from messaging.whatsapp_templates t
		  join messaging.whatsapp_instances i on i.id = t.instance_id and i.account_id = t.account_id
		 where i.is_active and i.provider = 'meta_whatsapp_cloud'
		   and t.status in ('REJECTED','PAUSED','DISABLED')`).Scan(&out.TemplatesRejected); err != nil {
		return fmt.Errorf("omnichannel health cloud templates: %w", err)
	}
	if err := s.cloudNumberIssues(ctx, out); err != nil {
		return err
	}
	return s.cloudWebhookSilence(ctx, out)
}

func (s *Store) cloudNumberIssues(ctx context.Context, out *CloudHealth) error {
	rows, err := s.pool.Query(ctx, `
		select h.account_id::text, h.instance_id::text, h.quality_rating, h.previous_quality,
		       h.number_status, h.check_error_code, h.quality_changed_at, h.failing_since
		  from messaging.whatsapp_cloud_number_health h
		  join messaging.whatsapp_instances i on i.account_id = h.account_id and i.id = h.instance_id
		 where i.is_active and i.provider = 'meta_whatsapp_cloud'
		   and h.checked_at >= now() - interval '1 hour'
		   and (h.quality_rating in ('YELLOW', 'RED')
		        or (h.check_ok and h.number_status not in ('', 'CONNECTED'))
		        or (not h.check_ok and h.failing_since <= now() - interval '30 minutes'))
		 order by h.account_id, h.instance_id
		 limit $1`, cloudHealthListMax)
	if err != nil {
		return fmt.Errorf("omnichannel health cloud numbers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item CloudNumberIssue
		if err := rows.Scan(&item.AccountID, &item.InstanceID, &item.Quality, &item.PreviousQuality,
			&item.NumberStatus, &item.CheckErrorCode, &item.QualityChangedAt, &item.FailingSince); err != nil {
			return fmt.Errorf("omnichannel health cloud numbers scan: %w", err)
		}
		out.NumberIssues = append(out.NumberIssues, item)
	}
	return rows.Err()
}

// cloudWebhookSilence usa o indice (account_id, instance_scope_key, created_at) de messages.
// Envios anteriores a ultima troca de provider nao contam: foram feitos por outra API.
func (s *Store) cloudWebhookSilence(ctx context.Context, out *CloudHealth) error {
	rows, err := s.pool.Query(ctx, `
		with inst as (
		    select i.account_id, i.id, i.instance_name,
		           greatest(now() - interval '2 hours',
		                    coalesce((select max(a.created_at) from messaging.audit_events a
		                               where a.account_id = i.account_id
		                                 and a.event_type = 'WHATSAPP_INSTANCE_PROVIDER_CHANGED'
		                                 and a.created_at >= now() - interval '2 hours'
		                                 and a.payload_json->>'instanceId' = i.id::text),
		                             '-infinity'::timestamptz)) as since
		      from messaging.whatsapp_instances i
		     where i.is_active and i.provider = 'meta_whatsapp_cloud'
		), sends as (
		    select inst.account_id, inst.id, count(*)::int as n, min(m.created_at) as first_at
		      from inst
		      join messaging.messages m
		        on m.account_id = inst.account_id and m.instance_scope_key = inst.instance_name
		       and m.created_at >= inst.since and m.created_at <= now() - interval '10 minutes'
		     where m.direction = 'OUTBOUND' and m.status = 'SENT'
		       and coalesce(m.external_message_id, '') <> ''
		     group by inst.account_id, inst.id
		    having count(*) >= 3
		)
		select s.account_id::text, s.id::text, s.n, s.first_at
		  from sends s
		 where not exists (
		        select 1 from messaging.webhook_events w
		         where w.account_id = s.account_id and w.provider = 'meta_whatsapp_cloud'
		           and w.received_at >= s.first_at)
		 order by s.first_at
		 limit $1`, cloudHealthListMax)
	if err != nil {
		return fmt.Errorf("omnichannel health cloud webhook: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item CloudWebhookSilence
		if err := rows.Scan(&item.AccountID, &item.InstanceID, &item.Unconfirmed, &item.FirstSentAt); err != nil {
			return fmt.Errorf("omnichannel health cloud webhook scan: %w", err)
		}
		out.WebhookSilent = append(out.WebhookSilent, item)
	}
	return rows.Err()
}
