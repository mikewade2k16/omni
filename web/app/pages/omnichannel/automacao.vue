<script setup lang="ts">
// Link antigo: a automacao agora e uma visao da pagina do inbox (troca sem recarregar).
definePageMeta({ layout: 'dashboard', workspaceId: 'omnichannel' })
await navigateTo({ path: '/omnichannel', query: { view: 'automacao' } }, { replace: true })
</script>

<template>
  <div />
</template>
