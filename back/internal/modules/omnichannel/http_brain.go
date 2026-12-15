package omnichannel

import (
	"net/http"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

// RegisterBrainRoutes expoe o mapa do cerebro com o status real da conta.
// GET /v1/omnichannel/brain?agentId= (agentId opcional; sem ele, o agente que atende numero).
func RegisterBrainRoutes(mux *http.ServeMux, svc *BrainService, middleware *auth.Middleware) {
	mux.Handle("GET /v1/omnichannel/brain", middleware.RequireAuthWithAccount(handleGetBrain(svc)))
}

func handleGetBrain(svc *BrainService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		view, err := svc.Get(r.Context(), accountID, caller.UserID, r.URL.Query().Get("agentId"))
		if err != nil {
			writeServiceError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}
