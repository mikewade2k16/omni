<script setup lang="ts">
import { UIcon } from '#components'
import { computed } from 'vue'
import { describeFileCard } from '~/domain/omnichannel/file-card'

// Cartao de arquivo no formato do WhatsApp Web: icone do tipo com a sigla, nome em uma linha,
// "PDF • 398 B" abaixo e o botao redondo de baixar. Clicar no cartao abre o arquivo.
const props = defineProps<{
  fileName: string
  mimeType?: string | null
  sizeBytes?: number | null
  busy?: boolean
}>()

const emit = defineEmits<{ open: []; download: [] }>()

const info = computed(() => describeFileCard(props.fileName, props.mimeType, props.sizeBytes))

// Simbolo branco dentro da folha colorida, como os icones de arquivo do WhatsApp.
const GLYPH_ICON: Partial<Record<string, string>> = {
  sheet: 'i-lucide-sheet',
  text: 'i-lucide-align-left',
  archive: 'i-lucide-archive',
}
const GLYPH_TEXT: Partial<Record<string, string>> = { pdf: 'PDF', doc: 'W', slide: 'P' }
const glyphIcon = computed(() => GLYPH_ICON[info.value.tone] ?? '')
const glyphText = computed(() => GLYPH_TEXT[info.value.tone] ?? info.value.extension.slice(0, 4))
</script>

<template>
  <div class="doc-card" :class="`doc-card--${info.tone}`">
    <button
      type="button"
      class="doc-card__main"
      :disabled="busy"
      :title="`Abrir ${fileName}`"
      @click="emit('open')"
    >
      <span class="doc-card__icon" aria-hidden="true">
        <UIcon v-if="glyphIcon" :name="glyphIcon" class="doc-card__glyph-icon" />
        <span v-else-if="glyphText" class="doc-card__glyph" :class="{ 'doc-card__glyph--letter': glyphText.length === 1 }">
          {{ glyphText }}
        </span>
      </span>
      <span class="doc-card__text">
        <span class="doc-card__name">{{ fileName }}</span>
        <span v-if="info.detail" class="doc-card__detail">{{ info.detail }}</span>
      </span>
    </button>
    <button
      type="button"
      class="doc-card__download"
      :disabled="busy"
      :aria-label="`Baixar ${fileName}`"
      title="Baixar"
      @click="emit('download')"
    >
      <UIcon
        :name="busy ? 'i-lucide-loader-circle' : 'i-lucide-download'"
        :class="{ 'doc-card__spin': busy }"
      />
    </button>
  </div>
</template>

<style scoped>
.doc-card {
  --doc-tone: var(--muted);
  display: flex;
  align-items: center;
  gap: 0.75rem;
  width: min(330px, 100%);
  min-width: 0;
  padding: 0.95rem 0.9rem 0.95rem 1.15rem;
  border-radius: 6px;
  background: rgb(0 0 0 / 0.2);
}

.doc-card--pdf { --doc-tone: var(--danger); }
.doc-card--doc,
.doc-card--text { --doc-tone: var(--primary); }
.doc-card--sheet { --doc-tone: var(--success); }
.doc-card--slide,
.doc-card--archive { --doc-tone: var(--warning); }

.doc-card__main {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 1.05rem;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  cursor: pointer;
}

/* Folha inteira na cor do tipo, canto dobrado mais claro e o simbolo em branco no meio. */
.doc-card__icon {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 25px;
  height: 31px;
  padding-top: 4px;
  border-radius: 3px;
  background: rgb(var(--doc-tone));
  clip-path: polygon(0 0, 66% 0, 100% 27%, 100% 100%, 0 100%);
  color: #fff;
}

.doc-card__icon::after {
  content: '';
  position: absolute;
  top: 0;
  right: 0;
  width: 34%;
  height: 27%;
  background: rgb(255 255 255 / 0.45);
  border-bottom-left-radius: 2px;
}

.doc-card__glyph {
  font-size: 0.5rem;
  font-weight: 700;
  line-height: 1;
  letter-spacing: 0.01em;
}

.doc-card__glyph--letter {
  font-size: 0.78rem;
}

.doc-card__glyph-icon {
  width: 0.8rem;
  height: 0.8rem;
}

.doc-card__text {
  display: grid;
  gap: 0.1rem;
  min-width: 0;
}

.doc-card__name {
  overflow: hidden;
  font-size: 0.94rem;
  line-height: 1.3;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: rgb(var(--text));
}

.doc-card__detail {
  font-size: 0.78rem;
  line-height: 1.3;
  color: rgb(var(--muted));
}

.doc-card__download {
  display: inline-grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  padding: 0;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: rgb(var(--muted) / 0.85);
  font-size: 1.6rem;
  cursor: pointer;
  transition: color 0.15s ease;
}

.doc-card__download:hover:not(:disabled) {
  color: rgb(var(--text));
}

.doc-card__main:focus-visible,
.doc-card__download:focus-visible {
  outline: 2px solid rgb(var(--primary));
  outline-offset: 2px;
  border-radius: 6px;
}

.doc-card__download:focus-visible {
  border-radius: 999px;
}

.doc-card button:disabled {
  cursor: progress;
}

.doc-card__spin {
  animation: doc-card-spin 0.9s linear infinite;
}

@keyframes doc-card-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .doc-card__spin { animation: none; }
}
</style>
