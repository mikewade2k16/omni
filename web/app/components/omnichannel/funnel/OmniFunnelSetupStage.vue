<script setup lang="ts">
import { computed, ref } from 'vue'
import type {
  OmniFunnelColor,
  OmniFunnelField,
  OmniFunnelStage,
} from '~/domain/omnichannel/config-types'
import { FUNNEL_COLORS, FUNNEL_COLOR_KEYS, FUNNEL_LIMITS } from '~/domain/omnichannel/funnel'

// Uma etapa no editor do funil: barra colorida arrastavel (nome editavel ali mesmo) que
// expande para as instrucoes da IA — objetivo, quando avanca/encerra e dados a descobrir.
const props = defineProps<{
  stage: OmniFunnelStage
  color: string
  removable?: boolean
  draggable?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{
  patch: [patch: Partial<OmniFunnelStage>]
  patchField: [index: number, patch: Partial<OmniFunnelField>]
  addField: []
  removeField: [index: number]
  remove: []
  dragstart: [event: DragEvent]
}>()

const open = ref(false)
const isOpenKind = computed(() => props.stage.kind === 'open')
const summary = computed(() => {
  if (isOpenKind.value) {
    const count = props.stage.extract.length
    return count ? `${count} ${count === 1 ? 'dado' : 'dados'} para descobrir` : 'sem dados'
  }
  return props.stage.goal ? 'com regra de encerramento' : 'sem regra'
})

function text(event: Event): string {
  return (event.target as HTMLInputElement | HTMLTextAreaElement).value
}

function pickColor(color: OmniFunnelColor): void {
  emit('patch', { color })
}
</script>

<template>
  <div class="setup-stage" :class="{ 'is-open': open }">
    <div class="setup-stage__bar" :style="{ '--stage-color': color }">
      <span
        v-if="draggable"
        class="setup-stage__grip"
        draggable="true"
        title="Arraste para reordenar"
        @dragstart="emit('dragstart', $event)"
      >
        <UIcon name="i-lucide-grip-vertical" />
      </span>
      <input
        class="setup-stage__name"
        :value="stage.name"
        maxlength="60"
        aria-label="Nome da etapa"
        :disabled="disabled"
        @change="emit('patch', { name: text($event) })"
      />
      <span class="setup-stage__summary">{{ summary }}</span>
      <UPopover :content="{ side: 'bottom', align: 'end' }">
        <button
          type="button"
          class="setup-stage__dot"
          :style="{ background: color }"
          aria-label="Cor da etapa"
          :disabled="disabled"
        ></button>
        <template #content>
          <div class="setup-stage__palette">
            <button
              v-for="key in FUNNEL_COLOR_KEYS"
              :key="key"
              type="button"
              :style="{ background: FUNNEL_COLORS[key] }"
              :aria-label="`Cor ${key}`"
              @click="pickColor(key)"
            ></button>
          </div>
        </template>
      </UPopover>
      <button
        type="button"
        class="setup-stage__icon"
        :aria-expanded="open"
        :title="open ? 'Fechar instruções da IA' : 'Instruções da IA nesta etapa'"
        @click="open = !open"
      >
        <UIcon :name="open ? 'i-lucide-chevron-up' : 'i-lucide-sparkles'" />
      </button>
      <button
        v-if="removable"
        type="button"
        class="setup-stage__icon"
        title="Remover etapa"
        :disabled="disabled"
        @click="emit('remove')"
      >
        <UIcon name="i-lucide-trash-2" />
      </button>
    </div>

    <div v-if="open" class="setup-stage__body">
      <label class="setup-stage__field">
        <span>{{ isOpenKind ? 'O que a IA busca nesta etapa' : 'Quando a IA encerra aqui' }}</span>
        <textarea
          :value="stage.goal"
          rows="2"
          maxlength="2000"
          :disabled="disabled"
          :placeholder="
            isOpenKind
              ? 'Ex.: entender o que a pessoa procura, sem interrogatório.'
              : 'Ex.: disse que não tem interesse ou é de outra cidade.'
          "
          @change="emit('patch', { goal: text($event) })"
        ></textarea>
      </label>
      <template v-if="isOpenKind">
        <label class="setup-stage__field">
          <span>Passa para a próxima quando</span>
          <textarea
            :value="stage.advanceWhen"
            rows="2"
            maxlength="2000"
            :disabled="disabled"
            placeholder="Ex.: sabemos orçamento e prazo."
            @change="emit('patch', { advanceWhen: text($event) })"
          ></textarea>
        </label>
        <div class="setup-stage__field">
          <span>Dados que a IA descobre conversando</span>
          <div v-for="(field, index) in stage.extract" :key="field.key" class="setup-field">
            <input
              :value="field.label"
              maxlength="80"
              aria-label="Nome do dado"
              :disabled="disabled"
              @change="emit('patchField', index, { label: text($event) })"
            />
            <input
              :value="field.description"
              maxlength="300"
              placeholder="dica para a IA (opcional)"
              :disabled="disabled"
              @change="emit('patchField', index, { description: text($event) })"
            />
            <label class="setup-field__req" title="A etapa só avança com este dado">
              <input
                type="checkbox"
                :checked="field.required"
                :disabled="disabled"
                @change="
                  emit('patchField', index, {
                    required: ($event.target as HTMLInputElement).checked,
                  })
                "
              />
              obrigatório
            </label>
            <button
              type="button"
              class="setup-stage__icon"
              aria-label="Remover dado"
              :disabled="disabled"
              @click="emit('removeField', index)"
            >
              <UIcon name="i-lucide-x" />
            </button>
          </div>
          <button
            type="button"
            class="setup-stage__add"
            :disabled="disabled || stage.extract.length >= FUNNEL_LIMITS.fieldsPerStage"
            @click="emit('addField')"
          >
            + dado
          </button>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.setup-stage {
  border-radius: 0.5rem;
}
.setup-stage__bar {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  min-height: 2.6rem;
  padding: 0 0.5rem 0 0.4rem;
  border-radius: 0.5rem;
  background: color-mix(in srgb, var(--stage-color) 55%, rgb(var(--surface)));
  color: #1f2430;
}
.setup-stage.is-open .setup-stage__bar {
  border-radius: 0.5rem 0.5rem 0 0;
}
.setup-stage__grip {
  display: grid;
  place-items: center;
  color: rgb(31 36 48 / 0.55);
  cursor: grab;
}
.setup-stage__name {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font-size: 0.9rem;
  font-weight: 600;
}
.setup-stage__name:focus {
  outline: 2px solid rgb(31 36 48 / 0.25);
  border-radius: 0.3rem;
}
.setup-stage__summary {
  color: rgb(31 36 48 / 0.6);
  font-size: 0.72rem;
  white-space: nowrap;
}
.setup-stage__dot {
  width: 1.1rem;
  height: 1.1rem;
  border: 2px solid rgb(255 255 255 / 0.8);
  border-radius: 999px;
  cursor: pointer;
}
.setup-stage__icon {
  display: grid;
  place-items: center;
  width: 1.8rem;
  height: 1.8rem;
  border: 0;
  border-radius: 0.4rem;
  background: transparent;
  color: inherit;
  cursor: pointer;
}
.setup-stage__icon:hover {
  background: rgb(0 0 0 / 0.08);
}
.setup-stage__palette {
  display: grid;
  grid-template-columns: repeat(6, 1.5rem);
  gap: 0.35rem;
  padding: 0.5rem;
}
.setup-stage__palette button {
  width: 1.5rem;
  height: 1.5rem;
  border: 0;
  border-radius: 999px;
  cursor: pointer;
}
.setup-stage__body {
  display: grid;
  gap: 0.6rem;
  padding: 0.7rem;
  border: 1px solid rgb(var(--border) / 0.6);
  border-top: 0;
  border-radius: 0 0 0.5rem 0.5rem;
  background: rgb(var(--surface));
}
.setup-stage__field {
  display: grid;
  gap: 0.3rem;
}
.setup-stage__field > span {
  color: rgb(var(--muted));
  font-size: 0.72rem;
  font-weight: 600;
}
.setup-stage__body textarea,
.setup-field input:not([type='checkbox']) {
  min-width: 0;
  padding: 0.4rem 0.55rem;
  border: 1px solid var(--line-soft);
  border-radius: 0.4rem;
  background: rgb(var(--surface-2) / 0.5);
  color: rgb(var(--text));
  font-family: inherit;
  font-size: 0.82rem;
  resize: vertical;
}
.setup-field {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr) auto auto;
  align-items: center;
  gap: 0.35rem;
}
.setup-field__req {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  color: rgb(var(--muted));
  font-size: 0.72rem;
  white-space: nowrap;
}
.setup-stage__add {
  justify-self: start;
  padding: 0.2rem 0.5rem;
  border: 1px dashed rgb(var(--border));
  border-radius: 0.4rem;
  background: transparent;
  color: rgb(var(--muted));
  font-size: 0.76rem;
  cursor: pointer;
}
.setup-stage :disabled {
  opacity: 0.55;
  cursor: not-allowed;
}
@media (max-width: 640px) {
  .setup-field {
    grid-template-columns: 1fr auto;
  }
  .setup-stage__summary {
    display: none;
  }
}
</style>
