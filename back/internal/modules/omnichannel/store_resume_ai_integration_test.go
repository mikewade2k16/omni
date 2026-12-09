package omnichannel

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestResumeAIIntegration prova o "Devolver para IA" contra o schema real (copia
// schema-only num banco descartavel omni_resume_test_*): a conversa sai do humano,
// volta para ai_active e a ultima mensagem do cliente sem resposta e enfileirada.
func TestResumeAIIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMNI_RESUME_AI_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OMNI_RESUME_AI_TEST_DATABASE_URL nao definido")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err := pool.QueryRow(ctx, `select current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(db, "omni_resume_test_") {
		t.Fatalf("banco recusado: %q", db)
	}

	const (
		account  = "11111111-1111-4111-8111-111111111111"
		user     = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		instance = "22222222-2222-4222-8222-222222222222"
		agent    = "33333333-3333-4333-8333-333333333333"
		version  = "44444444-4444-4444-8444-444444444444"
		person   = "55555555-5555-4555-8555-555555555555"
		group    = "66666666-6666-4666-8666-666666666666"
		inbound  = "77777777-7777-4777-8777-777777777777"
	)
	seeds := []string{
		`insert into core.accounts(id,name,slug) values ('` + account + `','Conta','conta-resume')`,
		`insert into core.users(id,display_name,email) values ('` + user + `','Op','op-resume@example.test')`,
		`insert into messaging.whatsapp_instances(id,account_id,instance_name,is_active) values ('` + instance + `','` + account + `','mk-teste',true)`,
		`insert into messaging.ai_agents(id,account_id,slug,name,enabled) values ('` + agent + `','` + account + `','tony','Tony',true)`,
		`insert into messaging.ai_agent_versions(id,account_id,agent_id,version) values ('` + version + `','` + account + `','` + agent + `',1)`,
		`update messaging.ai_agents set active_version_id='` + version + `' where id='` + agent + `'`,
		`insert into messaging.channel_client_bindings(account_id,client_account_id,channel,whatsapp_instance_id,effective_from,source,reason) values ('` + account + `','` + account + `','WHATSAPP','` + instance + `',now()-interval '1 minute','standalone_default','teste')`,
		`insert into messaging.automation_profiles(account_id,ai_agent_id,client_account_id,whatsapp_instance_id,enabled) values ('` + account + `','` + agent + `','` + account + `','` + instance + `',true)`,
		`insert into messaging.conversations(id,account_id,instance_id,channel,external_id,state,assigned_user_id) values ('` + person + `','` + account + `','` + instance + `','WHATSAPP','5511999999999@s.whatsapp.net','human_active','` + user + `')`,
		`insert into messaging.conversations(id,account_id,instance_id,channel,external_id,state) values ('` + group + `','` + account + `','` + instance + `','WHATSAPP','123@g.us','queued')`,
		`insert into messaging.messages(account_id,conversation_id,direction,content,created_at) values ('` + account + `','` + person + `','OUTBOUND','resposta do celular',now()-interval '2 minutes')`,
		`insert into messaging.messages(id,account_id,conversation_id,direction,content,created_at) values ('` + inbound + `','` + account + `','` + person + `','INBOUND','Como eu baixo?',now()-interval '1 minute')`,
	}
	for _, q := range seeds {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}

	store := NewStore(pool)
	store.SetAIDispatchV2Enabled(true)

	row, err := store.ResumeAI(ctx, account, person, user)
	if err != nil {
		t.Fatalf("ResumeAI: %v", err)
	}
	if row.State != string(StateAIActive) {
		t.Fatalf("state = %q, quero ai_active", row.State)
	}
	var assigned *string
	if err := pool.QueryRow(ctx, `select assigned_user_id::text from messaging.conversations where id=$1`, person).Scan(&assigned); err != nil {
		t.Fatal(err)
	}
	if assigned != nil {
		t.Fatalf("assigned_user_id = %v, quero nulo", *assigned)
	}
	var bindingState string
	if err := pool.QueryRow(ctx, `select client_binding_state from messaging.conversations where id=$1`, person).Scan(&bindingState); err != nil {
		t.Fatal(err)
	}
	if bindingState != "resolved" {
		t.Fatalf("client_binding_state = %q, quero resolved (senao a trava de envio descarta a resposta)", bindingState)
	}
	allowed, err := func() (bool, error) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return false, err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		return aiOutboundAllowedTx(ctx, tx, account, person)
	}()
	if err != nil || !allowed {
		t.Fatalf("aiOutboundAllowedTx = %v, %v; quero true", allowed, err)
	}
	var jobs int
	if err := pool.QueryRow(ctx, `select count(*) from messaging.outbox
		where account_id=$1 and kind=$2 and payload->>'messageId'=$3`, account, AIInboundJobKind, inbound).Scan(&jobs); err != nil {
		t.Fatal(err)
	}
	if jobs != 1 {
		t.Fatalf("jobs da IA para a ultima mensagem = %d, quero 1", jobs)
	}

	// A mensagem ja tinha um dispatch cancelado (ex.: bloqueado antes do vinculo). Devolvida
	// para a IA, ela precisa ganhar um dispatch novo, nao reaproveitar o cancelado.
	if _, err := pool.Exec(ctx, `insert into messaging.ai_dispatches
		(account_id,conversation_id,agent_version_id,generation,status,message_ids,run_after,idempotency_key,last_error)
		values ($1,$2,$3,1,'cancelled',array[$4::uuid],now(),'old-cancelled','conversation_takeover')`,
		account, person, version, inbound); err != nil {
		t.Fatal(err)
	}
	dispatch, err := store.UpsertAIDispatch(ctx, account, person, version, inbound, time.Now())
	if err != nil {
		t.Fatalf("UpsertAIDispatch: %v", err)
	}
	if dispatch.Status == "cancelled" {
		t.Fatalf("reaproveitou o dispatch cancelado; quero um novo em buffering")
	}

	if _, err := store.ResumeAI(ctx, account, group, user); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("grupo: err = %v, quero ErrInvalidTransition", err)
	}

	if _, err := pool.Exec(ctx, `update messaging.ai_agents set enabled=false where id=$1`, agent); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update messaging.conversations set state='human_active' where id=$1`, person); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ResumeAI(ctx, account, person, user); !errors.Is(err, ErrConflict) {
		t.Fatalf("agente desligado: err = %v, quero ErrConflict", err)
	}
}
