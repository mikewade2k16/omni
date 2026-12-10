// Modelos prontos do funil e a montagem da versao do agente para salvar o funil direto do
// board (nova versao a partir da ativa, mudando so o funil).
import type {
  OmniAgentVersion,
  OmniAgentVersionInput,
  OmniFunnelConfig,
  OmniFunnelStage,
} from '~/domain/omnichannel/config-types'
import {
  emptyFunnelConfig,
  funnelConfigForSave,
  starterFunnelConfig,
} from '~/domain/omnichannel/funnel'

function stage(
  key: string,
  name: string,
  kind: OmniFunnelStage['kind'],
  goal: string,
  advanceWhen = '',
  extract: Array<[string, string, boolean, string?]> = [],
): OmniFunnelStage {
  return {
    key,
    name,
    kind,
    goal,
    advanceWhen,
    extract: extract.map(([fieldKey, label, required, description]) => ({
      key: fieldKey,
      label,
      required,
      description: description || '',
    })),
  }
}

const CLOSINGS = (wonName: string): OmniFunnelStage[] => [
  stage('ganho', wonName, 'won', 'O cliente confirmou.'),
  stage('perdido', 'Perdido', 'lost', 'Desistiu, não tem perfil ou foi para outro lugar.'),
  stage('sem_resposta', 'Sem resposta', 'lost', 'Parou de responder.'),
]

export const FUNNEL_TEMPLATES: Array<{ id: string; label: string; build: () => OmniFunnelConfig }> =
  [
    { id: 'vendas', label: 'Vendas', build: () => starterFunnelConfig() },
    {
      id: 'agendamento',
      label: 'Agendamento',
      build: () => ({
        enabled: true,
        inactivityHours: 48,
        inactivityStageKey: 'sem_resposta',
        objections: [],
        stages: [
          stage(
            'novo',
            'Primeiro contato',
            'open',
            'Entender o serviço desejado.',
            'Sabemos o serviço.',
            [['servico', 'Serviço', true]],
          ),
          stage(
            'horario',
            'Escolhendo horário',
            'open',
            'Achar dia e horário que funcionam.',
            'Dia e horário combinados.',
            [
              ['data_preferida', 'Data preferida', true],
              ['periodo', 'Período', false, 'manhã, tarde ou noite'],
            ],
          ),
          stage(
            'confirmar',
            'Confirmação',
            'open',
            'Confirmar nome e o combinado.',
            'Cliente confirmou.',
            [['nome_completo', 'Nome completo', true]],
          ),
          ...CLOSINGS('Agendado'),
        ],
      }),
    },
    {
      id: 'suporte',
      label: 'Atendimento',
      build: () => ({
        enabled: true,
        inactivityHours: 72,
        inactivityStageKey: 'sem_resposta',
        objections: [],
        stages: [
          stage(
            'novo',
            'Novo chamado',
            'open',
            'Entender o problema com calma.',
            'Problema entendido.',
            [
              ['assunto', 'Assunto', true],
              ['pedido', 'Número do pedido', false],
            ],
          ),
          stage(
            'analise',
            'Em análise',
            'open',
            'Buscar a solução ou passar para a equipe.',
            'Solução encaminhada.',
          ),
          ...CLOSINGS('Resolvido'),
        ],
      }),
    },
    {
      id: 'vazio',
      label: 'Personalizado',
      build: () => ({ ...emptyFunnelConfig(), enabled: true }),
    },
  ]

export function versionInputWithFunnel(
  version: OmniAgentVersion,
  funnelConfig: OmniFunnelConfig,
): OmniAgentVersionInput {
  return {
    provider: version.provider,
    model: version.model,
    responseCredentialId: version.responseCredentialId,
    temperature: version.temperature,
    layers: version.layers,
    mediaConfig: version.mediaConfig,
    debounceMs: version.debounceMs,
    maxContextMessages: version.maxContextMessages,
    maxAiTurns: version.maxAiTurns,
    minConfidence: version.minConfidence,
    handoffOnError: version.handoffOnError,
    handoffOnLimit: version.handoffOnLimit,
    workflowContractVersion: version.workflowContractVersion || 'brain.v3',
    funnelConfig: funnelConfigForSave(funnelConfig),
  }
}
