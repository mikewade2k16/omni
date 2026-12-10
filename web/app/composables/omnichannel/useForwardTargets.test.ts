import { describe, expect, it, vi } from "vitest";
import { effectScope, nextTick, ref } from "vue";
import type { Conversation } from "~/types";
import { mergeConversationsById, useForwardTargets } from "./useForwardTargets";

const conv = (id: string, extra: Partial<Conversation> = {}) =>
  ({ id, externalId: `${id}@s.whatsapp.net`, contactName: id, ...extra }) as Conversation;

async function flush() {
  for (let i = 0; i < 5; i += 1) await Promise.resolve();
  await nextTick();
}

describe("destinos do encaminhar vindos do servidor", () => {
  it("servidor sobrescreve a copia local sem duplicar", () => {
    const merged = mergeConversationsById(
      [conv("a"), conv("b")],
      [conv("a", { lastOwnOutboundAt: "2026-12-10T10:00:00Z" })]
    );
    expect(merged.map((c) => c.id)).toEqual(["a", "b"]);
    expect(merged[0].lastOwnOutboundAt).toBe("2026-12-10T10:00:00Z");
  });

  it("ao abrir busca recentes e lista geral, ignorando o filtro da barra lateral", async () => {
    const apiFetch = vi.fn(async (path: string) => ({
      conversations: path.includes("sort=ownOutbound")
        ? [conv("recente", { lastOwnOutboundAt: "2026-12-10T10:00:00Z" })]
        : [conv("qualquer")],
      hasMore: false
    }));
    const open = ref(false);
    const scope = effectScope();
    const result = scope.run(() =>
      useForwardTargets({
        apiFetch: apiFetch as never,
        isOpen: () => open.value,
        search: ref(""),
        localConversations: () => [conv("so-o-filtro")]
      })
    )!;
    expect(apiFetch).not.toHaveBeenCalled();
    open.value = true;
    await flush();
    expect(apiFetch.mock.calls.map(([path]) => path)).toEqual([
      "/conversations?sort=ownOutbound&limit=6",
      "/conversations?limit=100"
    ]);
    expect(result.conversations.value.map((c) => c.id).sort()).toEqual([
      "qualquer",
      "recente",
      "so-o-filtro"
    ]);
    scope.stop();
  });

  it("busca no servidor com atraso e acha conversa fora da lista carregada", async () => {
    vi.useFakeTimers();
    const apiFetch = vi.fn(async (path: string) => ({
      conversations: path.includes("search=") ? [conv("distante")] : [],
      hasMore: false
    }));
    const search = ref("");
    const scope = effectScope();
    const result = scope.run(() =>
      useForwardTargets({ apiFetch: apiFetch as never, isOpen: () => true, search, localConversations: () => [] })
    )!;
    search.value = "dist";
    await nextTick();
    await vi.advanceTimersByTimeAsync(300);
    await flush();
    expect(apiFetch.mock.calls.at(-1)?.[0]).toBe("/conversations?search=dist&limit=50");
    expect(result.conversations.value.map((c) => c.id)).toContain("distante");
    scope.stop();
    vi.useRealTimers();
  });
});
