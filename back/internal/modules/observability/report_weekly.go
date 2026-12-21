package observability

import (
	"fmt"
	"sort"
	"strings"
	"time"

	platformobs "github.com/mikewade2k16/lista-da-vez/back/internal/platform/observability"
)

const (
	weeklyCatchUp     = 24 * time.Hour   // depois disso sem envio, espera a próxima semana
	weeklyRetryAfter  = 15 * time.Minute // intervalo entre tentativas que falharam
	weeklyMaxListed   = 5
	weeklyMaxImproved = 3
)

// compareRoutes devolve as rotas que pioraram (maior aumento de p95 primeiro) e as que
// melhoraram, entre a semana anterior e a atual. Só rotas com volume nas duas semanas e
// variação relevante (>= 20% e >= 50 ms).
func compareRoutes(cur, prev map[string]routeWeek) (worse, better []routeDelta) {
	for route, now := range cur {
		before, ok := prev[route]
		if !ok || now.Calls < routeMinCalls || before.Calls < routeMinCalls {
			continue
		}
		delta := routeDelta{
			Route:   route,
			CurP95:  platformobs.PercentileFromBuckets(now.Buckets, 0.95),
			PrevP95: platformobs.PercentileFromBuckets(before.Buckets, 0.95),
			Calls:   now.Calls,
		}
		diff := delta.CurP95 - delta.PrevP95
		switch {
		case diff >= routeMinDeltaMs && delta.CurP95 >= delta.PrevP95*(1+routeMinChange):
			worse = append(worse, delta)
		case -diff >= routeMinDeltaMs && delta.CurP95 <= delta.PrevP95*(1-routeMinChange):
			better = append(better, delta)
		}
	}
	sort.Slice(worse, func(i, j int) bool {
		a, b := worse[i], worse[j]
		if a.CurP95-a.PrevP95 != b.CurP95-b.PrevP95 {
			return a.CurP95-a.PrevP95 > b.CurP95-b.PrevP95
		}
		return a.Route < b.Route
	})
	sort.Slice(better, func(i, j int) bool {
		a, b := better[i], better[j]
		if a.PrevP95-a.CurP95 != b.PrevP95-b.CurP95 {
			return a.PrevP95-a.CurP95 > b.PrevP95-b.CurP95
		}
		return a.Route < b.Route
	})
	return truncateDeltas(worse, weeklyMaxListed), truncateDeltas(better, weeklyMaxImproved)
}

func truncateDeltas(list []routeDelta, limit int) []routeDelta {
	if len(list) > limit {
		return list[:limit]
	}
	return list
}

// weeklyDue decide se o relatório semanal deve sair agora: ligado, depois do dia/hora
// da semana corrente (no fuso configurado), dentro de 24 h desse horário (recuperação
// de uma API fora do ar), ainda não enviado nesta semana e fora do intervalo entre
// tentativas que falharam.
func weeklyDue(cfg WeeklySettings, state weeklyState, now time.Time) bool {
	if !cfg.Enabled {
		return false
	}
	loc, err := loadZone(cfg.Timezone)
	if err != nil {
		return false
	}
	scheduled := lastScheduled(cfg, now.In(loc))
	if now.Before(scheduled) || now.Sub(scheduled) >= weeklyCatchUp {
		return false
	}
	if state.LastSentAt != nil && !state.LastSentAt.Before(scheduled) {
		return false
	}
	if state.LastAttemptAt != nil && now.Sub(*state.LastAttemptAt) < weeklyRetryAfter {
		return false
	}
	return true
}

// lastScheduled é o último "dia da semana + hora cheia" que já passou (ou é agora).
func lastScheduled(cfg WeeklySettings, local time.Time) time.Time {
	back := (int(local.Weekday()) - cfg.Weekday + 7) % 7
	at := time.Date(local.Year(), local.Month(), local.Day()-back, cfg.Hour, 0, 0, 0, local.Location())
	if at.After(local) {
		at = time.Date(local.Year(), local.Month(), local.Day()-back-7, cfg.Hour, 0, 0, 0, local.Location())
	}
	return at
}

func pctChange(current, previous float64) string {
	if previous <= 0 {
		return "sem base de comparação"
	}
	change := (current - previous) / previous * 100
	return fmt.Sprintf("%+.0f%%", change)
}

func formatRate(errors, total int64) string {
	if total == 0 {
		return "sem requisições"
	}
	return fmt.Sprintf("%.2f%% (%d de %d)", float64(errors)/float64(total)*100, errors, total)
}

var weeklySeverities = []string{sevCritical, sevHigh, sevMedium, sevLow}

func severityCounts(counts map[string]int64) string {
	var parts []string
	for _, severity := range weeklySeverities {
		if counts[severity] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[severity], strings.ToLower(severityLabel(severity))))
		}
	}
	if len(parts) == 0 {
		return "nenhum"
	}
	return strings.Join(parts, ", ")
}

func sumCounts(counts map[string]int64) int64 {
	var total int64
	for _, value := range counts {
		total += value
	}
	return total
}

func ruleLabel(rule string) string {
	if item, ok := catalogItem(rule); ok {
		return item.Label
	}
	return rule
}
