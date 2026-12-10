<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import OmniLeadCardModal from '~/components/omnichannel/funnel/OmniLeadCardModal.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  fetchConversationLeadCard,
  fetchFunnels,
  startLeadCard,
} from '~/domain/omnichannel/funnel-api'
import {
  funnelStageColor,
  funnelStageName,
  type FunnelAgentRef,
  type LeadCard,
} from '~/domain/omnichannel/funnel'

// Etapa do funil do contato no cabecalho da conversa. Clique abre o card do lead ali mesmo;
// sem card, oferece iniciar o funil (manual sempre prevalece sobre a IA). Sem funil ativo ou
// sem acesso: nao aparece.
const props = defineProps<{ conversationId: string; refreshKey?: string }>()

const auth = useAuthStore()
const ui = useUiStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

const card = ref<LeadCard | null>(null)
const funnels = ref<FunnelAgentRef[]>([])
const available = ref(false)
const busy = ref(false)
const openCardId = ref<string | null>(null)
let requestSeq = 0

const funnel = computed(
  () => funnels.value.find((item) => item.agentId === card.value?.agentId) || null,
)
const label = computed(() => {
  if (!card.value) return ''
  const stage = funnelStageName(funnel.value?.config, card.value.stageKey)
  if (card.value.status === 'open') return stage
  return `${stage} · ${card.value.status === 'won' ? 'ganho' : 'encerrado'}`
})
const color = computed(() =>
  card.value ? funnelStageColor(funnel.value?.config, card.value.stageKey) : '',
)
const startItems = computed(() => [
  funnels.value.map((item) => ({
    label: `Iniciar no funil ${item.name}`,
    icon: 'i-lucide-play',
    onSelect: () => void start(item.agentId),
  })),
])

async function load(): Promise<void> {
  const seq = ++requestSeq
  try {
    if (!funnels.value.length) funnels.value = await fetchFunnels(api)
    if (!funnels.value.length) {
      available.value = false
      return
    }
    const next = await fetchConversationLeadCard(api, props.conversationId)
    if (seq !== requestSeq) return
    card.value = next
    available.value = true
  } catch {
    if (seq !== requestSeq) return
    card.value = null
    available.value = false
  }
}

async function start(agentId: string): Promise<void> {
  if (busy.value) return
  busy.value = true
  try {
    const detail = await startLeadCard(api, { conversationId: props.conversationId, agentId })
    card.value = detail.card
    ui.success('Lead colocado na primeira etapa do funil.')
  } catch (error) {
    ui.error(getApiErrorMessage(error, 'Não foi possível iniciar o funil.'))
  } finally {
    busy.value = false
  }
}

watch(
  () => props.conversationId,
  () => {
    card.value = null
    openCardId.value = null
    void load()
  },
  { immediate: true },
)
watch(
  () => props.refreshKey,
  () => void load(),
)
</script>

<template>
  <template v-if="available">
    <button
      v-if="card"
      type="button"
      class="lead-chip"
      :style="{ '--stage-color': color }"
      :title="card.aiReason || 'Abrir o lead no funil'"
      @click="openCardId = card.id"
    >
      <span class="lead-chip__dot" aria-hidden="true" />
      <span class="lead-chip__label">{{ label }}</span>
    </button>
    <UDropdownMenu v-else :items="startItems" :content="{ side: 'bottom', align: 'end' }">
      <button type="button" class="lead-chip is-empty" :disabled="busy">
        <UIcon name="i-lucide-plus" />
        <span class="lead-chip__label">Funil</span>
      </button>
    </UDropdownMenu>
    <OmniLeadCardModal :card-id="openCardId" @close="openCardId = null" @changed="load" />
  </template>
</template>

<style scoped>
.lead-chip {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  max-width: 13rem;
  min-height: 1.9rem;
  padding: 0 0.6rem;
  border: 1px solid color-mix(in srgb, var(--stage-color, rgb(var(--border))) 70%, transparent);
  border-radius: 999px;
  background: color-mix(in srgb, var(--stage-color, transparent) 22%, rgb(var(--surface)));
  color: rgb(var(--text));
  font-size: 0.74rem;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
}
.lead-chip.is-empty {
  border-style: dashed;
  border-color: rgb(var(--border));
  background: transparent;
  color: rgb(var(--muted));
}
.lead-chip__dot {
  flex: 0 0 auto;
  width: 0.55rem;
  height: 0.55rem;
  border-radius: 999px;
  background: var(--stage-color);
}
.lead-chip__label {
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
