package omnichannel

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Regras de conversa garantidas pelo codigo (2026-12-15, pedido do usuario depois da conversa
// de teste "Sr Pinto"): a IA mandava textao em 2 ou 3 mensagens, chamava o cliente pelo nome
// em quase toda resposta e so mandava a foto quando o cliente insistia. O prompt pede o jeito
// certo, a guarda devolve para a IA o que fugir e, no fim, o codigo garante:
//   - tamanho: no maximo Length.MaxMessages mensagens de ate Length.MaxChars caracteres;
//   - nome: NameUse (nunca, raramente, livre) tira o vocativo ("Sr Pinto, ...", "..., Matheus.");
//   - foto: PhotoMode automatica anexa a foto do produto citado pela primeira vez.
// Tudo isso fica no livro de regras (painel, bloco Conversa).

// PlaybookLength limita cada resposta (0 = padrao).
type PlaybookLength struct {
	MaxMessages int `json:"maxMessages"`
	MaxChars    int `json:"maxChars"`
}

const (
	lengthDefaultMessages = 2
	lengthDefaultChars    = 160
	lengthMinChars        = 60
	nameUseNever          = "nunca"
	nameUseRare           = "raramente"
	nameUseFree           = "livre"
	photoModeAuto         = "automatica"
	photoModeOnRequest    = "quando_pedir"
	// nameRareWindow: no modo raramente, o nome so volta depois de tantas mensagens da loja sem ele.
	nameRareWindow = 4
)

func validatePlaybookConversation(c PlaybookConfig) error {
	if n := c.Length.MaxMessages; n != 0 && (n < 1 || n > playbookMaxMessages) {
		return fmt.Errorf("mensagens por resposta: de 1 a %d", playbookMaxMessages)
	}
	if n := c.Length.MaxChars; n != 0 && (n < lengthMinChars || n > playbookMaxMessageLen) {
		return fmt.Errorf("caracteres por mensagem: de %d a %d", lengthMinChars, playbookMaxMessageLen)
	}
	if c.NameUse != "" && c.NameUse != nameUseNever && c.NameUse != nameUseRare && c.NameUse != nameUseFree {
		return fmt.Errorf("uso do nome invalido: %s", c.NameUse)
	}
	if c.PhotoMode != "" && c.PhotoMode != photoModeAuto && c.PhotoMode != photoModeOnRequest {
		return fmt.Errorf("envio de foto invalido: %s", c.PhotoMode)
	}
	if n := c.MaxAttachments; n != 0 && (n < 1 || n > playbookAttachCeil) {
		return fmt.Errorf("anexos por resposta: de 1 a %d", playbookAttachCeil)
	}
	if c.MediaWaitSeconds < 0 || c.MediaWaitSeconds > playbookMediaWaitMax {
		return fmt.Errorf("espera depois de foto: de 0 a %d segundos", playbookMediaWaitMax)
	}
	return nil
}

// messageLimits devolve quantas mensagens e quantos caracteres por mensagem valem nesta loja.
// Na retomada depois do silencio vale sempre uma mensagem so.
func messageLimits(cfg PlaybookConfig, silence bool) (int, int) {
	maxMsgs, maxChars := cfg.Length.MaxMessages, cfg.Length.MaxChars
	if maxMsgs < 1 || maxMsgs > playbookMaxMessages {
		maxMsgs = lengthDefaultMessages
	}
	if maxChars < lengthMinChars || maxChars > playbookMaxMessageLen {
		maxChars = lengthDefaultChars
	}
	if silence {
		maxMsgs = 1
	}
	return maxMsgs, maxChars
}

// shortenMessage corta a mensagem em frases inteiras ate caber; se a primeira frase ja passa,
// corta na ultima palavra que cabe.
func shortenMessage(msg string, maxChars int) string {
	msg = strings.Join(strings.Fields(msg), " ")
	if len([]rune(msg)) <= maxChars {
		return msg
	}
	out := ""
	for _, sentence := range splitSentences(msg) {
		next := strings.TrimSpace(out + " " + sentence)
		if len([]rune(next)) > maxChars {
			break
		}
		out = next
	}
	if out != "" {
		return out
	}
	cut := []rune(msg)[:maxChars]
	if i := strings.LastIndex(string(cut), " "); i > 0 {
		return strings.TrimRight(string(cut)[:i], " ,;:")
	}
	return string(cut)
}

// enforceLength garante o limite: corta cada mensagem e, se sobrar mensagem, junta na ultima
// quando cabe; senao a sobra nao vai.
func enforceLength(msgs []string, maxMsgs, maxChars int) []string {
	out := []string{}
	for _, msg := range msgs {
		if msg = shortenMessage(msg, maxChars); msg == "" {
			continue
		}
		if len(out) < maxMsgs {
			out = append(out, msg)
			continue
		}
		if joined := out[len(out)-1] + " " + msg; len([]rune(joined)) <= maxChars {
			out[len(out)-1] = joined
		}
	}
	return out
}

var nameConnectors = map[string]bool{"de": true, "da": true, "do": true, "das": true, "dos": true, "e": true}

// nameTokens sao as partes do nome que a pessoa usa (sem "de", "da"...). "Matheus Pinto"
// vira matheus e pinto: o cliente pode pedir para ser chamado so pelo sobrenome.
func nameTokens(name string) []string {
	out := []string{}
	for _, field := range strings.Fields(name) {
		field = strings.Trim(field, ".,;:!?")
		if len([]rune(field)) >= 3 && !nameConnectors[strings.ToLower(field)] && !containsString(out, field) {
			out = append(out, field)
		}
	}
	return out
}

func mentionsName(text string, tokens []string) bool {
	for _, token := range tokens {
		if containsWord(text, token) {
			return true
		}
	}
	return false
}

// vocativePatterns monta as formas de chamar a pessoa: "Sr Pinto, ...", "..., Matheus." e
// "Valeu Matheus!". Nao mexe no nome dentro da frase ("a moto do Matheus").
func vocativePatterns(tokens []string) (start, between, end, trailing *regexp.Regexp) {
	quoted := make([]string, 0, len(tokens))
	for _, token := range tokens {
		quoted = append(quoted, regexp.QuoteMeta(token))
	}
	alt := "(?:" + strings.Join(quoted, "|") + ")"
	who := `(?:(?:sr|sra|srta|seu|dona|senhor|senhora)\.?\s+)?` + alt + `(?:\s+` + alt + `)*`
	start = regexp.MustCompile(`(?i)^\s*` + who + `\s*[,!.:]+\s*`)
	between = regexp.MustCompile(`(?i)\s*,\s*` + who + `\s*,`)
	end = regexp.MustCompile(`(?i)\s*,\s*` + who + `\s*([.!?]|$)`)
	trailing = regexp.MustCompile(`(?i)(\p{L}+)\s+` + who + `\s*([.!?]|$)`)
	return start, between, end, trailing
}

var nameKeepBefore = map[string]bool{"o": true, "a": true, "do": true, "da": true, "com": true, "pro": true,
	"pra": true, "para": true, "de": true, "e": true, "ao": true, "sou": true}

// stripVocative tira o nome usado para chamar a pessoa e arruma a frase.
func stripVocative(msg string, tokens []string) string {
	if len(tokens) == 0 || !mentionsName(msg, tokens) {
		return msg
	}
	start, between, end, trailing := vocativePatterns(tokens)
	msg = start.ReplaceAllString(msg, "")
	msg = between.ReplaceAllString(msg, ",")
	msg = end.ReplaceAllString(msg, "${1}")
	msg = trailing.ReplaceAllStringFunc(msg, func(match string) string {
		parts := trailing.FindStringSubmatch(match)
		if nameKeepBefore[strings.ToLower(parts[1])] {
			return match
		}
		return parts[1] + parts[2]
	})
	return capitalizeFirst(strings.Join(strings.Fields(msg), " "))
}

func capitalizeFirst(msg string) string {
	runes := []rune(msg)
	for i, r := range runes {
		if unicode.IsLetter(r) {
			runes[i] = unicode.ToUpper(r)
			break
		}
	}
	return string(runes)
}

// applyNameUse garante o uso do nome escolhido no livro. raramente: o nome so aparece se as
// ultimas mensagens da loja nao usaram, e uma vez so na resposta.
func applyNameUse(msgs []string, cfg PlaybookConfig, name string, history []SimMessage) []string {
	tokens := nameTokens(name)
	if len(tokens) == 0 || cfg.NameUse == nameUseFree {
		return msgs
	}
	allowOnce := cfg.NameUse != nameUseNever && !mentionsName(recentAgentText(history, nameRareWindow), tokens)
	out := []string{}
	for _, msg := range msgs {
		if allowOnce && mentionsName(msg, tokens) {
			allowOnce = false
		} else {
			msg = stripVocative(msg, tokens)
		}
		if strings.TrimSpace(msg) != "" {
			out = append(out, msg)
		}
	}
	return out
}

// recentAgentText junta as ultimas n mensagens da loja.
func recentAgentText(history []SimMessage, n int) string {
	parts := []string{}
	for i := len(history) - 1; i >= 0 && len(parts) < n; i-- {
		if history[i].Role == "agent" {
			parts = append(parts, history[i].Text)
		}
	}
	return strings.Join(parts, "\n")
}

// nameUseProblem: o aviso para a IA refazer quando usa o nome fora da regra.
func nameUseProblem(cfg PlaybookConfig, name string, reply string, history []SimMessage) string {
	tokens := nameTokens(name)
	if len(tokens) == 0 || cfg.NameUse == nameUseFree || !mentionsName(reply, tokens) {
		return ""
	}
	if cfg.NameUse == nameUseNever {
		return "nesta loja nao se chama a pessoa pelo nome; tire o nome"
	}
	if mentionsName(recentAgentText(history, nameRareWindow), tokens) {
		return "voce chamou a pessoa pelo nome ha pouco; nao repita o nome agora"
	}
	return ""
}

func nameUseText(mode string) string {
	switch mode {
	case nameUseNever:
		return "Nao chame a pessoa pelo nome."
	case nameUseFree:
		return "Pode chamar a pessoa pelo nome quando soar natural, sem exagero."
	}
	return "Use o nome da pessoa raramente: no maximo uma vez a cada 4 respostas e nunca em respostas seguidas."
}

// autoPhotoCalls completa os anexos com a foto dos produtos citados que a pessoa ainda nao
// viu (modo automatica), sem passar do limite de anexos.
func autoPhotoCalls(cfg PlaybookConfig, call playbookBrainCall, media map[string][]CatalogMediaRef, sent []string) []playbookAttachCall {
	calls := append([]playbookAttachCall{}, call.Anexos...)
	if cfg.PhotoMode == photoModeOnRequest {
		return calls
	}
	for _, id := range call.Itens {
		if len(calls) >= maxAttachments(cfg) {
			break
		}
		photo := pickMedia(media[id], "foto")
		if photo.ID == "" || containsString(sent, photo.ID) || hasAttachCall(calls, id, "foto") {
			continue
		}
		calls = append(calls, playbookAttachCall{Item: id, Tipo: "foto"})
	}
	return calls
}

func hasAttachCall(calls []playbookAttachCall, item, tipo string) bool {
	for _, c := range calls {
		if c.Item == item && (c.Tipo == tipo || (tipo == "foto" && c.Tipo == "")) {
			return true
		}
	}
	return false
}

// Pergunta repetida (2026-12-15, pedido do usuario): a IA ficou presa querendo saber como era
// uma peca da moto que o cliente viu, perguntando a mesma coisa de outro jeito, e a conversa nao
// andou. Pergunta parecida com uma das ultimas da loja volta para a IA seguir em frente.
const (
	repeatQuestionWindow  = 4
	repeatQuestionOverlap = 0.4
	repeatQuestionMinWord = 3
)

var questionStopwords = map[string]bool{"voce": true, "voces": true, "isso": true, "esse": true, "essa": true,
	"este": true, "esta": true, "qual": true, "quais": true, "como": true, "para": true, "pra": true, "mais": true,
	"aqui": true, "entao": true, "tambem": true, "quer": true, "seria": true, "sobre": true, "pode": true, "ainda": true}

var accentReplacer = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i",
	"ó", "o", "ô", "o", "õ", "o", "ú", "u", "ç", "c")

// questionWords: palavras de conteudo das frases com interrogacao.
func questionWords(text string) map[string]bool {
	words := map[string]bool{}
	for _, sentence := range splitSentences(text) {
		if !strings.HasSuffix(strings.TrimSpace(sentence), "?") {
			continue
		}
		for _, word := range strings.FieldsFunc(accentReplacer.Replace(strings.ToLower(sentence)), func(r rune) bool {
			return !unicode.IsLetter(r)
		}) {
			if len([]rune(word)) >= 4 && !questionStopwords[word] {
				words[word] = true
			}
		}
	}
	return words
}

func repeatedQuestionProblem(reply string, history []SimMessage) string {
	current := questionWords(reply)
	if len(current) < repeatQuestionMinWord {
		return ""
	}
	before := questionWords(recentAgentText(history, repeatQuestionWindow))
	shared := 0
	for word := range current {
		if before[word] {
			shared++
		}
	}
	if shared >= repeatQuestionMinWord && float64(shared)/float64(min(len(current), max(len(before), 1))) >= repeatQuestionOverlap {
		return "voce ja perguntou isso; nao insista nem pergunte de outro jeito. Siga com o que ja sabe e foque no objetivo: qual produto da loja a pessoa prefere"
	}
	return ""
}
