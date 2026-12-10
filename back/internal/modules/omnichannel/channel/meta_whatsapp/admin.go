package meta_whatsapp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

var _ channel.CloudNumberAdmin = (*Provider)(nil)

// NumberHealth consulta o numero na Graph API. Serve como "testar conexao": token invalido
// ou phone_number_id errado falham aqui, antes de qualquer envio.
func (p *Provider) NumberHealth(ctx context.Context, cred channel.Credentials) (channel.NumberHealth, error) {
	secrets, err := credentialsOf(cred)
	if err != nil {
		return channel.NumberHealth{}, err
	}
	version, err := graphVersion(cred.Config)
	if err != nil {
		return channel.NumberHealth{}, err
	}
	phoneID := phoneNumberID(cred.Config, "")
	if phoneID == "" {
		return channel.NumberHealth{}, errInvalidConfig
	}
	var raw struct {
		DisplayPhoneNumber     string `json:"display_phone_number"`
		VerifiedName           string `json:"verified_name"`
		QualityRating          string `json:"quality_rating"`
		CodeVerificationStatus string `json:"code_verification_status"`
		NameStatus             string `json:"name_status"`
		MessagingLimitTier     string `json:"messaging_limit_tier"`
		Status                 string `json:"status"`
		PlatformType           string `json:"platform_type"`
	}
	fields := "display_phone_number,verified_name,quality_rating,code_verification_status,name_status,messaging_limit_tier,status,platform_type"
	if err := p.doJSON(ctx, cred.Config, secrets.AccessToken, http.MethodGet,
		"/"+version+"/"+phoneID+"?fields="+fields, nil, &raw); err != nil {
		return channel.NumberHealth{}, err
	}
	return channel.NumberHealth{DisplayPhoneNumber: clip(raw.DisplayPhoneNumber, 32), VerifiedName: clip(raw.VerifiedName, 128),
		QualityRating: clip(raw.QualityRating, 16), CodeVerificationStatus: clip(raw.CodeVerificationStatus, 32),
		NameStatus: clip(raw.NameStatus, 32), MessagingLimitTier: clip(raw.MessagingLimitTier, 32),
		Status: clip(raw.Status, 32), PlatformType: clip(raw.PlatformType, 32)}, nil
}

// RegisterNumber registra o numero na Cloud API com o PIN de verificacao em duas etapas
// (6 digitos, definido pelo dono do numero). Sem isso o numero nao envia nem recebe.
func (p *Provider) RegisterNumber(ctx context.Context, cred channel.Credentials, pin string) error {
	pin = strings.TrimSpace(pin)
	if len(pin) != 6 || digitsOnly(pin) != pin {
		return errors.New("meta whatsapp: pin must have 6 digits")
	}
	secrets, err := credentialsOf(cred)
	if err != nil {
		return err
	}
	version, err := graphVersion(cred.Config)
	if err != nil {
		return err
	}
	phoneID := phoneNumberID(cred.Config, "")
	if phoneID == "" {
		return errInvalidConfig
	}
	return p.doJSON(ctx, cred.Config, secrets.AccessToken, http.MethodPost, "/"+version+"/"+phoneID+"/register",
		map[string]string{"messaging_product": "whatsapp", "pin": pin}, nil)
}

// SubscribeWebhooks assina o app no WABA. No modo waba_override envia tambem a URL de
// callback e o verify token, para este WABA usar o webhook do Omni sem mexer no app inteiro.
func (p *Provider) SubscribeWebhooks(ctx context.Context, cred channel.Credentials, callbackURL string) error {
	secrets, err := credentialsOf(cred)
	if err != nil {
		return err
	}
	version, err := graphVersion(cred.Config)
	if err != nil {
		return err
	}
	wabaID := strings.TrimSpace(cred.Config["wabaId"])
	if wabaID == "" {
		return errInvalidConfig
	}
	var body any
	if strings.TrimSpace(cred.Config["webhookMode"]) != "account_callback" {
		callbackURL = strings.TrimSpace(callbackURL)
		if !strings.HasPrefix(callbackURL, "https://") || secrets.VerifyToken == "" {
			return errors.New("meta whatsapp: public https callback required")
		}
		body = map[string]string{"override_callback_uri": callbackURL, "verify_token": secrets.VerifyToken}
	}
	return p.doJSON(ctx, cred.Config, secrets.AccessToken, http.MethodPost, "/"+version+"/"+wabaID+"/subscribed_apps", body, nil)
}
