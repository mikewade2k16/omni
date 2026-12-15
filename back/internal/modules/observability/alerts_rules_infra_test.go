package observability

import (
	"testing"
	"time"
)

func TestParseInfraTolerant(t *testing.T) {
	drift := parseImageDrift([]byte(`[{"container":"omni-waha-1","service":"waha","running":"waha:old","expected":"waha:new","since":"2026-12-12T17:00:00Z"},
		{"container":"","expected":"x"},{"container":"sem-since","expected":"x"}]`))
	if len(drift) != 1 || drift[0].Container != "omni-waha-1" || drift[0].Expected != "waha:new" {
		t.Fatalf("drift = %+v", drift)
	}
	sessions := parseAutomationSessions([]byte(`[{"session":"default","robotOn":true,"status":"FAILED","notWorkingSince":"2026-12-12T17:00:00Z"},{"session":""}]`))
	if len(sessions) != 1 || !sessions[0].RobotOn || sessions[0].NotWorkingSince == nil {
		t.Fatalf("sessions = %+v", sessions)
	}
	for _, raw := range []string{"", "null", "{}", `"x"`, "[1]"} {
		if len(parseImageDrift([]byte(raw))) != 0 || len(parseAutomationSessions([]byte(raw))) != 0 {
			t.Errorf("%q deveria ser ignorado", raw)
		}
	}
}

func TestRuleImageDriftWaitsThreshold(t *testing.T) {
	m := baseMetrics()
	m.Infra.ImageDrift = []imageDriftMetric{
		{Container: "omni-waha-1", Service: "waha", Running: "waha:old", Expected: "waha:new", Since: t0.Add(-20 * time.Minute)},
		{Container: "omni-n8n-1", Service: "n8n", Running: "n8n:1", Expected: "n8n:2", Since: t0.Add(-5 * time.Minute)},
	}
	got := ruleInfra(m)
	c := findRule(got, "image_drift", "omni-waha-1")
	if c == nil || c.Severity != sevMedium || c.Area != "containers" {
		t.Fatalf("waha defasada há 20 min deveria alertar: %+v", got)
	}
	if findRule(got, "image_drift", "omni-n8n-1") != nil {
		t.Error("5 min (deploy em andamento) nao alerta")
	}
}

func TestRuleAutomationWhatsApp(t *testing.T) {
	since := func(minutes int) *time.Time { at := t0.Add(-time.Duration(minutes) * time.Minute); return &at }
	cases := []struct {
		name     string
		session  automationSessionMetric
		severity string // "" = sem alerta
	}{
		{"robo ligado esperando QR", automationSessionMetric{Session: "a", RobotOn: true, Status: "SCAN_QR_CODE", NotWorkingSince: since(6)}, sevHigh},
		{"robo ligado ha pouco", automationSessionMetric{Session: "b", RobotOn: true, Status: "STARTING", NotWorkingSince: since(2)}, ""},
		{"robo desligado parado", automationSessionMetric{Session: "c", Status: "STOPPED", NotWorkingSince: since(60)}, ""},
		{"robo desligado esperando QR", automationSessionMetric{Session: "d", Status: "SCAN_QR_CODE", NotWorkingSince: since(60)}, ""},
		{"robo desligado FAILED", automationSessionMetric{Session: "e", Status: "FAILED", NotWorkingSince: since(10)}, sevMedium},
		{"WAHA inacessivel", automationSessionMetric{Session: "f", CheckError: "unreachable", NotWorkingSince: since(10)}, sevMedium},
		{"funcionando", automationSessionMetric{Session: "g", RobotOn: true, Status: "WORKING"}, ""},
	}
	for _, tc := range cases {
		m := baseMetrics()
		m.Infra.Automation = []automationSessionMetric{tc.session}
		c := findRule(ruleInfra(m), "automation_whatsapp_down", tc.session.Session)
		switch {
		case tc.severity == "" && c != nil:
			t.Errorf("%s: nao deveria alertar: %+v", tc.name, c)
		case tc.severity != "" && (c == nil || c.Severity != tc.severity):
			t.Errorf("%s: esperava %s, veio %+v", tc.name, tc.severity, c)
		}
	}
}
