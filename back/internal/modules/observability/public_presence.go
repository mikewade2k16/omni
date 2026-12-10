package observability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var publicSessionPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

// A credencial e exclusiva do servidor Crow, nunca enviada ao navegador. A fonte
// vem do token, nao do body/host forjado pelo visitante. Nao guarda IP/UA/pagina.
func (s *Store) RecordPublicPresence(ctx context.Context, token, session string, now time.Time) (bool, error) {
	hash := sha256.Sum256([]byte(token))
	tag, err := s.pool.Exec(quiet(ctx), `
		insert into obs.public_presence(source_id,session_id,last_seen)
		select id,$2,$3 from obs.public_sources where token_hash=$1 and enabled
		on conflict(source_id,session_id) do update set last_seen=excluded.last_seen`,
		hex.EncodeToString(hash[:]), session, now)
	return tag.RowsAffected() > 0, err
}

func (h *httpHandler) publicPresence(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.service.runtime.Enabled() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(token) < 32 || len(token) > 128 || strings.ContainsAny(token, " \r\n") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var input struct {
		SessionID string `json:"sessionId"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || !publicSessionPattern.MatchString(input.SessionID) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	ok, err := h.service.store.RecordPublicPresence(ctx, token, input.SessionID, time.Now().UTC())
	switch {
	case err != nil:
		w.WriteHeader(http.StatusServiceUnavailable)
	case !ok:
		w.WriteHeader(http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
