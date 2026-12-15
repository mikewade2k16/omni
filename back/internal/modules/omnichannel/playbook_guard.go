package omnichannel

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// Guarda do cerebro: o codigo confere a DECISAO da IA contra as regras duras do livro.
// Nao reescreve nem barra texto por gosto: cada violacao volta para a IA com o motivo e ela
// decide de novo (playbook_engine.go). Regras duras = o que nao pode acontecer nunca:
// preco fora do catalogo, desconto acima do limite, fechamento nao permitido, passar para
// uma pessoa sem o criterio do livro, setor ou pessoa que nao existem.

type playbookGuardInput struct {
	Cfg      PlaybookConfig
	Call     playbookBrainCall
	Lead     PlaybookLead // ja com os fatos desta mensagem
	Consult  map[string]CatalogItem
	Media    map[string][]CatalogMediaRef // fotos/fichas dos itens consultados
	Team     []string
	TeamSeen bool
	HasPhone bool
	History  []SimMessage // a conversa ate aqui (para nao repetir nome e preco)
	// SkipSoft ignora as regras de conversa (nome/preco repetido): elas pedem para a IA
	// refazer, mas nunca seguram a resposta no fim.
	SkipSoft bool
	Silence  bool // turno de retomada: aguardar vale
}

func checkBrainDecision(in playbookGuardInput) []string {
	cfg, call := in.Cfg, in.Call
	problems := []string{}
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	action, known := cfg.Actions[call.Acao]
	if !known {
		return []string{fmt.Sprintf("o movimento %q nao existe; use um da lista", call.Acao)}
	}
	if call.Acao == actWait {
		if !in.Silence {
			return []string{"aguardar so vale na retomada; responda a pessoa"}
		}
		return problems
	}
	if action.Level != 0 && call.Resposta == "" {
		add("a resposta ao cliente esta vazia")
	}
	if action.Level != 0 {
		maxMsgs, maxChars := messageLimits(cfg, in.Silence)
		problems = append(problems, styleProblems(call.Mensagens, cfg.MaxReplyChars, maxMsgs, maxChars)...)
		if !in.SkipSoft {
			problems = append(problems, conversationProblems(in)...)
		}
	}
	problems = append(problems, attachProblems(call.Anexos, in.Media, maxAttachments(cfg))...)
	for _, id := range call.Itens {
		if _, ok := in.Consult[id]; !ok {
			add("o produto %q nao veio de uma consulta deste turno; consulte o catalogo antes de citar", id)
		}
	}
	if bad := pricesOutsideCatalog(call.Resposta, in.Consult, allowedDiscount(cfg)); len(bad) > 0 {
		add("os valores %s nao estao no catalogo consultado; cite so precos (ou parcelas) dos produtos consultados", strings.Join(bad, ", "))
	}
	for _, m := range discountPattern.FindAllStringSubmatch(call.Resposta, -1) {
		if value := parseDecimal(m[1]); value > allowedDiscount(cfg)+0.001 {
			add("desconto de %s%% passa do permitido (%s%%)", m[1], trimFloat(allowedDiscount(cfg)))
		}
	}
	switch call.Acao {
	case actDiscountOffer:
		if allowedDiscount(cfg) == 0 {
			add("esta loja nao da desconto")
		}
	case actClose:
		if !cfg.Closing.AICanClose {
			add("o livro nao deixa a IA fechar a venda; passe para um vendedor")
		} else if cfg.Closing.MaxOrderValue > 0 && call.Leitura.OrderValue > cfg.Closing.MaxOrderValue {
			add("pedido acima de %s: passe para um vendedor", formatMoney(cfg.Closing.MaxOrderValue))
		}
	case actHandoff:
		if reason := handoffBlocked(in); reason != "" {
			add("%s", reason)
		}
	case actRouteSector:
		if !hasNameFold(cfg.Sectors, call.Setor) {
			add("o setor %q nao existe nesta loja; diga o que a loja faz e volte para o atendimento", call.Setor)
		}
	}
	if call.Pessoa != "" && call.Acao == actHandoff && in.TeamSeen && !hasNameFold(in.Team, call.Pessoa) {
		add("ninguem chamado %q atende aqui; diga isso e pergunte como pode ajudar", call.Pessoa)
	}
	if call.Pessoa != "" && call.Acao == actHandoff && !in.TeamSeen {
		add("consulte %s antes de prometer falar com %q", toolTeam, call.Pessoa)
	}
	return problems
}

// handoffBlocked devolve o motivo quando ainda nao vale passar para uma pessoa ("" = pode).
func handoffBlocked(in playbookGuardInput) string {
	cfg, r := in.Cfg, in.Call.Leitura
	switch {
	case cfg.Handoff.OnComplaint && r.Intent == "reclamacao":
		return ""
	case cfg.Handoff.AfterAttempts && in.Lead.Attempts >= cfg.MaxAttempts:
		return ""
	case !cfg.Closing.AICanClose && r.Intent == "comprar":
		return ""
	case cfg.Closing.MaxOrderValue > 0 && r.OrderValue > cfg.Closing.MaxOrderValue:
		return ""
	}
	missing := []string{}
	for _, f := range handoffRequiredFacts(cfg, in.HasPhone) {
		if !leadHasFact(in.Lead, f) {
			missing = append(missing, playbookFactLabel[f])
		}
	}
	if len(missing) > 0 {
		return "ainda nao pode passar para uma pessoa: falta saber " + strings.Join(missing, ", ") +
			". Pergunte isso e tente resolver voce mesmo"
	}
	return ""
}

func handoffRequiredFacts(cfg PlaybookConfig, hasPhone bool) []string {
	out := append([]string{}, cfg.Handoff.RequireFacts...)
	if !hasPhone && !containsString(out, "phone") {
		out = append(out, "phone")
	}
	return out
}

func leadHasFact(lead PlaybookLead, fact string) bool {
	f := lead.Facts
	switch fact {
	case "name":
		return f.Name != ""
	case "need":
		return f.Need != "" || lead.LastQuery != ""
	case "phone":
		return f.Phone != ""
	case "origin":
		return f.Origin != ""
	case "budget":
		return f.BudgetMax > 0
	case "deadline":
		return f.Deadline != ""
	}
	return true
}

func allowedDiscount(cfg PlaybookConfig) float64 {
	if cfg.Discount.Allowed {
		return cfg.Discount.MaxPercent
	}
	return 0
}

// pricesOutsideCatalog: todo valor em R$ precisa ser preco de um produto consultado, o preco
// com desconto permitido ou uma parcela dele (2 a 60 vezes). Devolve os que nao batem.
func pricesOutsideCatalog(text string, consult map[string]CatalogItem, discount float64) []string {
	bad := []string{}
	for _, m := range moneyPattern.FindAllStringSubmatch(text, -1) {
		value, ok := moneyValue(m[1])
		if !ok || priceFromCatalog(value, consult, discount) {
			continue
		}
		bad = append(bad, strings.TrimSpace(m[0]))
	}
	return bad
}

func priceFromCatalog(value float64, consult map[string]CatalogItem, discount float64) bool {
	for _, item := range consult {
		bases := []float64{item.Price}
		if discount > 0 {
			bases = append(bases, item.Price*(1-discount/100))
		}
		for _, base := range bases {
			if closeMoney(base, value) {
				return true
			}
			for n := 2; n <= 60; n++ {
				if closeMoney(base/float64(n), value) {
					return true
				}
			}
		}
	}
	return false
}

func closeMoney(a, b float64) bool {
	return math.Abs(a-b) < 0.011 || math.Abs(math.Round(a)-b) < 0.011 || math.Abs(math.Ceil(a*100)/100-b) < 0.011
}

// stripUncheckedPrices e o ultimo recurso quando a IA insiste num valor fora do catalogo:
// tira so as frases com esse valor e mantem o resto da resposta.
func stripUncheckedPrices(text string, consult map[string]CatalogItem, discount float64) string {
	kept := []string{}
	for _, sentence := range splitSentences(text) {
		if len(pricesOutsideCatalog(sentence, consult, discount)) == 0 {
			kept = append(kept, sentence)
		}
	}
	return strings.TrimSpace(strings.Join(kept, " "))
}

func splitSentences(text string) []string {
	out := []string{}
	start := 0
	runes := []rune(text)
	for i, r := range runes {
		if (r == '.' || r == '!' || r == '?' || r == '\n') && (i+1 == len(runes) || runes[i+1] == ' ' || runes[i+1] == '\n') {
			out = append(out, strings.TrimSpace(string(runes[start:i+1])))
			start = i + 1
		}
	}
	if rest := strings.TrimSpace(string(runes[start:])); rest != "" {
		out = append(out, rest)
	}
	return out
}

func hasNameFold(list []string, value string) bool {
	needle := foldText(value)
	if needle == "" {
		return false
	}
	for _, item := range list {
		folded := foldText(item)
		if folded == needle || strings.HasPrefix(folded, needle+" ") {
			return true
		}
	}
	return false
}

// moneyValue le valor em reais como as pessoas escrevem: "24.990", "24.990,00", "2.082,50",
// "299,90", "24990". Ponto seguido de 3 digitos e milhar, nao decimal.
func moneyValue(text string) (float64, bool) {
	clean := strings.TrimSpace(text)
	if !strings.Contains(clean, ",") && thousandsPattern.MatchString(clean) {
		clean = strings.ReplaceAll(clean, ".", "")
	}
	return jsonNumber(clean)
}

var thousandsPattern = regexp.MustCompile(`^\d{1,3}(\.\d{3})+$`)

func parseDecimal(value string) float64 {
	v, _ := jsonNumber(strings.ReplaceAll(value, ",", "."))
	return v
}

// ---------------------------------------------------------------- ferramentas

// highlightItems lista os produtos na ordem que a loja quer vender (livro: productPriority).
func highlightItems(ctx context.Context, catalog CatalogSearcher, store CatalogStore, order []string, limit int) ([]CatalogItem, error) {
	var items []CatalogItem
	var err error
	if lister, ok := catalog.(interface {
		List(int) []CatalogItem
	}); ok {
		items = lister.List(catalogMaxItems)
	} else {
		items, err = catalog.Search(ctx, orDefault(store.Segment, store.Name), 20)
	}
	if err != nil {
		return nil, err
	}
	items = availableItems(items)
	sort.SliceStable(items, func(a, b int) bool {
		for _, key := range order {
			x, y := items[a], items[b]
			switch key {
			case "destaque":
				if itemFeatured(x) != itemFeatured(y) {
					return itemFeatured(x)
				}
			case "estoque":
				if stockOf(x) != stockOf(y) {
					return stockOf(x) > stockOf(y)
				}
			case "menor_preco":
				if x.Price != y.Price {
					return x.Price < y.Price
				}
			case "maior_preco":
				if x.Price != y.Price {
					return x.Price > y.Price
				}
			}
		}
		return false
	})
	return firstItems(items, limit), nil
}

func itemFeatured(item CatalogItem) bool {
	switch foldText(item.Attributes["destaque"]) {
	case "sim", "true", "1", "s":
		return true
	}
	return false
}

func stockOf(item CatalogItem) int {
	if item.Stock == nil {
		return 0
	}
	return *item.Stock
}

// catalogToolText descreve os itens para a IA (estoque como disponivel/sem estoque: a
// quantidade nunca vai ao cliente).
func catalogToolText(label string, items []CatalogItem) string {
	if len(items) == 0 {
		return label + ": nenhum produto encontrado (a loja nao tem isso)."
	}
	var b strings.Builder
	b.WriteString(label + ":")
	for _, item := range items {
		status := "disponivel"
		if !item.available() {
			status = "SEM ESTOQUE"
		}
		fmt.Fprintf(&b, "\n- id=%s | %s | %s | %s", item.ID, item.Name, formatMoney(item.Price), status)
		if item.Category != "" {
			b.WriteString(" | " + item.Category)
		}
		if itemFeatured(item) {
			b.WriteString(" | destaque da loja")
		}
		if item.Description != "" {
			b.WriteString(" | " + truncateRunes(item.Description, 220))
		}
		if item.URL != "" {
			b.WriteString(" | link: " + item.URL)
		}
	}
	return b.String()
}

func teamToolText(query string, team []string) string {
	if len(team) == 0 {
		return "equipe: ninguem cadastrado para atender este numero."
	}
	if strings.TrimSpace(query) != "" && !hasNameFold(team, query) {
		return fmt.Sprintf("equipe: ninguem chamado %q atende aqui. Quem atende: %s.", query, strings.Join(team, ", "))
	}
	return "equipe: quem atende aqui: " + strings.Join(team, ", ") + "."
}
