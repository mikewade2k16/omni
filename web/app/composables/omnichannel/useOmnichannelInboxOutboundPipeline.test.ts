import { computed, ref } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Message, MessageType } from "~/types";
import type { OutboundAttachment } from "~/composables/omnichannel/useOmnichannelInboxShared";
import { useOmnichannelInboxOutboundPipeline } from "./useOmnichannelInboxOutboundPipeline";

class FakeFileReader {
  result: string | null = null;
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  readAsDataURL(file: File) {
    this.result = `data:${file.type};base64,QUJD`;
    queueMicrotask(() => this.onload?.());
  }
}

function serverMessage(extra: Partial<Message> = {}): Message {
  return {
    id: "srv-1",
    conversationId: "c1",
    direction: "OUTBOUND",
    status: "SENT",
    messageType: "TEXT",
    ...extra
  } as unknown as Message;
}

function attachment(type: MessageType, name: string, mime: string, extra: Partial<OutboundAttachment> = {}) {
  return { file: new File(["abc"], name, { type: mime }), type, previewUrl: null, ...extra } as OutboundAttachment;
}

function setup(apiResult: unknown | Error, opts: { group?: boolean } = {}) {
  const draft = ref("");
  const replyTarget = ref<Message | null>(null);
  const attachmentRef = ref<OutboundAttachment | null>(null);
  const messages = ref<Message[]>([]);
  const sendError = ref("");
  const pendingSendCount = ref(0);
  const apiFetch = vi.fn(async () => {
    if (apiResult instanceof Error) throw apiResult;
    return apiResult;
  });
  const reconcile = vi.fn(async () => undefined);
  const markRead = vi.fn();
  const pipeline = useOmnichannelInboxOutboundPipeline({
    publicApiBase: "",
    token: ref(null),
    tenantSlug: ref(null),
    shellClientId: ref(0),
    user: ref({ id: "u1", name: "Ana" }),
    canManageConversation: computed(() => true),
    isGroupConversation: computed(() => Boolean(opts.group)),
    activeConversationId: ref("c1"),
    draft,
    selectedAIReplyDraftId: ref(null),
    attachment: attachmentRef,
    replyTarget,
    pendingSendCount,
    sendError,
    messages,
    apiFetch: apiFetch as never,
    buildReplyMetadata: (m) => ({ messageId: m.id }),
    buildOutboundLinkPreviewMetadata: () => null,
    findGroupParticipantForMention: () => null,
    createOptimisticMessage: ({ conversationId, text, attachment: a }) =>
      ({
        id: "tmp-1",
        conversationId,
        direction: "OUTBOUND",
        status: "PENDING",
        messageType: a?.type ?? "TEXT",
        content: text
      }) as unknown as Message,
    normalizeMessage: (m) => m,
    mergeMessages: (...chunks) => [...new Map(chunks.flat().map((m) => [m.id, m])).values()],
    updateConversationPreviewFromMessage: vi.fn(),
    clearAttachment: () => {
      attachmentRef.value = null;
    },
    scrollToBottom: vi.fn(),
    markConversationAsRead: markRead,
    scheduleStickyDateRefresh: vi.fn(),
    reconcilePendingMessageStatus: reconcile
  });
  return { pipeline, draft, replyTarget, attachmentRef, messages, sendError, pendingSendCount, apiFetch, reconcile };
}

type Call = [string, { method: string; body: Record<string, unknown>; form: FormData | null }];
// Com anexo o corpo e multipart: o JSON vem da parte `payload` e o arquivo da parte `file`.
function firstCall(ctx: ReturnType<typeof setup>): Call {
  const [path, init] = ctx.apiFetch.mock.calls[0] as unknown as [string, { method: string; body: unknown }];
  if (init.body instanceof FormData) {
    const form = init.body;
    return [path, { ...init, body: JSON.parse(String(form.get("payload"))), form }];
  }
  return [path, { ...init, body: init.body as Record<string, unknown>, form: null }];
}

describe("envio de mensagens (pipeline de saida)", () => {
  beforeEach(() => {
    vi.stubGlobal("FileReader", FakeFileReader);
  });

  it("texto simples: POST /messages, troca a otimista pela do servidor", async () => {
    const ctx = setup(serverMessage({ id: "srv-1", content: "oi" }));
    ctx.draft.value = "oi";
    await ctx.pipeline.sendMessage();

    const [path, init] = firstCall(ctx);
    expect(path).toBe("/conversations/c1/messages");
    expect(init.method).toBe("POST");
    expect(init.body).toMatchObject({ type: "TEXT", content: "oi" });
    expect(ctx.messages.value.map((m) => m.id)).toEqual(["srv-1"]);
    expect(ctx.sendError.value).toBe("");
    expect(ctx.pendingSendCount.value).toBe(0);
    expect(ctx.draft.value).toBe("");
  });

  it("resposta (reply): envia replyToMessageId e metadata de reply, limpa o alvo", async () => {
    const ctx = setup(serverMessage());
    ctx.draft.value = "ok";
    ctx.replyTarget.value = { id: "orig-9", conversationId: "c1" } as unknown as Message;
    await ctx.pipeline.sendMessage();

    const [, init] = firstCall(ctx);
    expect(init.body.replyToMessageId).toBe("orig-9");
    expect(init.body.metadataJson).toMatchObject({ reply: { messageId: "orig-9" } });
    expect(ctx.replyTarget.value).toBeNull();
  });

  it.each([
    ["IMAGE", "foto.png", "image/png"],
    ["VIDEO", "video.mp4", "video/mp4"],
    ["DOCUMENT", "contrato.pdf", "application/pdf"]
  ] as const)("midia %s: envia o arquivo por multipart, com nome, mime e legenda", async (type, name, mime) => {
    const ctx = setup(serverMessage({ messageType: type }));
    ctx.draft.value = "legenda";
    ctx.attachmentRef.value = attachment(type, name, mime);
    await ctx.pipeline.sendMessage();

    const [, init] = firstCall(ctx);
    expect(init.body).toMatchObject({
      type,
      mediaFileName: name,
      mediaMimeType: mime,
      mediaCaption: "legenda"
    });
    expect(init.body).not.toHaveProperty("mediaUrl");
    const file = init.form?.get("file");
    expect(file).toBeInstanceOf(File);
    expect((file as File).name).toBe(name);
    expect([...(init.form?.keys() ?? [])]).toEqual(["payload", "file"]);
    expect(ctx.sendError.value).toBe("");
    expect(ctx.attachmentRef.value).toBeNull();
  });

  it("audio: envia duracao e nao envia legenda", async () => {
    const ctx = setup(serverMessage({ messageType: "AUDIO" }));
    ctx.attachmentRef.value = attachment("AUDIO", "a.ogg", "audio/ogg", { durationSeconds: 12.9 });
    await ctx.pipeline.sendMessage();

    const [, init] = firstCall(ctx);
    expect(init.body.type).toBe("AUDIO");
    expect(init.body.mediaDurationSeconds).toBe(12);
    expect(init.body).not.toHaveProperty("mediaCaption");
  });

  it("nota de voz: marca metadata de voz", async () => {
    const ctx = setup(serverMessage({ messageType: "AUDIO" }));
    ctx.attachmentRef.value = attachment("AUDIO", "v.ogg", "audio/ogg", { sendAsVoiceNote: true, durationSeconds: 3 });
    await ctx.pipeline.sendMessage();

    const [, init] = firstCall(ctx);
    expect(init.body.metadataJson).toMatchObject({ media: { sendAsVoiceNote: true, kind: "voice" } });
  });

  it("figurinha: sem texto e marcada como sticker", async () => {
    const ctx = setup(serverMessage({ messageType: "IMAGE" }));
    ctx.draft.value = "ignorado";
    ctx.attachmentRef.value = attachment("IMAGE", "s.webp", "image/webp", { sendAsSticker: true });
    await ctx.pipeline.sendMessage();

    const [, init] = firstCall(ctx);
    expect(init.body.metadataJson).toMatchObject({ media: { sendAsSticker: true, kind: "sticker" } });
    expect(init.body.content).toBeUndefined();
  });

  it("grupo: @todos vira mencao em metadata", async () => {
    const ctx = setup(serverMessage(), { group: true });
    ctx.draft.value = "@todos reuniao";
    await ctx.pipeline.sendMessage();

    const [, init] = firstCall(ctx);
    expect(init.body.metadataJson).toMatchObject({ mentions: { everyOne: true } });
  });

  it("resposta 202 PENDING agenda a reconciliacao de status", async () => {
    const ctx = setup(serverMessage({ id: "srv-2", status: "PENDING" }));
    ctx.draft.value = "x";
    await ctx.pipeline.sendMessage();

    expect(ctx.reconcile).toHaveBeenCalledWith("c1", "srv-2");
  });

  it("falha de rede: marca FAILED, devolve o texto ao rascunho e mostra erro", async () => {
    const ctx = setup(new Error("rede"));
    ctx.draft.value = "importante";
    await ctx.pipeline.sendMessage();

    expect(ctx.messages.value[0]?.status).toBe("FAILED");
    expect(ctx.draft.value).toBe("importante");
    expect(ctx.sendError.value).not.toBe("");
    expect(ctx.pendingSendCount.value).toBe(0);
  });

  it("falha com resposta: restaura o alvo da resposta", async () => {
    const ctx = setup(new Error("boom"));
    const target = { id: "orig-1", conversationId: "c1" } as unknown as Message;
    ctx.draft.value = "x";
    ctx.replyTarget.value = target;
    await ctx.pipeline.sendMessage();

    expect(ctx.replyTarget.value).toStrictEqual(target);
  });

  it("nao envia nada quando texto e anexo estao vazios", async () => {
    const ctx = setup(serverMessage());
    await ctx.pipeline.sendMessage();

    expect(ctx.apiFetch).not.toHaveBeenCalled();
    expect(ctx.messages.value).toEqual([]);
  });
});
