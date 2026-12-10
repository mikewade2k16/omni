package observability

import (
	"encoding/json"
	"os"
	"testing"
)

func TestSettingsFrontendContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/settings_contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{settingsKeyAlerts, settingsKeyEmail, settingsKeyWeekly, settingsKeyVPS} {
		t.Run(key, func(t *testing.T) {
			body, exists := fixtures[key]
			if !exists {
				t.Fatal("fixture ausente")
			}
			_, fields, ok := parseSetting(key, body)
			if !ok || len(fields) != 0 {
				t.Fatalf("contrato rejeitado: %v", fields)
			}
		})
	}
}
