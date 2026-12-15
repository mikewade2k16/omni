-- Ficha do cerebro hibrido (estado, nota, tentativas, fatos, itens oferecidos) no card do
-- lead. No atendimento real a ficha mora no card aberto do contato; o funil mostra a etapa
-- e os campos, e esta coluna guarda o resto que a decisao precisa no proximo turno.
-- Ver omnichannel/AGENT.md (Cerebro hibrido).
alter table messaging.lead_cards
  add column if not exists playbook_lead jsonb not null default '{}'::jsonb;
