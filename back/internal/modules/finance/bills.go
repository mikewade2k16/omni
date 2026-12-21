package finance

import (
	"context"
	"strings"
	"time"
)

// Contas a pagar: despesas fixas com dia de vencimento (DueDay). "Paga" no mês =
// marcada em finance.fixed_account_payments OU linha da conta efetivada na planilha
// do mês (a planilha continua sendo a fonte contábil; a marcação é o atalho do
// lembrete). Lembretes: bill_reminders.go.

// billsZone é o fuso dos vencimentos e do horário dos lembretes.
var billsZone = func() *time.Location {
	if loc, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return loc
	}
	return time.FixedZone("BRT", -3*60*60)
}()

// BillStatus é uma conta fixa no mês: vencimento e se já foi paga.
type BillStatus struct {
	FixedAccountID string  `json:"fixedAccountId"`
	Name           string  `json:"name"`
	Notes          string  `json:"notes"`
	Amount         float64 `json:"amount"`
	DueDay         int     `json:"dueDay"`
	DueDate        string  `json:"dueDate"` // AAAA-MM-DD (dia limitado ao fim do mês)
	Period         string  `json:"period"`
	Remind         bool    `json:"remind"`
	Infra          bool    `json:"infra"`
	Paid           bool    `json:"paid"`
	PaidAt         string  `json:"paidAt,omitempty"`
	PaidSource     string  `json:"paidSource,omitempty"` // manual | sheet
}

// billRow é a linha do store (escopo + estado de pagamento no período).
type billRow struct {
	AccountID      string
	CoreTenantID   string
	FixedAccountID string
	Name           string
	Notes          string
	Infra          bool // conta de infraestrutura: o admin também recebe
	Amount         float64
	DueDay         int
	Remind         bool
	Emails         []string
	Period         string
	PaidAt         *time.Time
	PaidSheet      bool
}

func (b billRow) paid() bool { return b.PaidAt != nil || b.PaidSheet }

func (b billRow) dueDate() time.Time { return dueDate(b.Period, b.DueDay) }

// BillStore persiste a marcação de pagamento e lê o estado das contas.
type BillStore interface {
	ListBills(ctx context.Context, accountID, coreTenantID, period string) ([]billRow, error)
	SetPaid(ctx context.Context, accountID, coreTenantID, fixedAccountID, period, actorID string, paid bool) error
	ReminderCandidates(ctx context.Context, periods []string) ([]billRow, error)
	ClaimReminder(ctx context.Context, row billRow, stage string) (bool, error)
	ReleaseReminder(ctx context.Context, row billRow, stage string) error
}

// dueDate: dia `day` do período, limitado ao último dia do mês (31 em fevereiro = 28/29).
func dueDate(period string, day int) time.Time {
	parsed, err := time.ParseInLocation("2006-01", period, billsZone)
	if err != nil {
		return time.Time{}
	}
	last := parsed.AddDate(0, 1, -1).Day()
	return time.Date(parsed.Year(), parsed.Month(), min(day, last), 0, 0, 0, 0, billsZone)
}

func periodOf(at time.Time) string { return at.In(billsZone).Format("2006-01") }

// periodsAround: mês anterior, atual e seguinte (um lembrete "3 dias antes" pode cair
// no mês anterior ao do vencimento, e o "1 dia depois", no seguinte).
func periodsAround(now time.Time) []string {
	local := now.In(billsZone)
	first := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, billsZone)
	return []string{periodOf(first.AddDate(0, -1, 0)), periodOf(first), periodOf(first.AddDate(0, 1, 0))}
}

func toStatus(row billRow) BillStatus {
	out := BillStatus{
		FixedAccountID: row.FixedAccountID, Name: row.Name, Notes: row.Notes, Amount: row.Amount,
		DueDay: row.DueDay, DueDate: row.dueDate().Format("2006-01-02"), Period: row.Period,
		Remind: row.Remind, Infra: row.Infra, Paid: row.paid(),
	}
	switch {
	case row.PaidAt != nil:
		out.PaidAt, out.PaidSource = tsString(*row.PaidAt), "manual"
	case row.PaidSheet:
		out.PaidSource = "sheet"
	}
	return out
}

func billPeriod(period string, now time.Time) (string, error) {
	if strings.TrimSpace(period) == "" {
		return periodOf(now), nil
	}
	if clean := normalizePeriod(period); clean != "" {
		return clean, nil
	}
	return "", ErrInvalidPeriod
}

// ListBills devolve as contas fixas com vencimento do escopo no mês (padrão: o atual).
func (s *Service) ListBills(ctx context.Context, accountID, coreTenantID, period string) ([]BillStatus, error) {
	if s.bills == nil {
		return []BillStatus{}, nil
	}
	period, err := billPeriod(period, time.Now())
	if err != nil {
		return nil, err
	}
	rows, err := s.bills.ListBills(ctx, accountID, scopeKey(coreTenantID), period)
	if err != nil {
		return nil, err
	}
	out := make([]BillStatus, 0, len(rows))
	for _, row := range rows {
		out = append(out, toStatus(row))
	}
	return out, nil
}

// SetBillPaid marca ou desmarca a conta como paga no mês e devolve a lista do mês.
// Conta de outro escopo/account = ErrFixedAccountNotFound (404).
func (s *Service) SetBillPaid(ctx context.Context, accountID, coreTenantID, fixedAccountID, period, actorID string, paid bool) ([]BillStatus, error) {
	if s.bills == nil {
		return nil, ErrFixedAccountNotFound
	}
	period, err := billPeriod(period, time.Now())
	if err != nil {
		return nil, err
	}
	scope := scopeKey(coreTenantID)
	if err := s.bills.SetPaid(ctx, accountID, scope, strings.TrimSpace(fixedAccountID), period, actorID, paid); err != nil {
		return nil, err
	}
	return s.ListBills(ctx, accountID, scope, period)
}

// UpcomingBill é uma conta com lembrete que vence numa janela (resumo semanal).
type UpcomingBill struct {
	Name    string
	DueDate time.Time
	Amount  float64
	Paid    bool
}

// UpcomingBills: contas com lembrete ligado que vencem em [from, to) e cujos
// destinatários incluem algum de `recipients` (quem recebe o resumo só vê as contas
// das quais já recebe lembrete).
func (s *Service) UpcomingBills(ctx context.Context, recipients []string, from, to time.Time) ([]UpcomingBill, error) {
	if s.bills == nil || len(recipients) == 0 {
		return nil, nil
	}
	wanted := map[string]bool{}
	for _, email := range recipients {
		wanted[strings.ToLower(strings.TrimSpace(email))] = true
	}
	rows, err := s.bills.ReminderCandidates(ctx, periodsAround(from))
	if err != nil {
		return nil, err
	}
	admins := s.admins.list(ctx)
	var out []UpcomingBill
	for _, row := range rows {
		due := row.dueDate()
		if due.Before(dayStartBills(from)) || !due.Before(to) || !sharesRecipient(billRecipients(row, admins), wanted) {
			continue
		}
		out = append(out, UpcomingBill{Name: row.Name, DueDate: due, Amount: row.Amount, Paid: row.paid()})
	}
	return out, nil
}

func sharesRecipient(emails []string, wanted map[string]bool) bool {
	for _, email := range emails {
		if wanted[strings.ToLower(email)] {
			return true
		}
	}
	return false
}

func dayStartBills(at time.Time) time.Time {
	local := at.In(billsZone)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, billsZone)
}
