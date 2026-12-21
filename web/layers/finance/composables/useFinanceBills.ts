// Contas a pagar do mês (GET /v1/finance/bills) e marcação de paga. Fonte: API Go;
// a lista mostrada é sempre a que o back devolveu depois de marcar/desmarcar.
import type { FinanceBill, FinanceBillsResponse } from '../types/finances'
import { useCoreAccountStore } from '../../core/stores/account'
import { useAuthStore } from '~/stores/auth'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'

const BILLS_API = '/v1/finance/bills'

export function billPeriodOf(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

export function shiftPeriod(period: string, months: number): string {
  const [year, month] = period.split('-').map(Number)
  const date = new Date(year!, month! - 1 + months, 1)
  return billPeriodOf(date)
}

// Dias de hoje até o vencimento (negativo = venceu), em datas locais.
export function daysUntil(dueDate: string, today = new Date()): number {
  const [y, m, d] = dueDate.split('-').map(Number)
  const due = new Date(y!, m! - 1, d!)
  const start = new Date(today.getFullYear(), today.getMonth(), today.getDate())
  return Math.round((due.getTime() - start.getTime()) / 86_400_000)
}

export function billStatusLabel(bill: FinanceBill, today = new Date()): string {
  if (bill.paid) return bill.paidSource === 'sheet' ? 'Paga (planilha)' : 'Paga'
  const days = daysUntil(bill.dueDate, today)
  if (days === 0) return 'Vence hoje'
  if (days === 1) return 'Vence amanhã'
  if (days > 1) return `Vence em ${days} dias`
  if (days === -1) return 'Venceu ontem'
  return `Venceu há ${-days} dias`
}

export function useFinanceBills() {
  const coreAccount = useCoreAccountStore()
  const auth = useAuthStore()
  const apiRequest = createApiRequest(useRuntimeConfig(), () => auth.accessToken)
  const bills = ref<FinanceBill[]>([])
  const period = ref(billPeriodOf())
  const loading = ref(false)
  const busyId = ref('')
  const errorMessage = ref('')
  const coreTenantId = computed(() => String(coreAccount.activeAccountId || '').trim())

  async function load() {
    const accountId = coreAccount.activeAccountId
    if (!accountId) return
    loading.value = true
    errorMessage.value = ''
    try {
      const response = (await apiRequest(BILLS_API, {
        headers: { 'X-Account-Id': accountId },
        query: { coreTenantId: coreTenantId.value || undefined, period: period.value },
      })) as FinanceBillsResponse
      bills.value = response.data.bills
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Falha ao carregar as contas do mês.')
    } finally {
      loading.value = false
    }
  }

  async function setPaid(bill: FinanceBill, paid: boolean) {
    const accountId = coreAccount.activeAccountId
    busyId.value = bill.fixedAccountId
    errorMessage.value = ''
    try {
      const path = `${BILLS_API}/${encodeURIComponent(bill.fixedAccountId)}/paid`
      const scope = { coreTenantId: coreTenantId.value || undefined, period: bill.period }
      const response = (await apiRequest(path, {
        method: paid ? 'PUT' : 'DELETE',
        headers: { 'X-Account-Id': accountId },
        ...(paid ? { body: scope } : { query: scope }),
      })) as FinanceBillsResponse
      bills.value = response.data.bills
      return true
    } catch (error) {
      errorMessage.value = getApiErrorMessage(error, 'Falha ao atualizar a conta.')
      return false
    } finally {
      busyId.value = ''
    }
  }

  return { bills, period, loading, busyId, errorMessage, coreTenantId, load, setPaid }
}
