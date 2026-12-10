package observability

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type statusTrendPoint struct {
	At       time.Time `json:"at"`
	Requests int64     `json:"requests"`
	Errors   int64     `json:"errors"`
	P95Ms    float64   `json:"p95Ms"`
}

// StatusTrend agrega no banco 48 horas fechadas; somente trafego real registrado.
// Horas sem registros nao sao preenchidas com zero ou consideradas online.
func (s *Store) StatusTrend(ctx context.Context, end time.Time) ([]statusTrendPoint, error) {
	rows, err := s.pool.Query(quiet(ctx), `
		select date_trunc('hour', occurred_at), count(*),
		       count(*) filter (where status >= 500 and status <> 499),
		       percentile_cont(0.95) within group (order by duration_ms)
		from obs.http_requests
		where source = 'live' and occurred_at >= $1 and occurred_at < $2
		group by 1 order by 1`, end.Add(-48*time.Hour), end)
	if err != nil {
		return nil, fmt.Errorf("status trend: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (statusTrendPoint, error) {
		var p statusTrendPoint
		return p, row.Scan(&p.At, &p.Requests, &p.Errors, &p.P95Ms)
	})
}
