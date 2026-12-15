package omnichannel

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// Espera da midia (2026-12-15): a pessoa manda audio, foto ou arquivo e a IA respondia antes da
// transcricao/leitura terminar, sem saber o conteudo. Agora o dispatch espera a midia do lote
// ficar pronta (baixada e, se a versao analisa, analisada) por ate aiMediaWaitMax; depois segue
// com o que houver (o historico avisa que a midia nao pode ser lida).
const (
	aiMediaWaitMax  = 60 * time.Second
	aiMediaWaitStep = 4 * time.Second
)

// MediaPendingForMessages diz se alguma midia recebida no lote ainda esta sendo baixada ou lida.
func (s *Store) MediaPendingForMessages(ctx context.Context, accountID string, messageIDs []string) (bool, error) {
	if len(messageIDs) == 0 {
		return false, nil
	}
	var pending bool
	err := s.pool.QueryRow(ctx, `select exists(
		select 1 from messaging.messages message
		where message.account_id = $1::uuid and message.id = any($2::uuid[])
		  and message.direction = 'INBOUND' and message.message_type <> 'TEXT'
		  and (coalesce(message.metadata_json->>'mediaState', '') not in ('ready', 'failed')
		       and message.media_storage_key is null
		    or exists(select 1 from messaging.media_analyses analysis
		       where analysis.account_id = message.account_id and analysis.message_id = message.id
		         and analysis.status in ('queued', 'processing'))))`, accountID, messageIDs).Scan(&pending)
	return pending, err
}

// DeferAIDispatchForMedia agenda o mesmo dispatch (mesma geracao) para daqui a pouco, com um
// job novo no outbox. O dispatch continua na fila: mensagem nova da pessoa troca a geracao e
// o job adiado vira no-op, como qualquer outro.
func (s *Store) DeferAIDispatchForMedia(ctx context.Context, dispatch AIDispatchRecord, delay time.Duration) error {
	runAfter := time.Now().UTC().Add(delay)
	payload, err := json.Marshal(aiDispatchJobPayload{DispatchID: dispatch.ID, Generation: dispatch.Generation})
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `insert into messaging.outbox
		(account_id, ordering_key, idempotency_key, kind, payload, max_attempts, run_after)
		values ($1::uuid, $2, $3, $4, $5::jsonb, 5, $6)
		on conflict (account_id, idempotency_key) do nothing`,
		dispatch.AccountID, aiDispatchOrderingKey(dispatch.ConversationID),
		fmt.Sprintf("ai-dispatch:%s:%d:media:%d", dispatch.ID, dispatch.Generation, runAfter.Unix()),
		AIDispatchJobKind, payload, runAfter)
	return err
}

func shouldWaitForMedia(dispatch AIDispatchRecord, now time.Time) bool {
	return now.Sub(dispatch.CreatedAt) < aiMediaWaitMax
}

// Espera depois de midia sem texto (2026-12-15, pedido do usuario): a pessoa manda uma foto e
// em seguida grava um audio explicando ("ta vendo essa foto? nao quero nada parecido"). A IA
// respondia a foto sozinha. Agora, com o livro ligado, se a ultima mensagem da pessoa e
// foto, video ou arquivo sem legenda, o dispatch espera mediaWaitSeconds (livro) contados da
// chegada dela. Mensagem nova troca a geracao e o dispatch adiado vira no-op, como sempre.
const playbookMediaWaitMax = 120

// MediaFollowUpWait devolve quanto ainda falta esperar (0 = responder agora).
func (s *Store) MediaFollowUpWait(ctx context.Context, dispatch AIDispatchRecord, now time.Time) (time.Duration, error) {
	var seconds int
	var messageType, text string
	var receivedAt *time.Time
	err := s.pool.QueryRow(ctx, `select
			case when coalesce(v.playbook->>'enabled', '') = 'true'
			      and jsonb_typeof(v.playbook->'mediaWaitSeconds') = 'number'
			     then least(greatest((v.playbook->>'mediaWaitSeconds')::numeric::int, 0), $4) else 0 end,
			coalesce(m.message_type, ''), coalesce(nullif(trim(m.content), ''), trim(m.media_caption), ''),
			m.created_at
		from messaging.ai_agent_versions v
		left join lateral (select message_type, content, media_caption, created_at
			from messaging.messages
			where account_id = v.account_id and conversation_id = $2::uuid and direction = 'INBOUND'
			order by created_at desc, id desc limit 1) m on true
		where v.account_id = $1::uuid and v.id = $3::uuid`,
		dispatch.AccountID, dispatch.ConversationID, dispatch.AgentVersionID, playbookMediaWaitMax).
		Scan(&seconds, &messageType, &text, &receivedAt)
	if err != nil || receivedAt == nil {
		return 0, err
	}
	return mediaFollowUpRemaining(seconds, messageType, text, *receivedAt, now), nil
}

func mediaFollowUpRemaining(seconds int, messageType, text string, receivedAt, now time.Time) time.Duration {
	if seconds <= 0 || text != "" {
		return 0
	}
	switch messageType {
	case "IMAGE", "VIDEO", "DOCUMENT":
	default:
		return 0
	}
	remaining := receivedAt.Add(time.Duration(seconds) * time.Second).Sub(now)
	if remaining < 0 {
		return 0
	}
	return remaining
}
