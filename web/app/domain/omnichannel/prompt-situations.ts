// Situacoes do prompt (ai_agent_versions.prompt_situations). Somam instrucoes ao prompt
// somente quando o contexto do atendimento casa. A validacao final e do Go
// (normalizePromptSituations); aqui so evitamos mandar o que ele recusaria.

export type SituationContact = 'any' | 'new' | 'returning'
export type SituationChannel = 'WHATSAPP' | 'INSTAGRAM'

export interface PromptSituationWhen {
  contact: SituationContact
  channels: SituationChannel[]
  funnelStages: string[]
  keywords: string[]
}

export interface PromptSituation {
  key: string
  name: string
  enabled: boolean
  when: PromptSituationWhen
  instructions: string
}

export interface PromptSituationsConfig {
  items: PromptSituation[]
}

export const MAX_SITUATIONS = 20
export const MAX_SITUATIONS_APPLIED = 3
export const MAX_SITUATION_INSTRUCTIONS = 4000
const MAX_KEYWORDS = 30
const KEY_PATTERN = /^[a-z0-9][a-z0-9_-]{0,63}$/

export const SITUATION_CONTACT_LABEL: Record<SituationContact, string> = {
  any: 'Qualquer contato',
  new: 'Contato novo',
  returning: 'Contato que já conversou',
}

export function emptySituation(existingKeys: string[]): PromptSituation {
  return {
    key: uniqueSituationKey('situacao', existingKeys),
    name: '',
    enabled: true,
    when: { contact: 'any', channels: [], funnelStages: [], keywords: [] },
    instructions: '',
  }
}

export function situationKeyFromName(name: string): string {
  const slug = name
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48)
  return slug || 'situacao'
}

export function uniqueSituationKey(base: string, existingKeys: string[]): string {
  const taken = new Set(existingKeys)
  if (!taken.has(base)) return base
  for (let index = 2; ; index++) {
    const candidate = `${base}-${index}`
    if (!taken.has(candidate)) return candidate
  }
}

function list(value: unknown): string[] {
  return Array.isArray(value)
    ? value.filter((item): item is string => typeof item === 'string')
    : []
}

export function situationsFromVersion(raw: unknown): PromptSituationsConfig {
  const items = (raw as { items?: unknown } | null)?.items
  if (!Array.isArray(items)) return { items: [] }
  return {
    items: items.map((item: Record<string, unknown>) => {
      const when = (item.when || {}) as Record<string, unknown>
      const contact = when.contact === 'new' || when.contact === 'returning' ? when.contact : 'any'
      return {
        key: String(item.key || ''),
        name: String(item.name || ''),
        enabled: Boolean(item.enabled),
        when: {
          contact,
          channels: list(when.channels).filter(
            (channel): channel is SituationChannel =>
              channel === 'WHATSAPP' || channel === 'INSTAGRAM',
          ),
          funnelStages: list(when.funnelStages),
          keywords: list(when.keywords),
        },
        instructions: String(item.instructions || ''),
      }
    }),
  }
}

export function situationsForSave(cfg: PromptSituationsConfig): PromptSituationsConfig {
  return {
    items: cfg.items.map((item) => ({
      ...item,
      key: item.key.trim(),
      name: item.name.trim(),
      instructions: item.instructions.trim(),
      when: {
        ...item.when,
        keywords: item.when.keywords.map((keyword) => keyword.trim()).filter(Boolean),
      },
    })),
  }
}

export function situationsProblem(cfg: PromptSituationsConfig): string {
  if (cfg.items.length > MAX_SITUATIONS) return `no máximo ${MAX_SITUATIONS} situações.`
  const seen = new Set<string>()
  for (const item of cfg.items) {
    const label = item.name.trim() || 'sem nome'
    if (!item.name.trim()) return 'dê um nome para cada situação.'
    if (item.name.trim().length > 80) return `o nome "${label}" passa de 80 caracteres.`
    if (!KEY_PATTERN.test(item.key) || seen.has(item.key)) return `chave inválida em "${label}".`
    seen.add(item.key)
    if (!item.instructions.trim()) return `escreva as instruções de "${label}".`
    if (item.instructions.trim().length > MAX_SITUATION_INSTRUCTIONS) {
      return `as instruções de "${label}" passam de ${MAX_SITUATION_INSTRUCTIONS} caracteres.`
    }
    const keywords = item.when.keywords.map((keyword) => keyword.trim()).filter(Boolean)
    if (keywords.length > MAX_KEYWORDS) return `"${label}" tem mais de ${MAX_KEYWORDS} palavras.`
    if (keywords.some((keyword) => keyword.length > 80))
      return `palavra longa demais em "${label}".`
  }
  return ''
}

export function parseKeywords(text: string): string[] {
  return text
    .split(/[,\n]/)
    .map((keyword) => keyword.trim())
    .filter(Boolean)
}
