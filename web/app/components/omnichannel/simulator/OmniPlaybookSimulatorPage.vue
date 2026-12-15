<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import OmnichannelModuleTabs from '~/components/omnichannel/OmnichannelModuleTabs.vue'
import SimulatorChatList from '~/components/omnichannel/simulator/SimulatorChatList.vue'
import SimulatorMessageBubble from '~/components/omnichannel/simulator/SimulatorMessageBubble.vue'
import SimulatorRecorder from '~/components/omnichannel/simulator/SimulatorRecorder.vue'
import {
  clearSimulator,
  fetchSimulatorChannels,
  fetchSimulatorChats,
  fetchSimulatorMessages,
  sendSimulatorMedia,
  sendSimulatorMessage,
  simulatorChatTitle,
  stageLabel,
  type SimulatorChannel,
  type SimulatorChat,
  type SimulatorMessage,
} from '~/domain/omnichannel/simulator'
import { useAuthStore } from '~/stores/auth'
import { createApiRequest, getApiErrorMessage } from '~/utils/api-client'

// Simulador (/omnichannel?view=simulador): o celular dos clientes de teste. Cada mensagem
// entra pelo atendimento real (numero de teste, provider mock): IA, Inbox, card no Funil e
// handoff sao os de verdade. O lado da loja e o Inbox/Funil de sempre. Nada vai ao WhatsApp.
const props = withDefaults(defineProps<{ active?: boolean }>(), { active: true })

const auth = useAuthStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)

const channels = ref<SimulatorChannel[]>([])
const channelId = ref('')
const chats = ref<SimulatorChat[]>([])
const openContact = ref('') // '' = atendimento novo (ainda sem telefone)
const messages = ref<SimulatorMessage[]>([])
const draft = ref('')
const sending = ref(false)
const loaded = ref(false)
const error = ref('')
const thread = ref<HTMLElement | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
let timer: ReturnType<typeof setInterval> | null = null

const channel = computed(() => channels.value.find((item) => item.id === channelId.value) || null)
const openChat = computed(
  () => chats.value.find((item) => item.contact === openContact.value) || null,
)
const waitingReply = computed(() => {
  const last = messages.value[messages.value.length - 1]
  return Boolean(last && !last.fromMe && openChat.value?.state === 'ai_active')
})

async function refreshChats(): Promise<void> {
  if (!channelId.value) return
  chats.value = await fetchSimulatorChats(api, channelId.value)
}

async function refreshMessages(): Promise<void> {
  const chat = openChat.value
  if (!channelId.value || !chat) {
    if (!openContact.value) messages.value = []
    return
  }
  const next = await fetchSimulatorMessages(api, channelId.value, chat.conversationId)
  const grew =
    next.length !== messages.value.length ||
    next.some((item, index) => item.mediaUrl !== messages.value[index]?.mediaUrl)
  messages.value = next
  if (grew) {
    await nextTick()
    thread.value?.scrollTo({ top: thread.value.scrollHeight })
  }
}

async function tick(): Promise<void> {
  try {
    await refreshChats()
    await refreshMessages()
  } catch (cause) {
    error.value = getApiErrorMessage(cause, 'Não foi possível atualizar o simulador.')
  }
}

async function load(): Promise<void> {
  error.value = ''
  try {
    channels.value = await fetchSimulatorChannels(api)
    if (!channelId.value) channelId.value = channels.value[0]?.id || ''
    await tick()
    if (chats.value[0] && !openContact.value) openContact.value = chats.value[0].contact
    loaded.value = true
  } catch (cause) {
    error.value = getApiErrorMessage(cause, 'Não foi possível carregar o simulador.')
  }
}

function startNew(): void {
  openContact.value = ''
  messages.value = []
  draft.value = ''
}

function selectChat(chat: SimulatorChat): void {
  openContact.value = chat.contact
  messages.value = []
  void refreshMessages()
}

async function send(): Promise<void> {
  const text = draft.value.trim()
  if (!text || !channelId.value || sending.value) return
  sending.value = true
  error.value = ''
  try {
    const contact = await sendSimulatorMessage(api, channelId.value, text, openContact.value)
    draft.value = ''
    openContact.value = contact
    await tick()
  } catch (cause) {
    error.value = getApiErrorMessage(cause, 'Não foi possível enviar a mensagem.')
  } finally {
    sending.value = false
  }
}

// Anexo do cliente: foto, audio, video ou arquivo. O texto escrito vai como legenda.
async function sendFile(event: Event): Promise<void> {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (file) await sendMedia(file)
}

async function sendMedia(file: File): Promise<void> {
  if (!channelId.value || sending.value) return
  sending.value = true
  error.value = ''
  try {
    const contact = await sendSimulatorMedia(
      api,
      channelId.value,
      file,
      draft.value.trim(),
      openContact.value,
    )
    draft.value = ''
    openContact.value = contact
    await tick()
  } catch (cause) {
    error.value = getApiErrorMessage(cause, 'Não foi possível enviar o arquivo.')
  } finally {
    sending.value = false
  }
}

async function clearAll(): Promise<void> {
  if (!channelId.value) return
  if (!window.confirm('Apagar todas as conversas, contatos e cards criados por este simulador?'))
    return
  try {
    await clearSimulator(api, channelId.value)
    startNew()
    await tick()
  } catch (cause) {
    error.value = getApiErrorMessage(cause, 'Não foi possível limpar os testes.')
  }
}

function startPolling(): void {
  if (timer) return
  timer = setInterval(() => void tick(), 2000)
}

function stopPolling(): void {
  if (timer) clearInterval(timer)
  timer = null
}

watch(channelId, (value, previous) => {
  if (previous && value !== previous) {
    startNew()
    void tick()
  }
})
watch(
  () => props.active,
  (value) => {
    if (!value) return stopPolling()
    if (!loaded.value) void load()
    startPolling()
  },
  { immediate: true },
)
onBeforeUnmount(stopPolling)
</script>

<template>
  <section class="sim-page">
    <header class="sim-page__bar">
      <OmnichannelModuleTabs />
      <div class="sim-page__tools">
        <span class="sim-page__title">Simulador</span>
        <select
          v-if="channels.length > 1"
          v-model="channelId"
          class="calendar-config__input"
          aria-label="Número de teste"
        >
          <option v-for="item in channels" :key="item.id" :value="item.id">
            {{ item.displayName }}
          </option>
        </select>
        <span v-if="channel" class="sim-page__info">
          {{ channel.displayName }} · {{ channel.clientName || 'sem cliente' }} ·
          {{ channel.agentName || 'sem agente' }}
        </span>
        <NuxtLink class="sim-page__link" :to="{ path: '/omnichannel', query: { view: 'funil' } }">
          Ver funil
        </NuxtLink>
        <NuxtLink class="sim-page__link" :to="{ path: '/omnichannel' }">Ver inbox</NuxtLink>
      </div>
    </header>

    <p v-if="error" class="sim-page__warn">{{ error }}</p>
    <div v-if="loaded && !channel" class="sim-page__warn">
      <strong>Nenhum número de teste nesta conta.</strong>
      <span>
        O simulador usa um número com provedor de teste (mock) ligado a um cliente e a um agente.
      </span>
    </div>

    <div v-else-if="channel" class="sim-page__body">
      <SimulatorChatList
        :chats="chats"
        :open-contact="openContact"
        @new="startNew"
        @select="selectChat"
        @clear="clearAll"
      />

      <section class="sim-phone">
        <header class="sim-phone__head">
          <strong>{{ simulatorChatTitle(openChat) }}</strong>
          <span v-if="openChat">{{ stageLabel(openChat.stageKey) }} · {{ openChat.state }}</span>
          <span v-else>Você é um cliente novo: a loja não sabe seu nome nem seu número.</span>
        </header>
        <div ref="thread" class="sim-phone__thread">
          <p v-if="!messages.length" class="sim-phone__hint">
            Escreva como o cliente escreveria. A resposta chega pelo atendimento real.
          </p>
          <SimulatorMessageBubble
            v-for="message in messages"
            :key="message.id + (message.mediaUrl ? ':m' : '')"
            :message="message"
            :conversation-id="openChat?.conversationId || ''"
          />
          <p v-if="waitingReply" class="sim-phone__hint">A loja está respondendo…</p>
        </div>
        <form class="sim-phone__compose" @submit.prevent="send">
          <input
            ref="fileInput"
            type="file"
            class="sim-phone__file"
            accept="image/*,audio/*,video/*,application/pdf,.doc,.docx,.txt"
            @change="sendFile"
          />
          <button
            type="button"
            class="sim-phone__attach"
            :disabled="sending"
            title="Mandar foto, áudio ou arquivo (o texto vai como legenda)"
            aria-label="Anexar arquivo"
            @click="fileInput?.click()"
          >
            <UIcon name="i-lucide-paperclip" />
          </button>
          <SimulatorRecorder :disabled="sending" @recorded="sendMedia" @error="error = $event" />
          <textarea
            v-model="draft"
            class="calendar-config__input"
            rows="2"
            maxlength="4000"
            placeholder="Mensagem do cliente"
            @keydown.enter.exact.prevent="send"
          ></textarea>
          <button type="submit" class="sim-phone__send" :disabled="sending || !draft.trim()">
            <UIcon name="i-lucide-send" />
            Enviar
          </button>
        </form>
      </section>
    </div>
  </section>
</template>

<style scoped>
.sim-page {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.7rem;
  min-height: 0;
}

.sim-page__bar {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-height: 2.5rem;
}

.sim-page__tools {
  display: flex;
  flex: 1 1 auto;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.6rem;
  min-width: 0;
  min-height: 2.5rem;
  padding: 0.2rem 0.5rem;
  border: 1px solid rgb(var(--border) / 0.58);
  border-radius: 0.8rem;
  background: linear-gradient(110deg, rgb(var(--surface) / 0.72), rgb(var(--surface-2) / 0.46));
}

.sim-page__title {
  padding: 0.3rem 0.4rem;
  color: rgb(var(--text));
  font-size: 0.9rem;
  font-weight: 700;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.sim-page__info {
  flex: 1 1 auto;
  color: rgb(var(--muted));
  font-size: 0.82rem;
}

.sim-page__link {
  color: rgb(var(--primary));
  font-size: 0.82rem;
}

.sim-page__warn {
  display: grid;
  gap: 0.3rem;
  padding: 0.8rem 1rem;
  border: 1px solid rgb(var(--warning) / 0.5);
  border-radius: var(--radius-sm);
  color: rgb(var(--text));
}

.sim-page__body {
  display: grid;
  flex: 1;
  grid-template-columns: minmax(14rem, 18rem) minmax(0, 40rem);
  justify-content: center;
  gap: 0.8rem;
  min-height: 0;
}

.sim-phone__send {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  padding: 0.5rem 0.8rem;
  border-radius: var(--radius-sm);
  background: rgb(var(--primary));
  color: rgb(var(--primary-foreground));
  font-size: 0.85rem;
  font-weight: 600;
}

.sim-phone__send:disabled {
  opacity: 0.5;
}

.sim-phone {
  display: flex;
  flex-direction: column;
  min-height: 0;
  border: 1px solid rgb(var(--border) / 0.58);
  border-radius: 1rem;
  background: rgb(var(--surface) / 0.6);
}

.sim-phone__head {
  display: grid;
  gap: 0.1rem;
  padding: 0.7rem 1rem;
  border-bottom: 1px solid rgb(var(--border) / 0.5);
  color: rgb(var(--muted));
  font-size: 0.78rem;
}

.sim-phone__head strong {
  color: rgb(var(--text));
  font-size: 0.95rem;
}

.sim-phone__thread {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.45rem;
  min-height: 12rem;
  padding: 0.9rem;
  overflow-y: auto;
}

.sim-phone__hint {
  align-self: center;
  color: rgb(var(--muted));
  font-size: 0.8rem;
}

.sim-phone__compose {
  display: flex;
  align-items: flex-end;
  gap: 0.5rem;
  padding: 0.7rem;
  border-top: 1px solid rgb(var(--border) / 0.5);
}

.sim-phone__file {
  display: none;
}

.sim-phone__attach {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0.55rem;
  border: 1px solid rgb(var(--border) / 0.6);
  border-radius: var(--radius-sm);
  color: rgb(var(--muted));
}

.sim-phone__attach:disabled {
  opacity: 0.5;
}

.sim-phone__compose textarea {
  flex: 1;
  resize: none;
}

@media (width <= 760px) {
  .sim-page__body {
    grid-template-columns: 1fr;
  }
}
</style>
