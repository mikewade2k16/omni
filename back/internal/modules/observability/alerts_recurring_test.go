package observability

import (
	"strings"
	"testing"
	"time"
)

func occurrencesAt(fp string, ago ...time.Duration) []occurrence {
	out := make([]occurrence, 0, len(ago))
	for _, d := range ago {
		end := t0.Add(-d).Add(7 * time.Minute)
		out = append(out, occurrence{Fingerprint: fp, Rule: "slow_route", Severity: sevMedium, Title: "Rota lenta",
			Detail: map[string]any{}, FirstSeen: t0.Add(-d), ResolvedAt: &end})
	}
	return out
}

func TestGroupOccurrencesCountsWindows(t *testing.T) {
	items := append(occurrencesAt("slow_route:GET /v1/omnichannel/conversations", time.Hour, 2*time.Hour, 3*time.Hour, 50*time.Hour),
		occurrencesAt("slow_route:GET /v1/feedback", 4*time.Hour)...)
	groups := groupOccurrences(items, t0)
	if len(groups) != 2 || groups[0].Week != 4 || groups[0].Day != 3 || groups[0].AvgDuration != 7*time.Minute {
		t.Fatalf("grupos: %+v", groups)
	}
	total := 0
	for _, value := range groups[0].Daily {
		total += value
	}
	if total != 4 || len(groups[0].DailyLabels) != 7 || groups[0].DailyLabels[6] != t0.In(brt).Format("02") {
		t.Errorf("colunas por dia: %v %v", groups[0].Daily, groups[0].DailyLabels)
	}
}

func TestDueRecurring(t *testing.T) {
	cfg := RecurringSettings{}
	groups := groupOccurrences(append(occurrencesAt("a", time.Hour, 2*time.Hour, 3*time.Hour), occurrencesAt("b", time.Hour, 30*time.Hour)...), t0)
	due := dueRecurring(groups, cfg, nil, nil)
	if len(due) != 1 || due[0].Fingerprint != "a" {
		t.Fatalf("3 em 24 h é recorrente; 2 não: %+v", due)
	}
	if got := dueRecurring(groups, cfg, map[string]time.Time{"a": t0.Add(-time.Hour)}, nil); len(got) != 0 {
		t.Errorf("já avisado na semana não repete: %+v", got)
	}
	if got := dueRecurring(groups, cfg, nil, map[string]bool{"a": true}); len(got) != 0 {
		t.Errorf("silenciado não avisa: %+v", got)
	}
	off := false
	if (RecurringSettings{Enabled: &off}).on() {
		t.Error("desligado")
	}
}

func TestRecurringEmail(t *testing.T) {
	groups := groupOccurrences(occurrencesAt("slow_route:GET /v1/omnichannel/conversations", time.Hour, 2*time.Hour, 3*time.Hour), t0)
	mail := renderEmail("[Omni]", composeRecurringEmail(groups[0], RecurringSettings{}, "https://app/x"))
	if mail.Subject != "[Omni] Se repete: a lista de conversas do inbox está demorando para carregar (3 vezes em 24 h)" {
		t.Errorf("assunto: %q", mail.Subject)
	}
	for _, want := range []string{"SE REPETE", "Aconteceu 3 vezes nas últimas 24 horas", "durou em média 7 min", "VEZES POR DIA", "QUEM SENTE", "no máximo 1 vez por semana"} {
		if !strings.Contains(mail.Body, want) {
			t.Errorf("sem %q:\n%s", want, mail.Body)
		}
	}
	if !strings.Contains(mail.HTML, "#D97706") {
		t.Error("HTML sem a cor de recorrente")
	}
}

func TestNotifyPolicy(t *testing.T) {
	p := notifyPolicy{MinSeverity: sevHigh, Chronic: map[string]bool{"collector_silent": true}}
	cases := []struct {
		name string
		item notifyItem
		want bool
	}{
		{"médio não vira e-mail", notifyItem{Alert: alertRow{Severity: sevMedium}, Reason: reasonOpened}, false},
		{"alto vira", notifyItem{Alert: alertRow{Severity: sevHigh}, Reason: reasonOpened}, true},
		{"resolvido avisado vira", notifyItem{Alert: alertRow{Severity: sevMedium}, Reason: reasonResolved}, true},
		{"crônico alto não vira", notifyItem{Alert: alertRow{Severity: sevHigh, Fingerprint: "collector_silent"}, Reason: reasonOpened}, false},
		{"crônico crítico vira", notifyItem{Alert: alertRow{Severity: sevCritical, Fingerprint: "collector_silent"}, Reason: reasonOpened}, true},
		{"crônico que piorou vira", notifyItem{Alert: alertRow{Severity: sevHigh, Fingerprint: "collector_silent"}, Reason: reasonEscalated}, true},
	}
	for _, tc := range cases {
		if got := p.allows(tc.item); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	if !(notifyPolicy{MinSeverity: sevMedium}).allows(notifyItem{Alert: alertRow{Severity: sevMedium}, Reason: reasonOpened}) {
		t.Error("minSeverity medium deixa médio passar")
	}
}
