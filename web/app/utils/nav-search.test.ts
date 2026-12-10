import { describe, expect, it } from 'vitest'
import { normalizeSearchText, searchNavEntries, type NavSearchEntry } from './nav-search'

const entry = (id: string, label: string, path: string, group = ''): NavSearchEntry => ({
  id,
  label,
  path,
  icon: 'page',
  group,
  section: 'Menu',
})

const entries = [
  entry('omnichannel', 'Omnichannel', '/omnichannel'),
  entry('automation', 'Automação', '/automation'),
  entry('tools-qr', 'QR Code', '/tools/qr', 'Tools'),
  entry('manage-users', 'Usuários', '/manage/users', 'Manage'),
  entry('cardapio', 'Cardápio Online', '/cardapio'),
]

describe('searchNavEntries', () => {
  it('ignora acento e caixa', () => {
    expect(normalizeSearchText('  AUTOMAÇÃO ')).toBe('automacao')
    expect(searchNavEntries(entries, 'cardapio')[0]?.id).toBe('cardapio')
  })

  it('"aut" lista Automação primeiro', () => {
    expect(searchNavEntries(entries, 'aut')[0]?.id).toBe('automation')
  })

  it('casa pelo grupo pai', () => {
    expect(searchNavEntries(entries, 'manage').map((e) => e.id)).toContain('manage-users')
  })

  it('aceita abreviação por subsequência', () => {
    expect(searchNavEntries(entries, 'omch')[0]?.id).toBe('omnichannel')
  })

  it('múltiplas palavras exigem todas', () => {
    expect(searchNavEntries(entries, 'manage usu').map((e) => e.id)).toEqual(['manage-users'])
    expect(searchNavEntries(entries, 'manage qr')).toEqual([])
  })

  it('sem consulta devolve a lista, respeitando o limite', () => {
    expect(searchNavEntries(entries, '', 2)).toHaveLength(2)
  })
})
