package observability

import (
	"context"
	"sync"
	"time"
)

type statusTrendCache struct {
	mu     sync.Mutex
	at     time.Time
	end    time.Time
	points []statusTrendPoint
}

func (s *Service) statusTrend(ctx context.Context, now time.Time) ([]statusTrendPoint, error) {
	c := &s.trendCache
	c.mu.Lock()
	defer c.mu.Unlock()
	end := now.Truncate(time.Hour)
	if c.end.Equal(end) && now.Sub(c.at) >= 0 && now.Sub(c.at) < time.Minute {
		return c.points, nil
	}
	queryCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	points, err := s.store.StatusTrend(queryCtx, end)
	if err != nil {
		return nil, err
	}
	if points == nil {
		points = []statusTrendPoint{}
	}
	c.points, c.end, c.at = points, end, now
	return points, nil
}
