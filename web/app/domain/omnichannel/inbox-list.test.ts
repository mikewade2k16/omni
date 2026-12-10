import { describe, expect, it } from 'vitest'
import { countDistinctInstances, formatListTime, isPhoneOnlyName } from './inbox-list'

describe('formatListTime', () => {
  const now = new Date(2026, 11, 10, 15, 0) // quinta, 10/12/2026 15:00 (hora local)

  it('hoje mostra a hora', () => {
    expect(formatListTime(new Date(2026, 11, 10, 9, 5).toISOString(), now)).toBe('09:05')
  })

  it('ontem mostra Ontem', () => {
    expect(formatListTime(new Date(2026, 11, 9, 23, 59).toISOString(), now)).toBe('Ontem')
  })

  it('na ultima semana mostra o dia da semana', () => {
    expect(formatListTime(new Date(2026, 11, 6, 10, 0).toISOString(), now)).toMatch(/^dom/)
  })

  it('mais antigo mostra a data', () => {
    expect(formatListTime(new Date(2026, 6, 22, 10, 0).toISOString(), now)).toBe('22/07/26')
  })

  it('valor vazio ou invalido nao quebra', () => {
    expect(formatListTime('', now)).toBe('')
    expect(formatListTime('nao-e-data', now)).toBe('')
  })
})

describe('isPhoneOnlyName', () => {
  it('reconhece telefone', () => {
    expect(isPhoneOnlyName('557999891327')).toBe(true)
    expect(isPhoneOnlyName('+55 (79) 9989-1327')).toBe(true)
  })
  it('nome de verdade nao e telefone', () => {
    expect(isPhoneOnlyName('Tony')).toBe(false)
    expect(isPhoneOnlyName('Loja 2')).toBe(false)
    expect(isPhoneOnlyName('')).toBe(false)
  })
})

describe('countDistinctInstances', () => {
  it('conta numeros distintos', () => {
    expect(
      countDistinctInstances([{ instanceId: 'a' }, { instanceId: 'a' }, { instanceId: 'b' }, {}]),
    ).toBe(2)
  })
})
