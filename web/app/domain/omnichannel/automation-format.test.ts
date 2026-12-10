import { describe, expect, it } from 'vitest'
import { activityLabel, whatsappURL } from './automation-format'

describe('activityLabel', () => {
  const now = Date.UTC(2026, 11, 10, 12, 0)
  const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString()

  it('cobre minutos, horas e dias', () => {
    expect(activityLabel(ago(0), now)).toBe('agora')
    expect(activityLabel(ago(5), now)).toBe('há 5 min')
    expect(activityLabel(ago(180), now)).toBe('há 3h')
    expect(activityLabel(ago(47 * 60), now)).toBe('há 47h')
    expect(activityLabel(ago(3380 * 60), now)).toBe('há 140 dias')
  })

  it('data invalida vira agora', () => {
    expect(activityLabel('x', now)).toBe('agora')
  })
})

describe('whatsappURL', () => {
  it('usa so os digitos', () => {
    expect(whatsappURL('+55 (79) 9989-1327')).toBe('https://wa.me/557999891327')
    expect(whatsappURL('')).toBe('https://web.whatsapp.com/')
  })
})
