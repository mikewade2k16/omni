<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import OmniEntityDrawer from '~/components/ui/OmniEntityDrawer.vue'
import OmniLeadFeed from '~/components/omnichannel/funnel/OmniLeadFeed.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  addLeadCardNote,
  fetchLeadCard,
  fetchLeadMessages,
  moveLeadCard,
  setLeadCardFields,
  startLeadCard,
  type LeadFeedMessage,
} from '~/domain/omnichannel/funnel-api'
import {
  funnelStageColor,
  funnelStageName,
  sinceLabel,
  type LeadCardDetail,
} from '~/domain/omnichannel/funnel'

// Card do lead: painel a esquerda (etapa com barra de progresso, dados editaveis na linha) e
// feed a direita (conversa + historico + nota). Toda acao aqui e manual e vence a IA.
const props = defineProps<{ cardId: string | null }>()
const emit = defineEmits<{ close: []; changed: [] }>()

const auth = useAuthStore()
const ui = useUiStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)
const route = useRoute()

const detail = ref<LeadCardDetail | null>(null)
const messages = ref<LeadFeedMessage[]>([])
const busy = ref(false)
const editing = ref<Record<string, string>>({})

const open = computed({
  get: () => Boolean(props.cardId),
  set: (value: boolean) => {
    if (!value) emit('close')
  },
})
const card = computed(() => detail.value?.card || null)
const cfg = computed(() => detail.value?.funnel.config)
const openStages = computed(() => (cfg.value?.stages || []).filter((s) => s.kind === 'open'))
const currentIndex = computed(() =>
  openStages.value.findIndex((stage) => stage.key === card.value?.stageKey),
)
const stageItems = computed(() => [
  openStages.value.map((stage) => ({
    label: stage.name,
    icon: stage.key === card.value?.stageKey ? 'i-lucide-check' : undefined,
    onSelect: () => move(stage.key),
  })),
  (cfg.value?.stages || [])
    .filter((stage) => stage.kind !== 'open')
    .map((stage) => ({
      label: stage.name,
      icon: stage.kind === 'won' ? 'i-lucide-trophy' : 'i-lucide-circle-x',
      onSelect: () => move(stage.key),
    })),
])
const fieldRows = computed(() =>
  (cfg.value?.stages || []).flatMap((stage) =>
    stage.extract.map((field) => ({
      ...field,
      stageName: stage.name,
      value: card.value?.fields?.[field.key],
    })),
  ),
)
const pendingEdits = computed(() => {
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(editing.value)) {
    if ((card.value?.fields?.[key]?.value || '') !== value.trim()) out[key] = value.trim()
  }
  return out
})
const hasEdits = computed(() => Object.keys(pendingEdits.value).length > 0)
const inInbox = computed(
  () => route.path.replace(/\/+$/, '') === '/omnichannel' && route.query.view !== 'funil',
)

async function load(): Promise<void> {
  if (!props.cardId) return
  editing.value = {}
  try {
    detail.value = await fetchLeadCard(api, props.cardId)
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível abrir o lead.'))
    emit('close')
    return
  }
  try {
    messages.value = await fetchLeadMessages(api, detail.value.card.conversationId)
  } catch {
    messages.value = []
  }
}

async function run(action: () => Promise<LeadCardDetail>, success: string): Promise<boolean> {
  if (busy.value) return false
  busy.value = true
  try {
    detail.value = await action()
    ui.success(success)
    emit('changed')
    return true
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível salvar.'))
    await load()
    return false
  } finally {
    busy.value = false
  }
}

function move(stageKey: string): void {
  const current = card.value
  if (!current || stageKey === current.stageKey) return
  void run(
    () => moveLeadCard(api, current.id, { stageKey, revision: current.revision }),
    `Movido para ${funnelStageName(cfg.value, stageKey)}.`,
  )
}

function startEdit(key: string): void {
  if (editing.value[key] !== undefined) return
  editing.value = { ...editing.value, [key]: card.value?.fields?.[key]?.value || '' }
}

async function saveEdits(): Promise<void> {
  const current = card.value
  if (!current || !hasEdits.value) return
  const ok = await run(
    () =>
      setLeadCardFields(api, current.id, {
        fields: pendingEdits.value,
        revision: current.revision,
      }),
    'Dados salvos. A IA não sobrescreve o que você editou.',
  )
  if (ok) editing.value = {}
}

function addNote(text: string): void {
  const current = card.value
  if (current) void run(() => addLeadCardNote(api, current.id, text), 'Nota salva.')
}

function restart(): void {
  const current = card.value
  if (!current) return
  if (current.status === 'open' && !window.confirm('Encerrar este card e começar o funil do zero?'))
    return
  void run(
    () => startLeadCard(api, { conversationId: current.conversationId, agentId: current.agentId }),
    'Funil reiniciado na primeira etapa.',
  )
}

function openChat(): void {
  const current = card.value
  if (!current) return
  if (inInbox.value) emit('close')
  else void navigateTo({ path: '/omnichannel', query: { conversation: current.conversationId } })
}

watch(() => props.cardId, load, { immediate: true })
</script>

<template>
  <OmniEntityDrawer
    v-model="open"
    mode="center"
    :title="card?.contactName || card?.contactPhone || 'Lead'"
    :subtitle="card?.contactPhone || ''"
  >
    <template #header-extra>
      <UDropdownMenu
        v-if="card"
        :items="[
          [
            { label: 'Abrir conversa', icon: 'i-lucide-message-circle', onSelect: openChat },
            {
              label: card.status === 'open' ? 'Reiniciar funil' : 'Iniciar de novo',
              icon: 'i-lucide-rotate-ccw',
              onSelect: restart,
            },
          ],
        ]"
      >
        <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-ellipsis" />
      </UDropdownMenu>
    </template>

    <div v-if="card" class="lead">
      <aside class="lead__panel">
        <div class="lead__head">
          <div class="lead__tags">
            <span>{{ card.source === 'ai' ? 'Criado pela IA' : 'Criado manualmente' }}</span>
            <span v-if="card.manualAt" title="A IA não muda a etapa depois de uma ação manual">
              controle manual
            </span>
            <span v-if="card.status !== 'open'">
              {{ card.status === 'won' ? 'ganho' : 'perdido' }}
            </span>
          </div>
          <UDropdownMenu :items="stageItems" :content="{ align: 'start' }">
            <button type="button" class="lead__stage" :disabled="busy">
              <span>{{ funnelStageName(cfg, card.stageKey) }}</span>
              <UIcon name="i-lucide-chevron-down" />
            </button>
          </UDropdownMenu>
          <div class="lead__progress" aria-hidden="true">
            <span
              v-for="(stage, index) in openStages"
              :key="stage.key"
              :style="{
                background:
                  card.status === 'open' && index <= currentIndex
                    ? funnelStageColor(cfg, stage.key)
                    : card.status === 'won'
                      ? funnelStageColor(cfg, card.stageKey)
                      : 'rgb(255 255 255 / 0.15)',
              }"
            ></span>
          </div>
        </div>

        <dl class="lead__rows">
          <div>
            <dt>Na etapa há</dt>
            <dd>{{ sinceLabel(card.stageEnteredAt) }}</dd>
          </div>
          <div v-if="card.aiReason">
            <dt>Motivo da IA</dt>
            <dd>{{ card.aiReason }}</dd>
          </div>
          <div v-if="card.outcomeNote">
            <dt>Encerramento</dt>
            <dd>{{ card.outcomeNote }}</dd>
          </div>
        </dl>

        <span class="lead__section">Dados do lead</span>
        <dl class="lead__rows">
          <div
            v-for="field in fieldRows"
            :key="field.key"
            class="lead__field"
            @click="startEdit(field.key)"
          >
            <dt :title="field.stageName">
              {{ field.label }}
              <em v-if="field.required">*</em>
            </dt>
            <dd>
              <input
                v-if="editing[field.key] !== undefined"
                v-model="editing[field.key]"
                maxlength="500"
                :aria-label="field.label"
                @keydown.enter="saveEdits"
              />
              <template v-else>
                <span :class="{ lead__empty: !field.value }" :title="field.value?.evidence || ''">
                  {{ field.value?.value || '…' }}
                </span>
                <small v-if="field.value">
                  {{ field.value.source === 'user' ? 'humano' : 'IA' }}
                </small>
              </template>
            </dd>
          </div>
        </dl>
        <div v-if="hasEdits || Object.keys(editing).length" class="lead__save">
          <button type="button" class="is-primary" :disabled="busy || !hasEdits" @click="saveEdits">
            Salvar
          </button>
          <button type="button" @click="editing = {}">Cancelar</button>
        </div>
      </aside>

      <OmniLeadFeed
        :events="detail?.events || []"
        :messages="messages"
        :config="cfg"
        :contact-name="card.contactName"
        :busy="busy"
        @note="addNote"
      />
    </div>
  </OmniEntityDrawer>
</template>

<style scoped>
.lead {
  display: grid;
  grid-template-columns: minmax(16rem, 0.85fr) minmax(0, 1.15fr);
  height: calc(min(840px, 100vh - 2rem) - 8.5rem);
  min-height: 24rem;
  overflow: hidden;
  border: 1px solid rgb(var(--border) / 0.6);
  border-radius: 0.6rem;
}
.lead__panel {
  display: grid;
  align-content: start;
  gap: 0.6rem;
  min-height: 0;
  overflow-y: auto;
  padding-bottom: 0.8rem;
  background: rgb(var(--surface));
}
.lead__head {
  display: grid;
  gap: 0.5rem;
  padding: 0.85rem 1rem;
  background: #213443;
  color: #fff;
}
.lead__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 0.3rem;
}
.lead__tags span {
  padding: 0.05rem 0.45rem;
  border: 1px solid rgb(255 255 255 / 0.3);
  border-radius: 0.3rem;
  color: rgb(255 255 255 / 0.75);
  font-size: 0.68rem;
  text-transform: uppercase;
}
.lead__stage {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: #fff;
  font-size: 0.95rem;
  font-weight: 700;
  cursor: pointer;
}
.lead__progress {
  display: flex;
  gap: 2px;
  height: 4px;
}
.lead__progress span {
  flex: 1;
  border-radius: 2px;
}
.lead__section {
  padding: 0.3rem 1rem 0;
  color: rgb(var(--muted));
  font-size: 0.7rem;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}
.lead__rows {
  display: grid;
  gap: 0.1rem;
  margin: 0;
  padding: 0 1rem;
}
.lead__rows > div {
  display: grid;
  grid-template-columns: 8rem minmax(0, 1fr);
  gap: 0.5rem;
  align-items: baseline;
  padding: 0.3rem 0;
  font-size: 0.84rem;
}
.lead__rows dt {
  color: rgb(var(--muted));
}
.lead__rows dt em {
  color: rgb(var(--warning));
}
.lead__rows dd {
  display: flex;
  align-items: baseline;
  gap: 0.35rem;
  min-width: 0;
  margin: 0;
  color: rgb(var(--text));
  overflow-wrap: anywhere;
}
.lead__rows dd small {
  color: rgb(var(--muted));
  font-size: 0.66rem;
}
.lead__field {
  border-radius: 0.3rem;
  cursor: text;
}
.lead__field:hover dd span {
  border-bottom: 1px dashed rgb(var(--muted));
}
.lead__empty {
  color: rgb(var(--muted));
}
.lead__field input {
  width: 100%;
  padding: 0.2rem 0.4rem;
  border: 1px solid rgb(var(--primary) / 0.5);
  border-radius: 0.3rem;
  background: rgb(var(--surface));
  color: rgb(var(--text));
  font-size: 0.84rem;
}
.lead__save {
  display: flex;
  gap: 0.4rem;
  padding: 0.3rem 1rem 0;
}
.lead__save button {
  padding: 0.3rem 0.8rem;
  border: 1px solid rgb(var(--border));
  border-radius: 0.4rem;
  background: transparent;
  color: rgb(var(--text));
  font-size: 0.8rem;
  cursor: pointer;
}
.lead__save .is-primary {
  border-color: rgb(var(--primary));
  background: rgb(var(--primary));
  color: #fff;
}
.lead__save button:disabled {
  opacity: 0.5;
}
@media (max-width: 720px) {
  .lead {
    grid-template-columns: 1fr;
    height: auto;
  }
}
</style>
