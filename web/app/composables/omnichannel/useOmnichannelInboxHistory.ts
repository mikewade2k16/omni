import { stabilizeById } from "~/composables/omnichannel/useOmnichannelStableList";
import { keepScrollAnchorWhilePrepending } from "~/composables/omnichannel/useOmnichannelScrollAnchor";
import { nextTick, type Ref, watch } from "vue";
import type { Conversation, GroupParticipant, Message } from "~/types";
import { ApiClientError } from "~/composables/useApi";
import type {
  ConversationsPageResponse,
  GroupParticipantsResponse,
  MessagesPageResponse,
  SyncConversationHistoryResponse,
  SyncOpenConversationsResponse,
  WhatsAppInstanceAccessState
} from "~/composables/omnichannel/useOmnichannelInboxShared";
import {
  MESSAGE_PAGE_SIZE,
  toArrayOrEmpty
} from "~/composables/omnichannel/useOmnichannelInboxShared";

export async function refreshAuthorizedActiveConversation(options: {
  preferredConversationId: string | null;
  conversations: Ref<Conversation[]>;
  activeConversationId: Ref<string | null>;
  isComposeOnlyConversation?: (conversationId: string) => boolean;
  refreshConversationMessages: (
    conversationId: string,
    refreshOptions: {
      silent?: boolean;
      syncHistory?: boolean;
      ensureUnreadBoundary?: boolean;
      replace?: boolean;
    }
  ) => Promise<void>;
}) {
  const candidates = [
    options.preferredConversationId,
    options.activeConversationId.value
  ].filter((entry, index, entries): entry is string => {
    return Boolean(entry) && entries.indexOf(entry) === index;
  });
  const authorizedConversationId = candidates.find((conversationId) => {
    return options.conversations.value.some((entry) => entry.id === conversationId);
  });

  if (!authorizedConversationId) {
    options.activeConversationId.value = null;
    return false;
  }

  options.activeConversationId.value = authorizedConversationId;
  await options.refreshConversationMessages(authorizedConversationId, {
    silent: true,
    syncHistory: false,
    ensureUnreadBoundary: true,
    replace: true
  });
  return true;
}

export function useOmnichannelInboxHistory(options: {
  apiFetch: <T = unknown>(path: string, init?: Record<string, unknown>) => Promise<T>;
  conversations: Ref<Conversation[]>;
  messages: Ref<Message[]>;
  visibleMessagesConversationId: Ref<string | null>;
  activeConversationId: Ref<string | null>;
  selectedInstanceId: Ref<string>;
  whatsappInstanceAccessState: Ref<WhatsAppInstanceAccessState>;
  search: Ref<string>;
  channel: Ref<string>;
  status: Ref<string>;
  loadingWhatsAppStatus: Ref<boolean>;
  isWhatsAppConfigured: Ref<boolean>;
  isWhatsAppConnected: Ref<boolean>;
  loadingConversations: Ref<boolean>;
  loadingMoreConversations: Ref<boolean>;
  loadingMessages: Ref<boolean>;
  loadingOlderMessages: Ref<boolean>;
  loadingGroupParticipants: Ref<boolean>;
  conversationsError: Ref<string>;
  messagesError: Ref<string>;
  hasMoreConversations: Ref<boolean>;
  nextConversationsCursor: Ref<string | null>;
  hasMoreMessages: Ref<boolean>;
  chatBodyRef: Ref<HTMLElement | null>;
  mentionAlertState: Ref<Record<string, number>>;
  groupParticipantsByConversation: Record<string, GroupParticipant[]>;
  realtimeMessageHydrationLocks: Set<string>;
  groupParticipantsRefreshAtByConversation: Map<string, number>;
  groupParticipantsInFlightByConversation: Set<string>;
  historySyncAttemptAtByConversation: Map<string, number>;
  historySyncInFlightByConversation: Set<string>;
  sortConversations: () => void;
  bootstrapReadState: () => void;
  getReadAt: (conversationId: string) => number | null;
  getSelectConversation: () => ((conversationId: string) => Promise<void>) | null;
  normalizeMessage: (messageEntry: Message) => Message;
  mergeMessages: (...chunks: Message[][]) => Message[];
  updateConversationPreviewFromMessage: (messageEntry: Message) => void;
  messageNeedsMediaHydration: (messageEntry: Message) => boolean;
  getScopeGeneration?: () => number;
  isScopeRefetching?: Ref<boolean>;
  isComposeOnlyConversation?: (conversationId: string) => boolean;
}) {
  const HISTORY_SYNC_COOLDOWN_MS = 120_000;
  const OPEN_CONVERSATIONS_SYNC_COOLDOWN_MS = 90_000;
  const CONVERSATION_CACHE_STALE_MS = 45_000;
  let conversationsRequestInFlight: Promise<void> | null = null;
  let conversationsRequestKey = "";
  let conversationsRequestController: AbortController | null = null;
  let openConversationsSyncRequestInFlight: Promise<SyncOpenConversationsResponse | null> | null = null;
  let openConversationsLastAttemptAt = 0;
  let openConversationsBootstrapCompleted = false;
  const messagesRequestInFlightByConversation = new Map<string, Promise<void>>();
  const conversationMessagesCache = new Map<string, {
    messages: Message[];
    hasMore: boolean;
    lastLoadedAt: number;
  }>();

  function currentScopeGeneration() {
    return options.getScopeGeneration?.() ?? 0;
  }

  function scopeChangedSince(generation: number) {
    return currentScopeGeneration() !== generation;
  }

  // O back responde 409 provider_action_unavailable enquanto a sincronizacao com o provedor
  // nao existe. Depois da primeira resposta assim, para de pedir nesta sessao da pagina:
  // evita uma requisicao (e um erro no console) a cada conversa aberta.
  let providerSyncUnavailable = false;

  function markProviderSyncUnavailable(error: unknown) {
    if (!(error instanceof ApiClientError) || error.statusCode !== 409) {
      return;
    }
    const code = (error.data as { error?: { code?: string } } | null)?.error?.code;
    if (code === "provider_action_unavailable") {
      providerSyncUnavailable = true;
    }
  }

  function canRunProviderSync() {
    if (providerSyncUnavailable) {
      return false;
    }

    if (options.loadingWhatsAppStatus.value) {
      return false;
    }

    if (!options.isWhatsAppConfigured.value) {
      return false;
    }

    return options.isWhatsAppConnected.value;
  }

  function cloneMessages(entries: Message[]) {
    return entries.map((entry) => options.normalizeMessage(entry));
  }

  function getConversationCache(conversationId: string) {
    return conversationMessagesCache.get(conversationId) ?? null;
  }

  function persistConversationCache(
    conversationId: string,
    messageEntries: Message[],
    hasMore: boolean,
    lastLoadedAt = Date.now()
  ) {
    conversationMessagesCache.set(conversationId, {
      messages: cloneMessages(messageEntries),
      hasMore,
      lastLoadedAt
    });
  }

  function applyConversationSnapshot(conversationId: string, snapshot: { messages: Message[]; hasMore: boolean }) {
    options.visibleMessagesConversationId.value = conversationId;
    options.messages.value = cloneMessages(snapshot.messages);
    options.hasMoreMessages.value = snapshot.hasMore;
  }

  function resolveConversationPreviewTimestamp(conversationId: string) {
    const conversationEntry = options.conversations.value.find((entry) => entry.id === conversationId);
    return Number(new Date(conversationEntry?.lastMessageAt ?? 0));
  }

  function resolveLatestMessageTimestamp(messageEntries: Message[]) {
    const lastMessage = messageEntries[messageEntries.length - 1] ?? null;
    return Number(new Date(lastMessage?.createdAt ?? 0));
  }

  function conversationCacheHasPreviewGap(
    conversationId: string,
    cacheEntry: { messages: Message[]; hasMore: boolean; lastLoadedAt: number }
  ) {
    const previewTimestamp = resolveConversationPreviewTimestamp(conversationId);
    const latestCachedTimestamp = resolveLatestMessageTimestamp(cacheEntry.messages);

    if (!Number.isFinite(previewTimestamp) || previewTimestamp <= 0) {
      return false;
    }

    if (!Number.isFinite(latestCachedTimestamp) || latestCachedTimestamp <= 0) {
      return true;
    }

    return previewTimestamp > latestCachedTimestamp;
  }

  function conversationNeedsUnreadBoundary(
    conversationId: string,
    messageEntries: Message[],
    hasMore: boolean
  ) {
    if (!hasMore || messageEntries.length < 1) {
      return false;
    }

    const readAt = options.getReadAt(conversationId);
    if (!readAt) {
      return false;
    }

    const conversationPreviewTimestamp = resolveConversationPreviewTimestamp(conversationId);
    if (!Number.isFinite(conversationPreviewTimestamp) || conversationPreviewTimestamp <= readAt) {
      return false;
    }

    const oldestLoadedTimestamp = Number(new Date(messageEntries[0]?.createdAt ?? 0));
    if (!Number.isFinite(oldestLoadedTimestamp)) {
      return false;
    }

    return oldestLoadedTimestamp > readAt;
  }

  function wait(ms: number) {
    return new Promise((resolve) => {
      setTimeout(resolve, ms);
    });
  }

  function formatLoadError(error: unknown, fallback: string) {
    if (error instanceof ApiClientError && error.message.trim()) {
      return error.message;
    }

    return fallback;
  }

  function mergeConversationsById(...chunks: Conversation[][]) {
    const byId = new Map<string, Conversation>();

    for (const chunk of chunks) {
      for (const conversationEntry of chunk) {
        const previous = byId.get(conversationEntry.id);
        byId.set(conversationEntry.id, previous
          ? { ...previous, ...conversationEntry }
          : conversationEntry);
      }
    }

    return [...byId.values()];
  }

  watch(
    () => ({
      conversationId: options.visibleMessagesConversationId.value,
      hasMore: options.hasMoreMessages.value,
      messages: options.messages.value
    }),
    (snapshot) => {
      if (!snapshot.conversationId) {
        return;
      }

      persistConversationCache(snapshot.conversationId, snapshot.messages, snapshot.hasMore);
    },
    {
      deep: true
    }
  );

  async function fetchMessagesPage(conversationId: string, beforeId?: string) {
    const query = new URLSearchParams({
      limit: String(MESSAGE_PAGE_SIZE)
    });

    if (beforeId) {
      query.set("beforeId", beforeId);
    }

    return options.apiFetch<MessagesPageResponse>(`/conversations/${conversationId}/messages?${query.toString()}`);
  }

  async function fetchMessageById(conversationId: string, messageId: string) {
    return options.apiFetch<Message>(`/conversations/${conversationId}/messages/${messageId}`);
  }

  async function handleConversationNotFound(conversationId: string) {
    conversationMessagesCache.delete(conversationId);

    if (options.isComposeOnlyConversation?.(conversationId)) {
      if (options.activeConversationId.value === conversationId) {
        options.messages.value = [];
        options.visibleMessagesConversationId.value = conversationId;
        options.hasMoreMessages.value = false;
        options.loadingMessages.value = false;
        options.messagesError.value = "";
      }
      options.conversations.value = options.conversations.value.filter((entry) => entry.id !== conversationId);
      return;
    }

    if (options.activeConversationId.value === conversationId) {
      options.activeConversationId.value = null;
      options.messages.value = [];
      options.visibleMessagesConversationId.value = null;
      options.hasMoreMessages.value = false;
      options.loadingMessages.value = false;
      options.messagesError.value = "";
    }

    options.conversations.value = options.conversations.value.filter((entry) => entry.id !== conversationId);

    const fallbackConversation = options.conversations.value[0];
    const selectConversation = options.getSelectConversation();
    if (fallbackConversation && selectConversation && options.activeConversationId.value === null) {
      try {
        await selectConversation(fallbackConversation.id);
      } catch {
        // fallback selection is best-effort after stale conversation removal.
      }
    }
  }

  async function refreshConversationMessages(
    conversationId: string,
    refreshOptions: {
      silent?: boolean;
      syncHistory?: boolean;
      ensureUnreadBoundary?: boolean;
      replace?: boolean;
    } = {}
  ) {
    const scopeGeneration = currentScopeGeneration();
    const cached = getConversationCache(conversationId);
    const shouldShowLoader =
      options.activeConversationId.value === conversationId &&
      refreshOptions.silent !== true &&
      !cached;

    if (shouldShowLoader) {
      options.loadingMessages.value = true;
    }
    if (options.activeConversationId.value === conversationId) {
      options.messagesError.value = "";
    }

    try {
      const response = await fetchMessagesPage(conversationId);
      if (scopeChangedSince(scopeGeneration)) {
        return;
      }
      const baseMessages = refreshOptions.replace
        ? []
        : options.visibleMessagesConversationId.value === conversationId
          ? options.messages.value
          : cached?.messages ?? [];
      const nextMessages = baseMessages.length > 0
        ? options.mergeMessages(baseMessages, response.messages)
        : options.mergeMessages(response.messages);
      const nextHasMore = refreshOptions.replace
        ? response.hasMore
        : response.hasMore ||
          cached?.hasMore ||
          (
            options.visibleMessagesConversationId.value === conversationId &&
            options.hasMoreMessages.value
          ) ||
          false;

      if (options.activeConversationId.value === conversationId) {
        options.visibleMessagesConversationId.value = conversationId;
        options.messages.value = stabilizeById(options.messages.value, nextMessages);
        options.hasMoreMessages.value = nextHasMore;

        if (refreshOptions.ensureUnreadBoundary !== false) {
          await ensureUnreadBoundaryLoaded(conversationId);
        }

        persistConversationCache(conversationId, options.messages.value, options.hasMoreMessages.value);
      } else {
        persistConversationCache(conversationId, nextMessages, nextHasMore);
      }

      if (refreshOptions.syncHistory !== false) {
        void syncConversationHistoryInBackground(conversationId);
      }
    } catch (error) {
      if (scopeChangedSince(scopeGeneration)) {
        return;
      }
      if (error instanceof ApiClientError && error.statusCode === 404) {
        await handleConversationNotFound(conversationId);
        return;
      }

      if (options.activeConversationId.value === conversationId) {
        options.messagesError.value = formatLoadError(
          error,
          "Nao foi possivel atualizar o historico desta conversa."
        );
      }
      throw error;
    } finally {
      if (shouldShowLoader && options.activeConversationId.value === conversationId) {
        options.loadingMessages.value = false;
      }
    }
  }

  function updateConversationCacheFromMessage(messageEntry: Message) {
    if (options.isScopeRefetching?.value) {
      return;
    }

    const conversationId = messageEntry.conversationId;
    const cached = getConversationCache(conversationId);
    const isVisibleConversation = options.visibleMessagesConversationId.value === conversationId;
    const baseMessages = isVisibleConversation
      ? options.messages.value
      : cached?.messages ?? [];

    if (!isVisibleConversation && baseMessages.length < 1) {
      return;
    }

    const nextMessages = options.mergeMessages(baseMessages, [messageEntry]);
    const nextHasMore = isVisibleConversation
      ? options.hasMoreMessages.value
      : (cached?.hasMore ?? false);

    if (isVisibleConversation) {
      // Mantem a identidade das mensagens que nao mudaram: o Vue so redesenha a nova/alterada.
      options.messages.value = stabilizeById(options.messages.value, nextMessages);
      options.hasMoreMessages.value = nextHasMore;
    }

    persistConversationCache(conversationId, nextMessages, nextHasMore);
  }

  async function hydrateRealtimeMediaMessage(conversationId: string, messageId: string) {
    if (options.isScopeRefetching?.value) {
      return;
    }

    const scopeGeneration = currentScopeGeneration();
    const key = `${conversationId}:${messageId}`;
    if (options.realtimeMessageHydrationLocks.has(key)) {
      return;
    }

    options.realtimeMessageHydrationLocks.add(key);
    const delays = [0, 350, 900, 1800];

    try {
      for (const delay of delays) {
        if (delay > 0) {
          await new Promise((resolve) => {
            setTimeout(resolve, delay);
          });
        }

        try {
          const messageEntry = options.normalizeMessage(await fetchMessageById(conversationId, messageId));
          if (scopeChangedSince(scopeGeneration)) {
            return;
          }
          updateConversationCacheFromMessage(messageEntry);
          options.updateConversationPreviewFromMessage(messageEntry);

          if (!options.messageNeedsMediaHydration(messageEntry)) {
            return;
          }
        } catch {
          // best-effort hydration for realtime payloads sanitized by the API.
        }
      }
    } finally {
      options.realtimeMessageHydrationLocks.delete(key);
    }
  }

  async function syncOpenConversations(force = false) {
    if (!canRunProviderSync()) {
      return null;
    }

    const now = Date.now();
    if (!force && now - openConversationsLastAttemptAt < OPEN_CONVERSATIONS_SYNC_COOLDOWN_MS) {
      return null;
    }

    if (openConversationsSyncRequestInFlight) {
      return openConversationsSyncRequestInFlight;
    }

    const scopeGeneration = currentScopeGeneration();
    const request = (async () => {
      openConversationsLastAttemptAt = Date.now();
      try {
        const result = await options.apiFetch<SyncOpenConversationsResponse>("/conversations/sync-open", {
          method: "POST",
          timeout: 120_000,
          body: {
            limitConversations: 200,
            includeGroups: true
          }
        });
        return scopeChangedSince(scopeGeneration) ? null : result;
      } catch (error) {
        markProviderSyncUnavailable(error);
        if (
          error instanceof ApiClientError &&
          [400, 404, 405, 409, 422, 503].includes(error.statusCode)
        ) {
          return null;
        }

        console.error("Nao foi possivel sincronizar conversas abertas do WhatsApp.", error);
        return null;
      }
    })();

    openConversationsSyncRequestInFlight = request;
    try {
      return await request;
    } finally {
      if (openConversationsSyncRequestInFlight === request) {
        openConversationsSyncRequestInFlight = null;
      }
    }
  }

  async function syncOpenConversationsInBackground() {
    if (openConversationsBootstrapCompleted) {
      return;
    }

    const result = await syncOpenConversations();
    if (!result) {
      return;
    }

    openConversationsBootstrapCompleted = true;

    if (result.createdCount < 1 && result.updatedCount < 1) {
      return;
    }

    await loadConversations({ skipOpenSync: true });
  }

  async function loadConversations(loadOptions: {
    skipOpenSync?: boolean;
    append?: boolean;
    preserveActive?: boolean;
    autoSelect?: boolean;
    // Atualizacao em segundo plano: nao acende "Atualizando conversas..." nem desloca a lista.
    silent?: boolean;
  } = {}) {
    const scopeGeneration = currentScopeGeneration();
    const whatsappAccessResolved = options.whatsappInstanceAccessState.value === "resolved-nonempty";
    const append = loadOptions.append === true;
    const cursor = append ? options.nextConversationsCursor.value : null;
    if (append && (!options.hasMoreConversations.value || !cursor)) {
      return;
    }

    const query = new URLSearchParams({ limit: "100" });
    const normalizedSearch = options.search.value.trim();
    if (normalizedSearch) {
      query.set("search", normalizedSearch);
    }
    if (options.channel.value === "WHATSAPP" && !whatsappAccessResolved) {
      options.conversations.value = [];
      options.hasMoreConversations.value = false;
      options.nextConversationsCursor.value = null;
      options.conversationsError.value = "";
      return;
    }
    if (options.channel.value === "all" && !whatsappAccessResolved) {
      query.set("channel", "INSTAGRAM");
    } else if (options.channel.value !== "all") {
      query.set("channel", options.channel.value);
    }
    if (options.status.value !== "all") {
      query.set("status", options.status.value);
    }
    if (whatsappAccessResolved && options.selectedInstanceId.value !== "all") {
      query.set("instanceId", options.selectedInstanceId.value);
    }
    if (cursor) {
      query.set("before", cursor);
    }
    const requestKey = query.toString();

    if (conversationsRequestInFlight && conversationsRequestKey === requestKey) {
      await conversationsRequestInFlight;
      return;
    }

    conversationsRequestController?.abort();
    const requestController = new AbortController();
    conversationsRequestController = requestController;
    conversationsRequestKey = requestKey;
    options.loadingConversations.value = false;
    options.loadingMoreConversations.value = false;
    if (append) {
      options.loadingMoreConversations.value = true;
    } else {
      if (!loadOptions.silent) {
        options.loadingConversations.value = true;
      }
      options.hasMoreConversations.value = false;
      options.nextConversationsCursor.value = null;
    }
    options.conversationsError.value = "";

    const request = (async () => {
      let requestSucceeded = false;
      try {
        let response: unknown = null;
        let lastError: unknown = null;

        for (let attempt = 0; attempt < 3; attempt += 1) {
          if (
            requestController.signal.aborted ||
            conversationsRequestController !== requestController
          ) {
            return;
          }
          try {
            response = await options.apiFetch<ConversationsPageResponse>(`/conversations?${requestKey}`, {
              timeout: 30_000,
              signal: requestController.signal
            });
            break;
          } catch (error) {
            lastError = error;
            if (requestController.signal.aborted) {
              return;
            }
            if (attempt < 2) {
              await wait(600 * (attempt + 1));
            }
          }
        }

        if (response === null) {
          throw lastError ?? new Error("Falha ao carregar conversas.");
        }

        if (
          requestController.signal.aborted ||
          conversationsRequestController !== requestController ||
          scopeChangedSince(scopeGeneration)
        ) {
          return;
        }

        const page = response as ConversationsPageResponse;
        if (!Array.isArray(page.conversations) || typeof page.hasMore !== "boolean") {
          throw new Error("Resposta invalida ao carregar conversas.");
        }
        const nextCursor = page.nextCursor?.trim() || null;
        if (page.hasMore && !nextCursor) {
          throw new Error("Resposta invalida de paginacao das conversas.");
        }

        const receivedConversations = toArrayOrEmpty<Conversation>(page.conversations);
        if (append) {
          options.conversations.value = mergeConversationsById(
            options.conversations.value,
            receivedConversations
          );
        } else {
          const activeConversation = loadOptions.preserveActive === false
            ? undefined
            : options.conversations.value.find((entry) => {
                return entry.id === options.activeConversationId.value;
              });
          options.conversations.value = stabilizeById(
            options.conversations.value,
            mergeConversationsById(
              activeConversation ? [activeConversation] : [],
              receivedConversations
            )
          );
        }
        options.hasMoreConversations.value = Boolean(page.hasMore);
        options.nextConversationsCursor.value = nextCursor;

        if (!page.hasMore) {
          const conversationIds = new Set(options.conversations.value.map((entry) => entry.id));
          options.mentionAlertState.value = Object.fromEntries(
            Object.entries(options.mentionAlertState.value).filter(([conversationId, count]) => {
              return Number(count) > 0 && conversationIds.has(conversationId);
            })
          );
        }
        options.sortConversations();
        options.bootstrapReadState();

        if (
          !append &&
          loadOptions.autoSelect === true &&
          !options.activeConversationId.value &&
          options.conversations.value.length > 0
        ) {
          const firstConversation = options.conversations.value[0];
          const selectConversation = options.getSelectConversation();
          if (firstConversation && selectConversation) {
            await selectConversation(firstConversation.id);
          }
        }
        requestSucceeded = true;
      } catch (error) {
        if (!requestController.signal.aborted) {
          console.error("Nao foi possivel carregar conversas no momento.", error);
          if (conversationsRequestController === requestController) {
            options.conversationsError.value = formatLoadError(
              error,
              append
                ? "Nao foi possivel carregar mais conversas."
                : "Nao foi possivel carregar as conversas."
            );
          }
        }
      } finally {
        if (conversationsRequestController === requestController) {
          options.loadingConversations.value = false;
          options.loadingMoreConversations.value = false;
        }
        if (
          requestSucceeded &&
          !append &&
          !requestController.signal.aborted &&
          !loadOptions.skipOpenSync &&
          !openConversationsBootstrapCompleted
        ) {
          void syncOpenConversationsInBackground();
        }
      }
    })();

    conversationsRequestInFlight = request;
    try {
      await request;
    } finally {
      if (conversationsRequestInFlight === request) {
        conversationsRequestInFlight = null;
        conversationsRequestController = null;
        conversationsRequestKey = "";
      }
    }
  }

  async function loadMoreConversations() {
    await loadConversations({ skipOpenSync: true, append: true });
  }

  async function ensureUnreadBoundaryLoaded(conversationId: string) {
    const scopeGeneration = currentScopeGeneration();
    const readAt = options.getReadAt(conversationId);
    if (!readAt) {
      return;
    }

    let guard = 0;

    while (
      options.activeConversationId.value === conversationId &&
      options.hasMoreMessages.value &&
      options.messages.value.length > 0 &&
      Number(new Date(options.messages.value[0]?.createdAt ?? 0)) > readAt &&
      guard < 6
    ) {
      const oldestMessage = options.messages.value[0];
      if (!oldestMessage) {
        return;
      }

      const oldestId = oldestMessage.id;
      const response = await fetchMessagesPage(conversationId, oldestId);
      if (
        options.activeConversationId.value !== conversationId ||
        scopeChangedSince(scopeGeneration)
      ) {
        return;
      }
      await keepScrollAnchorWhilePrepending(
        options.chatBodyRef.value,
        () => {
          options.messages.value = options.mergeMessages(response.messages, options.messages.value);
          options.hasMoreMessages.value = response.hasMore;
        },
        () => nextTick()
      );
      guard += 1;
    }
  }

  async function loadConversationMessages(
    conversationId: string,
    loadOptions: {
      forceRefresh?: boolean;
    } = {}
  ) {
    const existingRequest = messagesRequestInFlightByConversation.get(conversationId);
    if (existingRequest) {
      await existingRequest;
      return;
    }

    const request = (async () => {
      const scopeGeneration = currentScopeGeneration();
      const cached = getConversationCache(conversationId);
      const canUseCache = !loadOptions.forceRefresh && cached && cached.messages.length > 0;
      if (options.activeConversationId.value === conversationId) {
        options.messagesError.value = "";
        options.loadingMessages.value = false;
      }

      if (canUseCache) {
        applyConversationSnapshot(conversationId, cached);

        const needsImmediateRefresh =
          conversationCacheHasPreviewGap(conversationId, cached) ||
          Date.now() - cached.lastLoadedAt > CONVERSATION_CACHE_STALE_MS;
        const needsUnreadBoundary = conversationNeedsUnreadBoundary(
          conversationId,
          cached.messages,
          cached.hasMore
        );

        try {
          if (needsImmediateRefresh) {
            await refreshConversationMessages(conversationId, {
              silent: true,
              syncHistory: true,
              ensureUnreadBoundary: true
            });
          } else if (needsUnreadBoundary) {
            await ensureUnreadBoundaryLoaded(conversationId);
            persistConversationCache(conversationId, options.messages.value, options.hasMoreMessages.value);
          }
        } catch (error) {
          console.error("Nao foi possivel atualizar mensagens da conversa em background.", error);
          if (options.activeConversationId.value === conversationId) {
            options.messagesError.value = formatLoadError(
              error,
              "Nao foi possivel atualizar o historico desta conversa."
            );
          }
        }

        return;
      }

      options.loadingMessages.value = true;
      try {
        const response = await fetchMessagesPage(conversationId);
        if (scopeChangedSince(scopeGeneration)) {
          return;
        }
        const nextMessages = options.mergeMessages(response.messages);
        if (options.activeConversationId.value !== conversationId) {
          persistConversationCache(conversationId, nextMessages, response.hasMore);
          return;
        }

        options.visibleMessagesConversationId.value = conversationId;
        options.messages.value = nextMessages;
        options.hasMoreMessages.value = response.hasMore;

        await ensureUnreadBoundaryLoaded(conversationId);
        persistConversationCache(conversationId, options.messages.value, options.hasMoreMessages.value);
        void syncConversationHistoryInBackground(conversationId);
      } catch (error) {
        if (scopeChangedSince(scopeGeneration)) {
          return;
        }
        if (error instanceof ApiClientError && error.statusCode === 404) {
          await handleConversationNotFound(conversationId);
          return;
        }

        console.error("Nao foi possivel carregar mensagens da conversa.", error);
        if (options.activeConversationId.value === conversationId) {
          options.messagesError.value = formatLoadError(
            error,
            "Nao foi possivel carregar o historico desta conversa."
          );
        }
      } finally {
        if (options.activeConversationId.value === conversationId) {
          options.loadingMessages.value = false;
        }
      }
    })();

    messagesRequestInFlightByConversation.set(conversationId, request);
    try {
      await request;
    } finally {
      if (messagesRequestInFlightByConversation.get(conversationId) === request) {
        messagesRequestInFlightByConversation.delete(conversationId);
      }
    }
  }

  async function syncConversationHistory(conversationId: string) {
    if (!canRunProviderSync()) {
      return null;
    }

    const now = Date.now();
    const lastAttemptAt = options.historySyncAttemptAtByConversation.get(conversationId) ?? 0;
    if (now - lastAttemptAt < HISTORY_SYNC_COOLDOWN_MS) {
      return null;
    }

    if (options.historySyncInFlightByConversation.has(conversationId)) {
      return null;
    }

    const conversationEntry = options.conversations.value.find((entry) => entry.id === conversationId);
    if (!conversationEntry || conversationEntry.channel !== "WHATSAPP") {
      return null;
    }

    const scopeGeneration = currentScopeGeneration();
    options.historySyncAttemptAtByConversation.set(conversationId, now);
    options.historySyncInFlightByConversation.add(conversationId);

    try {
      const result = await options.apiFetch<SyncConversationHistoryResponse>(
        `/conversations/${conversationId}/messages/sync-history`,
        {
          method: "POST",
          timeout: 120_000,
          body: {
            maxMessages: 300
          }
        }
      );
      return scopeChangedSince(scopeGeneration) ? null : result;
    } catch (error) {
      markProviderSyncUnavailable(error);
      return null;
    } finally {
      options.historySyncInFlightByConversation.delete(conversationId);
    }
  }

  async function syncConversationHistoryInBackground(conversationId: string) {
    const result = await syncConversationHistory(conversationId);
    if (!result || result.processedCount < 1) {
      return;
    }

    if (options.activeConversationId.value !== conversationId) {
      return;
    }

    try {
      await refreshConversationMessages(conversationId, {
        silent: true,
        syncHistory: false,
        ensureUnreadBoundary: true
      });
    } catch {
      // best-effort refresh after sync.
    }
  }

  async function loadGroupParticipants(conversationId: string, force = false) {
    if (options.groupParticipantsInFlightByConversation.has(conversationId)) {
      return;
    }

    const conversationEntry = options.conversations.value.find((entry) => entry.id === conversationId);
    if (!conversationEntry?.externalId.endsWith("@g.us")) {
      options.groupParticipantsByConversation[conversationId] = [];
      return;
    }

    if (!force && options.groupParticipantsByConversation[conversationId]?.length) {
      return;
    }

    options.loadingGroupParticipants.value = true;
    options.groupParticipantsInFlightByConversation.add(conversationId);
    try {
      const response = await options.apiFetch<GroupParticipantsResponse>(
        `/conversations/${conversationId}/group-participants`,
        {
          timeout: 15_000
        }
      );
      options.groupParticipantsByConversation[conversationId] = response.participants ?? [];
    } catch {
      if (!options.groupParticipantsByConversation[conversationId]) {
        options.groupParticipantsByConversation[conversationId] = [];
      }
    } finally {
      options.groupParticipantsInFlightByConversation.delete(conversationId);
      options.loadingGroupParticipants.value = false;
    }
  }

  function shouldRefreshGroupParticipantsFromMessage(messageEntry: Message) {
    const conversationEntry = options.conversations.value.find((entry) => entry.id === messageEntry.conversationId);
    if (!conversationEntry || !conversationEntry.externalId.endsWith("@g.us")) {
      return false;
    }

    if (messageEntry.direction !== "INBOUND") {
      return false;
    }

    return true;
  }

  function scheduleGroupParticipantsRefresh(messageEntry: Message, force = false) {
    if (!shouldRefreshGroupParticipantsFromMessage(messageEntry)) {
      return;
    }

    const conversationId = messageEntry.conversationId;
    const now = Date.now();
    const lastRunAt = options.groupParticipantsRefreshAtByConversation.get(conversationId) ?? 0;

    if (!force && now - lastRunAt < 45_000) {
      return;
    }

    options.groupParticipantsRefreshAtByConversation.set(conversationId, now);
    void loadGroupParticipants(conversationId, true);
  }

  async function loadOlderMessages() {
    if (
      !options.activeConversationId.value ||
      !options.hasMoreMessages.value ||
      options.loadingOlderMessages.value ||
      !options.messages.value.length
    ) {
      return;
    }

    const conversationId = options.activeConversationId.value;
    const container = options.chatBodyRef.value;
    if (!container) {
      return;
    }

    const scopeGeneration = currentScopeGeneration();
    options.loadingOlderMessages.value = true;
    options.messagesError.value = "";

    try {
      const previousHeight = container.scrollHeight;
      const previousTop = container.scrollTop;
      const oldestMessage = options.messages.value[0];
      if (!oldestMessage) {
        return;
      }

      const oldestMessageId = oldestMessage.id;

      const response = await fetchMessagesPage(conversationId, oldestMessageId);
      if (
        options.activeConversationId.value !== conversationId ||
        scopeChangedSince(scopeGeneration)
      ) {
        return;
      }
      options.messages.value = options.mergeMessages(response.messages, options.messages.value);
      options.hasMoreMessages.value = response.hasMore;

      await nextTick();

      const nextHeight = container.scrollHeight;
      const diff = nextHeight - previousHeight;
      container.scrollTop = previousTop + diff;
    } catch (error) {
      if (options.activeConversationId.value === conversationId) {
        options.messagesError.value = formatLoadError(
          error,
          "Nao foi possivel carregar mensagens anteriores."
        );
      }
    } finally {
      options.loadingOlderMessages.value = false;
    }
  }

  function clearConversationCaches(conversationIds: string[]) {
    const ids = new Set(conversationIds);
    for (const conversationId of ids) {
      conversationMessagesCache.delete(conversationId);
      messagesRequestInFlightByConversation.delete(conversationId);
      options.groupParticipantsByConversation[conversationId] = [];
      options.groupParticipantsRefreshAtByConversation.delete(conversationId);
      options.groupParticipantsInFlightByConversation.delete(conversationId);
      options.historySyncAttemptAtByConversation.delete(conversationId);
      options.historySyncInFlightByConversation.delete(conversationId);
    }

    for (const key of options.realtimeMessageHydrationLocks) {
      const separatorIndex = key.indexOf(":");
      const conversationId = separatorIndex >= 0 ? key.slice(0, separatorIndex) : key;
      if (ids.has(conversationId)) {
        options.realtimeMessageHydrationLocks.delete(key);
      }
    }
  }

  function clearAllConversationCaches() {
    conversationsRequestController?.abort();
    conversationsRequestController = null;
    conversationsRequestInFlight = null;
    conversationsRequestKey = "";
    openConversationsSyncRequestInFlight = null;
    openConversationsLastAttemptAt = 0;
    openConversationsBootstrapCompleted = false;
    conversationMessagesCache.clear();
    messagesRequestInFlightByConversation.clear();
    options.realtimeMessageHydrationLocks.clear();
    options.groupParticipantsRefreshAtByConversation.clear();
    options.groupParticipantsInFlightByConversation.clear();
    options.historySyncAttemptAtByConversation.clear();
    options.historySyncInFlightByConversation.clear();
    for (const conversationId of Object.keys(options.groupParticipantsByConversation)) {
      options.groupParticipantsByConversation[conversationId] = [];
    }
  }

  return {
    fetchMessagesPage,
    hydrateRealtimeMediaMessage,
    loadConversations,
    loadMoreConversations,
    loadConversationMessages,
    refreshConversationMessages,
    syncConversationHistory,
    loadGroupParticipants,
    loadOlderMessages,
    scheduleGroupParticipantsRefresh,
    updateConversationCacheFromMessage,
    clearConversationCaches,
    clearAllConversationCaches
  };
}
