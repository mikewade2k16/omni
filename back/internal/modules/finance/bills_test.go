package finance

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func at(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, billsZone) }

func TestDueDateClampsToMonthEnd(t *testing.T) {
	if got := dueDate("2027-02", 31); got.Day() != 28 {
		t.Errorf("31 em fevereiro: %v", got)
	}
	if got := dueDate("2028-02", 30); got.Day() != 29 {
		t.Errorf("bissexto: %v", got)
	}
	if got := dueDate("2026-12", 24); got.Format("2006-01-02") != "2026-12-24" {
		t.Errorf("dia normal: %v", got)
	}
}

func TestReminderStage(t *testing.T) {
	due := at(2026, 12, 24, 0)
	cases := map[int]string{21: stageBefore, 23: stageBefore, 24: stageDue, 25: stageAfter, 27: stageAfter, 20: "", 28: ""}
	for day, want := range cases {
		got, _ := reminderStage(at(2026, 12, day, 9), due)
		if got != want {
			t.Errorf("dia %d: %q quer %q", day, got, want)
		}
	}
	if got, _ := reminderStage(at(2026, 12, 30, 9), at(2027, 1, 2, 0)); got != stageBefore {
		t.Errorf("antes cruzando o mês: %q", got)
	}
}

func TestPeriodsAround(t *testing.T) {
	got := periodsAround(at(2027, 1, 1, 9))
	if strings.Join(got, ",") != "2026-12,2027-01,2027-02" {
		t.Errorf("períodos: %v", got)
	}
}

func TestComposeBillReminder(t *testing.T) {
	row := billRow{FixedAccountID: "fa-1", Name: "VPS", Notes: "Cartão final 1234", Amount: 120, DueDay: 24, Period: "2026-12", Emails: []string{"a@x.com"}}
	other := billRow{FixedAccountID: "fa-2", Name: "Domínio", Amount: 40, DueDay: 30, Period: "2026-12"}
	subject, m := composeBillReminder(row, stageBefore, at(2026, 12, 21, 9), []billRow{other}, "https://app")
	if subject != "Conta a pagar em 3 dias: VPS, R$ 120,00" || m.Badge != "Em 3 dias" {
		t.Errorf("antes: %q / %q", subject, m.Badge)
	}
	if m.Primary == nil || m.Primary.URL != "https://app/finance?conta=fa-1&periodo=2026-12" {
		t.Errorf("link marcar como paga: %+v", m.Primary)
	}
	if len(m.Blocks) != 3 || m.Blocks[2].Rows[0].Label != "Domínio · 30/12" {
		t.Errorf("blocos: %+v", m.Blocks)
	}
	if s, _ := composeBillReminder(row, stageDue, at(2026, 12, 24, 9), nil, ""); s != "Vence hoje: VPS, R$ 120,00" {
		t.Errorf("no dia: %q", s)
	}
	if s, m := composeBillReminder(row, stageAfter, at(2026, 12, 25, 9), nil, ""); s != "Conta em atraso: VPS venceu ontem" || m.Primary != nil {
		t.Errorf("depois: %q", s)
	}
}

type fakeBillStore struct {
	rows     []billRow
	claimed  map[string]bool
	released int
}

func (f *fakeBillStore) key(row billRow, stage string) string {
	return row.FixedAccountID + row.Period + stage
}
func (f *fakeBillStore) ListBills(context.Context, string, string, string) ([]billRow, error) {
	return f.rows, nil
}
func (f *fakeBillStore) SetPaid(context.Context, string, string, string, string, string, bool) error {
	return nil
}
func (f *fakeBillStore) ReminderCandidates(context.Context, []string) ([]billRow, error) {
	return f.rows, nil
}
func (f *fakeBillStore) ClaimReminder(_ context.Context, row billRow, stage string) (bool, error) {
	if f.claimed[f.key(row, stage)] {
		return false, nil
	}
	f.claimed[f.key(row, stage)] = true
	return true, nil
}
func (f *fakeBillStore) ReleaseReminder(_ context.Context, row billRow, stage string) error {
	delete(f.claimed, f.key(row, stage))
	f.released++
	return nil
}

type fakeMailer struct {
	subjects []string
	fail     bool
}

func (f *fakeMailer) Configured() bool { return true }
func (f *fakeMailer) SendHTML(_ context.Context, _ []string, subject, _, html string) error {
	if f.fail {
		return errors.New("smtp fora")
	}
	if html == "" {
		return errors.New("sem html")
	}
	f.subjects = append(f.subjects, subject)
	return nil
}

func TestReminderTick(t *testing.T) {
	paidAt := at(2026, 12, 20, 10)
	store := &fakeBillStore{claimed: map[string]bool{}, rows: []billRow{
		{FixedAccountID: "vps", Name: "VPS", Amount: 120, DueDay: 24, Period: "2026-12", Emails: []string{"a@x.com"}},
		{FixedAccountID: "host", Name: "Hospedagem", Amount: 50, DueDay: 24, Period: "2026-12", Emails: []string{"a@x.com"}, PaidAt: &paidAt},
	}}
	mailer := &fakeMailer{}
	r := &billReminders{store: store, mailer: mailer, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := context.Background()

	if err := r.tick(ctx, at(2026, 12, 21, 7)); err != nil || len(mailer.subjects) != 0 {
		t.Fatalf("antes das 8h não envia: %v %v", err, mailer.subjects)
	}
	if err := r.tick(ctx, at(2026, 12, 21, 9)); err != nil || len(mailer.subjects) != 1 || !strings.Contains(mailer.subjects[0], "VPS") {
		t.Fatalf("só a não paga: %v %v", err, mailer.subjects)
	}
	if err := r.tick(ctx, at(2026, 12, 22, 9)); err != nil || len(mailer.subjects) != 1 {
		t.Fatalf("a etapa sai uma vez só: %v", mailer.subjects)
	}
	mailer.fail = true
	if err := r.tick(ctx, at(2026, 12, 24, 9)); err == nil || store.released != 1 {
		t.Fatalf("falha libera para tentar de novo: %v %d", err, store.released)
	}
	mailer.fail = false
	if err := r.tick(ctx, at(2026, 12, 24, 10)); err != nil || len(mailer.subjects) != 2 || !strings.HasPrefix(mailer.subjects[1], "Vence hoje") {
		t.Fatalf("reenvio do dia: %v %v", err, mailer.subjects)
	}
}

func TestUpcomingBillsFiltersByRecipient(t *testing.T) {
	store := &fakeBillStore{rows: []billRow{
		{Name: "VPS", DueDay: 24, Period: "2026-12", Emails: []string{"Dono@x.com"}},
		{Name: "Outro tenant", DueDay: 24, Period: "2026-12", Emails: []string{"cliente@y.com"}},
		{Name: "Fora da semana", DueDay: 5, Period: "2026-12", Emails: []string{"dono@x.com"}},
	}}
	svc := NewService(nil, nil).WithBills(store)
	from := at(2026, 12, 21, 8)
	bills, err := svc.UpcomingBills(context.Background(), []string{"dono@x.com"}, from, from.AddDate(0, 0, 7))
	if err != nil || len(bills) != 1 || bills[0].Name != "VPS" {
		t.Fatalf("contas: %+v %v", bills, err)
	}
	if none, _ := svc.UpcomingBills(context.Background(), nil, from, from.AddDate(0, 0, 7)); len(none) != 0 {
		t.Errorf("sem destinatário, nada")
	}
}

func TestNormalizeReminderEmailsAndDueDay(t *testing.T) {
	got, err := normalizeReminderEmails([]string{" a@x.com ", "A@x.com", ""})
	if err != nil || len(got) != 1 || got[0] != "a@x.com" {
		t.Errorf("dedup: %v %v", got, err)
	}
	if _, err := normalizeReminderEmails([]string{"não é e-mail"}); !errors.Is(err, ErrInvalidReminderEmail) {
		t.Errorf("inválido: %v", err)
	}
	day, bad := 10, 40
	accounts := normalizeFixedAccounts([]FixedAccount{{Name: "VPS", DueDay: &day, Remind: true}, {Name: "X", DueDay: &bad, Remind: true}})
	if accounts[0].DueDay == nil || *accounts[0].DueDay != 10 || !accounts[0].Remind {
		t.Errorf("válido: %+v", accounts[0])
	}
	if accounts[1].DueDay != nil || accounts[1].Remind {
		t.Errorf("dia fora da faixa desliga o lembrete: %+v", accounts[1])
	}
}

func TestBillStatusPaidSources(t *testing.T) {
	paidAt := at(2026, 12, 20, 10)
	if s := toStatus(billRow{Period: "2026-12", DueDay: 31, PaidAt: &paidAt}); !s.Paid || s.PaidSource != "manual" || s.DueDate != "2026-12-31" {
		t.Errorf("manual: %+v", s)
	}
	if s := toStatus(billRow{Period: "2026-11", DueDay: 31, PaidSheet: true}); !s.Paid || s.PaidSource != "sheet" || s.DueDate != "2026-11-30" {
		t.Errorf("planilha: %+v", s)
	}
	if _, err := billPeriod("2026-13", time.Now()); !errors.Is(err, ErrInvalidPeriod) {
		t.Errorf("período inválido: %v", err)
	}
}

func TestInfraBillGoesToAdmin(t *testing.T) {
	got := billRecipients(billRow{Emails: []string{"Dono@x.com"}, Infra: true}, []string{"admin@x.com", "dono@x.com"})
	if strings.Join(got, ",") != "dono@x.com,admin@x.com" {
		t.Errorf("infra soma o admin sem repetir: %v", got)
	}
	if got := billRecipients(billRow{Emails: []string{"dono@x.com"}}, []string{"admin@x.com"}); len(got) != 1 {
		t.Errorf("conta comum não vai para o admin: %v", got)
	}
	store := &fakeBillStore{claimed: map[string]bool{}, rows: []billRow{
		{FixedAccountID: "vps", Name: "VPS", DueDay: 24, Period: "2026-12", Infra: true},
		{FixedAccountID: "luz", Name: "Luz", DueDay: 24, Period: "2026-12"},
	}}
	mailer := &fakeMailer{}
	admins := AdminRecipients(func(context.Context) []string { return []string{"admin@x.com"} })
	r := &billReminders{store: store, mailer: mailer, admins: admins, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := r.tick(context.Background(), at(2026, 12, 21, 9)); err != nil || len(mailer.subjects) != 1 || !strings.Contains(mailer.subjects[0], "VPS") {
		t.Fatalf("sem destinatário não envia; infra vai para o admin: %v %v", err, mailer.subjects)
	}
}
