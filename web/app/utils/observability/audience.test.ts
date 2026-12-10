import { describe, expect, it } from 'vitest'
import type { ObsAudience } from '~/types/observability-status'
import { audienceSummary } from './audience'

const now = Date.parse('2026-12-03T18:00:00Z')
const at = new Date(now).toISOString()
const fixture = (): ObsAudience => ({
  crowStatus: 'not_connected',
  windowSeconds: 90,
  omniEnabled: true,
  omniActive: 2,
  omniLastSeen: at,
  error: '',
  menus: [
    { label: 'Mostarda', slug: 'mostarda', domain: 'menu.example.com', active: 3, lastSeenAt: at },
    { label: 'Bari', slug: 'bari', domain: 'bari.example.com', active: 0, lastSeenAt: at },
  ],
})

describe('atividade por projeto', () => {
  it('separa contas e sessões sem inventar um total de pessoas', () => {
    const value = audienceSummary(fixture(), at, now)
    expect(value.omni).toBe(2)
    expect(value.menuSessions).toBe(3)
    expect(value.activeMenus.map((m) => m.label)).toEqual(['Mostarda'])
    expect(value).not.toHaveProperty('totalPeople')
  })
  it('distingue zero sinais recentes de coleta nunca confirmada', () => {
    const data = fixture()
    data.menus.forEach((m) => {
      m.active = 0
    })
    expect(audienceSummary(data, at, now).menuSessions).toBe(0)
    data.menus.forEach((m) => {
      m.lastSeenAt = null
    })
    expect(audienceSummary(data, at, now).menuSessions).toBeNull()
    data.omniLastSeen = null
    expect(audienceSummary(data, at, now).omni).toBeNull()
  })
  it('não apresenta contagens antigas ou falha de atualização como online agora', () => {
    expect(audienceSummary(fixture(), at, now + 300_000).menuSessions).toBeNull()
    expect(audienceSummary(fixture(), at, now, true).omni).toBeNull()
    const data = fixture()
    data.omniEnabled = false
    expect(audienceSummary(data, at, now).omni).toBeNull()
  })
})
