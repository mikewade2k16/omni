// Package emailview monta os e-mails de aviso do Omni (observabilidade e finance) em
// HTML compatível com clientes de e-mail (tabelas e estilo inline, largura de
// celular) e na versão em texto simples. Quem decide o conteúdo é o chamador; aqui
// só há layout. Todo texto passa por html/template (escapado).
package emailview

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"strings"
)

// Tone é a cor do aviso: faixa do topo, selo e destaques.
type Tone string

const (
	ToneUrgent    Tone = "urgent"
	ToneRecurring Tone = "recurring"
	ToneInfo      Tone = "info"
	ToneOK        Tone = "ok"
	ToneNeutral   Tone = "neutral"
)

type palette struct{ Bar, BadgeBg, BadgeFg, SoftBg, SoftBorder string }

var palettes = map[Tone]palette{
	ToneUrgent:    {Bar: "#C62828", BadgeBg: "#FDECEC", BadgeFg: "#A61B1B", SoftBg: "#FDF3F3", SoftBorder: "#F2C9C9"},
	ToneRecurring: {Bar: "#D97706", BadgeBg: "#FEF3E2", BadgeFg: "#8A4B08", SoftBg: "#FFF8EC", SoftBorder: "#F3D9B1"},
	ToneInfo:      {Bar: "#1D4ED8", BadgeBg: "#E8EEFC", BadgeFg: "#1E3A8A", SoftBg: "#F0F4FE", SoftBorder: "#C9D6F7"},
	ToneOK:        {Bar: "#1F7A4D", BadgeBg: "#E7F4EC", BadgeFg: "#17603C", SoftBg: "#F1F8F4", SoftBorder: "#C4E3D0"},
	ToneNeutral:   {Bar: "#5B6470", BadgeBg: "#EEF0F3", BadgeFg: "#3D4550", SoftBg: "#F7F8FA", SoftBorder: "#E6E8EC"},
}

func paletteOf(t Tone) palette {
	if p, ok := palettes[t]; ok {
		return p
	}
	return palettes[ToneNeutral]
}

// Link é um botão ou link.
type Link struct {
	Label string
	URL   string
}

// Row é uma linha "rótulo .... valor".
type Row struct {
	Label  string
	Value  string
	Strong bool
}

// Stat é um número de destaque (ex.: "8 urgentes").
type Stat struct {
	Value string
	Label string
	Tone  Tone
}

// Bar é uma barra do gráfico simples (ex.: vezes por dia).
type Bar struct {
	Label     string
	Value     int
	Highlight bool
}

// Card é um item destacado em lista (título, valor à direita e texto).
type Card struct {
	Title string
	Value string
	Text  string
	Tone  Tone
}

// Block é uma seção do corpo. Só os campos do tipo usado são lidos.
type Block struct {
	Heading string
	Text    string   // parágrafo
	Box     bool     // Text dentro de caixa cinza
	Steps   []string // passos numerados
	Rows    []Row
	Stats   []Stat
	Bars    []Bar
	Cards   []Card
}

// Message é o e-mail inteiro.
type Message struct {
	Preheader      string // texto que aparece ao lado do assunto na caixa de entrada
	Brand          string
	Tone           Tone
	Badge          string
	Eyebrow        string
	Title          string
	Intro          string
	Blocks         []Block
	Primary        *Link
	Secondary      *Link
	Note           string
	TechnicalLabel string
	Technical      []string
	Footer         string
	FooterLink     *Link
}

//go:embed layout.html
var files embed.FS

var layout = template.Must(template.New("layout.html").Funcs(template.FuncMap{
	"tone": paletteOf,
	"inc":  func(i int) int { return i + 1 },
	"pct":  func(n int) string { return fmt.Sprintf("%d%%", 100/max(n, 1)) },
}).ParseFS(files, "layout.html"))

const maxBarHeight = 96

type barView struct {
	Bar
	Height int
}

type blockView struct {
	Block
	BarViews []barView
}

type view struct {
	Message
	P          palette
	BlockViews []blockView
}

func barViews(bars []Bar) []barView {
	peak := 0
	for _, bar := range bars {
		peak = max(peak, bar.Value)
	}
	out := make([]barView, 0, len(bars))
	for _, bar := range bars {
		height := 3
		if peak > 0 && bar.Value > 0 {
			height = max(6, bar.Value*maxBarHeight/peak)
		}
		out = append(out, barView{Bar: bar, Height: height})
	}
	return out
}

// Money formata reais: 1234.5 -> "R$ 1.234,50".
func Money(value float64) string {
	cents := int64(value*100 + 0.5)
	digits := fmt.Sprintf("%d", cents/100)
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("R$ %s,%02d", b.String(), cents%100)
}

// HTML devolve o documento HTML do e-mail.
func HTML(m Message) (string, error) {
	v := view{Message: m, P: paletteOf(m.Tone)}
	if v.Brand == "" {
		v.Brand = "Omni"
	}
	for _, block := range m.Blocks {
		v.BlockViews = append(v.BlockViews, blockView{Block: block, BarViews: barViews(block.Bars)})
	}
	var buf bytes.Buffer
	if err := layout.Execute(&buf, v); err != nil {
		return "", fmt.Errorf("emailview: %w", err)
	}
	return buf.String(), nil
}

// Text devolve a versão em texto simples (clientes sem HTML e prévia).
func Text(m Message) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	if m.Badge != "" {
		line("%s", strings.ToUpper(m.Badge))
	}
	if m.Eyebrow != "" {
		line("%s", m.Eyebrow)
	}
	line("%s", m.Title)
	if m.Intro != "" {
		line("\n%s", m.Intro)
	}
	for _, block := range m.Blocks {
		b.WriteString("\n")
		if block.Heading != "" {
			line("%s", strings.ToUpper(block.Heading))
		}
		if block.Text != "" {
			line("%s", block.Text)
		}
		for i, step := range block.Steps {
			line("%d. %s", i+1, step)
		}
		for _, stat := range block.Stats {
			line("- %s %s", stat.Value, stat.Label)
		}
		for _, row := range block.Rows {
			line("- %s: %s", row.Label, row.Value)
		}
		for _, bar := range block.Bars {
			line("- %s: %d", bar.Label, bar.Value)
		}
		for _, card := range block.Cards {
			title := card.Title
			if card.Value != "" {
				title += " (" + card.Value + ")"
			}
			line("- %s", title)
			if card.Text != "" {
				line("  %s", card.Text)
			}
		}
	}
	for _, link := range []*Link{m.Primary, m.Secondary} {
		if link != nil && link.URL != "" {
			line("\n%s: %s", link.Label, link.URL)
		}
	}
	if m.Note != "" {
		line("\n%s", m.Note)
	}
	if len(m.Technical) > 0 {
		label := m.TechnicalLabel
		if label == "" {
			label = "Para quem for investigar"
		}
		line("\n%s:", label)
		for _, item := range m.Technical {
			line("  %s", item)
		}
	}
	if m.Footer != "" {
		line("\n--\n%s", m.Footer)
	}
	if m.FooterLink != nil && m.FooterLink.URL != "" {
		line("%s: %s", m.FooterLink.Label, m.FooterLink.URL)
	}
	return b.String()
}
