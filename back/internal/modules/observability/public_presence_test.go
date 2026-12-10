package observability

import (
	"net/http/httptest"
	"strings"
	"testing"

	platformobs "github.com/mikewade2k16/lista-da-vez/back/internal/platform/observability"
)

func TestPublicPresenceRejectsUntrustedInputBeforeDatabase(t *testing.T) {
	h := &httpHandler{service: &Service{runtime: &platformobs.Runtime{}}}
	for _, tc := range []struct {
		name, auth, body string
		status           int
	}{
		{"sem token", "", `{}`, 404},
		{"token curto", "Bearer short", `{}`, 404},
		{"identificador invalido", "Bearer " + strings.Repeat("a", 43), `{"sessionId":"user@example.com"}`, 400},
		{"fonte forjada", "Bearer " + strings.Repeat("a", 43), `{"sessionId":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","sourceId":"other"}`, 400},
		{"json extra", "Bearer " + strings.Repeat("a", 43), `{"sessionId":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}{}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/public/observability/presence", strings.NewReader(tc.body))
			r.Header.Set("Authorization", tc.auth)
			w := httptest.NewRecorder()
			h.publicPresence(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d, esperado=%d", w.Code, tc.status)
			}
		})
	}
}
