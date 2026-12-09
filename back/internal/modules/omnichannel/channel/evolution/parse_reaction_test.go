package evolution

import (
	"context"
	"net/http"
	"testing"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

func parseOne(t *testing.T, body string) channel.Event {
	t.Helper()
	events, err := New("", "").ParseWebhook(context.Background(), http.Header{}, []byte(body))
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("esperava 1 evento, veio %d: %+v", len(events), events)
	}
	return events[0]
}

func TestParseReactionFromContact(t *testing.T) {
	ev := parseOne(t, `{"event":"messages.upsert","instance":"main","data":{
		"key":{"remoteJid":"5511999999999@s.whatsapp.net","fromMe":false,"id":"react-1"},
		"messageTimestamp":1710000000,
		"message":{"reactionMessage":{"key":{"id":"target-1","remoteJid":"5511999999999@s.whatsapp.net","fromMe":true},"text":"👍"}}}}`)

	if ev.Kind != channel.EventMessageReaction || ev.Reaction == nil || ev.Message != nil {
		t.Fatalf("reacao deve ser evento proprio, sem mensagem: %+v", ev)
	}
	r := ev.Reaction
	if r.TargetExternalMessageID != "target-1" || r.Emoji != "👍" || r.FromMe {
		t.Fatalf("reacao incorreta: %+v", r)
	}
	if r.ActorExternalID != "5511999999999@s.whatsapp.net" {
		t.Fatalf("ator incorreto: %q", r.ActorExternalID)
	}
	if ev.ExternalEventID != "main:react:react-1" {
		t.Fatalf("chave de dedupe incorreta: %q", ev.ExternalEventID)
	}
}

func TestParseReactionInGroupUsesParticipant(t *testing.T) {
	ev := parseOne(t, `{"event":"messages.upsert","instance":"main","data":{
		"key":{"remoteJid":"120363@g.us","fromMe":false,"id":"react-2","participant":"5511888888888@s.whatsapp.net"},
		"message":{"reactionMessage":{"key":{"id":"target-2"},"text":"❤️"}}}}`)

	if ev.Reaction == nil || ev.Reaction.ActorExternalID != "5511888888888@s.whatsapp.net" {
		t.Fatalf("em grupo o ator e o participante: %+v", ev.Reaction)
	}
	if ev.Reaction.ContactExternalID != "120363@g.us" {
		t.Fatalf("conversa incorreta: %q", ev.Reaction.ContactExternalID)
	}
}

func TestParseReactionRemovalHasEmptyEmoji(t *testing.T) {
	ev := parseOne(t, `{"event":"messages.upsert","instance":"main","data":{
		"key":{"remoteJid":"5511999999999@s.whatsapp.net","fromMe":false,"id":"react-3"},
		"message":{"reactionMessage":{"key":{"id":"target-3"},"text":""}}}}`)

	if ev.Reaction == nil || ev.Reaction.Emoji != "" || ev.Reaction.TargetExternalMessageID != "target-3" {
		t.Fatalf("remocao deve manter o alvo e emoji vazio: %+v", ev.Reaction)
	}
}

func TestParseReactionFromMeHasNoActor(t *testing.T) {
	ev := parseOne(t, `{"event":"messages.upsert","instance":"main","data":{
		"key":{"remoteJid":"5511999999999@s.whatsapp.net","fromMe":true,"id":"react-4"},
		"message":{"reactionMessage":{"key":{"id":"target-4"},"text":"🙏"}}}}`)

	if ev.Reaction == nil || !ev.Reaction.FromMe || ev.Reaction.ActorExternalID != "" {
		t.Fatalf("reacao propria nao tem ator externo: %+v", ev.Reaction)
	}
}

func TestParseReactionWithoutTargetIsIgnored(t *testing.T) {
	ev := parseOne(t, `{"event":"messages.upsert","instance":"main","data":{
		"key":{"remoteJid":"5511999999999@s.whatsapp.net","fromMe":false,"id":"react-5"},
		"message":{"reactionMessage":{"key":{},"text":"👍"}}}}`)

	if ev.Kind != channel.EventIgnored {
		t.Fatalf("reacao sem alvo deve ser ignorada: %+v", ev)
	}
}

func TestTextMessageStillParsesNormally(t *testing.T) {
	ev := parseOne(t, `{"event":"messages.upsert","instance":"main","data":{
		"key":{"remoteJid":"5511999999999@s.whatsapp.net","fromMe":false,"id":"msg-1"},
		"message":{"conversation":"oi"}}}`)

	if ev.Kind != channel.EventMessageReceived || ev.Message == nil || ev.Message.Content != "oi" {
		t.Fatalf("mensagem comum nao pode ser afetada: %+v", ev)
	}
}
