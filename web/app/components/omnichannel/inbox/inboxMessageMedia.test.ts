import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));
const row = readFileSync(join(here, "InboxChatMessageRow.vue"), "utf8");
const viewer = readFileSync(join(here, "../../ui/OmniMediaViewer.vue"), "utf8");

describe("foto no inbox (como no WhatsApp)", () => {
  it("clicar na foto abre o visualizador do painel, sem botoes Abrir/Baixar na bolha", () => {
    const image = row.slice(row.indexOf('v-else-if="hasImagePreview(item.message)"'), row.indexOf('v-else-if="hasVideoPreview(item.message)"'));
    expect(image).toContain('@click="openImageViewer"');
    expect(image).toContain("<OmniMediaViewer");
    expect(image).not.toMatch(/>\s*Abrir\s*</);
    expect(image).not.toMatch(/>\s*Baixar\s*</);
  });

  it("Esc com o visualizador aberto fecha so a foto (o inbox respeita dialogo aberto)", () => {
    expect(viewer).toMatch(/role="dialog"\s+data-state="open"/);
  });

  it("conversa individual nao mostra nome de nenhum dos lados", () => {
    const author = row.slice(row.indexOf("<div\n          v-if="), row.indexOf('class="chat-message__author-row"'));
    expect(author).not.toContain("provider_device");
    expect(author).not.toMatch(/!isGroupConversation[\s\S]*direction === 'INBOUND'/);
  });
});
