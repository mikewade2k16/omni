// Inserir mensagens ANTIGAS no topo nao pode mover o que a pessoa esta lendo. Sem isso o
// navegador mantem o scrollTop e a tela "sobe" o tamanho do bloco inserido. Quem estava no
// fim continua no fim (como no WhatsApp Web).
export interface ScrollAnchorContainer {
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
}

const NEAR_BOTTOM_PX = 120;

export async function keepScrollAnchorWhilePrepending(
  container: ScrollAnchorContainer | null | undefined,
  prepend: () => void,
  afterRender: () => Promise<void>
): Promise<void> {
  if (!container) {
    prepend();
    await afterRender();
    return;
  }
  const previousHeight = container.scrollHeight;
  const previousTop = container.scrollTop;
  const wasNearBottom = previousHeight - previousTop - container.clientHeight <= NEAR_BOTTOM_PX;
  prepend();
  await afterRender();
  if (wasNearBottom) {
    container.scrollTop = container.scrollHeight;
    return;
  }
  container.scrollTop = previousTop + (container.scrollHeight - previousHeight);
}
