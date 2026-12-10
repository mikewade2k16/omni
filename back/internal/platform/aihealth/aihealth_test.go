package aihealth

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func find(t *testing.T, list []Status, source string) Status {
	t.Helper()
	for _, item := range list {
		if item.Source == source {
			return item
		}
	}
	t.Fatalf("fonte %q ausente em %+v", source, list)
	return Status{}
}

func TestTrackerCountsFailuresSinceLastOK(t *testing.T) {
	tr := NewTracker()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	fail := errors.New("provider 503")
	tr.Record("x", fail, now.Add(-10*time.Minute))
	tr.Record("x", nil, now.Add(-9*time.Minute))
	tr.Record("x", fail, now.Add(-2*time.Minute))
	tr.Record("x", fail, now.Add(-time.Minute))
	got, err := tr.Snapshot(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	status := find(t, got, "x")
	if status.ConsecutiveErrors != 2 || status.Origin != OriginMemory {
		t.Fatalf("esperava 2 falhas seguidas em memória, veio %+v", status)
	}
	if status.LastOKAt == nil || !status.LastOKAt.Equal(now.Add(-9*time.Minute)) {
		t.Fatalf("lastOkAt errado: %+v", status.LastOKAt)
	}
	tr.Record("x", nil, now)
	got, _ = tr.Snapshot(context.Background(), now)
	if find(t, got, "x").ConsecutiveErrors != 0 {
		t.Fatal("resposta ok deveria zerar as falhas seguidas")
	}
}

func TestTrackerIgnoresOldFailuresAndCancel(t *testing.T) {
	tr := NewTracker()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	tr.Record("x", errors.New("timeout"), now.Add(-2*time.Hour))
	tr.Record("x", errors.New("timeout"), now.Add(-61*time.Minute))
	tr.Record("x", fmt.Errorf("wrap: %w", context.Canceled), now)
	got, _ := tr.Snapshot(context.Background(), now)
	if n := find(t, got, "x").ConsecutiveErrors; n != 0 {
		t.Fatalf("falha com mais de 1 h ou cancelamento não pode contar, veio %d", n)
	}
}

func TestTrackerProbe(t *testing.T) {
	tr := NewTracker()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	tr.RegisterProbe("db", func(_ context.Context, since time.Time) (Status, error) {
		if !since.Equal(now.Add(-Window)) {
			t.Fatalf("since errado: %v", since)
		}
		return Status{ConsecutiveErrors: 3}, nil
	})
	got, err := tr.Snapshot(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	if status := find(t, got, "db"); status.ConsecutiveErrors != 3 || status.Origin != OriginDatabase {
		t.Fatalf("sonda não aplicada: %+v", status)
	}
	tr.RegisterProbe("broken", func(context.Context, time.Time) (Status, error) { return Status{}, errors.New("sql") })
	if _, err := tr.Snapshot(context.Background(), now); err == nil {
		t.Fatal("erro da sonda deveria subir (a rodada de alertas é descartada)")
	}
}

func TestTrackerCapsMemory(t *testing.T) {
	tr := NewTracker()
	now := time.Now()
	for i := 0; i < maxErrorsKept+50; i++ {
		tr.Record("x", errors.New("e"), now)
	}
	got, _ := tr.Snapshot(context.Background(), now)
	if n := find(t, got, "x").ConsecutiveErrors; n != maxErrorsKept {
		t.Fatalf("esperava %d, veio %d", maxErrorsKept, n)
	}
}
