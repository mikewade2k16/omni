<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import AppToggleSwitch from '~/components/ui/AppToggleSwitch.vue'
import {
  PLAYBOOK_NAME_USE_LABEL,
  PLAYBOOK_PERSONALITY_LABEL,
  PLAYBOOK_PHOTO_MODE_LABEL,
  PLAYBOOK_PRICE_APPROACH_LABEL,
  fetchPlaybookStyleDefaults,
  type PlaybookConfig,
  type PlaybookStyle,
} from '~/domain/omnichannel/playbook'
import { useAuthStore } from '~/stores/auth'
import { createApiRequest } from '~/utils/api-client'

// Jeito de conversar do livro: temperamento, quando falar de preco, esperar a pessoa e os
// textos de estilo e de descoberta que vao no prompt. Texto igual ao padrao fica vazio no
// livro, para acompanhar as melhorias do padrao do sistema.
const model = defineModel<PlaybookConfig>({ required: true })
defineProps<{ disabled?: boolean }>()

const auth = useAuthStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)
const defaults = ref<PlaybookStyle>({ writing: '', elicitation: '' })

onMounted(async () => {
  try {
    defaults.value = await fetchPlaybookStyleDefaults(api)
  } catch {
    // Sem os padroes, os campos so ficam vazios (vazio = padrao do sistema).
  }
})

function styleField(key: keyof PlaybookStyle) {
  return computed({
    get: () => model.value.style?.[key] || defaults.value[key],
    set: (value: string) => {
      const style = { writing: '', elicitation: '', ...(model.value.style || {}) }
      style[key] = value.trim() === defaults.value[key].trim() ? '' : value
      model.value.style = style
    },
  })
}
const writing = styleField('writing')
const elicitation = styleField('elicitation')

const personality = computed({
  get: () => model.value.personality || 'simpatico',
  set: (value: string) => (model.value.personality = value),
})
const priceApproach = computed({
  get: () => model.value.priceApproach || 'gerar_valor',
  set: (value: string) => (model.value.priceApproach = value),
})
const silence = computed(() => model.value.silence || { enabled: false, seconds: 90, maxNudges: 1 })
function setSilence(patch: Partial<NonNullable<PlaybookConfig['silence']>>): void {
  model.value.silence = { ...silence.value, ...patch }
}
const length = computed(() => model.value.length || { maxMessages: 2, maxChars: 160 })
function setLength(patch: Partial<NonNullable<PlaybookConfig['length']>>): void {
  model.value.length = { ...length.value, ...patch }
}
const nameUse = computed({
  get: () => model.value.nameUse || 'raramente',
  set: (value: string) => (model.value.nameUse = value),
})
const photoMode = computed({
  get: () => model.value.photoMode || 'automatica',
  set: (value: string) => (model.value.photoMode = value),
})
function restore(key: keyof PlaybookStyle): void {
  model.value.style = { writing: '', elicitation: '', ...(model.value.style || {}), [key]: '' }
}
</script>

<template>
  <div class="cfg-pbc">
    <div class="calendar-config__grid2">
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Temperamento</span>
        <select v-model="personality" class="calendar-config__input" :disabled="disabled">
          <option v-for="(label, key) in PLAYBOOK_PERSONALITY_LABEL" :key="key" :value="key">
            {{ label }}
          </option>
        </select>
        <small class="calendar-config__hint">
          Em todos, a IA entra no tom de quem brinca antes de seguir a venda.
        </small>
      </label>
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Quando falar de preço</span>
        <select v-model="priceApproach" class="calendar-config__input" :disabled="disabled">
          <option v-for="(label, key) in PLAYBOOK_PRICE_APPROACH_LABEL" :key="key" :value="key">
            {{ label }}
          </option>
        </select>
        <small class="calendar-config__hint">
          Preço cedo demais assusta: caro ou barato demais para o que a pessoa precisa.
        </small>
      </label>
    </div>

    <div class="cfg-pbc__silence">
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Mensagens por resposta (1 a 3)</span>
        <input
          :value="length.maxMessages"
          class="calendar-config__input"
          type="number"
          min="1"
          max="3"
          :disabled="disabled"
          @change="setLength({ maxMessages: Number(($event.target as HTMLInputElement).value) })"
        />
      </label>
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Caracteres por mensagem (60 a 240)</span>
        <input
          :value="length.maxChars"
          class="calendar-config__input"
          type="number"
          min="60"
          max="240"
          :disabled="disabled"
          @change="setLength({ maxChars: Number(($event.target as HTMLInputElement).value) })"
        />
      </label>
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Chamar a pessoa pelo nome</span>
        <select v-model="nameUse" class="calendar-config__input" :disabled="disabled">
          <option v-for="(label, key) in PLAYBOOK_NAME_USE_LABEL" :key="key" :value="key">
            {{ label }}
          </option>
        </select>
      </label>
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Foto do produto</span>
        <select v-model="photoMode" class="calendar-config__input" :disabled="disabled">
          <option v-for="(label, key) in PLAYBOOK_PHOTO_MODE_LABEL" :key="key" :value="key">
            {{ label }}
          </option>
        </select>
      </label>
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Fotos e fichas por resposta (1 a 10)</span>
        <input
          :value="model.maxAttachments || 2"
          class="calendar-config__input"
          type="number"
          min="1"
          max="10"
          :disabled="disabled"
          @change="model.maxAttachments = Number(($event.target as HTMLInputElement).value)"
        />
      </label>
      <label class="calendar-config__field">
        <span class="calendar-config__field-label">Esperar depois de foto sem texto (s)</span>
        <input
          :value="model.mediaWaitSeconds ?? 0"
          class="calendar-config__input"
          type="number"
          min="0"
          max="120"
          :disabled="disabled"
          @change="model.mediaWaitSeconds = Number(($event.target as HTMLInputElement).value)"
        />
      </label>
      <small class="calendar-config__hint">
        Foto, vídeo ou arquivo sem legenda: a IA espera esse tempo para a pessoa explicar (áudio ou
        texto) antes de responder. 0 = responde na hora.
      </small>
      <small class="calendar-config__hint">
        O sistema garante esses limites: corta o que passar e tira o nome repetido. Na retomada
        depois do silêncio vai sempre uma mensagem só.
      </small>
    </div>

    <div class="cfg-pbc__silence">
      <AppToggleSwitch
        :model-value="silence.enabled"
        :disabled="disabled"
        label="Responder e esperar a pessoa"
        @update:model-value="setSilence({ enabled: Boolean($event) })"
      />
      <template v-if="silence.enabled">
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Esperar (segundos)</span>
          <input
            :value="silence.seconds"
            class="calendar-config__input"
            type="number"
            min="20"
            max="86400"
            :disabled="disabled"
            @change="setSilence({ seconds: Number(($event.target as HTMLInputElement).value) })"
          />
        </label>
        <label class="calendar-config__field">
          <span class="calendar-config__field-label">Retomadas seguidas (1 a 3)</span>
          <input
            :value="silence.maxNudges"
            class="calendar-config__input"
            type="number"
            min="1"
            max="3"
            :disabled="disabled"
            @change="setSilence({ maxNudges: Number(($event.target as HTMLInputElement).value) })"
          />
        </label>
      </template>
      <small class="calendar-config__hint">
        Sem resposta nesse tempo, a IA decide se manda uma mensagem curta para retomar ou se
        continua esperando. Não use em número pessoal.
      </small>
    </div>

    <label class="calendar-config__field">
      <span class="calendar-config__field-label">Como escrever no WhatsApp</span>
      <textarea
        v-model="writing"
        class="calendar-config__input calendar-config__textarea cfg-pbc__text"
        :disabled="disabled"
      ></textarea>
    </label>
    <div class="calendar-config__section-actions">
      <AppPanelButton
        variant="ghost"
        :disabled="disabled || !model.style?.writing"
        @click="restore('writing')"
      >
        Voltar ao texto padrão
      </AppPanelButton>
    </div>

    <label class="calendar-config__field">
      <span class="calendar-config__field-label">Como descobrir dados sem interrogatório</span>
      <textarea
        v-model="elicitation"
        class="calendar-config__input calendar-config__textarea cfg-pbc__text"
        :disabled="disabled"
      ></textarea>
    </label>
    <div class="calendar-config__section-actions">
      <AppPanelButton
        variant="ghost"
        :disabled="disabled || !model.style?.elicitation"
        @click="restore('elicitation')"
      >
        Voltar ao texto padrão
      </AppPanelButton>
    </div>
  </div>
</template>

<style scoped>
.cfg-pbc {
  display: grid;
  gap: 0.75rem;
}

.cfg-pbc__silence {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
  align-items: end;
  gap: 0.6rem;
}

.cfg-pbc__silence .calendar-config__hint {
  grid-column: 1 / -1;
}

.cfg-pbc__text {
  min-height: 11rem;
}
</style>
