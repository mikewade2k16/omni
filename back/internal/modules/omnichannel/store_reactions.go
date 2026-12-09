package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Reacoes ficam em messaging.messages.metadata_json.reactions (fonte autoritativa no banco).
// O shape e o que o front ja consome: items[{actorKey, actorUserId, actorName, actorJid,
// emoji, updatedAt, source}] + summary{emoji: n}. Um ator tem no maximo UMA reacao por
// mensagem: trocar substitui, emoji vazio remove.

// selfReactionActorKey identifica a propria conta (aparelho pareado ou painel). O painel e o
// aparelho sao o mesmo "eu" no WhatsApp, entao o eco de uma reacao enviada pelo painel
// substitui a linha ja gravada em vez de duplica-la.
const selfReactionActorKey = "wa:self"

type reactionActor struct {
	Key    string
	UserID string
	Name   string
	JID    string
	Source string // whatsapp | agent
}

func reactionActorForProvider(fromMe bool, actorExternalID string) reactionActor {
	if fromMe {
		return reactionActor{Key: selfReactionActorKey, Source: "whatsapp"}
	}
	id := strings.ToLower(strings.TrimSpace(actorExternalID))
	return reactionActor{Key: "wa:" + id, JID: strings.TrimSpace(actorExternalID), Source: "whatsapp"}
}

// applyMessageReactionTx aplica a reacao na mensagem alvo (conta + instancia + id externo).
// Devolve o id interno e se algo mudou. Mensagem alvo desconhecida nao e erro: o evento so
// fica na trilha de dedupe. Reacao mais antiga que a ja gravada do mesmo ator e ignorada
// (eventos podem chegar fora de ordem).
func (s *Store) applyMessageReactionTx(ctx context.Context, tx pgx.Tx, accountID, instanceScopeKey,
	externalMessageID string, actor reactionActor, emoji string, at time.Time) (string, bool, error) {
	externalMessageID = strings.TrimSpace(externalMessageID)
	if externalMessageID == "" || strings.TrimSpace(actor.Key) == "" {
		return "", false, nil
	}
	var messageID string
	var raw []byte
	err := tx.QueryRow(ctx, `select id::text, metadata_json
		from messaging.messages
		where account_id = $1::uuid and instance_scope_key = $2 and external_message_id = $3
		for update`, accountID, instanceScopeKey, externalMessageID).Scan(&messageID, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	metadata := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &metadata)
		if metadata == nil {
			metadata = map[string]any{}
		}
	}
	reactions, _ := metadata["reactions"].(map[string]any)
	rawItems, _ := reactions["items"].([]any)

	emoji = strings.TrimSpace(emoji)
	kept := make([]any, 0, len(rawItems)+1)
	previousEmoji := ""
	for _, rawItem := range rawItems {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		if key, _ := item["actorKey"].(string); key == actor.Key {
			previousEmoji, _ = item["emoji"].(string)
			if updated, _ := item["updatedAt"].(string); updated != "" {
				if t, perr := time.Parse(time.RFC3339Nano, updated); perr == nil && t.After(at) {
					return messageID, false, nil // evento atrasado: o estado atual e mais novo
				}
			}
			continue
		}
		kept = append(kept, item)
	}
	if previousEmoji == emoji {
		return messageID, false, nil
	}
	if emoji != "" {
		entry := map[string]any{
			"actorKey":  actor.Key,
			"emoji":     emoji,
			"updatedAt": at.UTC().Format(time.RFC3339Nano),
			"source":    firstNonEmpty(actor.Source, "whatsapp"),
		}
		if actor.UserID != "" {
			entry["actorUserId"] = actor.UserID
		}
		if actor.Name != "" {
			entry["actorName"] = actor.Name
		}
		if actor.JID != "" {
			entry["actorJid"] = actor.JID
		}
		kept = append(kept, entry)
	}

	summary := map[string]int{}
	for _, rawItem := range kept {
		if item, ok := rawItem.(map[string]any); ok {
			if e, _ := item["emoji"].(string); e != "" {
				summary[e]++
			}
		}
	}
	if len(kept) == 0 {
		delete(metadata, "reactions")
	} else {
		metadata["reactions"] = map[string]any{
			"items":     kept,
			"summary":   summary,
			"updatedAt": at.UTC().Format(time.RFC3339Nano),
		}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(ctx, `update messaging.messages
		set metadata_json = $4::jsonb, updated_at = now()
		where account_id = $1::uuid and id = $2::uuid and instance_scope_key = $3`,
		accountID, messageID, instanceScopeKey, string(encoded)); err != nil {
		return "", false, err
	}
	return messageID, true, nil
}

// SetMessageReaction grava a reacao feita pelo painel (acao sincrona de reagir) na propria
// transacao. O eco do provider (fromMe) cai no mesmo actorKey e e idempotente.
func (s *Store) SetMessageReaction(ctx context.Context, accountID, instanceScopeKey, externalMessageID string,
	actor reactionActor, emoji string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, changed, err := s.applyMessageReactionTx(ctx, tx, accountID, instanceScopeKey, externalMessageID,
		actor, emoji, time.Now())
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return changed, nil
}
