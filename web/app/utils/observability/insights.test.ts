import { describe, expect, it } from 'vitest'
import type { ObsStatus } from '~/types/observability-status'
import { statusInsights } from './insights'

const end = Date.parse('2026-12-03T18:00:00Z')
function fixture(): ObsStatus {
  return {
    generatedAt: new Date(end).toISOString(),
    agentAt: new Date(end).toISOString(),
    containers: [],
    database: { status: 'ok', summary: '' },
    issues: [],
    runtime: null,
    trendEnd: new Date(end).toISOString(),
    slowLimitMs: 1000,
    disks: [],
    trend: [],
  }
}
const point = (hoursAgo: number, requests = 100, errors = 0, p95Ms = 100) => ({
  at: new Date(end - hoursAgo * 3600_000).toISOString(),
  requests,
  errors,
  p95Ms,
})

describe('interpretação dos dados de observabilidade', () => {
  it('não inventa tráfego nem comparação quando falta histórico', () => {
    const data = fixture()
    data.trend = [point(3), point(1)]
    const value = statusInsights(data, end)
    expect(value.total).toBe(200)
    expect(value.comparison).toBeNull()
    expect(value.calls).toEqual([100, null, 100])
    expect(value.measuredHours).toBe(2)
  })
  it('compara janelas completas e equivalentes, sem incluir hora parcial', () => {
    const data = fixture()
    data.trend = Array.from({ length: 48 }, (_, i) => point(i + 1, i < 24 ? 200 : 100))
    data.trend.push(point(0, 50000))
    const value = statusInsights(data, end)
    expect(value.total).toBe(4800)
    expect(value.comparison).toBe(100)
  })
  it('transforma evidência em ação sem prever OOM a partir de consumo isolado', () => {
    const data = fixture()
    data.disks = [{ path: 'mac', usedPct: 98 }]
    data.trend = [point(1, 100, 10, 2500)]
    data.containers = [
      {
        name: 'web',
        expected: true,
        state: 'running',
        health: '',
        at: data.generatedAt,
        memBytes: 104857600,
      },
    ]
    const value = statusInsights(data, end)
    expect(value.actions).toHaveLength(3)
    expect(value.actions[0]!.title).toContain('98.0%')
    expect(value.slowHours).toBe(1)
    expect(value.memory[0]!.mb).toBe(100)
    expect(value.actions.some((a) => a.action.includes('aumentar recursos'))).toBe(true)
  })
  it('não recomenda limpeza por disco antigo nem chama ausência de métricas de sucesso', () => {
    const data = fixture()
    data.disks = [{ path: 'mac', usedPct: 100 }]
    const value = statusInsights(data, end + 300_000)
    expect(value.disks).toEqual([])
    expect(value.actions).toEqual([])
    expect(value.worstMs).toBeNull()
  })
})
