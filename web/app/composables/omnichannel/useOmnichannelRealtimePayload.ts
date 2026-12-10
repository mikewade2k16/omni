import type { Conversation, Message } from "~/types";

// Realtime por usuario (docs/omnichannel/REALTIME_POR_USUARIO.md). O servidor ja projeta a
// mensagem/conversa com o escopo deste usuario; o cliente so aplica, sem reler a lista.
// Sinais opacos (omnichannel.invalidate) continuam no parser de invalidacao.

export interface RealtimePayloadEvent {
  kind: "message" | "conversation";
  accountId: string;
  conversation: Conversation;
  message: Message | null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}

function hasId(value: unknown): value is { id: string } {
  return isRecord(value) && typeof value.id === "string" && value.id.trim() !== "";
}

export function parseRealtimePayloadEnvelope(envelope: unknown): RealtimePayloadEvent | null {
  if (!isRecord(envelope)) return null;
  const type = envelope.type;
  if (type !== "omnichannel.message" && type !== "omnichannel.conversation") return null;
  const accountId = typeof envelope.accountId === "string" ? envelope.accountId.trim() : "";
  const payload = isRecord(envelope.payload) ? envelope.payload : null;
  if (!accountId || !payload || !hasId(payload.conversation)) return null;

  const conversation = payload.conversation as unknown as Conversation;
  if (type === "omnichannel.conversation") {
    return { kind: "conversation", accountId, conversation, message: null };
  }
  if (!hasId(payload.message)) return null;
  const message = payload.message as unknown as Message;
  if (message.conversationId !== conversation.id) return null;
  return { kind: "message", accountId, conversation, message };
}

// A mensagem enviada daqui chega pelo WS antes da resposta do POST: a otimista ("temp-")
// equivalente e retirada para nao piscar duplicada. Equivalente = mesma conversa, saida,
// mesmo tipo e mesmo texto, ainda pendente.
export function dropMatchingOptimistic(messages: Message[], incoming: Message): Message[] {
  if (incoming.direction !== "OUTBOUND" || incoming.id.startsWith("temp-")) return messages;
  const text = (incoming.content ?? "").trim();
  const index = messages.findIndex(
    (entry) =>
      entry.id.startsWith("temp-") &&
      entry.conversationId === incoming.conversationId &&
      entry.direction === "OUTBOUND" &&
      entry.messageType === incoming.messageType &&
      (entry.content ?? "").trim() === text
  );
  if (index < 0) return messages;
  return [...messages.slice(0, index), ...messages.slice(index + 1)];
}

export function createRealtimePayloadApplier(dependencies: {
  currentAccountId: () => string;
  upsertConversation: (conversation: Conversation) => void;
  applyMessage: (message: Message) => void;
}) {
  function handle(envelope: unknown): boolean {
    const event = parseRealtimePayloadEnvelope(envelope);
    if (!event || event.accountId !== dependencies.currentAccountId()) return false;
    dependencies.upsertConversation(event.conversation);
    if (event.message) dependencies.applyMessage(event.message);
    return true;
  }
  return { handle };
}
