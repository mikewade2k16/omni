# Observabilidade — backlog e estado (fonte única)

Leia este arquivo antes de mexer em qualquer parte da observabilidade. Ao terminar uma
task: marque `[x]`, escreva a data, o commit e uma linha do que foi feito. Ao começar:
marque `[~]` com a data, para outro agente não pegar a mesma task.

Mapa do módulo:

| parte                                                    | onde                                                                                  | doc        |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------- | ---------- |
| contratos (endpoints, tabelas, regras)                   | `observability/SPEC.md`                                                               | —          |
| como rodar, flags, segurança do runner                   | `observability/README.md`                                                             | —          |
| instrumentação da API (coletor, tracer, presença)        | `back/internal/platform/observability/`                                               | `AGENT.md` |
| painel e alertas (endpoints `/v1/admin/observability/*`) | `back/internal/modules/observability/`                                                | `AGENT.md` |
| agente de containers e disco                             | `back/internal/obsagent/`, `back/cmd/obs-agent/`                                      | `AGENT.md` |
| runner, inventário, catálogo de segurança                | `observability/runner/`, `observability/scripts/`, `observability/config/`            | README     |
| página                                                   | `web/app/pages/manage/observabilidade.vue`, `web/app/components/admin/observability/` | —          |
| auditoria e Top 10                                       | `observability/reports/AUDITORIA.md`                                                  | —          |

Regras de trabalho (aprendidas em 2026-11-23):

- **Builds Go descartáveis:** `--cpus=2 --cpu-shares=256 -v omni_gocache:/root/.cache/go-build`,
  imagem `golang:1.26.11-bookworm`, com no máximo 2 agentes compilando ao mesmo tempo.
  Com 8 em paralelo, o Mac chegou a carga 350 e travou.
- **Banco local:** é cópia de produção. O runner não faz escrita nele.
- **Commit, push e deploy:** só com pedido explícito do usuário.
- **Credenciais de teste:** ficam em `observability/.env.local`, fora do Git
  (ADMIN, CONSULTANT, TENANT_A, TENANT_B; contas locais "OBS Teste A/B").
- **E-mail local:** vai para o Mailpit (http://localhost:8025).
- **E-mail em produção:** sai pelo Gmail, com SMTP no `.env.production` da VPS.

## Recuperacao de containers e uptime (2026-12-03)

- [~] Publico online por projeto (2026-12-03): Omni deduplicado por usuario e
      sessoes dos cardapios na janela de 90 s; medicao propria da Crow preparada
      no repo crow-php, com proxy e token somente no servidor. Migration 0335,
      registro da fonte e aplicacao local PENDENTES: Docker retornou filesystem
      read-only e depois ficou indisponivel. Nao afirmar ativacao nem medicao real
      antes de recuperar ambiente, aplicar e validar; nao apagar volumes/credenciais.

- [x] Ajuste local (2026-12-03), sem commit: resumo com graficos reais de uso/5xx
      e p95 horario, disco e memoria por container; sinais compactos e acoes sugeridas
      a partir das evidencias. Comparacao somente de janelas completas; sem metricas
      inventadas de disponibilidade ou visitantes. Consulta SQL agregada com cache.

- [x] Implementacao local (2026-12-03), sem commit: entrada orientada a status/acao,
      com quatro cards e cinco problemas no maximo. Ferramentas antigas preservadas
      em rota de diagnostico; configuracoes em rota propria. Projecao do host e
      endpoint minimo `/status`, com frescor por fonte e ausencia de dados explicita.
      Fundamentacao: Google SRE (dashboards respondem perguntas do servico) e NN/g
      (progressive disclosure). Validacao visual pendente de autorizacao.

- [x] Implementacao local, sem commit: corrigida a suposicao de que exited com
      always/unless-stopped prova parada manual; exit nao zero agora alerta
      (regressao Tavola/255). Testes do modulo Go passando.
- [x] Supervisor separado no host: eventos/manutencao, limites por container,
      fila persistida de avisos e HTTPS dos dominios publicados no Caddy.
      Runbook e testes em `scripts/monitoring/README.md`.
- [ ] Instalar na VPS, validar inventario/canais e habilitar recuperacao apos
      aprovacao especifica. Nao confundir implementacao local com cobertura ativa.
- [x] Implementacao local (2026-12-03), sem commit: historico SQLite no host e
      resumos manha/noite + semanal com disponibilidade amostrada, lacunas, incidentes,
      evidencias e requisicoes por dominio. Logs agregados Caddy sem IP/URI/headers,
      excluindo sondas; horarios/canais e ativacao ainda pendentes. Nao substitui o
      relatorio semanal de performance que ja existe dentro da API.
- [x] Ajuste local (2026-12-03), sem commit: horarios 7h/22h em Aracaju e configuracao
      persistida pelo painel em `vpsReports`; dia/hora semanal, fuso, ativacao e destinatarios.
      Host sincroniza somente essa chave e usa ultimo cache valido em falha do banco.

## Feito

- [x] **F0–F5 (2026-11-23):** inventário, auditoria, instrumentação, runner, painel e
      primeira execução. Commits 9912e3d..84928d9.
- [x] **F6 saúde do sistema (2026-11-23, 6d2619a):**
  - coletor de runtime, pool, Postgres e filas;
  - `obs-agent` (containers e disco);
  - alertas por e-mail com 17 regras;
  - presença de usuários;
  - abas Saúde, Sistema, Segurança, Alertas e Deploys;
  - catálogo de 81 ataques, com 22 automatizados;
  - histórico de deploys.
- [x] **F7 correções críticas e altas (2026-11-24, 3da9607):**
  - XSS dos comentários;
  - limite de login e rate limit por usuário;
  - `/uploads` sem listagem;
  - 404 para conta alheia;
  - desligamento gracioso;
  - 500→400 em 5 endpoints;
  - snapshot de 2,5 s para 0,3 s;
  - Go e npm sem vulnerabilidades altas ou críticas.
- [x] _\*Variáveis OBS_* na API e Mailpit local (2026-11-24, 626efd9)._*
- [x] **Produção (2026-11-24):**
  - deploy feito;
  - SMTP do Gmail e `OBS_ALERT_EMAILS` configurados na VPS;
  - e-mail de teste entregue.
- [x] **Contas de teste locais e isolamento entre contas (2026-11-24):** 6 trocas de
      conta, nenhum vazamento.
- [x] **Regressão funcional (2026-11-27):** depois do 400 nos roteiros que só o cliente notou:
  - regras `contract_errors` (alta), `route_4xx_spike` e `deploy_regression` (alta);
  - 400 e 422 sempre gravados em `obs.http_requests`, mesmo com amostragem;
  - piso de +300 no `goroutine_growth`;
  - contrato do save de roteiros com JSON de exemplo compartilhado
    (`back/internal/modules/tools/testdata/script_draft.json`), testado no Go e no vitest.

Etapas 1 e 2 commitadas em 2026-11-24, ainda sem push nem deploy. O próximo deploy aplica as migrations 0332 e 0333 e fecha os 6 alertas falsos de container em produção.

## Decisão: IA fora do ar avisa em minutos, não em janela (2026-12-09)

Decidido pelo responsável: **15 min sem resposta é tempo demais** para IA de atendimento. Regra
para todo alerta de "IA fora do ar", em qualquer módulo:

- Sinal = **falhas seguidas desde a última resposta ok** (padrão 2; ajustável no painel), não
  "N falhas numa janela de X min". Uma falha isolada não alerta (soluço do provider).
- Resolve sozinho na primeira resposta ok.
- Tempo até o e-mail: até ~2 min (amostra de 60 s + avaliação de 60 s). Se precisar de segundos,
  o caminho é o próprio pipeline da IA avisar no momento da falha, sem esperar o ciclo.
- Limitação conhecida: sem tentativa (ninguém escrevendo) não há como detectar a queda.
- Implementado no omnichannel: `omni_ai_down` (`alerts_rules_omnichannel.go`, campo
  `consecutiveErrors` da amostra `source='omnichannel'`).

### [x] Feito (2026-12-09): alerta de IA fora do ar em todos os módulos de IA

Regra genérica `ai_down` (alvo = fonte, fingerprint `ai_down:<fonte>`, crítica, área `api`,
limite padrão 2 no catálogo, `alerts_rules_ai.go`). Os dados vêm de `platform/aihealth`, lido
direto pelo `AlertMetrics` a cada rodada (mesmo processo da API; sem amostra intermediária, aviso
em até ~1 min). Só a última hora conta; a primeira resposta ok zera a sequência.

| fonte | uso | como mede |
| ----- | --- | --------- |
| `calendar_chat` | Crow Assistant / chat do calendário (n8n `calendar-chat`) | memória: `postChatAsk`; `aiError` do n8n, HTTP não 2xx, JSON inválido e timeout = falha |
| `calendar_transcribe` | ditado do chat (n8n `calendar-transcribe`) | memória: `postTranscription` |
| `calendar_plan` | plano mensal de conteúdo (n8n + callback) | memória: falha do dispatch = falha; callback `done` = ok, `error` = falha |
| `queue_transcription` | Whisper das gravações de atendimento (final e quase ao vivo) | memória: cada tentativa no `WhisperClient` |
| `queue_analysis` | resumo/análise do atendimento (n8n) | memória: `N8nAnalyzer.Analyze`, depois das pré-condições de configuração |
| `automation_omni_chat` | Omni Chat da operação (n8n `omni-chat`) | memória: `N8NClient.Ask` |
| `finance_plus` | Finance Plus (explicação e conversa) | SQL: `finance.plus_llm_runs`, falha = `provider_unavailable`/`invalid_response`, ok = `completed`/`insufficient_evidence` |
| `intelligence_runtime` | runtime do customer intelligence | SQL: `intelligence.runtime_runs`, falha = `error_code` `provider_unavailable`/`deadline_exceeded`/`schema_violation`, ok = `succeeded` |

Migration 0339: índices parciais por `completed_at` nas duas tabelas (as consultas são globais).
Cancelamento do chamador não conta. Contador em memória zera em reinício da API.

Não cobertos (sem sinal no Go): o robô de WhatsApp do `automation` (o LLM roda dentro do
workflow n8n; o Go só serve `runtime-config`) e a análise de mídia do omnichannel
(`messaging.media_analyses`, módulo com regra própria). Cobrir exigiria o workflow avisar a API,
o que muda o n8n (fora do escopo).

## Backlog — do mais rápido ao mais complexo

Estimativa entre colchetes: P = até 1 h, M = meio dia, G = 1 a 2 dias, GG = vários dias.

### Etapa 1 — rápidas (P)

- [x] **1.1 Regra `container_down` sem falso alarme** (2026-11-24, ddd0c58) (código pronto e testado, sem
      commit em 2026-11-24). Parada manual de container `always`/`unless-stopped` não
      alerta. Falta commit e deploy; em produção ainda há 6 alertas falsos abertos.
- [x] **1.2 Sincronizar o catálogo de segurança em produção.** (2026-11-24) 81 checagens e 32 achados gravados por túnel SSH; o sync lê o status da AUDITORIA (corrigido → fixed, sem sobrescrever edição manual). Hoje a área aparece
      como "desconhecida". Rodar `obs:security --sync` com `OBS_DATABASE_URL` da produção
      por túnel SSH, só upsert de catálogo e achados.
- [x] **1.3 Reconhecer e silenciar alertas.** (2026-11-24, df45e83) Migration 0332 (4 colunas em `obs.alerts`), endpoints `ack`/`silence`/`unsilence`, motor respeita ack e silêncio, botões na aba Alertas e selo na Saúde; falta aplicar a 0332 e deploy. Original: Botões na aba Alertas: "reconhecer"
      (para de reavisar) e "silenciar por X h", com quem fez e quando. Precisa de uma
      coluna nova em `obs.alerts`.
- [x] **1.4 Monitor externo de uptime.** (2026-11-24, df45e83) `.github/workflows/uptime.yml`: cron de 5 min, `/healthz` e home com retry; falha abre/comenta issue `uptime`, volta fecha. Original: Workflow agendado no GitHub Actions (a cada
      5 min) que chama `/healthz` e a home, e abre uma issue ou manda e-mail se falhar.
      Cobre o caso de a VPS inteira cair junto com o próprio monitor.
- [x] **1.5 Vencimento de TLS e domínios.** (2026-11-24, df45e83) Coleta + regra: obs-agent lê o certificado de `OBS_AGENT_TLS_HOSTS` a cada 6 h (`tls` na amostra agent); regra `tls_expiring` no módulo observability. Original: O agente lê a validade dos certificados
      dos domínios do Caddy; alerta com 14 dias de antecedência.
- [x] **1.6 Aba Integrações.** (2026-11-24, df45e83) `GET /integrations` (p95 por `percentile_cont`, por integração de `obs.external_calls`) e aba "Integrações" no painel. Original: Os dados já estão em `obs.external_calls`: mostrar
      tempo, erro e volume por host externo (Meta, Google, IA, WhatsApp, R2).
- [x] **1.7 Métrica de panic.** (2026-11-24, df45e83) Coleta + regra: `platform/panics` conta panics recuperados (HTTP, background, jobs); amostra `api` ganha `panics {total, delta}`; regra `panic_detected` no módulo observability. Original: Contar os panics (API e workers) em
      `obs.system_samples` e criar a regra de alerta `panic_detected`.

### Etapa 2 — governança pelo painel (M)

- [x] **2.1 Configuração dos alertas no banco** (2026-11-24, 779a526): `obs.settings` +
      `GET /settings`, `PUT /settings/{key}`; o motor relê a cada 60 s (destinatários, reaviso,
      horário de silêncio, liga/desliga, severidade e limite de 19 regras); aba Alertas > Configurações. Original: tabela `obs.settings`. Editável na
      aba Alertas:
  - destinatários;
  - liga e desliga e limite de cada regra;
  - frequência de reaviso;
  - horário de silêncio.

  As variáveis de ambiente passam a ser só o valor inicial.

- [x] **2.2 Layout e conteúdo do e-mail** (2026-11-24, 779a526): chave `email` (prefixo, agrupar, seções, resolvidos, rodapé) aplicada ao montar o e-mail; `POST /settings/email/preview`. Original: Assunto, quais seções entram e se agrupa
      os alertas da rodada; pré-visualização no painel.
- [x] **2.3 Relatório semanal por e-mail** (2026-11-24, 779a526): chave `weeklyReport` + estado; envio no dia/hora, uma vez por semana; `GET /reports/weekly/preview`, `POST /reports/weekly/send`. Original: O que piorou, o que melhorou, alertas da
      semana, achados abertos e deploys.
- [x] **2.4 Achados como fila de trabalho.** (2026-11-24, 779a526) Status, responsável e prazo editáveis no
      painel (aba Segurança). (2026-11-24: `PATCH /findings/{id}`, edição inline, filtros e vencidos.)

### Etapa 3 — banco (M a G)

- [ ] **3.1 Crescimento e manutenção.** Tamanho por tabela e índice ao longo do tempo,
      tuplas mortas (bloat), último vacuum e autovacuum e tabelas nunca analisadas.
      Coletor de hora em hora.
- [ ] **3.2 Priorizar os índices de FK.** Cruzar as 428 FKs sem índice com as consultas
      lentas e as mais frequentes, e sugerir só as que pesam.
- [ ] **3.3 EXPLAIN automático das consultas lentas.** Para cada fingerprint lento,
      guardar o plano (sem ANALYZE em produção) e uma recomendação de índice ou reescrita.
- [ ] **3.4 `pg_stat_statements`.** Precisa de `shared_preload_libraries` e de
      reiniciar o Postgres de produção, com janela combinada. Dá visão do banco inteiro
      (workers, n8n, scripts).
- [ ] **3.5 Ganho medido de cada otimização.** Comparar o mesmo fingerprint antes e
      depois de um deploy.
- [ ] **3.6 Backup verificado.** Restaurar o backup diário num container descartável e
      conferir contagens. Alertar se falhar.

### Etapa 4 — testes automáticos e agendamento (G a GG)

- [ ] **4.1 Agendamento pelo painel.** Por exemplo: saúde a cada 1 h, segurança toda
      noite e API e páginas uma vez por dia. Os horários ficam em `obs.settings`.
- [ ] **4.2 Runner no servidor.** Container `obs-runner`, com Node e Chrome headless,
      que consome `obs.run_requests`. Assim o botão "rodar agora" funciona sem o Mac.
- [ ] **4.3 Execução acompanhada em tempo real** no painel, com progresso por fase.
- [ ] **4.4 Banco de teste isolado.** Postgres descartável com seed, para os testes
      de escrita (526 rotas) e de carga.
- [ ] **4.5 Bloquear deploy em regressão.** Rodar o runner no CI ou no preflight do
      deploy e barrar em caso de regressão de latência ou de autorização.

### Etapa 5 — back (M a G)

- [ ] **5.1 pprof sob demanda.** Perfil de CPU e memória de 30 s pelo painel, só
      `platform_admin`, com top de funções.
- [ ] **5.2 Custo de IA.** Tokens e valor por conta, por recurso e por modelo.
- [ ] **5.3 Vazamento de goroutine.** Tendência e alerta de crescimento contínuo.
      (2026-11-27: a regra exige também +300 goroutines, pois 46 -> 75 com websockets
      gerava falso alarme.)
- [ ] **5.4 Carga real** nas rotas críticas, com limite de aceitação (precisa da 4.4).
- [ ] **5.5 Goroutines sem desligamento gracioso:** calendar, storage, cardápio,
      realtime, bi e site.

### Etapa 6 — front (M a G)

- [ ] **6.1 Medir no build de produção.** Rodar a fase de páginas contra produção (só
      leitura) ou contra um build local; confirmar `/tasks`.
- [ ] **6.2 Uso por funcionalidade.** Eventos de uso (tela, ação, conta) e ranking do
      que é usado e do que não é.
- [~] **6.3 Jornadas automáticas.** (2026-11-30: contrato compartilhado das configurações de observabilidade adicionado; falta validar Go com Docker disponível. Fase opt-in `journeys` implementada para API de roteiros (criar, linha, cliente, releitura e limpeza), com 5 testes unitários aprovados; execução integrada e jornadas pela UI dependem da 4.4; demais saves ainda precisam ser inventariados e cobertos.) Login, criar task, emitir nota e cardápio, com
  passo a passo e verificação. Incluir roteiros: criar, "+ Linha", marcar cliente.
  Estender o contrato por JSON de exemplo (como `tools/testdata/script_draft.json`)
  aos outros saves que mandam o documento inteiro.
- [ ] **6.4 Erros de JS com stack legível.** Source maps privados no deploy.
- [ ] **6.5 Tamanho do bundle por página**, com alerta quando crescer.
- [ ] **6.6 Configuração de layout do painel.** Quais cards e seções aparecem na
      aba Saúde.

### Etapa 7 — infra (M a G)

- [ ] **7.1 CPU, memória e load da VPS inteira**, não só dos containers.
- [ ] **7.2 Tendência de disco.** Estimar "enche em X dias" e alertar.
- [ ] **7.3 Logs centralizados e pesquisáveis** pelo painel (por correlation ID).
- [~] **7.4 Alerta de deploy que piorou.** (2026-11-27) Erros feitos: regra `deploy_regression`
  (5xx + 400/422 por rota, 15 min após o deploy contra os 30 min antes). Falta o p95.
- [ ] **7.5 Rollback com um clique** (pelo painel ou por comando).
- [ ] **7.6 DNS:** nameservers ainda na HostGator, com prazo até 2026-12-19.

### Etapa 8 — segurança (G a GG)

- [ ] **8.1 Cookie de sessão HttpOnly com CSRF** (M-08). É a maior correção pendente.
- [ ] **8.2 Detecção de ataque em produção:** muitos 401/403 por IP, varredura de
      rotas e login de origem incomum, com alerta.
- [ ] **8.3 Trilha de auditoria:** quem mudou permissão, apagou ou exportou;
      consultável no painel.
- [ ] **8.4 Anexos de feedback autenticados** (A-02 parcial).
- [ ] **8.5 500→400 nos outros 12 endpoints** listados na fase 7 (stores, planning,
      operationgoals, users, reports, entre outros).
- [ ] **8.6 Automatizar mais ataques do catálogo:** CSRF, IDOR em escrita (com a 4.4),
      SSRF, upload malicioso, webhooks sem assinatura e prompt injection.
- [ ] **8.7 Rotação e validade de segredos.** Inventário das chaves (APIs, tokens de
      integração, senha de app do Gmail) com data de rotação.
- [ ] **8.8 Bloqueio de login compartilhado e persistente.** Hoje fica em memória e
      zera quando a API reinicia.
- [ ] **8.9 WhatsApp como segundo canal de alerta.**

### 2026-12-21 — e-mails legíveis

- [x] E-mails de alerta e semanal em HTML com linguagem simples; "voltou ao normal" só para
      o que já foi avisado; `minSeverity` (alto); reincidência 3 em 24 h ou 5 em 7 dias
      (migration 0351); semanal ligado por padrão; contas do Finance no semanal.
