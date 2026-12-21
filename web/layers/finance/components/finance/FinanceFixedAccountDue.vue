<script setup lang="ts">
// Vencimento e lembrete de uma conta fixa: grava pela mesma config (autosave do painel).
import { FINANCE_CONFIG_KEY } from '../../composables/useFinanceConfigEditor'

const props = defineProps<{ accountId: string }>()
const { queueConfigPersist, configDraft } = inject(FINANCE_CONFIG_KEY)!
const account = computed(() =>
  configDraft.fixedAccounts.find((item) => item.id === props.accountId),
)

const dayText = computed({
  get: () => (account.value?.dueDay ? String(account.value.dueDay) : ''),
  set: (value: string) => {
    const target = account.value
    if (!target) return
    const day = Number(value)
    target.dueDay = Number.isInteger(day) && day >= 1 && day <= 31 ? day : null
    if (!target.dueDay) target.remind = false
    queueConfigPersist()
  },
})

function toggleRemind(value: boolean) {
  const target = account.value
  if (!target) return
  target.remind = value && Boolean(target.dueDay)
  queueConfigPersist()
}

function toggleInfra(value: boolean) {
  const target = account.value
  if (!target) return
  target.infra = value
  queueConfigPersist()
}
</script>

<template>
  <div
    v-if="account"
    class="finances-config__due grid gap-2 md:grid-cols-[180px_minmax(0,1fr)] md:items-center"
  >
    <UFormField label="Vence todo dia" size="xs">
      <UInput
        v-model="dayText"
        class="finances-config__input finances-config__input--fixed-due"
        type="number"
        inputmode="numeric"
        :min="1"
        :max="31"
        placeholder="Sem vencimento"
      />
    </UFormField>
    <div class="space-y-1">
      <USwitch
        :model-value="Boolean(account.remind)"
        :disabled="!account.dueDay"
        label="Lembrar por e-mail (3 dias antes, no dia e 1 dia depois)"
        @update:model-value="toggleRemind"
      />
      <p v-if="!account.dueDay" class="text-xs text-[rgb(var(--muted))]">
        Informe o dia de vencimento para ligar o lembrete.
      </p>
      <USwitch
        :model-value="Boolean(account.infra)"
        label="Conta de infraestrutura (VPS, hospedagem, domínio): avisar também o admin"
        @update:model-value="toggleInfra"
      />
    </div>
  </div>
</template>
