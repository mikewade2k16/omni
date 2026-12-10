import {
  applyIdentityHeaders,
  getApiBase,
  getApiObserver,
  notifyUnauthorized,
} from '~/utils/api-client'

// Upload com progresso real. O $fetch/fetch nao expoe o progresso do corpo enviado; o XHR
// expoe (upload.onprogress). Mesmos headers de identidade, observabilidade e tratamento de
// 401 do apiRequest, para o upload nao virar um segundo cliente com regras proprias.

export interface ApiUploadProgress {
  loaded: number
  total: number
}

export interface ApiUploadOptions {
  method?: 'POST' | 'PUT' | 'PATCH'
  body: FormData
  timeout?: number
  signal?: AbortSignal
  onProgress?: (progress: ApiUploadProgress) => void
  // Disparado quando o ultimo byte saiu do navegador: dali em diante o servidor processa.
  onUploaded?: () => void
}

export class ApiUploadError extends Error {
  statusCode: number
  data: unknown
  aborted: boolean

  constructor(message: string, statusCode: number, data: unknown = null, aborted = false) {
    super(message)
    this.name = 'ApiUploadError'
    this.statusCode = statusCode
    this.data = data
    this.aborted = aborted
  }
}

function parseResponse(xhr: XMLHttpRequest): unknown {
  const raw = xhr.responseText
  if (!raw) {
    return null
  }
  try {
    return JSON.parse(raw)
  } catch {
    return raw
  }
}

export function createApiUpload(runtimeConfig, getAccessToken = null) {
  return function apiUpload<T>(path: string, options: ApiUploadOptions): Promise<T> {
    const method = options.method ?? 'POST'
    const headers = applyIdentityHeaders({}, getAccessToken)
    const observer = getApiObserver()
    const requestId = observer ? observer.nextRequestId(path) : ''
    if (requestId) {
      headers['X-Request-ID'] = requestId
    }
    const startedAt = Date.now()
    const report = (status: number) => {
      try {
        observer?.onSettled({ method, path, status, durationMs: Date.now() - startedAt, requestId })
      } catch {
        // Observabilidade nunca pode quebrar a chamada.
      }
    }

    return new Promise<T>((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      xhr.open(method, `${String(getApiBase(runtimeConfig)).replace(/\/$/, '')}${path}`)
      for (const [key, value] of Object.entries(headers)) {
        xhr.setRequestHeader(key, value)
      }
      if (options.timeout && options.timeout > 0) {
        xhr.timeout = options.timeout
      }

      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable) {
          options.onProgress?.({ loaded: event.loaded, total: event.total })
        }
      }
      xhr.upload.onload = () => options.onUploaded?.()

      const onAbort = () => xhr.abort()
      options.signal?.addEventListener('abort', onAbort, { once: true })
      const settle = () => options.signal?.removeEventListener('abort', onAbort)

      xhr.onload = () => {
        settle()
        const data = parseResponse(xhr)
        report(xhr.status)
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(data as T)
          return
        }
        if (xhr.status === 401) {
          notifyUnauthorized(path)
        }
        const nested = (data as { error?: { message?: unknown }; message?: unknown } | null) ?? null
        const message =
          (typeof nested?.error?.message === 'string' && nested.error.message) ||
          (typeof nested?.message === 'string' && nested.message) ||
          `Falha no envio (HTTP ${xhr.status})`
        reject(new ApiUploadError(message, xhr.status, data))
      }
      xhr.onerror = () => {
        settle()
        report(0)
        reject(new ApiUploadError('Sem conexao com o servidor.', 0))
      }
      xhr.ontimeout = () => {
        settle()
        report(0)
        reject(new ApiUploadError('O envio demorou demais e foi interrompido.', 0))
      }
      xhr.onabort = () => {
        settle()
        reject(new ApiUploadError('Envio cancelado.', 0, null, true))
      }

      if (options.signal?.aborted) {
        xhr.abort()
        return
      }
      xhr.send(options.body)
    })
  }
}
