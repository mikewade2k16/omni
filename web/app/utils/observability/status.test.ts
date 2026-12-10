import { describe, expect, it } from 'vitest'
import type { ObsStatus } from '~/types/observability-status'
import { summarizeStatus } from './status'

const now = Date.parse('2026-12-03T12:00:00Z')
function fixture(): ObsStatus {
  return {
    generatedAt: new Date(now).toISOString(),
    agentAt: new Date(now).toISOString(),
    database: { status: 'ok', summary: 'ok' },
    containers: [],
    issues: [],
    runtime: {
      checkedAt: now / 1000,
      pendingNotifications: 0,
      pendingReports: 0,
      lastDeliveryAt: now / 1000,
      sites: [{ url: 'https://example.com/', online: true, code: 200, checkedAt: now / 1000 }],
      containers: [
        {
          name: 'web',
          state: 'running',
          health: 'healthy',
          expected: true,
          checkedAt: now / 1000,
          manual: false,
          maintenance: false,
        },
      ],
    },
  }
}

describe('resumo operacional', () => {
  it('só confirma tudo certo com todas as verificações recentes', () => {
    expect(summarizeStatus(fixture(), now).status).toBe('ok')
    const data = fixture()
    data.runtime = null
    expect(summarizeStatus(data, now).status).toBe('unknown')
  })
  it('detecta site e contêiner fora do ar em linguagem direta', () => {
    const data = fixture()
    data.runtime!.sites[0]!.online = false
    data.runtime!.sites[0]!.code = 503
    data.runtime!.containers[0]!.state = 'exited'
    const result = summarizeStatus(data, now)
    expect(result.status).toBe('critical')
    expect(result.issues).toHaveLength(2)
    expect(result.cards[1]!.value).toContain('1 com problema')
  })
  it('não usa resposta antiga ou falha de atualização como confirmação', () => {
    expect(summarizeStatus(fixture(), now + 180_000).status).toBe('unknown')
    expect(summarizeStatus(fixture(), now, true).status).toBe('unknown')
  })
  it('exige a idade de cada sonda, não apenas a idade da publicação', () => {
    const data = fixture()
    data.runtime!.sites[0]!.checkedAt -= 300
    expect(summarizeStatus(data, now).cards[0]!.status).toBe('unknown')
  })
  it('respeita manutenção e não trata inicialização como saúde confirmada', () => {
    const data = fixture()
    data.runtime!.containers[0]!.health = 'starting'
    expect(summarizeStatus(data, now).status).toBe('warn')
    data.runtime!.containers[0]!.maintenance = true
    data.runtime!.containers[0]!.state = 'exited'
    expect(summarizeStatus(data, now).issues).toHaveLength(0)
  })
  it('mantém um alerta grave visível mesmo com os sites respondendo', () => {
    const data = fixture()
    data.issues = [
      {
        title: 'Disco sem espaço',
        severity: 'critical',
        area: 'containers',
        since: data.generatedAt,
      },
    ]
    expect(summarizeStatus(data, now).status).toBe('critical')
  })
  it('não espalha mais de cinco problemas na entrada', () => {
    const data = fixture()
    data.issues = Array.from({ length: 20 }, (_, i) => ({
      title: `Problema ${i}`,
      severity: 'medium',
      area: 'api',
      since: data.generatedAt,
    }))
    const result = summarizeStatus(data, now)
    expect(result.issues).toHaveLength(5)
    expect(result.issueCount).toBe(20)
  })
})
