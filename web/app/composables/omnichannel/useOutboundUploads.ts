import { reactive } from "vue";

// Estado do envio de anexos, por id da mensagem otimista, como no WhatsApp: porcentagem
// enquanto o arquivo sobe, "processando" enquanto o servidor grava, e erro com reenviar.
// Estado so de tela (o arquivo ainda nao existe no servidor); a mensagem real vem da API.
// Singleton do cliente: o pipeline escreve, a bolha (InboxChatMessageRow) le.

export type OutboundUploadPhase = "uploading" | "processing" | "failed";

export interface OutboundUploadEntry {
  phase: OutboundUploadPhase;
  loaded: number;
  total: number;
  error: string;
  cancel: (() => void) | null;
  retry: (() => void) | null;
}

const entries = reactive(new Map<string, OutboundUploadEntry>());
const resendingServerIds = reactive(new Set<string>());
let serverResendHandler: ((messageId: string, conversationId: string) => Promise<void>) | null = null;

export function setOutboundUpload(messageId: string, patch: Partial<OutboundUploadEntry>) {
  const current = entries.get(messageId);
  entries.set(messageId, {
    phase: "uploading",
    loaded: 0,
    total: 0,
    error: "",
    cancel: null,
    retry: null,
    ...current,
    ...patch
  });
}

export function clearOutboundUpload(messageId: string) {
  entries.delete(messageId);
}

export function getOutboundUpload(messageId: string): OutboundUploadEntry | null {
  return entries.get(messageId) ?? null;
}

// 0..100, inteiro. Sem total conhecido devolve 0 (o anel fica indeterminado).
export function outboundUploadPercent(entry: OutboundUploadEntry | null): number {
  if (!entry || entry.total <= 0) {
    return 0;
  }
  return Math.min(100, Math.max(0, Math.round((entry.loaded / entry.total) * 100)));
}

// Reenvio de uma mensagem que ja esta no servidor e falhou no provedor (o arquivo nao sobe
// de novo). O pipeline registra o handler; a bolha so chama.
export function registerServerResendHandler(
  handler: ((messageId: string, conversationId: string) => Promise<void>) | null
) {
  serverResendHandler = handler;
}

export function canResendServerMessage() {
  return serverResendHandler !== null;
}

export function isResendingServerMessage(messageId: string) {
  return resendingServerIds.has(messageId);
}

export async function resendServerMessage(messageId: string, conversationId: string) {
  if (!serverResendHandler || resendingServerIds.has(messageId)) {
    return;
  }
  resendingServerIds.add(messageId);
  try {
    await serverResendHandler(messageId, conversationId);
  } finally {
    resendingServerIds.delete(messageId);
  }
}
