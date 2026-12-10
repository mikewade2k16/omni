-- Funil de leads conduzido pela IA (docs/omnichannel/QUALIFICACAO_LEADS_E_FUNIL.md).
--
-- O funil (etapas, o que extrair em cada uma, quando avancar ou encerrar) faz parte do
-- TREINAMENTO do agente: fica versionado em ai_agent_versions.funnel_config junto do prompt,
-- com o mesmo historico/rollback. A IA so PROPOE etapa e campos; o Go aplica, e qualquer acao
-- manual (mover, encerrar, reabrir, iniciar, editar campo) sempre prevalece sobre a IA.

alter table messaging.ai_agent_versions
    add column if not exists funnel_config jsonb not null default '{}'::jsonb;

-- Um card = uma oportunidade de um contato num funil (agente). No maximo um card ABERTO por
-- contato na conta; encerrados ficam como historico. O card sempre aponta para uma conversa,
-- e a visibilidade do kanban e a mesma da conversa (permissao por numero/instancia).
create table if not exists messaging.lead_cards (
    id                uuid primary key default gen_random_uuid(),
    account_id        uuid not null references core.accounts(id) on delete cascade,
    client_account_id uuid,
    contact_id        uuid not null references messaging.contacts(id) on delete cascade,
    conversation_id   uuid not null references messaging.conversations(id) on delete cascade,
    agent_id          uuid not null references messaging.ai_agents(id) on delete cascade,
    stage_key         text not null,
    status            text not null default 'open',
    fields            jsonb not null default '{}'::jsonb,
    ai_reason         text not null default '',
    outcome_note      text not null default '',
    source            text not null default 'ai',
    owner_user_id     uuid references core.users(id) on delete set null,
    manual_at         timestamptz,
    stage_entered_at  timestamptz not null default now(),
    last_ai_at        timestamptz,
    closed_at         timestamptz,
    revision          integer not null default 1,
    created_at        timestamptz not null default now(),
    updated_at        timestamptz not null default now(),
    constraint lead_cards_status_check check (status in ('open', 'won', 'lost')),
    constraint lead_cards_source_check check (source in ('ai', 'manual')),
    constraint lead_cards_stage_key_check check (stage_key ~ '^[a-z0-9_]{1,40}$'),
    constraint lead_cards_closed_check check ((status = 'open') = (closed_at is null))
);

create unique index if not exists messaging_lead_cards_open_contact_uidx
    on messaging.lead_cards (account_id, contact_id) where status = 'open';
create index if not exists messaging_lead_cards_board_idx
    on messaging.lead_cards (account_id, agent_id, status, stage_key, updated_at desc);
create index if not exists messaging_lead_cards_conversation_idx
    on messaging.lead_cards (account_id, conversation_id);
create index if not exists messaging_lead_cards_open_inactivity_idx
    on messaging.lead_cards (account_id, agent_id, updated_at) where status = 'open';

-- Linha do tempo append-only do card: quem fez (ai | user | system), o que mudou e por que.
create table if not exists messaging.lead_card_events (
    id            uuid primary key default gen_random_uuid(),
    account_id    uuid not null references core.accounts(id) on delete cascade,
    card_id       uuid not null references messaging.lead_cards(id) on delete cascade,
    kind          text not null,
    actor_type    text not null,
    actor_user_id uuid,
    from_stage    text,
    to_stage      text,
    payload       jsonb not null default '{}'::jsonb,
    created_at    timestamptz not null default now(),
    constraint lead_card_events_kind_check check (kind in
        ('created', 'stage_changed', 'fields_set', 'closed', 'reopened', 'restarted',
         'owner_changed', 'note', 'ai_rejected')),
    constraint lead_card_events_actor_check check (actor_type in ('ai', 'user', 'system'))
);

create index if not exists messaging_lead_card_events_card_idx
    on messaging.lead_card_events (account_id, card_id, created_at desc);
create index if not exists messaging_lead_card_events_stats_idx
    on messaging.lead_card_events (account_id, kind, created_at desc);
