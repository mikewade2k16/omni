import { describe, expect, it } from 'vitest'
import { failureReason, renderTemplate, templateReady, windowRemainingLabel } from './cloud'

describe('cloud (API oficial)', () => {
  it('conta o tempo restante da janela', () => {
    const now = Date.parse('2026-12-10T10:00:00Z')
    expect(windowRemainingLabel('2026-12-10T15:30:00Z', now)).toBe('fecha em 5 h')
    expect(windowRemainingLabel('2026-12-10T10:12:00Z', now)).toBe('fecha em 12 min')
    expect(windowRemainingLabel('2026-12-10T09:00:00Z', now)).toBeNull()
    expect(windowRemainingLabel(null, now)).toBeNull()
  })

  it('renderiza variaveis do modelo e exige todas preenchidas', () => {
    const tpl = {
      name: 'r',
      language: 'pt_BR',
      category: 'UTILITY',
      body: 'Oi {{1}}, pedido {{ 2 }}.',
      parameters: 2,
    }
    expect(renderTemplate(tpl.body, ['Ana'])).toBe('Oi Ana, pedido [2].')
    expect(templateReady(tpl, ['Ana', ' '])).toBe(false)
    expect(templateReady(tpl, ['Ana', '12'])).toBe(true)
  })

  it('traduz codigos de falha', () => {
    expect(failureReason('meta_190')).toContain('Token')
    expect(failureReason('window_closed')).toContain('24 h')
    expect(failureReason('meta_999')).toBe('O provedor recusou o envio.')
    expect(failureReason('')).toBe('')
  })
})
