<script setup lang="ts">
import { computed } from 'vue'
import type { OmniFunnelConfig } from '~/domain/omnichannel/config-types'
import {
  funnelFieldLabel,
  initials,
  missingRequiredFields,
  shortDate,
  type LeadCard,
} from '~/domain/omnichannel/funnel'

// Card compacto do board: nome + data, dados ja descobertos e, no rodape, o que falta
// (equivalente ao "sem tarefas" do Kommo, aqui orientado ao que a IA ainda precisa saber).
const props = defineProps<{ card: LeadCard; config?: OmniFunnelConfig; dragging?: boolean }>()
const emit = defineEmits<{ open: []; dragstart: [event: DragEvent]; dragend: [] }>()

const name = computed(() => props.card.contactName || props.card.contactPhone || 'Sem nome')
const chips = computed(() =>
  Object.entries(props.card.fields || {})
    .filter(([, item]) => item.value)
    .slice(0, 3)
    .map(([key, item]) => `${funnelFieldLabel(props.config, key)}: ${item.value}`),
)
const missing = computed(() => missingRequiredFields(props.config, props.card))
</script>

<template>
  <li
    class="tile"
    :class="{ 'is-dragging': dragging }"
    draggable="true"
    tabindex="0"
    @dragstart="emit('dragstart', $event)"
    @dragend="emit('dragend')"
    @click="emit('open')"
    @keydown.enter="emit('open')"
  >
    <span class="tile__avatar" aria-hidden="true">{{ initials(name) }}</span>
    <div class="tile__body">
      <div class="tile__top">
        <span class="tile__phone">{{ card.contactPhone }}</span>
        <span class="tile__date">{{ shortDate(card.lastMessageAt || card.updatedAt) }}</span>
      </div>
      <strong class="tile__name">{{ name }}</strong>
      <ul v-if="chips.length" class="tile__chips">
        <li v-for="chip in chips" :key="chip">{{ chip }}</li>
      </ul>
      <div class="tile__foot">
        <span v-if="card.manualAt" class="tile__manual" title="Um atendente assumiu este card">
          manual
        </span>
        <span v-else-if="card.lastAiAt" class="tile__ai" title="A IA está conduzindo">IA</span>
        <span v-if="missing.length" class="tile__missing">Falta {{ missing.join(', ') }}</span>
        <span v-else-if="card.status === 'open'" class="tile__ok">Dados completos</span>
      </div>
    </div>
  </li>
</template>

<style scoped>
.tile {
  display: flex;
  gap: 0.55rem;
  padding: 0.55rem 0.6rem;
  border: 1px solid rgb(var(--border) / 0.7);
  border-radius: 0.3rem;
  background: rgb(var(--surface));
  cursor: pointer;
  transition: box-shadow 0.12s ease;
}
.tile:hover,
.tile:focus-visible {
  outline: none;
  box-shadow: 0 2px 10px rgb(0 0 0 / 0.1);
}
.tile.is-dragging {
  opacity: 0.4;
}
.tile__avatar {
  display: grid;
  flex: 0 0 2rem;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border-radius: 999px;
  background: rgb(var(--surface-2));
  color: rgb(var(--muted));
  font-size: 0.72rem;
  font-weight: 700;
}
.tile__body {
  display: grid;
  flex: 1;
  gap: 0.15rem;
  min-width: 0;
}
.tile__top {
  display: flex;
  justify-content: space-between;
  gap: 0.4rem;
  color: rgb(var(--text));
  font-size: 0.72rem;
}
.tile__date {
  flex: 0 0 auto;
  color: rgb(var(--muted));
}
.tile__phone {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tile__name {
  overflow: hidden;
  color: rgb(var(--primary));
  font-size: 0.88rem;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tile__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.2rem;
  margin: 0.1rem 0 0;
  padding: 0;
  list-style: none;
}
.tile__chips li {
  max-width: 100%;
  overflow: hidden;
  padding: 0 0.35rem;
  border-radius: 0.25rem;
  background: rgb(var(--surface-2));
  color: rgb(var(--text));
  font-size: 0.68rem;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tile__foot {
  display: flex;
  justify-content: flex-end;
  gap: 0.35rem;
  font-size: 0.7rem;
}
.tile__foot > :first-child:not(.tile__missing):not(.tile__ok) {
  margin-right: auto;
}
.tile__manual,
.tile__ai {
  padding: 0 0.3rem;
  border-radius: 0.25rem;
  font-weight: 700;
}
.tile__manual {
  background: rgb(var(--warning) / 0.15);
  color: rgb(var(--warning));
}
.tile__ai {
  background: rgb(var(--primary) / 0.12);
  color: rgb(var(--primary));
}
.tile__missing {
  color: rgb(var(--warning));
}
.tile__ok {
  color: rgb(var(--success));
}
@media (prefers-reduced-motion: reduce) {
  .tile {
    transition: none;
  }
}
</style>
