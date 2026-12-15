package observability

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// latestInfra lê a última amostra do agente (metrics.imageDrift) e a da Automação
// (metrics.sessions). Amostra com mais de 5 min não vale: o silêncio do coletor tem
// regra própria e dado velho nunca abre alerta.
func (s *Store) latestInfra(ctx context.Context, now time.Time) (infraMetrics, error) {
	var out infraMetrics
	drift, err := s.latestSampleField(ctx, "agent", "imageDrift", now)
	if err != nil {
		return out, err
	}
	out.ImageDrift = parseImageDrift(drift)
	sessions, err := s.latestSampleField(ctx, "automation", "sessions", now)
	if err != nil {
		return out, err
	}
	out.Automation = parseAutomationSessions(sessions)
	return out, nil
}

func (s *Store) latestSampleField(ctx context.Context, source, field string, now time.Time) ([]byte, error) {
	var raw []byte
	err := s.pool.QueryRow(quiet(ctx), `
		select metrics->$2 from obs.system_samples
		where source = $1 and occurred_at >= $3
		order by occurred_at desc limit 1`, source, field, now.Add(-infraSampleMaxAge)).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("alert metrics %s.%s: %w", source, field, err)
	}
	return raw, nil
}
