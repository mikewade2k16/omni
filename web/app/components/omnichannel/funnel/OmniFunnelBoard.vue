<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import OmnichannelModuleTabs from '~/components/omnichannel/OmnichannelModuleTabs.vue'
import AppSearchInput from '~/components/ui/AppSearchInput.vue'
import OmniFunnelDropBar from '~/components/omnichannel/funnel/OmniFunnelDropBar.vue'
import OmniFunnelLeadTile from '~/components/omnichannel/funnel/OmniFunnelLeadTile.vue'
import OmniFunnelList from '~/components/omnichannel/funnel/OmniFunnelList.vue'
import OmniFunnelSetupModal from '~/components/omnichannel/funnel/OmniFunnelSetupModal.vue'
import OmniFunnelStats from '~/components/omnichannel/funnel/OmniFunnelStats.vue'
import OmniLeadCardModal from '~/components/omnichannel/funnel/OmniLeadCardModal.vue'
import { useFunnelSetup } from '~/composables/omnichannel/useFunnelSetup'
import { useOmnichannelPulse } from '~/composables/omnichannel/useOmnichannelPulse'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import { useCoreAccountStore } from '../../../../layers/core/stores/account'
import {
  fetchFunnelBoard,
  fetchFunnelStats,
  fetchFunnels,
  moveLeadCard,
} from '~/domain/omnichannel/funnel-api'
import {
  funnelColumns,
  funnelStageColor,
  type FunnelAgentRef,
  type FunnelBoard,
  type FunnelStats,
  type LeadBoardStatus,
  type LeadCard,
} from '~/domain/omnichannel/funnel'

// Funil de leads em quadro: barra superior (funil, visao, filtro, busca, configurar),
// colunas por etapa e, ao arrastar, a faixa de encerramento (ganho/perdidos) no rodape.
// O banco decide: mover manda a revision; 409 recarrega. Nada aqui envia mensagem.
// active=false quando o board fica escondido atras do inbox (mesma pagina): pausa o poll e
// recarrega em silencio ao voltar, para refletir o que mudou pelo chat.
const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })

const auth = useAuthStore()
const ui = useUiStore()
const accountStore = useCoreAccountStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

const funnels = ref<FunnelAgentRef[]>([])
const agentId = ref('')
const status = ref<LeadBoardStatus>('open')
const view = ref<'board' | 'list'>('board')
const search = ref('')
const board = ref<FunnelBoard | null>(null)
const stats = ref<FunnelStats | null>(null)
const showStats = ref(false)
const loading = ref(false)
const loaded = ref(false)
const loadError = ref('')
const openCardId = ref<string | null>(null)
const dragging = ref<LeadCard | null>(null)
const dropTarget = ref('')
let poll: ReturnType<typeof setInterval> | null = null
let pulseTimer: ReturnType<typeof setTimeout> | null = null
const pulse = useOmnichannelPulse()

const setup = useFunnelSetup(async () => {
  await loadFunnels()
  if (setup.agentId.value) agentId.value = setup.agentId.value
  await loadBoard()
})

const STATUS_LABEL: Record<LeadBoardStatus, string> = {
  open: 'Em andamento',
  closed: 'Encerrados',
  all: 'Todos',
}
const current = computed(() => funnels.value.find((item) => item.agentId === agentId.value))
const cfg = computed(() => board.value?.funnel.config || current.value?.config)
const columns = computed(() => funnelColumns(cfg.value, board.value?.cards || [], status.value))
const total = computed(() => board.value?.cards.length || 0)
const funnelMenu = computed(() => [
  funnels.value.map((item) => ({
    label: item.name,
    icon: item.agentId === agentId.value ? 'i-lucide-check' : 'i-lucide-kanban',
    onSelect: () => (agentId.value = item.agentId),
  })),
  ...(setup.canEdit.value
    ? [
        setup.agents.value
          .filter((agent) => !funnels.value.some((item) => item.agentId === agent.id))
          .map((agent) => ({
            label: `Criar funil para ${agent.name}`,
            icon: 'i-lucide-plus',
            onSelect: () => setup.edit(agent.id),
          })),
      ]
    : []),
])
const statusMenu = computed(() => [
  (Object.keys(STATUS_LABEL) as LeadBoardStatus[]).map((key) => ({
    label: STATUS_LABEL[key],
    icon: status.value === key ? 'i-lucide-check' : undefined,
    onSelect: () => (status.value = key),
  })),
])
const moreMenu = computed(() => [
  [
    ...(setup.canEdit.value && agentId.value
      ? [
          {
            label: 'Configurar funil',
            icon: 'i-lucide-settings-2',
            onSelect: () => setup.edit(agentId.value),
          },
        ]
      : []),
    {
      label: showStats.value ? 'Esconder métricas' : 'Ver métricas',
      icon: 'i-lucide-chart-column',
      onSelect: () => (showStats.value = !showStats.value),
    },
    { label: 'Atualizar', icon: 'i-lucide-refresh-cw', onSelect: () => void reloadAll() },
  ],
])

async function loadFunnels(): Promise<void> {
  try {
    funnels.value = await fetchFunnels(api)
    if (!funnels.value.some((item) => item.agentId === agentId.value)) {
      agentId.value = funnels.value[0]?.agentId || ''
    }
    loadError.value = ''
  } catch (error) {
    funnels.value = []
    loadError.value = getApiErrorMessage(error, 'Não foi possível carregar os funis.')
  }
}

async function loadBoard(silent = false): Promise<void> {
  if (!agentId.value) {
    board.value = null
    return
  }
  if (!silent) loading.value = true
  try {
    const [nextBoard, nextStats] = await Promise.all([
      fetchFunnelBoard(api, agentId.value, { status: status.value, search: search.value }),
      fetchFunnelStats(api, agentId.value, 30),
    ])
    board.value = nextBoard
    stats.value = nextStats
  } catch (error) {
    if (!silent) loadError.value = getApiErrorMessage(error, 'Não foi possível carregar o funil.')
  } finally {
    loading.value = false
  }
}

async function reloadAll(): Promise<void> {
  await Promise.all([loadFunnels(), setup.loadAgents()])
  await loadBoard()
  loaded.value = true
}

function onDragStart(card: LeadCard, event: DragEvent): void {
  dragging.value = card
  event.dataTransfer?.setData('text/plain', card.id)
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}

function onDragEnd(): void {
  dragging.value = null
  dropTarget.value = ''
}

async function onDrop(stageKey: string): Promise<void> {
  const card = dragging.value
  onDragEnd()
  if (!card || stageKey === '__fora__' || card.stageKey === stageKey) return
  const before = card.stageKey
  card.stageKey = stageKey
  try {
    await moveLeadCard(api, card.id, { stageKey, revision: card.revision })
  } catch (error) {
    card.stageKey = before
    ui.error(getApiErrorMessage(error, 'Não foi possível mover o lead.'))
  }
  await loadBoard(true)
}

watch([agentId, status], () => void loadBoard())
watch(
  () => props.active,
  (active, was) => {
    if (active && was === false) void loadBoard(true)
  },
)
let searchTimer: ReturnType<typeof setTimeout> | null = null
watch(search, () => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => void loadBoard(true), 300)
})
watch(
  () => accountStore.activeAccountId,
  () => {
    openCardId.value = null
    void reloadAll()
  },
)
// Tempo real: cada evento do socket do inbox (mensagem da IA, nome aprendido, card movido)
// relê o quadro em silencio, juntando rajadas. O poll de 30 s fica como rede de seguranca.
watch(pulse, () => {
  if (pulseTimer) clearTimeout(pulseTimer)
  pulseTimer = setTimeout(() => {
    if (props.active && !dragging.value && !openCardId.value) void loadBoard(true)
  }, 1200)
})
onMounted(() => {
  void reloadAll()
  poll = setInterval(() => {
    if (
      props.active &&
      document.visibilityState === 'visible' &&
      !dragging.value &&
      !openCardId.value
    ) {
      void loadBoard(true)
    }
  }, 30_000)
})
onBeforeUnmount(() => {
  if (poll) clearInterval(poll)
  if (pulseTimer) clearTimeout(pulseTimer)
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<template>
  <section class="fboard">
    <header class="fboard__bar">
      <OmnichannelModuleTabs />
      <!-- Mesma geometria do cabecalho do inbox: abas fixas a esquerda, ferramentas num cartao. -->
      <div class="fboard__tools">
        <UDropdownMenu v-if="funnels.length || setup.agents.value.length" :items="funnelMenu">
          <button type="button" class="fboard__title">
            {{ current?.name || 'Funil' }}
            <UIcon name="i-lucide-chevron-down" />
          </button>
        </UDropdownMenu>
        <div v-if="agentId" class="fboard__views" role="group" aria-label="Visualização">
          <button
            type="button"
            :class="{ 'is-on': view === 'board' }"
            title="Quadro"
            @click="view = 'board'"
          >
            <UIcon name="i-lucide-kanban" />
          </button>
          <button
            type="button"
            :class="{ 'is-on': view === 'list' }"
            title="Lista"
            @click="view = 'list'"
          >
            <UIcon name="i-lucide-list" />
          </button>
        </div>
        <div v-if="agentId" class="fboard__search">
          <UDropdownMenu :items="statusMenu">
            <button type="button" class="fboard__chip">{{ STATUS_LABEL[status] }}</button>
          </UDropdownMenu>
          <AppSearchInput
            v-model="search"
            placeholder="Buscar nome ou telefone"
            class="fboard__search-input"
          />
        </div>
        <span v-if="agentId" class="fboard__total">{{ total }} leads</span>
        <UDropdownMenu v-if="agentId" :items="moreMenu" :content="{ align: 'end' }">
          <UButton
            color="neutral"
            variant="ghost"
            icon="i-lucide-ellipsis"
            aria-label="Mais opções"
          />
        </UDropdownMenu>
        <UButton
          v-if="setup.canEdit.value && agentId"
          color="primary"
          icon="i-lucide-settings-2"
          @click="setup.edit(agentId)"
        >
          Configurar funil
        </UButton>
      </div>
    </header>

    <p v-if="loadError" class="fboard__error" role="alert">{{ loadError }}</p>
    <OmniFunnelStats v-if="showStats && agentId" :stats="stats" :loading="loading" />

    <div v-if="loaded && !funnels.length" class="fboard__empty">
      <UIcon name="i-lucide-kanban" class="fboard__empty-icon" />
      <strong>Nenhum funil ainda</strong>
      <template v-if="setup.canEdit.value && setup.agents.value.length">
        <span>Escolha a IA que vai conduzir as conversas por etapas:</span>
        <div class="fboard__empty-actions">
          <UButton
            v-for="agent in setup.agents.value"
            :key="agent.id"
            color="primary"
            variant="soft"
            icon="i-lucide-plus"
            @click="setup.edit(agent.id)"
          >
            Criar funil para {{ agent.name }}
          </UButton>
        </div>
      </template>
      <span v-else-if="setup.canEdit.value">
        Configure um agente de IA em Conversas → Configurar antes de criar o funil.
      </span>
      <span v-else>Peça a um administrador para criar o funil de atendimento.</span>
    </div>

    <OmniFunnelList
      v-else-if="view === 'list'"
      :cards="board?.cards || []"
      :config="cfg"
      @open="openCardId = $event"
    />

    <div v-else-if="agentId" class="fboard__columns">
      <section
        v-for="column in columns"
        :key="column.stage.key"
        class="fcol"
        :class="{ 'is-drop': dropTarget === column.stage.key }"
        :style="{ '--stage-color': funnelStageColor(cfg, column.stage.key) }"
        @dragover.prevent="dropTarget = column.stage.key"
        @drop.prevent="onDrop(column.stage.key)"
      >
        <header class="fcol__head" :title="column.stage.goal">
          <strong>{{ column.stage.name }}</strong>
          <span>{{ column.cards.length }} {{ column.cards.length === 1 ? 'lead' : 'leads' }}</span>
        </header>
        <ul class="fcol__cards">
          <OmniFunnelLeadTile
            v-for="card in column.cards"
            :key="card.id"
            :card="card"
            :config="cfg"
            :dragging="dragging?.id === card.id"
            @dragstart="onDragStart(card, $event)"
            @dragend="onDragEnd"
            @open="openCardId = card.id"
          />
        </ul>
      </section>
    </div>

    <OmniFunnelDropBar
      :visible="Boolean(dragging && dragging.status === 'open')"
      :config="cfg"
      @drop="onDrop"
    />

    <OmniLeadCardModal
      :card-id="openCardId"
      @close="openCardId = null"
      @changed="loadBoard(true)"
    />
    <OmniFunnelSetupModal
      :open="setup.open.value"
      :config="setup.config.value"
      :agent-name="setup.agentName.value"
      :saved-keys="setup.savedKeys.value"
      :saving="setup.saving.value"
      @close="setup.open.value = false"
      @save="setup.save"
    />
  </section>
</template>

<style scoped>
.fboard {
  position: relative;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 0.8rem;
  height: 100%;
  min-height: 0;
  padding: 0.35rem 1rem 0;
}
/* Igual a .omnichannel-workspace-header: as abas nao mudam de lugar ao trocar de visao. */
.fboard__bar {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-height: 2.5rem;
}
.fboard__tools {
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
.fboard__title {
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
.fboard__title:hover {
  background: rgb(var(--surface-2));
}
.fboard__views {
  display: flex;
  gap: 0.1rem;
}
.fboard__views button {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border: 0;
  border-radius: 0.4rem;
  background: transparent;
  color: rgb(var(--muted));
  cursor: pointer;
}
.fboard__views button.is-on {
  color: rgb(var(--primary));
  background: rgb(var(--primary) / 0.1);
}
.fboard__search {
  display: flex;
  flex: 1 1 16rem;
  align-items: center;
  gap: 0.4rem;
  min-width: 12rem;
  padding: 0.2rem 0.3rem;
  border-left: 1px solid rgb(var(--border) / 0.6);
}
.fboard__chip {
  padding: 0.2rem 0.55rem;
  border: 0;
  border-radius: 0.3rem;
  background: rgb(var(--success) / 0.18);
  color: rgb(var(--success));
  font-size: 0.8rem;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
}
.fboard__search-input {
  flex: 1;
  min-width: 0;
}
.fboard__total {
  color: rgb(var(--muted));
  font-size: 0.82rem;
  white-space: nowrap;
}
.fboard__error {
  margin: 0;
  color: rgb(var(--danger));
}
.fboard__empty {
  display: grid;
  justify-items: center;
  gap: 0.5rem;
  margin: 3rem auto;
  max-width: 32rem;
  color: rgb(var(--text));
  text-align: center;
}
.fboard__empty span {
  color: rgb(var(--muted));
  font-size: 0.85rem;
}
.fboard__empty-icon {
  width: 2.5rem;
  height: 2.5rem;
  color: rgb(var(--primary));
}
.fboard__empty-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.5rem;
}
.fboard__columns {
  display: flex;
  flex: 1;
  gap: 0.75rem;
  min-height: 0;
  padding-bottom: 0.8rem;
  overflow-x: auto;
}
.fcol {
  display: flex;
  flex: 0 0 17.5rem;
  flex-direction: column;
  min-height: 0;
  border-radius: 0.4rem;
  transition: background 0.15s ease;
}
.fcol.is-drop {
  background: color-mix(in srgb, var(--stage-color) 14%, transparent);
}
.fcol__head {
  display: grid;
  gap: 0.1rem;
  padding: 0.5rem 0.4rem 0.55rem;
  border-bottom: 2px solid var(--stage-color);
  text-align: center;
}
.fcol__head strong {
  color: rgb(var(--text));
  font-size: 0.78rem;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.fcol__head span {
  color: rgb(var(--muted));
  font-size: 0.76rem;
}
.fcol__cards {
  display: grid;
  flex: 1;
  align-content: start;
  gap: 0.45rem;
  margin: 0;
  padding: 0.55rem 0.15rem 2rem;
  overflow-y: auto;
  list-style: none;
}
@media (prefers-reduced-motion: reduce) {
  .fcol {
    transition: none;
  }
}
</style>
