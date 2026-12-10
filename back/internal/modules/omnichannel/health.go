package omnichannel

import (
	"context"
	"fmt"
	"time"
)

// HealthSnapshot e o retrato de saude do modulo gravado pela observabilidade a cada 60 s
// (obs.system_samples source='omnichannel'). So contagens e ids opacos: nada de conteudo de
// mensagem, telefone ou nome. Todas as consultas sao agregadas e usam indices existentes.
type HealthSnapshot struct {
	AI       AIHealth       `json:"ai"`
	WhatsApp WhatsAppHealth `json:"whatsapp"`
	Outbox   OutboxHealth   `json:"outbox"`
	Cloud    CloudHealth    `json:"cloud"`
}

// AIHealth responde "a IA esta fora do ar?" sem depender de log.
type AIHealth struct {
	Runs15m        int        `json:"runs15m"`
	RunsOK15m      int        `json:"runsOk15m"`
	RunsError15m   int        `json:"runsError15m"` // provider_error + schema_invalid
	RunsBlocked15m int        `json:"runsBlocked15m"`
	LastOKAt       *time.Time `json:"lastOkAt,omitempty"`
	LastErrorAt    *time.Time `json:"lastErrorAt,omitempty"`
	// ConsecutiveErrors: falhas de provider/modelo seguidas desde a ultima resposta ok (so a
	// ultima hora). E o sinal rapido de "IA fora do ar": nao espera uma janela fechar.
	ConsecutiveErrors int     `json:"consecutiveErrors"`
	AvgLatencyMS15m   float64 `json:"avgLatencyMs15m"`
	Tokens15m         int64   `json:"tokens15m"`
	CostUSD15m        float64 `json:"costUsd15m"`
	DispatchPending   int     `json:"dispatchPending"`  // buffering/queued
	DispatchStuck     int     `json:"dispatchStuck"`    // processing ha mais de 5 min ou queued vencido ha 5 min
	DispatchFailed1h  int     `json:"dispatchFailed1h"` // status failed na ultima hora
	// Unanswered: conversas em ai_active cuja ultima mensagem e do cliente, entre 5 min e
	// 24 h atras. E o sintoma que o usuario ve ("a IA nao respondeu").
	Unanswered         int `json:"unanswered"`
	AccountsAIActive1h int `json:"accountsAiActive1h"`
}

// WhatsAppHealth responde "quem tem acesso mas esta sem WhatsApp conectado?".
type WhatsAppHealth struct {
	Instances    int `json:"instances"`    // instancias ativas
	Connected    int `json:"connected"`    // ultimo estado observado = conectado
	Disconnected int `json:"disconnected"` // ultimo estado observado = desconectado
	Unknown      int `json:"unknown"`      // nunca observado ou observacao com mais de 24 h
	// UsersOnDisconnected: usuarios distintos com grant ativo numa instancia desconectada.
	UsersOnDisconnected int `json:"usersOnDisconnected"`
	// AccountsWithoutConnected: contas com instancia ativa e nenhuma conectada.
	AccountsWithoutConnected int                    `json:"accountsWithoutConnected"`
	DisconnectedList         []DisconnectedInstance `json:"disconnectedList"`
}

// DisconnectedInstance identifica a instancia por ids (o painel resolve os nomes).
type DisconnectedInstance struct {
	AccountID       string    `json:"accountId"`
	InstanceID      string    `json:"instanceId"`
	Since           time.Time `json:"since"`
	UsersWithAccess int       `json:"usersWithAccess"`
}

// OutboxHealth mostra fila parada ou morrendo nos jobs do modulo.
type OutboxHealth struct {
	Pending      int `json:"pending"`
	PendingLate  int `json:"pendingLate"` // pending vencido ha mais de 5 min
	Processing   int `json:"processing"`
	Dead1h       int `json:"dead1h"`
	AIInboundDue int `json:"aiInboundDue"`
}

const healthDisconnectedListMax = 20

// HealthSnapshot calcula o retrato. Qualquer falha devolve erro: amostra parcial geraria
// alerta falso (mesma regra do AlertMetrics da observabilidade).
func (s *Service) HealthSnapshot(ctx context.Context) (HealthSnapshot, error) {
	if s == nil || s.store == nil {
		return HealthSnapshot{}, fmt.Errorf("omnichannel health: servico indisponivel")
	}
	return s.store.healthSnapshot(ctx)
}

func (s *Store) healthSnapshot(ctx context.Context) (HealthSnapshot, error) {
	out := HealthSnapshot{
		WhatsApp: WhatsAppHealth{DisconnectedList: []DisconnectedInstance{}},
		Cloud:    CloudHealth{NumberIssues: []CloudNumberIssue{}, WebhookSilent: []CloudWebhookSilence{}},
	}
	ai := &out.AI
	if err := s.pool.QueryRow(ctx, `
		select count(*),
		       count(*) filter (where status = 'ok'),
		       count(*) filter (where status in ('provider_error','schema_invalid')),
		       count(*) filter (where status in ('blocked','limit_exceeded')),
		       coalesce(avg(latency_ms) filter (where status = 'ok'), 0)::float8,
		       coalesce(sum(total_tokens), 0)::bigint,
		       coalesce(sum(cost_usd), 0)::float8
		  from messaging.ai_runs
		 where created_at >= now() - interval '15 minutes'`).Scan(
		&ai.Runs15m, &ai.RunsOK15m, &ai.RunsError15m, &ai.RunsBlocked15m,
		&ai.AvgLatencyMS15m, &ai.Tokens15m, &ai.CostUSD15m); err != nil {
		return out, fmt.Errorf("omnichannel health ai runs: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `
		select (select max(created_at) from messaging.ai_runs where status = 'ok' and created_at >= now() - interval '7 days'),
		       (select max(created_at) from messaging.ai_runs where status in ('provider_error','schema_invalid') and created_at >= now() - interval '7 days'),
		       (select count(distinct account_id) from messaging.ai_runs where created_at >= now() - interval '1 hour'),
		       (select count(*) from messaging.ai_runs e
		         where e.status in ('provider_error','schema_invalid')
		           and e.created_at >= now() - interval '1 hour'
		           and e.created_at > coalesce((select max(created_at) from messaging.ai_runs
		                                         where status = 'ok' and created_at >= now() - interval '1 hour'),
		                                        '-infinity'::timestamptz))`).Scan(
		&ai.LastOKAt, &ai.LastErrorAt, &ai.AccountsAIActive1h, &ai.ConsecutiveErrors); err != nil {
		return out, fmt.Errorf("omnichannel health ai last: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*) filter (where status in ('buffering','queued')),
		       count(*) filter (where (status = 'processing' and locked_at < now() - interval '5 minutes')
		                           or (status in ('buffering','queued') and run_after < now() - interval '5 minutes')),
		       (select count(*) from messaging.ai_dispatches
		         where status = 'failed' and updated_at >= now() - interval '1 hour')
		  from messaging.ai_dispatches
		 where status in ('buffering','queued','processing')`).Scan(
		&ai.DispatchPending, &ai.DispatchStuck, &ai.DispatchFailed1h); err != nil {
		return out, fmt.Errorf("omnichannel health ai dispatch: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*)
		  from messaging.conversations c
		  cross join lateral (
		        select m.direction
		          from messaging.messages m
		         where m.account_id = c.account_id and m.conversation_id = c.id
		         order by m.created_at desc, m.id desc
		         limit 1) last
		 where c.state = 'ai_active'
		   and c.last_message_at between now() - interval '24 hours' and now() - interval '5 minutes'
		   and last.direction = 'INBOUND'`).Scan(&ai.Unanswered); err != nil {
		return out, fmt.Errorf("omnichannel health ai unanswered: %w", err)
	}

	wa := &out.WhatsApp
	if err := s.pool.QueryRow(ctx, `
		with inst as (
		    select i.account_id, i.id,
		           case when cs.instance_id is null or cs.observed_at < now() - interval '24 hours' then 'unknown'
		                when cs.connected then 'connected' else 'disconnected' end as state
		      from messaging.whatsapp_instances i
		      left join messaging.whatsapp_instance_connection_state cs on cs.instance_id = i.id
		     where i.is_active
		)
		select count(*),
		       count(*) filter (where state = 'connected'),
		       count(*) filter (where state = 'disconnected'),
		       count(*) filter (where state = 'unknown'),
		       (select count(distinct g.user_id)
		          from messaging.whatsapp_instance_user_grants g
		          join inst d on d.account_id = g.account_id and d.id = g.instance_id and d.state = 'disconnected'
		         where g.is_active and g.revoked_at is null),
		       (select count(*) from (
		            select account_id from inst group by account_id
		            having count(*) filter (where state = 'connected') = 0
		               and count(*) filter (where state = 'disconnected') > 0) a)
		  from inst`).Scan(
		&wa.Instances, &wa.Connected, &wa.Disconnected, &wa.Unknown,
		&wa.UsersOnDisconnected, &wa.AccountsWithoutConnected); err != nil {
		return out, fmt.Errorf("omnichannel health whatsapp: %w", err)
	}
	if wa.Disconnected > 0 {
		rows, err := s.pool.Query(ctx, `
			select i.account_id::text, i.id::text, cs.changed_at,
			       (select count(*) from messaging.whatsapp_instance_user_grants g
			         where g.account_id = i.account_id and g.instance_id = i.id
			           and g.is_active and g.revoked_at is null)::int
			  from messaging.whatsapp_instances i
			  join messaging.whatsapp_instance_connection_state cs on cs.instance_id = i.id
			 where i.is_active and not cs.connected and cs.observed_at >= now() - interval '24 hours'
			 order by cs.changed_at
			 limit $1`, healthDisconnectedListMax)
		if err != nil {
			return out, fmt.Errorf("omnichannel health whatsapp list: %w", err)
		}
		for rows.Next() {
			var item DisconnectedInstance
			if err := rows.Scan(&item.AccountID, &item.InstanceID, &item.Since, &item.UsersWithAccess); err != nil {
				rows.Close()
				return out, fmt.Errorf("omnichannel health whatsapp list scan: %w", err)
			}
			wa.DisconnectedList = append(wa.DisconnectedList, item)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("omnichannel health whatsapp list rows: %w", err)
		}
	}

	ob := &out.Outbox
	if err := s.pool.QueryRow(ctx, `
		select count(*) filter (where status = 'pending'),
		       count(*) filter (where status = 'pending' and run_after < now() - interval '5 minutes'),
		       count(*) filter (where status = 'processing'),
		       count(*) filter (where status = 'pending' and kind = 'omnichannel.ai.inbound' and run_after <= now())
		  from messaging.outbox
		 where status in ('pending','processing')`).Scan(
		&ob.Pending, &ob.PendingLate, &ob.Processing, &ob.AIInboundDue); err != nil {
		return out, fmt.Errorf("omnichannel health outbox: %w", err)
	}
	if err := s.pool.QueryRow(ctx, `
		select count(*) from messaging.outbox
		 where status = 'dead' and updated_at >= now() - interval '1 hour'`).Scan(&ob.Dead1h); err != nil {
		return out, fmt.Errorf("omnichannel health outbox dead: %w", err)
	}
	if err := s.cloudHealth(ctx, &out.Cloud); err != nil {
		return out, err
	}
	return out, nil
}
