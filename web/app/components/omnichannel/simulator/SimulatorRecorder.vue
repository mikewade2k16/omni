<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'

// Gravar audio no simulador, como no WhatsApp: clica no microfone, fala, clica de novo para
// enviar (ou no X para descartar). Sai um arquivo ogg/webm com opus, que a transcricao aceita.
defineProps<{ disabled?: boolean }>()
const emit = defineEmits<{ recorded: [file: File]; error: [message: string] }>()

const recording = ref(false)
const seconds = ref(0)
let recorder: MediaRecorder | null = null
let stream: MediaStream | null = null
let chunks: Blob[] = []
let timer: ReturnType<typeof setInterval> | null = null
let discard = false

const MAX_SECONDS = 300

function pickMime(): string {
  const options = ['audio/ogg;codecs=opus', 'audio/webm;codecs=opus', 'audio/webm']
  return options.find((type) => MediaRecorder.isTypeSupported(type)) || ''
}

async function start(): Promise<void> {
  if (typeof MediaRecorder === 'undefined' || !navigator.mediaDevices?.getUserMedia) {
    emit('error', 'Este navegador não grava áudio.')
    return
  }
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true })
  } catch {
    emit('error', 'Sem acesso ao microfone. Libere o microfone para este site.')
    return
  }
  const mimeType = pickMime()
  recorder = new MediaRecorder(stream, mimeType ? { mimeType } : undefined)
  chunks = []
  discard = false
  recorder.ondataavailable = (event) => {
    if (event.data.size > 0) chunks.push(event.data)
  }
  recorder.onstop = finish
  recorder.start()
  recording.value = true
  seconds.value = 0
  timer = setInterval(() => {
    seconds.value += 1
    if (seconds.value >= MAX_SECONDS) stop(false)
  }, 1000)
}

function finish(): void {
  const type = (recorder?.mimeType || 'audio/webm').split(';')[0] || 'audio/webm'
  release()
  if (discard || chunks.length === 0) return
  const ext = type.includes('ogg') ? 'ogg' : 'webm'
  const blob = new Blob(chunks, { type })
  chunks = []
  emit('recorded', new File([blob], `audio-${Date.now()}.${ext}`, { type }))
}

function stop(cancel: boolean): void {
  discard = cancel
  if (recorder && recorder.state !== 'inactive') recorder.stop()
  else release()
}

function release(): void {
  if (timer) clearInterval(timer)
  timer = null
  stream?.getTracks().forEach((track) => track.stop())
  stream = null
  recording.value = false
}

function elapsed(): string {
  const m = Math.floor(seconds.value / 60)
  const s = String(seconds.value % 60).padStart(2, '0')
  return `${m}:${s}`
}

onBeforeUnmount(() => stop(true))
</script>

<template>
  <div class="sim-rec">
    <template v-if="recording">
      <button
        type="button"
        class="sim-rec__btn"
        title="Descartar áudio"
        aria-label="Descartar áudio"
        @click="stop(true)"
      >
        <UIcon name="i-lucide-x" />
      </button>
      <span class="sim-rec__time" aria-live="polite">
        <span class="sim-rec__dot"></span>
        {{ elapsed() }}
      </span>
      <button
        type="button"
        class="sim-rec__btn sim-rec__btn--send"
        title="Enviar áudio"
        aria-label="Enviar áudio"
        @click="stop(false)"
      >
        <UIcon name="i-lucide-send" />
      </button>
    </template>
    <button
      v-else
      type="button"
      class="sim-rec__btn"
      :disabled="disabled"
      title="Gravar áudio"
      aria-label="Gravar áudio"
      @click="start"
    >
      <UIcon name="i-lucide-mic" />
    </button>
  </div>
</template>

<style scoped>
.sim-rec {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
}

.sim-rec__btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0.55rem;
  border: 1px solid rgb(var(--border) / 0.6);
  border-radius: var(--radius-sm);
  color: rgb(var(--muted));
}

.sim-rec__btn:disabled {
  opacity: 0.5;
}

.sim-rec__btn--send {
  border-color: rgb(var(--primary));
  background: rgb(var(--primary));
  color: rgb(var(--primary-foreground));
}

.sim-rec__time {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  font-variant-numeric: tabular-nums;
  font-size: 0.85rem;
}

.sim-rec__dot {
  width: 0.5rem;
  height: 0.5rem;
  border-radius: 50%;
  background: rgb(var(--danger));
}
</style>
