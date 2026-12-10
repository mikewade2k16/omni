import type { ObsHealthStatus } from './observability'

export interface ObsAudience {
  crowStatus: 'not_connected' | 'unavailable' | 'connected' | 'awaiting_signal' | 'disabled'
  crowActive?: number | null
  crowDomain?: string
  crowLastSeen?: string | null
  windowSeconds: number
  omniEnabled: boolean
  omniActive: number
  omniLastSeen: string | null
  menus: Array<{
    label: string
    slug: string
    domain: string
    active: number
    lastSeenAt: string | null
  }>
  error: string
}

export interface ObsRuntimeContainer {
  name: string
  state: string
  health: string
  expected: boolean
  checkedAt: number
  manual: boolean
  maintenance: boolean
}

export interface ObsStatus {
  audience?: ObsAudience
  generatedAt: string
  agentAt: string | null
  containers: Array<{
    name: string
    state: string
    health: string
    expected: boolean
    at: string
    memBytes?: number | null
    cpuPct?: number | null
  }>
  trend?: Array<{ at: string; requests: number; errors: number; p95Ms: number }>
  trendEnd?: string
  trendError?: string
  slowLimitMs?: number
  disks?: Array<{ path: string; usedPct: number }>
  database: { status: ObsHealthStatus; summary: string }
  issues: Array<{ title: string; severity: string; area: string; since: string }>
  runtime: {
    checkedAt: number
    sites: Array<{ url: string; online: boolean; code: number; checkedAt: number }>
    containers: ObsRuntimeContainer[]
    pendingNotifications: number
    pendingReports: number
    lastDeliveryAt: number
  } | null
}
