package finance

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresBillStore: estado de pagamento das contas fixas e controle dos lembretes.
// Toda consulta filtra por account_id (e escopo), inclusive a varredura dos lembretes,
// que devolve cada linha com o próprio escopo.
type PostgresBillStore struct {
	pool *pgxpool.Pool
}

func NewPostgresBillStore(pool *pgxpool.Pool) *PostgresBillStore {
	return &PostgresBillStore{pool: pool}
}

// billSelect: contas com vencimento (despesas), com o pagamento do período `per.period`.
// Valor: default_amount; zerado e com integrantes, a soma dos integrantes. O %s é a
// expressão dos destinatários (só os lembretes calculam os usuários da conta).
const billSelect = `
	select fa.account_id::text, fa.core_tenant_id, fa.id::text, fa.name, fa.notes, fa.infra,
	       (case when fa.default_amount > 0 then fa.default_amount
	             else coalesce((select sum(m.amount) from finance.fixed_account_members m where m.fixed_account_id = fa.id), 0)
	        end)::float8,
	       fa.due_day::int, fa.remind, %s, per.period, p.paid_at,
	       exists (select 1 from finance.sheets s join finance.lines l on l.sheet_id = s.id
	               where s.account_id = fa.account_id and s.core_tenant_id = fa.core_tenant_id
	                 and s.period = per.period and l.fixed_account_id = fa.id::text and l.effective)
	from finance.fixed_accounts fa
	cross join unnest($1::text[]) as per(period)
	left join finance.config_state cs on cs.account_id = fa.account_id and cs.core_tenant_id = fa.core_tenant_id
	left join finance.fixed_account_payments p
	       on p.account_id = fa.account_id and p.core_tenant_id = fa.core_tenant_id
	      and p.fixed_account_id = fa.id::text and p.period = per.period
	where fa.due_day is not null and fa.kind <> 'entrada'`

// billManagers: e-mails dos usuários ativos da account com finance.sheets.manage
// efetiva (papéis + overrides allow, menos deny; mesma regra de ListPermissionsForUser),
// somados aos e-mails extras do escopo.
const billManagers = `array(
	select distinct lower(e) from (
	  select unnest(coalesce(cs.reminder_emails, '{}')) as e
	  union
	  select u.email from core.account_users au
	  join core.users u on u.id = au.user_id and u.is_active and coalesce(u.email, '') <> ''
	  where au.account_id = fa.account_id and au.is_active
	    and not exists (select 1 from core.user_permission_overrides o
	                    where o.account_id = au.account_id and o.user_id = au.user_id and o.is_active
	                      and o.effect = 'deny' and o.permission_key = 'finance.sheets.manage')
	    and (exists (select 1 from core.user_role_assignments ura
	                 join core.role_permissions rp on rp.role_id = ura.role_id and rp.permission_key = 'finance.sheets.manage'
	                 join core.permissions pm on pm.key = rp.permission_key and pm.deprecated_at is null
	                 where ura.account_id = au.account_id and ura.user_id = au.user_id)
	         or exists (select 1 from core.user_permission_overrides o
	                    where o.account_id = au.account_id and o.user_id = au.user_id and o.is_active
	                      and o.effect = 'allow' and o.permission_key = 'finance.sheets.manage'))
	) r where coalesce(e, '') <> '')`

func scanBills(rows pgx.Rows) ([]billRow, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (billRow, error) {
		var b billRow
		err := row.Scan(&b.AccountID, &b.CoreTenantID, &b.FixedAccountID, &b.Name, &b.Notes, &b.Infra, &b.Amount,
			&b.DueDay, &b.Remind, &b.Emails, &b.Period, &b.PaidAt, &b.PaidSheet)
		return b, err
	})
}

func (r *PostgresBillStore) ListBills(ctx context.Context, accountID, coreTenantID, period string) ([]billRow, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(billSelect, "coalesce(cs.reminder_emails, '{}')")+`
		and fa.account_id = $2::uuid and fa.core_tenant_id = $3
		order by fa.due_day, fa.position`, []string{period}, accountID, coreTenantID)
	if err != nil {
		return nil, fmt.Errorf("finance: list bills: %w", err)
	}
	return scanBills(rows)
}

func (r *PostgresBillStore) ReminderCandidates(ctx context.Context, periods []string) ([]billRow, error) {
	rows, err := r.pool.Query(ctx, fmt.Sprintf(billSelect, billManagers)+`
		and fa.remind
		order by fa.account_id, fa.core_tenant_id, per.period, fa.due_day, fa.position`, periods)
	if err != nil {
		return nil, fmt.Errorf("finance: reminder candidates: %w", err)
	}
	return scanBills(rows)
}

// SetPaid confere que a conta é do escopo (senão ErrFixedAccountNotFound) e grava ou
// apaga a marcação do período.
func (r *PostgresBillStore) SetPaid(ctx context.Context, accountID, coreTenantID, fixedAccountID, period, actorID string, paid bool) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, `
		select exists (select 1 from finance.fixed_accounts
		               where account_id = $1::uuid and core_tenant_id = $2 and id::text = $3)`,
		accountID, coreTenantID, fixedAccountID).Scan(&exists); err != nil {
		return fmt.Errorf("finance: check fixed account: %w", err)
	}
	if !exists {
		return ErrFixedAccountNotFound
	}
	if !paid {
		_, err := r.pool.Exec(ctx, `
			delete from finance.fixed_account_payments
			where account_id = $1::uuid and core_tenant_id = $2 and fixed_account_id = $3 and period = $4`,
			accountID, coreTenantID, fixedAccountID, period)
		return err
	}
	if !uuidPattern.MatchString(actorID) {
		actorID = ""
	}
	_, err := r.pool.Exec(ctx, `
		insert into finance.fixed_account_payments (account_id, core_tenant_id, fixed_account_id, period, paid_by)
		values ($1::uuid, $2, $3, $4, nullif($5, '')::uuid)
		on conflict (account_id, core_tenant_id, fixed_account_id, period) do nothing`,
		accountID, coreTenantID, fixedAccountID, period, actorID)
	return err
}

// ClaimReminder reserva o envio (conta, mês, etapa); false = já enviado.
func (r *PostgresBillStore) ClaimReminder(ctx context.Context, row billRow, stage string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		insert into finance.fixed_account_reminders (account_id, core_tenant_id, fixed_account_id, period, stage)
		values ($1::uuid, $2, $3, $4, $5)
		on conflict do nothing`, row.AccountID, row.CoreTenantID, row.FixedAccountID, row.Period, stage)
	if err != nil {
		return false, fmt.Errorf("finance: claim reminder: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ReleaseReminder desfaz a reserva quando o envio falhou (tenta de novo depois).
func (r *PostgresBillStore) ReleaseReminder(ctx context.Context, row billRow, stage string) error {
	_, err := r.pool.Exec(ctx, `
		delete from finance.fixed_account_reminders
		where account_id = $1::uuid and core_tenant_id = $2 and fixed_account_id = $3 and period = $4 and stage = $5`,
		row.AccountID, row.CoreTenantID, row.FixedAccountID, row.Period, stage)
	return err
}
