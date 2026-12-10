# Realtime do omnichannel — entrega por usuário

Estado: **implementado (2026-12-09)**. Substitui o plano de migração anterior, que previa um modo
`shadow` e uma regra de acesso própria do WS. As duas ideias caíram: veja "Decisões".

## O problema que isto resolve

Até 2026-12-09 o socket do inbox mandava só `omnichannel.invalidate` para a conta inteira. Cada
mensagem fazia todos os usuários conectados relerem a lista e a conversa aberta pelo REST:
`usuários × mensagens` consultas, rolagem que pulava ao reler e preview atrasado. Agora o servidor
manda a mensagem e a conversa já prontas, só para quem pode vê-las, e o front aplica sem refetch.

## Como funciona

```
domínio (inbound, envio, ACK, reação, mídia, atribuição)
   │  PublishOmnichannelEvent(evento rico)
   ▼
realtime.Service ── omniChangeFromEvent ──► ponteiro {conta, conversa, mensagem}  (conteúdo descartado)
   │                                           │
   │                                           ▼
   │                          fila (4096) ─► janela de 60 ms: coalesce
   │                                           │
   │                       sem conexão na conta? descarta (0 consultas)
   │                                           │
   │                       RealtimeResolveTarget (1 consulta por mudança)
   │                                           │
   │                       por USUÁRIO conectado (máx. 4 em paralelo):
   │                         visibilidade em cache (60 s) → pré-filtro em memória
   │                         → GetVisibleConversation / GetVisibleMessage (as do REST)
   │                         → mesmo frame para todas as abas do usuário
   ▼
socket do usuário (buffer 64; cheio = descarta e pede resync)
```

Arquivos:

| Parte | Arquivo |
|---|---|
| Fan-out, fila, coalescência, cache, estatísticas | `back/internal/modules/realtime/omnichannel_fanout.go` |
| Socket do inbox (auth, guarda de acesso, escrita, ping) | `back/internal/modules/realtime/omnichannel_socket.go` |
| Projeção (usa as funções do REST) | `back/internal/modules/omnichannel/realtime_projection.go` |
| Ligação e chave de emergência | `back/internal/platform/app/app.go`, `omnichannel_realtime.go` |
| Aplicação no front | `web/app/composables/omnichannel/useOmnichannelRealtimePayload.ts` |
| Socket no front | `web/app/composables/omnichannel/useOmnichannelInboxRealtime.ts` |

## Contrato do socket

Mensagens do servidor (envelope `realtime.Event`):

| `type` | `payload` | Quando |
|---|---|---|
| `omnichannel.message` | `{conversationId, conversation, message}` | mensagem criada ou alterada (ACK, reação, mídia baixada, envio confirmado) |
| `omnichannel.conversation` | `{conversationId, conversation}` | atribuição, estado, não lidas, IA assumiu/devolveu |
| `omnichannel.invalidate` | `{eventId, reason, occurredAt}` | `access_scope_changed`, `history_reset`, resync depois de descarte ou falha |

`conversation` e `message` têm o mesmo formato de `ConversationView`/`MessageView` do REST, com
mídia `data:` removida. Mudança de acesso com o socket aberto fecha a conexão com 1008
`access_changed`; o front reconecta e faz o bootstrap completo.

## Decisões

1. **A projeção chama as funções do REST.** `RealtimeProjectConversation` e
   `RealtimeProjectMessage` usam `GetVisibleConversation`/`GetVisibleMessage`, as mesmas consultas
   que servem a lista e o histórico (grant por número, fila, atribuição, contatos ocultos, "apagar
   para mim", corte de histórico). Não existe regra de acesso no módulo realtime, então o WS não
   tem como mostrar algo que o REST esconde. Por isso o modo `shadow` e o teste diferencial
   WS × REST do plano antigo deixaram de ser pré-requisito: a mesma consulta não diverge de si mesma.
2. **O pré-filtro em memória só pode recusar.** `RealtimeMayInclude` descarta cedo quem
   claramente não alcança a instância. Quando ele deixa passar, a decisão final é sempre da
   consulta do REST. Se o pré-filtro errar para mais, custa uma consulta. Se errar para menos,
   o usuário perde um evento ao vivo e recupera no próximo refresh suave. Nenhum dos dois erros
   vaza conteúdo.
3. **Ponteiro, não conteúdo.** O evento de domínio vira ids antes de entrar na fila. Fila
   e logs não carregam texto de mensagem, e uma rajada de ACKs da mesma mensagem vira uma
   projeção (coalescência por chave em 60 ms; mudança de conversa coberta por mudança de
   mensagem da mesma conversa é descartada).
4. **Uma projeção por usuário, não por aba.** Abas do mesmo usuário recebem o mesmo frame.
   Medido no local: 1 usuário com 4 abas fazia 48 projeções para 6 mudanças; agora faz 12.
5. **Descarte nunca bloqueia.** Buffer cheio ou projeção falhando marcam o assinante para
   resync. O escritor manda um `omnichannel.invalidate` opaco e o front faz o refresh suave. O
   cliente lento atrasa só a si mesmo.
6. **Conferências periódicas são suaves.** Batimento de 5 min, volta para a aba e fallback por
   inatividade usam `soft: true`: relê sem limpar a tela nem mexer na rolagem.

## Custo

Por mudança, com `U` usuários conectados na conta e `V` que veem a conversa:

| Etapa | Consultas |
|---|---|
| Conta sem ninguém conectado | 0 |
| Resolver alvo | 1 |
| Visibilidade | 0 com cache válido (60 s por conexão); 1 por usuário ao expirar |
| Projeção | 2 por usuário que passa no pré-filtro (conversa + mensagem); 1 para mudança de conversa |

Antes eram `U × 2` leituras REST completas por mensagem (lista paginada + histórico), disparadas
pelo navegador. Agora são `1 + 2V` leituras por id, feitas pelo servidor e coalescidas.

Medido no ambiente local (1 usuário, 4 abas, IA respondendo): 6 mudanças → 25 eventos
entregues, 49 KB, latência média de 117 ms do domínio até o socket, 0 descartes, 0 erros.

Limites (constantes em `omnichannel_fanout.go`):

| Constante | Valor | Para quê |
|---|---|---|
| `omniCoalesceWindow` | 60 ms | junta rajadas (ACKs, mídia) |
| `omniBatchMax` | 256 | mudanças por rodada |
| `omniQueueSize` | 4096 | fila global; cheia = invalidação opaca para a conta |
| `omniSubscriberBuffer` | 64 | frames por conexão; cheio = resync |
| `omniVisibilityTTL` | 60 s | cache de visibilidade por conexão |
| `omniProjectConcurrency` | 4 | projeções simultâneas por mudança (protege o pool) |
| `omniChangeTimeout` | 8 s | teto de uma mudança |
| `omniGuardInterval` | 60 s | revalida o acesso do socket aberto |

## Chave de emergência

`OMNICHANNEL_REALTIME_MODE=invalidate` no ambiente da API volta ao sinal opaco por conta (o
comportamento anterior), sem deploy de front. O front entende os dois modos. Use se a
projeção pesar no banco ou se aparecer suspeita de vazamento enquanto se investiga.

## Monitoramento

O coletor do módulo grava `obs.system_samples` com `source='omnichannel'` a cada 60 s
(`back/internal/platform/app/omnichannel_health.go`; formato em `observability/SPEC.md`). Cada
amostra traz:

- **Realtime:** conexões, usuários e contas conectados, fila, e na janela de 60 s mudanças,
  coalescidas, sem público, projeções, falhas, frames, bytes, descartes e latência média e
  máxima. Inclui o consumo por usuário (até 50, maiores primeiro; só ids).
- **IA:** execuções ok, com falha e bloqueadas em 15 min, último ok e último erro, latência,
  tokens e custo, despachos pendentes, parados e falhos, e clientes esperando resposta com a IA
  ligada (última mensagem do cliente entre 5 min e 24 h).
- **WhatsApp:** números ativos, conectados, desconectados e sem leitura, usuários com acesso a
  número desconectado, contas sem nenhum número conectado e a lista das desconexões. O estado
  vem de `messaging.whatsapp_instance_connection_state`, gravada pelo webhook de conexão e pela
  checagem de status do painel, só quando muda ou a cada 60 s.
- **Fila:** jobs pendentes, atrasados, em processamento e mortos na última hora.
- **API do módulo:** chamadas, 4xx, 5xx, tempo médio e consultas na última hora, webhooks do
  provider e a rota mais pesada. A fonte é o agregado completo `obs.http_route_hourly`, não a
  amostragem.

Alertas (`back/internal/modules/observability/alerts_rules_omnichannel.go`, configuráveis no painel):

| Regra | Dispara quando | Severidade |
|---|---|---|
| `omni_ai_down` | ≥ 2 falhas seguidas de provider/modelo desde a última resposta ok (avisa em até ~2 min; resolve no primeiro ok) | crítica |
| `omni_ai_unanswered` | ≥ 1 cliente esperando a IA há > 5 min, em 2 amostras seguidas | alta |
| `omni_ai_queue` | despacho parado, job atrasado, despacho falho ou job morto | alta |
| `omni_whatsapp_disconnected` | número desconectado há ≥ 10 min com usuário com acesso (um alerta por número) | média; alta após 2 h |
| `omni_realtime_degraded` | ≥ 50 descartes/fila cheia/falhas em 5 min, ou latência máx. ≥ 5 s | média |
| `omni_collector_silent` | sem amostra há > 5 min | alta |
| `omni_health_error` | retrato do banco falhou em 3 amostras seguidas | média |

O painel fica em `/manage/observabilidade-diagnostico?tab=omnichannel` (somente
`platform_admin`). Mostra os cartões de IA, WhatsApp, tempo real, consumo, API e fila, a
evolução na janela, os números desconectados e o consumo por usuário com nome e conta.

## Testes

- `realtime/omnichannel_fanout_test.go` (com `-race`): entrega só a quem vê; conta sem público
  não consulta; rajada coalescida; cache de visibilidade recarregado em mudança de acesso;
  falha de projeção pede resync; buffer cheio pede resync; uma projeção por usuário com várias
  abas; estatística por janela, sem crescer com o tempo de vida do processo; o evento vira só ids.
- `observability/alerts_rules_omnichannel_test.go`: cada regra, amostra velha não alimenta
  alerta, coletor nunca rodado não alerta.
- Front: `useOmnichannelRealtimePayload.test.ts` (aplicação, troca da mensagem otimista) e
  `useOmnichannelSoftRefresh.test.ts` (refresh periódico sempre suave; o socket aplica o
  evento antes de cair na invalidação).

## Isolamento entre clientes (teste com banco real)

`realtime/omnichannel_isolation_integration_test.go` roda o fan-out real contra o schema real
(migrations aplicadas num banco descartável `omni_isolation_test_*`). Cenário: dois clientes, quatro
usuários, números restritos, acesso de leitura × gerência, fila, atribuição, contato oculto,
"apagar para mim", corte de histórico, duas abas do mesmo usuário, evento forjado com ids de
outro cliente e acesso revogado com o socket aberto. Verifica duas coisas: a expectativa escrita
à mão e a igualdade com o REST, usuário por usuário.

Validado por sabotagem: ampliar a visibilidade na projeção faz o teste falhar ("Bia recebeu
m1new"). Rodar: `bash scripts/dev/test-realtime-isolation.sh` (~15 s). O pre-commit roda sozinho
quando muda o realtime ou os arquivos de visibilidade do omnichannel.

## Tráfego REST exato por usuário

`platform/observability/user_traffic.go` conta 100% das requisições autenticadas em memória
(hora × usuário × conta × módulo) e grava em `obs.user_traffic_hourly` (migration 0338) a cada
flush do recorder. São chamadas, 4xx, 5xx, tempo total e máximo, bytes e consultas. O mapa é
limitado a 50 mil chaves entre flushes e a retenção é de 180 dias. Vale para todos os módulos;
a aba Omnichannel mostra o do módulo junto do consumo do realtime.

## Várias réplicas da API e Redis (avaliação de 2026-12-09)

**Hoje (1 réplica) o Redis não melhora nada para o usuário**: o fan-out em memória já é o
caminho mais rápido e não há outro processo para avisar. Ele passa a ser necessário quando
subir uma segunda réplica da API, para carga ou para deploy sem queda. Nesse momento, quebram
estes estados que vivem na memória de cada processo:

| Estado em memória | Sintoma com 2 réplicas | Com Redis |
|---|---|---|
| Assinantes do socket (hub e fan-out do omnichannel) | quem está na réplica 2 não recebe a mensagem que chegou pela 1 | pub/sub do ponteiro (só ids); cada réplica projeta para os seus |
| Ticket do websocket (`realtime/tickets.go`) | ticket emitido numa réplica é recusado na outra | ticket com TTL no Redis |
| Limite de requisições (`httpapi/rate_limit.go`) | limite efetivo vira N × o configurado | contador compartilhado |
| Cache do QR (`omnichannel/qr_cache.go`) | QR some ao trocar de réplica | chave com TTL |

Estes não precisam de Redis: as filas de jobs já usam o Postgres. Os laços de fundo (alertas,
coletores, workers) rodariam em dobro e se resolvem com eleição por `pg_try_advisory_lock`.

Decisão: usar **um Redis próprio do Omni** (`omni-redis`), separado do Redis do n8n/automação, que
já existe na VPS (profile `automation`). Assim, carga do realtime não afeta a automação, e reiniciar
a automação não derruba o socket. Plano para quando formos fazer o teste de carga:
1. Interface `Bus` no realtime com duas implementações: em memória (padrão, a de hoje) e Redis,
   ligada por `REDIS_URL`. O ponteiro publicado continua só com ids.
2. Tickets, rate limit e QR atrás de um `KV` com as mesmas duas implementações.
3. Eleição de líder com advisory lock para os laços de fundo.
4. Teste de carga com 2 réplicas atrás do Caddy e o Redis novo. Medir conexões, latência e o custo
   no banco pela aba Omnichannel.

Talvez precisemos de outra réplica da API (ou de uma API separada só para o socket) quando
o número de conexões simultâneas crescer; o teste de carga é o que vai dizer.

## O que ainda falta

- **Instagram:** a projeção cobre conversas não WhatsApp pelo mesmo caminho, mas não foi exercitada
  com tráfego real.
- **Bus/KV com Redis** e eleição de líder: só quando formos para 2 réplicas (seção acima).
