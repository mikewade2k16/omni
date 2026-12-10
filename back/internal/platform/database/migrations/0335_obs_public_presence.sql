-- Presenca anonima de projetos publicos. Registro de fontes somente pelo operador;
-- tokens crus ficam fora do banco e do Git. Nao cria credenciais nem fontes seed.
create table if not exists obs.public_sources (
    id text primary key,
    label text not null,
    domain text not null,
    token_hash text not null unique,
    enabled boolean not null default true
);
create table if not exists obs.public_presence (
    source_id text not null references obs.public_sources(id) on delete cascade,
    session_id text not null,
    last_seen timestamptz not null,
    primary key(source_id,session_id)
);
create index if not exists public_presence_last_seen_idx on obs.public_presence(last_seen);
