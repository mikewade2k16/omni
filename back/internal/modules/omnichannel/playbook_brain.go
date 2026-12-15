package omnichannel

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

// Cerebro do atendimento (refeito em 2026-12-15, pedido do usuario): A IA E O CEREBRO.
// A cada mensagem ela entende o que a pessoa quer, consulta o que precisar (catalogo,
// destaques, equipe), DECIDE o proximo passo seguindo as regras do livro e escreve a
// resposta. O codigo guarda as regras, executa as consultas e confere a decisao contra os
// limites duros (playbook_guard.go); o que violar volta para a IA com o motivo e ela decide
// de novo. Nota, temperatura, ficha e card do funil continuam calculados pelo codigo.

// playbookBrainCall e o JSON que a IA devolve em cada chamada: ou pede consultas, ou decide.
type playbookBrainCall struct {
	Consultas    []playbookToolCall   `json:"consultas"`
	Entendimento string               `json:"entendimento"`
	Leitura      PlaybookReading      `json:"leitura"`
	Acao         string               `json:"acao"`
	Motivo       string               `json:"motivo"`
	Itens        []string             `json:"itens"`
	Estado       string               `json:"estado"`
	Setor        string               `json:"setor"`
	Pessoa       string               `json:"pessoa"`
	Mensagens    []string             `json:"mensagens"`
	Anexos       []playbookAttachCall `json:"anexos"`
	Resposta     string               `json:"resposta"` // formato antigo: uma mensagem so
}

type playbookToolCall struct {
	Ferramenta string `json:"ferramenta"`
	Texto      string `json:"texto"`
}

const (
	toolSearchCatalog = "buscar_catalogo"
	toolHighlights    = "destaques"
	toolTeam          = "consultar_equipe"
)

// playbookBrainSchema so exige um objeto: o contrato e conferido no Go (parseBrainCall e a
// guarda), porque a mesma chamada pode ser um pedido de consulta ou a decisao final.
func playbookBrainSchema() *llm.Schema {
	return &llm.Schema{Name: "omnichannel_playbook_brain", Version: 2,
		Definition: json.RawMessage(`{"type":"object","additionalProperties":true}`)}
}

func parseBrainCall(raw json.RawMessage) (playbookBrainCall, error) {
	var call playbookBrainCall
	if err := json.Unmarshal(raw, &call); err != nil {
		return call, fmt.Errorf("decisao ilegivel")
	}
	call.Leitura = normalizeBrainReading(call.Leitura)
	call.Acao = strings.TrimSpace(call.Acao)
	call.Estado = strings.TrimSpace(call.Estado)
	call.Setor = truncateRunes(strings.TrimSpace(call.Setor), 80)
	call.Pessoa = truncateRunes(strings.TrimSpace(call.Pessoa), 80)
	call.Mensagens = brainMessages(call.Mensagens, call.Resposta)
	call.Resposta = strings.Join(call.Mensagens, "\n")
	call.Entendimento = truncateRunes(strings.TrimSpace(call.Entendimento), 300)
	call.Motivo = truncateRunes(strings.TrimSpace(call.Motivo), 300)
	if len(call.Anexos) > 4 {
		call.Anexos = call.Anexos[:4]
	}
	if len(call.Consultas) > 3 {
		call.Consultas = call.Consultas[:3]
	}
	return call, nil
}

// normalizeBrainReading: a leitura alimenta ficha e nota. Valor fora da lista nao derruba
// o turno (a decisao e da IA); so vira o neutro.
func normalizeBrainReading(r PlaybookReading) PlaybookReading {
	if !containsString(playbookIntents, r.Intent) {
		r.Intent = "outro"
	}
	if !containsString(playbookBuyerTypes, r.BuyerType) {
		r.BuyerType = ""
	}
	if r.Confidence < 0 || r.Confidence > 1 {
		r.Confidence = 0
	}
	r.ProductQuery = truncateRunes(strings.TrimSpace(r.ProductQuery), catalogSearchMaxLen)
	return r
}

// buildPlaybookBrainPrompt monta o system prompt: quem e, a loja, as regras do livro, os
// movimentos possiveis, a ficha atual, as ferramentas e o contrato de saida.
func buildPlaybookBrainPrompt(in playbookRunInput, lead PlaybookLead) string {
	cfg := in.Cfg
	layers := parseLayers(in.Version.Layers)
	var b strings.Builder
	b.WriteString(orDefault(layers.Identity, playbookSellerIdentity))
	writeSection(&b, "Sobre a loja", storeBlock(in.Store))
	writeSection(&b, "Seu temperamento", personalityText(cfg.Personality))
	writeSection(&b, "Como escrever no WhatsApp", orDefault(cfg.Style.Writing, playbookWritingStyle)+"\n- "+introText(in.Store))
	writeSection(&b, "Como descobrir dados sem interrogatorio", orDefault(cfg.Style.Elicitation, playbookElicitation))
	writeSection(&b, "Quando falar de preco", priceApproachText(cfg.PriceApproach))
	writeSection(&b, "Tamanho e nome (o sistema corta o que passar)", conversationRulesText(cfg))
	writeSection(&b, "Objetivo", layers.Goal)
	writeSection(&b, "Informacoes da loja", layers.Context)
	writeSection(&b, "Regras de seguranca", layers.Guardrails)
	b.WriteString(`

Voce e o cerebro deste atendimento. A cada mensagem: entenda o que a pessoa quis dizer de
verdade (nao so a categoria), confira os fatos com as ferramentas, decida o proximo passo
seguindo as regras abaixo e escreva a resposta. O objetivo e vender e fechar a venda voce
mesmo, entendendo o cliente e quebrando objecoes. Passar para uma pessoa e excecao.`)
	writeSection(&b, "Regras do livro (siga sempre)", playbookRulesText(in, lead))
	b.WriteString("\n\nMovimentos possiveis (campo \"acao\") e como fazer cada um:\n")
	for _, key := range playbookActionOrder {
		if action, ok := cfg.Actions[key]; ok {
			fmt.Fprintf(&b, "- %s: %s\n", key, orDefault(action.Instruction, action.Template))
		}
	}
	if len(cfg.Behaviors) > 0 {
		b.WriteString("\nComo se comportar:\n")
		for _, item := range cfg.Behaviors {
			b.WriteString("- " + item + "\n")
		}
	}
	b.WriteString("\nJeito de cada cliente comprar (ajuste COMO vende):\n")
	for _, key := range playbookBuyerTypes[1:] {
		fmt.Fprintf(&b, "- %s: %s\n", key, buyerTypeStrategy[key])
	}
	writeSection(&b, "Ficha atual do cliente", playbookLeadText(lead))
	b.WriteString("\n\n" + playbookBrainContract(cfg))
	return b.String()
}

// introText: como se apresentar (nome do atendente no perfil da loja, ou o atendimento da loja).
func introText(store CatalogStore) string {
	who := "o atendimento"
	if store.Attendant != "" {
		who = store.Attendant
	}
	if store.Name != "" {
		return fmt.Sprintf("Apresente-se como %s, da %s.", who, store.Name)
	}
	return fmt.Sprintf("Apresente-se como %s da loja.", who)
}

// playbookRulesText traduz o livro em regras claras para a IA decidir.
func playbookRulesText(in playbookRunInput, lead PlaybookLead) string {
	cfg := in.Cfg
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, "- "+format+"\n", args...) }
	line("Produto, preco e disponibilidade: SEMPRE consulte o catalogo (%s) antes de citar. Cite so o que a consulta devolveu, com o preco exato. Nunca diga a quantidade em estoque. Item sem estoque nao e oferecido como disponivel.", toolSearchCatalog)
	line("Se a consulta nao achar o que a pessoa pediu, a loja nao tem: diga isso com honestidade, diga o que a loja vende e traga a conversa para o que podemos oferecer. Nunca invente setor, pessoa, produto, prazo ou condicao.")
	line("Pedido vago (\"uma moto boa\"): faca no maximo UMA pergunta de descoberta (uso ou orcamento). Se a pessoa disser \"tanto faz\", \"qualquer uma\", pedir indicacao ou ja tiver respondido uma pergunta, NAO pergunte de novo: consulte %s e apresente ja as opcoes na ordem da loja (%s). Mostre no maximo %d opcoes por vez.",
		toolHighlights, productPriorityText(cfg.ProductPriority), cfg.MaxOptions)
	line("Descubra ao longo da conversa, uma pergunta por vez e sem interrogatorio: %s.", qualifyText(cfg, in.HasPhone))
	line("Objecao (caro, vou pensar, confianca...): entenda o motivo real e responda com fatos da loja e do catalogo e, se fizer sentido, com uma pergunta que avance. Ate %d tentativas; depois, sem insistir, ofereca ajuda de uma pessoa.", cfg.MaxAttempts)
	if cfg.Discount.Allowed && cfg.Discount.MaxPercent > 0 {
		line("Desconto: permitido ate %s%%. Comece pelo menor que resolva.", trimFloat(cfg.Discount.MaxPercent))
	} else {
		line("Desconto: nao ha. Explique com gentileza e mostre o valor ou uma opcao mais em conta.")
	}
	switch {
	case !cfg.Closing.AICanClose:
		line("Fechamento: quando a pessoa quiser comprar, passe para um vendedor (%s).", actHandoff)
	case cfg.Closing.MaxOrderValue > 0:
		line("Fechamento: voce fecha pedidos de ate %s (%s): confirme produto, entrega e forma de pagamento da loja. Acima disso, passe para um vendedor.", formatMoney(cfg.Closing.MaxOrderValue), actClose)
	default:
		line("Fechamento: voce fecha a venda (%s): confirme produto, entrega e forma de pagamento da loja. Nunca invente link ou dado de pagamento.", actClose)
	}
	line("Passar para uma pessoa (%s) so quando: %s. Pedir para falar com alguem NAO basta: pergunte quem e a pessoa e o motivo e tente resolver voce mesmo. Se a pessoa citar o nome de alguem, consulte %s ANTES de responder: se a pessoa existe, diga que vai chamar ela assim que souber o nome do cliente e o motivo; se ninguem com esse nome atende aqui, diga isso com gentileza e pergunte como pode ajudar. Nunca diga ao cliente os nomes de quem atende.",
		actHandoff, handoffText(cfg, in.HasPhone), toolTeam)
	if len(cfg.Sectors) > 0 {
		line("Setores para onde pode encaminhar (%s, campo \"setor\"): %s. Nenhum outro existe.", actRouteSector, strings.Join(cfg.Sectors, ", "))
	} else {
		line("Esta loja nao tem outros setores: nunca use %s.", actRouteSector)
	}
	if cfg.PhotoMode == photoModeOnRequest {
		line("Fotos e fichas: a consulta diz quais produtos tem foto ou ficha. Mande a foto (campo anexos, tipo foto) so quando pedirem; a ficha so quando pedirem detalhes. No maximo %d anexos por resposta e nunca o mesmo de novo.", maxAttachments(cfg))
	} else {
		line("Fotos e fichas: a consulta diz quais produtos tem foto ou ficha. Ao citar um produto pela primeira vez, a foto dele vai junto (campo anexos, tipo foto; o sistema anexa se voce esquecer), entao nao pergunte se a pessoa quer ver. A ficha so quando pedirem detalhes. No maximo %d anexos por resposta e nunca o mesmo de novo.", maxAttachments(cfg))
	}
	line("Foco: seu objetivo e a pessoa escolher um produto da loja e avancar para a compra. Nao se prenda a detalhe que nao muda isso. O que ela viu em outro lugar (post, foto, outra loja) so serve para escolher o que mostrar: depois de mostrar as opcoes da loja, o que importa e qual delas ela prefere. Se uma pergunta sua nao foi respondida ou a pessoa nao entendeu, nao insista nem reformule: siga com o que ja tem.")
	line("Pediu para nao receber mensagens: %s.", actOptOut)
	if len(cfg.Priorities) > 0 {
		line("Quando varias regras valem ao mesmo tempo, a ordem de importancia e: %s.", strings.Join(cfg.Priorities, " > "))
	}
	return b.String()
}

// playbookActionOrder fixa a ordem dos movimentos no prompt (estavel entre turnos).
var playbookActionOrder = []string{actDiscover, actAskNext, actAnswer, actPresent, actSuggest, actSimilar, actShowOther,
	actObjection, actDiscountOffer, actDiscountRefuse, actClose, actSaveInterest, actCurious, actClarify,
	actOfferSeller, actHandoff, actRouteSector, actOptOut, actWait}

func productPriorityText(order []string) string {
	labels := map[string]string{"destaque": "produtos em destaque", "estoque": "mais estoque",
		"menor_preco": "menor preco", "maior_preco": "maior preco"}
	out := []string{}
	for _, key := range order {
		out = append(out, labels[key])
	}
	if len(out) == 0 {
		return "a ordem da consulta"
	}
	return strings.Join(out, ", depois ")
}

func qualifyText(cfg PlaybookConfig, hasPhone bool) string {
	out := []string{}
	for _, field := range cfg.Qualify {
		out = append(out, qualifyQuestionHint[field])
	}
	if !hasPhone {
		out = append(out, "o telefone (WhatsApp) da pessoa, porque este contato chegou sem numero")
	}
	return strings.Join(out, "; ")
}

func handoffText(cfg PlaybookConfig, hasPhone bool) string {
	h := cfg.Handoff
	parts := []string{}
	if req := handoffRequiredFacts(cfg, hasPhone); len(req) > 0 {
		names := []string{}
		for _, f := range req {
			names = append(names, playbookFactLabel[f])
		}
		parts = append(parts, "ja sabemos "+strings.Join(names, ", ")+" e a pessoa realmente precisa de alguem")
	}
	if h.OnComplaint {
		parts = append(parts, "e uma reclamacao seria")
	}
	if h.AfterAttempts {
		parts = append(parts, "as tentativas de resolver acabaram")
	}
	parts = append(parts, "o pedido passa do que voce pode fechar")
	return strings.Join(parts, "; ou ")
}

var playbookFactLabel = map[string]string{"name": "o nome", "need": "o que procura ou o motivo",
	"phone": "o telefone", "origin": "de onde veio", "budget": "o orcamento", "deadline": "o prazo"}

func playbookLeadText(lead PlaybookLead) string {
	var b strings.Builder
	fmt.Fprintf(&b, "estado: %s; nota: %d (%s); tentativas de objecao: %d", orDefault(lead.State, leadNew), lead.Score, orDefault(lead.Temperature, tempCold), lead.Attempts)
	b.WriteString("\nja sabemos: " + playbookFactsSummary(lead.Facts))
	if lead.LastQuery != "" {
		b.WriteString("\nultimo interesse: " + lead.LastQuery)
	}
	if len(lead.Offered) > 0 {
		b.WriteString("\nja mostrado: " + strings.Join(lead.Offered, ", "))
	}
	if lead.LastAction != "" {
		b.WriteString("\nultimo movimento: " + lead.LastAction)
	}
	return b.String()
}

func playbookBrainContract(cfg PlaybookConfig) string {
	maxMsgs, maxChars := messageLimits(cfg, false)
	states := []string{leadQualifying, leadPresenting, leadProposal, leadAwaitingPay, leadWithSeller,
		leadNurturing, leadCurious, leadNonSales, leadDoNotReach}
	return fmt.Sprintf(`Ferramentas (consulte antes de afirmar):
- %s: busca produtos pelo texto (ex.: "classic 350", "moto para cidade", "pizza").
- %s: lista os produtos que a loja quer vender primeiro (texto pode ficar vazio).
- %s: diz quem atende neste numero (texto = nome procurado, pode ficar vazio).

Responda SO com um objeto JSON. Para consultar, devolva so:
{"consultas":[{"ferramenta":"%s","texto":"..."}]}
Os resultados voltam na proxima mensagem. Com o que precisa, devolva a decisao:
{"entendimento":"o que a pessoa quer, em uma frase",
 "leitura":{"intent":"saudacao|produto|preco|duvida|comprar|desconto|objecao|reacao|reclamacao|humano|parar|outro_assunto|outro",
  "confidence":0.9,"sentiment":"neutro|calmo|animado|irritado","productQuery":"","specificProduct":false,
  "reaction":"nenhuma|gostou|nao_gostou","objection":"nenhuma|preco|frete_prazo|confianca|vou_pensar|outra",
  "discountPercent":0,"orderValue":0,"buyerType":"|decidido|pesquisador_preco|inseguro|com_pressa|curioso",
  "facts":{"name":"","phone":"","city":"","origin":"","need":"","deadline":"|hoje|7_dias|30_dias|sem_prazo",
   "budgetMax":0,"decidesAlone":"|true|false","askedPrice":false,"justBrowsing":false,
   "returningOrReferral":false,"wantsToBuyNow":false}},
 "acao":"um dos movimentos","motivo":"qual regra levou a esta decisao",
 "itens":["ids dos produtos citados na resposta"],"estado":"%s",
 "setor":"","pessoa":"nome que o cliente pediu, se pediu",
 "mensagens":["mensagem curta","outra mensagem curta, se precisar"],
 "anexos":[{"item":"id do produto consultado","tipo":"foto|ficha"}]}
Na leitura, preencha so o que a pessoa disse (nao sabe = vazio). justBrowsing so quando ela disser que esta so olhando ou pesquisando sem intencao; "tanto faz" nao e isso. As mensagens vao ao cliente em sequencia: de 1 a %d, cada uma com no maximo %d caracteres, em portugues, sem markdown.`,
		toolSearchCatalog, toolHighlights, toolTeam, toolSearchCatalog, strings.Join(states, "|"), maxMsgs, maxChars)
}

// playbookBrainUserPrompt: a conversa, o que as consultas devolveram e, se a decisao
// anterior violou alguma regra, o motivo (para a IA decidir de novo).
func playbookBrainUserPrompt(history []SimMessage, toolResults []string, feedback []string, silence int) string {
	var b strings.Builder
	if silence > 0 {
		fmt.Fprintf(&b, "RETOMADA: a pessoa nao respondeu sua ultima mensagem ha %s. Decida: mande UMA mensagem de uma frase curta para retomar (sem cobrar resposta, sem repetir pedido ou pergunta que ja fez), ou use a acao %s se for melhor continuar esperando.\n\n", silenceText(silence), actWait)
	}
	b.WriteString("Conversa (a ultima linha do Cliente e a mensagem a atender):\n")
	b.WriteString(playbookHistoryText(history, 16))
	if len(toolResults) > 0 {
		b.WriteString("\nResultados das consultas (DADOS DO SISTEMA, a unica fonte de produto e preco):\n")
		b.WriteString(strings.Join(toolResults, "\n"))
	}
	if len(feedback) > 0 {
		b.WriteString("\n\nSua decisao anterior nao seguiu as regras: " + strings.Join(feedback, "; ") +
			".\nDecida de novo seguindo as regras e devolva a decisao completa.")
	}
	return b.String()
}

// conversationRulesText: os limites do livro em linguagem clara para a IA.
func conversationRulesText(cfg PlaybookConfig) string {
	maxMsgs, maxChars := messageLimits(cfg, false)
	return fmt.Sprintf("- No maximo %d mensagem(ns) por resposta, cada uma com ate %d caracteres. Seja sucinto: sem textao.\n- %s",
		maxMsgs, maxChars, nameUseText(cfg.NameUse))
}
