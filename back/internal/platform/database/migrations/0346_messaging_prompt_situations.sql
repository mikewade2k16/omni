-- Situacoes do prompt do cerebro do Omnichannel (2026-12-12).
--
-- Regras do treinamento que acrescentam instrucoes ao prompt somente quando o contexto do
-- atendimento casa (contato novo/recorrente, canal, etapa do funil, palavras-chave). Ficam
-- versionadas junto do agente, com o mesmo historico/rollback do prompt. O prompt base
-- continua valendo sempre; a situacao soma, nunca substitui.

alter table messaging.ai_agent_versions
    add column if not exists prompt_situations jsonb not null default '{"items":[]}'::jsonb;
