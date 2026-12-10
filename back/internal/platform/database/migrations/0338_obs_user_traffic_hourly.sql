-- Trafego REST EXATO por usuario (hora x usuario x conta x modulo). obs.http_requests e
-- amostrado (so parte das requisicoes), entao nao serve para "quanto cada usuario consome".
-- Este agregado conta 100% das requisicoes autenticadas em memoria e grava por upsert a cada
-- flush do recorder (mesmo padrao de obs.http_route_hourly). Retencao: 180 dias.
create table if not exists obs.user_traffic_hourly (
    bucket         timestamptz not null,
    user_id        text not null,
    account_id     text not null default '',
    path_module    text not null default '',
    calls          bigint not null default 0,
    errors_4xx     bigint not null default 0,
    errors_5xx     bigint not null default 0,
    total_ms       double precision not null default 0,
    max_ms         double precision not null default 0,
    response_bytes bigint not null default 0,
    queries_total  bigint not null default 0,
    primary key (bucket, user_id, account_id, path_module)
);

create index if not exists obs_user_traffic_hourly_module_bucket_idx
    on obs.user_traffic_hourly (path_module, bucket desc);
create index if not exists obs_user_traffic_hourly_user_bucket_idx
    on obs.user_traffic_hourly (user_id, bucket desc);
