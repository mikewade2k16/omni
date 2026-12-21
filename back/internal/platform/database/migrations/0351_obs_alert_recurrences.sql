-- Aviso "se repete" (2026-12-21): problema que abre e fecha varias vezes (padrao 3 em 24 h ou
-- 5 em 7 dias) vira um e-mail proprio, no maximo 1 por semana por fingerprint. Esta tabela guarda
-- quando o ultimo aviso saiu; as ocorrencias continuam vindo de obs.alerts.
-- Ver back/internal/modules/observability/AGENT.md (Avisos por e-mail).

create table if not exists obs.alert_recurrences (
    fingerprint      text primary key,
    rule             text not null,
    notified_at      timestamptz not null,
    occurrences_week integer not null default 0
);

-- Janela de 7 dias por first_seen (recorrencia e resumo semanal).
create index if not exists alerts_first_seen_idx on obs.alerts (first_seen desc);
