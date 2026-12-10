// Contrato de GET /v1/admin/observability/omnichannel (back: http_omnichannel.go).
// `latest` e a amostra crua do coletor (formato em observability/SPEC.md).

export interface ObsOmniUserTraffic {
  userId: string
  userName: string
  accountId: string
  accountName: string
  frames: number
  bytes: number
  dropped: number
  sessions: number
  restCalls: number
  restBytes: number
  restErrors: number
  restAvgMs: number
  restQueries: number
}

export interface ObsOmniDisconnection {
  accountId: string
  accountName: string
  instanceId: string
  instanceName: string
  since: string
  usersWithAccess: number
}

export interface ObsOmniSeriesPoint {
  at: string
  connections: number
  connectedUsers: number
  frames: number
  bytes: number
  dropped: number
  projections: number
  avgLatencyMs: number
  aiRuns15m: number
  aiErrors15m: number
  unanswered: number
  disconnected: number
}

export interface ObsOmniSample {
  intervalSeconds?: number
  realtime?: {
    enabled?: boolean
    connections?: number
    connectedUsers?: number
    connectedAccounts?: number
    queueDepth?: number
    frames?: number
    bytes?: number
    dropped?: number
    projections?: number
    projectionErrors?: number
    queueFull?: number
    avgLatencyMs?: number
    maxLatencyMs?: number
  }
  health?: {
    ai?: {
      runs15m?: number
      runsOk15m?: number
      runsError15m?: number
      runsBlocked15m?: number
      lastOkAt?: string
      lastErrorAt?: string
      avgLatencyMs15m?: number
      tokens15m?: number
      costUsd15m?: number
      dispatchPending?: number
      dispatchStuck?: number
      dispatchFailed1h?: number
      unanswered?: number
      accountsAiActive1h?: number
    }
    whatsapp?: {
      instances?: number
      connected?: number
      disconnected?: number
      unknown?: number
      usersOnDisconnected?: number
      accountsWithoutConnected?: number
    }
    outbox?: {
      pending?: number
      pendingLate?: number
      processing?: number
      dead1h?: number
    }
  }
  healthError?: string
  http?: {
    calls1h?: number
    errors4xx1h?: number
    errors5xx1h?: number
    avgMs1h?: number
    queries1h?: number
    webhooks1h?: number
    webhook5xx1h?: number
    heaviestRoute?: string
    heaviestCalls?: number
    heaviestAvgMs?: number
  }
}

export interface ObsOmnichannel {
  hours: number
  latestAt: string | null
  latest: ObsOmniSample | null
  series: ObsOmniSeriesPoint[]
  users: ObsOmniUserTraffic[]
  disconnected: ObsOmniDisconnection[]
}
