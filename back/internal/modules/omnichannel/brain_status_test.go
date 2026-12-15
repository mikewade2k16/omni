package omnichannel

import (
	"encoding/json"
	"testing"
)

func TestBrainLiveKnowledgeNeedsToolAndBase(t *testing.T) {
	cases := []struct {
		search bool
		bases  []string
		want   string
	}{
		{true, []string{"Catalogo"}, BrainLiveOn},
		{false, []string{"Catalogo"}, BrainLiveWarn},
		{true, nil, BrainLiveWarn},
		{false, nil, BrainLiveOff},
	}
	for _, c := range cases {
		if got := knowledgeLive(c.search, c.bases).State; got != c.want {
			t.Fatalf("knowledgeLive(%v,%v)=%s, want %s", c.search, c.bases, got, c.want)
		}
	}
}

func TestBrainLiveMediaReadsEnabledSections(t *testing.T) {
	raw := json.RawMessage(`{"includeInReply":true,"audio":{"enabled":true,"provider":"openai","model":"whisper-1"},"image":{"enabled":false}}`)
	got := mediaLive(raw)
	if got.State != BrainLiveOn || got.Text != "Interpreta: audio (openai)." {
		t.Fatalf("mediaLive=%+v", got)
	}
	if mediaLive(json.RawMessage(`{}`)).State != BrainLiveOff {
		t.Fatal("midia sem secao ligada deveria estar off")
	}
}

func TestBrainLiveRolloutModes(t *testing.T) {
	want := map[string]string{
		RolloutModeActive: BrainLiveOn, RolloutModeAssist: BrainLiveWarn, RolloutModeShadow: BrainLiveWarn,
		RolloutModePaused: BrainLiveOff, RolloutModeOff: BrainLiveOff, RolloutModeObserve: BrainLiveOff,
	}
	for mode, state := range want {
		if got := rolloutLive(RolloutConfigView{Mode: mode, AutoReplyPercent: 100}).State; got != state {
			t.Fatalf("rollout %s=%s, want %s", mode, got, state)
		}
	}
}

func TestBrainLiveSituationsCountsOnlyEnabled(t *testing.T) {
	cfg := PromptSituationsConfig{Items: []PromptSituation{{Key: "novo", Name: "Contato novo", Enabled: true}, {Key: "off"}}}
	if got := situationsLive(cfg); got.State != BrainLiveOn || got.Text != "Ativas: Contato novo." {
		t.Fatalf("situationsLive=%+v", got)
	}
}

func TestPickBrainAgentPrefersAgentWithNumber(t *testing.T) {
	agents := []agentRow{{ID: "a"}, {ID: "b"}}
	got, ok := pickBrainAgent(agents, map[string][]string{"b": {"Loja"}}, "")
	if !ok || got.ID != "b" {
		t.Fatalf("pick=%+v ok=%v", got, ok)
	}
	if _, ok := pickBrainAgent(agents, nil, "x"); ok {
		t.Fatal("agente pedido inexistente nao pode cair em outro")
	}
}
