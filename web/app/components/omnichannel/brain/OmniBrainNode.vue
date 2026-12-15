<script setup lang="ts">
import { computed } from 'vue'
import {
  BRAIN_KIND_LABEL,
  type BrainExit,
  type BrainLiveStatus,
  type BrainNode,
} from '~/domain/omnichannel/brain'

// Cartao de um passo do cerebro. O status ao vivo e as saidas vem prontos do Go; o cartao
// so desenha. presentation esconde o que e tecnico (alerta de codigo).
const props = defineProps<{
  node: BrainNode
  exits: BrainExit[]
  live?: BrainLiveStatus
  showLive: boolean
  presentation: boolean
  selected: boolean
  dimmed: boolean
}>()
const emit = defineEmits<{
  select: [id: string]
  focus: [id: string]
}>()

const KIND_ICON: Record<BrainNode['kind'], string> = {
  start: 'i-lucide-message-circle',
  step: 'i-lucide-circle-dot',
  decision: 'i-lucide-git-fork',
  prompt: 'i-lucide-scroll-text',
  tool: 'i-lucide-wrench',
  outcome: 'i-lucide-flag',
}
const NODE_ICON: Record<string, string> = {
  rag: 'i-lucide-book-open',
  media_analyze: 'i-lucide-audio-lines',
  rollout: 'i-lucide-sliders-horizontal',
  send_reply: 'i-lucide-send',
  handoff: 'i-lucide-user-round',
  human_fallback: 'i-lucide-shield-check',
  routing: 'i-lucide-list-ordered',
}

const icon = computed(() => NODE_ICON[props.node.id] || KIND_ICON[props.node.kind])
const visibleLive = computed(() => (props.showLive ? props.live : undefined))
</script>

<template>
  <article
    class="brain-node"
    :class="[
      `brain-node--${node.kind}`,
      visibleLive ? `is-live-${visibleLive.state}` : '',
      { 'is-selected': selected, 'is-dimmed': dimmed },
    ]"
    :data-node="node.id"
  >
    <button type="button" class="brain-node__body" @click="emit('select', node.id)">
      <span class="brain-node__kind">
        <UIcon :name="icon" class="brain-node__icon" />
        {{ BRAIN_KIND_LABEL[node.kind] }}
      </span>
      <strong class="brain-node__title">{{ node.title }}</strong>
      <span class="brain-node__summary">{{ node.summary }}</span>
      <span v-if="visibleLive" class="brain-node__live">
        <span class="brain-node__dot" aria-hidden="true"></span>
        {{ visibleLive.text }}
      </span>
      <span v-if="node.caution && !presentation" class="brain-node__caution">
        <UIcon name="i-lucide-triangle-alert" />
        {{ node.caution }}
      </span>
    </button>
    <ul v-if="exits.length" class="brain-node__exits">
      <li v-for="exit in exits" :key="`${exit.edge.to}-${exit.edge.label}`">
        <button
          type="button"
          class="brain-exit"
          :class="`brain-exit--${exit.edge.tone}`"
          :title="`Ir para ${exit.target.title}`"
          @click="emit('focus', exit.target.id)"
        >
          <span v-if="exit.edge.label" class="brain-exit__label">{{ exit.edge.label }}</span>
          <UIcon name="i-lucide-arrow-right" class="brain-exit__arrow" />
          <span class="brain-exit__target">{{ exit.target.title }}</span>
        </button>
      </li>
    </ul>
  </article>
</template>

<style scoped>
.brain-node {
  --node-accent: var(--border);
  display: flex;
  flex-direction: column;
  width: 15.5rem;
  border: 1px solid rgb(var(--border) / 0.7);
  border-top: 3px solid rgb(var(--node-accent));
  border-radius: 0.8rem;
  background: rgb(var(--surface));
  box-shadow: 0 1px 2px rgb(var(--text) / 0.05);
  transition:
    opacity 0.2s ease,
    box-shadow 0.2s ease,
    transform 0.2s ease;
}
.brain-node--start {
  --node-accent: var(--accent-info);
}
.brain-node--decision {
  --node-accent: var(--warning);
}
.brain-node--prompt {
  --node-accent: var(--primary);
  background: linear-gradient(160deg, rgb(var(--primary) / 0.08), rgb(var(--surface)) 60%);
}
.brain-node--tool {
  --node-accent: var(--accent-success);
}
.brain-node--outcome {
  --node-accent: var(--muted);
  background: rgb(var(--surface-2) / 0.6);
}
.brain-node.is-selected {
  box-shadow: 0 0 0 2px rgb(var(--primary) / 0.65);
}
.brain-node.is-dimmed {
  opacity: 0.35;
}
.brain-node__body {
  display: flex;
  flex-direction: column;
  gap: 0.3rem;
  padding: 0.7rem 0.8rem 0.65rem;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}
.brain-node__kind {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  color: rgb(var(--node-accent));
  font-size: 0.66rem;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.brain-node--outcome .brain-node__kind {
  color: rgb(var(--muted));
}
.brain-node__icon {
  width: 0.9rem;
  height: 0.9rem;
}
.brain-node__title {
  color: rgb(var(--text));
  font-size: 0.9rem;
  line-height: 1.25;
}
.brain-node__summary {
  color: rgb(var(--muted));
  font-size: 0.76rem;
  line-height: 1.4;
}
.brain-node__live {
  display: flex;
  align-items: flex-start;
  gap: 0.4rem;
  margin-top: 0.15rem;
  padding: 0.35rem 0.45rem;
  border-radius: 0.5rem;
  background: rgb(var(--surface-2) / 0.8);
  color: rgb(var(--text));
  font-size: 0.72rem;
  line-height: 1.35;
}
.brain-node__dot {
  flex: 0 0 auto;
  width: 0.5rem;
  height: 0.5rem;
  margin-top: 0.28rem;
  border-radius: 50%;
  background: rgb(var(--muted));
}
.is-live-on .brain-node__dot {
  background: rgb(var(--success));
}
.is-live-warn .brain-node__dot {
  background: rgb(var(--warning));
}
.is-live-info .brain-node__dot {
  background: rgb(var(--accent-info));
}
.is-live-off .brain-node__live {
  color: rgb(var(--muted));
}
.brain-node__caution {
  display: flex;
  gap: 0.35rem;
  padding: 0.35rem 0.45rem;
  border-radius: 0.5rem;
  background: rgb(var(--warning) / 0.12);
  color: rgb(var(--text));
  font-size: 0.7rem;
  line-height: 1.35;
}
.brain-node__exits {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  margin: 0;
  padding: 0 0.6rem 0.6rem;
  list-style: none;
}
.brain-exit {
  --exit-color: var(--muted);
  display: flex;
  align-items: center;
  gap: 0.3rem;
  width: 100%;
  padding: 0.25rem 0.45rem;
  border: 1px solid rgb(var(--exit-color) / 0.35);
  border-radius: 0.45rem;
  background: rgb(var(--exit-color) / 0.08);
  color: rgb(var(--text));
  font-size: 0.68rem;
  text-align: left;
  cursor: pointer;
}
.brain-exit:hover {
  background: rgb(var(--exit-color) / 0.16);
}
.brain-exit--human {
  --exit-color: var(--warning);
}
.brain-exit--yes {
  --exit-color: var(--success);
}
.brain-exit--flow,
.brain-exit--parallel {
  --exit-color: var(--primary);
}
.brain-exit__label {
  color: rgb(var(--muted));
}
.brain-exit__arrow {
  flex: 0 0 auto;
  width: 0.75rem;
  height: 0.75rem;
  color: rgb(var(--exit-color));
}
.brain-exit__target {
  font-weight: 600;
}
@media (prefers-reduced-motion: reduce) {
  .brain-node {
    transition: none;
  }
}
</style>
