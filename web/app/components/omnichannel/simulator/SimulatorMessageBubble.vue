<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  fetchSimulatorMedia,
  simulatorTime,
  type SimulatorMessage,
} from '~/domain/omnichannel/simulator'
import { useAuthStore } from '~/stores/auth'
import { createApiRequest } from '~/utils/api-client'

// Bolha do celular de teste: texto, foto, audio, video ou arquivo. A midia vem do mesmo
// endpoint autenticado do Inbox (com escopo de conta), carregada uma vez por mensagem.
const props = defineProps<{ message: SimulatorMessage; conversationId: string }>()

const auth = useAuthStore()
const api = createApiRequest(useRuntimeConfig(), () => auth.accessToken)
const objectUrl = ref('')
const failed = ref(false)

const kind = computed(() => (props.message.type || 'TEXT').toUpperCase())
const hasMedia = computed(() => kind.value !== 'TEXT' && Boolean(props.message.mediaUrl))
const who = computed(() => {
  if (!props.message.fromMe) return ''
  if (props.message.origin === 'ai') return 'IA'
  if (props.message.origin === 'human') return 'Atendente'
  return 'Loja'
})

async function loadMedia(): Promise<void> {
  if (!hasMedia.value || objectUrl.value) return
  try {
    const blob = await fetchSimulatorMedia(api, props.conversationId, props.message.id)
    objectUrl.value = URL.createObjectURL(blob)
  } catch {
    failed.value = true
  }
}

onMounted(() => void loadMedia())
onBeforeUnmount(() => {
  if (objectUrl.value) URL.revokeObjectURL(objectUrl.value)
})
</script>

<template>
  <div class="sim-msg" :class="message.fromMe ? 'sim-msg--store' : 'sim-msg--me'">
    <span v-if="who" class="sim-msg__who">{{ who }}</span>
    <template v-if="kind !== 'TEXT'">
      <span v-if="!message.mediaUrl" class="sim-msg__media-wait">Recebendo arquivo…</span>
      <span v-else-if="failed" class="sim-msg__media-wait">Não foi possível abrir o arquivo.</span>
      <img
        v-else-if="kind === 'IMAGE' && objectUrl"
        :src="objectUrl"
        :alt="message.fileName || 'Foto'"
        class="sim-msg__image"
      />
      <audio v-else-if="kind === 'AUDIO' && objectUrl" :src="objectUrl" controls></audio>
      <video
        v-else-if="kind === 'VIDEO' && objectUrl"
        :src="objectUrl"
        controls
        class="sim-msg__image"
      ></video>
      <a
        v-else-if="objectUrl"
        :href="objectUrl"
        :download="message.fileName || 'arquivo'"
        class="sim-msg__file"
        target="_blank"
        rel="noopener"
      >
        <UIcon name="i-lucide-file-text" />
        {{ message.fileName || 'Arquivo' }}
      </a>
    </template>
    <span v-if="message.text" class="sim-msg__text">{{ message.text }}</span>
    <span class="sim-msg__time">{{ simulatorTime(message.createdAt) }}</span>
  </div>
</template>

<style scoped>
.sim-msg {
  display: grid;
  gap: 0.15rem;
  max-width: 80%;
  padding: 0.5rem 0.7rem;
  border-radius: 0.8rem;
  font-size: 0.88rem;
  white-space: pre-wrap;
}

.sim-msg--me {
  align-self: flex-end;
  background: rgb(var(--primary) / 0.16);
  color: rgb(var(--text));
}

.sim-msg--store {
  align-self: flex-start;
  background: rgb(var(--surface-2));
  color: rgb(var(--text));
}

.sim-msg__who {
  color: rgb(var(--primary));
  font-size: 0.72rem;
  font-weight: 700;
}

.sim-msg__time {
  justify-self: end;
  color: rgb(var(--muted));
  font-size: 0.68rem;
}

.sim-msg__image {
  max-width: 100%;
  max-height: 18rem;
  border-radius: 0.6rem;
}

.sim-msg__file {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  color: rgb(var(--primary));
  font-weight: 600;
}

.sim-msg__media-wait {
  color: rgb(var(--muted));
  font-size: 0.8rem;
}
</style>
