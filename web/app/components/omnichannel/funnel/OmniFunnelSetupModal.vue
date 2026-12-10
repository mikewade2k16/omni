<script setup lang="ts">
import { computed, ref, toRef, watch } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import OmniEntityDrawer from '~/components/ui/OmniEntityDrawer.vue'
import OmniFunnelSetupStage from '~/components/omnichannel/funnel/OmniFunnelSetupStage.vue'
import type { OmniFunnelConfig } from '~/domain/omnichannel/config-types'
import { FUNNEL_LIMITS, funnelConfigForSave, funnelStageColor } from '~/domain/omnichannel/funnel'
import { FUNNEL_TEMPLATES } from '~/domain/omnichannel/funnel-templates'
import { useFunnelDraft } from '~/composables/omnichannel/useFunnelDraft'

// Editor do funil no formato "configurar pipeline": modelos a esquerda, etapas ativas como
// barras coloridas arrastaveis e etapas de encerramento no fim. Cada etapa expande para as
// instrucoes da IA (o que buscar, quando avancar, dados a descobrir conversando).
const props = defineProps<{
  open: boolean
  config: unknown
  agentName?: string
  savedKeys?: string[]
  saving?: boolean
  saveLabel?: string
}>()
const emit = defineEmits<{ close: []; save: [config: OmniFunnelConfig] }>()

const funnel = useFunnelDraft(toRef(() => props.savedKeys || []))
const { draft, problem, openStages, closedStages, lostStages } = funnel
const dragFrom = ref<number | null>(null)
const showRules = ref(false)

const visible = computed({
  get: () => props.open,
  set: (value: boolean) => {
    if (!value) close()
  },
})
const objectionRows = computed(() => [
  ...draft.value.objections,
  ...(draft.value.objections.length < FUNNEL_LIMITS.objections
    ? [{ objection: '', response: '' }]
    : []),
])

watch(
  () => props.open,
  (open) => {
    if (open) {
      funnel.reset(props.config)
      showRules.value = draft.value.objections.length > 0 || draft.value.inactivityHours > 0
    }
  },
  { immediate: true },
)

function close(): void {
  if (funnel.dirty.value && !window.confirm('Descartar as alterações do funil?')) return
  emit('close')
}

function applyTemplate(build: () => OmniFunnelConfig): void {
  if (draft.value.stages.length && !window.confirm('Trocar as etapas atuais pelo modelo?')) return
  funnel.replace(build())
}

function onDrop(target: number): void {
  if (dragFrom.value !== null) funnel.moveStage(dragFrom.value, target)
  dragFrom.value = null
}

function save(): void {
  if (problem.value || props.saving) return
  emit('save', funnelConfigForSave(draft.value))
}

function text(event: Event): string {
  return (event.target as HTMLInputElement).value
}
</script>

<template>
  <OmniEntityDrawer
    v-model="visible"
    mode="center"
    title="Configurar funil"
    :subtitle="agentName ? `Conduzido pela IA ${agentName}` : ''"
  >
    <div class="setup">
      <aside class="setup__side">
        <span class="setup__label">Modelos</span>
        <button
          v-for="template in FUNNEL_TEMPLATES"
          :key="template.id"
          type="button"
          class="setup__template"
          @click="applyTemplate(template.build)"
        >
          {{ template.label }}
        </button>
        <label class="setup__toggle">
          <USwitch
            :model-value="draft.enabled"
            :disabled="draft.stages.length === 0"
            @update:model-value="funnel.setEnabled"
          />
          <span>{{ draft.enabled ? 'IA conduzindo o funil' : 'Funil pausado' }}</span>
        </label>
        <p class="setup__hint">
          A IA conversa normalmente e só usa o que o cliente disse. Mover um card na mão sempre vale
          mais que a IA.
        </p>
      </aside>

      <div class="setup__main">
        <section class="setup__group">
          <header>
            <strong>Etapas ativas</strong>
            <span>O caminho do lead. Arraste para reordenar.</span>
          </header>
          <div
            v-for="item in openStages"
            :key="item.stage.key + item.index"
            @dragover.prevent
            @drop.prevent="onDrop(item.index)"
          >
            <OmniFunnelSetupStage
              :stage="item.stage"
              :color="funnelStageColor(draft, item.stage.key)"
              :removable="openStages.length > 1"
              draggable
              @dragstart="dragFrom = item.index"
              @patch="funnel.patchStage(item.index, $event)"
              @patch-field="(i, patch) => funnel.patchField(item.index, i, patch)"
              @add-field="funnel.addField(item.index)"
              @remove-field="funnel.removeField(item.index, $event)"
              @remove="funnel.removeStage(item.index)"
            />
          </div>
          <button type="button" class="setup__add" @click="funnel.addStage('open')">
            <UIcon name="i-lucide-plus" />
            Adicionar etapa
          </button>
        </section>

        <section class="setup__group">
          <header>
            <strong>Etapas de encerramento</strong>
            <span>Onde a conversa termina. A IA pode encerrar aqui.</span>
          </header>
          <OmniFunnelSetupStage
            v-for="item in closedStages"
            :key="item.stage.key + item.index"
            :stage="item.stage"
            :color="funnelStageColor(draft, item.stage.key)"
            :removable="item.stage.kind === 'lost' && lostStages.length > 1"
            @patch="funnel.patchStage(item.index, $event)"
            @remove="funnel.removeStage(item.index)"
          />
          <div class="setup__row">
            <button
              v-if="!closedStages.some((item) => item.stage.kind === 'won')"
              type="button"
              class="setup__add"
              @click="funnel.addStage('won')"
            >
              <UIcon name="i-lucide-plus" />
              Etapa de ganho
            </button>
            <button type="button" class="setup__add" @click="funnel.addStage('lost')">
              <UIcon name="i-lucide-plus" />
              Motivo de perda
            </button>
          </div>
        </section>

        <button type="button" class="setup__more" @click="showRules = !showRules">
          <UIcon :name="showRules ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'" />
          Objeções e sem resposta
        </button>
        <template v-if="showRules">
          <section class="setup__group">
            <header>
              <strong>Objeções</strong>
              <span>Quando o cliente disser algo assim, a IA responde com esta ideia.</span>
            </header>
            <div v-for="(item, index) in objectionRows" :key="index" class="setup__objection">
              <input
                :value="item.objection"
                maxlength="1000"
                placeholder="O cliente diz… (ex.: está caro)"
                @change="funnel.setObjection(index, { objection: text($event) })"
              />
              <input
                :value="item.response"
                maxlength="1000"
                placeholder="A IA responde… (ex.: parcelamos em 10x)"
                @change="funnel.setObjection(index, { response: text($event) })"
              />
              <button
                v-if="index < draft.objections.length"
                type="button"
                class="setup__x"
                aria-label="Remover objeção"
                @click="funnel.removeObjection(index)"
              >
                <UIcon name="i-lucide-x" />
              </button>
            </div>
          </section>
          <section class="setup__group">
            <header>
              <strong>Sem resposta</strong>
              <span>Só move o card. Nenhuma mensagem é enviada.</span>
            </header>
            <div class="setup__row">
              <span>Encerrar depois de</span>
              <input
                class="setup__hours"
                type="number"
                min="0"
                :max="FUNNEL_LIMITS.inactivityHours"
                :value="draft.inactivityHours"
                aria-label="Horas sem resposta"
                @change="funnel.setInactivity(Number(text($event)))"
              />
              <span>horas (0 = nunca) em</span>
              <select
                :value="draft.inactivityStageKey"
                :disabled="draft.inactivityHours <= 0"
                aria-label="Etapa de encerramento"
                @change="funnel.setInactivity(draft.inactivityHours, text($event))"
              >
                <option v-for="stage in lostStages" :key="stage.key" :value="stage.key">
                  {{ stage.name }}
                </option>
              </select>
            </div>
          </section>
        </template>
      </div>
    </div>

    <template #footer>
      <span v-if="problem" class="setup__problem" role="alert">{{ problem }}</span>
      <AppPanelButton variant="ghost" @click="close">Cancelar</AppPanelButton>
      <AppPanelButton variant="primary" :disabled="!!problem || saving" @click="save">
        {{ saving ? 'Salvando…' : saveLabel || 'Salvar' }}
      </AppPanelButton>
    </template>
  </OmniEntityDrawer>
</template>

<style scoped>
.setup {
  display: grid;
  grid-template-columns: 11rem minmax(0, 1fr);
  gap: 1.5rem;
  padding-top: 0.5rem;
}
.setup__side {
  display: grid;
  align-content: start;
  gap: 0.3rem;
}
.setup__label,
.setup__group header span,
.setup__hint {
  color: rgb(var(--muted));
  font-size: 0.75rem;
}
.setup__label {
  margin-bottom: 0.2rem;
  font-weight: 600;
}
.setup__template {
  padding: 0.4rem 0.5rem;
  border: 0;
  border-radius: 0.4rem;
  background: transparent;
  color: rgb(var(--text));
  font-size: 0.85rem;
  text-align: left;
  cursor: pointer;
}
.setup__template:hover {
  background: rgb(var(--surface-2));
}
.setup__toggle {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  margin-top: 1rem;
  color: rgb(var(--text));
  font-size: 0.8rem;
}
.setup__hint {
  margin: 0.4rem 0 0;
  line-height: 1.4;
}
.setup__main {
  display: grid;
  gap: 1.2rem;
  min-width: 0;
}
.setup__group {
  display: grid;
  gap: 0.45rem;
}
.setup__group header {
  display: grid;
  gap: 0.1rem;
}
.setup__group header strong {
  color: rgb(var(--text));
  font-size: 0.9rem;
}
.setup__add,
.setup__more {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.55rem 0.7rem;
  border: 1px dashed rgb(var(--border));
  border-radius: 0.5rem;
  background: transparent;
  color: rgb(var(--muted));
  font-size: 0.82rem;
  cursor: pointer;
}
.setup__add:hover,
.setup__more:hover {
  color: rgb(var(--text));
  border-color: rgb(var(--primary) / 0.5);
}
.setup__more {
  justify-self: start;
  border-style: solid;
}
.setup__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  color: rgb(var(--text));
  font-size: 0.82rem;
}
.setup__objection {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr) 1.8rem;
  gap: 0.4rem;
}
.setup__objection input,
.setup__row input,
.setup__row select {
  min-width: 0;
  padding: 0.4rem 0.55rem;
  border: 1px solid var(--line-soft);
  border-radius: 0.4rem;
  background: rgb(var(--surface-2) / 0.5);
  color: rgb(var(--text));
  font-size: 0.82rem;
}
.setup__hours {
  width: 5rem;
}
.setup__x {
  display: grid;
  place-items: center;
  border: 0;
  background: transparent;
  color: rgb(var(--muted));
  cursor: pointer;
}
.setup__problem {
  margin-right: auto;
  color: rgb(var(--danger));
  font-size: 0.8rem;
}
@media (max-width: 720px) {
  .setup {
    grid-template-columns: 1fr;
  }
  .setup__objection {
    grid-template-columns: 1fr 1.8rem;
  }
}
</style>
