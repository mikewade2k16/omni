package omnichannel

import (
	"regexp"
	"strconv"
	"strings"
)

// Apoio da escrita do cerebro: estrategia por tipo de cliente, secoes do prompt, texto
// pronto do nivel 0 e os padroes de valor/desconto que a guarda confere.

// buyerTypeStrategy ajusta COMO vender para cada tipo de cliente (a acao continua a do cerebro).
var buyerTypeStrategy = map[string]string{
	"decidido":          "seja direto, confirme o que ele quer e conduza ao fechamento sem rodeios.",
	"pesquisador_preco": "mostre o valor do que esta levando e a opcao de melhor custo-beneficio, com honestidade.",
	"inseguro":          "passe seguranca com fatos (garantia, trocas, como funciona), um ponto de cada vez.",
	"com_pressa":        "responda curto e comece por disponibilidade e prazo.",
	"curioso":           "leve e sem pressao; deixe a porta aberta para voltar.",
}

func writeSection(b *strings.Builder, title, text string) {
	if strings.TrimSpace(text) != "" {
		b.WriteString("\n\n" + title + ":\n" + strings.TrimSpace(text))
	}
}

// renderPlaybookTemplate preenche o texto pronto do nivel 0 ({nome} e o unico campo).
func renderPlaybookTemplate(template string, lead PlaybookLead) string {
	name := strings.Fields(lead.Facts.Name)
	first := ""
	if len(name) > 0 {
		first = name[0]
	}
	out := strings.ReplaceAll(template, "{nome}", first)
	return strings.Join(strings.Fields(strings.ReplaceAll(out, " ,", ",")), " ")
}

// ---------------------------------------------------------------- passo 9: conferir

var (
	moneyPattern    = regexp.MustCompile(`R\$\s*([0-9]{1,3}(?:\.[0-9]{3})*(?:,[0-9]{1,2})?|[0-9]+(?:[.,][0-9]{1,2})?)`)
	discountPattern = regexp.MustCompile(`(?i)([0-9]+(?:[.,][0-9]+)?)\s*%\s*(?:de\s+desconto|off)`)
)

func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
