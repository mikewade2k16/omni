<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import type { MetaCloudConfig, MetaCloudConfigInput } from '~/domain/omnichannel/cloud'

// Dados do app da Meta para a API oficial. Segredos sao write-only: em branco = manter os ja
// salvos (o back nunca devolve token/app secret). Verify token em branco = o back gera.
const props = defineProps<{ config: MetaCloudConfig | null; saving: boolean; disabled?: boolean }>()
const emit = defineEmits<{ save: [input: MetaCloudConfigInput] }>()

const form = reactive({
  wabaId: '',
  phoneNumberId: '',
  accessToken: '',
  appSecret: '',
  verifyToken: '',
  appId: '',
  businessPortfolioId: '',
  graphVersion: '',
  webhookMode: 'waba_override' as 'waba_override' | 'account_callback',
})
const showAdvanced = ref(false)
// O aviso de campo faltando so aparece depois da primeira tentativa de salvar.
const attempted = ref(false)

function hydrate(): void {
  const c = props.config
  form.wabaId = c?.wabaId || ''
  form.phoneNumberId = c?.phoneNumberId || ''
  form.appId = c?.appId || ''
  form.businessPortfolioId = c?.businessPortfolioId || ''
  form.graphVersion = c?.graphVersion || ''
  form.webhookMode = c?.webhookMode || 'waba_override'
  form.accessToken = ''
  form.appSecret = ''
  form.verifyToken = ''
}
watch(() => props.config, hydrate, { immediate: true })

const secretsSaved = computed(() => Boolean(props.config?.credentialsSet))
const digits = (value: string) => /^\d{1,32}$/.test(value.trim())
const problem = computed(() => {
  if (!digits(form.wabaId)) return 'Informe o ID da conta do WhatsApp Business (só números).'
  if (!digits(form.phoneNumberId)) return 'Informe o ID do número de telefone (só números).'
  if (!secretsSaved.value && !form.accessToken.trim()) return 'Cole o token de acesso.'
  if (!secretsSaved.value && !form.appSecret.trim()) return 'Cole a chave secreta do app.'
  if (form.graphVersion.trim() && !/^v\d{2,3}\.0$/.test(form.graphVersion.trim()))
    return 'Versão da Graph API no formato v24.0.'
  return ''
})

function submit(): void {
  attempted.value = true
  if (problem.value || props.saving) return
  emit('save', {
    wabaId: form.wabaId.trim(),
    phoneNumberId: form.phoneNumberId.trim(),
    accessToken: form.accessToken.trim() || undefined,
    appSecret: form.appSecret.trim() || undefined,
    verifyToken: form.verifyToken.trim() || undefined,
    appId: form.appId.trim() || undefined,
    businessPortfolioId: form.businessPortfolioId.trim() || undefined,
    graphVersion: form.graphVersion.trim() || undefined,
    webhookMode: form.webhookMode,
  })
}
</script>

<template>
  <form class="ccf" @submit.prevent="submit">
    <p class="ccf__hint">
      Tudo fica no painel do app em
      <strong>developers.facebook.com</strong>
      &gt; WhatsApp &gt; Configuração da API.
    </p>
    <div class="ccf__grid">
      <UFormField label="ID do número de telefone" description="Phone number ID">
        <UInput
          v-model="form.phoneNumberId"
          inputmode="numeric"
          :disabled="disabled"
          class="w-full"
        />
      </UFormField>
      <UFormField label="ID da conta do WhatsApp Business" description="WABA ID">
        <UInput v-model="form.wabaId" inputmode="numeric" :disabled="disabled" class="w-full" />
      </UFormField>
      <UFormField
        label="Token de acesso"
        :description="
          secretsSaved ? 'Salvo. Em branco mantém o atual.' : 'Permanente, do usuário do sistema.'
        "
      >
        <UInput
          v-model="form.accessToken"
          type="password"
          autocomplete="off"
          :placeholder="secretsSaved ? '••••••••' : 'EAAG…'"
          :disabled="disabled"
          class="w-full"
        />
      </UFormField>
      <UFormField
        label="Chave secreta do app"
        :description="
          secretsSaved ? 'Salva. Em branco mantém a atual.' : 'App > Configurações > Básico.'
        "
      >
        <UInput
          v-model="form.appSecret"
          type="password"
          autocomplete="off"
          :placeholder="secretsSaved ? '••••••••' : 'App secret'"
          :disabled="disabled"
          class="w-full"
        />
      </UFormField>
    </div>

    <button type="button" class="ccf__toggle" @click="showAdvanced = !showAdvanced">
      <UIcon :name="showAdvanced ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" />
      Opções avançadas
    </button>
    <div v-if="showAdvanced" class="ccf__grid">
      <UFormField label="Verify token do webhook" description="Em branco: o Omni gera.">
        <UInput
          v-model="form.verifyToken"
          type="password"
          autocomplete="off"
          :disabled="disabled"
          class="w-full"
        />
      </UFormField>
      <UFormField label="Versão da Graph API" description="Padrão v24.0.">
        <UInput
          v-model="form.graphVersion"
          placeholder="v24.0"
          :disabled="disabled"
          class="w-full"
        />
      </UFormField>
      <UFormField label="ID do app" description="Opcional.">
        <UInput v-model="form.appId" inputmode="numeric" :disabled="disabled" class="w-full" />
      </UFormField>
      <UFormField label="ID do portfólio empresarial" description="Opcional.">
        <UInput
          v-model="form.businessPortfolioId"
          inputmode="numeric"
          :disabled="disabled"
          class="w-full"
        />
      </UFormField>
      <UFormField label="Como o webhook é ligado" class="ccf__wide">
        <div class="ccf__modes">
          <label>
            <input
              v-model="form.webhookMode"
              type="radio"
              value="waba_override"
              :disabled="disabled"
            />
            Automático por número (recomendado)
          </label>
          <label>
            <input
              v-model="form.webhookMode"
              type="radio"
              value="account_callback"
              :disabled="disabled"
            />
            Manual no painel do app
          </label>
        </div>
      </UFormField>
    </div>

    <div class="ccf__foot">
      <span v-if="attempted && problem" class="ccf__problem" role="alert">{{ problem }}</span>
      <AppPanelButton type="submit" variant="primary" :disabled="saving || disabled">
        {{ saving ? 'Salvando…' : secretsSaved ? 'Salvar alterações' : 'Salvar dados da Meta' }}
      </AppPanelButton>
    </div>
  </form>
</template>

<style scoped>
.ccf {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ccf__hint {
  margin: 0;
  font-size: 12px;
  color: var(--ui-text-muted);
}

.ccf__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
}

.ccf__wide {
  grid-column: 1 / -1;
}

.ccf__toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  align-self: flex-start;
  font-size: 12px;
  color: var(--ui-text-muted);
}

.ccf__modes {
  display: flex;
  flex-wrap: wrap;
  gap: 16px;
  font-size: 13px;
}

.ccf__modes label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.ccf__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
}

.ccf__problem {
  font-size: 12px;
  color: rgb(var(--danger));
}
</style>
