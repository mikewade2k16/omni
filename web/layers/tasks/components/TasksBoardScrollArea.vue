<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'

const viewport = ref<HTMLDivElement | null>(null)
const content = ref<HTMLDivElement | null>(null)
const position = ref(0)
const maximum = ref(0)
let observer: ResizeObserver | undefined

function syncPosition() {
  const element = viewport.value
  if (!element) return
  maximum.value = Math.max(0, element.scrollWidth - element.clientWidth)
  position.value = element.scrollLeft
}

function scrollByColumn(direction: number) {
  viewport.value?.scrollBy({ left: direction * 312, behavior: 'smooth' })
}

function onRangeInput(event: Event) {
  const element = viewport.value
  if (!element) return
  element.scrollLeft = Number((event.target as HTMLInputElement).value)
  syncPosition()
}

onMounted(async () => {
  await nextTick()
  observer = new ResizeObserver(syncPosition)
  if (viewport.value) observer.observe(viewport.value)
  if (content.value) observer.observe(content.value)
  syncPosition()
})

onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div class="tasks-board-scroll">
    <div class="tasks-board-scroll__controls" aria-label="Navegar pelas colunas">
      <UButton
        icon="i-lucide-chevron-left"
        color="neutral"
        variant="soft"
        size="sm"
        aria-label="Rolar uma coluna para a esquerda"
        title="Rolar para a esquerda"
        :disabled="position <= 1"
        @click="scrollByColumn(-1)"
      />
      <UIcon name="i-lucide-move-horizontal" class="tasks-board-scroll__icon" />
      <input
        class="tasks-board-scroll__range"
        type="range"
        min="0"
        :max="maximum"
        :value="position"
        :disabled="maximum === 0"
        aria-label="Posição horizontal do quadro"
        @input="onRangeInput"
      />
      <UButton
        icon="i-lucide-chevron-right"
        color="neutral"
        variant="soft"
        size="sm"
        aria-label="Rolar uma coluna para a direita"
        title="Rolar para a direita"
        :disabled="position >= maximum - 1"
        @click="scrollByColumn(1)"
      />
    </div>
    <div
      ref="viewport"
      class="tasks-page__board-wrap"
      role="region"
      aria-label="Quadro de tasks com rolagem horizontal e vertical"
      tabindex="0"
      @scroll.passive="syncPosition"
    >
      <div ref="content" class="tasks-board-scroll__content">
        <slot />
      </div>
    </div>
  </div>
</template>

<style scoped>
.tasks-board-scroll {
  display: flex;
  flex-direction: column;
  flex: 1 1 0;
  min-height: 0;
  min-width: 0;
  overflow: hidden;
  gap: 0.5rem;
}

.tasks-board-scroll__controls {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  gap: 0.65rem;
  padding: 0.35rem 0.5rem;
  border: 1px solid rgb(var(--border));
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2));
}

.tasks-board-scroll__icon {
  width: 1rem;
  height: 1rem;
  flex-shrink: 0;
  color: rgb(var(--muted));
}

.tasks-board-scroll__range {
  flex: 1;
  min-width: 0;
  height: 1.5rem;
  accent-color: rgb(var(--primary));
  cursor: ew-resize;
}

.tasks-board-scroll__range:disabled {
  cursor: default;
}

.tasks-page__board-wrap {
  flex: 1 1 0;
  height: 0;
}

.tasks-board-scroll__content {
  min-height: 100%;
  width: max-content;
  min-width: 100%;
}
</style>
