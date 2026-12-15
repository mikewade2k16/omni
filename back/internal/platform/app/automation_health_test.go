package app

import (
	"testing"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/automation"
)

func TestAutomationHealthTrackKeepsSinceUntilWorking(t *testing.T) {
	c := &automationHealthCollector{}
	first := time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC)
	failed := []automation.HealthSession{{Session: "default", Status: "FAILED"}}

	got := c.track(failed, first)
	if got[0].NotWorkingSince == nil || !got[0].NotWorkingSince.Equal(first) {
		t.Fatalf("primeira falha = %+v", got[0])
	}
	got = c.track(failed, first.Add(10*time.Minute))
	if !got[0].NotWorkingSince.Equal(first) {
		t.Fatalf("since deveria continuar em %v: %v", first, got[0].NotWorkingSince)
	}
	got = c.track([]automation.HealthSession{{Session: "default", Status: "WORKING"}}, first.Add(11*time.Minute))
	if got[0].NotWorkingSince != nil {
		t.Fatalf("WORKING limpa a marca: %+v", got[0])
	}
	later := first.Add(20 * time.Minute)
	got = c.track([]automation.HealthSession{{Session: "default", CheckError: automation.HealthCheckUnreachable}}, later)
	if got[0].NotWorkingSince == nil || !got[0].NotWorkingSince.Equal(later) {
		t.Fatalf("WAHA inacessivel recomeça a contagem: %+v", got[0])
	}
}
