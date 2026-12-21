package observability

import (
	"context"
	"log/slog"
	"time"
)

const weeklyTimeout = 60 * time.Second

// weeklyTick envia o relatório semanal quando chega o dia e a hora configurados
// (uma vez por semana). Roda depois de cada rodada de alertas; falhas só registram
// o estado e tentam de novo depois de 15 min, dentro de 24 h do horário.
func (a *Alerts) weeklyTick(ctx context.Context, now time.Time) {
	defer func() {
		if recovered := recover(); recovered != nil {
			a.logger.Error("obs_weekly_report_panic", slog.Any("panic", recovered))
		}
	}()
	st := a.current(ctx, now)
	if !st.Weekly.Enabled {
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	state, err := a.store.GetWeeklyState(readCtx)
	cancel()
	if err != nil {
		a.logger.Warn("obs_weekly_state_read_failed", slog.Any("error", err))
		return
	}
	if !weeklyDue(st.Weekly, state, now) {
		return
	}
	sendCtx, cancelSend := context.WithTimeout(ctx, weeklyTimeout)
	defer cancelSend()
	if err := a.sendWeekly(sendCtx, st, now); err != nil {
		a.logger.Warn("obs_weekly_report_failed", slog.Any("error", err))
		state.LastAttemptAt, state.LastError = &now, truncateError(err)
		if putErr := a.store.PutWeeklyState(sendCtx, state); putErr != nil {
			a.logger.Warn("obs_weekly_state_write_failed", slog.Any("error", putErr))
		}
	}
}

// FinanceBills é a porta para as contas fixas do Finance no resumo semanal. Só entram
// as contas cujos lembretes vão para algum dos destinatários do resumo (isolamento:
// cada um vê no resumo as contas que já recebe por lembrete).
type FinanceBills interface {
	UpcomingBills(ctx context.Context, recipients []string, from, to time.Time) ([]UpcomingBill, error)
}

// WithBills liga a seção "Contas desta semana" do resumo.
func (a *Alerts) WithBills(bills FinanceBills) *Alerts {
	if a != nil {
		a.bills = bills
	}
	return a
}

// AdminRecipients: e-mails do administrador (os dos alertas; vazio no banco = env).
// O Finance os usa para os lembretes das contas de infraestrutura.
func (a *Alerts) AdminRecipients(ctx context.Context) []string {
	if a == nil {
		return nil
	}
	return a.recipients(a.current(ctx, time.Now()))
}

// weeklyRecipients: os do relatório ou, vazios, os dos alertas.
func (a *Alerts) weeklyRecipients(st effectiveSettings) []string {
	return recipientsFor(st.Weekly.Recipients, a.recipients(st))
}

// PreviewWeekly monta o relatório com os dados de agora (sem enviar).
func (a *Alerts) PreviewWeekly(ctx context.Context) (outgoingEmail, error) {
	now := time.Now().UTC()
	return a.buildWeekly(ctx, a.current(ctx, now), now)
}

func (a *Alerts) buildWeekly(ctx context.Context, st effectiveSettings, now time.Time) (outgoingEmail, error) {
	loc, err := loadZone(st.Weekly.Timezone)
	if err != nil {
		return outgoingEmail{}, err
	}
	data, err := a.store.WeeklyReportData(ctx, now, now.In(loc).Format("2006-01-02"))
	if err != nil {
		return outgoingEmail{}, err
	}
	if a.bills != nil {
		// Conta que não carrega não impede o resumo: sai sem a seção.
		bills, billsErr := a.bills.UpcomingBills(ctx, a.weeklyRecipients(st), now, now.AddDate(0, 0, 7))
		if billsErr != nil {
			a.logger.Warn("obs_weekly_bills_failed", slog.Any("error", billsErr))
		}
		data.Bills = bills
	}
	return buildWeeklyReport(data, st.Email.SubjectPrefix, a.cfg.panelLink(), loc, st.Alerts.Recurring), nil
}

// SendWeeklyNow envia o relatório agora (POST /reports/weekly/send) e o conta como o
// desta semana.
func (a *Alerts) SendWeeklyNow(ctx context.Context) error {
	now := time.Now().UTC()
	return a.sendWeekly(ctx, a.current(ctx, now), now)
}

func (a *Alerts) sendWeekly(ctx context.Context, st effectiveSettings, now time.Time) error {
	to := a.weeklyRecipients(st)
	if a.sender == nil || !a.sender.Configured() || len(to) == 0 {
		return ErrAlertsNotConfigured
	}
	mail, err := a.buildWeekly(ctx, st, now)
	if err != nil {
		return err
	}
	if err := a.sender.SendHTML(ctx, to, mail.Subject, mail.Body, mail.HTML); err != nil {
		return err
	}
	return a.store.PutWeeklyState(ctx, weeklyState{LastSentAt: &now})
}
