package mailer

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestConfigured(t *testing.T) {
	cases := map[string]struct {
		config Config
		want   bool
	}{
		"sem host":          {Config{FromEmail: "a@b.com"}, false},
		"sem remetente":     {Config{Host: "smtp"}, false},
		"ok":                {Config{Host: "smtp", FromEmail: "a@b.com"}, true},
		"usuario sem senha": {Config{Host: "smtp", FromEmail: "a@b.com", Username: "u"}, false},
		"tls invalido":      {Config{Host: "smtp", FromEmail: "a@b.com", TLSMode: "xyz"}, false},
	}
	for name, tc := range cases {
		if got := New(tc.config).Configured(); got != tc.want {
			t.Errorf("%s: got %v want %v", name, got, tc.want)
		}
	}
	var nilMailer *Mailer
	if nilMailer.Configured() {
		t.Error("nil mailer deve ser nao configurado")
	}
}

func TestSendNotConfigured(t *testing.T) {
	err := New(Config{}).Send(context.Background(), []string{"a@b.com"}, "x", "y")
	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("esperava ErrNotConfigured, veio %v", err)
	}
}

func TestBuildMessageBlocksHeaderInjection(t *testing.T) {
	m := New(Config{Host: "smtp", FromEmail: "from@x.com", FromName: "Omni"})
	msg := m.buildMessage([]string{"to@x.com"}, "Alerta\r\nBcc: evil@x.com", "linha1\nlinha2")
	head, body, _ := strings.Cut(msg, "\r\n\r\n")
	if strings.Contains(head, "\r\nBcc:") {
		t.Fatalf("injecao de cabecalho: %q", head)
	}
	if !strings.Contains(body, "linha1\r\nlinha2") {
		t.Fatalf("corpo sem CRLF: %q", body)
	}
}

func TestCleanRecipients(t *testing.T) {
	got := cleanRecipients([]string{" a@b.com ", "invalido", "Nome <c@d.com>"})
	if len(got) != 2 || got[0] != "a@b.com" || got[1] != "c@d.com" {
		t.Fatalf("got %v", got)
	}
}

func TestBuildAlternativeHasBothParts(t *testing.T) {
	m := New(Config{Host: "smtp", FromEmail: "from@x.com", FromName: "Omni"})
	longLine := strings.Repeat("<td style=\"padding:0\">x</td>", 80)
	msg, err := m.buildAlternative([]string{"to@x.com"}, "Assunto\r\nBcc: evil@x.com", "texto simples", "<p>Olá</p>"+longLine)
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(msg, "\r\n\r\n")
	if strings.Contains(head, "\r\nBcc:") {
		t.Fatalf("injecao de cabecalho: %q", head)
	}
	for _, want := range []string{"multipart/alternative", "Content-Type: text/plain; charset=UTF-8", "Content-Type: text/html; charset=UTF-8", "quoted-printable", "texto simples"} {
		if !strings.Contains(msg, want) {
			t.Errorf("mensagem sem %q", want)
		}
	}
	if strings.Index(msg, "text/plain") > strings.Index(msg, "text/html") {
		t.Error("texto deve vir antes do HTML")
	}
	for _, line := range strings.Split(msg, "\r\n") {
		if len(line) > 998 {
			t.Fatalf("linha com %d bytes", len(line))
		}
	}
}
