import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import type {
  ObsAlertSettings,
  ObsEmailSettings,
  ObsWeeklySettings,
  ObsVPSReportSettings,
} from './observability-settings'

const fixtures = JSON.parse(
  readFileSync(
    new URL(
      '../../../back/internal/modules/observability/testdata/settings_contract.json',
      import.meta.url,
    ),
    'utf8',
  ),
)

describe('contrato das configurações de observabilidade', () => {
  it('mantém as chaves dos documentos e objetos internos aceitas pelo back', () => {
    const alerts: ObsAlertSettings = {
      recipients: [],
      renotifyMinutes: 60,
      quietHours: { enabled: true, start: '', end: '', timezone: '', allowCritical: true },
      rules: { contract_errors: { enabled: true, severity: 'auto', threshold: 2 } },
      minSeverity: 'high',
      recurring: { enabled: true, perDay: 3, perWeek: 5 },
    }
    const email: ObsEmailSettings = {
      subjectPrefix: '',
      group: true,
      sections: [],
      includeResolved: true,
      footer: '',
    }
    const weekly: ObsWeeklySettings = {
      enabled: true,
      weekday: 1,
      hour: 8,
      timezone: '',
      recipients: [],
    }
    const keys = (value: object) => Object.keys(value).sort()
    const vps: ObsVPSReportSettings = {
      enabled: true,
      morning: '07:00',
      evening: '22:00',
      timezone: 'America/Maceio',
      weeklyEnabled: true,
      weekday: 1,
      weeklyTime: '08:00',
      recipients: [],
    }
    expect(keys(alerts)).toEqual(keys(fixtures.alerts))
    expect(keys(alerts.quietHours)).toEqual(keys(fixtures.alerts.quietHours))
    expect(keys(alerts.recurring)).toEqual(keys(fixtures.alerts.recurring))
    expect(keys(alerts.rules.contract_errors!)).toEqual(keys(fixtures.alerts.rules.contract_errors))
    expect(keys(email)).toEqual(keys(fixtures.email))
    expect(keys(weekly)).toEqual(keys(fixtures.weeklyReport))
    expect(keys(vps)).toEqual(keys(fixtures.vpsReports))
  })
})
