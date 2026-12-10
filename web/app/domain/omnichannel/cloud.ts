// API oficial do WhatsApp (Meta Cloud) no front: tipos e regras puras. O back decide tudo
// (janela de 24 h, modelos aprovados, credenciais); aqui so formatamos para a tela.
import type { OmniCapabilities } from '~/domain/omnichannel/config-types'

export type CloudProviderKey = 'evolution' | 'meta_whatsapp_cloud' | 'waha' | 'mock'

export interface MetaCloudConfig {
  instanceId: string
  provider: CloudProviderKey
  active: boolean
  configured: boolean
  wabaId: string
  phoneNumberId: string
  businessPortfolioId: string
  appId: string
  graphVersion: string
  webhookMode: 'waba_override' | 'account_callback'
  credentialsSet: boolean
  webhookPath: string
  webhookUrl: string
  generatedVerifyToken?: string
  updatedAt?: string
}

export interface MetaCloudConfigInput {
  wabaId: string
  phoneNumberId: string
  businessPortfolioId?: string
  appId?: string
  graphVersion?: string
  webhookMode?: 'waba_override' | 'account_callback'
  accessToken?: string
  appSecret?: string
  verifyToken?: string
}

export interface CloudNumberHealth {
  displayPhoneNumber: string
  verifiedName: string
  qualityRating: string
  codeVerificationStatus: string
  nameStatus: string
  messagingLimitTier: string
  status: string
  platformType: string
}

export interface ConversationChannelState {
  provider: string
  capabilities: OmniCapabilities
  windowOpen: boolean
  windowExpiresAt: string | null
}

export interface ConversationTemplate {
  name: string
  language: string
  category: string
  body: string
  parameters: number
}

export interface CloudTemplate {
  id: string
  name: string
  language: string
  category: string
  status: string
  qualityRating: string | null
  lastSyncedAt: string | null
}

// Rotulos curtos para a tela de numeros (o usuario escolhe "como conectar", nao "provider").
export const CLOUD_PROVIDER_LABEL: Record<string, string> = {
  evolution: 'WhatsApp por QR (Evolution)',
  meta_whatsapp_cloud: 'API oficial da Meta',
  waha: 'WhatsApp por QR (WAHA)',
  mock: 'Teste (sem número real)',
}

const QUALITY_LABEL: Record<string, string> = {
  GREEN: 'Alta',
  YELLOW: 'Média',
  RED: 'Baixa',
  UNKNOWN: 'Sem avaliação',
}

export function qualityLabel(value: string): string {
  return QUALITY_LABEL[(value || '').toUpperCase()] || value || 'Sem avaliação'
}

// Codigos gravados em provider_error_code quando um envio falha de vez. Texto curto que diz
// o que fazer; codigo desconhecido cai no generico.
const FAILURE_REASON: Record<string, string> = {
  window_closed: 'Fora da janela de 24 h: envie um modelo aprovado.',
  template_not_approved: 'Modelo não aprovado pela Meta.',
  meta_131047: 'Fora da janela de 24 h: envie um modelo aprovado.',
  meta_131026: 'O número do cliente não pode receber mensagens.',
  meta_131030: 'Destinatário fora da lista de teste do app na Meta.',
  meta_190: 'Token da API oficial expirado. Atualize em Configurar > Números.',
  meta_368: 'A Meta bloqueou temporariamente este número.',
  meta_131031: 'Conta bloqueada pela Meta.',
  meta_131048: 'Envio limitado por denúncias de spam.',
  meta_130429: 'Limite de envio da Meta atingido. Tente em alguns minutos.',
  meta_131056: 'Muitas mensagens para este contato. Aguarde um pouco.',
  no_instance: 'Conversa sem conexão de WhatsApp ativa. Verifique a conexão do número.',
  no_destination: 'Conversa sem destino válido (número ou grupo).',
  send_failed: 'O WhatsApp recusou o envio. Tente novamente.',
}

export function failureReason(code: string | null | undefined): string {
  if (!code) return ''
  return FAILURE_REASON[code] || 'O provedor recusou o envio.'
}

// Tempo restante da janela em texto curto ("fecha em 5 h", "fecha em 12 min"). null quando
// nao ha janela (fechada ou nunca aberta).
export function windowRemainingLabel(expiresAt: string | null, now = Date.now()): string | null {
  if (!expiresAt) return null
  const ms = new Date(expiresAt).getTime() - now
  if (!Number.isFinite(ms) || ms <= 0) return null
  const minutes = Math.floor(ms / 60000)
  if (minutes < 60) return `fecha em ${Math.max(1, minutes)} min`
  return `fecha em ${Math.floor(minutes / 60)} h`
}

// Preenche {{1}}, {{2}}... com os valores digitados; variavel vazia fica visivel como [1].
export function renderTemplate(body: string, values: string[]): string {
  return body.replace(/\{\{\s*(\d+)\s*\}\}/g, (_, raw: string) => {
    const value = (values[Number(raw) - 1] || '').trim()
    return value || `[${raw}]`
  })
}

export function templateReady(template: ConversationTemplate, values: string[]): boolean {
  for (let i = 0; i < template.parameters; i++) {
    if (!(values[i] || '').trim()) return false
  }
  return true
}
