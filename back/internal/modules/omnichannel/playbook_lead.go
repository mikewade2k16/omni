package omnichannel

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Ficha do lead no cerebro hibrido (passos 5 e 7 do fluxograma).
// A NOTA e calculada aqui, pelo codigo, a partir dos sinais: a IA nunca da nota. A nota e
// recalculada do zero a cada turno (nao acumula), entao mudar a tabela de pontos no livro
// muda a nota no proximo turno sem migracao. No simulador a ficha vai e volta pelo painel;
// no atendimento real (fase seguinte) ela fica no card do funil.

// Estados do lead (glossario do fluxograma).
const (
	leadNew         = "novo"
	leadQualifying  = "em_qualificacao"
	leadPresenting  = "em_apresentacao"
	leadProposal    = "proposta"
	leadAwaitingPay = "aguardando_pagamento"
	leadNonSales    = "nao_comercial"
	leadCurious     = "curioso"
	leadNurturing   = "em_nutricao"
	leadWithSeller  = "com_vendedor"
	leadDoNotReach  = "nao_contatar"
)

// Temperaturas: curioso < frio < morno < quente.
const (
	tempCurious = "curioso"
	tempCold    = "frio"
	tempWarm    = "morno"
	tempHot     = "quente"
)

// PlaybookLead e a ficha que o cerebro le e atualiza a cada mensagem.
type PlaybookLead struct {
	State        string        `json:"state"`
	Score        int           `json:"score"`
	Temperature  string        `json:"temperature"`
	Attempts     int           `json:"attempts"`
	BuyerType    string        `json:"buyerType"`
	KnowsProduct bool          `json:"knowsProduct"`
	LastQuery    string        `json:"lastQuery"`
	Facts        PlaybookFacts `json:"facts"`
	Offered      []string      `json:"offered"`
	LastAction   string        `json:"lastAction"`
	LastRule     string        `json:"lastRule"`
	ScoreReasons []string      `json:"scoreReasons"`
	SentMedia    []string      `json:"sentMedia,omitempty"` // fotos/fichas ja mandadas (nao repete)
}

// normalizeLead limpa a ficha vinda do painel (nada aqui e confiavel: e so estado de teste).
func normalizeLead(in *PlaybookLead) PlaybookLead {
	if in == nil {
		return PlaybookLead{State: leadNew, Offered: []string{}}
	}
	out := *in
	if out.State == "" {
		out.State = leadNew
	}
	if out.Attempts < 0 || out.Attempts > 50 {
		out.Attempts = 0
	}
	if len(out.Offered) > 30 {
		out.Offered = out.Offered[len(out.Offered)-30:]
	}
	if out.Offered == nil {
		out.Offered = []string{}
	}
	out.Facts = mergeFacts(PlaybookFacts{}, out.Facts)
	out.LastQuery = truncateRunes(strings.TrimSpace(out.LastQuery), catalogSearchMaxLen)
	return out
}

// mergeFacts completa a ficha: valor novo vence, vazio nunca apaga o que ja se sabia.
func mergeFacts(base, next PlaybookFacts) PlaybookFacts {
	pick := func(old, value string, limit int) string {
		value = truncateRunes(strings.TrimSpace(value), limit)
		if value == "" {
			return old
		}
		return value
	}
	base.Name = pick(base.Name, next.Name, 80)
	base.Phone = pick(base.Phone, next.Phone, 30)
	base.City = pick(base.City, next.City, 80)
	base.Origin = pick(base.Origin, next.Origin, 80)
	base.Need = pick(base.Need, next.Need, 200)
	base.Deadline = pick(base.Deadline, next.Deadline, 20)
	base.DecidesAlone = pick(base.DecidesAlone, next.DecidesAlone, 5)
	if next.BudgetMax > 0 {
		base.BudgetMax = next.BudgetMax
	}
	// Sinais booleanos: uma vez dito, fica (ex.: ja pediu preco nesta conversa).
	base.AskedPrice = base.AskedPrice || next.AskedPrice
	base.JustBrowsing = base.JustBrowsing || next.JustBrowsing
	base.ReturningOrReferral = base.ReturningOrReferral || next.ReturningOrReferral
	base.WantsToBuyNow = base.WantsToBuyNow || next.WantsToBuyNow
	if next.WantsToBuyNow {
		base.JustBrowsing = false
	}
	return base
}

// playbookSignalValues traduz a ficha nos sinais que a tabela de pontos conhece.
// budget_fit compara o orcamento com o produto mais barato encontrado no catalogo.
func playbookSignalValues(lead PlaybookLead, cheapest float64) map[string]string {
	b := strconv.FormatBool
	f := lead.Facts
	values := map[string]string{
		"knows_product":         b(lead.KnowsProduct),
		"deadline":              f.Deadline,
		"decides_alone":         f.DecidesAlone,
		"asked_price":           b(f.AskedPrice),
		"just_browsing":         b(f.JustBrowsing),
		"returning_or_referral": b(f.ReturningOrReferral),
		"wants_to_buy_now":      b(f.WantsToBuyNow),
		"budget_fit":            "",
	}
	if f.BudgetMax > 0 && cheapest > 0 {
		switch {
		case f.BudgetMax >= cheapest:
			values["budget_fit"] = "true"
		case f.BudgetMax < cheapest*0.7:
			values["budget_fit"] = "below"
		default:
			values["budget_fit"] = "false"
		}
	}
	return values
}

// scoreLead soma os pontos da tabela (0..100) e devolve os motivos para o rastro.
func scoreLead(cfg PlaybookConfig, signals map[string]string) (int, []string) {
	score := 0
	reasons := []string{}
	for _, rule := range cfg.Scoring.Rules {
		want := rule.Equals
		if want == "" {
			want = "true"
		}
		if signals[rule.Signal] != want {
			continue
		}
		score += rule.Points
		label := rule.Label
		if label == "" {
			label = rule.Signal
		}
		reasons = append(reasons, fmt.Sprintf("%+d %s", rule.Points, label))
	}
	return max(0, min(100, score)), reasons
}

// temperatureFor aplica as faixas do livro. Curioso so quando a pessoa disse que esta so
// olhando e a nota ficou abaixo da faixa fria: lead novo sem sinais e frio, nao curioso.
func temperatureFor(cfg PlaybookConfig, score int, facts PlaybookFacts) string {
	b := cfg.Scoring.Bands
	switch {
	case score >= b.Hot:
		return tempHot
	case score >= b.Warm:
		return tempWarm
	case score < b.Cold && facts.JustBrowsing:
		return tempCurious
	default:
		return tempCold
	}
}

// qualifyQuestionHint orienta a IA sobre O QUE perguntar; o COMO fica com ela.
var qualifyQuestionHint = map[string]string{
	"need":     "o que a pessoa procura ou precisa",
	"name":     "o nome da pessoa",
	"origin":   "como a pessoa conheceu a loja",
	"deadline": "para quando a pessoa precisa",
	"budget":   "quanto a pessoa pretende investir",
	"decides":  "se a pessoa decide sozinha ou com mais alguem",
}

// formatMoney escreve como a loja escreve: R$ 24.990,00.
func formatMoney(value float64) string {
	whole := strconv.FormatFloat(math.Abs(value), 'f', 2, 64)
	intPart, cents := whole[:len(whole)-3], whole[len(whole)-2:]
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	sign := ""
	if value < 0 {
		sign = "-"
	}
	return "R$ " + sign + b.String() + "," + cents
}
