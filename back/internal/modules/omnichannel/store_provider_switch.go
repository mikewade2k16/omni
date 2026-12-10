package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrProviderNotConfigured: a troca para um provider sem credencial guardada (ex.: ativar a
// API oficial antes de preencher token/app secret). A UI abre o formulario em vez de falhar.
var ErrProviderNotConfigured = errors.New("omnichannel: provider not configured for instance")

// InstanceNameByID devolve o nome canonico (instance_scope_key) da instancia da conta.
func (s *Store) InstanceNameByID(ctx context.Context, accountID, instanceID string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `select instance_name from messaging.whatsapp_instances
		where account_id=$1::uuid and id=$2::uuid`, accountID, instanceID).Scan(&name)
	return name, err
}

type instanceProviderState struct {
	Provider     string
	InstanceName string
	Config       map[string]string
	Ciphertext   string // credencial ATIVA (do provider atual)
	MetaParked   string // credencial Meta guardada (quando a instancia nao esta na Meta)
	AccountSlug  string
}

// LoadInstanceProviderState le provider, config e as credenciais ativa/guardada da Meta.
func (s *Store) LoadInstanceProviderState(ctx context.Context, accountID, instanceID string) (instanceProviderState, error) {
	var out instanceProviderState
	var raw []byte
	err := s.pool.QueryRow(ctx, `select i.provider, i.instance_name, i.provider_config,
			coalesce(i.credentials_ciphertext,''), coalesce(pc.credentials_ciphertext,''), coalesce(a.slug,'')
		from messaging.whatsapp_instances i
		join core.accounts a on a.id = i.account_id
		left join messaging.whatsapp_instance_provider_credentials pc
			on pc.account_id = i.account_id and pc.instance_id = i.id and pc.provider = 'meta_whatsapp_cloud'
		where i.account_id=$1::uuid and i.id=$2::uuid`, accountID, instanceID).
		Scan(&out.Provider, &out.InstanceName, &raw, &out.Ciphertext, &out.MetaParked, &out.AccountSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return instanceProviderState{}, ErrNotFound
	}
	if err != nil {
		return instanceProviderState{}, err
	}
	out.Config = decodeStringMap(raw)
	return out, nil
}

// MetaCiphertext devolve a credencial Meta valida para a instancia: a ativa quando ela esta
// na Meta, senao a guardada (configurada mas ainda nao ativada).
func (st instanceProviderState) MetaCiphertext() string {
	if st.Provider == "meta_whatsapp_cloud" && strings.TrimSpace(st.Ciphertext) != "" {
		return st.Ciphertext
	}
	return st.MetaParked
}

// SaveMetaCloudConfig grava a config publica e GUARDA a credencial Meta; so substitui a
// credencial ativa quando a instancia ja esta na Meta. Uma instancia na Evolution continua
// funcionando ate a troca explicita (SwitchInstanceProvider).
func (s *Store) SaveMetaCloudConfig(ctx context.Context, accountID, instanceID, actorUserID string, config map[string]string, ciphertext string) error {
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `update messaging.whatsapp_instances set
			provider_config = provider_config || $3::jsonb,
			credentials_ciphertext = case when provider='meta_whatsapp_cloud' then $4 else credentials_ciphertext end,
			updated_at = now()
		where account_id=$1::uuid and id=$2::uuid`, accountID, instanceID, string(raw), ciphertext)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `insert into messaging.whatsapp_instance_provider_credentials
			(account_id, instance_id, provider, credentials_ciphertext)
		values ($1::uuid, $2::uuid, 'meta_whatsapp_cloud', $3)
		on conflict (account_id, instance_id, provider) do update
			set credentials_ciphertext = excluded.credentials_ciphertext, updated_at = now()`,
		accountID, instanceID, ciphertext); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]string{"instanceId": instanceID, "phoneNumberId": config["phoneNumberId"]})
	if _, err := tx.Exec(ctx, `insert into messaging.audit_events (account_id, actor_user_id, event_type, payload_json)
		values ($1::uuid, nullif($2,'')::uuid, 'WHATSAPP_INSTANCE_CLOUD_CONFIGURED', $3::jsonb)`,
		accountID, actorUserID, string(payload)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SwitchInstanceProvider troca o provider ativo da instancia na mesma transacao: guarda a
// credencial de quem sai, restaura a de quem entra e audita. expected protege contra duas
// abas trocando ao mesmo tempo (409). Conversas e historico nao mudam.
func (s *Store) SwitchInstanceProvider(ctx context.Context, accountID, instanceID, actorUserID, expected, target string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var current, active string
	var raw []byte
	err = tx.QueryRow(ctx, `select provider, coalesce(credentials_ciphertext,''), provider_config
		from messaging.whatsapp_instances where account_id=$1::uuid and id=$2::uuid for update`,
		accountID, instanceID).Scan(&current, &active, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if expected != "" && expected != current {
		return ErrConflict
	}
	if current == target {
		return tx.Commit(ctx)
	}
	var restored *string
	err = tx.QueryRow(ctx, `select credentials_ciphertext from messaging.whatsapp_instance_provider_credentials
		where account_id=$1::uuid and instance_id=$2::uuid and provider=$3`, accountID, instanceID, target).Scan(&restored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if target == "meta_whatsapp_cloud" {
		cfg := decodeStringMap(raw)
		if restored == nil || strings.TrimSpace(*restored) == "" || strings.TrimSpace(cfg["phoneNumberId"]) == "" {
			return ErrProviderNotConfigured
		}
	}
	if _, err := tx.Exec(ctx, `insert into messaging.whatsapp_instance_provider_credentials
			(account_id, instance_id, provider, credentials_ciphertext)
		values ($1::uuid, $2::uuid, $3, nullif($4,''))
		on conflict (account_id, instance_id, provider) do update
			set credentials_ciphertext = coalesce(excluded.credentials_ciphertext, whatsapp_instance_provider_credentials.credentials_ciphertext),
				updated_at = now()`, accountID, instanceID, current, active); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update messaging.whatsapp_instances
		set provider=$3, credentials_ciphertext=$4, updated_at=now()
		where account_id=$1::uuid and id=$2::uuid`, accountID, instanceID, target, restored); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]string{"instanceId": instanceID, "from": current, "to": target})
	if _, err := tx.Exec(ctx, `insert into messaging.audit_events (account_id, actor_user_id, event_type, payload_json)
		values ($1::uuid, nullif($2,'')::uuid, 'WHATSAPP_INSTANCE_PROVIDER_CHANGED', $3::jsonb)`,
		accountID, actorUserID, string(payload)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// storedCredential e uma credencial guardada de um numero ativo (para conferir o desafio do
// webhook sem depender de qual provider o numero usa agora).
type storedCredential struct {
	Ciphertext string
	Config     map[string]string
}

// ListStoredProviderCredentials devolve as credenciais guardadas do provider para os numeros
// ativos da conta. Sempre filtrado pela conta; limite defensivo.
func (s *Store) ListStoredProviderCredentials(ctx context.Context, accountID, provider string) ([]storedCredential, error) {
	rows, err := s.pool.Query(ctx, `select pc.credentials_ciphertext, i.provider_config
		from messaging.whatsapp_instance_provider_credentials pc
		join messaging.whatsapp_instances i on i.account_id = pc.account_id and i.id = pc.instance_id
		where pc.account_id = $1::uuid and pc.provider = $2 and i.is_active
		  and coalesce(pc.credentials_ciphertext, '') <> ''
		order by i.instance_name
		limit 50`, accountID, provider)
	if err != nil {
		return nil, fmt.Errorf("list stored credentials: %w", err)
	}
	defer rows.Close()
	var out []storedCredential
	for rows.Next() {
		var item storedCredential
		var rawConfig []byte
		if err := rows.Scan(&item.Ciphertext, &rawConfig); err != nil {
			return nil, fmt.Errorf("scan stored credential: %w", err)
		}
		item.Config = decodeStringMap(rawConfig)
		out = append(out, item)
	}
	return out, rows.Err()
}
