package meta_whatsapp

import (
	"context"
	"sync"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

var _ channel.SessionManager = (*Provider)(nil)

// A API oficial nao tem QR nem sessao de aparelho. Para o painel e o monitor de conexao,
// "conectado" = o token e o numero respondem na Graph API. O resultado fica 60 s em cache por
// numero: o painel consulta o status com frequencia e cada consulta seria uma chamada a Meta.
const healthCacheTTL = 60 * time.Second

type healthEntry struct {
	at        time.Time
	connected bool
	phone     string
}

var healthCache sync.Map // phone_number_id -> healthEntry

func (p *Provider) Status(ctx context.Context, cred channel.Credentials, instanceName string) (channel.SessionState, error) {
	phoneID := phoneNumberID(cred.Config, instanceName)
	if cached, ok := healthCache.Load(phoneID); ok {
		entry := cached.(healthEntry)
		if time.Since(entry.at) < healthCacheTTL {
			return channel.SessionState{Connected: entry.connected, PhoneNumber: entry.phone}, nil
		}
	}
	health, err := p.NumberHealth(ctx, cred)
	entry := healthEntry{at: time.Now(), connected: err == nil && health.Connected(), phone: digitsOnly(health.DisplayPhoneNumber)}
	if phoneID != "" {
		healthCache.Store(phoneID, entry)
	}
	// Falha da Meta vira "desconectado" (o monitor alerta), nunca erro de sessao: o painel
	// mostra o estado em vez de quebrar.
	return channel.SessionState{Connected: entry.connected, PhoneNumber: entry.phone}, nil
}

// Connect na API oficial e so reconferir: nao ha QR. O cache e ignorado para refletir na hora
// um token recem-trocado.
func (p *Provider) Connect(ctx context.Context, cred channel.Credentials, instanceName string) (channel.SessionState, error) {
	healthCache.Delete(phoneNumberID(cred.Config, instanceName))
	return p.Status(ctx, cred, instanceName)
}

// Logout nao desregistra o numero na Meta (seria destrutivo e exigiria novo registro com
// PIN). Para sair da API oficial, o painel usa "Voltar para o WhatsApp por QR".
func (p *Provider) Logout(context.Context, channel.Credentials, string) error {
	return errUnsupportedAction
}
