package meta_whatsapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

type webhookEnvelope struct {
	Object string  `json:"object"`
	Entry  []entry `json:"entry"`
}

type entry struct {
	Changes []change `json:"changes"`
}

type change struct {
	Field string      `json:"field"`
	Value changeValue `json:"value"`
}

type changeValue struct {
	Metadata metadata  `json:"metadata"`
	Contacts []contact `json:"contacts"`
	Messages []message `json:"messages"`
	Statuses []status  `json:"statuses"`
}

type metadata struct {
	PhoneNumberID string `json:"phone_number_id"`
}

type contact struct {
	WAMID   string  `json:"wa_id"`
	Profile profile `json:"profile"`
}

type profile struct {
	Name string `json:"name"`
}

type message struct {
	From        string           `json:"from"`
	ID          string           `json:"id"`
	Timestamp   string           `json:"timestamp"`
	Type        string           `json:"type"`
	Text        *textContent     `json:"text"`
	Image       *mediaContent    `json:"image"`
	Audio       *mediaContent    `json:"audio"`
	Video       *mediaContent    `json:"video"`
	Sticker     *mediaContent    `json:"sticker"`
	Document    *documentContent `json:"document"`
	Location    *locationContent `json:"location"`
	Contacts    []sharedContact  `json:"contacts"`
	Interactive *interactive     `json:"interactive"`
	Button      *buttonContent   `json:"button"`
	Reaction    *reactionContent `json:"reaction"`
	Referral    *referral        `json:"referral"`
	Context     *messageContext  `json:"context"`
}

type textContent struct {
	Body string `json:"body"`
}

type mediaContent struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	Caption  string `json:"caption"`
}

type documentContent struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	Caption  string `json:"caption"`
	Filename string `json:"filename"`
}

type locationContent struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name"`
	Address   string  `json:"address"`
}

type sharedContact struct {
	Name struct {
		FormattedName string `json:"formatted_name"`
	} `json:"name"`
	Phones []struct {
		Phone string `json:"phone"`
	} `json:"phones"`
}

type interactive struct {
	Type        string `json:"type"`
	ButtonReply *struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"button_reply"`
	ListReply *struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"list_reply"`
}

type buttonContent struct {
	Text    string `json:"text"`
	Payload string `json:"payload"`
}

type reactionContent struct {
	MessageID string `json:"message_id"`
	Emoji     string `json:"emoji"`
}

type referral struct {
	SourceURL  string `json:"source_url"`
	SourceID   string `json:"source_id"`
	SourceType string `json:"source_type"`
	Headline   string `json:"headline"`
	Body       string `json:"body"`
	CTWAClid   string `json:"ctwa_clid"`
}

type messageContext struct {
	ID string `json:"id"`
}

type status struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Timestamp   string `json:"timestamp"`
	RecipientID string `json:"recipient_id"`
	Errors      []struct {
		Code int `json:"code"`
	} `json:"errors"`
}

// ContactJID e o id canonico de contato WhatsApp no dominio (o mesmo formato que a Evolution
// usa). Assim um numero que troca de provider continua na MESMA conversa: o wa_id da Meta
// vira `<digitos>@s.whatsapp.net`.
func ContactJID(waID string) string {
	digits := digitsOnly(waID)
	if digits == "" {
		return ""
	}
	return digits + "@s.whatsapp.net"
}

func digitsOnly(value string) string {
	var b strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// parseWebhook contains the provider-specific translation. HTTP authentication is
// performed by VerifyWebhook before this method is called.
func (p *Provider) parseWebhook(_ context.Context, body []byte) ([]channel.Event, error) {
	var envelope webhookEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil || envelope.Object != "whatsapp_business_account" {
		return nil, errors.New("meta whatsapp: webhook payload invalid")
	}
	out := make([]channel.Event, 0)
	for _, entry := range envelope.Entry {
		for _, change := range entry.Changes {
			phoneID := strings.TrimSpace(change.Value.Metadata.PhoneNumberID)
			if phoneID == "" {
				continue
			}
			contacts := make(map[string]string, len(change.Value.Contacts))
			for _, c := range change.Value.Contacts {
				contacts[strings.TrimSpace(c.WAMID)] = strings.TrimSpace(c.Profile.Name)
			}
			for _, m := range change.Value.Messages {
				if ev, ok := messageEvent(phoneID, m, contacts); ok {
					out = append(out, ev)
				}
			}
			for _, st := range change.Value.Statuses {
				if ev, ok := statusEvent(phoneID, st); ok {
					out = append(out, ev)
				}
			}
		}
	}
	if len(out) == 0 {
		return []channel.Event{{Kind: channel.EventIgnored}}, nil
	}
	return out, nil
}

func messageEvent(phoneID string, m message, contacts map[string]string) (channel.Event, bool) {
	id := strings.TrimSpace(m.ID)
	from := digitsOnly(m.From)
	if id == "" || from == "" {
		return channel.Event{}, false
	}
	if strings.EqualFold(strings.TrimSpace(m.Type), "reaction") {
		if m.Reaction == nil || strings.TrimSpace(m.Reaction.MessageID) == "" {
			return channel.Event{}, false
		}
		return channel.Event{Kind: channel.EventMessageReaction, ExternalEventID: phoneID + ":reaction:" + id,
			InstanceName: phoneID, OccurredAt: timestamp(m.Timestamp), Reaction: &channel.ReactionUpdate{
				TargetExternalMessageID: strings.TrimSpace(m.Reaction.MessageID), ContactExternalID: ContactJID(from),
				ActorExternalID: ContactJID(from), Emoji: strings.TrimSpace(m.Reaction.Emoji),
			}}, true
	}
	msgType, content, mediaID, mime, fileName, caption := normalizeMessage(m)
	ev := channel.Event{Kind: channel.EventMessageReceived, ExternalEventID: phoneID + ":msg:" + id,
		InstanceName: phoneID, OccurredAt: timestamp(m.Timestamp), Message: &channel.InboundMessage{
			ExternalMessageID: id, Channel: "WHATSAPP", ContactExternalID: ContactJID(from), ContactPhone: from,
			ContactName: contacts[strings.TrimSpace(m.From)], MessageType: msgType, Content: content, MediaURL: mediaID,
			MediaMimeType: mime, MediaFileName: fileName, MediaCaption: caption,
		},
	}
	if m.Context != nil && strings.TrimSpace(m.Context.ID) != "" {
		ev.Message.Reply = &channel.ReplyReference{ExternalMessageID: strings.TrimSpace(m.Context.ID)}
	}
	if r := m.Referral; r != nil && (strings.TrimSpace(r.SourceID) != "" || strings.TrimSpace(r.CTWAClid) != "") {
		ev.Message.AdReferral = &channel.AdReferral{SourceID: clip(r.SourceID, 128), SourceType: clip(r.SourceType, 32),
			SourceURL: clip(r.SourceURL, 1024), Headline: clip(r.Headline, 256), Body: clip(r.Body, 1024), CTWAClid: clip(r.CTWAClid, 256)}
	}
	return ev, true
}

func statusEvent(phoneID string, st status) (channel.Event, bool) {
	id := strings.TrimSpace(st.ID)
	if id == "" {
		return channel.Event{}, false
	}
	code := ""
	if len(st.Errors) > 0 && st.Errors[0].Code > 0 {
		code = "meta_" + strconv.Itoa(st.Errors[0].Code)
	}
	return channel.Event{Kind: channel.EventMessageStatus,
		ExternalEventID: phoneID + ":status:" + id + ":" + strings.ToLower(strings.TrimSpace(st.Status)),
		InstanceName:    phoneID, OccurredAt: timestamp(st.Timestamp),
		Status: &channel.StatusUpdate{ExternalMessageID: id, Status: normalizeStatus(st.Status), ErrorCode: code}}, true
}

func (p *Provider) ParseWebhook(ctx context.Context, _ http.Header, body []byte) ([]channel.Event, error) {
	return p.parseWebhook(ctx, body)
}

// normalizeMessage traduz os tipos da Cloud API para os 5 tipos canonicos. Tipos sem
// equivalente (localizacao, contato, botao, lista) viram TEXT legivel em vez de mensagem
// vazia; tipo desconhecido vira um aviso explicito, nunca silencio.
func normalizeMessage(m message) (kind, content, mediaID, mime, fileName, caption string) {
	switch strings.ToLower(strings.TrimSpace(m.Type)) {
	case "text":
		if m.Text != nil {
			return "TEXT", strings.TrimSpace(m.Text.Body), "", "", "", ""
		}
	case "image":
		if m.Image != nil {
			c := strings.TrimSpace(m.Image.Caption)
			return "IMAGE", c, strings.TrimSpace(m.Image.ID), strings.TrimSpace(m.Image.MimeType), "", c
		}
	case "sticker":
		if m.Sticker != nil {
			return "IMAGE", "", strings.TrimSpace(m.Sticker.ID), firstNonEmpty(m.Sticker.MimeType, "image/webp"), "sticker.webp", ""
		}
	case "audio":
		if m.Audio != nil {
			return "AUDIO", "", strings.TrimSpace(m.Audio.ID), strings.TrimSpace(m.Audio.MimeType), "", ""
		}
	case "video":
		if m.Video != nil {
			c := strings.TrimSpace(m.Video.Caption)
			return "VIDEO", c, strings.TrimSpace(m.Video.ID), strings.TrimSpace(m.Video.MimeType), "", c
		}
	case "document":
		if m.Document != nil {
			c := strings.TrimSpace(m.Document.Caption)
			return "DOCUMENT", c, strings.TrimSpace(m.Document.ID), strings.TrimSpace(m.Document.MimeType), strings.TrimSpace(m.Document.Filename), c
		}
	case "location":
		if m.Location != nil {
			return "TEXT", locationText(*m.Location), "", "", "", ""
		}
	case "contacts":
		if len(m.Contacts) > 0 {
			return "TEXT", contactsText(m.Contacts), "", "", "", ""
		}
	case "interactive":
		if m.Interactive != nil {
			if r := m.Interactive.ButtonReply; r != nil {
				return "TEXT", strings.TrimSpace(r.Title), "", "", "", ""
			}
			if r := m.Interactive.ListReply; r != nil {
				return "TEXT", strings.TrimSpace(strings.TrimSpace(r.Title) + " " + strings.TrimSpace(r.Description)), "", "", "", ""
			}
		}
	case "button":
		if m.Button != nil {
			return "TEXT", firstNonEmpty(m.Button.Text, m.Button.Payload), "", "", "", ""
		}
	}
	return "TEXT", "[Mensagem de um tipo que o painel ainda nao exibe]", "", "", "", ""
}

func locationText(l locationContent) string {
	parts := []string{"Localizacao:"}
	if name := strings.TrimSpace(l.Name); name != "" {
		parts = append(parts, name)
	}
	if addr := strings.TrimSpace(l.Address); addr != "" {
		parts = append(parts, addr)
	}
	lat := strconv.FormatFloat(l.Latitude, 'f', 6, 64)
	lng := strconv.FormatFloat(l.Longitude, 'f', 6, 64)
	parts = append(parts, "https://maps.google.com/?q="+lat+","+lng)
	return strings.Join(parts, " ")
}

func contactsText(items []sharedContact) string {
	lines := make([]string, 0, len(items))
	for _, c := range items {
		line := "Contato: " + strings.TrimSpace(c.Name.FormattedName)
		if len(c.Phones) > 0 {
			line += " " + strings.TrimSpace(c.Phones[0].Phone)
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	return strings.Join(lines, "\n")
}

func clip(value string, max int) string {
	value = strings.TrimSpace(value)
	if len([]rune(value)) <= max {
		return value
	}
	return string([]rune(value)[:max])
}

func normalizeStatus(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "sent":
		return "SENT"
	case "delivered":
		return "DELIVERED"
	case "read":
		return "READ"
	case "failed":
		return "FAILED"
	default:
		return "SENT"
	}
}
