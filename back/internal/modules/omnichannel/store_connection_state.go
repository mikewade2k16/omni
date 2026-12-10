package omnichannel

import (
	"context"
	"strings"
)

// Fontes do estado de conexao gravado (migration 0337).
const (
	connectionSourceWebhook     = "webhook"
	connectionSourceStatusCheck = "status_check"
)

// RecordInstanceConnection grava o ultimo estado de conexao observado da instancia. Barato:
// so escreve quando o estado muda ou a ultima observacao tem mais de 60 s, entao o poll de
// status do painel (varios usuarios) nao vira uma escrita por requisicao.
func (s *Store) RecordInstanceConnection(ctx context.Context, accountID, instanceID string, connected bool, source string) error {
	accountID = strings.TrimSpace(accountID)
	instanceID = strings.TrimSpace(instanceID)
	if accountID == "" || instanceID == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `insert into messaging.whatsapp_instance_connection_state
		(instance_id, account_id, connected, source)
		values ($2::uuid, $1::uuid, $3, $4)
		on conflict (instance_id) do update set
			connected = excluded.connected,
			source = excluded.source,
			observed_at = now(),
			changed_at = case when messaging.whatsapp_instance_connection_state.connected <> excluded.connected
				then now() else messaging.whatsapp_instance_connection_state.changed_at end
		where messaging.whatsapp_instance_connection_state.connected <> excluded.connected
		   or messaging.whatsapp_instance_connection_state.observed_at < now() - interval '60 seconds'`,
		accountID, instanceID, connected, source)
	return err
}
