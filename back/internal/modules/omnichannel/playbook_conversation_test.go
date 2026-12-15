package omnichannel

import (
	"strings"
	"testing"
	"time"
)

// Conversa de teste "Sr Pinto" (2026-12-15): nome em toda resposta, textao e foto so quando
// o cliente insistiu. Estes testes garantem as regras do livro no codigo.

func TestStripVocative(t *testing.T) {
	tokens := nameTokens("Matheus Pinto")
	cases := map[string]string{
		"Sr Pinto, no nosso Instagram as customs sao a Meteor": "No nosso Instagram as customs sao a Meteor",
		"Tranquilo, Sr Pinto. Pra eu te apontar a certa":       "Tranquilo. Pra eu te apontar a certa",
		"Boa, Matheus!":                   "Boa!",
		"Obrigado, Matheus, ja te mando":  "Obrigado, ja te mando",
		"Tudo certo, sr. pinto?":          "Tudo certo?",
		"Valeu Matheus.":                  "Valeu.",
		"Vou separar a moto pro Matheus.": "Vou separar a moto pro Matheus.",
		"Sem nome aqui, tudo certo.":      "Sem nome aqui, tudo certo.",
	}
	for in, want := range cases {
		if got := stripVocative(in, tokens); got != want {
			t.Fatalf("stripVocative(%q) = %q, quer %q", in, got, want)
		}
	}
}

func TestApplyNameUse(t *testing.T) {
	cfg := PlaybookConfig{NameUse: nameUseRare}
	history := []SimMessage{{Role: "agent", Text: "Prazer, Sr Pinto."}, {Role: "client", Text: "quero uma custom"}}
	got := applyNameUse([]string{"Sr Pinto, temos a Meteor."}, cfg, "Matheus Pinto", history)
	if strings.Contains(got[0], "Pinto") {
		t.Fatalf("raramente: nome usado ha pouco deve sair: %q", got)
	}
	fresh := []SimMessage{{Role: "client", Text: "oi"}}
	got = applyNameUse([]string{"Boa, Matheus.", "Matheus, temos a Meteor."}, cfg, "Matheus", fresh)
	if got[0] != "Boa, Matheus." || strings.Contains(got[1], "Matheus") {
		t.Fatalf("raramente: uma vez so na resposta: %q", got)
	}
	got = applyNameUse([]string{"Boa, Matheus."}, PlaybookConfig{NameUse: nameUseNever}, "Matheus", fresh)
	if got[0] != "Boa." {
		t.Fatalf("nunca: nome sai sempre: %q", got)
	}
	got = applyNameUse([]string{"Boa, Matheus."}, PlaybookConfig{NameUse: nameUseFree}, "Matheus", history)
	if got[0] != "Boa, Matheus." {
		t.Fatalf("livre: nao mexe: %q", got)
	}
}

func TestEnforceLength(t *testing.T) {
	long := "Temos duas customs. A Meteor 350 e mais leve e boa pra cidade. A Super Meteor 650 tem mais forca pra estrada e viagem longa."
	got := enforceLength([]string{long, "Qual combina mais?", "Outra coisa."}, 2, 80)
	if len(got) != 2 {
		t.Fatalf("no maximo 2 mensagens: %q", got)
	}
	for _, msg := range got {
		if len([]rune(msg)) > 80 {
			t.Fatalf("mensagem passou do limite: %q", msg)
		}
	}
	if got[0] != "Temos duas customs. A Meteor 350 e mais leve e boa pra cidade." {
		t.Fatalf("corta em frase inteira: %q", got[0])
	}
	if one := enforceLength([]string{"Oi.", "Tudo bem?"}, 1, 80); len(one) != 1 || one[0] != "Oi. Tudo bem?" {
		t.Fatalf("sobra que cabe junta na ultima: %q", one)
	}
	if maxMsgs, _ := messageLimits(PlaybookConfig{Length: PlaybookLength{MaxMessages: 3}}, true); maxMsgs != 1 {
		t.Fatalf("retomada e sempre uma mensagem")
	}
}

func TestAutoPhoto(t *testing.T) {
	media := map[string][]CatalogMediaRef{
		"re-meteor-350":       {{ID: "m1", ItemID: "re-meteor-350", Kind: catalogMediaImage}},
		"re-super-meteor-650": {{ID: "m2", ItemID: "re-super-meteor-650", Kind: catalogMediaImage}},
	}
	call := playbookBrainCall{Itens: []string{"re-meteor-350", "re-super-meteor-650"}}
	got := resolveAttachments(autoPhotoCalls(PlaybookConfig{}, call, media, nil), media, nil, 2)
	if len(got) != 2 {
		t.Fatalf("produtos citados levam foto: %+v", got)
	}
	if again := autoPhotoCalls(PlaybookConfig{}, call, media, []string{"m1", "m2"}); len(again) != 0 {
		t.Fatalf("foto ja mandada nao volta: %+v", again)
	}
	if off := autoPhotoCalls(PlaybookConfig{PhotoMode: photoModeOnRequest}, call, media, nil); len(off) != 0 {
		t.Fatalf("quando_pedir: so o que a IA pediu: %+v", off)
	}
}

func TestRepeatedQuestion(t *testing.T) {
	history := []SimMessage{
		{Role: "agent", Text: "Boa, entendi. Essa almofadinha fica atras do banco, presa num ferro, ou e parte do proprio banco?"},
		{Role: "client", Text: "[Áudio transcrito]: nao sei explicar"},
	}
	again := "Tranquilo, isso eu te ajudo. Na foto, atras do banco tem uma haste de ferro subindo com uma almofadinha, ou é só o banco terminando nela?"
	if repeatedQuestionProblem(again, history) == "" {
		t.Fatalf("mesma pergunta reformulada deve voltar para a IA")
	}
	if p := repeatedQuestionProblem("Das duas, qual te chamou mais atencao, a Meteor ou a Super Meteor?", history); p != "" {
		t.Fatalf("pergunta nova nao e repeticao: %s", p)
	}
}

func TestMediaFollowUpRemaining(t *testing.T) {
	now := time.Now()
	if got := mediaFollowUpRemaining(20, "IMAGE", "", now.Add(-5*time.Second), now); got < 14*time.Second || got > 15*time.Second {
		t.Fatalf("foto sem texto espera o resto: %v", got)
	}
	if mediaFollowUpRemaining(20, "IMAGE", "olha essa", now, now) != 0 {
		t.Fatalf("foto com legenda responde na hora")
	}
	if mediaFollowUpRemaining(20, "AUDIO", "", now, now) != 0 || mediaFollowUpRemaining(0, "IMAGE", "", now, now) != 0 {
		t.Fatalf("audio e espera desligada respondem na hora")
	}
}

func TestMaxAttachmentsFromBook(t *testing.T) {
	media := map[string][]CatalogMediaRef{}
	call := playbookBrainCall{}
	for _, id := range []string{"a", "b", "c", "d"} {
		media[id] = []CatalogMediaRef{{ID: "m-" + id, ItemID: id, Kind: catalogMediaImage}}
		call.Itens = append(call.Itens, id)
	}
	cfg := PlaybookConfig{MaxAttachments: 4}
	if got := resolveAttachments(autoPhotoCalls(cfg, call, media, nil), media, nil, maxAttachments(cfg)); len(got) != 4 {
		t.Fatalf("livro com 4 anexos manda as 4 fotos: %d", len(got))
	}
	if maxAttachments(PlaybookConfig{}) != playbookMaxAttach || maxAttachments(PlaybookConfig{MaxAttachments: 50}) != playbookMaxAttach {
		t.Fatalf("vazio ou fora da faixa usa o padrao")
	}
}
