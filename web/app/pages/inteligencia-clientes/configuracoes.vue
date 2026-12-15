<script setup lang="ts">
import CustomerControlPlane from '~/components/customer-intelligence/settings/CustomerControlPlane.vue'

definePageMeta({
  layout: 'dashboard',
  workspaceId: 'customer_intelligence',
  pageLabel: 'Configuracoes de dados de clientes',
})
</script>

<template>
  <div class="page-workspace">
    <CustomerIntelligencePageShell
      title="Ativacao e comportamento"
      description="Capabilities e writers do Customer Data, com guardrails de plataforma."
    >
      <CustomerControlPlane />
    </CustomerIntelligencePageShell>
  </div>
</template>
