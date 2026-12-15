<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import OmnichannelModuleTabs from '~/components/omnichannel/OmnichannelModuleTabs.vue'
import OmniBrainDetail from '~/components/omnichannel/brain/OmniBrainDetail.vue'
import OmniBrainNode from '~/components/omnichannel/brain/OmniBrainNode.vue'
import { useAuthStore } from '~/stores/auth'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import { useCoreAccountStore } from '../../../../layers/core/stores/account'
import { fetchBrain, layoutBrain, type BrainView } from '~/domain/omnichannel/brain'

// Cerebro do atendimento: fluxograma do que o codigo faz com cada mensagem, pintado com a
// configuracao real da conta. O grafo e o status vem do Go; aqui so desenhamos.
// highlight (opcional) destaca um caminho percorrido, para mostrar uma conversa real.
const props = withDefaults(defineProps<{ active?: boolean; highlight?: string[] }>(), {
  active: true,
  highlight: () => [],
})

const auth = useAuthStore()
const accountStore = useCoreAccountStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

const view = ref<BrainView | null>(null)
const agentId = ref('')
const loading = ref(false)
const loadError = ref('')
const selectedId = ref('')
const showLive = ref(true)
const presentation = ref(false)
const boardRef = ref<HTMLElement | null>(null)

const lanes = computed(() => (view.value ? layoutBrain(view.value.map) : []))
const highlightSet = computed(() => new Set(props.highlight))
const selectedNode = computed(() =>
  view.value?.map.nodes.find((node) => node.id === selectedId.value),
)
const agents = computed(() => view.value?.agents || [])
const currentAgent = computed(() => agents.value.find((agent) => agent.id === view.value?.agentId))
const agentMenu = computed(() => [
  agents.value.map((agent) => ({
    label: agent.name,
    icon: agent.id === view.value?.agentId ? 'i-lucide-check' : 'i-lucide-bot',
    onSelect: () => (agentId.value = agent.id),
  })),
])
const updatedAt = computed(() =>
  view.value
    ? new Date(view.value.generatedAt).toLocaleTimeString('pt-BR', {
        hour: '2-digit',
        minute: '2-digit',
      })
    : '',
)

async function load(): Promise<void> {
  loading.value = true
  loadError.value = ''
  try {
    view.value = await fetchBrain(api, agentId.value)
  } catch (cause) {
    loadError.value = getApiErrorMessage(cause, 'Não foi possível carregar o cérebro.')
  } finally {
    loading.value = false
  }
}

function liveFor(key?: string) {
  return key ? view.value?.live[key] : undefined
}

function isDimmed(id: string): boolean {
  return highlightSet.value.size > 0 && !highlightSet.value.has(id)
}

async function focusNode(id: string): Promise<void> {
  selectedId.value = id
  await nextTick()
  const el = boardRef.value?.querySelector(`[data-node="${id}"]`)
  el?.scrollIntoView({ behavior: 'smooth', block: 'center', inline: 'center' })
}

watch(agentId, () => void load())
watch(
  () => accountStore.activeAccountId,
  () => {
    agentId.value = ''
    selectedId.value = ''
    if (props.active) void load()
  },
)
watch(
  () => props.active,
  (value) => {
    if (value) void load()
  },
  { immediate: true },
)
</script>

<template>
  <section class="brain" :class="{ 'is-presentation': presentation }">
    <header class="brain__bar">
      <OmnichannelModuleTabs />
      <div class="brain__tools">
        <UDropdownMenu v-if="agents.length > 1" :items="agentMenu">
          <button type="button" class="brain__title">
            {{ currentAgent?.name || 'Agente' }}
            <UIcon name="i-lucide-chevron-down" />
          </button>
        </UDropdownMenu>
        <span v-else-if="currentAgent" class="brain__title">{{ currentAgent.name }}</span>
        <div class="brain__toggles" role="group" aria-label="Exibição">
          <button
            type="button"
            :class="{ 'is-on': showLive }"
            :aria-pressed="showLive"
            @click="showLive = !showLive"
          >
            <UIcon name="i-lucide-activity" />
            Status da conta
          </button>
          <button
            type="button"
            :class="{ 'is-on': presentation }"
            :aria-pressed="presentation"
            @click="presentation = !presentation"
          >
            <UIcon name="i-lucide-presentation" />
            Apresentação
          </button>
        </div>
        <span v-if="updatedAt" class="brain__updated">Atualizado às {{ updatedAt }}</span>
        <button
          type="button"
          class="brain__refresh"
          title="Atualizar"
          :disabled="loading"
          @click="load"
        >
          <UIcon name="i-lucide-refresh-cw" :class="{ 'is-spinning': loading }" />
        </button>
      </div>
    </header>

    <div class="brain__legend" aria-label="Legenda">
      <span class="brain__key brain__key--decision">Decisão</span>
      <span class="brain__key brain__key--prompt">Prompt (onde as instruções mudam)</span>
      <span class="brain__key brain__key--tool">Ferramenta / RAG</span>
      <span class="brain__key brain__key--outcome">Resultado</span>
      <span class="brain__key brain__key--human">Saída para humano</span>
    </div>

    <p v-if="loadError" class="brain__error">{{ loadError }}</p>
    <p v-else-if="!view && loading" class="brain__empty">Carregando o cérebro...</p>

    <div v-if="view" class="brain__body">
      <div ref="boardRef" class="brain__board">
        <section
          v-for="entry in lanes"
          :key="entry.lane.id"
          class="brain-lane"
          :class="`brain-lane--${entry.lane.id}`"
        >
          <header class="brain-lane__head">
            <h2>{{ entry.lane.title }}</h2>
            <p>{{ entry.lane.summary }}</p>
          </header>
          <div class="brain-lane__row">
            <template v-for="item in entry.nodes" :key="item.node.id">
              <OmniBrainNode
                :node="item.node"
                :exits="item.exits"
                :live="liveFor(item.node.live)"
                :show-live="showLive"
                :presentation="presentation"
                :selected="selectedId === item.node.id"
                :dimmed="isDimmed(item.node.id)"
                @select="selectedId = $event"
                @focus="focusNode"
              />
              <div
                v-if="item.next"
                class="brain-arrow"
                :class="`brain-arrow--${item.next.tone}`"
                aria-hidden="true"
              >
                <span v-if="item.next.label" class="brain-arrow__label">{{ item.next.label }}</span>
                <span class="brain-arrow__line"></span>
              </div>
              <span
                v-else-if="entry.lane.id !== 'resultado'"
                class="brain-gap"
                aria-hidden="true"
              ></span>
            </template>
          </div>
          <footer v-if="entry.continues" class="brain-lane__continues">
            <UIcon name="i-lucide-corner-down-right" />
            <span v-if="entry.continues.label">{{ entry.continues.label }}:</span>
            continua na próxima etapa
          </footer>
        </section>
      </div>
      <OmniBrainDetail
        v-if="selectedNode"
        class="brain__detail"
        :node="selectedNode"
        :map="view.map"
        :live="liveFor(selectedNode.live)"
        :show-live="showLive"
        :presentation="presentation"
        @close="selectedId = ''"
        @focus="focusNode"
      />
    </div>
  </section>
</template>

<style scoped>
.brain {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.7rem;
  min-height: 0;
}
.brain__bar {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-height: 2.5rem;
}
.brain__tools {
  display: flex;
  flex: 1 1 auto;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.6rem;
  min-width: 0;
  min-height: 2.5rem;
  padding: 0.2rem 0.5rem;
  border: 1px solid rgb(var(--border) / 0.58);
  border-radius: 0.8rem;
  background: linear-gradient(110deg, rgb(var(--surface) / 0.72), rgb(var(--surface-2) / 0.46));
}
.brain__title {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.3rem 0.4rem;
  border: 0;
  border-radius: 0.4rem;
  background: transparent;
  color: rgb(var(--text));
  font-size: 0.9rem;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
  cursor: pointer;
}
.brain__toggles {
  display: flex;
  gap: 0.2rem;
}
.brain__toggles button {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  min-height: 2rem;
  padding: 0 0.6rem;
  border: 0;
  border-radius: 0.5rem;
  background: transparent;
  color: rgb(var(--muted));
  font-size: 0.78rem;
  font-weight: 600;
  cursor: pointer;
}
.brain__toggles button.is-on {
  background: rgb(var(--primary) / 0.14);
  color: rgb(var(--primary));
}
.brain__updated {
  margin-left: auto;
  color: rgb(var(--muted));
  font-size: 0.75rem;
}
.brain__refresh {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border: 0;
  border-radius: 0.5rem;
  background: transparent;
  color: rgb(var(--muted));
  cursor: pointer;
}
.brain__refresh:hover {
  background: rgb(var(--surface-2));
}
.is-spinning {
  animation: brain-spin 1s linear infinite;
}
@keyframes brain-spin {
  to {
    transform: rotate(360deg);
  }
}
.brain__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem 1rem;
  color: rgb(var(--muted));
  font-size: 0.74rem;
}
.brain__key {
  --key: var(--muted);
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
}
.brain__key::before {
  width: 0.7rem;
  height: 0.7rem;
  border-radius: 0.2rem;
  background: rgb(var(--key));
  content: '';
}
.brain__key--decision {
  --key: var(--warning);
}
.brain__key--prompt {
  --key: var(--primary);
}
.brain__key--tool {
  --key: var(--accent-success);
}
.brain__key--human {
  --key: var(--warning);
}
.brain__key--human::before {
  border-radius: 50%;
}
.brain__error,
.brain__empty {
  margin: 0;
  padding: 1rem;
  color: rgb(var(--muted));
}
.brain__error {
  color: rgb(var(--danger));
}
.brain__body {
  display: flex;
  flex: 1;
  gap: 0.8rem;
  min-height: 0;
}
.brain__board {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.8rem;
  min-width: 0;
  padding-bottom: 1rem;
  overflow: auto;
}
.brain__detail {
  position: sticky;
  top: 0;
  align-self: flex-start;
  max-height: 100%;
}
.brain-lane {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
  padding: 0.8rem;
  border: 1px solid rgb(var(--border) / 0.45);
  border-radius: 1rem;
  background: rgb(var(--surface-2) / 0.35);
}
.brain-lane--midia {
  border-style: dashed;
}
.brain-lane__head {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0.2rem 0.7rem;
}
.brain-lane__head h2 {
  margin: 0;
  color: rgb(var(--text));
  font-size: 0.82rem;
  font-weight: 800;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.brain-lane__head p {
  margin: 0;
  color: rgb(var(--muted));
  font-size: 0.78rem;
}
.brain-lane__row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 0.6rem 0;
}
.brain-arrow {
  --arrow: var(--primary);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  align-self: stretch;
  min-width: 3.2rem;
  max-width: 5.5rem;
  padding: 0 0.3rem;
  margin-top: 2.2rem;
}
.brain-arrow--yes {
  --arrow: var(--success);
}
.brain-arrow--no {
  --arrow: var(--muted);
}
.brain-arrow__label {
  margin-bottom: 0.2rem;
  color: rgb(var(--muted));
  font-size: 0.66rem;
  line-height: 1.2;
  text-align: center;
}
.brain-arrow__line {
  position: relative;
  width: 100%;
  height: 2px;
  background: rgb(var(--arrow) / 0.7);
}
.brain-arrow__line::after {
  position: absolute;
  top: -4px;
  right: -1px;
  border-top: 5px solid transparent;
  border-bottom: 5px solid transparent;
  border-left: 7px solid rgb(var(--arrow) / 0.7);
  content: '';
}
.brain-gap {
  width: 1.2rem;
}
.brain-lane--resultado .brain-lane__row {
  gap: 0.6rem;
}
.brain-lane__continues {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  color: rgb(var(--muted));
  font-size: 0.74rem;
}
.is-presentation .brain-lane__head h2 {
  font-size: 0.95rem;
}
.is-presentation .brain-lane__head p {
  font-size: 0.86rem;
}
@media (max-width: 960px) {
  .brain__body {
    flex-direction: column;
  }
  .brain__detail {
    position: static;
  }
}
@media (prefers-reduced-motion: reduce) {
  .is-spinning {
    animation: none;
  }
}
</style>
