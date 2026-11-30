import test from "node:test";
import assert from "node:assert/strict";
import { runJourneys } from "./journeys.mjs";

function context({
  brokenSave = false,
  brokenDelete = false,
  noClients = false,
} = {}) {
  let document;
  const calls = [];
  return {
    args: { modules: [], profile: "ADMIN" },
    writePolicy: { allowed: true, reason: "banco protegido" },
    sessions: { ADMIN: { token: "test", accountId: "test-account" } },
    calls,
    client: {
      async request(method, path, options) {
        calls.push({ method, path, options });
        const response = (data, status = 200) => ({ status, json: { data } });
        if (path.endsWith("/clients"))
          return response(noClients ? [] : [{ id: "client" }]);
        if (method === "POST") {
          document = { ...structuredClone(options.body), id: "script" };
          return response(document);
        }
        if (method === "PUT") {
          if (!brokenSave)
            document = { ...structuredClone(options.body), id: "script" };
          return response(document);
        }
        if (method === "DELETE") {
          if (!brokenDelete) document = null;
          return response(null, 204);
        }
        return document ? response(document) : response(null, 404);
      },
    },
  };
}
test("escrita bloqueada não dispara nenhuma chamada", async () => {
  const ctx = context();
  ctx.writePolicy.allowed = false;
  assert.equal((await runJourneys(ctx))[0].status, "skip");
  assert.equal(ctx.calls.length, 0);
});
test("confirma criação, linha, cliente e limpeza no escopo da sessão", async () => {
  const ctx = context();
  const [result] = await runJourneys(ctx);
  assert.equal(result.status, "pass");
  assert.equal(result.steps.length, 4);
  assert.ok(
    ctx.calls.every(({ options }) => options.accountId === "test-account"),
  );
});
test("sucesso sem persistência falha e ainda limpa", async () => {
  const ctx = context({ brokenSave: true });
  const [result] = await runJourneys(ctx);
  assert.equal(result.status, "fail");
  assert.match(result.reason, /Linha/);
  assert.ok(ctx.calls.some(({ method }) => method === "DELETE"));
});
test("limpeza não confirmada faz a jornada falhar", async () => {
  const [result] = await runJourneys(context({ brokenDelete: true }));
  assert.equal(result.status, "fail");
  assert.match(result.reason, /limpeza/);
});
test("sem cliente disponível não cria documento", async () => {
  const ctx = context({ noClients: true });
  assert.equal((await runJourneys(ctx))[0].status, "skip");
  assert.equal(ctx.calls.length, 1);
});
