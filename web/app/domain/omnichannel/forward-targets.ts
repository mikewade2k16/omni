import type { Conversation } from '~/types'

// Destinos do "Encaminhar", como no WhatsApp: conversas recentes primeiro (para onde o proprio
// numero enviou por ultimo — grupo que so manda mensagem, silenciado ou arquivado, nunca entra),
// depois todos os grupos e todos os contatos por ultima atividade. Com busca, uma lista so.

export const FORWARD_MAX_TARGETS = 5
const RECENT_LIMIT = 6

export interface ForwardSection {
  key: 'recent' | 'groups' | 'contacts' | 'results'
  title: string
  items: Conversation[]
}

export function isGroupConversation(conversation: Conversation) {
  return conversation.externalId.trim().toLowerCase().endsWith('@g.us')
}

function isTechnicalLabel(value: string) {
  const normalized = value.trim().toLowerCase()
  if (!normalized) return true
  if (/@(s\.whatsapp\.net|g\.us|lid)$/.test(normalized)) return true
  return normalized.replace(/\D/g, '').length >= 7 && !/[a-z]/i.test(normalized)
}

export function forwardTargetPhone(conversation: Conversation) {
  const phone = conversation.contactPhone?.replace(/\D/g, '') ?? ''
  if (phone) return phone
  return isGroupConversation(conversation)
    ? ''
    : conversation.externalId.split('@')[0].replace(/\D/g, '')
}

export function forwardTargetName(conversation: Conversation) {
  const name = conversation.contactName?.trim() ?? ''
  if (name && !isTechnicalLabel(name)) return name
  if (isGroupConversation(conversation)) return 'Grupo sem nome'
  return forwardTargetPhone(conversation) || 'Contato'
}

function lastActivity(conversation: Conversation) {
  const value = Date.parse(conversation.lastMessageAt || conversation.updatedAt || '')
  return Number.isFinite(value) ? value : 0
}

function lastOwnOutbound(conversation: Conversation) {
  const value = Date.parse(conversation.lastOwnOutboundAt || '')
  return Number.isFinite(value) ? value : 0
}

function normalize(value: string) {
  return value.normalize('NFKD').replace(/[̀-ͯ]/g, '').toLowerCase()
}

export function buildForwardSections(
  conversations: Conversation[],
  activeConversationId: string | null,
  search: string,
): ForwardSection[] {
  const candidates = conversations
    .filter((entry) => entry.id !== activeConversationId)
    .sort((a, b) => lastActivity(b) - lastActivity(a))

  const needle = normalize(search.trim())
  if (needle) {
    const digits = needle.replace(/\D/g, '')
    const items = candidates.filter((entry) => {
      if (normalize(forwardTargetName(entry)).includes(needle)) return true
      return digits.length >= 3 && forwardTargetPhone(entry).includes(digits)
    })
    return [{ key: 'results', title: 'Resultados', items }]
  }

  const recent = candidates
    .filter((entry) => lastOwnOutbound(entry) > 0)
    .sort((a, b) => lastOwnOutbound(b) - lastOwnOutbound(a))
    .slice(0, RECENT_LIMIT)
  const recentIds = new Set(recent.map((entry) => entry.id))
  const rest = candidates.filter((entry) => !recentIds.has(entry.id))
  return [
    { key: 'recent' as const, title: 'Conversas recentes', items: recent },
    { key: 'groups' as const, title: 'Grupos', items: rest.filter(isGroupConversation) },
    {
      key: 'contacts' as const,
      title: 'Contatos',
      items: rest.filter((entry) => !isGroupConversation(entry)),
    },
  ].filter((section) => section.items.length > 0)
}
