package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// occurrence é uma abertura de alerta (uma linha de obs.alerts) para contar repetições.
type occurrence struct {
	Fingerprint string
	Rule        string
	Severity    string
	Title       string
	Detail      map[string]any
	FirstSeen   time.Time
	ResolvedAt  *time.Time
	Open        bool
	Notified    bool
}

// Occurrences lista as aberturas desde `since` (mais antigas primeiro). Só obs.
func (s *Store) Occurrences(ctx context.Context, since time.Time) ([]occurrence, error) {
	rows, err := s.pool.Query(quiet(ctx), `
		select fingerprint, rule, severity, title, detail, first_seen, resolved_at,
		       status = 'open', notified_at is not null
		from obs.alerts
		where first_seen >= $1
		order by first_seen`, since)
	if err != nil {
		return nil, fmt.Errorf("list occurrences: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (occurrence, error) {
		var item occurrence
		var detail []byte
		if err := row.Scan(&item.Fingerprint, &item.Rule, &item.Severity, &item.Title, &detail,
			&item.FirstSeen, &item.ResolvedAt, &item.Open, &item.Notified); err != nil {
			return item, err
		}
		if len(detail) > 0 {
			_ = json.Unmarshal(detail, &item.Detail)
		}
		delete(item.Detail, "_notify")
		return item, nil
	})
}

// RecurrenceNotices devolve fingerprint -> último aviso "se repete" desde `since`.
func (s *Store) RecurrenceNotices(ctx context.Context, since time.Time) (map[string]time.Time, error) {
	rows, err := s.pool.Query(quiet(ctx), `
		select fingerprint, notified_at from obs.alert_recurrences where notified_at >= $1`, since)
	if err != nil {
		return nil, fmt.Errorf("list recurrence notices: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var fingerprint string
		var at time.Time
		if err := rows.Scan(&fingerprint, &at); err != nil {
			return nil, err
		}
		out[fingerprint] = at
	}
	return out, rows.Err()
}

// MarkRecurrenceNotified grava que o aviso "se repete" saiu agora.
func (s *Store) MarkRecurrenceNotified(ctx context.Context, group recurringGroup, now time.Time) error {
	_, err := s.pool.Exec(quiet(ctx), `
		insert into obs.alert_recurrences (fingerprint, rule, notified_at, occurrences_week)
		values ($1, $2, $3, $4)
		on conflict (fingerprint) do update
		set rule = excluded.rule, notified_at = excluded.notified_at, occurrences_week = excluded.occurrences_week`,
		group.Fingerprint, group.Rule, now, group.Week)
	if err != nil {
		return fmt.Errorf("mark recurrence notified: %w", err)
	}
	return nil
}
