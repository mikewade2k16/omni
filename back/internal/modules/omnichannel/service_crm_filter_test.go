package omnichannel

import (
	"errors"
	"testing"
)

// O painel manda status=all&channel=all ao abrir o inbox; isso precisa significar "sem filtro".
func TestNormalizeCRMFilterAll(t *testing.T) {
	for _, in := range []CRMContactFilter{
		{Status: "all", Channel: "all"},
		{Status: "ALL", Channel: "ALL"},
		{Status: " All ", Channel: ""},
	} {
		got, err := normalizeCRMFilter(in)
		if err != nil {
			t.Fatalf("normalizeCRMFilter(%+v) erro: %v", in, err)
		}
		if got.Status != "" || got.Channel != "" {
			t.Fatalf("normalizeCRMFilter(%+v) = status %q channel %q, quer vazios", in, got.Status, got.Channel)
		}
	}
}

func TestNormalizeCRMFilterStatus(t *testing.T) {
	got, err := normalizeCRMFilter(CRMContactFilter{Status: "lead"})
	if err != nil || got.Status != "new_lead" {
		t.Fatalf("lead deveria virar new_lead, veio %q, %v", got.Status, err)
	}
	if _, err := normalizeCRMFilter(CRMContactFilter{Status: "qualquer"}); !errors.Is(err, ErrInvalidBody) {
		t.Fatalf("status desconhecido deveria ser ErrInvalidBody, veio %v", err)
	}
	if _, err := normalizeCRMFilter(CRMContactFilter{Channel: "sms"}); !errors.Is(err, ErrInvalidBody) {
		t.Fatalf("canal desconhecido deveria ser ErrInvalidBody, veio %v", err)
	}
}
