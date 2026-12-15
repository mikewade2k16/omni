# AGENT.md — web/app/components/omnichannel/

Front do modulo **omnichannel** (inbox de atendimento WhatsApp). Rota `/omnichannel`.

### Cérebro e Situações (2026-12-12)

- Aba **Cérebro** (`?view=cerebro`, `brain/OmniBrainBoard.vue`): fluxograma do que o Go faz com
  cada mensagem, lido de `GET /v1/omnichannel/brain` (`domain/omnichannel/brain.ts`). O mapa vem
  do back (`brain_map_nodes.go`); o front não desenha passos próprios. Toggles "Status da conta"
  (status vivo do agente escolhido) e "Apresentação" (esconde código e atenções técnicas, para
  mostrar a clientes). Prop `highlight` esmaece os outros nós: gancho do passo 5 (caminho de uma
  conversa real a partir de `ai_runs`). Permissões iguais às do back (`BRAIN_PERMISSIONS`).
- **Situações** (`config/ConfigAiAgentSituations.vue`, dentro da versão do agente): blocos
  "quando X, faça Y". `domain/omnichannel/prompt-situations.ts` espelha a validação Go; chave de
  situação publicada fica fixa, a de rascunho segue o nome.

### Livro de regras e catálogos (cérebro híbrido, 2026-12-14)

- **Livro de regras** (`config/ConfigAiAgentPlaybook.vue` + `ConfigAiAgentPlaybookActions.vue`,
  dentro da versão do agente): cria a partir do padrão do back (`GET /v1/omnichannel/playbook/default`),
  liga/desliga, catálogo, limites, desconto, fechamento, ordem das regras ("Etapa da venda" sempre
  por último), pontos da temperatura e faixas, comportamentos e ações (nível 0/1/2 + instrução ou
  texto pronto). Salva junto com a versão no campo `playbook` (`null` no form = `{}` = cérebro
  clássico). `domain/omnichannel/playbook.ts` tem tipos, rótulos, `playbookProblem` e o I/O.
- **Testar o livro** (`ConfigAiAgentPlaybookSimulator.vue`): conversa digitada como cliente; usa o
  livro do formulário mesmo sem salvar e a chave/modelo da versão em edição; a ficha do lead vai e
  volta a cada turno; mostra o rastro (leitura, catálogo, regra → ação, pergunta, nível, conferência).
  Não envia nada no WhatsApp.
- **Aba Catálogos** (`config/ConfigCatalogSources.vue`, no drawer de configurações): fontes
  `static` (JSON colado ou importado) ou `http` (API do cliente com mapa de campos; segredo só de
  escrita), botão de testar busca. Catálogos fake em `docs/omnichannel/catalogos-teste/`.
- `ConfigAiAgentVersions.vue` passou de 500 linhas (510): próximo ajuste nele deve extrair a lista de
  versões para um componente.

### Realtime por usuário (implementado em 2026-12-09)

O socket entrega `omnichannel.message`/`omnichannel.conversation` com os DTOs do REST, já filtrados
por usuário. `useOmnichannelRealtimePayload.ts` aplica (upsert por id, troca a mensagem otimista pela
real) e `useOmnichannelInboxRealtime.ts` chama `payloadApplier.handle` **antes** de cair na
invalidação; um teste-guarda impede inverter essa ordem. `omnichannel.invalidate` continua para
acesso alterado, histórico resetado e resync (refresh suave). Conferências periódicas (batimento,
volta para a aba, fallback) passam `soft: true`. Desenho completo: `docs/omnichannel/REALTIME_POR_USUARIO.md`.

### Envio de anexos como no WhatsApp (2026-12-10)

Anexo sobe por XHR (`app/utils/api-upload.ts`, mesmos headers/401/observabilidade do
`apiRequest`) para ter progresso real. `useOutboundUploads.ts` guarda, por id otimista, a fase
(`uploading` com %, `processing`, `failed`); `InboxOutboundSendState.vue` desenha o anel com
porcentagem e MB (clique cancela e tira a mensagem), "Processando no servidor" e, na falha, o
motivo + "Tentar novamente" (reenvia o mesmo arquivo) / "Descartar". Falha no provedor
(mensagem já no servidor) chama `POST .../messages/{mid}/resend`. Bolha de foto/vídeo tem a
largura da mídia; foto, vídeo, áudio e arquivo têm atalho de encaminhar ao lado. Testes:
`useOmnichannelInboxOutboundUpload.test.ts`.

Aparência das bolhas no formato do WhatsApp, com as cores do painel: sem contorno, raio 8px;
mensagem própria sem nome/avatar (o nome só aparece em grupo no que chega, ou quando OUTRO
atendente enviou com o rótulo de atendente ligado — `currentUserId` desce até a linha).
Arquivo usa `InboxDocumentCard.vue` (folha colorida com PDF/W/tabela, nome em uma linha,
"PDF • 398 B" de `domain/omnichannel/file-card.ts`, botão de baixar; clicar abre) e a legenda
fica abaixo com a hora na mesma linha. O encaminhar de mídia/arquivo fica sempre visível,
colado na bolha; reagir e o menu (`aria-label` "Reagir" / "Mais ações da mensagem") no hover.

Encaminhar busca os destinos no servidor (`useForwardTargets.ts`), sem depender da aba/busca da
barra lateral: recentes por `sort=ownOutbound` (último envio próprio), lista geral com 100 e
busca do servidor com atraso de 250 ms. `forward-targets.ts` monta as seções: recentes só com
`lastOwnOutboundAt`; grupos e contatos por última atividade.

Perfil da loja (2026-12-15): `ConfigCatalogStoreFields.vue` aparece no formulário da aba Catálogos
e é salvo junto do catálogo (`store`). O simulador passo a passo do livro
(`ConfigAiAgentPlaybookSimulator.vue`, na versão do agente) mostra o caminho do turno no formato do
redesenho de 2026-12-15: o que a IA entendeu, as consultas que ela fez, a decisão dela e as regras
que o sistema recusou (quando ela decidiu de novo).

### Ajustes de 2026-12-15 (conversa, mídia e funil em tempo real)

- `simulator/SimulatorMessageBubble.vue`: bolha com foto, áudio, vídeo e arquivo; a mídia vem do
  endpoint autenticado do Inbox (`fetchSimulatorMedia`). A página ganhou o clipe de anexo (o texto
  digitado vai como legenda) e passou a usar a bolha.
- `config/ConfigAiAgentPlaybookConversation.vue`: temperamento, quando falar de preço, responder e
  esperar (segundos e retomadas) e os textos "Como escrever no WhatsApp" e "Como descobrir dados".
  Texto igual ao padrão fica vazio no livro; "Voltar ao texto padrão" limpa.
- `composables/omnichannel/useOmnichannelPulse.ts`: o socket do inbox avisa cada evento; o quadro
  do funil relê em silêncio (1,2 s de espera). Sem socket novo.
- `simulator/SimulatorRecorder.vue`: botão de microfone (MediaRecorder): grava, mostra o tempo,
  envia ou descarta; arquivo ogg/webm (opus), até 5 min. A página manda pelo mesmo `sendMedia`
  do clipe.
- O bloco Conversa ganhou mensagens por resposta, caracteres por mensagem, chamar pelo nome e
  foto do produto (`length`, `nameUse`, `photoMode`; o backend garante os limites) e a espera
  depois de foto sem texto (`mediaWaitSeconds`) e fotos/fichas por resposta (`maxAttachments`).

### Página do Simulador (2026-12-15, refeita no mesmo dia)

`/omnichannel?view=simulador` (aba **Simulador** em `OmnichannelModuleTabs`, permissão
`omnichannel.agents.manage`). É o **celular dos clientes de teste**: a pessoa age só como cliente e
o lado da loja é o Inbox e o Funil de sempre, que **não mudaram**. Componentes
`simulator/OmniPlaybookSimulatorPage.vue` (conversa) e `simulator/SimulatorChatList.vue` (lista,
"Novo atendimento", "Limpar testes"); I/O em `domain/omnichannel/simulator.ts`.

- Cada mensagem vai para `POST /v1/omnichannel/simulator/channels/{id}/messages` e entra pelo
  atendimento real (número de provider mock): IA, card no funil, handoff e Inbox de verdade. Nada
  vai ao WhatsApp.
- "Novo atendimento" não pede nome nem telefone, e o servidor não inventa número: o cliente de
  teste é um lead sem telefone (como um de Instagram) e o atendente descobre o nome e pede o número. Dá para alternar entre os clientes na lista.
- A página consulta conversas e mensagens a cada 2 s enquanto está aberta (para quando sai da aba).
- "Limpar testes" apaga conversas, contatos e cards criados no número de teste (confirmação antes).
- Sem número de teste na conta, aparece um aviso. A configuração (agente, versão, chave, modelo,
  livro, catálogo e funil) é a do omnichannel: o número de teste está ligado a um cliente e a um
  agente pelo perfil de automação, como um número real.
- A primeira versão da página (2026-12-15) reaproveitava o simulador passo a passo sem criar
  conversa; o usuário pediu o atendimento inteiro real, então ela foi trocada por esta.

## Regras de comportamento do inbox (2026-12-09) — cobertas por testes

- **Evento de mensagem nunca derruba a tela.** `message_changed` (resposta, ACK, reacao, apagar)
  usa o refresh SUAVE (`useOmnichannelSoftRefresh.ts`): relê conversas e a conversa aberta em
  segundo plano (`loadConversations({ silent: true })`). O estado de acesso
  (`whatsappInstanceAccessState`) so vira `loading` no refresh completo (`access_scope_changed`,
  `history_reset`, troca de conta). Um novo ponto que escreva `"loading"` quebra o teste-guarda.
- `loadWhatsAppStatus` so acende `loadingWhatsAppStatus` na PRIMEIRA carga; revalidar com um status
  conhecido e silencioso (senao o cabecalho pisca a cada poll).
- Acoes cujo endpoint responde 204 (reacao) nao podem assumir corpo: manter o estado otimista.
- Esc fecha, em cascata: modal/menu -> emoji/contatos -> resposta -> selecao -> conversa. O inbox nao
  abre a primeira conversa sozinho (`autoSelect` so com `true`). A conversa abre na primeira nao lida
  ou no fim e reaplica o alvo enquanto imagens/midias carregam (ate 3 s ou ate a primeira interacao).
- Conexao WhatsApp desconectada bloqueia a lista e o chat (`shouldBlockInboxForWhatsAppDisconnect`);
  nao bloqueia com varias conexoes em "todas", provedor instavel, mock ou filtro Instagram.
- Reacoes vivem em `messages.metadata_json.reactions` (backend); o painel so desenha.

**Automacao:** `npm run precommit:check` roda `vitest` do omnichannel quando ele muda. No navegador:
`qa-bot/omnichannel_guard.py` (reload da pagina, lista piscando, erros de console, 5xx). Rodar com
autorizacao explicita; `--allow-send` so com uma conversa de teste.

## Direcao vigente — 2026-07-20

Correção de sessão/status (2026-12-09): o cabeçalho lê o provider real da resposta,
respeita título/descrição/cor recebidos e marca `mock` como conexão simulada com
`LegacyMarker` para admin. Mock e instância desativada nunca significam WhatsApp
real pronto. Reconectar uma instância existente chama `/connect` com seu ID/nome,
sem bootstrap de outra conexão. Nova conexão envia `provider=evolution` e nome
único; o connect preserva o `instanceName` retornado, inclusive quando a resposta
não inclui `instanceId`. Automação WAHA não é alterada por esse fluxo.

O inbox agora atende a arquitetura hibrida descrita em
`docs/omnichannel/PLANO_TECNICO_EVOLUCAO.md`: Go/PostgreSQL sao autoritativos e, desde
2026-12-12, o cérebro roda inteiro no Go (sem n8n). Para editar este front, usar as skills
Codex `$principios-engenharia` e `$omnichannel-hibrido` e ler tambem o AGENT do backend.

O backend ja existe e cobre leitura, envio/outbox, realtime, acoes, configuracao, filas,
triagem e CRM base. Os avisos de F1 abaixo sao historico do metodo de port, nao descrevem o
runtime atual. A evolucao imediata do front e o contato CRM 360°, atribuicao, handoff/SLA e
capabilities por WhatsApp oficial/Instagram sem duplicar telas por canal.

> ## LEIA ANTES DE EDITAR: este codigo e um PORT VERBATIM
>
> Os arquivos deste diretorio (e de `~/composables/omnichannel/`) foram copiados
> **byte a byte** do painel legado (`web-reference/app/**/omnichannel/**`) na fase
> **F1**. O front legado **e a especificacao** — ele e codigo maduro, em producao,
> que ninguem aqui escreveu. Reescrever enquanto se porta e trocar dois problemas
> por quatro (decisao **D-B** do canonico).
>
> Portanto: **nao reformatar, nao "arrumar" import/nome/estilo, nao splitar
> arquivo grande.** O refactor tem fase propria (**F14**). Quem mexer aqui por
> gosto de estilo quebra a rastreabilidade contra o `web-reference/`.
>
> Canonico: [`docs/omnichannel/PLANO_ATENDIMENTO.md`](../../../../docs/omnichannel/PLANO_ATENDIMENTO.md) ·
> Spec da fase: [`docs/omnichannel/specs/OMNI-F1.md`](../../../../docs/omnichannel/specs/OMNI-F1.md)

## Estado do port F1 — historico

A tela entrou inicialmente sem backend para preservar o port verbatim. Esse estagio foi
superado: o modulo Go e o schema `messaging.*` estao implementados. Qualquer badge atual deve
descrever apenas a condicao real do ambiente (por exemplo piloto Evolution/mock), nunca
"SEM BACKEND". Contratos pendentes ficam em `docs/omnichannel/ESTADO.md`.

### P0 — reset lógico por conexão (2026-08-27)

- O card do número e `OmnichannelWhatsAppSessionModal.vue` usam a mesma função de domínio para
  “Limpar histórico visível desta conexão”. A ação só existe quando
  `instance.myCapabilities.resetHistory === true`; `legacyRole` e papel visual não autorizam.
- A confirmação mostra conta ativa, `instanceName`, `displayName`, telefone e provider, explica que
  sessão/contatos permanecem e exige o `instanceName` exato após trim. O lock começa antes de abrir
  o prompt, portanto clique duplo não abre duas confirmações nem dispara duas mutations.
- A API recebe somente o ID selecionado, confirmação e `expectedRevision`. `409` recarrega a
  instância e nunca repete a mutation automaticamente. Falha não limpa projeções locais.
- No sucesso HTTP, a invalidação local carrega `instanceId`, `hiddenBefore` e `resetRevision` e
  remove imediatamente somente conversas/caches daquela instância. O evento account-wide recebido
  pelo WS nunca carrega esses campos: aceita somente `omnichannel.invalidate` com payload exato
  `{eventId, reason, occurredAt}`, deduplica `eventId` e refaz o bootstrap pela REST autorizada.
- Durante reidratação, a geração de escopo invalida respostas antigas e bloqueia merge. Reconnect
  limpa a projeção e faz bootstrap REST completo, incluindo as mensagens da conversa ativa ainda
  autorizada; payload rico do WebSocket nunca é aplicado ao estado.

### P1B — acesso fail-closed por conexão (2026-08-28)

- `/tenant/whatsapp/instances/access` possui quatro estados explícitos: `loading`,
  `resolved-empty`, `resolved-nonempty` e `error`. Falha limpa instâncias/seleção antigas e nunca
  reutiliza o último acesso conhecido.
- `all` significa todas as conexões retornadas pela API para o usuário atual. Com lista vazia ou
  erro, o inbox não envia filtro WhatsApp amplo: canal WhatsApp mostra zero e a visão combinada
  consulta somente Instagram, que degrada de forma independente.
- Troca de conta, reconnect e `access_scope_changed` avançam a geração, abortam/descartam respostas
  antigas, limpam caches e reidratam instâncias antes de conversas. Conversa WhatsApp residual,
  unread e compose são ocultados enquanto o acesso não estiver `resolved-nonempty`.
- O frontend apenas projeta `myCapabilities`; papel legado, quantidade de conexões e estado local
  não fabricam acesso. Lifecycle e dados continuam autorizados pelo Go/PostgreSQL.

### E10/P8 — draft humano do modo assist (2026-08-28)

- `useOmnichannelAIReplyDraft` consulta somente a conversa ativa pelo `apiFetch` account-scoped.
  Sem `conversations.reply`, conversa ou grant de reply, o backend não devolve a sugestão.
- `InboxAIReplyDraft.vue` exibe texto escapado e avisa que nada será enviado automaticamente. A
  ação “Usar e revisar” nunca sobrescreve composer existente; editar continua permitido.
- O `aiReplyDraftId` só acompanha POST textual depois da escolha explícita. O Go marca uso/edição
  no mesmo commit da mensagem+outbox. Descartar chama a rota dedicada; o browser nunca cria outbox.
- Realtime continua opaco: `message_changed` provoca reidratação REST do draft. Troca de conversa,
  conta, perda de permissão e envio humano limpam a projeção local sem fabricar estado.

## Estrutura

| Caminho                                     | Papel                                                                                               |
| ------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `OmnichannelInboxModule.vue`                | Orquestrador do inbox: switcher, alertas, `UDashboardGroup` com as 3 colunas                        |
| `OmnichannelInboxLoading.vue`               | Skeleton de carregamento. Usa `USkeleton` **sem bloco `<script>`** — auto-import do Nuxt, nao e bug |
| `inbox/InboxConversationsSidebar.vue`       | Coluna esquerda: lista de conversas, filtros, busca                                                 |
| `inbox/InboxChatPanel.vue`                  | Coluna central: cabecalho, corpo, composer, acoes de mensagem                                       |
| `inbox/InboxDetailsSidebar.vue`             | Coluna direita: detalhes do contato, atribuicao, notas                                              |
| `inbox/OmnichannelWhatsAppSessionModal.vue` | Modal de conexão do WhatsApp (QR/status + reset lógico permissionado por conexão)                   |
| `inbox/types.ts`                            | Tipos locais dos componentes do inbox                                                               |
| `~/composables/omnichannel/*`               | 49 composables (logica do inbox)                                                                    |
| `~/pages/omnichannel/index.vue`             | A pagina. `layout: 'dashboard'` + `workspaceId: 'omnichannel'`                                      |

**Preservar a subpasta `inbox/`**: os imports do legado dependem dela.

### MVP de automação — `/omnichannel?view=automacao`

Desde 2026-12-10 é a terceira visão da mesma página (`pages/omnichannel/index.vue`), montada na
primeira visita e mantida com `v-show`, como o funil. A prop `active` pausa o poll
(`stopPolling` em `useOmnichannelAutomationMvp.ts`) quando escondida. `/omnichannel/automacao`
virou redirect. A aba só aparece para quem tem `omnichannel.settings.manage`.

`automation/` é código novo da casa e não faz parte do port verbatim. A rota é administrativa,
usa `workspaceId: 'omnichannel'` e o link no inbox só aparece para `platform_admin` ou
`omnichannel.settings.manage`, igual ao gate real da API.

- `OmnichannelAutomationMvp.vue` mantém na tela somente Visão geral e Intervenções; toda
  configuração fica no drawer para preservar espaço operacional;
- o cabeçalho próprio foi removido: a rota usa o wrapper padrão `page-workspace`; cliente é um
  `AppSelectField` e recebe exclusivamente o catálogo filtrado pelo módulo `omnichannel` no Go;
- `AutomationProfileConfig.vue` vincula cliente, número e agente e edita os gates configuráveis;
- `AutomationAiConfigDrawer.vue` reutiliza o mesmo shell `OmniEntityDrawer` e as classes de
  configuração do Calendário, com tabs Atendimento, WhatsApp e IA. A tab WhatsApp reutiliza
  `ConfigNumbers` e o fluxo real de conexão/QR; prompt, provider, modelo e chave continuam
  persistindo nas entidades do agente Omnichannel — nunca em `calendar.*`; o select consulta
  `/agents/{id}/models` sem expor a chave;
- cada agente é um `settings-collapse`, com switch de ativação no próprio cabeçalho. Dentro dele,
  a ordem e as classes são as mesmas de `calendar/config/ConfigAi.vue`: Prompt, Provedor e modelo,
  Escopo por cliente e Chaves de API; todos iniciam fechados. `ConfigAiAgentProviderKeys.vue`
  apresenta os slots Gemini, GLM e OpenAI com status mascarado, e salvar/limpar um provider nunca
  sobrescreve os demais. No MVP existe apenas `Salvar configurações`: o Go persiste e ativa no
  mesmo commit, enquanto o versionamento fica interno para auditoria/rollback. Se houver um draft
  legado, o editor o recupera uma vez e o salvamento o promove; depois reidrata sempre a versão
  ativa. Transcrição de voz não aparece no MVP;
- cada número também tem switch no cabeçalho. Desativar libera o teto imediatamente; excluir usa
  `DELETE .../instances/{id}` e o Go bloqueia quando existe histórico. Ao criar, o card da conexão
  abre para tornar o botão de QR evidente. Somente `platform_admin` vê/edita o teto da conta;
- `AutomationInterventionList.vue` apresenta três projeções do backend: `IA atendendo`, com
  `Parar IA`; `Atendimento humano`, com `Passar para IA agora/nas próximas`; e `IA parada`, com
  preview/contagem do inbound sem resposta e `IA responder agora`.
  O grupo humano é importado explicitamente para não depender do nome gerado pelo auto-import do
  Nuxt e oferece `Encerrar conversa`, que usa o mesmo `PATCH .../status` autoritativo do inbox sem
  solicitar resposta da IA. Enquanto o estado for `human_active`, a FSM mantém a IA bloqueada.
  A resposta imediata agenda o dispatch autoritativo no Go; o card nunca possui composer nem envia
  diretamente pelo provider. Sem mensagem pendente, `Retomar nas próximas` conserva o fluxo de
  reabertura no próximo inbound;
- o comando manual aparece como `Forçar IA a responder`: ele solicita uma resposta mesmo após
  baixa confiança, máximo de respostas ou handoff sugerido. O card mostra o motivo específico e,
  quando disponível, confiança obtida/mínima ou máximo de respostas. A UI não promete contornar
  configuração ausente, falha técnica, limite mensal ou lease inválida;
- `ConfigAiAgentAdvancedSettings.vue` diferencia a confiança mínima para **responder** da confiança
  mínima para **encerrar**, explica debounce, janela de contexto, máximo de respostas e os dois
  toggles de handoff. Em máximo de respostas, `0` é exibido e persistido como `sem limite`;
  conversões com fallback truthy (`Number(valor) || 6`) são proibidas porque corrompem esse estado.
  `AutomationProfileConfig.vue` rotula a confiança de encerramento explicitamente;
- `AutomationHiddenContacts.vue` fica na aba `Pessoas ocultas`, visível somente com a permissão
  explícita `omnichannel.conversations.privacy.manage`. A ação de ocultar parte do detalhe da
  conversa e pergunta separadamente se o histórico anterior deve permanecer oculto; restaurar
  nunca fabrica mensagens no browser. Inbox e automação consomem a mesma supressão do Go;
- o inbox também expõe `Ocultos` ao lado de `Conversas`/`Contatos`, com leitura e restauração pela
  mesma API account-scoped. A recuperação não pode ficar descoberta somente dentro da Automação;
- `~/composables/omnichannel/useOmnichannelAutomationMvp.ts` concentra carregamento, save e polling;
- `~/domain/omnichannel/automation-api.ts` é o contrato tipado, sempre via `createApiRequest`.

O painel nunca oferece toggle para `validGenerationRequired`: a lease de `ai_generation` é uma
invariante do Go. O contexto estratégico é somente leitura da fonte do Calendário; não duplicar
formulário nem persistência. Realtime futuro deve apenas invalidar a leitura e refazer o GET.

### E5 — handoff humano no inbox

`InboxChatHeader.vue` expõe somente as ações autorizadas pelo backend: `Assumir` quando a
conversa está sem responsável e `Liberar` quando o usuário atual é o responsável. Os botões
chamam `POST /conversations/{id}/take` (com chave de idempotência) e
`POST /conversations/{id}/release` através de `useApi`; não escrevem estado de conversa no
browser nem enviam mensagens diretamente ao provider. O Go continua responsável pela FSM,
permissões, lock, cancelamento de dispatch da IA e reconciliação da resposta.

`InboxDetailsSidebar.vue` lê `GET /conversations/{id}/handoffs` e `/sla` ao trocar a conversa,
mostra apenas o snapshot sanitizado (motivo, resumo, nomes dos campos coletados e eventos SLA)
e oferece `PATCH /conversations/{id}/queue` para transferência quando o backend autoriza a
leitura das filas. Falha de permissão para listar filas não esconde o histórico do handoff nem
fabrica uma opção de transferência.

As áreas de `InboxDetailsSidebar.vue` usam `InboxDetailsSection.vue` com seções nativas
expansíveis. Somente `Visibilidade e IA` nasce aberta; o conteúdo dos demais blocos mantém altura
intrínseca e scroll no corpo da sidebar, sem flex-shrink que corte selects, botões ou textos.

## `config/` — telas de config (F10) — CODIGO DA CASA, NAO VERBATIM

A pasta `config/` **nao** e port verbatim: nasceu no design system da casa (spec
[`OMNI-F10.md`](../../../../docs/omnichannel/specs/OMNI-F10.md)). Aqui o teto de ~450
linhas/arquivo, tokens (`rgb(var(--...))`), classes `settings-collapse` e o feedback de
formulario **valem** — ao contrario do inbox verbatim. Nao misturar com o inbox.

Aberta por um drawer (precedente do calendario), com deep-link `?config=<aba>`. Ponto de
entrada = botao "Configurar atendimento" em `~/pages/omnichannel/index.vue` (gate
`isPlatformAdmin || <perm>.manage`).

| Caminho                                                                                 | Papel                                                                                         |
| --------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `config/OmnichannelConfigDrawer.vue`                                                    | Host: abas + `?config=<aba>` + gate por permissao (platform_admin incluso)                    |
| `config/ConfigChannelClientBindings.vue`                                                | Vínculo histórico canal→cliente, policy off/shadow/on, exceções e reparo assistido            |
| `config/ConfigNumbers.vue` + `ConfigNumberCard/Credentials/Capabilities/Connection.vue` | Numeros/providers/credencial `{set,last4}`/QR; UI degrada por numero via `Capabilities()`     |
| `config/ConfigDepartments.vue` · `ConfigQueues.vue` · `ConfigQueueMembers.vue`          | Setores, filas e membros (diff incremental add/remove)                                        |
| `config/ConfigRoutingRules.vue`                                                         | Regras + reordenacao de prioridade (`PUT /routing-rules/order`)                               |
| `config/ConfigAiCredentials.vue`                                                        | Cofre account-scoped: cria, nomeia, rotaciona e importa chaves legadas sem leitura do segredo |
| `config/ConfigAiAgent.vue` + `ConfigAiAgentCard/Versions/Simulator/MediaSettings.vue`   | Editor versionado com chave/modelo por resposta, áudio, imagem, vídeo e documento             |
| `~/domain/omnichannel/config-api.ts` + `config-types.ts` + `instagram-api.ts`           | Client tipado (sem `any`) das rotas F2/F4/F8/F9/E8                                            |

Consome rotas **ja existentes**: instancias/sessao/credencial sob `/v1/omnichannel/tenant/whatsapp/*`,
setores/filas/regras e cofre sob `/v1/omnichannel/settings/*`, agente sob `/v1/omnichannel/agents/*`.
Credencial de numero e keyed por **`instanceName`** (nao id). A view de gestão inclui `provider`;
`GET .../instances/{id}/capabilities` existe e a tela degrada para ausente somente se a consulta falhar.

`ConfigAiCredentials` e `ConfigAiRoleModelSelect` aceitam `credentialBasePath` opcional para
reuso pelo Assistente 360 via a fachada neutra `/v1/assistant/ai-credentials`; sem a prop, as
telas nativas continuam nas rotas Omnichannel acima. A prop opcional `accountId` existe somente
para o drawer cross-account da Operacao capturar o cliente operacional ja autorizado; consumidores
nativos nao a passam e continuam usando o provider global do shell. Em ambos os casos o navegador
recebe apenas metadados mascarados, nunca o segredo. No catalogo neutro, credenciais da agencia
canonica chegam com `ownedByAccount=false`, `readOnly=true` e `ownerName`; a tela identifica a
origem, permite selecionar/consultar modelos e nao oferece renomear, rotacionar ou excluir.

### E7/E8 — canais Meta no painel

`ConfigInstagram.vue` e `instagram-api.ts` usam somente rotas account-scoped do Go. Tokens são
write-only e nunca aparecem no estado do navegador. A aba lista comentários/menções, mostra o
rascunho da IA e só chama `decide` para aprovar/ignorar; não há envio Graph pelo frontend. O provider
Cloud usa a configuração por número existente e segue a mesma regra: template/janela são decididos
no Go, não pelo n8n ou pela UI.

### API oficial da Meta por número (2026-12-10)

- `config/ConfigNumberCard.vue`: número na Meta mostra `ConfigNumberCloud.vue` no lugar do QR; número
  Evolution mantém o QR e ganha a seção recolhida "API oficial da Meta" para preparar a troca.
- `ConfigNumberCloud.vue`: badge de estado, formulário (`ConfigNumberCloudForm.vue`, segredos
  write-only), passos Webhook (copiar URL, ligar automático) · Testar conexão · Registrar com PIN ·
  Modelos, e o botão único de troca ("Usar a API oficial neste número" / "Voltar para o WhatsApp
  por QR") com confirmação. A troca manda `expectedProvider`; 409 recarrega.
- Inbox: `inbox/InboxCloudWindowBar.vue` (só quando o canal tem janela de 24 h) mostra quanto falta
  para fechar; fechada, esconde o composer e oferece "Enviar modelo" (variáveis + prévia).
  `InboxChatMessageRow.vue` mostra o motivo da falha em português (`failureReason`).
- Domínio: `domain/omnichannel/cloud.ts` (regras puras, testadas em `cloud.test.ts`) e
  `cloud-api.ts` (I/O). O header troca "Conectar" por "Revisar" quando o número é da Meta.
- Atalhos de 1 clique: botão "Configurar" direto no header (sem menu "…") e chips de status
  (Todas · Abertos · Pendentes · Encerrados) na lista de conversas, ligados ao mesmo filtro.

### Revisão visual com prints (2026-12-10)

- A aba principal chama "Inbox". Sem conversa aberta, o chat mostra o estado vazio
  ("Nenhuma conversa aberta") e o composer fica oculto.
- A lista usa `domain/omnichannel/inbox-list.ts` (testado):
  - `formatListTime` exibe hora para hoje, "Ontem", dia da semana ou dd/mm/yy;
  - contato que só tem o número ganha um ícone no avatar;
  - o nome do canal só aparece fora do WhatsApp, e o da instância só quando há mais de uma.
- `useOmnichannelInboxHistory.ts`: depois do primeiro 409 `provider_action_unavailable`, para de
  chamar o sync de histórico. Sobra um 409 por abertura de conversa (Evolution), e isso é esperado.
- Automação: os cards têm "Abrir conversa", que leva a `/omnichannel?conversation=<id>`. O inbox
  só abre a conversa se ela estiver na lista autorizada. O link do WhatsApp virou um ícone.
  `activityLabel`/`whatsappURL` ficam em `domain/omnichannel/automation-format.ts`, sem cópias.
- Funil: a busca usa `AppSearchInput`, e as ferramentas seguem a geometria do cabeçalho do inbox.
- Config Meta: a validação aparece só depois de clicar em salvar (`role="alert"`), e o campo de
  provider se chama "Como conectar".

### E6 — tools, conhecimento, evidências e aprovações

`config/ConfigAiToolsKnowledge.vue` usa `useOmnichannelToolsKnowledge` e o client tipado de
`~/domain/omnichannel/config-api.ts`. Binding, base, documento, chunks e vínculo de conhecimento
continuam escritos somente pelo Go. `ConfigAiToolRuns.vue` exibe apenas `inputMasked`/
`outputMasked` e metadados de execução para `omnichannel.audit.view`; propostas mutáveis ficam
separadas e só podem ser aprovadas/rejeitadas por `omnichannel.agents.manage`. O navegador nunca
recebe argumentos cifrados, credenciais nem executa provider. Aprovar somente muda o estado no Go;
o retry assinado do brain é o caminho de execução.

## Por que fica em `web/app/` e nao em layer

Dentro de um layer o `~` resolve para `web/app`, e os imports dos arquivos
verbatim quebrariam (`web/layers/finance/AGENT.md:48-53`). O calendario e o
precedente: tambem nao e layer. Virar layer e **F14**.

## Costura (adaptadores temporarios — alvo F14)

O modulo verbatim importa APIs que o Omni nao tem com esse nome. A costura
traduz, sem tocar nos arquivos portados:

| Arquivo                                    | O que faz                                                                                    |
| ------------------------------------------ | -------------------------------------------------------------------------------------------- |
| `~/composables/useApi.ts`                  | `apiFetch` (prefixo `/v1/omnichannel`) + `ApiClientError`. Delega ao `createApiRequest`      |
| `~/composables/useAdminSession.ts`         | Os 8 membros de sessao que o modulo usa, derivados de `useAuthStore` + `useCoreAccountStore` |
| `~/composables/usePageBootstrapLoading.ts` | Loading de bootstrap da pagina (1 uso)                                                       |
| `~/stores/session-simulation.ts`           | Simulacao numerica do legado DESLIGADA; `hasModule` le os modulos da conta ativa             |
| `~/types/index.ts`                         | Barrel dos 36 tipos do legado (fan-in de 47 arquivos)                                        |

`~/stores/ui.ts` **ja existia** no Omni e serve — **nao foi tocado**.

### Regras que a costura protege (nao violar ao mexer aqui)

- **`X-Account-Id` nunca na mao.** O provider global injeta
  (`plugins/account-id-bridge.client.ts` → `createApiRequest`). Montar o header
  aqui cria uma segunda fonte de conta — o bug de `project_account_source_divergence`.
- **`tenantSlug` e exibicao, nunca escopo.**
- **Quem troca de conta e o switcher do shell**, nao o switcher interno do modulo
  (por isso `canSimulate = false`).

## Os 5 arquivos que NAO sao verbatim (repontados na F1)

| Arquivo                                  | O que mudou                                                                                                                                           |
| ---------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `useOmnichannelInboxRealtime.ts`         | WS nativo com ticket; recebe somente `omnichannel.invalidate`, deduplica e reidrata pela REST. A antiga lógica de 3 payloads ricos foi removida no P0 |
| `useInboxChatGifAssets.ts`               | `/api/gif/*` (Nitro) → `/v1/omnichannel/gif/*` via `apiFetch`                                                                                         |
| `useAvatarProxy.ts`                      | `/api/avatar/whatsapp` (Nitro) → `/v1/omnichannel/avatar`, URL absoluta                                                                               |
| `useInboxChatMediaActions.ts`            | URL literal do BFF → `apiFetch` (fetch cru nao recebe o `X-Account-Id`)                                                                               |
| `useOmnichannelInboxOutboundPipeline.ts` | Removido o bypass que falava direto com o `:4000`                                                                                                     |

## Dividas conscientes (registradas, alvo F14)

- **Arquivos > 450 linhas** (o maior chega a ~1.3k). Violacao **consciente** do teto
  da casa: o teto vale para codigo novo, nao para o port. ESLint acusa `max-lines`
  — **e esperado**.
- **Modulo em `web/app/` em vez de layer.**
- **Os 5 adaptadores de costura.**

Ver `docs/LEGADO.md`.

## Funil de leads (2026-12-10) — UX no padrão Kommo/Umbler

- Navegação: `OmnichannelModuleTabs.vue` (Conversas · Funil · Automação) fica no
  `OmnichannelWorkspaceHeader` e no topo do board. Ir e voltar entre o chat e o funil é um clique.
- Inbox e funil são visões da MESMA página: `/omnichannel` e `/omnichannel?view=funil`
  (`pages/omnichannel/index.vue`). O inbox fica montado com `v-show` (conversa aberta, rascunho e
  scroll preservados); o board monta na primeira visita e depois só é escondido. A prop `active`
  pausa o poll do board e o Esc do inbox quando a visão está escondida; ao voltar, o board recarrega
  em silêncio. `/omnichannel/funil` virou redirect para `?view=funil` (links antigos).
- Board (`funnel/OmniFunnelBoard.vue`):
  - na barra: seletor de funil no título, quadro/lista, filtro de status, busca e "Configurar funil";
  - colunas com linha na cor da etapa e cards compactos (`OmniFunnelLeadTile.vue`);
  - ao arrastar um lead aberto, sobe a faixa de encerramento (`OmniFunnelDropBar.vue`);
  - a lista fica em `OmniFunnelList.vue` e as métricas em "…" → Ver métricas.
  - Mover manda `revision`; 409 recarrega.
- Card do lead (`OmniLeadCardModal.vue`, modal central): painel com a etapa (dropdown e barra de
  progresso) e dados editáveis na linha; feed (`OmniLeadFeed.vue`) com mensagens + histórico +
  "Nota". O mesmo modal abre do board e do chip do chat (`inbox/InboxLeadStageChip.vue`).
- Editor do funil (`OmniFunnelSetupModal.vue` + `OmniFunnelSetupStage.vue`):
  - modelos prontos; etapas ativas arrastáveis com cor; encerramentos (ganho/perdidos);
  - cada etapa expande para as instruções da IA.
  - No board salva direto (nova versão do agente, `useFunnelSetup.ts`). No treinamento
    (`ConfigAiAgentVersions.vue`) "Aplicar" só põe no formulário: salvar continua manual.
- Simulador: estado do funil editável e proposta da IA; não envia mensagem.
- Domínio: `domain/omnichannel/funnel.ts` (regras/cores), `funnel-api.ts` (I/O),
  `funnel-templates.ts` (modelos e versão para salvar). Testes em `funnel.test.ts`.
- `?conversation=<id>` no inbox abre a conversa vinda do funil.
