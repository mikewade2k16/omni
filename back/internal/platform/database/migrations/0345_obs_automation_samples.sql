-- Amostra de saude da Automacao (sessao da WAHA do robo), gravada a cada 60 s pelo coletor
-- da API e lida pela regra automation_whatsapp_down. So amplia o check de source; as
-- linhas existentes continuam validas (api, agent, omnichannel).
alter table obs.system_samples drop constraint if exists system_samples_source_check;
alter table obs.system_samples
    add constraint system_samples_source_check check (source in ('api', 'agent', 'omnichannel', 'automation'));
