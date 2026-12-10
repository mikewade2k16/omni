/**
 * Busca de navegacao do header (Ctrl/Cmd + K).
 *
 * Funcoes puras: normalizam texto (sem acento, minusculas) e ranqueiam entradas de menu.
 * A lista de entradas vem de `useDashboardNav().searchEntries`, que ja respeita papel,
 * modulo contratado e conta ativa — a busca nunca revela rota que o menu esconderia.
 */

export interface NavSearchEntry {
  id: string
  label: string
  path: string
  icon: string
  /** Rotulo do grupo pai (ex.: "Manage"); vazio quando o item e de primeiro nivel. */
  group: string
  /** Rotulo da secao do menu (ex.: "Atendimento"). */
  section: string
  beta?: boolean
}

export function normalizeSearchText(value: string): string {
  return String(value || '')
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/\s+/g, ' ')
    .trim()
}

// Subsequencia ("omch" -> "omnichannel"): util para digitar abreviado.
function isSubsequence(needle: string, haystack: string): boolean {
  let i = 0
  for (let j = 0; j < haystack.length && i < needle.length; j += 1) {
    if (haystack[j] === needle[i]) i += 1
  }
  return i === needle.length
}

function scoreField(query: string, field: string): number {
  if (!field) return 0
  if (field === query) return 100
  if (field.startsWith(query)) return 80
  // Inicio de palavra ("tra" em "pagina de tracking").
  if (field.split(/[\s/\-_›]+/).some((word) => word.startsWith(query))) return 60
  if (field.includes(query)) return 40
  if (query.length >= 3 && isSubsequence(query, field)) return 15
  return 0
}

/**
 * Pontua uma entrada para a consulta. 0 = nao casa. O rotulo pesa mais que grupo/secao/rota,
 * para "aut" listar Automacao antes de itens que apenas vivem dentro de outro grupo.
 */
export function scoreNavEntry(entry: NavSearchEntry, rawQuery: string): number {
  const query = normalizeSearchText(rawQuery)
  if (!query) return 0
  const label = scoreField(query, normalizeSearchText(entry.label)) * 3
  const group = scoreField(query, normalizeSearchText(entry.group)) * 1.2
  const section = scoreField(query, normalizeSearchText(entry.section))
  const path = scoreField(query, normalizeSearchText(entry.path)) * 0.8
  // Consulta com varias palavras ("manage usu"): cada palavra precisa casar em algum campo.
  const words = query.split(' ')
  if (words.length > 1) {
    const haystack = [entry.label, entry.group, entry.section, entry.path]
      .map(normalizeSearchText)
      .join(' ')
    if (!words.every((word) => haystack.includes(word))) return 0
    return Math.max(label, group, section, path, 20)
  }
  return Math.max(label, group, section, path)
}

/** Filtra e ordena (score desc, depois ordem original do menu). Sem consulta, devolve tudo. */
export function searchNavEntries(
  entries: readonly NavSearchEntry[],
  query: string,
  limit = 12,
): NavSearchEntry[] {
  if (!normalizeSearchText(query)) return entries.slice(0, limit)
  return entries
    .map((entry, index) => ({ entry, index, score: scoreNavEntry(entry, query) }))
    .filter((row) => row.score > 0)
    .sort((a, b) => b.score - a.score || a.index - b.index)
    .slice(0, limit)
    .map((row) => row.entry)
}
