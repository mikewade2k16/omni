import type { ObsAudience } from '~/types/observability-status'

export function audienceSummary(
  audience: ObsAudience | undefined,
  generatedAt: string,
  now: number,
  failedRefresh = false,
) {
  const at = Date.parse(generatedAt)
  const available =
    !failedRefresh &&
    Number.isFinite(at) &&
    now - at <= 120_000 &&
    at <= now + 30_000 &&
    !!audience &&
    !audience.error
  const measured = audience?.menus.filter((m) => !!m.lastSeenAt) ?? []
  return {
    available,
    omni: available && audience?.omniEnabled && audience.omniLastSeen ? audience.omniActive : null,
    crow:
      available && audience?.crowStatus === 'connected' && audience.crowLastSeen
        ? (audience.crowActive ?? null)
        : null,
    menuSessions:
      available && measured.length ? measured.reduce((sum, m) => sum + m.active, 0) : null,
    activeMenus: available ? measured.filter((m) => m.active > 0) : [],
    unmeasuredMenus: (audience?.menus.length ?? 0) - measured.length,
  }
}
