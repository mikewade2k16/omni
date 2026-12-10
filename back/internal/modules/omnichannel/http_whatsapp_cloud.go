package omnichannel

import (
	"errors"
	"net/http"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

func registerWhatsAppCloudRoutes(mux *http.ServeMux, svc *WhatsAppCloudService, middleware *auth.Middleware) {
	if svc == nil {
		return
	}
	wrap := func(h http.HandlerFunc) http.Handler { return middleware.RequireAuthWithAccount(h) }
	base := "/v1/omnichannel/tenant/whatsapp/instances/{id}"
	mux.Handle("PUT "+base+"/meta-cloud", wrap(handleConfigureMetaCloud(svc)))
	mux.Handle("GET "+base+"/meta-cloud", wrap(handleGetMetaCloud(svc)))
	mux.Handle("POST "+base+"/meta-cloud/check", wrap(handleCheckMetaCloud(svc)))
	mux.Handle("POST "+base+"/meta-cloud/register", wrap(handleRegisterMetaCloud(svc)))
	mux.Handle("POST "+base+"/meta-cloud/subscribe", wrap(handleSubscribeMetaCloud(svc)))
	mux.Handle("POST "+base+"/provider", wrap(handleSwitchProvider(svc)))
	mux.Handle("GET "+base+"/templates", wrap(handleListMetaTemplates(svc)))
	mux.Handle("POST "+base+"/templates/sync", wrap(handleSyncMetaTemplates(svc)))
}

// metaErrorHints traduz os codigos mais comuns da Graph API em acao para o usuario. So o
// codigo numerico atravessa a fronteira; o texto do provider nunca.
var metaErrorHints = map[string]string{
	"meta_190":    "Token de acesso invalido ou expirado. Gere um token novo (de preferencia de usuario do sistema) e salve.",
	"meta_100":    "A Meta recusou os dados. Confira o ID do numero e o ID da conta do WhatsApp Business (WABA).",
	"meta_10":     "O token nao tem permissao. Inclua whatsapp_business_messaging e whatsapp_business_management.",
	"meta_200":    "O token nao tem permissao. Inclua whatsapp_business_messaging e whatsapp_business_management.",
	"meta_133005": "PIN incorreto. Use o PIN da verificacao em duas etapas do numero.",
	"meta_133010": "O numero ainda nao esta registrado na Cloud API. Registre com o PIN.",
	"meta_131030": "Este destinatario nao esta na lista de numeros de teste do app na Meta.",
	"meta_131047": "Passaram 24 h desde a ultima mensagem do cliente. Envie um modelo aprovado.",
	"meta_368":    "A Meta bloqueou temporariamente o envio deste numero por violacao de politica.",
	"meta_131031": "A conta foi bloqueada pela Meta. Verifique o Gerenciador do WhatsApp.",
	"meta_130429": "Limite de envio da Meta atingido. Aguarde alguns minutos.",
	"meta_131056": "Muitas mensagens para o mesmo contato em pouco tempo. Aguarde e tente de novo.",
	"meta_80007":  "Limite de chamadas da conta na Meta atingido. Aguarde alguns minutos.",
}

func writeCloudError(w http.ResponseWriter, r *http.Request, err error) {
	var callErr *ProviderCallError
	switch {
	case errors.As(err, &callErr):
		message := metaErrorHints[callErr.Code]
		if message == "" {
			message = "A Meta recusou a operacao"
			if callErr.Code != "" {
				message += " (codigo " + callErr.Code[len("meta_"):] + ")"
			}
			message += ". Confira os dados e tente de novo."
		}
		httpapi.WriteError(w, r, http.StatusBadGateway, firstNonEmpty(callErr.Code, "provider_error"), message)
	case errors.Is(err, ErrProviderNotConfigured):
		httpapi.WriteError(w, r, http.StatusConflict, "provider_not_configured",
			"Preencha e salve os dados da API oficial antes desta etapa.")
	case errors.Is(err, ErrPublicURLMissing):
		httpapi.WriteError(w, r, http.StatusConflict, "public_url_missing",
			"Falta a URL publica do webhook (OMNI_PUBLIC_WEBHOOK_BASE_URL). Localmente, use um tunel https.")
	case errors.Is(err, ErrConflict):
		httpapi.WriteError(w, r, http.StatusConflict, "provider_changed",
			"A API deste numero mudou em outra tela. Recarregue e tente de novo.")
	default:
		writeSessionError(w, r, err)
	}
}

func handleConfigureMetaCloud(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in MetaCloudConfigInput
		if err := decodeJSONBody(w, r, &in); err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_body", "Body invalido.")
			return
		}
		view, err := svc.Configure(r.Context(), accountID, caller, r.PathValue("id"), in)
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleGetMetaCloud(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		view, err := svc.GetConfig(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleCheckMetaCloud(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		health, err := svc.Check(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, health)
	}
}

func handleRegisterMetaCloud(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in MetaCloudRegisterInput
		if err := decodeJSONBody(w, r, &in); err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_body", "Body invalido.")
			return
		}
		if err := svc.Register(r.Context(), accountID, caller, r.PathValue("id"), in); err != nil {
			writeCloudError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleSubscribeMetaCloud(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		view, err := svc.Subscribe(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleSwitchProvider(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		var in ProviderSwitchInput
		if err := decodeJSONBody(w, r, &in); err != nil {
			httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_body", "Body invalido.")
			return
		}
		view, err := svc.SwitchProvider(r.Context(), accountID, caller, r.PathValue("id"), in)
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, view)
	}
}

func handleListMetaTemplates(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		items, err := svc.Templates(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func handleSyncMetaTemplates(svc *WhatsAppCloudService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, caller, ok := scope(w, r)
		if !ok {
			return
		}
		items, err := svc.SyncTemplates(r.Context(), accountID, caller, r.PathValue("id"))
		if err != nil {
			writeCloudError(w, r, err)
			return
		}
		httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
