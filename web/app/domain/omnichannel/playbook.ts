// Cerebro hibrido (livro de regras) — tipos, rotulos e I/O.
// Espelha back/internal/modules/omnichannel/playbook_*.go. O codigo decide a acao; a IA so
// entende e escreve. O livro e versionado na versao do agente (campo `playbook`); '{}' mantem
// o cerebro classico. A validacao autoritativa e a do Go; aqui so o que evita um 400 obvio.
import type { createApiRequest } from '~/utils/api-client'

type ApiRequest = ReturnType<typeof createApiRequest>

export interface PlaybookScoreRule {
  signal: string
  equals: string
  points: number
  label: string
}

export interface PlaybookActionConfig {
  level: 0 | 1 | 2
  instruction: string
  template: string
}

export interface PlaybookFollowup {
  reason: string
  afterDays: number
  message: string
}

export interface PlaybookConfig {
  enabled: boolean
  catalogSourceId: string
  priorities: string[]
  qualify: string[]
  maxAttempts: number
  minConfidence: number
  maxOptions: number
  maxReplyChars: number
  sellerSlaMinutes: number
  advancedModel: string
  scoring: { rules: PlaybookScoreRule[]; bands: { cold: number; warm: number; hot: number } }
  discount: { allowed: boolean; maxPercent: number }
  closing: { aiCanClose: boolean; maxOrderValue: number }
  actions: Record<string, PlaybookActionConfig>
  behaviors: string[]
  followups: PlaybookFollowup[]
  /** Ordem de venda quando o cliente nao escolhe: destaque, estoque, menor_preco, maior_preco. */
  productPriority?: string[]
  /** Quando a IA pode passar para uma pessoa (a guarda do servidor confere). */
  handoff?: { requireFacts: string[]; onComplaint: boolean; afterAttempts: boolean }
  /** Unicos setores para onde a IA pode encaminhar (vazio = nenhum). */
  sectors?: string[]
  /** Temperamento do atendimento: serio, simpatico (padrao), engracado, descolado, formal. */
  personality?: string
  /** Quando falar de preco: gerar_valor (padrao), direto, quando_perguntar. */
  priceApproach?: string
  /** Textos do prompt editaveis; vazio = texto padrao do sistema. */
  style?: PlaybookStyle
  /** Responder e esperar: sem resposta em `seconds`, a IA decide se retoma. */
  silence?: { enabled: boolean; seconds: number; maxNudges: number }
  /** Tamanho garantido pelo codigo: mensagens por resposta (1 a 3) e caracteres (60 a 240). */
  length?: { maxMessages: number; maxChars: number }
  /** Uso do nome da pessoa: nunca, raramente (padrao) ou livre. */
  nameUse?: string
  /** Foto do produto: automatica (padrao, vai ao citar) ou quando_pedir. */
  photoMode?: string
  /** Depois de foto/video/arquivo sem texto, espera a pessoa explicar (0 a 120 s; 0 = nao espera). */
  mediaWaitSeconds?: number
  /** Fotos/fichas por resposta (1 a 10; vazio = 2). */
  maxAttachments?: number
}

export interface PlaybookStyle {
  writing: string
  elicitation: string
}

export interface PlaybookFacts {
  name: string
  city: string
  origin: string
  need: string
  deadline: string
  budgetMax: number
  decidesAlone: string
  askedPrice: boolean
  justBrowsing: boolean
  returningOrReferral: boolean
  wantsToBuyNow: boolean
}

export interface PlaybookLead {
  state: string
  score: number
  temperature: string
  attempts: number
  // Jeito de comprar lido pela IA (decidido, pesquisador_preco, inseguro, com_pressa, curioso).
  buyerType?: string
  knowsProduct: boolean
  lastQuery: string
  facts: PlaybookFacts
  offered: string[]
  lastAction: string
  lastRule: string
  scoreReasons: string[]
}

export interface CatalogItem {
  id: string
  name: string
  category?: string
  description?: string
  price: number
  stock?: number
  url?: string
  attributes?: Record<string, string>
}

export interface PlaybookTrace {
  /** O que a IA entendeu da mensagem, em uma frase. */
  understanding?: string
  /** Consultas feitas pela IA neste turno (catalogo, destaques, equipe). */
  tools?: string[]
  reading: {
    intent: string
    confidence: number
    sentiment: string
    productQuery: string
    specificProduct: boolean
    reaction: string
    objection: string
    discountPercent: number
  }
  catalogQuery: string
  catalogFound: CatalogItem[]
  catalogError?: string
  signals: Record<string, string>
  decision: {
    rule: string
    action: string
    items: CatalogItem[]
    nextState: string
    sector?: string
    person?: string
    reason: string
  }
  level: number
  model: string
  problems: string[] | null
  rewritten: boolean
}

export interface PlaybookSimulateResult {
  reply: string
  /** As mensagens curtas, na ordem de envio (reply = todas juntas). */
  replies?: string[]
  status: 'ready' | 'draft'
  lead: PlaybookLead
  trace: PlaybookTrace
  usage: { promptTokens: number; completionTokens: number; totalTokens: number; costUsd: number }
}

export interface CatalogHttpConfig {
  searchUrl: string
  authHeader: string
  itemsPath: string
  fields: Record<string, string>
}

export interface CatalogSource {
  id: string
  name: string
  kind: 'http' | 'static'
  config?: CatalogHttpConfig
  items: CatalogItem[]
  itemCount: number
  hasSecret: boolean
  secretLast4?: string
  enabled: boolean
  store?: CatalogStore
  revision: number
  updatedAt: string
}

// Perfil da loja: o atendente-vendedor do cerebro e o mesmo para toda loja; o que muda vem
// daqui. Escolher o catalogo = escolher a loja.
export interface CatalogStore {
  name: string
  /** Nome com que o atendente se apresenta (ex.: Bia). Vazio = "atendimento da loja". */
  attendant: string
  segment: string
  tone: string
  delivery: string
  payment: string
  warranty: string
  hours: string
  differentials: string
  notes: string
}

export function emptyStore(): CatalogStore {
  return {
    name: '',
    attendant: '',
    segment: '',
    tone: '',
    delivery: '',
    payment: '',
    warranty: '',
    hours: '',
    differentials: '',
    notes: '',
  }
}

export const BUYER_TYPE_LABEL: Record<string, string> = {
  decidido: 'decidido',
  pesquisador_preco: 'pesquisa preço',
  inseguro: 'inseguro',
  com_pressa: 'com pressa',
  curioso: 'curioso',
}

export interface CatalogSourceInput {
  name?: string
  kind?: 'http' | 'static'
  config?: CatalogHttpConfig
  items?: CatalogItem[]
  secret?: string
  enabled?: boolean
  store?: CatalogStore
}

// ---------------------------------------------------------------- rotulos

export const PLAYBOOK_RULE_LABEL: Record<string, string> = {
  pediu_humano: 'Pediu pessoa ou reclamou',
  parar: 'Pediu para parar',
  outro_assunto: 'Assunto não comercial',
  leitura_insegura: 'IA insegura na leitura',
  desconto: 'Pediu desconto',
  objecao: 'Objeção',
  qualificar: 'Falta dado de qualificação',
  tentativas: 'Limite de tentativas',
  estagio: 'Etapa da venda (regra final)',
}

export const PLAYBOOK_ACTION_LABEL: Record<string, string> = {
  passar_vendedor: 'Passar para vendedor',
  confirmar_parada: 'Confirmar que vai parar',
  encaminhar_setor: 'Encaminhar para outro setor',
  esclarecer: 'Pedir esclarecimento',
  oferecer_desconto: 'Oferecer desconto',
  recusar_desconto: 'Recusar desconto',
  tratar_objecao: 'Tratar objeção',
  perguntar: 'Fazer pergunta de qualificação',
  oferecer_vendedor: 'Oferecer vendedor',
  confirmar_pedido: 'Confirmar pedido',
  apresentar_produto: 'Apresentar produto',
  apresentar_parecido: 'Apresentar parecido',
  guardar_interesse: 'Guardar interesse (sem estoque)',
  descobrir: 'Descobrir o que precisa',
  sugerir_opcoes: 'Sugerir opções',
  atender_curioso: 'Atender curioso',
  mostrar_outro: 'Mostrar outra opção',
  responder_duvida: 'Responder dúvida',
}

export const PLAYBOOK_STATE_LABEL: Record<string, string> = {
  novo: 'Novo',
  em_qualificacao: 'Em qualificação',
  em_apresentacao: 'Em apresentação',
  proposta: 'Proposta',
  aguardando_pagamento: 'Aguardando pagamento',
  nao_comercial: 'Não comercial',
  curioso: 'Curioso',
  em_nutricao: 'Em nutrição',
  com_vendedor: 'Com vendedor',
  nao_contatar: 'Não contatar',
}

export const PLAYBOOK_LEVEL_LABEL = [
  'Texto pronto (sem IA)',
  'Modelo da versão',
  'Modelo avançado',
] as const

export const PLAYBOOK_PERSONALITY_LABEL: Record<string, string> = {
  serio: 'Sério e objetivo',
  simpatico: 'Simpático e acolhedor',
  engracado: 'Bem-humorado',
  descolado: 'Descolado e informal',
  formal: 'Formal',
}

export const PLAYBOOK_PRICE_APPROACH_LABEL: Record<string, string> = {
  gerar_valor: 'Gerar valor antes do preço',
  direto: 'Preço junto com o produto',
  quando_perguntar: 'Só quando perguntarem',
}

export const PLAYBOOK_NAME_USE_LABEL: Record<string, string> = {
  raramente: 'Raramente (no máximo 1 vez a cada 4 respostas)',
  nunca: 'Nunca',
  livre: 'Livre',
}

export const PLAYBOOK_PHOTO_MODE_LABEL: Record<string, string> = {
  automatica: 'Mandar ao citar o produto',
  quando_pedir: 'Só quando pedirem',
}

export const PLAYBOOK_QUALIFY_LABEL: Record<string, string> = {
  need: 'Necessidade',
  name: 'Nome',
  origin: 'Como conheceu',
  deadline: 'Prazo',
  budget: 'Orçamento',
  decides: 'Quem decide',
}

export function playbookLabel(map: Record<string, string>, key: string): string {
  return map[key] || key
}

// ---------------------------------------------------------------- versao

export function isPlaybookConfig(value: unknown): value is PlaybookConfig {
  return (
    !!value &&
    typeof value === 'object' &&
    Array.isArray((value as PlaybookConfig).priorities) &&
    typeof (value as PlaybookConfig).actions === 'object'
  )
}

// playbookFromVersion devolve o livro salvo ou null ('{}' = cerebro classico).
export function playbookFromVersion(raw: unknown): PlaybookConfig | null {
  return isPlaybookConfig(raw) ? (JSON.parse(JSON.stringify(raw)) as PlaybookConfig) : null
}

export function playbookForSave(
  cfg: PlaybookConfig | null,
): PlaybookConfig | Record<string, never> {
  if (!cfg) return {}
  return {
    ...cfg,
    behaviors: cfg.behaviors.map((item) => item.trim()).filter(Boolean),
  }
}

// playbookProblem espelha so o que o painel consegue checar sem o servidor.
export function playbookProblem(cfg: PlaybookConfig | null): string {
  if (!cfg) return ''
  if (cfg.priorities[cfg.priorities.length - 1] !== 'estagio') {
    return 'a regra "Etapa da venda" precisa ser a última.'
  }
  const bands = cfg.scoring.bands
  if (!(bands.cold >= 0 && bands.cold < bands.warm && bands.warm < bands.hot && bands.hot <= 100)) {
    return 'faixas de temperatura fora de ordem (frio < morno < quente, até 100).'
  }
  for (const [key, action] of Object.entries(cfg.actions)) {
    if (action.level === 0 && !action.template.trim()) {
      return `a ação "${playbookLabel(PLAYBOOK_ACTION_LABEL, key)}" no texto pronto precisa de texto.`
    }
  }
  if (cfg.discount.maxPercent < 0 || cfg.discount.maxPercent > 90) return 'desconto entre 0 e 90%.'
  return ''
}

export function emptyLead(): PlaybookLead {
  return {
    state: 'novo',
    score: 0,
    temperature: '',
    attempts: 0,
    knowsProduct: false,
    lastQuery: '',
    facts: {
      name: '',
      city: '',
      origin: '',
      need: '',
      deadline: '',
      budgetMax: 0,
      decidesAlone: '',
      askedPrice: false,
      justBrowsing: false,
      returningOrReferral: false,
      wantsToBuyNow: false,
    },
    offered: [],
    lastAction: '',
    lastRule: '',
    scoreReasons: [],
  }
}

export function formatBRL(value: number): string {
  return value.toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })
}

// ---------------------------------------------------------------- I/O

const BASE = '/v1/omnichannel'

export function fetchDefaultPlaybook(api: ApiRequest): Promise<PlaybookConfig> {
  return api(`${BASE}/playbook/default`, { dedupe: false }) as Promise<PlaybookConfig>
}

export function fetchPlaybookStyleDefaults(api: ApiRequest): Promise<PlaybookStyle> {
  return api(`${BASE}/playbook/style-defaults`) as Promise<PlaybookStyle>
}

export function simulatePlaybook(
  api: ApiRequest,
  agentId: string,
  input: {
    versionId?: string
    messages: { role: 'contact' | 'agent'; text: string }[]
    lead?: PlaybookLead
    playbook?: PlaybookConfig
  },
): Promise<PlaybookSimulateResult> {
  return api(`${BASE}/agents/${encodeURIComponent(agentId)}/playbook-simulate`, {
    method: 'POST',
    body: input,
  }) as Promise<PlaybookSimulateResult>
}

export async function fetchCatalogSources(api: ApiRequest): Promise<CatalogSource[]> {
  const out = await api(`${BASE}/catalog-sources`, { dedupe: false })
  return Array.isArray(out) ? (out as CatalogSource[]) : []
}

export function saveCatalogSource(
  api: ApiRequest,
  id: string,
  input: CatalogSourceInput,
): Promise<CatalogSource> {
  const path = id ? `${BASE}/catalog-sources/${encodeURIComponent(id)}` : `${BASE}/catalog-sources`
  return api(path, { method: id ? 'PATCH' : 'POST', body: input }) as Promise<CatalogSource>
}

export function deleteCatalogSource(api: ApiRequest, id: string): Promise<unknown> {
  return api(`${BASE}/catalog-sources/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export async function searchCatalogSource(
  api: ApiRequest,
  id: string,
  query: string,
): Promise<CatalogItem[]> {
  const out = await api(`${BASE}/catalog-sources/${encodeURIComponent(id)}/search`, {
    method: 'POST',
    body: { query },
  })
  return Array.isArray(out) ? (out as CatalogItem[]) : []
}
