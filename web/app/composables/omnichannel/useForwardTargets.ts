import { onScopeDispose, ref, watch, computed, type Ref } from "vue";
import type { Conversation } from "~/types";
import type { ConversationsPageResponse } from "./useOmnichannelInboxShared";

// Destinos do Encaminhar vindos do SERVIDOR, independentes do filtro/aba/busca da barra lateral:
// recentes pelo ultimo envio proprio (sort=ownOutbound), a lista geral e, com busca, a busca do
// servidor (acha conversa que nao esta carregada no inbox). A lista local entra como reserva
// enquanto carrega ou se o servidor falhar.

const RECENT_LIMIT = 6;
const BROWSE_LIMIT = 100;
const SEARCH_LIMIT = 50;
const SEARCH_DEBOUNCE_MS = 250;

type ApiFetch = <T>(path: string, options?: { signal?: AbortSignal; timeout?: number }) => Promise<T>;

export function mergeConversationsById(...lists: Conversation[][]): Conversation[] {
  const byId = new Map<string, Conversation>();
  for (const list of lists) {
    for (const entry of list) {
      // A versao do servidor (mais nova) sobrescreve a local, preservando campos que so ela tem.
      byId.set(entry.id, { ...byId.get(entry.id), ...entry });
    }
  }
  return [...byId.values()];
}

export function useForwardTargets(options: {
  apiFetch: ApiFetch;
  isOpen: () => boolean;
  search: Ref<string>;
  localConversations: () => Conversation[];
}) {
  const remote = ref<Conversation[]>([]);
  const searchResults = ref<Conversation[]>([]);
  const loading = ref(false);
  let baseController: AbortController | null = null;
  let searchController: AbortController | null = null;
  let searchTimer: ReturnType<typeof setTimeout> | null = null;

  async function fetchPage(query: string, signal: AbortSignal) {
    const page = await options.apiFetch<ConversationsPageResponse>(`/conversations?${query}`, {
      signal,
      timeout: 20_000
    });
    return Array.isArray(page?.conversations) ? page.conversations : [];
  }

  async function loadBase() {
    baseController?.abort();
    const controller = new AbortController();
    baseController = controller;
    loading.value = true;
    try {
      const [recent, browse] = await Promise.all([
        fetchPage(`sort=ownOutbound&limit=${RECENT_LIMIT}`, controller.signal),
        fetchPage(`limit=${BROWSE_LIMIT}`, controller.signal)
      ]);
      if (!controller.signal.aborted) remote.value = mergeConversationsById(browse, recent);
    } catch {
      // Sem servidor fica a lista local; o envio em si mostra o erro se houver.
    } finally {
      if (baseController === controller) loading.value = false;
    }
  }

  async function runSearch(term: string) {
    searchController?.abort();
    const controller = new AbortController();
    searchController = controller;
    try {
      const params = new URLSearchParams({ search: term, limit: String(SEARCH_LIMIT) });
      const found = await fetchPage(params.toString(), controller.signal);
      if (!controller.signal.aborted) searchResults.value = found;
    } catch {
      if (!controller.signal.aborted) searchResults.value = [];
    }
  }

  function reset() {
    baseController?.abort();
    searchController?.abort();
    if (searchTimer) clearTimeout(searchTimer);
    remote.value = [];
    searchResults.value = [];
    loading.value = false;
  }

  watch(options.isOpen, (open) => (open ? void loadBase() : reset()), { immediate: true });

  watch(options.search, (value) => {
    if (searchTimer) clearTimeout(searchTimer);
    const term = value.trim();
    if (term.length < 2) {
      searchController?.abort();
      searchResults.value = [];
      return;
    }
    searchTimer = setTimeout(() => void runSearch(term), SEARCH_DEBOUNCE_MS);
  });

  onScopeDispose(reset);

  const conversations = computed(() =>
    mergeConversationsById(options.localConversations(), remote.value, searchResults.value)
  );

  return { conversations, loading };
}
