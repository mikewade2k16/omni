// Jornadas de API com escrita: somente sob a política explícita do runner.
import { randomUUID } from "node:crypto";

export async function runJourneys(ctx) {
  if (ctx.args.modules.length && !ctx.args.modules.includes("tools")) return [];
  const result = (status, reason, steps = []) => ({
    kind: "journey",
    module: "tools",
    target: "scripts.create-row-client",
    status,
    reason,
    metrics: { steps: steps.length },
    steps,
  });
  if (!ctx.writePolicy.allowed) return [result("skip", ctx.writePolicy.reason)];
  const session = ctx.sessions[ctx.args.profile];
  if (!session?.token || !session.accountId)
    return [result("skip", "requer sessão e conta de teste")];
  const steps = [];
  let id;
  let outcome;
  const request = async (method, path, body) => {
    const response = await ctx.client.request(method, path, {
      token: session.token,
      accountId: session.accountId,
      body,
    });
    if (response.status < 200 || response.status >= 300)
      throw new Error(`${method} ${path}: HTTP ${response.status}`);
    return response.json?.data;
  };
  const verify = (ok, step) => {
    if (!ok) throw new Error(`persistência divergente: ${step}`);
    steps.push(step);
  };
  try {
    const clients = await request("GET", "/v1/tools/scripts/clients");
    if (!Array.isArray(clients) || !clients[0]?.id)
      return [
        result("skip", "requer conta-agência de teste com cliente disponível"),
      ];
    const draft = {
      title: `OBS jornada ${randomUUID()}`,
      description: "",
      rows: [],
      clientAccountId: "",
      clientVisible: false,
    };
    const created = await request("POST", "/v1/tools/scripts", draft);
    id = created?.id;
    if (!id) throw new Error("criação sem id autoritativo");
    const path = `/v1/tools/scripts/${encodeURIComponent(id)}`;
    let saved = await request("GET", path);
    verify(saved?.title === draft.title, "criar roteiro");
    draft.rows.push({
      id: randomUUID(),
      audio: "Áudio de teste",
      video: "Vídeo de teste",
    });
    await request("PUT", path, draft);
    saved = await request("GET", path);
    verify(
      saved?.rows?.length === 1 &&
        saved.rows[0].id === draft.rows[0].id &&
        saved.rows[0].audio === draft.rows[0].audio &&
        saved.rows[0].video === draft.rows[0].video,
      "+ Linha",
    );
    draft.clientAccountId = clients[0].id;
    await request("PUT", path, draft);
    saved = await request("GET", path);
    verify(
      saved?.clientAccountId === draft.clientAccountId &&
        saved?.clientVisible === false &&
        saved?.rows?.[0]?.id === draft.rows[0].id,
      "marcar cliente mantendo linha e privacidade",
    );
    outcome = result(
      "pass",
      "criação, linha e cliente confirmados por releitura",
      steps,
    );
  } catch (error) {
    outcome = result("fail", error.message, steps);
  } finally {
    if (id) {
      try {
        const path = `/v1/tools/scripts/${encodeURIComponent(id)}`;
        await request("DELETE", path);
        const response = await ctx.client.request("GET", path, {
          token: session.token,
          accountId: session.accountId,
        });
        if (response.status !== 404)
          throw new Error("exclusão não confirmada por 404");
        steps.push("excluir roteiro de teste");
      } catch {
        outcome = result(
          "fail",
          `limpeza do roteiro de teste falhou (id ${id})`,
          steps,
        );
      }
    }
  }
  return [outcome];
}
