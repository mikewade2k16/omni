package finance

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/aihealth"
)

// Saude da IA do Finance Plus para o alerta ai_down da observabilidade: falhas do modelo
// (provider_unavailable, invalid_response) seguidas desde a ultima resposta ok
// (completed, insufficient_evidence), so na janela recebida. stale_context e reserved
// sao neutros: a resposta foi descartada por mudanca de contexto ou ainda esta em curso.
// Consulta global (todas as contas), so contagem e horarios; usa o indice parcial
// finance_plus_llm_runs_completed_idx (migration 0339).
func registerPlusAIHealth(pool *pgxpool.Pool) {
	if pool == nil {
		return
	}
	aihealth.RegisterProbe(aihealth.SourceFinancePlus, func(ctx context.Context, since time.Time) (aihealth.Status, error) {
		var status aihealth.Status
		err := pool.QueryRow(ctx, `
			with last_ok as (
			    select max(completed_at) as at from finance.plus_llm_runs
			     where completed_at >= now() - interval '7 days'
			       and status in ('completed', 'insufficient_evidence'))
			select (select at from last_ok),
			       max(completed_at),
			       count(*) filter (where completed_at > coalesce((select at from last_ok), '-infinity'::timestamptz))
			  from finance.plus_llm_runs
			 where completed_at >= $1
			   and status in ('provider_unavailable', 'invalid_response')`, since).Scan(
			&status.LastOKAt, &status.LastErrorAt, &status.ConsecutiveErrors)
		if err != nil {
			return status, fmt.Errorf("finance plus ai health: %w", err)
		}
		return status, nil
	})
}
