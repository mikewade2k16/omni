<script setup lang="ts">
// Link antigo: o funil agora e uma visao da pagina do inbox (troca sem recarregar).
definePageMeta({ layout: 'dashboard', workspaceId: 'omnichannel' })
await navigateTo({ path: '/omnichannel', query: { view: 'funil' } }, { replace: true })
</script>

<template>
  <div />
</template>
