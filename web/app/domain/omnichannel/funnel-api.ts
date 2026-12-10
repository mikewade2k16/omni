// I/O do funil de leads (rotas /v1/omnichannel/funnels e /lead-cards). account_id vai no
// header pelo api-client; a visibilidade e a mesma do inbox (decidida no Go).
import type { ApiRequest } from '~/domain/omnichannel/config-api'
import type {
  FunnelAgentRef,
  FunnelBoard,
  FunnelStats,
  LeadBoardStatus,
  LeadCard,
  LeadCardDetail,
} from '~/domain/omnichannel/funnel'

const BASE = '/v1/omnichannel'

export async function fetchFunnels(api: ApiRequest): Promise<FunnelAgentRef[]> {
  const res = (await api(`${BASE}/funnels`, { dedupe: false })) as { funnels?: FunnelAgentRef[] }
  return res?.funnels || []
}

export function fetchFunnelBoard(
  api: ApiRequest,
  agentId: string,
  filter: { status?: LeadBoardStatus; search?: string } = {},
): Promise<FunnelBoard> {
  const params = new URLSearchParams()
  if (filter.status) params.set('status', filter.status)
  if (filter.search?.trim()) params.set('search', filter.search.trim())
  const query = params.toString()
  return api(`${BASE}/funnels/${encodeURIComponent(agentId)}/board${query ? `?${query}` : ''}`, {
    dedupe: false,
  }) as Promise<FunnelBoard>
}

export function fetchFunnelStats(
  api: ApiRequest,
  agentId: string,
  days = 30,
): Promise<FunnelStats> {
  return api(`${BASE}/funnels/${encodeURIComponent(agentId)}/stats?days=${days}`, {
    dedupe: false,
  }) as Promise<FunnelStats>
}

export function fetchLeadCard(api: ApiRequest, cardId: string): Promise<LeadCardDetail> {
  return api(`${BASE}/lead-cards/${encodeURIComponent(cardId)}`, {
    dedupe: false,
  }) as Promise<LeadCardDetail>
}

export function moveLeadCard(
  api: ApiRequest,
  cardId: string,
  input: { stageKey: string; note?: string; revision: number },
): Promise<LeadCardDetail> {
  return api(`${BASE}/lead-cards/${encodeURIComponent(cardId)}/move`, {
    method: 'POST',
    body: input,
  }) as Promise<LeadCardDetail>
}

export function setLeadCardFields(
  api: ApiRequest,
  cardId: string,
  input: { fields: Record<string, string>; revision: number },
): Promise<LeadCardDetail> {
  return api(`${BASE}/lead-cards/${encodeURIComponent(cardId)}/fields`, {
    method: 'PATCH',
    body: input,
  }) as Promise<LeadCardDetail>
}

export function addLeadCardNote(
  api: ApiRequest,
  cardId: string,
  note: string,
): Promise<LeadCardDetail> {
  return api(`${BASE}/lead-cards/${encodeURIComponent(cardId)}/notes`, {
    method: 'POST',
    body: { note },
  }) as Promise<LeadCardDetail>
}

// Inicia (ou reinicia) manualmente o funil do contato da conversa. Sempre prevalece sobre a IA.
export function startLeadCard(
  api: ApiRequest,
  input: { conversationId: string; agentId: string; stageKey?: string },
): Promise<LeadCardDetail> {
  return api(`${BASE}/lead-cards`, { method: 'POST', body: input }) as Promise<LeadCardDetail>
}

export async function fetchConversationLeadCard(
  api: ApiRequest,
  conversationId: string,
): Promise<LeadCard | null> {
  const res = (await api(`${BASE}/conversations/${encodeURIComponent(conversationId)}/lead-card`, {
    dedupe: false,
  })) as { card?: LeadCard | null }
  return res?.card || null
}

// Mensagens recentes da conversa para o feed do card (mesma rota/visibilidade do inbox).
export interface LeadFeedMessage {
  id: string
  direction: 'INBOUND' | 'OUTBOUND' | string
  content: string
  messageType?: string
  mediaFileName?: string | null
  senderName?: string | null
  createdAt: string
}

export async function fetchLeadMessages(
  api: ApiRequest,
  conversationId: string,
  limit = 40,
): Promise<LeadFeedMessage[]> {
  const res = (await api(
    `${BASE}/conversations/${encodeURIComponent(conversationId)}/messages?limit=${limit}`,
    { dedupe: false },
  )) as { messages?: LeadFeedMessage[] }
  return res?.messages || []
}
