package observability

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/emailview"
)

const (
	weeklyMaxAttention = 5
	weeklyMaxUrgent    = 6
	weeklyMaxSelfFixed = 6
)

// UpcomingBill é uma conta fixa do Finance que vence na semana (porta FinanceBills).
type UpcomingBill struct {
	Name    string
	DueDate time.Time
	Amount  float64
	Paid    bool
}

var weekdayShort = []string{"dom", "seg", "ter", "qua", "qui", "sex", "sáb"}

// weeklyBuckets separa os problemas da semana no que pede ação e no que só é registro.
type weeklyBuckets struct {
	Attention, Urgent, SelfFixed []recurringGroup
	UrgentCount, SelfFixedCount  int
}

func classifyWeek(groups []recurringGroup, cfg RecurringSettings) weeklyBuckets {
	var out weeklyBuckets
	for _, group := range groups {
		switch {
		case group.recurring(cfg) || (group.OpenNow && isUrgent(group.Severity)):
			out.Attention = append(out.Attention, group)
		case isUrgent(group.Severity):
			out.Urgent = append(out.Urgent, group)
		default:
			out.SelfFixed = append(out.SelfFixed, group)
			out.SelfFixedCount += group.Week
		}
		if isUrgent(group.Severity) {
			out.UrgentCount += group.Week
		}
	}
	return out
}

func times(n int) string {
	if n == 1 {
		return "1 vez"
	}
	return fmt.Sprintf("%d vezes", n)
}

// buildWeeklyReport monta o resumo semanal (assunto, texto e HTML). Função pura.
func buildWeeklyReport(data weeklyData, prefix, link string, loc *time.Location, cfg RecurringSettings) outgoingEmail {
	return renderEmail(prefix, composeWeeklyEmail(data, link, loc, cfg))
}

func composeWeeklyEmail(data weeklyData, link string, loc *time.Location, cfg RecurringSettings) composedEmail {
	day := func(at time.Time) string { return at.In(loc).Format("02/01") }
	period := fmt.Sprintf("%s a %s", day(data.From), day(data.To.Add(-time.Second)))
	week := classifyWeek(data.Groups, cfg)

	title, subject := "Semana tranquila no Omni", "Sua semana no Omni: tudo certo"
	if n := len(week.Attention); n > 0 {
		title = fmt.Sprintf("Semana com %s", plural(n, "ponto que pede atenção", "pontos que pedem atenção"))
		subject = "Sua semana no Omni: " + plural(n, "ponto pede atenção", "pontos pedem atenção")
	}
	intro := "Nenhum problema se repetiu e nada está aberto agora."
	if len(week.Attention) > 0 {
		intro = "Primeiro o que pede ação, depois o que só merece registro."
	}
	var openNow, pending int
	for _, group := range data.Groups {
		if group.OpenNow {
			openNow++
		}
	}
	for _, bill := range data.Bills {
		if !bill.Paid {
			pending++
		}
	}
	preheader := []string{period}
	if openNow > 0 {
		preheader = append(preheader, plural(openNow, "aviso ainda aberto", "avisos ainda abertos"))
	}
	if pending > 0 {
		preheader = append(preheader, plural(pending, "conta vence esta semana", "contas vencem esta semana"))
	}

	m := emailview.Message{
		Preheader: strings.Join(preheader, " · "),
		Tone:      emailview.ToneInfo,
		Eyebrow:   "Resumo da semana · " + period,
		Title:     title,
		Intro:     intro,
		Blocks: []emailview.Block{{Stats: []emailview.Stat{
			{Value: fmt.Sprint(week.UrgentCount), Label: "urgentes", Tone: emailview.ToneUrgent},
			{Value: fmt.Sprint(len(week.Attention)), Label: "pedem atenção", Tone: emailview.ToneRecurring},
			{Value: fmt.Sprint(week.SelfFixedCount), Label: "resolvidos sozinhos", Tone: emailview.ToneOK},
		}}},
		Footer: "Resumo semanal do monitoramento do Omni.",
	}
	m.Blocks = append(m.Blocks, attentionBlock(week.Attention, cfg)...)
	m.Blocks = append(m.Blocks, urgentBlock(week.Urgent)...)
	m.Blocks = append(m.Blocks, selfFixedBlocks(week.SelfFixed)...)
	m.Blocks = append(m.Blocks, billsBlock(data.Bills, loc)...)
	m.Blocks = append(m.Blocks, technicalBlock(data, loc))
	if link != "" {
		m.Primary = &emailview.Link{Label: "Ver a semana no painel", URL: link}
		m.FooterLink = &emailview.Link{Label: "Ajustar avisos", URL: link}
	}
	return composedEmail{Subject: subject + " (" + period + ")", Message: m}
}

func attentionBlock(groups []recurringGroup, cfg RecurringSettings) []emailview.Block {
	if len(groups) == 0 {
		return nil
	}
	cards := make([]emailview.Card, 0, weeklyMaxAttention)
	for _, group := range groups[:min(len(groups), weeklyMaxAttention)] {
		text := describeAlert(group.alertRow())
		detail := fmt.Sprintf("Cada vez durou em média %s.", humanDuration(group.AvgDuration))
		if group.OpenNow {
			detail = "Ainda acontecendo agora. " + text.Impact
		}
		tone := emailview.ToneRecurring
		if group.OpenNow && isUrgent(group.Severity) && !group.recurring(cfg) {
			tone = emailview.ToneUrgent
		}
		cards = append(cards, emailview.Card{Title: text.Headline, Value: fmt.Sprintf("%d×", group.Week), Text: strings.TrimSpace(detail), Tone: tone})
	}
	return []emailview.Block{{Heading: "Pedem atenção", Cards: cards}}
}

func urgentBlock(groups []recurringGroup) []emailview.Block {
	if len(groups) == 0 {
		return nil
	}
	rows := make([]emailview.Row, 0, weeklyMaxUrgent)
	for _, group := range groups[:min(len(groups), weeklyMaxUrgent)] {
		rows = append(rows, emailview.Row{Label: describeAlert(group.alertRow()).Headline,
			Value: times(group.Week) + " · " + humanDuration(group.AvgDuration)})
	}
	return []emailview.Block{{Heading: "Urgentes da semana (já resolvidos)", Rows: rows}}
}

func selfFixedBlocks(groups []recurringGroup) []emailview.Block {
	if len(groups) == 0 {
		return nil
	}
	rows := make([]emailview.Row, 0, weeklyMaxSelfFixed+1)
	shown := groups[:min(len(groups), weeklyMaxSelfFixed)]
	for _, group := range shown {
		rows = append(rows, emailview.Row{Label: describeAlert(group.alertRow()).Headline, Value: fmt.Sprintf("%d×", group.Week)})
	}
	if rest := groups[len(shown):]; len(rest) > 0 {
		total := 0
		for _, group := range rest {
			total += group.Week
		}
		rows = append(rows, emailview.Row{Label: "Outros " + plural(len(rest), "problema", "problemas"), Value: fmt.Sprintf("%d×", total)})
	}
	return []emailview.Block{
		{Heading: "Resolveram sozinhos", Text: "Só para registro, ninguém precisa agir."},
		{Rows: rows},
	}
}

func billsBlock(bills []UpcomingBill, loc *time.Location) []emailview.Block {
	if len(bills) == 0 {
		return nil
	}
	sorted := append([]UpcomingBill{}, bills...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].DueDate.Before(sorted[j].DueDate) })
	rows := make([]emailview.Row, 0, len(sorted))
	for _, bill := range sorted {
		due := bill.DueDate.In(loc)
		value := emailview.Money(bill.Amount)
		if bill.Paid {
			value = "paga"
		}
		rows = append(rows, emailview.Row{Label: fmt.Sprintf("%s · vence %s, %s", bill.Name, weekdayShort[due.Weekday()], due.Format("02/01")), Value: value, Strong: !bill.Paid})
	}
	return []emailview.Block{{Heading: "Contas desta semana", Rows: rows, Box: true}}
}

// technicalBlock mantém os números técnicos do relatório antigo, no fim.
func technicalBlock(data weeklyData, loc *time.Location) emailview.Block {
	var rows []emailview.Row
	if data.Cur.Calls == 0 && data.Cur.LiveTotal == 0 {
		rows = append(rows, emailview.Row{Label: "Requisições", Value: "sem dados na semana"})
	} else {
		rows = append(rows,
			emailview.Row{Label: "Tempo de resposta (p95)", Value: fmt.Sprintf("%.0f ms (%s)", data.Cur.P95Ms, pctChange(data.Cur.P95Ms, data.Prev.P95Ms))},
			emailview.Row{Label: "Erros 5xx", Value: formatRate(data.Cur.Live5xx, data.Cur.LiveTotal)},
			emailview.Row{Label: "Chamadas", Value: fmt.Sprintf("%d (antes: %d)", data.Cur.Calls, data.Prev.Calls)},
		)
	}
	for _, item := range data.Worse {
		rows = append(rows, emailview.Row{Label: "Piorou: " + item.Route, Value: fmt.Sprintf("%.0f → %.0f ms", item.PrevP95, item.CurP95)})
	}
	for _, item := range data.Better {
		rows = append(rows, emailview.Row{Label: "Melhorou: " + item.Route, Value: fmt.Sprintf("%.0f → %.0f ms", item.PrevP95, item.CurP95)})
	}
	rows = append(rows,
		emailview.Row{Label: "Alertas abertos na semana", Value: fmt.Sprintf("%d (%s)", sumCounts(data.AlertsOpened), severityCounts(data.AlertsOpened))},
		emailview.Row{Label: "Achados de segurança abertos", Value: fmt.Sprintf("%d, %d com prazo vencido", sumCounts(data.FindingsOpen), data.FindingsOverdue)},
	)
	if data.Deploys.Count == 0 {
		rows = append(rows, emailview.Row{Label: "Deploys", Value: "nenhum na semana"})
	} else {
		rows = append(rows, emailview.Row{Label: "Deploys", Value: fmt.Sprintf("%d, %d com falha, mediana %s", data.Deploys.Count, data.Deploys.Failed, formatDeployDuration(data.Deploys.MedianMs))})
	}
	rows = append(rows, runRow(data.Run, loc))
	return emailview.Block{Heading: "Parte técnica", Rows: rows}
}

func runRow(run *runNotes, loc *time.Location) emailview.Row {
	if run == nil {
		return emailview.Row{Label: "Última execução do runner", Value: "nenhuma completa"}
	}
	if len(run.Scores) == 0 {
		return emailview.Row{Label: "Runner " + run.At.In(loc).Format("02/01 15:04"), Value: "sem notas"}
	}
	var sum float64
	lowest := run.Scores[0]
	for _, item := range run.Scores {
		sum += item.Score
		if item.Score < lowest.Score {
			lowest = item
		}
	}
	return emailview.Row{Label: "Runner " + run.At.In(loc).Format("02/01 15:04"),
		Value: fmt.Sprintf("nota média %.0f (menor: %s %.0f)", sum/float64(len(run.Scores)), lowest.Module, lowest.Score)}
}
