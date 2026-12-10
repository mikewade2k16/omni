<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  fetchChannelState,
  fetchConversationTemplates,
  sendTemplateMessage,
} from '~/domain/omnichannel/cloud-api'
import {
  renderTemplate,
  templateReady,
  windowRemainingLabel,
  type ConversationChannelState,
  type ConversationTemplate,
} from '~/domain/omnichannel/cloud'

// Janela de 24 h da API oficial do WhatsApp. Numero por QR (Evolution) nao tem janela: o
// componente nao aparece. Na API oficial: aberta = aviso discreto de quando fecha; fechada =
// o campo de texto da lugar a "Enviar modelo aprovado" (a Meta recusa texto livre). O back
// e a fonte: a mesma regra e reaplicada no envio.
const props = defineProps<{ conversationId: string; refreshKey?: string; canReply: boolean }>()
const emit = defineEmits<{ 'update:closed': [value: boolean] }>()

const auth = useAuthStore()
const ui = useUiStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

const state = ref<ConversationChannelState | null>(null)
const templates = ref<ConversationTemplate[]>([])
const pickerOpen = ref(false)
const loadingTemplates = ref(false)
const selected = ref<ConversationTemplate | null>(null)
const values = ref<string[]>([])
const sending = ref(false)
const now = ref(Date.now())
let seq = 0

const official = computed(() => Boolean(state.value?.capabilities?.requires24hWindow))
const closed = computed(() => official.value && !state.value?.windowOpen)
const remaining = computed(() => windowRemainingLabel(state.value?.windowExpiresAt || null, now.value))
const preview = computed(() => (selected.value ? renderTemplate(selected.value.body, values.value) : ''))
const ready = computed(() => Boolean(selected.value) && templateReady(selected.value!, values.value))

async function load(): Promise<void> {
  const current = ++seq
  try {
    const result = await fetchChannelState(api, props.conversationId)
    if (current !== seq) return
    state.value = result
    now.value = Date.now()
  } catch {
    if (current === seq) state.value = null
  }
}

watch(closed, (value) => emit('update:closed', value), { immediate: true })
watch(
  () => [props.conversationId, props.refreshKey],
  (next, previous) => {
    // Outra conversa: zera antes de carregar para nao travar o composer com o estado da anterior.
    if (!previous || next[0] !== previous[0]) {
      state.value = null
      pickerOpen.value = false
      selected.value = null
    }
    void load()
  },
  { immediate: true },
)

async function openPicker(): Promise<void> {
  pickerOpen.value = true
  loadingTemplates.value = true
  try {
    templates.value = await fetchConversationTemplates(api, props.conversationId)
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível carregar os modelos.'))
  } finally {
    loadingTemplates.value = false
  }
}

function choose(template: ConversationTemplate): void {
  selected.value = template
  values.value = Array.from({ length: template.parameters }, () => '')
}

async function send(): Promise<void> {
  if (!selected.value || !ready.value || sending.value) return
  sending.value = true
  try {
    await sendTemplateMessage(api, props.conversationId, selected.value, values.value, preview.value)
    ui.success('Modelo enviado.')
    pickerOpen.value = false
    selected.value = null
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível enviar o modelo.'))
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <div v-if="official" class="cwin" :class="{ 'is-closed': closed }">
    <template v-if="!closed">
      <UIcon name="i-lucide-clock-3" class="cwin__icon" />
      <span class="cwin__text">
        Janela de 24 h aberta<template v-if="remaining"> · {{ remaining }}</template>
      </span>
    </template>
    <template v-else>
      <UIcon name="i-lucide-lock" class="cwin__icon" />
      <span class="cwin__text">
        <strong>Janela de 24 h fechada.</strong>
        O cliente não escreve há mais de 24 h; para retomar, envie um modelo aprovado.
      </span>
      <UButton
        v-if="canReply"
        size="sm"
        color="primary"
        icon="i-lucide-file-text"
        label="Enviar modelo"
        @click="openPicker"
      />
    </template>

    <UModal v-model:open="pickerOpen" title="Enviar modelo aprovado" :ui="{ content: 'max-w-xl' }">
      <template #body>
        <p v-if="loadingTemplates" class="cwin__muted">Carregando modelos…</p>
        <p v-else-if="!templates.length" class="cwin__muted">
          Nenhum modelo aprovado neste número. Crie no Gerenciador do WhatsApp da Meta e use
          "Sincronizar modelos" em Configurar &gt; Números.
        </p>
        <div v-else class="cwin__picker">
          <ul class="cwin__list">
            <li v-for="tpl in templates" :key="`${tpl.name}:${tpl.language}`">
              <button
                type="button"
                class="cwin__tpl"
                :class="{ 'is-active': selected?.name === tpl.name && selected?.language === tpl.language }"
                @click="choose(tpl)"
              >
                <strong>{{ tpl.name }}</strong>
                <span>{{ tpl.language }} · {{ tpl.category.toLowerCase() }}</span>
              </button>
            </li>
          </ul>
          <div v-if="selected" class="cwin__form">
            <label v-for="(_, index) in values" :key="index" class="cwin__field">
              <span>Variável {{ index + 1 }}</span>
              <UInput v-model="values[index]" :placeholder="`Valor de {{${index + 1}}}`" />
            </label>
            <div class="cwin__preview">{{ preview }}</div>
          </div>
          <p v-else class="cwin__muted">Escolha um modelo para ver a prévia.</p>
        </div>
      </template>
      <template #footer>
        <div class="cwin__foot">
          <UButton color="neutral" variant="ghost" label="Cancelar" @click="pickerOpen = false" />
          <UButton
            color="primary"
            icon="i-lucide-send"
            label="Enviar"
            :loading="sending"
            :disabled="!ready"
            @click="send"
          />
        </div>
      </template>
    </UModal>
  </div>
</template>

<style scoped>
.cwin {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 12px;
  font-size: 12px;
  color: var(--ui-text-muted);
}

.cwin.is-closed {
  margin: 6px 10px;
  padding: 10px 12px;
  border-radius: 10px;
  background: color-mix(in srgb, var(--ui-warning) 12%, transparent);
  color: var(--ui-text);
  font-size: 13px;
}

.cwin__icon {
  flex: none;
  width: 14px;
  height: 14px;
}

.cwin.is-closed .cwin__icon {
  color: var(--ui-warning);
}

.cwin__text {
  flex: 1;
  min-width: 0;
}

.cwin__muted {
  font-size: 13px;
  color: var(--ui-text-muted);
}

.cwin__picker {
  display: grid;
  grid-template-columns: minmax(0, 220px) minmax(0, 1fr);
  gap: 16px;
}

.cwin__list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 320px;
  overflow: auto;
}

.cwin__tpl {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 10px;
  border-radius: 8px;
  text-align: left;
  font-size: 13px;
}

.cwin__tpl span {
  font-size: 11px;
  color: var(--ui-text-muted);
}

.cwin__tpl:hover,
.cwin__tpl.is-active {
  background: var(--ui-bg-elevated);
}

.cwin__form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.cwin__field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12px;
  color: var(--ui-text-muted);
}

.cwin__preview {
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--ui-bg-elevated);
  font-size: 13px;
  white-space: pre-wrap;
}

.cwin__foot {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  width: 100%;
}
</style>
