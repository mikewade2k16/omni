package meta_whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

// Limite de upload da Cloud API (documento: 100 MB). Acima disso a Meta recusa; cortar antes
// evita gastar banda e devolve um erro claro.
const maxCloudUploadBytes = 100 << 20

// SendReaction reage a uma mensagem da conversa. Emoji vazio remove a reacao (mesmo contrato
// da Evolution). O destino e o telefone do contato, derivado do JID canonico.
func (p *Provider) SendReaction(ctx context.Context, cred channel.Credentials, in channel.ReactionInput) error {
	secrets, err := credentialsOf(cred)
	if err != nil {
		return err
	}
	version, err := graphVersion(cred.Config)
	if err != nil {
		return err
	}
	phoneID := phoneNumberID(cred.Config, in.InstanceName)
	to := digitsOnly(strings.Split(in.RemoteJID, "@")[0])
	target := strings.TrimSpace(in.ExternalMessageID)
	if phoneID == "" || to == "" || target == "" {
		return errInvalidConfig
	}
	payload := map[string]any{"messaging_product": "whatsapp", "recipient_type": "individual", "to": to,
		"type": "reaction", "reaction": map[string]string{"message_id": target, "emoji": in.Emoji}}
	return p.doJSON(ctx, cred.Config, secrets.AccessToken, http.MethodPost, "/"+version+"/"+phoneID+"/messages", payload, nil)
}

// uploadMedia baixa a midia da URL interna assinada e a envia para POST /{phone}/media,
// devolvendo o media id. Necessario porque a Meta nao alcanca a rede interna do Omni.
func (p *Provider) uploadMedia(ctx context.Context, config map[string]string, token, version, phoneID string, out channel.OutboundMessage) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, out.MediaURL, nil)
	if err != nil {
		return "", errors.New("meta whatsapp: media source invalid")
	}
	client := p.http
	if client == nil {
		client = http.DefaultClient
	}
	source, err := client.Do(request) //nolint:gosec // URL interna assinada gerada pelo proprio back (MediaPrivate).
	if err != nil {
		return "", errors.New("meta whatsapp: media source unavailable")
	}
	defer func() { _ = source.Body.Close() }()
	if source.StatusCode < 200 || source.StatusCode >= 300 {
		return "", errors.New("meta whatsapp: media source unavailable")
	}
	mime := firstNonEmpty(out.MediaMimeType, source.Header.Get("Content-Type"), "application/octet-stream")
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = strings.TrimSpace(mime[:i])
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("messaging_product", "whatsapp")
	_ = form.WriteField("type", mime)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+safeFileName(out.MediaFileName)+`"`)
	header.Set("Content-Type", mime)
	part, err := form.CreatePart(header)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(part, io.LimitReader(source.Body, maxCloudUploadBytes+1))
	if err != nil {
		return "", errors.New("meta whatsapp: media source read failed")
	}
	if n > maxCloudUploadBytes {
		return "", errors.New("meta whatsapp: media too large")
	}
	if err := form.Close(); err != nil {
		return "", err
	}
	upload, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL(config)+"/"+version+"/"+phoneID+"/media", &body)
	if err != nil {
		return "", err
	}
	upload.Header.Set("Authorization", "Bearer "+token)
	upload.Header.Set("Content-Type", form.FormDataContentType())
	response, err := client.Do(upload)
	if err != nil {
		return "", errors.New("meta whatsapp: upstream unavailable")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", graphError(response)
	}
	var result struct {
		ID string `json:"id"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&result) != nil || strings.TrimSpace(result.ID) == "" {
		return "", errors.New("meta whatsapp: media upload response invalid")
	}
	return strings.TrimSpace(result.ID), nil
}

func safeFileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "arquivo"
	}
	replacer := strings.NewReplacer(`"`, "", "\r", "", "\n", "", "/", "_", `\`, "_")
	return clip(replacer.Replace(name), 120)
}
