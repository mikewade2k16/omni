package observability

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/emailview"
)

const (
	defaultMinSeverity      = sevHigh
	defaultRecurringPerDay  = 3
	defaultRecurringPerWeek = 5
	maxRecurringPerDay      = 50
	maxRecurringPerWeek     = 200

	recurringWindow     = 7 * 24 * time.Hour
	recurringNoticeGap  = 7 * 24 * time.Hour // no máximo 1 aviso "se repete" por semana por problema
	recurringCheckEvery = 5 * time.Minute
	recurringMaxPerTick = 5
)

// RecurringSettings define quando um problema que abre e fecha várias vezes vira o
// aviso "se repete". Enabled nil = ligado; zero nos limites = padrão (3 em 24 h, 5 em 7 dias).
type RecurringSettings struct {
	Enabled *bool `json:"enabled"`
	PerDay  int   `json:"perDay"`
	PerWeek int   `json:"perWeek"`
}

func (r RecurringSettings) on() bool { return r.Enabled == nil || *r.Enabled }

func (r RecurringSettings) withDefaults() RecurringSettings {
	enabled := r.on()
	out := RecurringSettings{Enabled: &enabled, PerDay: r.PerDay, PerWeek: r.PerWeek}
	if out.PerDay <= 0 {
		out.PerDay = defaultRecurringPerDay
	}
	if out.PerWeek <= 0 {
		out.PerWeek = defaultRecurringPerWeek
	}
	return out
}

// validateNotifyPolicy valida minSeverity e recurring da chave `alerts`.
func validateNotifyPolicy(f fieldErrors, out *AlertSettings) {
	out.MinSeverity = strings.TrimSpace(out.MinSeverity)
	if out.MinSeverity == "" {
		out.MinSeverity = defaultMinSeverity
	}
	if severityRank(out.MinSeverity) == 0 {
		f.add("minSeverity", "Use critical, high, medium ou low.")
	}
	out.Recurring = out.Recurring.withDefaults()
	if out.Recurring.PerDay < 2 || out.Recurring.PerDay > maxRecurringPerDay {
		f.add("recurring.perDay", fmt.Sprintf("Informe de 2 a %d vezes.", maxRecurringPerDay))
	}
	if out.Recurring.PerWeek < 2 || out.Recurring.PerWeek > maxRecurringPerWeek {
		f.add("recurring.perWeek", fmt.Sprintf("Informe de 2 a %d vezes.", maxRecurringPerWeek))
	}
}

// notifyPolicy decide quais itens da rodada viram e-mail na hora.
type notifyPolicy struct {
	Renotify    time.Duration
	MinSeverity string
	// Chronic: fingerprints com aviso "se repete" na última semana. Ocorrências não
	// críticas deles não geram e-mail (já foram avisados como problema recorrente).
	Chronic map[string]bool
}

// allows: abaixo da severidade mínima, só painel e resumo semanal; resolução só sai
// se a abertura foi avisada (notifyResolved já garante isso).
func (p notifyPolicy) allows(item notifyItem) bool {
	if item.Reason == reasonResolved {
		return true
	}
	min := p.MinSeverity
	if severityRank(min) == 0 {
		min = defaultMinSeverity
	}
	if severityRank(item.Alert.Severity) < severityRank(min) {
		return false
	}
	if item.Alert.Severity != sevCritical && p.Chronic[item.Alert.Fingerprint] && item.Reason != reasonEscalated {
		return false
	}
	return true
}

// recurringGroup é um problema (fingerprint) e suas aberturas na janela.
type recurringGroup struct {
	Fingerprint string
	Rule        string
	Severity    string // a mais alta da janela
	Latest      occurrence
	Day         int // aberturas nas últimas 24 h
	Week        int // aberturas nos últimos 7 dias
	AvgDuration time.Duration
	OpenNow     bool
	Notified    int // aberturas que chegaram a virar e-mail
	Daily       []int
	DailyLabels []string
}

// groupOccurrences agrupa por fingerprint e conta por janela e por dia (fuso BRT,
// 7 colunas terminando em `now`). Função pura.
func groupOccurrences(items []occurrence, now time.Time) []recurringGroup {
	index := map[string]*recurringGroup{}
	var order []string
	today := dayStart(now)
	for _, item := range items {
		group, ok := index[item.Fingerprint]
		if !ok {
			group = &recurringGroup{Fingerprint: item.Fingerprint, Rule: item.Rule, Daily: make([]int, 7)}
			for i := 0; i < 7; i++ {
				group.DailyLabels = append(group.DailyLabels, today.AddDate(0, 0, i-6).Format("02"))
			}
			index[item.Fingerprint] = group
			order = append(order, item.Fingerprint)
		}
		group.Week++
		if now.Sub(item.FirstSeen) <= 24*time.Hour {
			group.Day++
		}
		if severityRank(item.Severity) > severityRank(group.Severity) {
			group.Severity = item.Severity
		}
		if item.Open {
			group.OpenNow = true
		}
		if item.Notified {
			group.Notified++
		}
		end := now
		if item.ResolvedAt != nil {
			end = *item.ResolvedAt
		}
		group.AvgDuration += end.Sub(item.FirstSeen)
		if col := 6 - int(today.Sub(dayStart(item.FirstSeen)).Hours()/24); col >= 0 && col < 7 {
			group.Daily[col]++
		}
		group.Latest = item
	}
	out := make([]recurringGroup, 0, len(order))
	for _, fingerprint := range order {
		group := index[fingerprint]
		group.AvgDuration /= time.Duration(group.Week)
		out = append(out, *group)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Week > out[j].Week })
	return out
}

func dayStart(at time.Time) time.Time {
	local := at.In(brt)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, brt)
}

func (g recurringGroup) recurring(cfg RecurringSettings) bool {
	cfg = cfg.withDefaults()
	return g.Day >= cfg.PerDay || g.Week >= cfg.PerWeek
}

// dueRecurring: recorrentes sem aviso na última semana, sem alerta aberto silenciado.
func dueRecurring(groups []recurringGroup, cfg RecurringSettings, notices map[string]time.Time, silenced map[string]bool) []recurringGroup {
	var out []recurringGroup
	for _, group := range groups {
		if !group.recurring(cfg) || silenced[group.Fingerprint] {
			continue
		}
		if _, ok := notices[group.Fingerprint]; ok {
			continue
		}
		out = append(out, group)
		if len(out) == recurringMaxPerTick {
			break
		}
	}
	return out
}

func (g recurringGroup) alertRow() alertRow {
	return alertRow{Rule: g.Rule, Fingerprint: g.Fingerprint, Severity: g.Severity, Title: g.Latest.Title, Detail: g.Latest.Detail}
}

// composeRecurringEmail: o aviso "se repete" de um problema.
func composeRecurringEmail(group recurringGroup, cfg RecurringSettings, link string) composedEmail {
	cfg = cfg.withDefaults()
	text := describeAlert(group.alertRow())
	window := fmt.Sprintf("%d vezes nos últimos 7 dias", group.Week)
	if group.Day >= cfg.PerDay {
		window = fmt.Sprintf("%d vezes nas últimas 24 horas", group.Day)
		if group.Week > group.Day {
			window += fmt.Sprintf(" (%d na semana)", group.Week)
		}
	}
	intro := fmt.Sprintf("Aconteceu %s. Cada vez durou em média %s e melhorou sozinho, mas voltou. Quando algo se resolve tantas vezes, a causa não foi corrigida.",
		window, humanDuration(group.AvgDuration))
	if group.OpenNow {
		intro += " Agora está acontecendo de novo."
	}
	bars := make([]emailview.Bar, 0, len(group.Daily))
	for i, value := range group.Daily {
		bars = append(bars, emailview.Bar{Label: group.DailyLabels[i], Value: value, Highlight: value >= cfg.PerDay})
	}
	m := emailview.Message{
		Preheader: "Melhora sozinho e volta. A causa continua lá.",
		Tone:      emailview.ToneRecurring,
		Badge:     "Se repete",
		Eyebrow:   "Problema que se repete",
		Title:     text.Headline,
		Intro:     intro,
		Blocks: []emailview.Block{
			{Heading: "Vezes por dia, últimos 7 dias", Bars: bars, Box: true},
		},
		Note: "Este aviso sai no máximo 1 vez por semana para o mesmo problema. Até lá, as ocorrências não críticas dele não geram e-mail e aparecem no resumo semanal.",
		Technical: []string{fmt.Sprintf("%s · %d aberturas em 7 dias · %d em 24 h · duração média %s",
			group.Fingerprint, group.Week, group.Day, humanDuration(group.AvgDuration))},
		Footer: "Monitoramento do Omni.",
	}
	if text.Impact != "" {
		m.Blocks = append(m.Blocks, emailview.Block{Heading: "Quem sente", Text: text.Impact})
	}
	m.Blocks = append(m.Blocks, emailview.Block{Heading: "Sugestão", Text: "Vale abrir uma tarefa para investigar a causa. Não precisa ser agora, mas tende a piorar com o uso."})
	if link != "" {
		m.Primary = &emailview.Link{Label: "Ver histórico no painel", URL: link}
		m.FooterLink = &emailview.Link{Label: "Ajustar avisos", URL: link}
	}
	subject := fmt.Sprintf("Se repete: %s (%s)", lowerFirst(text.Headline), shortWindow(group, cfg))
	return composedEmail{Subject: subject, Message: m}
}

func shortWindow(group recurringGroup, cfg RecurringSettings) string {
	if group.Day >= cfg.PerDay {
		return fmt.Sprintf("%d vezes em 24 h", group.Day)
	}
	return fmt.Sprintf("%d vezes em 7 dias", group.Week)
}

// recurringTick manda os avisos "se repete" pendentes (no máximo a cada 5 min).
// Respeita o horário de silêncio; falha de envio tenta de novo na próxima checagem.
func (a *Alerts) recurringTick(ctx context.Context, now time.Time, st effectiveSettings, open []alertRow) {
	if !st.Alerts.Recurring.on() || !a.Configured() || inQuietHours(st.Alerts.QuietHours, now) {
		return
	}
	if !a.lastRecurringCheck.IsZero() && now.Sub(a.lastRecurringCheck) < recurringCheckEvery {
		return
	}
	a.lastRecurringCheck = now
	items, err := a.store.Occurrences(ctx, now.Add(-recurringWindow))
	if err != nil {
		a.logger.Warn("obs_recurring_read_failed", slog.Any("error", err))
		return
	}
	notices, err := a.store.RecurrenceNotices(ctx, now.Add(-recurringNoticeGap))
	if err != nil {
		a.logger.Warn("obs_recurring_read_failed", slog.Any("error", err))
		return
	}
	silenced := map[string]bool{}
	for _, row := range open {
		if silencedAt(row, now) {
			silenced[row.Fingerprint] = true
		}
	}
	to := a.recipients(st)
	for _, group := range dueRecurring(groupOccurrences(items, now), st.Alerts.Recurring, notices, silenced) {
		mail := renderEmail(st.Email.SubjectPrefix, composeRecurringEmail(group, st.Alerts.Recurring, a.cfg.panelLink()))
		if err := a.sender.SendHTML(ctx, to, mail.Subject, mail.Body, mail.HTML); err != nil {
			a.logger.Warn("obs_recurring_send_failed", slog.String("fingerprint", group.Fingerprint), slog.Any("error", err))
			return
		}
		if err := a.store.MarkRecurrenceNotified(ctx, group, now); err != nil {
			a.logger.Warn("obs_recurring_mark_failed", slog.Any("error", err))
			return
		}
	}
}

// chronicSet: fingerprints avisados como "se repete" na última semana.
func (a *Alerts) chronicSet(ctx context.Context, now time.Time) map[string]bool {
	notices, err := a.store.RecurrenceNotices(ctx, now.Add(-recurringNoticeGap))
	if err != nil {
		a.logger.Warn("obs_recurring_read_failed", slog.Any("error", err))
		return nil
	}
	out := make(map[string]bool, len(notices))
	for fingerprint := range notices {
		out[fingerprint] = true
	}
	return out
}
