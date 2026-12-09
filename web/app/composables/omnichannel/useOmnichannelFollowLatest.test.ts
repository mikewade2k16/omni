import { describe, expect, it } from "vitest";
import { shouldFollowLatest } from "./useOmnichannelFollowLatest";

const base = {
  previousConversationId: "c1",
  conversationId: "c1",
  previousLastMessageId: "m1",
  lastMessageId: "m2",
  wasNearBottom: true
};

describe("acompanhar a ultima mensagem (como no WhatsApp)", () => {
  it("no fim da conversa e chegou mensagem nova: acompanha", () => {
    expect(shouldFollowLatest(base)).toBe(true);
  });

  it("lendo o historico: NAO pula a tela", () => {
    expect(shouldFollowLatest({ ...base, wasNearBottom: false })).toBe(false);
  });

  it("trocou de conversa ou carga inicial: nao acompanha (a abertura posiciona)", () => {
    expect(shouldFollowLatest({ ...base, previousConversationId: "c0" })).toBe(false);
    expect(shouldFollowLatest({ ...base, previousConversationId: null })).toBe(false);
    expect(shouldFollowLatest({ ...base, previousLastMessageId: null })).toBe(false);
    expect(shouldFollowLatest({ ...base, conversationId: null })).toBe(false);
  });

  it("ultima mensagem igual (carregou antigas no topo, ou refresh sem novidade): nao rola", () => {
    expect(shouldFollowLatest({ ...base, lastMessageId: "m1" })).toBe(false);
  });

  it("some a lista (sem ultima mensagem): nao rola", () => {
    expect(shouldFollowLatest({ ...base, lastMessageId: null })).toBe(false);
  });
});
