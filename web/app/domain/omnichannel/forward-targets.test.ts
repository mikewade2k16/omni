import { describe, expect, it } from 'vitest'
import type { Conversation } from '~/types'
import { buildForwardSections, forwardTargetName } from './forward-targets'

function conv(
  id: string,
  externalId: string,
  name: string | null,
  at: string,
  ownAt: string | null = null,
): Conversation {
  return {
    id,
    externalId,
    contactName: name,
    contactPhone: null,
    lastMessageAt: at,
    lastOwnOutboundAt: ownAt,
  } as unknown as Conversation
}

const list = [
  conv('g-old', '1@g.us', 'Grupo antigo', '2026-01-01T10:00:00Z'),
  conv(
    'p-new',
    '5511999990000@s.whatsapp.net',
    'Ana',
    '2026-12-10T10:00:00Z',
    '2026-12-09T08:00:00Z',
  ),
  conv('g-new', '2@g.us', 'Maico', '2026-12-10T09:00:00Z', '2026-12-10T09:00:00Z'),
  conv('promo', '3@g.us', 'Promo silenciada', '2026-12-10T12:00:00Z'),
  conv(
    'active',
    '5511888880000@s.whatsapp.net',
    'Atual',
    '2026-12-10T11:00:00Z',
    '2026-12-10T11:00:00Z',
  ),
  ...Array.from({ length: 6 }, (_, i) =>
    conv(`p${i}`, `55119000000${i}@s.whatsapp.net`, `Pessoa ${i}`, `2026-11-0${i + 1}T10:00:00Z`),
  ),
]

describe('destinos do encaminhar', () => {
  it('recentes = para onde eu enviei por ultimo, sem a conversa aberta', () => {
    const [recent] = buildForwardSections(list, 'active', '')
    expect(recent.title).toBe('Conversas recentes')
    expect(recent.items.map((c) => c.id)).toEqual(['g-new', 'p-new'])
  })

  it('grupo que so manda mensagem (silenciado/arquivado) nunca entra nas recentes', () => {
    const sections = buildForwardSections(list, 'active', '')
    expect(sections[0].items.some((c) => c.id === 'promo')).toBe(false)
    expect(sections.find((s) => s.key === 'groups')?.items.map((c) => c.id)).toContain('promo')
  })

  it('depois dos recentes, grupos e contatos sem repetir', () => {
    const sections = buildForwardSections(list, 'active', '')
    const ids = sections.flatMap((s) => s.items.map((c) => c.id))
    expect(new Set(ids).size).toBe(ids.length)
    expect(sections.find((s) => s.key === 'groups')?.items.map((c) => c.id)).toEqual([
      'promo',
      'g-old',
    ])
  })

  it('busca por nome sem acento e por numero', () => {
    expect(buildForwardSections(list, null, 'maico')[0].items.map((c) => c.id)).toEqual(['g-new'])
    expect(buildForwardSections(list, null, '99999')[0].items.map((c) => c.id)).toEqual(['p-new'])
  })

  it('nome tecnico vira rotulo legivel', () => {
    expect(forwardTargetName(conv('x', '3@g.us', '3@g.us', ''))).toBe('Grupo sem nome')
  })
})
