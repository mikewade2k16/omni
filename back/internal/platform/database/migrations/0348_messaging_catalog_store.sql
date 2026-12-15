-- Perfil da loja junto da fonte de catalogo (cerebro hibrido). O comportamento de
-- atendente-vendedor fica no cerebro; nome, segmento, tom, entrega, pagamento etc. da loja
-- ficam aqui. Escolher o catalogo = escolher a loja. Ver omnichannel/AGENT.md.
alter table messaging.catalog_sources
  add column if not exists store jsonb not null default '{}'::jsonb;
