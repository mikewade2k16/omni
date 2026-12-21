<script setup lang="ts">
// Destinatários dos lembretes de contas fixas do escopo (gravados com a config).
import { FINANCE_CONFIG_KEY } from '../../composables/useFinanceConfigEditor'

const { configDraft, queueConfigPersist, canManageConfig } = inject(FINANCE_CONFIG_KEY)!
const EMAIL = /^[^\s@<>"]+@[^\s@<>"]+\.[^\s@<>"]+$/

const text = ref(configDraft.reminderEmails.join(', '))
watch(
  () => configDraft.reminderEmails,
  (emails) => {
    if (emails.join(', ') !== parsed.value.valid.join(', ')) text.value = emails.join(', ')
  },
)

const parsed = computed(() => {
  const items = text.value
    .split(/[,;\s]+/)
    .map((item) => item.trim())
    .filter(Boolean)
  return {
    valid: items.filter((item) => EMAIL.test(item)),
    invalid: items.filter((item) => !EMAIL.test(item)),
  }
})

function commit() {
  if (parsed.value.invalid.length || parsed.value.valid.length > 10) return
  if (parsed.value.valid.join(',') === configDraft.reminderEmails.join(',')) return
  configDraft.reminderEmails = [...parsed.value.valid]
  queueConfigPersist()
}

const reminded = computed(
  () => configDraft.fixedAccounts.filter((account) => account.remind).length,
)
</script>

<template>
  <div class="finances-config__reminders space-y-1">
    <UFormField label="E-mails extras dos lembretes" size="xs">
      <UInput
        v-model="text"
        class="finances-config__input finances-config__input--reminder-emails"
        placeholder="voce@exemplo.com, outro@exemplo.com"
        :disabled="!canManageConfig"
        @blur="commit"
        @keydown.enter.prevent="commit"
      />
    </UFormField>
    <p v-if="parsed.invalid.length" class="text-xs text-[rgb(var(--danger))]">
      E-mail inválido: {{ parsed.invalid.join(', ') }}
    </p>
    <p v-else-if="parsed.valid.length > 10" class="text-xs text-[rgb(var(--danger))]">
      No máximo 10 e-mails.
    </p>
    <p v-else class="text-xs text-[rgb(var(--muted))]">
      {{ reminded }} conta(s) com lembrete. Os usuários desta conta que gerenciam o Finance sempre
      recebem; contas de infraestrutura também vão para o admin. Aqui, outros e-mails (opcional),
      separados por vírgula.
    </p>
  </div>
</template>
