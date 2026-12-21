<script setup lang="ts">
// Contas a pagar do mês: vencimento, situação e "marcar como paga". O link do e-mail de
// lembrete chega com ?conta=&periodo= e abre a confirmação aqui.
import type { FinanceBill } from '../../types/finances'
import {
  billStatusLabel,
  daysUntil,
  shiftPeriod,
  useFinanceBills,
} from '../../composables/useFinanceBills'
import { formatMoney } from '../../utils/finance-helpers'

const props = defineProps<{ canManage: boolean }>()
const emit = defineEmits<{ openConfig: [] }>()

const route = useRoute()
const router = useRouter()
const { bills, period, loading, busyId, errorMessage, coreTenantId, load, setPaid } =
  useFinanceBills()
const pending = ref<FinanceBill | null>(null)
const pendingNotFound = ref(false)

const monthLabel = computed(() => {
  const [year, month] = period.value.split('-').map(Number)
  return new Date(year!, month! - 1, 1).toLocaleDateString('pt-BR', {
    month: 'long',
    year: 'numeric',
  })
})
const unpaidTotal = computed(() =>
  bills.value.filter((bill) => !bill.paid).reduce((sum, bill) => sum + bill.amount, 0),
)

function statusColor(bill: FinanceBill) {
  if (bill.paid) return 'success'
  const days = daysUntil(bill.dueDate)
  if (days < 0) return 'error'
  if (days <= 3) return 'warning'
  return 'neutral'
}

function dueLabel(bill: FinanceBill) {
  const [, month, day] = bill.dueDate.split('-')
  return `vence ${day}/${month}`
}

async function changeMonth(step: number) {
  period.value = shiftPeriod(period.value, step)
  await load()
}

async function confirmPending() {
  if (!pending.value) return
  if (await setPaid(pending.value, true)) pending.value = null
}

function clearLinkQuery() {
  const { conta: _conta, periodo: _periodo, escopo: _escopo, ...rest } = route.query
  void router.replace({ query: rest })
}

async function openFromLink() {
  const account = String(route.query.conta || '')
  if (!account) return
  const linkPeriod = String(route.query.periodo || '')
  if (/^\d{4}-\d{2}$/.test(linkPeriod)) period.value = linkPeriod
  await load()
  const found = bills.value.find((bill) => bill.fixedAccountId === account)
  pending.value = found && !found.paid ? found : null
  pendingNotFound.value = !found
  clearLinkQuery()
}

watch(coreTenantId, () => void load())
onMounted(() => {
  if (route.query.conta) void openFromLink()
  else void load()
})
</script>

<template>
  <section
    class="finances-bills rounded-[var(--radius-md)] border border-[rgb(var(--border))] bg-[rgb(var(--surface))] p-4"
  >
    <header class="flex flex-wrap items-center justify-between gap-2">
      <div class="min-w-0">
        <h2 class="text-sm font-semibold">Contas a pagar</h2>
        <p class="text-xs text-[rgb(var(--muted))]">
          <span class="capitalize">{{ monthLabel }}</span>
          <template v-if="bills.length">· falta pagar {{ formatMoney(unpaidTotal) }}</template>
        </p>
      </div>
      <div class="flex items-center gap-1">
        <UButton
          icon="i-lucide-chevron-left"
          color="neutral"
          variant="ghost"
          size="xs"
          aria-label="Mês anterior"
          @click="changeMonth(-1)"
        />
        <UButton
          icon="i-lucide-chevron-right"
          color="neutral"
          variant="ghost"
          size="xs"
          aria-label="Próximo mês"
          @click="changeMonth(1)"
        />
      </div>
    </header>

    <UAlert
      v-if="pending"
      class="mt-3"
      color="info"
      variant="soft"
      icon="i-lucide-badge-check"
      :title="`Marcar ${pending.name} como paga?`"
      :description="`${formatMoney(pending.amount)} · ${dueLabel(pending)}. Os lembretes desta conta param neste mês.`"
      :actions="[
        {
          label: 'Confirmar',
          color: 'primary',
          loading: busyId === pending.fixedAccountId,
          disabled: !props.canManage,
          onClick: confirmPending,
        },
        { label: 'Agora não', color: 'neutral', variant: 'ghost', onClick: () => (pending = null) },
      ]"
    />
    <UAlert
      v-else-if="pendingNotFound"
      class="mt-3"
      color="warning"
      variant="soft"
      icon="i-lucide-info"
      title="Conta do lembrete não encontrada neste cliente"
      description="Confira o cliente selecionado no topo da página."
      :close="true"
      @update:open="pendingNotFound = false"
    />
    <p v-if="errorMessage" class="mt-3 text-xs text-[rgb(var(--danger))]">{{ errorMessage }}</p>

    <p v-if="loading && !bills.length" class="mt-3 text-xs text-[rgb(var(--muted))]">
      Carregando contas...
    </p>
    <div
      v-else-if="!bills.length"
      class="mt-3 flex flex-wrap items-center justify-between gap-2 text-xs text-[rgb(var(--muted))]"
    >
      <span>
        Nenhuma despesa fixa com dia de vencimento. Cadastre o dia nas contas fixas para acompanhar
        e receber lembretes.
      </span>
      <UButton
        size="xs"
        color="neutral"
        variant="soft"
        icon="i-lucide-settings"
        @click="emit('openConfig')"
      >
        Abrir contas fixas
      </UButton>
    </div>

    <ul v-else class="mt-3 divide-y divide-[rgb(var(--border))]">
      <li
        v-for="bill in bills"
        :key="bill.fixedAccountId"
        class="finances-bills__row flex flex-wrap items-center gap-2 py-2"
      >
        <div class="min-w-0 flex-1">
          <p class="truncate text-sm font-medium">{{ bill.name }}</p>
          <p class="text-xs text-[rgb(var(--muted))]">
            {{ dueLabel(bill) }}
            <template v-if="!bill.remind">· sem lembrete</template>
          </p>
        </div>
        <span class="text-sm font-semibold tabular-nums">{{ formatMoney(bill.amount) }}</span>
        <UBadge :color="statusColor(bill)" variant="soft" size="sm">
          {{ billStatusLabel(bill) }}
        </UBadge>
        <UButton
          v-if="!bill.paid"
          size="xs"
          color="neutral"
          variant="soft"
          icon="i-lucide-check"
          :loading="busyId === bill.fixedAccountId"
          :disabled="!props.canManage"
          @click="setPaid(bill, true)"
        >
          Marcar como paga
        </UButton>
        <UButton
          v-else-if="bill.paidSource === 'manual'"
          size="xs"
          color="neutral"
          variant="ghost"
          :loading="busyId === bill.fixedAccountId"
          :disabled="!props.canManage"
          @click="setPaid(bill, false)"
        >
          Desfazer
        </UButton>
      </li>
    </ul>
  </section>
</template>
