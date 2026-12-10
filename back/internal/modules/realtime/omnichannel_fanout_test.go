package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	omnichannelmodule "github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel"
)

// fakeProjector simula a leitura autoritativa: cada usuario ve as conversas da lista dele.
type fakeProjector struct {
	mu            sync.Mutex
	scopeKeys     map[string][]string        // userID -> instancias alcancadas
	visibleConvs  map[string]map[string]bool // userID -> conversa -> ve
	targets       map[string]omnichannelmodule.RealtimeChangeTarget
	failProject   atomic.Bool
	visibilityHit atomic.Int64
	targetHit     atomic.Int64
	projectHit    atomic.Int64
}

func newFakeProjector() *fakeProjector {
	return &fakeProjector{
		scopeKeys:    map[string][]string{},
		visibleConvs: map[string]map[string]bool{},
		targets:      map[string]omnichannelmodule.RealtimeChangeTarget{},
	}
}

func (f *fakeProjector) RealtimeVisibility(_ context.Context, _ string, userID string) (omnichannelmodule.VisibilityScope, bool, error) {
	f.visibilityHit.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	keys, ok := f.scopeKeys[userID]
	return omnichannelmodule.VisibilityScope{UserID: userID, InstanceScopeKeys: keys}, ok, nil
}

func (f *fakeProjector) RealtimeResolveTarget(_ context.Context, _ string, conversationID, messageID string) (omnichannelmodule.RealtimeChangeTarget, bool, error) {
	f.targetHit.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	key := conversationID
	if key == "" {
		key = "msg:" + messageID
	}
	target, ok := f.targets[key]
	return target, ok, nil
}

func (f *fakeProjector) RealtimeProjectConversation(_ context.Context, _ string, visibility omnichannelmodule.VisibilityScope, conversationID string) (*omnichannelmodule.ConversationView, error) {
	f.projectHit.Add(1)
	if f.failProject.Load() {
		return nil, errors.New("boom")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.visibleConvs[visibility.UserID][conversationID] {
		return nil, nil
	}
	return &omnichannelmodule.ConversationView{ID: conversationID}, nil
}

func (f *fakeProjector) RealtimeProjectMessage(_ context.Context, _ string, visibility omnichannelmodule.VisibilityScope, conversationID, messageID string) (*omnichannelmodule.MessageView, error) {
	f.projectHit.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.visibleConvs[visibility.UserID][conversationID] {
		return nil, nil
	}
	return &omnichannelmodule.MessageView{ID: messageID, ConversationID: conversationID, Content: "oi"}, nil
}

func (f *fakeProjector) allow(userID, scopeKey, conversationID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scopeKeys[userID] = append(f.scopeKeys[userID], scopeKey)
	if f.visibleConvs[userID] == nil {
		f.visibleConvs[userID] = map[string]bool{}
	}
	f.visibleConvs[userID][conversationID] = true
}

func receive(t *testing.T, sub *omniSubscriber, wait time.Duration) (Event, bool) {
	t.Helper()
	select {
	case frame := <-sub.frames:
		if frame == nil {
			return Event{}, false
		}
		var event Event
		if err := json.Unmarshal(frame, &event); err != nil {
			t.Fatalf("frame invalido: %v", err)
		}
		return event, true
	case <-time.After(wait):
		return Event{}, false
	}
}

const testAccount = "acc-1"

func setupTwoUsers() (*fakeProjector, *omniFanout) {
	projector := newFakeProjector()
	projector.targets["conv-a"] = omnichannelmodule.RealtimeChangeTarget{ConversationID: "conv-a", InstanceScopeKey: "inst-a", Channel: "WHATSAPP"}
	projector.targets["msg:msg-1"] = projector.targets["conv-a"]
	projector.allow("ana", "inst-a", "conv-a")
	projector.allow("bia", "inst-b", "conv-b") // Bia nao alcanca a instancia da conversa A
	return projector, newOmniFanout(projector, nil)
}

func TestFanoutDeliversOnlyToWhoCanSee(t *testing.T) {
	projector, fanout := setupTwoUsers()
	ana := fanout.subscribe(testAccount, "ana")
	bia := fanout.subscribe(testAccount, "bia")

	fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindMessage, messageID: "msg-1", conversationID: "conv-a"})

	event, ok := receive(t, ana, time.Second)
	if !ok || event.Type != omnichannelMessageEventType {
		t.Fatalf("Ana deveria receber a mensagem, recebeu %+v", event)
	}
	if event.Payload["message"] == nil || event.Payload["conversation"] == nil {
		t.Fatalf("payload sem mensagem/conversa: %+v", event.Payload)
	}
	if _, ok := receive(t, bia, 200*time.Millisecond); ok {
		t.Fatal("Bia nao alcanca a instancia e nao pode receber nada")
	}
	// Bia foi descartada em memoria: so a Ana gerou consultas de projecao (conversa + mensagem).
	if got := projector.projectHit.Load(); got != 2 {
		t.Fatalf("projecoes = %d, quero 2 (so a Ana)", got)
	}
}

func TestFanoutWithoutAudienceDoesNoQueries(t *testing.T) {
	projector, fanout := setupTwoUsers()
	sub := fanout.subscribe("outra-conta", "ana")
	fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindMessage, messageID: "msg-1", conversationID: "conv-a"})
	time.Sleep(200 * time.Millisecond)
	if projector.targetHit.Load() != 0 || projector.projectHit.Load() != 0 {
		t.Fatal("ninguem conectado na conta: nenhuma consulta deveria rodar")
	}
	if _, ok := receive(t, sub, 50*time.Millisecond); ok {
		t.Fatal("assinante de outra conta nao recebe nada")
	}
}

func TestFanoutCoalescesBursts(t *testing.T) {
	projector, fanout := setupTwoUsers()
	ana := fanout.subscribe(testAccount, "ana")
	for i := 0; i < 20; i++ { // 20 ACKs da mesma mensagem dentro da janela
		fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindMessage, messageID: "msg-1", conversationID: "conv-a"})
	}
	fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindConversation, conversationID: "conv-a"})
	if _, ok := receive(t, ana, time.Second); !ok {
		t.Fatal("Ana deveria receber um frame")
	}
	if _, ok := receive(t, ana, 200*time.Millisecond); ok {
		t.Fatal("rajada coalescida deveria gerar um unico frame")
	}
	if got := projector.targetHit.Load(); got != 1 {
		t.Fatalf("resolucoes de alvo = %d, quero 1", got)
	}
}

func TestFanoutCachesVisibilityAndReloadsOnAccessChange(t *testing.T) {
	projector, fanout := setupTwoUsers()
	ana := fanout.subscribe(testAccount, "ana")
	for i := 0; i < 3; i++ {
		fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindConversation, conversationID: "conv-a"})
		if _, ok := receive(t, ana, time.Second); !ok {
			t.Fatal("frame esperado")
		}
	}
	if got := projector.visibilityHit.Load(); got != 1 {
		t.Fatalf("escopo carregado %d vezes, quero 1 (cache)", got)
	}
	fanout.broadcastInvalidation(testAccount, []byte(`{"type":"omnichannel.invalidate"}`), true)
	if _, ok := receive(t, ana, time.Second); !ok {
		t.Fatal("invalidacao deveria chegar")
	}
	if !ana.recheck.Load() {
		t.Fatal("mudanca de acesso deveria pedir revalidacao do socket")
	}
	fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindConversation, conversationID: "conv-a"})
	if _, ok := receive(t, ana, time.Second); !ok {
		t.Fatal("frame esperado")
	}
	if got := projector.visibilityHit.Load(); got != 2 {
		t.Fatalf("escopo deveria ser recarregado apos mudanca de acesso, cargas = %d", got)
	}
}

func TestFanoutProjectionErrorRequestsResync(t *testing.T) {
	projector, fanout := setupTwoUsers()
	projector.failProject.Store(true)
	ana := fanout.subscribe(testAccount, "ana")
	fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindConversation, conversationID: "conv-a"})
	time.Sleep(250 * time.Millisecond)
	if !ana.resync.Load() {
		t.Fatal("erro de projecao deve pedir resync (refresh suave), nunca perder silenciosamente")
	}
}

func TestFanoutFullSubscriberBufferMarksResync(t *testing.T) {
	_, fanout := setupTwoUsers()
	ana := fanout.subscribe(testAccount, "ana")
	for i := 0; i < omniSubscriberBuffer+5; i++ {
		fanout.deliver(ana, []byte("{}"))
	}
	if !ana.resync.Load() || ana.dropped.Load() != 5 {
		t.Fatalf("buffer cheio: resync=%v dropped=%d", ana.resync.Load(), ana.dropped.Load())
	}
}

func TestFanoutStatsKeepTrafficOfClosedSessions(t *testing.T) {
	_, fanout := setupTwoUsers()
	ana := fanout.subscribe(testAccount, "ana")
	ana.framesSent.Add(3)
	ana.bytesSent.Add(300)
	fanout.unsubscribe(ana)
	stats := fanout.stats()
	if len(stats.Users) != 1 || stats.Users[0].Bytes != 300 || stats.Users[0].Sessions != 1 {
		t.Fatalf("trafego por usuario perdido: %+v", stats.Users)
	}
	if stats.Connections != 0 || stats.ConnectionsOpened != 1 || stats.ConnectionsClosed != 1 {
		t.Fatalf("conexoes: %+v", stats)
	}
	if again := fanout.stats(); len(again.Users) != 0 {
		t.Fatalf("janela seguinte deveria estar vazia: %+v", again.Users)
	}
}

func TestFanoutStatsReportsOnlyTheWindow(t *testing.T) {
	_, fanout := setupTwoUsers()
	ana := fanout.subscribe(testAccount, "ana")
	ana.bytesSent.Add(100)
	if first := fanout.stats(); len(first.Users) != 1 || first.Users[0].Bytes != 100 || first.Users[0].Connections != 1 {
		t.Fatalf("primeira janela: %+v", first.Users)
	}
	ana.bytesSent.Add(40)
	fanout.unsubscribe(ana)
	second := fanout.stats()
	if len(second.Users) != 1 || second.Users[0].Bytes != 40 || second.Users[0].Sessions != 1 {
		t.Fatalf("segunda janela deveria ter so os 40 bytes novos: %+v", second.Users)
	}
}

func TestFanoutProjectsOncePerUserAcrossTabs(t *testing.T) {
	projector, fanout := setupTwoUsers()
	tabs := []*omniSubscriber{
		fanout.subscribe(testAccount, "ana"),
		fanout.subscribe(testAccount, "ana"),
		fanout.subscribe(testAccount, "ana"),
	}
	fanout.enqueue(omniChange{accountID: testAccount, kind: omniKindMessage, messageID: "msg-1", conversationID: "conv-a"})
	for index, tab := range tabs {
		if event, ok := receive(t, tab, time.Second); !ok || event.Type != omnichannelMessageEventType {
			t.Fatalf("aba %d sem a mensagem: %+v", index, event)
		}
	}
	// 1 usuario, 1 mensagem: conversa + mensagem = 2 projecoes, nao 6.
	if got := projector.projectHit.Load(); got != 2 {
		t.Fatalf("projecoes = %d, esperava 2 (uma por usuario, nao por aba)", got)
	}
	if got := projector.visibilityHit.Load(); got != 1 {
		t.Fatalf("cargas de visibilidade = %d, esperava 1", got)
	}
}

func TestOmniChangeFromEventKeepsOnlyIDs(t *testing.T) {
	change, ok := omniChangeFromEvent(omnichannelmodule.RealtimeEvent{
		Type: omnichannelmodule.RealtimeEventMessageCreated, AccountID: testAccount, ResourceID: "msg-1",
		Payload: map[string]any{"id": "msg-1", "conversationId": "conv-a", "content": "segredo"},
	})
	if !ok || change.messageID != "msg-1" || change.conversationID != "conv-a" || change.kind != omniKindMessage {
		t.Fatalf("change = %+v", change)
	}
	if _, ok := omniChangeFromEvent(omnichannelmodule.RealtimeEvent{Type: "omnichannel.invalidate", AccountID: testAccount}); ok {
		t.Fatal("invalidacao nao e ponteiro de mudanca")
	}
}
