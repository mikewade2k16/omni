<script setup lang="ts">
import AppSearchInput from '~/components/ui/AppSearchInput.vue'
import ObservabilityState from '~/components/admin/observability/ObservabilityState.vue'
import ObservabilityAudience from '~/components/admin/observability/ObservabilityAudience.vue'
import { useObsAutoRefresh, useObsQuery } from '~/composables/useObservability'
import type { ObsStatus } from '~/types/observability-status'
import { formatAge, statusBand, STATUS_LABEL } from '~/utils/observability/health'
import { summarizeStatus } from '~/utils/observability/status'
const ObservabilityInsights = defineAsyncComponent(
  () => import('~/components/admin/observability/ObservabilityInsights.vue'),
)

const props = defineProps<{ sitesOnly?: boolean; issuesOnly?: boolean; audienceOnly?: boolean }>()
const { data, loading, error, reload } = useObsQuery<ObsStatus>('/status')
useObsAutoRefresh(
  () => void reload(),
  () => loading.value,
  20_000,
)
const now = ref(Date.now())
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  timer = setInterval(() => {
    now.value = Date.now()
  }, 1000)
})
onBeforeUnmount(() => clearInterval(timer))
const summary = computed(() =>
  data.value ? summarizeStatus(data.value, now.value, !!error.value) : null,
)
const search = ref('')
const visibleIssues = computed(() =>
  (props.issuesOnly ? (summary.value?.allIssues ?? []) : (summary.value?.issues ?? [])).filter(
    (i) => i.title.toLowerCase().includes(search.value.toLowerCase()),
  ),
)
const sites = computed(() =>
  (summary.value?.sites ?? []).filter((s) =>
    s.url.toLowerCase().includes(search.value.toLowerCase()),
  ),
)
const diagnostic = (tab: string) => ({
  path: '/manage/observabilidade-diagnostico',
  query: { tab },
})
</script>

<template>
  <ObservabilityState :loading="loading" :error="data ? '' : error" :empty="!data" @retry="reload">
    <div v-if="summary" class="obs-stack">
      <div class="obs-toolbar obs-toolbar--head">
        <span
          v-if="!props.sitesOnly && !props.issuesOnly && !props.audienceOnly"
          :class="['obs-band', `obs-band--${statusBand(summary.status)}`]"
          :title="summary.detail"
        >
          {{ STATUS_LABEL[summary.status] }}
        </span>
        <UButton
          v-if="!props.sitesOnly && !props.issuesOnly && !props.audienceOnly && summary.issueCount"
          :to="diagnostic('incidents')"
          :label="`${summary.issueCount} incidente(s) para revisar`"
          size="xs"
          color="neutral"
          variant="link"
        />
        <span class="obs-muted">
          Última consulta {{ formatAge(data?.generatedAt, now) }} · atualização automática
        </span>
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
      <p v-if="error" class="obs-hint obs-text--warn">
        Não foi possível atualizar. As informações abaixo podem estar desatualizadas.
      </p>
      <ObservabilityAudience
        v-if="props.audienceOnly && data"
        :audience="data.audience"
        :failed-refresh="!!error"
        :generated-at="data.generatedAt"
        :now="now"
        details
      />
      <template v-else-if="!props.sitesOnly">
        <div v-if="!props.issuesOnly" class="obs-summary-signals">
          <NuxtLink
            v-for="card in summary.cards"
            :key="card.label"
            :to="diagnostic(card.tab)"
            :title="card.detail"
            :class="['obs-summary-signal', `obs-text--${statusBand(card.status)}`]"
          >
            <span class="obs-card__label">{{ card.label }}</span>
            <strong>{{ card.value }}</strong>
          </NuxtLink>
        </div>
        <ObservabilityAudience
          v-if="!props.issuesOnly && data"
          :audience="data.audience"
          :failed-refresh="!!error"
          :generated-at="data.generatedAt"
          :now="now"
        />
        <ObservabilityInsights v-if="!props.issuesOnly && data" :data="data" :now="now" />
        <section v-if="props.issuesOnly" class="obs-section">
          <div class="obs-section__head">
            <h3 class="obs-section__title">O que precisa de atenção</h3>
          </div>
          <AppSearchInput v-model="search" placeholder="Buscar problema" />
          <p v-if="!visibleIssues.length" class="obs-hint">
            {{
              search
                ? 'Nenhum resultado para a busca.'
                : summary.status === 'ok'
                  ? 'Nenhum problema identificado nas verificações atuais.'
                  : 'Nenhum incidente confirmado. Acompanhe os estados indicados acima.'
            }}
          </p>
          <NuxtLink
            v-for="issue in visibleIssues"
            :key="issue.title"
            :to="diagnostic(issue.tab)"
            class="obs-summary-issue"
          >
            <UIcon name="i-lucide-circle-alert" aria-hidden="true" />
            <span>
              <strong>{{ issue.title }}</strong>
              <small>{{ issue.detail }}</small>
            </span>
            <span class="obs-hint">Investigar</span>
          </NuxtLink>
        </section>
      </template>
      <section v-else class="obs-section">
        <h2 class="obs-section__title">Disponibilidade dos sites</h2>
        <AppSearchInput v-model="search" placeholder="Buscar domínio" />
        <p v-if="!sites.length" class="obs-hint">
          Nenhum resultado. As checagens podem ainda não ter chegado ao painel.
        </p>
        <article v-for="site in sites" :key="site.url" class="obs-summary-site">
          <a :href="site.url" target="_blank" rel="noopener noreferrer">{{ site.url }}</a>
          <span
            :class="[
              'obs-band',
              `obs-band--${!site.fresh ? 'none' : site.online ? 'good' : 'bad'}`,
            ]"
          >
            {{ !site.fresh ? 'Sem confirmação' : site.online ? 'Respondendo' : 'Indisponível' }}
          </span>
          <span class="obs-muted">
            Última sonda {{ formatAge(new Date(site.checkedAt * 1000).toISOString(), now) }}
          </span>
        </article>
      </section>
    </div>
  </ObservabilityState>
</template>

<style>
.obs-summary-signals {
  display: flex;
  flex-wrap: wrap;
  gap: 0.7rem 1.5rem;
}
.obs-summary-signal {
  display: flex;
  gap: 0.4rem;
  align-items: baseline;
  text-decoration: none;
  font-size: 0.8rem;
}
.obs-summary-signal:focus-visible,
.obs-summary-issue:focus-visible {
  outline: 2px solid rgb(var(--primary));
  outline-offset: 3px;
}
.obs-summary-issue {
  display: flex;
  align-items: center;
  gap: 0.8rem;
  padding: 0.8rem 0;
  color: inherit;
  text-decoration: none;
  border-top: 1px solid rgb(var(--border));
}
.obs-summary-issue > span:first-of-type {
  flex: 1;
  min-width: 0;
}
.obs-summary-issue strong,
.obs-summary-issue small {
  display: block;
  overflow-wrap: anywhere;
}
.obs-summary-issue small {
  color: rgb(var(--muted));
  margin-top: 0.3rem;
}
.obs-summary-site {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.6rem;
  padding: 0.7rem 0;
  border-top: 1px solid rgb(var(--border));
}
.obs-summary-site a {
  overflow-wrap: anywhere;
}
</style>
