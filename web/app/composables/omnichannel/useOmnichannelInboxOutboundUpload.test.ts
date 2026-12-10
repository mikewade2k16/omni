import { computed, ref } from "vue";
import { describe, expect, it, vi } from "vitest";
import type { Message } from "~/types";
import type { OutboundAttachment } from "~/composables/omnichannel/useOmnichannelInboxShared";
import type { ApiUploadOptions } from "~/utils/api-upload";
import { useOmnichannelInboxOutboundPipeline } from "./useOmnichannelInboxOutboundPipeline";
import { getOutboundUpload, outboundUploadPercent, resendServerMessage } from "./useOutboundUploads";

// Envio de anexo com retorno igual ao WhatsApp: porcentagem, cancelar, falha com reenvio.
function setup(upload: (path: string, init: ApiUploadOptions) => Promise<unknown>) {
  const messages = ref<Message[]>([]);
  const attachmentRef = ref<OutboundAttachment | null>({
    file: new File(["0123456789"], "video.mp4", { type: "video/mp4" }),
    type: "DOCUMENT",
    previewUrl: null
  } as OutboundAttachment);
  const sendError = ref("");
  const apiUpload = vi.fn(upload);
  const apiFetch = vi.fn(async () => ({ id: "srv-9", conversationId: "c1", direction: "OUTBOUND", status: "PENDING" }));
  const reconcile = vi.fn(async () => undefined);
  const pipeline = useOmnichannelInboxOutboundPipeline({
    publicApiBase: "",
    token: ref(null),
    tenantSlug: ref(null),
    shellClientId: ref(0),
    user: ref({ id: "u1", name: "Ana" }),
    canManageConversation: computed(() => true),
    isGroupConversation: computed(() => false),
    activeConversationId: ref("c1"),
    draft: ref(""),
    selectedAIReplyDraftId: ref(null),
    attachment: attachmentRef,
    replyTarget: ref(null),
    pendingSendCount: ref(0),
    sendError,
    messages,
    apiFetch: apiFetch as never,
    apiUpload: apiUpload as never,
    buildReplyMetadata: (m) => ({ messageId: m.id }),
    buildOutboundLinkPreviewMetadata: () => null,
    findGroupParticipantForMention: () => null,
    createOptimisticMessage: ({ conversationId, attachment: a }) =>
      ({ id: "temp-up", conversationId, direction: "OUTBOUND", status: "PENDING", messageType: a?.type ?? "TEXT" }) as unknown as Message,
    normalizeMessage: (m) => m,
    mergeMessages: (...chunks) => [...new Map(chunks.flat().map((m) => [m.id, m])).values()],
    updateConversationPreviewFromMessage: vi.fn(),
    clearAttachment: () => {
      attachmentRef.value = null;
    },
    scrollToBottom: vi.fn(),
    markConversationAsRead: vi.fn(),
    scheduleStickyDateRefresh: vi.fn(),
    reconcilePendingMessageStatus: reconcile
  });
  return { pipeline, messages, sendError, apiUpload, apiFetch, reconcile };
}

describe("envio de anexo com progresso", () => {
  it("mostra a porcentagem durante o upload e limpa ao confirmar", async () => {
    let seen = -1;
    const ctx = setup(async (_path, init) => {
      init.onProgress?.({ loaded: 5, total: 10 });
      seen = outboundUploadPercent(getOutboundUpload("temp-up"));
      init.onUploaded?.();
      expect(getOutboundUpload("temp-up")?.phase).toBe("processing");
      return { id: "srv-1", conversationId: "c1", direction: "OUTBOUND", status: "PENDING" };
    });
    await ctx.pipeline.sendMessage();

    expect(seen).toBe(50);
    expect(ctx.apiUpload.mock.calls[0]?.[0]).toBe("/conversations/c1/messages");
    expect(ctx.apiUpload.mock.calls[0]?.[1].body).toBeInstanceOf(FormData);
    expect(getOutboundUpload("temp-up")).toBeNull();
    expect(ctx.messages.value.map((m) => m.id)).toEqual(["srv-1"]);
  });

  it("cancelar tira a mensagem da conversa sem erro", async () => {
    const ctx = setup((_path, init) =>
      new Promise((_resolve, reject) => {
        init.signal?.addEventListener("abort", () => reject(Object.assign(new Error("cancelado"), { data: { aborted: true } })));
        getOutboundUpload("temp-up")?.cancel?.();
      })
    );
    await ctx.pipeline.sendMessage();

    expect(ctx.messages.value).toEqual([]);
    expect(ctx.sendError.value).toBe("");
    expect(getOutboundUpload("temp-up")).toBeNull();
  });

  it("falha guarda o arquivo e 'Tentar novamente' reenvia o mesmo anexo", async () => {
    let calls = 0;
    const ctx = setup(async () => {
      calls += 1;
      if (calls === 1) throw new Error("Sem conexao com o servidor.");
      return { id: "srv-2", conversationId: "c1", direction: "OUTBOUND", status: "PENDING" };
    });
    await ctx.pipeline.sendMessage();

    const failed = getOutboundUpload("temp-up");
    expect(failed?.phase).toBe("failed");
    expect(failed?.error).toContain("Sem conexao");
    expect(ctx.messages.value[0]?.status).toBe("FAILED");

    failed?.retry?.();
    await vi.waitFor(() => expect(ctx.messages.value.map((m) => m.id)).toEqual(["srv-2"]));
    const sentFiles = ctx.apiUpload.mock.calls.map((call) => (call[1].body.get("file") as File).name);
    expect(sentFiles).toEqual(["video.mp4", "video.mp4"]);
  });

  it("falha no provedor: reenvio pede ao back sem subir o arquivo de novo", async () => {
    const ctx = setup(async () => ({}));
    ctx.messages.value = [{ id: "srv-9", conversationId: "c1", direction: "OUTBOUND", status: "FAILED" } as unknown as Message];
    await resendServerMessage("srv-9", "c1");

    expect(ctx.apiFetch).toHaveBeenCalledWith("/conversations/c1/messages/srv-9/resend", { method: "POST" });
    expect(ctx.apiUpload).not.toHaveBeenCalled();
    expect(ctx.messages.value[0]?.status).toBe("PENDING");
    expect(ctx.reconcile).toHaveBeenCalledWith("c1", "srv-9");
  });
});
