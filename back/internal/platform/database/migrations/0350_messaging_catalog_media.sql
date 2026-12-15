-- Fotos e arquivos dos produtos do catalogo (2026-12-15). Ficam no banco por enquanto (pedido
-- do usuario: "inicialmente pego do banco"); a IA do livro de regras manda a foto ou a ficha do
-- produto que apresentou. Ao enviar, o arquivo e copiado para o disco de midia da conversa e
-- sai pelo outbox como qualquer anexo. item_id e o id do item no catalogo (static ou http).
-- Ver omnichannel/AGENT.md (Cerebro do atendimento).

create unique index if not exists messaging_catalog_sources_account_id_uidx
    on messaging.catalog_sources (account_id, id);

create table if not exists messaging.catalog_media (
    id          uuid primary key default gen_random_uuid(),
    account_id  uuid not null references core.accounts(id) on delete cascade,
    source_id   uuid not null,
    item_id     text not null,
    kind        text not null,
    mime_type   text not null,
    file_name   text not null,
    caption     text not null default '',
    position    integer not null default 0,
    size_bytes  integer not null,
    data        bytea not null,
    created_at  timestamptz not null default now(),
    constraint catalog_media_source_fk foreign key (account_id, source_id)
        references messaging.catalog_sources (account_id, id) on delete cascade,
    constraint catalog_media_kind_check check (kind in ('image', 'document')),
    constraint catalog_media_item_check check (char_length(item_id) between 1 and 120),
    constraint catalog_media_file_name_check check (char_length(file_name) between 1 and 120),
    constraint catalog_media_caption_check check (char_length(caption) <= 300),
    constraint catalog_media_size_check check (size_bytes between 1 and 10485760
        and octet_length(data) = size_bytes)
);

create index if not exists messaging_catalog_media_item_idx
    on messaging.catalog_media (account_id, source_id, item_id, position);
