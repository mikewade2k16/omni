# Módulo `omnichannel` — Atendimento omnichannel

Inbox humano, CRM multicanal, setores/filas e primeiro atendimento por IA, com o Go e o
PostgreSQL como fontes de verdade.
Schema `messaging.*`. Plano canônico: `docs/omnichannel/PLANO_ATENDIMENTO.md`.
Specs por fase: `docs/omnichannel/specs/OMNI-F*.md`.

Diagnóstico local de inbox vazio (2026-12-09): a Evolution recebia mensagens em
`mk-teste`, mas a instância estava inativa no cadastro e o default apontava para
`omni-main` mock. A conexão Evolution foi reativada e promovida a default na conta
Crow; o mock vazio foi desativado, preservando cadastro e histórico. A visibilidade continua exigindo
membership, módulo, permissões e grant da conexão. Não existe sincronização com
a Automação WAHA: os módulos e seus números permanecem independentes.

Correção local de acesso (2026-12-09): o usuário desenvolvedor da conta Crow recebeu
o papel `omnichannel.manager`, clonado do template do catálogo e adicionado sem
remover seus papéis existentes, conforme a regra de acesso de desenvolvimento
solicitada pelo usuário. O grant `manage` da conexão permanece explícito; nenhum
bypass de RBAC ou isolamento por conta foi introduzido no frontend/backend.

Configuração local Crow (2026-12-07): o Atendente Tony AI referencia a mesma
credencial do cofre usada pelo Crow Assistant em `response_credential_id`, com
nova versão publicada e versão anterior preservada para rollback. O agente
permanece desabilitado até o teste operacional; nenhuma chave foi removida.

## Cérebro do atendimento: a IA decide, o livro de regras manda (2026-12-14/15, local, sem deploy)

**Redesenho de 2026-12-15 (decisão do usuário, vale sobre o que vem abaixo).** A primeira
versão deixava o código decidir tudo e a IA só classificar a mensagem numa lista fechada e
redigir. No teste do usuário isso virou um chatbot burro: "pizza" virou só "outro assunto" e foi
encaminhado para um setor inexistente; "quero falar com o Carlos" virou "humano" e foi para a fila;
um texto barrado por uma conferência que nem era regra virou handoff. Nenhuma conversa passou da
primeira mensagem. Palavras do usuário: "o cérebro deve ser a IA, e o código as regras".

Como ficou:

- **A IA é o cérebro** (`playbook_brain.go`, `playbook_engine.go`). Numa chamada ela recebe o
  objetivo (vender e fechar sozinha), as regras do livro em texto claro, o perfil da loja, os
  movimentos possíveis com a instrução de cada um, a ficha e a conversa. Ela entende o que a pessoa
  quis dizer, **consulta** o que precisa e **decide** o movimento, o estado e a resposta.
- **Ferramentas** (até 2 rodadas por turno, laço por JSON `{"consultas":[...]}`):
  `buscar_catalogo` (produto, preço, disponibilidade; é como ela descobre que a loja não vende
  pizza), `destaques` (ordem de venda da loja: `productPriority` = destaque, estoque, menor/maior
  preço; destaque é o atributo `destaque: sim` do item) e `consultar_equipe` (primeiros nomes de
  quem tem acesso ativo ao número; nada de e-mail ou contato).
- **O código confere a decisão** (`playbook_guard.go`). Regras duras: preço só de produto
  consultado no turno (aceita parcela de 2 a 60 vezes e o preço com desconto permitido; lê
  "24.990" como milhar), desconto até o limite, fechamento só se o livro deixa e até o valor
  máximo, item citado precisa ter vindo de uma consulta, setor só da lista `sectors` do livro (vazio
  = nenhum), pessoa citada precisa estar na equipe e a equipe precisa ter sido consultada.
  **Passar para uma pessoa** só com o critério do livro (`handoff`): a ficha tem `requireFacts`
  (padrão nome e motivo) e o telefone quando o contato chegou sem número, ou é reclamação, ou as
  tentativas acabaram, ou o pedido passa do que a IA pode fechar. Pedir uma pessoa não basta: com
  30 mil contatos a automação perderia o sentido.
- **Violação volta para a IA** com o motivo, e ela decide de novo (até 2 vezes). Não existe "texto
  barrado vira humano". Se ela insistir num valor fora do catálogo, só a frase com o valor sai. Se
  insistir em outra violação, o turno vira rascunho: o dispatch **não envia nada e não chama
  ninguém**, e a próxima mensagem tenta de novo.
- **Contato sem número** (Instagram, site, simulador): `HasPhone=false`, a regra de descoberta
  inclui o telefone e o handoff exige o telefone. O fato `phone` vai para a ficha e para o campo
  `telefone` do card.
- Continuam no código: ficha (`mergeFacts`), nota, temperatura, tentativas, estado do card e o
  funil. O estado vem da IA quando é válido; passar para uma pessoa fixa `com_vendedor`, parar fixa
  `nao_contatar`, encaminhar fixa `nao_comercial`.
- Saíram: a decisão por regras fixas (`playbook_decide.go`), a leitura separada com schema fechado,
  a escrita separada e a conferência que barrava texto. Saiu também o **laboratório local**
  (`cmd/playbook-lab`, build tag `lab`): ele testava a decisão do código, que não existe mais, e o
  usuário já tinha dito que o formulário não fazia sentido. O lugar de testar é o Simulador.
- Livros já salvos continuam válidos: `handoff`, `productPriority` e `sectors` entram com o padrão.

**Testes do redesenho:** `playbook_test.go` (prompt com regras, loja e identidade; guarda de
preço com parcela e valor inventado; critérios de handoff, setor e pessoa; violação volta para a
IA; rascunho quando ela insiste; texto pronto do nível 0; destaques na ordem da loja) e
`playbook_scenarios_test.go` com `testdata/conversas-motos.json`: a IA é **roteirizada** (inclusive
as decisões erradas) e o teste prova o que o código faz com elas, pelo conector HTTP de verdade.
Casos: os três do usuário (`tanto-faz`, `carlos`, `pizza`), compra fechada pela IA, preço inventado
insistente e contato sem telefone. A qualidade da conversa real se testa no Simulador.

**Primeira rodada com a IA de verdade (local, mesmo caminho do Simulador):** "Boa noite" → ela
pergunta se é moto nova ou seminova; "uma moto boa, tanto faz" → pergunta o uso; "gostaria de
falar com carlos" → pergunta o assunto e o nome, sem passar adiante; pizza → "aqui é a Moto
Center, a gente não trabalha com pizza, só com motos" e volta para a venda. Ajuste feito em
seguida: com "tanto faz" ou pedido de indicação ela apresenta os destaques em vez de perguntar de
novo, e consulta a equipe antes de responder sobre uma pessoa citada.

**Jeito de falar: mensagens curtas, temperamento e rapport (2026-12-15, pedido do usuário).** Na
rodada real a IA respondia como um chatbot: um textão com lista numerada, sem se apresentar e sem
descobrir nem o nome da pessoa; numa piada do cliente devolveu um texto enorme, sem rapport. O
usuário pediu o jeito do agente Tony como referência (curto, natural, sem emoji, aspas ou
parênteses). O prompt do Tony **não foi alterado nem copiado**; o estilo foi escrito do zero.

- **Prompt** (`playbook_store.go`, `playbook_brain.go`): identidade geral de vendedor
  (`playbookSellerIdentity`, só quando a versão não tem identidade própria), seção "Seu
  temperamento", "Como escrever no WhatsApp" (`playbookWritingStyle`: 1 a 3 mensagens curtas, uma
  ideia por mensagem, no máximo 2 opções, espelhar o jeito da pessoa e responder piada com piada
  curta antes de seguir, apresentar-se pelo nome na primeira resposta e perguntar o nome) e "Como
  descobrir dados sem interrogatório" (`playbookElicitation`: uma pergunta por vez ligada ao que a
  pessoa disse, dar antes de pedir, suposição leve, de onde conheceu a loja num momento leve,
  telefone com um motivo claro, nunca dois dados na mesma mensagem). Texto próprio, sem trecho de
  livro.
- **Nome do atendente**: `catalog_sources.store.attendant` (perfil da loja, até 40 caracteres,
  campo "Nome do atendente" na aba Catálogos). Vazio = "o atendimento da {loja}".
- **Temperamento** (`playbook.personality`, `playbook_style.go`): `serio`, `simpatico` (padrão),
  `engracado`, `descolado`, `formal`. Livro antigo sem o campo vale `simpatico`. Seletor no editor
  do livro.
- **Contrato**: a decisão devolve `"mensagens":[...]`; `"resposta"` (texto único) ainda é aceito.
- **Guarda de estilo** (`styleProblems`): no máximo 3 mensagens, 240 caracteres cada, soma até
  `maxReplyChars`, sem emoji, aspas, parênteses, lista ou negrito. Volta para a IA com o motivo,
  como as outras regras. Se ela insistir, o código **limpa o estilo** (`sanitizeStyle`: tira os
  símbolos, quebra mensagem longa nas frases, corta em 3) em vez de virar rascunho.
- **Envio**: `TriageOutput.ReplyParts` leva as partes; o job chama `SendService.SendAIMessages`,
  uma mensagem por parte, na ordem (o outbox entrega por conversa, em sequência). Chave de
  idempotência: a primeira é a mesma de sempre (`ai-reply:<run>`), as outras `:2` e `:3`; repetir
  o job não duplica nenhuma parte. `ReplyDraft` continua sendo o texto inteiro (aviso de handoff,
  moderação do Instagram, modo assistido). O cérebro clássico não manda `ReplyParts` e segue com
  uma mensagem só.
- Testes: `TestStyleGuardAndCleanup`, `TestPlaybookPersonalityValidation`, prompt com nome do
  atendente e temperamento, e o cenário `piada` em `conversas-motos.json` (textão com emoji e
  lista → a guarda devolve → duas mensagens curtas). Na base local a loja de teste usa "Bia".

**Segunda rodada de ajustes (2026-12-15, pedido do usuário, local, sem deploy).**

- **Card com nome:** quando a IA aprende o nome (`likelyPersonalName`), `FillContactNameIfEmpty`
  grava em `conversations.contact_name` e `contacts.name` só se estiverem vazios (nunca
  sobrescreve o nome do canal). A mensagem da IA que sai em seguida leva a conversa atualizada.
- **Funil em tempo real:** sem socket novo. O socket do inbox (sempre montado na página) chama
  `bumpOmnichannelPulse` a cada evento; o quadro do funil observa o pulso e relê o quadro em
  silêncio depois de 1,2 s (junta rajadas). O poll de 30 s ficou como rede de segurança.
- **Conversa menos robótica** (`playbookWritingStyle`, `conversationProblems` em
  `playbook_style.go`): a maioria das respostas é uma mensagem só; responde e para, sem engatar
  pergunta sempre; nome da pessoa raramente e nunca em respostas seguidas; produto e preço já
  ditos não se repetem. A guarda devolve à IA nome em respostas seguidas e preço repetido sem a
  pessoa perguntar. São regras **macias**: se a IA insistir, a resposta sai mesmo assim
  (`SkipSoft` na conferência final).
- **Quando falar de preço** (`playbook.priceApproach`): `gerar_valor` (padrão: entender a
  necessidade e mostrar por que serve antes do valor; perguntou, responde na hora), `direto`,
  `quando_perguntar`. A guarda confere com a ficha (`AskedPrice`, `Need`).
- **Textos editáveis** (`playbook.style.writing`/`elicitation`): vazio = texto padrão do sistema
  (`GET /v1/omnichannel/playbook/style-defaults` mostra o padrão no painel).
- **Responder e esperar** (`playbook.silence {enabled, seconds 20..86400, maxNudges 1..3}`,
  desligado por padrão): depois de enviar, o job agenda `omnichannel.ai_nudge`
  (`ai_nudge_job.go`, fila própria `ai-nudge:<conversa>`, chave por geração e passo). Sem
  resposta, a IA é chamada com o aviso de RETOMADA e decide mandar uma mensagem curta ou
  `aguardar` (movimento novo, só vale na retomada). Travas: mesma geração, última mensagem da IA,
  rollout com envio automático; nunca passa para humano nem encerra. **Não ligar em número
  pessoal** (o número do usuário não recebe envio automático).
- **Mídia recebida:** a IA já lia áudio/foto/arquivo pela análise de mídia da versão
  (`media_config`, histórico com "[Áudio transcrito]" etc.), mas respondia antes da leitura
  terminar. Agora o dispatch espera até 60 s (`ai_media_wait.go`: reagenda o mesmo dispatch a cada
  4 s enquanto a mídia do lote está baixando ou sendo analisada). Mídia sem leitura entra no
  histórico como "[Imagem recebida, sem leitura disponível]".
- **Simulador com arquivos:** `POST /v1/omnichannel/simulator/channels/{id}/media` (multipart:
  `contact`, `caption`, `file`, até 16 MB). O arquivo vai para a pasta de espera do mock
  (`channel/mock/simulator_media.go`, `sim-media://<token>`) e segue o caminho real: job de
  mídia, disco, análise, IA. As mensagens do simulador trazem tipo e arquivo.
- **Fotos e fichas dos produtos** (migration 0350, `messaging.catalog_media`, bytea por
  enquanto, até 10 MB por arquivo, FK composta com o catálogo): a consulta mostra à IA quais
  itens têm foto ou ficha; ela pede em `"anexos":[{"item","tipo":"foto|ficha"}]`; a guarda
  confere que o item foi consultado e o arquivo existe; foto já mandada não se repete
  (`PlaybookLead.SentMedia`). O envio (`SendService.SendAIAttachments`) copia do banco para o
  disco da conversa e cria a mensagem da IA com anexo (`CreateAIOutboundMedia`, mesma trava de
  geração, chave `ai-reply:<run>:a<n>`), depois do texto. Anexo errado nunca segura a resposta.
  Gerador das fotos (Wikimedia Commons, licença e autor na legenda) e fichas de teste:
  `docs/omnichannel/catalogos-teste/midia/gerar_midia.py` (nada binário no Git).
- Testes: `playbook_style_test.go` (nome e preço repetidos, preço por abordagem, aguardar só na
  retomada, anexos) e o cenário `sem-repetir` em `conversas-motos.json`.
- Dados locais: a versão do "Atendente vendedor" (só no número `simulador`, mock) ganhou
  `media_config` (whisper-1, gpt-4o), `silence` 60 s e as instruções novas de apresentar e
  objeção. As 17 motos de teste têm foto ilustrativa e ficha PDF.

**Terceira rodada (2026-12-15, conversa de teste "Sr Pinto").** O cliente disse que viu uma
custom no Instagram e só recebeu a foto depois de insistir; a IA chamava "Sr Pinto" em quase
toda resposta (a regra antiga só olhava o primeiro nome, "Matheus") e mandava textão em 2 ou 3
mensagens. Agora o livro tem regras de conversa garantidas pelo código
(`playbook_conversation.go`):

- `length {maxMessages 1..3, maxChars 60..240}` (padrão 2 de 160): o prompt pede, a guarda
  devolve o que passar e o fim do turno corta em frases inteiras (`enforceLength`); sobra que
  cabe junta na última mensagem, senão não vai. Na retomada vale uma mensagem só.
- `nameUse` (`raramente` padrão, `nunca`, `livre`): todas as partes do nome contam (Matheus
  e Pinto), com ou sem Sr/Sra/Seu/Dona. Raramente = só se as últimas 4 mensagens da loja não
  usaram, e uma vez na resposta. O código tira o vocativo ("Sr Pinto, ...", "..., Matheus.").
- `photoMode` (`automatica` padrão, `quando_pedir`): produto citado em `itens` leva a foto
  junto se a pessoa ainda não viu (`autoPhotoCalls`, até 2 anexos).
- O texto padrão de escrita pede concisão e proíbe repetir pedido já feito (ex.: print).
- Simulador: a ingestão troca `media_url` pelo caminho interno, então o download do mock acha
  o arquivo pelo id externo `sim-<token>` (antes a foto ficava em "provider indisponível" e a
  IA respondia sem ter lido a imagem). Áudio gravado no simulador vai como ogg/webm (opus).
- **Foco e pergunta repetida:** a IA ficou presa querendo saber como era uma peça da moto que o
  cliente viu. O prompt agora diz o objetivo (a pessoa escolher um produto da loja), que o que ela
  viu fora só serve para escolher o que mostrar e que pergunta sem resposta não se insiste. A
  guarda devolve para a IA uma pergunta parecida com uma das últimas 4 mensagens da loja
  (`repeatedQuestionProblem`, regra leve). "Gerar valor" agora diz o preço quando a pessoa já viu
  as opções e mostrou interesse.
- **Anexos por resposta:** `maxAttachments` no livro (1 a 10, vazio = 2); 10 é o teto de
  segurança para não inundar a conversa. Vale para o pedido da IA e para a foto automática.
- **Esperar depois de foto sem texto:** `mediaWaitSeconds` no livro (0 a 120, padrão 20 em livro
  novo, 0 = desligado). Se a última mensagem da pessoa é foto, vídeo ou arquivo sem legenda, o
  dispatch adia até completar esse tempo desde a chegada (`MediaFollowUpWait` em
  `ai_media_wait.go`); áudio ou texto novo troca a geração e o lote sai junto. O agrupamento
  geral continua em `debounce_ms` (painel: Versões → Avançado, 0,5 a 15 s).
- Testes: `playbook_conversation_test.go`.

**Coexistência (não quebrar o inbox).** O motor novo só roda quando a versão do agente tiver
`playbook.enabled=true`. `'{}'` (padrão de toda versão existente) mantém o cérebro clássico
(`service_triage.go`) sem nenhuma mudança. Desde o caminho A o dispatch real usa o livro quando ele
está ligado (`runPlaybookTriage`); o inbox não mudou.

**Passos do fluxograma e onde estão:**

| Passo                                                                                           | Quem   | Arquivo                                              |
| ----------------------------------------------------------------------------------------------- | ------ | ---------------------------------------------------- |
| 4 entender (leitura estruturada, enums fechados)                                                | IA     | `playbook_reading.go`                                |
| 5 ficha do lead (fatos, vazio nunca apaga)                                                      | código | `playbook_lead.go`                                   |
| catálogo como ferramenta direta (não RAG)                                                       | código | `playbook_catalog.go`, `playbook_catalog_sources.go` |
| 7 nota 0..100 e temperatura (curioso/frio/morno/quente)                                         | código | `playbook_lead.go` (`scoreLead`, `temperatureFor`)   |
| 6 decidir (regras em ordem de prioridade, função pura)                                          | código | `playbook_decide.go`                                 |
| 8 escrever (nível 0 texto pronto, 1 modelo da versão, 2 modelo avançado)                        | IA     | `playbook_writer.go`                                 |
| 9 conferir (preço só do catálogo, desconto ≤ autorizado, tamanho; 1 reescrita, depois rascunho) | código | `playbook_writer.go`                                 |
| orquestração + rastro                                                                           | código | `playbook_engine.go`                                 |

**Livro de regras** (`playbook_config.go`, padrões em `playbook_defaults.go`, coluna
`ai_agent_versions.playbook`, migration 0347): prioridades, campos de qualificação, tentativas,
confiança mínima, opções por vez, tamanho, prazo do vendedor, modelo avançado, tabela de pontos e
faixas, desconto, fechamento, ação → (nível, instrução, texto pronto), comportamentos, retornos.
Versionado como o prompt (publicar/rollback). Campo desconhecido é recusado (o motor não ignora
config em silêncio). **Mudar o fluxo = mudar o JSON; código novo só para um tipo novo de regra,
ação ou sinal** (`playbookRules`, constantes `act*`, `playbookSignals`).

**Decisões:**

- Nota recalculada do zero a cada turno (não acumula): mudar a tabela vale no próximo turno, sem
  migração. `budget_fit` compara o orçamento com o item mais barato disponível encontrado.
- Lead novo sem sinais é **frio**; **curioso** só quando disse que está só olhando e ficou abaixo da
  faixa fria.
- "Responde primeiro, pergunta depois": a decisão leva `ask` (próximo campo faltante); a regra
  `qualificar` só dispara em saudação/outro, para não atropelar uma pergunta do cliente.
- Tentativas sobem com "não gostei" e objeção (`isRejection`). A regra `tentativas` só dispara numa
  recusa depois do limite, e a `objecao` cede a vez a ela no limite: o lead não fica preso em
  "tratar objeção" para sempre, e uma pergunta nova depois de oferecer vendedor é atendida normalmente.
- Curioso (só olhando) não passa pela regra `qualificar`: é atendido sem interrogatório.
- Perguntar não faz o lead voltar de etapa (`qualifyState`): em apresentação continua em apresentação.
- "Parecido" é do mesmo tipo, não só da mesma marca: quando o item pedido está em falta, o motor
  busca também pela categoria dele (`withSameKind`) e ordena as alternativas por proximidade de
  categoria e descrição (`similarTo`). "Mostrar outro" nunca oferece item sem estoque.
- Desconto: oferece o menor entre o pedido e o máximo; desligado → recusa e mostra opção mais barata.
- Fechar pela IA desligado por padrão: "quero comprar" vira passagem para vendedor.
- Catálogo `http`: URL com `{query}`/`{limit}`, cabeçalho de autenticação com segredo cifrado
  (`secretbox`, só escrita, painel vê os 4 últimos), `itemsPath` e mapa de campos com ponto
  (`preco.valor`), preço em formato brasileiro aceito, 2 MB, 8 s, `validatePublicURL` + cliente
  SSRF-safe, sem redirect. Endereço interno é bloqueado: para testar local use fonte `static`.
- `json_object` não envia o schema ao provedor; por isso o prompt da leitura descreve o JSON e o Go
  valida (`llm.Validate`). Intenção fora da lista é erro (1 nova tentativa, depois falha do turno).
- `ai_runs` do simulador guarda só estrutura (intenção, regra, ação, nível, nota), sem texto nem
  dados do cliente. Custo calculado com o modelo da versão (aproximação quando o nível 2 usa outro).

**Atendente-vendedor geral + perfil da loja (2026-12-15, pedido do usuário).** No primeiro teste
real do simulador, o cérebro decidiu certo, mas o texto saiu com o prompt do Tony, que é da Crow
Visuals ("vídeo, foto ou branding?" para quem queria moto). Decisões:

- **O prompt do Tony não é alterado.** Agente novo "Atendente vendedor" (slug
  `atendente-vendedor`, local, criado por SQL): desligado, sem número, versão 1 com a mesma chave e o
  mesmo modelo do Tony, **sem prompt próprio** (`layers='{}'`) e com o livro ligado na loja de motos.
- O comportamento de atendente-vendedor fica **no cérebro**: `playbookSellerIdentity`
  (`playbook_store.go`) vale quando a versão não tem identidade própria. Se a versão tiver uma
  (como o Tony), ela é respeitada e nunca trocada.
- O que muda de loja para loja fica no **perfil da loja**, junto do catálogo
  (`catalog_sources.store`, migration 0348): nome, o que vende, tom, entrega, pagamento, garantia,
  horário, diferenciais e outras informações. Escolher o catálogo é escolher a loja. A escrita
  recebe "Sobre a loja" (`storeBlock`); a leitura recebe "Loja: nome (segmento)".
- **O objetivo é o atendimento fechar a venda sozinho.** O livro padrão vem com
  `closing.aiCanClose=true`. "Quero comprar" e "gostei" levam a `confirmar_pedido` (pergunta a
  forma de pagamento entre as da loja, sem inventar link). O humano entra só quando o cliente pede,
  quando as tentativas acabam ou quando o pedido passa do limite. As instruções de apresentar e de
  tratar objeção agora conduzem ao fechamento. Quem desliga o fechamento no livro volta ao "passar
  para vendedor" (roteiro `fechar-desligado`).
- **Tipo de cliente** (`buyerType` na leitura: decidido, pesquisador_preco, inseguro, com_pressa,
  curioso). Fica na ficha, vale o mais recente, e muda **como** a IA vende (`buyerTypeStrategy`),
  nunca a decisão. Valor inventado vira vazio, sem derrubar o turno.
- Livros já salvos com `aiCanClose=false` continuam como estão: o padrão novo só vale para livro
  novo.

**Rotas** (permissão `omnichannel.agents.manage`, conta do Principal, 404 fora do escopo):
`GET /v1/omnichannel/playbook/default`, `POST /v1/omnichannel/agents/{id}/playbook-simulate`
(aceita `playbook` rascunho e a ficha `lead` do turno anterior; roda mesmo com o livro desligado),
`GET|POST /v1/omnichannel/catalog-sources`, `PATCH|DELETE /v1/omnichannel/catalog-sources/{sourceId}`,
`POST /v1/omnichannel/catalog-sources/{sourceId}/search`. Erros de validação dessas rotas mostram a
mensagem do servidor (`writePlaybookResult`) para o painel dizer o que corrigir.

**Testes da primeira versão:** substituídos pelos testes do redesenho (ver no topo desta seção).
A API fake das motos continua para inspeção: `node docs/omnichannel/catalogos-teste/api-motos/server.mjs`.

**Laboratório local:** removido no redesenho de 2026-12-15 (ver acima).

**No atendimento real + canal Simulador (2026-12-15, caminho A aprovado pelo usuário).**
O usuário quer testar o omnichannel inteiro (atendimento, ficha, funil, Inbox) sem WhatsApp: só o
transporte é de mentira.

- **Dispatch real** (`playbook_dispatch.go`): em `runTriage`, se a versão ativa tem o livro
  **ligado** e o turno é do inbound (`MergeToConv`), o turno roda pelo motor
  (`runPlaybookTriage`). Livro desligado = caminho clássico intocado (o Tony segue igual). O resto
  é o mesmo: `ai_runs` (entrada mascarada `mode=playbook`), `extracted_fields` da conversa,
  `applyFunnelAfterRun`, rollout, handoff e envio pela outbox. Tradução para o dispatch
  (`playbookTriageOutput`): `passar_vendedor`/`encaminhar_setor` viram handoff com o texto escrito
  como aviso ao cliente (`HumanRequested` quando a intenção é `humano`); texto em rascunho (falhou
  duas vezes na conferência) vira handoff **sem enviar** o texto; texto pronto sai com
  `Confidence=1` (a decisão é do código; o portão de confiança do prompt clássico não se aplica,
  a confiança da leitura já é tratada pelo livro). Catálogo indisponível não derruba o turno: o
  motor segue sem catálogo e a conferência barra preço inventado.
- **Ficha do lead no card** (migration 0349, `lead_cards.playbook_lead`, `playbook_lead_store.go`):
  lida do card mais recente do contato neste agente, gravada só no card aberto. Sem funil ligado
  não há card, então a ficha recomeça a cada turno (os fatos voltam do histórico): **o livro no
  atendimento real pede funil ligado na versão**.
- **Card anda com a ficha:** a etapa proposta é o estado da ficha quando o funil tem etapa com a
  mesma chave; os campos são a ficha em texto (nome, cidade, necessidade, origem, orçamento,
  prazo, produto_interesse, tipo_cliente, temperatura, nota), só os que o funil declara. O funil
  padrão do vendedor está em `playbook_funnel_test.go` (`playbookSellerFunnel`, validado por
  `normalizeFunnelConfig`; `PLAYBOOK_FUNNEL_OUT=arquivo` grava o JSON). "Venda fechada" é marcada
  por uma pessoa: a IA leva até "Aguardando pagamento".
- **Canal Simulador** (`simulator.go`, `http_simulator.go`, permissão `omnichannel.agents.manage`,
  só números `provider='mock'` ativos da conta; outro id = 404):
  `GET /v1/omnichannel/simulator/channels`, `GET .../channels/{id}/chats`,
  `GET .../channels/{id}/chats/{conversationId}/messages`, `POST .../channels/{id}/messages`
  (`{contact?, text}`; sem contato = cliente novo) e `POST .../channels/{id}/clear`. A mensagem entra
  por `InboundService.Ingest(conta, "mock", ...)`, o mesmo caminho de um webhook. Cliente novo não
  tem nome **nem telefone** (decisão do usuário: o contato é um lead, como um de Instagram ou site):
  a identidade é `sim-` + 12 dígitos (campo `contactId` do payload do mock) e o atendente descobre o
  nome e pede o número.
- **Limpar testes** apaga as conversas do número de teste (mensagens, cards, dispatches etc. em
  cascata) e os contatos que só existem nele. Antes, anula as referências das FKs compostas
  `(account_id, conversa)` com `SET NULL` (`contact_intelligence`, `contact_notes`,
  `contact_touchpoints`): o `SET NULL` do Postgres tentaria anular `account_id` (not null) e o
  delete falhava. Também apaga `customer_data_outbox` e `intelligence_decision_acceptances`
  (RESTRICT). `ai_runs` ficam (uso e custo da conta).
- **Montagem local** (SQL no banco local, sem seed versionado): conta cliente "Moto Center
  (teste)" na mesma organização (módulos core e omnichannel), número `simulador` (provider mock,
  "Simulador (teste)") na conta Crow Visuals com vínculo de canal para o cliente, perfil de
  automação cliente → número → "Atendente vendedor" e o funil do vendedor na versão 1.
  `automation_profiles` é único por conta+cliente **e** por conta+número: por isso o simulador
  precisou de um cliente próprio, sem mexer no perfil do Tony/mk-teste.
- **Verificado ponta a ponta (local):** "oi, vcs tem a classic 350?" entrou pelo mock, a IA
  respondeu pelo livro com o preço do catálogo, o card abriu em "Em apresentação"; "sou o rafael.
  gostei, quero comprar" levou a `confirmar_pedido`, card em "Aguardando pagamento" com nome Rafael
  e nota 40. Testes de integração do inbound com IA, do funil e do "devolver para IA" passaram num
  banco descartável. O `customer_data_outbox` do teste ficou `dead` (ponte de dados do cliente
  indisponível no local): nada chegou ao CRM.

**Teste manual do usuário no Simulador (2026-12-15): cérebro e escrita reprovados.** Nenhuma
conversa passou da primeira mensagem, porque as três terminaram com a conversa na fila humana
(`queued`), onde a IA para de responder. Diagnóstico pelos `ai_runs`. A decisão foi do código nos
três casos; as regras é que estavam pobres:

1. "eu quero uma moto boa, nova ou seminova tanto faz" → leitura `produto` → `sugerir_opcoes` com
   as 3 primeiras motos da busca (ordem arbitrária). O texto falhou duas vezes na conferência
   (limite de 600 caracteres ou preço que não bate, como parcela) e **rascunho virou handoff**
   (`playbookTriageOutput`). Nada foi descoberto antes (nome, origem, uso, orçamento).
2. "gostaria de falar com carlos" → `humano` → `passar_vendedor` direto. Ninguém conferiu se
   existe um Carlos, nem perguntou quem é a pessoa e o motivo. A escrita prometeu "10 minutos"
   (não está em lugar nenhum).
3. "pedir a pizza e a coca" numa loja de motos → `outro_assunto` → `encaminhar_setor` para um
   setor que não existe.

Regras pedidas pelo usuário (anotadas para a próxima rodada):

- Texto reprovado na conferência **nunca** vira humano: cai numa resposta segura do próprio
  código (sem preço) e o atendimento continua.
- Pedido genérico ("uma moto boa") primeiro descobre (uso, orçamento, nome, de onde veio), sem
  interrogatório. Quando o cliente diz "tanto faz", a sugestão segue uma ordem definida pela
  loja: produto carro-chefe/destaque do momento, produto com muito estoque, etc. (prioridade no
  catálogo + regra no livro, nunca escolha da IA).
- Pedir uma pessoa pelo nome: conferir se ela existe na equipe; se existir, pegar nome e motivo
  antes de passar para ela; se não existir, dizer isso e perguntar como ajudar. Nunca prometer
  prazo nem nome que não estejam cadastrados.
- Outro assunto: só encaminhar para um setor que exista; se a loja não faz aquilo, dizer o que a
  loja faz e voltar para a venda.
- O contato é um lead, não um telefone: o simulador não deve inventar número. Se o contato não
  veio do WhatsApp ou não tem número (Instagram, landing page...), o fluxo pede o número da
  pessoa. A identificação por canal será resolvida depois; o pedido do número entra no fluxo já.

**Ordem combinada / pendências:**

1. Feito: motor, livro, catálogo, simulador e rotas (back).
2. Feito: painel (seção do livro na versão, aba Catálogos, simulador com rastro; ver
   `web/app/components/omnichannel/AGENT.md`). Catálogos fake (roupas, carros, serviços) e roteiros
   de clientes fake em `docs/omnichannel/catalogos-teste/`. No banco LOCAL foram criados por SQL o
   agente "Teste livro de regras" (desligado, sem versão, sem número) e os 3 catálogos `static`
   (conta Crow Visuals), depois a "Loja de motos (teste)" (17 motos, `static`, exportada da API fake).
   Falta só o usuário escolher chave/modelo e criar o livro no painel.
3. Feito (2026-12-15): canal Simulador com o atendimento real (Inbox, funil, card, handoff) e
   "Limpar testes". As conversas de teste se distinguem pelo número "Simulador (teste)" e pelo
   cliente "Moto Center (teste)".
4. Feito (2026-12-15): livro ligado no dispatch real, ficha no card (`lead_cards.playbook_lead`).
5. Passo 6 de envio: retornos agendados (sem disparo automático no número pessoal) e link de pagamento.
6. Por último: fluxograma editável no painel, gerado a partir do livro.

**Dificuldades e erros registrados:**

- `containsString` e o padrão de UUID já existiam no pacote (`service_actions.go`,
  `omnichannelUUIDPattern` em `service.go`): a primeira versão duplicava os dois e não compilaria.
- O erro genérico `ErrValidation` do módulo esconde o motivo ("confira os campos"); as rotas do
  livro usam `writePlaybookResult`. Salvar a versão com livro inválido ainda devolve a mensagem
  genérica: o painel valida antes.
- As conversas simuladas da loja de motos (2026-12-14) acharam 4 erros de decisão, já corrigidos e
  cobertos por teste: (1) "parecido" da Himalayan (aventura, sem estoque) trazia Hunter/Classic/Bullet
  só por serem da marca, e "mostrar outro" chegou a oferecer a própria Himalayan sem estoque;
  (2) quem disse "só olhando" recebia pergunta de qualificação; (3) objeção repetida nunca chegava
  ao limite (a regra `objecao` vem antes de `tentativas`) e, depois do limite, toda mensagem virava
  "oferecer vendedor"; (4) a pergunta de qualificação fazia o lead voltar de "em apresentação" para
  "em qualificação". Lição: teste de regra isolada não pega interação entre regras; manter as
  conversas de ponta a ponta como regressão.
- Ponto em aberto para o usuário decidir (não alterado): com a tabela padrão, quem tem prazo de
  7 dias e diz "quero comprar" fica com 65 (morno, quente é 70). A passagem para vendedor acontece
  do mesmo jeito; só a temperatura do card fica morna.
- Painel antigo que publica versão sem o campo `playbook` grava `{}` (mesmo comportamento das
  Situações): o painel novo sempre envia o livro.

## Cérebro 100% Go e mapa do cérebro (2026-12-12, local, sem deploy)

- **Um cérebro só, em Go.** O executor n8n (`OMNI_AI_EXECUTOR`, `brain_executor`, `brain_gateway`,
  `media_analysis_gateway`, `ai_tool_gateway`) foi removido. O dispatch chama o provider direto,
  com o loop de ferramentas em `ai_brain_loop.go` + `ai_tool_executor.go` (até 4 chamadas por turno).
  RAG é a ferramenta `knowledge.search`: só roda com a ferramenta habilitada **e** pelo menos uma
  base vinculada ao agente. Análise de mídia é nativa (`media_analysis.go`).
- **Customer Intelligence removida** (módulo `customerintelligence`, bridge, `intelligence_outbox`
  job, claims e os campos `customerIntelligenceMode/FailurePolicy` da policy de binding). Vai voltar
  como "RAG do cliente", em outro desenho. As tabelas e colunas antigas (`messaging.intelligence_outbox`,
  colunas da policy, schema `intelligence.*`) continuam no banco: o reset por conexão ainda limpa
  `intelligence_outbox`. Apagar numa migration própria quando o RAG do cliente for desenhado.
- **Situações do prompt** (`prompt_situations.go`, coluna `prompt_situations` da versão): blocos
  "quando acontecer X, faça Y" por etapa do funil/palavra-chave, injetados na seção 10 do prompt.
  O editor do front espelha a validação Go (`app/domain/omnichannel/prompt-situations.ts`).
- **Mapa do cérebro.** `brain_map.go` + `brain_map_nodes.go` descrevem o fluxo real (raias,
  nós, decisões e saídas), com a função Go de cada passo. `GET /v1/omnichannel/brain?agentId=`
  (`brain_status.go`, permissão `omnichannel.agents.manage`, `settings.manage` ou `audit.view`)
  devolve o mapa + o status vivo da conta (rollout, provider, limite, versão, funil, situações,
  ferramentas, RAG, mídia), usando as mesmas regras do fluxo (`ActiveAgentForInstance`).
  **Regra:** mudou o fluxo do dispatch, atualize `brain_map_nodes.go` (e `brainMapVersion`).
  `brain_map_test.go` falha se uma função citada sumir ou se o grafo ficar inconsistente.
- **Atenções que o mapa mostra:** a resposta não espera a análise de mídia terminar (ela roda em
  paralelo; a mídia só entra no histórico quando já analisada); `LimitReader.Resolve` hoje sempre
  devolve ilimitado; sem linha em `messaging.rollout_configs` o modo é `active`.
- `workflowContractVersion` e as variáveis `OMNI_N8N_*`, `OMNI_LLM_GATEWAY_URL` e
  `OMNI_MEDIA_GATEWAY_URL` não são mais lidas (a VPS ainda as tem no `.env.production`: inofensivas,
  limpar). `OMNI_INTERNAL_API_BASE_URL` continua (mídia de saída).
- Passo 5 (a fazer): mostrar o caminho de uma conversa real no mapa a partir de `ai_runs`; o
  board já aceita `highlight`.

## Envio de anexos, reenvio e fotos de perfil (2026-12-10, local, sem deploy)

- **Destino sem telefone:** grupo (`@g.us`) e Instagram não têm `contact_phone`. O worker
  aceita `ToPhone` ou `ToExternalID`; a Evolution recebe o JID do grupo em `number`. Antes,
  todo envio a grupo pelo painel morria como `outbound: instancia ou destino ausente`.
- **Falha nunca muda:** falha terminal grava `provider_error_code` (`no_instance`,
  `no_destination`, código do provedor ou `send_failed`); o painel traduz em `failureReason`.
- **Reenviar:** `POST /v1/omnichannel/conversations/{cid}/messages/{mid}/resend` (RBAC de
  reply + escopo de compose; 404 fora do escopo). Só mensagem humana `FAILED` volta a
  `PENDING` com job novo no outbox, na mesma transação; duplo clique gera um job. A mídia já
  está em disco, não sobe de novo.
- **Mídia pela Evolution:** a Evolution valida `media` com `isURL` exigindo TLD; a URL interna
  assinada (`http://api:8080/...`) era recusada com 400 antes do download, e todo anexo do inbox
  falhava (só texto saía). Com `MediaPrivate`, o adapter baixa a URL interna e envia o arquivo em
  base64 no corpo JSON, gerado em streaming (`jsonWithBase64Field`), mantendo legenda e citação.
  Regressão coberta por `TestSendMessage_PrivateMediaGoesAsBase64` e pela bateria
  `qa-bot/omnichannel_send_battery.py`.
- **Resposta citada pela Evolution:** `quoted` vai só com `key.id`, sem `message`. Assim a
  Evolution busca a mensagem original no banco dela e cita com a key completa (`remoteJid`/`@lid`,
  `fromMe`, `participant`). Com `message`, o Baileys monta `contextInfo` sem `participant` e o
  WhatsApp descarta a citação em silêncio (a resposta chega solta). A bateria
  `qa-bot/omnichannel_send_battery.py` (caso "resposta citada") confere o `contextInfo` gravado.
- **Encaminhar mídia:** copia o arquivo já gravado (`SaveCopy` pela `media_storage_key`); antes
  tentava baixar o endpoint autenticado do painel e falhava calado. Falhas vão para o log e o
  motivo volta em `failureReason`.
- **Recentes do Encaminhar:** como no WhatsApp, são as conversas para onde o próprio número enviou
  por último (painel ou aparelho; IA não conta), não as que só recebem (grupo de promoção
  silenciado/arquivado nunca entra). A conversa expõe `lastOwnOutboundAt` (subconsulta sobre
  mensagens visíveis, respeita reset de histórico; índice parcial 0344) e
  `GET /conversations?sort=ownOutbound&limit=N` lista só essas, por esse envio, sem paginação
  (com `before` responde 400). Teste: `conversation_own_outbound_integration_test.go`.
- **Fotos de perfil:** `avatar_refresher.go` consulta em lotes de 15 a cada 3 min as conversas
  WhatsApp de instâncias ativas sem foto ou com consulta > 24 h (o CDN expira). Capacidade
  opcional `channel.ProfilePictureProvider`; Evolution implementa
  (`/chat/fetchProfilePictureUrl`). API oficial da Meta não expõe foto de contato: fica com
  iniciais. Só leitura; nada é enviado ao contato. Migration 0343
  (`conversations.contact_avatar_checked_at`).

## Funil de leads (2026-12-10, local, sem deploy)

Plano e decisões: `docs/omnichannel/QUALIFICACAO_LEADS_E_FUNIL.md`. Migration `0340`.

- **Configuração**: `ai_agent_versions.funnel_config` (jsonb, `{}` = sem funil), salvo junto com a
  configuração do agente (`PUT agents/{id}/configuration`). `funnel_config.go` normaliza
  (`DisallowUnknownFields`, chaves `^[a-z0-9_]{1,40}$`, primeira etapa `open`, inatividade
  apontando para etapa `lost`, limites 12 etapas / 60 dados / 15 por etapa / 30 objeções / 720 h).
  `color` da etapa é opcional e só aceita chaves da paleta (`funnelColors`); é apenas visual.
- **Prompt**: `appendFunnelInstructions` acrescenta "## 10. Funil de atendimento" (etapas, dados
  a descobrir, estado atual do card, objeções) e o schema ganha `funnel{stage_key, stage_reason,
fields{value,evidence}}` só com funil ativo. A IA **propõe**; `toProposal` descarta etapa/campo
  fora do treinamento (lista em `rejected`, mostrado no simulador).
- **Aplicação** (`ApplyAIFunnel`, depois do commit da triagem, só no caminho nativo): trava o card
  aberto do contato; cria na 1ª etapa se o contato nunca teve card; ignora card de outro agente;
  mescla campos sem tocar nos de `source=user`; recusa mudança de etapa se `manual_at` > início
  da execução (evento `ai_rejected`); etapa terminal encerra. Erro só gera warning: não derruba
  a resposta da IA.
- **Tabelas**: `messaging.lead_cards` (1 aberto por contato: índice único parcial; `revision` para
  concorrência) e `messaging.lead_card_events` (append-only; ator ai/user/system).
- **Rotas** (visibilidade igual à do inbox via `appendConversationVisibility`; ver =
  `conversations.view`+grant view; escrever = `conversations.reply`+grant reply; outra conta = 404):
  `GET funnels`, `GET funnels/{agentId}/board?status=open|closed|all&search=`,
  `GET funnels/{agentId}/stats?days=`, `POST lead-cards` (iniciar/reiniciar manual),
  `GET lead-cards/{id}`, `POST lead-cards/{id}/move` (`revision`; 409 `lead_card_conflict`),
  `PATCH lead-cards/{id}/fields`, `POST lead-cards/{id}/notes`,
  `GET conversations/{id}/lead-card`.
- **Inatividade**: `StartFunnelInactivityScheduler` (10 min) encerra na etapa configurada quando a
  última mensagem é NOSSA há mais de N horas e não houve ação manual recente. **Nunca envia
  mensagem** (número pessoal do dono; ver plano). Não adicionar follow-up aqui.
- **Testes**: `funnel_config_test.go` (unitário) e `funnel_integration_test.go` (schema real,
  banco descartável): `scripts/dev/test-funnel-integration.sh`.

## Direção vigente — MVP de automação (2026-07-21)

O recorte prioritário atual é
`docs/omnichannel/MVP_AUTOMACAO_ATENDIMENTO.md`: somente WhatsApp, sem resposta pelo painel,
com IA iniciando o primeiro atendimento, sugerindo encerramento e transferindo para humano.
A primeira versão da página `/omnichannel/automacao` e sua API base estão implementadas em
`automation_model.go`, `automation_store.go`, `automation_service.go` e
`http_automation.go`, com migration `0228_messaging_automation_profiles.sql`.

Contrato do MVP-01:

- um perfil por cliente e um número por cliente;
- cliente vem do mesmo catálogo permission-scoped de `/v1/tenants` usado pelo Calendário, mas o
  adapter solicita `ListInput.ModuleID="omnichannel"`; somente contas com
  `core.account_modules.enabled=true` para o módulo aparecem e um `clientId` fora desse catálogo
  continua retornando 404;
- perfil estratégico continua autoritativo em `calendar.client_profiles` e chega somente pelo
  adapter de composição `platform/app/omnichannel_calendar_adapter.go`; é proibido SQL direto;
- profile aponta para a instância lógica, portanto Evolution e WhatsApp Cloud reutilizam o vínculo;
- o perfil habilitado é obrigatório para cada número; não existe fallback para agente global.
  Perfil ausente/desabilitado ou instância inativa falha fechado antes do modelo, antes da outbox e
  imediatamente antes do provider;
- desligar o perfil é o kill switch autoritativo: incrementa a lease, cancela dispatches e saídas
  pendentes e tira conversas de `ai_active` no mesmo commit;
- JID WhatsApp `@g.us` é grupo, não contato: permanece visível no inbox separado de pessoas, não
  cria identidade de CRM e nunca chama triagem, análise multimodal ou envio por IA;
- encerramento automático nasce desligado. Threshold e gates são configuráveis, mas
  `conversations.ai_generation` válida é uma invariante obrigatória e não pode virar toggle;
- `PUT /v1/omnichannel/agents/{id}/configuration` é o salvamento simples do MVP: normaliza,
  persiste e ativa a configuração no mesmo commit. O banco mantém versões para auditoria e
  rollback, promove um draft idêntico quando existir, arquiva drafts antigos e não cria nova
  versão quando o conteúdo já é o ativo. As rotas draft/publish permanecem apenas compatíveis;
- nenhuma migration é aplicada, container reiniciado ou workflow importado por consequência
  desta fase. Essas ações precisam de autorização e alvo explícitos.

### Incidente de rollout — sessão duplicada e perfil ausente (2026-07-22)

- Sintoma: webhook e mensagens inbound chegavam em produção, mas não existiam `ai_dispatches` ou
  `ai_runs`; a visão geral mostrava zero clientes configurados e a conversa estava
  `human_active`.
- Causa provada: o agente só foi publicado depois das mensagens de teste, nenhum
  `messaging.automation_profiles` vinculava cliente+número+agente e mensagens anteriores enviadas
  pelo aparelho (`origin=provider_device`) fizeram takeover humano. O mesmo número também estava
  conectado em Evolutions independentes local e produção.
- Correção operacional: criar/habilitar o perfil somente após número e agente estarem prontos;
  manter um único ambiente consumidor por número; parar o outro ambiente preservando volumes;
  encerrar a conversa de teste antes de validar um novo inbound.
- Diagnóstico preventivo: correlacionar nesta ordem `webhook_events/messages → conversations.state
→ automation_profiles → ai_dispatches → ai_runs → outbox`. Webhook 202 sozinho não prova que a
  automação estava elegível, e ausência de dispatch significa gate anterior ao n8n.

Contrato do MVP-02:

- `brain.request/result.v3` acrescenta `close` e metadados de handoff; `brain.v2` permanece
  aceito por versões antigas e nunca pode encerrar conversa;
- a IA apenas propõe `close`; somente `SystemTryAutoClose` pode persistir `closed`;
- o fechamento final, a mensagem de despedida e sua outbox são atômicos sob lock da conversa;
- fechamento automático habilitado, confiança, campos obrigatórios, pedido humano e assunto
  sensível são gates configuráveis por perfil; `ai_generation` válida é sempre obrigatória;
- cada tentativa de close é auditada em `messaging.ai_close_evaluations` (migration `0229`),
  sem prompt, chave ou conteúdo da conversa;
- `fromMe` novo faz takeover no mesmo commit da mensagem; duplicata/eco nunca incrementa de novo;
- `handoff` usa `messaging.handoffs`; o n8n não escolhe fila, não muda estado e não envia canal;
- cards operacionais consultam `/v1/omnichannel/automation/attendances` e projetam do PostgreSQL
  conversas `ai_active`, `human_active` e handoffs parados, com contagem/preview limitado das mensagens
  inbound posteriores à última resposta. `pause-ai` cria handoff auditado e invalida a lease;
  `reply-with-ai` fecha o handoff, volta para `ai_active` e cria dispatch/outbox para as mensagens
  já persistidas no mesmo commit. Em `human_active`, a mesma ação autenticada permite ao operador
  devolver a conversa à IA quando há inbound pendente. Nenhuma dessas ações chama n8n ou Evolution diretamente;
- `Retomar nas próximas` continua usando `PATCH /conversations/{id}/status` com `CLOSED` somente
  quando não há mensagem pendente. O inbound seguinte reabre pelo fluxo canônico.
- `reply-with-ai` é uma ordem manual autenticada para uma resposta: o dispatch marca `ForceReply`,
  ignora `min_confidence`, `max_ai_turns`, `needs_human`/`close` sugeridos pelo modelo e reforça no
  prompt que `reply_draft` deve ser preenchido. Não ignora configuração ausente, falha do provider,
  limite mensal, schema inválido, resposta vazia, escopo tenant nem lease de `ai_generation`;
- modelos OpenAI-compatible legados podem aceitar chat e aparecer em `/models`, mas rejeitar
  `response_format=json_object` com HTTP 400. O client tenta uma única vez sem essa dica e mantém a
  validação do JSON Schema no Go; outros status não repetem a chamada e nenhum corpo de erro é logado;
- motivos de parada permanecem específicos de ponta a ponta. `max_ai_turns` gera handoff
  `max_turns`, confiança abaixo do mínimo gera `low_confidence` e limite mensal cai em `policy`.
  A projeção dos cards recupera handoffs antigos rotulados incorretamente consultando o último
  `ai_run`, e expõe confiança/mínimo/máximo sem prompt ou conteúdo adicional.
- `max_ai_turns=0` significa **sem limite de respostas automáticas** de ponta a ponta. O default
  do schema, a normalização da policy e a UI devem preservar zero; somente valores positivos
  aplicam o gate `max_turns`.
- ocultação de contato é uma supressão lógica account-scoped em
  `messaging.contact_suppressions`: remove o contato e suas conversas das projeções do inbox,
  CRM e automação sem apagar auditoria. `clearHistory=true` avança o cutoff; depois de restaurar,
  apenas mensagens posteriores ao cutoff reaparecem. A gestão exige o grant explícito
  `omnichannel.conversations.privacy.manage`; nem `platform_admin` ignora esse gate.
- `AIVersionInput.minConfidence` distingue campo ausente de `0`: ausente aplica o default `0.65`;
  zero é configuração explícita válida e significa não interromper resposta automática por confiança.

### Roteiro técnico anterior

O roteiro executivo atual é
`docs/omnichannel/PLANO_TECNICO_EVOLUCAO.md`. O plano F0–F14 acima continua como histórico
do port e dos contratos já entregues. Para qualquer tarefa neste módulo, o Codex deve usar
as skills pessoais `$principios-engenharia` e `$omnichannel-hibrido` e ler este AGENT antes
de alterar código. A execução E0–E10 é detalhada em
`docs/omnichannel/evolucao/README.md`: um agente executor recebe o contrato comum e somente o
pacote atômico autorizado; ler uma fase inteira não concede permissão para implementá-la inteira.

### Fronteira Go/PostgreSQL x n8n

Desde 2026-12-12 o atendimento por IA não passa pelo n8n (ver "Cérebro 100% Go"). O workflow
`omnibrain0000001` da VPS fica parado até decisão do dono; não editar sem aprovação. A regra
continua: nada fora do Go envia para canal ou grava no banco do produto; resposta sai só por
mensagem `PENDING` + outbox.

O cofre `messaging.ai_credentials` e global por conta e pode ser consumido por
outros modulos somente por fachada server-side explicita, injetada no composition
root. O Omnichannel nao consulta schemas desses consumidores e o segredo nunca
entra em views HTTP, logs ou configuracoes de workflow.
Para consumidores server-side da mesma organizacao, uma credencial pertencente a
account agencia ativa pode atender accounts clientes ativas com a mesma
`organization_id`, mas somente quando a owner e a conta-agencia canonica (ativa mais
antiga, desempate por id). A rota nativa continua account-scoped. A superficie neutra
`/v1/assistant/ai-credentials` lista credenciais proprias e herdadas mascaradas com
`ownedByAccount`, `ownerName` e `readOnly`; GET/models aceita gestores das superficies,
enquanto criar/rotacionar/importar/excluir exige administracao transversal e muta apenas
a conta ativa. A fachada de runtime aplica o mesmo escopo canonico e nunca devolve a chave.
As FKs RESTRICT da migration `0284` impedem excluir credencial ainda referenciada por
Automation ou pela analise de atendimentos, sem o Omnichannel consultar schemas consumidores.

### Devolver para IA (2026-12-09)

`POST /v1/omnichannel/conversations/{id}/resume-ai` (`Store.ResumeAI`): o operador devolve uma
conversa assumida por humano (inclusive resposta pelo celular) para o agente. Tira o dono, fecha
handoffs, vai para `ai_active` e, se a ultima mensagem e do cliente, enfileira a IA para ela.
Exige agente ativo na instancia (senao 409) e recusa grupos/encerradas. Auditoria `AI_RESUMED`
(migration 0336). Teste: `store_resume_ai_integration_test.go` (banco descartavel
`omni_resume_test_*`, schema copiado do local). No front, o cabecalho mostra "Devolver para IA"
quando `aiStatus === "human"` e esconde o "Assumir" nesse caso.

### Ligar a "IA geral" é complexo demais (incidente na VPS, 2026-12-12; a simplificar)

O botão "IA geral" só salva `automation_profiles.enabled`. A IA só atende quando **todas** as
condições abaixo valem (`AutomationBindingReadiness` e `ActiveAgentForInstance`). Hoje cada uma
fica numa tela diferente, e o erro mostra só a primeira que falhou:

1. **Perfil** do cliente apontando para número + agente: Configurar → Atendimento.
2. **Vínculo vigente** número ↔ mesmo cliente (`channel_client_bindings`): Configurar → Avançado →
   Clientes por canal. Sem ele: "O numero precisa ter um vinculo ativo com o mesmo cliente do
   perfil de automacao" (409 `automation_binding_mismatch`).
3. **Agente ativo**, com chave e versão publicada (provider + modelo): Configurar → IA. Sem isso:
   409 `automation_not_ready`.
4. **Número ativo** (`whatsapp_instances.is_active`).
5. A conversa precisa estar com a IA, não em `human_active`. Conversa assumida por humano só
   volta com "Devolver para IA".

Incidente: o local funcionava porque o vínculo foi criado lá em 2026-12-09. Na VPS o vínculo não
existia e o agente estava desativado, e configuração não vai no deploy. Foi corrigido direto no
banco da VPS, numa transação que reproduz a API (vínculo + evento `created` com o usuário dono,
agente ativado, perfil ligado), com a checagem de prontidão antes do commit. A chamada pela API
com o login do usuário foi negada pela permissão.

**Simplificar (princípio 5 da skill, aviso acionável inline):**

- Ao ligar a IA geral, a API deve devolver a lista do que falta, e não só o primeiro erro.
- O próprio toggle deve oferecer cada correção, pela mesma API canônica: "Vincular este número a
  <cliente>" e "Ativar o agente <nome>".
- Se o número não tem vínculo e quem liga pode gerenciar o número, o vínculo pode ser criado no
  mesmo clique, com confirmação.
- Mostrar no cabeçalho por que a IA não responde em uma conversa (humano, sem vínculo, agente
  desligado).

**Diferenças de ambiente que confundem o diagnóstico:**

- Até 2026-12-12 a VPS usava `OMNI_AI_EXECUTOR=n8n`; a partir do próximo deploy só existe o
  caminho Go (o funil passa a valer na VPS também).
- O número pessoal (final 8129) está conectado na VPS à Evolution (Omnichannel) **e** à WAHA
  (robô da Automação). Não existe trava entre os módulos: com os dois ligados, o cliente recebe
  duas respostas. Regra operacional: ligar só um deles por número.

### IA calada depois do vinculo do numero (corrigido 2026-12-09)

- Conversa criada antes de existir o vinculo do numero ficava `unresolved` para sempre: o
  `on conflict` do inbound nao atualizava o vinculo, e a trava final `aiOutboundAllowedTx`
  descartava a resposta da IA (cancelava com `conversation_takeover`). Agora o inbound e o
  `ResumeAI` adotam o vinculo vigente quando a conversa esta `unresolved`.
- `UpsertAIDispatch` reaproveitava ate dispatch `cancelled` como "ja processado"; a mensagem
  nunca mais era respondida. Dedup agora ignora `cancelled` (o estado `ai_active` continua
  sendo checado antes).
- Coberto por `store_resume_ai_integration_test.go` (falha sem cada correcao).
- `TestTakeConversationE5` ja falhava: o schema minimo dele nao tem `messaging.ai_reply_drafts`.

### Realtime por usuário (implementado em 2026-12-09)

O inbox recebe a mensagem e a conversa prontas pelo socket, só para quem pode vê-las; o front
aplica sem refetch. A projeção é `realtime_projection.go`, que **reusa** `GetVisibleConversation`/
`GetVisibleMessage`: qualquer mudança de regra de visibilidade no REST vale automaticamente para
o socket. Não duplicar a regra em outro lugar. Novo evento de domínio deve publicar
`message.updated`/`conversation.updated` só com ids (`messageChangedEvent`), depois do commit.
Desenho, custos, limites, chave de emergência e alertas: `docs/omnichannel/REALTIME_POR_USUARIO.md`.

### Saúde do módulo para a observabilidade (2026-12-09)

- `health.go` (`Service.HealthSnapshot`): retrato agregado de IA, WhatsApp e fila, gravado a cada
  60 s pelo coletor `platform/app/omnichannel_health.go` em `obs.system_samples` (`source='omnichannel'`).
  Só contagens e ids, nada de conteúdo. Toda consulta nova ali tem de ser agregada e usar índice
  (0337 criou `ai_runs(created_at)` e o parcial de conversas `ai_active`).
- `store_connection_state.go`: `messaging.whatsapp_instance_connection_state` é o último estado de
  conexão observado (webhook de conexão + checagem de status do painel). Escreve só quando muda ou
  a cada 60 s. É o que permite alertar "número desconectado com usuários com acesso" sem chamar o
  provider.

### Reacoes — evento canonico (2026-12-09)

- `channel.EventMessageReaction` + `channel.ReactionUpdate` sao o contrato: o adapter so traduz o
  payload do provider (Evolution: `reactionMessage`); o dominio nao conhece o formato dele.
- A fonte autoritativa e `messaging.messages.metadata_json.reactions` (`store_reactions.go`): um ator
  tem uma reacao por mensagem, emoji vazio remove, evento mais antigo que o gravado e ignorado.
  Eco do painel e do aparelho compartilham o ator `wa:self` (idempotente).
- `POST .../reaction` responde 204, envia ao provider e grava no banco; ambos publicam
  `message_changed`. Reacao nao cria mensagem nem conversa. Meta Cloud ja traduz (inbound
  `reaction` e `SendReaction`); WAHA: so falta o adapter traduzir para `ReactionUpdate`.
- Teste de banco: `OMNI_REACTION_TEST_DATABASE_URL` (roda em transacao revertida).

### Canais e CRM

- Evolution é a ponte do piloto; WhatsApp Cloud API é o destino oficial.
- Um número só pode ter um provider ativo. Nunca Evolution e Cloud API simultâneas.
- Instagram possui adapter e workflow próprios para DM/comentários, compartilhando inbox,
  contatos, identidade, touchpoints, cérebro e regras de handoff.
- `messaging.contacts` é a entidade CRM; telefone não é identidade universal.
- `contact_identities`, `contact_touchpoints` e `contact_notes` são autoritativos.
- Cliente existente vem de regra/CRM/ERP, nunca de inferência livre do modelo.
- Landing page, campanha, anúncio e UTMs entram como touchpoints persistidos pelo Go.

### Troca de API: Evolution ⇄ API oficial da Meta (migration 0341, 2026-12-10)

Um número (instância lógica) troca de provider sem perder conversas, contatos, funil nem regras.

- **Identidade estável:** o `wa_id` da Meta vira o JID `<dígitos>@s.whatsapp.net`
  (`meta_whatsapp.ContactJID`), o mesmo da Evolution. No ingest, `instance_scope_key` é
  normalizado para o `instance_name` (o evento Meta chega com o `phone_number_id`). Resultado:
  a mesma conversa continua depois da troca (coberto pelo teste de integração).
- **Credenciais estacionadas:** `messaging.whatsapp_instance_provider_credentials`
  (PK account+instância+provider). A credencial ativa continua em
  `whatsapp_instances.credentials_ciphertext`; a de cada provider inativo fica guardada aqui.
  `SwitchInstanceProvider` (uma transação, `FOR UPDATE`) estaciona a atual, restaura a do
  destino, exige `expectedProvider` igual ao atual (senão 409 `provider_changed`) e audita
  `WHATSAPP_INSTANCE_PROVIDER_CHANGED`. Meta sem config salva → 409 `provider_not_configured`.
- **Config Meta:** `SaveMetaCloudConfig` sempre estaciona; só troca a ativa se o número já está
  na Meta. Segredos em branco mantêm os atuais; verify token em branco é gerado e devolvido uma
  única vez (`generatedVerifyToken`). Ids precisam ser numéricos. Audita `..._CLOUD_CONFIGURED`.
- `SetInstanceCredentials` (campo de credencial da Evolution) recusa instância Meta, para não
  sobrescrever o token.
- **Rotas** (`http_whatsapp_cloud.go`, gestão de número): `GET|PUT .../instances/{id}/meta-cloud`,
  `POST .../meta-cloud/check` (saúde do número na Graph), `/register` (PIN de 6 dígitos),
  `/subscribe` (assina o app na WABA; com `OMNI_PUBLIC_WEBHOOK_BASE_URL` https usa
  `override_callback_uri`), `POST .../instances/{id}/provider` e os templates GET/sync.
  Erros da Graph voltam como 502 com código seguro `meta_<code>` + dica em português; o texto
  da Meta nunca é repassado.
- **Inbox:** `GET /conversations/{id}/channel-state` (provider, capacidades, janela 24 h) e
  `GET /conversations/{id}/templates` (só APPROVED, corpo e nº de variáveis).
- **Templates:** gravados como `TEXT` + `metadata.whatsappTemplate` (o check do banco só aceita
  TEXT/IMAGE/AUDIO/VIDEO/DOCUMENT); o worker os despacha como `TEMPLATE`.
- **Mídia de saída na Meta:** URL interna assinada → `MediaPrivate` → o adapter baixa e sobe em
  `/{phone}/media` (limite 100 MB). Não precisa de URL pública.
- **Falhas:** `MarkMessageFailed` grava `provider_error_code` (`window_closed`,
  `template_not_approved`, `meta_<code>`). Códigos de bloqueio (368, 131031, 131048, 131047,
  131030, 190) não são re-tentados. O front mostra o motivo em português na bolha.
- **Inbound rico:** sticker, localização, contatos, respostas de botão/lista, reação e anúncio
  click-to-WhatsApp (touchpoint `ad_click` com `source_ref`, `campaign_id`, `metadata`).
  Tipo desconhecido vira texto avisando, nunca some.
- **Sessão:** `meta_whatsapp.SessionManager` usa a saúde do número com cache de 60 s; falha da
  Graph aparece como desconectado, nunca como erro 500. `Logout` não desregistra o número.
- **Saúde:** `HealthSnapshot.cloud` alimenta as regras `omni_cloud_*` da observabilidade.
- **Verificador de número (migration 0342):** `cloud_health_checker.go` roda 1 min após subir e
  a cada 15 min em cada instância ativa na Meta. Consulta a Graph (timeout 20 s) e grava em
  `messaging.whatsapp_cloud_number_health` (`store_cloud_number_health.go`). Em falha, a última
  qualidade conhecida é mantida e `failing_since` é marcado. Quando a qualidade muda,
  `previous_quality` é registrada. O resultado também atualiza a conexão da instância
  (`NumberHealth.Connected()`: status vazio ou CONNECTED).
- **Sinais para alertas:**
  - `cloud.numberIssues`: verificação na última hora, com qualidade YELLOW/RED, status fora de
    CONNECTED ou falha há 30 min ou mais.
  - `cloud.webhookSilent`: 3 ou mais envios em SENT entre 10 min e 2 h atrás, sem nenhum webhook
    Meta recebido depois do primeiro deles. A janela começa na última troca de provider, para a
    troca não gerar alerta falso.
- **0342 corrige o check de `webhook_events.delivery`:** o check antigo rejeitava os códigos
  minúsculos `meta_<code>`, e o status FAILED da Meta não era gravado.
- **Verificação do webhook (`inbound_verify.go`):**
  - Corpo com mais de um `phone_number_id` só é aceito se a assinatura vale para a credencial
    de cada número (`WebhookInstanceKeysResolver`).
  - O desafio GET compara o verify token com as credenciais estacionadas da conta, então
    funciona antes da troca e com vários números.
  - Limitação: POST de um número que ainda está na Evolution volta 401. Os eventos só são
    aceitos depois da troca.
- **Ações síncronas (reação, apagar para todos):** `resolveActionCredentials` usa a credencial do
  número da conversa (`instance_scope_key`). Antes, pegava a primeira instância ativa do provider,
  o que dava errado com dois números na Meta. Se não achar, cai na credencial geral. Coberto pelo
  passo 3b da integração.
- A mídia inbound já usa a instância exata (`GetMediaFetchData` faz join por `m.instance_id`).
  `MediaService.rehydrate` não tem chamador: é código morto anterior a esta mudança, e foi
  mantido.
- **Testes:** `cloud_extra_test.go` (adapter) e `TestCloudProviderSwitchIntegration`
  (`scripts/dev/test-cloud-integration.sh`, banco descartável `omni_cloud_test_*`). A integração
  cobre o desafio antes da troca, corpo misto, FAILED `meta_131047`, qualidade YELLOW→RED e
  webhook silencioso com a exclusão pós-troca.
- Webhook local exige túnel https + `OMNI_PUBLIC_WEBHOOK_BASE_URL`; sem isso a UI mostra a URL
  e avisa. Ver `docs/omnichannel/RELATORIO_API_OFICIAL_E_UX.md`.

### Ownership n8n — não cruzar módulos

Este módulo é dono somente de `workflow-omnichannel-brain.json` (`omnibrain0000001`) e
`workflow-instagram-first-contact.json` (`instafirst000001`). `workflow-whatsapp.json`,
WAHA e o módulo Go `automation` pertencem a outro produto e permanecem intactos. Calendar e
Operação também têm workflows próprios. Nunca editar, importar, exportar, ativar, desativar,
remover ou aplicar regras do omnichannel a ids de outro módulo.

### Estado atual resumido

- Entregue: schema, inbox, contatos/identidades/touchpoints, mídia privada, realtime,
  outbox/FIFO, FSM, filas/routing, adapter mock/Evolution, agente versionado, auditoria de
  custo, executor n8n e multi-turno inicial.
- E7/E8 code-complete local: adapters Meta Cloud/Instagram, templates/janela, moderação e painel.
  Troca de provider por número, PIN, webhook e saúde prontos local (0341); smoke com número
  de teste da Meta pendente com o dono.
- E9/E10 ficam pausadas enquanto o MVP de automação WhatsApp é validado. Comentários/menções
  nunca publicam sem aprovação humana e todas as ações continuam na outbox Go.

### P0 — reset lógico do histórico por conexão (2026-08-27)

- `POST /v1/omnichannel/tenant/whatsapp/instances/{id}/history/reset` é a única mutação válida.
  Exige `confirmation` igual ao `instanceName` após trim, `expectedRevision` e, sem bypass de papel,
  as permissões efetivas `omnichannel.instances.manage` e
  `omnichannel.conversations.privacy.manage`.
- `POST /tenant/whatsapp/conversations/clear` é um alias inerte: responde sempre
  `409 history_reset_moved` depois da autenticação e nunca lê body, delega ou executa `DELETE`.
- A migration `0297` mantém `history_visible_from` e `history_reset_revision` na instância. O reset
  trava a linha, avança o cutoff com `statement_timestamp()`, incrementa revisão/`ai_generation`,
  limpa apenas `extracted_fields`, cancela trabalho anterior ainda cancelável e preserva mensagens,
  conversas, contatos, handoffs, análises e auditoria.
- O cutoff efetivo de leitura é o maior entre o da instância WhatsApp e o cutoff de privacidade do
  contato; visibilidade é estrita (`created_at > cutoff`). Conversa WhatsApp sem mensagem posterior
  não aparece e acesso direto retorna 404. Instagram não usa cutoff de instância, mas continua
  respeitando privacidade do contato.
- Lista, detalhe, paginação/busca de mensagens, preview, mídia, IA, automação e ações por ID direto
  aplicam a mesma regra. Workers revalidam imediatamente antes de provider/n8n; trabalho antigo
  não produz novo efeito externo.
- O tópico account-wide publica somente `omnichannel.invalidate`, com payload exato
  `{eventId, reason, occurredAt}`. Motivos aceitos: `message_changed`, `history_reset` e
  `access_scope_changed`. IDs de domínio, telefone, texto, preview e mídia nunca atravessam o WS;
  clientes reidratam o estado pela REST autorizada e fazem bootstrap completo ao reconectar.
- `OMNICHANNEL_HISTORY_CUTOFF_ENFORCED=false` desliga emergencialmente somente o cutoff da
  instância. Privacidade do contato, migration, revisões e auditoria permanecem ativas.

### P1 — grants relacionais e enforcement canônico (2026-08-28)

- A migration `0298` adiciona `access_policy`/`access_revision` e
  `messaging.whatsapp_instance_user_grants`, com FKs compostas por conta, níveis
  `view|reply|manage`, revogação lógica e auditoria `WHATSAPP_INSTANCE_ACCESS_CHANGED`.
- Backfill: responsável ativo vira `manage`; `assignedUserIds` válido vira `reply`; criador ativo
  vira `manage` somente sem responsável válido. Toda conexão continua `RESTRICTED`; casos inválidos,
  inativos e sem gestor ficam disponíveis no relatório do repository.
- `ConversationAccessScope` é o resolver obrigatório de conteúdo: calcula conta, membership, módulo,
  permissões efetivas, policy, grant, fila e atribuição. Lista, detalhe, mensagens, mídia, ações,
  contatos/CRM, IA, automação e bindings usam a mesma `VisibilityScope`; fora do dado retorna 404.
- WhatsApp exige conexão autorizada e depois `manage` relacional ou fila/atribuição. Instagram não
  herda grants WhatsApp e continua exigindo fila/atribuição. Não existem exceção de conexão única,
  conexão sem dono pública, papel/admin legado ou `settings.manage` ampliando conteúdo.
- POST de instância e bootstrap não usam mais `caller.IsAdmin`: exigem membership/módulo ativos e
  `omnichannel.instances.manage`; instância + primeiro `manage` são gravados na mesma transação.
  Responsável explícito recebe o grant; sem ele, o ator recebe. Invalidação
  `access_scope_changed` só é publicada depois do commit.
- `ReplaceInstanceAccess` trava a instância, compara revisão, valida memberships da mesma conta,
  impede remoção do último `manage`, preserva linhas revogadas, atualiza o responsável e incrementa
  `access_revision` exatamente uma vez. A API administrativa desses grants pertence ao P2.
- Lifecycle/configuração exige `omnichannel.instances.manage` e grant `manage`; a feature permission
  não amplia o conteúdo da conversa e o grant relacional não substitui a permission da feature.
- O compose posterior a um reset pode reutilizar a linha canônica somente depois do mesmo escopo
  relacional; isso não torna histórico, preview ou mensagem anterior novamente visíveis.
- Realtime transporta somente invalidação opaca e revalida conta, membership, módulo e
  `omnichannel.conversations.view` antes de cada escrita. Mudança de acesso fecha o socket com 1008.

### P2–P4 — administração, conta do cliente e binding autoritativo (2026-08-28)

- `GET/PUT /tenant/whatsapp/instances/{id}/users` é a API relacional de grants. Escrita exige
  revisão otimista, membership ativa dos usuários, ao menos um `manage` e auditoria. O painel usa
  `myCapabilities`; não deriva autorização de papel legado.
- Estado de acesso no frontend é fail-closed: loading, vazio e erro nunca viram “todas as
  conexões”. Troca de account invalida conexão, conversa, histórico e caches antes do bootstrap.
- WhatsApp próprio do cliente pertence à account do cliente. Membership de organização/agência,
  isoladamente, não autoriza o cliente: é obrigatório `core.account_users` explícito, módulo,
  permissão e grant na account operada.
- Criação de instância provisiona o primeiro grant `manage` e o binding `standalone_default` da
  própria account de forma idempotente. Binding de uma instância da agência com cliente serve a
  CRM/roteamento; não delega inbox cross-account.
- `messaging.channel_client_bindings` e `automation_profiles.client_account_id` precisam apontar
  para o mesmo cliente da instância. O service valida na configuração e o runtime revalida antes da
  IA e antes do provider. Divergência retorna conflito ou falha fechada; não existe fallback.

### E9/P7 — saúde e guardas compartilhadas (2026-08-28)

- `GET /v1/omnichannel/operations/health` exige `omnichannel.audit.view` ou
  `omnichannel.settings.manage`. A projeção é account-scoped, não contém PII e devolve alertas com
  código, severidade, ação, owner e `docs/omnichannel/runbooks/OPERACAO_E9.md`.
- `messaging.runtime_rate_limit_buckets` e `messaging.runtime_qr_cache` (migration `0300`) são
  UNLOGGED e compartilhadas entre réplicas. Rate limit armazena somente hash SHA-256 do escopo+IP e
  falha fechado em erro do banco. QR possui TTL/limite e nunca entra em log.
- Restore local isolado de PostgreSQL+mídia foi provado. E9 global ainda exige alertas/on-call,
  carga/fault injection, restore do backup real e SLOs com provider real.

### E10/P8 — rollout e kill switch (2026-08-28)

- `messaging.rollout_configs`/`rollout_changes` (migration `0299`) são a fonte tipada por account.
  A API é `GET/PUT /v1/omnichannel/settings/rollout`, com revisão, motivo e auditoria obrigatórios.
- Modos: `off`, `observe`, `shadow`, `assist`, `auto_pilot`, `active`, `paused`. Coorte é
  determinístico; instância/fila/Instagram, percentual, horário, tags e teto diário são gates.
- O runtime avalia rollout antes e depois da inferência e novamente dentro da transação final antes
  do provider. `paused`/`off` cancelam trabalho automático e preservam o inbox humano;
  `shadow`/`assist` não produzem efeito externo automático.
- No modo `assist`, `messaging.ai_reply_drafts` (migration `0301`) é a única projeção operacional
  da sugestão. Criar draft e completar dispatch são atômicos e cercados por config+instância+
  generation. Realtime transporta só invalidação opaca, nunca o texto.
- Somente `SendService.SendMessage` pode marcar o draft como `used`, no mesmo commit da mensagem
  humana+outbox; compara o texto para registrar `edited`. Descartar exige reply permission e escopo
  canônico. Reset, resposta externa ao draft, bloqueio/ocultação, invalidação da IA ou saída de
  `assist` expiram a sugestão pendente.
- Ausência de config mantém `active` legado por compatibilidade e aparece como alerta no painel.
  Toda account piloto deve salvar configuração explícita antes do primeiro canário.
- Código/testes locais não equivalem a rollout real. R0–R5, canário e rollback de provider/workflow
  continuam pendentes e nunca são executados sem autorização operacional explícita.

## 🔴 Backlog de funcionalidades + bugs conhecidos (a pedido do dono, 2026-07-18)

**Prioridade do dono: FUNCIONALIDADES primeiro; aparência + estes bugs DEPOIS.** NÃO polir UI nem
corrigir isto antes de fechar as funcionalidades pendentes. Descobertos com WhatsApp **real** pareado
(conversa ao vivo — o pareamento local já funciona, ver `docs/omnichannel/ESTADO.md`).

1. **Mídia recebida (imagem) não renderiza** — a bolha fica em "Foto recebido. Carregando preview...".
   A imagem inbound não chega ao front. Investigar o caminho de mídia inbound: adapter Evolution
   (`getBase64FromMediaMessage`/`webhookBase64` em `channel/evolution/client.go`) + persistência
   (`media_storage_key`, migration 0207) + o `GET /conversations/{cid}/messages/{mid}/media` que o
   front consome. Provável: a mídia não é baixada/armazenada no inbound, ou o stream falha.
2. **"Responder" (quote) não vai pro WhatsApp real** — o reply aparece só na plataforma; no WhatsApp
   de verdade chega como mensagem normal, sem citar. O envio outbound não passa o `quoted`/contexto de
   reply pro provider. Falta: mapear a mensagem citada no send → campo `quoted` do Evolution
   (`/message/sendText`), em `service_outbound.go` + `channel/evolution` (SendMessage).
3. **Mensagens enviadas PELO celular (fromMe) não aparecem na plataforma** — o que o dono manda direto
   do WhatsApp pareado não é ingerido. `ParseWebhook`/`ingestOne` só tratam inbound (fromMe=false); o
   Evolution manda `messages.upsert` com `key.fromMe=true` nos envios do device. Falta ingerir esses
   como **OUTBOUND** (espelhar no histórico) SEM duplicar os que a própria plataforma já enviou
   (dedupe por external id).
4. **Ajustes visuais menores** — pendentes; só depois das funcionalidades (decisão do dono). O
   alinhamento base ao design system já foi feito (bolhas viraram card, tokens corrigidos).

> **Histórico de F4/F5 (supersedido pelo P0 acima).** Entrou a camada
> tradutora `channel.Provider` + eventos canônicos, o **registry** de providers (só o `mock`
> registrado; `evolution` pluga na fase seguinte), o **webhook inbound público** (dedupe por
> `messaging.webhook_events`) e o **ciclo de sessão/QR** (bootstrap/connect/status/qrcode/
> logout). O registro abaixo descreve a implementação inicial de F5; hoje todo evento rico é
> reduzido no boundary a `omnichannel.invalidate`. Ainda
> **sem envio** (F6). Com `provider='mock'` grava inbound sem número real.

> **F5 — realtime atual (canal `omnichannel:account:{id}`).** `publisher.go` mantém os eventos
> internos de domínio por compatibilidade entre produtores. O módulo `realtime` é o boundary:
> descarta o payload rico e publica exclusivamente a invalidação opaca definida no P0. A publicação
> ocorre somente depois do commit. Detalhes de transporte e autorização (404 para não membro, 403
> para permissão faltando) ficam em `back/internal/modules/realtime/AGENT.md`.

> **F6 — envio via outbox + mídia (`http_send.go`, `service_outbound.go`, `outbound_handler.go`,
> `service_media.go`, `store_outbound.go`, `media_storage.go`, `ssrf.go`).** `POST
/conversations/{id}/messages` cria a mensagem `PENDING`/`OUTBOUND`, grava mídia em **disco
> (raiz privada, fora de `UPLOADS_DIR`)**, **enfileira em `platform/jobs`** (`ordering_key =
conversation_id`, FIFO por conversa) e publica `message.created`. O **worker da F3** chama o
> `OutboundHandler` → `channel.Provider.SendMessage` → `SENT`/`FAILED` + `message.updated`
> (mínimo). `GET .../messages/{mid}/media` faz **stream com `Range`** (`http.ServeContent`, sem
> `io.ReadAll`), exclui `hidden_messages` (→404) e rehidrata mídia inbound sob demanda. **Não
> reimplementa fila** (claim/retry/dead-letter/monitor são da F3). **Wiring pendente** (o
> orquestrador liga no `module.go`/`app.go`): ver §Wiring pendente (F6).

### E3 multimodal (migrations 0219 e 0234)

- `ai_agent_versions.media_config` é versionado e validado pelo service; aceita somente as
  seções audio/image/video/document, limites, provider/model e `credentialId`. Segredo cru,
  token e senha são rejeitados. `response_credential_id` fixa a chave usada para responder.
- `messaging.ai_credentials` é o cofre nomeado account-scoped. Segredos são cifrados pelo Go,
  nunca retornam ao navegador e podem ser reutilizados por múltiplos agentes. O keyring legado
  por agente permanece apenas para rollback e para a importação explícita/idempotente.
- `messaging.media_analyses` é a fonte autoritativa de status, resultado limitado, tentativas,
  tokens/custo e retenção. O unique tenant-scoped impede cobrança duplicada; FKs compostas
  impedem associar mensagem/conversa/versão de outra conta.
- `GET /conversations/{cid}/messages/{mid}/media/analyses` retorna somente metadados derivados
  ao operador autorizado. A análise é feita pelo Go (`media_analysis.go`, `media_fetch_handler.go`),
  que chama o provider configurado e persiste o resultado. O gateway de mídia e o workflow
  `omnichannel-brain-media` do n8n foram removidos em 2026-12-12.

O bloqueio de IA por contato (`PUT /v1/omnichannel/conversations/{id}/ai-restriction`) é
account-scoped e fail-closed: ao bloquear, incrementa a geração e cancela mensagens/outbox/
dispatches AI pendentes no mesmo commit; `allow` apenas remove a restrição persistida.

### Memória e nome confiável do contato (migration 0236)

- O nome exibido pelo canal continua preservado para o operador, mas somente
  `safePreferredPersonalName` pode liberar um nome à IA para saudação. Frases como
  `Deus é fiel`, empresas, handles e telefones resultam em saudação sem nome.
- `messaging.contact_intelligence` é a memória estruturada account-scoped do CRM: resumo,
  fatos, preferências, intenção/sentimento/confiança e contadores operacionais.
- O resultado do modelo é não confiável. O Go remove chaves sensíveis, objetos aninhados e
  excesso de tamanho antes do upsert; histórico bruto, prompt e segredo nunca entram na tabela.
- A atualização da conversa e da inteligência compartilha a mesma validação de
  `state='ai_active' + ai_generation`; resultado atrasado não aprende nem responde.
- A memória volta ao próximo prompt como contexto não confiável. Ela nunca prevalece sobre
  prompt administrativo, regras, CRM manual ou contexto estratégico do cliente atendido.

### E6 tools e conhecimento (migrations 0222–0225)

- `messaging.ai_tool_bindings` é configuração por agente/conta; nasce desabilitado, sem credencial,
  e aceita apenas `read`, `propose_write` ou `approved_write`. As rotas de configuração são
  `/agents/{id}/tool-bindings` e exigem `omnichannel.agents.manage`.
- As ferramentas rodam dentro do Go (`ai_tool_executor.go`), sob o dispatch, validando binding
  habilitado, operação, schema e `dispatch_id`/`generation`. As rotas internas `tool-calls` e
  `tool-call-signatures` do n8n foram removidas em 2026-12-12.
- O registry é explícito e injetável (`WithAIToolRegistry`). Sem adaptador registrado, a chamada é
  negada/auditada; não existe fallback para SQL, HTTP, credencial ou URL escolhida pelo modelo.
  Modo de escrita sempre retorna `approvalRequired` até haver aprovação humana persistida.
- Argumentos/output passam por limites, schema estrutural, masking e timeout; auditoria usa somente
  IDs, operação, status e código. Eventos `AI_TOOL_REQUESTED|COMPLETED|DENIED|FAILED|TIMEOUT` e a
  trilha `AI_TOOL_APPROVAL_REQUESTED|AI_TOOL_APPROVED|AI_TOOL_REJECTED` são aceitos pelas migrations 0223/0224/0225.
  Propostas mutáveis ficam em `messaging.ai_tool_approvals`, com argumentos cifrados no Go; o painel
  recebe somente a projeção mascarada. As rotas de evidência são `/agents/{id}/tool-runs` e
  `/agents/{id}/tool-approvals`; aprovar/rejeitar exige `omnichannel.agents.manage` e nunca executa
  provider diretamente.
- Knowledge bases, documents, chunks e `ai_knowledge_bindings` vivem em `messaging.*`. Publicar
  documento exige chunks; FTS retorna somente evidências de documentos publicados e bases/bindings
  habilitados, com `topK`/`minScore` escopados por agente/conta. A base manual e o loop de ferramentas
  em Go estão fechados localmente. O registry default possui apenas `knowledge.search`, que consulta o PostgreSQL no
  escopo account+agent e devolve evidências limitadas; integrações corporativas sem contrato estável
  precisam ser registradas explicitamente e binding sem handler falha fechado.
- As credenciais de IA do agente usam um keyring cifrado e versionado
  (`ai-provider-keys.v1`) dentro de `ai_agents.provider_key_ciphertext`, com slots independentes
  para `gemini`, `glm` e `openai`. O backend aceita o formato legado de chave única somente para
  leitura/migração transparente; nenhuma chave crua sai da API.
- `GET /agents/{id}/provider-keys` devolve somente `{set,last4}` por provider. `PUT` e `DELETE`
  em `/agents/{id}/provider-keys/{provider}` trocam ou limpam exclusivamente o slot solicitado,
  preservando as outras chaves e respeitando a allowlist fechada de providers.
- `GET /agents/{id}/models?provider=` alimenta o select do painel com a chave do slot solicitado.
  A chave é decifrada somente durante a chamada server-side, o provider usa uma allowlist de
  endpoints canônicos e a resposta contém apenas IDs de modelos de chat.

## Fronteira — o módulo é independente

Não lê, não escreve e não conhece o schema, a API nem o runtime de **nenhum outro módulo
satélite**. Zero `automation.*` (a D3 do port está superada/fora de escopo). Todo dado dele
nasce e vive em `messaging.*`.

As únicas tabelas de fora que ele lê são as da **plataforma**, e por contrato explícito da
spec C4: `core.accounts` (id/slug/name da conta), `core.users` (responsável da instância,
membros), `core.account_modules.config` (limites), `core.platform_settings` (default dos
limites). Nunca duplicar esses dados em `messaging.*`.

## Schema (migration `0200_messaging_schema.sql`)

9 tabelas. As 8 do port vêm do Prisma do legado
(`whats-test/apps/atendimento-online-api/prisma/schema.prisma`), camelCase → snake_case e
`tenantId` → `account_id`. A 9ª (`outbox`) não vem do port.

| Tabela                          | Origem                    | Nota                                                                                                                                                                                          |
| ------------------------------- | ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `whatsapp_instances`            | `WhatsAppInstance`        | `UNIQUE(account_id, instance_name)`. `provider`/`provider_config`/`credentials_ciphertext` são **novas** (D-A)                                                                                |
| `whatsapp_instance_user_grants` | **nova (0298/P1A)**       | acesso relacional por conexão; PK/FKs compostas por conta; revogação lógica e revisão otimista                                                                                                |
| `conversations`                 | `Conversation`            | `UNIQUE(account_id, external_id, channel, instance_scope_key)`. `state`/`department_id`/`queue_id`/`assigned_user_id`/`extracted_fields` são **novas**                                        |
| `messages`                      | `Message`                 | `(account_id, created_at)`, `(conversation_id, created_at)`. **F6 (0207)**: `media_storage_key` (path relativo à raiz privada, nunca no JSON) + `media_source_kind` (`disk`\|`url_encrypted`) |
| `contacts`                      | `Contact`                 | Desde 0211, telefone opcional e único quando preenchido; identidade multicanal fica em `contact_identities`                                                                                   |
| `saved_stickers`                | `SavedSticker`            | poda FIFO 200/conta = regra de service (F12)                                                                                                                                                  |
| `audit_events`                  | `AuditEvent`              |                                                                                                                                                                                               |
| `hidden_messages`               | `HiddenMessageForUser`    | "apagar para mim"; `UNIQUE(user_id, message_id)`                                                                                                                                              |
| `account_config`                | `AtendimentoTenantConfig` | `retention_days` 15 / `max_upload_mb` 500 (defaults do legado)                                                                                                                                |
| `outbox`                        | **nova**                  | envio durável. Contrato: `specs/OMNI-F3.md` §F3.2                                                                                                                                             |

`account_id uuid not null references core.accounts(id) on delete cascade` em **todas**.

### As três armadilhas do schema (não “consertar” sem ler)

1. **`conversations.status` NÃO é coluna.** `state` é a verdade; `status` é **projeção
   derivada na serialização** (canônico §7.3). O Prisma tem `status`, e ele **não é
   portado** — coluna + projeção = duas verdades. Ver `projectStatus` em `model.go`.
2. **`state` já nasce com os 7 valores**, `pending` incluído (D-E, 2026-07-17). A **F8 não
   faz `ALTER`**. Quem escreve `pending` é a F8 (evento `human.pending`); a F2 só garante
   que a coluna aceita e projeta.
3. **`department_id`/`queue_id` são `uuid` SEM FK.** As tabelas alvo só existem na F8. Quem
   adicionar a constraint lá: `ADD CONSTRAINT IF NOT EXISTS` **não existe no Postgres** —
   precisa de `DO $$ ... pg_constraint ... $$` para seguir idempotente.

Migration é **SQL plano idempotente, sem `-- +goose Down`** (o migrator roda o arquivo
inteiro e o Down se auto-destrói — falha real em `0147_automation_contacts_fix.sql`).
**Migration nova exige `docker compose build --no-cache api`**: as migrations são `embed.FS`
e o cache da camada `go build` pode não re-embutir o `.sql` (sintoma: `migrate status` para
na anterior, **sem erro**).

### CRM multicanal e executor n8n (migration `0211`)

- Webhook inbound faz upsert de contato + `contact_identities` + `contact_touchpoints`
  na mesma transação da deduplicação/conversa/mensagem. Não mover essa escrita ao n8n.
- `contacts.phone` é nullable para Instagram; toda leitura legada projeta `coalesce(phone,'')`.
  Upsert por telefone precisa repetir o predicado do índice parcial no `ON CONFLICT`.
- `contact_notes` é a persistência canônica das notas humanas; o front não deve manter nota
  somente em estado reativo.
- Provider/modelo/chave continuam no banco/painel; o executor é sempre o Go (o modo n8n foi removido em 2026-12-12).
- `reply_draft` sai somente por `SendService.SendAIMessage` (mensagem PENDING + outbox).
  `needs_human=false` mantém `ai_active` para o próximo turno; `true` envia a transição e
  segue para routing. Falha de enqueue faz fail-open para humano.
- `docs/omnichannel/ARQUITETURA_HIBRIDA_N8N.md` é histórico (executor n8n removido).

### `outbox` — a tabela é daqui, o engine não

A F2 é dona do **DDL**. O **engine** (claim `FOR UPDATE SKIP LOCKED`, retry classificado,
worker, dead-letter, monitor de presas) é a **F3** (`platform/jobs`, sobre uma interface
`Store`). O **produtor** de job é a **F6**. Não implementar worker aqui.

`unique (account_id, idempotency_key)` — **nunca UNIQUE global** (D-G). A chave vem do
cliente: com UNIQUE global a conta A colide com a chave da conta B e **suprime o envio
dela**. Como o UNIQUE global saiu, **prefixar a chave com o `account_id` é desnecessário**.

## Rotas (F2 — só leitura)

Prefixo `/v1/omnichannel`, `RequireAuth` + gate de módulo no Chain (`moduleGatingRules` em
`app.go`). Mapa Node→Go completo: `PLANO_PORT_OMNICHANNEL.md` §8.

| Rota                                                                       | Nota                                                                                                                                                                                                                                                               |
| -------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `GET /conversations`                                                       | `instanceId?`; ordena `last_message_at DESC`; **sem paginação**; **array direto**                                                                                                                                                                                  |
| `GET /conversations/{id}/messages`                                         | `limit` 1..200 (default 100) + `beforeId`                                                                                                                                                                                                                          |
| `GET /conversations/{cid}/messages/{mid}`                                  |                                                                                                                                                                                                                                                                    |
| `GET /contacts` · `POST /contacts` · `PATCH /contacts/{id}`                | POST devolve `{contact, conversation}`                                                                                                                                                                                                                             |
| `GET /account` · `PATCH /account`                                          | shape = `mapTenantResponse` do legado                                                                                                                                                                                                                              |
| `GET /tenant`                                                              | **alias de `GET /account`** — o front verbatim chama os dois; mesmo shape `TenantSettings`/`AccountSettingsView`. O inbox usa só `maxUploadMb`; a config usa o objeto inteiro                                                                                      |
| `GET /users`                                                               | membros ATIVOS da conta (picker de atribuição do inbox), shape `TenantUser[]`. Reusa `ListAssignableUsers` (`core.account_users`); `role` = valor neutro (GAP DECLARADO do RBAC custom, ver `GetInstanceManagement`)                                               |
| `GET /tenant/whatsapp/instances` · `GET /tenant/whatsapp/instances/access` | filtro **corrigido** (ver A2)                                                                                                                                                                                                                                      |
| `POST /conversations/{id}/messages`                                        | **F6** envio. Body do legado + `idempotencyKey?`. TEXT exige `content` (≤4000); mídia exige `mediaUrl`. **200** enfileirado · **202** falhou ao enfileirar (mensagem `FAILED`) · **403** VIEWER · **413/415** upload · **422/403** anti-SSRF de `mediaUrl` http(s) |
| `GET /conversations/{cid}/messages/{mid}/media`                            | **F6** stream com `Range` (`http.ServeContent`). `disposition=inline\|attachment`, `download`. Exclui `hidden_messages`→404. `Cache-Control: private, no-store` + `Pragma: no-cache` + `Expires: 0` + `nosniff`                                                    |

### Rotas de gestão de instância (escrita) — `http_instances.go`

`RequireAuthWithAccount` + gate de módulo + **só admin** (checado no service). `account_id`
do Principal, nunca do body. Erros por `writeSessionError` (409 `number_in_use` /
`instance_name_conflict` / `channel_limit`; 404 fora de escopo; 403 `forbidden`).

| Rota                                                 | Nota                                                                                                                                                                                                                                                                                                                                                       |
| ---------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /tenant/whatsapp/instances`                    | cria; body = formulário do front (`instanceName`, `displayName?`, `phoneNumber?`, `evolutionApiKey?`, `queueLabel?`, `userScopePolicy`, `responsibleUserId?`, `isDefault`, `isActive`). Provider default `evolution`. Devolve `WhatsAppInstanceRecord`. **201**                                                                                            |
| `PATCH /tenant/whatsapp/instances/{id}`              | atualiza; full-replace do formulário. `evolutionApiKey` é **só-se-presente** (ausente = mantém a credencial). `isDefault=true` → `PromoteDefault`. **200**                                                                                                                                                                                                 |
| `PUT /tenant/whatsapp/limits`                        | body `{ maxChannels }`, faixa 1–100. **Somente `platform_admin`**; grava `core.account_modules.config.max_whatsapp_numbers`, preserva as outras chaves e rejeita teto abaixo do total ativo. **200**                                                                                                                                                       |
| `GET /tenant/whatsapp/instances/{id}/capabilities`   | resolve o provider da instância por id → `registry.Get(provider).Capabilities()`. Devolve `OmniCapabilities` (camelCase: `supportsTemplates`/`requires24hWindow`/`supportsReaction`/`supportsSticker`/`supportsGroups`/`maxMediaBytes`). Metadado do provider (não exige admin). Sem esta rota o front mostra "capacidades DEGRADADAS" por número. **200** |
| `DELETE /tenant/whatsapp/instances/{id}`             | remove a instância. **BLOQUEIA com 409 `instance_has_conversations`** se houver conversas atreladas (o front usa "Desativar"=PATCH `isActive:false` no caso comum; delete duro só sem histórico). Só admin; fora de escopo → 404. **204**                                                                                                                  |
| `PUT /tenant/whatsapp/instances/{id}/users`          | body = `{ userIds: string[] }` (o front manda `userIds`, não `assignedUserIds`). Filtra p/ membros ativos da conta. **200**                                                                                                                                                                                                                                |
| `POST /tenant/whatsapp/validate-endpoints`           | body `{ instanceId?, instanceName? }`; valida **config** (não faz probe vivo — ver gap 7). **200**                                                                                                                                                                                                                                                         |
| `POST /tenant/whatsapp/instances/{id}/history/reset` | reset lógico de uma conexão, com confirmação exata e revisão otimista; preserva dados e auditoria. **200/403/404/409/422**                                                                                                                                                                                                                                 |
| `POST /tenant/whatsapp/conversations/clear`          | compatibilidade inerte; não lê body e nunca apaga/delega. **409 `history_reset_moved`**                                                                                                                                                                                                                                                                    |

Semânticas duras: `phoneNumber` passa pelo `number_guard` (um número, uma instância);
`instance_name` colide no índice único → 409 `instance_name_conflict`; `responsibleUserId`
e `assignedUserIds` são validados contra `core.account_users` (isolamento — usuário de
outra conta nunca entra). Reativar uma instância também consulta o `LimitReader`; não é possível
contornar `max_whatsapp_numbers` criando inativa e ativando depois.

**Sessão/QR aceitam `instanceId` (2026-07-18):** `GET /tenant/whatsapp/status` e `.../qrcode`
resolvem por `instanceId` (o id que o inbox verbatim manda no query) OU `instanceName`, senão a
instância **default** da conta (`Store.GetSessionInstanceByRef`, mesma regra do `ResolveInstanceForOps`).
A `InstanceView` agora expõe `provider`. Detalhe em docs/omnichannel/ESTADO.md §0.2.

**Webhooks e runtime ficam FORA do gate** quando chegarem (F4): precedente confirmado —
`/v1/public/*` e `/s/{slug}` não estão em `moduleGatingRules`.

### Rotas F12 — figurinhas · GIF · avatar (2026-07-18)

Código novo (house-standard), spec `docs/omnichannel/specs/OMNI-F12.md`. Front do GIF/sticker já usa `apiFetch` (repontado na F1); o avatar foi repontado p/ a rota pública. Migration **0210** (`saved_stickers.storage_key` + `data_url` nullable).

| Rota                                     | Nota                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| ---------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET\|POST\|DELETE /stickers`            | Figurinhas por conta. `dataUrl` na resposta é **base64 REAL** relido do disco (o front DESCARTA em silêncio o que não começa com `data:image/`). Bytes em disco (`media_storage` da F6, `{acct}/stickers/{rand}.{ext}`), coluna `storage_key`; poda **FIFO >200** (linha+arquivo). Teto **~1MB** decodificado (sniff de mime→415; acima→413). Cache `private`. Perms: GET=`conversations.view`, POST/DELETE=`conversations.reply`. Fora de escopo→404 |
| `GET /gif/search?q=&limit=`              | Tenor v2. Erro é **SOFT (200 + `error`)**, nunca 4xx/5xx (senão apaga a msg acionável no `catch` do front). `limit` 1..40 default 24; `q` vazio→`items:[]` sem chamar o Tenor. Perm `conversations.reply`                                                                                                                                                                                                                                             |
| `GET /gif/media?url=`                    | Proxy do GIF: allowlist 4 hosts Tenor + anti-SSRF F6 (no-redirect) + stream, cache 1h. 400 host/URL, 502 upstream                                                                                                                                                                                                                                                                                                                                     |
| `GET\|PUT /gif/settings`                 | Chave do Tenor em `core.platform_settings['omnichannel_gif']`, **CIFRADA** (secretbox `v1:` — não repete o gap do calendar que grava cru). Só `platform_admin`; saída `{set,last4}`. É **daqui** que a chave entra (princípio 1: nunca de env)                                                                                                                                                                                                        |
| `GET /v1/public/omnichannel/avatar?url=` | Proxy do avatar WhatsApp **PÚBLICO** (`http_avatar.go`, C4 opção A): o front põe a URL no `<img src>`, que não manda token → fora do gate. Allowlist dos 4 hosts WA + anti-SSRF F6 + **no-redirect** + rate-limit por IP. 403 host, 422 esquema, 400 sem url, 204 falha/vazio (cai nas iniciais)                                                                                                                                                      |

Costura no `module.go`: `NewGifService(store, secretBox)` + `NewStickerService(store, media, logger)` no `Build()`; `RegisterGifRoutes`/`RegisterStickerRoutes` (gated) + `registerAvatarRoutes` (público) no `RegisterRoutes`.

### Contratos do front que não se pode divergir

O contrato é `web-reference/app/types/index.ts`. **Divergir um campo quebra o front.**

- **Paginação é `limit` + `beforeId`, NÃO cursor.** Resolve `beforeId → created_at`, filtra
  `created_at <`, ordena `DESC`, `take limit`, **inverte o array** (devolve ASC). `hasMore` =
  existe mensagem mais antiga que a **primeira** da página. Divergir quebra o scroll infinito.
- **`Message` e `Contact` têm `tenantId` OBRIGATÓRIO**; `Conversation` **não tem**. Como
  mapeamos `tenantId → account_id`, esses dois serializam **`account_id` de volta como
  `tenantId`**.
- **`MessageStatus` = só `PENDING|SENT|FAILED`.** Não existe `DELIVERED`/`READ` no legado
  (não há tracking de ACK). Se um dia quisermos, é **feature nova**, não port.
- **`ConversationStatus` = `OPEN|PENDING|CLOSED`** — os 3, e o front renderiza o caso
  `PENDING`. O serializador nunca emite string fora dessa lista.
- **`POST /contacts` devolve `{contact, conversation}`**, não o contato pelado
  (`useOmnichannelInboxContactActions.ts:41-56`). `conversation` só vem com `conversationId`
  no body; `null` faz o front recarregar a lista.
- `instanceScopeKey` = o **`instance_name`**, não o id. É a chave real de particionamento.

## Isolamento multi-tenant (defesa em profundidade)

- `account_id` **sempre** do Principal (`accountScope` em `http.go`: `X-Account-Id` → fallback
  `principal.TenantID`; vazio → 403 `no_account`). **Nunca do body** — nem em `POST /contacts`,
  nem em `PATCH`.
- O **repositório filtra por conta TAMBÉM**, em toda query, inclusive nas que já receberam id
  validado no service (`where account_id = $1::uuid`).
- **Fora de escopo → 404, nunca 403.** `translate()` no `service.go` mapeia `pgx.ErrNoRows`
  (que cobre "existe, mas é de outra conta") para `ErrNotFound`. 403 confirmaria que o
  recurso existe (enumeration).
- Conta sem o módulo → 403 `module_disabled` (gate no Chain); `platform_admin` tem bypass.

### A2 — o filtro de instância do legado está QUEBRADO; aqui é portado corrigido

`whats-test/.../services/whatsapp-instances.ts:681-683`:

```ts
const accessibleInstances =
  isTenantAdmin || activeInstances.length <= 1
    ? activeInstances
    : activeInstances; // <- os dois ramos devolvem a MESMA coisa
```

Ou seja: **todo usuário vê todas as instâncias**. É isolamento (princípio 2), então o port
manda corrigir. Regra desta fase: não-admin vê `responsible_user_id is null or
responsible_user_id = <principal>` (o único vínculo por usuário que existe de fato). Sem
acesso a nenhuma instância ⇒ inbox **vazio** (fail-close), nunca o inbox inteiro.

**O gate de dado definitivo é `queue_members` e chega na F8** — não inventar um segundo gate.

**F7 fecha a correção (`store_postgres_scope.go`, `AccessibleScopeKeys`).** A F2 filtrava só
`responsible_user_id = <principal>`; a F7 reconstrói a tabela completa do C3, incluindo o guard
`<= 1` que o próprio código morto do legado tinha e que evita trancar todos fora numa conta com
um só número:

| Ator                                                | Instâncias visíveis                            |
| --------------------------------------------------- | ---------------------------------------------- |
| admin da conta / `platform_admin`                   | todas as ativas (`unrestricted`)               |
| qualquer usuário, conta com **≤ 1** instância ativa | a única ativa                                  |
| demais                                              | ativas com `responsible_user_id = <principal>` |
| resultado vazio                                     | **vê nada** (fail-close), nunca "vê tudo"      |

Toda rota da F7 resolve a conversa por **DOIS gates somados com `AND`** (`resolveConversation`
em `service_actions.go`): o de instância (F7, acima) **e** o de fila (F8,
`GetVisibleConversation`). O mais restritivo vence; unir com `OR` reabriria o furo. Fora de
qualquer um → **404**. **DIVERGE de propósito do legado** (registrado em `docs/LEGADO.md`).
_Pendência:_ as rotas de **leitura** (F2, `service.go:accessibleScopeKeys`) ainda usam a versão
parcial — unificar com `AccessibleScopeKeys` num passo futuro (a F7 não edita `service.go`).

## Gaps honestos desta fase (não são bugs — são dívida declarada)

Registrados também em `docs/LEGADO.md`.

1. **Não existe middleware de permissão por key no Go.** O disco só tem `RequireAuth` /
   `RequireAuthWithAccount` / `RequireRoles` e o gate de módulo por path; `modules.Dependencies`
   **não expõe** serviço de permissões (`ResolveEffectivePermissions` vive no módulo `access`).
   As 9 keys `omnichannel.*` hoje gateiam o **front**; a F2 as **declara**. Enforcement por key
   vira load-bearing na **escrita** (F6/F7). **Não fingir que a key protege a rota agora.**
2. **`assignedUserIds` e `userScopePolicy` são metadados de compatibilidade.** O front ainda tem
   os controles legados e essas chaves permanecem em `whatsapp_instances.provider_config` por uma
   versão; o merge preserva as outras chaves, como `baseURL`. Desde a migration 0298, autorização
   por usuário usa `whatsapp_instance_user_grants`. Depois do enforcement P1B, o JSON não participa
   da decisão nem volta a ser fonte de segurança. O `/access` (operador) segue omitindo os IDs.
3. **`users[].role` e `atendimentoAccess`** (array do `WhatsAppInstanceManagementResponse`)
   saem com valor neutro (`AGENT`/`true`). Os papéis do Omni são **custom por conta**
   (`core.roles` + `core.user_role_assignments` + overrides) e quem os resolve é o `access` —
   refazer esse JOIN aqui criaria uma **segunda verdade de RBAC**. Fonte real = F10.
4. **`webhookUrl` sai vazio** — a URL vem de `WEBHOOK_RECEIVER_BASE_URL`, env da **F4**
   (canônico §13). Inventar uma URL aqui seria mentir para o painel.
5. **`credentials_ciphertext` nasce e fica VAZIA.** Quem cifra é `platform/secretbox` (**F3**,
   prefixo `v1:`). **Nunca gravar chave crua nela** — repetiria exatamente o gap do
   `calendar/secrets.go` (grava a chave em texto puro; `{set,last4}` é máscara de **saída**,
   não cifragem), que é o gap que este plano existe para não repetir.
6. **`assigned_user_id` (novo, → `core.users`) coexiste com `assigned_to_id`** (texto, do
   Prisma, servido ao front com esse nome). **Não fundir**: o front verbatim lê `assignedToId`.
   **RESOLVIDO na F7:** a FSM (`ApplyTransition`) grava só `assigned_user_id`; a F7
   (`SyncAssignedToID` em `store_postgres_scope.go`) espelha esse valor em `assigned_to_id`
   após `assign`/`unassign` — o inbox mostra o responsável. Não é escrita de `state`/`status`
   (risco 4): `assigned_to_id` é projeção de exibição, não ciclo de vida.
7. **`validate-endpoints` valida CONFIG, não faz probe vivo** (`service_instance_ops.go`). Não
   há método de "ping" na `channel.SessionManager`/`Provider` e a única rota de envio
   (`SendMessage`) é F6 — probá-la de verdade enviaria mensagens. Então a validação é da
   **configuração**: `provider`, `baseURL` (`provider_config.baseURL` → `EVOLUTION_BASE_URL`) e
   presença de credencial (`credentials_ciphertext` → `EVOLUTION_API_KEY`). Status honesto por
   endpoint (`missing_route`/`auth_error`/`provider_error`/`ok`), `httpStatus: null`, e a
   mensagem do caso `ok` **não afirma** conectividade viva (é validada no envio). Probe real =
   fase de envio (F6).

## Arquivos

| Arquivo                       | Papel                                                                                                                                                                                           |
| ----------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `module.go`                   | catálogo (9 permissões + 3 role templates), `Build`, `handle`                                                                                                                                   |
| `model.go`                    | views do front, projeção `state → status`, erros do domínio                                                                                                                                     |
| `http.go`                     | rotas, `accountScope`/`callerFrom`, mapa de erros                                                                                                                                               |
| `service.go`                  | conversas e mensagens (paginação, escopo A2)                                                                                                                                                    |
| `service_contacts.go`         | contatos (CRUD do inbox) + helpers de telefone/nome                                                                                                                                             |
| `service_admin.go`            | conta e instâncias (+ mapa `legacyRole`)                                                                                                                                                        |
| `store_postgres.go`           | conversas e mensagens                                                                                                                                                                           |
| `store_postgres_admin.go`     | contatos, config, conta e instâncias                                                                                                                                                            |
| `channel/provider.go`         | **F4** interface `Provider` (5 métodos) + `SessionManager` + eventos canônicos + `Capabilities` + `Credentials`                                                                                 |
| `channel/registry.go`         | **F4** registry de providers por chave (`Get`/`Session`/`Has`)                                                                                                                                  |
| `channel/mock/mock.go`        | **F4** adapter `mock` (sem rede: QR falso, conecta na hora, ecoa envio)                                                                                                                         |
| `service_inbound.go`          | **F4** webhook: resolve conta, verify, parse, mascara, dedupe+persiste; **F5** publica `message.created` pós-commit                                                                             |
| `store_webhook_events.go`     | **F4** dedupe+domínio na MESMA tx; resolve conta por slug; instância por nome; **F5** devolve `inboundResult` (ids internos)                                                                    |
| `http_webhook.go`             | **F4** rota PÚBLICA `/v1/webhooks/omnichannel/{provider}/{accountSlug}` + proteções                                                                                                             |
| `rate_limit.go`               | **F4** limitador em memória por `provider:slug:ip` (rota pública)                                                                                                                               |
| `service_session.go`          | **F4** ciclo de sessão/QR + grava credencial cifrada (secretbox)                                                                                                                                |
| `http_session.go`             | **F4** rotas do painel `/v1/omnichannel/whatsapp/session/*` + credenciais                                                                                                                       |
| `number_guard.go`             | **F4** "um número, uma instância" INTERNO (só a própria conta)                                                                                                                                  |
| `qr_cache.go`                 | **F4** cache de QR em memória (TTL 120s; não sobrevive a restart). **Compartilhado** entre `SessionService` (connect síncrono + `/qrcode`) e `InboundService` (QR via webhook `QRCODE_UPDATED`) |
| `publisher.go`                | **F5/P0** interface `Publisher`, eventos internos compatíveis, `omnichannel.invalidate` e motivos fechados                                                                                      |
| `realtime.go`                 | **F5/P0** produtores internos + invalidação pós-commit; o boundary realtime gera o `eventId` opaco e remove payload rico                                                                        |
| `http_send.go`                | **F6** `RegisterSendRoutes` + `POST /messages` + `GET /media`; `writeSendError` (413/415/422/403/404); `callerCanReply` (VIEWER→403)                                                            |
| `service_outbound.go`         | **F6** `SendService`: escopo→reply→upload→cria PENDING→enfileira→`message.created`→audita; `Enqueuer` (fatia do outbox); `OutboundJobKind`                                                      |
| `outbound_handler.go`         | **F6** `OutboundHandler` (jobs.Handler): resolve provider/credencial→`SendMessage`→`SENT`/`FAILED`→`message.updated`; `isTerminalJobError` espelha o engine                                     |
| `service_media.go`            | **F6** `MediaService`: escopo + `hidden`→404 + rehidratação one-shot; abre o arquivo p/ `ServeContent`                                                                                          |
| `store_outbound.go`           | **F6** cria OUTBOUND + colunas de mídia + `last_message_at`; `Mark{Sent,Failed}`; descriptor da mídia; `InsertAudit`; `GetMaxUploadBytes`; leitura do outbox p/ idempotência                    |
| `media_storage.go`            | **F6** `DiskMediaStorage` (raiz **privada**): `Save` (data URL/http streaming), `SaveReader` (rehidratação), `Open` (containment); allowlist de mime                                            |
| `ssrf.go`                     | **F6** guarda anti-SSRF reutilizável (F12 reusa): IP resolvido no `Control` do dialer, sem redirect; `validatePublicURL` (422 scheme / 403 host interno)                                        |
| `http_actions.go`             | **F7** `RegisterActionRoutes` (11 rotas) + handlers + `writeActionError` (409 acionável); `actionScope` (accountID+Principal)                                                                   |
| `service_actions.go`          | **F7** `ActionsService`: status/assign via FSM, open-conversation, `resolveConversation` (gate instância AND fila), realtime `conversation.updated`, auditoria                                  |
| `service_actions_messages.go` | **F7** reaction/forward/delete-for-me/delete-for-all; `forward` reusa o `SendService` (outbox F6)                                                                                               |
| `store_postgres_scope.go`     | **F7** `AccessibleScopeKeys` (escopo de instância corrigido, C3) + `SyncAssignedToID` (reconcilia a coluna do front)                                                                            |
| `store_postgres_actions.go`   | **F7** `HideMessages` (delete-for-me), `ListActionMessages`, `ConversationChannelTarget`, `Find/CreateContactConversation`                                                                      |

## F7 — ações do inbox

- **Status/assign SEMPRE via `Service.Transition` (F8)** — nunca `update ... set state/status`
  (risco 4 do canônico). `SetStatus` projeta o status do front no evento (`statusEvent`,
  Contrato 3): `CLOSED`→`conv.close`, `PENDING`→`human.pending` (D-E), `OPEN` numa conversa
  `closed`→`conv.reopen`, `OPEN` já aberta→**no-op 200**. `Assign` mapeia `assignedToId` com
  valor→`human.assign` (⇒ `human_active` ⇒ hard-block da IA), `null`→`human.unassign`. Destino
  não-atribuível/fora da conta → **404** (guarda da nota 8 na F8).
- `conv.close` também fecha qualquer handoff aberto no mesmo `ApplyTransition`; isso evita card
  de intervenção órfão e faz o reset operacional ser atômico. Fechar uma conversa já fechada é
  idempotente e ainda reconcilia handoffs antigos que tenham ficado abertos.
- **Reconciliação `assigned_to_id`** após assign/unassign (a FSM só grava `assigned_user_id`;
  ver gap #6). **`conversation.updated` COM `instanceName`** (a `ConversationView` já o carrega);
  `mediaUrl` `data:` do preview → `null`. Auditoria **só quando muda** (`before != after`):
  `CONVERSATION_STATUS_CHANGED` / `CONVERSATION_ASSIGNED` com `{before, after, changedBy}`.
- **Mensagens**: `delete-for-me` grava em `hidden_messages` (ocultação por usuário; a mensagem
  **fica** em `messaging.messages`) → `{deletedIds, skippedIds, conversation}`. `forward` (1..100)
  reusa o **outbox da F6** (uma `SendMessage` por mensagem no destino) — valida origem **e**
  destino no escopo (404 cada); `queuedCount`/`failedToQueueCount` vêm do desfecho do enqueue.
- **Escopo**: toda rota resolve por `resolveConversation` = instância (F7) **AND** fila (F8) →
  404 fora do escopo. `account_id` sempre do Principal.
- **Auditoria estendida** (migration `0208`): o `CHECK` de `messaging.audit_events` ganha
  `MESSAGE_FORWARDED` e `MESSAGE_DELETED_FOR_ALL` (`delete-for-me` não audita — sem efeito externo).
- **`reaction` / `delete-for-all` LIGADAS no provider (F4 estendida)**: `channel.Provider` ganhou
  `SendReaction`/`DeleteForAll` (+ `ReactionInput`/`DeleteInput`), implementados no `evolution`
  (`POST /message/sendReaction/{i}`; `DELETE /chat/deleteMessageForEveryone/{i}` — v2 confirmada
  no legado `EVOLUTION_DELETE_FOR_ALL_PATH`) e no `mock` (no-op). `reaction` gateia por
  `Capabilities().SupportsReaction` (número sem suporte → 409), exige `external_message_id` (→ 409)
  e mapeia falha de transporte/HTTP do provider → **502** (`provider_unavailable`). `delete-for-all`
  executa por-id: sucesso → `updatedIds`, falha do provider → `failedIds` (**200**, nunca 502 no
  multi-id — contrato do legado). `remoteJid` = `conversations.external_id` (novo campo em
  `ConversationChannelTarget`); `fromMe` vem da `direction`. Credencial resolvida por instância
  (`FindProviderCredential` + `secretBox`) — ver Wiring item 3.
- **Gap da F4 remanescente (honesto, `docs/LEGADO.md`)**: `group-participants`, `sync-open`,
  `sync-history` e `import-whatsapp` seguem **409 acionável** (`provider_action_unavailable`) até a
  F4 expor os métodos correspondentes — **nunca sucesso fingido**.

### Wiring pendente (F7) — a fazer no `module.go` (a F7 não o edita)

1. **Service** (no `Build`, onde `store`/`registry`/`m.publisher`/`deps.Logger` existem, após o
   `send`): `actions := NewActionsService(store, m.handle.service, m.handle.send, registry, m.publisher, deps.Logger)`.
   Guardar em `handle` (novo campo `actions *ActionsService`).
2. **Rotas** (no `handle.RegisterRoutes`): `RegisterActionRoutes(mux, h.actions, h.authMiddleware)`.
3. **F4 reaction/delete-for-all — FEITO**: `channel.Provider` estendida (`SendReaction`/`DeleteForAll`
   - `ReactionInput`/`DeleteInput`), implementada em `evolution`+`mock`; os pontos
     `ErrProviderActionUnavailable` de `reaction`/`delete-for-all` viraram a chamada real (502 na
     falha de transporte da reaction; `failedIds` por-id no delete). **Pendente de wiring no
     `module.go`**: passar `omnichannel.WithActionsSecretBox(m.secretBox)` como argumento final de
     `NewActionsService` para as ações síncronas decifrarem a credencial **por instância** (sem isso,
     caem em `provider_config` + fallback de ambiente `EVOLUTION_*` do adapter). As demais sync ops
     (group/sync/import) seguem 409 até a F4 expor os métodos.

- **Nomes de grupos**: a UI identifica grupos exclusivamente pelo JID `@g.us` e nunca deriva
  rótulos a partir dos últimos dígitos. O adapter Evolution implementa a capacidade opcional
  `channel.GroupMetadataProvider`, consulta o `subject` oficial em `group/findGroupInfos` e o
  ingest persiste esse nome em `conversations.contact_name` de forma best-effort. Falha de
  metadata não interrompe o webhook; o front exibe `Grupo sem nome` até o provedor informar o
  nome real. `pushName` de participante nunca é usado como nome de grupo.
  O nome fica em cache em memória (`group_name_cache.go`, 6 h; falha 10 min) por conta,
  provider, instância e grupo: antes cada mensagem de grupo chamava o `findGroupInfos`
  dentro do webhook (~0,5 s) e o webhook passava de 2 s (`slow_route`, 2026-12-21).

4. **Migration `0208`** exige `docker compose build --no-cache api` (embed.FS não re-embute com cache).

## F4 — canal, webhook e sessão

- **Camada tradutora**: domínio e front só veem o shape canônico de `channel` (`Event`,
  `InboundMessage`, ...). Trocar de provider = 1 adapter novo; zero mudança no domínio.
- **Registry**: `channel.NewRegistry(mock.New(), evolution.New(EVOLUTION_BASE_URL, EVOLUTION_API_KEY, deps.Logger))`.
  `provider` da instância (`whatsapp_instances.provider`) resolve o adapter. Chave sem adapter → erro claro.
  O `logger` (variádico, opcional) só é usado para logar falha de `setWebhook` em Warn (sem vazar token).
- **Adapter `evolution`** (`channel/evolution/{client,adapter,parse}.go`): 1º adapter REAL (D-A),
  integração WHATSAPP-BAILEYS, header `apikey`, timeout 30s. Implementa `channel.Provider` +
  `channel.SessionManager`. `baseURL`/`apiKey` vêm da **instância** (`provider_config.baseURL` +
  `credentials_ciphertext`); `EVOLUTION_BASE_URL`/`EVOLUTION_API_KEY` são só **fallback de ambiente**.
  Em produção, `docker-compose.prod.yml` mantém `evolution` + `evolution-db` isolados no profile
  `omnichannel`, com volumes próprios e bind de troubleshooting apenas em `127.0.0.1`.
  `VerifyWebhook` compara `x-webhook-token` (fallback `apikey`) constant-time (`hmac.Equal`), fail-closed.
  `ParseWebhook` é defensivo: event de `event ?? type ?? data.event` normalizado; `MESSAGES_UPSERT`→
  message_received (pula `fromMe`), `MESSAGES_UPDATE`(ack)→message_status, `QRCODE_UPDATED`→qr_updated
  (extrai `data.qrcode.base64` OU `data.base64`), `CONNECTION_UPDATE`→session_status, resto→ignored.
  `ExternalEventID` = `{instância}:{tipo}:{id}` (mata colisão entre contas — armadilha 2). Mídia inbound:
  só mimetype/fileName/caption entram no domínio; o binário é reidratado por `DownloadMedia` (F6).
  Nunca loga a apiKey nem o body cru.
- **Auto-set do webhook** (`connect`): o adapter (re)configura o webhook da instância embutindo
  `headers:{apikey:<token>}` — o MESMO valor que o `VerifyWebhook` espera (`c.apiKey == expectedToken(cred)`),
  senão a Evolution não devolve token e todo inbound volta 401. O `webhookConfig` monta o OBJETO de config
  (sem envelope): o `create` embute-o direto em `body.webhook` (o envelope duplo `body.webhook.webhook.url`
  devolve 400 "Invalid url"); o `/webhook/set` o envolve em `{"webhook":{...}}`. A `webhookUrl` chega ao
  adapter via `cred.Config["webhookUrl"]`, montada no `credentialsFor` a partir de `WEBHOOK_RECEIVER_BASE_URL`
  - slug da conta. Falha de `setWebhook` é logada em Warn (não aborta o connect; url logável, token não).
- **Webhook** `POST /v1/webhooks/omnichannel/{provider}/{accountSlug}` — **público, FORA do gate**
  (não está sob `/v1/omnichannel`). Proteções na ordem: rate-limit `provider:slug:ip` → 429;
  content-type → 415; content-length (`MaxBytesReader`) → 413; **resolve conta por slug** → 404;
  `VerifyWebhook` (constant-time no adapter) → 401; `ParseWebhook` + **dedupe por
  `webhook_events UNIQUE(provider, external_event_id)`** na MESMA tx da escrita de domínio →
  202 `{status: accepted|duplicate|ignored}`. **Deviação documentada**: a conta resolve ANTES do
  verify (credencial é por instância — D-A; sem conta não há o que comparar; mesmo padrão do
  `site/http_ingest.go`). Instância desconhecida → **ignored** (nunca auto-cria — armadilha 1).
- **`account_id` do webhook** vem SEMPRE do `{accountSlug}` do path, resolvido no server; slug
  inexistente / conta inativa / módulo desabilitado → **404** (nunca 403).
- **Sessão** (`/v1/omnichannel/whatsapp/session/*`, `RequireAuthWithAccount`, só admin):
  `bootstrap` (limite de canais via `platform/modules.LimitReader` → 409; cria instância; promove
  default), `connect`, `status`, `qrcode`, `logout`. QR em cache de **memória** (sem Redis).
- **Estado de conexão autoritativo**: `connected` e `connectionState.instance.state` vêm
  exclusivamente do `SessionState` consultado no provider. `phone_number` é cadastro/identificador
  e nunca prova pareamento; preencher telefone manualmente não pode esconder o botão ou o QR.
- **QR via webhook**: a Evolution empurra o QR async por `QRCODE_UPDATED` (o `/instance/connect` nem
  sempre traz base64). O `qrCache` é **compartilhado** (criado no `module.go`, injetado no `SessionService`
  E no `InboundService`): o `SessionService` grava o QR síncrono do connect e lê no `/qrcode`; o
  `InboundService.ingestOne` grava o QR do webhook e limpa no `CONNECTION_UPDATE state=open`. Sem o cache
  compartilhado o QR do webhook nunca chegaria ao endpoint que o painel lê.
- **Credenciais**: gravadas cifradas (`credentials_ciphertext` via `platform/secretbox`), lidas
  decifradas só no service, expostas ao painel só como `{set,last4}`. Chave crua nunca em log/front.
- **Um número, uma instância**: validação INTERNA (`number_guard.go`) + índice único parcial
  `(account_id, phone_number)` (migration `0201`). Não consulta nenhum outro módulo.
- **Wiring**: `app.go` faz fail-fast do `OMNI_SECRETS_KEY` (`secretbox.FromEnv`) e injeta o Box
  no módulo (`omnichannel.New(omnichannel.WithSecretBox(box))`). Sem a env a api não sobe.

## F6 — envio via outbox e mídia

- **Produtor, não fila.** A tabela `messaging.outbox` é da **F2** e o engine (claim `FOR UPDATE
SKIP LOCKED`, retry classificado, dead-letter, monitor de presas) é da **F3**
  (`platform/jobs`). A F6 só **produz** job (`Enqueuer.Enqueue`) e é dona do **handler de envio**.
- **FIFO por conversa**: `ordering_key = conversation_id` (o engine garante a ordem; não burlar).
- **Idempotência escopada por conta**: `idempotency_key` vai **cru** — o `unique (account_id,
idempotency_key)` do outbox é o mecanismo (não prefixar com `account_id`). Chave do cliente:
  pré-checagem antes de gravar mídia/mensagem (reenvio → **mesma** mensagem, sem linha nova).
  Chave ausente → o servidor deriva uma aleatória por requisição. Corrida (2 POST simultâneos com
  a mesma chave): o `created=false` do `Enqueue` remove o órfão `PENDING` e devolve a vencedora.
- **`message` FAILED na falha terminal**: o engine só conhece o outbox. O handler **espelha**
  `jobs.Worker.settleFailure` (`isTerminalJobError`) e, quando a falha é terminal (unrecoverable
  ou tentativas esgotadas), marca a mensagem `FAILED` + audita **antes** de devolver o erro
  (que manda o job à dead-letter). Falha transitória → devolve o erro e a mensagem segue `PENDING`.
- **Mídia em disco, raiz PRIVADA** (`OMNICHANNEL_MEDIA_DIR`, default `data/media/omnichannel`):
  **fora de `UPLOADS_DIR`** — sob o `http.FileServer` de `/uploads` qualquer um baixaria a mídia
  sem token. `{root}/{accountId}/{conversationId}/{random}.{ext}`, `MkdirAll 0o750`, arquivo
  `0o600`, allowlist de mime. Decodificação **streaming** (`io.Copy` do `base64.Decoder`) com teto
  = `account_config.max_upload_mb`; estouro → **413**, mime fora do allowlist → **415**.
- **Serialização de `mediaUrl`** (spec C2): quando há `media_storage_key`, a coluna `media_url`
  guarda a **URL do endpoint** `/v1/omnichannel/conversations/{cid}/messages/{mid}/media` — nunca
  data URL, nunca o path de disco. `media_storage_key`/`media_source_kind` **não** entram no
  `messageCols` (nunca no JSON).
- **`GET /media`**: `http.ServeContent` (1º uso do repo) resolve `Range`/`206`/`Content-Range` sem
  `io.ReadAll` (D2). Content-Type explícito do mime salvo + `nosniff` + `Cache-Control: private,
no-store` + `Pragma: no-cache` + `Expires: 0`. Rehidratação one-shot
  (`requiresMediaDecrypt`/`url_encrypted`) via
  `provider.DownloadMedia` → grava disco → `message.updated` **completo** (sem `correlationId`).
- **Anti-SSRF** (`ssrf.go`, F12 reusa): valida o **IP resolvido** (não o hostname) no `Control` do
  dialer (fecha TOCTOU/DNS rebinding), sem seguir redirect. Bloqueia loopback/privado/link-local/
  CGNAT/metadata. `mediaUrl` http(s) no envio passa por aqui: scheme inválido → **422**, host
  interno → **403**.
- **Realtime account-wide**: produtores podem continuar usando eventos internos de mensagem para
  sinalizar mudança, mas o boundary publica somente `omnichannel.invalidate` com
  `{eventId, reason, occurredAt}`. Nenhum shape de mensagem, `correlationId`, ID de domínio ou mídia
  atravessa o WS. Auditoria permanece `MESSAGE_OUTBOUND_QUEUED|SENT|FAILED`.

### Mídia grande — upload direto, URL assinada e download em streaming (2026-12-09)

Vídeos de 60–75 MB falhavam nas duas pontas: o envio pelo painel estourava o corte de 90 MB do
corpo JSON (base64 infla ~33%) e virava "Body invalido"; a mídia que chegava do celular parava
no teto fixo de 60 MiB do adapter Evolution. Além disso, o worker passava à Evolution o
`media_url` (endpoint autenticado do painel), que ela não consegue baixar.

- **Upload multipart** (`http_send_upload.go`): `POST /conversations/{id}/messages` com
  `multipart/form-data` = parte `payload` (JSON do `SendMessageInput`, sem `mediaUrl`) **seguida**
  de `file`. O arquivo vai em streaming para `{raiz}/.uploads/{conta}/` com teto
  `max_upload_mb` (estouro → **413**), **antes** da transação de envio; `SaveUpload` move para o
  storage definitivo e o spool é apagado ao fim. Só esta rota estende o `ReadTimeout` global
  (15s → 30 min) via `http.ResponseController`. O JSON com data URL continua aceito; estouro do
  corpo JSON agora responde **413**, não 400. O front (`useOmnichannelInboxOutboundPipeline`)
  envia todo anexo por multipart.
- **Documento aceita qualquer tipo da allowlist** (vídeo/foto como arquivo, igual ao WhatsApp);
  IMAGE/VIDEO/AUDIO continuam exigindo o tipo da categoria. Allowlist ganhou zip/rar/7z/ppt(x)/
  rtf/odt/ods/octet-stream (sempre servidos com `nosniff`).
- **Saída para o provider** (`outbound_media_gateway.go`): com `media_storage_key`, o worker
  entrega `OMNI_INTERNAL_API_BASE_URL/v1/runtime/omnichannel/outbound-media/{messageId}?token=`
  (token secretbox, 15 min, preso a conta + mensagem de saída). Sem token válido → 401. Meta
  Cloud precisaria de URL pública: continua pendente.
- **Entrada da Evolution** (`channel/evolution/media_stream.go`): `getBase64FromMediaMessage` é
  lido em streaming (base64 decodificada direto para arquivo temporário, removido no `Close`);
  teto do adapter 1 GiB, efetivo = `max_upload_mb` da conta. O "Tentar novamente" usa o mesmo
  teto (antes, 60 MiB fixos). Chamadas de mídia à Evolution têm timeout de 10 min.

### Wiring pendente (F6) — a fazer no `module.go`/`app.go` (a F6 não os edita)

A F6 entrega os arquivos novos e as funções de registro; a costura no `handle`/boot é do
orquestrador (outras fases são donas de `module.go`/`app.go`/`http.go`). Ordem:

1. **Storage de mídia**: `media := omnichannel.NewDiskMediaStorage(omnichannel.MediaDirFromEnv())`
   (ou `cfg.OmnichannelMediaDir` se o `config.go` ganhar a env `OMNICHANNEL_MEDIA_DIR`).
2. **Outbox store + worker** (no `Build`, com `deps.Pool`/`deps.Logger`):
   `outboxStore, _ := jobs.NewPostgresStore(deps.Pool, jobs.DefaultTable)` ·
   `worker := jobs.New(outboxStore, jobs.Config{Logger: deps.Logger, WorkerID: hostname+pid})`.
3. **Services** (o `registry`/`secretBox`/`publisher` já existem no `Build`):
   `send := omnichannel.NewSendService(store, outboxStore, media, m.publisher, deps.Logger)` ·
   `mediaSvc := omnichannel.NewMediaService(store, media, registry, m.secretBox, m.publisher, deps.Logger)` ·
   `outHandler := omnichannel.NewOutboundHandler(store, registry, m.secretBox, m.publisher, deps.Logger)`.
4. **Registrar o handler + iniciar o worker**:
   `worker.Register(omnichannel.OutboundJobKind, outHandler)` · `worker.Start(bootCtx)` no boot ·
   `worker.Close()` no `Handle.Close()` (parada limpa, como `Module.Close()`).
5. **Rotas**: no `handle.RegisterRoutes`, `omnichannel.RegisterSendRoutes(mux, send, mediaSvc, h.authMiddleware)`.
6. **Env/volume**: `OMNICHANNEL_MEDIA_DIR` (default `data/media/omnichannel`) — **fora de
   `UPLOADS_DIR`**; volume novo no compose (dev+prod) e **no backup** (a mídia não está no Postgres).
7. **Migration `0207`** exige `docker compose build --no-cache api` (embed.FS não re-embute com cache).

Camadas **estritas**: `handler → service → repository`. O handler não toca o banco; o
repository não conhece HTTP. **Teto de ~450 linhas/arquivo vale integralmente aqui** (é código
novo — a violação consciente do port é só do front, canônico §14.3).

**Sem pacote de uuid** (padrão da casa): `string` + cast no SQL (`$1::uuid`). Coluna nullable →
scan em `*string`, nunca no tipo puro. `jsonb` → `json.RawMessage`, nunca scan direto em struct.

## Ao mexer em `back/`

`docker compose up -d --build api`. **Migration nova → `docker compose build --no-cache api`**
e depois `up -d api`. Portas são fixas (api=9091) — não alterar.

## E1 — entrega, reply, midia inbound e takeover

- `fromMe=true` e sempre `OUTBOUND/provider_device`; nunca dispara triagem IA. Dedupe e eco de
  envio convergem pela unique `(account_id, instance_scope_key, external_message_id)`.
- ACK do provider so avanca `PENDING -> SENT -> DELIVERED -> READ`; erro/delecao sao estados
  explicitos e `provider_error_code` aceita apenas codigo seguro.
- Reply outbound resolve a mensagem na mesma conta+conversa e envia a referencia externa pelo
  adapter. Reply inbound pode guardar external fallback e deve reconciliar a FK local depois.
- Midia inbound e job `omnichannel.media.fetch` com payload contendo apenas `messageId`. O handler
  rele instancia/credencial/limite no PostgreSQL, publica o arquivo por temp+fsync+rename, persiste
  hash/estado e emite realtime. `GET /media` apenas serve arquivo privado `ready`; nunca baixa do
  provider no request. Retry rearma exclusivamente esse kind/idempotency key. O diretorio
  `/app/data/media/omnichannel` usa o volume exclusivo `api_omnichannel_media`; nunca montar sob
  `/app/data/uploads`. A migration 0214 autoriza somente os eventos de auditoria
  `MESSAGE_MEDIA_READY|FAILED|RETRY` adicionados pela E1.
- `ai_generation` e capturada antes da chamada ao modelo. Merge e criacao atomica de mensagem IA
  - outbox exigem conversa `ai_active` e a mesma geracao. Evento humano incrementa a geracao e
    cancela saidas IA pendentes dentro da transacao.

## E5 — handoff, SLA e policies determinísticas

- `messaging.handoffs` é o snapshot autoritativo da transferência: sempre criado sob lock da
  conversa, com idempotência por conta, resumo/campos sanitizados e invalidação de dispatch/outbox
  de IA na mesma transação. `policy_id` e `policy_snapshot` preservam a decisão mesmo quando a
  configuração muda depois.
- `messaging.handoff_policies` é CRUD administrativo sob `omnichannel.settings.manage`. Conditions
  aceitam somente chaves fechadas (`reasonCode`, `sourceState`, `departmentId`, `channel`,
  `intent`, `relationshipStatus`, `lifecycle`, `tag`, `slaRisk`, `confidenceMin/Max`, `hourUtc`);
  o backend rejeita chaves desconhecidas, segredos, regex e expressões livres.
- A avaliação é ordenada por `priority asc, id asc`, usa estado/contato/extracted_fields sob lock e
  escolhe target ativo, depois fallback ativo, depois o alvo sugerido/default. Nem n8n nem o modelo
  escolhem fila, escrevem `messaging.*` ou enviam aviso; qualquer aviso futuro deve passar pela
  outbox e capability do adapter.
- A aba `Handoff` em `OmnichannelConfigDrawer` apenas configura as policies; o inbox lê handoff/SLA
  pela API autoritativa. Não criar estado booleano paralelo (`ai_active`, `assigned`) no frontend.

## CI-01/CI-07 — cliente por canal (a inteligência opcional foi removida)

- `messaging.channel_client_bindings` é o ownership histórico do recurso WhatsApp/Instagram.
  `automation_profiles` continua sendo configuração de IA e nunca substitui esse binding.
- Inbound resolve pela borda `[effective_from,effective_to)` no timestamp do provider e grava
  snapshot em conversa/touchpoint. Ausência não bloqueia persistência humana; vira `unresolved`.
  Ambiguidade ou client inválido vira `quarantined`.
- APIs `/v1/omnichannel/channel-client-bindings*`, exceptions, preview/apply de reparo e policy
  exigem `omnichannel.instances.manage`, account do Principal e client do catálogo permissionado.
- Reassign encerra o intervalo e cria sucessor; não altera histórico. End só é aceito depois de o
  recurso ser desativado. Toda mutação exige reason, idempotency key e optimistic revision.
- Policy administrável: `channelBindingMode=legacy|shadow|enforced` (os modos de Customer
  Intelligence saíram em 2026-12-12). `enforced` exige todo recurso ativo resolvido.
- Todo inbound novo com snapshot de binding `resolved` cria, na mesma transação da mensagem,
  um evento em `messaging.customer_data_outbox`. O payload é ID-only e deve permanecer sem nome,
  telefone, conteúdo, prompt ou credencial.
- `customer_data_outbox` é uma lane própria do `platform/jobs`, separada do sender e de
  `intelligence_outbox`. O worker reidrata a evidência autoritativa e chama Customer Data apenas
  pela bridge do composition root; IA desligada não desativa essa ingestão.
- Binding `unresolved|quarantined`, grupo, eco `fromMe` e canal não suportado não alimentam
  Customer Data, mas continuam sendo persistidos e exibidos pelo chat humano.
- O insert só enfileira quando o Customer Data atende o par account/client (mesma regra de
  `ResolveServiceScope`): agência atendendo o próprio número (client = a agência) não gera
  evento. Antes de 2026-12-21 isso gerava job morto a cada mensagem (`job_dead`).

## Cofre compartilhado do Assistente 360 — Anthropic (0292)

- `messaging.ai_credentials` aceita credenciais nomeadas `openai|anthropic|gemini|glm` para o
  Assistente 360. O catálogo é account-scoped, mascarado e pode incluir credencial herdada da
  agência canônica; segredo nunca volta ao frontend.
- O keyring legado dos agentes Omnichannel continua aceitando apenas os providers já suportados
  por esses agentes. Adicionar Anthropic ao cofre compartilhado não altera o brain/outbox/canais.
- A listagem de modelos Anthropic usa `GET /v1/models` com `x-api-key` e
  `anthropic-version: 2023-06-01`; nunca envia `Authorization: Bearer` para esse provider.

## Conhecimento compartilhado — CT-06

knowledge_bridge.go delega corpus/FTS ao repositório owner `modules/knowledge`;
knowledge_model mantém aliases compatíveis e store_knowledge só bindings do agente.
Rotas/permissões/knowledge.search preservadas. Base fiscal não aparece nem pode
ser acessada por ID/binding legado. Documento publicado/arquivado é imutável;
chunks publicados não podem ser substituídos. Nenhuma mudança em atendimento,
dispatch, canais, n8n ou credenciais.
