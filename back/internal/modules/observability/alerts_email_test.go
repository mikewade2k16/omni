package observability

import (
	"strings"
	"testing"
	"time"
)

func sampleLayoutItems() []notifyItem { return sampleItems(t0) }

func opts(layout EmailSettings, link string) emailOptions {
	return emailOptions{Link: link, Layout: layout, Renotify: 2 * time.Hour, Now: t0}
}

func TestSingleUrgentEmailUsesPlainLanguage(t *testing.T) {
	item := sampleLayoutItems()[0] // container_down omni-web-1, aberto há 4 min
	mails := buildEmails([]notifyItem{item}, opts(defaultEmailSettings(), "https://app/x"))
	if len(mails) != 1 {
		t.Fatalf("e-mails: %d", len(mails))
	}
	m := mails[0]
	if m.Subject != "[Omni] Urgente: o site do Omni está fora do ar" {
		t.Errorf("assunto: %q", m.Subject)
	}
	for _, want := range []string{"URGENTE", "O site do Omni está fora do ar", "há 4 min", "O QUE ISSO AFETA", "Painel, inbox e cardápios",
		"1. Abra o painel", "se continuar assim por 2 h ou quando voltar ao normal", "Abrir no painel: https://app/x",
		"container_down · omni-web-1 · estado exited", "resumo semanal"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("texto sem %q:\n%s", want, m.Body)
		}
	}
	if !strings.Contains(m.HTML, "#C62828") || !strings.Contains(m.HTML, "O site do Omni está fora do ar") {
		t.Error("HTML sem a cor de urgente ou o título")
	}
}

func TestResolvedEmailSpeaksInThePast(t *testing.T) {
	item := sampleLayoutItems()[3]
	mails := buildEmails([]notifyItem{item}, opts(defaultEmailSettings(), ""))
	m := mails[0]
	if m.Subject != "[Omni] Voltou ao normal: a API do Omni voltou a funcionar" {
		t.Errorf("assunto: %q", m.Subject)
	}
	if !strings.Contains(m.Body, "durou 14 min") || strings.Contains(m.Body, "está fora do ar") || !strings.Contains(m.HTML, "#1F7A4D") {
		t.Errorf("resolvido:\n%s", m.Body)
	}
}

func TestGroupedEmailListsEachProblem(t *testing.T) {
	m := buildEmails(sampleLayoutItems(), opts(defaultEmailSettings(), "https://app/x"))[0]
	if m.Subject != "[Omni] Urgente: 3 problemas no Omni" {
		t.Errorf("assunto: %q", m.Subject)
	}
	for _, want := range []string{"3 problemas pedem atenção", "O site do Omni está fora do ar (Urgente)", "O disco do servidor está quase cheio (Piorou)",
		"O WhatsApp do inbox desconectou (Continua)", "VOLTARAM AO NORMAL", "A API do Omni voltou a funcionar: durou 14 min"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("texto sem %q:\n%s", want, m.Body)
		}
	}
}

func TestBuildEmailsLayoutOptions(t *testing.T) {
	layout := EmailSettings{SubjectPrefix: "[Loja]", Group: true, Sections: []string{sectionSummary}, IncludeResolved: false, Footer: "Equipe de plantão"}
	mails := buildEmails(sampleLayoutItems(), opts(layout, "https://app/x"))
	if len(mails) != 1 {
		t.Fatalf("e-mails: %d", len(mails))
	}
	m := mails[0]
	if !strings.HasPrefix(m.Subject, "[Loja] Urgente: 3 problemas") {
		t.Errorf("assunto: %q", m.Subject)
	}
	if strings.Contains(m.Body, "Abrir no painel") || strings.Contains(m.Body, "Para quem for investigar") || strings.Contains(m.Body, "VOLTARAM AO NORMAL") {
		t.Errorf("seções/resolvidos deveriam sair:\n%s", m.Body)
	}
	if !strings.Contains(m.Body, "Do mais grave") || !strings.Contains(m.Body, "Equipe de plantão") || strings.Contains(m.Body, "quando voltar ao normal") {
		t.Errorf("corpo:\n%s", m.Body)
	}

	layout.Sections = []string{sectionDetails, sectionLink}
	body := buildEmails(sampleLayoutItems(), opts(layout, "https://app/x"))[0].Body
	if strings.Contains(body, "Do mais grave") || !strings.Contains(body, "disk_low · / · 91% usado") || !strings.Contains(body, "Abrir no painel: https://app/x") {
		t.Errorf("detalhes e link:\n%s", body)
	}
}

func TestBuildEmailsUngrouped(t *testing.T) {
	layout := defaultEmailSettings()
	layout.Group = false
	mails := buildEmails(sampleLayoutItems(), opts(layout, ""))
	if len(mails) != 4 {
		t.Fatalf("um e-mail por alerta: %d", len(mails))
	}
	if !strings.HasPrefix(mails[1].Subject, "[Omni] Piorou: o disco") || !strings.HasPrefix(mails[2].Subject, "[Omni] Ainda sem solução: ") || !strings.HasPrefix(mails[3].Subject, "[Omni] Voltou ao normal: ") {
		t.Errorf("assuntos: %q / %q / %q", mails[1].Subject, mails[2].Subject, mails[3].Subject)
	}
	layout.IncludeResolved = false
	if mails = buildEmails(sampleLayoutItems(), opts(layout, "")); len(mails) != 3 {
		t.Errorf("sem resolvidos: %d", len(mails))
	}
	only := []notifyItem{{Alert: alertRow{Severity: sevLow, Title: "x", Detail: map[string]any{}}, Reason: reasonResolved}}
	layout.Group = true
	if mails = buildEmails(only, opts(layout, "")); len(mails) != 0 {
		t.Errorf("só resolvidos e includeResolved=false não envia nada")
	}
}

func TestPreviewEmail(t *testing.T) {
	layout := defaultEmailSettings()
	mail := previewEmail(layout, "https://app/x", time.Hour, t0)
	if mail.Subject == "" || mail.HTML == "" || !strings.Contains(mail.Body, "3 problemas pedem atenção") {
		t.Errorf("prévia: %+v", mail)
	}
	layout.Group = false
	if mail = previewEmail(layout, "", time.Hour, t0); !strings.Contains(mail.Body, "seriam enviados 4 e-mails") {
		t.Errorf("prévia sem agrupar deve avisar:\n%s", mail.Body)
	}
}

func TestDescribeAlertFallsBackToTitle(t *testing.T) {
	text := describeAlert(alertRow{Rule: "regra_nova", Title: "Algo novo"})
	if text.Headline != "Algo novo" || len(text.Steps) == 0 {
		t.Errorf("fallback: %+v", text)
	}
	slow := describeAlert(alertRow{Rule: "slow_route", Fingerprint: "slow_route:GET /uploads/", Detail: map[string]any{"p95Ms": 13321.0}})
	if slow.Headline != "Fotos e arquivos estão demorando para carregar" {
		t.Errorf("rota amigável: %q", slow.Headline)
	}
	if slow.Impact != "Leva até 13 s para carregar." {
		t.Errorf("impacto: %q", slow.Impact)
	}
}

func TestHumanDuration(t *testing.T) {
	cases := map[time.Duration]string{30 * time.Second: "menos de 1 min", 4 * time.Minute: "4 min", 2 * time.Hour: "2 h", 80 * time.Minute: "1 h 20 min", 72 * time.Hour: "3 dias"}
	for in, want := range cases {
		if got := humanDuration(in); got != want {
			t.Errorf("%v: %q", in, got)
		}
	}
}
