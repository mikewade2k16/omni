<script setup lang="ts">
import { UAvatar, UButton, UIcon } from '#components'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import InboxAudioMessagePlayer from './InboxAudioMessagePlayer.vue'
import InboxDocumentCard from './InboxDocumentCard.vue'
import InboxMessageContactCard from './InboxMessageContactCard.vue'
import InboxMessageActionMenu from './InboxMessageActionMenu.vue'
import InboxOutboundSendState from './InboxOutboundSendState.vue'
import OmniMediaViewer, { type OmniMediaViewerItem } from '~/components/ui/OmniMediaViewer.vue'

const {
  item,
  isGroupConversation,
  showOutboundOperatorLabel,
  currentUserId,
  canManageConversation,
  selectionMode,
  isMessageSelected,
  onSetReply,
  onStartMessageSelection,
  onToggleMessageSelection,
  onDeleteMessageForMe,
  onDeleteMessageForAll,
  onForwardMessage,
  messageRowId,
  resolveMessageAvatarUrl,
  resolveMessageAuthor,
  getInitials,
  getReplyPreview,
  hasReplyJumpTarget,
  onReplyPreviewClick,
  getReplyAuthorLabel,
  shouldShowReplyTypeMeta,
  getReplyTypeIcon,
  getMediaTypeLabel,
  getReplyPreviewText,
  hasUnsupportedNotice,
  getUnsupportedLabel,
  buildUnsupportedOpenUrl,
  hasImagePreview,
  isImageFailed,
  getMessageMediaUrl,
  getMessageAudioPreviewUrl,
  getMessageImagePreviewUrl,
  isImagePreviewLoading,
  isAudioPreviewLoading,
  requestImagePreview,
  requestAudioPreview,
  markImageFailed,
  isMediaActionLoading,
  resolveMediaState,
  isMediaFailed,
  getMediaRetryError,
  retryMessageMedia,
  openMessageMedia,
  downloadMessageMedia,
  hasVideoPreview,
  hasAudioPreview,
  isVoiceNoteMessage,
  isAudioFileMessage,
  resolveAudioAvatarUrl,
  hasDocumentPreview,
  resolveMessageFileName,
  hasPendingMediaPreview,
  getPendingMediaLabel,
  getMessageContactCard,
  onOpenMessageContact,
  onSaveMessageContact,
  getMessageLinkPreview,
  shouldRenderMessageText,
  renderMessageHtml,
  getRenderedMessageText,
  onMessageTextClick,
  getReactionBadges,
  buildReactionMenuItems,
  toggleReactionBadge,
  formatTime,
  isMentionAlertMessage,
  resolveOutboundOperatorLabel,
} = defineProps([
  'item',
  'isGroupConversation',
  'showOutboundOperatorLabel',
  'currentUserId',
  'canManageConversation',
  'selectionMode',
  'isMessageSelected',
  'onSetReply',
  'onStartMessageSelection',
  'onToggleMessageSelection',
  'onDeleteMessageForMe',
  'onDeleteMessageForAll',
  'onForwardMessage',
  'messageRowId',
  'resolveMessageAvatarUrl',
  'resolveMessageAuthor',
  'getInitials',
  'getReplyPreview',
  'hasReplyJumpTarget',
  'onReplyPreviewClick',
  'getReplyAuthorLabel',
  'shouldShowReplyTypeMeta',
  'getReplyTypeIcon',
  'getMediaTypeLabel',
  'getReplyPreviewText',
  'hasUnsupportedNotice',
  'getUnsupportedLabel',
  'buildUnsupportedOpenUrl',
  'hasImagePreview',
  'isImageFailed',
  'getMessageMediaUrl',
  'getMessageAudioPreviewUrl',
  'getMessageImagePreviewUrl',
  'isImagePreviewLoading',
  'isAudioPreviewLoading',
  'requestImagePreview',
  'requestAudioPreview',
  'markImageFailed',
  'isMediaActionLoading',
  'resolveMediaState',
  'isMediaFailed',
  'getMediaRetryError',
  'retryMessageMedia',
  'openMessageMedia',
  'downloadMessageMedia',
  'hasVideoPreview',
  'hasAudioPreview',
  'isVoiceNoteMessage',
  'isAudioFileMessage',
  'resolveAudioAvatarUrl',
  'hasDocumentPreview',
  'resolveMessageFileName',
  'hasPendingMediaPreview',
  'getPendingMediaLabel',
  'getMessageContactCard',
  'onOpenMessageContact',
  'onSaveMessageContact',
  'getMessageLinkPreview',
  'shouldRenderMessageText',
  'renderMessageHtml',
  'getRenderedMessageText',
  'onMessageTextClick',
  'getReactionBadges',
  'buildReactionMenuItems',
  'toggleReactionBadge',
  'formatTime',
  'isMentionAlertMessage',
  'resolveOutboundOperatorLabel',
])

const imagePreviewAnchorRef = ref<HTMLElement | null>(null)
const imagePreviewDecodedByMessageId = ref<Record<string, true>>({})
let imagePreviewObserver: IntersectionObserver | null = null

const imagePreviewSrc = computed(() => getMessageImagePreviewUrl(item.message))
const audioPreviewSrc = computed(() => getMessageAudioPreviewUrl(item.message))
const isImagePreviewDecoded = computed(() =>
  Boolean(imagePreviewDecodedByMessageId.value[item.message.id]),
)

function setImagePreviewDecoded(messageId: string, decoded: boolean) {
  const isAlreadyDecoded = Boolean(imagePreviewDecodedByMessageId.value[messageId])

  if (decoded) {
    if (isAlreadyDecoded) {
      return
    }

    imagePreviewDecodedByMessageId.value = {
      ...imagePreviewDecodedByMessageId.value,
      [messageId]: true,
    }
    return
  }

  if (!isAlreadyDecoded) {
    return
  }

  const next = { ...imagePreviewDecodedByMessageId.value }
  delete next[messageId]
  imagePreviewDecodedByMessageId.value = next
}

function disconnectImagePreviewObserver() {
  if (!imagePreviewObserver) {
    return
  }

  imagePreviewObserver.disconnect()
  imagePreviewObserver = null
}

function requestImagePreviewIfNeeded() {
  if (!hasImagePreview(item.message)) {
    return
  }

  if (isImageFailed(item.message.id)) {
    return
  }

  if (imagePreviewSrc.value || isImagePreviewLoading(item.message.id)) {
    return
  }

  void requestImagePreview(item.message)
}

function requestAudioPreviewIfNeeded() {
  if (!hasAudioPreview(item.message)) {
    return
  }

  if (audioPreviewSrc.value || isAudioPreviewLoading(item.message.id)) {
    return
  }

  void requestAudioPreview(item.message)
}

function connectImagePreviewObserver() {
  disconnectImagePreviewObserver()

  if (!hasImagePreview(item.message)) {
    return
  }

  const targetElement = imagePreviewAnchorRef.value
  if (!import.meta.client || !targetElement || typeof IntersectionObserver !== 'function') {
    requestImagePreviewIfNeeded()
    return
  }

  const scrollRoot = targetElement.closest('.chat-page__chat-body')
  const rootElement = scrollRoot instanceof HTMLElement ? scrollRoot : null

  imagePreviewObserver = new IntersectionObserver(
    (entries) => {
      const shouldLoad = entries.some(
        (entry) => entry.isIntersecting || entry.intersectionRatio > 0,
      )
      if (!shouldLoad) {
        return
      }

      requestImagePreviewIfNeeded()
      disconnectImagePreviewObserver()
    },
    {
      root: rootElement,
      rootMargin: '320px 0px',
      threshold: 0.01,
    },
  )

  imagePreviewObserver.observe(targetElement)
}

// Foto como no WhatsApp: clicar abre o visualizador no proprio painel (Esc fecha); baixar
// fica no topo do visualizador. Se a imagem ainda nao carregou, carrega e abre em seguida.
const imageViewerOpen = ref(false)
const imageViewerPending = ref(false)
const imageViewerItems = computed<OmniMediaViewerItem[]>(() =>
  imagePreviewSrc.value
    ? [
        {
          id: item.message.id,
          name: item.message.mediaFileName || 'Foto',
          url: imagePreviewSrc.value,
          type: 'image',
        },
      ]
    : [],
)

function openImageViewer() {
  if (isImageFailed(item.message.id)) {
    return
  }
  if (imagePreviewSrc.value) {
    imageViewerOpen.value = true
    return
  }
  imageViewerPending.value = true
  requestImagePreviewIfNeeded()
}

watch(imagePreviewSrc, (src) => {
  if (src && imageViewerPending.value) {
    imageViewerPending.value = false
    imageViewerOpen.value = true
  }
})

function onImagePreviewLoad() {
  setImagePreviewDecoded(item.message.id, true)
}

function onImagePreviewError() {
  setImagePreviewDecoded(item.message.id, false)
  markImageFailed(item.message.id)
}

watch(
  () => imagePreviewSrc.value,
  (next, previous) => {
    if (next && next !== previous) {
      setImagePreviewDecoded(item.message.id, false)
    }
  },
)

watch(
  () => item.message.mediaUrl,
  () => {
    requestAudioPreviewIfNeeded()
  },
)

onMounted(() => {
  connectImagePreviewObserver()
  requestAudioPreviewIfNeeded()
})

onBeforeUnmount(() => {
  disconnectImagePreviewObserver()
})

// Foto, video, audio e arquivo ganham o atalho de encaminhar ao lado da bolha (WhatsApp).
const isForwardableMedia = computed(
  () =>
    !String(item.message.id).startsWith('temp-') &&
    item.message.status !== 'FAILED' &&
    (hasImagePreview(item.message) ||
      hasVideoPreview(item.message) ||
      hasAudioPreview(item.message) ||
      hasDocumentPreview(item.message)),
)

function getStatusIcon(status: string): string {
  switch (status) {
    case 'PENDING':
      return 'i-lucide-clock-3'
    case 'SENT':
      return 'i-lucide-check'
    case 'FAILED':
      return 'i-lucide-x'
    case 'DELIVERED':
      return 'i-lucide-check-check'
    case 'READ':
      return 'i-lucide-check-check'
    case 'DELETED':
      return 'i-lucide-trash-2'
    default:
      return 'i-lucide-clock-3'
  }
}

function getStatusLabel(status: string): string {
  switch (status) {
    case 'PENDING':
      return 'Aguardando envio'
    case 'SENT':
      return 'Enviada ao provedor'
    case 'DELIVERED':
      return 'Entregue'
    case 'READ':
      return 'Lida'
    case 'FAILED':
      return 'Falha no envio'
    case 'DELETED':
      return 'Mensagem removida'
    default:
      return 'Status pendente'
  }
}

// Como no WhatsApp: mensagem propria nao leva nome nem avatar; em grupo o nome so aparece no
// que chega. Excecao do painel: com o rotulo de atendente ligado, mostra QUEM da equipe enviou
// quando nao foi o usuario logado (o aparelho e a IA nao ganham cabecalho).
const showAuthorRow = computed(() => {
  const message = item.message
  if (message.direction === 'INBOUND') return Boolean(isGroupConversation)
  if (!showOutboundOperatorLabel || message.origin !== 'human') return false
  const sender = String(message.senderUserId || '').trim()
  return Boolean(sender) && sender !== String(currentUserId || '').trim() &&
    Boolean(resolveOutboundOperatorLabel(message))
})

function resolveOutboundDisplayLabel(): string {
  if (item.message.origin === 'provider_device') {
    return 'Enviado pelo aparelho'
  }
  return resolveOutboundOperatorLabel(item.message)
}

function getStatusClass(status: string): string {
  if (status === 'FAILED') return 'msg-status-icon--failed'
  if (status === 'READ') return 'msg-status-icon--read'
  return ''
}
</script>

<template>
  <div
    :id="messageRowId(item.message.id)"
    class="chat-message-row"
    :class="{ 'chat-message-row--selected': isMessageSelected(item.message.id) }"
    :data-date-key="item.dateKey"
    :data-date-label="item.dateLabel"
    :data-message-external-id="item.message.externalMessageId || undefined"
  >
    <div
      class="chat-message"
      :class="{
        'chat-message--out': item.message.direction === 'OUTBOUND',
        'chat-message--has-reactions': getReactionBadges(item.message).length > 0,
      }"
    >
      <div
        class="msg-bubble"
        :class="{
          'msg-bubble--inline-meta':
            shouldRenderMessageText(item.message) && !isMentionAlertMessage(item.message),
          'msg-bubble--document': hasDocumentPreview(item.message),
          'msg-bubble--media':
            (hasImagePreview(item.message) || hasVideoPreview(item.message)) &&
            !isMediaFailed(item.message),
          'msg-bubble--media-only':
            hasImagePreview(item.message) &&
            !isMediaFailed(item.message) &&
            !shouldRenderMessageText(item.message),
        }"
      >
        <div v-if="showAuthorRow" class="chat-message__author-row">
          <UAvatar
            v-if="item.message.direction === 'INBOUND'"
            :src="resolveMessageAvatarUrl(item.message)"
            :alt="resolveMessageAuthor(item.message)"
            :text="getInitials(resolveMessageAuthor(item.message))"
            size="2xs"
          />
          <p class="chat-message__author">
            {{
              item.message.direction === 'OUTBOUND'
                ? resolveOutboundDisplayLabel()
                : resolveMessageAuthor(item.message)
            }}
          </p>
        </div>

        <div
          v-if="getReplyPreview(item.message)"
          class="chat-message__reply"
          :class="{ 'chat-message__reply--clickable': hasReplyJumpTarget(item.message) }"
          :role="hasReplyJumpTarget(item.message) ? 'button' : undefined"
          :tabindex="hasReplyJumpTarget(item.message) ? 0 : undefined"
          @click="onReplyPreviewClick(item.message)"
          @keydown.enter.prevent="onReplyPreviewClick(item.message)"
        >
          <div class="chat-message__reply-content">
            <p class="chat-message__reply-author">{{ getReplyAuthorLabel(item.message) }}</p>
            <div
              v-if="shouldShowReplyTypeMeta(getReplyPreview(item.message)?.messageType)"
              class="chat-message__reply-type-row"
            >
              <UIcon
                :name="getReplyTypeIcon(getReplyPreview(item.message)?.messageType)"
                class="chat-message__reply-icon"
              />
              <span class="chat-message__reply-type">
                {{ getMediaTypeLabel(getReplyPreview(item.message)?.messageType) }}
              </span>
            </div>
            <p
              v-if="getReplyPreviewText(getReplyPreview(item.message))"
              class="chat-message__reply-text"
            >
              {{ getReplyPreviewText(getReplyPreview(item.message)) }}
            </p>
          </div>
        </div>

        <div v-if="hasUnsupportedNotice(item.message)" class="chat-message__unsupported">
          <div class="chat-message__unsupported-head">
            <UIcon name="i-lucide-triangle-alert" class="chat-message__unsupported-icon" />
            <div>
              <p class="chat-message__unsupported-title">Conteudo ainda nao suportado</p>
              <p class="chat-message__unsupported-label">{{ getUnsupportedLabel(item.message) }}</p>
            </div>
          </div>
          <div class="chat-message__media-actions">
            <a
              class="chat-message__media-link"
              :href="buildUnsupportedOpenUrl()"
              target="_blank"
              rel="noopener noreferrer"
            >
              Abrir no WhatsApp
            </a>
          </div>
        </div>

        <div
          v-if="isMediaFailed(item.message)"
          class="chat-message__media-fallback chat-message__media-fallback--failed"
        >
          <UIcon name="i-lucide-circle-alert" class="chat-message__media-fallback-icon" />
          <span>Nao foi possivel processar esta midia.</span>
          <button
            v-if="item.message.canRetryMedia"
            type="button"
            class="chat-message__media-link"
            :disabled="isMediaActionLoading(item.message.id)"
            @click="retryMessageMedia(item.message)"
          >
            {{ isMediaActionLoading(item.message.id) ? 'Agendando...' : 'Tentar novamente' }}
          </button>
          <span v-if="getMediaRetryError(item.message.id)" class="chat-message__media-error">
            {{ getMediaRetryError(item.message.id) }}
          </span>
        </div>

        <div v-else-if="hasImagePreview(item.message)" class="chat-message__media">
          <div
            ref="imagePreviewAnchorRef"
            class="chat-message__media-image-shell"
            role="button"
            tabindex="0"
            aria-label="Abrir foto"
            @mouseenter="requestImagePreviewIfNeeded"
            @click="openImageViewer"
            @keydown.enter.prevent="openImageViewer"
            @keydown.space.prevent="openImageViewer"
          >
            <img
              v-if="!isImageFailed(item.message.id) && imagePreviewSrc"
              :src="imagePreviewSrc"
              alt="Imagem"
              class="chat-message__media-image"
              :class="{ 'chat-message__media-image--progressive': !isImagePreviewDecoded }"
              loading="lazy"
              decoding="async"
              fetchpriority="low"
              @load="onImagePreviewLoad"
              @error="onImagePreviewError"
            />
            <div v-else-if="!isImageFailed(item.message.id)" class="chat-message__media-loading">
              <UIcon
                :name="
                  isImagePreviewLoading(item.message.id)
                    ? 'i-lucide-loader-circle'
                    : 'i-lucide-image'
                "
                class="chat-message__media-fallback-icon"
                :class="{
                  'chat-message__media-fallback-icon--spin': isImagePreviewLoading(item.message.id),
                }"
              />
              <span>
                {{
                  isImagePreviewLoading(item.message.id)
                    ? 'Carregando imagem...'
                    : 'Preview em baixa resolucao. Carregando ao entrar na tela.'
                }}
              </span>
            </div>
            <div v-else class="chat-message__media-fallback">
              <UIcon name="i-lucide-image-off" class="chat-message__media-fallback-icon" />
              <span>Nao foi possivel carregar o preview.</span>
            </div>
          </div>
          <OmniMediaViewer
            v-if="imageViewerOpen"
            :items="imageViewerItems"
            @close="imageViewerOpen = false"
          >
            <template #actions>
              <button
                type="button"
                class="chat-message__viewer-action"
                aria-label="Baixar foto"
                title="Baixar"
                :disabled="isMediaActionLoading(item.message.id)"
                @click="downloadMessageMedia(item.message)"
              >
                <UIcon name="i-lucide-download" />
              </button>
            </template>
          </OmniMediaViewer>
        </div>

        <div v-else-if="hasVideoPreview(item.message)" class="chat-message__media">
          <video
            :src="getMessageMediaUrl(item.message)"
            class="chat-message__media-video"
            controls
            preload="metadata"
          ></video>
          <div class="chat-message__media-actions">
            <button
              type="button"
              class="chat-message__media-link"
              :disabled="isMediaActionLoading(item.message.id)"
              @click="openMessageMedia(item.message)"
            >
              Abrir
            </button>
            <button
              type="button"
              class="chat-message__media-link"
              :disabled="isMediaActionLoading(item.message.id)"
              @click="downloadMessageMedia(item.message)"
            >
              Baixar
            </button>
          </div>
        </div>

        <div
          v-else-if="hasAudioPreview(item.message) && isVoiceNoteMessage(item.message)"
          class="chat-message__media"
          @mouseenter="requestAudioPreviewIfNeeded"
        >
          <InboxAudioMessagePlayer
            :src="audioPreviewSrc"
            :duration-seconds="item.message.mediaDurationSeconds ?? null"
            :direction="item.message.direction"
            :avatar-url="resolveAudioAvatarUrl(item.message)"
            :avatar-text="getInitials(resolveMessageAuthor(item.message))"
          />
          <div
            v-if="!audioPreviewSrc && isAudioPreviewLoading(item.message.id)"
            class="chat-message__media-loading"
          >
            <UIcon
              name="i-lucide-loader-circle"
              class="chat-message__media-fallback-icon chat-message__media-fallback-icon--spin"
            />
            <span>Carregando audio...</span>
          </div>
        </div>

        <div
          v-else-if="hasAudioPreview(item.message) && isAudioFileMessage(item.message)"
          class="chat-message__document"
          @mouseenter="requestAudioPreviewIfNeeded"
        >
          <div class="chat-message__audio-file-head">
            <UIcon name="i-lucide-file-audio-2" class="chat-message__document-icon" />
            <span class="chat-message__document-name">
              {{ resolveMessageFileName(item.message) || 'Arquivo de audio' }}
            </span>
          </div>
          <InboxAudioMessagePlayer
            :src="audioPreviewSrc"
            :duration-seconds="item.message.mediaDurationSeconds ?? null"
            :direction="item.message.direction"
            :avatar-url="resolveAudioAvatarUrl(item.message)"
            :avatar-text="getInitials(resolveMessageAuthor(item.message))"
            compact
          />
          <div
            v-if="!audioPreviewSrc && isAudioPreviewLoading(item.message.id)"
            class="chat-message__media-loading"
          >
            <UIcon
              name="i-lucide-loader-circle"
              class="chat-message__media-fallback-icon chat-message__media-fallback-icon--spin"
            />
            <span>Carregando audio...</span>
          </div>
          <div class="chat-message__media-actions">
            <button
              type="button"
              class="chat-message__media-link"
              :disabled="isMediaActionLoading(item.message.id)"
              @click="openMessageMedia(item.message)"
            >
              Abrir
            </button>
            <button
              type="button"
              class="chat-message__media-link"
              :disabled="isMediaActionLoading(item.message.id)"
              @click="downloadMessageMedia(item.message)"
            >
              Baixar
            </button>
          </div>
        </div>

        <InboxDocumentCard
          v-else-if="hasDocumentPreview(item.message)"
          class="chat-message__document-card"
          :file-name="resolveMessageFileName(item.message) || 'Arquivo'"
          :mime-type="item.message.mediaMimeType"
          :size-bytes="item.message.mediaFileSizeBytes"
          :busy="isMediaActionLoading(item.message.id)"
          @open="openMessageMedia(item.message)"
          @download="downloadMessageMedia(item.message)"
        />

        <div
          v-else-if="
            item.message.status === 'FAILED' &&
            item.message.direction === 'OUTBOUND' &&
            (hasPendingMediaPreview(item.message) || resolveMediaState(item.message) === 'pending')
          "
          class="chat-message__media-fallback chat-message__media-fallback--failed"
        >
          <UIcon name="i-lucide-circle-alert" class="chat-message__media-fallback-icon" />
          <span>
            {{ item.message.mediaFileName || getMediaTypeLabel(item.message.messageType) }}
            não foi enviado.
          </span>
        </div>

        <div
          v-else-if="
            hasPendingMediaPreview(item.message) || resolveMediaState(item.message) === 'pending'
          "
          class="chat-message__media-fallback"
        >
          <UIcon
            name="i-lucide-loader-circle"
            class="chat-message__media-fallback-icon chat-message__media-fallback-icon--spin"
          />
          <span>{{ getPendingMediaLabel(item.message) }}</span>
        </div>

        <InboxMessageContactCard
          v-if="getMessageContactCard(item.message)"
          :contact-card="getMessageContactCard(item.message)"
          :can-manage-conversation="canManageConversation"
          :get-initials="getInitials"
          :direction="item.message.direction"
          @open="onOpenMessageContact(item.message)"
          @save="onSaveMessageContact(item.message)"
        />

        <a
          v-if="getMessageLinkPreview(item.message)"
          :href="getMessageLinkPreview(item.message)?.url"
          target="_blank"
          rel="noopener noreferrer"
          class="chat-message__link-card"
          :class="{
            'chat-message__link-card--no-thumb': !getMessageLinkPreview(item.message)?.thumbnailUrl,
          }"
        >
          <img
            v-if="getMessageLinkPreview(item.message)?.thumbnailUrl"
            :src="getMessageLinkPreview(item.message)?.thumbnailUrl || ''"
            alt="Preview do link"
            class="chat-message__link-thumb"
          />
          <div class="chat-message__link-content">
            <p class="chat-message__link-title">{{ getMessageLinkPreview(item.message)?.title }}</p>
            <p
              v-if="getMessageLinkPreview(item.message)?.description"
              class="chat-message__link-description"
            >
              {{ getMessageLinkPreview(item.message)?.description }}
            </p>
            <p class="chat-message__link-host">
              {{
                getMessageLinkPreview(item.message)?.host ||
                getMessageLinkPreview(item.message)?.url
              }}
            </p>
          </div>
        </a>

        <p
          v-if="shouldRenderMessageText(item.message)"
          class="chat-message__text"
          v-html="renderMessageHtml(getRenderedMessageText(item.message), item.message)"
          @click="onMessageTextClick"
        />

        <div v-if="getReactionBadges(item.message).length > 0" class="chat-message__reactions">
          <button
            v-for="badge in getReactionBadges(item.message)"
            :key="`reaction-${item.message.id}-${badge.emoji}`"
            type="button"
            class="chat-message__reaction-badge"
            :class="{ 'chat-message__reaction-badge--active': badge.reactedByCurrentUser }"
            :title="badge.actors.join(', ')"
            :disabled="!canManageConversation"
            @click="toggleReactionBadge(item.message, badge)"
          >
            <span class="chat-message__reaction-emoji">{{ badge.emoji }}</span>
            <span v-if="badge.count > 1" class="chat-message__reaction-count">
              {{ badge.count }}
            </span>
          </button>
        </div>

        <InboxOutboundSendState
          v-if="item.message.direction === 'OUTBOUND'"
          :message="item.message"
          :can-manage="canManageConversation"
        />

        <div class="chat-message__meta">
          <time class="msg-time">{{ formatTime(item.message.createdAt) }}</time>
          <UIcon
            v-if="item.message.direction === 'OUTBOUND'"
            :name="getStatusIcon(item.message.status)"
            class="msg-status-icon"
            :class="getStatusClass(item.message.status)"
            :title="getStatusLabel(item.message.status)"
            :aria-label="getStatusLabel(item.message.status)"
          />
          <span v-if="isMentionAlertMessage(item.message)" class="chat-message__mention-indicator">
            <UIcon name="i-lucide-at-sign" />
            Mencao
          </span>
          <!-- <span v-if="resolveOutboundOperatorLabel(item.message)" class="chat-message__operator">
            {{ resolveOutboundOperatorLabel(item.message) }}
          </span>-->
        </div>
      </div>
      <div class="msg-bubble-actions">
        <button
          v-if="isForwardableMedia"
          type="button"
          class="chat-message__forward"
          aria-label="Encaminhar"
          title="Encaminhar"
          @click="onForwardMessage(item.message.id)"
        >
          <UIcon name="i-lucide-forward" />
        </button>
        <InboxMessageActionMenu
          :can-manage-conversation="canManageConversation"
          :is-selected="isMessageSelected(item.message.id)"
          :can-delete-for-all="item.message.direction === 'OUTBOUND'"
          :reaction-items="buildReactionMenuItems(item.message)"
          @reply="onSetReply(item.message)"
          @toggle-select="
            selectionMode
              ? onToggleMessageSelection(item.message.id)
              : onStartMessageSelection(item.message.id)
          "
          @forward="onForwardMessage(item.message.id)"
          @delete-mine="onDeleteMessageForMe(item.message.id)"
          @delete-all="onDeleteMessageForAll(item.message.id)"
        />
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
// ─── Linha da mensagem (wrapper externo) ────────────────────────────────────
.chat-message-row {
  &--selected .msg-bubble {
    outline: 2px solid rgb(var(--primary) / 0.45);
    outline-offset: 1px;
  }

  &--reply-focus .msg-bubble {
    outline: 2px solid rgb(var(--primary) / 0.7);
    outline-offset: 1px;
    animation: chat-reply-focus-pulse 1.2s ease;
  }
}

// ─── Alinhamento INBOUND (esquerda) / OUTBOUND (direita) ────────────────────
.chat-message {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  margin-bottom: 0.25rem;
  overflow: hidden; // impede que a cauda ::before/::after cause rolagem lateral

  &--out {
    justify-content: flex-end;
  }
}

// ─── Bubble (nativo do painel: card liso, sem cauda WhatsApp) ─────────────────
// Card do design system da casa: raio --radius-md, borda --line-soft, fundo --surface.
// Recebido e enviado diferenciam-se pela COR (enviado = leve tom de --primary), não por
// cauda triangular — assim o chat parece parte do Omni, não um WhatsApp Web embutido.
.msg-bubble {
  position: relative;
  max-width: min(540px, 88%);
  border-radius: 8px; // raio do WhatsApp (o --radius-md do painel e redondo demais na bolha)
  background: rgb(var(--surface));
  border: 1px solid rgb(var(--border));
  padding: 0.42rem 0.62rem 1.5rem; // bottom reservado para meta (hora+check) em midia
}

// Texto: a hora fica NA MESMA LINHA quando cabe, como no WhatsApp. Um espaco invisivel do
// tamanho da hora (+check) entra no fim do texto; se a ultima linha nao tem espaco, ele
// quebra e a hora desce para a linha de baixo. A hora continua absoluta no canto.
.msg-bubble--inline-meta {
  padding-bottom: 0.38rem;

  .chat-message__text::after {
    content: '';
    display: inline-block;
    width: 2.9rem;
    height: 0.9em;
  }
}

.chat-message--out .msg-bubble--inline-meta .chat-message__text::after {
  width: 4rem; // hora + check
}

// Enviado: tom leve de --primary para diferenciar de recebido, no estilo do painel.
// Sem contorno, como no WhatsApp: a bolha se separa do fundo so pela cor.
.chat-message--out .msg-bubble {
  background: rgb(var(--primary) / 0.2);
  border-color: transparent;
}

.chat-message:not(.chat-message--out) .msg-bubble {
  border-color: transparent;
}

// Documento: o cartao ocupa a bolha com uma borda fina em volta (como no WhatsApp) e a hora
// fica embaixo, a direita, fora do cartao.
.msg-bubble--document {
  width: min(calc(330px + 0.4rem), 88%);
  padding: 0.2rem 0.2rem 1.45rem;

  .chat-message__document-card {
    width: 100%;
  }

  .chat-message__author-row {
    margin: 0.15rem 0.35rem 0.3rem;
  }

  .chat-message__text {
    padding: 0.35rem 0.4rem 0;
  }
}

// Legenda do documento: a hora volta para a linha da legenda.
.msg-bubble--document.msg-bubble--inline-meta {
  padding-bottom: 0.38rem;
}

// ─── Autor ──────────────────────────────────────────────────────────────────
.chat-message__author-row {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  margin-bottom: 0.35rem;
}

.chat-message__author {
  margin: 0;
  font-size: 0.74rem;
  font-weight: 600;
  color: rgb(var(--muted));
}

// ─── Texto da mensagem ───────────────────────────────────────────────────────
.chat-message__text {
  margin: 0;
  line-height: 1.45;
  white-space: normal;
  word-break: break-word;
}

// ─── Resposta citada ─────────────────────────────────────────────────────────
.chat-message__reply {
  margin-bottom: 0.4rem;
  border: 1px solid rgb(var(--border));
  border-left: 4px solid rgb(var(--primary));
  border-radius: var(--radius-xs);
  background: rgb(var(--surface-2));
  padding: 0.42rem 0.56rem;
  position: relative;
  overflow: hidden;

  &--clickable {
    cursor: pointer;
  }

  &-content {
    min-width: 0;
    display: grid;
    gap: 0.2rem;
  }

  &-author {
    margin: 0;
    font-size: 0.74rem;
    font-weight: 700;
    color: rgb(var(--primary));
  }

  &-type-row {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }

  &-icon {
    width: 0.95rem;
    height: 0.95rem;
  }

  &-type {
    font-size: 0.72rem;
    color: rgb(var(--muted));
    font-weight: 600;
  }

  &-text {
    margin: 0;
    font-size: 0.74rem;
    color: rgb(var(--muted));
  }
}

// ─── Conteúdo não suportado ──────────────────────────────────────────────────
.chat-message__unsupported {
  margin-bottom: 0.4rem;
  border: 1px solid rgb(var(--warning) / 0.5);
  border-radius: var(--radius-xs);
  background: rgb(var(--warning) / 0.08);
  padding: 0.45rem 0.55rem;

  &-head {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }

  &-icon {
    width: 0.95rem;
    height: 0.95rem;
  }

  &-title {
    margin: 0;
    font-size: 0.8rem;
    font-weight: 600;
  }

  &-label {
    margin: 0;
    font-size: 0.74rem;
    color: rgb(var(--muted));
  }
}

// ─── Foto no estilo WhatsApp ─────────────────────────────────────────────────
// A foto ocupa a bolha com uma borda fina; sem legenda, a hora fica por cima da imagem.
// A bolha tem a largura da midia: a <img> com width:100% faria a bolha medir pelo tamanho
// natural do arquivo (1080px+) e sobraria uma faixa vazia ao lado da foto.
.msg-bubble--media {
  max-width: min(calc(330px + 0.44rem + 2px), 88%);
  padding: 0.22rem 0.22rem 0.38rem;

  .chat-message__media-video {
    width: 100%;
    max-width: 330px;
    border-radius: calc(var(--radius-md) - 0.18rem);
  }

  .chat-message__media-actions {
    padding: 0 0.3rem;
  }

  .chat-message__media {
    margin-bottom: 0;
  }

  .chat-message__media-image-shell {
    max-width: min(330px, 100%);
    border: 0;
    border-radius: calc(var(--radius-md) - 0.18rem);
    cursor: pointer;

    &:focus-visible {
      outline: 2px solid rgb(var(--primary));
      outline-offset: 2px;
    }
  }

  .chat-message__media-image {
    max-width: min(330px, 100%);
    border-radius: 0;
  }

  .chat-message__text {
    padding: 0.3rem 0.4rem 0;
  }
}

.msg-bubble--media-only {
  padding-bottom: 0.22rem;

  .chat-message__meta {
    bottom: 0.5rem;
    right: 0.55rem;
    padding: 0.12rem 0.38rem;
    border-radius: 999px;
    color: #fff;
    background: rgb(0 0 0 / 0.38);
    text-shadow: 0 1px 1px rgb(0 0 0 / 0.4);

    .msg-status-icon--read {
      color: #fff;
    }
  }
}

/* Forma e cor vêm do vidro do OmniMediaViewer (slot de ações). */
.chat-message__viewer-action {
  &:disabled {
    opacity: 0.6;
    cursor: progress;
  }
}

// ─── Mídia (imagem / vídeo / áudio / documento) ──────────────────────────────
.chat-message__media {
  display: grid;
  gap: 0.35rem;
  margin-bottom: 0.4rem;

  &-image-shell {
    max-width: min(360px, 100%);
    border-radius: var(--radius-sm);
    border: 1px solid rgb(var(--border) / 0.65);
    background: linear-gradient(130deg, rgb(var(--surface-2)), rgb(var(--surface-3)));
    overflow: hidden;
    min-height: 112px;
  }

  &-image {
    max-width: min(360px, 100%);
    max-height: 420px;
    width: 100%;
    border-radius: var(--radius-sm);
    display: block;
    transition:
      filter 0.28s ease,
      transform 0.28s ease,
      opacity 0.28s ease;

    &--progressive {
      filter: blur(14px) saturate(0.88);
      transform: scale(1.03);
      opacity: 0.72;
    }
  }

  &-video {
    max-width: min(360px, 100%);
    border-radius: var(--radius-sm);
    display: block;
  }

  &-loading {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    color: rgb(var(--muted));
    font-size: 0.74rem;
    min-height: 112px;
    padding: 0.5rem 0.55rem;
  }

  &-fallback {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    color: rgb(var(--muted));
    font-size: 0.78rem;
    padding: 0.45rem;
    margin-bottom: 0.4rem;

    &--failed {
      flex-wrap: wrap;
      border: 1px solid rgb(var(--error) / 0.45);
      border-radius: var(--radius-xs);
      background: rgb(var(--error) / 0.08);
      color: rgb(var(--text));
    }
  }

  &-error {
    flex-basis: 100%;
    color: rgb(var(--error));
    font-size: 0.72rem;
  }

  &-fallback-icon {
    width: 0.95rem;
    height: 0.95rem;

    &--spin {
      animation: chat-media-spin 0.9s linear infinite;
    }
  }

  &-actions {
    display: flex;
    align-items: center;
    gap: 0.35rem;
  }

  &-link {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 1.75rem;
    padding: 0.1rem 0.45rem;
    border: 1px solid rgb(var(--border));
    border-radius: var(--radius-xs);
    font-size: 0.72rem;
    text-decoration: none;
    color: rgb(var(--text));
    background: transparent;
    cursor: pointer;
  }
}

// ─── Documento ───────────────────────────────────────────────────────────────
.chat-message__document {
  display: grid;
  gap: 0.35rem;
  padding: 0.42rem 0.52rem;
  margin-bottom: 0.4rem;
  border: 1px solid rgb(var(--border));
  border-radius: var(--radius-xs);
  background: rgb(var(--surface-2));

  &-icon {
    width: 0.95rem;
    height: 0.95rem;
  }

  &-name {
    font-size: 0.82rem;
    font-weight: 600;
    word-break: break-word;
  }
}

.chat-message__audio-file-head {
  display: flex;
  align-items: center;
  gap: 0.36rem;
}

// ─── Preview de link ─────────────────────────────────────────────────────────
.chat-message__link-card {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr);
  gap: 0.5rem;
  padding: 0.35rem;
  margin-bottom: 0.4rem;
  text-decoration: none;
  color: inherit;
  border: 1px solid rgb(var(--border));
  border-radius: var(--radius-xs);
  background: rgb(var(--surface-2));

  &--no-thumb {
    grid-template-columns: minmax(0, 1fr);
  }
}

.chat-message__link-thumb {
  width: 88px;
  height: 88px;
  object-fit: cover;
  border-radius: calc(var(--radius-xs) - 2px);
}

.chat-message__link-content {
  min-width: 0;
  display: grid;
  gap: 0.2rem;
}

.chat-message__link-title {
  margin: 0;
  font-size: 0.8rem;
  font-weight: 700;
}

.chat-message__link-description,
.chat-message__link-host {
  margin: 0;
  font-size: 0.74rem;
  color: rgb(var(--muted));
}

// ─── Reações ─────────────────────────────────────────────────────────────────
// Como no WhatsApp: selo pequeno pendurado na borda de baixo da bolha (fora do texto),
// com contorno da cor do fundo do chat. Contador so quando ha mais de uma pessoa.
.chat-message--has-reactions {
  padding-bottom: 1.05rem; // espaco para o selo (.chat-message tem overflow hidden)
}

.chat-message__reactions {
  position: absolute;
  bottom: -1.05rem;
  left: 0.55rem;
  display: flex;
  gap: 0.2rem;
  z-index: 1;
}

.chat-message--out .chat-message__reactions {
  left: auto;
  right: 0.55rem;
}

.chat-message__reaction-badge {
  border: 2px solid rgb(var(--bg));
  background: rgb(var(--surface-2));
  color: rgb(var(--text));
  border-radius: 999px;
  height: 1.55rem;
  min-width: 1.55rem;
  padding: 0 0.32rem;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.18rem;
  line-height: 1;
  cursor: pointer;

  &:disabled {
    cursor: default;
  }

  &--active {
    background: rgb(var(--primary) / 0.16);
  }
}

.chat-message__reaction-emoji {
  font-size: 0.92rem;
}

.chat-message__reaction-count {
  font-size: 0.72rem;
  color: rgb(var(--muted));
}

// ─── Meta (hora, status, operador, menu) ─────────────────────────────────────
// position: absolute coloca hora+check no canto inferior direito do bubble
// sem ocupar linha própria — igual ao WhatsApp
.chat-message__meta {
  position: absolute;
  bottom: 0.3rem;
  right: 0.62rem;
  display: flex;
  align-items: center;
  gap: 0.28rem;
  font-size: 0.72rem;
  color: rgb(var(--muted));
  pointer-events: none; // não bloqueia cliques no texto
}

.msg-time {
  line-height: 1;
  white-space: nowrap;
}

.msg-status-icon {
  width: 0.95rem;
  height: 0.95rem;
  flex-shrink: 0;

  &--failed {
    color: rgb(var(--danger));
  }
  &--read {
    color: rgb(var(--primary));
  } // lido: tom do painel (--primary), não o azul WhatsApp
}

// O encaminhar de midia/arquivo fica sempre visivel ao lado da bolha (como no WhatsApp);
// reagir e o menu so aparecem no hover/foco.
.msg-bubble-actions {
  display: flex;
  align-items: center;
  flex-shrink: 0;

  > :not(.chat-message__forward) {
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.12s ease;
  }
}

.chat-message__forward {
  display: inline-grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  margin: 0 0.2rem;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: rgb(var(--muted));
  font-size: 1.15rem;
  cursor: pointer;

  &:hover {
    color: rgb(var(--text));
  }

  &:focus-visible {
    outline: 2px solid rgb(var(--primary));
    outline-offset: 2px;
  }
}

.chat-message--out .msg-bubble-actions {
  order: -1; // aparece à esquerda do bubble em mensagens enviadas
  flex-direction: row-reverse; // encaminhar colado na bolha; reagir/menu por fora
}

.chat-message:hover .msg-bubble-actions > *,
.chat-message:focus-within .msg-bubble-actions > * {
  opacity: 1;
  pointer-events: auto;
}

.chat-message__operator {
  font-weight: 600;
}

.chat-message__mention-indicator {
  display: inline-flex;
  align-items: center;
  gap: 0.18rem;
  padding: 0.06rem 0.38rem;
  border-radius: 999px;
  background: rgb(var(--primary) / 0.15);
  color: rgb(var(--primary));
  font-weight: 600;
}

// ─── Conteúdo gerado via v-html (menções, links externos) ────────────────────
:deep(.chat-message__mention) {
  color: rgb(var(--primary));
  font-weight: 700;
  background: rgb(var(--primary) / 0.12);
  border-radius: 0.3rem;
  padding: 0 0.18rem;
}

:deep(.chat-message__mention-link) {
  text-decoration: none;
  cursor: pointer;
}

:deep(.chat-message__external-link) {
  color: rgb(var(--primary));
  text-decoration: underline;
  text-underline-offset: 2px;
  font-weight: 600;
}

// ─── Animações ───────────────────────────────────────────────────────────────
@keyframes chat-reply-focus-pulse {
  0% {
    outline-color: rgb(var(--primary) / 0);
  }
  40% {
    outline-color: rgb(var(--primary) / 0.8);
  }
  100% {
    outline-color: rgb(var(--primary) / 0);
  }
}

@keyframes chat-media-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
</style>
