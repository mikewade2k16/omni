package omnichannel

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	platformdb "github.com/mikewade2k16/lista-da-vez/back/internal/platform/database"
)

// TestRequeueFailedOutboundIntegration prova o "toque para reenviar": so mensagem humana FAILED
// volta para PENDING, com job novo no outbox, uma unica vez e nunca atravessando conta/conversa.
func TestRequeueFailedOutboundIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMNI_E1_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OMNI_E1_TEST_DATABASE_URL nao definido")
	}
	ctx := context.Background()
	pool, err := newHistoryFixturePool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var databaseName string
	if err := pool.QueryRow(ctx, `select current_database()`).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(databaseName, "omni_e1_test_") {
		t.Fatalf("banco de teste recusado: %q", databaseName)
	}
	if err := platformdb.ApplyMigrationsWithOptions(ctx, pool,
		platformdb.MigrationOptions{SkipDataSeeds: true}); err != nil {
		t.Fatalf("apply real migrations: %v", err)
	}

	const (
		accountID      = "a1a1a1a1-0000-4000-8000-00000000a001"
		otherAccountID = "a1a1a1a1-0000-4000-8000-00000000a002"
		instanceID     = "a1a1a1a1-0000-4000-8000-00000000a003"
		conversationID = "a1a1a1a1-0000-4000-8000-00000000a004"
		failedID       = "a1a1a1a1-0000-4000-8000-00000000a005"
		sentID         = "a1a1a1a1-0000-4000-8000-00000000a006"
	)
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `delete from core.accounts where id in ($1::uuid,$2::uuid)`,
			accountID, otherAccountID)
	}
	cleanup()
	t.Cleanup(cleanup)
	if _, err := pool.Exec(ctx, `insert into core.accounts(id,slug,name) values
		($1::uuid,'resend-a','Resend A'), ($2::uuid,'resend-b','Resend B');
		insert into messaging.whatsapp_instances (id,account_id,instance_name,provider,display_name,is_active)
		values ($3::uuid,$1::uuid,'resend','evolution','resend',true);
		insert into messaging.conversations (id,account_id,instance_id,instance_scope_key,channel,external_id,
		 contact_name,state,last_message_at,created_at)
		values ($4::uuid,$1::uuid,$3::uuid,'resend','WHATSAPP','120363000000000000@g.us','Grupo',
		 'human_active',now(),now());
		insert into messaging.messages (id,account_id,conversation_id,instance_id,instance_scope_key,direction,
		 message_type,content,status,origin,provider_error_code)
		values ($5::uuid,$1::uuid,$4::uuid,$3::uuid,'resend','OUTBOUND','TEXT','oi','FAILED','human','no_destination'),
		 ($6::uuid,$1::uuid,$4::uuid,$3::uuid,'resend','OUTBOUND','TEXT','oi','SENT','human','')`,
		accountID, otherAccountID, instanceID, conversationID, failedID, sentID); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	store := NewStore(pool)

	if _, err := store.RequeueFailedOutbound(ctx, otherAccountID, conversationID, failedID, "k-cross"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("outra conta: err=%v, want ErrNoRows", err)
	}
	if _, err := store.RequeueFailedOutbound(ctx, accountID, conversationID, sentID, "k-sent"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("mensagem SENT: err=%v, want ErrNoRows", err)
	}
	view, err := store.RequeueFailedOutbound(ctx, accountID, conversationID, failedID, "k-1")
	if err != nil {
		t.Fatalf("requeue: %v", err)
	}
	if view.Status != "PENDING" {
		t.Fatalf("status = %q, want PENDING", view.Status)
	}
	if _, err := store.RequeueFailedOutbound(ctx, accountID, conversationID, failedID, "k-2"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("segundo clique: err=%v, want ErrNoRows (um unico job)", err)
	}
	var jobs int
	var code string
	if err := pool.QueryRow(ctx, `select count(*) from messaging.outbox
		where account_id=$1::uuid and payload->>'messageId'=$2 and status='pending'`, accountID, failedID).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `select provider_error_code from messaging.messages where id=$1::uuid`, failedID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 || code != "" {
		t.Fatalf("jobs=%d code=%q, want 1 job pendente e codigo limpo", jobs, code)
	}
}
