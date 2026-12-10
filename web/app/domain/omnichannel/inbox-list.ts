// Regras puras da lista de conversas do inbox (sem I/O, testadas em inbox-list.test.ts).

function sameLocalDay(a: Date, b: Date) {
  return (
    a.getFullYear() === b.getFullYear() &&
    a.getMonth() === b.getMonth() &&
    a.getDate() === b.getDate()
  )
}

// Horario da lista no padrao do WhatsApp: hoje "14:04", ontem "Ontem", ultima semana "qua",
// mais antigo "22/07/26". So a hora confundia conversas de dias diferentes.
export function formatListTime(value: string | null | undefined, now: Date = new Date()): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  if (sameLocalDay(date, now)) {
    return date.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
  }
  const yesterday = new Date(now)
  yesterday.setDate(now.getDate() - 1)
  if (sameLocalDay(date, yesterday)) return 'Ontem'
  const weekAgo = new Date(now)
  weekAgo.setDate(now.getDate() - 6)
  weekAgo.setHours(0, 0, 0, 0)
  if (date >= weekAgo && date <= now) {
    return date.toLocaleDateString('pt-BR', { weekday: 'short' }).replace('.', '')
  }
  return date.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit', year: '2-digit' })
}

// Nome que e so telefone (ex.: "557999891327") nao tem iniciais: o avatar mostra um icone.
export function isPhoneOnlyName(value: string | null | undefined): boolean {
  const text = (value ?? '').trim()
  return text !== '' && /^[+\d\s().-]+$/.test(text)
}

// Etiqueta do numero/instancia so ajuda quando a lista mistura mais de um numero.
export function countDistinctInstances(
  entries: ReadonlyArray<{ instanceId?: string | null }>,
): number {
  const ids = new Set<string>()
  for (const entry of entries) {
    if (entry.instanceId) ids.add(entry.instanceId)
  }
  return ids.size
}
