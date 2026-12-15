package omnichannel

import (
	"net/http"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
)

// Rotas do simulador de clientes (ver simulator.go). Permissao agents.manage; so numeros
// mock da propria conta (outro id = 404).
func registerSimulatorRoutes(mux *http.ServeMux, svc *SimulatorService, middleware *auth.Middleware) {
	wrap := func(h http.HandlerFunc) http.Handler { return middleware.RequireAuthWithAccount(h) }
	mux.Handle("GET /v1/omnichannel/simulator/channels", wrap(func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		out, err := svc.Channels(r.Context(), p.AccountID, p)
		writePlaybookResult(w, r, http.StatusOK, map[string]any{"items": out}, err)
	}))
	mux.Handle("GET /v1/omnichannel/simulator/channels/{id}/chats", wrap(func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		out, err := svc.Chats(r.Context(), p.AccountID, p, r.PathValue("id"))
		writePlaybookResult(w, r, http.StatusOK, map[string]any{"items": out}, err)
	}))
	mux.Handle("GET /v1/omnichannel/simulator/channels/{id}/chats/{conversationId}/messages", wrap(func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		out, err := svc.Messages(r.Context(), p.AccountID, p, r.PathValue("id"), r.PathValue("conversationId"))
		writePlaybookResult(w, r, http.StatusOK, map[string]any{"items": out}, err)
	}))
	mux.Handle("POST /v1/omnichannel/simulator/channels/{id}/messages", wrap(func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		var in SimulatorSendInput
		if decodeJSONBody(w, r, &in) != nil {
			writeInvalidBody(w, r)
			return
		}
		contact, err := svc.Send(r.Context(), p.AccountID, p, r.PathValue("id"), in)
		writePlaybookResult(w, r, http.StatusAccepted, map[string]any{"contact": contact}, err)
	}))
	mux.Handle("POST /v1/omnichannel/simulator/channels/{id}/media", wrap(handleSimulatorMedia(svc)))
	mux.Handle("POST /v1/omnichannel/simulator/channels/{id}/clear", wrap(func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		removed, err := svc.Clear(r.Context(), p.AccountID, p, r.PathValue("id"))
		writePlaybookResult(w, r, http.StatusOK, map[string]any{"removed": removed}, err)
	}))
}
