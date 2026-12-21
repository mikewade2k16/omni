import { describe, expect, it } from 'vitest'
import { billStatusLabel, billPeriodOf, daysUntil, shiftPeriod } from './useFinanceBills'
import type { FinanceBill } from '../types/finances'

const bill = (dueDate: string, paid = false): FinanceBill => ({
  fixedAccountId: 'a',
  name: 'VPS',
  notes: '',
  amount: 120,
  dueDay: 24,
  dueDate,
  period: dueDate.slice(0, 7),
  remind: true,
  paid,
})

describe('contas a pagar', () => {
  const today = new Date(2026, 11, 21)
  it('calcula períodos', () => {
    expect(billPeriodOf(today)).toBe('2026-12')
    expect(shiftPeriod('2026-12', 1)).toBe('2027-01')
    expect(shiftPeriod('2026-01', -1)).toBe('2025-12')
  })
  it('descreve o vencimento', () => {
    expect(daysUntil('2026-12-24', today)).toBe(3)
    expect(billStatusLabel(bill('2026-12-24'), today)).toBe('Vence em 3 dias')
    expect(billStatusLabel(bill('2026-12-21'), today)).toBe('Vence hoje')
    expect(billStatusLabel(bill('2026-12-22'), today)).toBe('Vence amanhã')
    expect(billStatusLabel(bill('2026-12-20'), today)).toBe('Venceu ontem')
    expect(billStatusLabel(bill('2026-12-10'), today)).toBe('Venceu há 11 dias')
    expect(billStatusLabel(bill('2026-12-10', true), today)).toBe('Paga')
  })
})
