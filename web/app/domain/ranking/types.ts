// Tipos do ranking de consultores compartilhados pelos componentes de /ranking.
export type RankingMetricKey =
  'score360' | 'soldValue' | 'conversionRate' | 'ticketAverage' | 'paScore' | 'qualityScore'

export interface RankingDrawerRow {
  rowKey: string
  consultantId: string
  consultantName: string
  storeId?: string
  storeName?: string
  soldValue: number
  attendances: number
  conversions: number
  conversionRate: number
  ticketAverage: number
  paScore: number
  qualityScore: number
  avgDurationMs: number
  queueJumpServices: number
  score360: number
  [key: string]: unknown
}

export interface RankingDrawerAlert {
  consultantName: string
  type: string
  value: number
  threshold: number
}
