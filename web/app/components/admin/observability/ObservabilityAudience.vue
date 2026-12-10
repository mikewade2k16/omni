<script setup lang="ts">
import AppSearchInput from '~/components/ui/AppSearchInput.vue'
import type { ObsAudience } from '~/types/observability-status'
import { audienceSummary } from '~/utils/observability/audience'

const props = defineProps<{
  audience?: ObsAudience
  generatedAt: string
  now: number
  details?: boolean
  failedRefresh?: boolean
}>()
const search = ref('')
const activity = computed(() =>
  audienceSummary(props.audience, props.generatedAt, props.now, props.failedRefresh),
)
const available = computed(() => activity.value.available)
const activeMenus = computed(() => activity.value.activeMenus)
const menus = computed(() =>
  (props.audience?.menus ?? []).filter((m) =>
    `${m.label} ${m.domain} ${m.slug}`.toLowerCase().includes(search.value.toLowerCase()),
  ),
)
const detailLink = { path: '/manage/observabilidade-diagnostico', query: { tab: 'audience' } }
</script>

<template>
  <section class="obs-section">
    <div class="obs-section__head">
      <h3 class="obs-section__title">Tem gente acessando agora?</h3>
      <UButton v-if="!details" :to="detailLink" label="Ver por cardápio" size="xs" variant="link" />
    </div>
    <p v-if="!available" class="obs-hint obs-text--warn">
      {{
        audience?.error ||
        'Atividade sem atualização recente; não é possível confirmar a contagem agora.'
      }}
    </p>
    <div class="obs-audience-grid">
      <article class="obs-audience-item">
        <span class="obs-card__label">Omni · usuários online</span>
        <strong>
          {{ activity.omni ?? '—' }}
        </strong>
        <span class="obs-hint">
          {{
            audience?.omniEnabled
              ? 'Contas autenticadas com aba visível; múltiplas abas não duplicam o usuário.'
              : 'Coleta de presença desligada.'
          }}
        </span>
      </article>
      <article class="obs-audience-item">
        <span class="obs-card__label">Cardápios · sessões com atividade</span>
        <strong>{{ activity.menuSessions ?? '—' }}</strong>
        <span class="obs-hint">
          {{
            available && activity.menuSessions !== null
              ? `${activeMenus.length} cardápio(s) com atividade recente.`
              : 'Sem confirmação recente.'
          }}
        </span>
        <p v-if="available && activeMenus.length" class="obs-hint">
          {{
            activeMenus
              .slice(0, 3)
              .map((m) => `${m.label}: ${m.active}`)
              .join(' · ')
          }}{{ activeMenus.length > 3 ? ' · veja todos no detalhamento' : '' }}
        </p>
      </article>
      <article class="obs-audience-item">
        <span class="obs-card__label">Site da Crow</span>
        <strong :class="{ 'obs-audience-unavailable': activity.crow === null }">
          {{
            activity.crow ??
            (audience?.crowStatus === 'awaiting_signal'
              ? 'Aguardando primeiro sinal'
              : audience?.crowStatus === 'not_connected'
                ? 'Não conectado'
                : 'Sem confirmação')
          }}
        </strong>
        <span class="obs-hint">
          {{
            activity.crow !== null
              ? `Navegadores ativos estimados · ${audience?.crowDomain || 'Crow'}. Abas do mesmo navegador compartilham o identificador.`
              : 'A contagem aparece após receber um sinal válido da Crow; ausência de medição não significa zero acessos.'
          }}
        </span>
      </article>
    </div>
    <p class="obs-hint">
      Atividade nos últimos {{ audience?.windowSeconds ?? 90 }} segundos. Nos cardápios, são sessões
      estimadas, excluindo bots identificados; não pessoas únicas garantidas. Não somamos contas e
      sessões como um total de pessoas.
    </p>
    <template v-if="details">
      <AppSearchInput v-model="search" placeholder="Buscar cardápio ou domínio" />
      <div class="obs-tablewrap">
        <table class="obs-table">
          <thead>
            <tr>
              <th>Cardápio</th>
              <th>Domínio cadastrado</th>
              <th>Sessões recentes</th>
              <th>Medição</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="menu in menus" :key="menu.slug">
              <td>{{ menu.label }}</td>
              <td>{{ menu.domain || menu.slug }}</td>
              <td>{{ available && menu.lastSeenAt ? menu.active : '—' }}</td>
              <td>
                {{
                  !menu.lastSeenAt
                    ? 'Sem eventos nas últimas 24h'
                    : menu.active
                      ? 'Atividade detectada'
                      : 'Sem atividade nos últimos 90s'
                }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!menus.length" class="obs-hint">
        Nenhum cardápio encontrado. Sem registros não é possível avaliar o público.
      </p>
      <p class="obs-hint">
        A sessão é atribuída ao restaurante. O domínio listado é o cadastrado; esta telemetria não
        distingue domínios alternativos do mesmo restaurante.
      </p>
    </template>
  </section>
</template>

<style>
.obs-audience-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}
.obs-audience-item {
  display: grid;
  align-content: start;
  gap: 0.4rem;
  padding: 0.7rem 0;
}
.obs-audience-item > strong {
  font-size: 1.7rem;
  font-variant-numeric: tabular-nums;
}
.obs-audience-item > .obs-audience-unavailable {
  font-size: 0.95rem;
  color: rgb(var(--muted));
}
@media (max-width: 800px) {
  .obs-audience-grid {
    grid-template-columns: 1fr;
  }
}
</style>
