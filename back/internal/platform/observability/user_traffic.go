package observability

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Trafego REST exato por usuario (obs.user_traffic_hourly, migration 0338). Conta TODAS as
// requisicoes autenticadas, ao contrario de obs.http_requests (amostrado). Em memoria: uma
// entrada por (hora, usuario, conta, modulo) ate o proximo flush.

type userTrafficKey struct {
	Bucket     time.Time
	UserID     string
	AccountID  string
	PathModule string
}

type userTrafficAggregate struct {
	Calls         int64
	Errors4xx     int64
	Errors5xx     int64
	TotalMS       float64
	MaxMS         float64
	ResponseBytes int64
	QueriesTotal  int64
}

// userTrafficMaxKeys limita a memoria entre dois flushes (uma entrada ~100 bytes).
const userTrafficMaxKeys = 50000

// aggregateUser soma a requisicao no agregado do usuario. Chamado com r.aggMu travado.
func (r *recorder) aggregateUser(event httpEvent) {
	if event.UserID == "" {
		return
	}
	key := userTrafficKey{Bucket: hourBucket(event.OccurredAt), UserID: event.UserID,
		AccountID: event.AccountID, PathModule: event.PathModule}
	agg, ok := r.users[key]
	if !ok {
		if len(r.users) >= userTrafficMaxKeys {
			r.dropped.Add(1)
			return
		}
		agg = &userTrafficAggregate{}
		r.users[key] = agg
	}
	agg.Calls++
	switch {
	case event.Status >= 500:
		agg.Errors5xx++
	case event.Status >= 400:
		agg.Errors4xx++
	}
	agg.TotalMS += event.DurationMS
	agg.MaxMS = max(agg.MaxMS, event.DurationMS)
	agg.ResponseBytes += event.ResponseBytes
	agg.QueriesTotal += int64(event.QueryCount)
}

func (r *recorder) takeUserTraffic() map[userTrafficKey]*userTrafficAggregate {
	r.aggMu.Lock()
	defer r.aggMu.Unlock()
	users := r.users
	r.users = make(map[userTrafficKey]*userTrafficAggregate)
	return users
}

const upsertUserTrafficSQL = `
insert into obs.user_traffic_hourly
  (bucket, user_id, account_id, path_module, calls, errors_4xx, errors_5xx, total_ms, max_ms, response_bytes, queries_total)
values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
on conflict (bucket, user_id, account_id, path_module) do update set
  calls = obs.user_traffic_hourly.calls + excluded.calls,
  errors_4xx = obs.user_traffic_hourly.errors_4xx + excluded.errors_4xx,
  errors_5xx = obs.user_traffic_hourly.errors_5xx + excluded.errors_5xx,
  total_ms = obs.user_traffic_hourly.total_ms + excluded.total_ms,
  max_ms = greatest(obs.user_traffic_hourly.max_ms, excluded.max_ms),
  response_bytes = obs.user_traffic_hourly.response_bytes + excluded.response_bytes,
  queries_total = obs.user_traffic_hourly.queries_total + excluded.queries_total`

func writeUserTraffic(ctx context.Context, pool *pgxpool.Pool, users map[userTrafficKey]*userTrafficAggregate) (int, error) {
	if len(users) == 0 {
		return 0, nil
	}
	batch := &pgx.Batch{}
	for key, agg := range users {
		batch.Queue(upsertUserTrafficSQL, key.Bucket, key.UserID, key.AccountID, key.PathModule,
			agg.Calls, agg.Errors4xx, agg.Errors5xx, agg.TotalMS, agg.MaxMS, agg.ResponseBytes, agg.QueriesTotal)
	}
	if err := pool.SendBatch(ctx, batch).Close(); err != nil {
		return 0, fmt.Errorf("upsert obs.user_traffic_hourly: %w", err)
	}
	return batch.Len(), nil
}
