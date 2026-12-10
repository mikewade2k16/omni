<script setup lang="ts">
import { UIcon } from '#components'
import { computed } from 'vue'
import type { Message } from '~/types'
import { failureReason } from '~/domain/omnichannel/cloud'
import { formatBytesAsMb } from '~/composables/omnichannel/useOmnichannelInboxShared'
import {
  canResendServerMessage,
  getOutboundUpload,
  isResendingServerMessage,
  outboundUploadPercent,
  resendServerMessage,
} from '~/composables/omnichannel/useOutboundUploads'

// Estado de envio de uma mensagem de saida, como no WhatsApp: anel com a porcentagem do
// upload (cancelavel), "processando" quando o arquivo ja subiu, e falha com o motivo e
// "Tentar novamente". Falha local reenvia o mesmo arquivo; falha no provedor pede ao back.
const props = defineProps<{ message: Message; canManage: boolean }>()

const RING_RADIUS = 15
const RING_LENGTH = 2 * Math.PI * RING_RADIUS

const upload = computed(() => getOutboundUpload(props.message.id))
const percent = computed(() => outboundUploadPercent(upload.value))
const ringOffset = computed(() => RING_LENGTH * (1 - percent.value / 100))
const sizeLabel = computed(() => {
  const entry = upload.value
  if (!entry || entry.total <= 0) return ''
  return `${formatBytesAsMb(entry.loaded)} de ${formatBytesAsMb(entry.total)}`
})

const isOutbound = computed(() => props.message.direction === 'OUTBOUND')
const isLocalFailure = computed(() => upload.value?.phase === 'failed')
const serverFailed = computed(
  () => isOutbound.value && props.message.status === 'FAILED' && !upload.value,
)
// O back so reenfileira mensagem humana; IA e eco do aparelho nao tem reenvio pelo painel.
const canResendOnServer = computed(
  () =>
    serverFailed.value &&
    props.canManage &&
    canResendServerMessage() &&
    !String(props.message.id).startsWith('temp-') &&
    (props.message.origin === 'human' || !props.message.origin),
)
const resending = computed(() => isResendingServerMessage(props.message.id))
const failureText = computed(() => {
  if (isLocalFailure.value) return upload.value?.error || 'Falha ao enviar o arquivo.'
  if (!serverFailed.value) return ''
  return failureReason(props.message.providerErrorCode) || 'Não foi possível enviar.'
})

function retry() {
  if (isLocalFailure.value) {
    upload.value?.retry?.()
    return
  }
  void resendServerMessage(props.message.id, props.message.conversationId)
}
</script>

<template>
  <div
    v-if="upload && upload.phase !== 'failed'"
    class="outbound-send-state"
    role="status"
    aria-live="polite"
  >
    <button
      v-if="upload.phase === 'uploading' && upload.cancel"
      type="button"
      class="outbound-send-state__ring"
      :aria-label="`Cancelar envio (${percent}%)`"
      title="Cancelar envio"
      @click="upload.cancel?.()"
    >
      <svg viewBox="0 0 36 36" aria-hidden="true">
        <circle class="outbound-send-state__track" cx="18" cy="18" :r="RING_RADIUS" />
        <circle
          class="outbound-send-state__bar"
          cx="18"
          cy="18"
          :r="RING_RADIUS"
          :stroke-dasharray="RING_LENGTH"
          :stroke-dashoffset="ringOffset"
        />
      </svg>
      <UIcon name="i-lucide-x" class="outbound-send-state__cancel-icon" />
    </button>
    <UIcon
      v-else
      name="i-lucide-loader-circle"
      class="outbound-send-state__spinner"
      aria-hidden="true"
    />
    <div class="outbound-send-state__text">
      <span v-if="upload.phase === 'uploading'" class="outbound-send-state__title">
        Enviando {{ percent }}%
      </span>
      <span v-else class="outbound-send-state__title">Processando no servidor...</span>
      <span v-if="upload.phase === 'uploading' && sizeLabel" class="outbound-send-state__detail">
        {{ sizeLabel }}
      </span>
    </div>
  </div>

  <div
    v-else-if="failureText"
    class="outbound-send-state outbound-send-state--failed"
    role="alert"
  >
    <UIcon name="i-lucide-circle-alert" class="outbound-send-state__fail-icon" aria-hidden="true" />
    <span class="outbound-send-state__reason">{{ failureText }}</span>
    <div v-if="isLocalFailure || canResendOnServer" class="outbound-send-state__actions">
      <button
        type="button"
        class="outbound-send-state__action"
        :disabled="resending"
        @click="retry"
      >
        <UIcon name="i-lucide-rotate-cw" aria-hidden="true" />
        {{ resending ? 'Reenviando...' : 'Tentar novamente' }}
      </button>
      <button
        v-if="isLocalFailure && upload?.cancel"
        type="button"
        class="outbound-send-state__action outbound-send-state__action--ghost"
        @click="upload?.cancel?.()"
      >
        Descartar
      </button>
    </div>
  </div>
</template>

<style scoped lang="scss">
.outbound-send-state {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  margin-top: 0.45rem;
  padding: 0.45rem 0.6rem;
  border-radius: 0.6rem;
  background: rgb(var(--surface-2) / 0.6);
  font-size: 0.78rem;
  color: rgb(var(--text));

  &--failed {
    flex-wrap: wrap;
    color: rgb(var(--danger));
    background: rgb(var(--danger) / 0.08);
  }
}

.outbound-send-state__ring {
  position: relative;
  flex-shrink: 0;
  width: 2.25rem;
  height: 2.25rem;
  padding: 0;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: rgb(var(--text));
  cursor: pointer;

  svg {
    width: 100%;
    height: 100%;
    transform: rotate(-90deg);
  }

  &:hover .outbound-send-state__track {
    stroke: rgb(var(--muted) / 0.45);
  }

  &:focus-visible {
    outline: 2px solid rgb(var(--primary));
    outline-offset: 2px;
  }
}

.outbound-send-state__track,
.outbound-send-state__bar {
  fill: none;
  stroke-width: 3;
}

.outbound-send-state__track {
  stroke: rgb(var(--muted) / 0.25);
}

.outbound-send-state__bar {
  stroke: rgb(var(--primary));
  stroke-linecap: round;
  transition: stroke-dashoffset 0.2s linear;
}

.outbound-send-state__cancel-icon {
  position: absolute;
  inset: 0;
  margin: auto;
  width: 0.95rem;
  height: 0.95rem;
}

.outbound-send-state__spinner {
  flex-shrink: 0;
  width: 1.25rem;
  height: 1.25rem;
  color: rgb(var(--primary));
  animation: outbound-send-spin 0.9s linear infinite;
}

.outbound-send-state__text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.outbound-send-state__title {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.outbound-send-state__detail {
  color: rgb(var(--muted));
  font-variant-numeric: tabular-nums;
}

.outbound-send-state__fail-icon {
  flex-shrink: 0;
  width: 1rem;
  height: 1rem;
}

.outbound-send-state__reason {
  flex: 1 1 10rem;
  min-width: 0;
}

.outbound-send-state__actions {
  display: flex;
  gap: 0.4rem;
}

.outbound-send-state__action {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.3rem 0.6rem;
  border: 1px solid rgb(var(--danger) / 0.4);
  border-radius: 0.45rem;
  background: transparent;
  color: inherit;
  font: inherit;
  font-weight: 600;
  cursor: pointer;

  &:disabled {
    opacity: 0.6;
    cursor: progress;
  }

  &--ghost {
    border-color: transparent;
    color: rgb(var(--muted));
  }
}

@keyframes outbound-send-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .outbound-send-state__spinner {
    animation-duration: 2.4s;
  }

  .outbound-send-state__bar {
    transition: none;
  }
}
</style>
