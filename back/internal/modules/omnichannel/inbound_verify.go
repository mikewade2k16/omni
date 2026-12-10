package omnichannel

import (
	"context"
	"net/http"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
)

// Autenticacao do webhook de entrada: assinatura do corpo, desafio de inscricao e a
// credencial de cada numero. Separado de service_inbound.go (ingestao).

// Verify autentica a requisicao via provider.VerifyWebhook, com a credencial resolvida por
// conta+provider (decifrada pelo secretbox). Falha => ErrUnauthorized (401). O erro do
// provider NUNCA carrega o body (canonico §10).
//
// ORDEM (deviacao documentada da C3): resolver a conta precede a verificacao, porque a
// credencial e POR INSTANCIA (D-A) — sem a conta nao ha o que comparar. E o mesmo padrao
// do site/http_ingest.go (resolve a source, depois valida a assinatura). O token global de
// env do legado permitia verificar antes; o modelo multi-provider por conta nao.
func (s *InboundService) Verify(ctx context.Context, accountID, providerKey string, hdr http.Header, body []byte) error {
	provider, err := s.registry.Get(providerKey)
	if err != nil {
		return ErrNotFound
	}
	// Corpo com varios numeros (Meta): a assinatura precisa valer para a credencial de CADA
	// um. Sem isso, quem tem o segredo de um numero injetaria eventos em outro da mesma conta.
	if multi, ok := provider.(channel.WebhookInstanceKeysResolver); ok && len(body) > 0 {
		if keys := multi.WebhookInstanceKeys(body); len(keys) > 1 {
			for _, key := range keys {
				cred, err := s.credentialsForKey(ctx, accountID, providerKey, key)
				if err != nil {
					return err
				}
				if err := provider.VerifyWebhook(hdr, body, cred); err != nil {
					return ErrUnauthorized
				}
			}
			return nil
		}
	}
	cred, err := s.resolveCredentials(ctx, accountID, providerKey, body)
	if err != nil {
		return err
	}
	if err := provider.VerifyWebhook(hdr, body, cred); err != nil {
		// Nao propaga o erro do provider (pode conter detalhe de header): resposta generica.
		return ErrUnauthorized
	}
	return nil
}

// VerifyChallenge handles provider subscription handshakes without exposing
// credentials or letting a query parameter select a tenant. Providers that do
// not implement the optional challenge contract are treated as out of scope.
func (s *InboundService) VerifyChallenge(ctx context.Context, accountID, providerKey string, query map[string]string) (string, error) {
	provider, err := s.registry.Get(providerKey)
	if err != nil {
		return "", ErrNotFound
	}
	verifier, ok := provider.(channel.WebhookChallengeVerifier)
	if !ok {
		return "", ErrNotFound
	}
	// API oficial: o desafio chega ao ligar o webhook, inclusive ANTES da troca de provider
	// (o numero ainda esta na Evolution). Confere o verify token contra as credenciais da Meta
	// guardadas de cada numero ativo da conta; vale se uma delas bater.
	if providerKey == "meta_whatsapp_cloud" {
		candidates, err := s.store.ListStoredProviderCredentials(ctx, accountID, providerKey)
		if err != nil {
			return "", err
		}
		for _, candidate := range candidates {
			cred, err := s.decryptCredential(accountID, providerKey, candidate.Ciphertext, candidate.Config)
			if err != nil {
				return "", err
			}
			if challenge, err := verifier.VerifyWebhookChallenge(query, cred); err == nil {
				return challenge, nil
			}
		}
		return "", ErrUnauthorized
	}
	cred, err := s.resolveCredentials(ctx, accountID, providerKey, nil)
	if err != nil {
		return "", err
	}
	challenge, err := verifier.VerifyWebhookChallenge(query, cred)
	if err != nil {
		return "", ErrUnauthorized
	}
	return challenge, nil
}

// resolveCredentials monta as Credentials de (conta, provider): pega a instancia da conta
// com credentials_ciphertext preenchido e decifra pelo secretbox. Sem ciphertext (ex.:
// mock) => Credentials vazio. A chave crua NUNCA vai a log nem volta ao front.
func (s *InboundService) resolveCredentials(ctx context.Context, accountID, providerKey string, body []byte) (channel.Credentials, error) {
	instanceKey := ""
	if provider, err := s.registry.Get(providerKey); err == nil {
		if resolver, ok := provider.(channel.WebhookInstanceResolver); ok && len(body) > 0 {
			instanceKey = resolver.WebhookInstanceKey(body)
		}
	}
	return s.credentialsForKey(ctx, accountID, providerKey, instanceKey)
}

// credentialsForKey decifra a credencial ativa da instancia indicada (vazio = a padrao).
func (s *InboundService) credentialsForKey(ctx context.Context, accountID, providerKey, instanceKey string) (channel.Credentials, error) {
	cipherText, config, found, err := s.store.FindProviderCredentialForKey(ctx, accountID, providerKey, instanceKey)
	if err != nil {
		return channel.Credentials{}, err
	}
	if !found {
		return channel.Credentials{Config: config}, nil
	}
	return s.decryptCredential(accountID, providerKey, cipherText, config)
}

func (s *InboundService) decryptCredential(accountID, providerKey, cipherText string, config map[string]string) (channel.Credentials, error) {
	cred := channel.Credentials{Config: config}
	if strings.TrimSpace(cipherText) == "" || s.secretBox == nil {
		return cred, nil
	}
	token, err := s.secretBox.Decrypt(cipherText)
	if err != nil {
		// Falha ao decifrar e erro operacional (chave errada/dado adulterado). NUNCA
		// vaza o ciphertext nem a chave; loga so o identificador da conta.
		if s.logger != nil {
			s.logger.Error("omnichannel_credential_decrypt_failed", "account_id", accountID, "provider", providerKey)
		}
		return channel.Credentials{}, err
	}
	cred.Token = token
	return cred, nil
}
