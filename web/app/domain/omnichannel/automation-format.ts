// Formatacao dos cards da automacao (puro, testado em automation-format.test.ts).

// Tempo desde a ultima atividade: "agora", "há 5 min", "há 3h", "há 2 dias".
export function activityLabel(value: string, now: number = Date.now()): string {
  const then = new Date(value).getTime()
  if (!Number.isFinite(then)) return 'agora'
  const minutes = Math.max(0, Math.floor((now - then) / 60_000))
  if (minutes < 1) return 'agora'
  if (minutes < 60) return `há ${minutes} min`
  const hours = Math.floor(minutes / 60)
  if (hours < 48) return `há ${hours}h`
  return `há ${Math.floor(hours / 24)} dias`
}

// Link externo do WhatsApp para o telefone (so digitos); sem telefone abre o WhatsApp Web.
export function whatsappURL(phone: string): string {
  const digits = phone.replace(/\D/g, '')
  return digits ? `https://wa.me/${digits}` : 'https://web.whatsapp.com/'
}
