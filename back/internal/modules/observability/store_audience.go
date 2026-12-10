package observability

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type audienceProject struct {
	Label      string     `json:"label"`
	Slug       string     `json:"slug"`
	Domain     string     `json:"domain"`
	Active     int64      `json:"active"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
}

type audienceView struct {
	WindowSeconds int               `json:"windowSeconds"`
	OmniEnabled   bool              `json:"omniEnabled"`
	OmniActive    int64             `json:"omniActive"`
	OmniLastSeen  *time.Time        `json:"omniLastSeen"`
	Menus         []audienceProject `json:"menus"`
	Error         string            `json:"error"`
	CrowStatus    string            `json:"crowStatus"`
	CrowActive    *int64            `json:"crowActive"`
	CrowDomain    string            `json:"crowDomain"`
	CrowLastSeen  *time.Time        `json:"crowLastSeen"`
}

// Audience e leitura global exclusiva do platform_admin. Nenhum identificador de
// usuario/dispositivo/sessao e devolvido. Joins preservam account+restaurant.
func (s *Store) Audience(ctx context.Context, now time.Time) (audienceView, error) {
	out := audienceView{WindowSeconds: 90, Menus: []audienceProject{}, CrowStatus: "not_connected"}
	from := now.Add(-90 * time.Second)
	if err := s.pool.QueryRow(quiet(ctx), `
		select count(distinct user_id) filter (where last_seen >= $1), max(last_seen)
		from obs.presence where last_seen >= $2 and last_seen <= $3`,
		from, now.Add(-24*time.Hour), now).Scan(&out.OmniActive, &out.OmniLastSeen); err != nil {
		return out, err
	}
	rows, err := s.pool.Query(quiet(ctx), `
		with domains as (
		  select distinct on (account_id,restaurant_id) account_id, restaurant_id, host
		  from cardapio.restaurant_domains order by account_id,restaurant_id,is_primary desc,host
		)
		select r.name,r.slug,coalesce(d.host,''),coalesce(s.active,0),s.last_seen
		from cardapio.restaurants r
		left join lateral (
		  select count(*) filter (where last_seen_at >= $1) as active, max(last_seen_at) as last_seen
		  from cardapio.sessions cs
		  where cs.account_id=r.account_id and cs.restaurant_id=r.id
		    and cs.last_seen_at >= $2 and cs.last_seen_at <= $3 and cs.device_type <> 'bot'
		) s on true
		left join domains d on d.account_id=r.account_id and d.restaurant_id=r.id
		where r.is_active or s.last_seen is not null
		order by coalesce(s.active,0) desc,r.name,r.slug`, from, now.Add(-24*time.Hour), now)
	if err != nil {
		return out, err
	}
	out.Menus, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (audienceProject, error) {
		var item audienceProject
		return item, row.Scan(&item.Label, &item.Slug, &item.Domain, &item.Active, &item.LastSeenAt)
	})
	if out.Menus == nil {
		out.Menus = []audienceProject{}
	}
	if err != nil {
		return out, err
	}
	var enabled bool
	err = s.pool.QueryRow(quiet(ctx), `
		select src.domain,src.enabled,count(p.session_id) filter(where p.last_seen >= $1),max(p.last_seen)
		from obs.public_sources src
		left join obs.public_presence p on p.source_id=src.id and p.last_seen >= $2 and p.last_seen <= $3
		where src.id='crow' group by src.domain,src.enabled`, from, now.Add(-24*time.Hour), now).
		Scan(&out.CrowDomain, &enabled, &out.CrowActive, &out.CrowLastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if !enabled {
		out.CrowStatus, out.CrowActive = "disabled", nil
		return out, nil
	}
	if enabled {
		out.CrowStatus = "awaiting_signal"
		if out.CrowLastSeen != nil {
			out.CrowStatus = "connected"
		}
	}
	return out, err
}
