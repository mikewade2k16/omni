package omnichannel

import (
	"fmt"
	"strings"
)

// Leitura da mensagem, parte da decisao da IA (playbook_brain.go): intencao e fatos ditos
// pelo cliente. Alimenta a ficha, a nota e o card do funil (calculados pelo codigo).

var playbookIntents = []string{"saudacao", "produto", "preco", "duvida", "comprar", "desconto", "objecao",
	"reacao", "reclamacao", "humano", "parar", "outro_assunto", "outro"}

// PlaybookReading e o que o modelo devolve sobre a ULTIMA mensagem do cliente.
type PlaybookReading struct {
	Intent          string        `json:"intent"`
	Confidence      float64       `json:"confidence"`
	Sentiment       string        `json:"sentiment"`
	ProductQuery    string        `json:"productQuery"`
	SpecificProduct bool          `json:"specificProduct"`
	Reaction        string        `json:"reaction"`
	Objection       string        `json:"objection"`
	DiscountPercent float64       `json:"discountPercent"`
	OrderValue      float64       `json:"orderValue"`
	BuyerType       string        `json:"buyerType"`
	Facts           PlaybookFacts `json:"facts"`
}

// playbookBuyerTypes: o jeito de comprar do cliente. Muda COMO a IA vende, nunca a decisao.
var playbookBuyerTypes = []string{"", "decidido", "pesquisador_preco", "inseguro", "com_pressa", "curioso"}

// PlaybookFacts sao dados ditos pelo cliente. Vazio = nao dito (nunca apaga o que ja se sabe).
type PlaybookFacts struct {
	Name                string  `json:"name"`
	Phone               string  `json:"phone"`
	City                string  `json:"city"`
	Origin              string  `json:"origin"`
	Need                string  `json:"need"`
	Deadline            string  `json:"deadline"`
	BudgetMax           float64 `json:"budgetMax"`
	DecidesAlone        string  `json:"decidesAlone"`
	AskedPrice          bool    `json:"askedPrice"`
	JustBrowsing        bool    `json:"justBrowsing"`
	ReturningOrReferral bool    `json:"returningOrReferral"`
	WantsToBuyNow       bool    `json:"wantsToBuyNow"`
}

func playbookHistoryText(history []SimMessage, limit int) string {
	start := 0
	if len(history) > limit {
		start = len(history) - limit
	}
	var b strings.Builder
	for _, m := range history[start:] {
		who := "Cliente"
		if m.Role != "contact" {
			who = "Atendente"
		}
		fmt.Fprintf(&b, "%s: %s\n", who, truncateRunes(strings.TrimSpace(m.Text), 800))
	}
	return b.String()
}

func playbookFactsSummary(f PlaybookFacts) string {
	parts := []string{}
	add := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			parts = append(parts, label+": "+value)
		}
	}
	add("nome", f.Name)
	add("telefone", f.Phone)
	add("cidade", f.City)
	add("origem", f.Origin)
	add("necessidade", f.Need)
	add("prazo", f.Deadline)
	if f.BudgetMax > 0 {
		add("orcamento ate", formatMoney(f.BudgetMax))
	}
	add("decide sozinho", f.DecidesAlone)
	if len(parts) == 0 {
		return "(nada ainda)"
	}
	return strings.Join(parts, "; ")
}
