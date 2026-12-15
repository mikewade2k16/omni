// Padroes de uma versao nova do agente (o Go valida tudo ao salvar).
import type { OmniMediaConfig } from '~/domain/omnichannel/config-types'

export function defaultMediaConfig(): OmniMediaConfig {
  return {
    audio: { enabled: true, provider: 'openai', model: 'whisper-1', maxSeconds: 600 },
    image: { enabled: true, provider: 'openai', model: 'gpt-4o', maxBytes: 20 * 1024 * 1024 },
    video: {
      enabled: false,
      provider: 'gemini',
      model: 'gemini-2.5-flash',
      maxBytes: 60 * 1024 * 1024,
    },
    document: {
      enabled: false,
      provider: 'gemini',
      model: 'gemini-2.5-flash',
      maxBytes: 20 * 1024 * 1024,
      maxPages: 20,
    },
    includeInReply: true,
    retentionDays: 90,
  }
}
