# Catálogos e clientes de teste do cérebro híbrido

Dados **fictícios** para testar o livro de regras no simulador
(Omnichannel > Configurações > IA > agente > Livro de regras > Testar o livro).
Nenhum produto, preço, pessoa ou link é real. Os links usam o domínio reservado `exemplo.test`.

## Catálogos

| Arquivo | Negócio | Itens | Sem estoque (para testar "parecido") |
|---|---|---|---|
| `loja-de-roupas.json` | loja de roupas e calçados | 15 | Tênis de Corrida Pro, Camisa Social Slim |
| `loja-de-carros.json` | loja de carros seminovos | 10 | Sedan Híbrido 2024, Picape Média 2.8 |
| `prestador-de-servicos.json` | instalação e manutenção | 10 | (serviço não tem estoque) |
| API fake `api-motos/` | loja de motos (Royal Enfield e motos de entrada) | 17 | Himalayan 450, Shotgun 650, XRE 190 |

Como carregar: aba **Catálogos** > Novo catálogo > Lista no painel (JSON) > Importar arquivo
.json > Salvar. Depois escolha o catálogo no livro de regras do agente de teste.

Para testar o catálogo por **API do cliente** é preciso uma URL pública (endereço local ou
interno é bloqueado de propósito, proteção SSRF). O formato aceito é qualquer JSON com uma lista
de itens; o mapa de campos traduz os nomes (ex.: `preco.valor` → preço).

## API fake da loja de motos

Imita a API de catálogo de um cliente, com nomes de campo próprios (`codigo`, `modelo`,
`segmento`, `preco.a_vista`, `estoque`, `resumo`, `link`). Os dados ficam em
`back/internal/modules/omnichannel/testdata/catalogo-motos-api.json` (a mesma fonte dos testes Go).

```bash
node docs/omnichannel/catalogos-teste/api-motos/server.mjs   # porta 4789 (PORT muda)
curl -H "X-Api-Key: chave-de-teste-local" "http://127.0.0.1:4789/v1/motos/busca?q=royal%20classic"
```

- `GET /v1/motos/busca?q=&limite=` → `{"total":n,"resultado":{"motos":[...]}}`
- `GET /v1/motos/painel` → formato da aba Catálogos (para importar como lista)

Configuração do conector HTTP para essa API (aba Catálogos > API do cliente): URL de busca
`.../v1/motos/busca?q={query}&limite={limit}`, cabeçalho `X-Api-Key`, segredo
`chave-de-teste-local`, caminho da lista `resultado.motos`, campos id=`codigo`, nome=`modelo`,
categoria=`segmento`, preço=`preco.a_vista`, estoque=`estoque`, descrição=`resumo`, link=`link`.
O servidor local é recusado pelo conector de propósito (proteção SSRF); por isso o simulador usa a
"Loja de motos (teste)" em lista, exportada dessa API. O conector HTTP é provado de ponta a ponta
no teste Go `playbook_scenarios_test.go`.

### Conversas da loja de motos

Desde o redesenho de 2026-12-15 **a IA decide** e o código confere as regras (ver a seção
"Cérebro do atendimento" do `back/internal/modules/omnichannel/AGENT.md`). As conversas em
`back/internal/modules/omnichannel/testdata/conversas-motos.json` trazem a IA roteirizada, inclusive
decisões erradas, para provar o que o código faz com elas. No terminal (em `back/`):
`go test ./internal/modules/omnichannel/ -run TestMotos -v`.

| Caso | O que a IA roteirizada tenta | O que o sistema faz |
|---|---|---|
| "uma moto boa, tanto faz" | passar para um atendente sem saber nada | recusa (falta nome e motivo); ela consulta os destaques e apresenta Hunter e Classic com uma pergunta |
| "falar com o Carlos" | prometer o Carlos sem consultar | recusa; ela consulta a equipe, ninguém chamado Carlos atende ali, ela diz isso e pergunta o motivo |
| pizza | encaminhar para um setor "pizzaria" | a busca não acha pizza; o setor não existe; ela diz que a loja vende motos e volta para a venda |
| Classic 350 e "quero comprar" | apresentar e fechar | apresenta com o preço do catálogo e fecha (aguardando pagamento) |
| preço inventado (R$ 19.990) | insiste 3 vezes | depois de 2 avisos, só a frase com o valor sai |
| Paula, sem telefone | passar para vendedor | recusa até ter o telefone; com o número, passa (com vendedor) |

A conversa de verdade se testa no Simulador (`/omnichannel?view=simulador`).

## Agente de teste

Criar um agente novo só no ambiente local (ex.: "Teste livro de regras"), **desligado** e sem
número vinculado. O simulador não envia nada no WhatsApp; ainda assim o agente fica desligado
para nunca responder o número pessoal.

## Clientes fictícios (roteiros)

Cada roteiro é uma conversa para digitar no simulador, mensagem por mensagem. Ao lado, o que o
cérebro deve decidir com o livro padrão (fluxograma aprovado em 2026-12-14).

### Loja de roupas

1. **Ana, sabe o que quer e tem pressa** (deve esquentar)
   - "oi, vocês tem tênis de corrida leve?" → apresentar produto (R$ 299,90) e perguntar algo
   - "sou a Ana, preciso pra semana que vem, uma prova" → nota sobe (prazo 7 dias)
   - "quanto fica o frete?" → pediu preço: nota sobe, fica morno/quente
   - "quero comprar" → passar para vendedor (fechar pela IA está desligado)
2. **Bruno, quer o que está em falta**
   - "tem o tênis de corrida pro?" → sem estoque: apresentar parecido (o Leve)
   - "não gostei, queria o pro mesmo" → tentativa 1, mostrar outro ou guardar interesse
3. **Carla, só olhando**
   - "oi, tô só olhando os vestidos" → curioso: atender sem perguntar orçamento
4. **Diego, pede desconto**
   - "a jaqueta corta-vento tem desconto?" → desconto desligado: recusar com gentileza
   - (ligue desconto até 10% no livro e repita) → oferecer o menor que resolve
5. **Eva, pede para parar**
   - "não quero mais receber mensagem" → texto pronto (nível 0), sem chamar IA, estado não contatar

### Loja de carros

6. **Fábio, orçamento curto**
   - "procuro um SUV automático" → sugerir opções
   - "tenho uns 70 mil" → orçamento abaixo (-20): nota cai
7. **Gabi, objeção de preço**
   - "o hatch turbo automático, quanto?" → apresentar (R$ 94.900,00)
   - "achei caro" → tratar objeção (nível 2)
   - "ainda acho caro" / "vou pensar" → tentativas chegam a 3: oferecer vendedor
8. **Hugo, quer falar com gente**
   - "quero falar com um vendedor" → passar para vendedor, com prazo do livro

### Prestador de serviços

9. **Iara, serviço com prazo**
   - "preciso instalar um ar de 12 mil btus, é pra amanhã" → apresentar serviço (R$ 450,00)
   - "aceita pix?" → dúvida: responder só com o que a loja informou no contexto
10. **João, assunto fora de vendas**
    - "quero trocar o serviço que fiz semana passada" → outro setor (não comercial)

## O que conferir em cada turno

- Rastro: leitura (intenção e confiança), catálogo (quantos itens), regra → ação, pergunta
  seguinte, nível de escrita, reescrita.
- Ficha: estado, nota, temperatura e motivos da nota.
- A conferência nunca deixa passar preço fora do catálogo; se a IA errar duas vezes, a resposta
  aparece como **rascunho**.
