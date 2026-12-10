# API oficial do WhatsApp + revisão de UX do omnichannel — relatório (2026-12-10)

Tudo está **local**: nada de commit, push ou deploy. Migrations novas:

- **0340**: funil;
- **0341**: troca de API;
- **0342**: saúde do número e correção do check de webhook.

Sugestão de branch, aguardando sua aprovação: `feat/funil-leads-api-oficial`.

## 1. O que você ganha

- **Cada número escolhe a API**: WhatsApp por QR (Evolution) ou API oficial da Meta. Para trocar,
  basta um botão em Configurações → Números, e dá para voltar a qualquer momento.
- **A troca não perde nada**: conversas, contatos, funil, notas e regras continuam. A mesma
  conversa segue depois da troca (provado em teste automatizado com banco real).
- **As credenciais ficam guardadas**: ao trocar de API, os dados da outra continuam salvos. Voltar
  não pede para configurar de novo.
- **Janela de 24 h no chat**: uma faixa discreta mostra quanto falta para a janela fechar. Quando ela
  fecha, a caixa de texto dá lugar ao botão "Enviar modelo" (escolher, preencher variáveis, ver a
  prévia).
- **Mensagem que falhou diz o motivo** em português. Exemplos: "fora da janela de 24 h",
  "token expirado", "número bloqueado pela Meta".
- **Configuração em passos** na tela do número:
  - salvar dados;
  - copiar a URL do webhook;
  - ligar o webhook automaticamente;
  - testar a conexão (qualidade, limite, nome);
  - registrar com PIN;
  - sincronizar modelos.
- **Alertas** no painel de observabilidade:
  - token inválido;
  - número bloqueado;
  - falhas de envio;
  - modelos recusados;
  - qualidade do número caindo (amarela ou vermelha);
  - número fora do ar;
  - webhook mudo (o painel envia, mas a Meta não devolve nada).

  A saúde de cada número na Meta é conferida a cada 15 minutos.

- **Menos cliques**:
  - Automação abre na mesma página (`?view=automacao`), como o funil. Trocar entre Conversas,
    Funil e Automação não recarrega nem perde a conversa aberta.
  - "Configurar" virou botão direto no topo; antes ficava escondido no menu "…".
  - Chips de status na lista de conversas: Todas · Abertos · Pendentes · Encerrados, em 1 clique.

## 2. Bugs encontrados e corrigidos no caminho

| Bug                                              | Efeito                                                            | Correção                                                 |
| ------------------------------------------------ | ----------------------------------------------------------------- | -------------------------------------------------------- |
| Template gravado como `TEMPLATE`                 | erro 500 em todo envio de modelo (o banco só aceita TEXT/IMAGE/…) | grava como TEXT + metadado; o worker envia como TEMPLATE |
| Touchpoint `instagram_mention` fora do check     | menção do Instagram falhava ao gravar                             | incluída na 0341 (junto com `ad_click`)                  |
| Campo de credencial da Evolution                 | podia sobrescrever o token da Meta                                | o back recusa em número da Meta                          |
| Escopo da conversa por `phone_number_id`         | a troca abriria uma conversa nova para o mesmo cliente            | normalizado para o nome da instância                     |
| `wa_id` da Meta ≠ JID da Evolution               | contato duplicado na troca                                        | convertido para o mesmo JID                              |
| Rota `/omnichannel/automacao`                    | desmontava o inbox (perdia rascunho e scroll)                     | virou visão da mesma página                              |
| Mídia de saída na Meta                           | exigia URL pública do arquivo                                     | o back faz upload direto na Meta                         |
| Erro da Graph sem código                         | não dava para saber o motivo nem parar de re-tentar               | código seguro `meta_<n>`; bloqueios não são re-tentados  |
| Check de `webhook_events` só aceitava maiúsculas | o status FAILED da Meta (`meta_131047`) não era gravado           | 0342 aceita `meta_<n>` (provado com insert e no teste)   |
| `contacts/crm?status=all`                        | erro 400 a cada abertura do inbox (achado no print)               | comparação corrigida + teste                             |
| Sync de histórico na Evolution                   | um 409 repetido a cada poucos segundos (achado no print)          | para depois do primeiro 409                              |
| Reação/apagar com dois números na Meta           | usava o token e o número da primeira instância, não da conversa   | usa o número da conversa (teste 3b)                      |
| Webhook com dois números no mesmo corpo          | bastava a assinatura de um para aceitar o evento do outro         | cada número precisa validar a assinatura                 |
| Desafio do webhook antes da troca                | "Ligar webhook" falhava enquanto o número estava na Evolution     | aceita o verify token guardado da conta                  |

## 3. Testes executados (todos passando)

- Go:
  - `go vet`, `gofmt` e `go test` em `omnichannel/...` e `observability/...`;
  - golangci-lint com 0 problemas.
- Integração com banco real descartável:
  - `scripts/dev/test-cloud-integration.sh` cobre:
    - configurar, conflito e troca;
    - desafio do webhook antes da troca;
    - webhook assinado caindo na mesma conversa;
    - recusa de assinatura inválida e de corpo misto;
    - credencial certa com dois números;
    - FAILED `meta_131047`;
    - qualidade amarela→vermelha;
    - webhook mudo e a exclusão pós-troca;
    - modelos, janela, volta para a Evolution e auditoria;
  - `scripts/dev/test-funnel-integration.sh`.
- Regras de alerta: `TestOmnichannelCloudNumberRules` (severidade, sem duplicar, sem alerta
  quando está tudo bem).
- Web:
  - vitest com 183 testes em 33 arquivos;
  - Prettier e ESLint nos arquivos alterados;
  - Vite compila os arquivos alterados (HTTP 200);
  - sha256 host × container conferido nos 43 arquivos.
- `npm run precommit:check`: "Pronto para commit".
- API reconstruída, `migration_up_ok`.

**Não validado** (falta número ou dado local):

- **Envio real.** Nada foi enviado, por causa da regra do número pessoal.
- **Faixa da janela de 24 h e "Enviar modelo" com número Meta de verdade.** Não há número Meta
  local; a regra está coberta por teste, não por print.
- **Quadro do funil com leads.** Não existe funil criado localmente, então o print mostra o
  estado vazio.

## 4. Como testar a API oficial (passo a passo)

> **Atenção: não migre o seu número pessoal para a API oficial.** Um número registrado na Cloud API
> deixa de funcionar no app do WhatsApp do celular. Teste com o **número de teste gratuito da
> Meta**, e só para o seu próprio celular, com mensagens manuais.

### 4.1 Na Meta (uns 10 minutos)

1. Acesse developers.facebook.com → **Criar app** → tipo **Empresa** → adicione o produto
   **WhatsApp**.
2. Em WhatsApp → **Configuração da API**, a Meta cria um **número de teste**. Anote:
   - **ID do número de telefone** (Phone number ID);
   - **ID da conta do WhatsApp Business** (WABA ID);
   - o **token de acesso temporário** (vale 24 h; para durar, gere um token de usuário do sistema
     no Gerenciador de Negócios com as permissões `whatsapp_business_messaging` e
     `whatsapp_business_management`).
3. Em "Para", adicione **o seu celular** como destinatário de teste e confirme o código.
4. Em Configurações do app → **Básico**, copie a **Chave secreta do app** (App secret). Ela valida a
   assinatura do webhook.

### 4.2 Webhook local (precisa de https)

A Meta só entrega webhook em URL pública https. No Mac, a API responde em
`http://localhost:8080`. Para expô-la:

1. Instale um túnel, por exemplo `brew install cloudflared`, e rode
   `cloudflared tunnel --url http://localhost:8080`. Ele imprime `https://<algo>.trycloudflare.com`.
2. Em `back/.env`, que é ignorado pelo Git, adicione
   `OMNI_PUBLIC_WEBHOOK_BASE_URL=https://<algo>.trycloudflare.com`, sem barra no fim.
3. Recrie a API com `docker compose -f docker-compose.yml -f compose.mac-local.yaml up -d api`.

Sem o túnel, dá para fazer tudo menos receber mensagens: salvar, testar a conexão e sincronizar
modelos. A tela avisa que falta a URL pública.

### 4.3 No Omni

1. **Omnichannel → Configurar → Números**. Crie um número novo, por exemplo "Teste Meta", com a
   API **"API oficial da Meta (WhatsApp Cloud)"**. **Não mexa no seu número atual.**
2. No cartão do número, preencha os IDs, o token e a chave secreta, e salve.
   - O verify token pode ficar em branco: o Omni gera um e mostra **uma vez**.
3. **Testar conexão**: deve mostrar o nome verificado, a qualidade e o limite de envio.
   - Se der erro, a mensagem diz o que fazer (ex.: "token expirado — gere outro").
4. **Ligar webhook automaticamente**: com o túnel ativo, assina o app na WABA com a URL certa.
   - Outra opção: em "Como o webhook é ligado", escolha a configuração no painel do app e cole a
     URL e o verify token em WhatsApp → Configuração → Webhook, assinando o campo `messages`.
5. **Registrar com PIN**: **não é necessário para o número de teste**. É só para um número próprio
   que você migrar no futuro. O PIN são 6 dígitos que você escolhe; é a verificação em duas
   etapas do número.
6. **Modelos → Sincronizar**: traz os modelos aprovados, como o `hello_world` que a Meta cria.
7. Pronto: o topo do inbox mostra "API oficial do WhatsApp" quando esse número está selecionado.
   - Para testar a **troca**, use um número QR de teste (nunca o pessoal): abra a seção recolhida
     "API oficial da Meta" no cartão dele, salve os dados e clique em **"Usar a API oficial neste
     número"**. "Voltar para o WhatsApp por QR" desfaz a troca.

### 4.4 Roteiro de teste no chat

| #   | Ação                                                         | Esperado                                                                                         |
| --- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------ |
| 1   | Do seu celular, mande "oi" para o número de teste            | conversa aparece no inbox em segundos, com a faixa "Janela de 24 h aberta · fecha em 23 h…"      |
| 2   | Responda pelo painel (texto, imagem, áudio)                  | chega no celular; a imagem vai sem precisar de URL pública                                       |
| 3   | Reaja a uma mensagem nos dois sentidos                       | a reação aparece nos dois lados                                                                  |
| 4   | Mande localização ou contato pelo celular                    | vira texto legível (link do Maps, nome/telefone)                                                 |
| 5   | Numa conversa com mais de 24 h sem mensagem do cliente       | a caixa de texto some e aparece "Enviar modelo"                                                  |
| 6   | Envie o `hello_world`                                        | chega no celular; a bolha mostra o modelo                                                        |
| 7   | Troque o token por um inválido e tente enviar                | a bolha mostra "token inválido" e o alerta `omni_cloud_token_invalid` aparece na observabilidade |
| 8   | (número QR de teste trocado) "Voltar para o WhatsApp por QR" | volta para a Evolution com a credencial antiga; as conversas continuam                           |

## 5. Conferência visual com prints (navegador automático, 1440 × 900)

Login com o seu usuário num perfil isolado do Chrome. A senha não foi gravada em arquivo nem em
memória. Cada tela foi aberta numa aba nova, contando as respostas HTTP com erro e os erros de
console daquela carga.

| Tela                      | HTTP >= 400  | Erros de console | O que o print mostra                                                                                                                                                                                                                                                 |
| ------------------------- | ------------ | ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Inbox sem conversa        | 0            | 0                | abas Inbox · Funil · Automação, "Configurar" no topo, chips Todas · Abertos · Pendentes · Encerrados, horário da lista ("00:17", "Ontem", "22/07/26"), ícone no lugar da letra quando o contato só tem número, estado vazio "Nenhuma conversa aberta" sem o composer |
| Inbox com conversa aberta | 1 (esperado) | 0                | cabeçalho com Assumir/Encerrar, painel "Regra da IA para esta pessoa", composer. O 409 é o sync de histórico, que a Evolution não suporta; a tela para de pedir depois dele                                                                                          |
| Funil                     | 0            | 0                | estado vazio com "Criar funil para Atendente Tony AI"                                                                                                                                                                                                                |
| Automação                 | 0            | 0                | "Abrir conversa" em cada card, link do WhatsApp só com ícone, botões sem aperto                                                                                                                                                                                      |
| Config Meta (formulário)  | 0            | 0                | sem aviso antes de salvar; depois de salvar vazio, a mensagem em vermelho e nenhuma requisição enviada                                                                                                                                                               |

Problemas encontrados pelos prints e corrigidos: o 400 do CRM, o 409 repetido do sync, o
composer e o rótulo aparecendo sem conversa aberta, o selo Pessoa/Grupo redundante, o nome do
canal repetido em todo item, os botões espremidos na automação e a validação vermelha antes de
qualquer clique.

## 6. Segurança e desempenho

- Segredos são só de escrita: cifrados no banco, nunca voltam ao navegador, nunca aparecem em log.
  O erro da Meta vira código, sem repassar o texto dela.
- Webhook:
  - assinatura HMAC com a chave secreta do app;
  - verify token comparado em tempo constante;
  - limite de requisições.
- A troca de API roda numa transação com trava de linha. Se duas pessoas trocarem ao mesmo tempo,
  a segunda recebe "alguém mudou antes" e a tela recarrega.
- Ficam na auditoria: configuração e troca de provider (quem, quando, de/para).
- Isolamento por conta em todas as consultas; os testes de isolamento do realtime passaram.
- Desempenho:
  - a saúde do número é cacheada por 60 s (sem chamar a Meta a cada tela);
  - o verificador de fundo chama a Meta só a cada 15 min por número, com limite de 20 s;
  - índice parcial novo para as falhas de envio usadas pelos alertas;
  - o poll da automação pausa quando a aba está escondida.

### Revisão de segurança dedicada (2026-12-10)

Corrigidos, cada um com teste:

- **Corpo de webhook com dois números:** a assinatura de um bastava para aceitar o evento do
  outro. Agora cada número do corpo precisa validar com a própria chave.
- **Reação e apagar-para-todos com dois números na Meta:** usavam o token da primeira instância.
  Agora usam o do número da conversa.
- **Desafio do webhook antes da troca:** passou a comparar o verify token com as credenciais
  guardadas da conta. Continua em tempo constante e isolado por conta (a conta B não aceita o
  token da conta A).
- **Camadas:** a consulta SQL que estava no service foi para o store, e `service_inbound.go`
  foi dividido (verificação em `inbound_verify.go`) para ficar abaixo de 450 linhas.

Conferido sem problema: segredos nunca voltam na API, o erro da Meta nunca é repassado, as rotas
novas exigem login, módulo habilitado e permissão de gestão do número, e todas as consultas novas
filtram por `account_id`.

Falso positivo meu, corrigido: na revisão eu apontei a mídia inbound como "credencial da conta
errada" e mexi numa função sem chamador. O lint mostrou isso, desfiz a mudança e encontrei o
problema real nas ações síncronas (acima). O download de mídia já usa a instância exata.

**Limitação conhecida:** um POST da Meta para um número que ainda está na Evolution volta 401.
Ligue o webhook e passe a receber mensagens só depois de clicar em "Usar a API oficial neste
número".

## 7. Pendências e próximos passos

1. **Você:** testar com o número de teste da Meta (seção 4).
2. **Aprovar commit e deploy:**
   - migrations 0340, 0341 e 0342;
   - a variável `OMNI_PUBLIC_WEBHOOK_BASE_URL` na VPS (`https://<domínio da API>`).
3. Para produção: token de usuário do sistema (não expira) e verificação do negócio na Meta, que
   aumenta os limites.
4. Depois: L5 (Lead Ads) e L6 (reativação com modelos), só com número próprio de empresa, nunca o
   pessoal.
