package meta_whatsapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

func cloudCred(extra map[string]string) channel.Credentials {
	cfg := map[string]string{"graphVersion": "v24.0", "phoneNumberId": "123", "wabaId": "999"}
	for k, v := range extra {
		cfg[k] = v
	}
	return channel.Credentials{Token: `{"accessToken":"tok","appSecret":"sec","verifyToken":"ver"}`, Config: cfg}
}

func TestParseCanonicalJIDAndRichTypes(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"metadata":{"phone_number_id":"123"},
	"contacts":[{"wa_id":"5511999990000","profile":{"name":"Ana"}}],
	"messages":[
	 {"from":"5511999990000","id":"w1","timestamp":"1710000000","type":"location","location":{"latitude":-23.5,"longitude":-46.6,"name":"Loja"}},
	 {"from":"5511999990000","id":"w2","timestamp":"1710000001","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"b1","title":"Quero agendar"}}},
	 {"from":"5511999990000","id":"w3","timestamp":"1710000002","type":"reaction","reaction":{"message_id":"wout","emoji":"👍"}},
	 {"from":"5511999990000","id":"w4","timestamp":"1710000003","type":"text","text":{"body":"vi o anuncio"},"referral":{"source_id":"ad-1","source_type":"ad","source_url":"https://fb.me/x","headline":"Promo","ctwa_clid":"clid"}},
	 {"from":"5511999990000","id":"w5","timestamp":"1710000004","type":"sticker","sticker":{"id":"m5","mime_type":"image/webp"}},
	 {"from":"5511999990000","id":"w6","timestamp":"1710000005","type":"order"}
	]}}]}]}`)
	events, err := New("").ParseWebhook(context.Background(), nil, body)
	if err != nil || len(events) != 6 {
		t.Fatalf("parse: %v %d", err, len(events))
	}
	loc := events[0].Message
	if loc.ContactExternalID != "5511999990000@s.whatsapp.net" || loc.ContactPhone != "5511999990000" || loc.ContactName != "Ana" {
		t.Fatalf("identity: %#v", loc)
	}
	if !strings.Contains(loc.Content, "Loja") || !strings.Contains(loc.Content, "maps.google.com") {
		t.Fatalf("location text: %q", loc.Content)
	}
	if events[1].Message.Content != "Quero agendar" {
		t.Fatalf("button reply: %q", events[1].Message.Content)
	}
	if events[2].Kind != channel.EventMessageReaction || events[2].Reaction.TargetExternalMessageID != "wout" || events[2].Reaction.Emoji != "👍" {
		t.Fatalf("reaction: %#v", events[2])
	}
	if ref := events[3].Message.AdReferral; ref == nil || ref.SourceID != "ad-1" || ref.CTWAClid != "clid" {
		t.Fatalf("referral: %#v", events[3].Message)
	}
	if events[4].Message.MessageType != "IMAGE" || events[4].Message.MediaURL != "m5" {
		t.Fatalf("sticker: %#v", events[4].Message)
	}
	if events[5].Message.Content == "" {
		t.Fatal("tipo desconhecido nao pode virar mensagem vazia")
	}
}

func TestSendNormalizesPhoneUploadsPrivateMediaAndReacts(t *testing.T) {
	var uploaded, sentMedia, reacted map[string]any
	var uploadedBytes string
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("PNGDATA"))
	}))
	defer source.Close()
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/123/media"):
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("multipart: %v", err)
			}
			file, _, _ := r.FormFile("file")
			raw, _ := io.ReadAll(file)
			uploadedBytes = string(raw)
			uploaded = map[string]any{"product": r.FormValue("messaging_product"), "type": r.FormValue("type")}
			_, _ = w.Write([]byte(`{"id":"media-9"}`))
		case strings.HasSuffix(r.URL.Path, "/123/messages"):
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if payload["type"] == "reaction" {
				reacted = payload
				_, _ = w.Write([]byte(`{"messages":[{"id":"r1"}]}`))
				return
			}
			sentMedia = payload
			_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.img"}]}`))
		default:
			t.Fatalf("rota inesperada %s", r.URL.Path)
		}
	}))
	defer graph.Close()
	p := New(graph.URL)
	result, err := p.SendMessage(context.Background(), cloudCred(nil), channel.OutboundMessage{
		ToPhone: "+55 (11) 99999-0000", MessageType: "IMAGE", MediaURL: source.URL + "/signed", MediaPrivate: true,
		MediaMimeType: "image/png", MediaFileName: "foto.png", MediaCaption: "veja"})
	if err != nil || result.ExternalMessageID != "wamid.img" {
		t.Fatalf("send: %v %#v", err, result)
	}
	if uploadedBytes != "PNGDATA" || uploaded["product"] != "whatsapp" || uploaded["type"] != "image/png" {
		t.Fatalf("upload: %q %#v", uploadedBytes, uploaded)
	}
	image, _ := sentMedia["image"].(map[string]any)
	if sentMedia["to"] != "5511999990000" || image["id"] != "media-9" || image["caption"] != "veja" {
		t.Fatalf("payload: %#v", sentMedia)
	}
	if err := p.SendReaction(context.Background(), cloudCred(nil), channel.ReactionInput{
		RemoteJID: "5511999990000@s.whatsapp.net", ExternalMessageID: "wamid.in", Emoji: "❤️"}); err != nil {
		t.Fatalf("reaction: %v", err)
	}
	reaction, _ := reacted["reaction"].(map[string]any)
	if reacted["to"] != "5511999990000" || reaction["message_id"] != "wamid.in" {
		t.Fatalf("reaction payload: %#v", reacted)
	}
}

func TestGraphErrorCodeIsSafeAndAdminCalls(t *testing.T) {
	var registerBody, subscribeBody map[string]any
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/123"):
			if !strings.Contains(r.URL.RawQuery, "quality_rating") {
				t.Fatalf("fields: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"display_phone_number":"+55 11 4000-0000","verified_name":"Loja","quality_rating":"GREEN","code_verification_status":"VERIFIED"}`))
		case strings.HasSuffix(r.URL.Path, "/123/register"):
			_ = json.NewDecoder(r.Body).Decode(&registerBody)
			_, _ = w.Write([]byte(`{"success":true}`))
		case strings.HasSuffix(r.URL.Path, "/999/subscribed_apps"):
			_ = json.NewDecoder(r.Body).Decode(&subscribeBody)
			_, _ = w.Write([]byte(`{"success":true}`))
		case strings.HasSuffix(r.URL.Path, "/123/messages"):
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"Error validating access token: SEGREDO tok","code":190}}`))
		}
	}))
	defer graph.Close()
	p := New(graph.URL)
	health, err := p.NumberHealth(context.Background(), cloudCred(nil))
	if err != nil || health.QualityRating != "GREEN" || health.VerifiedName != "Loja" {
		t.Fatalf("health: %v %#v", err, health)
	}
	if err := p.RegisterNumber(context.Background(), cloudCred(nil), "12a456"); err == nil {
		t.Fatal("PIN invalido aceito")
	}
	if err := p.RegisterNumber(context.Background(), cloudCred(nil), "123456"); err != nil || registerBody["pin"] != "123456" {
		t.Fatalf("register: %v %#v", err, registerBody)
	}
	if err := p.SubscribeWebhooks(context.Background(), cloudCred(nil), "http://inseguro"); err == nil {
		t.Fatal("override sem https aceito")
	}
	if err := p.SubscribeWebhooks(context.Background(), cloudCred(nil), "https://omni.example/v1/webhooks/omnichannel/meta_whatsapp_cloud/loja"); err != nil ||
		subscribeBody["verify_token"] != "ver" || !strings.HasPrefix(subscribeBody["override_callback_uri"].(string), "https://") {
		t.Fatalf("subscribe: %v %#v", err, subscribeBody)
	}
	_, err = p.SendMessage(context.Background(), cloudCred(nil), channel.OutboundMessage{ToPhone: "5511", Content: "oi"})
	if channel.ErrorProviderCode(err) != "meta_190" {
		t.Fatalf("codigo: %v", err)
	}
	if status, _ := channel.ErrorHTTPStatus(err); status != http.StatusUnauthorized || strings.Contains(err.Error(), "SEGREDO") {
		t.Fatalf("erro vazou texto do provider: %v", err)
	}
}
