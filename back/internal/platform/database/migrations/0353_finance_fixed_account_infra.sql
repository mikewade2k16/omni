-- Contas fixas de infraestrutura (2026-12-21): VPS, hospedagem, dominio. O lembrete
-- destas contas vai tambem para os e-mails do administrador (os mesmos dos alertas de
-- observabilidade), alem dos usuarios da conta que gerenciam o Finance.
-- Ver back/internal/modules/finance/AGENT.md.

alter table finance.fixed_accounts
    add column if not exists infra boolean not null default false;
