package omnichannel

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

func TestValidateAIToolArgumentsUsesAllowlistedSchema(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"sku":{"type":"string","maxLength":8},"quantity":{"type":"integer"}},"required":["sku"],"additionalProperties":false}`)
	if err := validateAIToolArguments(schema, json.RawMessage(`{"sku":"ABC"}`)); err != nil {
		t.Fatalf("argumento válido rejeitado: %v", err)
	}
	for _, raw := range []string{`{}`, `{"sku":"ABCDEFGHI"}`, `{"sku":"ABC","extra":true}`, `{"sku":4}`} {
		if err := validateAIToolArguments(schema, json.RawMessage(raw)); err == nil {
			t.Fatalf("argumento inválido aceito: %s", raw)
		}
	}
}

func TestMaskAIToolJSONDoesNotPersistSecretMarkers(t *testing.T) {
	masked := maskAIToolJSON(json.RawMessage(`{"token":"secret","name":"ok","nested":{"apiKey":"x"}}`), 4096)
	if string(masked) == "" || string(masked) == `{"token":"secret"}` {
		t.Fatalf("máscara inesperada: %s", masked)
	}
	var decoded map[string]any
	if err := json.Unmarshal(masked, &decoded); err != nil {
		t.Fatalf("máscara não é JSON: %v", err)
	}
	if decoded["token"] != "[redacted]" {
		t.Fatalf("token deveria ser redigido: %#v", decoded)
	}
}

func TestParseBrainToolRequestReadsOnlyFirstCall(t *testing.T) {
	raw := json.RawMessage(`{"toolCalls":[{"toolId":" knowledge.search ","operation":"search","arguments":{"query":"preço"}},{"toolId":"x"}]}`)
	call, ok := parseBrainToolRequest(raw)
	if !ok || call.ToolID != "knowledge.search" || call.Operation != "search" || string(call.Arguments) != `{"query":"preço"}` {
		t.Fatalf("chamada inesperada: %#v %v", call, ok)
	}
	if _, ok := parseBrainToolRequest(json.RawMessage(`{"intent":"x","toolCalls":[]}`)); ok {
		t.Fatal("lista vazia nao e pedido de ferramenta")
	}
	call, ok = parseBrainToolRequest(json.RawMessage(`{"toolCalls":[{"toolId":"a","operation":"b","arguments":[1]}]}`))
	if !ok || string(call.Arguments) != `{}` {
		t.Fatalf("argumentos fora de objeto devem virar objeto vazio: %s", call.Arguments)
	}
}

func TestBrainArgumentsWithSecretAreRejected(t *testing.T) {
	if !brainArgumentsHaveSecret(json.RawMessage(`{"filters":{"apiKey":"x"}}`)) {
		t.Fatal("chave aninhada deveria ser detectada")
	}
	if brainArgumentsHaveSecret(json.RawMessage(`{"query":"token de presente"}`)) {
		t.Fatal("valor com a palavra token nao e credencial")
	}
}

func TestStripBrainToolCallsKeepsFinalAnswer(t *testing.T) {
	out := stripBrainToolCalls(json.RawMessage(`{"intent":"duvida","toolCalls":[]}`))
	if strings.Contains(string(out), "toolCalls") || !strings.Contains(string(out), "duvida") {
		t.Fatalf("saida inesperada: %s", out)
	}
}

func TestBrainToolResultPromptIsMarkedUntrustedAndBounded(t *testing.T) {
	big := `"` + strings.Repeat("a", maxBrainToolResultChars*2) + `"`
	prompt := brainToolResultPrompt(aiToolCallResult{ToolID: "knowledge.search", Status: "completed", Output: json.RawMessage(big)})
	if !strings.Contains(prompt, "DADO NAO CONFIAVEL") || len(prompt) > maxBrainToolResultChars+400 {
		t.Fatalf("prompt de resultado sem marca ou sem limite (%d)", len(prompt))
	}
}

func TestAddUsageSumsEveryRound(t *testing.T) {
	got := addUsage(llm.Usage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}, llm.Usage{PromptTokens: 4, CompletionTokens: 5, TotalTokens: 9})
	if got.PromptTokens != 5 || got.CompletionTokens != 7 || got.TotalTokens != 12 {
		t.Fatalf("uso inesperado: %#v", got)
	}
}

func TestAIToolCallIDIsStablePerRequest(t *testing.T) {
	a := aiToolCallID("d", 1, "knowledge.search", "search", json.RawMessage(`{"q":1}`))
	if a != aiToolCallID("d", 1, "knowledge.search", "search", json.RawMessage(`{"q":1}`)) {
		t.Fatal("mesmo pedido deve gerar o mesmo call id")
	}
	if a == aiToolCallID("d", 2, "knowledge.search", "search", json.RawMessage(`{"q":1}`)) {
		t.Fatal("outra geracao deve gerar outro call id")
	}
}
