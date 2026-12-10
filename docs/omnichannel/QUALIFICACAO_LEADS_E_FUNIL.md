# Qualificação de leads, funil e atendimento automatizado — plano

Status (2026-12-10): **L0–L4 e L7 implementados localmente** (sem commit/deploy); L5 (Lead Ads,
Click-to-WhatsApp) e L6 (templates) esperam a API oficial da Meta. Contrato em
`back/internal/modules/omnichannel/AGENT.md` § "Funil de leads".

Atualização (2026-12-10, noite): a **API oficial já está pronta localmente** (troca de provider
por número, templates, janela de 24 h, PIN, webhook, saúde e alertas; migration 0341). O anúncio
Click-to-WhatsApp já vira touchpoint `ad_click`. Falta o teste com o número de teste da Meta,
feito pelo dono: `docs/omnichannel/RELATORIO_API_OFICIAL_E_UX.md`.

### Decisões do dono (2026-12-09)

- **Quem configura**: o admin, dentro do **treinamento do agente** de IA (versionado com ele).
  Nada de questionário automático: o admin diz o que extrair em cada etapa e a IA extrai
  **conversando** (no máximo uma pergunta por mensagem).
- **A IA pode encerrar** (etapas "ganho"/"perdido" descritas no treinamento).
- **Manual sempre sobrescreve**: mover/editar/encerrar à mão grava `manual_at`; a IA não desfaz a
  etapa (vira evento `ai_rejected`) e nunca sobrescreve dado editado por humano. Iniciar ou
  reiniciar o funil é manual; contato encerrado não ganha card novo sozinho.
- **Número pessoal**: o WhatsApp conectado é o número pessoal do dono. Proibido envio em massa,
  follow-up ativo/automático e teste com envio real. O encerramento por inatividade só muda o
  card — nunca envia mensagem. Reativação (L6) só com a API oficial e número próprio de teste.

## 1. Objetivo

Atender um volume grande de leads sem colocar um humano em cada conversa:

- a IA recebe o lead, entende o que ele quer e coleta os dados que importam;
- apresenta produtos, informações e responde objeções **somente com dados do banco**;
- decide, por regras configuradas, o próximo passo: seguir conversando, avançar de fase,
  transferir para humano, agendar retorno ou encerrar;
- o time vê tudo num **funil (kanban)**, com filtros, e só recebe o lead quando ele vale o
  tempo de uma pessoa.

## 2. Como os grandes players fazem (referências)

Resumo do comportamento público dos produtos (conhecimento até 2026; confirmar detalhes antes de
copiar telas).

| Produto | O que vale copiar |
|---|---|
| **Kommo (amoCRM)** | CRM nascido no WhatsApp. Funil kanban por negócio; cada etapa tem gatilhos ("ao entrar na etapa": mandar mensagem, rodar bot, criar tarefa, mudar responsável). O bot conversa e **move o card sozinho** conforme a resposta. Origem do lead fica no card. |
| **HubSpot** | Separa **estágio de ciclo de vida do contato** (Lead → MQL → SQL → Oportunidade → Cliente) de **negócio em pipeline**. Lead scoring em duas dimensões: **perfil (fit)** e **engajamento**. Chatflow com perguntas de qualificação que gravam em propriedades do contato; roteamento round-robin para o vendedor. |
| **Salesforce (Agentforce SDR)** | Agente de IA que qualifica lead inbound, responde dúvidas com dados da empresa, nutre e marca reunião; regras de atribuição decidem o dono. Critérios estilo **BANT**. Tudo auditável e com "humano no circuito". |
| **Intercom Fin / Zendesk AI** | IA resolve primeiro; **procedimentos** e regras definem quando transferir; coleta atributos durante a conversa; resumo automático no handoff; métrica de "resolução pela IA". |
| **Respond.io** | **Lifecycle no contato** atualizado pela IA ou por workflow; encerramento de conversa com **categoria + resumo obrigatórios**; workflows por evento (sem resposta há X → follow-up → fecha). |
| **Qualified / Drift (Piper, AI SDR)** | Qualificação conversacional com **playbook**: perguntas, critérios de corte, roteamento para o vendedor certo, agendamento direto. |
| **RD Station / Octadesk / Blip (Brasil)** | Lead scoring perfil × interesse, funil Lead → MQL → Oportunidade, bot de triagem no WhatsApp, distribuição por fila. Integração com formulários e anúncios. |

Padrões que se repetem em todos:

1. **Contato ≠ oportunidade.** A pessoa tem um estágio de relacionamento; cada interesse de compra
   é um card no funil.
2. **Qualificação = campos estruturados + nota.** Não é "a IA achou"; são respostas gravadas
   (orçamento, prazo, interesse, região…) que somam pontos.
3. **Etapas têm ações automáticas e critérios de saída.** O bot move o card; o humano pode
   corrigir.
4. **Toda conversa termina com um desfecho categorizado** (qualificado, sem perfil, sem resposta,
   resolvido, comprou…).
5. **Humano só entra com contexto**: resumo, campos coletados, motivo da transferência.
6. **Métricas por etapa e por origem** (custo e conversão por campanha).

Frameworks de qualificação usados: **BANT** (orçamento, autoridade, necessidade, prazo),
**CHAMP** (desafio, autoridade, dinheiro, prioridade), **GPCT**. Para varejo/serviços B2C o
recorte prático é: **interesse/produto, orçamento, prazo/urgência, quem decide, região/loja** e
**canal preferido**.

## 3. O que o Omni já tem (não recriar)

| Peça | Onde | Serve para |
|---|---|---|
| Contato com `relationship_status`, `tags`, `custom_fields`, `owner_user_id`, `classification_*`, `last_qualified_at` | `messaging.contacts` | base do lead; hoje `relationship_status` tem só `new_lead` |
| Identidade multiorigem, consentimento append-only, merge, **segmentos** com filtro fechado (`segment.filter.v1`) | `customerdata` (`customer_data.*`) | deduplicar leads de várias fontes, LGPD, filtros salvos |
| Estado da conversa (FSM), `queue_id`, `department_id`, `extracted_fields`, `ai_generation` | `messaging.conversations` + `omnichannel` | quem está atendendo, campos extraídos |
| Triagem/resposta por IA, recomendações (`recommendation.offer`, `follow_up`), processos headless | `customerintelligence` | cérebro; propõe `InteractionDecision`, nunca escreve no canal |
| Handoff com policies determinísticas (condições fechadas, prioridade, fallback), SLA | `messaging.handoffs`, `handoff_policies` (E5) | transferir para humano com regra |
| Perfil de automação por cliente/número, encerramento automático (desligado por padrão) | MVP de automação (`automation_profiles`) | ligar/desligar IA por cliente |
| Catálogo de produtos | `crm/catalog` | IA apresentar produtos |
| Conhecimento compartilhado | `knowledge`, CT-06 | informações e respostas da empresa |
| Envio de mídia (corrigido em 2026-12-09) | omnichannel | mandar foto/vídeo/PDF de produto |
| Anúncios Meta | `meta_ads` | custo por lead/campanha |

Lacunas (já apontadas em `evolucao/E4_AUDIT_CRM_2026-07-21.md`): não há funil, não há etapa
configurável, não há UI de contato com lifecycle/campos/notas, não há score nem desfecho
categorizado, não há entrada de leads por API/importação.

## 4. Modelo proposto

### 4.1 Conceitos

- **Contato / relacionamento** (já existe): a pessoa. Ganha um **lifecycle** fechado:
  `lead` → `qualificado` (MQL) → `oportunidade` (SQL) → `cliente` → `inativo`; mais
  `desqualificado`.
- **Funil (pipeline)** por conta-cliente: lista ordenada de **etapas**. Cada etapa tem tipo
  `aberta | ganha | perdida`, cor, SLA e **ações de entrada**. Começar com **um funil por
  cliente**; múltiplos funis depois.
- **Card (oportunidade)**: um interesse de um contato num funil. Guarda etapa, origem, dono,
  valor estimado, score, motivo de perda e o vínculo com a conversa. Um contato pode ter mais de
  um card ao longo do tempo.
- **Playbook de qualificação** por cliente: quais campos coletar, perguntas sugeridas, peso de
  cada resposta no score, critérios de corte e de "qualificado".
- **Desfecho da conversa**: categoria obrigatória ao encerrar (IA ou humano) + resumo.

### 4.2 Tabelas (rascunho; nomes a revisar na migration)

```
messaging.pipelines            (id, account_id, client_account_id, name, is_default, revision)
messaging.pipeline_stages      (id, pipeline_id, account_id, position, name, kind open|won|lost,
                                sla_minutes, entry_actions jsonb (catálogo fechado), color)
messaging.lead_cards           (id, account_id, client_account_id, contact_id, pipeline_id,
                                stage_id, conversation_id?, source, source_ref, owner_user_id,
                                score_fit, score_intent, score_total, estimated_value,
                                qualification jsonb (campo → valor + evidência + origem),
                                lost_reason, stage_entered_at, closed_at, revision)
messaging.lead_card_events     (append-only: moved, field_set, scored, owner_changed, closed;
                                actor = user | ai | rule, motivo, snapshot)
messaging.qualification_playbooks (id, account_id, client_account_id, version, fields jsonb,
                                rules jsonb, thresholds jsonb, status draft|active)
messaging.conversation_outcomes (conversation_id, category, summary, actor, decided_at)
```

Regras da casa valem: `account_id` + `client_account_id` em tudo, banco como fonte de verdade,
eventos append-only, `revision` para concorrência no drag-and-drop do kanban, catálogo fechado
de ações e condições (mesmo padrão das handoff policies: nada de expressão livre).

### 4.3 Quem decide o quê

```
mensagem do lead
  → IA (customerintelligence) propõe: resposta + campos extraídos (com evidência e confiança)
                                      + sugestão: continuar | apresentar X | avançar etapa |
                                                  transferir | agendar retorno | encerrar(categoria)
  → Omnichannel aplica REGRAS do playbook/funil (determinístico, auditado):
        grava campos aceitos → recalcula score → avalia critérios →
        move card / dispara ações da etapa / handoff policy / encerra
  → humano pode sobrescrever qualquer coisa (vira evento com actor=user)
```

A IA **nunca** move card nem encerra direto: ela propõe, a regra aplica. Igual ao contrato atual
de `InteractionDecision` e das handoff policies. Isso mantém auditoria e permite "modo sombra".

### 4.4 Comportamentos da conversa

| Situação | Comportamento padrão (configurável por cliente) |
|---|---|
| Lead novo chega | cria/reaproveita contato (dedupe via customerdata), cria card na 1ª etapa com origem |
| Faltam dados | IA pergunta **um campo por vez**, em linguagem natural, na ordem do playbook |
| Pergunta sobre produto/preço/estoque | busca no catálogo; responde só com dado do banco; manda foto/ficha se houver; sem dado → diz que confirma e marca para humano |
| Objeção ("tá caro", "vou pensar", "não confio") | usa a **biblioteca de objeções** do cliente (argumentos aprovados, provas, condições permitidas); nunca inventa desconto |
| Atingiu critério de qualificado | move para "Qualificado", aplica handoff policy (fila/vendedor), manda resumo para o humano |
| Fora do perfil (critério de corte) | responde com cortesia, oferece alternativa se houver, encerra como `desqualificado` com motivo |
| Pediu humano / irritação / assunto sensível | handoff imediato (já existe) |
| Sem resposta | follow-up 1 após X h, follow-up 2 após Y h, depois encerra como `sem_resposta` e card vai para "Nutrição" ou "Perdido". Fora da janela de 24 h só com **template Meta** |
| Já é cliente / pós-venda | não entra no funil de vendas; segue fila de atendimento |
| Conversa resolvida | encerra com categoria e resumo |

### 4.5 Score

- **Fit (perfil)**: respostas do playbook (orçamento na faixa, região atendida, produto que a
  loja vende, decisor).
- **Intenção/engajamento**: urgência declarada, pediu preço/condição, respondeu rápido, voltou a
  falar, clicou em anúncio específico.
- Pesos e limites configurados por cliente; o score é **calculado pelo servidor**, a IA só
  fornece os campos com evidência (trecho da mensagem). Score explicável: o card mostra de onde
  veio cada ponto.

### 4.6 Entrada de leads

| Fonte | Depende de |
|---|---|
| WhatsApp inbound (já existe) | — |
| **Click-to-WhatsApp** (anúncio → conversa) com dados do anúncio | **API oficial Meta** (campo `referral`) |
| **Meta Lead Ads** (formulário do anúncio) | webhook Meta + permissão de página |
| Formulário do site | módulo `site` |
| Importação CSV | tela de importação com mapeamento de colunas e dedupe |
| **API/webhook genérico** de entrada (outras plataformas) | endpoint com token por cliente, idempotente |
| Clientes do ERP | `crm/erp` (já importa clientes) |

Todo lead importado passa pelo **consentimento** (customerdata). Lead importado sem opt-in **não**
recebe mensagem ativa. Disparo ativo em massa só pela **API oficial com templates aprovados**:
pelo Evolution o número corre risco de banimento.

### 4.7 Kanban e filtros (front)

- Quadro por funil: colunas = etapas; card com nome, origem, score, último contato, dono, tempo
  na etapa (SLA em vermelho), tags.
- Arrastar card = mover etapa (com motivo quando for "perdido").
- Filtros: origem/campanha, dono, score, etapa, tempo parado, tags, campos do playbook; salvar
  filtro como **segmento** (`segment.filter.v1`).
- Abrir card = painel do contato: dados, campos coletados com evidência, linha do tempo
  (mensagens, mudanças de etapa, quem fez), notas, conversas.
- Visão em lista para volume alto, com ações em massa (atribuir, mover, tag).
- Realtime pelo mesmo canal por usuário já implementado (só ponteiros, projeção por permissão).

### 4.8 Métricas

Conversão entre etapas, tempo médio por etapa, % resolvido só pela IA, % transferido, motivo de
perda, leads qualificados por origem/campanha, **custo por lead qualificado** (cruzando
`meta_ads`), tempo até primeiro atendimento humano. Alertas na observabilidade: fila de
qualificados parada além do SLA, taxa de handoff anômala, IA sem resposta (já existe `ai_down`).

## 5. Fases sugeridas

Situação: L0 ✅ · L1 ✅ · L2 ✅ (sem modo sombra: a IA aplica; o manual sempre vence) ·
L3 ✅ só mover/encerrar/inatividade, **sem follow-up com envio** · L4 ✅ objeções no treinamento
(catálogo continua nas ferramentas/conhecimento existentes) · L5 ⏳ API Meta · L6 ⏳ API Meta ·
L7 ✅ métricas no board (alertas ficam para depois).

| Fase | Entrega | Valor | Depende |
|---|---|---|---|
| **L0** | Decisões da §6, migrations de funil/etapas/cards/eventos/desfecho, API CRUD | base | — |
| **L1** | Kanban + painel do contato + mover manual + desfecho obrigatório ao encerrar | time já organiza leads sem IA | L0 |
| **L2** | Playbook de qualificação por cliente + IA extraindo campos e score em **modo sombra** (sugere, humano confirma) | medir acerto da IA antes de automatizar | L1 |
| **L3** | Regras automáticas: mover etapa, handoff por critério, encerrar desqualificado, follow-up/inatividade | escala | L2 + medição |
| **L4** | Catálogo + biblioteca de objeções + materiais como ferramentas da IA | IA vende, não só tria | L2 |
| **L5** | Entrada: CSV, webhook genérico, Lead Ads, Click-to-WhatsApp | mais origem e atribuição | **API Meta** para Lead Ads/CTWA |
| **L6** | Nutrição/reativação com templates (fora da janela de 24 h) | recuperar lead frio | **API Meta** |
| **L7** | Dashboards de funil e custo por lead qualificado + alertas | gestão | L1+ |

Ordem recomendada: **API Meta em paralelo com L0–L1** (não dependem dela), depois L2–L4, e L5–L6
já em cima da API oficial.

## 6. Decisões em aberto (precisam do dono)

1. **Um funil por cliente** no começo, ou já vários (ex.: vendas, pós-venda)? Recomendação: um.
2. **Card = oportunidade** separado do contato (padrão HubSpot/Kommo)? Recomendação: sim.
3. **Etapas padrão** sugeridas: Novo → Em qualificação → Qualificado → Em negociação → Ganho /
   Perdido, mais Nutrição. Ajustar por segmento dos clientes.
4. **Campos do playbook padrão** para os clientes atuais (joalheria/varejo?): interesse, ocasião,
   orçamento, prazo, loja/região, decisor?
5. **Automação começa em modo sombra?** Recomendação: sim, por 1–2 semanas por cliente.
6. **Quem configura** playbook/objeções: o cliente (tela) ou nós (admin)? Recomendação: admin
   primeiro, tela do cliente depois.
7. Encerramento automático de desqualificado e de sem resposta: liga por padrão ou opt-in?
   Recomendação: opt-in por cliente (o encerramento automático já nasce desligado hoje).
