import type { WhatsAppStatusResponse } from '~/types'

export function isRealWhatsAppConnected(status: WhatsAppStatusResponse | null): boolean {
  if (!status || status.provider === 'mock' || status.isActive === false) return false
  const state = String(
    (status.connectionState as { instance?: { state?: string } } | undefined)?.instance?.state ??
      '',
  )
    .trim()
    .toLowerCase()
  return state === 'open' || state === 'connected'
}

export function whatsappProviderLabel(provider?: string): string {
  switch (provider) {
    case 'mock':
      return 'Conexão simulada'
    case 'evolution':
      return 'WhatsApp por QR'
    case 'meta_whatsapp_cloud':
      return 'API oficial do WhatsApp'
    default:
      return 'WhatsApp'
  }
}

export interface InboxWhatsAppGateInput {
  loading: boolean
  status: WhatsAppStatusResponse | null
  configured: boolean
  connected: boolean
  connectionState: string
  channelFilter: string
  selectedInstanceId: string
  accessibleInstanceCount: number
}

/**
 * Decide se o inbox WhatsApp deve ser bloqueado por desconexao. So bloqueia quando o status
 * e inequivoco e representa o que a tela mostra: uma conexao especifica selecionada, ou uma
 * unica conexao acessivel. Com varias conexoes em "todas", o status e o da padrao e nao pode
 * esconder conversas de uma conexao saudavel. Provedor indisponivel e conexao simulada nao
 * bloqueiam; Instagram nao depende do WhatsApp.
 */
export function shouldBlockInboxForWhatsAppDisconnect(input: InboxWhatsAppGateInput): boolean {
  if (input.loading || !input.status || !input.configured || input.connected) return false
  if (input.status.provider === 'mock') return false
  if (input.connectionState === 'provider_unavailable') return false
  if (input.channelFilter.toUpperCase() === 'INSTAGRAM') return false
  const scoped = input.selectedInstanceId.trim() !== '' && input.selectedInstanceId !== 'all'
  return scoped || input.accessibleInstanceCount <= 1
}
