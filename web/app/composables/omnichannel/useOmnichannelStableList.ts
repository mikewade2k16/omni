// Atualizacao "estilo WhatsApp": quando o servidor devolve a lista de novo, so o que de fato mudou
// deve ser trocado. Objetos iguais mantem a MESMA referencia (Vue nao re-renderiza a linha) e,
// se nada mudou, a propria lista e a mesma (nenhuma reatividade dispara, scroll e foco ficam).

function sameContent(left: unknown, right: unknown): boolean {
  if (left === right) {
    return true;
  }
  try {
    return JSON.stringify(left) === JSON.stringify(right);
  } catch {
    return false;
  }
}

export function stabilizeById<T extends { id: string }>(previous: readonly T[], next: readonly T[]): T[] {
  const previousById = new Map<string, T>();
  for (const entry of previous) {
    previousById.set(entry.id, entry);
  }

  let identical = previous.length === next.length;
  const stable = next.map((entry, index) => {
    const known = previousById.get(entry.id);
    const reuse = known !== undefined && sameContent(known, entry);
    const chosen = reuse ? known : entry;
    if (previous[index] !== chosen) {
      identical = false;
    }
    return chosen;
  });

  return identical ? (previous as T[]) : stable;
}
