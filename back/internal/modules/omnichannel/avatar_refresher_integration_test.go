package omnichannel

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	platformdb "github.com/mikewade2k16/lista-da-vez/back/internal/platform/database"
)

// TestAvatarRefreshCandidatesIntegration: so WhatsApp de instancia ativa entra; depois de
// consultada a conversa sai da fila por 24 h; falha adia sem apagar a foto atual.
func TestAvatarRefreshCandidatesIntegration(t *testing.T) {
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
	if err := platformdb.ApplyMigrationsWithOptions(ctx, pool, platformdb.MigrationOptions{SkipDataSeeds: true}); err != nil {
		t.Fatalf("apply real migrations: %v", err)
	}
	const (
		accountID  = "b2b2b2b2-0000-4000-8000-00000000b001"
		activeInst = "b2b2b2b2-0000-4000-8000-00000000b002"
		offInst    = "b2b2b2b2-0000-4000-8000-00000000b003"
		groupConv  = "b2b2b2b2-0000-4000-8000-00000000b004"
		offConv    = "b2b2b2b2-0000-4000-8000-00000000b005"
	)
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `delete from core.accounts where id=$1::uuid`, accountID)
	}
	cleanup()
	t.Cleanup(cleanup)
	if _, err := pool.Exec(ctx, `insert into core.accounts(id,slug,name) values ($1::uuid,'avatar-a','Avatar A');
		insert into messaging.whatsapp_instances (id,account_id,instance_name,provider,display_name,is_active)
		values ($2::uuid,$1::uuid,'av-on','evolution','av-on',true), ($3::uuid,$1::uuid,'av-off','evolution','av-off',false);
		insert into messaging.conversations (id,account_id,instance_id,instance_scope_key,channel,external_id,contact_name,state,last_message_at,created_at)
		values ($4::uuid,$1::uuid,$2::uuid,'av-on','WHATSAPP','120363000000000001@g.us','Grupo','human_active',now(),now()),
		       ($5::uuid,$1::uuid,$3::uuid,'av-off','WHATSAPP','5511988887777@s.whatsapp.net','Off','human_active',now(),now())`,
		accountID, activeInst, offInst, groupConv, offConv); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	store := NewStore(pool)
	ids := func() []string {
		list, err := store.ListAvatarRefreshCandidates(ctx, 24*time.Hour, 500)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range list {
			if c.AccountID == accountID {
				out = append(out, c.ConversationID)
			}
		}
		return out
	}
	if got := ids(); len(got) != 1 || got[0] != groupConv {
		t.Fatalf("candidatos = %v, want so o grupo da instancia ativa", got)
	}
	if err := store.SetConversationAvatar(ctx, accountID, groupConv, "https://pps.whatsapp.net/x.jpg"); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 0 {
		t.Fatalf("depois de consultada: candidatos = %v, want vazio", got)
	}
	if err := store.PostponeConversationAvatar(ctx, accountID, groupConv, 24*time.Hour, time.Hour); err != nil {
		t.Fatal(err)
	}
	var avatar string
	if err := pool.QueryRow(ctx, `select coalesce(contact_avatar_url,'') from messaging.conversations where id=$1::uuid`, groupConv).Scan(&avatar); err != nil {
		t.Fatal(err)
	}
	if avatar != "https://pps.whatsapp.net/x.jpg" {
		t.Fatalf("adiar apagou a foto: %q", avatar)
	}
	if got := ids(); len(got) != 0 {
		t.Fatalf("adiado 1h: candidatos = %v, want vazio agora", got)
	}
}
