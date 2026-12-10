package observability

import (
	"context"
	"encoding/json"
	"time"
)

// Status fornece estado atual e series agregadas curtas, sem logs ou queries brutas.
func (s *Service) Status(ctx context.Context) (map[string]any, error) {
	now := time.Now().UTC()
	raw, found, err := s.store.GetSetting(ctx, "vpsRuntime")
	if err != nil {
		return nil, err
	}
	var runtime json.RawMessage
	if found && json.Valid(raw) {
		runtime = raw
	}
	containers, err := s.store.latestContainers(ctx, now.Add(-10*time.Minute))
	if err != nil {
		return nil, err
	}
	agent, err := s.store.latestAgentSample(ctx)
	if err != nil {
		return nil, err
	}
	api, err := s.store.latestAPISample(ctx)
	if err != nil {
		return nil, err
	}
	alerts, err := s.store.ListAlerts(ctx, "open", 100)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(containers))
	for _, c := range containers {
		items = append(items, map[string]any{"name": c.Container, "state": c.State,
			"health": c.Health, "at": c.At, "expected": c.ShouldBeUp(), "memBytes": c.MemBytes, "cpuPct": c.CPUPct})
	}
	issues := make([]map[string]any, 0, len(alerts))
	for _, a := range alerts {
		issues = append(issues, map[string]any{"title": a.Title, "severity": a.Severity,
			"area": a.Area, "since": a.FirstSeen})
	}
	var agentAt *time.Time
	if agent != nil {
		agentAt = &agent.At
	}
	database := databaseArea(healthInputs{Now: now, API: api})
	if api != nil && api.Metrics.PG.MaxConnections <= 0 {
		database.Status, database.Summary = statusUnknown, "sem medicao recente do banco"
	}
	trend, trendErr := s.statusTrend(ctx, now)
	trendError := ""
	if trendErr != nil {
		trendError = "Historico temporariamente indisponivel; o estado atual continua sendo exibido."
	}
	slowLimit := defaultThreshold("slow_route")
	if s.alerts != nil {
		st := s.alerts.current(ctx, now)
		if rule := st.Alerts.Rules["slow_route"]; rule.Threshold != nil {
			slowLimit = *rule.Threshold
		}
	}
	disks := []diskMetric{}
	if agent != nil {
		disks = agent.Disk
	}
	audience, audienceErr := s.store.Audience(ctx, now)
	audience.OmniEnabled = s.runtime.Enabled()
	if audienceErr != nil {
		audience.Error = "Nao foi possivel atualizar a atividade dos visitantes."
	}
	return map[string]any{"generatedAt": now, "runtime": runtime, "containers": items,
		"agentAt": agentAt, "database": database, "issues": issues, "trend": trend,
		"trendEnd": now.Truncate(time.Hour), "trendError": trendError, "slowLimitMs": slowLimit, "disks": disks, "audience": audience}, nil
}
