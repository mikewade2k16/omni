package finance

import (
	"net/http"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

// GET /v1/finance/bills?coreTenantId=&period=AAAA-MM -> contas fixas com vencimento do mês.
func handleListBills(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, ok := accountIDFromContext(r)
		if !ok {
			noAccount(w, r)
			return
		}
		query := r.URL.Query()
		bills, err := svc.ListBills(r.Context(), accountID, query.Get("coreTenantId"), query.Get("period"))
		if err != nil {
			writeFinanceError(w, r, err)
			return
		}
		writeSuccess(w, http.StatusOK, map[string]any{"bills": bills})
	}
}

type billPaidInput struct {
	CoreTenantID string `json:"coreTenantId"`
	Period       string `json:"period"`
}

// PUT|DELETE /v1/finance/bills/{id}/paid: marca/desmarca como paga no mês. PUT lê o
// corpo; DELETE, a query (coreTenantId, period). Devolve a lista do mês.
func handleBillPaid(svc *Service, paid bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.PrincipalFromContext(r.Context())
		if !ok || principal.AccountID == "" {
			noAccount(w, r)
			return
		}
		in := billPaidInput{CoreTenantID: r.URL.Query().Get("coreTenantId"), Period: r.URL.Query().Get("period")}
		if paid {
			if err := httpapi.ReadJSON(r, &in); err != nil {
				httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_body", err.Error())
				return
			}
		}
		bills, err := svc.SetBillPaid(r.Context(), principal.AccountID, in.CoreTenantID, r.PathValue("id"), in.Period, principal.UserID, paid)
		if err != nil {
			writeFinanceError(w, r, err)
			return
		}
		writeSuccess(w, http.StatusOK, map[string]any{"bills": bills})
	}
}
