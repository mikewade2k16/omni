-- Foto de perfil das conversas (contato e grupo). A URL do CDN do WhatsApp expira em alguns
-- dias, entao o agendador do omnichannel reconsulta o provedor periodicamente. Esta coluna
-- marca a ultima consulta (com ou sem foto) para nao repetir a chamada a cada ciclo.
alter table messaging.conversations
    add column if not exists contact_avatar_checked_at timestamptz;

create index if not exists messaging_conversations_avatar_refresh_idx
    on messaging.conversations (contact_avatar_checked_at nulls first, last_message_at desc)
    where channel = 'WHATSAPP';
