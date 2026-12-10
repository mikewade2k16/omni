package observability

import (
	"log/slog"
	"testing"
	"time"
)

// Todas as requisicoes autenticadas entram no agregado por usuario (independente da
// amostragem de obs.http_requests); anonimas ficam de fora.
func TestUserTrafficCountsEveryAuthenticatedRequest(t *testing.T) {
	r := newRecorder(Config{BufferSize: 10}, slog.Default())
	at := time.Date(2026, 12, 9, 14, 20, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		r.aggregateRequest(httpEvent{OccurredAt: at, Route: "GET /v1/omnichannel/conversations", PathModule: "omnichannel",
			Status: 200, DurationMS: 10, ResponseBytes: 1000, UserID: "u1", AccountID: "a1", QueryCount: 2})
	}
	r.aggregateRequest(httpEvent{OccurredAt: at, Route: "POST /v1/omnichannel/x", PathModule: "omnichannel",
		Status: 503, DurationMS: 40, ResponseBytes: 50, UserID: "u1", AccountID: "a1"})
	r.aggregateRequest(httpEvent{OccurredAt: at, Route: "GET /v1/feedback", PathModule: "feedback", Status: 404, UserID: "u1", AccountID: "a1"})
	r.aggregateRequest(httpEvent{OccurredAt: at, Route: "GET /healthz", PathModule: "healthz", Status: 200})

	users := r.takeUserTraffic()
	if len(users) != 2 {
		t.Fatalf("esperava 2 chaves (omnichannel e feedback do u1), veio %d", len(users))
	}
	omni := users[userTrafficKey{Bucket: at.Truncate(time.Hour), UserID: "u1", AccountID: "a1", PathModule: "omnichannel"}]
	if omni == nil || omni.Calls != 4 || omni.ResponseBytes != 3050 || omni.Errors5xx != 1 || omni.QueriesTotal != 6 || omni.MaxMS != 40 {
		t.Fatalf("agregado do omnichannel: %+v", omni)
	}
	feedback := users[userTrafficKey{Bucket: at.Truncate(time.Hour), UserID: "u1", AccountID: "a1", PathModule: "feedback"}]
	if feedback == nil || feedback.Errors4xx != 1 {
		t.Fatalf("agregado do feedback: %+v", feedback)
	}
	if again := r.takeUserTraffic(); len(again) != 0 {
		t.Fatalf("take deveria esvaziar o mapa, sobrou %d", len(again))
	}
}

func TestUserTrafficIsBounded(t *testing.T) {
	r := newRecorder(Config{BufferSize: 10}, slog.Default())
	at := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
	r.aggMu.Lock()
	for i := 0; i < userTrafficMaxKeys+10; i++ {
		r.aggregateUser(httpEvent{OccurredAt: at, UserID: "u", AccountID: "a", PathModule: string(rune('a'+i%26)) + time.Duration(i).String()})
	}
	r.aggMu.Unlock()
	if got := len(r.takeUserTraffic()); got != userTrafficMaxKeys {
		t.Fatalf("mapa deveria parar em %d, ficou %d", userTrafficMaxKeys, got)
	}
}
