package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/realtime"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/observability"
)

// Amostra de saude do omnichannel (obs.system_samples source='omnichannel'), lida pelas
// regras de alerta e pelo painel de observabilidade. Formato em observability/SPEC.md.
const (
	omnichannelHealthInterval = 60 * time.Second
	omnichannelHealthTimeout  = 10 * time.Second
)

type omnichannelHealthSample struct {
	IntervalSeconds int                         `json:"intervalSeconds"`
	Realtime        omnichannelRealtimeWindow   `json:"realtime"`
	Health          *omnichannel.HealthSnapshot `json:"health,omitempty"`
	HealthError     string                      `json:"healthError,omitempty"`
	HTTP            *omnichannelHTTPWindow      `json:"http,omitempty"`
}

// omnichannelRealtimeWindow: gauges do momento + deltas da janela (nao acumulados), para o
// painel e as regras lerem cada amostra isoladamente.
type omnichannelRealtimeWindow struct {
	Enabled           bool                                      `json:"enabled"`
	Connections       int                                       `json:"connections"`
	ConnectedUsers    int                                       `json:"connectedUsers"`
	ConnectedAccounts int                                       `json:"connectedAccounts"`
	QueueDepth        int                                       `json:"queueDepth"`
	Changes           int64                                     `json:"changes"`
	Coalesced         int64                                     `json:"coalesced"`
	QueueFull         int64                                     `json:"queueFull"`
	NoAudience        int64                                     `json:"noAudience"`
	Processed         int64                                     `json:"processed"`
	TargetLookups     int64                                     `json:"targetLookups"`
	VisibilityLoads   int64                                     `json:"visibilityLoads"`
	Projections       int64                                     `json:"projections"`
	ProjectionErrors  int64                                     `json:"projectionErrors"`
	Frames            int64                                     `json:"frames"`
	Bytes             int64                                     `json:"bytes"`
	Dropped           int64                                     `json:"dropped"`
	Invalidations     int64                                     `json:"invalidations"`
	Opened            int64                                     `json:"opened"`
	Closed            int64                                     `json:"closed"`
	AvgLatencyMS      float64                                   `json:"avgLatencyMs"`
	MaxLatencyMS      int64                                     `json:"maxLatencyMs"`
	Users             []realtime.OmnichannelRealtimeUserTraffic `json:"users"`
}

// omnichannelHTTPWindow: trafego REST do modulo na ultima hora (agregado completo
// obs.http_route_hourly, nao a amostra de requisicoes) e webhooks do provider.
type omnichannelHTTPWindow struct {
	Calls1h       int64   `json:"calls1h"`
	Errors4xx1h   int64   `json:"errors4xx1h"`
	Errors5xx1h   int64   `json:"errors5xx1h"`
	AvgMS1h       float64 `json:"avgMs1h"`
	Queries1h     int64   `json:"queries1h"`
	Webhooks1h    int64   `json:"webhooks1h"`
	Webhook5xx1h  int64   `json:"webhook5xx1h"`
	HeaviestRoute string  `json:"heaviestRoute"`
	HeaviestCalls int64   `json:"heaviestCalls"`
	HeaviestAvgMS float64 `json:"heaviestAvgMs"`
}

type omnichannelHealthCollector struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	realtime func() realtime.OmnichannelRealtimeStats
	service  func() *omnichannel.Service
	host     string
	prev     realtime.OmnichannelRealtimeStats
	hasPrev  bool
	lastWarn time.Time
}

func (c *omnichannelHealthCollector) run(ctx context.Context) {
	if host, err := os.Hostname(); err == nil {
		c.host = host
	}
	ticker := time.NewTicker(omnichannelHealthInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collect(ctx)
		}
	}
}

func (c *omnichannelHealthCollector) collect(parent context.Context) {
	ctx, cancel := context.WithTimeout(observability.WithoutTracing(parent), omnichannelHealthTimeout)
	defer cancel()

	sample := omnichannelHealthSample{IntervalSeconds: int(omnichannelHealthInterval / time.Second)}
	sample.Realtime = c.realtimeWindow()
	if svc := c.service(); svc != nil {
		snapshot, err := svc.HealthSnapshot(ctx)
		if err != nil {
			sample.HealthError = observability.SanitizeText(err.Error(), 300)
			c.warn("omnichannel_health_snapshot_failed", err)
		} else {
			sample.Health = &snapshot
		}
	}
	if http, err := c.httpWindow(ctx); err != nil {
		c.warn("omnichannel_health_http_failed", err)
	} else {
		sample.HTTP = http
	}
	encoded, err := json.Marshal(sample)
	if err != nil {
		return
	}
	if _, err := c.pool.Exec(ctx, `insert into obs.system_samples (source, host, metrics) values ('omnichannel', $1, $2::jsonb)`,
		c.host, string(encoded)); err != nil {
		c.warn("omnichannel_health_write_failed", err)
	}
}

func (c *omnichannelHealthCollector) realtimeWindow() omnichannelRealtimeWindow {
	cur := c.realtime()
	out := omnichannelRealtimeWindow{
		Enabled: cur.Enabled, Connections: cur.Connections, ConnectedUsers: cur.ConnectedUsers,
		ConnectedAccounts: cur.ConnectedAccounts, QueueDepth: cur.QueueDepth,
		MaxLatencyMS: cur.FanoutLatencyMsMax, Users: cur.Users,
	}
	if out.Users == nil {
		out.Users = []realtime.OmnichannelRealtimeUserTraffic{}
	}
	if c.hasPrev {
		p := c.prev
		d := func(now, before int64) int64 {
			if now < before {
				return 0
			}
			return now - before
		}
		out.Changes = d(cur.ChangesQueued, p.ChangesQueued)
		out.Coalesced = d(cur.ChangesCoalesced, p.ChangesCoalesced)
		out.QueueFull = d(cur.ChangesQueueFull, p.ChangesQueueFull)
		out.NoAudience = d(cur.ChangesNoAudience, p.ChangesNoAudience)
		out.Processed = d(cur.ChangesProcessed, p.ChangesProcessed)
		out.TargetLookups = d(cur.TargetLookups, p.TargetLookups)
		out.VisibilityLoads = d(cur.VisibilityLoads, p.VisibilityLoads)
		out.Projections = d(cur.Projections, p.Projections)
		out.ProjectionErrors = d(cur.ProjectionErrors, p.ProjectionErrors)
		out.Frames = d(cur.FramesSent, p.FramesSent)
		out.Bytes = d(cur.BytesSent, p.BytesSent)
		out.Dropped = d(cur.FramesDropped, p.FramesDropped)
		out.Invalidations = d(cur.InvalidationsSent, p.InvalidationsSent)
		out.Opened = d(cur.ConnectionsOpened, p.ConnectionsOpened)
		out.Closed = d(cur.ConnectionsClosed, p.ConnectionsClosed)
		if processed := out.Processed; processed > 0 {
			out.AvgLatencyMS = float64(d(cur.FanoutLatencyMsSum, p.FanoutLatencyMsSum)) / float64(processed)
		}
	}
	c.prev, c.hasPrev = cur, true
	return out
}

func (c *omnichannelHealthCollector) httpWindow(ctx context.Context) (*omnichannelHTTPWindow, error) {
	out := &omnichannelHTTPWindow{}
	if err := c.pool.QueryRow(ctx, `
		select coalesce(sum(calls) filter (where path_module = 'omnichannel'), 0)::bigint,
		       coalesce(sum(errors_4xx) filter (where path_module = 'omnichannel'), 0)::bigint,
		       coalesce(sum(errors_5xx) filter (where path_module = 'omnichannel'), 0)::bigint,
		       coalesce(sum(total_ms) filter (where path_module = 'omnichannel')
		                / nullif(sum(calls) filter (where path_module = 'omnichannel'), 0), 0)::float8,
		       coalesce(sum(queries_total) filter (where path_module = 'omnichannel'), 0)::bigint,
		       coalesce(sum(calls) filter (where route like '% /v1/webhooks/omnichannel/%'), 0)::bigint,
		       coalesce(sum(errors_5xx) filter (where route like '% /v1/webhooks/omnichannel/%'), 0)::bigint
		  from obs.http_route_hourly
		 where bucket >= date_trunc('hour', now() - interval '1 hour')`).Scan(
		&out.Calls1h, &out.Errors4xx1h, &out.Errors5xx1h, &out.AvgMS1h, &out.Queries1h,
		&out.Webhooks1h, &out.Webhook5xx1h); err != nil {
		return nil, err
	}
	err := c.pool.QueryRow(ctx, `
		select route, sum(calls)::bigint, (sum(total_ms) / nullif(sum(calls), 0))::float8
		  from obs.http_route_hourly
		 where path_module = 'omnichannel' and bucket >= date_trunc('hour', now() - interval '1 hour')
		 group by route
		 order by sum(total_ms) desc
		 limit 1`).Scan(&out.HeaviestRoute, &out.HeaviestCalls, &out.HeaviestAvgMS)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	return out, nil
}

// warn limita o log a 1 aviso por minuto (banco fora nao inunda o log).
func (c *omnichannelHealthCollector) warn(message string, err error) {
	now := time.Now()
	if now.Sub(c.lastWarn) < time.Minute {
		return
	}
	c.lastWarn = now
	c.logger.Warn(message, slog.String("error", observability.SanitizeText(err.Error(), 300)))
}
