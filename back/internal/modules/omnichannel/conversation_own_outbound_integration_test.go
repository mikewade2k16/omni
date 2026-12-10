package omnichannel

import (
	"context"
	"os"
	"strings"
	"testing"

	platformdb "github.com/mikewade2k16/lista-da-vez/back/internal/platform/database"
)

// TestConversationLastOwnOutboundIntegration: "Conversas recentes" do Encaminhar seguem o
// WhatsApp. Grupo que so recebe nao tem envio proprio; envio do painel e do aparelho contam;
// resposta da IA nao conta.
func TestConversationLastOwnOutboundIntegration(t *testing.T) {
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
		accountID = "c3c3c3c3-0000-4000-8000-00000000c001"
		instID    = "c3c3c3c3-0000-4000-8000-00000000c002"
		promoConv = "c3c3c3c3-0000-4000-8000-00000000c003"
		humanConv = "c3c3c3c3-0000-4000-8000-00000000c004"
		phoneConv = "c3c3c3c3-0000-4000-8000-00000000c005"
		aiConv    = "c3c3c3c3-0000-4000-8000-00000000c006"
	)
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `delete from core.accounts where id=$1::uuid`, accountID)
	}
	cleanup()
	t.Cleanup(cleanup)
	if _, err := pool.Exec(ctx, `insert into core.accounts(id,slug,name) values ($1::uuid,'own-out','Own Out');
		insert into messaging.whatsapp_instances (id,account_id,instance_name,provider,display_name,is_active)
		values ($2::uuid,$1::uuid,'own-out','evolution','own-out',true);
		insert into messaging.conversations (id,account_id,instance_id,instance_scope_key,channel,external_id,contact_name,state,last_message_at,created_at)
		values ($3::uuid,$1::uuid,$2::uuid,'own-out','WHATSAPP','120363000000000009@g.us','Promo','human_active',now(),now()),
		       ($4::uuid,$1::uuid,$2::uuid,'own-out','WHATSAPP','5511911110001@s.whatsapp.net','Painel','human_active',now(),now()),
		       ($5::uuid,$1::uuid,$2::uuid,'own-out','WHATSAPP','5511911110002@s.whatsapp.net','Aparelho','human_active',now(),now()),
		       ($6::uuid,$1::uuid,$2::uuid,'own-out','WHATSAPP','5511911110003@s.whatsapp.net','IA','human_active',now(),now());
		insert into messaging.messages (account_id,conversation_id,instance_id,instance_scope_key,direction,message_type,content,status,origin,created_at)
		values ($1::uuid,$3::uuid,$2::uuid,'own-out','INBOUND','TEXT','oferta','DELIVERED','human',now()),
		       ($1::uuid,$4::uuid,$2::uuid,'own-out','OUTBOUND','TEXT','oi','SENT','human',now() - interval '1 hour'),
		       ($1::uuid,$4::uuid,$2::uuid,'own-out','INBOUND','TEXT','ola','DELIVERED','human',now()),
		       ($1::uuid,$5::uuid,$2::uuid,'own-out','OUTBOUND','TEXT','pelo celular','SENT','provider_device',now()),
		       ($1::uuid,$6::uuid,$2::uuid,'own-out','OUTBOUND','TEXT','resposta ia','SENT','ai',now())`,
		accountID, instID, promoConv, humanConv, phoneConv, aiConv); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	store := NewStore(pool)
	for _, tc := range []struct {
		id   string
		want bool
	}{{promoConv, false}, {humanConv, true}, {phoneConv, true}, {aiConv, false}} {
		row, err := store.GetConversation(ctx, accountID, tc.id)
		if err != nil {
			t.Fatalf("GetConversation(%s): %v", tc.id, err)
		}
		if got := row.LastOwnOutboundAt != nil; got != tc.want {
			t.Fatalf("conversa %s: tem envio proprio = %v, want %v", tc.id, got, tc.want)
		}
	}

	// Recentes do Encaminhar: so quem recebeu envio proprio, do mais recente para o mais antigo.
	rows, err := store.ListConversations(ctx, accountID, ConversationFilter{
		ConversationPageFilter: ConversationPageFilter{Limit: 10, Sort: ConversationSortOwnOutbound},
	})
	if err != nil {
		t.Fatalf("ListConversations(ownOutbound): %v", err)
	}
	var got []string
	for _, row := range rows {
		got = append(got, row.ID)
	}
	if len(got) != 2 || got[0] != phoneConv || got[1] != humanConv {
		t.Fatalf("recentes = %v, want [aparelho, painel]", got)
	}
}
