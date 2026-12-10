-- "Conversas recentes" do Encaminhar seguem o WhatsApp: entram as conversas para onde o
-- proprio numero enviou por ultimo (pelo painel ou pelo aparelho), nao as que so recebem
-- mensagem. A lista calcula esse instante por conversa; o indice parcial so guarda os envios
-- humanos/do aparelho, entao fica pequeno e a busca e uma leitura do topo do indice.
create index if not exists messaging_messages_own_outbound_idx
    on messaging.messages (account_id, conversation_id, created_at desc)
    where direction = 'OUTBOUND' and origin in ('human', 'provider_device');
