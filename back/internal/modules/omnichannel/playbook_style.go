package omnichannel

import (
	"fmt"
	"regexp"
	"strings"
)

// Estilo do atendimento (2026-12-15, pedido do usuario): a IA respondia como um chatbot,
// num textao so, com lista, aspas e parenteses, e nao fazia rapport. Agora ela manda de 1 a
// 3 mensagens curtas, no temperamento escolhido no livro, e a guarda confere o estilo:
// o que fugir volta para a IA com o motivo; se ela insistir, o codigo limpa o estilo
// (nao barra o texto nem passa para humano).

const (
	playbookMaxMessages   = 3
	playbookMaxMessageLen = 240
	personalityDefault    = "simpatico"
)

// playbookPersonalities sao os temperamentos que o livro pode escolher, com o jeito de cada um.
var playbookPersonalities = map[string]string{
	"serio":     "Serio e objetivo: cordial, direto ao ponto, sem brincadeira. Se a pessoa brincar, responda com leveza numa frase curta e volte ao assunto.",
	"simpatico": "Simpatico e acolhedor: caloroso, interessado na pessoa, leve. Se a pessoa brincar, ria junto numa frase curta antes de seguir.",
	"engracado": "Bem-humorado: brinca com naturalidade e devolve piada com piada curta, sem perder o foco na venda e sem ironia com o cliente.",
	"descolado": "Descolado: informal, jeito de conversa entre amigos, girias leves do dia a dia. Se a pessoa brincar, entre na brincadeira numa frase curta.",
	"formal":    "Formal: educado e respeitoso, trata por voce sem girias. Se a pessoa brincar, agradeca com simpatia numa frase curta e siga.",
}

// Quando falar de preco. gerar_valor: entender a necessidade e mostrar por que o produto
// serve antes do valor (preco cedo demais assusta, por ser caro ou barato demais para o caso).
const (
	priceValueFirst = "gerar_valor"
	priceDirect     = "direto"
	priceWhenAsked  = "quando_perguntar"
)

var playbookPriceApproaches = map[string]string{
	priceValueFirst: "Gere valor antes do preco: entenda para que a pessoa quer, mostre por que o produto serve para ela e so entao fale o valor. Depois que ela viu as opcoes e mostrou interesse, diga o preco delas sem esperar ela perguntar: isso mostra se e compra de verdade ou curiosidade. Se ela perguntar o preco, responda na hora, sem enrolar.",
	priceDirect:     "Pode dizer o preco junto com o produto, de forma natural.",
	priceWhenAsked:  "So fale de preco quando a pessoa perguntar. Ate la, fale do produto e de como ele resolve o que ela precisa.",
}

// PlaybookStyle: textos do prompt editaveis no painel. Vazio = texto padrao do sistema.
type PlaybookStyle struct {
	Writing     string `json:"writing"`
	Elicitation string `json:"elicitation"`
}

// PlaybookSilence: responder e esperar. Se a pessoa ficar Seconds sem responder, a IA e
// chamada de novo e decide se manda UMA mensagem curta para retomar ou se continua esperando.
// MaxNudges limita as retomadas seguidas sem resposta. Desligado por padrao.
type PlaybookSilence struct {
	Enabled   bool `json:"enabled"`
	Seconds   int  `json:"seconds"`
	MaxNudges int  `json:"maxNudges"`
}

const playbookStyleMaxTxt = 4000

func validatePlaybookStyle(c PlaybookConfig) error {
	if _, ok := playbookPersonalities[c.Personality]; c.Personality != "" && !ok {
		return fmt.Errorf("temperamento invalido: %s", c.Personality)
	}
	if _, ok := playbookPriceApproaches[c.PriceApproach]; c.PriceApproach != "" && !ok {
		return fmt.Errorf("jeito de falar de preco invalido: %s", c.PriceApproach)
	}
	if len([]rune(c.Style.Writing)) > playbookStyleMaxTxt || len([]rune(c.Style.Elicitation)) > playbookStyleMaxTxt {
		return fmt.Errorf("texto de estilo longo demais (ate %d caracteres)", playbookStyleMaxTxt)
	}
	if c.Silence.Enabled && (c.Silence.Seconds < 20 || c.Silence.Seconds > 86400 || c.Silence.MaxNudges < 1 || c.Silence.MaxNudges > 3) {
		return fmt.Errorf("espera: de 20 segundos a 24 horas e de 1 a 3 retomadas")
	}
	return nil
}

func priceApproachText(key string) string {
	if text, ok := playbookPriceApproaches[key]; ok {
		return text
	}
	return playbookPriceApproaches[priceValueFirst]
}

func personalityText(key string) string {
	if text, ok := playbookPersonalities[key]; ok {
		return text
	}
	return playbookPersonalities[personalityDefault]
}

// brainMessages junta "mensagens" (novo) e "resposta" (antigo, uma mensagem so).
func brainMessages(mensagens []string, resposta string) []string {
	out := []string{}
	for _, msg := range mensagens {
		if msg = strings.TrimSpace(msg); msg != "" {
			out = append(out, msg)
		}
	}
	if len(out) == 0 && strings.TrimSpace(resposta) != "" {
		out = append(out, strings.TrimSpace(resposta))
	}
	return out
}

var (
	listLinePattern = regexp.MustCompile(`(?m)^\s*(\d+[.)]|[-*•])\s+`)
	quoteRunes      = "\"“”«»"
)

// styleProblems confere o jeito de escrever de cada mensagem contra os limites da loja.
func styleProblems(msgs []string, maxTotal, maxMsgs, maxChars int) []string {
	problems := []string{}
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	if len(msgs) > maxMsgs {
		add("seja sucinto: mande no maximo %d mensagem(ns); voce mandou %d", maxMsgs, len(msgs))
	}
	total := 0
	for i, msg := range msgs {
		n := len([]rune(msg))
		total += n
		if n > maxChars {
			add("a mensagem %d tem %d caracteres; cada mensagem tem no maximo %d, sem textao: resuma", i+1, n, maxChars)
		}
	}
	if maxTotal > 0 && total > maxTotal {
		add("as mensagens somam %d caracteres; o limite e %d", total, maxTotal)
	}
	joined := strings.Join(msgs, "\n")
	if hasEmoji(joined) {
		add("tire os emojis")
	}
	if strings.ContainsAny(joined, quoteRunes) {
		add("tire as aspas")
	}
	if strings.ContainsAny(joined, "()") {
		add("tire os parenteses")
	}
	if listLinePattern.MatchString(joined) || strings.Contains(joined, "**") {
		add("sem listas nem negrito: escreva como conversa, no maximo 2 opcoes em frases curtas")
	}
	return problems
}

func hasEmoji(text string) bool {
	for _, r := range text {
		if isEmojiRune(r) {
			return true
		}
	}
	return false
}

func isEmojiRune(r rune) bool {
	return (r >= 0x1F000 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) || r == 0xFE0F || r == 0x200D
}

var parenPattern = regexp.MustCompile(`\s*\([^)]*\)`)

// sanitizeStyle e o ultimo recurso quando a IA insiste no estilo errado: tira emoji, aspas,
// parenteses, marcadores de lista e negrito e corta no limite da loja (enforceLength).
func sanitizeStyle(msgs []string, maxMsgs, maxChars int) []string {
	out := []string{}
	for _, msg := range msgs {
		msg = strings.Map(func(r rune) rune {
			if isEmojiRune(r) || strings.ContainsRune(quoteRunes, r) {
				return -1
			}
			return r
		}, msg)
		msg = parenPattern.ReplaceAllString(msg, "")
		msg = strings.NewReplacer("(", "", ")", "", "**", "").Replace(msg)
		msg = listLinePattern.ReplaceAllString(msg, "")
		if msg = strings.Join(strings.Fields(msg), " "); msg != "" {
			out = append(out, msg)
		}
	}
	return enforceLength(out, maxMsgs, maxChars)
}

// conversationProblems: o que deixa a conversa com cara de robo, conferido contra o historico.
// Nome da pessoa fora da regra do livro (NameUse), preco ja dito repetido sem a pessoa pedir e preco
// fora do momento que a loja escolheu (priceApproach).
func conversationProblems(in playbookGuardInput) []string {
	problems := []string{}
	reply := strings.Join(in.Call.Mensagens, "\n")
	asked := in.Call.Leitura.Intent == "preco" || in.Call.Leitura.Intent == "comprar" || in.Call.Leitura.Intent == "desconto"
	if problem := nameUseProblem(in.Cfg, in.Lead.Facts.Name, reply, in.History); problem != "" {
		problems = append(problems, problem)
	}
	if problem := repeatedQuestionProblem(reply, in.History); problem != "" {
		problems = append(problems, problem)
	}
	prices := moneyPattern.FindAllString(reply, -1)
	if len(prices) > 0 && !asked {
		said := agentTextBefore(in.History)
		for _, price := range prices {
			if strings.Contains(said, strings.TrimSpace(price)) {
				problems = append(problems, fmt.Sprintf("o preco %s ja foi dito na conversa; nao repita, a menos que a pessoa pergunte", strings.TrimSpace(price)))
				break
			}
		}
		switch in.Cfg.PriceApproach {
		case priceWhenAsked:
			if !in.Lead.Facts.AskedPrice {
				problems = append(problems, "nesta loja o preco so e dito quando a pessoa pergunta; fale do produto e do que ele resolve")
			}
		case priceValueFirst, "":
			if !in.Lead.Facts.AskedPrice && in.Lead.Facts.Need == "" {
				problems = append(problems, "ainda nao sabemos para que a pessoa quer; entenda a necessidade e mostre o valor do produto antes de falar o preco")
			}
		}
	}
	return problems
}

func agentTextBefore(history []SimMessage) string {
	parts := []string{}
	for _, msg := range history {
		if msg.Role == "agent" {
			parts = append(parts, msg.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func containsWord(text, word string) bool {
	if text == "" || word == "" {
		return false
	}
	pattern := regexp.MustCompile(`(?i)(^|[^\p{L}])` + regexp.QuoteMeta(word) + `($|[^\p{L}])`)
	return pattern.MatchString(text)
}

func silenceText(seconds int) string {
	switch {
	case seconds >= 3600:
		return fmt.Sprintf("%d horas", seconds/3600)
	case seconds >= 120:
		return fmt.Sprintf("%d minutos", seconds/60)
	default:
		return fmt.Sprintf("%d segundos", seconds)
	}
}
