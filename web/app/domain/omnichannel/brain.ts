// Mapa do cerebro do atendimento (GET /v1/omnichannel/brain). O grafo vem do Go
// (brain_map.go), que e verificado contra o codigo por teste; aqui so organizamos para
// desenhar. Nenhuma regra de negocio e decidida no front.
import type { ApiRequest } from '~/domain/omnichannel/config-api'

export type BrainNodeKind = 'start' | 'step' | 'decision' | 'prompt' | 'tool' | 'outcome'
export type BrainEdgeTone = 'flow' | 'yes' | 'no' | 'human' | 'parallel'
export type BrainLiveState = 'on' | 'off' | 'warn' | 'info'

export interface BrainCodeRef {
  file: string
  symbol: string
}

export interface BrainLane {
  id: string
  title: string
  summary: string
}

export interface BrainNode {
  id: string
  lane: string
  kind: BrainNodeKind
  title: string
  summary: string
  detail?: string
  code?: BrainCodeRef[] | null
  live?: string
  caution?: string
}

export interface BrainEdge {
  from: string
  to: string
  label?: string
  tone: BrainEdgeTone
}

export interface BrainMap {
  version: string
  lanes: BrainLane[]
  nodes: BrainNode[]
  edges: BrainEdge[]
}

export interface BrainLiveStatus {
  state: BrainLiveState
  text: string
}

export interface BrainAgentOption {
  id: string
  name: string
  enabled: boolean
  instances: string[] | null
}

export interface BrainView {
  map: BrainMap
  agents: BrainAgentOption[] | null
  agentId: string
  live: Record<string, BrainLiveStatus>
  generatedAt: string
}

export function fetchBrain(api: ApiRequest, agentId = ''): Promise<BrainView> {
  const query = agentId ? `?agentId=${encodeURIComponent(agentId)}` : ''
  return api(`/v1/omnichannel/brain${query}`, { dedupe: false }) as Promise<BrainView>
}

// Faixa onde ficam os destinos compartilhados (fila, humano, rascunho...).
export const BRAIN_RESULT_LANE = 'resultado'

export interface BrainExit {
  edge: BrainEdge
  target: BrainNode
}

export interface BrainLaidNode {
  node: BrainNode
  // Seta para o proximo no da mesma faixa (caminho principal).
  next?: BrainEdge
  // Saidas para outros lugares: resultados, desvios e retornos.
  exits: BrainExit[]
}

export interface BrainLaidLane {
  lane: BrainLane
  nodes: BrainLaidNode[]
  // Ligacao do fim desta faixa com a proxima (quando o codigo segue direto).
  continues?: BrainEdge
}

// layoutBrain agrupa os nos por faixa na ordem do Go e separa, para cada no, a seta do
// caminho principal (proximo da faixa ou primeiro da faixa seguinte) das demais saidas.
export function layoutBrain(map: BrainMap): BrainLaidLane[] {
  const byId = new Map(map.nodes.map((node) => [node.id, node]))
  const lanes = map.lanes.map((lane) => ({
    lane,
    nodes: map.nodes.filter((node) => node.lane === lane.id),
  }))
  const firstOfLane = new Map<string, string>()
  lanes.forEach((entry, index) => {
    const following = lanes[index + 1]
    if (following?.nodes[0]) firstOfLane.set(entry.lane.id, following.nodes[0].id)
  })
  return lanes.map(({ lane, nodes }) => {
    const laid: BrainLaidLane = { lane, nodes: [] }
    nodes.forEach((node, index) => {
      const nextId = nodes[index + 1]?.id
      const outgoing = map.edges.filter((edge) => edge.from === node.id)
      const item: BrainLaidNode = { node, exits: [] }
      for (const edge of outgoing) {
        const target = byId.get(edge.to)
        if (!target) continue
        if (!item.next && nextId && edge.to === nextId) {
          item.next = edge
        } else if (!laid.continues && edge.to === firstOfLane.get(lane.id)) {
          laid.continues = edge
        } else {
          item.exits.push({ edge, target })
        }
      }
      laid.nodes.push(item)
    })
    return laid
  })
}

export const BRAIN_KIND_LABEL: Record<BrainNodeKind, string> = {
  start: 'Inicio',
  step: 'Passo',
  decision: 'Decisao',
  prompt: 'Prompt',
  tool: 'Ferramenta',
  outcome: 'Resultado',
}

export const BRAIN_LIVE_LABEL: Record<BrainLiveState, string> = {
  on: 'Ligado',
  off: 'Desligado',
  warn: 'Atencao',
  info: 'Configuracao',
}
