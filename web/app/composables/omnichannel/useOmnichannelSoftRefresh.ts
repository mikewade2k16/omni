import type { OmnichannelScopeInvalidationEvent } from "~/composables/omnichannel/useOmnichannelScopeInvalidation";

// Regra de ouro do inbox: um evento de MENSAGEM (resposta, ACK, reacao, apagar) nunca pode
// derrubar o estado de acesso/status nem esvaziar a tela. So mudancas de escopo
// (access_scope_changed, history_reset, troca de conta) usam o refresh completo e fail-closed.

export function canUseSoftRefresh(input: {
  event?: Pick<OmnichannelScopeInvalidationEvent, "reason"> | null;
  // soft: verificacao periodica (batimento, volta para a aba, fallback sem socket). Nunca
  // muda escopo; so confere se algo chegou sem aviso.
  soft?: boolean;
  clearAll?: boolean;
  invalidateInFlight?: boolean;
  accessState: string;
}): boolean {
  return (
    (input.event?.reason === "message_changed" || (input.soft === true && !input.event)) &&
    !input.clearAll &&
    !input.invalidateInFlight &&
    input.accessState === "resolved-nonempty"
  );
}

export function createSoftRefresher(dependencies: {
  getActiveConversationId: () => string | null;
  reloadConversations: () => Promise<unknown>;
  reloadActiveConversationMessages: (conversationId: string) => Promise<unknown>;
}) {
  let inFlight: Promise<void> | null = null;
  let queued = false;

  // Rajadas de eventos colapsam em no maximo uma rodada extra: nada de fila crescente.
  async function refresh(): Promise<void> {
    if (inFlight) {
      queued = true;
      await inFlight;
      return;
    }
    const request = (async () => {
      do {
        queued = false;
        const activeId = dependencies.getActiveConversationId();
        await Promise.allSettled([
          dependencies.reloadConversations(),
          activeId ? dependencies.reloadActiveConversationMessages(activeId) : Promise.resolve()
        ]);
      } while (queued);
    })();
    inFlight = request;
    try {
      await request;
    } finally {
      if (inFlight === request) {
        inFlight = null;
      }
    }
  }

  return { refresh };
}
