package realtime

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	omnichannelmodule "github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel"
	platformdb "github.com/mikewade2k16/lista-da-vez/back/internal/platform/database"
)

// TestOmnichannelRealtimeIsolationIntegration prova, com o fan-out real e o schema real
// (migrations aplicadas num banco descartavel omni_isolation_test_*), que o socket entrega a
// cada usuario EXATAMENTE o que o REST mostraria a ele: nem uma mensagem a mais (vazamento
// entre clientes, numeros, filas, contatos ocultos, "apagar para mim", historico cortado),
// nem a menos. Se alguem trocar a projecao por uma consulta propria, este teste quebra.
//
// Rodar: scripts/dev/test-realtime-isolation.sh
func TestOmnichannelRealtimeIsolationIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMNI_REALTIME_ISOLATION_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OMNI_REALTIME_ISOLATION_TEST_DATABASE_URL nao definido")
	}
	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var db string
	if err := pool.QueryRow(ctx, `select current_database()`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(db, "omni_isolation_test_") {
		t.Fatalf("banco recusado (use um descartavel omni_isolation_test_*): %q", db)
	}
	if err := platformdb.ApplyMigrationsWithOptions(ctx, pool, platformdb.MigrationOptions{SkipDataSeeds: true}); err != nil {
		t.Fatalf("migrations: %v", err)
	}

	const (
		accA, accB          = "a0000000-0000-4000-8000-00000000000a", "b0000000-0000-4000-8000-00000000000b"
		ana, bia, dani      = "a0000000-0000-4000-8000-0000000000a1", "a0000000-0000-4000-8000-0000000000a2", "a0000000-0000-4000-8000-0000000000a3"
		caio                = "b0000000-0000-4000-8000-0000000000b1"
		roleA, roleB        = "a0000000-0000-4000-8000-0000000000f1", "b0000000-0000-4000-8000-0000000000f1"
		inst1, inst2, instB = "a0000000-0000-4000-8000-000000000011", "a0000000-0000-4000-8000-000000000012", "b0000000-0000-4000-8000-000000000011"
		dept, queue         = "a0000000-0000-4000-8000-000000000d01", "a0000000-0000-4000-8000-000000000e01"
		contactHidden       = "a0000000-0000-4000-8000-000000000c03"
		c1, c2, c3, c4, c5  = "a0000000-0000-4000-8000-0000000c0001", "a0000000-0000-4000-8000-0000000c0002", "a0000000-0000-4000-8000-0000000c0003", "a0000000-0000-4000-8000-0000000c0004", "a0000000-0000-4000-8000-0000000c0005"
		cB                  = "b0000000-0000-4000-8000-0000000c0001"
		m1old, m1new, m2    = "a0000000-0000-4000-8000-0000000e1001", "a0000000-0000-4000-8000-0000000e1002", "a0000000-0000-4000-8000-0000000e2001"
		m3, m4, m5          = "a0000000-0000-4000-8000-0000000e3001", "a0000000-0000-4000-8000-0000000e4001", "a0000000-0000-4000-8000-0000000e5001"
		mB, m6              = "b0000000-0000-4000-8000-0000000eb001", "a0000000-0000-4000-8000-0000000e6001"
	)
	seed := []string{
		`insert into core.modules(id,schema_name,label) values ('omnichannel','messaging','Omnichannel') on conflict (id) do nothing`,
		`insert into core.permissions(key,module_id,label,scope) values ('omnichannel.conversations.view','omnichannel','Ver','account') on conflict (key) do nothing`,
		`insert into core.accounts(id,slug,name) values ('` + accA + `','iso-a','Cliente A'),('` + accB + `','iso-b','Cliente B')`,
		`insert into core.account_modules(account_id,module_id,enabled) values ('` + accA + `','omnichannel',true),('` + accB + `','omnichannel',true)`,
		`insert into core.users(id,email,display_name) values
			('` + ana + `','ana@iso.invalid','Ana'),('` + bia + `','bia@iso.invalid','Bia'),
			('` + dani + `','dani@iso.invalid','Dani'),('` + caio + `','caio@iso.invalid','Caio')`,
		`insert into core.account_users(account_id,user_id) values
			('` + accA + `','` + ana + `'),('` + accA + `','` + bia + `'),('` + accA + `','` + dani + `'),('` + accB + `','` + caio + `')`,
		`insert into core.roles(id,account_id,code,label) values ('` + roleA + `','` + accA + `','iso-op','Op'),('` + roleB + `','` + accB + `','iso-op','Op')`,
		`insert into core.role_permissions(role_id,permission_key) values
			('` + roleA + `','omnichannel.conversations.view'),('` + roleB + `','omnichannel.conversations.view')`,
		// Dani e membro da conta A mas sem a permissao de ver conversas.
		`insert into core.user_role_assignments(account_id,user_id,role_id) values
			('` + accA + `','` + ana + `','` + roleA + `'),('` + accA + `','` + bia + `','` + roleA + `'),('` + accB + `','` + caio + `','` + roleB + `')`,
		// inst1 tem historico cortado ha 30 min (mensagem anterior nao aparece para ninguem).
		`insert into messaging.whatsapp_instances(id,account_id,instance_name,is_active,access_policy,history_visible_from) values
			('` + inst1 + `','` + accA + `','iso-num-1',true,'RESTRICTED',now()-interval '30 minutes'),
			('` + inst2 + `','` + accA + `','iso-num-2',true,'RESTRICTED',null),
			('` + instB + `','` + accB + `','iso-num-b',true,'RESTRICTED',null)`,
		// Ana: manage no numero 1 (ve todas as conversas dele). Bia: so view no numero 1 (ve o que
		// for atribuido a ela ou da fila dela) e manage no numero 2. Caio: manage no numero de B.
		`insert into messaging.whatsapp_instance_user_grants(account_id,instance_id,user_id,access_level,is_active) values
			('` + accA + `','` + inst1 + `','` + ana + `','manage',true),
			('` + accA + `','` + inst1 + `','` + bia + `','view',true),
			('` + accA + `','` + inst2 + `','` + bia + `','manage',true),
			('` + accB + `','` + instB + `','` + caio + `','manage',true)`,
		`insert into messaging.departments(id,account_id,slug,name) values ('` + dept + `','` + accA + `','iso','Iso')`,
		`insert into messaging.queues(id,account_id,department_id,slug,name) values ('` + queue + `','` + accA + `','` + dept + `','iso','Iso')`,
		`insert into messaging.queue_members(account_id,queue_id,user_id,is_active) values ('` + accA + `','` + queue + `','` + bia + `',true)`,
		`insert into messaging.contacts(id,account_id,name) values ('` + contactHidden + `','` + accA + `','Oculto')`,
		`insert into messaging.contact_suppressions(account_id,contact_id,is_hidden,hidden_at,hidden_by_user_id) values
			('` + accA + `','` + contactHidden + `',true,now(),'` + ana + `')`,
		`insert into messaging.conversations(id,account_id,instance_id,instance_scope_key,channel,external_id,state,assigned_user_id,queue_id,contact_id,last_message_at) values
			('` + c1 + `','` + accA + `','` + inst1 + `','iso-num-1','WHATSAPP','551100000001@s.whatsapp.net','queued',null,null,null,now()),
			('` + c2 + `','` + accA + `','` + inst2 + `','iso-num-2','WHATSAPP','551100000002@s.whatsapp.net','queued',null,null,null,now()),
			('` + c3 + `','` + accA + `','` + inst1 + `','iso-num-1','WHATSAPP','551100000003@s.whatsapp.net','queued',null,null,'` + contactHidden + `',now()),
			('` + c4 + `','` + accA + `','` + inst1 + `','iso-num-1','WHATSAPP','551100000004@s.whatsapp.net','human_active','` + bia + `',null,null,now()),
			('` + c5 + `','` + accA + `','` + inst1 + `','iso-num-1','WHATSAPP','551100000005@s.whatsapp.net','queued',null,'` + queue + `',null,now())`,
		`insert into messaging.conversations(id,account_id,instance_id,instance_scope_key,channel,external_id,state,last_message_at) values
			('` + cB + `','` + accB + `','` + instB + `','iso-num-b','WHATSAPP','551100000009@s.whatsapp.net','queued',now())`,
		`insert into messaging.messages(id,account_id,conversation_id,direction,content,created_at) values
			('` + m1old + `','` + accA + `','` + c1 + `','INBOUND','antes do corte',now()-interval '1 hour'),
			('` + m1new + `','` + accA + `','` + c1 + `','INBOUND','depois do corte',now()-interval '1 minute'),
			('` + m2 + `','` + accA + `','` + c2 + `','INBOUND','numero 2',now()-interval '1 minute'),
			('` + m3 + `','` + accA + `','` + c3 + `','INBOUND','contato oculto',now()-interval '1 minute'),
			('` + m4 + `','` + accA + `','` + c4 + `','INBOUND','apagada para a Ana',now()-interval '1 minute'),
			('` + m5 + `','` + accA + `','` + c5 + `','INBOUND','fila da Bia',now()-interval '1 minute'),
			('` + mB + `','` + accB + `','` + cB + `','INBOUND','segredo do cliente B',now()-interval '1 minute')`,
		`insert into messaging.hidden_messages(account_id,user_id,message_id) values ('` + accA + `','` + ana + `','` + m4 + `')`,
	}
	for _, query := range seed {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}

	svc := omnichannelmodule.NewService(omnichannelmodule.NewStore(pool))
	fanout := newOmniFanout(svc, nil)
	type user struct {
		name, id, account string
		sub               *omniSubscriber
	}
	users := []*user{
		{name: "ana", id: ana, account: accA}, {name: "bia", id: bia, account: accA},
		{name: "dani", id: dani, account: accA}, {name: "caio", id: caio, account: accB},
	}
	for _, u := range users {
		u.sub = fanout.subscribe(u.account, u.id)
	}
	// Segunda aba da Ana: tem de receber exatamente o mesmo que a primeira.
	anaTab2 := fanout.subscribe(accA, ana)

	changes := map[string][]string{accA: {m1old, m1new, m2, m3, m4, m5}, accB: {mB}}
	conversationOf := map[string]string{m1old: c1, m1new: c1, m2: c2, m3: c3, m4: c4, m5: c5, mB: cB, m6: c1}
	publish := func(account string, messages ...string) {
		for _, id := range messages {
			// Mesmo caminho do dominio: o evento rico vira ponteiro (ids) antes da fila.
			change, ok := omniChangeFromEvent(omnichannelmodule.RealtimeEvent{
				Type: omnichannelmodule.RealtimeEventMessageCreated, AccountID: account, ResourceID: id,
				Payload: map[string]any{"id": id, "conversationId": conversationOf[id], "content": "ignorado"},
			})
			if !ok {
				t.Fatalf("evento de %s nao virou mudanca", id)
			}
			fanout.enqueue(change)
		}
	}
	for account, messages := range changes {
		publish(account, messages...)
	}
	// Evento forjado: id da conversa e da mensagem do cliente B publicados na conta A. Nada
	// pode sair (o alvo e resolvido com a conta do evento).
	fanout.enqueue(omniChange{accountID: accA, kind: omniKindMessage, messageID: mB, conversationID: cB, queuedAt: time.Now()})
	// Mudanca so de conversa no contato oculto: ninguem recebe.
	fanout.enqueue(omniChange{accountID: accA, kind: omniKindConversation, conversationID: c3, queuedAt: time.Now()})

	got := map[*omniSubscriber]*delivered{}
	for _, u := range users {
		got[u.sub] = drain(t, u.sub)
	}
	got[anaTab2] = drain(t, anaTab2)

	// 1) Expectativa escrita a mao (o que o negocio exige).
	want := map[string][]string{
		"ana":  {m1new, m5},  // m2: sem acesso ao numero 2; m3: contato oculto; m4: apagou para si; m1old: antes do corte
		"bia":  {m2, m4, m5}, // m1new: nao atribuida nem da fila dela no numero 1 (so view)
		"dani": {},           // membro sem permissao
		"caio": {mB},         // so o cliente B
	}
	for _, u := range users {
		if diff := sameSet(got[u.sub].messages, want[u.name]); diff != "" {
			t.Errorf("%s: mensagens entregues pelo socket %s", u.name, diff)
		}
	}
	if diff := sameSet(got[anaTab2].messages, got[users[0].sub].messages); diff != "" {
		t.Errorf("segunda aba da Ana diverge da primeira: %s", diff)
	}

	// 2) Mesma resposta do REST para cada usuario (fonte unica da regra de acesso).
	for _, u := range users {
		rest := restVisibleMessages(t, ctx, svc, u.account, u.id)
		sent := filterKnown(rest, changes[u.account])
		if diff := sameSet(got[u.sub].messages, sent); diff != "" {
			t.Errorf("%s: socket diverge do REST %s", u.name, diff)
		}
		restConvs := restVisibleConversations(t, ctx, svc, u.account, u.id)
		for conv := range got[u.sub].conversations {
			if !restConvs[conv] {
				t.Errorf("%s: socket entregou a conversa %s que o REST esconde", u.name, conv)
			}
		}
	}
	// A conversa da Bia (c4) chega para a Ana sem a mensagem que ela apagou para si.
	if !got[users[0].sub].conversations[c4] || got[users[0].sub].messageSet()[m4] {
		t.Errorf("Ana: esperava a conversa c4 sem a mensagem apagada para ela")
	}
	for _, u := range users {
		if u.account == accA && got[u.sub].conversations[cB] {
			t.Errorf("%s (cliente A) recebeu conversa do cliente B", u.name)
		}
		if got[u.sub].conversations[c3] {
			t.Errorf("%s recebeu a conversa do contato oculto", u.name)
		}
	}

	// 3) Acesso revogado com o socket aberto: a Ana perde o numero 1 e nada mais chega dele.
	if _, err := pool.Exec(ctx, `update messaging.whatsapp_instance_user_grants set is_active=false, revoked_at=now()
		where account_id=$1::uuid and instance_id=$2::uuid and user_id=$3::uuid`, accA, inst1, ana); err != nil {
		t.Fatal(err)
	}
	invalidate, _ := json.Marshal(Event{Type: "omnichannel.invalidate", AccountID: accA,
		Payload: map[string]any{"reason": "access_scope_changed"}})
	fanout.broadcastInvalidation(accA, invalidate, true)
	if _, err := pool.Exec(ctx, `insert into messaging.messages(id,account_id,conversation_id,direction,content)
		values ($1::uuid,$2::uuid,$3::uuid,'INBOUND','depois da revogacao');
		update messaging.conversations set assigned_user_id=$4::uuid where id=$3::uuid`, m6, accA, c1, bia); err != nil {
		t.Fatal(err)
	}
	publish(accA, m6)
	afterAna, afterBia := drain(t, users[0].sub), drain(t, users[1].sub)
	if len(afterAna.messages) != 0 || afterAna.conversations[c1] {
		t.Errorf("Ana recebeu do numero 1 depois de perder o acesso: %+v", afterAna)
	}
	if !afterAna.sawInvalidate {
		t.Error("Ana deveria receber a invalidacao de acesso")
	}
	if diff := sameSet(afterBia.messages, []string{m6}); diff != "" {
		t.Errorf("Bia (agora atribuida) deveria receber m6: %s", diff)
	}
}

// delivered e o que um assinante recebeu.
type delivered struct {
	messages      []string
	conversations map[string]bool
	sawInvalidate bool
}

func (d *delivered) messageSet() map[string]bool {
	out := map[string]bool{}
	for _, id := range d.messages {
		out[id] = true
	}
	return out
}

// drain le os frames do assinante ate 1,5 s sem novidade.
func drain(t *testing.T, sub *omniSubscriber) *delivered {
	t.Helper()
	out := &delivered{conversations: map[string]bool{}}
	for {
		event, ok := receive(t, sub, 1500*time.Millisecond)
		if !ok {
			if sub.resync.Load() {
				t.Fatalf("assinante pediu resync (falha de projecao ou buffer cheio)")
			}
			return out
		}
		switch event.Type {
		case "omnichannel.invalidate":
			out.sawInvalidate = true
		case omnichannelMessageEventType, omnichannelConversationEventType:
			if conv, _ := event.Payload["conversationId"].(string); conv != "" {
				out.conversations[conv] = true
			}
			if message, _ := event.Payload["message"].(map[string]any); message != nil {
				id, _ := message["id"].(string)
				out.messages = append(out.messages, id)
			}
		}
	}
}

func restVisibleConversations(t *testing.T, ctx context.Context, svc *omnichannelmodule.Service, account, userID string) map[string]bool {
	t.Helper()
	page, err := svc.ListConversations(ctx, account, omnichannelmodule.Caller{UserID: userID}, omnichannelmodule.ConversationPageFilter{Limit: 100})
	out := map[string]bool{}
	if err != nil {
		return out // sem permissao: o REST nao mostra nada
	}
	for _, conv := range page.Conversations {
		out[conv.ID] = true
	}
	return out
}

func restVisibleMessages(t *testing.T, ctx context.Context, svc *omnichannelmodule.Service, account, userID string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for conv := range restVisibleConversations(t, ctx, svc, account, userID) {
		page, err := svc.ListMessages(ctx, account, omnichannelmodule.Caller{UserID: userID}, conv, omnichannelmodule.MessagePageFilter{Limit: 100})
		if err != nil {
			t.Fatalf("REST ListMessages %s: %v", conv, err)
		}
		for _, message := range page.Messages {
			out[message.ID] = true
		}
	}
	return out
}

func filterKnown(visible map[string]bool, changed []string) []string {
	out := []string{}
	for _, id := range changed {
		if visible[id] {
			out = append(out, id)
		}
	}
	return out
}

// sameSet devolve "" quando os conjuntos sao iguais, ou a diferenca legivel.
func sameSet(got, want []string) string {
	g, w := append([]string(nil), got...), append([]string(nil), want...)
	sort.Strings(g)
	sort.Strings(w)
	if strings.Join(g, ",") == strings.Join(w, ",") {
		return ""
	}
	return "recebido=" + strings.Join(g, ",") + " esperado=" + strings.Join(w, ",")
}
