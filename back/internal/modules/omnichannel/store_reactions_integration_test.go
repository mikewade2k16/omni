package omnichannel

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestMessageReactionLifecycle roda contra um banco real, mas SEMPRE dentro de uma transacao
// revertida: nada fica gravado. Usa uma mensagem existente com id externo como alvo.
func TestMessageReactionLifecycle(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMNI_REACTION_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OMNI_REACTION_TEST_DATABASE_URL nao definido")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()
	store := &Store{pool: pool}

	var accountID, scopeKey, externalID string
	err = pool.QueryRow(ctx, `select account_id::text, instance_scope_key, external_message_id
		from messaging.messages where external_message_id is not null and btrim(external_message_id) <> ''
		order by created_at desc limit 1`).Scan(&accountID, &scopeKey, &externalID)
	if err != nil {
		t.Skipf("sem mensagem com id externo para testar: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	read := func() map[string]any {
		var raw []byte
		if err := tx.QueryRow(ctx, `select coalesce(metadata_json,'{}'::jsonb) from messaging.messages
			where account_id=$1::uuid and instance_scope_key=$2 and external_message_id=$3`,
			accountID, scopeKey, externalID).Scan(&raw); err != nil {
			t.Fatalf("read: %v", err)
		}
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return out
	}
	summary := func() map[string]any {
		reactions, _ := read()["reactions"].(map[string]any)
		s, _ := reactions["summary"].(map[string]any)
		return s
	}
	apply := func(actor reactionActor, emoji string, at time.Time) bool {
		_, changed, err := store.applyMessageReactionTx(ctx, tx, accountID, scopeKey, externalID, actor, emoji, at)
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		return changed
	}

	contact := reactionActorForProvider(false, "5511999999999@s.whatsapp.net")
	self := reactionActorForProvider(true, "")
	t0 := time.Now().Add(-time.Hour)

	if !apply(contact, "👍", t0) || summary()["👍"] != float64(1) {
		t.Fatalf("contato reagiu: %v", read())
	}
	if apply(contact, "👍", t0.Add(time.Second)) {
		t.Fatal("mesma reacao repetida nao deve contar como mudanca")
	}
	if !apply(self, "👍", t0.Add(2*time.Second)) || summary()["👍"] != float64(2) {
		t.Fatalf("dois atores devem somar: %v", summary())
	}
	if !apply(contact, "❤️", t0.Add(3*time.Second)) || summary()["👍"] != float64(1) || summary()["❤️"] != float64(1) {
		t.Fatalf("trocar reacao substitui a anterior: %v", summary())
	}
	if apply(contact, "😂", t0) {
		t.Fatal("evento atrasado nao pode sobrescrever estado mais novo")
	}
	if !apply(contact, "", t0.Add(4*time.Second)) || summary()["❤️"] != nil {
		t.Fatalf("emoji vazio remove a reacao: %v", summary())
	}
	if !apply(self, "", t0.Add(5*time.Second)) {
		t.Fatal("remover a ultima reacao")
	}
	if _, ok := read()["reactions"]; ok {
		t.Fatalf("sem reacoes o campo deve sumir: %v", read())
	}
	if _, changed, err := store.applyMessageReactionTx(ctx, tx, accountID, scopeKey, "id-inexistente", contact, "👍", t0); err != nil || changed {
		t.Fatalf("mensagem alvo desconhecida e ignorada sem erro: changed=%v err=%v", changed, err)
	}
}
