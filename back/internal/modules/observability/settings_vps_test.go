package observability

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestVPSReportSettingsValidation(t *testing.T) {
	valid := defaultVPSReportSettings()
	if _, fields := validateVPSReportSettings(valid); len(fields) != 0 {
		t.Fatal(fields)
	}
	invalid := valid
	invalid.Morning, invalid.Evening, invalid.WeeklyTime = "25:00", "05:00", "8:00"
	invalid.Weekday, invalid.Timezone, invalid.Recipients = 7, "invalid/zone", []string{"invalid"}
	_, fields := validateVPSReportSettings(invalid)
	for _, key := range []string{"morning", "evening", "weeklyTime", "weekday", "timezone", "recipients"} {
		if fields[key] == "" {
			t.Errorf("campo %s deveria ser rejeitado", key)
		}
	}
}

func TestVPSReportProviderUsesStoredSchedule(t *testing.T) {
	saved := defaultVPSReportSettings()
	saved.Morning, saved.Evening, saved.Enabled = "06:30", "23:00", false
	raw, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeSettingsSource{values: map[string]string{settingsKeyVPS: string(raw)}}
	provider := newSettingsProvider(src, AlertConfig{})
	st, err := provider.Get(context.Background(), t0)
	if err != nil || st.VPS.Morning != "06:30" || st.VPS.Evening != "23:00" || st.VPS.Enabled {
		t.Fatalf("configuracao salva deve vencer: %+v %v", st.VPS, err)
	}
	delete(src.values, settingsKeyVPS)
	st, err = provider.Get(context.Background(), t0.Add(61*time.Second))
	if err != nil || st.VPS.Morning != "07:00" || st.VPS.Evening != "22:00" || st.VPS.Timezone != "America/Maceio" {
		t.Fatalf("padrao Aracaju: %+v %v", st.VPS, err)
	}
}
