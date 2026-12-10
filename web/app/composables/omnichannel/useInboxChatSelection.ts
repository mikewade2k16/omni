import { computed, ref } from "vue";
import type { Conversation } from "~/types";
import type { InboxRenderItem } from "~/components/omnichannel/inbox/types";

function toErrorMessage(error: unknown, fallback: string) {
  if (error instanceof Error && error.message.trim()) {
    return error.message;
  }

  return fallback;
}

export function useInboxChatSelection(options: {
  getMessageRenderItems: () => InboxRenderItem[];
  getConversationOptions: () => Conversation[];
  getActiveConversationId: () => string | null;
  deleteMessagesForMeAction: (messageIds: string[]) => Promise<{ deletedIds: string[] }>;
  deleteMessagesForAllAction: (messageIds: string[]) => Promise<{
    updatedIds: string[];
    skippedIds: string[];
    failedIds: string[];
  }>;
  forwardMessagesAction: (messageIds: string[], targetConversationId: string) => Promise<{
    createdCount: number;
    queuedCount: number;
    failedToQueueCount: number;
    failureReason?: string;
  }>;
}) {
  const selectedMessageIds = ref<string[]>([]);
  const selectionStatusMessage = ref("");
  const selectionActionPending = ref(false);
  const forwardModalOpen = ref(false);
  const forwardErrorMessage = ref("");

  const selectedMessageItems = computed(() => {
    const selectedIds = new Set(selectedMessageIds.value);
    return options.getMessageRenderItems()
      .filter((item): item is Extract<InboxRenderItem, { kind: "message" }> => item.kind === "message")
      .filter((item) => selectedIds.has(item.message.id));
  });

  const selectionMode = computed(() => selectedMessageIds.value.length > 0);
  const selectedMessageCount = computed(() => selectedMessageItems.value.length);
  const canForwardSelectedMessages = computed(() => selectedMessageCount.value > 0);
  const canDeleteSelectedForAll = computed(() => {
    if (selectedMessageItems.value.length === 0) {
      return false;
    }

    return selectedMessageItems.value.every((item) => item.message.direction === "OUTBOUND");
  });

  const forwardConversationOptions = computed(() => {
    const activeConversationId = options.getActiveConversationId();
    return options.getConversationOptions().filter((conversationEntry) => {
      return conversationEntry.id !== activeConversationId;
    });
  });

  function clearSelectionStatus() {
    selectionStatusMessage.value = "";
  }

  function closeForwardDialog() {
    forwardModalOpen.value = false;
    forwardErrorMessage.value = "";
  }

  function clearSelection() {
    selectedMessageIds.value = [];
    clearSelectionStatus();
    closeForwardDialog();
  }

  function isMessageSelected(messageId: string) {
    return selectedMessageIds.value.includes(messageId);
  }

  function setSelectedMessageIds(nextIds: string[]) {
    selectedMessageIds.value = [...new Set(nextIds.filter((entry) => entry.trim().length > 0))];
  }

  function startMessageSelection(messageId: string) {
    if (!messageId.trim()) {
      return;
    }

    setSelectedMessageIds([...selectedMessageIds.value, messageId]);
    clearSelectionStatus();
  }

  function toggleMessageSelection(messageId: string) {
    if (!messageId.trim()) {
      return;
    }

    if (isMessageSelected(messageId)) {
      setSelectedMessageIds(selectedMessageIds.value.filter((entry) => entry !== messageId));
    } else {
      setSelectedMessageIds([...selectedMessageIds.value, messageId]);
    }

    if (!selectedMessageIds.value.length) {
      clearSelectionStatus();
      closeForwardDialog();
    }
  }

  function resolveTargetMessageIds(targetIds?: string[]) {
    if (Array.isArray(targetIds) && targetIds.length > 0) {
      return [...new Set(targetIds.filter((entry) => entry.trim().length > 0))];
    }

    return [...selectedMessageIds.value];
  }

  async function deleteMessagesForMe(targetIds?: string[]) {
    if (selectionActionPending.value) {
      return;
    }

    const ids = resolveTargetMessageIds(targetIds);
    if (!ids.length) {
      return;
    }

    selectionActionPending.value = true;
    clearSelectionStatus();

    try {
      const response = await options.deleteMessagesForMeAction(ids);
      const deletedIds = response.deletedIds.filter((entry) => ids.includes(entry));
      const nextSelectedIds = selectedMessageIds.value.filter((entry) => !deletedIds.includes(entry));
      setSelectedMessageIds(nextSelectedIds);
      closeForwardDialog();

      if (!deletedIds.length) {
        selectionStatusMessage.value = "Nenhuma mensagem foi removida.";
        return;
      }

      selectionStatusMessage.value =
        deletedIds.length === 1
          ? "Mensagem removida apenas para voce."
          : `${deletedIds.length} mensagens removidas apenas para voce.`;
    } catch (error) {
      selectionStatusMessage.value = toErrorMessage(error, "Nao foi possivel apagar a mensagem para voce.");
    } finally {
      selectionActionPending.value = false;
    }
  }

  async function deleteMessagesForAll(targetIds?: string[]) {
    if (selectionActionPending.value) {
      return;
    }

    const ids = resolveTargetMessageIds(targetIds);
    if (!ids.length) {
      return;
    }

    if (!canDeleteSelectedForAll.value && !targetIds?.length) {
      selectionStatusMessage.value = "So mensagens enviadas podem ser apagadas para todos.";
      return;
    }

    selectionActionPending.value = true;
    clearSelectionStatus();

    try {
      const response = await options.deleteMessagesForAllAction(ids);
      const updatedIds = response.updatedIds.filter((entry) => ids.includes(entry));
      setSelectedMessageIds(selectedMessageIds.value.filter((entry) => !updatedIds.includes(entry)));
      closeForwardDialog();

      if (!updatedIds.length) {
        selectionStatusMessage.value = "Nenhuma mensagem foi apagada para todos.";
        return;
      }

      const failedInfo =
        response.failedIds.length > 0 || response.skippedIds.length > 0
          ? ` (${response.failedIds.length} falharam, ${response.skippedIds.length} ignoradas)`
          : "";

      selectionStatusMessage.value =
        updatedIds.length === 1
          ? `Mensagem apagada para todos${failedInfo}.`
          : `${updatedIds.length} mensagens apagadas para todos${failedInfo}.`;
    } catch (error) {
      selectionStatusMessage.value = toErrorMessage(error, "Nao foi possivel apagar para todos.");
    } finally {
      selectionActionPending.value = false;
    }
  }

  function requestForwardMessages(targetIds?: string[]) {
    if (selectionActionPending.value) {
      return;
    }

    const ids = resolveTargetMessageIds(targetIds);
    if (!ids.length) {
      return;
    }

    setSelectedMessageIds(ids);
    clearSelectionStatus();
    forwardModalOpen.value = true;
  }

  // Encaminha para 1..5 destinos. Falha total mantem o modal aberto com o motivo; falha parcial
  // fecha e informa quantas nao foram.
  async function forwardMessagesToConversation(targetConversationIds: string | string[]) {
    if (selectionActionPending.value) {
      return;
    }

    const ids = resolveTargetMessageIds();
    const targets = [...new Set([targetConversationIds].flat().map((entry) => entry.trim()).filter(Boolean))];
    if (!ids.length || !targets.length) {
      return;
    }

    selectionActionPending.value = true;
    clearSelectionStatus();
    forwardErrorMessage.value = "";

    let created = 0;
    let failed = 0;
    let reason = "";
    try {
      for (const targetId of targets) {
        try {
          const response = await options.forwardMessagesAction(ids, targetId);
          created += response.createdCount;
          failed += response.failedToQueueCount;
          reason ||= response.failureReason ?? "";
        } catch (error) {
          failed += ids.length;
          reason ||= toErrorMessage(error, "Nao foi possivel encaminhar as mensagens.");
        }
      }

      if (created === 0) {
        forwardErrorMessage.value = reason || "Nao foi possivel encaminhar as mensagens.";
        return;
      }

      setSelectedMessageIds([]);
      closeForwardDialog();
      const base = created === 1 ? "Mensagem encaminhada." : `${created} mensagens encaminhadas.`;
      selectionStatusMessage.value = failed > 0
        ? `${base} ${failed} nao foram${reason ? `: ${reason}` : "."}`
        : base;
    } finally {
      selectionActionPending.value = false;
    }
  }

  return {
    selectionMode,
    selectedMessageCount,
    canForwardSelectedMessages,
    canDeleteSelectedForAll,
    selectionStatusMessage,
    selectionActionPending,
    forwardModalOpen,
    forwardErrorMessage,
    forwardConversationOptions,
    isMessageSelected,
    startMessageSelection,
    toggleMessageSelection,
    clearSelection,
    closeForwardDialog,
    deleteMessagesForMe,
    deleteMessagesForAll,
    requestForwardMessages,
    forwardMessagesToConversation
  };
}
