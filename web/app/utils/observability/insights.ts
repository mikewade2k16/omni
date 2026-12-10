import type { ObsStatus } from '~/types/observability-status'
import { summarizeStatus } from './status'

export function statusInsights(data: ObsStatus, now: number) {
  const end = Date.parse(data.trendEnd || '')
  const rows = data.trend ?? []
  const current = rows.filter(
    (r) => Date.parse(r.at) >= end - 24 * 3600_000 && Date.parse(r.at) < end,
  )
  const previous = rows.filter(
    (r) => Date.parse(r.at) >= end - 48 * 3600_000 && Date.parse(r.at) < end - 24 * 3600_000,
  )
  const total = current.reduce((sum, r) => sum + r.requests, 0)
  const before = previous.reduce((sum, r) => sum + r.requests, 0)
  const errors = current.reduce((sum, r) => sum + r.errors, 0)
  const comparison =
    current.length === 24 && previous.length === 24 && before > 0
      ? ((total - before) / before) * 100
      : null
  const limit = data.slowLimitMs ?? 2000
  const slow = current.filter((r) => r.p95Ms > limit)
  const worst = [...current].sort((a, b) => b.p95Ms - a.p95Ms)[0]
  const byHour = new Map(current.map((r) => [Date.parse(r.at), r]))
  const first = current.length ? Math.min(...current.map((r) => Date.parse(r.at))) : end
  const hourCount = Number.isFinite(end)
    ? Math.min(24, Math.max(0, Math.round((end - first) / 3600_000)))
    : 0
  const hours = Array.from({ length: hourCount }, (_, i) => end - (hourCount - i) * 3600_000)
  const timeLabel = (at: number) =>
    new Date(at).toLocaleTimeString('pt-BR', {
      timeZone: 'America/Maceio',
      hour: '2-digit',
      minute: '2-digit',
    })
  const fresh = (at: string | null) =>
    !!at && now - Date.parse(at) <= 120_000 && Date.parse(at) <= now + 30_000
  const currentFresh = fresh(data.generatedAt)
  const agentFresh = currentFresh && fresh(data.agentAt)
  const memory = agentFresh
    ? data.containers
        .filter((c) => fresh(c.at) && c.state === 'running' && c.memBytes != null)
        .sort((a, b) => (b.memBytes ?? 0) - (a.memBytes ?? 0))
        .slice(0, 5)
        .map((c) => ({ name: c.name, mb: (c.memBytes ?? 0) / 1048576 }))
    : []
  const disks = agentFresh ? (data.disks ?? []) : []
  const actions: Array<{
    title: string
    why: string
    action: string
    tab: string
    urgency: 'high' | 'medium'
  }> = []
  for (const issue of summarizeStatus(data, now).allIssues.filter(
    (i) => i.tab === 'sites' || i.tab === 'system',
  )) {
    actions.push({
      title: issue.title,
      why: issue.detail,
      action:
        issue.tab === 'sites'
          ? 'Conferir proxy e aplicação; relacionar a falha com o estado dos contêineres antes de reiniciar.'
          : 'Consultar motivo de saída e histórico de recuperação; confirmar manutenção antes de intervir.',
      tab: issue.tab,
      urgency: 'high',
    })
  }
  for (const disk of disks.filter((d) => d.usedPct >= 85)) {
    actions.push({
      title: `Disco ${disk.path}: ${disk.usedPct.toFixed(1)}% ocupado`,
      why:
        disk.usedPct >= 95
          ? 'Pouca margem para o banco, arquivos e logs continuarem gravando.'
          : 'A capacidade está perto do limite.',
      action:
        'Revisar consumo de volumes e rotação de logs. Planejar espaço antes de remover qualquer dado.',
      tab: 'system',
      urgency: disk.usedPct >= 95 ? 'high' : 'medium',
    })
  }
  if (errors > 0) {
    const peak = [...current].sort((a, b) => b.errors - a.errors)[0]!
    actions.push({
      title: `${errors.toLocaleString('pt-BR')} respostas 5xx registradas`,
      why: `O maior número ocorreu às ${timeLabel(Date.parse(peak.at))}: ${peak.errors} falhas nessa hora.`,
      action:
        'Confirmar se as falhas continuam; identificar a rota afetada e conferir o deploy próximo ao pico.',
      tab: 'errors',
      urgency: 'medium',
    })
  }
  if (slow.length && worst) {
    actions.push({
      title: `Lentidão acima da referência em ${slow.length} hora(s)`,
      why: `Pior p95 horário: ${Math.round(worst.p95Ms)} ms às ${timeLabel(Date.parse(worst.at))}.`,
      action: 'Investigar as rotas mais lentas e suas consultas antes de aumentar recursos.',
      tab: 'endpoints',
      urgency: 'medium',
    })
  }
  return {
    total,
    errors,
    comparison,
    hours,
    labels: hours.map(timeLabel),
    measuredHours: current.length,
    calls: hours.map((at) => byHour.get(at)?.requests ?? null),
    rates: hours.map((at) => {
      const r = byHour.get(at)
      return r && r.requests > 0 ? (r.errors / r.requests) * 100 : null
    }),
    latency: hours.map((at) => byHour.get(at)?.p95Ms ?? null),
    worstMs: worst?.p95Ms ?? null,
    limit,
    slowHours: slow.length,
    memory,
    disks,
    actions: actions
      .sort((a, b) => Number(b.urgency === 'high') - Number(a.urgency === 'high'))
      .slice(0, 3),
  }
}
