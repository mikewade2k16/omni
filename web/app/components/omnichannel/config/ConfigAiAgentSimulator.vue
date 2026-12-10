<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import AppSelectField from '~/components/ui/AppSelectField.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import { simulateAgent } from '~/domain/omnichannel/config-api'
import type {
  OmniAgentVersion,
  OmniFunnelFieldValue,
  OmniSimMessage,
  OmniSimulateResult,
} from '~/domain/omnichannel/config-types'
import {
  funnelConfigFromVersion,
  funnelFieldLabel,
  funnelStageName,
} from '~/domain/omnichannel/funnel'

// Simulador mínimo (F9 C9.7). Manda messages[] (histórico) — é o que exercita a triagem.
// versionId ausente = versão publicada; para testar ANTES de publicar, escolha o rascunho.
// Mostra o traço (valid/validationErrors/extractedFields/matchedRule/wouldRoute/usage):
// prova "IA sugere, motor decide". A simulação chama o modelo, grava ai_runs e consome o
// limite mensal — mas NÃO envia mensagem ao cliente.
const props = defineProps<{
  agentId: string
  versions: OmniAgentVersion[]
  activeVersionId?: string | null
  disabled?: boolean
}>()

const auth = useAuthStore()
const ui = useUiStore()
const runtimeConfig = useRuntimeConfig()
const api = createApiRequest(runtimeConfig, () => auth.accessToken)

type Row = { role: 'contact' | 'agent'; text: string }
const messages = ref<Row[]>([{ role: 'contact', text: '' }])
const contactName = ref('')
const versionId = ref('')
const running = ref(false)
const result = ref<OmniSimulateResult | null>(null)

const ROLE_OPTIONS = [
  { value: 'contact', label: 'Cliente' },
  { value: 'agent', label: 'Atendente' },
]

const versionOptions = computed(() => [
  { value: '', label: 'Versão publicada (ativa)' },
  ...props.versions.map((v) => ({
    value: v.id,
    label: `v${v.version} — ${v.status}`,
    meta: `${v.provider}/${v.model}`,
  })),
])

// Funil da versao em teste: o administrador escolhe a etapa atual e os dados ja coletados
// para exercitar cada fase sem conversa real. "Aplicar proposta" avanca o estado como o Go faria.
const testedVersion = computed(
  () =>
    props.versions.find((v) => v.id === versionId.value) ||
    props.versions.find((v) => v.id === props.activeVersionId) ||
    null,
)
const funnel = computed(() => funnelConfigFromVersion(testedVersion.value?.funnelConfig))
const funnelActive = computed(() => funnel.value.enabled && funnel.value.stages.length > 0)
const funnelStage = ref('')
const funnelFields = ref<Record<string, string>>({})
const funnelStageOptions = computed(() => [
  { value: 'none', label: 'Lead novo (sem card)' },
  ...funnel.value.stages.map((stage) => ({ value: stage.key, label: stage.name })),
])
const funnelFieldDefs = computed(() => funnel.value.stages.flatMap((stage) => stage.extract))
watch(funnel, () => {
  funnelStage.value = ''
  funnelFields.value = {}
})

function funnelState() {
  if (!funnelActive.value || !funnelStage.value) return undefined
  const stage = funnel.value.stages.find((item) => item.key === funnelStage.value)
  const fields: Record<string, OmniFunnelFieldValue> = {}
  for (const [key, value] of Object.entries(funnelFields.value)) {
    if (value.trim()) fields[key] = { value: value.trim(), source: 'user' }
  }
  return {
    stageKey: funnelStage.value,
    status: (stage?.kind || 'open') as 'open' | 'won' | 'lost',
    fields,
  }
}

const proposal = computed(() => result.value?.funnel || null)
const proposalFields = computed(() =>
  Object.entries(proposal.value?.fields || {}).map(([key, item]) => ({
    key,
    label: funnelFieldLabel(funnel.value, key),
    value: item.value,
    evidence: item.evidence || '',
    blocked: Boolean(funnelFields.value[key]?.trim()),
  })),
)

function applyProposal(): void {
  const p = proposal.value
  if (!p) return
  const next = { ...funnelFields.value }
  for (const [key, item] of Object.entries(p.fields || {})) {
    if (!next[key]?.trim()) next[key] = item.value
  }
  funnelFields.value = next
  if (p.stageKey) funnelStage.value = p.stageKey
  else if (!funnelStage.value) funnelStage.value = funnel.value.stages[0]?.key || ''
}

const canRun = computed(
  () => !props.disabled && !running.value && messages.value.some((m) => m.text.trim()),
)

function addRow(): void {
  const lastRole = messages.value[messages.value.length - 1]?.role
  messages.value.push({ role: lastRole === 'contact' ? 'agent' : 'contact', text: '' })
}
function removeRow(index: number): void {
  messages.value.splice(index, 1)
  if (messages.value.length === 0) messages.value.push({ role: 'contact', text: '' })
}
function setRole(row: Row, value: string): void {
  row.role = value === 'agent' ? 'agent' : 'contact'
}

const prettyOutput = computed(() => {
  if (!result.value) return ''
  try {
    return JSON.stringify(result.value.output, null, 2)
  } catch {
    return String(result.value.output)
  }
})

const extractedEntries = computed(() =>
  Object.entries(result.value?.extractedFields || {}).map(([k, v]) => ({
    key: k,
    value: typeof v === 'object' ? JSON.stringify(v) : String(v),
  })),
)

async function run(): Promise<void> {
  if (!canRun.value) return
  running.value = true
  try {
    const payload: OmniSimMessage[] = messages.value
      .filter((m) => m.text.trim())
      .map((m) => ({ role: m.role, text: m.text.trim() }))
    result.value = await simulateAgent(api, props.agentId, {
      versionId: versionId.value || undefined,
      messages: payload,
      contact: contactName.value.trim() ? { name: contactName.value.trim() } : undefined,
      funnel: funnelState(),
    })
  } catch (error) {
    // 409 acionável (ai_limit_exceeded / ai_provider_not_configured) chega com mensagem própria.
    ui.error(getApiErrorMessage(error, 'Não foi possível simular.'))
  } finally {
    running.value = false
  }
}
</script>

<template>
  <div class="cfg-sim">
    <p class="cfg-sim__note">
      A simulação chama o modelo de verdade, grava auditoria e consome o limite mensal de IA.
      <strong>Não envia mensagem ao cliente.</strong>
    </p>

    <div class="cfg-grid">
      <AppSelectField
        class="cfg-field"
        label="Versão a testar"
        :model-value="versionId"
        :options="versionOptions"
        :disabled="disabled"
        @update:model-value="versionId = $event"
      />
      <label class="cfg-field">
        <span class="cfg-field__label">Nome do contato (opcional)</span>
        <input v-model="contactName" class="cfg-input" type="text" :disabled="disabled" />
      </label>
    </div>

    <section v-if="funnelActive" class="cfg-sim__funnel">
      <span class="cfg-field__label">Estado do funil antes desta mensagem</span>
      <div class="cfg-grid">
        <AppSelectField
          class="cfg-field"
          label="Etapa atual"
          :model-value="funnelStage || 'none'"
          :options="funnelStageOptions"
          :disabled="disabled"
          @update:model-value="funnelStage = $event === 'none' ? '' : String($event)"
        />
      </div>
      <div v-if="funnelStage && funnelFieldDefs.length" class="cfg-grid">
        <label v-for="field in funnelFieldDefs" :key="field.key" class="cfg-field">
          <span class="cfg-field__label">{{ field.label }} (já sabemos)</span>
          <input
            v-model="funnelFields[field.key]"
            class="cfg-input"
            type="text"
            placeholder="vazio = a IA ainda precisa descobrir"
            :disabled="disabled"
          />
        </label>
      </div>
    </section>

    <div class="cfg-sim__msgs">
      <span class="cfg-field__label">Histórico da conversa</span>
      <div v-for="(m, i) in messages" :key="i" class="cfg-sim__row">
        <AppSelectField
          :model-value="m.role"
          :options="ROLE_OPTIONS"
          :disabled="disabled"
          @update:model-value="setRole(m, $event)"
        />
        <input
          v-model="m.text"
          class="cfg-input"
          type="text"
          placeholder="mensagem"
          :disabled="disabled"
        />
        <button class="cfg-sim__del" type="button" :disabled="disabled" @click="removeRow(i)">
          remover
        </button>
      </div>
      <AppPanelButton variant="ghost" :disabled="disabled" @click="addRow">
        + mensagem
      </AppPanelButton>
    </div>

    <div class="cfg-sim__foot">
      <span v-if="!canRun && !running" class="cfg-sim__hint">
        Escreva ao menos uma mensagem para simular.
      </span>
      <AppPanelButton variant="primary" :disabled="!canRun" @click="run">
        {{ running ? 'Simulando…' : 'Simular' }}
      </AppPanelButton>
    </div>

    <section v-if="result" class="cfg-sim__result">
      <div class="cfg-sim__badges">
        <span class="cfg-sim__badge" :class="result.valid ? 'is-ok' : 'is-bad'">
          {{ result.valid ? 'Saída válida' : 'Saída inválida' }}
        </span>
        <span class="cfg-sim__badge is-muted">esquema {{ result.schemaVersion || '—' }}</span>
      </div>

      <div v-if="result.replyDraft" class="cfg-sim__reply">
        <span class="cfg-field__label">A IA responderia (não enviado)</span>
        <p>{{ result.replyDraft }}</p>
      </div>

      <div v-if="funnelActive" class="cfg-sim__proposal">
        <span class="cfg-field__label">Funil — proposta da IA</span>
        <p>
          <strong>Etapa:</strong>
          {{
            proposal?.stageKey
              ? `${funnelStageName(funnel, funnelStage)} → ${funnelStageName(funnel, proposal.stageKey)}`
              : `fica em ${funnelStageName(funnel, funnelStage || funnel.stages[0]?.key || '')}`
          }}
          <span v-if="proposal?.reason" class="cfg-sim__hint">— {{ proposal.reason }}</span>
        </p>
        <ul v-if="proposalFields.length">
          <li v-for="f in proposalFields" :key="f.key">
            <strong>{{ f.label }}:</strong>
            {{ f.value }}
            <em v-if="f.evidence" class="cfg-sim__hint">“{{ f.evidence }}”</em>
            <span v-if="f.blocked" class="cfg-sim__hint">(mantido o valor humano)</span>
          </li>
        </ul>
        <p v-else class="cfg-sim__hint">Nenhum dado novo nesta mensagem.</p>
        <p v-if="proposal?.rejected?.length" class="cfg-sim__errors">
          Descartado (fora do treinamento): {{ proposal.rejected.join(', ') }}
        </p>
        <AppPanelButton variant="ghost" :disabled="disabled" @click="applyProposal">
          Aplicar proposta e continuar a conversa
        </AppPanelButton>
      </div>

      <p v-if="result.validationErrors.length" class="cfg-sim__errors">
        {{ result.validationErrors.join(' · ') }}
      </p>

      <div class="cfg-sim__trace">
        <div class="cfg-sim__trace-item">
          <span class="cfg-field__label">Regra que casou</span>
          <span>
            {{
              result.matchedRule
                ? `${result.matchedRule.name} (prioridade ${result.matchedRule.priority})`
                : 'nenhuma — cai no fallback/unrouted'
            }}
          </span>
        </div>
        <div class="cfg-sim__trace-item">
          <span class="cfg-field__label">Fila destino (motor decidiria)</span>
          <span>{{ result.wouldRoute?.queueId || 'não roteada (unrouted)' }}</span>
        </div>
        <div class="cfg-sim__trace-item">
          <span class="cfg-field__label">Custo</span>
          <span>
            {{ result.usage.totalTokens }} tokens · US$ {{ result.usage.costUsd.toFixed(4) }}
          </span>
        </div>
      </div>

      <div v-if="extractedEntries.length" class="cfg-sim__fields">
        <span class="cfg-field__label">Campos extraídos</span>
        <ul>
          <li v-for="f in extractedEntries" :key="f.key">
            <strong>{{ f.key }}:</strong>
            {{ f.value }}
          </li>
        </ul>
      </div>

      <details class="cfg-sim__raw">
        <summary>Saída bruta do modelo</summary>
        <pre>{{ prettyOutput }}</pre>
      </details>
    </section>
  </div>
</template>

<style scoped>
.cfg-sim {
  display: grid;
  gap: 0.75rem;
}

.cfg-sim__note {
  margin: 0;
  padding: 0.5rem 0.65rem;
  border: 1px solid rgb(var(--border) / 0.8);
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.6);
  color: rgb(var(--text));
  font-size: 0.78rem;
  line-height: 1.35;
}

.cfg-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 0.75rem;
}

.cfg-field {
  display: grid;
  gap: 0.3rem;
  min-width: 0;
}

.cfg-field__label {
  font-size: 0.72rem;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
  color: rgb(var(--muted));
}

.cfg-input {
  min-height: 36px;
  padding: 0 0.75rem;
  border: 1px solid var(--line-soft);
  border-radius: var(--radius-sm);
  background: rgb(var(--surface));
  color: rgb(var(--text));
  font-size: 0.82rem;
}

.cfg-input:focus {
  outline: none;
  border-color: rgb(var(--primary) / 0.6);
}

.cfg-input:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.cfg-sim__msgs {
  display: grid;
  gap: 0.5rem;
}

.cfg-sim__row {
  display: grid;
  grid-template-columns: 160px minmax(0, 1fr) auto;
  gap: 0.5rem;
  align-items: center;
}

.cfg-sim__del {
  background: transparent;
  border: 0;
  color: rgb(var(--danger));
  font-size: 0.76rem;
  cursor: pointer;
}

.cfg-sim__del:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.cfg-sim__foot {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.75rem;
}

.cfg-sim__hint {
  color: rgb(var(--muted));
  font-size: 0.76rem;
}

.cfg-sim__result {
  display: grid;
  gap: 0.6rem;
  padding-top: 0.6rem;
  border-top: 1px solid rgb(var(--border) / 0.6);
}

.cfg-sim__badges {
  display: flex;
  gap: 0.5rem;
}

.cfg-sim__badge {
  padding: 0.15rem 0.5rem;
  border-radius: 999px;
  font-size: 0.74rem;
  font-weight: 700;
}

.cfg-sim__badge.is-ok {
  background: rgb(var(--success) / 0.16);
  color: rgb(var(--success));
}

.cfg-sim__badge.is-bad {
  background: rgb(var(--danger) / 0.16);
  color: rgb(var(--danger));
}

.cfg-sim__badge.is-muted {
  background: rgb(var(--surface-2));
  color: rgb(var(--muted));
}

.cfg-sim__errors {
  margin: 0;
  color: rgb(var(--danger));
  font-size: 0.8rem;
}

.cfg-sim__trace {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 0.6rem;
}

.cfg-sim__trace-item {
  display: grid;
  gap: 0.2rem;
  font-size: 0.82rem;
  color: rgb(var(--text));
}

.cfg-sim__fields ul {
  margin: 0.2rem 0 0;
  padding-left: 1.1rem;
  font-size: 0.82rem;
  color: rgb(var(--text));
}

.cfg-sim__funnel,
.cfg-sim__reply,
.cfg-sim__proposal {
  display: grid;
  gap: 0.45rem;
  padding: 0.55rem 0.65rem;
  border: 1px solid rgb(var(--primary) / 0.25);
  border-radius: var(--radius-sm);
  background: rgb(var(--primary) / 0.05);
  font-size: 0.82rem;
  color: rgb(var(--text));
}

.cfg-sim__reply p,
.cfg-sim__proposal p {
  margin: 0;
  white-space: pre-wrap;
}

.cfg-sim__proposal ul {
  margin: 0;
  padding-left: 1.1rem;
}

.cfg-sim__raw pre {
  margin: 0.3rem 0 0;
  padding: 0.6rem;
  overflow-x: auto;
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.7);
  color: rgb(var(--text));
  font-size: 0.76rem;
}
</style>
