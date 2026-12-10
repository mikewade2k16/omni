-- Saude do omnichannel para a observabilidade (docs/omnichannel/REALTIME_POR_USUARIO.md).
--
-- 1) Estado de conexao do WhatsApp gravado no banco. Antes ele so existia na resposta ao vivo
--    do provider; o monitor precisaria chamar o provider a cada minuto. Agora o webhook de
--    conexao e a checagem de status do painel gravam aqui (so quando muda ou a cada 60 s).
-- 2) obs.system_samples aceita source='omnichannel': amostra de 60 s com IA, conexoes, realtime
--    e trafego por usuario (somente ids opacos, sem conteudo).

create table if not exists messaging.whatsapp_instance_connection_state (
    instance_id  uuid primary key,
    account_id   uuid not null,
    connected    boolean not null,
    changed_at   timestamptz not null default now(),
    observed_at  timestamptz not null default now(),
    source       text not null,
    constraint whatsapp_instance_connection_state_instance_fk
        foreign key (account_id, instance_id)
        references messaging.whatsapp_instances(account_id, id) on delete cascade,
    constraint whatsapp_instance_connection_state_source_ck
        check (source in ('webhook', 'status_check'))
);

create index if not exists whatsapp_instance_connection_state_account_idx
    on messaging.whatsapp_instance_connection_state (account_id);

-- Consultas globais do retrato de saude (a cada 60 s, todas as contas). Os indices
-- existentes comecam por account_id; sem estes, cada amostra varreria ai_runs inteira.
create index if not exists messaging_ai_runs_created_idx
    on messaging.ai_runs (created_at desc);
create index if not exists messaging_conversations_ai_active_last_message_idx
    on messaging.conversations (last_message_at)
    where state = 'ai_active';

alter table obs.system_samples drop constraint if exists system_samples_source_check;
alter table obs.system_samples
    add constraint system_samples_source_check check (source in ('api', 'agent', 'omnichannel'));
