<script setup lang="ts">
import { ref } from 'vue'
import type { OmniFunnelConfig } from '~/domain/omnichannel/config-types'
import { funnelStageColor } from '~/domain/omnichannel/funnel'

// Faixa que sobe no rodape enquanto um lead aberto e arrastado: soltar numa etapa de
// encerramento (ganho/perdidos) fecha o card. So aparece durante o arraste.
const props = defineProps<{ visible: boolean; config?: OmniFunnelConfig }>()
const emit = defineEmits<{ drop: [stageKey: string] }>()

const over = ref('')

function stages() {
  return (props.config?.stages || []).filter((stage) => stage.kind !== 'open')
}

function onDrop(stageKey: string): void {
  over.value = ''
  emit('drop', stageKey)
}
</script>

<template>
  <Transition name="fdrop">
    <div v-if="visible" class="fdrop">
      <div
        v-for="stage in stages()"
        :key="stage.key"
        class="fdrop__zone"
        :class="{ 'is-over': over === stage.key }"
        :style="{ '--stage-color': funnelStageColor(config, stage.key) }"
        @dragover.prevent="over = stage.key"
        @dragleave="over = ''"
        @drop.prevent="onDrop(stage.key)"
      >
        {{ stage.name }}
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.fdrop {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 5;
  display: flex;
  gap: 0.6rem;
  padding: 0.6rem 1rem 0.9rem;
  background: rgb(var(--surface) / 0.96);
  box-shadow: 0 -8px 24px rgb(0 0 0 / 0.12);
}
.fdrop__zone {
  flex: 1;
  padding: 1rem 0.5rem;
  border-top: 3px solid var(--stage-color);
  color: rgb(var(--text));
  font-size: 0.8rem;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-align: center;
  text-transform: uppercase;
  transition: background 0.12s ease;
}
.fdrop__zone.is-over {
  background: color-mix(in srgb, var(--stage-color) 25%, transparent);
}
.fdrop-enter-active,
.fdrop-leave-active {
  transition:
    transform 0.18s ease,
    opacity 0.18s ease;
}
.fdrop-enter-from,
.fdrop-leave-to {
  opacity: 0;
  transform: translateY(100%);
}
@media (prefers-reduced-motion: reduce) {
  .fdrop__zone,
  .fdrop-enter-active,
  .fdrop-leave-active {
    transition: none;
  }
}
</style>
