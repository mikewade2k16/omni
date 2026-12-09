# Realtime do omnichannel — migração para entrega por usuário

Decisão (2026-12-09): **migrar do sinal opaco por conta para eventos com conteúdo entregues por
usuário. Sem meio-termo**: não adotar o "sinal com id da conversa" como etapa intermediária.
Motivo: o objetivo é o comportamento do WhatsApp (nenhuma releitura de lista ao enviar/receber)
e um passo intermediário só adicionaria uma segunda migração.

## Situação atual (o que será substituído)

- O tópico `omnichannel:account:<id>` é account-wide. `PublishOmnichannelEvent`
  (`back/internal/modules/realtime/service_omnichannel.go`) descarta todo o conteúdo e publica só
  `omnichannel.invalidate {eventId, reason, occurredAt}`. Motivo: todos os usuários da conta recebem
  o mesmo evento, mas cada um só pode ver as conexões/filas a que tem acesso.
- O front reage a cada invalidação com um refresh suave (`useOmnichannelSoftRefresh.ts`): relê a
  lista de conversas e a conversa aberta. Funciona e é invisível (`stabilizeById`), mas custa
  usuários x mensagens consultas ao Postgres.

## Alvo

1. **Entrega por assinante.** O hub passa a conhecer (conta, usuário, conexão do socket). Para cada
   evento de domínio o servidor decide, por assinante, se ele pode ver aquela conversa e envia o
   DTO já pronto (mesmo shape do REST: `MessageView`/`ConversationView`, mídia `data:` sanitizada).
2. **Uma única fonte de regra de acesso.** O filtro do WS chama o MESMO resolver do REST
   (`ConversationAccessScope`/`VisibilityScope`: grant por conexão, fila/atribuição, cutoff de
   histórico, contatos ocultos, "apagar para mim"). Proibido reescrever a regra no módulo realtime.
3. **Cache de escopo por assinante**, invalidado por `access_revision` e pelos eventos
   `access_scope_changed`/`history_reset`. Mudança de acesso continua fechando o socket com 1008.
4. **Front aplica incrementalmente**: upsert da mensagem/conversa por id (preview, não lidas,
   reações, status/ACK), sem refetch. `FollowLatest` e `stabilizeById` já existem e continuam.
5. **Fallback**: `omnichannel.invalidate` permanece para `access_scope_changed`, `history_reset`,
   reconexão (bootstrap REST completo) e detecção de lacuna.

## Passos de execução

1. Contrato: tipos de evento (`omnichannel.message`, `omnichannel.conversation`) + schema de payload
   versionado; marca de ordem por conversa (`updatedAt` + sequência) para detectar lacunas.
2. Backend: assinante com identidade no hub; função `canDeliver(subscriber, event)` baseada no
   resolver do REST; cache por `access_revision`.
3. Testes de isolamento (bloqueiam o merge): conta A x B; mesma conta com grants diferentes;
   acesso revogado com o socket aberto; contato oculto; histórico resetado; "apagar para mim";
   grupo x pessoa. **Teste diferencial**: para cada fixture, o conjunto entregue pelo WS tem de
   ser igual ao conjunto devolvido pelo REST.
4. Flag `OMNICHANNEL_WS_PAYLOAD=off|shadow|on` por ambiente. `shadow`: envia o conteúdo e ainda
   executa o refresh; em dev o cliente compara o estado aplicado com o refetch e registra divergência.
5. Front: aplicar eventos, remover o refresh suave do caminho normal (fica só como fallback).
6. Medir carga antes/depois (consultas/s no Postgres com N usuários conectados) e documentar.

## Riscos

- **Vazamento de conteúdo** se o filtro divergir do REST (pior que o sinal opaco). Mitigação:
  resolver único + teste diferencial + `shadow` antes de ligar.
- Custo por evento: uma checagem por assinante (resolvida por cache de escopo).
- Ordem e lacunas: reconexão sempre faz bootstrap REST completo.

## Lembrete

Sempre que o trabalho passar pelo módulo omnichannel, lembrar o responsável de que esta migração
está pendente (registrado na memória do agente e no `AGENT.md` do módulo).
