<script setup lang="ts">
import type { OmniFunnelConfig } from '~/domain/omnichannel/config-types'
import {
  funnelFieldLabel,
  funnelStageColor,
  funnelStageName,
  shortDate,
  type LeadCard,
} from '~/domain/omnichannel/funnel'

// Visao em lista do funil (tabela): mesma fonte do board, para varrer muitos leads.
const props = defineProps<{ cards: LeadCard[]; config?: OmniFunnelConfig }>()
const emit = defineEmits<{ open: [cardId: string] }>()

function fieldsText(card: LeadCard): string {
  return Object.entries(card.fields || {})
    .filter(([, item]) => item.value)
    .map(([key, item]) => `${funnelFieldLabel(props.config, key)}: ${item.value}`)
    .join(' · ')
}
</script>

<template>
  <div class="flist">
    <table>
      <thead>
        <tr>
          <th>Lead</th>
          <th>Etapa</th>
          <th>Dados</th>
          <th>Última mensagem</th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="card in cards"
          :key="card.id"
          tabindex="0"
          @click="emit('open', card.id)"
          @keydown.enter="emit('open', card.id)"
        >
          <td>
            <strong>{{ card.contactName || card.contactPhone }}</strong>
            <span>{{ card.contactPhone }}</span>
          </td>
          <td>
            <span
              class="flist__stage"
              :style="{ background: funnelStageColor(config, card.stageKey) }"
            >
              {{ funnelStageName(config, card.stageKey) }}
            </span>
          </td>
          <td class="flist__fields">{{ fieldsText(card) || '—' }}</td>
          <td>{{ shortDate(card.lastMessageAt || card.updatedAt) }}</td>
        </tr>
        <tr v-if="!cards.length">
          <td colspan="4" class="flist__empty">Nenhum lead neste filtro.</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.flist {
  min-height: 0;
  overflow: auto;
  border: 1px solid rgb(var(--border) / 0.6);
  border-radius: 0.5rem;
  background: rgb(var(--surface));
}
table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.82rem;
}
th {
  position: sticky;
  top: 0;
  padding: 0.55rem 0.8rem;
  border-bottom: 1px solid rgb(var(--border) / 0.7);
  background: rgb(var(--surface));
  color: rgb(var(--muted));
  font-size: 0.7rem;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-align: left;
  text-transform: uppercase;
}
td {
  padding: 0.55rem 0.8rem;
  border-bottom: 1px solid rgb(var(--border) / 0.35);
  color: rgb(var(--text));
  vertical-align: top;
}
td:first-child {
  display: grid;
}
td:first-child strong {
  color: rgb(var(--primary));
  font-weight: 500;
}
td:first-child span {
  color: rgb(var(--muted));
  font-size: 0.72rem;
}
tbody tr {
  cursor: pointer;
}
tbody tr:hover,
tbody tr:focus-visible {
  outline: none;
  background: rgb(var(--surface-2) / 0.6);
}
.flist__stage {
  padding: 0.1rem 0.45rem;
  border-radius: 0.3rem;
  color: #1f2430;
  font-size: 0.74rem;
  font-weight: 600;
  white-space: nowrap;
}
.flist__fields {
  max-width: 28rem;
  color: rgb(var(--muted));
}
.flist__empty {
  color: rgb(var(--muted));
  text-align: center;
}
</style>
