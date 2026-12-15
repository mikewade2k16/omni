<script setup lang="ts">
import { computed } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import {
  emptySituation,
  MAX_SITUATION_INSTRUCTIONS,
  MAX_SITUATIONS,
  MAX_SITUATIONS_APPLIED,
  parseKeywords,
  SITUATION_CONTACT_LABEL,
  situationKeyFromName,
  uniqueSituationKey,
  type PromptSituation,
  type PromptSituationsConfig,
  type SituationChannel,
  type SituationContact,
} from '~/domain/omnichannel/prompt-situations'

// Situacoes: instrucoes extras que entram no prompt so quando o contexto casa (contato novo
// ou recorrente, canal, etapa do funil, palavra na ultima mensagem). A ordem importa: no
// maximo tres por turno, das primeiras para as ultimas.
const model = defineModel<PromptSituationsConfig>({ required: true })
const props = defineProps<{
  disabled?: boolean
  stages: Array<{ key: string; name: string }>
  savedKeys: string[]
}>()

const CHANNELS: Array<{ value: SituationChannel; label: string }> = [
  { value: 'WHATSAPP', label: 'WhatsApp' },
  { value: 'INSTAGRAM', label: 'Instagram' },
]
const contacts = Object.keys(SITUATION_CONTACT_LABEL) as SituationContact[]
const activeCount = computed(() => model.value.items.filter((item) => item.enabled).length)

function update(index: number, patch: Partial<PromptSituation>): void {
  const items = model.value.items.slice()
  const current = items[index]
  if (!current) return
  items[index] = { ...current, ...patch }
  model.value = { items }
}

function updateWhen(index: number, patch: Partial<PromptSituation['when']>): void {
  const current = model.value.items[index]
  if (current) update(index, { when: { ...current.when, ...patch } })
}

function rename(index: number, name: string): void {
  const current = model.value.items[index]
  if (!current) return
  // Chave publicada fica fixa (aparece nos registros de execucao); rascunho acompanha o nome.
  if (props.savedKeys.includes(current.key)) {
    update(index, { name })
    return
  }
  const others = model.value.items.filter((_, i) => i !== index).map((item) => item.key)
  update(index, { name, key: uniqueSituationKey(situationKeyFromName(name), others) })
}

function toggleList<T extends string>(values: T[], value: T): T[] {
  return values.includes(value) ? values.filter((item) => item !== value) : [...values, value]
}

function add(): void {
  const keys = model.value.items.map((item) => item.key)
  model.value = { items: [...model.value.items, emptySituation(keys)] }
}

function remove(index: number): void {
  model.value = { items: model.value.items.filter((_, i) => i !== index) }
}

function move(index: number, delta: number): void {
  const target = index + delta
  const items = model.value.items.slice()
  const [item] = items.splice(index, 1)
  if (!item || target < 0 || target > items.length) return
  items.splice(target, 0, item)
  model.value = { items }
}
</script>

<template>
  <details class="calendar-config__collapse">
    <summary class="calendar-config__collapse-head">Situações ({{ activeCount }} ativas)</summary>
    <div class="calendar-config__collapse-body cfg-sit">
      <p class="calendar-config__hint">
        O prompt principal vale sempre. Cada situação soma instruções só quando o atendimento casa
        com ela. Entram até {{ MAX_SITUATIONS_APPLIED }} por resposta, na ordem desta lista.
      </p>

      <article
        v-for="(item, index) in model.items"
        :key="index"
        class="cfg-sit__item"
        :class="{ 'is-off': !item.enabled }"
      >
        <header class="cfg-sit__head">
          <label class="calendar-config__check">
            <input
              type="checkbox"
              :checked="item.enabled"
              :disabled="disabled"
              @change="update(index, { enabled: ($event.target as HTMLInputElement).checked })"
            />
            <span>Ativa</span>
          </label>
          <input
            class="calendar-config__input cfg-sit__name"
            :value="item.name"
            maxlength="80"
            placeholder="Nome (ex.: Cliente pede orçamento)"
            :disabled="disabled"
            @input="rename(index, ($event.target as HTMLInputElement).value)"
          />
          <div class="cfg-sit__order">
            <button
              type="button"
              title="Subir"
              :disabled="disabled || index === 0"
              @click="move(index, -1)"
            >
              <UIcon name="i-lucide-arrow-up" />
            </button>
            <button
              type="button"
              title="Descer"
              :disabled="disabled || index === model.items.length - 1"
              @click="move(index, 1)"
            >
              <UIcon name="i-lucide-arrow-down" />
            </button>
            <button type="button" title="Remover" :disabled="disabled" @click="remove(index)">
              <UIcon name="i-lucide-trash-2" />
            </button>
          </div>
        </header>

        <div class="calendar-config__grid2">
          <label class="calendar-config__field">
            <span class="calendar-config__field-label">Quem</span>
            <select
              class="calendar-config__input"
              :value="item.when.contact"
              :disabled="disabled"
              @change="
                updateWhen(index, {
                  contact: ($event.target as HTMLSelectElement).value as SituationContact,
                })
              "
            >
              <option v-for="contact in contacts" :key="contact" :value="contact">
                {{ SITUATION_CONTACT_LABEL[contact] }}
              </option>
            </select>
          </label>
          <div class="calendar-config__field">
            <span class="calendar-config__field-label">Canal (vazio = todos)</span>
            <div class="cfg-sit__chips">
              <label
                v-for="channel in CHANNELS"
                :key="channel.value"
                class="calendar-config__check"
              >
                <input
                  type="checkbox"
                  :checked="item.when.channels.includes(channel.value)"
                  :disabled="disabled"
                  @change="
                    updateWhen(index, { channels: toggleList(item.when.channels, channel.value) })
                  "
                />
                <span>{{ channel.label }}</span>
              </label>
            </div>
          </div>
        </div>

        <div v-if="stages.length" class="calendar-config__field">
          <span class="calendar-config__field-label">Etapa do funil (vazio = todas)</span>
          <div class="cfg-sit__chips">
            <label v-for="stage in stages" :key="stage.key" class="calendar-config__check">
              <input
                type="checkbox"
                :checked="item.when.funnelStages.includes(stage.key)"
                :disabled="disabled"
                @change="
                  updateWhen(index, { funnelStages: toggleList(item.when.funnelStages, stage.key) })
                "
              />
              <span>{{ stage.name }}</span>
            </label>
          </div>
        </div>

        <label class="calendar-config__field">
          <span class="calendar-config__field-label">
            Palavras na última mensagem do cliente (separe por vírgula; vazio = qualquer)
          </span>
          <input
            class="calendar-config__input"
            :value="item.when.keywords.join(', ')"
            placeholder="preço, valor, orçamento"
            :disabled="disabled"
            @change="
              updateWhen(index, {
                keywords: parseKeywords(($event.target as HTMLInputElement).value),
              })
            "
          />
        </label>

        <label class="calendar-config__field">
          <span class="calendar-config__field-label">O que a IA deve fazer nessa situação</span>
          <textarea
            class="calendar-config__input calendar-config__textarea"
            :value="item.instructions"
            :maxlength="MAX_SITUATION_INSTRUCTIONS"
            placeholder="Ex.: confirme o produto e a quantidade antes de falar de valores."
            :disabled="disabled"
            @input="update(index, { instructions: ($event.target as HTMLTextAreaElement).value })"
          ></textarea>
        </label>
      </article>

      <AppPanelButton
        variant="ghost"
        :disabled="disabled || model.items.length >= MAX_SITUATIONS"
        @click="add"
      >
        Adicionar situação
      </AppPanelButton>
    </div>
  </details>
</template>

<style scoped>
.cfg-sit {
  display: flex;
  flex-direction: column;
  gap: 0.8rem;
}
.cfg-sit__item {
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
  padding: 0.75rem;
  border: 1px solid rgb(var(--border) / 0.6);
  border-left: 3px solid rgb(var(--primary));
  border-radius: 0.7rem;
  background: rgb(var(--surface-2) / 0.35);
}
.cfg-sit__item.is-off {
  border-left-color: rgb(var(--muted));
  opacity: 0.75;
}
.cfg-sit__head {
  display: flex;
  align-items: center;
  gap: 0.6rem;
}
.cfg-sit__name {
  flex: 1;
  min-width: 0;
}
.cfg-sit__order {
  display: flex;
  gap: 0.15rem;
}
.cfg-sit__order button {
  display: grid;
  place-items: center;
  width: 1.9rem;
  height: 1.9rem;
  border: 0;
  border-radius: 0.45rem;
  background: transparent;
  color: rgb(var(--muted));
  cursor: pointer;
}
.cfg-sit__order button:hover:not(:disabled) {
  background: rgb(var(--surface-2));
  color: rgb(var(--text));
}
.cfg-sit__order button:disabled {
  opacity: 0.4;
  cursor: default;
}
.cfg-sit__chips {
  display: flex;
  flex-wrap: wrap;
  gap: 0.3rem 0.9rem;
}
</style>
