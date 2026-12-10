package omnichannel

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformdb "github.com/mikewade2k16/lista-da-vez/back/internal/platform/database"
)

// Funil contra o schema real (migrations aplicadas num banco DESCARTAVEL omni_funnel_test_*).
// Rodar com scripts/dev/test-funnel-integration.sh. Cobre: criacao pelo fluxo da IA, manual
// prevalece sobre a IA, campo humano nunca sobrescrito, encerramento sem reabertura automatica,
// reinicio manual, visibilidade igual a do inbox, conflito de revision, inatividade sem envio.
func TestLeadFunnelIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMNI_FUNNEL_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OMNI_FUNNEL_TEST_DATABASE_URL nao definido")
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
	if !strings.HasPrefix(db, "omni_funnel_test_") {
		t.Fatalf("banco recusado (use um descartavel omni_funnel_test_*): %q", db)
	}
	if err := platformdb.ApplyMigrationsWithOptions(ctx, pool, platformdb.MigrationOptions{SkipDataSeeds: true}); err != nil {
		t.Fatalf("migrations: %v", err)
	}

	const (
		accA, accB   = "a0000000-0000-4000-8000-00000000000a", "b0000000-0000-4000-8000-00000000000b"
		ana, bia     = "a0000000-0000-4000-8000-0000000000a1", "a0000000-0000-4000-8000-0000000000a2"
		carl, caio   = "a0000000-0000-4000-8000-0000000000a3", "b0000000-0000-4000-8000-0000000000b1"
		roleA, roleB = "a0000000-0000-4000-8000-0000000000f1", "b0000000-0000-4000-8000-0000000000f1"
		inst1, inst2 = "a0000000-0000-4000-8000-000000000011", "a0000000-0000-4000-8000-000000000012"
		instB        = "b0000000-0000-4000-8000-000000000011"
		agent, ver   = "a0000000-0000-4000-8000-0000000a9e01", "a0000000-0000-4000-8000-0000000a9e02"
		k1, k2       = "a0000000-0000-4000-8000-000000000c01", "a0000000-0000-4000-8000-000000000c02"
		c1, c2       = "a0000000-0000-4000-8000-0000000c0001", "a0000000-0000-4000-8000-0000000c0002"
		kB, cB       = "b0000000-0000-4000-8000-000000000c01", "b0000000-0000-4000-8000-0000000c0001"
	)
	funnelJSON := strings.ReplaceAll(testFunnelConfigJSON(), "'", "''")
	seed := []string{
		`insert into core.modules(id,schema_name,label) values ('omnichannel','messaging','Omnichannel') on conflict (id) do nothing`,
		`insert into core.permissions(key,module_id,label,scope) values
			('omnichannel.conversations.view','omnichannel','Ver','account'),
			('omnichannel.conversations.reply','omnichannel','Responder','account') on conflict (key) do nothing`,
		`insert into core.accounts(id,slug,name) values ('` + accA + `','fun-a','Cliente A'),('` + accB + `','fun-b','Cliente B')`,
		`insert into core.account_modules(account_id,module_id,enabled) values ('` + accA + `','omnichannel',true),('` + accB + `','omnichannel',true)`,
		`insert into core.users(id,email,display_name) values ('` + ana + `','ana@fun.invalid','Ana'),
			('` + bia + `','bia@fun.invalid','Bia'),('` + carl + `','carl@fun.invalid','Carl'),('` + caio + `','caio@fun.invalid','Caio')`,
		`insert into core.account_users(account_id,user_id) values ('` + accA + `','` + ana + `'),('` + accA + `','` + bia + `'),
			('` + accA + `','` + carl + `'),('` + accB + `','` + caio + `')`,
		`insert into core.roles(id,account_id,code,label) values ('` + roleA + `','` + accA + `','fun-op','Op'),('` + roleB + `','` + accB + `','fun-op','Op')`,
		`insert into core.role_permissions(role_id,permission_key) values ('` + roleA + `','omnichannel.conversations.view'),
			('` + roleA + `','omnichannel.conversations.reply'),('` + roleB + `','omnichannel.conversations.view'),
			('` + roleB + `','omnichannel.conversations.reply')`,
		`insert into core.user_role_assignments(account_id,user_id,role_id) values ('` + accA + `','` + ana + `','` + roleA + `'),
			('` + accA + `','` + bia + `','` + roleA + `'),('` + accA + `','` + carl + `','` + roleA + `'),('` + accB + `','` + caio + `','` + roleB + `')`,
		`insert into messaging.whatsapp_instances(id,account_id,instance_name,is_active,access_policy) values
			('` + inst1 + `','` + accA + `','fun-num-1',true,'RESTRICTED'),('` + inst2 + `','` + accA + `','fun-num-2',true,'RESTRICTED'),
			('` + instB + `','` + accB + `','fun-num-b',true,'RESTRICTED')`,
		// Ana gerencia o numero 1; Bia so VE o numero 1 (nao pode mexer no funil); Carl so o numero 2.
		`insert into messaging.whatsapp_instance_user_grants(account_id,instance_id,user_id,access_level,is_active) values
			('` + accA + `','` + inst1 + `','` + ana + `','manage',true),('` + accA + `','` + inst1 + `','` + bia + `','view',true),
			('` + accA + `','` + inst2 + `','` + carl + `','manage',true),('` + accB + `','` + instB + `','` + caio + `','manage',true)`,
		`insert into messaging.contacts(id,account_id,name,phone) values ('` + k1 + `','` + accA + `','Lead Um','5511900000001'),
			('` + k2 + `','` + accA + `','Lead Dois','5511900000002'),('` + kB + `','` + accB + `','Lead B','5511900000009')`,
		`insert into messaging.conversations(id,account_id,instance_id,instance_scope_key,channel,external_id,state,contact_id,contact_name,last_message_at) values
			('` + c1 + `','` + accA + `','` + inst1 + `','fun-num-1','WHATSAPP','5511900000001@s.whatsapp.net','ai_active','` + k1 + `','Lead Um',now()),
			('` + c2 + `','` + accA + `','` + inst1 + `','fun-num-1','WHATSAPP','5511900000002@s.whatsapp.net','ai_active','` + k2 + `','Lead Dois',now()),
			('` + cB + `','` + accB + `','` + instB + `','fun-num-b','WHATSAPP','5511900000009@s.whatsapp.net','ai_active','` + kB + `','Lead B',now())`,
		`insert into messaging.messages(account_id,conversation_id,direction,content) values
			('` + accA + `','` + c1 + `','INBOUND','quero um anel'),('` + accB + `','` + cB + `','INBOUND','oi')`,
		`insert into messaging.ai_agents(id,account_id,slug,name,enabled) values ('` + agent + `','` + accA + `','vendas','Vendas',true)`,
		`insert into messaging.ai_agent_versions(id,account_id,agent_id,version,status,provider,model,funnel_config) values
			('` + ver + `','` + accA + `','` + agent + `',1,'published','openai','gpt-4.1-mini','` + funnelJSON + `'::jsonb)`,
		`update messaging.ai_agents set active_version_id='` + ver + `' where id='` + agent + `'`,
	}
	for _, query := range seed {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}

	store := NewStore(pool)
	svc := NewService(store)
	cfg := mustFunnel(t)
	asAna, asBia, asCarl, asCaio := Caller{UserID: ana}, Caller{UserID: bia}, Caller{UserID: carl}, Caller{UserID: caio}
	applyAI := func(contact, conversation string, proposal *FunnelProposal, started time.Time) {
		t.Helper()
		if err := store.ApplyAIFunnel(ctx, aiFunnelApply{AccountID: accA, AgentID: agent, ContactID: contact,
			ConversationID: conversation, Config: cfg, Proposal: proposal, StartedAt: started}); err != nil {
			t.Fatalf("ApplyAIFunnel: %v", err)
		}
	}
	board := func(caller Caller, account, status string) []LeadCardView {
		t.Helper()
		view, err := svc.FunnelBoard(ctx, account, caller, LeadBoardFilter{AgentID: agent, Status: status})
		if err != nil {
			t.Fatalf("board: %v", err)
		}
		return view.Cards
	}

	// 1) Lead novo: a primeira execucao da IA cria o card na primeira etapa.
	applyAI(k1, c1, nil, time.Now())
	cards := board(asAna, accA, "open")
	if len(cards) != 1 || cards[0].StageKey != "novo" || cards[0].Source != "ai" || cards[0].ContactName != "Lead Um" {
		t.Fatalf("card inicial = %+v", cards)
	}
	cardID := cards[0].ID

	// 2) A IA extrai campos e avanca de etapa.
	applyAI(k1, c1, &FunnelProposal{StageKey: "qualificado", Reason: "tem orcamento", Fields: map[string]FunnelFieldValue{
		"interesse": {Value: "anel"}, "orcamento": {Value: "5000", Evidence: "uns 5 mil"},
	}}, time.Now())
	detail, err := svc.LeadCardDetail(ctx, accA, asAna, cardID)
	if err != nil || detail.Card.StageKey != "qualificado" || detail.Card.Fields["orcamento"].Value != "5000" ||
		detail.Card.Fields["orcamento"].Source != "ai" {
		t.Fatalf("depois da IA = %+v %v", detail.Card, err)
	}

	// 3) Manual prevalece: Ana volta o card; uma execucao da IA iniciada ANTES nao muda a etapa.
	before := time.Now()
	detail, err = svc.MoveLeadCard(ctx, accA, asAna, cardID, LeadCardMoveInput{StageKey: "novo", Revision: detail.Card.Revision})
	if err != nil || detail.Card.StageKey != "novo" || detail.Card.ManualAt == nil {
		t.Fatalf("move manual = %+v %v", detail.Card, err)
	}
	applyAI(k1, c1, &FunnelProposal{StageKey: "qualificado", Fields: map[string]FunnelFieldValue{"prazo": {Value: "dezembro"}}}, before)
	detail, _ = svc.LeadCardDetail(ctx, accA, asAna, cardID)
	if detail.Card.StageKey != "novo" || detail.Card.Fields["prazo"].Value != "dezembro" {
		t.Fatalf("IA atrasada nao pode desfazer o manual (campos novos sim): %+v", detail.Card)
	}
	if !hasEvent(detail.Events, "ai_rejected") {
		t.Fatal("rejeicao da IA deve ficar na linha do tempo")
	}

	// 4) Campo editado por humano nunca e sobrescrito pela IA.
	detail, err = svc.SetLeadCardFields(ctx, accA, asAna, cardID, LeadCardFieldsInput{Fields: map[string]string{"orcamento": "8000"}})
	if err != nil {
		t.Fatal(err)
	}
	applyAI(k1, c1, &FunnelProposal{Fields: map[string]FunnelFieldValue{"orcamento": {Value: "3000"}}}, time.Now())
	detail, _ = svc.LeadCardDetail(ctx, accA, asAna, cardID)
	if detail.Card.Fields["orcamento"].Value != "8000" || detail.Card.Fields["orcamento"].Source != "user" {
		t.Fatalf("campo humano sobrescrito: %+v", detail.Card.Fields["orcamento"])
	}

	// 5) Revision antiga = conflito (dois atendentes no mesmo card).
	if _, err := svc.MoveLeadCard(ctx, accA, asAna, cardID, LeadCardMoveInput{StageKey: "qualificado", Revision: 1}); !errors.Is(err, ErrConflict) {
		t.Fatalf("revision antiga: err = %v, queria ErrConflict", err)
	}

	// 6) Visibilidade igual a do inbox e permissao de escrita.
	if got := board(asCarl, accA, "open"); len(got) != 0 {
		t.Fatalf("Carl (so numero 2) viu card do numero 1: %+v", got)
	}
	if _, err := svc.FunnelBoard(ctx, accB, asCaio, LeadBoardFilter{AgentID: agent, Status: "all"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cliente B abrindo funil do cliente A: err = %v, queria ErrNotFound", err)
	}
	if _, err := svc.LeadCardDetail(ctx, accB, asCaio, cardID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("card de outro cliente: err = %v, queria ErrNotFound", err)
	}
	// Mesma regra do inbox: sem "manage" no numero, so ve conversa atribuida a si ou a sua fila.
	if got := board(asBia, accA, "open"); len(got) != 0 {
		t.Fatalf("Bia viu card de conversa nao atribuida a ela: %d", len(got))
	}
	if _, err := pool.Exec(ctx, `update messaging.conversations set assigned_user_id=$1::uuid where id=$2::uuid`, bia, c1); err != nil {
		t.Fatal(err)
	}
	if got := board(asBia, accA, "open"); len(got) != 1 {
		t.Fatalf("Bia (view no numero 1) deveria ver o card: %d", len(got))
	}
	if _, err := svc.MoveLeadCard(ctx, accA, asBia, cardID, LeadCardMoveInput{StageKey: "qualificado"}); err == nil {
		t.Fatal("Bia so ve o numero 1: nao pode mover card")
	}

	// 7) A IA encerra (etapa terminal) e nao reabre sozinha; o estado encerrado vai ao prompt.
	applyAI(k1, c1, &FunnelProposal{StageKey: "sem_perfil", Reason: "fora do publico"}, time.Now())
	applyAI(k1, c1, &FunnelProposal{StageKey: "qualificado"}, time.Now())
	detail, _ = svc.LeadCardDetail(ctx, accA, asAna, cardID)
	if detail.Card.Status != "lost" || detail.Card.StageKey != "sem_perfil" || detail.Card.ClosedAt == nil {
		t.Fatalf("encerramento da IA = %+v", detail.Card)
	}
	if got := board(asAna, accA, "open"); len(got) != 0 {
		t.Fatalf("contato encerrado nao pode ganhar card novo sozinho: %+v", got)
	}
	state, err := store.FunnelPromptStateForContact(ctx, accA, agent, k1)
	if err != nil || state == nil || state.Status != "lost" {
		t.Fatalf("estado para o prompt = %+v %v", state, err)
	}

	// 8) Reinicio manual: card novo na primeira etapa; o antigo fica como historico.
	restarted, err := svc.StartLeadCard(ctx, accA, asAna, LeadCardStartInput{ConversationID: c1, AgentID: agent})
	if err != nil || restarted.Card.StageKey != "novo" || restarted.Card.Source != "manual" || restarted.Card.ID == cardID {
		t.Fatalf("reinicio = %+v %v", restarted.Card, err)
	}
	if got := board(asAna, accA, "closed"); len(got) != 1 || got[0].ID != cardID {
		t.Fatalf("historico encerrado = %+v", got)
	}
	// Reabrir pelo kanban um card encerrado quando ja ha outro aberto = conflito.
	old, _ := svc.LeadCardDetail(ctx, accA, asAna, cardID)
	if _, err := svc.MoveLeadCard(ctx, accA, asAna, cardID, LeadCardMoveInput{StageKey: "novo", Revision: old.Card.Revision}); !errors.Is(err, ErrConflict) {
		t.Fatalf("reabrir com outro aberto: err = %v, queria ErrConflict", err)
	}

	// 9) Inatividade: ultima mensagem NOSSA ha mais de 24h encerra como "sem resposta", sem enviar
	// nada. Card mexido por humano recentemente fica protegido.
	applyAI(k2, c2, nil, time.Now())
	if _, err := pool.Exec(ctx, `insert into messaging.messages(account_id,conversation_id,direction,content,created_at)
		values ($1::uuid,$2::uuid,'INBOUND','oi',now()-interval '30 hours'),($1::uuid,$2::uuid,'OUTBOUND','posso ajudar?',now()-interval '29 hours'),
		       ($1::uuid,$3::uuid,'OUTBOUND','e ai?',now()-interval '29 hours');
		update messaging.conversations set last_message_at=now()-interval '29 hours' where id in ($2::uuid,$3::uuid);
		update messaging.lead_cards set updated_at=now()-interval '29 hours' where conversation_id=$2::uuid`,
		accA, c2, c1); err != nil {
		t.Fatal(err)
	}
	var outboxBefore int
	_ = pool.QueryRow(ctx, `select count(*) from messaging.outbox`).Scan(&outboxBefore)
	closed, err := store.CloseInactiveLeadCards(ctx)
	if err != nil || closed != 1 {
		t.Fatalf("inatividade fechou %d (%v), queria 1 (o reiniciado manualmente fica)", closed, err)
	}
	var stage, status string
	if err := pool.QueryRow(ctx, `select stage_key, status from messaging.lead_cards where conversation_id=$1::uuid`, c2).Scan(&stage, &status); err != nil ||
		stage != "sem_resposta" || status != "lost" {
		t.Fatalf("card inativo = %s/%s %v", stage, status, err)
	}
	var outboxAfter int
	_ = pool.QueryRow(ctx, `select count(*) from messaging.outbox`).Scan(&outboxAfter)
	if outboxAfter != outboxBefore {
		t.Fatal("encerramento por inatividade NUNCA pode enfileirar mensagem")
	}

	// 10) Metricas do funil.
	stats, err := svc.FunnelStats(ctx, accA, asAna, agent, 30)
	if err != nil || stats.CreatedInPeriod != 3 || stats.LostInPeriod != 2 || stats.MovesByAI < 2 || stats.MovesByUser < 1 ||
		stats.MovesBySystem != 1 || stats.AIRejected != 1 {
		t.Fatalf("stats = %+v %v", stats, err)
	}
}

func hasEvent(events []LeadCardEventView, kind string) bool {
	for _, ev := range events {
		if ev.Kind == kind {
			return true
		}
	}
	return false
}
