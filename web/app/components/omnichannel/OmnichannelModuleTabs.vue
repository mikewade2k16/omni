<script setup lang="ts">
import { computed } from 'vue'
import { useAuthStore } from '~/stores/auth'

// Abas fixas do modulo (Conversas · Funil · Automacao · Cerebro · Simulador), presentes em todas as telas do
// omnichannel: ir e voltar entre o chat e o funil e sempre um clique (padrao Kommo/Umbler).
const auth = useAuthStore()
const route = useRoute()

// Conversas, Funil e Automacao sao visoes da MESMA pagina (/omnichannel?view=...): a troca
// nao desmonta o inbox (conversa aberta, rascunho e rolagem ficam como estavam).
type Tab = {
  id: string
  to: string | { path: string; query: Record<string, string> }
  label: string
  icon: string
}

// Mesmas permissoes que o Go exige em GET /v1/omnichannel/brain.
const BRAIN_PERMISSIONS = [
  'omnichannel.agents.manage',
  'omnichannel.settings.manage',
  'omnichannel.audit.view',
]

const tabs = computed(() => {
  const items: Tab[] = [
    { id: 'inbox', to: '/omnichannel', label: 'Inbox', icon: 'i-lucide-messages-square' },
    {
      id: 'funil',
      to: { path: '/omnichannel', query: { view: 'funil' } },
      label: 'Funil',
      icon: 'i-lucide-kanban',
    },
  ]
  if (auth.effectivePermissionKeys.includes('omnichannel.settings.manage')) {
    items.push({
      id: 'automacao',
      to: { path: '/omnichannel', query: { view: 'automacao' } },
      label: 'Automação',
      icon: 'i-lucide-bot',
    })
  }
  if (BRAIN_PERMISSIONS.some((key) => auth.effectivePermissionKeys.includes(key))) {
    items.push({
      id: 'cerebro',
      to: { path: '/omnichannel', query: { view: 'cerebro' } },
      label: 'Cérebro',
      icon: 'i-lucide-brain',
    })
  }
  if (auth.effectivePermissionKeys.includes('omnichannel.agents.manage')) {
    items.push({
      id: 'simulador',
      to: { path: '/omnichannel', query: { view: 'simulador' } },
      label: 'Simulador',
      icon: 'i-lucide-flask-conical',
    })
  }
  return items
})

const currentTab = computed(() => {
  const path = route.path.replace(/\/+$/, '') || '/'
  if (path !== '/omnichannel') return ''
  if (route.query.view === 'funil') return 'funil'
  if (route.query.view === 'automacao') return 'automacao'
  if (route.query.view === 'cerebro') return 'cerebro'
  if (route.query.view === 'simulador') return 'simulador'
  return 'inbox'
})

function isActive(id: string): boolean {
  return currentTab.value === id
}
</script>

<template>
  <nav class="omni-tabs" aria-label="Seções do atendimento">
    <NuxtLink
      v-for="tab in tabs"
      :key="tab.id"
      :to="tab.to"
      class="omni-tabs__tab"
      :class="{ 'is-active': isActive(tab.id) }"
      :aria-current="isActive(tab.id) ? 'page' : undefined"
    >
      <UIcon :name="tab.icon" class="omni-tabs__icon" />
      <span>{{ tab.label }}</span>
    </NuxtLink>
  </nav>
</template>

<style scoped>
.omni-tabs {
  display: inline-flex;
  flex: 0 0 auto;
  gap: 0.15rem;
  padding: 0.2rem;
  border: 1px solid rgb(var(--border) / 0.55);
  border-radius: 0.75rem;
  background: rgb(var(--surface) / 0.7);
  backdrop-filter: blur(14px);
}
.omni-tabs__tab {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  min-height: 2rem;
  padding: 0 0.75rem;
  border-radius: 0.55rem;
  color: rgb(var(--muted));
  font-size: 0.8rem;
  font-weight: 600;
  text-decoration: none;
  white-space: nowrap;
  transition:
    background 0.15s ease,
    color 0.15s ease;
}
.omni-tabs__tab:hover {
  color: rgb(var(--text));
  background: rgb(var(--surface-2) / 0.7);
}
.omni-tabs__tab.is-active {
  background: rgb(var(--primary) / 0.14);
  color: rgb(var(--primary));
}
.omni-tabs__icon {
  width: 1rem;
  height: 1rem;
}
@media (max-width: 640px) {
  .omni-tabs__tab span {
    display: none;
  }
}
@media (prefers-reduced-motion: reduce) {
  .omni-tabs__tab {
    transition: none;
  }
}
</style>
