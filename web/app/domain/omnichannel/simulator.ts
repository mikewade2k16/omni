// Simulador de clientes — tipos e I/O. Espelha back/internal/modules/omnichannel/simulator.go.
// A mensagem entra pelo inbound real (provider mock): conversa, IA, funil e Inbox de verdade;
// so o transporte e falso. Cliente novo nao tem nome nem telefone (como um lead de Instagram):
// o servidor gera so um identificador e o atendente descobre o nome e pede o numero.
import type { createApiRequest } from '~/utils/api-client'

type ApiRequest = ReturnType<typeof createApiRequest>

export interface SimulatorChannel {
  id: string
  name: string
  displayName: string
  agentName: string
  clientName: string
}

export interface SimulatorChat {
  conversationId: string
  /** Identidade do cliente de teste (sim-...). Ele nao tem telefone ate informar um. */
  contact: string
  phone: string
  contactName: string
  state: string
  lastText: string
  lastAt: string | null
  stageKey: string
}

export interface SimulatorMessage {
  id: string
  fromMe: boolean
  origin: string
  text: string
  status: string
  createdAt: string
  /** TEXT | IMAGE | AUDIO | VIDEO | DOCUMENT */
  type?: string
  /** Presente quando o arquivo ja esta gravado (vazio = ainda chegando). */
  mediaUrl?: string
  fileName?: string
  mimeType?: string
}

const BASE = '/v1/omnichannel/simulator/channels'

function items<T>(out: unknown): T[] {
  const list = (out as { items?: unknown } | null)?.items
  return Array.isArray(list) ? (list as T[]) : []
}

export async function fetchSimulatorChannels(api: ApiRequest): Promise<SimulatorChannel[]> {
  return items<SimulatorChannel>(await api(BASE, { dedupe: false }))
}

export async function fetchSimulatorChats(
  api: ApiRequest,
  channelId: string,
): Promise<SimulatorChat[]> {
  return items<SimulatorChat>(
    await api(`${BASE}/${encodeURIComponent(channelId)}/chats`, {
      dedupe: false,
      skipObserver: true,
    }),
  )
}

export async function fetchSimulatorMessages(
  api: ApiRequest,
  channelId: string,
  conversationId: string,
): Promise<SimulatorMessage[]> {
  const path = `${BASE}/${encodeURIComponent(channelId)}/chats/${encodeURIComponent(conversationId)}/messages`
  return items<SimulatorMessage>(await api(path, { dedupe: false, skipObserver: true }))
}

/** Envia como cliente. Sem `contact` abre um atendimento novo; devolve o id do cliente. */
export async function sendSimulatorMessage(
  api: ApiRequest,
  channelId: string,
  text: string,
  contact = '',
): Promise<string> {
  const out = await api(`${BASE}/${encodeURIComponent(channelId)}/messages`, {
    method: 'POST',
    body: { contact, text },
  })
  return String((out as { contact?: unknown } | null)?.contact || '')
}

/** Envia um arquivo como cliente (foto, audio, video ou documento), com legenda opcional. */
export async function sendSimulatorMedia(
  api: ApiRequest,
  channelId: string,
  file: File,
  caption = '',
  contact = '',
): Promise<string> {
  const form = new FormData()
  form.append('contact', contact)
  form.append('caption', caption)
  form.append('file', file, file.name)
  const out = await api(`${BASE}/${encodeURIComponent(channelId)}/media`, {
    method: 'POST',
    body: form,
  })
  return String((out as { contact?: unknown } | null)?.contact || '')
}

/** Arquivo de uma mensagem pelo endpoint autenticado do Inbox. */
export async function fetchSimulatorMedia(
  api: ApiRequest,
  conversationId: string,
  messageId: string,
): Promise<Blob> {
  const path = `/v1/omnichannel/conversations/${encodeURIComponent(conversationId)}/messages/${encodeURIComponent(messageId)}/media?disposition=inline`
  return (await api(path, { responseType: 'blob', dedupe: false, skipObserver: true })) as Blob
}

export async function clearSimulator(api: ApiRequest, channelId: string): Promise<number> {
  const out = await api(`${BASE}/${encodeURIComponent(channelId)}/clear`, {
    method: 'POST',
    body: {},
  })
  return Number((out as { removed?: unknown } | null)?.removed || 0)
}

/** Etapa do funil em texto (a chave vem do funil da versao; sem nome aqui, so legivel). */
export function stageLabel(key: string): string {
  if (!key) return 'sem card'
  const text = key.replace(/_/g, ' ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

export function simulatorChatTitle(chat: SimulatorChat | null): string {
  if (!chat) return 'Atendimento novo'
  return chat.contactName || `Cliente ${chat.contact.slice(-4)}`
}

export function simulatorTime(value: string | null): string {
  if (!value) return ''
  return new Date(value).toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
}
