<script setup lang="ts">
import { computed } from 'vue'
import CustomerProfileHeader from '~/components/customer-intelligence/profile/CustomerProfileHeader.vue'
import CustomerHistoryPanel from '~/components/customer-intelligence/profile/CustomerHistoryPanel.vue'
import CustomerSourceCoverage from '~/components/customer-intelligence/profile/CustomerSourceCoverage.vue'
import OfflineInteractionTimeline from '~/components/customer-intelligence/profile/OfflineInteractionTimeline.vue'
import { useCustomerProfile } from '~/composables/customer-intelligence/useCustomerProfile'

definePageMeta({
  layout: 'dashboard',
  workspaceId: 'customer_intelligence',
  pageLabel: 'Perfil do cliente',
})

const route = useRoute()
const relationshipId = computed(() => String(route.params.relationshipId || '').trim())
const profile = useCustomerProfile(relationshipId)
</script>

<template>
  <div class="page-workspace">
    <CustomerIntelligencePageShell
      title="Perfil do cliente"
      description="O identificador da rota e o relacionamento no client scope; subjectId isolado nunca concede acesso."
    >
      <CustomerProfileHeader
        :profile="profile.deterministicProfile.value"
        :relationship-id="relationshipId"
      />
      <CustomerIntelligenceStatus
        v-if="profile.profileStatus.value === 'loading'"
        title="Carregando perfil deterministico"
        loading
      />
      <CustomerIntelligenceStatus
        v-else-if="profile.profileError.value"
        title="Perfil indisponivel"
        :error="profile.profileError.value"
      />

      <div v-if="profile.deterministicProfile.value" class="ci-profile-grid">
        <CustomerHistoryPanel :profile="profile.deterministicProfile.value" />
        <CustomerSourceCoverage :sources="profile.deterministicProfile.value.sourceLinks || []" />
      </div>
      <OfflineInteractionTimeline
        v-if="profile.access.canViewOffline.value"
        :relationship-id="relationshipId"
      />
    </CustomerIntelligencePageShell>
  </div>
</template>

<style scoped>
.ci-profile-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
}

@media (max-width: 900px) {
  .ci-profile-grid {
    grid-template-columns: 1fr;
  }
}
</style>
