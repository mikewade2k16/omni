<script setup lang="ts">
import { computed } from 'vue'
import {
  PLAYBOOK_ACTION_LABEL,
  PLAYBOOK_LEVEL_LABEL,
  playbookLabel,
  type PlaybookActionConfig,
} from '~/domain/omnichannel/playbook'

// Acoes do livro: o cerebro escolhe a acao; aqui se define COMO ela e escrita.
// Nivel 0 = texto pronto (nao chama IA), 1 = modelo da versao, 2 = modelo avancado.
const actions = defineModel<Record<string, PlaybookActionConfig>>({ required: true })
defineProps<{ disabled?: boolean }>()

const keys = computed(() =>
  Object.keys(actions.value).sort((a, b) =>
    playbookLabel(PLAYBOOK_ACTION_LABEL, a).localeCompare(playbookLabel(PLAYBOOK_ACTION_LABEL, b)),
  ),
)

function setLevel(key: string, raw: string): void {
  const current = actions.value[key]
  if (!current) return
  const level = Number(raw)
  current.level = level === 0 || level === 2 ? level : 1
}
</script>

<template>
  <section class="cfg-pba">
    <span class="calendar-config__field-label">Ações (o que a IA escreve em cada uma)</span>
    <details v-for="key in keys" :key="key" class="cfg-pba__item">
      <summary class="cfg-pba__head">
        <strong>{{ playbookLabel(PLAYBOOK_ACTION_LABEL, key) }}</strong>
        <span class="calendar-config__hint">
          {{ PLAYBOOK_LEVEL_LABEL[actions[key]?.level ?? 1] }}
        </span>
      </summary>
      <div v-if="actions[key]" class="cfg-pba__body">
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Quem escreve</span>
          <select
            :value="String(actions[key].level)"
            class="calendar-config__input"
            :disabled="disabled"
            @change="setLevel(key, ($event.target as HTMLSelectElement).value)"
          >
            <option
              v-for="(label, level) in PLAYBOOK_LEVEL_LABEL"
              :key="level"
              :value="String(level)"
            >
              {{ label }}
            </option>
          </select>
        </label>
        <label v-if="actions[key].level === 0" class="calendar-config__field">
          <span class="calendar-config__field-label">
            Texto pronto ({nome} vira o primeiro nome)
          </span>
          <textarea
            v-model="actions[key].template"
            class="calendar-config__input calendar-config__textarea"
            maxlength="1500"
            :disabled="disabled"
          ></textarea>
        </label>
        <label v-else class="calendar-config__field">
          <span class="calendar-config__field-label">Instrução para a IA</span>
          <textarea
            v-model="actions[key].instruction"
            class="calendar-config__input calendar-config__textarea"
            maxlength="1500"
            :disabled="disabled"
          ></textarea>
        </label>
      </div>
    </details>
  </section>
</template>

<style scoped>
.cfg-pba {
  display: grid;
  gap: 0.35rem;
}

.cfg-pba__item {
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.5);
}

.cfg-pba__head {
  display: flex;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.4rem 0.6rem;
  cursor: pointer;
  font-size: 0.8rem;
}

.cfg-pba__body {
  display: grid;
  gap: 0.5rem;
  padding: 0 0.6rem 0.6rem;
}
</style>
