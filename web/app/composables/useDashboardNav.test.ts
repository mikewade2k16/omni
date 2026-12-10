import { computed } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import queueNav from '../../layers/queue/nav.config'
import { useDashboardNav } from './useDashboardNav'

const mocks = vi.hoisted(() => ({
  auth: { role: 'owner' },
  account: {
    platformView: false,
    enabledModules: [] as string[],
    activeAccount: { isAgency: true },
    accountsLoaded: true,
  },
  placementOf: vi.fn(() => 'sidebar'),
}))

vi.mock('~/stores/auth', () => ({ useAuthStore: () => mocks.auth }))

vi.mock('../../layers/core/stores/account', () => ({
  useCoreAccountStore: () => mocks.account,
}))
vi.mock('~/stores/nav', () => ({
  useNavStore: () => ({
    sections: queueNav.sections,
  }),
}))
vi.mock('~/stores/menuLayout', () => ({
  useMenuLayoutStore: () => ({
    placementOf: mocks.placementOf,
    orderOf: () => 0,
    sectionOrderOf: () => 0,
  }),
}))

function navigation() {
  return useDashboardNav(
    computed(() => 'automation'),
    computed(() => ['automation', 'omnichannel']),
  )
}

describe('atalhos de automacao no menu dev', () => {
  beforeEach(() => {
    vi.stubGlobal('useRoute', () => ({ path: '/automation' }))
    mocks.account.platformView = false
    mocks.auth.role = 'owner'
    mocks.account.activeAccount.isAgency = true
    mocks.account.enabledModules = []
    mocks.placementOf.mockReturnValue('sidebar')
  })

  it.each(['sidebar', 'hidden'])(
    'revela ambos no header e na lateral dev com placement %s',
    (placement) => {
      mocks.account.platformView = true
      mocks.placementOf.mockReturnValue(placement)
      const nav = navigation()
      expect(nav.headerItems.value.map((item) => item.id)).toEqual(['omnichannel', 'automation'])
      const sidebarIds = nav.visibleSections.value.flatMap((section) =>
        section.items.map((item) => item.id),
      )
      expect(sidebarIds).toContain('omnichannel')
      expect(sidebarIds).toContain('automation')
    },
  )

  it('mantem os gates de modulo e o layout salvo fora do modo dev', () => {
    expect(navigation().headerItems.value).toEqual([])
    expect(navigation().visibleSections.value).toEqual([])
    mocks.account.enabledModules = ['automation', 'omnichannel']
    const nav = navigation()
    expect(nav.headerItems.value).toEqual([])
    expect(
      nav.visibleSections.value.flatMap((section) => section.items.map((item) => item.id)),
    ).toEqual(['omnichannel', 'automation'])
  })

  it('mostra os atalhos ao dev na agencia sem exigir Plataforma (dev)', () => {
    mocks.auth.role = 'platform_admin'
    mocks.account.enabledModules = ['automation', 'omnichannel']
    expect(navigation().headerItems.value.map((item) => item.id)).toEqual([
      'omnichannel',
      'automation',
    ])
    mocks.account.activeAccount.isAgency = false
    expect(navigation().headerItems.value).toEqual([])
    mocks.account.activeAccount.isAgency = true
    mocks.account.enabledModules = []
    expect(navigation().headerItems.value).toEqual([])
  })
})
