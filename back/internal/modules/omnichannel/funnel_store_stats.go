package omnichannel

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/jobs"
)

// Metricas do funil (L7) e encerramento por inatividade (L3). O encerramento por inatividade
// so MUDA O CARD: nunca envia mensagem (o numero conectado pode ser pessoal; ver
// docs/omnichannel/QUALIFICACAO_LEADS_E_FUNIL.md §Seguranca do numero).

// FunnelStageStat e o retrato de uma etapa.
type FunnelStageStat struct {
	StageKey       string  `json:"stageKey"`
	Open           int     `json:"open"`
	ClosedInPeriod int     `json:"closedInPeriod"`
	AvgHoursInOpen float64 `json:"avgHoursInStage"`
}

// FunnelStats e o painel do funil no periodo.
type FunnelStats struct {
	PeriodDays      int               `json:"periodDays"`
	Stages          []FunnelStageStat `json:"stages"`
	CreatedInPeriod int               `json:"createdInPeriod"`
	WonInPeriod     int               `json:"wonInPeriod"`
	LostInPeriod    int               `json:"lostInPeriod"`
	AvgHoursToClose float64           `json:"avgHoursToClose"`
	MovesByAI       int               `json:"movesByAi"`
	MovesByUser     int               `json:"movesByUser"`
	MovesBySystem   int               `json:"movesBySystem"`
	AIRejected      int               `json:"aiRejected"`
}

// FunnelStatsFor agrega os cards do agente visiveis ao usuario.
func (s *Store) FunnelStatsFor(ctx context.Context, accountID string, scope VisibilityScope, agentID string, days int) (FunnelStats, error) {
	stats := FunnelStats{PeriodDays: days, Stages: []FunnelStageStat{}}
	base := ` from messaging.lead_cards lc
		join messaging.conversations c on c.account_id=lc.account_id and c.id=lc.conversation_id
		where lc.account_id=$1::uuid and lc.agent_id=$2::uuid` + visibleConversationFilter
	args := []any{accountID, agentID, days}
	visible, args := appendConversationVisibility(base, args, "c", scope)
	period := `now() - make_interval(days => $3::int)`

	rows, err := s.pool.Query(ctx, `select lc.stage_key,
			count(*) filter (where lc.status='open'),
			count(*) filter (where lc.status<>'open' and lc.closed_at >= `+period+`),
			coalesce(avg(extract(epoch from now()-lc.stage_entered_at)/3600) filter (where lc.status='open'), 0)
		`+visible+` group by lc.stage_key`, args...)
	if err != nil {
		return stats, err
	}
	for rows.Next() {
		var st FunnelStageStat
		if err := rows.Scan(&st.StageKey, &st.Open, &st.ClosedInPeriod, &st.AvgHoursInOpen); err != nil {
			rows.Close()
			return stats, err
		}
		stats.Stages = append(stats.Stages, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return stats, err
	}

	if err := s.pool.QueryRow(ctx, `select
			count(*) filter (where lc.created_at >= `+period+`),
			count(*) filter (where lc.status='won' and lc.closed_at >= `+period+`),
			count(*) filter (where lc.status='lost' and lc.closed_at >= `+period+`),
			coalesce(avg(extract(epoch from lc.closed_at-lc.created_at)/3600)
				filter (where lc.status<>'open' and lc.closed_at >= `+period+`), 0)
		`+visible, args...).Scan(&stats.CreatedInPeriod, &stats.WonInPeriod, &stats.LostInPeriod, &stats.AvgHoursToClose); err != nil {
		return stats, err
	}

	err = s.pool.QueryRow(ctx, `select
			count(*) filter (where e.kind in ('stage_changed','closed') and e.actor_type='ai'),
			count(*) filter (where e.kind in ('stage_changed','closed','reopened','restarted') and e.actor_type='user'),
			count(*) filter (where e.kind in ('stage_changed','closed') and e.actor_type='system'),
			count(*) filter (where e.kind='ai_rejected')
		from messaging.lead_card_events e
		where e.account_id=$1::uuid and e.created_at >= `+period+`
		  and e.card_id in (select lc.id `+visible+`)`, args...).Scan(
		&stats.MovesByAI, &stats.MovesByUser, &stats.MovesBySystem, &stats.AIRejected)
	return stats, err
}

// funnelInactivityBatch limita quantos cards uma passada encerra.
const funnelInactivityBatch = 200

// CloseInactiveLeadCards encerra cards abertos cujo lead nao respondeu dentro do prazo
// configurado no funil do agente: a ultima mensagem da conversa e NOSSA e e mais antiga que
// inactivityHours. Acao humana recente (manual_at dentro do prazo) protege o card.
func (s *Store) CloseInactiveLeadCards(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `with cfg as (
			select a.account_id, a.id as agent_id,
			       (v.funnel_config->>'inactivityHours')::int as hours,
			       v.funnel_config->>'inactivityStageKey' as stage_key
			from messaging.ai_agents a
			join messaging.ai_agent_versions v on v.account_id=a.account_id and v.id=a.active_version_id
			where coalesce((v.funnel_config->>'enabled')::boolean, false)
			  and coalesce((v.funnel_config->>'inactivityHours')::int, 0) > 0
		), due as (
			select lc.id, lc.account_id, lc.stage_key as from_stage, cfg.stage_key as to_stage, cfg.hours
			from messaging.lead_cards lc
			join cfg on cfg.account_id=lc.account_id and cfg.agent_id=lc.agent_id
			join messaging.conversations c on c.account_id=lc.account_id and c.id=lc.conversation_id
			where lc.status='open'
			  and c.last_message_at < now() - make_interval(hours => cfg.hours)
			  and (lc.manual_at is null or lc.manual_at < now() - make_interval(hours => cfg.hours))
			  and (select m.direction from messaging.messages m
			       where m.account_id=c.account_id and m.conversation_id=c.id
			       order by m.created_at desc limit 1) = 'OUTBOUND'
			order by lc.updated_at
			limit `+strconv.Itoa(funnelInactivityBatch)+`
			for update of lc skip locked
		), closed as (
			update messaging.lead_cards lc set status='lost', stage_key=due.to_stage, closed_at=now(),
				stage_entered_at=now(), outcome_note='Sem resposta do lead', updated_at=now(), revision=lc.revision+1
			from due where lc.id=due.id
			returning lc.id, lc.account_id, due.from_stage, due.to_stage, due.hours
		)
		insert into messaging.lead_card_events (account_id, card_id, kind, actor_type, from_stage, to_stage, payload)
		select account_id, id, 'closed', 'system', from_stage, to_stage,
		       jsonb_build_object('reason', 'sem_resposta', 'hours', hours)
		from closed
		returning card_id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n, rows.Err()
}

// funnelInactivityInterval e o intervalo entre passadas de encerramento por inatividade.
const funnelInactivityInterval = 10 * time.Minute

// StartFunnelInactivityScheduler encerra, periodicamente, cards sem resposta do lead. Nao envia
// mensagem nenhuma: so muda o card (e grava o evento como `system`).
func StartFunnelInactivityScheduler(ctx context.Context, store *Store, logger *slog.Logger) {
	go retentionTicker(ctx, funnelInactivityInterval, func() {
		n, err := store.CloseInactiveLeadCards(ctx)
		if err != nil {
			if logger != nil {
				logger.Warn("omnichannel_funnel_inactivity_failed", "error", jobs.MaskError(err))
			}
			return
		}
		if n > 0 && logger != nil {
			logger.Info("omnichannel_funnel_inactivity_closed", "cards", n)
		}
	})
}
