// Funil de leads: tipos do board, I/O e regras puras do editor do treinamento.
// O Go e a fonte de verdade: a validacao daqui so antecipa o erro para o administrador
// (espelha validateFunnelConfig em back/.../omnichannel/funnel_config.go).
import type {
  OmniFunnelColor,
  OmniFunnelConfig,
  OmniFunnelField,
  OmniFunnelFieldValue,
  OmniFunnelStage,
} from '~/domain/omnichannel/config-types'

export const FUNNEL_LIMITS = {
  stages: 12,
  fieldsTotal: 60,
  fieldsPerStage: 15,
  objections: 30,
  inactivityHours: 720,
} as const

const KEY_PATTERN = /^[a-z0-9_]{1,40}$/

export const FUNNEL_STAGE_KIND_LABEL: Record<OmniFunnelStage['kind'], string> = {
  open: 'Em andamento',
  won: 'Encerra como ganho',
  lost: 'Encerra como perdido',
}

export interface FunnelAgentRef {
  agentId: string
  name: string
  enabled: boolean
  config: OmniFunnelConfig
}

export interface LeadCard {
  id: string
  contactId: string
  conversationId: string
  agentId: string
  stageKey: string
  status: 'open' | 'won' | 'lost'
  fields: Record<string, OmniFunnelFieldValue>
  aiReason: string
  outcomeNote: string
  source: 'ai' | 'manual'
  ownerUserId: string
  manualAt: string | null
  stageEnteredAt: string
  lastAiAt: string | null
  closedAt: string | null
  revision: number
  createdAt: string
  updatedAt: string
  contactName: string
  contactPhone: string
  conversationState: string
  lastMessageAt: string | null
}

export interface LeadCardEvent {
  id: string
  kind: string
  actorType: 'ai' | 'user' | 'system'
  actorUserId: string
  actorName: string
  fromStage: string
  toStage: string
  payload: Record<string, unknown> | null
  createdAt: string
}

export interface FunnelBoard {
  funnel: FunnelAgentRef
  cards: LeadCard[]
}

export interface LeadCardDetail {
  card: LeadCard
  funnel: FunnelAgentRef
  events: LeadCardEvent[]
}

export interface FunnelStageStat {
  stageKey: string
  open: number
  closedInPeriod: number
  avgHoursInStage: number
}

export interface FunnelStats {
  periodDays: number
  stages: FunnelStageStat[]
  createdInPeriod: number
  wonInPeriod: number
  lostInPeriod: number
  avgHoursToClose: number
  movesByAi: number
  movesByUser: number
  movesBySystem: number
  aiRejected: number
}

export type LeadBoardStatus = 'open' | 'closed' | 'all'

// ---------------------------------------------------------------------------
// Editor do treinamento
// ---------------------------------------------------------------------------

export function emptyFunnelConfig(): OmniFunnelConfig {
  return { enabled: false, stages: [], objections: [], inactivityHours: 0, inactivityStageKey: '' }
}

// Ponto de partida editavel (o administrador troca tudo; nada aqui e regra fixa).
export function starterFunnelConfig(): OmniFunnelConfig {
  return {
    enabled: true,
    inactivityHours: 48,
    inactivityStageKey: 'sem_resposta',
    objections: [],
    stages: [
      {
        key: 'novo',
        name: 'Novo contato',
        kind: 'open',
        goal: 'Entender o que a pessoa procura, sem interrogatório.',
        advanceWhen: 'Sabemos o interesse principal.',
        extract: [
          { key: 'interesse', label: 'Interesse', description: 'O que procura', required: true },
        ],
      },
      {
        key: 'qualificacao',
        name: 'Qualificação',
        kind: 'open',
        goal: 'Descobrir se faz sentido para os dois lados.',
        advanceWhen: 'Orçamento e prazo conhecidos.',
        extract: [
          { key: 'orcamento', label: 'Orçamento', description: '', required: true },
          { key: 'prazo', label: 'Prazo', description: 'Quando pretende comprar', required: false },
        ],
      },
      {
        key: 'ganho',
        name: 'Venda fechada',
        kind: 'won',
        goal: 'O cliente confirmou a compra.',
        advanceWhen: '',
        extract: [],
      },
      {
        key: 'sem_perfil',
        name: 'Sem perfil',
        kind: 'lost',
        goal: 'Fora do público atendido.',
        advanceWhen: '',
        extract: [],
      },
      {
        key: 'sem_resposta',
        name: 'Sem resposta',
        kind: 'lost',
        goal: 'Parou de responder.',
        advanceWhen: '',
        extract: [],
      },
    ],
  }
}

// Aceita o jsonb salvo ({} = sem funil) e devolve uma copia editavel e completa.
export function funnelConfigFromVersion(raw: unknown): OmniFunnelConfig {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return emptyFunnelConfig()
  const cfg = raw as Partial<OmniFunnelConfig>
  return {
    enabled: Boolean(cfg.enabled),
    inactivityHours: Number(cfg.inactivityHours) || 0,
    inactivityStageKey: String(cfg.inactivityStageKey || ''),
    objections: (cfg.objections || []).map((item) => ({
      objection: String(item.objection || ''),
      response: String(item.response || ''),
    })),
    stages: (cfg.stages || []).map((stage) => ({
      key: String(stage.key || ''),
      name: String(stage.name || ''),
      kind: stage.kind === 'won' || stage.kind === 'lost' ? stage.kind : 'open',
      goal: String(stage.goal || ''),
      advanceWhen: String(stage.advanceWhen || ''),
      ...(stage.color && FUNNEL_COLOR_KEYS.includes(stage.color) ? { color: stage.color } : {}),
      extract: (stage.extract || []).map((field) => ({
        key: String(field.key || ''),
        label: String(field.label || ''),
        description: String(field.description || ''),
        required: Boolean(field.required),
      })),
    })),
  }
}

// Gera uma chave estavel a partir do nome ("Orçamento mensal" -> "orcamento_mensal").
export function funnelKeyFromLabel(label: string, taken: Iterable<string> = []): string {
  const base =
    label
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '_')
      .replace(/^_+|_+$/g, '')
      .slice(0, 36) || 'item'
  const used = new Set(taken)
  if (!used.has(base)) return base
  for (let i = 2; i < 1000; i += 1) {
    const candidate = `${base}_${i}`
    if (!used.has(candidate)) return candidate
  }
  return `${base}_${Date.now() % 1000}`
}

export function allFunnelFieldKeys(cfg: OmniFunnelConfig): string[] {
  return cfg.stages.flatMap((stage) => stage.extract.map((field) => field.key))
}

export function newFunnelStage(cfg: OmniFunnelConfig, name = 'Nova etapa'): OmniFunnelStage {
  return {
    key: funnelKeyFromLabel(
      name,
      cfg.stages.map((stage) => stage.key),
    ),
    name,
    kind: 'open',
    goal: '',
    advanceWhen: '',
    extract: [],
  }
}

export function newFunnelField(cfg: OmniFunnelConfig, label = 'Novo dado'): OmniFunnelField {
  return {
    key: funnelKeyFromLabel(label, allFunnelFieldKeys(cfg)),
    label,
    description: '',
    required: false,
  }
}

// Mensagem do primeiro problema (vazio = pode salvar). Mesmas regras do Go.
export function funnelConfigProblem(cfg: OmniFunnelConfig): string {
  if (!cfg.enabled && cfg.stages.length === 0) return ''
  if (cfg.enabled && cfg.stages.length === 0) return 'O funil ativo precisa de ao menos uma etapa.'
  if (cfg.stages.length > FUNNEL_LIMITS.stages) return `No máximo ${FUNNEL_LIMITS.stages} etapas.`
  if (cfg.stages[0]?.kind !== 'open') return 'A primeira etapa precisa ser "em andamento".'
  const stageKeys = new Set<string>()
  const fieldKeys = new Set<string>()
  let total = 0
  for (const stage of cfg.stages) {
    const name = stage.name.trim() || stage.key
    if (!stage.name.trim()) return 'Toda etapa precisa de nome.'
    if (!KEY_PATTERN.test(stage.key)) return `Chave inválida na etapa "${name}".`
    if (stageKeys.has(stage.key)) return `Chave repetida na etapa "${name}".`
    if (stage.extract.length > FUNNEL_LIMITS.fieldsPerStage)
      return `No máximo ${FUNNEL_LIMITS.fieldsPerStage} dados por etapa ("${name}").`
    stageKeys.add(stage.key)
    for (const field of stage.extract) {
      if (!field.label.trim()) return `Todo dado precisa de nome (etapa "${name}").`
      if (!KEY_PATTERN.test(field.key)) return `Chave inválida no dado "${field.label}".`
      if (fieldKeys.has(field.key))
        return `O dado "${field.label}" aparece em duas etapas. Cada dado é coletado uma vez.`
      fieldKeys.add(field.key)
      total += 1
    }
  }
  if (total > FUNNEL_LIMITS.fieldsTotal)
    return `No máximo ${FUNNEL_LIMITS.fieldsTotal} dados no funil.`
  if (cfg.objections.length > FUNNEL_LIMITS.objections)
    return `No máximo ${FUNNEL_LIMITS.objections} objeções.`
  if (cfg.objections.some((item) => !item.objection.trim() || !item.response.trim()))
    return 'Toda objeção precisa da frase do cliente e da resposta.'
  const hours = Number(cfg.inactivityHours) || 0
  if (hours < 0 || hours > FUNNEL_LIMITS.inactivityHours)
    return `Inatividade entre 0 e ${FUNNEL_LIMITS.inactivityHours} horas.`
  if (hours > 0) {
    const target = cfg.stages.find((stage) => stage.key === cfg.inactivityStageKey)
    if (!target || target.kind !== 'lost')
      return 'Escolha uma etapa "encerra como perdido" para o encerramento por inatividade.'
  }
  return ''
}

// Copia limpa para o PUT/POST da versao (sem campos vazios de inatividade quando desligada).
export function funnelConfigForSave(cfg: OmniFunnelConfig): OmniFunnelConfig {
  const hours = Math.max(0, Math.round(Number(cfg.inactivityHours) || 0))
  return {
    enabled: cfg.enabled,
    inactivityHours: hours,
    inactivityStageKey: hours > 0 ? cfg.inactivityStageKey : '',
    objections: cfg.objections.map((item) => ({
      objection: item.objection.trim(),
      response: item.response.trim(),
    })),
    stages: cfg.stages.map((stage) => ({
      key: stage.key,
      name: stage.name.trim(),
      kind: stage.kind,
      goal: stage.goal.trim(),
      advanceWhen: stage.advanceWhen.trim(),
      ...(stage.color ? { color: stage.color } : {}),
      extract: stage.extract.map((field) => ({
        key: field.key,
        label: field.label.trim(),
        description: field.description.trim(),
        required: field.required,
      })),
    })),
  }
}

export function funnelStageName(cfg: OmniFunnelConfig | undefined, key: string): string {
  return cfg?.stages.find((stage) => stage.key === key)?.name || key || '—'
}

export function funnelFieldLabel(cfg: OmniFunnelConfig | undefined, key: string): string {
  for (const stage of cfg?.stages || []) {
    const field = stage.extract.find((item) => item.key === key)
    if (field) return field.label
  }
  return key
}

// Dados obrigatorios da etapa ainda nao coletados (o card mostra "faltam X").
export function missingRequiredFields(cfg: OmniFunnelConfig | undefined, card: LeadCard): string[] {
  const stage = cfg?.stages.find((item) => item.key === card.stageKey)
  if (!stage) return []
  return stage.extract
    .filter((field) => field.required && !card.fields?.[field.key]?.value)
    .map((field) => field.label)
}

const EVENT_LABEL: Record<string, string> = {
  created: 'Card criado',
  stage_changed: 'Mudou de etapa',
  fields_set: 'Dados atualizados',
  closed: 'Encerrado',
  reopened: 'Reaberto',
  restarted: 'Reiniciado',
  owner_changed: 'Responsável alterado',
  note: 'Nota',
  ai_rejected: 'IA tentou mover (bloqueado pela ação manual)',
}

export function leadEventLabel(kind: string): string {
  return EVENT_LABEL[kind] || kind
}

export function leadActorLabel(event: LeadCardEvent): string {
  if (event.actorType === 'ai') return 'IA'
  if (event.actorType === 'system') return 'Sistema'
  return event.actorName || 'Atendente'
}

// ---------------------------------------------------------------------------
// Board
// ---------------------------------------------------------------------------

export interface FunnelColumn {
  stage: OmniFunnelStage
  cards: LeadCard[]
}

// Abertos = etapas em andamento; encerrados = ganho/perdido; todos = todas. Card numa etapa
// que saiu do treinamento continua visivel numa coluna "fora do funil".
export function funnelColumns(
  cfg: OmniFunnelConfig | undefined,
  cards: LeadCard[],
  status: LeadBoardStatus,
): FunnelColumn[] {
  const stages = (cfg?.stages || []).filter((stage) =>
    status === 'all' ? true : status === 'open' ? stage.kind === 'open' : stage.kind !== 'open',
  )
  const byStage = new Map<string, LeadCard[]>()
  for (const card of cards) {
    const list = byStage.get(card.stageKey) || []
    list.push(card)
    byStage.set(card.stageKey, list)
  }
  const columns = stages.map((stage) => ({ stage, cards: byStage.get(stage.key) || [] }))
  const known = new Set(stages.map((stage) => stage.key))
  const orphans = cards.filter((card) => !known.has(card.stageKey))
  if (orphans.length) {
    columns.push({
      stage: {
        key: '__fora__',
        name: 'Fora do funil atual',
        kind: 'open',
        goal: 'Etapa removida do treinamento. Mova o card para uma etapa atual.',
        advanceWhen: '',
        extract: [],
      },
      cards: orphans,
    })
  }
  return columns
}

export function funnelConversionRate(stats: FunnelStats | null): number | null {
  if (!stats) return null
  const closed = stats.wonInPeriod + stats.lostInPeriod
  return closed > 0 ? Math.round((stats.wonInPeriod / closed) * 100) : null
}

export function hoursLabel(hours: number): string {
  if (!Number.isFinite(hours) || hours <= 0) return '—'
  if (hours < 1) return `${Math.max(1, Math.round(hours * 60))} min`
  if (hours < 48) return `${Math.round(hours)} h`
  return `${Math.round(hours / 24)} d`
}

export function sinceLabel(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return '—'
  const time = Date.parse(iso)
  if (!Number.isFinite(time)) return '—'
  return hoursLabel((now - time) / 3_600_000)
}

// ---------------------------------------------------------------------------
// Cores (paleta fechada; o Go valida a chave) e modelos prontos
// ---------------------------------------------------------------------------

export const FUNNEL_COLORS: Record<OmniFunnelColor, string> = {
  sky: '#7cc4fa',
  blue: '#5b8def',
  violet: '#a78bfa',
  pink: '#f9a8c9',
  red: '#f87171',
  orange: '#fbbf5e',
  yellow: '#f5e26b',
  lime: '#b7e35b',
  green: '#4cc38a',
  teal: '#3cc2c0',
  gray: '#a3a9b3',
}

export const FUNNEL_COLOR_KEYS = Object.keys(FUNNEL_COLORS) as OmniFunnelColor[]
const OPEN_SEQUENCE: OmniFunnelColor[] = [
  'sky',
  'yellow',
  'orange',
  'pink',
  'violet',
  'teal',
  'blue',
]

// Cor efetiva da etapa: a escolhida ou, sem escolha, pela posicao/tipo (como no Kommo).
export function funnelStageColor(cfg: OmniFunnelConfig | undefined, stageKey: string): string {
  const stages = cfg?.stages || []
  const stage = stages.find((item) => item.key === stageKey)
  if (!stage) return FUNNEL_COLORS.gray
  if (stage.color) return FUNNEL_COLORS[stage.color]
  if (stage.kind === 'won') return FUNNEL_COLORS.green
  if (stage.kind === 'lost') return FUNNEL_COLORS.gray
  const index = stages.filter((item) => item.kind === 'open').indexOf(stage)
  return FUNNEL_COLORS[OPEN_SEQUENCE[index % OPEN_SEQUENCE.length]!]
}

export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  return (
    ((parts[0]?.[0] || '') + (parts.length > 1 ? parts[parts.length - 1]![0] : '')).toUpperCase() ||
    '?'
  )
}

export function shortDate(iso: string | null | undefined, now = new Date()): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  const time = date.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
  const sameDay = date.toDateString() === now.toDateString()
  if (sameDay) return `Hoje ${time}`
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (date.toDateString() === yesterday.toDateString()) return `Ontem ${time}`
  return date.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit' }) + ` ${time}`
}
