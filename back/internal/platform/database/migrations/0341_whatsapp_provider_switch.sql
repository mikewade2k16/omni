-- Troca de API por numero (Evolution <-> WhatsApp Cloud oficial) sem perder credenciais.
--
-- whatsapp_instances.credentials_ciphertext continua sendo a credencial do provider ATIVO
-- (o worker de envio e o webhook leem dali). Ao trocar, a credencial do provider que sai e
-- guardada aqui e a do provider que entra e restaurada; nada e apagado. Conversas, contatos
-- e historico ficam na mesma instancia (mesmo instance_scope_key), entao a troca nao cria
-- conversas novas.

create table if not exists messaging.whatsapp_instance_provider_credentials (
    account_id             uuid not null,
    instance_id            uuid not null,
    provider               text not null,
    credentials_ciphertext text,
    updated_at             timestamptz not null default now(),
    primary key (account_id, instance_id, provider),
    constraint whatsapp_instance_provider_credentials_provider_ck
        check (provider in ('meta_whatsapp_cloud', 'evolution', 'waha', 'mock')),
    constraint whatsapp_instance_provider_credentials_instance_fk
        foreign key (account_id, instance_id)
        references messaging.whatsapp_instances (account_id, id) on delete cascade
);

alter table messaging.audit_events drop constraint if exists messaging_audit_events_type_ck;

alter table messaging.audit_events
    add constraint messaging_audit_events_type_ck check (event_type in (
        'MESSAGE_OUTBOUND_QUEUED', 'MESSAGE_OUTBOUND_SENT', 'MESSAGE_OUTBOUND_FAILED',
        'CONVERSATION_STATUS_CHANGED', 'CONVERSATION_ASSIGNED',
        'MESSAGE_FORWARDED', 'MESSAGE_DELETED_FOR_ALL',
        'MESSAGE_MEDIA_READY', 'MESSAGE_MEDIA_FAILED', 'MESSAGE_MEDIA_RETRY',
        'CONTACT_MERGED', 'CONTACT_MERGE_UNDONE',
        'HANDOFF_REQUESTED', 'HANDOFF_ACCEPTED', 'CONVERSATION_RELEASED',
        'CONVERSATION_TRANSFERRED', 'SLA_UPDATED',
        'AI_TOOL_REQUESTED', 'AI_TOOL_COMPLETED', 'AI_TOOL_DENIED',
        'AI_TOOL_FAILED', 'AI_TOOL_TIMEOUT',
        'AI_TOOL_APPROVAL_REQUESTED', 'AI_TOOL_APPROVED', 'AI_TOOL_REJECTED',
        'WHATSAPP_INSTANCE_HISTORY_RESET', 'WHATSAPP_INSTANCE_ACCESS_CHANGED',
        'AI_RESUMED',
        'WHATSAPP_INSTANCE_PROVIDER_CHANGED', 'WHATSAPP_INSTANCE_CLOUD_CONFIGURED'
    ));

-- Anuncio Click-to-WhatsApp (referral da Cloud API) vira touchpoint de origem proprio.
-- 'instagram_mention' ja era gravado pelo ingest de mencoes e faltava na lista (a insercao
-- falharia na primeira mencao); entra aqui junto.
alter table messaging.contact_touchpoints drop constraint if exists messaging_contact_touchpoints_source_kind_ck;

alter table messaging.contact_touchpoints
    add constraint messaging_contact_touchpoints_source_kind_ck check (source_kind in (
        'whatsapp_inbound', 'instagram_dm', 'instagram_comment', 'landing_page', 'manual',
        'import', 'campaign', 'legacy_backfill', 'direct_message', 'lead', 'ad_click', 'instagram_mention'
    ));

-- Retrato de saude da API oficial (health_cloud.go): falhas de saida recentes sem varrer a
-- tabela de mensagens. Indice parcial pequeno (so FAILED de saida).
create index if not exists messaging_messages_outbound_failed_idx
    on messaging.messages (updated_at)
    where status = 'FAILED' and direction = 'OUTBOUND';
