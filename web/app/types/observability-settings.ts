// Tipos das configuracoes de alertas, e-mail e relatorio semanal (obs.settings).

export type ObsSettingsKey = 'alerts' | 'email' | 'weeklyReport' | 'vpsReports'

export interface ObsRuleSetting {
  enabled: boolean
  severity: string
  threshold: number | null
}

export interface ObsQuietHours {
  enabled: boolean
  start: string
  end: string
  timezone: string
  allowCritical: boolean
}

// Problema que abre e fecha varias vezes vira o aviso "se repete" (perDay em 24 h ou
// perWeek em 7 dias), no maximo 1 por semana.
export interface ObsRecurringSettings {
  enabled: boolean
  perDay: number
  perWeek: number
}

export interface ObsAlertSettings {
  recipients: string[]
  renotifyMinutes: number
  quietHours: ObsQuietHours
  rules: Record<string, ObsRuleSetting>
  // A partir desta severidade o alerta vira e-mail na hora; abaixo, so painel e resumo.
  minSeverity: string
  recurring: ObsRecurringSettings
}

export interface ObsEmailSettings {
  subjectPrefix: string
  group: boolean
  sections: string[]
  includeResolved: boolean
  footer: string
}

export interface ObsWeeklySettings {
  enabled: boolean
  weekday: number
  hour: number
  timezone: string
  recipients: string[]
}

export interface ObsVPSReportSettings {
  enabled: boolean
  morning: string
  evening: string
  timezone: string
  weeklyEnabled: boolean
  weekday: number
  weeklyTime: string
  recipients: string[]
}

export interface ObsRuleCatalogItem {
  rule: string
  label: string
  area: string
  hasThreshold: boolean
  defaultThreshold: number
  unit: string
  min: number
  max: number
}

export interface ObsSettingsChannel {
  email: string
  whatsapp: string
  smtpConfigured: boolean
  envRecipientCount: number
  alertRecipientCount: number
  weeklyRecipientCount: number
  cacheSeconds: number
}

export interface ObsSettings {
  alerts: ObsAlertSettings
  email: ObsEmailSettings
  weeklyReport: ObsWeeklySettings
  vpsReports: ObsVPSReportSettings
  rulesCatalog: ObsRuleCatalogItem[]
  channel: ObsSettingsChannel
  weeklyState: { lastSentAt: string | null; lastError: string }
}

export interface ObsTextPreview {
  subject: string
  text: string
  // HTML do e-mail (o que o cliente de e-mail mostra); vazio em versoes antigas da API.
  html?: string
}

export type ObsFieldErrors = Record<string, string>
