<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { OmniFunnelConfig } from '~/domain/omnichannel/config-types'
import type { LeadFeedMessage } from '~/domain/omnichannel/funnel-api'
import {
  funnelFieldLabel,
  funnelStageColor,
  funnelStageName,
  leadActorLabel,
  leadEventLabel,
  shortDate,
  type LeadCardEvent,
} from '~/domain/omnichannel/funnel'

// Feed do card: mensagens da conversa + historico do funil numa linha do tempo so, do mais
// antigo ao mais novo, com a nota interna no rodape (padrao "Nota: digite aqui").
const props = defineProps<{
  events: LeadCardEvent[]
  messages: LeadFeedMessage[]
  config?: OmniFunnelConfig
  contactName: string
  busy?: boolean
}>()
const emit = defineEmits<{ note: [text: string] }>()

const note = ref('')
const scroller = ref<HTMLElement | null>(null)

type FeedItem =
  | { kind: 'message'; id: string; at: string; message: LeadFeedMessage }
  | { kind: 'event'; id: string; at: string; event: LeadCardEvent }

const items = computed(() => {
  const list: FeedItem[] = [
    ...props.messages.map((message) => ({
      kind: 'message' as const,
      id: `m-${message.id}`,
      at: message.createdAt,
      message,
    })),
    ...props.events.map((event) => ({
      kind: 'event' as const,
      id: `e-${event.id}`,
      at: event.createdAt,
      event,
    })),
  ]
  return list.sort((a, b) => Date.parse(a.at) - Date.parse(b.at))
})

const groups = computed(() => {
  const out: Array<{ day: string; items: FeedItem[] }> = []
  for (const item of items.value) {
    const day = new Date(item.at).toLocaleDateString('pt-BR', { day: '2-digit', month: 'long' })
    const last = out[out.length - 1]
    if (last?.day === day) last.items.push(item)
    else out.push({ day, items: [item] })
  }
  return out
})

function messageText(message: LeadFeedMessage): string {
  if (message.content?.trim()) return message.content
  if (message.mediaFileName) return `📎 ${message.mediaFileName}`
  return message.messageType ? `[${message.messageType.toLowerCase()}]` : '[mídia]'
}

function eventExtra(event: LeadCardEvent): string {
  const payload = event.payload || {}
  const parts: string[] = []
  if (payload.reason === 'alteracao_manual_recente') parts.push('um atendente mexeu no card antes')
  else if (typeof payload.reason === 'string' && payload.reason) parts.push(payload.reason)
  if (typeof payload.note === 'string' && payload.note) parts.push(payload.note)
  if (Array.isArray(payload.keys) && payload.keys.length) {
    parts.push(payload.keys.map((key) => funnelFieldLabel(props.config, String(key))).join(', '))
  }
  return parts.join(' · ')
}

function submit(): void {
  const text = note.value.trim()
  if (!text || props.busy) return
  emit('note', text)
  note.value = ''
}

watch(
  () => items.value.length,
  async () => {
    await nextTick()
    if (scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
  },
  { immediate: true },
)
</script>

<template>
  <section class="feed">
    <div ref="scroller" class="feed__scroll">
      <p v-if="!items.length" class="feed__empty">Nada por aqui ainda.</p>
      <div v-for="group in groups" :key="group.day" class="feed__group">
        <span class="feed__day">{{ group.day }}</span>
        <template v-for="item in group.items" :key="item.id">
          <div
            v-if="item.kind === 'message'"
            class="feed__msg"
            :class="item.message.direction === 'OUTBOUND' ? 'is-out' : 'is-in'"
          >
            <span class="feed__meta">
              {{ shortDate(item.at) }} ·
              {{ item.message.direction === 'OUTBOUND' ? 'Nós' : contactName || 'Cliente' }}
            </span>
            <p>{{ messageText(item.message) }}</p>
          </div>
          <div v-else class="feed__event" :class="`is-${item.event.actorType}`">
            <span class="feed__meta">{{ shortDate(item.at) }}</span>
            <span class="feed__actor">{{ leadActorLabel(item.event) }}</span>
            <span>{{ leadEventLabel(item.event.kind) }}</span>
            <span
              v-if="item.event.toStage"
              class="feed__badge"
              :style="{ background: funnelStageColor(config, item.event.toStage) }"
            >
              {{ funnelStageName(config, item.event.toStage) }}
            </span>
            <span v-if="item.event.fromStage" class="feed__muted">
              de {{ funnelStageName(config, item.event.fromStage) }}
            </span>
            <span v-if="eventExtra(item.event)" class="feed__muted">
              — {{ eventExtra(item.event) }}
            </span>
          </div>
        </template>
      </div>
    </div>
    <form class="feed__composer" @submit.prevent="submit">
      <span class="feed__composer-kind">Nota:</span>
      <input
        v-model="note"
        maxlength="2000"
        placeholder="digite aqui (só a equipe vê)"
        :disabled="busy"
        aria-label="Nota interna"
      />
      <button type="submit" :disabled="busy || !note.trim()">Salvar</button>
    </form>
  </section>
</template>

<style scoped>
.feed {
  display: grid;
  grid-template-rows: 1fr auto;
  min-height: 0;
  background: rgb(var(--surface-2) / 0.45);
}
.feed__scroll {
  display: grid;
  align-content: start;
  gap: 0.8rem;
  min-height: 0;
  padding: 0.9rem 1rem;
  overflow-y: auto;
}
.feed__empty {
  color: rgb(var(--muted));
  font-size: 0.82rem;
}
.feed__group {
  display: grid;
  gap: 0.45rem;
}
.feed__day {
  justify-self: center;
  padding: 0.1rem 0.7rem;
  border: 1px solid rgb(var(--border) / 0.7);
  border-radius: 999px;
  background: rgb(var(--surface));
  color: rgb(var(--muted));
  font-size: 0.72rem;
}
.feed__msg {
  display: grid;
  gap: 0.1rem;
  max-width: 82%;
  padding: 0.4rem 0.6rem;
  border-radius: 0.6rem;
  background: rgb(var(--surface));
  color: rgb(var(--text));
  font-size: 0.82rem;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.06);
}
.feed__msg.is-out {
  justify-self: end;
  background: rgb(var(--primary) / 0.12);
}
.feed__msg p {
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.feed__event {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.35rem;
  color: rgb(var(--text));
  font-size: 0.78rem;
}
.feed__meta,
.feed__muted {
  color: rgb(var(--muted));
  font-size: 0.72rem;
}
.feed__actor {
  font-weight: 600;
}
.feed__event.is-ai .feed__actor {
  color: rgb(var(--primary));
}
.feed__badge {
  padding: 0.05rem 0.45rem;
  border-radius: 0.3rem;
  color: #1f2430;
  font-size: 0.72rem;
  font-weight: 600;
}
.feed__composer {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  margin: 0 0.8rem 0.8rem;
  padding: 0.45rem 0.6rem;
  border: 1px solid rgb(var(--border) / 0.7);
  border-radius: 0.5rem;
  background: rgb(var(--surface));
}
.feed__composer-kind {
  color: rgb(var(--primary));
  font-size: 0.85rem;
  font-weight: 600;
  text-decoration: underline;
}
.feed__composer input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: rgb(var(--text));
  font-size: 0.85rem;
}
.feed__composer input:focus {
  outline: none;
}
.feed__composer button {
  padding: 0.25rem 0.7rem;
  border: 0;
  border-radius: 0.4rem;
  background: rgb(var(--primary));
  color: white;
  font-size: 0.78rem;
  cursor: pointer;
}
.feed__composer button:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}
</style>
