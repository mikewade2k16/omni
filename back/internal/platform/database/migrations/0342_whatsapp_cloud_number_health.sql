-- Saude do numero na API oficial (WhatsApp Cloud) e correcao do codigo de erro de status.
--
-- 1) Codigo de erro dos status de entrega. A API oficial devolve falhas como meta_<codigo>
--    (minusculo, mesmo formato gravado em messages.provider_error_code e lido pelo painel e
--    pelos alertas). A check exigia so maiusculas: um status FAILED vindo da Meta violava a
--    check, o webhook respondia erro e a Meta reenviaria o evento sem fim. Passa a aceitar
--    minusculas; o resto da regra fica igual.
alter table messaging.webhook_events drop constraint if exists messaging_webhook_events_delivery_check;

alter table messaging.webhook_events
    add constraint messaging_webhook_events_delivery_check check (
        (provider_status is null and external_message_id is null and provider_status_at is null
            and provider_error_code = '')
        or (event_kind = 'message_status'
            and provider_status in ('SENT', 'DELIVERED', 'READ', 'FAILED', 'DELETED')
            and instance_name is not null and btrim(instance_name) <> ''
            and external_message_id is not null and btrim(external_message_id) <> ''
            and provider_status_at is not null
            and (provider_error_code = ''
                or (provider_status = 'FAILED' and provider_error_code ~ '^[A-Za-z0-9_-]{1,64}$')))
    );

-- 2) Ultima leitura da saude de cada numero na Meta, gravada pelo verificador periodico
--    (cloud_health_checker.go, a cada 15 min). E a fonte da observabilidade: o motor de alertas
--    le so a amostra; ninguem chama a Graph API a partir de um alerta. Uma linha por numero.
create table if not exists messaging.whatsapp_cloud_number_health (
    account_id             uuid not null,
    instance_id            uuid not null,
    check_ok               boolean not null,
    check_error_code       text not null default '',
    quality_rating         text not null default '',
    previous_quality       text not null default '',
    number_status          text not null default '',
    messaging_limit_tier   text not null default '',
    name_status            text not null default '',
    checked_at             timestamptz not null default now(),
    quality_changed_at     timestamptz,
    failing_since          timestamptz,
    primary key (account_id, instance_id),
    constraint whatsapp_cloud_number_health_instance_fk
        foreign key (account_id, instance_id)
        references messaging.whatsapp_instances (account_id, id) on delete cascade,
    constraint whatsapp_cloud_number_health_error_ck
        check (check_error_code ~ '^[A-Za-z0-9_-]{0,64}$')
);
