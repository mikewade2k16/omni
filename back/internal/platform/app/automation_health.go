package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/automation"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/observability"
)

// Amostra de saude da Automacao (obs.system_samples source='automation'): estado de cada
// sessao da WAHA e desde quando ela esta fora de WORKING. Lida pela regra
// automation_whatsapp_down. Formato em observability/SPEC.md.
const (
	automationHealthInterval = 60 * time.Second
	automationHealthTimeout  = 20 * time.Second
	automationWorkingStatus  = "WORKING"
)

type automationHealthSession struct {
	automation.HealthSession
	NotWorkingSince *time.Time `json:"notWorkingSince,omitempty"`
}

type automationHealthSample struct {
	IntervalSeconds int                       `json:"intervalSeconds"`
	Sessions        []automationHealthSession `json:"sessions"`
	HealthError     string                    `json:"healthError,omitempty"`
}

type automationHealthCollector struct {
	pool     *pgxpool.Pool
	logger   *slog.Logger
	service  func() *automation.Service
	host     string
	since    map[string]time.Time // sessao -> primeira amostra fora de WORKING
	lastWarn time.Time
}

func (c *automationHealthCollector) run(ctx context.Context) {
	if host, err := os.Hostname(); err == nil {
		c.host = host
	}
	ticker := time.NewTicker(automationHealthInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.collect(ctx, time.Now().UTC())
		}
	}
}

func (c *automationHealthCollector) collect(parent context.Context, now time.Time) {
	svc := c.service()
	if svc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(observability.WithoutTracing(parent), automationHealthTimeout)
	defer cancel()
	sample := automationHealthSample{IntervalSeconds: int(automationHealthInterval / time.Second), Sessions: []automationHealthSession{}}
	sessions, err := svc.HealthSnapshot(ctx)
	if err != nil {
		sample.HealthError = observability.SanitizeText(err.Error(), 300)
		c.warn("automation_health_snapshot_failed", err)
	} else {
		sample.Sessions = c.track(sessions, now)
	}
	encoded, err := json.Marshal(sample)
	if err != nil {
		return
	}
	if _, err := c.pool.Exec(ctx, `insert into obs.system_samples (source, host, metrics) values ('automation', $1, $2::jsonb)`,
		c.host, string(encoded)); err != nil {
		c.warn("automation_health_write_failed", err)
	}
}

// track marca desde quando cada sessao esta fora de WORKING. Volta ao WORKING (ou some da
// lista) limpa a marca. Reinicio da API recomeca a contagem: atrasa o alerta, nunca o inventa.
func (c *automationHealthCollector) track(sessions []automation.HealthSession, now time.Time) []automationHealthSession {
	next := map[string]time.Time{}
	out := make([]automationHealthSession, 0, len(sessions))
	for _, session := range sessions {
		item := automationHealthSession{HealthSession: session}
		if session.Status != automationWorkingStatus || session.CheckError != "" {
			since, ok := c.since[session.Session]
			if !ok {
				since = now
			}
			next[session.Session] = since
			item.NotWorkingSince = &since
		}
		out = append(out, item)
	}
	c.since = next
	return out
}

// warn limita o log a 1 aviso por minuto.
func (c *automationHealthCollector) warn(message string, err error) {
	now := time.Now()
	if now.Sub(c.lastWarn) < time.Minute {
		return
	}
	c.lastWarn = now
	c.logger.Warn(message, slog.String("error", observability.SanitizeText(err.Error(), 300)))
}
