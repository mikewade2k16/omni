package omnichannel

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

// Rotas do funil de leads (kanban). Mesmo gate do inbox: RequireAuthWithAccount + modulo;
// a permissao fina e a visibilidade por conversa ficam no service.
func registerFunnelRoutes(mux *http.ServeMux, svc *Service, middleware *auth.Middleware) {
	wrap := func(h http.HandlerFunc) http.Handler { return middleware.RequireAuthWithAccount(h) }
	mux.Handle("GET /v1/omnichannel/funnels", wrap(handleListFunnels(svc)))
	mux.Handle("GET /v1/omnichannel/funnels/{agentId}/board", wrap(handleFunnelBoard(svc)))
	mux.Handle("GET /v1/omnichannel/funnels/{agentId}/stats", wrap(handleFunnelStats(svc)))
	mux.Handle("POST /v1/omnichannel/lead-cards", wrap(handleStartLeadCard(svc)))
	mux.Handle("GET /v1/omnichannel/lead-cards/{id}", wrap(handleLeadCardDetail(svc)))
	mux.Handle("POST /v1/omnichannel/lead-cards/{id}/move", wrap(handleMoveLeadCard(svc)))
	mux.Handle("PATCH /v1/omnichannel/lead-cards/{id}/fields", wrap(handleLeadCardFields(svc)))
	mux.Handle("POST /v1/omnichannel/lead-cards/{id}/notes", wrap(handleLeadCardNote(svc)))
	mux.Handle("GET /v1/omnichannel/conversations/{id}/lead-card", wrap(handleConversationLeadCard(svc)))
}

func writeFunnelError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_funnel_action",
			"Acao invalida para este funil (etapa ou campo fora do treinamento).")
	case errors.Is(err, ErrConflict):
		httpapi.WriteError(w, r, http.StatusConflict, "lead_card_conflict",
			"O card mudou ou ja existe um card aberto para este contato. Atualize e tente de novo.")
	default:
		writeServiceError(w, r, err)
	}
}

func handleListFunnels(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		funnels, err := svc.ListFunnels(r.Context(), accountID, caller)
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{"funnels": funnels})
	}
}

func handleFunnelBoard(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		view, err := svc.FunnelBoard(r.Context(), accountID, caller, LeadBoardFilter{
			AgentID: r.PathValue("agentId"), Status: q.Get("status"), Search: q.Get("search"),
		})
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleFunnelStats(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		stats, err := svc.FunnelStats(r.Context(), accountID, caller, r.PathValue("agentId"), days)
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, stats)
	}
}

func handleLeadCardDetail(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		view, err := svc.LeadCardDetail(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleMoveLeadCard(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in LeadCardMoveInput
		if err := decodeJSONBody(w, r, &in); err != nil {
			writeFunnelError(w, r, ErrInvalidBody)
			return
		}
		view, err := svc.MoveLeadCard(r.Context(), accountID, caller, r.PathValue("id"), in)
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleLeadCardFields(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in LeadCardFieldsInput
		if err := decodeJSONBody(w, r, &in); err != nil {
			writeFunnelError(w, r, ErrInvalidBody)
			return
		}
		view, err := svc.SetLeadCardFields(r.Context(), accountID, caller, r.PathValue("id"), in)
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleLeadCardNote(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in struct {
			Note string `json:"note"`
		}
		if err := decodeJSONBody(w, r, &in); err != nil {
			writeFunnelError(w, r, ErrInvalidBody)
			return
		}
		view, err := svc.AddLeadCardNote(r.Context(), accountID, caller, r.PathValue("id"), in.Note)
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleStartLeadCard(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in LeadCardStartInput
		if err := decodeJSONBody(w, r, &in); err != nil {
			writeFunnelError(w, r, ErrInvalidBody)
			return
		}
		view, err := svc.StartLeadCard(r.Context(), accountID, caller, in)
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusCreated, view)
	}
}

func handleConversationLeadCard(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		card, err := svc.LeadCardForConversation(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeFunnelError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{"card": card})
	}
}
