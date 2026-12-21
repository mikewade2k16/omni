package observability

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrAlertsNotConfigured: sem SMTP ou sem destinatários em OBS_ALERT_EMAILS.
var ErrAlertsNotConfigured = errors.New("alerts not configured")

const emailNotConfigured = "email nao configurado"

// Sender é o transporte de e-mail (implementado por platform/mailer). SendHTML manda
// texto + HTML (multipart/alternative).
type Sender interface {
	Configured() bool
	Send(ctx context.Context, to []string, subject, textBody string) error
	SendHTML(ctx context.Context, to []string, subject, textBody, htmlBody string) error
}

type AlertConfig struct {
	Enabled    bool
	Recipients []string
	Renotify   time.Duration
	Interval   time.Duration
	LinkBase   string // URL pública do web, sem barra final
}

// AlertConfigFromEnv lê OBS_ALERT_EMAILS, OBS_ALERT_RENOTIFY_MINUTES (60),
// OBS_ALERT_INTERVAL (60s) e OBS_ALERTS_ENABLED (true).
func AlertConfigFromEnv(webAppURL string) AlertConfig {
	cfg := AlertConfig{
		Enabled:  true,
		Renotify: 60 * time.Minute,
		Interval: 60 * time.Second,
		LinkBase: strings.TrimRight(strings.TrimSpace(webAppURL), "/"),
	}
	if value, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("OBS_ALERTS_ENABLED"))); err == nil {
		cfg.Enabled = value
	}
	if minutes, err := strconv.Atoi(strings.TrimSpace(os.Getenv("OBS_ALERT_RENOTIFY_MINUTES"))); err == nil && minutes > 0 {
		cfg.Renotify = time.Duration(minutes) * time.Minute
	}
	if interval, err := time.ParseDuration(strings.TrimSpace(os.Getenv("OBS_ALERT_INTERVAL"))); err == nil && interval >= time.Second {
		cfg.Interval = interval
	}
	for _, part := range strings.Split(os.Getenv("OBS_ALERT_EMAILS"), ",") {
		if part = strings.TrimSpace(part); part != "" {
			cfg.Recipients = append(cfg.Recipients, part)
		}
	}
	return cfg
}

func (c AlertConfig) panelLink() string {
	if c.LinkBase == "" {
		return ""
	}
	return c.LinkBase + "/manage/observabilidade"
}

// Alerts é o motor: avalia as regras, mantém obs.alerts e notifica por e-mail.
type Alerts struct {
	store  *Store
	sender Sender
	cfg    AlertConfig
	logger *slog.Logger

	settings *settingsProvider // configurações do painel (cache de 60 s)

	// heldResolved: resoluções ocorridas no horário de silêncio, enviadas ao fim dele
	// (só em memória: um reinício da API as perde).
	heldResolved []notifyItem

	bills FinanceBills // contas do Finance no resumo semanal (opcional)

	// lastRecurringCheck limita a busca de problemas recorrentes a cada 5 min.
	lastRecurringCheck time.Time

	mu     sync.Mutex
	cancel context.CancelFunc
}

func NewAlerts(store *Store, sender Sender, cfg AlertConfig, logger *slog.Logger) *Alerts {
	if logger == nil {
		logger = slog.Default()
	}
	alerts := &Alerts{store: store, sender: sender, cfg: cfg, logger: logger}
	if store != nil {
		alerts.settings = newSettingsProvider(store, cfg)
	}
	return alerts
}

// current devolve as configurações em vigor (cache de 60 s). Falha de leitura mantém
// a última leitura (ou o padrão) e só registra o aviso.
func (a *Alerts) current(ctx context.Context, now time.Time) effectiveSettings {
	if a.settings == nil {
		return a.settings.Peek()
	}
	st, err := a.settings.Get(ctx, now)
	if err != nil {
		a.logger.Warn("obs_alert_settings_read_failed", slog.Any("error", err))
	}
	return st
}

// recipients: destinatários dos alertas (banco; vazio = OBS_ALERT_EMAILS).
func (a *Alerts) recipients(st effectiveSettings) []string {
	return recipientsFor(st.Alerts.Recipients, a.cfg.Recipients)
}

// Configured: canal de e-mail utilizável (SMTP + ao menos um destinatário).
func (a *Alerts) Configured() bool {
	return a != nil && a.sender != nil && a.sender.Configured() && a.RecipientCount() > 0
}

func (a *Alerts) RecipientCount() int {
	if a == nil {
		return 0
	}
	return len(a.recipients(a.settings.Peek()))
}

// InvalidateSettings força a releitura das configurações (depois de um PUT).
func (a *Alerts) InvalidateSettings() {
	if a != nil && a.settings != nil {
		a.settings.Invalidate()
	}
}

// Start liga o laço em segundo plano. Sem efeito se desabilitado ou já iniciado.
func (a *Alerts) Start(parent context.Context) {
	if a == nil || !a.cfg.Enabled {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	a.cancel = cancel
	go a.loop(ctx)
}

func (a *Alerts) Stop() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
}

func (a *Alerts) loop(ctx context.Context) {
	// Espera o coletor gravar a primeira amostra antes de avaliar collector_silent.
	select {
	case <-ctx.Done():
		return
	case <-time.After(30 * time.Second):
	}
	ticker := time.NewTicker(a.cfg.Interval)
	defer ticker.Stop()
	for {
		a.safeTick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *Alerts) safeTick(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			a.logger.Error("obs_alerts_panic", slog.Any("panic", recovered))
		}
	}()
	tickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := a.Tick(tickCtx, time.Now().UTC()); err != nil && ctx.Err() == nil {
		a.logger.Warn("obs_alerts_tick_failed", slog.Any("error", err))
	}
	a.weeklyTick(ctx, time.Now().UTC())
}

// syncPlan é o resultado puro da comparação entre condições ativas e alertas abertos.
type syncPlan struct {
	Insert  []condition
	Update  []updateItem
	Resolve []alertRow
}

type updateItem struct {
	Row  alertRow
	Cond condition
}

func planSync(conds []condition, open []alertRow) syncPlan {
	byFingerprint := make(map[string]alertRow, len(open))
	for _, row := range open {
		byFingerprint[row.Fingerprint] = row
	}
	var plan syncPlan
	active := make(map[string]bool, len(conds))
	for _, c := range conds {
		fingerprint := c.Fingerprint()
		if active[fingerprint] {
			continue
		}
		active[fingerprint] = true
		if row, ok := byFingerprint[fingerprint]; ok {
			plan.Update = append(plan.Update, updateItem{Row: row, Cond: c})
		} else {
			plan.Insert = append(plan.Insert, c)
		}
	}
	for _, row := range open {
		if !active[row.Fingerprint] {
			plan.Resolve = append(plan.Resolve, row)
		}
	}
	return plan
}

func withMeasured(c condition) condition {
	detail := make(map[string]any, len(c.Detail)+1)
	for key, value := range c.Detail {
		detail[key] = value
	}
	detail["measured"] = c.Measured
	c.Detail = detail
	return c
}

// Tick faz uma rodada: avalia, sincroniza obs.alerts e notifica.
func (a *Alerts) Tick(ctx context.Context, now time.Time) error {
	metrics, err := a.store.AlertMetrics(ctx, now)
	if err != nil {
		return err
	}
	st := a.current(ctx, now)
	conds := evaluateRulesWith(metrics, st.Alerts.Rules)
	open, err := a.store.ListAlerts(ctx, "open", 500)
	if err != nil {
		return err
	}
	plan := planSync(conds, open)
	policy := notifyPolicy{
		Renotify:    time.Duration(st.Alerts.RenotifyMinutes) * time.Minute,
		MinSeverity: st.Alerts.MinSeverity,
		Chronic:     a.chronicSet(ctx, now),
	}
	items, err := a.applyPlan(ctx, plan, now, policy)
	if err != nil {
		return err
	}
	dispatchErr := a.dispatch(ctx, items, now, st)
	a.recurringTick(ctx, now, st, open)
	return dispatchErr
}

// applyPlan grava a rodada e devolve só o que vira e-mail agora (notifyPolicy):
// abaixo da severidade mínima e ocorrências não críticas de problema já avisado como
// recorrente ficam para o painel e o resumo semanal.
func (a *Alerts) applyPlan(ctx context.Context, plan syncPlan, now time.Time, policy notifyPolicy) ([]notifyItem, error) {
	renotify := policy.Renotify
	var items []notifyItem
	for _, c := range plan.Insert {
		c = withMeasured(c)
		id, err := a.store.InsertAlert(ctx, c, now)
		if err != nil {
			return nil, err
		}
		row := alertRow{ID: id, Rule: c.Rule, Fingerprint: c.Fingerprint(), Severity: c.Severity, Area: c.Area, Title: c.Title,
			Detail: c.Detail, Status: "open", FirstSeen: now, LastSeen: now}
		if item := (notifyItem{Alert: row, Reason: reasonOpened}); policy.allows(item) {
			items = append(items, item)
		}
	}
	for _, update := range plan.Update {
		c := withMeasured(update.Cond)
		reason := notifyReason(update.Row, c.Severity, now, renotify)
		if err := a.store.UpdateAlert(ctx, update.Row.ID, c, now); err != nil {
			return nil, err
		}
		row := update.Row
		row.Severity, row.Title, row.LastSeen = c.Severity, c.Title, now
		row.Detail = c.Detail
		if raw, ok := update.Row.Detail["_notify"]; ok {
			row.Detail["_notify"] = raw
		}
		if item := (notifyItem{Alert: row, Reason: reason}); reason != "" && policy.allows(item) {
			items = append(items, item)
		}
	}
	for _, row := range plan.Resolve {
		if err := a.store.ResolveAlert(ctx, row.ID, now); err != nil {
			return nil, err
		}
		if notifyResolved(row, now) {
			resolvedAt := now
			row.ResolvedAt = &resolvedAt
			items = append(items, notifyItem{Alert: row, Reason: reasonResolved})
		}
	}
	return items, nil
}

// dispatch envia os itens da rodada no layout configurado. Horário de silêncio: o que
// não passa fica retido sem ser marcado como notificado (o motor o reavalia a cada
// rodada e o acumulado sai ao fim do silêncio); resoluções ficam em heldResolved.
func (a *Alerts) dispatch(ctx context.Context, items []notifyItem, now time.Time, st effectiveSettings) error {
	items = a.withHeldResolved(items, st.Alerts.QuietHours, now)
	if len(items) == 0 {
		return nil
	}
	if !a.Configured() {
		for _, item := range items {
			if item.Reason == reasonResolved {
				continue
			}
			if current := item.Alert.LastNotifyError; current != nil && *current == emailNotConfigured {
				continue
			}
			if err := a.store.MarkNotifyError(ctx, item.Alert, emailNotConfigured, now); err != nil {
				return err
			}
		}
		return nil
	}
	send, held := splitQuiet(items, st.Alerts.QuietHours, now)
	for _, item := range held {
		if item.Reason == reasonResolved {
			a.holdResolved(item)
		}
	}
	if len(send) == 0 {
		return nil
	}
	emails := buildEmails(send, emailOptions{Link: a.cfg.panelLink(), Layout: st.Email,
		Renotify: time.Duration(st.Alerts.RenotifyMinutes) * time.Minute, Now: now})
	var sendErr error
	to := a.recipients(st)
	for _, email := range emails {
		if err := a.sender.SendHTML(ctx, to, email.Subject, email.Body, email.HTML); err != nil {
			sendErr = err
			break
		}
	}
	for _, item := range send {
		if err := a.record(ctx, item, sendErr, now); err != nil {
			return err
		}
	}
	if sendErr != nil {
		return fmt.Errorf("send alert email: %w", sendErr)
	}
	return nil
}

const maxHeldResolved = 100

func (a *Alerts) holdResolved(item notifyItem) {
	for _, held := range a.heldResolved {
		if held.Alert.ID == item.Alert.ID {
			return
		}
	}
	if len(a.heldResolved) < maxHeldResolved {
		a.heldResolved = append(a.heldResolved, item)
	}
}

// withHeldResolved junta as resoluções retidas quando o silêncio acabou.
func (a *Alerts) withHeldResolved(items []notifyItem, q QuietHours, now time.Time) []notifyItem {
	if len(a.heldResolved) == 0 || inQuietHours(q, now) {
		return items
	}
	merged := append(append([]notifyItem{}, a.heldResolved...), items...)
	a.heldResolved = nil
	return merged
}

func (a *Alerts) record(ctx context.Context, item notifyItem, sendErr error, now time.Time) error {
	if sendErr != nil {
		return a.store.MarkNotifyError(ctx, item.Alert, truncateError(sendErr), now)
	}
	if item.Reason == reasonResolved {
		return nil
	}
	return a.store.MarkNotified(ctx, item.Alert.ID, item.Alert.Severity, now)
}

func truncateError(err error) string {
	text := err.Error()
	if len(text) > 300 {
		text = text[:300]
	}
	return text
}

// SendTest envia o e-mail de teste (POST /alerts/test).
func (a *Alerts) SendTest(ctx context.Context) error {
	if !a.Configured() {
		return ErrAlertsNotConfigured
	}
	now := time.Now()
	st := a.current(ctx, now)
	mail := testEmail(st.Email.SubjectPrefix, a.cfg.panelLink(), now)
	return a.sender.SendHTML(ctx, a.recipients(st), mail.Subject, mail.Body, mail.HTML)
}
