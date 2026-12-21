-- Lembretes de contas fixas (2026-12-21): despesas fixas (VPS, hospedagem, dominio...) ganham
-- dia de vencimento e lembrete por e-mail 3 dias antes, no dia e 1 dia depois se nao estiver paga.
-- "Paga" = marcada em finance.fixed_account_payments OU linha efetivada da conta na planilha do mes.
-- Pagamentos e lembretes nao tem FK para finance.fixed_accounts porque o save da config apaga e
-- regrava as contas (os ids sao preservados pelo front). Ver back/internal/modules/finance/AGENT.md.

alter table finance.fixed_accounts
    add column if not exists due_day smallint check (due_day between 1 and 31),
    add column if not exists remind boolean not null default false;

-- E-mails extras dos lembretes do escopo (os usuarios da conta com finance.sheets.manage
-- sempre recebem; ver 0353 para as contas de infraestrutura).
alter table finance.config_state
    add column if not exists reminder_emails text[] not null default '{}';

create table if not exists finance.fixed_account_payments (
    account_id       uuid not null references core.accounts(id) on delete cascade,
    core_tenant_id   text not null default '',
    fixed_account_id text not null,
    period           text not null check (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    paid_at          timestamptz not null default now(),
    paid_by          uuid,
    primary key (account_id, core_tenant_id, fixed_account_id, period)
);

-- Um envio por conta, mes e etapa (before | due | after): idempotencia do lembrete.
create table if not exists finance.fixed_account_reminders (
    account_id       uuid not null references core.accounts(id) on delete cascade,
    core_tenant_id   text not null default '',
    fixed_account_id text not null,
    period           text not null,
    stage            text not null check (stage in ('before', 'due', 'after')),
    sent_at          timestamptz not null default now(),
    primary key (account_id, core_tenant_id, fixed_account_id, period, stage)
);

create index if not exists finance_fixed_accounts_remind_idx
    on finance.fixed_accounts (account_id, core_tenant_id) where remind and due_day is not null;
