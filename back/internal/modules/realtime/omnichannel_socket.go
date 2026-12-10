package realtime

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
)

// serveOmnichannelPayloadSocket e o socket do canal omnichannel no modo por usuario. Os frames
// ja chegam serializados do fan-out (um json.Marshal por assinante, nada no caminho de escrita).
//
// Permissao: validada no upgrade, a cada omniGuardInterval e imediatamente depois de uma
// mudanca de escopo (recheck). Perdeu acesso: close 1008 "access_changed", como no legado.
func (service *Service) serveOmnichannelPayloadSocket(w http.ResponseWriter, r *http.Request, principal auth.Principal, accountID string) {
	connection, err := service.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer connection.Close()

	connection.SetReadLimit(maxMessageSize)
	_ = connection.SetReadDeadline(time.Now().Add(pongWait))
	connection.SetPongHandler(func(string) error {
		_ = connection.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	fanout := service.omni
	sub := fanout.subscribe(accountID, principal.UserID)
	defer fanout.unsubscribe(sub)

	done := make(chan struct{})
	go service.readPumpWithRateLimit(connection, done)

	lastGuard := time.Now()
	guard := func(force bool) bool {
		if !force && time.Since(lastGuard) < omniGuardInterval {
			return true
		}
		lastGuard = time.Now()
		if err := service.authorizeOmnichannelAccount(r.Context(), principal, accountID); err != nil {
			deadline := time.Now().Add(writeWait)
			_ = connection.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "access_changed"), deadline)
			return false
		}
		return true
	}

	write := func(frame []byte) bool {
		_ = connection.SetWriteDeadline(time.Now().Add(writeWait))
		if err := connection.WriteMessage(websocket.TextMessage, frame); err != nil {
			return false
		}
		sub.framesSent.Add(1)
		sub.bytesSent.Add(int64(len(frame)))
		fanout.counters.framesSent.Add(1)
		fanout.counters.bytesSent.Add(int64(len(frame)))
		return true
	}

	connected, _ := json.Marshal(Event{Type: EventTypeConnected, AccountID: accountID, SavedAt: time.Now().UTC()})
	if !write(connected) {
		return
	}

	// Houve descarte (fila cheia/erro de projecao): um unico sinal opaco faz o cliente reler
	// em segundo plano. Nunca um por evento perdido.
	flushResync := func() bool {
		if !sub.resync.CompareAndSwap(true, false) {
			return true
		}
		eventID, ok := omnichannelOpaqueEventID()
		if !ok {
			return true
		}
		now := time.Now().UTC()
		frame, _ := json.Marshal(Event{Type: omnichannelInvalidateEventType, AccountID: accountID, SavedAt: now,
			Payload: map[string]any{"eventId": eventID, "reason": omnichannelInvalidateReasonMessageChanged,
				"occurredAt": now.Format(time.RFC3339Nano)}})
		fanout.counters.invalidationsSent.Add(1)
		return write(frame)
	}

	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if !guard(sub.recheck.Swap(false)) || !flushResync() {
				return
			}
			_ = connection.SetWriteDeadline(time.Now().Add(writeWait))
			if err := connection.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		case frame := <-sub.frames:
			if !guard(sub.recheck.Swap(false)) || !flushResync() {
				return
			}
			if frame != nil && !write(frame) {
				return
			}
		}
	}
}
