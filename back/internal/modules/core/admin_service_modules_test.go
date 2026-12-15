package core

import "testing"

func TestValidateModuleDependencyChangeRejectsConflictingInput(t *testing.T) {
	err := validateModuleDependencyChange(nil, AdminSetModulesInput{
		Enable:  []string{"customer_data"},
		Disable: []string{"customer_data"},
	})
	if err == nil {
		t.Fatal("mesmo modulo em enable/disable deveria falhar")
	}
}
