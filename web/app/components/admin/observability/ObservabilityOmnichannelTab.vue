<script setup lang="ts">
import AppSegmentedFilter from '~/components/ui/AppSegmentedFilter.vue'
import ObservabilityState from '~/components/admin/observability/ObservabilityState.vue'
import { useObsQuery } from '~/composables/useObservability'
import type { ObsOmnichannel, ObsOmniSeriesPoint } from '~/types/observabilityOmnichannel'
import { formatInt, formatMs } from '~/utils/observability/format'
import { formatAge, formatBytes } from '~/utils/observability/health'

// Saude do omnichannel: realtime por usuario, IA, WhatsApp e trafego do modulo.
// Fonte: amostra de 60 s do coletor do modulo (obs.system_samples source='omnichannel').
const HOURS = [
  { value: '1', label: '1 h' },
  { value: '6', label: '6 h' },
  { value: '24', label: '24 h' },
  { value: '72', label: '3 dias' },
]
const hours = ref('6')
const { data, loading, error, reload } = useObsQuery<ObsOmnichannel>('/omnichannel', () => ({
  hours: hours.value,
}))

const latest = computed(() => data.value?.latest || null)
const rt = computed(() => latest.value?.realtime || {})
const ai = computed(() => latest.value?.health?.ai || {})
const wa = computed(() => latest.value?.health?.whatsapp || {})
const outbox = computed(() => latest.value?.health?.outbox || {})
const http = computed(() => latest.value?.http || {})
const series = computed(() => data.value?.series || [])

const windowBytes = computed(() => series.value.reduce((sum, p) => sum + (p.bytes || 0), 0))
const windowFrames = computed(() => series.value.reduce((sum, p) => sum + (p.frames || 0), 0))
const windowDropped = computed(() => series.value.reduce((sum, p) => sum + (p.dropped || 0), 0))
const peakConnections = computed(() =>
  series.value.reduce((max, p) => Math.max(max, p.connections || 0), 0),
)

const aiBand = computed(() => {
  const value = ai.value
  if ((value.runsError15m || 0) > 0 && (value.runsOk15m || 0) === 0) return 'bad'
  if ((value.unanswered || 0) > 0 || (value.dispatchStuck || 0) > 0) return 'warn'
  return 'good'
})
const waBand = computed(() =>
  (wa.value.disconnected || 0) > 0 ? 'bad' : (wa.value.unknown || 0) > 0 ? 'warn' : 'good',
)
const stale = computed(() => {
  const at = data.value?.latestAt
  return !at || Date.now() - new Date(at).getTime() > 5 * 60_000
})

// Linha simples (SVG) de uma metrica da serie; sem biblioteca de grafico.
function sparkline(points: ObsOmniSeriesPoint[], key: keyof ObsOmniSeriesPoint): string {
  if (points.length < 2) return ''
  const values = points.map((p) => Number(p[key]) || 0)
  const max = Math.max(...values, 1)
  const step = 300 / (values.length - 1)
  return values
    .map((v, i) => `${(i * step).toFixed(1)},${(38 - (v / max) * 36).toFixed(1)}`)
    .join(' ')
}
const SPARKS: { key: keyof ObsOmniSeriesPoint; label: string; format: (v: number) => string }[] = [
  { key: 'connections', label: 'Conexões abertas', format: formatInt },
  { key: 'bytes', label: 'Bytes enviados pelo realtime', format: formatBytes },
  { key: 'avgLatencyMs', label: 'Latência média do fan-out', format: formatMs },
  { key: 'aiErrors15m', label: 'Falhas da IA (15 min)', format: formatInt },
  { key: 'unanswered', label: 'Clientes esperando a IA', format: formatInt },
  { key: 'disconnected', label: 'Números desconectados', format: formatInt },
]
function lastValue(key: keyof ObsOmniSeriesPoint): number {
  const last = series.value[series.value.length - 1]
  return last ? Number(last[key]) || 0 : 0
}
</script>

<template>
  <div class="obs-stack">
    <div class="obs-toolbar">
      <AppSegmentedFilter v-model="hours" :options="HOURS" aria-label="Janela" />
      <UButton
        label="Atualizar"
        icon="i-lucide-refresh-cw"
        size="sm"
        color="neutral"
        variant="soft"
        :loading="loading"
        @click="reload"
      />
    </div>

    <ObservabilityState
      :loading="loading"
      :error="error"
      :empty="!data || !data.latest"
      empty-title="Ainda não há amostras do omnichannel."
      empty-hint="A API grava uma amostra do módulo a cada 60 s."
      @retry="reload"
    >
      <div v-if="data && latest" class="obs-stack">
        <p v-if="stale" class="obs-hint obs-text--bad">
          Última amostra {{ formatAge(data.latestAt) }}: o monitor do omnichannel parece parado.
        </p>
        <p v-if="latest.healthError" class="obs-hint obs-text--warn">
          Falha ao ler a saúde no banco: {{ latest.healthError }}
        </p>

        <div class="obs-cards">
          <div class="obs-card">
            <span class="obs-card__label">IA do atendimento</span>
            <strong :class="['obs-card__value', `obs-text--${aiBand}`]">
              {{ aiBand === 'bad' ? 'Fora do ar' : aiBand === 'warn' ? 'Atenção' : 'Normal' }}
            </strong>
            <span class="obs-muted">
              {{ formatInt(ai.runsOk15m) }} ok / {{ formatInt(ai.runsError15m) }} falhas em 15 min ·
              último ok {{ ai.lastOkAt ? formatAge(ai.lastOkAt) : 'nunca' }}
            </span>
          </div>
          <div class="obs-card">
            <span class="obs-card__label">WhatsApp</span>
            <strong :class="['obs-card__value', `obs-text--${waBand}`]">
              {{ formatInt(wa.connected) }} de {{ formatInt(wa.instances) }} conectados
            </strong>
            <span class="obs-muted">
              {{ formatInt(wa.usersOnDisconnected) }} usuários com acesso a número desconectado
            </span>
          </div>
          <div class="obs-card">
            <span class="obs-card__label">Tempo real agora</span>
            <strong class="obs-card__value">{{ formatInt(rt.connections) }} conexões</strong>
            <span class="obs-muted">
              {{ formatInt(rt.connectedUsers) }} usuários ·
              {{ formatInt(rt.connectedAccounts) }} contas · pico
              {{ formatInt(peakConnections) }}
            </span>
          </div>
          <div class="obs-card">
            <span class="obs-card__label">Consumo do realtime na janela</span>
            <strong class="obs-card__value">{{ formatBytes(windowBytes) }}</strong>
            <span :class="['obs-muted', windowDropped > 0 ? 'obs-text--warn' : '']">
              {{ formatInt(windowFrames) }} eventos · {{ formatInt(windowDropped) }} descartados
            </span>
          </div>
          <div class="obs-card">
            <span class="obs-card__label">API do módulo (1 h)</span>
            <strong class="obs-card__value">{{ formatInt(http.calls1h) }} chamadas</strong>
            <span :class="['obs-muted', (http.errors5xx1h || 0) > 0 ? 'obs-text--bad' : '']">
              média {{ formatMs(http.avgMs1h) }} · {{ formatInt(http.errors5xx1h) }} 5xx ·
              {{ formatInt(http.queries1h) }} consultas
            </span>
          </div>
          <div class="obs-card">
            <span class="obs-card__label">Fila da IA</span>
            <strong
              :class="[
                'obs-card__value',
                (ai.dispatchStuck || 0) + (outbox.pendingLate || 0) > 0 ? 'obs-text--bad' : '',
              ]"
            >
              {{ formatInt((ai.dispatchStuck || 0) + (outbox.pendingLate || 0)) }} parados
            </strong>
            <span class="obs-muted">
              {{ formatInt(ai.dispatchPending) }} aguardando · {{ formatInt(outbox.dead1h) }} jobs
              mortos em 1 h
            </span>
          </div>
        </div>

        <section v-if="series.length > 1" class="obs-section">
          <h3 class="obs-section__title">Evolução</h3>
          <div class="obs-omni-sparks">
            <figure v-for="spark in SPARKS" :key="spark.key" class="obs-omni-spark">
              <figcaption>
                <span class="obs-muted">{{ spark.label }}</span>
                <strong>{{ spark.format(lastValue(spark.key)) }}</strong>
              </figcaption>
              <svg
                viewBox="0 0 300 40"
                preserveAspectRatio="none"
                role="img"
                :aria-label="spark.label"
              >
                <polyline
                  :points="sparkline(series, spark.key)"
                  fill="none"
                  stroke="currentColor"
                  stroke-width="1.5"
                />
              </svg>
            </figure>
          </div>
        </section>

        <section class="obs-section">
          <h3 class="obs-section__title">Números desconectados com usuários com acesso</h3>
          <p v-if="data.disconnected.length === 0" class="obs-hint">Nenhum número desconectado.</p>
          <div v-else class="obs-tablewrap">
            <table class="obs-table">
              <thead>
                <tr>
                  <th>Conta</th>
                  <th>Número</th>
                  <th>Desde</th>
                  <th class="obs-num">Usuários com acesso</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="d in data.disconnected" :key="d.instanceId">
                  <td>{{ d.accountName || d.accountId }}</td>
                  <td>{{ d.instanceName || d.instanceId }}</td>
                  <td class="obs-muted">{{ formatAge(d.since) }}</td>
                  <td class="obs-num">{{ formatInt(d.usersWithAccess) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section class="obs-section">
          <h3 class="obs-section__title">Consumo por usuário</h3>
          <p class="obs-hint">
            Tempo real: eventos entregues pelo websocket. API: todas as chamadas REST do módulo
            omnichannel (contagem exata, por hora). Soma da janela, maiores consumidores primeiro.
          </p>
          <p v-if="data.users.length === 0" class="obs-hint">Nenhum consumo na janela.</p>
          <div v-else class="obs-tablewrap">
            <table class="obs-table">
              <thead>
                <tr>
                  <th>Usuário</th>
                  <th>Conta</th>
                  <th class="obs-num">Eventos (tempo real)</th>
                  <th class="obs-num">Bytes (tempo real)</th>
                  <th class="obs-num">Chamadas (API)</th>
                  <th class="obs-num">Bytes (API)</th>
                  <th class="obs-num">Tempo médio (API)</th>
                  <th class="obs-num">Consultas (API)</th>
                  <th class="obs-num">Erros (API)</th>
                  <th class="obs-num">Descartados</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="u in data.users" :key="`${u.accountId}:${u.userId}`">
                  <td>{{ u.userName || u.userId }}</td>
                  <td>{{ u.accountName || u.accountId }}</td>
                  <td class="obs-num">{{ formatInt(u.frames) }}</td>
                  <td class="obs-num">{{ formatBytes(u.bytes) }}</td>
                  <td class="obs-num">{{ formatInt(u.restCalls) }}</td>
                  <td class="obs-num">{{ formatBytes(u.restBytes) }}</td>
                  <td class="obs-num">{{ formatMs(u.restAvgMs) }}</td>
                  <td class="obs-num">{{ formatInt(u.restQueries) }}</td>
                  <td :class="['obs-num', u.restErrors > 0 ? 'obs-text--warn' : '']">
                    {{ formatInt(u.restErrors) }}
                  </td>
                  <td :class="['obs-num', u.dropped > 0 ? 'obs-text--warn' : '']">
                    {{ formatInt(u.dropped) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section class="obs-section">
          <h3 class="obs-section__title">Detalhes da última amostra</h3>
          <ul class="obs-list">
            <li>
              Realtime: fila {{ formatInt(rt.queueDepth) }} · latência média
              {{ formatMs(rt.avgLatencyMs) }} · máx. {{ formatMs(rt.maxLatencyMs) }} ·
              {{ formatInt(rt.projectionErrors) }} falhas de projeção ·
              {{ formatInt(rt.queueFull) }} mudanças com fila cheia
            </li>
            <li>
              IA: {{ formatInt(ai.runs15m) }} execuções em 15 min · latência média
              {{ formatMs(ai.avgLatencyMs15m) }} · {{ formatInt(ai.tokens15m) }} tokens · US$
              {{ (ai.costUsd15m || 0).toFixed(4) }} · {{ formatInt(ai.accountsAiActive1h) }} contas
              usando IA na última hora
            </li>
            <li>
              Clientes esperando a IA há mais de 5 min:
              <strong :class="(ai.unanswered || 0) > 0 ? 'obs-text--bad' : ''">
                {{ formatInt(ai.unanswered) }}
              </strong>
            </li>
            <li>
              Webhooks do provider (1 h): {{ formatInt(http.webhooks1h) }} ·
              {{ formatInt(http.webhook5xx1h) }} com erro
            </li>
            <li v-if="http.heaviestRoute">
              Rota mais pesada:
              <span class="obs-mono">{{ http.heaviestRoute }}</span>
              · {{ formatInt(http.heaviestCalls) }} chamadas · média
              {{ formatMs(http.heaviestAvgMs) }}
            </li>
            <li class="obs-muted">Amostra {{ formatAge(data.latestAt) }}</li>
          </ul>
        </section>
      </div>
    </ObservabilityState>
  </div>
</template>

<style scoped>
.obs-omni-sparks {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 12px;
}
.obs-omni-spark {
  margin: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.obs-omni-spark figcaption {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}
.obs-omni-spark svg {
  width: 100%;
  height: 40px;
  color: var(--ui-primary);
}
</style>
