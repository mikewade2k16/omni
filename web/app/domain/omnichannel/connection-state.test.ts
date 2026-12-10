import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import type { WhatsAppStatusResponse } from '~/types'
import {
  isRealWhatsAppConnected,
  shouldBlockInboxForWhatsAppDisconnect,
  whatsappProviderLabel,
} from './connection-state'
import { useOmnichannelAdminConnectionState } from '~/composables/omnichannel/useOmnichannelAdminConnectionState'

describe('estado real da conexão WhatsApp', () => {
  it('não apresenta mock ou conexão desativada como canal real pronto', () => {
    const status = {
      configured: true,
      provider: 'mock',
      connectionState: { instance: { state: 'open' } },
    }
    expect(isRealWhatsAppConnected(status)).toBe(false)
    expect(isRealWhatsAppConnected({ ...status, provider: 'evolution', isActive: false })).toBe(
      false,
    )
    expect(isRealWhatsAppConnected({ ...status, provider: 'evolution', isActive: true })).toBe(true)
    expect(whatsappProviderLabel('mock')).toBe('Conexão simulada')
    expect(whatsappProviderLabel('meta_whatsapp_cloud')).toBe('API oficial do WhatsApp')
    expect(whatsappProviderLabel()).toBe('WhatsApp')
  })

  it('atualiza o aviso conforme o provider e o cadastro autoritativos', () => {
    const statusResult = ref<WhatsAppStatusResponse>({
      configured: true,
      provider: 'mock',
      connectionState: { instance: { state: 'open' } },
    })
    const state = useOmnichannelAdminConnectionState({ statusResult, qrResult: ref(null) })
    expect(state.isConnected.value).toBe(false)
    expect(state.connectionStateLabel.value).toContain('MOCK')
    expect(state.connectionAlertDescription.value).toContain('não recebe')
    statusResult.value = { ...statusResult.value, provider: 'evolution', isActive: false }
    expect(state.isConnected.value).toBe(false)
    expect(state.connectionStateLabel.value).toBe('Conexão desativada')
    statusResult.value.isActive = true
    expect(state.isConnected.value).toBe(true)
    expect(state.connectionStateLabel.value).toBe('Conectado')
  })
})

describe('shouldBlockInboxForWhatsAppDisconnect', () => {
  const base = {
    loading: false,
    status: { provider: 'evolution', isActive: true } as never,
    configured: true,
    connected: false,
    connectionState: 'close',
    channelFilter: 'all',
    selectedInstanceId: 'all',
    accessibleInstanceCount: 1,
  }

  it('bloqueia quando a unica conexao esta desconectada', () => {
    expect(shouldBlockInboxForWhatsAppDisconnect(base)).toBe(true)
  })

  it('bloqueia quando aguarda leitura do QR', () => {
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, connectionState: 'connecting' })).toBe(
      true,
    )
  })

  it('nao bloqueia conectado, carregando, sem status ou sem configuracao', () => {
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, connected: true })).toBe(false)
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, loading: true })).toBe(false)
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, status: null })).toBe(false)
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, configured: false })).toBe(false)
  })

  it('nao bloqueia provedor indisponivel, conexao simulada nem Instagram', () => {
    expect(
      shouldBlockInboxForWhatsAppDisconnect({ ...base, connectionState: 'provider_unavailable' }),
    ).toBe(false)
    expect(
      shouldBlockInboxForWhatsAppDisconnect({ ...base, status: { provider: 'mock' } as never }),
    ).toBe(false)
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, channelFilter: 'INSTAGRAM' })).toBe(
      false,
    )
  })

  it('com varias conexoes em "todas" nao esconde conexao saudavel', () => {
    expect(shouldBlockInboxForWhatsAppDisconnect({ ...base, accessibleInstanceCount: 3 })).toBe(
      false,
    )
  })

  it('com varias conexoes, bloqueia a especifica selecionada que esta desconectada', () => {
    expect(
      shouldBlockInboxForWhatsAppDisconnect({
        ...base,
        accessibleInstanceCount: 3,
        selectedInstanceId: 'inst-1',
      }),
    ).toBe(true)
  })
})
