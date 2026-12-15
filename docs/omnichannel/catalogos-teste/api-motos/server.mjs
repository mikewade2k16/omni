// API fake da "Moto Center (teste)": imita a API de catalogo de um cliente, com nomes de
// campo proprios, para testar o conector HTTP do cerebro hibrido. Sem dependencias.
//
//   node docs/omnichannel/catalogos-teste/api-motos/server.mjs
//
// Rotas (todas exigem o cabecalho X-Api-Key):
//   GET /v1/motos/busca?q=texto&limite=5  -> {"total":n,"resultado":{"motos":[...]}}
//   GET /v1/motos                         -> todas as motos
//   GET /v1/motos/painel                  -> formato da aba Catalogos (importar como lista)
//
// Os dados ficam no fixture dos testes Go (uma fonte so):
// back/internal/modules/omnichannel/testdata/catalogo-motos-api.json
// Precos e estoques sao ficticios. A chave abaixo e de teste local, nao e segredo.

import { createServer } from "node:http";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const PORT = Number(process.env.PORT || 4789);
const API_KEY = process.env.CATALOGO_CHAVE || "chave-de-teste-local";
const DATA_URL = new URL(
  "../../../../back/internal/modules/omnichannel/testdata/catalogo-motos-api.json",
  import.meta.url,
);
const STOP = new Set([
  "de",
  "da",
  "do",
  "um",
  "uma",
  "para",
  "pra",
  "com",
  "e",
  "o",
  "a",
  "os",
  "as",
  "tem",
  "quero",
]);

const fold = (text) =>
  String(text || "")
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase();

const tokens = (text) =>
  fold(text)
    .split(/[^a-z0-9]+/)
    .filter((t) => t.length >= 2 && !STOP.has(t));

function loadMotos() {
  return JSON.parse(readFileSync(fileURLToPath(DATA_URL), "utf8")).motos;
}

// Busca simples por palavra: modelo vale 3, segmento 2, resumo 1 (sem acento).
function search(motos, query, limit) {
  const words = tokens(query);
  if (!words.length) return [];
  return motos
    .map((moto) => {
      const name = fold(moto.modelo);
      const seg = fold(moto.segmento);
      const rest = fold(moto.resumo);
      let score = 0;
      for (const w of words) {
        if (name.includes(w)) score += 3;
        else if (seg.includes(w)) score += 2;
        else if (rest.includes(w)) score += 1;
      }
      return { moto, score };
    })
    .filter((hit) => hit.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, limit)
    .map((hit) => hit.moto);
}

function toPanel(motos) {
  return {
    name: "Loja de motos (teste)",
    items: motos.map((m) => ({
      id: m.codigo,
      name: m.modelo,
      category: m.segmento,
      price: m.preco.a_vista,
      stock: m.estoque,
      description: m.resumo,
      url: m.link,
    })),
  };
}

function send(res, status, body) {
  res.writeHead(status, { "Content-Type": "application/json; charset=utf-8" });
  res.end(JSON.stringify(body));
}

createServer((req, res) => {
  const url = new URL(req.url, `http://${req.headers.host}`);
  if (req.method !== "GET")
    return send(res, 405, { erro: "metodo nao permitido" });
  if (req.headers["x-api-key"] !== API_KEY)
    return send(res, 401, { erro: "chave invalida" });
  const motos = loadMotos(); // relido a cada pedido: editar o JSON vale na hora
  if (url.pathname === "/v1/motos/busca") {
    const limit = Math.min(
      50,
      Math.max(1, Number(url.searchParams.get("limite")) || 5),
    );
    const found = search(motos, url.searchParams.get("q"), limit);
    return send(res, 200, { total: found.length, resultado: { motos: found } });
  }
  if (url.pathname === "/v1/motos")
    return send(res, 200, { total: motos.length, resultado: { motos } });
  if (url.pathname === "/v1/motos/painel")
    return send(res, 200, toPanel(motos));
  return send(res, 404, { erro: "rota nao encontrada" });
}).listen(PORT, "127.0.0.1", () => {
  console.log(
    `API fake de motos em http://127.0.0.1:${PORT}/v1/motos/busca?q=royal`,
  );
});
