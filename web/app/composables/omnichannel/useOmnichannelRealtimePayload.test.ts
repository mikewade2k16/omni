import { describe, expect, it, vi } from "vitest";
import type { Conversation, Message } from "~/types";
import {
  createRealtimePayloadApplier,
  dropMatchingOptimistic,
  parseRealtimePayloadEnvelope
} from "./useOmnichannelRealtimePayload";

const conversation = { id: "conv-1", lastMessageAt: "2026-12-09T10:00:00Z" } as Conversation;
const message = {
  id: "msg-1",
  conversationId: "conv-1",
  direction: "INBOUND",
  messageType: "TEXT",
  content: "oi"
} as Message;

describe("parseRealtimePayloadEnvelope", () => {
  it("aceita mensagem com conversa da mesma conversa", () => {
    const event = parseRealtimePayloadEnvelope({
      type: "omnichannel.message",
      accountId: "acc",
      payload: { conversationId: "conv-1", conversation, message }
    });
    expect(event?.kind).toBe("message");
    expect(event?.message?.id).toBe("msg-1");
  });

  it("recusa mensagem que nao pertence a conversa enviada", () => {
    expect(
      parseRealtimePayloadEnvelope({
        type: "omnichannel.message",
        accountId: "acc",
        payload: { conversation, message: { ...message, conversationId: "outra" } }
      })
    ).toBeNull();
  });

  it("recusa envelope sem conta, sem conversa ou de outro tipo", () => {
    expect(parseRealtimePayloadEnvelope({ type: "omnichannel.message", payload: { conversation, message } })).toBeNull();
    expect(parseRealtimePayloadEnvelope({ type: "omnichannel.conversation", accountId: "acc", payload: {} })).toBeNull();
    expect(parseRealtimePayloadEnvelope({ type: "omnichannel.invalidate", accountId: "acc", payload: {} })).toBeNull();
  });
});

describe("createRealtimePayloadApplier", () => {
  it("aplica conversa e mensagem sem reler nada", () => {
    const upsertConversation = vi.fn();
    const applyMessage = vi.fn();
    const applier = createRealtimePayloadApplier({ currentAccountId: () => "acc", upsertConversation, applyMessage });
    expect(applier.handle({ type: "omnichannel.message", accountId: "acc", payload: { conversation, message } })).toBe(true);
    expect(upsertConversation).toHaveBeenCalledWith(conversation);
    expect(applyMessage).toHaveBeenCalledWith(message);
  });

  it("ignora evento de outra conta (troca de conta em andamento)", () => {
    const upsertConversation = vi.fn();
    const applier = createRealtimePayloadApplier({
      currentAccountId: () => "acc",
      upsertConversation,
      applyMessage: vi.fn()
    });
    expect(applier.handle({ type: "omnichannel.conversation", accountId: "outra", payload: { conversation } })).toBe(false);
    expect(upsertConversation).not.toHaveBeenCalled();
  });
});

describe("dropMatchingOptimistic", () => {
  const temp = { ...message, id: "temp-1", direction: "OUTBOUND", content: "ola " } as Message;

  it("remove a otimista equivalente quando a do servidor chega primeiro", () => {
    const server = { ...message, id: "srv-1", direction: "OUTBOUND", content: "ola" } as Message;
    expect(dropMatchingOptimistic([temp], server)).toEqual([]);
  });

  it("nao remove nada para mensagem recebida ou texto diferente", () => {
    expect(dropMatchingOptimistic([temp], message)).toEqual([temp]);
    const other = { ...message, id: "srv-2", direction: "OUTBOUND", content: "outra" } as Message;
    expect(dropMatchingOptimistic([temp], other)).toEqual([temp]);
  });
});
