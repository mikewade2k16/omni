import { describe, expect, it } from "vitest";
import { keepScrollAnchorWhilePrepending } from "./useOmnichannelScrollAnchor";

function fakeContainer(scrollTop: number, scrollHeight: number, clientHeight = 600) {
  return { scrollTop, scrollHeight, clientHeight };
}

describe("keepScrollAnchorWhilePrepending", () => {
  it("mantem a mensagem lida no lugar quando entram antigas no topo", async () => {
    const container = fakeContainer(1000, 3000);
    await keepScrollAnchorWhilePrepending(container, () => {
      container.scrollHeight = 4500;
    }, async () => {});
    expect(container.scrollTop).toBe(2500);
  });

  it("quem estava no fim continua no fim", async () => {
    const container = fakeContainer(2400, 3000);
    await keepScrollAnchorWhilePrepending(container, () => {
      container.scrollHeight = 4500;
    }, async () => {});
    expect(container.scrollTop).toBe(4500);
  });

  it("sem container so aplica a mudanca", async () => {
    let applied = false;
    await keepScrollAnchorWhilePrepending(null, () => {
      applied = true;
    }, async () => {});
    expect(applied).toBe(true);
  });
});
