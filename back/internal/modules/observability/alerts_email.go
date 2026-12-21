package observability

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/emailview"
)

// outgoingEmail é um e-mail pronto: assunto, texto simples (Body) e HTML.
type outgoingEmail struct {
	Subject string
	Body    string
	HTML    string
}

// emailOptions: o que o texto precisa além dos alertas.
type emailOptions struct {
	Link     string
	Layout   EmailSettings
	Renotify time.Duration
	Now      time.Time
}

// buildEmails aplica o layout (chave `email`): agrupa a rodada em um e-mail ou
// separa um por alerta, filtra resolvidos e escolhe as seções. Só ids, rotas e
// contagens: nenhum dado de negócio.
func buildEmails(items []notifyItem, opts emailOptions) []outgoingEmail {
	if !opts.Layout.IncludeResolved {
		kept := make([]notifyItem, 0, len(items))
		for _, item := range items {
			if item.Reason != reasonResolved {
				kept = append(kept, item)
			}
		}
		items = kept
	}
	if len(items) == 0 {
		return nil
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	if opts.Layout.Group || len(items) == 1 {
		return []outgoingEmail{renderEmail(opts.Layout.SubjectPrefix, composeAlertEmail(items, opts))}
	}
	out := make([]outgoingEmail, 0, len(items))
	for _, item := range items {
		out = append(out, renderEmail(opts.Layout.SubjectPrefix, composeAlertEmail([]notifyItem{item}, opts)))
	}
	return out
}

type composedEmail struct {
	Subject string
	Message emailview.Message
}

func renderEmail(prefix string, mail composedEmail) outgoingEmail {
	html, err := emailview.HTML(mail.Message)
	if err != nil {
		html = "" // layout quebrado não impede o aviso: vai só o texto
	}
	return outgoingEmail{Subject: subjectWithPrefix(prefix, mail.Subject), Body: emailview.Text(mail.Message), HTML: html}
}

func subjectWithPrefix(prefix, text string) string {
	if prefix = strings.TrimSpace(prefix); prefix == "" {
		return text
	}
	return prefix + " " + text
}

func isUrgent(severity string) bool { return severityRank(severity) >= severityRank(sevHigh) }

func toneFor(severity string) emailview.Tone {
	if isUrgent(severity) {
		return emailview.ToneUrgent
	}
	return emailview.ToneInfo
}

func badgeFor(item notifyItem) string {
	switch item.Reason {
	case reasonEscalated:
		return "Piorou"
	case reasonRenotify:
		return "Continua"
	case reasonResolved:
		return "Voltou ao normal"
	}
	if isUrgent(item.Alert.Severity) {
		return "Urgente"
	}
	return "Atenção"
}

func subjectLead(item notifyItem) string {
	switch item.Reason {
	case reasonEscalated:
		return "Piorou"
	case reasonRenotify:
		return "Ainda sem solução"
	}
	if isUrgent(item.Alert.Severity) {
		return "Urgente"
	}
	return "Atenção"
}

// resolvedSuffixes viram o título no passado ("está fora do ar" -> "voltou a funcionar").
var resolvedSuffixes = []struct{ from, to string }{
	{" está fora do ar", " voltou a funcionar"},
	{" está demorando para carregar", " voltou ao tempo normal"},
	{" estão demorando para carregar", " voltaram ao tempo normal"},
	{" está dando erro", " parou de dar erro"},
	{" estão dando erro", " pararam de dar erro"},
	{" parou de funcionar", " voltou a funcionar"},
	{" pararam de funcionar", " voltaram a funcionar"},
	{" parou de responder", " voltou a responder"},
	{" parou de medir", " voltou a medir"},
	{" desconectou", " reconectou"},
	{" está quase cheio", " tem espaço de novo"},
	{" está sobrecarregado", " voltou ao normal"},
	{" está reiniciando sem parar", " parou de reiniciar"},
}

func resolvedHeadline(headline string) string {
	for _, item := range resolvedSuffixes {
		if strings.HasSuffix(headline, item.from) {
			return strings.TrimSuffix(headline, item.from) + item.to
		}
	}
	return "Resolvido: " + headline
}

func clock(at time.Time) string { return at.In(brt).Format("15:04") }

func dayClock(at, now time.Time) string {
	if at.In(brt).Format("2006-01-02") == now.In(brt).Format("2006-01-02") {
		return clock(at) + " de hoje"
	}
	return at.In(brt).Format("02/01 às 15:04")
}

// humanDuration: "4 min", "2 h", "1 h 20 min", "3 dias".
func humanDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "menos de 1 min"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		h, m := int(d.Hours()), int(d.Minutes())%60
		if m == 0 {
			return fmt.Sprintf("%d h", h)
		}
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d dias", int(d.Hours()/24))
}

func technicalLine(alert alertRow) string {
	parts := []string{alert.Rule}
	if target := alertTarget(alert); target != "" {
		parts = append(parts, target)
	}
	if measured := detailString(alert.Detail, "measured"); measured != "" {
		parts = append(parts, measured)
	}
	parts = append(parts, fmt.Sprintf("alerta #%d", alert.ID), alert.FirstSeen.In(brt).Format("02/01/2006 15:04"))
	return strings.Join(parts, " · ")
}

func sectionsOf(layout EmailSettings) map[string]bool {
	sections := map[string]bool{}
	for _, section := range layout.Sections {
		sections[section] = true
	}
	return sections
}

// composeAlertEmail monta um e-mail com um ou vários alertas da rodada.
func composeAlertEmail(items []notifyItem, opts emailOptions) composedEmail {
	var active, resolved []notifyItem
	for _, item := range items {
		if item.Reason == reasonResolved {
			resolved = append(resolved, item)
		} else {
			active = append(active, item)
		}
	}
	sort.SliceStable(active, func(i, j int) bool {
		return severityRank(active[i].Alert.Severity) > severityRank(active[j].Alert.Severity)
	})
	sections := sectionsOf(opts.Layout)
	var mail composedEmail
	switch {
	case len(active) == 1:
		mail = singleActive(active[0], opts)
	case len(active) > 1:
		mail = manyActive(active, opts)
	case len(resolved) == 1:
		mail = singleResolved(resolved[0], opts)
	default:
		mail = manyResolved(resolved)
	}
	m := &mail.Message
	if len(active) > 0 && len(resolved) > 0 {
		m.Blocks = append(m.Blocks, resolvedBlock(resolved))
	}
	if !sections[sectionSummary] {
		m.Intro = ""
	}
	if sections[sectionDetails] {
		for _, item := range items {
			m.Technical = append(m.Technical, technicalLine(item.Alert))
		}
	}
	if opts.Link != "" && sections[sectionLink] {
		m.Primary = &emailview.Link{Label: "Abrir no painel", URL: opts.Link}
		m.FooterLink = &emailview.Link{Label: "Ajustar avisos", URL: opts.Link}
	}
	m.Footer = "Monitoramento do Omni. Avisos que se resolvem sozinhos vão no resumo semanal."
	if footer := strings.TrimSpace(opts.Layout.Footer); footer != "" {
		m.Footer += " " + footer
	}
	return mail
}

func singleActive(item notifyItem, opts emailOptions) composedEmail {
	alert := item.Alert
	text := describeAlert(alert)
	intro := fmt.Sprintf("Começou às %s (há %s).", dayClock(alert.FirstSeen, opts.Now), humanDuration(opts.Now.Sub(alert.FirstSeen)))
	if item.Reason == reasonRenotify {
		intro = fmt.Sprintf("Começou às %s e continua há %s.", dayClock(alert.FirstSeen, opts.Now), humanDuration(opts.Now.Sub(alert.FirstSeen)))
	}
	if item.Reason == reasonEscalated {
		intro = fmt.Sprintf("O problema que começou às %s ficou mais grave.", dayClock(alert.FirstSeen, opts.Now))
	}
	m := emailview.Message{
		Preheader: intro + " " + text.Impact,
		Tone:      toneFor(alert.Severity),
		Badge:     badgeFor(item),
		Title:     text.Headline,
		Intro:     intro,
	}
	if text.Impact != "" {
		m.Blocks = append(m.Blocks, emailview.Block{Heading: "O que isso afeta", Text: text.Impact, Box: true})
	}
	if len(text.Steps) > 0 {
		m.Blocks = append(m.Blocks, emailview.Block{Heading: "O que fazer agora", Steps: text.Steps})
	}
	m.Note = nextNotice(opts)
	return composedEmail{Subject: subjectLead(item) + ": " + lowerFirst(text.Headline), Message: m}
}

// nextNotice explica quando vem o próximo e-mail deste problema.
func nextNotice(opts emailOptions) string {
	parts := []string{"se piorar"}
	if opts.Renotify > 0 {
		parts = append(parts, "se continuar assim por "+humanDuration(opts.Renotify))
	}
	if opts.Layout.IncludeResolved {
		parts = append(parts, "quando voltar ao normal")
	}
	last := parts[len(parts)-1]
	if len(parts) == 1 {
		return "Você recebe outro e-mail só " + last + "."
	}
	return "Você recebe outro e-mail só " + strings.Join(parts[:len(parts)-1], ", ") + " ou " + last + "."
}

func manyActive(active []notifyItem, opts emailOptions) composedEmail {
	urgent := 0
	cards := make([]emailview.Card, 0, len(active))
	for _, item := range active {
		if isUrgent(item.Alert.Severity) {
			urgent++
		}
		text := describeAlert(item.Alert)
		detail := strings.TrimSpace(text.Impact + " Desde " + dayClock(item.Alert.FirstSeen, opts.Now) + ".")
		cards = append(cards, emailview.Card{Title: text.Headline, Value: badgeFor(item), Text: detail, Tone: toneFor(item.Alert.Severity)})
	}
	lead, tone := "Atenção", emailview.ToneInfo
	if urgent > 0 {
		lead, tone = "Urgente", emailview.ToneUrgent
	}
	title := fmt.Sprintf("%d problemas pedem atenção", len(active))
	m := emailview.Message{
		Preheader: describeAlert(active[0].Alert).Headline + " e mais " + plural(len(active)-1, "problema", "problemas") + ".",
		Tone:      tone,
		Badge:     lead,
		Title:     title,
		Intro:     "Do mais grave para o menos grave. O painel tem o detalhe e o histórico de cada um.",
		Blocks:    []emailview.Block{{Cards: cards}},
		Note:      nextNotice(opts),
	}
	return composedEmail{Subject: fmt.Sprintf("%s: %d problemas no Omni", lead, len(active)), Message: m}
}

func singleResolved(item notifyItem, opts emailOptions) composedEmail {
	alert := item.Alert
	end := opts.Now
	if alert.ResolvedAt != nil {
		end = *alert.ResolvedAt
	}
	headline := resolvedHeadline(describeAlert(alert).Headline)
	duration := humanDuration(end.Sub(alert.FirstSeen))
	m := emailview.Message{
		Preheader: "Ficou assim por " + duration + ". Nada mais a fazer.",
		Tone:      emailview.ToneOK,
		Badge:     "Voltou ao normal",
		Title:     headline,
		Intro:     fmt.Sprintf("O problema que avisamos durou %s, de %s a %s. Nada mais a fazer.", duration, clock(alert.FirstSeen), clock(end)),
		Note:      "Se voltar a acontecer, você recebe um novo aviso. Se começar a se repetir, avisamos que é um problema recorrente.",
	}
	return composedEmail{Subject: "Voltou ao normal: " + lowerFirst(headline), Message: m}
}

func manyResolved(resolved []notifyItem) composedEmail {
	m := emailview.Message{
		Preheader: "Nada mais a fazer.",
		Tone:      emailview.ToneOK,
		Badge:     "Voltou ao normal",
		Title:     fmt.Sprintf("%d problemas voltaram ao normal", len(resolved)),
		Intro:     "Todos já tinham sido avisados. Nada mais a fazer.",
		Blocks:    []emailview.Block{resolvedBlock(resolved)},
	}
	return composedEmail{Subject: fmt.Sprintf("Voltaram ao normal: %d problemas", len(resolved)), Message: m}
}

func resolvedBlock(resolved []notifyItem) emailview.Block {
	rows := make([]emailview.Row, 0, len(resolved))
	for _, item := range resolved {
		end := item.Alert.LastSeen
		if item.Alert.ResolvedAt != nil {
			end = *item.Alert.ResolvedAt
		}
		rows = append(rows, emailview.Row{Label: resolvedHeadline(describeAlert(item.Alert).Headline), Value: "durou " + humanDuration(end.Sub(item.Alert.FirstSeen))})
	}
	return emailview.Block{Heading: "Voltaram ao normal", Rows: rows}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// lowerFirst: "O site" -> "o site" (para o assunto depois de "Urgente: ").
func lowerFirst(text string) string {
	if text == "" || startsWithAcronym(text) {
		return text
	}
	if c := text[0]; c >= 'A' && c <= 'Z' {
		return string(c+('a'-'A')) + text[1:]
	}
	return text
}

// startsWithAcronym: "API", "IA", "WhatsApp" mantêm a maiúscula.
func startsWithAcronym(text string) bool {
	word, _, _ := strings.Cut(text, " ")
	return len(word) > 1 && (strings.ToUpper(word) == word || strings.ContainsAny(word[1:], "ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
}

// sampleItems são os alertas de exemplo da pré-visualização do layout.
func sampleItems(now time.Time) []notifyItem {
	resolvedAt := now
	mk := func(id int64, rule, target, severity, area, title, measured string, detail map[string]any, ago time.Duration) alertRow {
		d := map[string]any{"measured": measured}
		for key, value := range detail {
			d[key] = value
		}
		fingerprint := rule
		if target != "" {
			fingerprint += ":" + target
		}
		return alertRow{ID: id, Rule: rule, Fingerprint: fingerprint, Severity: severity, Area: area, Title: title,
			Detail: d, Status: "open", FirstSeen: now.Add(-ago), LastSeen: now}
	}
	resolved := mk(4, "container_down", "omni-api-1", sevCritical, "containers", "Container fora do ar: omni-api-1", "estado exited, saúde -", nil, 14*time.Minute)
	resolved.Status, resolved.ResolvedAt = "resolved", &resolvedAt
	return []notifyItem{
		{Alert: mk(1, "container_down", "omni-web-1", sevCritical, "containers", "Container fora do ar: omni-web-1", "estado exited, saúde -", nil, 4*time.Minute), Reason: reasonOpened},
		{Alert: mk(2, "disk_low", "/", sevHigh, "containers", "Pouco espaço em disco: /", "91% usado", map[string]any{"usedPct": 91.0}, 2*time.Hour), Reason: reasonEscalated},
		{Alert: mk(3, "omni_whatsapp_disconnected", "inst-1", sevHigh, "omnichannel", "WhatsApp desconectado com usuários com acesso", "desconectado há 25 min", nil, 3*time.Hour), Reason: reasonRenotify},
		{Alert: resolved, Reason: reasonResolved},
	}
}

// previewEmail devolve o primeiro e-mail do layout proposto, com alertas de exemplo.
// No modo "um e-mail por alerta" mostra o primeiro e informa quantos seriam enviados.
func previewEmail(layout EmailSettings, link string, renotify time.Duration, now time.Time) outgoingEmail {
	mails := buildEmails(sampleItems(now), emailOptions{Link: link, Layout: layout, Renotify: renotify, Now: now})
	if len(mails) == 0 {
		return outgoingEmail{Subject: subjectWithPrefix(layout.SubjectPrefix, "(nenhum e-mail com estas opções)"),
			Body: "Nenhum e-mail seria enviado para os alertas de exemplo.\n"}
	}
	first := mails[0]
	if len(mails) > 1 {
		first.Body += fmt.Sprintf("\n-- Pré-visualização: com este layout seriam enviados %d e-mails (um por alerta); este é o primeiro. --\n", len(mails))
	}
	return first
}
