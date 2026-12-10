<script setup lang="ts">
import ObservabilityRecipientsField from '~/components/admin/observability/ObservabilityRecipientsField.vue'
import ObservabilitySettingsBlock from '~/components/admin/observability/ObservabilitySettingsBlock.vue'
import { useBlockSaver } from '~/composables/useObservabilitySettings'
import type { ObsSettings, ObsVPSReportSettings } from '~/types/observability-settings'
import { cloneJson, sameJson, WEEKDAY_OPTIONS } from '~/utils/observability/settings'

const props = defineProps<{
  settings: ObsSettings
  save: (key: 'vpsReports', value: object) => Promise<void>
}>()
const draft = ref<ObsVPSReportSettings>(cloneJson(props.settings.vpsReports))
watch(
  () => props.settings.vpsReports,
  (value) => {
    draft.value = cloneJson(value)
  },
)
const dirty = computed(() => !sameJson(draft.value, props.settings.vpsReports))
const saver = useBlockSaver()
const clocks = [
  { key: 'morning', label: 'Resumo da manhã' },
  { key: 'evening', label: 'Resumo da noite' },
  { key: 'weeklyTime', label: 'Horário do semanal' },
] as const
</script>

<template>
  <ObservabilitySettingsBlock
    title="Disponibilidade da VPS e dos sites"
    :summary="
      draft.enabled ? `${draft.morning} e ${draft.evening} · ${draft.timezone}` : 'Desligado'
    "
  >
    <USwitch v-model="draft.enabled" label="Enviar resumos de disponibilidade e acessos" />
    <p class="obs-hint">
      Inclui Omni, Crow e cardápios. Períodos sem medição ficam separados do tempo online e offline.
      Acessos são requisições HTTP, não visitantes únicos.
    </p>
    <div class="obs-fields">
      <div v-for="clock in clocks" :key="clock.key" class="obs-field">
        <label class="obs-field__label" :for="`obs-vps-${clock.key}`">{{ clock.label }}</label>
        <UInput :id="`obs-vps-${clock.key}`" v-model="draft[clock.key]" type="time" size="sm" />
        <p v-if="saver.fieldErrors.value[clock.key]" class="obs-hint obs-text--bad">
          {{ saver.fieldErrors.value[clock.key] }}
        </p>
      </div>
      <div class="obs-field">
        <label class="obs-field__label" for="obs-vps-zone">Fuso horário</label>
        <UInput id="obs-vps-zone" v-model="draft.timezone" size="sm" />
        <p class="obs-hint">Aracaju, Sergipe: America/Maceio.</p>
        <p v-if="saver.fieldErrors.value.timezone" class="obs-hint obs-text--bad">
          {{ saver.fieldErrors.value.timezone }}
        </p>
      </div>
      <div class="obs-field">
        <label class="obs-field__label" for="obs-vps-day">Dia do semanal</label>
        <select id="obs-vps-day" v-model.number="draft.weekday" class="obs-select">
          <option v-for="option in WEEKDAY_OPTIONS" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
        <p v-if="saver.fieldErrors.value.weekday" class="obs-hint obs-text--bad">
          {{ saver.fieldErrors.value.weekday }}
        </p>
      </div>
    </div>
    <USwitch v-model="draft.weeklyEnabled" label="Incluir relatório semanal da VPS" />
    <ObservabilityRecipientsField
      v-model="draft.recipients"
      label="Destinatários dos relatórios da VPS"
      hint="Vazio = destinatários configurados no supervisor. Telegram/ntfy seguem seus canais existentes."
      :error="saver.fieldErrors.value.recipients"
    />
    <p class="obs-hint">
      O envio depende do supervisor ativo na VPS. Salvar os horários não confirma instalação nem
      entrega. O relatório semanal de performance do Omni continua com sua configuração própria.
    </p>
    <div class="obs-toolbar">
      <UButton
        label="Salvar bloco"
        icon="i-lucide-save"
        size="sm"
        :disabled="!dirty"
        :loading="saver.saving.value"
        @click="saver.run(() => save('vpsReports', draft))"
      />
      <span
        v-if="saver.message.value"
        :class="['obs-hint', saver.failed.value ? 'obs-text--bad' : 'obs-text--good']"
      >
        {{ saver.message.value }}
      </span>
    </div>
  </ObservabilitySettingsBlock>
</template>
