package omnichannel

import (
	"errors"
	"net/http"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

// Rotas do cerebro hibrido: livro padrao, simulador e fontes de catalogo.
func registerPlaybookRoutes(mux *http.ServeMux, svc *AIService, wrap func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /v1/omnichannel/playbook/default", wrap(handleDefaultPlaybook(svc)))
	mux.Handle("GET /v1/omnichannel/playbook/style-defaults", wrap(func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		out, err := svc.PlaybookStyleDefaults(r.Context(), p.AccountID, p)
		writePlaybookResult(w, r, http.StatusOK, out, err)
	}))
	mux.Handle("POST /v1/omnichannel/agents/{id}/playbook-simulate", wrap(handlePlaybookSimulate(svc)))
	mux.Handle("GET /v1/omnichannel/catalog-sources", wrap(handleListCatalogSources(svc)))
	mux.Handle("POST /v1/omnichannel/catalog-sources", wrap(handleSaveCatalogSource(svc, false)))
	mux.Handle("PATCH /v1/omnichannel/catalog-sources/{sourceId}", wrap(handleSaveCatalogSource(svc, true)))
	mux.Handle("DELETE /v1/omnichannel/catalog-sources/{sourceId}", wrap(handleDeleteCatalogSource(svc)))
	mux.Handle("POST /v1/omnichannel/catalog-sources/{sourceId}/search", wrap(handleSearchCatalogSource(svc)))
}

// writePlaybookResult mostra a mensagem de validacao (texto do proprio servidor, sem dado
// sensivel) para o painel avisar o que corrigir; o resto segue o mapeamento padrao.
func writePlaybookResult(w http.ResponseWriter, r *http.Request, status int, payload any, err error) {
	if err != nil && errors.Is(err, ErrValidation) {
		detail := strings.TrimPrefix(err.Error(), ErrValidation.Error()+": ")
		if detail == err.Error() {
			detail = "Dados invalidos: confira os campos."
		}
		httpapi.WriteError(w, r, http.StatusBadRequest, "validation", detail)
		return
	}
	writeAIResult(w, r, status, payload, err)
}

func handleDefaultPlaybook(svc *AIService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		out, err := svc.DefaultPlaybook(r.Context(), p.AccountID, p)
		writePlaybookResult(w, r, http.StatusOK, out, err)
	}
}

func handlePlaybookSimulate(svc *AIService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		var in PlaybookSimulateInput
		if decodeJSONBody(w, r, &in) != nil {
			writeInvalidBody(w, r)
			return
		}
		out, err := svc.SimulatePlaybook(r.Context(), p.AccountID, p, r.PathValue("id"), in)
		writePlaybookResult(w, r, http.StatusOK, out, err)
	}
}

func handleListCatalogSources(svc *AIService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		out, err := svc.ListCatalogSources(r.Context(), p.AccountID, p)
		writePlaybookResult(w, r, http.StatusOK, out, err)
	}
}

func handleSaveCatalogSource(svc *AIService, update bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		var in CatalogSourceInput
		if decodeJSONBody(w, r, &in) != nil {
			writeInvalidBody(w, r)
			return
		}
		id, status := "", http.StatusCreated
		if update {
			id, status = r.PathValue("sourceId"), http.StatusOK
		}
		out, err := svc.SaveCatalogSource(r.Context(), p.AccountID, p, id, in)
		writePlaybookResult(w, r, status, out, err)
	}
}

func handleDeleteCatalogSource(svc *AIService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		err := svc.DeleteCatalogSource(r.Context(), p.AccountID, p, r.PathValue("sourceId"))
		writePlaybookResult(w, r, http.StatusNoContent, nil, err)
	}
}

func handleSearchCatalogSource(svc *AIService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := domainScope(w, r)
		if !ok {
			return
		}
		var in struct {
			Query string `json:"query"`
		}
		if decodeJSONBody(w, r, &in) != nil || strings.TrimSpace(in.Query) == "" {
			writeInvalidBody(w, r)
			return
		}
		out, err := svc.SearchCatalogSource(r.Context(), p.AccountID, p, r.PathValue("sourceId"), strings.TrimSpace(in.Query))
		writePlaybookResult(w, r, http.StatusOK, out, err)
	}
}
