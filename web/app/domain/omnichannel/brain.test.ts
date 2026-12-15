import { describe, expect, it } from 'vitest'
import { layoutBrain, type BrainMap } from './brain'

const map: BrainMap = {
  version: 't',
  lanes: [
    { id: 'a', title: 'A', summary: '' },
    { id: 'b', title: 'B', summary: '' },
    { id: 'resultado', title: 'Resultados', summary: '' },
  ],
  nodes: [
    { id: 'start', lane: 'a', kind: 'start', title: 'Inicio', summary: 's' },
    { id: 'gate', lane: 'a', kind: 'decision', title: 'Gate', summary: 's' },
    { id: 'work', lane: 'b', kind: 'step', title: 'Work', summary: 's' },
    { id: 'human', lane: 'resultado', kind: 'outcome', title: 'Humano', summary: 's' },
  ],
  edges: [
    { from: 'start', to: 'gate', tone: 'flow' },
    { from: 'gate', to: 'human', label: 'bloqueado', tone: 'human' },
    { from: 'gate', to: 'work', label: 'ok', tone: 'yes' },
    { from: 'work', to: 'start', label: 'retorno', tone: 'flow' },
  ],
}

describe('layoutBrain', () => {
  it('separa o caminho principal das saidas', () => {
    const [laneA, laneB] = layoutBrain(map)
    expect(laneA?.nodes.map((item) => item.node.id)).toEqual(['start', 'gate'])
    expect(laneA?.nodes[0]?.next?.to).toBe('gate')
    expect(laneA?.continues?.to).toBe('work')
    expect(laneA?.nodes[1]?.exits.map((exit) => exit.target.id)).toEqual(['human'])
    expect(laneB?.nodes[0]?.exits.map((exit) => exit.edge.label)).toEqual(['retorno'])
  })

  it('mantem os resultados na propria faixa', () => {
    const result = layoutBrain(map).find((lane) => lane.lane.id === 'resultado')
    expect(result?.nodes.map((item) => item.node.id)).toEqual(['human'])
  })
})
