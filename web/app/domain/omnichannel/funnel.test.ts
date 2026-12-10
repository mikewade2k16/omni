import { describe, expect, it, vi } from 'vitest'
import type { ApiRequest } from './config-api'
import {
  emptyFunnelConfig,
  funnelConfigForSave,
  funnelConfigFromVersion,
  funnelConfigProblem,
  funnelKeyFromLabel,
  missingRequiredFields,
  starterFunnelConfig,
  type LeadCard,
} from './funnel'
import { fetchFunnelBoard, moveLeadCard, startLeadCard } from './funnel-api'

describe('funil de leads — editor do treinamento', () => {
  it('o modelo inicial passa na mesma validacao do Go', () => {
    expect(funnelConfigProblem(starterFunnelConfig())).toBe('')
    expect(funnelConfigProblem(emptyFunnelConfig())).toBe('')
  })

  it('aponta o primeiro problema antes de salvar', () => {
    const cfg = starterFunnelConfig()
    cfg.stages[0]!.kind = 'won'
    expect(funnelConfigProblem(cfg)).toContain('primeira etapa')

    const dup = starterFunnelConfig()
    dup.stages[1]!.extract.push({
      key: 'interesse',
      label: 'Interesse 2',
      description: '',
      required: false,
    })
    expect(funnelConfigProblem(dup)).toContain('duas etapas')

    const inactive = starterFunnelConfig()
    inactive.inactivityStageKey = 'ganho'
    expect(funnelConfigProblem(inactive)).toContain('inatividade')

    const enabledEmpty = { ...emptyFunnelConfig(), enabled: true }
    expect(funnelConfigProblem(enabledEmpty)).toContain('ao menos uma etapa')
  })

  it('gera chaves validas e unicas a partir do nome', () => {
    expect(funnelKeyFromLabel('Orçamento mensal')).toBe('orcamento_mensal')
    expect(funnelKeyFromLabel('Orçamento', ['orcamento'])).toBe('orcamento_2')
    expect(funnelKeyFromLabel('!!!')).toBe('item')
  })

  it('le o jsonb salvo ({} = sem funil) e limpa para salvar', () => {
    expect(funnelConfigFromVersion({})).toEqual(emptyFunnelConfig())
    expect(funnelConfigFromVersion(null)).toEqual(emptyFunnelConfig())
    const cfg = starterFunnelConfig()
    cfg.inactivityHours = 0
    cfg.stages[0]!.name = '  Novo  '
    const saved = funnelConfigForSave(funnelConfigFromVersion(cfg))
    expect(saved.inactivityStageKey).toBe('')
    expect(saved.stages[0]!.name).toBe('Novo')
  })

  it('lista os dados obrigatorios que faltam na etapa do card', () => {
    const cfg = starterFunnelConfig()
    const card = { stageKey: 'qualificacao', fields: { prazo: { value: 'maio', source: 'ai' } } }
    expect(missingRequiredFields(cfg, card as unknown as LeadCard)).toEqual(['Orçamento'])
  })
})

describe('funil de leads — API', () => {
  it('usa as rotas do funil com revision e sem dedupe nas leituras', async () => {
    const request = vi.fn().mockResolvedValue({})
    const api = request as unknown as ApiRequest
    await fetchFunnelBoard(api, 'ag 1', { status: 'open', search: ' ana ' })
    await moveLeadCard(api, 'card-1', { stageKey: 'ganho', revision: 3 })
    await startLeadCard(api, { conversationId: 'conv-1', agentId: 'ag-1' })
    expect(request.mock.calls).toEqual([
      ['/v1/omnichannel/funnels/ag%201/board?status=open&search=ana', { dedupe: false }],
      [
        '/v1/omnichannel/lead-cards/card-1/move',
        { method: 'POST', body: { stageKey: 'ganho', revision: 3 } },
      ],
      [
        '/v1/omnichannel/lead-cards',
        { method: 'POST', body: { conversationId: 'conv-1', agentId: 'ag-1' } },
      ],
    ])
  })
})

describe('funil de leads — board', () => {
  it('separa colunas por status e guarda cards orfaos', async () => {
    const { funnelColumns, funnelConversionRate } = await import('./funnel')
    const cfg = starterFunnelConfig()
    const cards = [
      { id: '1', stageKey: 'novo' },
      { id: '2', stageKey: 'ganho' },
      { id: '3', stageKey: 'removida' },
    ] as unknown as LeadCard[]
    expect(funnelColumns(cfg, cards, 'open').map((c) => [c.stage.key, c.cards.length])).toEqual([
      ['novo', 1],
      ['qualificacao', 0],
      ['__fora__', 2],
    ])
    expect(funnelColumns(cfg, cards.slice(1, 2), 'closed').map((c) => c.stage.key)).toEqual([
      'ganho',
      'sem_perfil',
      'sem_resposta',
    ])
    expect(funnelConversionRate({ wonInPeriod: 1, lostInPeriod: 3 } as never)).toBe(25)
    expect(funnelConversionRate({ wonInPeriod: 0, lostInPeriod: 0 } as never)).toBeNull()
  })
})
