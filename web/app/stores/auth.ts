import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import {
  canUseAllStoresScope,
  getAllowedWorkspaces,
  normalizeAppRole,
  normalizePermissionKeys,
} from '~/domain/utils/permissions'
import { useAppRuntimeStore } from '~/stores/app-runtime'
import {
  AUTH_TOKEN_COOKIE,
  createApiRequest,
  getApiBase,
  getApiErrorMessage,
} from '~/utils/api-client'
import { hydrateRuntimeStoreContext } from '~/utils/runtime-remote'
import { getWorkspacePath } from '~/utils/workspaces'
import { findEditorModulePathGuard, isAgencyOnlyPath } from '~/utils/account-route-access'
import { findModulePathGuard, isModulePathGuardEnabled } from '~/utils/module-path-guards'
import { useCoreAccountStore } from '../../layers/core/stores/account'

const REMEMBERED_LOGIN_STORAGE_KEY = 'ldv_remembered_login'
const STORE_SCOPE_MODE_SINGLE = 'single'
const STORE_SCOPE_MODE_ALL = 'all'
const ROLE_PROFILE_MAP = {
  platform_admin: 'perfil-platform-admin',
  owner: 'perfil-proprietario',
  director: 'perfil-proprietario',
  marketing: 'perfil-marketing',
  manager: 'perfil-gerente',
  store_terminal: 'perfil-consultor',
  consultant: 'perfil-consultor',
}

function normalizeContextStore(store) {
  return {
    id: String(store?.id || '').trim(),
    tenantId: String(store?.tenantId || '').trim(),
    code: String(store?.code || '').trim(),
    name: String(store?.name || '').trim(),
    city: String(store?.city || '').trim(),
    isActive: Boolean(store?.isActive ?? true),
    defaultTemplateId: String(store?.defaultTemplateId || '').trim(),
    monthlyGoal: Math.max(0, Number(store?.monthlyGoal || 0) || 0),
    weeklyGoal: Math.max(0, Number(store?.weeklyGoal || 0) || 0),
    avgTicketGoal: Math.max(0, Number(store?.avgTicketGoal || 0) || 0),
    conversionGoal: Math.max(0, Number(store?.conversionGoal || 0) || 0),
    paGoal: Math.max(0, Number(store?.paGoal || 0) || 0),
  }
}

function parseRememberedLogin(rawValue) {
  if (!rawValue) {
    return null
  }

  try {
    const parsed = JSON.parse(rawValue)
    const email = String(parsed?.email || '')
      .trim()
      .toLowerCase()
    const password = String(parsed?.password || '')

    if (!email || !password) {
      return null
    }

    return {
      email,
      password,
    }
  } catch {
    return null
  }
}

function normalizeStoreScopeMode(value) {
  return String(value || '').trim() === STORE_SCOPE_MODE_ALL
    ? STORE_SCOPE_MODE_ALL
    : STORE_SCOPE_MODE_SINGLE
}

// Login e aceite de convite devolvem a sessao nova.
interface AuthSessionResponse {
  session: { accessToken: string }
}

export const useAuthStore = defineStore('auth', () => {
  const runtimeConfig = useRuntimeConfig()
  const runtime = useAppRuntimeStore()
  const accessToken = useCookie(AUTH_TOKEN_COOKIE, {
    sameSite: 'lax',
    maxAge: 60 * 60 * 12,
    default: () => null,
  })
  const activeStoreCookie = useCookie('ldv_active_store_id', {
    sameSite: 'lax',
    maxAge: 60 * 60 * 24 * 30,
    default: () => null,
  })
  const storeScopeCookie = useCookie('ldv_store_scope_mode', {
    sameSite: 'lax',
    maxAge: 60 * 60 * 24 * 30,
    default: () => STORE_SCOPE_MODE_SINGLE,
  })
  const apiRequest = createApiRequest(runtimeConfig, () => accessToken.value)

  const user = ref(null)
  const principal = ref(null)
  const tenantContext = ref([])
  const storeContext = ref([])
  const activeTenantId = ref('')
  const activeStoreId = ref('')
  const storeScopeMode = ref(normalizeStoreScopeMode(storeScopeCookie.value))
  const hydrated = ref(false)
  const pending = ref(false)
  const lastError = ref('')
  const runtimeSettingsStatus = ref('idle')
  const runtimeSettingsNotice = ref('')
  const runtimeSettingsLastError = ref('')
  const lastLoadedRuntimeSettingsTenantId = ref('')
  const hasLoadedRuntimeSettings = ref(false)
  let ensurePromise = null

  const coreAccount = useCoreAccountStore()

  const role = computed(() => normalizeAppRole(principal.value?.role || ''))
  // hasCoarseRole: o backend resolveu um papel-coarse de fila no login? Falso para
  // usuario so-agencia/so-papel-custom (authn != authz — ele loga com escopo coarse
  // vazio e a autoridade vem da RBAC custom por conta, via store v2). `role` (acima)
  // normaliza vazio -> 'consultant' para o gating legado; este flag preserva a
  // informacao crua "sem papel-coarse" para o roteamento da Etapa 2 (login.vue).
  const hasCoarseRole = computed(() => Boolean(String(principal.value?.role || '').trim()))
  const permissionKeys = computed(() => normalizePermissionKeys(principal.value?.permissions))
  const permissionsResolved = computed(() => Boolean(principal.value?.permissionsResolved))
  // effectivePermissionKeys/Resolved: une as permissoes do login (v1, global) com as
  // permissoes CUSTOM da conta ativa (v2 — core.role_permissions resolvidas em
  // /v2/me/context). E ADITIVO: so habilita workspaces que o papel custom da conta
  // ja concede (o backend continua barrando por requisicao). Sem isso, um usuario
  // so-custom resolveria apenas o gating coarse legado e cairia em 'operacao' vazio.
  const effectivePermissionKeys = computed(() => {
    const accountPerms = normalizePermissionKeys(coreAccount.permissions)
    if (accountPerms.length === 0) {
      return permissionKeys.value
    }
    return [...new Set([...permissionKeys.value, ...accountPerms])]
  })
  const effectivePermissionsResolved = computed(
    () => permissionsResolved.value || coreAccount.permissions.length > 0,
  )
  const isAuthenticated = computed(() =>
    Boolean(accessToken.value && user.value && principal.value),
  )
  const mustChangePassword = computed(() => Boolean(user.value?.mustChangePassword))
  // getAllowedWorkspaces ja retorna IDs limpos (string literais de
  // WORKSPACE_ACCESS_DEFINITIONS), entao consumimos direto sem wrapper de
  // normalizacao defensiva. Usa as permissoes EFETIVAS (login v1 + custom v2) para o
  // menu/home refletirem o que a conta ativa concede ao papel custom.
  const allowedWorkspaces = computed(() =>
    getAllowedWorkspaces(
      role.value,
      effectivePermissionKeys.value,
      effectivePermissionsResolved.value,
    ),
  )
  // A conta-agencia (hoje, Crow Visuals) entra pelo calendario quando o papel
  // realmente pode acessar esse workspace. O gate preserva papeis restritos e
  // evita que auth.global redirecione de volta para uma home sem autorizacao.
  // Usuario sem workspace continua autenticado e cai na rota universal `/perfil`.
  // A home tambem respeita os modulos contratados pela conta ativa (mesma regra do
  // module-enabled.global): sem isso o owner de um restaurante caia em /operacao,
  // o guard (sem modulo queue) mandava para /perfil e o Presence nunca era a
  // primeira tela. Sem conta ativa resolvida, segue a ordem do papel.
  function isPathOpenForActiveAccount(path: string) {
    const account = coreAccount.activeAccount
    if (coreAccount.platformView || !account) return true
    if (isAgencyOnlyPath(path) && !account.isAgency) return false
    const guard = findEditorModulePathGuard(path) || findModulePathGuard(path)
    return !guard || isModulePathGuardEnabled(guard, new Set(coreAccount.enabledModules))
  }
  const homeWorkspaceId = computed(() => {
    if (coreAccount.activeAccount?.isAgency && allowedWorkspaces.value.includes('calendar')) {
      return 'calendar'
    }

    return (
      allowedWorkspaces.value.find((id) => isPathOpenForActiveAccount(getWorkspacePath(id))) || ''
    )
  })
  const homePath = computed(() =>
    homeWorkspaceId.value ? getWorkspacePath(homeWorkspaceId.value) : '/perfil',
  )
  const accessibleStoreIds = computed(() =>
    storeContext.value.length
      ? storeContext.value.map((store) => String(store?.id || '').trim()).filter(Boolean)
      : Array.isArray(principal.value?.storeIds)
        ? principal.value.storeIds.map((storeId) => String(storeId || '').trim()).filter(Boolean)
        : [],
  )
  const canUseAllStores = computed(() => canUseAllStoresScope(accessibleStoreIds.value))
  const isAllStoresScope = computed(
    () => canUseAllStores.value && storeScopeMode.value === STORE_SCOPE_MODE_ALL,
  )

  function buildRuntimeSettingsNotice(errorMessage = '') {
    const suffix = errorMessage ? ` Ultimo erro: ${errorMessage}` : ''
    return `Configuracoes do tenant indisponiveis no momento. O painel segue aberto em modo degradado com defaults seguros.${suffix}`
  }

  function applyRuntimeSettingsStatus(result: Record<string, any> = {}) {
    const nextStatus = String(result?.settingsLoadState || '').trim()

    if (!nextStatus) {
      return
    }

    runtimeSettingsStatus.value = nextStatus

    if (nextStatus === 'loaded') {
      runtimeSettingsNotice.value = ''
      runtimeSettingsLastError.value = ''
      hasLoadedRuntimeSettings.value = true
      lastLoadedRuntimeSettingsTenantId.value = String(
        result?.resolvedTenantId || activeTenantId.value || '',
      ).trim()
      return
    }

    if (nextStatus === 'degraded') {
      runtimeSettingsLastError.value = String(result?.settingsErrorMessage || '').trim()
      runtimeSettingsNotice.value = buildRuntimeSettingsNotice(runtimeSettingsLastError.value)
      return
    }

    // 'skipped': conta sem o modulo queue nao buscou /v1/settings. Estado neutro —
    // limpa qualquer aviso degradado anterior; nao e erro, e ausencia esperada.
    if (nextStatus === 'skipped') {
      runtimeSettingsNotice.value = ''
      runtimeSettingsLastError.value = ''
    }
  }

  function shouldPreserveExistingRuntimeSettings() {
    const currentTenantId = String(activeTenantId.value || '').trim()

    return Boolean(
      hasLoadedRuntimeSettings.value &&
      currentTenantId &&
      lastLoadedRuntimeSettingsTenantId.value === currentTenantId,
    )
  }

  // canFetchQueueSettings decide se o bootstrap/troca-de-loja deve buscar
  // /v1/settings (config da fila). Conta sem o modulo queue retorna false → pula a
  // chamada (evita 403 module_disabled + aviso de modo degradado indevido). Como
  // o auth.global.ts so dispara fetchAccounts() DEPOIS do ensureSession (e o
  // settings sobe dentro dele), garantimos os modulos resolvidos aqui via
  // fetchAccounts idempotente antes de decidir — sem isso, no boot a lista estaria
  // vazia e quem TEM queue bootaria degradado.
  async function canFetchQueueSettings(): Promise<boolean> {
    const accountStore = useCoreAccountStore()
    if (!accountStore.accountsLoaded) {
      await accountStore.fetchAccounts()
    }
    // Sem conta ativa resolvida (sem membership/lista vazia) tambem nao busca:
    // nao ha tenant de fila para configurar.
    if (!accountStore.activeAccount) {
      return false
    }
    // Usuario SEM papel-coarse (escopo vazio — so-agencia/so-papel-custom) nao tem
    // tenant de Fila legado; pular evita o banner "modo degradado" indevido (ele
    // cairia em 'degraded' porque /v1/settings exige tenant). A autoridade do que
    // ele ve vem da RBAC custom por account, nao da config de Fila.
    if (!hasCoarseRole.value) {
      return false
    }
    // Conta-agencia (is_agency) e um workspace god-view (todos os modulos habilitados,
    // migration 0158), NAO um tenant de Fila — pular /v1/settings aqui tambem (ex.:
    // platform_admin que defaulta na agencia). A operacao de Fila real e nas
    // contas-cliente.
    if (accountStore.activeAccount.isAgency) {
      return false
    }
    return accountStore.enabledModules.includes('queue')
  }

  function syncStoreScopeMode(nextMode = storeScopeMode.value) {
    const normalizedMode = normalizeStoreScopeMode(nextMode)
    const resolvedMode = canUseAllStores.value ? normalizedMode : STORE_SCOPE_MODE_SINGLE

    storeScopeMode.value = resolvedMode
    storeScopeCookie.value = resolvedMode

    return resolvedMode
  }

  function clearSession() {
    // Em SSR NUNCA apagar os cookies de sessao: um soluco no bootstrap do servidor
    // (ex.: hidratacao de runtime/settings que degrada durante um hard reload de
    // rota SSR como /cardapio) nao pode emitir Set-Cookie deletando o token e
    // deslogar o usuario no proximo paint. O cliente re-tenta o ensureSession e,
    // num 401 real, o auth-bridge limpa de forma autoritativa. So mexe nos cookies
    // no cliente; os refs em memoria sao por-request no servidor e zera-los e inocuo.
    if (import.meta.client) {
      accessToken.value = null
      activeStoreCookie.value = null
      storeScopeCookie.value = STORE_SCOPE_MODE_SINGLE
    }
    user.value = null
    principal.value = null
    tenantContext.value = []
    storeContext.value = []
    activeTenantId.value = ''
    activeStoreId.value = ''
    storeScopeMode.value = STORE_SCOPE_MODE_SINGLE
    lastError.value = ''
    runtimeSettingsStatus.value = 'idle'
    runtimeSettingsNotice.value = ''
    runtimeSettingsLastError.value = ''
    lastLoadedRuntimeSettingsTenantId.value = ''
    hasLoadedRuntimeSettings.value = false
  }

  async function syncRuntimeAccess() {
    await runtime.ensure()

    const runtimeState = runtime.state
    const mappedProfileId = ROLE_PROFILE_MAP[role.value]
    const nextStores = storeContext.value.length
      ? storeContext.value.map((store) => normalizeContextStore(store))
      : runtimeState.stores || []
    const desiredStoreId =
      nextStores.find((store) => store.id === activeStoreId.value)?.id ||
      accessibleStoreIds.value.find((storeId) =>
        nextStores.some((store) => store.id === storeId),
      ) ||
      nextStores[0]?.id ||
      runtimeState.activeStoreId

    if (storeContext.value.length) {
      runtime.hydrate({
        ...runtimeState,
        stores: nextStores,
        activeStoreId: desiredStoreId || runtimeState.activeStoreId,
      })
    }

    if (mappedProfileId && runtime.state.activeProfileId !== mappedProfileId) {
      await runtime.run('setActiveProfile', mappedProfileId)
    }

    if (desiredStoreId && runtime.state.activeStoreId !== desiredStoreId) {
      await runtime.run('setActiveStore', desiredStoreId)
    }

    activeStoreId.value = desiredStoreId || ''

    if (desiredStoreId && accessToken.value) {
      const runtimeContext = await hydrateRuntimeStoreContext(
        runtime,
        apiRequest,
        desiredStoreId,
        activeTenantId.value,
        {
          preserveExistingSettings: shouldPreserveExistingRuntimeSettings(),
          canFetchQueueSettings: await canFetchQueueSettings(),
        },
      )
      applyRuntimeSettingsStatus(runtimeContext)
    }
  }

  async function fetchContext({ deferRuntime = false } = {}) {
    if (!accessToken.value) {
      clearSession()
      hydrated.value = true
      return null
    }

    const response = await apiRequest('/v1/me/context')
    user.value = response.user
    principal.value = response.principal
    tenantContext.value = Array.isArray(response.context?.tenants) ? response.context.tenants : []
    storeContext.value = Array.isArray(response.context?.stores)
      ? response.context.stores.map((store) => normalizeContextStore(store))
      : []
    const fallbackActiveStoreId = String(
      response.context?.activeStoreId ||
        response.principal?.storeIds?.[0] ||
        storeContext.value[0]?.id ||
        '',
    ).trim()
    const preferredActiveStoreId = String(activeStoreCookie.value || fallbackActiveStoreId).trim()
    activeTenantId.value = String(
      response.context?.activeTenantId ||
        response.principal?.tenantId ||
        tenantContext.value[0]?.id ||
        '',
    ).trim()
    activeStoreId.value = storeContext.value.some((store) => store.id === preferredActiveStoreId)
      ? preferredActiveStoreId
      : fallbackActiveStoreId
    activeStoreCookie.value = activeStoreId.value || null
    syncStoreScopeMode(storeScopeCookie.value)
    hydrated.value = true
    lastError.value = ''
    // A autenticacao ja esta estabelecida acima (user/principal/hydrated). A
    // hidratacao de runtime/settings e best-effort e NUNCA pode derrubar a sessao:
    // se syncRuntimeAccess falhar (runtime, accounts, /v1/settings), degradamos sem
    // relancar — senao o catch do ensureSession/login chamaria clearSession por um
    // erro que NAO e de auth, deslogando o usuario. Mesma regra ja aplicada a
    // consultants/snapshot em runtime-remote.ts (fetchRemoteStoreData).
    const onRuntimeDegraded = (error: unknown) => {
      if (import.meta.client) {
        console.warn('[auth] syncRuntimeAccess degradado; sessao preservada', error)
      }
    }
    // deferRuntime (caminho do LOGIN): a hidratacao de runtime/accounts/settings
    // (syncRuntimeAccess: /v2/me/accounts + /v1/settings + consultants + snapshot)
    // NAO bloqueia. Nada dela e necessario para rotear — homePath ja saiu do
    // /v1/me/context acima (deriva so de role/permissions). Disparamos em background
    // para o login navegar na hora; a pagina destino re-resolve o que precisar no
    // mount. No bootstrap por reload (ensureSession) e nas mutacoes de perfil
    // seguimos com await completo (deferRuntime=false).
    if (deferRuntime) {
      void syncRuntimeAccess().catch(onRuntimeDegraded)
    } else {
      try {
        await syncRuntimeAccess()
      } catch (error) {
        onRuntimeDegraded(error)
      }
    }
    return response
  }

  async function ensureSession() {
    if (hydrated.value) {
      return isAuthenticated.value
    }

    if (!ensurePromise) {
      ensurePromise = (async () => {
        if (!accessToken.value) {
          clearSession()
          hydrated.value = true
          return false
        }

        try {
          await fetchContext()
          return true
        } catch (error) {
          clearSession()
          hydrated.value = true
          lastError.value = getApiErrorMessage(error, 'Nao foi possivel restaurar a sessao.')
          return false
        } finally {
          ensurePromise = null
        }
      })()
    }

    return ensurePromise
  }

  async function login({ email, password }) {
    pending.value = true
    lastError.value = ''

    try {
      const response = await $fetch<AuthSessionResponse>('/v1/auth/login', {
        method: 'POST',
        baseURL: getApiBase(runtimeConfig),
        body: {
          email,
          password,
        },
      })

      accessToken.value = response.session.accessToken
      hydrated.value = false
      // deferRuntime mantem settings/operacao em background, mas a account ativa
      // precisa estar resolvida antes da navegacao: homePath usa isAgency para
      // abrir o Calendario como home da agencia. fetchAccounts e deduplicado com
      // a mesma chamada que syncRuntimeAccess possa ter iniciado em paralelo.
      await fetchContext({ deferRuntime: true })
      await coreAccount.fetchAccounts()
      return response
    } catch (error) {
      clearSession()
      hydrated.value = true
      lastError.value = getApiErrorMessage(error, 'Nao foi possivel entrar na plataforma.')
      throw error
    } finally {
      pending.value = false
    }
  }

  function getRememberedLogin() {
    if (import.meta.server) {
      return null
    }

    const remembered = parseRememberedLogin(
      window.localStorage.getItem(REMEMBERED_LOGIN_STORAGE_KEY),
    )
    if (!remembered) {
      window.localStorage.removeItem(REMEMBERED_LOGIN_STORAGE_KEY)
      return null
    }

    return remembered
  }

  function saveRememberedLogin(payload: { email?: string; password?: string } = {}) {
    if (import.meta.server) {
      return
    }

    const email = String(payload.email || '')
      .trim()
      .toLowerCase()
    const password = String(payload.password || '')

    if (!email || !password) {
      clearRememberedLogin()
      return
    }

    window.localStorage.setItem(
      REMEMBERED_LOGIN_STORAGE_KEY,
      JSON.stringify({
        email,
        password,
      }),
    )
  }

  function clearRememberedLogin() {
    if (import.meta.client) {
      window.localStorage.removeItem(REMEMBERED_LOGIN_STORAGE_KEY)
    }
  }

  async function fetchInvitation(token) {
    const normalizedToken = String(token || '').trim()
    if (!normalizedToken) {
      throw new Error('Convite invalido.')
    }

    return $fetch(`/v1/auth/invitations/${encodeURIComponent(normalizedToken)}`, {
      method: 'GET',
      baseURL: getApiBase(runtimeConfig),
    })
  }

  async function acceptInvitation({ token, password }) {
    pending.value = true
    lastError.value = ''

    try {
      const response = await $fetch<AuthSessionResponse>('/v1/auth/invitations/accept', {
        method: 'POST',
        baseURL: getApiBase(runtimeConfig),
        body: {
          token,
          password,
        },
      })

      accessToken.value = response.session.accessToken
      hydrated.value = false
      await fetchContext()
      return response
    } catch (error) {
      lastError.value = getApiErrorMessage(error, 'Nao foi possivel concluir o convite.')
      throw error
    } finally {
      pending.value = false
    }
  }

  async function requestPasswordReset({ email }) {
    pending.value = true
    lastError.value = ''

    try {
      return await $fetch('/v1/auth/password-reset/request', {
        method: 'POST',
        baseURL: getApiBase(runtimeConfig),
        body: {
          email,
        },
      })
    } catch (error) {
      lastError.value = getApiErrorMessage(
        error,
        'Nao foi possivel enviar o codigo de recuperacao.',
      )
      throw error
    } finally {
      pending.value = false
    }
  }

  async function confirmPasswordReset({ email, code, password }) {
    pending.value = true
    lastError.value = ''

    try {
      return await $fetch('/v1/auth/password-reset/confirm', {
        method: 'POST',
        baseURL: getApiBase(runtimeConfig),
        body: {
          email,
          code,
          password,
        },
      })
    } catch (error) {
      lastError.value = getApiErrorMessage(error, 'Nao foi possivel redefinir a senha.')
      throw error
    } finally {
      pending.value = false
    }
  }

  async function setActiveStore(storeId) {
    const normalizedStoreId = String(storeId || '').trim()

    if (!normalizedStoreId) {
      return
    }

    if (accessibleStoreIds.value.length && !accessibleStoreIds.value.includes(normalizedStoreId)) {
      return
    }

    activeStoreId.value = normalizedStoreId
    activeStoreCookie.value = normalizedStoreId
    const activeStore = storeContext.value.find((store) => store.id === normalizedStoreId)

    if (activeStore?.tenantId) {
      activeTenantId.value = activeStore.tenantId
    }

    await runtime.ensure()

    if (storeContext.value.length) {
      runtime.hydrate({
        ...runtime.state,
        stores: storeContext.value.map((store) => normalizeContextStore(store)),
        activeStoreId: normalizedStoreId,
      })
    }

    if (runtime.state.activeStoreId !== normalizedStoreId) {
      await runtime.run('setActiveStore', normalizedStoreId)
    }

    const runtimeContext = await hydrateRuntimeStoreContext(
      runtime,
      apiRequest,
      normalizedStoreId,
      activeTenantId.value,
      {
        preserveExistingSettings: shouldPreserveExistingRuntimeSettings(),
        canFetchQueueSettings: await canFetchQueueSettings(),
      },
    )
    applyRuntimeSettingsStatus(runtimeContext)
  }

  function setStoreScopeMode(mode) {
    return syncStoreScopeMode(mode)
  }

  async function updateProfile(payload: { displayName?: string; email?: string } = {}) {
    await ensureSession()

    const response = await apiRequest('/v1/auth/me/profile', {
      method: 'PATCH',
      body: {
        displayName: String(payload.displayName || '').trim(),
        email: String(payload.email || '')
          .trim()
          .toLowerCase(),
      },
    })

    user.value = response.user || user.value
    await fetchContext()
    return response
  }

  async function changePassword(payload: { currentPassword?: string; newPassword?: string } = {}) {
    await ensureSession()

    const response = await apiRequest('/v1/auth/me/password', {
      method: 'PATCH',
      body: {
        currentPassword: String(payload.currentPassword || ''),
        newPassword: String(payload.newPassword || ''),
      },
    })

    user.value = response.user || user.value
    await fetchContext()
    return response
  }

  async function uploadAvatar(file) {
    await ensureSession()

    const formData = new FormData()
    formData.append('avatar', file)

    const response = await apiRequest('/v1/auth/me/avatar', {
      method: 'POST',
      body: formData,
    })

    user.value = response.user || user.value
    await fetchContext()
    return response
  }

  async function logout() {
    // Avisa o backend para revogar a sessao (Fase 7B). Hoje o endpoint e
    // idempotente, mas garante o contrato para quando a Fase 7D introduzir
    // PrincipalCache + revogacao real via core.user_sessions.
    // Falha de rede e tratada como sucesso: token local sera apagado de
    // qualquer forma; nao podemos travar o logout em rede ruim.
    if (accessToken.value) {
      try {
        const request = createApiRequest(useRuntimeConfig(), () => accessToken.value || '')
        await request('/v1/auth/logout', { method: 'POST' })
      } catch {
        // Silenciar — logout local sempre prossegue.
      }
    }

    clearSession()
    hydrated.value = true
  }

  return {
    accessToken,
    user,
    principal,
    tenantContext,
    storeContext,
    activeTenantId,
    activeStoreId,
    storeScopeMode,
    hydrated,
    pending,
    lastError,
    runtimeSettingsStatus,
    runtimeSettingsNotice,
    runtimeSettingsLastError,
    role,
    hasCoarseRole,
    permissionKeys,
    permissionsResolved,
    effectivePermissionKeys,
    effectivePermissionsResolved,
    isAuthenticated,
    mustChangePassword,
    allowedWorkspaces,
    homeWorkspaceId,
    homePath,
    accessibleStoreIds,
    canUseAllStores,
    isAllStoresScope,
    ensureSession,
    fetchContext,
    fetchMe: fetchContext,
    fetchInvitation,
    acceptInvitation,
    requestPasswordReset,
    confirmPasswordReset,
    login,
    logout,
    clearSession,
    getRememberedLogin,
    saveRememberedLogin,
    clearRememberedLogin,
    applyRuntimeSettingsStatus,
    syncRuntimeAccess,
    setActiveStore,
    setStoreScopeMode,
    updateProfile,
    changePassword,
    uploadAvatar,
  }
})
