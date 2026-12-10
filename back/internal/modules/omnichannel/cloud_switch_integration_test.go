package omnichannel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel/evolution"
	meta_whatsapp "github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel/channel/meta_whatsapp"
	platformdb "github.com/mikewade2k16/lista-da-vez/back/internal/platform/database"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// Troca de API (Evolution <-> WhatsApp Cloud) contra o schema real, num banco DESCARTAVEL
// omni_cloud_test_*. Rodar com scripts/dev/test-cloud-integration.sh. Nenhuma mensagem sai:
// a Graph API e um httptest local. Cobre: configurar a Meta sem derrubar a Evolution, troca
// com conflito/sem config, webhook assinado caindo na MESMA conversa, janela de 24 h, template
// gravado como TEXT e enviado como TEMPLATE, volta para a Evolution sem perder credencial e
// isolamento entre contas.
func TestCloudProviderSwitchIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMNI_CLOUD_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OMNI_CLOUD_TEST_DATABASE_URL nao definido")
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
	if !strings.HasPrefix(db, "omni_cloud_test_") {
		t.Fatalf("banco recusado (use um descartavel omni_cloud_test_*): %q", db)
	}
	if err := platformdb.ApplyMigrationsWithOptions(ctx, pool, platformdb.MigrationOptions{SkipDataSeeds: true}); err != nil {
		t.Fatalf("migrations: %v", err)
	}

	const (
		accA, accB = "c0000000-0000-4000-8000-00000000000a", "d0000000-0000-4000-8000-00000000000b"
		ana, caio  = "c0000000-0000-4000-8000-0000000000a1", "d0000000-0000-4000-8000-0000000000b1"
		roleA      = "c0000000-0000-4000-8000-0000000000f1"
		roleB      = "d0000000-0000-4000-8000-0000000000f1"
		inst       = "c0000000-0000-4000-8000-000000000011"
		contact    = "c0000000-0000-4000-8000-000000000c01"
		conv       = "c0000000-0000-4000-8000-0000000c0001"
		phoneID    = "1098765432"
	)
	seed := []string{
		`insert into core.modules(id,schema_name,label) values ('omnichannel','messaging','Omnichannel') on conflict (id) do nothing`,
		`insert into core.permissions(key,module_id,label,scope) values
			('omnichannel.conversations.view','omnichannel','Ver','account'),
			('omnichannel.conversations.reply','omnichannel','Responder','account'),
			('omnichannel.instances.manage','omnichannel','Numeros','account') on conflict (key) do nothing`,
		`insert into core.accounts(id,slug,name) values ('` + accA + `','loja-cloud','Loja'),('` + accB + `','outra-cloud','Outra')`,
		`insert into core.account_modules(account_id,module_id,enabled) values ('` + accA + `','omnichannel',true),('` + accB + `','omnichannel',true)`,
		`insert into core.users(id,email,display_name) values ('` + ana + `','ana@cloud.invalid','Ana'),('` + caio + `','caio@cloud.invalid','Caio')`,
		`insert into core.account_users(account_id,user_id) values ('` + accA + `','` + ana + `'),('` + accB + `','` + caio + `')`,
		`insert into core.roles(id,account_id,code,label) values ('` + roleA + `','` + accA + `','cl-op','Op'),('` + roleB + `','` + accB + `','cl-op','Op')`,
		`insert into core.role_permissions(role_id,permission_key) values
			('` + roleA + `','omnichannel.conversations.view'),('` + roleA + `','omnichannel.conversations.reply'),('` + roleA + `','omnichannel.instances.manage'),
			('` + roleB + `','omnichannel.conversations.view'),('` + roleB + `','omnichannel.instances.manage')`,
		`insert into core.user_role_assignments(account_id,user_id,role_id) values ('` + accA + `','` + ana + `','` + roleA + `'),('` + accB + `','` + caio + `','` + roleB + `')`,
		`insert into messaging.whatsapp_instances(id,account_id,instance_name,provider,is_active,access_policy) values
			('` + inst + `','` + accA + `','loja-num','evolution',true,'RESTRICTED')`,
		`insert into messaging.whatsapp_instance_user_grants(account_id,instance_id,user_id,access_level,is_active) values
			('` + accA + `','` + inst + `','` + ana + `','manage',true)`,
		`insert into messaging.contacts(id,account_id,name,phone) values ('` + contact + `','` + accA + `','Cliente','5511900000001')`,
		// Conversa da epoca da Evolution: JID + nome da instancia como scope key.
		`insert into messaging.conversations(id,account_id,instance_id,instance_scope_key,channel,external_id,state,contact_id,contact_name,contact_phone,last_message_at) values
			('` + conv + `','` + accA + `','` + inst + `','loja-num','WHATSAPP','5511900000001@s.whatsapp.net','human_active','` + contact + `','Cliente','5511900000001',now())`,
		`insert into messaging.messages(account_id,conversation_id,instance_id,instance_scope_key,direction,content) values
			('` + accA + `','` + conv + `','` + inst + `','loja-num','INBOUND','oi pela evolution')`,
	}
	for _, query := range seed {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatalf("seed: %v\n%s", err, query)
		}
	}

	// Graph falsa: GET do numero devolve a saude (qualidade controlada pelo teste); o resto
	// responde como envio aceito.
	quality := "YELLOW"
	graph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.Contains(r.URL.Path, phoneID) {
			_, _ = w.Write([]byte(`{"display_phone_number":"+55 11 90000-0001","verified_name":"Loja","quality_rating":"` +
				quality + `","status":"CONNECTED","messaging_limit_tier":"TIER_1K"}`))
			return
		}
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.out"}]}`))
	}))
	defer graph.Close()
	box, err := secretbox.New([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	registry := channel.NewRegistry(evolution.New("", "", nil), meta_whatsapp.New(graph.URL))
	store := NewStore(pool)
	cloud := NewWhatsAppCloudService(store, registry, box)
	asAna, asCaio := Caller{UserID: ana}, Caller{UserID: caio}
	activeCipher := func() string {
		var c *string
		if err := pool.QueryRow(ctx, `select credentials_ciphertext from messaging.whatsapp_instances where id=$1`, inst).Scan(&c); err != nil {
			t.Fatal(err)
		}
		if c == nil {
			return ""
		}
		return *c
	}

	// 1) Configurar a Meta num numero da Evolution: guarda a credencial, NAO troca a API.
	view, err := cloud.Configure(ctx, accA, asAna, inst, MetaCloudConfigInput{WABAID: "555", PhoneNumberID: phoneID,
		AccessToken: "token-meta", AppSecret: "app-secret"})
	if err != nil {
		t.Fatalf("configure: %v", err)
	}
	if view.Active || !view.Configured || view.Provider != "evolution" || view.GeneratedVerifyToken == "" ||
		view.WebhookPath != "/v1/webhooks/omnichannel/meta_whatsapp_cloud/loja-cloud" || activeCipher() != "" {
		t.Fatalf("configure view = %+v active=%q", view, activeCipher())
	}
	// Reconfigurar sem colar os segredos mantem os ja guardados.
	if _, err := cloud.Configure(ctx, accA, asAna, inst, MetaCloudConfigInput{WABAID: "555", PhoneNumberID: phoneID}); err != nil {
		t.Fatalf("reconfigure sem segredos: %v", err)
	}
	// Outra conta nao enxerga nem configura o numero.
	if _, err := cloud.GetConfig(ctx, accB, asCaio, inst); err == nil {
		t.Fatal("conta B leu a config do numero da conta A")
	}

	// 1b) Desafio do webhook ANTES da troca (numero ainda na Evolution): o verify token gerado
	// vale; outro token e recusado. E o passo "Ligar webhook automaticamente".
	inbound := NewInboundService(store, registry, box, nil, nil, nil, nil)
	challenge, err := inbound.VerifyChallenge(ctx, accA, "meta_whatsapp_cloud", map[string]string{
		"hub.mode": "subscribe", "hub.verify_token": view.GeneratedVerifyToken, "hub.challenge": "4242"})
	if err != nil || challenge != "4242" {
		t.Fatalf("desafio antes da troca = %q %v", challenge, err)
	}
	if _, err := inbound.VerifyChallenge(ctx, accA, "meta_whatsapp_cloud", map[string]string{
		"hub.mode": "subscribe", "hub.verify_token": "errado", "hub.challenge": "4242"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("desafio com token errado = %v", err)
	}
	if _, err := inbound.VerifyChallenge(ctx, accB, "meta_whatsapp_cloud", map[string]string{
		"hub.mode": "subscribe", "hub.verify_token": view.GeneratedVerifyToken, "hub.challenge": "4242"}); err == nil {
		t.Fatal("token da conta A aceito no webhook da conta B")
	}

	// 2) Troca: conflito quando a tela estava desatualizada; depois ativa a Meta.
	if _, err := cloud.SwitchProvider(ctx, accA, asAna, inst, ProviderSwitchInput{Provider: "meta_whatsapp_cloud", ExpectedProvider: "waha"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("troca com provider esperado errado = %v", err)
	}
	view, err = cloud.SwitchProvider(ctx, accA, asAna, inst, ProviderSwitchInput{Provider: "meta_whatsapp_cloud", ExpectedProvider: "evolution"})
	if err != nil || !view.Active || activeCipher() == "" {
		t.Fatalf("troca para meta = %+v %v", view, err)
	}

	// 3) Webhook assinado da Meta: cai na MESMA conversa (scope key = nome da instancia, JID canonico).
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"metadata":{"phone_number_id":"` + phoneID + `"},` +
		`"contacts":[{"wa_id":"5511900000001","profile":{"name":"Cliente"}}],` +
		`"messages":[{"from":"5511900000001","id":"wamid.in1","timestamp":"1893456000","type":"text","text":{"body":"oi pela meta"}}]}}]}]}`)
	mac := hmac.New(sha256.New, []byte("app-secret"))
	_, _ = mac.Write(body)
	hdr := http.Header{}
	hdr.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	accountID, err := inbound.ResolveAccount(ctx, "meta_whatsapp_cloud", "loja-cloud")
	if err != nil || accountID != accA {
		t.Fatalf("resolve account: %q %v", accountID, err)
	}
	if err := inbound.Verify(ctx, accA, "meta_whatsapp_cloud", hdr, body); err != nil {
		t.Fatalf("assinatura valida recusada: %v", err)
	}
	bad := http.Header{}
	bad.Set("X-Hub-Signature-256", "sha256="+strings.Repeat("0", 64))
	if err := inbound.Verify(ctx, accA, "meta_whatsapp_cloud", bad, body); err == nil {
		t.Fatal("assinatura invalida aceita")
	}
	// Corpo com um segundo numero sem credencial valida: recusado, mesmo assinado com o segredo
	// do primeiro (evento de um numero nao entra com o segredo de outro).
	mixed := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[` +
		`{"value":{"metadata":{"phone_number_id":"` + phoneID + `"},"messages":[]}},` +
		`{"value":{"metadata":{"phone_number_id":"999000999"},"messages":[{"from":"5511900000009","id":"wamid.x9","timestamp":"1893456000","type":"text","text":{"body":"intruso"}}]}}]}]}`)
	mixedMAC := hmac.New(sha256.New, []byte("app-secret"))
	_, _ = mixedMAC.Write(mixed)
	mixedHdr := http.Header{}
	mixedHdr.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mixedMAC.Sum(nil)))
	if err := inbound.Verify(ctx, accA, "meta_whatsapp_cloud", mixedHdr, mixed); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("corpo com numero sem credencial = %v", err)
	}
	if status, err := inbound.Ingest(ctx, accA, "meta_whatsapp_cloud", hdr, body); err != nil || status != inboundAccepted {
		t.Fatalf("ingest: %v %v", status, err)
	}
	var conversations, messages int
	if err := pool.QueryRow(ctx, `select (select count(*) from messaging.conversations where account_id=$1),
		(select count(*) from messaging.messages where conversation_id=$2)`, accA, conv).Scan(&conversations, &messages); err != nil {
		t.Fatal(err)
	}
	if conversations != 1 || messages != 2 {
		t.Fatalf("mensagem da Meta criou conversa nova: conversas=%d mensagens na antiga=%d", conversations, messages)
	}

	// 3b) Dois numeros na Meta: reacao/apagar usam a credencial do numero DA CONVERSA. O segundo
	// numero vem antes na ordem alfabetica, entao a busca antiga (sem chave) pegaria o errado.
	const inst2 = "c0000000-0000-4000-8000-000000000012"
	otherCipher, err := box.Encrypt("token-outro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `insert into messaging.whatsapp_instances(id,account_id,instance_name,provider,is_active,access_policy,credentials_ciphertext,provider_config)
		values ($1,$2,'a-num','meta_whatsapp_cloud',true,'RESTRICTED',$3,'{"phoneNumberId":"2222"}')`, inst2, accA, otherCipher); err != nil {
		t.Fatal(err)
	}
	actions := NewActionsService(store, nil, nil, registry, nil, nil, WithActionsSecretBox(box))
	if legacy, err := actions.resolveActionCredentials(ctx, accA, "meta_whatsapp_cloud", ""); err != nil || legacy.Token != "token-outro" {
		t.Fatalf("pre-condicao: sem chave deveria pegar o outro numero, veio %q %v", legacy.Token, err)
	}
	cred, err := actions.resolveActionCredentials(ctx, accA, "meta_whatsapp_cloud", "loja-num")
	// A credencial da Meta e um JSON (accessToken, appSecret, verifyToken).
	if err != nil || !strings.Contains(cred.Token, `"accessToken":"token-meta"`) || cred.Config["phoneNumberId"] != phoneID {
		t.Fatalf("credencial da acao = token %q phone %q %v", cred.Token, cred.Config["phoneNumberId"], err)
	}
	if _, err := pool.Exec(ctx, `delete from messaging.whatsapp_instances where id=$1`, inst2); err != nil {
		t.Fatal(err)
	}

	// 4) Estado do canal: janela aberta pela mensagem do cliente; template aprovado oferecido.
	send := NewSendService(store, nil, nil, nil)
	send.SetRegistry(registry)
	principal := auth.Principal{UserID: ana, AccountID: accA}
	state, err := send.ChannelState(ctx, accA, principal, conv)
	if err != nil || state.Provider != "meta_whatsapp_cloud" || !state.Capabilities.Requires24hWindow || !state.WindowOpen {
		t.Fatalf("channel state = %+v %v", state, err)
	}
	if _, err := pool.Exec(ctx, `insert into messaging.whatsapp_templates(account_id,instance_id,meta_template_id,name,language,category,status,components)
		values ($1,$2,'t1','retorno','pt_BR','UTILITY','APPROVED','[{"type":"BODY","text":"Oi {{1}}, seu pedido {{2}} saiu."}]'),
		       ($1,$2,'t2','promo','pt_BR','MARKETING','REJECTED','[]')`, accA, inst); err != nil {
		t.Fatal(err)
	}
	templates, err := send.ConversationTemplates(ctx, accA, principal, conv)
	if err != nil || len(templates) != 1 || templates[0].Name != "retorno" || templates[0].Parameters != 2 {
		t.Fatalf("templates = %+v %v", templates, err)
	}

	// 5) Envio de template: gravado como TEXT (schema), despachado como TEMPLATE (policy + adapter).
	msg, _, err := send.SendMessage(ctx, accA, principal, conv, SendMessageInput{Type: "TEMPLATE", TemplateName: "retorno",
		TemplateLanguage: "pt_BR", TemplateParameters: []string{"Ana", "123"}, Content: "Oi Ana, seu pedido 123 saiu."})
	if err != nil || msg.MessageType != "TEXT" {
		t.Fatalf("send template = %+v %v", msg, err)
	}
	data, err := store.GetOutboundSendData(ctx, accA, msg.ID)
	if err != nil || data.MessageType != "TEMPLATE" || data.TemplateName != "retorno" || data.Provider != "meta_whatsapp_cloud" {
		t.Fatalf("dados de envio = %+v %v", data, err)
	}
	func() {
		// Transacao revertida no fim; nunca Fatal com ela aberta (o pool.Close esperaria).
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := store.enforceWhatsAppCloudPolicy(ctx, tx, accA, data); err != nil {
			t.Errorf("policy recusou template aprovado: %v", err)
			return
		}
		// Fora da janela, texto livre e recusado.
		if _, err := tx.Exec(ctx, `update messaging.channel_windows set opened_at = now() - interval '25 hours',
			expires_at = now() - interval '1 hour' where conversation_id=$1`, conv); err != nil {
			t.Errorf("expirar janela: %v", err)
			return
		}
		text := data
		text.MessageType, text.TemplateName, text.TemplateLanguage = "TEXT", "", ""
		if err := store.enforceWhatsAppCloudPolicy(ctx, tx, accA, text); !errors.Is(err, ErrWhatsAppWindowClosed) {
			t.Errorf("texto fora da janela = %v", err)
		}
	}()
	if t.Failed() {
		t.FailNow()
	}

	// 5b) Status FAILED da Meta (codigo meta_131047, minusculo) e aceito e marca a mensagem.
	// Antes da migration 0342 a check de webhook_events recusava o codigo e o webhook falhava.
	if _, err := store.MarkMessageSent(ctx, accA, msg.ID, "wamid.out"); err != nil {
		t.Fatalf("mark sent: %v", err)
	}
	statusBody := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"metadata":{"phone_number_id":"` + phoneID + `"},` +
		`"statuses":[{"id":"wamid.out","status":"failed","timestamp":"1893456100","recipient_id":"5511900000001",` +
		`"errors":[{"code":131047,"title":"Re-engagement message"}]}]}}]}]}`)
	statusMAC := hmac.New(sha256.New, []byte("app-secret"))
	_, _ = statusMAC.Write(statusBody)
	statusHdr := http.Header{}
	statusHdr.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(statusMAC.Sum(nil)))
	if status, err := inbound.Ingest(ctx, accA, "meta_whatsapp_cloud", statusHdr, statusBody); err != nil || status != inboundAccepted {
		t.Fatalf("ingest status failed: %v %v", status, err)
	}
	var msgStatus, msgCode string
	if err := pool.QueryRow(ctx, `select status, provider_error_code from messaging.messages where id=$1`, msg.ID).Scan(&msgStatus, &msgCode); err != nil {
		t.Fatal(err)
	}
	if msgStatus != "FAILED" || msgCode != "meta_131047" {
		t.Fatalf("status da Meta nao aplicado: %s %q", msgStatus, msgCode)
	}

	// 5c) Verificador de saude: grava qualidade e conexao; a queda de qualidade guarda a anterior.
	checkCloudNumber(ctx, cloud, store, slog.Default(), cloudInstanceRef{AccountID: accA, InstanceID: inst})
	quality = "RED"
	checkCloudNumber(ctx, cloud, store, slog.Default(), cloudInstanceRef{AccountID: accA, InstanceID: inst})
	var health CloudHealth
	if err := store.cloudHealth(ctx, &health); err != nil {
		t.Fatalf("cloud health: %v", err)
	}
	if len(health.NumberIssues) != 1 || health.NumberIssues[0].Quality != "RED" ||
		health.NumberIssues[0].PreviousQuality != "YELLOW" || health.NumberIssues[0].InstanceID != inst {
		t.Fatalf("saude do numero = %+v", health.NumberIssues)
	}
	var connected bool
	if err := pool.QueryRow(ctx, `select connected from messaging.whatsapp_instance_connection_state where instance_id=$1`, inst).Scan(&connected); err != nil || !connected {
		t.Fatalf("estado de conexao gravado = %v %v", connected, err)
	}

	// 5d) Webhook silencioso: 3 envios aceitos ha 30 min e nenhum evento desde entao alerta;
	// envios anteriores a troca de provider nao contam.
	for i := 0; i < 3; i++ {
		if _, err := pool.Exec(ctx, `insert into messaging.messages(account_id,conversation_id,instance_id,instance_scope_key,
			direction,content,status,external_message_id,created_at) values ($1,$2,$3,'loja-num','OUTBOUND','x','SENT',$4,now() - interval '30 minutes')`,
			accA, conv, inst, fmt.Sprintf("wamid.quiet%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `update messaging.webhook_events set received_at = now() - interval '1 hour' where account_id=$1`, accA); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `update messaging.audit_events set created_at = now() - interval '1 hour'
		where account_id=$1 and event_type='WHATSAPP_INSTANCE_PROVIDER_CHANGED'`, accA); err != nil {
		t.Fatal(err)
	}
	health = CloudHealth{}
	if err := store.cloudHealth(ctx, &health); err != nil || len(health.WebhookSilent) != 1 || health.WebhookSilent[0].Unconfirmed != 3 {
		t.Fatalf("webhook silencioso = %+v %v", health.WebhookSilent, err)
	}
	if _, err := pool.Exec(ctx, `update messaging.audit_events set created_at = now() - interval '5 minutes'
		where account_id=$1 and event_type='WHATSAPP_INSTANCE_PROVIDER_CHANGED'`, accA); err != nil {
		t.Fatal(err)
	}
	health = CloudHealth{}
	if err := store.cloudHealth(ctx, &health); err != nil || len(health.WebhookSilent) != 0 {
		t.Fatalf("envios antes da troca contaram como silencio: %+v %v", health.WebhookSilent, err)
	}

	// 6) Volta para a Evolution: credencial ativa vazia (Evolution usa a chave global), a da
	// Meta continua guardada e a troca de volta funciona sem reconfigurar.
	view, err = cloud.SwitchProvider(ctx, accA, asAna, inst, ProviderSwitchInput{Provider: "evolution", ExpectedProvider: "meta_whatsapp_cloud"})
	if err != nil || view.Active || !view.Configured || activeCipher() != "" {
		t.Fatalf("volta para evolution = %+v %v active=%q", view, err, activeCipher())
	}
	if _, err := cloud.SwitchProvider(ctx, accA, asAna, inst, ProviderSwitchInput{Provider: "meta_whatsapp_cloud", ExpectedProvider: "evolution"}); err != nil {
		t.Fatalf("segunda troca para meta: %v", err)
	}
	var audits int
	if err := pool.QueryRow(ctx, `select count(*) from messaging.audit_events where account_id=$1
		and event_type in ('WHATSAPP_INSTANCE_PROVIDER_CHANGED','WHATSAPP_INSTANCE_CLOUD_CONFIGURED')`, accA).Scan(&audits); err != nil || audits != 5 {
		t.Fatalf("auditoria = %d %v (esperado 2 configs + 3 trocas)", audits, err)
	}

	// 7) Sem config da Meta, a troca e recusada com erro acionavel.
	if _, err := pool.Exec(ctx, `update messaging.whatsapp_instances set provider='evolution', credentials_ciphertext=null where id=$1`, inst); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `delete from messaging.whatsapp_instance_provider_credentials where instance_id=$1`, inst); err != nil {
		t.Fatal(err)
	}
	if _, err := cloud.SwitchProvider(ctx, accA, asAna, inst, ProviderSwitchInput{Provider: "meta_whatsapp_cloud"}); !errors.Is(err, ErrProviderNotConfigured) {
		t.Fatalf("troca sem config = %v", err)
	}

	// 8) Retrato de saude: numero oficial contado (0 aqui, pois voltou para a Evolution).
	health = CloudHealth{}
	if err := store.cloudHealth(ctx, &health); err != nil || health.Instances != 0 {
		t.Fatalf("cloud health = %+v %v", health, err)
	}
}
