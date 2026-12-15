import { computed, ref, watch } from 'vue'
import { defineStore, storeToRefs } from 'pinia'

import { useAuthStore } from '~/stores/auth'
import { useAppRuntimeStore } from '~/stores/app-runtime'
import { createApiRequest, getApiErrorMessage, getApiErrorStatus } from '~/utils/api-client'

type LooseRecord = Record<string, unknown>

function normalizeText(value) {
  return String(value || '').trim()
}

function normalizeCode(value) {
  return normalizeText(value).toUpperCase()
}

// Tipo de loja (Shopping/Bairro): atributo de 1ª classe usado pelas faixas de
// payout de gerente no back. Default 'bairro' (espelha o default da coluna).
function normalizeStoreType(value) {
  return normalizeText(value).toLowerCase() === 'shopping' ? 'shopping' : 'bairro'
}

function normalizeStore(store: LooseRecord = {}) {
  return {
    id: normalizeText(store.id),
    tenantId: normalizeText(store.tenantId),
    code: normalizeCode(store.code),
    name: normalizeText(store.name),
    city: normalizeText(store.city),
    storeType: normalizeStoreType(store.storeType),
    isActive: Boolean(store.isActive ?? true),
    defaultTemplateId: normalizeText(store.defaultTemplateId),
    monthlyGoal: Math.max(0, Number(store.monthlyGoal || 0) || 0),
    weeklyGoal: Math.max(0, Number(store.weeklyGoal || 0) || 0),
    avgTicketGoal: Math.max(0, Number(store.avgTicketGoal || 0) || 0),
    conversionGoal: Math.max(0, Number(store.conversionGoal || 0) || 0),
    paGoal: Math.max(0, Number(store.paGoal || 0) || 0),
  }
}

function normalizeNullableNumber(value) {
  const normalized = String(value ?? '').trim()
  if (!normalized) {
    return null
  }

  const parsed = Number(normalized)
  if (!Number.isFinite(parsed)) {
    return null
  }

  return Math.max(0, parsed)
}

function assignIfChanged(body, payload, currentStore, key, normalize = (value) => value) {
  if (!Object.prototype.hasOwnProperty.call(payload, key)) return

  const next = normalize(payload[key])
  const current = normalize(currentStore[key])

  if (next !== current) {
    body[key] = next
  }
}

function buildCreatePayload(payload: LooseRecord = {}, tenantId) {
  const body: LooseRecord = {
    tenantId: normalizeText(tenantId),
    name: normalizeText(payload.name),
    code: normalizeCode(payload.code),
  }

  const city = normalizeText(payload.city)
  const storeType = normalizeStoreType(payload.storeType)
  const defaultTemplateId = normalizeText(payload.defaultTemplateId)
  const monthlyGoal = normalizeNullableNumber(payload.monthlyGoal)
  const weeklyGoal = normalizeNullableNumber(payload.weeklyGoal)
  const avgTicketGoal = normalizeNullableNumber(payload.avgTicketGoal)
  const conversionGoal = normalizeNullableNumber(payload.conversionGoal)
  const paGoal = normalizeNullableNumber(payload.paGoal)

  if (city) {
    body.city = city
  }

  body.storeType = storeType

  if (defaultTemplateId) {
    body.defaultTemplateId = defaultTemplateId
  }

  if (monthlyGoal !== null) {
    body.monthlyGoal = monthlyGoal
  }

  if (weeklyGoal !== null) {
    body.weeklyGoal = weeklyGoal
  }

  if (avgTicketGoal !== null) {
    body.avgTicketGoal = avgTicketGoal
  }

  if (conversionGoal !== null) {
    body.conversionGoal = conversionGoal
  }

  if (paGoal !== null) {
    body.paGoal = paGoal
  }

  return body
}

function buildUpdatePayload(payload: LooseRecord = {}, currentStore: LooseRecord = {}) {
  const body: LooseRecord = {}

  assignIfChanged(body, payload, currentStore, 'name', normalizeText)
  assignIfChanged(body, payload, currentStore, 'code', normalizeCode)
  assignIfChanged(body, payload, currentStore, 'city', normalizeText)
  // store_type (Shopping/Bairro): só envia quando o usuário muda. Trilha A confirma
  // o nome exato do campo aceito pelo handler de update de loja (assumido: storeType).
  assignIfChanged(body, payload, currentStore, 'storeType', normalizeStoreType)
  assignIfChanged(body, payload, currentStore, 'defaultTemplateId', normalizeText)
  assignIfChanged(body, payload, currentStore, 'monthlyGoal', normalizeNullableNumber)
  assignIfChanged(body, payload, currentStore, 'weeklyGoal', normalizeNullableNumber)
  assignIfChanged(body, payload, currentStore, 'avgTicketGoal', normalizeNullableNumber)
  assignIfChanged(body, payload, currentStore, 'conversionGoal', normalizeNullableNumber)
  assignIfChanged(body, payload, currentStore, 'paGoal', normalizeNullableNumber)

  return body
}

function buildConsultantClonePayload(consultant: LooseRecord = {}, storeId) {
  return {
    storeId,
    name: normalizeText(consultant.name),
    role: normalizeText(consultant.role) || 'Atendimento',
    color: normalizeText(consultant.color) || '#168aad',
    monthlyGoal: Math.max(0, Number(consultant.monthlyGoal || 0) || 0),
    commissionRate: Math.max(0, Number(consultant.commissionRate || 0) || 0),
    conversionGoal: Math.max(0, Number(consultant.conversionGoal || 0) || 0),
    avgTicketGoal: Math.max(0, Number(consultant.avgTicketGoal || 0) || 0),
    paGoal: Math.max(0, Number(consultant.paGoal || 0) || 0),
  }
}

export const useMultiStoreStore = defineStore('multistore', () => {
  const runtimeConfig = useRuntimeConfig()
  const runtime = useAppRuntimeStore()
  const auth = useAuthStore()
  const { state: runtimeState } = storeToRefs(runtime)
  const apiRequest = createApiRequest(runtimeConfig, () => auth.accessToken)
  const overview = ref(null)
  const managedStores = ref([])
  const pending = ref(false)
  const managedStoresPending = ref(false)
  const ready = ref(false)
  const errorMessage = ref('')

  const state = computed(() => ({
    ...runtimeState.value,
    stores: auth.storeContext?.length ? auth.storeContext : runtimeState.value.stores || [],
    managedStores: managedStores.value.length
      ? managedStores.value
      : auth.storeContext?.length
        ? auth.storeContext
        : runtimeState.value.stores || [],
    activeStoreId: String(auth.activeStoreId || runtimeState.value.activeStoreId || '').trim(),
  }))

  async function ensureLoaded(options: LooseRecord = {}) {
    const includeOverview = options.includeOverview !== false
    await runtime.ensure()

    if (auth.isAuthenticated) {
      await auth.ensureSession()
      await refreshManagedStores()
      if (includeOverview) {
        await refreshOverview()
      }
    }

    return true
  }

  async function refreshContext() {
    if (!auth.isAuthenticated) {
      return null
    }

    const response = await auth.fetchContext()
    await refreshOverview()
    await refreshManagedStores()
    return response
  }

  async function refreshManagedStores() {
    if (!auth.isAuthenticated) {
      managedStores.value = []
      return []
    }

    managedStoresPending.value = true

    try {
      const params = new URLSearchParams()
      const tenantId = normalizeText(auth.activeTenantId || auth.tenantContext?.[0]?.id)
      if (tenantId) {
        params.set('tenantId', tenantId)
      }
      params.set('includeInactive', 'true')

      const response = await apiRequest(`/v1/stores?${params.toString()}`)
      managedStores.value = Array.isArray(response?.stores)
        ? response.stores.map((store) => normalizeStore(store))
        : []
      return managedStores.value
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Nao foi possivel carregar as lojas.')
      throw error
    } finally {
      managedStoresPending.value = false
    }
  }

  async function refreshOverview() {
    if (!auth.isAuthenticated) {
      overview.value = null
      ready.value = false
      errorMessage.value = ''
      return null
    }

    pending.value = true
    errorMessage.value = ''

    try {
      const params = new URLSearchParams()
      const tenantId = normalizeText(auth.activeTenantId || auth.tenantContext?.[0]?.id)
      if (tenantId) {
        params.set('tenantId', tenantId)
      }

      const response = await apiRequest(`/v1/reports/multistore-overview?${params.toString()}`)
      overview.value = response
      ready.value = true
      return response
    } catch (error) {
      // Multiloja e uma ABA do modulo fila com acesso por role: papel sem
      // permissao (ex.: store_terminal) recebe 403. Isso NAO e' erro de pagina —
      // degrada silencioso (visao vazia) para nao poluir o console com uncaught
      // nem mostrar alerta de erro. Outros erros (rede/5xx) sobem normalmente.
      const status = getApiErrorStatus(error)
      if (status === 403) {
        overview.value = null
        ready.value = false
        errorMessage.value = ''
        return null
      }
      errorMessage.value = getApiErrorMessage(error, 'Nao foi possivel carregar a visao multiloja.')
      throw error
    } finally {
      pending.value = false
    }
  }

  async function createStore(payload: LooseRecord = {}) {
    await ensureLoaded()

    if (!auth.isAuthenticated) {
      return { ok: false, message: 'Sessao indisponivel.' }
    }

    const tenantId = normalizeText(
      payload.tenantId || auth.activeTenantId || auth.tenantContext?.[0]?.id,
    )
    const requestBody = buildCreatePayload(payload, tenantId)

    if (!requestBody.tenantId || !requestBody.name || !requestBody.code) {
      return { ok: false, message: 'Preencha nome, codigo e tenant da loja.' }
    }

    try {
      const response = await apiRequest('/v1/stores', {
        method: 'POST',
        body: requestBody,
      })

      let warningMessage = ''
      if (
        payload.cloneActiveRoster &&
        Array.isArray(runtime.state.roster) &&
        runtime.state.roster.length
      ) {
        try {
          for (const consultant of runtime.state.roster) {
            await apiRequest('/v1/consultants', {
              method: 'POST',
              body: buildConsultantClonePayload(consultant, response.store.id),
            })
          }
        } catch (error) {
          warningMessage = getApiErrorMessage(
            error,
            'Loja criada, mas nao foi possivel copiar os consultores da loja ativa.',
          )
        }
      }

      await refreshContext()
      return {
        ok: true,
        store: response.store,
        warningMessage,
      }
    } catch (error) {
      return {
        ok: false,
        message: getApiErrorMessage(error, 'Nao foi possivel criar loja.'),
      }
    }
  }

  async function updateStore(storeId, payload: LooseRecord = {}) {
    await ensureLoaded()

    if (!auth.isAuthenticated) {
      return { ok: false, message: 'Sessao indisponivel.' }
    }

    const currentStore = (
      managedStores.value.length ? managedStores.value : state.value.stores || []
    ).find((store) => store.id === storeId)
    if (!currentStore) {
      return { ok: false, message: 'Loja nao encontrada.' }
    }

    const requestBody = buildUpdatePayload(payload, currentStore)
    if (!Object.keys(requestBody).length) {
      return { ok: true, noChange: true }
    }

    try {
      const response = await apiRequest(
        `/v1/stores/${encodeURIComponent(String(storeId || '').trim())}`,
        {
          method: 'PATCH',
          body: requestBody,
        },
      )

      // Atualiza a entry local com o store retornado (inclui storeType), senao o
      // multiloja re-sincroniza o draft com o valor antigo e o select "reverte"
      // (parecia que nao salvava, mas ja tinha persistido no banco).
      const updatedStore = normalizeStore(response?.store || {})
      if (updatedStore.id) {
        managedStores.value = managedStores.value.map((store) =>
          store.id === updatedStore.id ? updatedStore : store,
        )
      }

      await refreshContext()
      return {
        ok: true,
        store: response.store,
      }
    } catch (error) {
      return {
        ok: false,
        message: getApiErrorMessage(error, 'Nao foi possivel atualizar loja.'),
      }
    }
  }

  async function archiveStore(storeId) {
    await ensureLoaded()

    if (!auth.isAuthenticated) {
      return { ok: false, message: 'Sessao indisponivel.' }
    }

    try {
      const response = await apiRequest(
        `/v1/stores/${encodeURIComponent(String(storeId || '').trim())}/archive`,
        {
          method: 'POST',
        },
      )

      await refreshContext()
      return {
        ok: true,
        store: response.store,
      }
    } catch (error) {
      return {
        ok: false,
        message: getApiErrorMessage(error, 'Nao foi possivel arquivar loja.'),
      }
    }
  }

  async function restoreStore(storeId) {
    await ensureLoaded()

    if (!auth.isAuthenticated) {
      return { ok: false, message: 'Sessao indisponivel.' }
    }

    try {
      const response = await apiRequest(
        `/v1/stores/${encodeURIComponent(String(storeId || '').trim())}/restore`,
        {
          method: 'POST',
        },
      )

      await refreshContext()
      return {
        ok: true,
        store: response.store,
      }
    } catch (error) {
      return {
        ok: false,
        message: getApiErrorMessage(error, 'Nao foi possivel restaurar loja.'),
      }
    }
  }

  async function deleteStore(storeId) {
    await ensureLoaded()

    if (!auth.isAuthenticated) {
      return { ok: false, message: 'Sessao indisponivel.' }
    }

    try {
      const response = await apiRequest(
        `/v1/stores/${encodeURIComponent(String(storeId || '').trim())}`,
        {
          method: 'DELETE',
        },
      )

      await refreshContext()
      return {
        ok: true,
        storeId: response.storeId,
      }
    } catch (error) {
      return {
        ok: false,
        message: getApiErrorMessage(error, 'Nao foi possivel remover loja.'),
      }
    }
  }

  async function setActiveStore(storeId) {
    return auth.setActiveStore(storeId)
  }

  if (import.meta.client) {
    watch(
      () => [auth.isAuthenticated, auth.activeTenantId],
      ([isAuthenticated, tenantId], [previousAuthenticated, previousTenantId]) => {
        if (!isAuthenticated) {
          overview.value = null
          managedStores.value = []
          ready.value = false
          errorMessage.value = ''
          return
        }

        if (!previousAuthenticated || tenantId !== previousTenantId) {
          void refreshOverview().catch(() => {})
          void refreshManagedStores().catch(() => {})
        }
      },
    )
  }

  return {
    state,
    overview,
    managedStores,
    pending,
    managedStoresPending,
    ready,
    errorMessage,
    ensureLoaded,
    refreshOverview,
    refreshManagedStores,
    createStore,
    updateStore,
    archiveStore,
    restoreStore,
    deleteStore,
    setActiveStore,
  }
})
