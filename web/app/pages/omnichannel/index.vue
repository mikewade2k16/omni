<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from "vue";
import OmnichannelInboxLoading from "~/components/omnichannel/OmnichannelInboxLoading.vue";
import OmnichannelConfigDrawer from "~/components/omnichannel/config/OmnichannelConfigDrawer.vue";
import AppPanelButton from "~/components/ui/AppPanelButton.vue";
import { useAuthStore } from "~/stores/auth";

const AsyncOmnichannelInboxModule = defineAsyncComponent({
  loader: () => import("~/components/omnichannel/OmnichannelInboxModule.vue"),
  loadingComponent: OmnichannelInboxLoading,
  delay: 120,
  suspensible: false,
  timeout: 20_000,
});

// Funil e automacao sao visoes DESTA pagina (?view=funil|automacao), nao outras rotas: o inbox continua montado
// escondido, entao ir e voltar e instantaneo e a conversa aberta, a rolagem e o realtime
// permanecem. O funil monta na primeira visita e depois so alterna.
const AsyncFunnelBoard = defineAsyncComponent({
  loader: () => import("~/components/omnichannel/funnel/OmniFunnelBoard.vue"),
  loadingComponent: OmnichannelInboxLoading,
  delay: 120,
  suspensible: false,
  timeout: 20_000,
});

const AsyncAutomation = defineAsyncComponent({
  loader: () => import("~/components/omnichannel/automation/OmnichannelAutomationMvp.vue"),
  loadingComponent: OmnichannelInboxLoading,
  delay: 120,
  suspensible: false,
  timeout: 20_000,
});

definePageMeta({
  layout: "dashboard",
  workspaceId: "omnichannel",
  pageLabel: "Omnichannel",
});

const auth = useAuthStore();
const route = useRoute();
const configOpen = ref(false);
const configTab = computed(() => String(route.query.config || ""));
const canAutomation = computed(() =>
  auth.effectivePermissionKeys.includes("omnichannel.settings.manage"),
);
const view = computed(() => {
  if (route.query.view === "funil") return "funil";
  if (route.query.view === "automacao" && canAutomation.value) return "automacao";
  return "inbox";
});
const funnelMounted = ref(false);
const automationMounted = ref(false);
watch(
  view,
  (value) => {
    if (value === "funil") funnelMounted.value = true;
    if (value === "automacao") automationMounted.value = true;
  },
  { immediate: true },
);
const canViewInbox = computed(() =>
  auth.effectivePermissionKeys.includes("omnichannel.conversations.view"),
);
const canConfigure = computed(
  () =>
    [
      "omnichannel.instances.manage",
      "omnichannel.settings.manage",
      "omnichannel.agents.manage",
    ].some((key) => auth.effectivePermissionKeys.includes(key)),
);

watch(
  () => route.query.config,
  (value) => {
    if (value && canConfigure.value) configOpen.value = true;
  },
  { immediate: true },
);
</script>

<template>
  <section class="omnichannel-inbox-page">
    <OmnichannelConfigDrawer v-model:open="configOpen" :initial-tab="configTab" />

    <ClientOnly>
      <div v-if="funnelMounted" v-show="view === 'funil'" class="omnichannel-inbox-page__view">
        <AsyncFunnelBoard :active="view === 'funil'" />
      </div>
      <div
        v-if="automationMounted"
        v-show="view === 'automacao'"
        class="omnichannel-inbox-page__view omnichannel-inbox-page__view--scroll"
      >
        <AsyncAutomation :active="view === 'automacao'" />
      </div>
      <div v-show="view === 'inbox'" class="omnichannel-inbox-page__view">
        <AsyncOmnichannelInboxModule
          v-if="canViewInbox"
          :active="view === 'inbox'"
          @configure="configOpen = true"
        />
        <div v-else class="omnichannel-inbox-page__forbidden">
          <strong>Inbox não disponível</strong>
          <span>Seu acesso atual não inclui a permissão para visualizar conversas.</span>
          <AppPanelButton v-if="canConfigure" variant="secondary" @click="configOpen = true">
            Abrir configurações permitidas
          </AppPanelButton>
        </div>
      </div>
      <template #fallback>
        <OmnichannelInboxLoading />
      </template>
    </ClientOnly>
  </section>
</template>

<style scoped>
.omnichannel-inbox-page {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: calc(100vh - 6.5rem);
}

.omnichannel-inbox-page__view {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
}

.omnichannel-inbox-page__view--scroll {
  overflow-y: auto;
}

.omnichannel-inbox-page__forbidden {
  display: grid;
  place-content: center;
  gap: 0.6rem;
  min-height: 18rem;
  padding: 1.5rem;
  color: rgb(var(--muted));
  text-align: center;
}

.omnichannel-inbox-page__forbidden strong {
  color: rgb(var(--text));
}

.omnichannel-inbox-page__forbidden :deep(.app-panel-button) {
  justify-self: center;
}
</style>
