# Módulo `observability` — painel de observabilidade e coletor do front

> Backlog e estado da observabilidade (o que foi feito e o que falta): `observability/AGENT.md`.

Leitura do schema `obs` para a página `/manage/observabilidade` e ingestão dos eventos
do navegador. A instrumentação fica em `internal/platform/observability`. O runner
(`npm run obs:run`) e o inventário ficam em `observability/` na raiz. Contratos:
`observability/SPEC.md`.

## Rotas

Presenca por projeto (0335): `/status` acrescenta audience (90 s). Omni e count
distinct user_id; cardapios usam sessoes por restaurante, com account+restaurant
nos joins e exclusao de bots identificados. Crow usa presenca anonima propria,
POST `/v1/public/observability/presence`, token apenas no proxy PHP do servidor;
fonte determinada pelo hash do token, nunca por parametro do navegador. Nao retorna
identificadores pessoais. API rejeita fonte forjada/JSON extra, limita corpo e taxa.
Obs public_sources/public_presence sao globais e leitura permanece platform_admin.
Crow so recebe sinal nas views site/crow/*; outras bios/clientes nao sao alterados.
Configurador em scripts/monitoring/configure-public-presence.py preserva credenciais
existentes; segredo fora do Git/web root. Ativacao local pendente de Docker operacional.

Entrada operacional (2026-12-03): `GET /v1/admin/observability/status`, mesmo gate
platform_admin, devolve projecao minima: runtime do supervisor, containers recentes,
idade do agente, estado do banco e ate 100 alertas abertos. Nao carrega series,
usuarios online, queries ou logs. `vpsRuntime` e chave INTERNA de `obs.settings`,
nao aceita pelo PUT de settings: projecao somente para leitura da telemetria SQLite
do host. O supervisor publica por psql com parametro quoted a cada 60 s, sem segredos.
Publicacao recente nao rejuvenesce as sondas: checkedAt de cada alvo e preservado.
O front exige frescor em cada fonte e nunca trata ausencia de dados como saudavel.
Graficos da entrada: ate 48 pontos horarios de `obs.http_requests source=live`,
com requisicoes, 5xx e p95 real por hora. Ultimas 24 horas fechadas sao exibidas;
as 24 anteriores so sao comparadas com registros nas 24 horas de ambas as janelas.
Lacunas nao viram zero. Consulta agregada no banco, timeout 5 s, cache por instancia
de 60 s; falha do historico nao derruba o estado atual. Recursos atuais: disco
do agente e memoria por container, respeitando idade das amostras. Referencia de
lentidao vem da regra `slow_route`, nao de uma nota inventada.

Todas em `/v1/admin/observability`, exigem `RequireRoles(platform_admin)`: a
telemetria é global e atravessa tenants. Envelope `{ "data": ... }`. Parâmetro `days`
de 1 a 90 (padrão 7).

| rota                                                      | uso                                                                                                 |
| --------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `GET /overview`                                           | números ao vivo, nota/componentes/cobertura por módulo da última execução, tendência das notas      |
| `GET /endpoints?module=&sort=p95\|errors\|calls\|queries` | p50/p95/p99 pelo histograma, taxa de erro, queries/req                                              |
| `GET /db`                                                 | lentas, suspeitas de N+1, top por tempo total, checagens do último run                              |
| `GET /pages`                                              | Web Vitals p75 por página (ao vivo) e resultado do último run                                       |
| `GET /errors`                                             | erros agrupados (API 5xx e front) com correlation IDs                                               |
| `GET /trace/{correlationId}`                              | requisição → queries lentas/N+1 → externas → eventos do front                                       |
| `GET /runs`, `GET /runs/{id}`, `GET /runs/compare?a=&b=`  | histórico (notas e cobertura resumidas em números), detalhe completo e comparação antes × depois    |
| `GET /run-requests`, `POST /run-requests`                 | fila do botão "rodar runner" (403 `runner_disabled_in_production` em produção; 429 com 5 pendentes) |

Saúde do sistema (fase 6; migration 0330; contratos em `observability/SPEC.md`):

| rota                                          | uso                                                                                                                                                                                                                                                                                                                           |
| --------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /health`                                 | status por área (api, database, containers, pages, workers, security, deploy), issues (máx. 15, com link de aba), erros 1 h/24 h, online (id e nome, sem e-mail), última amostra de sistema, resumo de alertas e segurança                                                                                                    |
| `GET /security`                               | `obs.security_checks` + `obs.findings` (achados com `owner`, `dueDate`, `note`, `updatedBy`, `updatedAt`, `overdue` = aberto com prazo anterior a hoje no fuso America/Sao_Paulo)                                                                                                                                             |
| `PATCH /findings/{id}`                        | edita `{status?: open\|fixed\|accepted, owner? (até 120), dueDate? (YYYY-MM-DD ou null), note? (até 2000)}`; id `[A-Z]-\d+`; grava `updated_by` (core.users.display_name) e `updated_at`; 400 `invalid_finding`, 404 se não existir; devolve o achado. O sync da AUDITORIA (`security-db.mjs`) nunca sobrescreve esses campos |
| `GET /system?hours=`                          | séries `api`/`agent` de `obs.system_samples` (hours 1..72, padrão 6; até ~360 pontos) e última amostra de cada container                                                                                                                                                                                                      |
| `GET /alerts?status=open\|resolved\|all`      | `obs.alerts` (padrão `open`); inclui `acknowledgedAt/By` e `silencedUntil/By` (silêncio vencido vem `null`)                                                                                                                                                                                                                   |
| `POST /alerts/{id}/ack`                       | reconhece o alerta aberto (204; 400 `invalid_alert_id`; 404; 409 `alert_resolved`)                                                                                                                                                                                                                                            |
| `POST /alerts/{id}/silence` `{hours: 1..168}` | silencia e-mails do alerta aberto até agora+hours (204; 400 `invalid_hours`)                                                                                                                                                                                                                                                  |
| `POST /alerts/{id}/unsilence`                 | reativa os avisos (204)                                                                                                                                                                                                                                                                                                       |
| `GET /integrations?days=`                     | por integração de `obs.external_calls`: chamadas, erros, taxa, média, p95 (`percentile_cont`), último erro; mais chamadas primeiro (máx. 100). `host` é o nome da integração (waha, meta...), não o domínio. Erro = timeout, status 0, 5xx ou mensagem de erro; 4xx não conta                                                 |
| `GET /deploys?limit=`                         | `obs.deploys` (limit 1..100, padrão 30; 400 `invalid_limit`): `items` com veredito `ok\|slow\|failed` e `stats` (mediana/p90 dos últimos 10 sucessos do mesmo comando do deploy mais recente; lento = > 1,5 × mediana com ao menos 3 referências)                                                                             |
| `POST /alerts/test`                           | e-mail de teste (204; 409 `alerts_not_configured` sem SMTP ou destinatários; 502 se o envio falhar)                                                                                                                                                                                                                           |

`POST /v1/obs/collect` exige login. Aceita corpo de até 64 KB e 100 eventos, e
responde 202. Eventos inválidos são descartados um a um.

## Arquivos

- `http.go`: validação na borda (ids por regex, módulo/filtro).
- `service.go`: percentis, ordenação, regras de produção e fila.
- `compare.go`: diff entre execuções; métrica maior = pior. Regressão exige mais de
  20% de variação e delta mínimo por métrica.
- `store_health.go` / `store_health_panel.go`, `service_health.go`, `http_health.go`: saúde,
  segurança, sistema e alertas. `buildHealth` e as regras são funções puras (testadas sem
  banco); "unknown" = sem dado, nunca "ok". Segurança fica `warn` enquanto houver check
  `not_tested` ("N de M ataques testados").
- `store_deploys.go` / `service_deploys.go`: histórico de deploys (gravado por `scripts/deploy`,
  ver `deploy-record.mjs`). Veredito, estatísticas, `deployArea` e `deployIssue` são puros
  (testados). Área `deploy`: sem registro = unknown; último ok = ok; lento = warn; falhou =
  critical nas primeiras 24 h (depois warn) e issue high (falhou) ou medium (lento).
- `alerts.go` (laço e sincronização com `obs.alerts`), `alerts_rules.go` + `alerts_rules_extra.go` (regras puras da
  tabela do SPEC), `alerts_notify.go` (anti-spam e texto do e-mail).
- `alerts_rules_ai.go`: `ai_down` (IA fora do ar fora do omnichannel), um alerta por fonte de
  `platform/aihealth`. `AlertMetrics` lê `aihealth.Snapshot` direto (contadores em memória +
  sondas SQL registradas por finance e customerintelligence); erro de sonda descarta a rodada.
- `service_integrations.go` / `store_integrations.go`: aba Integrações.
- `store.go` / `store_runs.go`: SQL somente no schema `obs`, sempre com
  `WithoutTracing`.

O worker que consome `obs.run_requests` roda no host (`npm run obs:worker`), não na
API: o runner precisa do Chrome e do repositório.

## Motor de alertas

Goroutine iniciada em `platform/app` só com `OBSERVABILITY_ENABLED` ligado e
`OBS_ALERTS_ENABLED` (padrão true). Primeira rodada 30 s após o boot, depois a cada
`OBS_ALERT_INTERVAL` (60s); cada rodada tem timeout de 30 s e `recover`. Se qualquer
consulta de métrica falha, a rodada é descartada (nada é resolvido com dado parcial).
Um alerta aberto por fingerprint (`regra` ou `regra:alvo`); condição que some resolve o
alerta. Estado de notificação interno fica em `detail._notify` (omitido da API).

Notificação por e-mail (um e-mail agrupado por rodada): ao abrir, ao subir de severidade
(comparada com a severidade já notificada), a cada `OBS_ALERT_RENOTIFY_MINUTES` (60) e ao
resolver (só se o alerta chegou a ser notificado). Falha de envio: `last_notify_error` e
nova tentativa só após 5 min. Sem SMTP ou sem destinatários: avalia e grava, não envia e
marca `last_notify_error = "email nao configurado"`. O corpo só tem ids, rotas e contagens.
Desde 2026-12-21 a política acima é filtrada por `minSeverity` e pela reincidência (seção abaixo).

| env                          | padrão | uso                                                                |
| ---------------------------- | ------ | ------------------------------------------------------------------ |
| `OBS_ALERT_EMAILS`           | vazio  | destinatários, separados por vírgula (a API só devolve a contagem) |
| `OBS_ALERT_RENOTIFY_MINUTES` | 60     | intervalo mínimo de re-notificação                                 |
| `OBS_ALERT_INTERVAL`         | 60s    | período do avaliador                                               |
| `OBS_ALERTS_ENABLED`         | true   | liga o laço                                                        |

SMTP: mesmos `SMTP_*` do auth, via `platform/mailer`. Link do e-mail: `WEB_APP_URL` +
`/manage/observabilidade`.

Limites conhecidos: assume uma única réplica da API (várias réplicas duplicariam e-mails);
`api_5xx_rate`, `route_errors` e `slow_route` leem `obs.http_requests`, que respeita
`OBS_SAMPLE_RATE` (5xx, 400, 422 e lentas sempre gravam; com taxa < 1 o total de requisições é
subestimado e as taxas de 5xx e de 400/422, superestimadas).
`contract_errors`, `route_4xx_spike` e `deploy_regression` (`alerts_rules_contract.go`) pegam
recurso quebrado que não derruba a API: em 2026-11-27 o save de roteiros devolveu 400
`invalid_body` a todo "+ Linha" e só o cliente percebeu. `deploy_regression` lê `obs.deploys`
(gravado pelo `run-deploy`) e compara erros por rota antes e depois do último deploy.
`container_down` usa `ShouldBeUp`; jobs sem policy e saídas limpas não geram alerta.

## E-mails legíveis, reincidência e contas (2026-12-21; migration 0351)

- E-mails em HTML + texto (`platform/emailview`, `mailer.SendHTML`, multipart/alternative).
  Texto em linguagem simples por regra em `alerts_copy.go` (o que aconteceu, o que muda
  para quem usa, o que fazer); a parte técnica fica recolhida no fim.
- `alerts.minSeverity` (padrão `high`): abaixo disso não há e-mail na hora, só no semanal.
- "Voltou ao normal" só sai para alerta que já recebeu e-mail (e com `email.includeResolved`).
  O que abre e resolve sem aviso aparece só no resumo semanal.
- `alerts.recurring` (`enabled`, `perDay` 3, `perWeek` 5): o mesmo fingerprint reaberto N vezes
  em 24 h ou M vezes em 7 dias gera um e-mail "Se repete" (`alerts_recurring.go`), no máximo um
  a cada 7 dias por fingerprint (`obs.alert_recurrences`). Depois disso, aberturas não críticas do
  mesmo alerta não mandam e-mail (crônico); piora de severidade ainda avisa.
- Semanal ligado por padrão (`weeklyReport.enabled=true` quando não gravado). Em HTML: pedem
  atenção, urgentes da semana, resolveram sozinhos, contas a pagar (Finance, via
  `WithBills`/`FinanceBills`, só contas cujos destinatários incluem os do semanal) e a parte técnica.
- Previews (`/settings/email/preview`, `/reports/weekly/preview`) devolvem também `html`.
- `slow_route` ignora respostas 206 (vídeo tocando) e corpos acima de 1 MB: o tempo ali é o da
  internet de quem baixa. Em 2026-12-21 o `GET /uploads/` "lento" eram vídeos parando em 30 s
  pelo WriteTimeout global; a rota agora tem prazo próprio de 10 min (`uploads_handler.go`).
- `job_dead` em `messaging.customer_data_outbox` tem texto próprio (contatos que não chegaram
  à base de clientes; as mensagens chegam no inbox).
- `Alerts.AdminRecipients` expõe os destinatários dos alertas; o Finance os usa nos lembretes
  das contas fixas marcadas como infraestrutura.

## Configurações pelo painel (2.1 a 2.3; migration 0333)

O contrato dos três documentos editáveis tem exemplo compartilhado em `testdata/settings_contract.json`: o teste Go valida a decodificação e as regras, e o teste dos tipos no web confere as chaves, inclusive as aninhadas. Isso não substitui uma jornada de salvamento ponta a ponta.

`obs.settings (key, value jsonb, updated_by, updated_at)`: chaves `alerts`, `email`,
`weeklyReport` (editáveis) e `weeklyReport.state` (interna). As variáveis `OBS_ALERT_*` valem só
quando a chave não existe ou os destinatários estão vazios. Contratos em `observability/SPEC.md`.

`vpsReports` tambem e editavel por GET/PUT `/settings` (mesmo gate platform_admin):
`enabled`, `morning`, `evening`, `timezone`, `weeklyEnabled`, `weekday` (domingo=0),
`weeklyTime`, `recipients`. Validacao em `settings_vps.go`: HH:MM, manha antes da noite,
dia 0..6, fuso IANA e e-mails. Inicial: 07:00/22:00 em Aracaju (`America/Maceio`),
semanal segunda 08:00. O supervisor do host le somente essa chave, mantem cache valido
quando o banco cai e executa os envios; esta API apenas configura. Sem mudanca de schema
nem credenciais. Independente do semanal de performance ja existente.

| rota                                                  | uso                                                                               |
| ----------------------------------------------------- | --------------------------------------------------------------------------------- |
| `GET /settings`                                       | valores efetivos (banco sobre o padrão), `rulesCatalog`, `channel`, `weeklyState` |
| `PUT /settings/{key}` (`alerts\|email\|weeklyReport`) | valida, grava e devolve o GET; 400 `invalid_settings` com `details.fields`        |
| `POST /settings/email/preview`                        | `{subject,text}` do layout proposto com alertas de exemplo (não grava)            |
| `GET /reports/weekly/preview`                         | `{subject,text}` do relatório com os dados de agora                               |
| `POST /reports/weekly/send`                           | envia agora (204; 409 `alerts_not_configured`; 502)                               |

Arquivos: `settings.go` (tipos, validação, silêncio), `settings_rules.go` (catálogo de 29 regras e aplicação por regra),
`settings_provider.go` (cache de 60 s, `Invalidate` após PUT, valor gravado inválido = padrão da
chave), `store_settings.go`, `service_settings.go`, `http_settings.go` (rotas em
`registerSettingsRoutes`), `alerts_email.go` (layout e prévia), `report_weekly.go` +
`store_report.go` + `alerts_weekly.go` (relatório). `evaluateRulesWith` aplica limites e
liga/desliga; `evaluateRules` continua sendo o padrão do código. As consultas `routeErrors` e
`slowRoutes` não filtram mais pelo limite em SQL (o filtro é em Go, para limites abaixo do padrão
funcionarem). Assume uma réplica da API (como o resto do motor). `time/tzdata` é embutido.

## Reconhecer e silenciar (migration 0332)

`obs.alerts` ganhou `acknowledged_at/by` e `silenced_until/by` (nome = `core.users.display_name`
no momento da ação; reserva: nome do token). Só alertas abertos aceitam as ações.
Regras em `notifyReason` (`alerts_notify.go`, testadas em `alerts_controls_test.go`):

- silenciado (`silenced_until` no futuro): nenhum e-mail, nem escalada nem resolução
  (`notifyResolved`); ao vencer, volta ao fluxo normal;
- reconhecido: sem renotificação e sem aviso de abertura pendente; subida de severidade
  ainda avisa; a resolução continua avisando;
- alerta que resolve e reabre é outro registro, então avisa normalmente.
  `http_alert_controls.go` valida o id (`^[1-9][0-9]{0,17}$`) e as horas; ações em
  `store_alert_controls.go` (SQL só em obs, nome via `core.users`, leitura de nome só do
  próprio usuário logado).

## Regras de TLS e panic (`alerts_rules_extra.go`)

- `tls_expiring` (alvo = host; área `containers`): lê `metrics.tls` da última amostra
  `source='agent'` de forma tolerante (`parseTLS`: ausente, tipo trocado ou item inválido =
  sem condição). Usa `expiresAt` quando existe (o cache do agente envelhece), senão
  `daysLeft`. `<= 14` dias high, `<= 3` ou vencido critical. `error` não vazio por 2
  checagens (>= 6 h de amostras com erro na janela de 13 h, `latestTLS`) = medium.
- `panic_detected` (área `api`): soma `metrics.panics.delta` das amostras `source='api'`
  dos últimos 15 min (o alerta fecha sozinho depois); high, com `panicsRecent` e `panicsTotal`.

## Ajustes de alertas (containers, pool, tráfego real)

- `container_down`: restart_policy always|unless-stopped|on-failure em restarting/dead, exited com exit_code não zero, ou health unhealthy. Exited com erro não comprova parada manual: o Tavola ficou em exited/255 por rede removida. Parada forçada também pode gerar alerta; a regra apenas avisa, não recupera. Saída limpa, policy `no`/vazia e created ficam fora. `latestContainers` traz `restart_policy`/`exit_code` e só considera amostras dos últimos 10 min. O supervisor separado em `scripts/monitoring` usa eventos/manutenção para autorizar recuperação; não depende desta API nem de seu banco.
- `pool_saturation`: utilização >= 0.9 (3 amostras), canceledAcquireDelta > 0 (2) ou espera média > 50 ms por acquire (3). `emptyAcquireDelta` não é sinal de saturação.
- Consultas de erros/alertas em `obs.http_requests` filtram `source = 'live'`. O agregado `obs.http_route_hourly` não tem coluna source e inclui o tráfego do runner (usado só em latência/painéis, não em alertas).

## Omnichannel (2026-12-09)

- `alerts_rules_omnichannel.go`: 7 regras `omni_*` (área `omnichannel`) lidas só das amostras
  `source='omnichannel'` (nenhuma consulta ao `messaging.*` no motor de alertas). Amostra com mais de
  5 min não alimenta regra; coletor que nunca rodou não alerta (deploy anterior ao coletor).
- API oficial (2026-12-10): `omniCloudRules` lê `cloud` da amostra (`omnichannel/health_cloud.go`):
  `omni_cloud_token_invalid` (erro 190 na última hora), `omni_cloud_number_restricted`
  (368/131031/131048), `omni_cloud_send_failures` (>= 5 envios Meta com falha/h, configurável) e
  `omni_cloud_templates_rejected`. Sem número na Meta, nenhuma dispara.
- Por número (`omniCloudNumberRules`, 2026-12-10, alvo = instância):
  - `omni_cloud_quality_low`: qualidade YELLOW (medium) ou RED (high), com a qualidade anterior
    no texto.
  - `omni_cloud_number_offline` (high): status do número fora de CONNECTED, ou verificação
    falhando há 30 min ou mais. A dica cita o token para o erro 190.
  - `omni_cloud_webhook_silent` (high): envios sem nenhum webhook de volta. As guardas contra
    falso positivo ficam no `HealthSnapshot`: 3 ou mais envios, pelo menos 10 min de espera e
    exclusão dos envios anteriores à troca de provider.
  - Dedupe: uma instância que já está em `number_offline` não gera também o alerta genérico de
    WhatsApp desconectado.
  - Testado em `TestOmnichannelCloudNumberRules`.
- Total: 37 regras no omnichannel; 39 no catálogo com as de infraestrutura abaixo.

## Infraestrutura fora do omnichannel (2026-12-12)

Caso real: a WAHA ficou na imagem de julho, a WhatsApp recusou o cliente e o robô da
Automação parou. O container seguia "healthy", porque o healthcheck só testa o HTTP, e nada
avisou.

- `image_drift` (containers, medium, padrão 15 min): o agente compara a imagem de cada container
  com o `image:` do compose dele e grava `metrics.imageDrift` na amostra `agent`. O alerta só
  abre depois do limite, para não acusar um deploy em andamento. Conferido contra os 14
  containers reais da VPS: nenhum falso positivo, e acusa a WAHA no estado antigo.
- `automation_whatsapp_down` (automation, padrão 5 min): lê a amostra `source='automation'`
  (migration 0345, coletor `platform/app/automation_health.go`).
  - Robô ligado e sessão fora de WORKING: high.
  - Robô desligado: só alerta com FAILED ou WAHA inacessível (medium). Sessão parada ou
    esperando QR com o robô desligado é escolha do usuário.
  - A dica diferencia "Client outdated" (atualizar a imagem) de QR expirado.
- `store_infra.go` lê só amostras de até 5 min. Regras em `alerts_rules_infra.go`, testes em
  `alerts_rules_infra_test.go`.
- `http_omnichannel.go`: `GET /omnichannel` da aba do painel. Lê `core.users`/`core.accounts` e o
  nome do número em `messaging.whatsapp_instances` só para exibir (somente leitura, platform_admin).
- Quem grava a amostra é o coletor em `platform/app/omnichannel_health.go` (retrato vindo de
  `omnichannel.Service.HealthSnapshot` + `realtime.Service.OmnichannelRealtimeStats`). Formato em
  `observability/SPEC.md`; desenho em `docs/omnichannel/REALTIME_POR_USUARIO.md`.
