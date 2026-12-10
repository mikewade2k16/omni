<script setup lang="ts">
import CardapioAnalyticsChart from '~/components/cardapio/analytics/CardapioAnalyticsChart.vue'
import type { ObsStatus } from '~/types/observability-status'
import { statusInsights } from '~/utils/observability/insights'

const primaryColor = ref('currentColor')
const dangerColor = ref('currentColor')
onMounted(() => {
  const styles = getComputedStyle(document.documentElement)
  primaryColor.value = `rgb(${styles.getPropertyValue('--primary').trim()})`
  dangerColor.value = `rgb(${styles.getPropertyValue('--danger').trim()})`
})
const props = defineProps<{ data: ObsStatus; now: number }>()
const insights = computed(() => statusInsights(props.data, props.now))
const diagnostic = (tab: string) => ({
  path: '/manage/observabilidade-diagnostico',
  query: { tab },
})
const format = (value: number) => value.toLocaleString('pt-BR', { maximumFractionDigits: 0 })
const memoryMax = computed(() => Math.max(1, ...insights.value.memory.map((c) => c.mb)))
const traffic = computed(() => [
  { name: 'Requisições registradas', type: 'column', data: insights.value.calls },
  { name: 'Falhas 5xx nos registros (%)', type: 'line', data: insights.value.rates },
])
const latency = computed(() => [{ name: 'p95 por hora (ms)', data: insights.value.latency }])
</script>

<template>
  <div class="obs-stack">
    <p v-if="data.trendError" class="obs-hint obs-text--warn">{{ data.trendError }}</p>
    <div class="obs-insights-grid">
      <section class="obs-section">
        <div class="obs-section__head">
          <h3 class="obs-section__title">Uso e falhas do Omni</h3>
          <UButton :to="diagnostic('errors')" label="Investigar falhas" variant="link" size="xs" />
        </div>
        <div class="obs-insight-number">
          <strong>{{ insights.measuredHours ? format(insights.total) : '—' }}</strong>
          <span>requisições registradas nas 24 horas fechadas</span>
        </div>
        <p class="obs-hint">
          {{
            insights.comparison === null
              ? 'Sem cobertura completa para comparar com o dia anterior.'
              : `${insights.comparison >= 0 ? '+' : ''}${insights.comparison.toFixed(1)}% nos registros em relação às 24h anteriores.`
          }}
          · {{ format(insights.errors) }} respostas 5xx.
        </p>
        <CardapioAnalyticsChart
          v-if="insights.measuredHours"
          type="line"
          :height="240"
          :categories="insights.labels"
          :series="traffic"
          :options="{
            colors: [primaryColor, dangerColor],
            stroke: { width: [0, 2], curve: 'straight' },
            yaxis: [
              { title: { text: 'Requisições' }, min: 0 },
              { opposite: true, min: 0, max: 100, title: { text: '5xx (%)' } },
            ],
            plotOptions: { bar: { columnWidth: '65%' } },
          }"
        />
        <p v-else class="obs-state">
          Ainda não há tráfego real registrado nessa janela. Nenhuma curva foi estimada.
        </p>
      </section>
      <section class="obs-section">
        <div class="obs-section__head">
          <h3 class="obs-section__title">A resposta ficou mais lenta?</h3>
          <UButton
            :to="diagnostic('endpoints')"
            label="Investigar rotas"
            variant="link"
            size="xs"
          />
        </div>
        <div class="obs-insight-number">
          <strong>{{ insights.worstMs === null ? '—' : `${format(insights.worstMs)} ms` }}</strong>
          <span>maior p95 horário</span>
        </div>
        <p class="obs-hint">
          {{
            insights.slowHours
              ? `${insights.slowHours} hora(s) acima da referência configurada.`
              : insights.measuredHours
                ? 'Nenhum horário medido acima da referência configurada.'
                : 'Sem medição de latência no período.'
          }}
          p95: 95% das respostas daquela hora ficaram abaixo desse tempo.
        </p>
        <CardapioAnalyticsChart
          v-if="insights.measuredHours"
          type="line"
          :height="240"
          :categories="insights.labels"
          :series="latency"
          :options="{
            stroke: { curve: 'straight', width: 2 },
            annotations: {
              yaxis: [
                {
                  y: insights.limit,
                  borderColor: dangerColor,
                  label: { text: `Referência: ${insights.limit} ms` },
                },
              ],
            },
            yaxis: { min: 0, title: { text: 'Tempo (ms)' } },
          }"
        />
        <p v-else class="obs-state">A análise aparece quando houver requisições medidas.</p>
      </section>
    </div>
    <p class="obs-hint">
      Fonte: tráfego real registrado pela API do Omni, não visitantes dos sites. Janela com
      {{ insights.measuredHours }} de 24 horas contendo registros. Lacunas não significam zero
      tráfego nem disponibilidade; horário de Aracaju.
      {{
        data.trendEnd
          ? `Fechamento: ${new Date(data.trendEnd).toLocaleString('pt-BR', { timeZone: 'America/Maceio' })}.`
          : ''
      }}
    </p>
    <div class="obs-insights-grid">
      <section class="obs-section">
        <div class="obs-section__head">
          <h3 class="obs-section__title">O que fazer agora</h3>
          <UButton
            :to="diagnostic('incidents')"
            label="Todos os incidentes"
            variant="link"
            size="xs"
          />
        </div>
        <article v-for="action in insights.actions" :key="action.title" class="obs-insight-action">
          <span :class="['obs-band', `obs-band--${action.urgency === 'high' ? 'bad' : 'warn'}`]">
            {{ action.urgency === 'high' ? 'Prioridade' : 'Acompanhar' }}
          </span>
          <strong>{{ action.title }}</strong>
          <p>{{ action.why }}</p>
          <p>
            <b>Ação:</b>
            {{ action.action }}
          </p>
          <UButton
            :to="diagnostic(action.tab)"
            label="Abrir diagnóstico"
            size="xs"
            color="neutral"
            variant="soft"
          />
        </article>
        <p v-if="!insights.actions.length" class="obs-hint">
          {{
            insights.measuredHours
              ? 'Essas medições não indicam necessidade de intervenção. Confira também os incidentes em aberto e as verificações dos sites.'
              : 'Sem histórico suficiente para recomendar uma intervenção com segurança.'
          }}
        </p>
      </section>
      <section class="obs-section">
        <div class="obs-section__head">
          <h3 class="obs-section__title">Capacidade da infraestrutura monitorada</h3>
          <UButton :to="diagnostic('system')" label="Ver recursos" variant="link" size="xs" />
        </div>
        <div v-for="disk in insights.disks" :key="disk.path" class="obs-resource">
          <div>
            <strong>Disco {{ disk.path }}</strong>
            <span>{{ disk.usedPct.toFixed(1) }}% ocupado</span>
          </div>
          <meter :value="disk.usedPct" min="0" max="100" low="85" high="95" optimum="0">
            {{ disk.usedPct }}%
          </meter>
        </div>
        <h4 class="obs-section__title">Quem mais usa memória agora</h4>
        <div v-for="item in insights.memory" :key="item.name" class="obs-resource">
          <div>
            <span>{{ item.name }}</span>
            <strong>{{ format(item.mb) }} MiB</strong>
          </div>
          <div class="obs-resource-track">
            <span :style="{ width: `${(item.mb / memoryMax) * 100}%` }"></span>
          </div>
        </div>
        <p v-if="!insights.memory.length && !insights.disks.length" class="obs-hint">
          Sem amostras recentes de recursos. Não é possível avaliar capacidade agora.
        </p>
        <p class="obs-hint">
          Memória é um ranking de consumo, não previsão de falta de RAM. As medidas pertencem ao
          host observado pelo agente; não confirmam a capacidade de outra VPS.
        </p>
      </section>
    </div>
  </div>
</template>

<style>
.obs-insights-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
}
.obs-insight-number {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 0.6rem;
}
.obs-insight-number strong {
  font-size: 1.8rem;
  font-variant-numeric: tabular-nums;
}
.obs-insight-number span {
  font-size: 0.8rem;
  color: rgb(var(--muted));
}
.obs-insight-action {
  display: grid;
  gap: 0.45rem;
  justify-items: start;
  padding: 0.85rem 0;
  border-top: 1px solid rgb(var(--border));
  font-size: 0.85rem;
}
.obs-insight-action p {
  margin: 0;
  color: rgb(var(--muted));
}
.obs-resource {
  display: grid;
  gap: 0.35rem;
  font-size: 0.8rem;
  padding: 0.35rem 0;
}
.obs-resource > div:first-child {
  display: flex;
  justify-content: space-between;
  gap: 0.6rem;
  overflow-wrap: anywhere;
}
.obs-resource meter {
  width: 100%;
  height: 0.9rem;
}
.obs-resource-track {
  height: 0.45rem;
  border-radius: 1rem;
  background: rgb(var(--surface-2));
}
.obs-resource-track span {
  display: block;
  height: 100%;
  background: rgb(var(--primary));
  border-radius: inherit;
}
@media (max-width: 900px) {
  .obs-insights-grid {
    grid-template-columns: 1fr;
  }
}
</style>
