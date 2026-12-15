import type { FetchOptions } from 'ofetch'

export const AUTH_TOKEN_COOKIE = 'ldv_access_token'

// Metodos HTTP aceitos pelo $fetch (NitroFetchOptions narra method para
// Uppercase<M> | M, onde M e um RouterMethod minusculo). O FetchOptions cru do
// ofetch herda method?: string de RequestInit, largo demais para essa narrowing —
// por isso restringimos aqui ao mesmo conjunto que o $fetch aceita.
type ApiRequestMethod =
  | 'GET'
  | 'POST'
  | 'PUT'
  | 'PATCH'
  | 'DELETE'
  | 'HEAD'
  | 'CONNECT'
  | 'OPTIONS'
  | 'TRACE'
  | Lowercase<
      'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE' | 'HEAD' | 'CONNECT' | 'OPTIONS' | 'TRACE'
    >

// Opcoes aceitas pelo apiRequest alem das do ofetch nativo:
//   dedupe: false desativa a deduplicacao de GETs em voo (default: ativo).
//   skipLoadingIndicator: true omite o overlay de loading global para esta chamada.
// headers e restrito a Record<string,string> pois o apiRequest precisa adicionar
// Authorization e X-Account-Id como propriedades simples de string.
// method e restrito ao conjunto do $fetch (ver ApiRequestMethod) para o spread em
// processedOptions casar com NitroFetchOptions sem alargar o tipo.
interface ApiRequestOptions extends Omit<FetchOptions, 'headers' | 'method'> {
  headers?: Record<string, string>
  method?: ApiRequestMethod
  dedupe?: boolean
  skipLoadingIndicator?: boolean
  // Chamadas do proprio coletor de observabilidade: sem X-Request-ID e sem registro.
  skipObserver?: boolean
  // Nao dispara o handler global de 401 (evita loop logout -> coletor -> 401).
  skipUnauthorizedHandler?: boolean
}

export function getApiErrorMessage(error, fallbackMessage) {
  const baseMessage = error?.data?.error?.message || error?.message || fallbackMessage
  const detailCause = String(error?.data?.error?.details?.cause || '').trim()

  if (!detailCause) {
    return baseMessage
  }

  return `${baseMessage} (${detailCause})`
}

// Status HTTP de um erro do $fetch (ou 0 quando nao veio de resposta HTTP).
export function getApiErrorStatus(error: unknown): number {
  const source = (error || {}) as {
    statusCode?: number
    status?: number
    response?: { status?: number }
  }
  return Number(source.statusCode ?? source.status ?? source.response?.status ?? 0)
}

export function getApiBase(runtimeConfig) {
  if (import.meta.server) {
    return runtimeConfig.apiInternalBase || runtimeConfig.public.apiBase
  }

  return runtimeConfig.public.apiBase
}

export function getWebSocketBase(runtimeConfig) {
  const configuredBase = String(runtimeConfig.public.apiWsBase || '').trim()
  const baseURL = configuredBase || getApiBase(runtimeConfig)
  const url = new URL(baseURL)

  if (url.protocol === 'http:') {
    url.protocol = 'ws:'
  } else if (url.protocol === 'https:') {
    url.protocol = 'wss:'
  }

  return url.toString()
}

// Limiar em ms a partir do qual uma requisicao aciona o loading global.
// Requests mais curtos nao ativam o overlay para evitar flicker.
const LOADING_THRESHOLD_MS = 200
// Corpo JSON devolvido pela API. O cliente nao conhece o formato de cada rota: os modulos
// de dominio (app/domain/*) tipam o que leem. Sem isto o retorno vira `unknown` em todo
// call-site legado.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type ApiResponseBody = any

const inflightGetRequests = new Map<string, Promise<ApiResponseBody>>()

function dedupeHeadersKey(headers) {
  return JSON.stringify(
    Object.keys(headers)
      .sort()
      .map((key) => [key.toLowerCase(), String(headers[key] || '')]),
  )
}

function stableValue(value) {
  if (value instanceof Date) {
    return value.toISOString()
  }

  if (Array.isArray(value)) {
    return value.map(stableValue)
  }

  if (value && typeof value === 'object') {
    return Object.keys(value)
      .sort()
      .reduce((acc, key) => {
        acc[key] = stableValue(value[key])
        return acc
      }, {})
  }

  return value
}

function queryValueToString(value) {
  if (value === null) {
    return ''
  }

  if (typeof value === 'object') {
    return JSON.stringify(stableValue(value))
  }

  return String(value)
}

function appendQueryValue(params, key, value) {
  if (!key || value === undefined) {
    return
  }

  if (Array.isArray(value)) {
    value.forEach((item) => appendQueryValue(params, key, item))
    return
  }

  params.append(key, queryValueToString(value))
}

function appendQueryInput(params, input) {
  if (!input) {
    return
  }

  if (input instanceof URLSearchParams) {
    input.forEach((value, key) => appendQueryValue(params, key, value))
    return
  }

  if (typeof input === 'string') {
    appendQueryInput(params, new URLSearchParams(input))
    return
  }

  if (Array.isArray(input)) {
    input.forEach(([key, value]) => appendQueryValue(params, String(key || ''), value))
    return
  }

  if (typeof input === 'object') {
    Object.keys(input)
      .sort()
      .forEach((key) => appendQueryValue(params, key, input[key]))
  }
}

function stableSearchParams(params) {
  const sortedParams = new URLSearchParams()
  Array.from(params.entries())
    .sort(([leftKey, leftValue], [rightKey, rightValue]) => {
      if (leftKey === rightKey) {
        return leftValue.localeCompare(rightValue)
      }

      return leftKey.localeCompare(rightKey)
    })
    .forEach(([key, value]) => sortedParams.append(key, value))

  return sortedParams.toString()
}

function dedupePathKey(path, options) {
  const pathString = String(path || '')
  const fallbackOrigin = 'http://dedupe.local'

  try {
    const url = new URL(pathString, fallbackOrigin)
    const params = new URLSearchParams(url.search)
    appendQueryInput(params, options.query)
    appendQueryInput(params, options.params)

    const queryString = stableSearchParams(params)
    const isAbsoluteURL = /^[a-z][a-z\d+\-.]*:\/\//i.test(pathString)
    const normalizedPath = `${isAbsoluteURL ? url.origin : ''}${url.pathname}`

    return `${normalizedPath}${queryString ? `?${queryString}` : ''}${url.hash}`
  } catch {
    const params = new URLSearchParams()
    appendQueryInput(params, options.query)
    appendQueryInput(params, options.params)
    const queryString = stableSearchParams(params)

    return `${pathString}${queryString ? `?${queryString}` : ''}`
  }
}

// Hooks de loading global. Sao injetados pelo plugin client-only
// `web/app/plugins/loading-bridge.client.ts` que liga o store
// `core/loading` (do layer core) a este api-client. Mantemos esse contrato
// de hooks para evitar import direto do store aqui (dependencia circular
// com stores que usam o api-client durante o setup do pinia).
let loadingHooks: { push: () => void; pop: () => void } | null = null

export function setApiLoadingHooks(hooks: { push: () => void; pop: () => void } | null) {
  loadingHooks = hooks
}

// Provider do X-Account-Id global. Injetado pelo plugin client-only
// `account-id-bridge.client.ts`, que liga o `core/account.activeAccountId` a este
// api-client sem import direto do store aqui (mesma razao do loadingHooks: evitar
// dependencia circular com stores que usam o api-client no setup do pinia).
let accountIdProvider: (() => string) | null = null

export function setApiAccountIdProvider(provider: (() => string) | null) {
  accountIdProvider = provider
}

// Handler global de 401 (sessao expirada/revogada). Injetado pelo plugin
// auth-bridge.client.ts para deslogar e mandar pro login na hora, sem o api-client
// importar store/router (evita dep circular). Rotas /v1/auth/* sao ignoradas: login
// com senha errada tambem retorna 401 e NAO deve deslogar nem redirecionar.
let unauthorizedHandler: (() => void) | null = null

export function setApiUnauthorizedHandler(handler: (() => void) | null) {
  unauthorizedHandler = handler
}

// Observador de chamadas (coletor de observabilidade do front). Injetado pelo plugin
// observability.client.ts. nextRequestId devolve o X-Request-ID da chamada ('' = nao
// enviar o header); onSettled recebe o resultado depois que a chamada termina.
export interface ApiCallInfo {
  method: string
  path: string
  status: number
  durationMs: number
  requestId: string
}

export interface ApiObserver {
  nextRequestId: (path: string) => string
  onSettled: (info: ApiCallInfo) => void
}

let apiObserver: ApiObserver | null = null

export function setApiObserver(observer: ApiObserver | null) {
  apiObserver = observer
}

function errorStatus(error): number {
  const status = Number(error?.response?.status ?? error?.statusCode ?? error?.status ?? 0)
  return Number.isFinite(status) ? status : 0
}

function isAuthEndpoint(path: string) {
  return String(path || '').includes('/v1/auth/')
}

// Authorization + X-Account-Id de toda chamada autenticada. Compartilhado com o upload por
// XHR (api-upload.ts) para o escopo de conta continuar vindo de uma unica fonte.
export function applyIdentityHeaders(headers: Record<string, string>, getAccessToken = null) {
  const accessToken = typeof getAccessToken === 'function' ? getAccessToken() : getAccessToken

  if (accessToken) {
    headers.Authorization = `Bearer ${accessToken}`
  }

  // X-Account-Id global: toda rota multi-tenant (queue/crm/tasks/...) exige o
  // header e o backend gateia via RequireModuleByPath. Injetado a partir do
  // provider (activeAccountId; fallback temporario para activeTenantId no boot)
  // sem cada call-site precisar passar.
  // Preserva quem ja envia manualmente (ex.: upload de video, managers do site).
  const accountId = typeof accountIdProvider === 'function' ? accountIdProvider() : ''
  if (accountId && !headers['X-Account-Id']) {
    headers['X-Account-Id'] = accountId
  }
  return headers
}

// Ganchos globais (observabilidade e 401) para clientes que nao passam pelo $fetch.
export function getApiObserver(): ApiObserver | null {
  return apiObserver
}

export function notifyUnauthorized(path: string) {
  if (!isAuthEndpoint(path)) {
    unauthorizedHandler?.()
  }
}

export function createApiRequest(runtimeConfig, getAccessToken = null) {
  return function apiRequest(
    path: string,
    options: ApiRequestOptions = {},
  ): Promise<ApiResponseBody> {
    const headers = applyIdentityHeaders({ ...(options.headers || {}) }, getAccessToken)
    const normalizedMethod = String(options.method || 'GET').toUpperCase()

    const processedOptions = { ...options }
    delete processedOptions.dedupe
    delete processedOptions.skipObserver
    delete processedOptions.skipUnauthorizedHandler

    if (
      ['POST', 'PUT', 'PATCH', 'DELETE'].includes(normalizedMethod) &&
      options.body &&
      typeof options.body === 'object' &&
      !(options.body instanceof FormData) &&
      !(options.body instanceof Blob) &&
      !(options.body instanceof ArrayBuffer)
    ) {
      processedOptions.body = JSON.stringify(options.body)
      if (!headers['Content-Type']) {
        headers['Content-Type'] = 'application/json'
      }
    }

    const baseURL = getApiBase(runtimeConfig)
    const requestKey =
      normalizedMethod === 'GET' && options.dedupe !== false
        ? [normalizedMethod, baseURL, dedupePathKey(path, options), dedupeHeadersKey(headers)].join(
            '|',
          )
        : ''

    if (requestKey && inflightGetRequests.has(requestKey)) {
      return inflightGetRequests.get(requestKey)
    }

    // Observabilidade: o X-Request-ID entra DEPOIS da chave de dedupe (um id por
    // chamada tornaria cada GET unico e desligaria a deduplicacao).
    const observer = options.skipObserver === true ? null : apiObserver
    const requestId = observer ? observer.nextRequestId(path) : ''
    if (requestId && !headers['X-Request-ID']) {
      headers['X-Request-ID'] = requestId
    }
    const startedAt = observer ? Date.now() : 0
    let responseStatus = 0

    const fetchPromise = $fetch(path, {
      baseURL,
      ...processedOptions,
      headers,
      onResponse(ctx) {
        responseStatus = Number(ctx?.response?.status || 0)
        if (typeof options.onResponse === 'function') {
          options.onResponse(ctx)
        }
      },
      onResponseError(ctx) {
        // Sessao expirada/invalida em qualquer rota (menos login/logout): aciona o
        // handler global que desloga e redireciona, em vez de so estourar um toast
        // enquanto o usuario continua "na tela" achando que esta logado.
        if (
          ctx?.response?.status === 401 &&
          !isAuthEndpoint(path) &&
          options.skipUnauthorizedHandler !== true
        ) {
          unauthorizedHandler?.()
        }
        if (typeof options.onResponseError === 'function') {
          options.onResponseError(ctx)
        }
      },
    })
    let requestPromise = fetchPromise

    if (observer) {
      const report = (status: number) => {
        try {
          observer.onSettled({
            method: normalizedMethod,
            path: String(path || ''),
            status,
            durationMs: Date.now() - startedAt,
            requestId,
          })
        } catch {
          // Observabilidade nunca pode quebrar a chamada.
        }
      }
      void fetchPromise.then(
        () => report(responseStatus || 200),
        (error) => report(errorStatus(error)),
      )
    }

    if (requestKey) {
      const trackedPromise = fetchPromise.finally(() => {
        inflightGetRequests.delete(requestKey)
      })
      inflightGetRequests.set(requestKey, trackedPromise)
      requestPromise = trackedPromise
    }

    // Fase 9A — feedback visual: se a requisicao passar de LOADING_THRESHOLD_MS,
    // ativa o loading global (barra fina no topo). Curtas nao acionam para
    // evitar flicker em chamadas rapidas. Hooks injetados pelo plugin
    // loading-bridge.client.ts (so existe no client; SSR ignora).
    if (loadingHooks && options.skipLoadingIndicator !== true) {
      let pushed = false
      const timer = setTimeout(() => {
        loadingHooks?.push()
        pushed = true
      }, LOADING_THRESHOLD_MS)

      const settleLoading = () => {
        clearTimeout(timer)
        if (pushed) {
          loadingHooks?.pop()
        }
      }

      void requestPromise.then(settleLoading, settleLoading)
    }

    return requestPromise
  }
}
