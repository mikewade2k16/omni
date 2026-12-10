import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const here = dirname(fileURLToPath(import.meta.url));

// Abrir uma conversa tem de ser instantaneo, como no WhatsApp Web. `scroll-behavior: smooth`
// no container de mensagens transforma o posicionamento de abertura em uma rolagem animada
// longa (e repetida enquanto as mensagens assentam).
describe("rolagem do inbox", () => {
  it("o container de mensagens nao anima a rolagem por CSS", () => {
    const body = readFileSync(join(here, "../../components/omnichannel/inbox/InboxChatBody.vue"), "utf8");
    const styles = body.slice(body.indexOf("<style"));
    expect(styles).not.toMatch(/scroll-behavior:\s*smooth/);
  });

  it("abrir a conversa posiciona sem animacao", () => {
    const scroll = readFileSync(join(here, "useOmnichannelInboxScroll.ts"), "utf8");
    const open = scroll.slice(scroll.indexOf("async function positionConversationOnOpen"), scroll.indexOf("async function selectConversation"));
    expect(open).not.toContain('"smooth"');
  });

  it("voltar para uma conversa continua de onde a pessoa estava", () => {
    const scroll = readFileSync(join(here, "useOmnichannelInboxScroll.ts"), "utf8");
    const select = scroll.slice(scroll.indexOf("async function selectConversation"), scroll.indexOf("// Mensagem nova na conversa aberta"));
    const readSaved = select.indexOf("conversationScrollStateById.get(conversationId)");
    const switchActive = select.indexOf("options.activeConversationId.value = conversationId");
    expect(readSaved).toBeGreaterThan(-1);
    expect(readSaved).toBeLessThan(switchActive);
    expect(select).toContain("positionConversationOnOpen(conversationId, saved)");
    const open = scroll.slice(scroll.indexOf("async function positionConversationOnOpen"), scroll.indexOf("async function selectConversation"));
    expect(open.indexOf("restoreReadingPosition(saved)")).toBeLessThan(open.indexOf("firstUnreadMessageId"));
  });
});
