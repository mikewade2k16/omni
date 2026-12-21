package emailview

import (
	"strings"
	"testing"
)

func sample() Message {
	return Message{
		Preheader: "Desde 13:13.",
		Tone:      ToneUrgent,
		Badge:     "Urgente",
		Title:     "O site do Omni não está abrindo <script>",
		Intro:     "Começou às 13:13.",
		Blocks: []Block{
			{Heading: "O que isso afeta", Text: "Painel e inbox.", Box: true},
			{Heading: "O que fazer agora", Steps: []string{"Abra o painel.", "Reinicie."}},
			{Stats: []Stat{{Value: "8", Label: "urgentes", Tone: ToneUrgent}, {Value: "3", Label: "se repetem", Tone: ToneRecurring}}},
			{Rows: []Row{{Label: "Vence", Value: "24/12", Strong: true}}},
			{Bars: []Bar{{Label: "09", Value: 22, Highlight: true}, {Label: "10", Value: 0}}},
			{Cards: []Card{{Title: "WhatsApp cai", Value: "17×", Text: "Ainda fora.", Tone: ToneRecurring}}},
		},
		Primary:   &Link{Label: "Abrir no painel", URL: "https://omni.example/manage/observabilidade"},
		Technical: []string{"container_down · omni-web-1"},
		Footer:    "Monitoramento do Omni.",
	}
}

func TestHTMLRendersAndEscapes(t *testing.T) {
	out, err := HTML(sample())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<script>") {
		t.Fatal("texto do chamador sem escape")
	}
	if strings.Contains(out, "ZgotmplZ") {
		t.Fatal("valor rejeitado pelo html/template (cor ou url)")
	}
	for _, want := range []string{"#C62828", "Abrir no painel", "https://omni.example/manage/observabilidade", "O que fazer agora", "17×", "height:96px", "Desde 13:13."} {
		if !strings.Contains(out, want) {
			t.Errorf("html sem %q", want)
		}
	}
}

func TestHTMLRejectsScriptURL(t *testing.T) {
	m := sample()
	m.Primary = &Link{Label: "x", URL: "javascript:alert(1)"}
	out, err := HTML(m)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "javascript:alert") {
		t.Fatal("url javascript: passou")
	}
}

func TestText(t *testing.T) {
	text := Text(sample())
	for _, want := range []string{"URGENTE", "O QUE FAZER AGORA", "1. Abra o painel.", "- Vence: 24/12", "Abrir no painel: https://omni.example", "Para quem for investigar:", "- WhatsApp cai (17×)"} {
		if !strings.Contains(text, want) {
			t.Errorf("texto sem %q:\n%s", want, text)
		}
	}
}

func TestMoney(t *testing.T) {
	if Money(1234.5) != "R$ 1.234,50" || Money(0) != "R$ 0,00" || Money(99.999) != "R$ 100,00" || Money(1000000) != "R$ 1.000.000,00" {
		t.Errorf("money: %s %s %s %s", Money(1234.5), Money(0), Money(99.999), Money(1000000))
	}
}
