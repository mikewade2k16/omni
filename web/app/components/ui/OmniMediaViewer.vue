<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import OmniVideoPlayer from './OmniVideoPlayer.vue'
import type { OmniVideoPlayerControl } from './video-player/types'

export interface OmniMediaViewerItem {
  id: string
  name: string
  url: string
  type: 'image' | 'video'
  sizeLabel?: string
  posterUrl?: string
}

const props = defineProps<{ items: OmniMediaViewerItem[]; startIndex?: number }>()
const emit = defineEmits<{ close: [] }>()
const index = ref(props.startIndex ?? 0)
const videoFailed = ref(false)
const current = computed(() => props.items[index.value] ?? null)
const hasMany = computed(() => props.items.length > 1)
const viewerControls: readonly OmniVideoPlayerControl[] = [
  'play',
  'seek-back',
  'seek-forward',
  'progress',
  'time',
  'volume',
  'speed',
  'pip',
  'fullscreen',
]

watch(
  () => [props.items, props.startIndex] as const,
  () => {
    index.value = Math.min(Math.max(props.startIndex ?? 0, 0), Math.max(props.items.length - 1, 0))
  },
)
watch(
  () => current.value?.url,
  () => {
    videoFailed.value = false
  },
)

function previous(): void {
  if (props.items.length) index.value = (index.value - 1 + props.items.length) % props.items.length
}
function next(): void {
  if (props.items.length) index.value = (index.value + 1) % props.items.length
}
function onKeydown(event: KeyboardEvent): void {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') emit('close')
  else if (event.key === 'ArrowLeft') previous()
  else if (event.key === 'ArrowRight') next()
}
onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => document.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <div
      class="omni-media-viewer"
      role="dialog"
      data-state="open"
      aria-modal="true"
      aria-label="Visualização de mídia"
      @click.self="emit('close')"
    >
      <div
        v-if="current?.type === 'image'"
        :key="current.url"
        class="omni-media-viewer__ambient"
        :style="{ backgroundImage: `url(${JSON.stringify(current.url)})` }"
        aria-hidden="true"
      ></div>
      <section class="omni-media-viewer__modal" @click.self="emit('close')">
        <header class="omni-media-viewer__header omni-media-viewer__glass">
          <div class="omni-media-viewer__title">
            <strong class="omni-media-viewer__name">{{ current?.name }}</strong>
            <small v-if="current && (current.sizeLabel || hasMany)">
              {{ current.sizeLabel }}
              <template v-if="hasMany">
                <template v-if="current.sizeLabel">·</template>
                {{ index + 1 }}/{{ items.length }}
              </template>
            </small>
          </div>
          <div class="omni-media-viewer__actions">
            <slot name="actions" :item="current" />
            <button
              type="button"
              class="omni-media-viewer__icon"
              aria-label="Fechar"
              @click="emit('close')"
            >
              <UIcon name="i-lucide-x" />
            </button>
          </div>
        </header>
        <div class="omni-media-viewer__stage" @click.self="emit('close')">
          <img
            v-if="current?.type === 'image'"
            :key="current.url"
            :src="current.url"
            :alt="current.name"
          />
          <OmniVideoPlayer
            v-else-if="current"
            :key="`${current.id}:${current.url}`"
            class="omni-media-viewer__player"
            :src="current.url"
            :poster="current.posterUrl"
            :title="current.name"
            theme="cinema"
            fit="contain"
            autofocus
            :controls="viewerControls"
            @error="videoFailed = true"
          />
          <div
            v-if="videoFailed && current?.type === 'video'"
            class="omni-media-viewer__fallback omni-media-viewer__glass"
          >
            <strong>Este navegador não consegue reproduzir o codec do arquivo original.</strong>
            <span>O original permanece preservado sem alterações.</span>
            <a :href="current.url" target="_blank" rel="noopener noreferrer">
              Abrir arquivo original
            </a>
          </div>
          <button
            v-if="hasMany"
            type="button"
            class="omni-media-viewer__nav omni-media-viewer__glass is-previous"
            aria-label="Arquivo anterior"
            @click="previous"
          >
            <UIcon name="i-lucide-chevron-left" />
          </button>
          <button
            v-if="hasMany"
            type="button"
            class="omni-media-viewer__nav omni-media-viewer__glass is-next"
            aria-label="Próximo arquivo"
            @click="next"
          >
            <UIcon name="i-lucide-chevron-right" />
          </button>
        </div>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
/*
 * Liquid glass: o visualizador não é uma caixa; a mídia flutua sobre a própria
 * cor (ambiente desfocado da foto) e os controles são pílulas de vidro.
 * Fica escuro nos dois temas, como os visualizadores de mídia dos apps.
 */
.omni-media-viewer {
  position: fixed;
  inset: 0;
  z-index: 10000;
  display: grid;
  place-items: center;
  overflow: hidden;
  padding: clamp(0.75rem, 2.5vw, 1.75rem);
  background: rgb(8 10 14 / 0.72);
  backdrop-filter: blur(22px) saturate(140%);
  -webkit-backdrop-filter: blur(22px) saturate(140%);
  color: #fff;
  animation: omni-media-viewer-in 180ms ease-out;
}
.omni-media-viewer__ambient {
  position: absolute;
  inset: -12%;
  background-position: center;
  background-size: cover;
  filter: blur(72px) saturate(170%);
  opacity: 0.42;
  pointer-events: none;
  animation: omni-media-viewer-fade 320ms ease-out;
}
.omni-media-viewer__glass {
  border: 1px solid rgb(255 255 255 / 0.16);
  background: linear-gradient(180deg, rgb(255 255 255 / 0.14), rgb(255 255 255 / 0.05));
  box-shadow:
    inset 0 1px 0 rgb(255 255 255 / 0.22),
    inset 0 -1px 0 rgb(255 255 255 / 0.04),
    0 12px 32px rgb(0 0 0 / 0.35);
  backdrop-filter: blur(24px) saturate(180%);
  -webkit-backdrop-filter: blur(24px) saturate(180%);
}
.omni-media-viewer__modal {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
  width: min(96vw, 80rem);
  height: min(94vh, 60rem);
  height: min(94dvh, 60rem);
  min-height: 0;
}
.omni-media-viewer__header {
  display: flex;
  align-self: center;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  width: min(100%, 44rem);
  padding: 0.4rem 0.45rem 0.4rem 1.15rem;
  border-radius: 999px;
}
.omni-media-viewer__title {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.2;
}
.omni-media-viewer__title small {
  color: rgb(255 255 255 / 0.62);
  font-size: 0.72rem;
}
.omni-media-viewer__name {
  overflow: hidden;
  font-size: 0.9rem;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.omni-media-viewer__actions {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  gap: 0.25rem;
}
.omni-media-viewer__icon,
.omni-media-viewer__actions :slotted(button) {
  display: inline-grid;
  place-items: center;
  width: 2.25rem;
  height: 2.25rem;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: #fff;
  cursor: pointer;
  transition: background-color 140ms ease;
}
.omni-media-viewer__icon:hover,
.omni-media-viewer__actions :slotted(button:hover) {
  background: rgb(255 255 255 / 0.14);
}
.omni-media-viewer__icon:focus-visible,
.omni-media-viewer__nav:focus-visible,
.omni-media-viewer__actions :slotted(button:focus-visible) {
  outline: 2px solid rgb(255 255 255 / 0.7);
  outline-offset: 2px;
}
.omni-media-viewer__stage {
  position: relative;
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  min-height: 0;
}
.omni-media-viewer__stage img {
  display: block;
  max-width: 100%;
  max-height: 100%;
  border-radius: 14px;
  object-fit: contain;
  box-shadow:
    0 0 0 1px rgb(255 255 255 / 0.08),
    0 24px 64px rgb(0 0 0 / 0.5);
  animation: omni-media-viewer-pop 200ms cubic-bezier(0.2, 0.8, 0.2, 1);
}
.omni-media-viewer__player {
  display: block;
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  border-radius: 14px;
}
.omni-media-viewer__nav {
  position: absolute;
  top: 50%;
  display: inline-grid;
  place-items: center;
  width: 2.9rem;
  height: 2.9rem;
  border-radius: 999px;
  color: #fff;
  cursor: pointer;
  transform: translateY(-50%);
  transition: transform 140ms ease;
}
.omni-media-viewer__nav:hover {
  transform: translateY(-50%) scale(1.06);
}
.omni-media-viewer__nav.is-previous {
  left: 0.5rem;
}
.omni-media-viewer__nav.is-next {
  right: 0.5rem;
}
.omni-media-viewer__fallback {
  position: absolute;
  inset: auto 1rem 1rem;
  display: grid;
  gap: 0.4rem;
  justify-items: center;
  padding: 0.85rem;
  border-radius: 18px;
  text-align: center;
}
.omni-media-viewer__fallback span {
  color: rgb(255 255 255 / 0.7);
}
.omni-media-viewer__fallback a {
  border-radius: 999px;
  padding: 0.5rem 0.9rem;
  background: rgb(255 255 255 / 0.9);
  color: #111;
  text-decoration: none;
}
@keyframes omni-media-viewer-in {
  from {
    opacity: 0;
  }
}
@keyframes omni-media-viewer-fade {
  from {
    opacity: 0;
  }
}
@keyframes omni-media-viewer-pop {
  from {
    opacity: 0;
    transform: scale(0.97);
  }
}
@media (prefers-reduced-motion: reduce) {
  .omni-media-viewer,
  .omni-media-viewer__ambient,
  .omni-media-viewer__stage img {
    animation: none;
  }
}
@media (max-width: 640px) {
  .omni-media-viewer {
    padding: 0.5rem;
  }
  .omni-media-viewer__modal {
    width: 100%;
    height: 100%;
  }
  .omni-media-viewer__nav {
    width: 2.5rem;
    height: 2.5rem;
  }
}
</style>
