import { nextTick, watch, type ComputedRef, type Ref } from "vue";
import { shouldFollowLatest } from "~/composables/omnichannel/useOmnichannelFollowLatest";
import type { Conversation, Message } from "~/types";
import { UNASSIGNED_VALUE, isNearBottom } from "~/composables/omnichannel/useOmnichannelInboxShared";

export function useOmnichannelInboxScroll(options: {
  chatBodyRef: Ref<HTMLElement | null>;
  messages: Ref<Message[]>;
  hasMoreMessages: Ref<boolean>;
  loadingOlderMessages: Ref<boolean>;
  showLoadOlderMessagesButton: Ref<boolean>;
  showScrollToLatestButton: Ref<boolean>;
  showStickyDate: Ref<boolean>;
  stickyDateLabel: Ref<string>;
  firstUnreadMessageId: ComputedRef<string | null>;
  conversations: Ref<Conversation[]>;
  activeConversationId: Ref<string | null>;
  assigneeModel: Ref<string>;
  draft: Ref<string>;
  replyTarget: Ref<Message | null>;
  clearAttachment: () => void;
  loadConversationMessages: (conversationId: string) => Promise<void>;
  loadGroupParticipants: (conversationId: string) => Promise<void>;
  loadOlderMessages: () => Promise<void>;
  markConversationAsRead: (messageEntry?: Message) => void;
  messageRowId: (messageId: string) => string;
}) {
  let scrollRaf: number | null = null;
  const conversationScrollStateById = new Map<string, {
    anchorMessageId: string | null;
    anchorOffsetTop: number;
    scrollTop: number;
    nearBottom: boolean;
  }>();

  function scheduleStickyDateRefresh() {
    if (scrollRaf !== null) {
      cancelAnimationFrame(scrollRaf);
    }

    scrollRaf = requestAnimationFrame(() => {
      refreshStickyDate();
      scrollRaf = null;
    });
  }

  function cancelScheduledStickyRefresh() {
    if (scrollRaf !== null) {
      cancelAnimationFrame(scrollRaf);
      scrollRaf = null;
    }
  }

  function refreshStickyDate() {
    const container = options.chatBodyRef.value;
    if (!container) {
      options.showStickyDate.value = false;
      options.stickyDateLabel.value = "";
      options.showScrollToLatestButton.value = false;
      return;
    }

    const rows = container.querySelectorAll<HTMLElement>(".chat-message-row");
    if (!rows.length) {
      options.showStickyDate.value = false;
      options.stickyDateLabel.value = "";
      return;
    }

    const topLimit = container.getBoundingClientRect().top + 16;
    let selectedRow: HTMLElement | null = null;

    for (const row of rows) {
      const rect = row.getBoundingClientRect();
      if (rect.top <= topLimit) {
        selectedRow = row;
        continue;
      }

      break;
    }

    if (!selectedRow) {
      selectedRow = rows[0] ?? null;
    }

    if (!selectedRow) {
      options.showStickyDate.value = false;
      options.stickyDateLabel.value = "";
      return;
    }

    options.stickyDateLabel.value = selectedRow.dataset.dateLabel ?? "";
    options.showStickyDate.value = container.scrollTop > 24 && options.stickyDateLabel.value.length > 0;
  }

  function refreshScrollAffordances() {
    const container = options.chatBodyRef.value;
    if (!container) {
      options.showLoadOlderMessagesButton.value = false;
      options.showScrollToLatestButton.value = false;
      options.showStickyDate.value = false;
      options.stickyDateLabel.value = "";
      return;
    }

    if (!options.hasMoreMessages.value || options.loadingOlderMessages.value || !options.messages.value.length) {
      options.showLoadOlderMessagesButton.value = false;
    } else if (container.scrollTop < 96) {
      options.showLoadOlderMessagesButton.value = true;
    } else if (container.scrollTop > 160) {
      options.showLoadOlderMessagesButton.value = false;
    }

    options.showScrollToLatestButton.value = !isNearBottom(container) && container.scrollTop > 180;
    refreshStickyDate();
  }

  function extractMessageIdFromRow(row: HTMLElement) {
    const rowId = row.id.trim();
    const prefix = "chat-message-";
    if (!rowId.startsWith(prefix)) {
      return null;
    }

    const messageId = rowId.slice(prefix.length).trim();
    return messageId.length > 0 ? messageId : null;
  }

  function captureConversationScrollState(conversationId = options.activeConversationId.value) {
    const container = options.chatBodyRef.value;
    if (!container || !conversationId) {
      return;
    }

    const nearBottom = isNearBottom(container);
    if (nearBottom) {
      conversationScrollStateById.set(conversationId, {
        anchorMessageId: null,
        anchorOffsetTop: 0,
        scrollTop: container.scrollTop,
        nearBottom: true
      });
      return;
    }

    const containerRect = container.getBoundingClientRect();
    const rows = [...container.querySelectorAll<HTMLElement>(".chat-message-row")];
    const anchorRow = rows.find((row) => row.getBoundingClientRect().bottom > containerRect.top + 12) ?? rows[0] ?? null;
    const anchorMessageId = anchorRow ? extractMessageIdFromRow(anchorRow) : null;
    const anchorOffsetTop = anchorRow ? anchorRow.offsetTop - container.scrollTop : 0;

    conversationScrollStateById.set(conversationId, {
      anchorMessageId,
      anchorOffsetTop,
      scrollTop: container.scrollTop,
      nearBottom: false
    });
  }

  type ConversationScrollSnapshot = NonNullable<ReturnType<typeof conversationScrollStateById.get>>;

  // Volta exatamente para onde a pessoa estava lendo: a mesma mensagem no mesmo ponto da tela.
  // false quando a mensagem de referencia nao esta carregada (ai a abertura usa o padrao).
  function restoreReadingPosition(snapshot: ConversationScrollSnapshot) {
    const container = options.chatBodyRef.value;
    if (!container || snapshot.nearBottom || !snapshot.anchorMessageId) {
      return false;
    }
    const anchorRow = document.getElementById(options.messageRowId(snapshot.anchorMessageId));
    if (!(anchorRow instanceof HTMLElement)) {
      return false;
    }
    container.scrollTop = Math.max(anchorRow.offsetTop - snapshot.anchorOffsetTop, 0);
    return true;
  }

  function resolveLastMessageRow(container: HTMLElement) {
    const rows = container.querySelectorAll<HTMLElement>(".chat-message-row");
    return rows[rows.length - 1] ?? null;
  }

  function setContainerScrollTop(container: HTMLElement, top: number, behavior: ScrollBehavior = "auto") {
    const normalizedTop = Math.max(top, 0);

    if (typeof container.scrollTo === "function") {
      container.scrollTo({
        top: normalizedTop,
        behavior
      });
      return;
    }

    container.scrollTop = normalizedTop;
  }

  function scrollToBottom(config: { behavior?: ScrollBehavior } = {}) {
    const container = options.chatBodyRef.value;
    if (!container) {
      return;
    }

    const behavior = config.behavior ?? "auto";
    const lastRow = resolveLastMessageRow(container);

    if (lastRow && typeof lastRow.scrollIntoView === "function") {
      lastRow.scrollIntoView({
        block: "end",
        behavior
      });
    }

    setContainerScrollTop(container, container.scrollHeight, behavior);
    options.showScrollToLatestButton.value = false;
  }

  function scrollToLatest() {
    scrollToBottom({
      behavior: "smooth"
    });
    options.markConversationAsRead();
    options.showStickyDate.value = false;
    options.stickyDateLabel.value = "";

    void nextTick(() => {
      refreshScrollAffordances();
      scheduleStickyDateRefresh();

      requestAnimationFrame(() => {
        const container = options.chatBodyRef.value;
        if (!container) {
          return;
        }

        if (!isNearBottom(container)) {
          scrollToBottom({
            behavior: "smooth"
          });
        }

        window.setTimeout(() => {
          const currentContainer = options.chatBodyRef.value;
          if (!currentContainer) {
            return;
          }

          if (!isNearBottom(currentContainer)) {
            scrollToBottom();
          }

          options.markConversationAsRead();
          captureConversationScrollState();
          refreshScrollAffordances();
          scheduleStickyDateRefresh();
        }, 220);
      });
    });
  }

  // Depois de abrir, a altura do conteudo ainda cresce (imagens, figurinhas, videos e audios
  // carregam depois do primeiro render). Enquanto a pessoa nao interagir, o alvo (marcador de
  // nao lidas ou o fim) e reaplicado a cada mudanca de altura, como faz o WhatsApp Web.
  const SETTLE_MAX_MS = 3000;
  let stopSettling: (() => void) | null = null;

  function settleOnOpen(conversationId: string, applyTarget: () => void) {
    stopSettling?.();
    const container = options.chatBodyRef.value;
    if (!container || typeof requestAnimationFrame !== "function") {
      return;
    }

    const interactionEvents = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
    const startedAt = Date.now();
    let frame = 0;
    let lastHeight = container.scrollHeight;
    let stopped = false;

    const stop = () => {
      if (stopped) {
        return;
      }
      stopped = true;
      cancelAnimationFrame(frame);
      for (const eventName of interactionEvents) {
        container.removeEventListener(eventName, stop);
      }
      if (stopSettling === stop) {
        stopSettling = null;
      }
    };

    const tick = () => {
      if (
        stopped ||
        options.chatBodyRef.value !== container ||
        options.activeConversationId.value !== conversationId ||
        Date.now() - startedAt > SETTLE_MAX_MS
      ) {
        stop();
        return;
      }
      if (container.scrollHeight !== lastHeight) {
        lastHeight = container.scrollHeight;
        applyTarget();
      }
      frame = requestAnimationFrame(tick);
    };

    for (const eventName of interactionEvents) {
      container.addEventListener(eventName, stop, { passive: true });
    }
    stopSettling = stop;
    frame = requestAnimationFrame(tick);
  }

  async function positionConversationOnOpen(conversationId: string, saved: ConversationScrollSnapshot | null = null) {
    await nextTick();

    const container = options.chatBodyRef.value;
    if (!container) {
      return;
    }

    // Voltando para uma conversa em que a pessoa estava lendo mais acima: continua dali
    // (mensagens novas ficam abaixo, com o botao "ir para as ultimas").
    if (saved && restoreReadingPosition(saved)) {
      settleOnOpen(conversationId, () => {
        restoreReadingPosition(saved);
      });
      captureConversationScrollState(conversationId);
      refreshScrollAffordances();
      scheduleStickyDateRefresh();
      return;
    }

    // Primeira abertura ou estava no fim: como no WhatsApp Web, abre na primeira nao lida;
    // sem nao lidas, no fim.
    const unreadId = options.firstUnreadMessageId.value;
    const applyTarget = () => {
      const anchor = unreadId
        ? (document.getElementById("chat-unread-anchor") ??
            document.getElementById(options.messageRowId(unreadId)))
        : null;
      if (anchor) {
        container.scrollTop = Math.max(anchor.offsetTop - 24, 0);
      } else {
        scrollToBottom();
      }
    };

    applyTarget();
    if (!unreadId) {
      options.markConversationAsRead();
    }
    settleOnOpen(conversationId, applyTarget);

    captureConversationScrollState(conversationId);
    refreshScrollAffordances();
    scheduleStickyDateRefresh();
  }

  async function selectConversation(conversationId: string) {
    stopSettling?.();
    captureConversationScrollState();
    // Le a posicao salva ANTES de trocar: durante o carregamento o navegador pode disparar
    // rolagem na conversa nova e sobrescrever o que estava guardado dela.
    const saved = conversationScrollStateById.get(conversationId) ?? null;
    options.activeConversationId.value = conversationId;
    options.draft.value = "";
    options.replyTarget.value = null;
    options.showLoadOlderMessagesButton.value = false;
    options.showScrollToLatestButton.value = false;
    options.clearAttachment();
    options.assigneeModel.value = options.conversations.value.find((entry) => entry.id === conversationId)?.assignedToId ?? UNASSIGNED_VALUE;

    await options.loadConversationMessages(conversationId);
    void options.loadGroupParticipants(conversationId);
    await positionConversationOnOpen(conversationId, saved);
  }

  // Mensagem nova na conversa aberta: acompanha se estava no fim, senao so mostra o botao.
  // flush "pre": o DOM ainda e o anterior, entao medimos "estava no fim" antes de a lista crescer.
  let followConversationId: string | null = null;
  watch(
    () => options.messages.value[options.messages.value.length - 1]?.id ?? null,
    (lastMessageId, previousLastMessageId) => {
      const conversationId = options.activeConversationId.value;
      const container = options.chatBodyRef.value;
      const follow = shouldFollowLatest({
        previousConversationId: followConversationId,
        conversationId,
        previousLastMessageId: previousLastMessageId ?? null,
        lastMessageId,
        wasNearBottom: container ? isNearBottom(container) : false
      });
      followConversationId = conversationId;
      void nextTick(() => {
        if (follow && options.activeConversationId.value === conversationId) {
          scrollToBottom();
          options.markConversationAsRead();
        }
        refreshScrollAffordances();
      });
    },
    { flush: "pre" }
  );

  function onChatScroll() {
    const container = options.chatBodyRef.value;
    if (!container) {
      return;
    }

    if (isNearBottom(container)) {
      options.markConversationAsRead();
    }

    captureConversationScrollState();
    refreshScrollAffordances();
    scheduleStickyDateRefresh();
  }

  function onChatBodyMounted(element: HTMLElement | null) {
    options.chatBodyRef.value = element;
    refreshScrollAffordances();
  }

  async function requestOlderMessages() {
    if (options.loadingOlderMessages.value || !options.hasMoreMessages.value) {
      return;
    }

    options.showLoadOlderMessagesButton.value = false;
    await options.loadOlderMessages();

    const container = options.chatBodyRef.value;
    if (
      container &&
      container.scrollTop < 96 &&
      options.hasMoreMessages.value &&
      !options.loadingOlderMessages.value &&
      options.messages.value.length > 0
    ) {
      options.showLoadOlderMessagesButton.value = true;
    }

    captureConversationScrollState();
    refreshScrollAffordances();
  }

  return {
    scheduleStickyDateRefresh,
    scrollToBottom,
    scrollToLatest,
    selectConversation,
    onChatScroll,
    onChatBodyMounted,
    requestOlderMessages,
    cancelScheduledStickyRefresh
  };
}
