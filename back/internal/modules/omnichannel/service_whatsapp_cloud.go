package omnichannel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
	meta_whatsapp "github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel/meta_whatsapp"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// Versao da Graph API usada quando a tela nao informa uma. Editavel por numero.
const defaultGraphVersion = "v24.0"

// ErrProviderCall embrulha a falha de uma chamada a Meta com o codigo seguro (meta_190 etc.)
// para a UI explicar o que fazer. Nunca carrega texto do provider.
type ProviderCallError struct {
	Code   string
	Status int
}

func (e *ProviderCallError) Error() string { return "omnichannel: provider call failed " + e.Code }

type WhatsAppCloudService struct {
	store         *Store
	registry      *channel.Registry
	box           *secretbox.Box
	publicBaseURL string
}

func NewWhatsAppCloudService(store *Store, registry *channel.Registry, box *secretbox.Box) *WhatsAppCloudService {
	return &WhatsAppCloudService{store: store, registry: registry, box: box,
		publicBaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("OMNI_PUBLIC_WEBHOOK_BASE_URL")), "/")}
}

func (s *WhatsAppCloudService) requireManage(ctx context.Context, accountID string, caller Caller, instanceID string) error {
	if !omnichannelUUIDPattern.MatchString(strings.TrimSpace(instanceID)) {
		return ErrNotFound
	}
	_, err := s.store.RequireInstanceAccess(ctx, accountID, caller.UserID, instanceID,
		"omnichannel.instances.manage", InstanceGrantManage)
	return err
}

// Configure grava os dados da API oficial. Segredos em branco mantem os ja guardados (editar
// o WABA nao obriga a colar o token de novo); verify token em branco e gerado aqui e devolvido
// UMA vez para o usuario colar no painel da Meta.
func (s *WhatsAppCloudService) Configure(ctx context.Context, accountID string, caller Caller, instanceID string, in MetaCloudConfigInput) (MetaCloudConfigView, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return MetaCloudConfigView{}, err
	}
	if s.box == nil {
		return MetaCloudConfigView{}, errors.New("omnichannel: secretbox nao inicializado")
	}
	graphVersion := strings.TrimSpace(in.GraphVersion)
	if graphVersion == "" {
		graphVersion = defaultGraphVersion
	}
	webhookMode := strings.TrimSpace(in.WebhookMode)
	if webhookMode == "" {
		webhookMode = "waba_override"
	}
	if strings.TrimSpace(in.WABAID) == "" || strings.TrimSpace(in.PhoneNumberID) == "" ||
		!meta_whatsapp.ValidateGraphVersion(graphVersion) ||
		(webhookMode != "waba_override" && webhookMode != "account_callback") ||
		!numericID(in.WABAID) || !numericID(in.PhoneNumberID) {
		return MetaCloudConfigView{}, ErrInvalidBody
	}
	state, err := s.store.LoadInstanceProviderState(ctx, accountID, instanceID)
	if err != nil {
		return MetaCloudConfigView{}, err
	}
	secrets := map[string]string{}
	if existing := state.MetaCiphertext(); strings.TrimSpace(existing) != "" {
		if plain, decErr := s.box.Decrypt(existing); decErr == nil {
			_ = json.Unmarshal([]byte(plain), &secrets)
		}
	}
	merge := func(key, value string) {
		if v := strings.TrimSpace(value); v != "" {
			secrets[key] = v
		}
	}
	merge("accessToken", in.AccessToken)
	merge("appSecret", in.AppSecret)
	merge("verifyToken", in.VerifyToken)
	generated := ""
	if secrets["verifyToken"] == "" {
		generated = randomToken()
		secrets["verifyToken"] = generated
	}
	if secrets["accessToken"] == "" || secrets["appSecret"] == "" {
		return MetaCloudConfigView{}, ErrInvalidBody
	}
	plain, err := json.Marshal(secrets)
	if err != nil {
		return MetaCloudConfigView{}, err
	}
	ciphertext, err := s.box.Encrypt(string(plain))
	if err != nil {
		return MetaCloudConfigView{}, err
	}
	config := map[string]string{"wabaId": strings.TrimSpace(in.WABAID), "phoneNumberId": strings.TrimSpace(in.PhoneNumberID),
		"businessPortfolioId": strings.TrimSpace(in.BusinessPortfolioID), "appId": strings.TrimSpace(in.AppID),
		"graphVersion": graphVersion, "webhookMode": webhookMode}
	if err := s.store.SaveMetaCloudConfig(ctx, accountID, instanceID, caller.UserID, config, ciphertext); err != nil {
		return MetaCloudConfigView{}, err
	}
	view, err := s.view(ctx, accountID, instanceID)
	view.GeneratedVerifyToken = generated
	return view, err
}

func (s *WhatsAppCloudService) GetConfig(ctx context.Context, accountID string, caller Caller, instanceID string) (MetaCloudConfigView, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return MetaCloudConfigView{}, err
	}
	return s.view(ctx, accountID, instanceID)
}

func (s *WhatsAppCloudService) view(ctx context.Context, accountID, instanceID string) (MetaCloudConfigView, error) {
	st, err := s.store.LoadInstanceProviderState(ctx, accountID, instanceID)
	if err != nil {
		return MetaCloudConfigView{}, err
	}
	out := MetaCloudConfigView{InstanceID: instanceID, Provider: st.Provider, Active: st.Provider == "meta_whatsapp_cloud",
		WABAID: st.Config["wabaId"], PhoneNumberID: st.Config["phoneNumberId"], BusinessPortfolioID: st.Config["businessPortfolioId"],
		AppID: st.Config["appId"], GraphVersion: firstNonEmpty(st.Config["graphVersion"], defaultGraphVersion),
		WebhookMode:    firstNonEmpty(st.Config["webhookMode"], "waba_override"),
		CredentialsSet: strings.TrimSpace(st.MetaCiphertext()) != ""}
	out.Configured = out.CredentialsSet && out.PhoneNumberID != "" && out.WABAID != ""
	out.WebhookPath = "/v1/webhooks/omnichannel/meta_whatsapp_cloud/" + st.AccountSlug
	if s.publicBaseURL != "" {
		out.WebhookURL = s.publicBaseURL + out.WebhookPath
	}
	return out, nil
}

// metaCredentials resolve provider + credencial Meta (ativa ou guardada) para as operacoes
// de preparo do numero, que podem rodar ANTES da troca.
func (s *WhatsAppCloudService) metaCredentials(ctx context.Context, accountID, instanceID string) (channel.CloudNumberAdmin, channel.Credentials, error) {
	st, err := s.store.LoadInstanceProviderState(ctx, accountID, instanceID)
	if err != nil {
		return nil, channel.Credentials{}, err
	}
	provider, err := s.registry.Get("meta_whatsapp_cloud")
	if err != nil {
		return nil, channel.Credentials{}, ErrProviderUnsupported
	}
	admin, ok := provider.(channel.CloudNumberAdmin)
	if !ok {
		return nil, channel.Credentials{}, ErrProviderUnsupported
	}
	cipher := st.MetaCiphertext()
	if s.box == nil || strings.TrimSpace(cipher) == "" || strings.TrimSpace(st.Config["phoneNumberId"]) == "" {
		return nil, channel.Credentials{}, ErrProviderNotConfigured
	}
	token, err := s.box.Decrypt(cipher)
	if err != nil {
		return nil, channel.Credentials{}, err
	}
	cfg := st.Config
	if strings.TrimSpace(cfg["graphVersion"]) == "" {
		cfg["graphVersion"] = defaultGraphVersion
	}
	return admin, channel.Credentials{Token: token, Config: cfg}, nil
}

// Check e o "Testar conexao": consulta o numero na Meta com a credencial salva.
func (s *WhatsAppCloudService) Check(ctx context.Context, accountID string, caller Caller, instanceID string) (channel.NumberHealth, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return channel.NumberHealth{}, err
	}
	admin, cred, err := s.metaCredentials(ctx, accountID, instanceID)
	if err != nil {
		return channel.NumberHealth{}, err
	}
	health, err := admin.NumberHealth(ctx, cred)
	if err != nil {
		return channel.NumberHealth{}, providerCallError(err)
	}
	return health, nil
}

func (s *WhatsAppCloudService) Register(ctx context.Context, accountID string, caller Caller, instanceID string, in MetaCloudRegisterInput) error {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return err
	}
	pin := strings.TrimSpace(in.PIN)
	if len(pin) != 6 || !numericID(pin) {
		return ErrInvalidBody
	}
	admin, cred, err := s.metaCredentials(ctx, accountID, instanceID)
	if err != nil {
		return err
	}
	if err := admin.RegisterNumber(ctx, cred, pin); err != nil {
		return providerCallError(err)
	}
	return nil
}

func (s *WhatsAppCloudService) Subscribe(ctx context.Context, accountID string, caller Caller, instanceID string) (MetaCloudSubscribeView, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return MetaCloudSubscribeView{}, err
	}
	view, err := s.view(ctx, accountID, instanceID)
	if err != nil {
		return MetaCloudSubscribeView{}, err
	}
	if view.WebhookMode == "waba_override" && view.WebhookURL == "" {
		return MetaCloudSubscribeView{}, ErrPublicURLMissing
	}
	admin, cred, err := s.metaCredentials(ctx, accountID, instanceID)
	if err != nil {
		return MetaCloudSubscribeView{}, err
	}
	if err := admin.SubscribeWebhooks(ctx, cred, view.WebhookURL); err != nil {
		return MetaCloudSubscribeView{}, providerCallError(err)
	}
	return MetaCloudSubscribeView{Subscribed: true, WebhookURL: view.WebhookURL, WebhookMode: view.WebhookMode}, nil
}

// SwitchProvider troca a API ativa do numero (Evolution <-> Cloud). Somente providers de
// WhatsApp registrados; mock so existe para teste e nao e alvo de troca pela tela.
func (s *WhatsAppCloudService) SwitchProvider(ctx context.Context, accountID string, caller Caller, instanceID string, in ProviderSwitchInput) (MetaCloudConfigView, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return MetaCloudConfigView{}, err
	}
	target := strings.TrimSpace(in.Provider)
	if (target != "evolution" && target != "meta_whatsapp_cloud" && target != "waha") || !s.registry.Has(target) {
		return MetaCloudConfigView{}, ErrProviderUnsupported
	}
	if err := s.store.SwitchInstanceProvider(ctx, accountID, instanceID, caller.UserID,
		strings.TrimSpace(in.ExpectedProvider), target); err != nil {
		return MetaCloudConfigView{}, err
	}
	return s.view(ctx, accountID, instanceID)
}

func (s *WhatsAppCloudService) Templates(ctx context.Context, accountID string, caller Caller, instanceID string) ([]WhatsAppTemplateView, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return nil, err
	}
	return s.store.ListWhatsAppTemplates(ctx, accountID, instanceID)
}

func (s *WhatsAppCloudService) SyncTemplates(ctx context.Context, accountID string, caller Caller, instanceID string) ([]WhatsAppTemplateView, error) {
	if err := s.requireManage(ctx, accountID, caller, instanceID); err != nil {
		return nil, err
	}
	_, cred, err := s.metaCredentials(ctx, accountID, instanceID)
	if err != nil {
		return nil, err
	}
	provider, err := s.registry.Get("meta_whatsapp_cloud")
	if err != nil {
		return nil, ErrProviderUnsupported
	}
	templateProvider, ok := provider.(channel.TemplateProvider)
	if !ok {
		return nil, ErrProviderUnsupported
	}
	items, err := templateProvider.ListTemplates(ctx, cred)
	if err != nil {
		return nil, providerCallError(err)
	}
	if err := s.store.UpsertWhatsAppTemplates(ctx, accountID, instanceID, items); err != nil {
		return nil, err
	}
	return s.store.ListWhatsAppTemplates(ctx, accountID, instanceID)
}

// ErrPublicURLMissing: o modo waba_override precisa de URL publica https
// (OMNI_PUBLIC_WEBHOOK_BASE_URL). Localmente, um tunel https resolve.
var ErrPublicURLMissing = errors.New("omnichannel: public webhook url not configured")

func providerCallError(err error) error {
	status, _ := channel.ErrorHTTPStatus(err)
	return &ProviderCallError{Code: channel.ErrorProviderCode(err), Status: status}
}

func numericID(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 32 {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func randomToken() string {
	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	return hex.EncodeToString(raw)
}
