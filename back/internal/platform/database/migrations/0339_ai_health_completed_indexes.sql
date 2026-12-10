-- Saude da IA fora do omnichannel (alerta ai_down da observabilidade; observability/AGENT.md,
-- "Decisao: IA fora do ar avisa em minutos").
--
-- A cada rodada de 60 s o motor de alertas conta, em todas as contas, as falhas do modelo
-- seguidas desde a ultima resposta ok, na ultima hora. Os indices existentes comecam por
-- account_id; sem estes, cada rodada varreria as tabelas de runs inteiras.

create index if not exists finance_plus_llm_runs_completed_idx
    on finance.plus_llm_runs (completed_at desc)
    where completed_at is not null;

create index if not exists intelligence_runtime_runs_completed_idx
    on intelligence.runtime_runs (completed_at desc)
    where completed_at is not null;
