-- Devolver para IA: o operador devolve uma conversa assumida por humano para o agente
-- (POST /v1/omnichannel/conversations/{id}/resume-ai). O evento de auditoria AI_RESUMED
-- entra no CHECK; a lista anterior (0298) e preservada integralmente.

alter table messaging.audit_events drop constraint if exists messaging_audit_events_type_ck;

alter table messaging.audit_events
    add constraint messaging_audit_events_type_ck check (event_type in (
        'MESSAGE_OUTBOUND_QUEUED', 'MESSAGE_OUTBOUND_SENT', 'MESSAGE_OUTBOUND_FAILED',
        'CONVERSATION_STATUS_CHANGED', 'CONVERSATION_ASSIGNED',
        'MESSAGE_FORWARDED', 'MESSAGE_DELETED_FOR_ALL',
        'MESSAGE_MEDIA_READY', 'MESSAGE_MEDIA_FAILED', 'MESSAGE_MEDIA_RETRY',
        'CONTACT_MERGED', 'CONTACT_MERGE_UNDONE',
        'HANDOFF_REQUESTED', 'HANDOFF_ACCEPTED', 'CONVERSATION_RELEASED',
        'CONVERSATION_TRANSFERRED', 'SLA_UPDATED',
        'AI_TOOL_REQUESTED', 'AI_TOOL_COMPLETED', 'AI_TOOL_DENIED',
        'AI_TOOL_FAILED', 'AI_TOOL_TIMEOUT',
        'AI_TOOL_APPROVAL_REQUESTED', 'AI_TOOL_APPROVED', 'AI_TOOL_REJECTED',
        'WHATSAPP_INSTANCE_HISTORY_RESET', 'WHATSAPP_INSTANCE_ACCESS_CHANGED',
        'AI_RESUMED'
    ));
