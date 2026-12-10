<script setup lang="ts">
import ObservabilityWorkspace from '~/components/admin/observability/ObservabilityWorkspace.vue'

definePageMeta({
  layout: 'dashboard',
  workspaceId: 'observability_admin',
  pageLabel: 'Diagnóstico de observabilidade',
})
</script>

<template>
  <ObservabilityWorkspace mode="diagnostics" />
</template>
