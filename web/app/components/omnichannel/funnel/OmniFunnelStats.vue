<script setup lang="ts">
import { computed } from 'vue'
import { funnelConversionRate, hoursLabel, type FunnelStats } from '~/domain/omnichannel/funnel'

// Metricas do funil no periodo (L7). So leitura: tudo vem agregado do Go, ja filtrado
// pelos numeros que o usuario enxerga.
const props = defineProps<{ stats: FunnelStats | null; loading?: boolean }>()

const conversion = computed(() => funnelConversionRate(props.stats))
const tiles = computed(() => {
  const s = props.stats
  if (!s) return []
  return [
    { label: `Novos em ${s.periodDays} dias`, value: String(s.createdInPeriod) },
    { label: 'Ganhos', value: String(s.wonInPeriod), tone: 'won' },
    { label: 'Perdidos', value: String(s.lostInPeriod), tone: 'lost' },
    { label: 'Conversão', value: conversion.value === null ? '—' : `${conversion.value}%` },
    { label: 'Tempo até encerrar', value: hoursLabel(s.avgHoursToClose) },
    {
      label: 'Movimentos IA · humano · sistema',
      value: `${s.movesByAi} · ${s.movesByUser} · ${s.movesBySystem}`,
    },
    {
      label: 'IA bloqueada pelo manual',
      value: String(s.aiRejected),
      hint: 'Vezes em que a IA tentou mudar a etapa depois de um atendente mexer no card.',
    },
  ]
})
</script>

<template>
  <div class="funnel-stats" :aria-busy="loading">
    <div
      v-for="tile in tiles"
      :key="tile.label"
      class="funnel-stats__tile"
      :class="tile.tone ? `is-${tile.tone}` : ''"
      :title="tile.hint || ''"
    >
      <strong>{{ tile.value }}</strong>
      <span>{{ tile.label }}</span>
    </div>
    <p v-if="!stats && !loading" class="funnel-stats__empty">Sem métricas ainda.</p>
  </div>
</template>

<style scoped>
.funnel-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(9.5rem, 1fr));
  gap: 0.5rem;
}
.funnel-stats__tile {
  display: grid;
  gap: 0.1rem;
  padding: 0.55rem 0.7rem;
  border: 1px solid rgb(var(--border) / 0.55);
  border-radius: var(--radius-sm);
  background: rgb(var(--surface) / 0.7);
}
.funnel-stats__tile strong {
  color: rgb(var(--text));
  font-size: 1.05rem;
  font-variant-numeric: tabular-nums;
}
.funnel-stats__tile span,
.funnel-stats__empty {
  margin: 0;
  color: rgb(var(--muted));
  font-size: 0.7rem;
}
.funnel-stats__tile.is-won strong {
  color: rgb(var(--success));
}
.funnel-stats__tile.is-lost strong {
  color: rgb(var(--danger));
}
</style>
