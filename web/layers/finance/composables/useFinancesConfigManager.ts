// Camada de dados da configuracao financeira (categorias, contas fixas, recorrencias).
//
// FONTE: API Go real (back/internal/modules/finance, /v1/finance/config) via
// createApiRequest — substituiu o mock BFF Nitro em AC-12. X-Account-Id entra
// pelo provider global; escopo (coreTenantId) via useCoreAccountStore.
import type {
  FinanceCategoryConfig,
  FinanceRecurringEntryConfig,
  FinanceConfigResponse,
  FinanceFixedAccountConfig,
} from '../types/finances'
import { isFinanceUuid, normalizeFinanceEntityId } from '../utils/finance-ids'
import { useCoreAccountStore } from '../../core/stores/account'
import { useAuthStore } from '~/stores/auth'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'

interface FinanceConfigState {
  categories: FinanceCategoryConfig[]
  fixedAccounts: FinanceFixedAccountConfig[]
  recurringEntries: FinanceRecurringEntryConfig[]
  reminderEmails?: string[]
  updatedAt: string
}

const FINANCE_CONFIG_API_BASE = '/v1/finance/config'

function normalizeDueDay(value: unknown): number | null {
  const day = Number(value)
  return Number.isInteger(day) && day >= 1 && day <= 31 ? day : null
}

function normalizeText(value: unknown, max = 300) {
  return String(value ?? '')
    .replace(/\s+/g, ' ')
    .trim()
    .slice(0, max)
}

function normalizeAmount(value: unknown) {
  const parsed = Number(value ?? 0)
  if (!Number.isFinite(parsed)) return 0
  return Number(parsed.toFixed(2))
}

export function useFinancesConfigManager() {
  const coreAccount = useCoreAccountStore()
  const auth = useAuthStore()
  const runtimeConfig = useRuntimeConfig()
  const apiRequest = createApiRequest(runtimeConfig, () => auth.accessToken)
  const loading = ref(false)
  const saving = ref(false)
  const errorMessage = ref('')
  const config = ref<FinanceConfigState | null>(null)

  function resolveScopedCoreTenantId(coreTenantId?: string) {
    return normalizeText(coreTenantId, 90) || normalizeText(coreAccount.activeAccountId, 90)
  }

  async function fetchConfig(coreTenantId?: string) {
    const accountId = coreAccount.activeAccountId
    loading.value = true
    errorMessage.value = ''

    try {
      const resolvedCoreTenantId = resolveScopedCoreTenantId(coreTenantId)
      const response = (await apiRequest(FINANCE_CONFIG_API_BASE, {
        headers: { 'X-Account-Id': accountId },
        query: {
          coreTenantId: resolvedCoreTenantId || undefined,
        },
      })) as FinanceConfigResponse
      if (accountId === coreAccount.activeAccountId) config.value = response.data
      return response.data
    } catch {
      errorMessage.value = 'Falha ao carregar configuracoes financeiras.'
      return null
    } finally {
      loading.value = false
    }
  }

  async function saveConfig(
    payload: {
      coreTenantId?: string
      categories?: FinanceCategoryConfig[]
      fixedAccounts?: FinanceFixedAccountConfig[]
      recurringEntries?: FinanceRecurringEntryConfig[]
      reminderEmails?: string[]
    },
    accountId = coreAccount.activeAccountId,
  ) {
    saving.value = true
    errorMessage.value = ''

    try {
      const normalizedCategories = Array.isArray(payload.categories)
        ? payload.categories.map((category) => {
            const rawId = normalizeText(category.id, 90)
            return {
              rawId,
              id: normalizeFinanceEntityId(rawId),
              name: normalizeText(category.name, 120),
              kind: category.kind,
              description: normalizeText(category.description, 400),
            }
          })
        : undefined
      const categoryIdMap = new Map(
        (normalizedCategories || []).map((category) => [category.rawId, category.id] as const),
      )
      const coreTenantId = resolveScopedCoreTenantId(payload.coreTenantId)

      const response = (await apiRequest(FINANCE_CONFIG_API_BASE, {
        method: 'PUT',
        headers: { 'X-Account-Id': accountId },
        body: {
          coreTenantId: coreTenantId || undefined,
          categories: normalizedCategories
            ? normalizedCategories.map((category) => ({
                id: category.id,
                name: category.name,
                kind: category.kind,
                description: category.description,
              }))
            : undefined,
          fixedAccounts: Array.isArray(payload.fixedAccounts)
            ? payload.fixedAccounts.map((account) => ({
                id: normalizeFinanceEntityId(account.id),
                name: normalizeText(account.name, 120),
                kind: account.kind,
                categoryId: (() => {
                  const rawCategoryId = normalizeText(account.categoryId, 90)
                  if (!rawCategoryId) return ''
                  if (categoryIdMap.has(rawCategoryId))
                    return categoryIdMap.get(rawCategoryId) || ''
                  return isFinanceUuid(rawCategoryId) ? rawCategoryId.toLowerCase() : ''
                })(),
                defaultAmount: normalizeAmount(account.defaultAmount),
                notes: normalizeText(account.notes, 500),
                dueDay: normalizeDueDay(account.dueDay),
                remind: Boolean(account.remind) && normalizeDueDay(account.dueDay) !== null,
                infra: Boolean(account.infra),
                members: Array.isArray(account.members)
                  ? account.members.map((member) => ({
                      id: normalizeFinanceEntityId(member.id),
                      name: normalizeText(member.name, 120),
                      amount: normalizeAmount(member.amount),
                    }))
                  : [],
              }))
            : undefined,
          recurringEntries: Array.isArray(payload.recurringEntries)
            ? payload.recurringEntries.map((entry) => ({
                sourceCoreTenantId: normalizeText(entry.sourceCoreTenantId, 90) || undefined,
                adjustmentAmount: normalizeAmount(entry.adjustmentAmount),
                notes: normalizeText(entry.notes, 240),
              }))
            : undefined,
          // Ausente = o back mantém os destinatários gravados.
          reminderEmails: Array.isArray(payload.reminderEmails)
            ? payload.reminderEmails.map((email) => normalizeText(email, 254)).filter(Boolean)
            : undefined,
        },
      })) as FinanceConfigResponse

      if (accountId === coreAccount.activeAccountId) config.value = response.data
      return response.data
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Falha ao salvar configuracoes financeiras.')
      return null
    } finally {
      saving.value = false
    }
  }

  return {
    config,
    loading,
    saving,
    errorMessage,
    fetchConfig,
    saveConfig,
  }
}
