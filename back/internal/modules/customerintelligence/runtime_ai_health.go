package customerintelligence

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/aihealth"
)

// Saude da IA do runtime para o alerta ai_down da observabilidade: falhas do provider/modelo
// (error_code provider_unavailable, deadline_exceeded, schema_violation) seguidas desde o
// ultimo run succeeded, so na janela recebida. Falhas de configuracao (credential_missing,
// base_url_not_allowed), cancelamento e validacoes de negocio (process_output_invalid,
// provenance_violation) nao dizem que a IA caiu e ficam de fora. Consulta global (todas as
// contas), so contagem e horarios; usa o indice parcial
// intelligence_runtime_runs_completed_idx (migration 0339).
func registerRuntimeAIHealth(pool *pgxpool.Pool) {
	if pool == nil {
		return
	}
	aihealth.RegisterProbe(aihealth.SourceIntelligenceRuntime, func(ctx context.Context, since time.Time) (aihealth.Status, error) {
		var status aihealth.Status
		err := pool.QueryRow(ctx, `
			with last_ok as (
			    select max(completed_at) as at from intelligence.runtime_runs
			     where completed_at >= now() - interval '7 days' and status = 'succeeded')
			select (select at from last_ok),
			       max(completed_at),
			       count(*) filter (where completed_at > coalesce((select at from last_ok), '-infinity'::timestamptz))
			  from intelligence.runtime_runs
			 where completed_at >= $1
			   and error_code in ('provider_unavailable', 'deadline_exceeded', 'schema_violation')`, since).Scan(
			&status.LastOKAt, &status.LastErrorAt, &status.ConsecutiveErrors)
		if err != nil {
			return status, fmt.Errorf("intelligence runtime ai health: %w", err)
		}
		return status, nil
	})
}
