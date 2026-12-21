package finance

import (
	"context"
	"strings"
)

// AdminRecipients devolve os e-mails do administrador da plataforma (os mesmos dos
// alertas de observabilidade). Contas fixas marcadas como infraestrutura (VPS,
// hospedagem, domínio) mandam o lembrete também para eles.
type AdminRecipients func(ctx context.Context) []string

func (f AdminRecipients) list(ctx context.Context) []string {
	if f == nil {
		return nil
	}
	return f(ctx)
}

// billRecipients: usuários da conta que gerenciam o Finance + e-mails extras (já
// vêm em row.Emails) e, se a conta é de infraestrutura, os do admin. Sem repetição.
func billRecipients(row billRow, admins []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(row.Emails)+len(admins))
	add := func(list []string) {
		for _, email := range list {
			clean := strings.ToLower(strings.TrimSpace(email))
			if clean != "" && !seen[clean] {
				seen[clean] = true
				out = append(out, clean)
			}
		}
	}
	add(row.Emails)
	if row.Infra {
		add(admins)
	}
	return out
}
