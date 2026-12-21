<script setup lang="ts">
// Prévia de e-mail: o HTML real (iframe isolado, sem scripts) e, recolhido, o texto
// simples que vai junto para clientes sem HTML.
import type { ObsTextPreview } from '~/types/observability-settings'

defineProps<{ preview: ObsTextPreview }>()
</script>

<template>
  <div class="obs-preview">
    <div class="obs-preview__subject">
      <span class="obs-muted">Assunto:</span>
      <strong>{{ preview.subject }}</strong>
    </div>
    <iframe
      v-if="preview.html"
      class="obs-preview__frame"
      :srcdoc="preview.html"
      sandbox=""
      title="Prévia do e-mail"
      loading="lazy"
    ></iframe>
    <details v-if="preview.html" class="obs-preview__plain">
      <summary class="obs-hint">Versão em texto simples</summary>
      <pre class="obs-preview__text">{{ preview.text }}</pre>
    </details>
    <pre v-else class="obs-preview__text">{{ preview.text }}</pre>
    <slot />
  </div>
</template>

<style scoped>
.obs-preview__frame {
  width: 100%;
  max-width: 420px;
  height: 640px;
  border: 1px solid var(--ui-border);
  border-radius: 12px;
  background: #f4f5f7;
}

.obs-preview__plain {
  margin-top: 8px;
}

.obs-preview__plain summary {
  cursor: pointer;
}
</style>
