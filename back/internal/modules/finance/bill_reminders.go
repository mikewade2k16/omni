package finance

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/emailview"
)

const (
	stageBefore = "before"
	stageDue    = "due"
	stageAfter  = "after"

	reminderDaysBefore = 3
	reminderDaysAfter  = 1
	reminderHour       = 8 // a partir das 8h (America/Sao_Paulo)
	reminderEvery      = 15 * time.Minute
	reminderTimeout    = 60 * time.Second
)

// ReminderMailer é o transporte dos lembretes (platform/mailer).
type ReminderMailer interface {
	Configured() bool
	SendHTML(ctx context.Context, to []string, subject, textBody, htmlBody string) error
}

// daysUntil: dias de calendário entre hoje e o vencimento (negativo = venceu).
func daysUntil(today, due time.Time) int {
	a := dayStartBills(today)
	b := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, billsZone)
	return int(b.Sub(a).Hours() / 24)
}

// reminderStage: 3 dias antes até a véspera = before; no dia = due; de 1 a 3 dias
// depois = after (a folga cobre a API fora do ar no dia exato). Cada etapa sai uma
// vez por mês (ClaimReminder).
func reminderStage(today, due time.Time) (string, bool) {
	switch d := daysUntil(today, due); {
	case d >= 1 && d <= reminderDaysBefore:
		return stageBefore, true
	case d == 0:
		return stageDue, true
	case d <= -reminderDaysAfter && d >= -reminderDaysBefore:
		return stageAfter, true
	}
	return "", false
}

var weekdaysPT = []string{"domingo", "segunda", "terça", "quarta", "quinta", "sexta", "sábado"}

func longDate(at time.Time) string {
	return weekdaysPT[at.Weekday()] + ", " + at.Format("02/01/2006")
}

func billLink(base string, row billRow) string {
	if base == "" {
		return ""
	}
	query := url.Values{"conta": {row.FixedAccountID}, "periodo": {row.Period}}
	if row.CoreTenantID != "" {
		query.Set("escopo", row.CoreTenantID)
	}
	return base + "/finance?" + query.Encode()
}

// composeBillReminder monta o lembrete de uma conta. `others` são as outras contas
// não pagas do mesmo escopo e mês.
func composeBillReminder(row billRow, stage string, today time.Time, others []billRow, base string) (string, emailview.Message) {
	due := row.dueDate()
	days := daysUntil(today, due)
	amount := emailview.Money(row.Amount)
	var subject, badge string
	tone := emailview.ToneInfo
	switch {
	case stage == stageDue:
		subject, badge, tone = fmt.Sprintf("Vence hoje: %s, %s", row.Name, amount), "Vence hoje", emailview.ToneRecurring
	case stage == stageAfter && days == -1:
		subject, badge, tone = fmt.Sprintf("Conta em atraso: %s venceu ontem", row.Name), "Venceu ontem", emailview.ToneUrgent
	case stage == stageAfter:
		subject, badge, tone = fmt.Sprintf("Conta em atraso: %s venceu há %d dias", row.Name, -days), "Em atraso", emailview.ToneUrgent
	case days == 1:
		subject, badge = fmt.Sprintf("Conta a pagar amanhã: %s, %s", row.Name, amount), "Amanhã"
	default:
		subject, badge = fmt.Sprintf("Conta a pagar em %d dias: %s, %s", days, row.Name, amount), fmt.Sprintf("Em %d dias", days)
	}
	rows := []emailview.Row{
		{Label: "Valor", Value: amount, Strong: true},
		{Label: "Vence", Value: longDate(due), Strong: true},
	}
	if notes := strings.TrimSpace(row.Notes); notes != "" {
		rows = append(rows, emailview.Row{Label: "Observação", Value: notes})
	}
	m := emailview.Message{
		Preheader: fmt.Sprintf("Vence %s. Se já pagou, é só marcar no Finance.", longDate(due)),
		Brand:     "Omni Finance",
		Tone:      tone,
		Badge:     badge,
		Eyebrow:   "Despesa fixa",
		Title:     row.Name,
		Intro:     amount + " · vence " + longDate(due) + ".",
		Blocks:    []emailview.Block{{Rows: rows, Box: true}},
		Footer:    "Lembrete das despesas fixas do Finance.",
	}
	if next := nextReminders(stage, due); len(next) > 0 {
		m.Blocks = append(m.Blocks, emailview.Block{Heading: "Próximos lembretes desta conta", Steps: next})
	}
	if len(others) > 0 {
		extra := make([]emailview.Row, 0, len(others))
		for _, other := range others {
			extra = append(extra, emailview.Row{Label: other.Name + " · " + other.dueDate().Format("02/01"), Value: emailview.Money(other.Amount)})
		}
		m.Blocks = append(m.Blocks, emailview.Block{Heading: "Também este mês", Rows: extra})
	}
	if base != "" {
		m.Primary = &emailview.Link{Label: "Já paguei, marcar como paga", URL: billLink(base, row)}
		m.Secondary = &emailview.Link{Label: "Abrir no Finance", URL: base + "/finance"}
		m.FooterLink = &emailview.Link{Label: "Ajustar lembretes", URL: base + "/finance"}
	}
	m.Note = "Depois de marcar como paga, os lembretes desta conta param até o mês que vem."
	return subject, m
}

func nextReminders(stage string, due time.Time) []string {
	after := due.AddDate(0, 0, reminderDaysAfter).Format("02/01")
	switch stage {
	case stageBefore:
		return []string{fmt.Sprintf("No dia, %s, às %dh", due.Format("02/01"), reminderHour), after + ", se ainda não estiver paga"}
	case stageDue:
		return []string{after + ", se ainda não estiver paga"}
	}
	return nil
}

// billReminders é a rotina dos lembretes (uma goroutine por API).
type billReminders struct {
	store  BillStore
	mailer ReminderMailer
	admins AdminRecipients
	base   string // WEB_APP_URL sem barra final
	logger *slog.Logger
}

func (r *billReminders) run(ctx context.Context) {
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		r.safeTick(ctx, time.Now())
		timer.Reset(reminderEvery)
	}
}

func (r *billReminders) safeTick(parent context.Context, now time.Time) {
	defer func() {
		if recovered := recover(); recovered != nil {
			r.logger.Error("finance_bill_reminders_panic", slog.Any("panic", recovered))
		}
	}()
	ctx, cancel := context.WithTimeout(parent, reminderTimeout)
	defer cancel()
	if err := r.tick(ctx, now); err != nil {
		r.logger.Warn("finance_bill_reminders_failed", slog.Any("error", err))
	}
}

func scopeOf(row billRow) string { return row.AccountID + "|" + row.CoreTenantID + "|" + row.Period }

func (r *billReminders) tick(ctx context.Context, now time.Time) error {
	if r.mailer == nil || !r.mailer.Configured() || now.In(billsZone).Hour() < reminderHour {
		return nil
	}
	rows, err := r.store.ReminderCandidates(ctx, periodsAround(now))
	if err != nil {
		return err
	}
	admins := r.admins.list(ctx)
	unpaid := map[string][]billRow{}
	for _, row := range rows {
		if !row.paid() {
			unpaid[scopeOf(row)] = append(unpaid[scopeOf(row)], row)
		}
	}
	for _, row := range rows {
		stage, ok := reminderStage(now, row.dueDate())
		to := billRecipients(row, admins)
		if !ok || row.paid() || len(to) == 0 {
			continue
		}
		claimed, err := r.store.ClaimReminder(ctx, row, stage)
		if err != nil || !claimed {
			if err != nil {
				return err
			}
			continue
		}
		var others []billRow
		for _, other := range unpaid[scopeOf(row)] {
			if other.FixedAccountID != row.FixedAccountID && !other.dueDate().Before(dayStartBills(now)) {
				others = append(others, other)
			}
		}
		subject, message := composeBillReminder(row, stage, now, others, r.base)
		if err := r.send(ctx, to, subject, message); err != nil {
			if releaseErr := r.store.ReleaseReminder(ctx, row, stage); releaseErr != nil {
				r.logger.Warn("finance_bill_reminder_release_failed", slog.Any("error", releaseErr))
			}
			return err
		}
	}
	return nil
}

func (r *billReminders) send(ctx context.Context, to []string, subject string, message emailview.Message) error {
	html, err := emailview.HTML(message)
	if err != nil {
		html = ""
	}
	return r.mailer.SendHTML(ctx, to, subject, emailview.Text(message), html)
}
