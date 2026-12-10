# Supervisor de disponibilidade da VPS

Estado: implementado localmente; **instalacao/ativacao na VPS pendente**.
O motor de alertas do Omni continua funcionando. Este supervisor e separado no host,
independente da API, do banco e do n8n para observar, recuperar e avisar.
Nao reinicia a VPS nem o daemon Docker, nao faz build/pull/migration, nao remove volumes.

## Cobertura e limites

- Consulta todos os containers e alerta servicos persistentes parados, mortos,
  unhealthy e em restart-loop. Jobs sem politica de restart nao geram falso alarme.
- Recupera **somente** nomes de `recover` na configuracao local do host. A amostra
  lista os servicos conhecidos; conferir os nomes reais antes de instalar.
- Tres observacoes de falha antes de agir; unhealthy tem carencia de 120 s apos
  o start. Inicia apenas o ID afetado ou reinicia apenas ele quando unhealthy.
- No maximo tres tentativas por nome em uma hora, com cinco minutos entre tentativas.
  Orcamento e fila sobrevivem ao reinicio do supervisor e recriacao do container.
- A receita do Tavola recria **somente** `web`, sem dependencias/build/pull,
  pelo Compose existente, apenas para erro do engine de rede ausente e com labels
  de projeto/servico correspondentes. Outras falhas exigem revisao; nao tenta corrigir
  configuracao, senhas, dados ou redes por conta propria.
- Eventos `stop`, `kill`, `pause` e `destroy` bloqueiam a recuperacao. Um start
  observado devolve o container ao acompanhamento. Eventos nao identificam o autor:
  tambem podem vir de outra automacao. A classificacao e conservadora.
- Na primeira execucao, com lacuna maior que 120 s ou 256 eventos atingidos,
  containers ja parados **somente alertam**. Sem evidencia de queda, nao sao religados.
- Para manutencao/deploy, adicionar nomes a `maintenance` **antes** de parar.
  O arquivo e relido a cada ciclo. Remover apos concluir e iniciar de proposito.
  Nao existe operacao Docker atomica "restart se nao houve stop manual": revalidamos
  eventos/estado antes da acao, mas manutencao explicita e o bloqueio recomendado.
  Manutencao bloqueia recuperacao; a indisponibilidade dos sites continua visivel.
- Descobre todos os hosts HTTPS explicitos no Caddy, incluindo cardapios novos
  publicados. Wildcards exigem URLs explicitas em `sites`. A lista inicial tem
  Omni `/healthz`, Crow e os quatro dominios de cardapio conhecidos. Se a descoberta
  falhar, alerta e usa o ultimo inventario conhecido.
- Faz GET seguindo ate cinco redirects HTTPS, valida TLS e tem timeout de 8 s;
  aceita 2xx/3xx finais por padrao. URLs explicitas podem exigir 200 ou declarar
  codigos de paginas protegidas. 401/403 nao sao aceitos silenciosamente.
  HTTP 200 verifica disponibilidade, nao todas as jornadas. Falha HTTP so avisa,
  nao reinicia containers indiscriminadamente.
- HTTPS continua sendo checado mesmo se Docker falhar. Espera 30 s **apos** cada
  coleta; quatro sondas HTTPS em paralelo. A latencia inclui o tempo da coleta.

## Canais e persistencia

Ambiente (canais existentes, sem depender da API/n8n):

- `ALERT_NTFY_URL`;
- `ALERT_TELEGRAM_BOT_TOKEN` e `ALERT_TELEGRAM_CHAT_ID`;
- `SMTP_HOST`, `SMTP_PORT` (587/STARTTLS ou 465/TLS), `SMTP_USERNAME`,
  `SMTP_PASSWORD`, `SMTP_FROM_EMAIL`, `OBS_ALERT_EMAILS` (separados por virgula).

Configurar ao menos um canal independente. Reutilizar credenciais autorizadas,
sem altera-las, em `/etc/omni-monitoring/alerts.env` (root, 0600, sintaxe EnvironmentFile
do systemd). Nao versionar esse arquivo nem copiar todo o env da API.
Uma entrega aceita por pelo menos um canal retira o lote da fila; nao comprova leitura.
Falhas ficam na fila persistente e sao tentadas novamente. Mudancas geram aviso,
inclusive recuperacao; falha persistente reavisa a cada hora. Sem entrega confirmada,
nao ha cooldown que silencie a fila.

Estado em `/var/lib/omni-watchdog/state.json`: gravacao atomica, permissao restrita,
bloqueios manuais, tentativas, incidentes, inventario e fila (ate 1000). Fila cheia
interrompe recuperacoes. JSON corrompido falha fechado; nao apagar para resolver.
Journald registra diagnosticos sem env/segredos. Lock impede instancias concorrentes.
Acesso ao Docker equivale a root: scripts/config/receitas devem ser gravaveis so por root.

## Historico e relatorios (2026-12-03)

`history.sqlite3` no mesmo diretorio de estado e a fonte autoritativa dos relatorios
operacionais da VPS. Nao depende do PostgreSQL/da API do Omni e nao substitui seus
relatorios existentes de performance. SQLite/WAL, permissoes restritas e retencao de
90 dias para sondas, evidencias, eventos, contadores e relatorios enviados. Relatorios
pendentes sao preservados. Evidencias identicas de container sao amostradas a cada 5 min;
mudancas ficam registradas imediatamente. Incluir SQLite + WAL/SHM no plano de backup
com backup online SQLite, nunca copiar somente o arquivo principal enquanto estiver aberto.

`reports` no JSON configura `enabled`, `timezone`, `daily` (HH:MM), `weekly`
(`weekday`: segunda=0, domingo=6; `time`: HH:MM) e `access_log` (arquivo real no host).
Horarios diarios definidos pelo operador: **7h e 22h no horario de Aracaju (Sergipe)**,
representado por `America/Maceio` no banco de fusos. Semanal inicialmente segunda 8h.
Tudo configuravel em Observabilidade > Configuracoes > Disponibilidade da VPS e dos sites,
incluindo ativacao, horarios, dia semanal, fuso e destinatarios. Ainda nao ativado na VPS.

Fonte autoritativa: chave `vpsReports` em `obs.settings`, pelo GET/PUT existente restrito
a platform_admin. O host le **somente essa chave** via `psql` no container configurado em
`reports.settings_container`, no maximo uma vez por minuto. Sem consulta arbitraria,
sem copiar credenciais para o painel/host, sem endpoint publico para recuperar containers.
Em erro do banco, conserva a ultima configuracao valida no SQLite e avisa. Sem nenhuma
leitura autoritativa anterior, suspende somente relatorios ate conseguir sincronizar.
Ausencia confirmada da chave usa os mesmos valores iniciais do contrato Go/TS/host.
Quando `settings_container` esta presente, agendamentos locais sao apenas bootstrap;
configuracao salva no painel vence. O weekday do painel e domingo=0; o adaptador
converte para segunda=0 no agendador Python. Segredos/canais e permissao de recuperacao
continuam configuracoes protegidas de infraestrutura, nao editaveis neste formulario.

O resumo da manha cobre da noite anterior ate a manha; o noturno, da manha ate a noite.
O semanal cobre os sete dias anteriores ao fechamento. Cada relatorio guarda:

- status no fechamento e ultima confirmacao online por URL;
- tempo estimado online/offline e tempo sem medicao, cobertura e disponibilidade
  **somente sobre o tempo medido**, com lacunas explicitamente separadas;
- intervalos de falha, codigos HTTP e evidencias dos containers (OOM, rede ausente,
  parada solicitada ou causa nao determinada), sem inventar causalidade entre site e container;
- requisicoes HTTP por dominio, respostas 5xx e cobertura da leitura do log;
- texto, HTML com tabela para e-mail e dados estruturados na tabela `reports`.

Cada sonda vale ate a seguinte, por no maximo 90 s. O tempo entre amostras e uma estimativa,
nao prova de disponibilidade continua. Periodos sem coleta nao sao preenchidos como online
nem como offline. Incidentes em curso e recuperacoes automaticas tambem aparecem no historico.
O horario de fechamento usa o fuso configurado, independentemente do fuso do host.
Slots sao unicos no banco, com recuperacao de agendamentos das ultimas 24 h e retentativa de
envio apos 5 min. Falha apos entrega e antes do ACK pode duplicar mensagem (entrega ao menos
uma vez); nao prometemos entrega exatamente uma vez. Falha de relatorio nao desliga as sondas.

### Acessos com privacidade

O snippet `access_metrics` do Caddy grava apenas dados tecnicos agregaveis em
`/data/metrics/access.json`: remove request inteiro (IP, URI/query, cookies, headers),
headers da resposta e usuario; conserva host, status, timestamp e metricas tecnicas.
O GET do supervisor usa `Omni-VPS-Watchdog/1.0`, excluido pelo proxy. Outros bots e
assets contam como requisicoes; **nao sao visitantes unicos, sessoes ou pageviews**.
Headers/URLs privados nao entram no historico nem no relatorio.

O coletor usa inode/offset transacionais para nao recontar o mesmo arquivo e sinaliza
rotacao, truncamento, linha invalida, backlog ou arquivo ausente como cobertura parcial.
Os contadores sao agregados por minuto/host/status; nao guardamos o log bruto no SQLite.
Leitura completa do arquivo nao prova que o proxy esteve configurado para registrar
todo o periodo. Habilitar/validar o snippet antes de contar a cobertura como operacional.
Os logs do Caddy tem rotacao de 10 MiB, tres arquivos antigos, no maximo 72 h.
Conferir o mountpoint real do volume Caddy; o caminho da amostra pode variar por instalacao.
Sem log/configuracao/dados, o relatorio mostra indisponivel ou parcial, nunca inventa zero.

## Integracao com a entrada do painel

`watchdog_snapshot.py` publica `vpsRuntime` em `obs.settings` pelo mesmo container
configurado para ler horarios. E uma projecao para leitura, nao outra fonte de verdade:
historico continua no SQLite. Preserva a idade de cada sonda/scan de containers, inclui
pendencias de envio e ultima entrega aceita, sem env/headers/credenciais.
O payload usa parametro quoted do psql, nunca SQL concatenado com dados de dominio.
Falha de publicacao avisa e nao interrompe sondas/recuperacao locais. A entrada do painel
fica sem confirmacao quando a projecao ou uma observacao envelhece mais de 120 s.

Rotas: resumo `/manage/observabilidade`, detalhes `/manage/observabilidade-diagnostico`,
preferencias `/manage/observabilidade-configuracoes`. A API minima e GET `/status`,
restrita a platform_admin. As ferramentas antigas permanecem no diagnostico.

## Validacao local

```bash
python3 -m unittest discover -s scripts/monitoring -p 'test_*.py' -v
bash -n scripts/monitoring/check-vps.sh
npm run precommit:check
```

Os testes do supervisor nao usam rede, SMTP, Docker nem producao.
Integracao opcional de privacidade/contagem no Caddy local descartavel, sem portas publicadas:

```bash
WATCHDOG_CADDY_INTEGRATION=1 python3 -m unittest discover -s scripts/monitoring -p 'test_caddy_metrics.py' -v
```

## Instalacao — somente apos aprovacao especifica

1. Conferir containers/labels, Compose do Tavola, caminho do Caddy e dominios reais
   dos cardapios no banco/proxy. Adicionar URLs nao descobertas ou sob wildcard.
2. Conferir Python 3 (sqlite3 e zoneinfo), dados de fuso do sistema, curl e Docker CLI/Compose.
   Copiar `watchdog.py`, `watchdog_io.py`, `watchdog_history.py`, `watchdog_reports.py`, `watchdog_settings.py` e `watchdog_snapshot.py`
   para `/opt/omni-monitoring` e config revisada para `/etc/omni-monitoring/watchdog.json`.
   Tudo deve ser controlado por root.
3. Configurar `alerts.env` com o canal existente e instalar `omni-watchdog.service`.
   O unit inicia em **observacao**, sem `--apply`. Atualizar tambem `check-vps.sh`
   no caminho realmente usado pelo cron, que pode divergir do runbook antigo.
4. Validar o Caddyfile com `caddy adapt --validate` e aplicar o snippet de logs agregados
   apos aprovacao (reinicio somente do proxy, preservando certificados/volumes). Conferir que
   cada site grava host/status e que sondas/credenciais estao excluidas. Confirmar o caminho
   `reports.access_log`, os horarios e os destinatarios. Nao ha dados retroativos antes da coleta.
   Validar `systemd-analyze verify`, iniciar em observacao e confirmar recebimento
   real dos avisos e respostas HTTPS. Conferir paginas protegidas.
5. Apos validar inventario/canais, adicionar `--apply` ao `ExecStart` e reiniciar
   **apenas o supervisor**. Nao reiniciar a stack nem trocar imagens para instala-lo.
6. Testar recuperacao em container descartavel dedicado; nunca derrubar site/banco real.
   Confirmar que parada manual bloqueia a acao.

Rollback: parar/desabilitar apenas `omni-watchdog.service`, preservando estado/config.
Os servicos de producao continuam rodando e o cron existente continua alertando.

Se o host inteiro/rede cair, este processo tambem perde a capacidade de avisar.
Manter monitor externo HTTPS e do supervisor. Servico externo nao foi instalado por
esta implementacao; teste de entrega real e instalacao ainda dependem da ativacao.
