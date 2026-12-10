package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	omnichannelmodule "github.com/mikewade2k16/lista-da-vez/back/internal/modules/omnichannel"
)

// Realtime do omnichannel entregue POR USUARIO (docs/omnichannel/REALTIME_POR_USUARIO.md).
//
// Cada assinante recebe a mensagem/conversa ja projetada com o escopo DELE, pela mesma
// leitura do REST (OmnichannelProjector). O cliente aplica o evento sem reler a lista.
//
// Custo controlado:
//   - ninguem conectado na conta => nenhuma consulta;
//   - rajadas sao coalescidas (janela curta, chave por mensagem/conversa);
//   - o alvo (conversa/instancia) e resolvido uma vez por mudanca, e quem nao alcanca a
//     instancia e descartado em memoria antes de qualquer consulta por usuario;
//   - o escopo de acesso do assinante fica em cache (TTL + invalidacao por evento de acesso);
//   - projecoes rodam com concorrencia limitada; fila cheia vira "resync" (refresh suave), nunca
//     bloqueio do produtor (webhook/requisicao).

// OmnichannelProjector e implementado por *omnichannel.Service.
type OmnichannelProjector interface {
	RealtimeVisibility(ctx context.Context, accountID, userID string) (omnichannelmodule.VisibilityScope, bool, error)
	RealtimeResolveTarget(ctx context.Context, accountID, conversationID, messageID string) (omnichannelmodule.RealtimeChangeTarget, bool, error)
	RealtimeProjectConversation(ctx context.Context, accountID string, visibility omnichannelmodule.VisibilityScope, conversationID string) (*omnichannelmodule.ConversationView, error)
	RealtimeProjectMessage(ctx context.Context, accountID string, visibility omnichannelmodule.VisibilityScope, conversationID, messageID string) (*omnichannelmodule.MessageView, error)
}

const (
	omnichannelMessageEventType      = "omnichannel.message"
	omnichannelConversationEventType = "omnichannel.conversation"

	omniCoalesceWindow     = 60 * time.Millisecond
	omniBatchMax           = 256
	omniQueueSize          = 4096
	omniSubscriberBuffer   = 64
	omniVisibilityTTL      = 60 * time.Second
	omniProjectConcurrency = 4
	omniChangeTimeout      = 8 * time.Second
	omniGuardInterval      = 60 * time.Second

	omniKindMessage      = "message"
	omniKindConversation = "conversation"
)

type omniChange struct {
	accountID      string
	kind           string
	conversationID string
	messageID      string
	queuedAt       time.Time
}

func (change omniChange) key() string {
	if change.kind == omniKindMessage {
		return change.accountID + "|m|" + change.messageID
	}
	return change.accountID + "|c|" + change.conversationID
}

type omniSubscriber struct {
	id          uint64
	accountID   string
	userID      string
	connectedAt time.Time
	frames      chan []byte
	resync      atomic.Bool // houve descarte: o cliente precisa reler (refresh suave)
	recheck     atomic.Bool // acesso mudou: revalidar permissao do socket ja

	mu           sync.Mutex
	visibility   omnichannelmodule.VisibilityScope
	visible      bool
	visibilityAt time.Time

	framesSent atomic.Int64
	bytesSent  atomic.Int64
	dropped    atomic.Int64

	// reported* e o que ja entrou numa janela de stats (protegido por omniFanout.trafficMu).
	reportedFrames  int64
	reportedBytes   int64
	reportedDropped int64
}

// requestResync marca o resync e acorda o escritor (frame nil = so verificar o resync).
func (sub *omniSubscriber) requestResync() {
	sub.resync.Store(true)
	select {
	case sub.frames <- nil:
	default:
	}
}

func (sub *omniSubscriber) invalidateVisibility() {
	sub.mu.Lock()
	sub.visibilityAt = time.Time{}
	sub.mu.Unlock()
}

// omniFanoutCounters sao contadores monotonicos do processo (deltas sao calculados por quem le).
type omniFanoutCounters struct {
	changesQueued      atomic.Int64
	changesCoalesced   atomic.Int64
	changesQueueFull   atomic.Int64
	changesNoAudience  atomic.Int64
	changesProcessed   atomic.Int64
	targetLookups      atomic.Int64
	visibilityLoads    atomic.Int64
	projections        atomic.Int64
	projectionErrors   atomic.Int64
	skippedPrefilter   atomic.Int64
	framesSent         atomic.Int64
	bytesSent          atomic.Int64
	framesDropped      atomic.Int64
	invalidationsSent  atomic.Int64
	connectionsOpened  atomic.Int64
	connectionsClosed  atomic.Int64
	fanoutLatencyMsSum atomic.Int64
	fanoutLatencyMax   atomic.Int64
}

type omniFanout struct {
	projector OmnichannelProjector
	logger    *slog.Logger
	queue     chan omniChange
	startOnce sync.Once
	nextID    atomic.Uint64

	mu       sync.RWMutex
	accounts map[string]map[*omniSubscriber]struct{}

	counters omniFanoutCounters
	// userTraffic guarda o trafego ainda nao reportado de assinantes que ja desconectaram,
	// para o relatorio por usuario nao perder conexoes curtas. stats() esvazia o mapa: ele
	// so tem os usuarios da janela corrente e nao cresce com o tempo de vida do processo.
	trafficMu   sync.Mutex
	userTraffic map[string]*omniUserTraffic
}

type omniUserTraffic struct {
	accountID string
	frames    int64
	bytes     int64
	dropped   int64
	sessions  int64
}

func newOmniFanout(projector OmnichannelProjector, logger *slog.Logger) *omniFanout {
	if logger == nil {
		logger = slog.Default()
	}
	return &omniFanout{
		projector:   projector,
		logger:      logger,
		queue:       make(chan omniChange, omniQueueSize),
		accounts:    map[string]map[*omniSubscriber]struct{}{},
		userTraffic: map[string]*omniUserTraffic{},
	}
}

func (fanout *omniFanout) start() {
	fanout.startOnce.Do(func() { go fanout.run() })
}

func (fanout *omniFanout) subscribe(accountID, userID string) *omniSubscriber {
	fanout.start()
	sub := &omniSubscriber{
		id:          fanout.nextID.Add(1),
		accountID:   accountID,
		userID:      userID,
		connectedAt: time.Now(),
		frames:      make(chan []byte, omniSubscriberBuffer),
	}
	fanout.mu.Lock()
	if fanout.accounts[accountID] == nil {
		fanout.accounts[accountID] = map[*omniSubscriber]struct{}{}
	}
	fanout.accounts[accountID][sub] = struct{}{}
	fanout.mu.Unlock()
	fanout.counters.connectionsOpened.Add(1)
	return sub
}

func (fanout *omniFanout) unsubscribe(sub *omniSubscriber) {
	fanout.mu.Lock()
	if subs := fanout.accounts[sub.accountID]; subs != nil {
		delete(subs, sub)
		if len(subs) == 0 {
			delete(fanout.accounts, sub.accountID)
		}
	}
	fanout.mu.Unlock()
	fanout.counters.connectionsClosed.Add(1)

	fanout.trafficMu.Lock()
	traffic := fanout.userTraffic[sub.userID]
	if traffic == nil {
		traffic = &omniUserTraffic{accountID: sub.accountID}
		fanout.userTraffic[sub.userID] = traffic
	}
	traffic.frames += sub.framesSent.Load() - sub.reportedFrames
	traffic.bytes += sub.bytesSent.Load() - sub.reportedBytes
	traffic.dropped += sub.dropped.Load() - sub.reportedDropped
	traffic.sessions++
	fanout.trafficMu.Unlock()
}

func (fanout *omniFanout) subscribers(accountID string) []*omniSubscriber {
	fanout.mu.RLock()
	defer fanout.mu.RUnlock()
	subs := fanout.accounts[accountID]
	out := make([]*omniSubscriber, 0, len(subs))
	for sub := range subs {
		out = append(out, sub)
	}
	return out
}

// enqueue nunca bloqueia o produtor. Fila cheia: os assinantes da conta recebem resync.
func (fanout *omniFanout) enqueue(change omniChange) {
	change.queuedAt = time.Now()
	select {
	case fanout.queue <- change:
		fanout.counters.changesQueued.Add(1)
	default:
		fanout.counters.changesQueueFull.Add(1)
		for _, sub := range fanout.subscribers(change.accountID) {
			sub.requestResync()
		}
	}
}

// broadcastInvalidation entrega o sinal opaco (mudanca de escopo/historico) e invalida o
// cache de acesso dos assinantes da conta.
func (fanout *omniFanout) broadcastInvalidation(accountID string, frame []byte, accessChanged bool) {
	for _, sub := range fanout.subscribers(accountID) {
		if accessChanged {
			sub.invalidateVisibility()
			sub.recheck.Store(true)
		}
		fanout.deliver(sub, frame)
		fanout.counters.invalidationsSent.Add(1)
	}
}

func (fanout *omniFanout) deliver(sub *omniSubscriber, frame []byte) {
	select {
	case sub.frames <- frame:
	default:
		sub.resync.Store(true)
		sub.dropped.Add(1)
		fanout.counters.framesDropped.Add(1)
	}
}

func (fanout *omniFanout) run() {
	for first := range fanout.queue {
		batch := map[string]omniChange{first.key(): first}
		order := []string{first.key()}
		timer := time.NewTimer(omniCoalesceWindow)
	collect:
		for len(batch) < omniBatchMax {
			select {
			case change := <-fanout.queue:
				key := change.key()
				if _, seen := batch[key]; seen {
					fanout.counters.changesCoalesced.Add(1)
					continue
				}
				batch[key] = change
				order = append(order, key)
			case <-timer.C:
				break collect
			}
		}
		timer.Stop()
		fanout.processBatch(batch, order)
	}
}

func (fanout *omniFanout) processBatch(batch map[string]omniChange, order []string) {
	// A mensagem ja leva a conversa atualizada: a mudanca de conversa do mesmo lote e redundante.
	coveredByMessage := map[string]bool{}
	for _, change := range batch {
		if change.kind == omniKindMessage && change.conversationID != "" {
			coveredByMessage[change.accountID+"|"+change.conversationID] = true
		}
	}
	for _, key := range order {
		change := batch[key]
		if change.kind == omniKindConversation && coveredByMessage[change.accountID+"|"+change.conversationID] {
			fanout.counters.changesCoalesced.Add(1)
			continue
		}
		fanout.process(change)
	}
}

func (fanout *omniFanout) process(change omniChange) {
	subs := fanout.subscribers(change.accountID)
	if len(subs) == 0 {
		fanout.counters.changesNoAudience.Add(1)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), omniChangeTimeout)
	defer cancel()

	fanout.counters.targetLookups.Add(1)
	target, found, err := fanout.projector.RealtimeResolveTarget(ctx, change.accountID, change.conversationID, change.messageID)
	if err != nil {
		fanout.counters.projectionErrors.Add(1)
		fanout.logger.Warn("omnichannel_realtime_target_failed", "account_id", change.accountID, "error", err)
		fanout.markResync(subs)
		return
	}
	if !found {
		return
	}

	// Abas do mesmo usuario veem exatamente a mesma projecao: projeta uma vez por usuario e
	// entrega o mesmo frame a todas as conexoes dele (4 abas = 1 leitura, nao 4).
	semaphore := make(chan struct{}, omniProjectConcurrency)
	var wg sync.WaitGroup
	for _, group := range groupSubscribersByUser(subs) {
		group := group
		wg.Add(1)
		semaphore <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-semaphore }()
			fanout.projectForUser(ctx, group, change, target)
		}()
	}
	wg.Wait()

	fanout.counters.changesProcessed.Add(1)
	latency := time.Since(change.queuedAt).Milliseconds()
	fanout.counters.fanoutLatencyMsSum.Add(latency)
	for {
		current := fanout.counters.fanoutLatencyMax.Load()
		if latency <= current || fanout.counters.fanoutLatencyMax.CompareAndSwap(current, latency) {
			break
		}
	}
}

func (fanout *omniFanout) markResync(subs []*omniSubscriber) {
	for _, sub := range subs {
		sub.requestResync()
	}
}

func (fanout *omniFanout) visibilityFor(ctx context.Context, sub *omniSubscriber) (omnichannelmodule.VisibilityScope, bool, error) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	if !sub.visibilityAt.IsZero() && time.Since(sub.visibilityAt) < omniVisibilityTTL {
		return sub.visibility, sub.visible, nil
	}
	fanout.counters.visibilityLoads.Add(1)
	visibility, visible, err := fanout.projector.RealtimeVisibility(ctx, sub.accountID, sub.userID)
	if err != nil {
		return omnichannelmodule.VisibilityScope{}, false, err
	}
	sub.visibility, sub.visible, sub.visibilityAt = visibility, visible, time.Now()
	return visibility, visible, nil
}

// groupSubscribersByUser agrupa as conexoes por usuario; o primeiro de cada grupo (menor
// id, deterministico) guarda o cache de visibilidade usado pelo grupo.
func groupSubscribersByUser(subs []*omniSubscriber) [][]*omniSubscriber {
	byUser := map[string][]*omniSubscriber{}
	order := []string{}
	for _, sub := range subs {
		if _, seen := byUser[sub.userID]; !seen {
			order = append(order, sub.userID)
		}
		byUser[sub.userID] = append(byUser[sub.userID], sub)
	}
	out := make([][]*omniSubscriber, 0, len(order))
	for _, userID := range order {
		group := byUser[userID]
		sort.Slice(group, func(i, j int) bool { return group[i].id < group[j].id })
		out = append(out, group)
	}
	return out
}

// projectForUser projeta a mudanca uma vez para o usuario e entrega a todas as conexoes dele.
func (fanout *omniFanout) projectForUser(ctx context.Context, group []*omniSubscriber, change omniChange, target omnichannelmodule.RealtimeChangeTarget) {
	frame, resync := fanout.projectFrame(ctx, group[0], change, target)
	for _, sub := range group {
		if resync {
			sub.requestResync()
		} else if frame != nil {
			fanout.deliver(sub, frame)
		}
	}
}

// projectFrame devolve o frame para o usuario do assinante; nil sem resync = nada a enviar
// (o usuario nao ve a conversa); resync = falha, o cliente precisa reler.
func (fanout *omniFanout) projectFrame(ctx context.Context, sub *omniSubscriber, change omniChange, target omnichannelmodule.RealtimeChangeTarget) ([]byte, bool) {
	visibility, visible, err := fanout.visibilityFor(ctx, sub)
	if err != nil {
		fanout.counters.projectionErrors.Add(1)
		return nil, true
	}
	if !visible || !omnichannelmodule.RealtimeMayInclude(visibility, target) {
		fanout.counters.skippedPrefilter.Add(1)
		return nil, false
	}

	fanout.counters.projections.Add(1)
	conversation, err := fanout.projector.RealtimeProjectConversation(ctx, change.accountID, visibility, target.ConversationID)
	if err != nil {
		fanout.counters.projectionErrors.Add(1)
		return nil, true
	}
	if conversation == nil {
		return nil, false // o usuario nao ve esta conversa: nada sai, nem o id
	}

	payload := map[string]any{"conversationId": target.ConversationID, "conversation": conversation}
	eventType := omnichannelConversationEventType
	if change.kind == omniKindMessage {
		fanout.counters.projections.Add(1)
		message, err := fanout.projector.RealtimeProjectMessage(ctx, change.accountID, visibility, target.ConversationID, change.messageID)
		if err != nil {
			fanout.counters.projectionErrors.Add(1)
			return nil, true
		}
		if message != nil {
			eventType = omnichannelMessageEventType
			payload["message"] = message
		}
	}

	frame, err := json.Marshal(Event{
		Type:      eventType,
		AccountID: change.accountID,
		Payload:   payload,
		SavedAt:   time.Now().UTC(),
	})
	if err != nil {
		fanout.counters.projectionErrors.Add(1)
		return nil, false
	}
	return frame, false
}

// OmnichannelRealtimeStats e o retrato do canal para a observabilidade.
type OmnichannelRealtimeStats struct {
	Enabled            bool                             `json:"enabled"`
	Connections        int                              `json:"connections"`
	ConnectedUsers     int                              `json:"connectedUsers"`
	ConnectedAccounts  int                              `json:"connectedAccounts"`
	QueueDepth         int                              `json:"queueDepth"`
	ChangesQueued      int64                            `json:"changesQueued"`
	ChangesCoalesced   int64                            `json:"changesCoalesced"`
	ChangesQueueFull   int64                            `json:"changesQueueFull"`
	ChangesNoAudience  int64                            `json:"changesNoAudience"`
	ChangesProcessed   int64                            `json:"changesProcessed"`
	TargetLookups      int64                            `json:"targetLookups"`
	VisibilityLoads    int64                            `json:"visibilityLoads"`
	Projections        int64                            `json:"projections"`
	ProjectionErrors   int64                            `json:"projectionErrors"`
	SkippedPrefilter   int64                            `json:"skippedPrefilter"`
	FramesSent         int64                            `json:"framesSent"`
	BytesSent          int64                            `json:"bytesSent"`
	FramesDropped      int64                            `json:"framesDropped"`
	InvalidationsSent  int64                            `json:"invalidationsSent"`
	ConnectionsOpened  int64                            `json:"connectionsOpened"`
	ConnectionsClosed  int64                            `json:"connectionsClosed"`
	FanoutLatencyMsSum int64                            `json:"fanoutLatencyMsSum"`
	FanoutLatencyMsMax int64                            `json:"fanoutLatencyMsMax"`
	Users              []OmnichannelRealtimeUserTraffic `json:"users"`
}

// OmnichannelRealtimeUserTraffic e o trafego acumulado de um usuario (sessoes encerradas +
// conexoes abertas). Somente ids opacos: nada de nome, telefone ou conteudo.
type OmnichannelRealtimeUserTraffic struct {
	UserID      string `json:"userId"`
	AccountID   string `json:"accountId"`
	Connections int    `json:"connections"`
	Sessions    int64  `json:"sessions"`
	Frames      int64  `json:"frames"`
	Bytes       int64  `json:"bytes"`
	Dropped     int64  `json:"dropped"`
}

// omniStatsMaxUsers limita o detalhe por usuario na amostra (os maiores consumidores).
const omniStatsMaxUsers = 50

// stats devolve contadores globais ACUMULADOS (o coletor tira o delta) e o trafego por
// usuario DA JANELA desde a leitura anterior (frames/bytes/drops so do intervalo). O
// FanoutLatencyMsMax tambem e da janela. Chamado por um unico coletor (a cada 60 s).
func (fanout *omniFanout) stats() OmnichannelRealtimeStats {
	out := OmnichannelRealtimeStats{Enabled: true}
	users := map[string]*OmnichannelRealtimeUserTraffic{}
	accounts := map[string]bool{}

	fanout.trafficMu.Lock()
	defer fanout.trafficMu.Unlock()
	for userID, traffic := range fanout.userTraffic {
		users[userID] = &OmnichannelRealtimeUserTraffic{UserID: userID, AccountID: traffic.accountID,
			Sessions: traffic.sessions, Frames: traffic.frames, Bytes: traffic.bytes, Dropped: traffic.dropped}
	}
	fanout.userTraffic = map[string]*omniUserTraffic{}

	fanout.mu.RLock()
	for accountID, subs := range fanout.accounts {
		if len(subs) > 0 {
			accounts[accountID] = true
		}
		for sub := range subs {
			out.Connections++
			item := users[sub.userID]
			if item == nil {
				item = &OmnichannelRealtimeUserTraffic{UserID: sub.userID, AccountID: sub.accountID}
				users[sub.userID] = item
			}
			item.Connections++
			frames, bytes, dropped := sub.framesSent.Load(), sub.bytesSent.Load(), sub.dropped.Load()
			item.Frames += frames - sub.reportedFrames
			item.Bytes += bytes - sub.reportedBytes
			item.Dropped += dropped - sub.reportedDropped
			sub.reportedFrames, sub.reportedBytes, sub.reportedDropped = frames, bytes, dropped
		}
	}
	fanout.mu.RUnlock()

	for _, item := range users {
		if item.Connections > 0 {
			out.ConnectedUsers++
		}
		out.Users = append(out.Users, *item)
	}
	sort.Slice(out.Users, func(i, j int) bool {
		if out.Users[i].Bytes != out.Users[j].Bytes {
			return out.Users[i].Bytes > out.Users[j].Bytes
		}
		return out.Users[i].UserID < out.Users[j].UserID
	})
	if len(out.Users) > omniStatsMaxUsers {
		out.Users = out.Users[:omniStatsMaxUsers]
	}
	out.ConnectedAccounts = len(accounts)
	out.QueueDepth = len(fanout.queue)

	c := &fanout.counters
	out.ChangesQueued = c.changesQueued.Load()
	out.ChangesCoalesced = c.changesCoalesced.Load()
	out.ChangesQueueFull = c.changesQueueFull.Load()
	out.ChangesNoAudience = c.changesNoAudience.Load()
	out.ChangesProcessed = c.changesProcessed.Load()
	out.TargetLookups = c.targetLookups.Load()
	out.VisibilityLoads = c.visibilityLoads.Load()
	out.Projections = c.projections.Load()
	out.ProjectionErrors = c.projectionErrors.Load()
	out.SkippedPrefilter = c.skippedPrefilter.Load()
	out.FramesSent = c.framesSent.Load()
	out.BytesSent = c.bytesSent.Load()
	out.FramesDropped = c.framesDropped.Load()
	out.InvalidationsSent = c.invalidationsSent.Load()
	out.ConnectionsOpened = c.connectionsOpened.Load()
	out.ConnectionsClosed = c.connectionsClosed.Load()
	out.FanoutLatencyMsSum = c.fanoutLatencyMsSum.Load()
	out.FanoutLatencyMsMax = c.fanoutLatencyMax.Swap(0)
	return out
}

// omniChangeFromEvent traduz os eventos ricos do modulo em ponteiros de mudanca. O conteudo
// do evento original e descartado: so os ids seguem, e a projecao relê do banco por usuario.
func omniChangeFromEvent(evt omnichannelmodule.RealtimeEvent) (omniChange, bool) {
	accountID := strings.TrimSpace(evt.AccountID)
	if accountID == "" {
		return omniChange{}, false
	}
	text := func(key string) string {
		value, _ := evt.Payload[key].(string)
		return strings.TrimSpace(value)
	}
	switch strings.TrimSpace(evt.Type) {
	case omnichannelmodule.RealtimeEventMessageCreated, omnichannelmodule.RealtimeEventMessageUpdated:
		messageID := firstNonBlank(text("id"), text("messageId"), strings.TrimSpace(evt.ResourceID))
		if messageID == "" {
			return omniChange{}, false
		}
		return omniChange{accountID: accountID, kind: omniKindMessage, messageID: messageID,
			conversationID: text("conversationId")}, true
	case omnichannelmodule.RealtimeEventConversationUpdated:
		conversationID := firstNonBlank(text("id"), strings.TrimSpace(evt.ResourceID))
		if conversationID == "" {
			return omniChange{}, false
		}
		return omniChange{accountID: accountID, kind: omniKindConversation, conversationID: conversationID}, true
	}
	return omniChange{}, false
}

func firstNonBlank(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
