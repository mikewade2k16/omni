<script setup lang="ts">
import { computed } from 'vue'
import {
  BRAIN_KIND_LABEL,
  BRAIN_LIVE_LABEL,
  type BrainEdge,
  type BrainLiveStatus,
  type BrainMap,
  type BrainNode,
} from '~/domain/omnichannel/brain'

// Painel lateral do passo selecionado: o que faz, de onde chega, para onde vai e, fora do
// modo apresentacao, a regra tecnica e as funcoes do codigo que a implementam.
const props = defineProps<{
  node: BrainNode
  map: BrainMap
  live?: BrainLiveStatus
  showLive: boolean
  presentation: boolean
}>()
const emit = defineEmits<{
  (event: 'close'): void
  (event: 'focus', id: string): void
}>()

const byId = computed(() => new Map(props.map.nodes.map((node) => [node.id, node])))

function linked(edges: BrainEdge[], side: 'from' | 'to') {
  return edges
    .map((edge) => ({ edge, node: byId.value.get(edge[side]) }))
    .filter((item): item is { edge: BrainEdge; node: BrainNode } => Boolean(item.node))
}

const incoming = computed(() =>
  linked(
    props.map.edges.filter((edge) => edge.to === props.node.id),
    'from',
  ),
)
const outgoing = computed(() =>
  linked(
    props.map.edges.filter((edge) => edge.from === props.node.id),
    'to',
  ),
)
const lane = computed(() => props.map.lanes.find((item) => item.id === props.node.lane))
</script>

<template>
  <aside class="brain-detail" aria-label="Detalhe do passo">
    <header class="brain-detail__head">
      <div>
        <span class="brain-detail__eyebrow">
          {{ lane?.title }} · {{ BRAIN_KIND_LABEL[node.kind] }}
        </span>
        <h2 class="brain-detail__title">{{ node.title }}</h2>
      </div>
      <button type="button" class="brain-detail__close" title="Fechar" @click="emit('close')">
        <UIcon name="i-lucide-x" />
      </button>
    </header>

    <p class="brain-detail__summary">{{ node.summary }}</p>

    <section v-if="showLive && live" class="brain-detail__block">
      <h3>Nesta conta</h3>
      <p class="brain-detail__live" :class="`is-${live.state}`">
        <strong>{{ BRAIN_LIVE_LABEL[live.state] }}</strong>
        {{ live.text }}
      </p>
    </section>

    <section v-if="!presentation && node.detail" class="brain-detail__block">
      <h3>Regra no código</h3>
      <p>{{ node.detail }}</p>
    </section>

    <section v-if="!presentation && node.caution" class="brain-detail__block">
      <h3>Atenção</h3>
      <p class="brain-detail__caution">{{ node.caution }}</p>
    </section>

    <section v-if="outgoing.length" class="brain-detail__block">
      <h3>Segue para</h3>
      <ul class="brain-detail__links">
        <li v-for="item in outgoing" :key="`out-${item.node.id}-${item.edge.label}`">
          <button
            type="button"
            :class="`tone-${item.edge.tone}`"
            @click="emit('focus', item.node.id)"
          >
            <span v-if="item.edge.label" class="brain-detail__when">{{ item.edge.label }}</span>
            <span>{{ item.node.title }}</span>
          </button>
        </li>
      </ul>
    </section>

    <section v-if="incoming.length" class="brain-detail__block">
      <h3>Chega de</h3>
      <ul class="brain-detail__links">
        <li v-for="item in incoming" :key="`in-${item.node.id}-${item.edge.label}`">
          <button
            type="button"
            :class="`tone-${item.edge.tone}`"
            @click="emit('focus', item.node.id)"
          >
            <span>{{ item.node.title }}</span>
            <span v-if="item.edge.label" class="brain-detail__when">{{ item.edge.label }}</span>
          </button>
        </li>
      </ul>
    </section>

    <section v-if="!presentation && node.code?.length" class="brain-detail__block">
      <h3>Onde está no código</h3>
      <ul class="brain-detail__code">
        <li v-for="code in node.code" :key="`${code.file}-${code.symbol}`">
          <code>{{ code.symbol }}</code>
          <span>back/internal/modules/omnichannel/{{ code.file }}</span>
        </li>
      </ul>
    </section>
  </aside>
</template>

<style scoped>
.brain-detail {
  display: flex;
  flex-direction: column;
  gap: 0.9rem;
  width: 22rem;
  max-width: 100%;
  padding: 1rem;
  overflow-y: auto;
  border: 1px solid rgb(var(--border) / 0.6);
  border-radius: 0.9rem;
  background: rgb(var(--surface));
}
.brain-detail__head {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
}
.brain-detail__eyebrow {
  color: rgb(var(--muted));
  font-size: 0.7rem;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.brain-detail__title {
  margin: 0.2rem 0 0;
  color: rgb(var(--text));
  font-size: 1.1rem;
}
.brain-detail__close {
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
.brain-detail__close:hover {
  background: rgb(var(--surface-2));
}
.brain-detail__summary {
  margin: 0;
  color: rgb(var(--text));
  font-size: 0.88rem;
  line-height: 1.5;
}
.brain-detail__block h3 {
  margin: 0 0 0.35rem;
  color: rgb(var(--muted));
  font-size: 0.7rem;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.brain-detail__block p {
  margin: 0;
  color: rgb(var(--text));
  font-size: 0.82rem;
  line-height: 1.5;
}
.brain-detail__live {
  padding: 0.5rem 0.6rem;
  border-radius: 0.55rem;
  background: rgb(var(--surface-2));
}
.brain-detail__live strong {
  display: block;
  font-size: 0.72rem;
}
.brain-detail__live.is-on strong {
  color: rgb(var(--success));
}
.brain-detail__live.is-warn strong {
  color: rgb(var(--warning));
}
.brain-detail__live.is-off strong {
  color: rgb(var(--muted));
}
.brain-detail__live.is-info strong {
  color: rgb(var(--accent-info));
}
.brain-detail__caution {
  padding: 0.5rem 0.6rem;
  border-radius: 0.55rem;
  background: rgb(var(--warning) / 0.12);
}
.brain-detail__links,
.brain-detail__code {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  margin: 0;
  padding: 0;
  list-style: none;
}
.brain-detail__links button {
  --tone: var(--muted);
  display: flex;
  flex-wrap: wrap;
  gap: 0.15rem 0.4rem;
  width: 100%;
  padding: 0.4rem 0.55rem;
  border: 1px solid rgb(var(--tone) / 0.35);
  border-left: 3px solid rgb(var(--tone));
  border-radius: 0.5rem;
  background: transparent;
  color: rgb(var(--text));
  font-size: 0.8rem;
  text-align: left;
  cursor: pointer;
}
.brain-detail__links button:hover {
  background: rgb(var(--surface-2));
}
.brain-detail__links .tone-yes {
  --tone: var(--success);
}
.brain-detail__links .tone-human {
  --tone: var(--warning);
}
.brain-detail__links .tone-flow,
.brain-detail__links .tone-parallel {
  --tone: var(--primary);
}
.brain-detail__when {
  color: rgb(var(--muted));
}
.brain-detail__code li {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
  padding: 0.4rem 0.55rem;
  border-radius: 0.5rem;
  background: rgb(var(--surface-2) / 0.7);
}
.brain-detail__code code {
  color: rgb(var(--text));
  font-size: 0.8rem;
}
.brain-detail__code span {
  color: rgb(var(--muted));
  font-size: 0.7rem;
  word-break: break-all;
}
@media (max-width: 960px) {
  .brain-detail {
    width: 100%;
  }
}
</style>
