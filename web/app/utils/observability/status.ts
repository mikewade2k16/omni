import type { ObsStatus } from '~/types/observability-status'
import type { ObsHealthStatus } from '~/types/observability'

export interface StatusCard {
  label: string
  status: ObsHealthStatus
  value: string
  detail: string
  tab: string
}

const fresh = (at: number, now: number) =>
  Number.isFinite(at) && at <= now + 30_000 && now - at <= 120_000

export function summarizeStatus(data: ObsStatus, now: number, failedRefresh = false) {
  const responseFresh = fresh(Date.parse(data.generatedAt), now) && !failedRefresh
  const runtime =
    data.runtime && responseFresh && fresh(data.runtime.checkedAt * 1000, now) ? data.runtime : null
  const sites = runtime?.sites ?? []
  const siteUnknown = sites.filter((site) => !fresh(site.checkedAt * 1000, now)).length
  const siteDown = sites.filter((site) => fresh(site.checkedAt * 1000, now) && !site.online)
  const siteState: ObsHealthStatus = siteDown.length
    ? 'critical'
    : !sites.length || siteUnknown
      ? 'unknown'
      : 'ok'
  const agentFresh = responseFresh && fresh(Date.parse(data.agentAt || ''), now)
  const containers = runtime
    ? runtime.containers
        .filter((c) => c.expected && !c.manual && !c.maintenance)
        .map((c) => ({ ...c, at: c.checkedAt * 1000 }))
    : data.containers
        .filter((c) => c.expected)
        .map((c) => ({ ...c, at: agentFresh ? Date.parse(c.at) : Number.NaN }))
  const containerUnknown = containers.filter((c) => !fresh(c.at, now)).length
  const containerDown = containers.filter(
    (c) => fresh(c.at, now) && (c.state !== 'running' || c.health === 'unhealthy'),
  )
  const containerStarting = containers.some((c) => c.health === 'starting')
  const containerState: ObsHealthStatus = containerDown.length
    ? 'critical'
    : !containers.length || containerUnknown
      ? 'unknown'
      : containerStarting
        ? 'warn'
        : 'ok'
  const pending = (runtime?.pendingNotifications ?? 0) + (runtime?.pendingReports ?? 0)
  const deliveryState: ObsHealthStatus = !runtime
    ? 'unknown'
    : pending
      ? 'warn'
      : runtime.lastDeliveryAt > 0
        ? 'ok'
        : 'unknown'
  const databaseState: ObsHealthStatus = responseFresh ? data.database.status : 'unknown'
  const cards: StatusCard[] = [
    {
      label: 'Sites',
      status: siteState,
      value:
        siteState === 'unknown'
          ? 'Sem confirmação'
          : siteDown.length
            ? `${siteDown.length} indisponível(is)`
            : 'Respondendo',
      detail: sites.length
        ? `${sites.length - siteDown.length - siteUnknown} de ${sites.length} endereços confirmados`
        : 'As sondas dos sites ainda não chegaram ao painel.',
      tab: 'sites',
    },
    {
      label: 'Contêineres',
      status: containerState,
      value:
        containerState === 'unknown'
          ? 'Sem confirmação'
          : containerDown.length
            ? `${containerDown.length} com problema`
            : containerStarting
              ? 'Inicializando'
              : 'Em execução',
      detail: `${containers.length - containerDown.length - containerUnknown} de ${containers.length} serviços esperados confirmados`,
      tab: 'system',
    },
    {
      label: 'Banco do Omni',
      status: databaseState,
      value:
        databaseState === 'ok'
          ? 'Sem sinal de problema'
          : databaseState === 'unknown'
            ? 'Sem confirmação'
            : 'Precisa de atenção',
      detail:
        databaseState === 'unknown'
          ? 'Não há uma amostra recente.'
          : databaseState === 'ok'
            ? 'Coleta recente sem sinais de saturação.'
            : data.database.summary,
      tab: 'db',
    },
    {
      label: 'Avisos e relatórios',
      status: deliveryState,
      value:
        deliveryState === 'unknown'
          ? 'Sem confirmação'
          : pending
            ? 'Envio pendente'
            : 'Sem pendências',
      detail: !runtime
        ? 'Supervisor sem comunicação recente.'
        : pending
          ? `${pending} envio(s) aguardando entrega`
          : runtime.lastDeliveryAt
            ? 'Há entrega aceita pelo canal; isso não comprova leitura.'
            : 'Nenhuma entrega confirmada ainda.',
      tab: 'alerts',
    },
  ]
  const issues = [
    ...siteDown.map((s) => ({
      title: `${new URL(s.url).hostname} não está respondendo como esperado`,
      detail: s.code
        ? `A checagem recebeu HTTP ${s.code}.`
        : 'A conexão, o DNS ou a validação HTTPS falhou.',
      tab: 'sites',
      severity: 'critical',
    })),
    ...containerDown.map((c) => ({
      title: `${c.name} está ${c.state === 'running' ? 'com falha de saúde' : 'fora de execução'}`,
      detail: 'Abra o diagnóstico para ver o estado e o histórico.',
      tab: 'system',
      severity: 'critical',
    })),
    ...data.issues.map((i) => ({
      ...i,
      detail: 'Alerta aberto. Abra os detalhes para investigar.',
      tab: i.area === 'security' ? 'security' : 'alerts',
    })),
  ].filter((item, index, all) => all.findIndex((other) => other.title === item.title) === index)
  const critical =
    cards.some((card) => card.status === 'critical') ||
    issues.some((i) => i.severity === 'critical' || i.severity === 'high')
  const unknown = cards.some((card) => card.status === 'unknown')
  const warning = cards.some((card) => card.status === 'warn') || issues.length > 0
  const status: ObsHealthStatus = !responseFresh
    ? 'unknown'
    : critical
      ? 'critical'
      : unknown
        ? 'unknown'
        : warning
          ? 'warn'
          : 'ok'
  return {
    status,
    cards,
    issues: issues.slice(0, 5),
    allIssues: issues,
    issueCount: issues.length,
    sites: sites.map((site) => ({
      ...site,
      fresh: responseFresh && fresh(site.checkedAt * 1000, now),
    })),
    title:
      status === 'critical'
        ? 'Há serviços que precisam de atenção'
        : status === 'unknown'
          ? 'Ainda não é possível confirmar que está tudo bem'
          : status === 'warn'
            ? 'Há pontos para acompanhar'
            : 'Tudo certo nas verificações atuais',
    detail:
      status === 'ok'
        ? 'Sites respondendo, serviços em execução e nenhuma pendência identificada.'
        : status === 'unknown'
          ? 'Faltam verificações recentes. Ausência de informação não significa que o serviço está online.'
          : 'Veja abaixo o que foi detectado e onde investigar.',
  }
}
