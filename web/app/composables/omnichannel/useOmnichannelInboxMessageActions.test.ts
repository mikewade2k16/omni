import { computed, ref } from "vue";
import { describe, expect, it, vi } from "vitest";
import type { Conversation, Message } from "~/types";
import { useOmnichannelInboxMessageActions } from "./useOmnichannelInboxMessageActions";

const msg = (id: string, extra: Partial<Message> = {}) =>
  ({ id, conversationId: "c1", direction: "OUTBOUND", ...extra }) as unknown as Message;

function setup(apiResult: unknown | Error, opts: { canManage?: boolean; active?: string | null } = {}) {
  const messages = ref<Message[]>([msg("m1"), msg("m2"), msg("m3")]);
  const upsertConversation = vi.fn();
  const updatePreview = vi.fn();
  const loadConversationMessages = vi.fn(async () => undefined);
  const apiFetch = vi.fn(async () => {
    if (apiResult instanceof Error) throw apiResult;
    return apiResult;
  });
  const actions = useOmnichannelInboxMessageActions({
    canManageConversation: computed(() => opts.canManage ?? true),
    activeConversationId: ref(opts.active === undefined ? "c1" : opts.active),
    conversations: ref([{ id: "c2" }] as unknown as Conversation[]),
    messages,
    apiFetch: apiFetch as never,
    upsertConversation,
    mergeMessages: (...chunks) => [...new Map(chunks.flat().map((m) => [m.id, m])).values()],
    updateConversationPreviewFromMessage: updatePreview,
    scheduleStickyDateRefresh: vi.fn(),
    loadConversationMessages
  });
  return { actions, messages, apiFetch, upsertConversation, updatePreview, loadConversationMessages };
}

describe("apagar para mim", () => {
  it("remove da tela somente os ids confirmados e atualiza a conversa", async () => {
    const ctx = setup({ deletedIds: ["m1"], skippedIds: ["m2"], conversation: { id: "c1" } });
    await ctx.actions.deleteMessagesForMe(["m1", "m2"]);

    expect(ctx.messages.value.map((m) => m.id)).toEqual(["m2", "m3"]);
    expect(ctx.upsertConversation).toHaveBeenCalledWith({ id: "c1" });
  });

  it.each([[null], [undefined], [{ deletedIds: null, skippedIds: null, conversation: null }]])(
    "resposta vazia/nula (%j) nao quebra nem remove nada",
    async (payload) => {
      const ctx = setup(payload);
      await expect(ctx.actions.deleteMessagesForMe(["m1"])).resolves.not.toThrow();
      expect(ctx.messages.value).toHaveLength(3);
    }
  );

  it("sem ids nao chama a API", async () => {
    const ctx = setup({});
    await ctx.actions.deleteMessagesForMe(["  ", ""]);
    expect(ctx.apiFetch).not.toHaveBeenCalled();
  });
});

describe("apagar para todos", () => {
  it("mescla as mensagens atualizadas (apagadas) e o preview", async () => {
    const ctx = setup({
      updatedIds: ["m1"], skippedIds: [], failedIds: [],
      messages: [msg("m1", { status: "DELETED" } as Partial<Message>)]
    });
    await ctx.actions.deleteMessagesForAll(["m1"]);

    expect((ctx.messages.value.find((m) => m.id === "m1") as unknown as { status: string }).status).toBe("DELETED");
    expect(ctx.updatePreview).toHaveBeenCalledTimes(1);
  });

  it.each([[null], [{ updatedIds: null, messages: null }]])("resposta nula (%j) nao quebra", async (payload) => {
    const ctx = setup(payload);
    await expect(ctx.actions.deleteMessagesForAll(["m1"])).resolves.not.toThrow();
  });

  it("falha na API recarrega as mensagens do servidor e propaga o erro", async () => {
    const ctx = setup(new Error("502"));
    await expect(ctx.actions.deleteMessagesForAll(["m1"])).rejects.toThrow("502");
    expect(ctx.loadConversationMessages).toHaveBeenCalledWith("c1", { forceRefresh: true });
  });
});

describe("encaminhar", () => {
  const response = (messages: Message[] | null) => ({
    sourceConversationId: "c1", targetConversationId: "c2",
    createdCount: 1, queuedCount: 1, failedToQueueCount: 0, failedToQueueIds: [], messages
  });

  it("para outra conversa atualiza o preview sem tocar na lista aberta", async () => {
    const ctx = setup(response([msg("f1", { conversationId: "c2" })]));
    await ctx.actions.forwardMessagesToConversation(["m1"], "c2");

    expect(ctx.updatePreview).toHaveBeenCalledTimes(1);
    expect(ctx.messages.value.map((m) => m.id)).toEqual(["m1", "m2", "m3"]);
  });

  it("para a conversa aberta mescla as mensagens na lista", async () => {
    const ctx = setup(response([msg("f1")]));
    await ctx.actions.forwardMessagesToConversation(["m1"], "c1");
    expect(ctx.messages.value.map((m) => m.id)).toContain("f1");
  });

  it("messages nulo nao quebra", async () => {
    const ctx = setup(response(null));
    await expect(ctx.actions.forwardMessagesToConversation(["m1"], "c2")).resolves.toBeTruthy();
  });

  it("exige conversa destino", async () => {
    const ctx = setup(response([]));
    await expect(ctx.actions.forwardMessagesToConversation(["m1"], "  ")).rejects.toThrow(/destino/);
  });
});

describe("permissoes", () => {
  it("perfil somente leitura nao executa nenhuma acao", async () => {
    const ctx = setup({}, { canManage: false });
    await expect(ctx.actions.deleteMessagesForMe(["m1"])).rejects.toThrow(/somente leitura/);
    await expect(ctx.actions.deleteMessagesForAll(["m1"])).rejects.toThrow(/somente leitura/);
    await expect(ctx.actions.forwardMessagesToConversation(["m1"], "c2")).rejects.toThrow(/somente leitura/);
    expect(ctx.apiFetch).not.toHaveBeenCalled();
  });

  it("sem conversa ativa nao executa", async () => {
    const ctx = setup({}, { active: null });
    await expect(ctx.actions.deleteMessagesForMe(["m1"])).rejects.toThrow(/Selecione uma conversa/);
  });
});
