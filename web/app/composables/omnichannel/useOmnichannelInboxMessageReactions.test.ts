import { computed, ref } from "vue";
import { describe, expect, it, vi } from "vitest";
import type { Message } from "~/types";
import { useOmnichannelInboxMessageReactions } from "./useOmnichannelInboxMessageReactions";

function build(apiResponse: unknown | Error, canManage = true) {
  const base = { id: "m1", conversationId: "c1", metadataJson: {} } as unknown as Message;
  const messages = ref<Message[]>([base]);
  const sendError = ref("");
  const apiFetch = vi.fn(async () => {
    if (apiResponse instanceof Error) throw apiResponse;
    return apiResponse;
  });
  const loadConversationMessages = vi.fn(async () => undefined);
  const { reactToMessage } = useOmnichannelInboxMessageReactions({
    canManageConversation: computed(() => canManage),
    activeConversationId: ref("c1"),
    messages,
    sendError,
    user: ref({ id: "u1", name: "Ana" }),
    apiFetch: apiFetch as never,
    normalizeMessage: (entry) => entry,
    mergeMessages: (...chunks) => [...new Map(chunks.flat().map((entry) => [entry.id, entry])).values()],
    updateConversationPreviewFromMessage: vi.fn(),
    loadConversationMessages
  });
  return { reactToMessage, messages, sendError, loadConversationMessages, apiFetch };
}

describe("useOmnichannelInboxMessageReactions", () => {
  it("mantem a reacao otimista quando o backend responde 204 sem corpo", async () => {
    const ctx = build(undefined);
    await ctx.reactToMessage({ messageId: "m1", emoji: "👍" });

    expect(ctx.sendError.value).toBe("");
    expect(ctx.loadConversationMessages).not.toHaveBeenCalled();
    const metadata = ctx.messages.value[0]?.metadataJson as { reactions?: { summary?: Record<string, number> } };
    expect(metadata.reactions?.summary).toEqual({ "👍": 1 });
  });

  const summaryOf = (ctx: ReturnType<typeof build>) =>
    (ctx.messages.value[0]?.metadataJson as { reactions?: { summary?: Record<string, number> } }).reactions?.summary;

  it.each([[null], [""], [{}]])("corpo vazio (%j) tambem nao gera erro", async (payload) => {
    const ctx = build(payload);
    await ctx.reactToMessage({ messageId: "m1", emoji: "❤️" });
    expect(ctx.sendError.value).toBe("");
    expect(summaryOf(ctx)).toEqual({ "❤️": 1 });
  });

  it("envia POST /reaction com o emoji", async () => {
    const ctx = build(undefined);
    await ctx.reactToMessage({ messageId: "m1", emoji: "👍" });
    expect(ctx.apiFetch).toHaveBeenCalledWith("/conversations/c1/messages/m1/reaction", {
      method: "POST",
      body: { emoji: "👍" }
    });
  });

  it("remover a reacao (emoji nulo) limpa o resumo e envia null", async () => {
    const ctx = build(undefined);
    await ctx.reactToMessage({ messageId: "m1", emoji: "👍" });
    await ctx.reactToMessage({ messageId: "m1", emoji: null });
    expect(summaryOf(ctx)).toEqual({});
    expect(ctx.apiFetch).toHaveBeenLastCalledWith("/conversations/c1/messages/m1/reaction", {
      method: "POST",
      body: { emoji: null }
    });
  });

  it("trocar de reacao substitui a anterior em vez de somar", async () => {
    const ctx = build(undefined);
    await ctx.reactToMessage({ messageId: "m1", emoji: "👍" });
    await ctx.reactToMessage({ messageId: "m1", emoji: "😂" });
    expect(summaryOf(ctx)).toEqual({ "😂": 1 });
  });

  it("resposta 200 com a mensagem atualizada e aplicada", async () => {
    const updated = { id: "m1", conversationId: "c1", metadataJson: { reactions: { summary: { "🔥": 2 } } } };
    const ctx = build(updated);
    await ctx.reactToMessage({ messageId: "m1", emoji: "🔥" });
    expect(summaryOf(ctx)).toEqual({ "🔥": 2 });
  });

  it("falha do provedor mostra erro e recarrega as mensagens do servidor", async () => {
    const ctx = build(new Error("502"));
    await ctx.reactToMessage({ messageId: "m1", emoji: "👍" });
    expect(ctx.sendError.value).not.toBe("");
    expect(ctx.loadConversationMessages).toHaveBeenCalledWith("c1", { forceRefresh: true });
  });

  it("perfil somente leitura nao reage", async () => {
    const ctx = build(undefined, false);
    await ctx.reactToMessage({ messageId: "m1", emoji: "👍" });
    expect(ctx.apiFetch).not.toHaveBeenCalled();
    expect(ctx.sendError.value).toMatch(/somente leitura/);
  });
});
