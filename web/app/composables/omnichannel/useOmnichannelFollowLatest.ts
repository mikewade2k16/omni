// Regra "estilo WhatsApp" para mensagem nova na conversa aberta:
//  - estava no fim da conversa  -> acompanha a nova mensagem (desce sozinha);
//  - estava lendo o historico   -> NAO pula; so mostra o botao de ir para o fim.
// Abrir outra conversa, carregar mensagens antigas (topo) e a carga inicial nunca "acompanham":
// quem posiciona a abertura e o positionConversationOnOpen.

export function shouldFollowLatest(input: {
  previousConversationId: string | null;
  conversationId: string | null;
  previousLastMessageId: string | null;
  lastMessageId: string | null;
  wasNearBottom: boolean;
}): boolean {
  if (!input.conversationId || input.conversationId !== input.previousConversationId) {
    return false;
  }
  if (!input.previousLastMessageId || !input.lastMessageId) {
    return false;
  }
  if (input.previousLastMessageId === input.lastMessageId) {
    return false;
  }
  return input.wasNearBottom;
}
