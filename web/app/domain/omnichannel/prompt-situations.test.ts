import { describe, expect, it } from 'vitest'
import {
  emptySituation,
  parseKeywords,
  situationKeyFromName,
  situationsForSave,
  situationsFromVersion,
  situationsProblem,
  uniqueSituationKey,
} from './prompt-situations'

describe('situacoes do prompt', () => {
  it('le a versao salva tolerando campos ausentes', () => {
    const cfg = situationsFromVersion({
      items: [
        {
          key: 'novo',
          name: 'Novo',
          enabled: true,
          when: { contact: 'new', channels: ['WHATSAPP', 'X'] },
          instructions: 'Oi',
        },
      ],
    })
    expect(cfg.items[0]?.when).toEqual({
      contact: 'new',
      channels: ['WHATSAPP'],
      funnelStages: [],
      keywords: [],
    })
    expect(situationsFromVersion(null)).toEqual({ items: [] })
  })

  it('gera chave estavel a partir do nome', () => {
    expect(situationKeyFromName('Cliente pede orçamento!')).toBe('cliente-pede-orcamento')
    expect(uniqueSituationKey('novo', ['novo', 'novo-2'])).toBe('novo-3')
  })

  it('aponta o problema antes de salvar', () => {
    const item = emptySituation([])
    expect(situationsProblem({ items: [item] })).toContain('nome')
    item.name = 'Preço'
    expect(situationsProblem({ items: [item] })).toContain('instruções')
    item.instructions = 'Informe a tabela.'
    expect(situationsProblem({ items: [item] })).toBe('')
    expect(situationsProblem({ items: [item, { ...item }] })).toContain('chave')
  })

  it('limpa palavras-chave ao salvar', () => {
    const item = { ...emptySituation([]), name: ' A ', instructions: ' B ' }
    item.when.keywords = parseKeywords('preço, valor,\n , orçamento')
    expect(situationsForSave({ items: [item] }).items[0]).toMatchObject({
      name: 'A',
      instructions: 'B',
      when: { keywords: ['preço', 'valor', 'orçamento'] },
    })
  })
})
