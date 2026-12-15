package omnichannel

// Ajudantes de itens e de estado do cerebro. A decisao em si e da IA (playbook_engine.go);
// estas funcoes so organizam dados para as consultas e para a ficha.

// stateAfter: o primeiro turno tira o lead de "novo"; os demais mantem o estado.
func stateAfter(state string) string {
	if state == leadNew || state == "" {
		return leadQualifying
	}
	return state
}

func hasObjection(r PlaybookReading) bool { return r.Objection != "" && r.Objection != "nenhuma" }

// isRejection: a mensagem recusa o que foi mostrado (conta como tentativa no passo 5).
func isRejection(r PlaybookReading) bool { return r.Reaction == "nao_gostou" || hasObjection(r) }

func firstItems(items []CatalogItem, n int) []CatalogItem {
	if len(items) > n {
		return append([]CatalogItem(nil), items[:n]...)
	}
	return append([]CatalogItem(nil), items...)
}

func availableItems(items []CatalogItem) []CatalogItem {
	out := []CatalogItem{}
	for _, item := range items {
		if item.available() {
			out = append(out, item)
		}
	}
	return out
}
