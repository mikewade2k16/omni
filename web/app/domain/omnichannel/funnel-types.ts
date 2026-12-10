// Funil de leads (treinamento do agente). A IA propoe etapa/campos; o Go valida e aplica;
// acao manual sempre prevalece. Contrato: back/.../omnichannel/funnel_config.go.

export type OmniFunnelStageKind = 'open' | 'won' | 'lost'

export interface OmniFunnelField {
  key: string
  label: string
  description: string
  required: boolean
}

export interface OmniFunnelStage {
  key: string
  name: string
  kind: OmniFunnelStageKind
  goal: string
  advanceWhen: string
  extract: OmniFunnelField[]
  color?: OmniFunnelColor
}

export type OmniFunnelColor =
  | 'sky'
  | 'blue'
  | 'violet'
  | 'pink'
  | 'red'
  | 'orange'
  | 'yellow'
  | 'lime'
  | 'green'
  | 'teal'
  | 'gray'

export interface OmniFunnelObjection {
  objection: string
  response: string
}

export interface OmniFunnelConfig {
  enabled: boolean
  stages: OmniFunnelStage[]
  objections: OmniFunnelObjection[]
  inactivityHours: number
  inactivityStageKey: string
}

export interface OmniFunnelFieldValue {
  value: string
  evidence?: string
  source: 'ai' | 'user' | string
  at?: string
}

export interface OmniFunnelPromptState {
  stageKey: string
  status: 'open' | 'won' | 'lost'
  fields: Record<string, OmniFunnelFieldValue>
}

export interface OmniFunnelProposal {
  stageKey?: string
  reason?: string
  fields?: Record<string, OmniFunnelFieldValue>
  rejected?: string[]
}
