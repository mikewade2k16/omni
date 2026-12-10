import { describe, expect, it, vi } from "vitest";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { canUseSoftRefresh, createSoftRefresher } from "./useOmnichannelSoftRefresh";

function deferred() {
  let resolve!: () => void;
  const promise = new Promise<void>((r) => (resolve = r));
  return { promise, resolve };
}

describe("quando usar o refresh suave", () => {
  const ok = { event: { reason: "message_changed" as const }, accessState: "resolved-nonempty" };

  it("mensagem alterada com acesso resolvido usa o refresh suave", () => {
    expect(canUseSoftRefresh(ok)).toBe(true);
  });

  it.each(["access_scope_changed", "history_reset"] as const)(
    "%s SEMPRE usa o refresh completo (fail-closed)",
    (reason) => {
      expect(canUseSoftRefresh({ ...ok, event: { reason } })).toBe(false);
    }
  );

  it("conferencia periodica (soft) usa o suave, mas nunca quando ha evento de escopo", () => {
    expect(canUseSoftRefresh({ soft: true, accessState: "resolved-nonempty" })).toBe(true);
    expect(
      canUseSoftRefresh({ soft: true, event: { reason: "access_scope_changed" }, accessState: "resolved-nonempty" })
    ).toBe(false);
    expect(canUseSoftRefresh({ soft: true, accessState: "loading" })).toBe(false);
    expect(canUseSoftRefresh({ soft: true, clearAll: true, accessState: "resolved-nonempty" })).toBe(false);
  });

  it("troca de conta, invalidacao em voo e acesso nao resolvido usam o completo", () => {
    expect(canUseSoftRefresh({ ...ok, clearAll: true })).toBe(false);
    expect(canUseSoftRefresh({ ...ok, invalidateInFlight: true })).toBe(false);
    for (const accessState of ["loading", "error", "resolved-empty"]) {
      expect(canUseSoftRefresh({ ...ok, accessState })).toBe(false);
    }
    expect(canUseSoftRefresh({ accessState: "resolved-nonempty" })).toBe(false);
  });
});

describe("refresh suave", () => {
  it("relê conversas e a conversa aberta, e so isso", async () => {
    const reloadConversations = vi.fn(async () => undefined);
    const reloadActive = vi.fn(async () => undefined);
    const { refresh } = createSoftRefresher({
      getActiveConversationId: () => "c1",
      reloadConversations,
      reloadActiveConversationMessages: reloadActive
    });
    await refresh();
    expect(reloadConversations).toHaveBeenCalledTimes(1);
    expect(reloadActive).toHaveBeenCalledWith("c1");
  });

  it("sem conversa aberta nao relê mensagens", async () => {
    const reloadActive = vi.fn(async () => undefined);
    const { refresh } = createSoftRefresher({
      getActiveConversationId: () => null,
      reloadConversations: async () => undefined,
      reloadActiveConversationMessages: reloadActive
    });
    await refresh();
    expect(reloadActive).not.toHaveBeenCalled();
  });

  it("rajada de 20 eventos faz no maximo 2 rodadas (nunca uma fila crescente)", async () => {
    const gate = deferred();
    const reloadConversations = vi.fn(() => gate.promise);
    const { refresh } = createSoftRefresher({
      getActiveConversationId: () => "c1",
      reloadConversations,
      reloadActiveConversationMessages: async () => undefined
    });
    const calls = Array.from({ length: 20 }, () => refresh());
    gate.resolve();
    await Promise.all(calls);
    expect(reloadConversations.mock.calls.length).toBeLessThanOrEqual(2);
  });

  it("falha de rede nao derruba nem trava os proximos refreshes", async () => {
    let fail = true;
    const reloadConversations = vi.fn(async () => {
      if (fail) throw new Error("rede");
    });
    const { refresh } = createSoftRefresher({
      getActiveConversationId: () => null,
      reloadConversations,
      reloadActiveConversationMessages: async () => undefined
    });
    await expect(refresh()).resolves.toBeUndefined();
    fail = false;
    await refresh();
    expect(reloadConversations).toHaveBeenCalledTimes(2);
  });
});

// Guarda estatica: o estado de acesso so pode virar "loading" nos pontos revisados (refresh
// completo, troca de conta, loader de instancias). Um novo ponto no meio de um fluxo de
// mensagem recria o bug de "a pagina recarrega a cada interacao".
describe("guarda: acesso fail-closed so cai em loading em pontos revisados", () => {
  const dir = __dirname;
  const sources = readdirSync(dir).filter((f) => f.endsWith(".ts") && !f.endsWith(".test.ts"));

  it("lista fechada de pontos que escrevem o estado 'loading'", () => {
    const hits: Record<string, number> = {};
    for (const file of sources) {
      const count = (readFileSync(join(dir, file), "utf8").match(/whatsappInstanceAccessState\.value = "loading"/g) ?? []).length;
      if (count) hits[file] = count;
    }
    expect(hits).toEqual({
      "useOmnichannelInbox.ts": 4,
      "useOmnichannelInboxBootstrapLoaders.ts": 1
    });
  });

  it("os eventos de mensagem nao chamam o loader de instancias fora do refresh completo", () => {
    const text = readFileSync(join(dir, "useOmnichannelSoftRefresh.ts"), "utf8");
    expect(text).not.toMatch(/loadAccessibleWhatsAppInstances|whatsappInstanceAccessState|loadWhatsAppStatus/);
  });

  it("conferencias periodicas (batimento, volta para a aba, fallback) sao sempre suaves", () => {
    const text = readFileSync(join(dir, "useOmnichannelInboxRealtime.ts"), "utf8");
    const calls: string[] = [...(text.match(/refreshAuthorizedState\(\{[^}]*\}\)/g) ?? [])];
    expect(calls.length).toBeGreaterThanOrEqual(3);
    for (const call of calls.filter((c) => !c.includes("...refreshOptions"))) {
      expect(call).toContain("soft: true");
    }
  });

  it("o socket aplica o evento por usuario antes de cair na invalidacao", () => {
    const text = readFileSync(join(dir, "useOmnichannelInboxRealtime.ts"), "utf8");
    expect(text).toMatch(/if \(payloadApplier\?\.handle\(envelope\)\) return/);
  });

  it("o refresh suave nunca puxa paginas antigas (isso jogava a conversa aberta para cima)", () => {
    const text = readFileSync(join(dir, "useOmnichannelInbox.ts"), "utf8");
    const block = text.slice(text.indexOf("createSoftRefresher({"), text.indexOf("async function refreshAuthorizedScope"));
    expect(block).toMatch(/ensureUnreadBoundary: false/);
    expect(block).not.toMatch(/ensureUnreadBoundary: true/);
  });

  it("todo prepend de paginas antigas do historico preserva o ponto de leitura", () => {
    const text = readFileSync(join(dir, "useOmnichannelInboxHistory.ts"), "utf8");
    const fn = text.slice(text.indexOf("async function ensureUnreadBoundaryLoaded"), text.indexOf("async function loadConversationMessages"));
    expect(fn).toMatch(/keepScrollAnchorWhilePrepending/);
  });
});
