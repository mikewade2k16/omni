package finance

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
)

const maxReminderEmails = 10

// Regras de config (categorias/contas fixas/recorrencias) portadas de
// financeMockStore.ts (saveConfig). Separado de service.go para respeitar o
// limite de ~450 linhas por arquivo.

// GetConfig devolve a config do escopo (categorias/contas fixas/recorrencias).
func (s *Service) GetConfig(ctx context.Context, accountID, coreTenantID string) (ConfigData, error) {
	return s.config.GetConfig(ctx, accountID, scopeKey(coreTenantID))
}

// SaveConfig faz o full-replace da config e devolve o estado gravado.
func (s *Service) SaveConfig(ctx context.Context, accountID string, in ConfigInput) (ConfigData, error) {
	d := ConfigData{
		CoreTenantID:     scopeKey(strVal(in.CoreTenantID)),
		Categories:       normalizeCategories(in.Categories),
		FixedAccounts:    normalizeFixedAccounts(in.FixedAccounts),
		RecurringEntries: normalizeRecurring(in.RecurringEntries),
	}
	if in.ReminderEmails == nil {
		current, err := s.config.GetConfig(ctx, accountID, d.CoreTenantID)
		if err != nil {
			return ConfigData{}, err
		}
		d.ReminderEmails = current.ReminderEmails
	} else {
		emails, err := normalizeReminderEmails(*in.ReminderEmails)
		if err != nil {
			return ConfigData{}, err
		}
		d.ReminderEmails = emails
	}
	return s.config.SaveConfig(ctx, accountID, d)
}

// ListRecurringClients delega ao store (read model core.accounts + queue.stores).
func (s *Service) ListRecurringClients(ctx context.Context) ([]RecurringClient, error) {
	return s.config.ListRecurringClients(ctx)
}

// normalizeKind restringe kind a entrada/saida/ambas (default ambas).
func normalizeKind(k string) string {
	switch k {
	case "entrada", "saida", "ambas":
		return k
	default:
		return "ambas"
	}
}

func normalizeCategories(in []Category) []Category {
	out := make([]Category, 0, len(in))
	for _, c := range in {
		out = append(out, Category{
			ID:          normalizeID(c.ID),
			Name:        normText(c.Name, 120),
			Kind:        normalizeKind(c.Kind),
			Description: normText(c.Description, 400),
		})
	}
	return out
}

func normalizeFixedAccounts(in []FixedAccount) []FixedAccount {
	out := make([]FixedAccount, 0, len(in))
	for _, a := range in {
		members := make([]FixedAccountMember, 0, len(a.Members))
		for _, m := range a.Members {
			members = append(members, FixedAccountMember{
				ID:     normalizeID(m.ID),
				Name:   normText(m.Name, 120),
				Amount: num(m.Amount, false),
			})
		}
		out = append(out, FixedAccount{
			ID:            normalizeID(a.ID),
			Name:          normText(a.Name, 120),
			Kind:          normalizeKind(a.Kind),
			CategoryID:    normText(a.CategoryID, 90),
			DefaultAmount: num(a.DefaultAmount, false),
			Notes:         normText(a.Notes, 500),
			Members:       members,
			DueDay:        normalizeDueDay(a.DueDay),
			Remind:        a.Remind && normalizeDueDay(a.DueDay) != nil,
			Infra:         a.Infra,
		})
	}
	return out
}

// normalizeDueDay: 1..31 ou nil (fora da faixa = sem vencimento).
func normalizeDueDay(day *int) *int {
	if day == nil || *day < 1 || *day > 31 {
		return nil
	}
	value := *day
	return &value
}

// normalizeReminderEmails valida, deduplica e limita os destinatarios dos lembretes.
func normalizeReminderEmails(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		address, err := mail.ParseAddress(value)
		if err != nil || address.Address != value {
			return nil, fmt.Errorf("%w: %q", ErrInvalidReminderEmail, value)
		}
		key := strings.ToLower(value)
		if !seen[key] {
			seen[key] = true
			out = append(out, value)
		}
	}
	if len(out) > maxReminderEmails {
		return nil, ErrInvalidReminderEmail
	}
	return out, nil
}

func normalizeRecurring(in []RecurringEntry) []RecurringEntry {
	out := make([]RecurringEntry, 0, len(in))
	for _, e := range in {
		out = append(out, RecurringEntry{
			SourceCoreTenantID: normText(e.SourceCoreTenantID, 90),
			AdjustmentAmount:   num(e.AdjustmentAmount, true),
			Notes:              normText(e.Notes, 240),
		})
	}
	return out
}

// ChangeStatus reabre/fecha explicitamente, sem reenviar ou reescrever as linhas.
func (s *Service) ChangeStatus(ctx context.Context, accountID, id, status, expectedUpdatedAt string) (SheetDetail, error) {
	if normalizeID(id) == "" {
		return SheetDetail{}, ErrSheetNotFound
	}
	switch status {
	case "aberta", "conferencia", "fechada":
	default:
		return SheetDetail{}, ErrInvalidStatus
	}
	return s.sheets.ChangeStatus(ctx, accountID, normalizeID(id), status, expectedUpdatedAt)
}

func sameRecurring(a, b []RecurringEntry) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[RecurringEntry]int)
	for _, entry := range normalizeRecurring(a) {
		counts[entry]++
	}
	for _, entry := range normalizeRecurring(b) {
		counts[entry]--
		if counts[entry] < 0 {
			return false
		}
	}
	return true
}
