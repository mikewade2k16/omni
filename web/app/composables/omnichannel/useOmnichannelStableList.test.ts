import { describe, expect, it } from "vitest";
import { stabilizeById } from "./useOmnichannelStableList";

const a = { id: "a", text: "oi", meta: { n: 1 } };
const b = { id: "b", text: "ola", meta: { n: 2 } };

describe("stabilizeById", () => {
  it("nada mudou: devolve a MESMA lista (zero re-render, scroll intacto)", () => {
    const previous = [a, b];
    const next = [{ ...a, meta: { n: 1 } }, { ...b, meta: { n: 2 } }];
    expect(stabilizeById(previous, next)).toBe(previous);
  });

  it("so um item mudou: os demais mantem a mesma referencia", () => {
    const previous = [a, b];
    const result = stabilizeById(previous, [{ ...a, meta: { n: 1 } }, { ...b, text: "editado" }]);
    expect(result).not.toBe(previous);
    expect(result[0]).toBe(a);
    expect(result[1]).not.toBe(b);
    expect(result[1]?.text).toBe("editado");
  });

  it("mensagem nova no fim: itens antigos preservados", () => {
    const c = { id: "c", text: "nova", meta: { n: 3 } };
    const result = stabilizeById([a, b], [{ ...a }, { ...b }, c]);
    expect(result[0]).toBe(a);
    expect(result[1]).toBe(b);
    expect(result[2]).toBe(c);
  });

  it("reordenar (conversa subiu na lista) reaproveita os objetos na nova ordem", () => {
    const previous = [a, b];
    const result = stabilizeById(previous, [{ ...b }, { ...a }]);
    expect(result).not.toBe(previous);
    expect(result.map((entry) => entry.id)).toEqual(["b", "a"]);
    expect(result[0]).toBe(b);
    expect(result[1]).toBe(a);
  });

  it("item removido e lista vazia", () => {
    expect(stabilizeById([a, b], [{ ...a }]).map((entry) => entry.id)).toEqual(["a"]);
    expect(stabilizeById([a], [])).toEqual([]);
    expect(stabilizeById([], [])).toEqual([]);
  });

  it("reacao nova no metadata e detectada (nao fica velho)", () => {
    const withReaction = { ...a, meta: { n: 1, reactions: { "👍": 1 } } };
    const result = stabilizeById([a], [withReaction]);
    expect(result[0]).toBe(withReaction);
  });
});
