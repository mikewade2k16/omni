package app

import (
	"context"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/finance"
	observabilitymodule "github.com/mikewade2k16/lista-da-vez/back/internal/modules/observability"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/config"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/mailer"
)

// newNoticeMailer: o SMTP dos avisos (alertas da observabilidade e lembretes de
// contas do Finance), com os mesmos SMTP_* do auth.
func newNoticeMailer(cfg config.Config) *mailer.Mailer {
	return mailer.New(mailer.Config{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword,
		FromEmail: cfg.SMTPFromEmail, FromName: cfg.SMTPFromName, TLSMode: mailer.TLSMode(cfg.SMTPTLSMode),
		InsecureSkipVerify: cfg.SMTPInsecureSkipVerify, Timeout: cfg.SMTPTimeout,
	})
}

// financeWeeklyBills leva as contas fixas do Finance ao resumo semanal da
// observabilidade. O módulo é ligado depois (é criado mais adiante no boot); sem ele,
// o resumo sai sem a seção de contas.
type financeWeeklyBills struct {
	module *finance.Module
}

func (b *financeWeeklyBills) UpcomingBills(ctx context.Context, recipients []string, from, to time.Time) ([]observabilitymodule.UpcomingBill, error) {
	if b == nil || b.module == nil {
		return nil, nil
	}
	bills, err := b.module.UpcomingBills(ctx, recipients, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]observabilitymodule.UpcomingBill, 0, len(bills))
	for _, bill := range bills {
		out = append(out, observabilitymodule.UpcomingBill{Name: bill.Name, DueDate: bill.DueDate, Amount: bill.Amount, Paid: bill.Paid})
	}
	return out, nil
}
