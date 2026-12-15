-- Cerebro hibrido do Omnichannel: livro de regras (playbook) e catalogos plugaveis (2026-12-14).
--
-- O livro de regras fica versionado junto do agente (mesmo historico/rollback do prompt).
-- '{}' = agente no cerebro classico; {"enabled": true, ...} = cerebro com regras, em que o
-- codigo decide a proxima acao e a IA so entende, escreve e devolve (ver AGENT.md do modulo).

alter table messaging.ai_agent_versions
    add column if not exists playbook jsonb not null default '{}'::jsonb;

-- Catalogo de produtos/servicos que o cerebro consulta direto (ferramenta, dado exato).
-- kind=http: API do cliente, com mapeamento de campos em config e segredo cifrado pelo Go.
-- kind=static: lista mantida no painel (catalogos de teste e lojas pequenas).
create table if not exists messaging.catalog_sources (
    id                uuid primary key default gen_random_uuid(),
    account_id        uuid not null references core.accounts(id) on delete cascade,
    name              text not null,
    kind              text not null,
    config            jsonb not null default '{}'::jsonb,
    items             jsonb not null default '[]'::jsonb,
    secret_ciphertext text,
    secret_last4      text,
    enabled           boolean not null default true,
    revision          integer not null default 1,
    created_by        uuid references core.users(id) on delete set null,
    created_at        timestamptz not null default now(),
    updated_at        timestamptz not null default now(),
    constraint catalog_sources_kind_check check (kind in ('http', 'static')),
    constraint catalog_sources_name_check check (char_length(name) between 1 and 80)
);

create unique index if not exists messaging_catalog_sources_name_uidx
    on messaging.catalog_sources (account_id, lower(name));
