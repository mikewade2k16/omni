<script setup lang="ts">
import { computed, ref } from 'vue'
import AppPanelButton from '~/components/ui/AppPanelButton.vue'
import { useAuthStore } from '~/stores/auth'
import { useUiStore } from '~/stores/ui'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'
import {
  BUYER_TYPE_LABEL,
  PLAYBOOK_ACTION_LABEL,
  PLAYBOOK_STATE_LABEL,
  emptyLead,
  formatBRL,
  playbookLabel,
  simulatePlaybook,
  type PlaybookConfig,
  type PlaybookLead,
  type PlaybookSimulateResult,
} from '~/domain/omnichannel/playbook'

// Conversa de teste com o cerebro hibrido. Usa o livro do formulario (mesmo sem salvar) e
// a chave/modelo da versao em edicao. A ficha do lead vai e volta a cada turno. Chama o
// modelo de verdade e consome o limite mensal, mas NAO envia mensagem a ninguem.
const props = defineProps<{
  agentId: string
  versionId: string
  playbook: PlaybookConfig
  disabled?: boolean
}>()

const auth = useAuthStore()
const ui = useUiStore()
const runtimeConfig = useRuntimeConfig()
const api = createApiRequest(runtimeConfig, () => auth.accessToken)

type Turn = { role: 'contact' | 'agent'; text: string; draft?: boolean }
const turns = ref<Turn[]>([])
const lead = ref<PlaybookLead>(emptyLead())
const draft = ref('')
const running = ref(false)
const last = ref<PlaybookSimulateResult | null>(null)
const totalCost = ref(0)

const canSend = computed(() => !props.disabled && !running.value && !!draft.value.trim())
const facts = computed(() => {
  const f = lead.value.facts
  return [
    ['Nome', f.name],
    ['Cidade', f.city],
    ['Como conheceu', f.origin],
    ['Necessidade', f.need],
    ['Prazo', f.deadline],
    ['Orçamento até', f.budgetMax > 0 ? formatBRL(f.budgetMax) : ''],
    ['Decide sozinho', f.decidesAlone],
  ].filter(([, value]) => value)
})

async function send(): Promise<void> {
  if (!canSend.value) return
  const text = draft.value.trim()
  turns.value.push({ role: 'contact', text })
  draft.value = ''
  running.value = true
  try {
    const result = await simulatePlaybook(api, props.agentId, {
      versionId: props.versionId || undefined,
      messages: turns.value.map((turn) => ({ role: turn.role, text: turn.text })),
      lead: lead.value,
      playbook: props.playbook,
    })
    last.value = result
    lead.value = result.lead
    totalCost.value += result.usage.costUsd || 0
    const parts = result.replies?.length ? result.replies : [result.reply]
    for (const part of parts) {
      turns.value.push({ role: 'agent', text: part, draft: result.status === 'draft' })
    }
  } catch (error) {
    turns.value.pop()
    draft.value = text
    ui.error(getApiErrorMessage(error, 'Não foi possível simular.'))
  } finally {
    running.value = false
  }
}

function reset(): void {
  turns.value = []
  lead.value = emptyLead()
  last.value = null
  totalCost.value = 0
}
</script>

<template>
  <div class="cfg-pbs">
    <p class="calendar-config__hint">
      Converse como se fosse o cliente. Usa o livro desta tela, mesmo sem salvar. Chama a IA de
      verdade e consome o limite mensal.
      <strong>Nada é enviado no WhatsApp.</strong>
    </p>

    <div class="cfg-pbs__chat" aria-live="polite">
      <p v-if="!turns.length" class="calendar-config__hint">
        Escreva a primeira mensagem do cliente.
      </p>
      <p
        v-for="(turn, index) in turns"
        :key="index"
        class="cfg-pbs__msg"
        :class="turn.role === 'contact' ? 'cfg-pbs__msg--in' : 'cfg-pbs__msg--out'"
      >
        <span v-if="turn.draft" class="cfg-pbs__tag">rascunho: a conferência recusou</span>
        {{ turn.text }}
      </p>
    </div>

    <div class="cfg-pbs__composer">
      <textarea
        v-model="draft"
        class="calendar-config__input calendar-config__textarea"
        placeholder="Mensagem do cliente"
        :disabled="disabled || running"
        @keydown.enter.exact.prevent="send"
      ></textarea>
      <div class="cfg-pbs__actions">
        <AppPanelButton variant="ghost" :disabled="running || !turns.length" @click="reset">
          Recomeçar
        </AppPanelButton>
        <AppPanelButton variant="primary" :disabled="!canSend" @click="send">
          {{ running ? 'Pensando…' : 'Enviar' }}
        </AppPanelButton>
      </div>
    </div>

    <section class="cfg-pbs__panel">
      <strong>Ficha do lead</strong>
      <span>
        {{ playbookLabel(PLAYBOOK_STATE_LABEL, lead.state) }} · nota {{ lead.score }}
        <template v-if="lead.temperature">· {{ lead.temperature }}</template>
        · tentativas {{ lead.attempts }}
        <template v-if="lead.buyerType">
          · cliente {{ playbookLabel(BUYER_TYPE_LABEL, lead.buyerType) }}
        </template>
      </span>
      <span v-for="[label, value] in facts" :key="label" class="calendar-config__hint">
        {{ label }}: {{ value }}
      </span>
      <span v-for="reason in lead.scoreReasons" :key="reason" class="calendar-config__hint">
        {{ reason }}
      </span>
    </section>

    <section v-if="last" class="cfg-pbs__panel">
      <strong>Caminho deste turno</strong>
      <span>
        1. A IA entendeu: {{ last.trace.understanding || last.trace.reading.intent }}
        <template v-if="last.trace.reading.productQuery">
          · procura "{{ last.trace.reading.productQuery }}"
        </template>
      </span>
      <span v-for="item in last.trace.tools || []" :key="item" class="calendar-config__hint">
        2. Consulta: {{ item }}
      </span>
      <span v-if="last.trace.catalogError">Catálogo com erro: {{ last.trace.catalogError }}</span>
      <span>
        3. Decisão da IA: {{ playbookLabel(PLAYBOOK_ACTION_LABEL, last.trace.decision.action) }}
        <template v-if="last.trace.decision.reason">({{ last.trace.decision.reason }})</template>
      </span>
      <span v-for="item in last.trace.decision.items" :key="item.id" class="calendar-config__hint">
        {{ item.name }} · {{ formatBRL(item.price) }}
      </span>
      <span v-for="item in last.trace.problems || []" :key="item" class="cfg-pbs__problem">
        Regra conferida pelo sistema: {{ item }}
      </span>
      <span v-if="last.trace.rewritten" class="calendar-config__hint">
        4. A IA decidiu de novo depois do aviso das regras.
      </span>
      <span class="calendar-config__hint">
        {{ last.usage.totalTokens }} tokens neste turno · custo da conversa US$
        {{ totalCost.toFixed(4) }}
      </span>
    </section>
  </div>
</template>

<style scoped>
.cfg-pbs {
  display: grid;
  gap: 0.7rem;
}

.cfg-pbs__chat {
  display: grid;
  gap: 0.4rem;
  max-height: 22rem;
  overflow-y: auto;
  padding: 0.6rem;
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.5);
}

.cfg-pbs__msg {
  max-width: 85%;
  margin: 0;
  padding: 0.45rem 0.65rem;
  border-radius: var(--radius-sm);
  font-size: 0.84rem;
  line-height: 1.4;
  white-space: pre-wrap;
}

.cfg-pbs__msg--in {
  justify-self: start;
  background: rgb(var(--surface-3, var(--surface-2)));
}

.cfg-pbs__msg--out {
  justify-self: end;
  background: rgb(var(--primary) / 0.14);
}

.cfg-pbs__tag {
  display: block;
  color: rgb(var(--warning));
  font-size: 0.72rem;
  font-weight: 700;
}

.cfg-pbs__composer {
  display: grid;
  gap: 0.4rem;
}

.cfg-pbs__actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.4rem;
}

.cfg-pbs__panel {
  display: grid;
  gap: 0.25rem;
  padding: 0.6rem;
  border-radius: var(--radius-sm);
  background: rgb(var(--surface-2) / 0.5);
  font-size: 0.8rem;
}

.cfg-pbs__problem {
  color: rgb(var(--warning));
}
</style>
