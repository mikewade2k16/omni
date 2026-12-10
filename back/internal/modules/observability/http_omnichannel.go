package observability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/httpapi"
)

// Aba Omnichannel do painel: le as amostras source='omnichannel' (coletor do modulo,
// formato em observability/SPEC.md). Somente platform_admin (atravessa tenants).

func registerOmnichannelRoutes(mux *http.ServeMux, handler *httpHandler, admin func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET "+adminRoot+"/omnichannel", admin(handler.omnichannel))
}

func (h *httpHandler) omnichannel(w http.ResponseWriter, r *http.Request) {
	hours, ok := parseHours(r.URL.Query().Get("hours"))
	if !ok {
		httpapi.WriteError(w, r, http.StatusBadRequest, "invalid_hours", "Informe hours entre 1 e 72.")
		return
	}
	data, err := h.service.store.OmnichannelPanel(r.Context(), hours)
	respond(w, r, data, err)
}

// OmnichannelPanelView e a resposta da aba.
type OmnichannelPanelView struct {
	Hours        int                        `json:"hours"`
	LatestAt     *time.Time                 `json:"latestAt"`
	Latest       json.RawMessage            `json:"latest"`
	Series       []omnichannelSeriesPoint   `json:"series"`
	Users        []omnichannelUserTraffic   `json:"users"`
	Disconnected []omnichannelDisconnection `json:"disconnected"`
}

type omnichannelSeriesPoint struct {
	At             time.Time `json:"at"`
	Connections    int64     `json:"connections"`
	ConnectedUsers int64     `json:"connectedUsers"`
	Frames         int64     `json:"frames"`
	Bytes          int64     `json:"bytes"`
	Dropped        int64     `json:"dropped"`
	Projections    int64     `json:"projections"`
	AvgLatencyMS   float64   `json:"avgLatencyMs"`
	AIRuns15m      int64     `json:"aiRuns15m"`
	AIErrors15m    int64     `json:"aiErrors15m"`
	Unanswered     int64     `json:"unanswered"`
	Disconnected   int64     `json:"disconnected"`
}

// omnichannelUserTraffic: consumo do usuario na janela (realtime + REST do modulo).
type omnichannelUserTraffic struct {
	UserID      string `json:"userId"`
	UserName    string `json:"userName"`
	AccountID   string `json:"accountId"`
	AccountName string `json:"accountName"`
	Frames      int64  `json:"frames"`
	Bytes       int64  `json:"bytes"`
	Dropped     int64  `json:"dropped"`
	Sessions    int64  `json:"sessions"`
	// REST exato (obs.user_traffic_hourly, granularidade de hora) no modulo omnichannel.
	RestCalls   int64   `json:"restCalls"`
	RestBytes   int64   `json:"restBytes"`
	RestErrors  int64   `json:"restErrors"`
	RestAvgMS   float64 `json:"restAvgMs"`
	RestQueries int64   `json:"restQueries"`
}

type omnichannelDisconnection struct {
	AccountID       string    `json:"accountId"`
	AccountName     string    `json:"accountName"`
	InstanceID      string    `json:"instanceId"`
	InstanceName    string    `json:"instanceName"`
	Since           time.Time `json:"since"`
	UsersWithAccess int64     `json:"usersWithAccess"`
}

// OmnichannelPanel: serie reduzida a no maximo ~180 pontos (1 por bucket) para o grafico
// nao carregar 4320 linhas em 72 h.
func (s *Store) OmnichannelPanel(ctx context.Context, hours int) (OmnichannelPanelView, error) {
	ctx = quiet(ctx)
	out := OmnichannelPanelView{Hours: hours, Series: []omnichannelSeriesPoint{}, Users: []omnichannelUserTraffic{},
		Disconnected: []omnichannelDisconnection{}}
	from := time.Now().Add(-time.Duration(hours) * time.Hour)

	var latest []byte
	err := s.pool.QueryRow(ctx, `select occurred_at, metrics from obs.system_samples
		where source = 'omnichannel' order by occurred_at desc limit 1`).Scan(&out.LatestAt, &latest)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, fmt.Errorf("omnichannel panel latest: %w", err)
	}
	if len(latest) > 0 {
		out.Latest = latest
	}

	bucketSeconds := hours * 3600 / 180
	if bucketSeconds < 60 {
		bucketSeconds = 60
	}
	rows, err := s.pool.Query(ctx, `
		select to_timestamp(floor(extract(epoch from occurred_at) / $2) * $2) as at,
		       max((metrics->'realtime'->>'connections')::bigint),
		       max((metrics->'realtime'->>'connectedUsers')::bigint),
		       sum((metrics->'realtime'->>'frames')::bigint),
		       sum((metrics->'realtime'->>'bytes')::bigint),
		       sum((metrics->'realtime'->>'dropped')::bigint),
		       sum((metrics->'realtime'->>'projections')::bigint),
		       coalesce(avg(nullif((metrics->'realtime'->>'avgLatencyMs')::float8, 0)), 0),
		       coalesce(max((metrics->'health'->'ai'->>'runs15m')::bigint), 0),
		       coalesce(max((metrics->'health'->'ai'->>'runsError15m')::bigint), 0),
		       coalesce(max((metrics->'health'->'ai'->>'unanswered')::bigint), 0),
		       coalesce(max((metrics->'health'->'whatsapp'->>'disconnected')::bigint), 0)
		  from obs.system_samples
		 where source = 'omnichannel' and occurred_at >= $1
		 group by 1 order by 1`, from, bucketSeconds)
	if err != nil {
		return out, fmt.Errorf("omnichannel panel series: %w", err)
	}
	points, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (omnichannelSeriesPoint, error) {
		var p omnichannelSeriesPoint
		var conn, users, frames, bytes, dropped, projections *int64
		err := row.Scan(&p.At, &conn, &users, &frames, &bytes, &dropped, &projections, &p.AvgLatencyMS,
			&p.AIRuns15m, &p.AIErrors15m, &p.Unanswered, &p.Disconnected)
		p.Connections, p.ConnectedUsers, p.Frames = deref(conn), deref(users), deref(frames)
		p.Bytes, p.Dropped, p.Projections = deref(bytes), deref(dropped), deref(projections)
		return p, err
	})
	if err != nil {
		return out, fmt.Errorf("omnichannel panel series scan: %w", err)
	}
	out.Series = points

	rows, err = s.pool.Query(ctx, `
		with realtime as (
		    select u->>'userId' as user_id, coalesce(u->>'accountId', '') as account_id,
		           sum((u->>'frames')::bigint) as frames, sum((u->>'bytes')::bigint) as bytes,
		           sum((u->>'dropped')::bigint) as dropped, sum((u->>'sessions')::bigint) as sessions
		      from obs.system_samples s,
		           jsonb_array_elements(coalesce(s.metrics->'realtime'->'users', '[]'::jsonb)) u
		     where s.source = 'omnichannel' and s.occurred_at >= $1
		     group by 1, 2),
		rest as (
		    select user_id, account_id, sum(calls)::bigint as calls, sum(response_bytes)::bigint as bytes,
		           sum(errors_4xx + errors_5xx)::bigint as errors, sum(total_ms)::float8 as total_ms,
		           sum(queries_total)::bigint as queries
		      from obs.user_traffic_hourly
		     where path_module = 'omnichannel' and bucket >= date_trunc('hour', $1::timestamptz)
		     group by 1, 2),
		traffic as (
		    select coalesce(r.user_id, h.user_id) as user_id, coalesce(r.account_id, h.account_id) as account_id,
		           coalesce(r.frames, 0) as frames, coalesce(r.bytes, 0) as bytes, coalesce(r.dropped, 0) as dropped,
		           coalesce(r.sessions, 0) as sessions, coalesce(h.calls, 0) as rest_calls, coalesce(h.bytes, 0) as rest_bytes,
		           coalesce(h.errors, 0) as rest_errors, coalesce(h.total_ms, 0) as rest_ms, coalesce(h.queries, 0) as rest_queries
		      from realtime r
		      full join rest h on h.user_id = r.user_id and h.account_id = r.account_id)
		select t.user_id, coalesce(us.display_name, ''), t.account_id, coalesce(a.name, ''),
		       t.frames, t.bytes, t.dropped, t.sessions, t.rest_calls, t.rest_bytes, t.rest_errors,
		       case when t.rest_calls > 0 then t.rest_ms / t.rest_calls else 0 end, t.rest_queries
		  from traffic t
		  left join core.users us on us.id::text = t.user_id
		  left join core.accounts a on a.id::text = t.account_id
		 order by t.bytes + t.rest_bytes desc, t.user_id
		 limit 50`, from)
	if err != nil {
		return out, fmt.Errorf("omnichannel panel users: %w", err)
	}
	users, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (omnichannelUserTraffic, error) {
		var u omnichannelUserTraffic
		err := row.Scan(&u.UserID, &u.UserName, &u.AccountID, &u.AccountName, &u.Frames, &u.Bytes, &u.Dropped, &u.Sessions,
			&u.RestCalls, &u.RestBytes, &u.RestErrors, &u.RestAvgMS, &u.RestQueries)
		return u, err
	})
	if err != nil {
		return out, fmt.Errorf("omnichannel panel users scan: %w", err)
	}
	out.Users = users

	if len(latest) > 0 {
		rows, err = s.pool.Query(ctx, `
			select d->>'accountId', coalesce(a.name, ''), d->>'instanceId', coalesce(nullif(i.display_name, ''), i.instance_name, ''),
			       (d->>'since')::timestamptz, (d->>'usersWithAccess')::bigint
			  from jsonb_array_elements(coalesce($1::jsonb->'health'->'whatsapp'->'disconnectedList', '[]'::jsonb)) d
			  left join core.accounts a on a.id::text = d->>'accountId'
			  left join messaging.whatsapp_instances i on i.id::text = d->>'instanceId'
			 order by (d->>'since')::timestamptz`, string(latest))
		if err != nil {
			return out, fmt.Errorf("omnichannel panel disconnected: %w", err)
		}
		list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (omnichannelDisconnection, error) {
			var d omnichannelDisconnection
			err := row.Scan(&d.AccountID, &d.AccountName, &d.InstanceID, &d.InstanceName, &d.Since, &d.UsersWithAccess)
			return d, err
		})
		if err != nil {
			return out, fmt.Errorf("omnichannel panel disconnected scan: %w", err)
		}
		out.Disconnected = list
	}
	return out, nil
}

func deref(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
