package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// Gateway de midia de SAIDA. O provider (Evolution) recebe uma URL e baixa o arquivo sozinho;
// a midia enviada pelo painel fica no disco privado, entao o worker entrega ao provider uma
// URL interna com token cifrado de curta duracao, presa a UMA mensagem de saida de UMA conta.
// Sem token valido a rota responde 401; o storage key nunca sai do servidor.

const (
	outboundMediaTokenVersion = "outbound-media.v1"
	outboundMediaTokenTTL     = 15 * time.Minute
	outboundMediaPathPrefix   = "/v1/runtime/omnichannel/outbound-media/"
	// outboundMediaStreamTimeout cobre o provider baixando um arquivo grande pela rede interna.
	outboundMediaStreamTimeout = 10 * time.Minute
)

type outboundMediaClaims struct {
	Version   string `json:"v"`
	ExpiresAt int64  `json:"exp"`
	AccountID string `json:"accountId"`
	MessageID string `json:"messageId"`
}

// outboundMediaURL monta a URL que o provider usa para baixar a midia da mensagem. Devolve ""
// quando nao ha como assinar (sem base interna ou sem secretbox); o caller mantem o valor antigo.
func outboundMediaURL(box *secretbox.Box, baseURL, accountID, messageID string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if box == nil || base == "" || !omnichannelUUIDPattern.MatchString(accountID) || !omnichannelUUIDPattern.MatchString(messageID) {
		return ""
	}
	encoded, err := json.Marshal(outboundMediaClaims{
		Version: outboundMediaTokenVersion, ExpiresAt: time.Now().Add(outboundMediaTokenTTL).Unix(),
		AccountID: accountID, MessageID: messageID,
	})
	if err != nil {
		return ""
	}
	token, err := box.Encrypt(string(encoded))
	if err != nil {
		return ""
	}
	return base + outboundMediaPathPrefix + messageID + "?token=" + url.QueryEscape(token)
}

// OutboundMediaGateway serve o arquivo da mensagem de saida ao provider.
type OutboundMediaGateway struct {
	box   *secretbox.Box
	store *Store
	media *DiskMediaStorage
}

func newOutboundMediaGateway(box *secretbox.Box, store *Store, media *DiskMediaStorage) *OutboundMediaGateway {
	if box == nil || store == nil || media == nil {
		return nil
	}
	return &OutboundMediaGateway{box: box, store: store, media: media}
}

func registerOutboundMediaRoutes(mux *http.ServeMux, gateway *OutboundMediaGateway) {
	if gateway != nil {
		mux.Handle("GET "+outboundMediaPathPrefix+"{messageId}", http.HandlerFunc(gateway.handle))
	}
}

func (g *OutboundMediaGateway) handle(w http.ResponseWriter, r *http.Request) {
	claims, ok := g.claims(r.URL.Query().Get("token"))
	if !ok || claims.MessageID != strings.TrimSpace(r.PathValue("messageId")) {
		httpapi.WriteError(w, r, http.StatusUnauthorized, "media_gateway_unauthorized", "Token interno invalido.")
		return
	}
	key, mime, fileName, err := g.store.getOutboundMediaFile(r.Context(), claims.AccountID, claims.MessageID)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusNotFound, "media_not_found", "Midia indisponivel.")
		return
	}
	file, info, err := g.media.Open(key)
	if err != nil {
		httpapi.WriteError(w, r, http.StatusNotFound, "media_not_found", "Midia indisponivel.")
		return
	}
	defer func() { _ = file.Close() }()
	// O WriteTimeout global (30s) nao comporta um video grande; so esta rota ganha mais prazo.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(outboundMediaStreamTimeout))
	if mime == "" {
		mime = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if name := sanitizeHeaderValue(fileName); name != "" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (g *OutboundMediaGateway) claims(token string) (outboundMediaClaims, bool) {
	token = strings.TrimSpace(token)
	if g == nil || token == "" {
		return outboundMediaClaims{}, false
	}
	plaintext, err := g.box.Decrypt(token)
	if err != nil {
		return outboundMediaClaims{}, false
	}
	var claims outboundMediaClaims
	if json.Unmarshal([]byte(plaintext), &claims) != nil || claims.Version != outboundMediaTokenVersion ||
		claims.ExpiresAt < time.Now().Unix() || !omnichannelUUIDPattern.MatchString(claims.AccountID) ||
		!omnichannelUUIDPattern.MatchString(claims.MessageID) {
		return outboundMediaClaims{}, false
	}
	return claims, true
}

// getOutboundMediaFile resolve o arquivo em disco de uma mensagem de SAIDA da conta.
func (s *Store) getOutboundMediaFile(ctx context.Context, accountID, messageID string) (string, string, string, error) {
	var key, mime, fileName string
	err := s.pool.QueryRow(ctx, `select coalesce(media_storage_key, ''), coalesce(media_mime_type, ''),
			coalesce(media_file_name, '')
		from messaging.messages
		where account_id = $1::uuid and id = $2::uuid and direction = 'OUTBOUND'
		  and media_source_kind = 'disk'`, accountID, messageID).Scan(&key, &mime, &fileName)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && key == "") {
		return "", "", "", ErrNotFound
	}
	return key, mime, fileName, err
}
