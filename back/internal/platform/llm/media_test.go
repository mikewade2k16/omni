package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testMediaClient(server *httptest.Server) *mediaClient {
	return &mediaClient{http: server.Client(), openAIBase: server.URL + "/openai", geminiBase: server.URL + "/gemini"}
}

func TestMediaOpenAITranscriptionSendsMultipart(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/openai/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("rota/autenticacao inesperada: %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil || r.FormValue("model") != "whisper-1" {
			t.Errorf("multipart invalido: %v", err)
		}
		_, _ = io.WriteString(w, `{"text":" ola mundo ","language":"pt","duration":3.5}`)
	}))
	defer server.Close()
	out, err := testMediaClient(server).AnalyzeMedia(context.Background(), MediaRequest{Provider: "openai",
		Model: "whisper-1", APIKey: "key", Kind: MediaKindTranscription, MimeType: "audio/ogg", Data: []byte("abc")})
	if err != nil || out.Text != "ola mundo" || out.DurationSeconds != 3.5 {
		t.Fatalf("resultado inesperado: %#v %v", out, err)
	}
}

func TestMediaOpenAIVisionUsesImageDataURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "data:image/png;base64,") {
			t.Errorf("imagem nao enviada como data URL")
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"uma camisa"}}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`)
	}))
	defer server.Close()
	out, err := testMediaClient(server).AnalyzeMedia(context.Background(), MediaRequest{Provider: "openai",
		Model: "gpt-4o-mini", APIKey: "key", Kind: MediaKindVision, MimeType: "image/png", Data: []byte("png")})
	if err != nil || out.Text != "uma camisa" || out.Usage.TotalTokens != 7 {
		t.Fatalf("resultado inesperado: %#v %v", out, err)
	}
}

func TestMediaGeminiUsesInlineDataAndHeaderKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gemini/models/gemini-2.5-flash:generateContent" || r.Header.Get("x-goog-api-key") != "key" ||
			r.URL.RawQuery != "" {
			t.Errorf("rota/chave inesperada: %s ?%s", r.URL.Path, r.URL.RawQuery)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		raw, _ := json.Marshal(body)
		if !strings.Contains(string(raw), "inline_data") || !strings.Contains(string(raw), "application/pdf") {
			t.Errorf("documento nao enviado inline: %s", raw)
		}
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"resumo"},{"text":"texto"}]}}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":4}}`)
	}))
	defer server.Close()
	out, err := testMediaClient(server).AnalyzeMedia(context.Background(), MediaRequest{Provider: "gemini",
		Model: "gemini-2.5-flash", APIKey: "key", Kind: MediaKindDocument, MimeType: "application/pdf", Data: []byte("%PDF")})
	if err != nil || out.Text != "resumo\ntexto" || out.Usage.TotalTokens != 7 {
		t.Fatalf("resultado inesperado: %#v %v", out, err)
	}
}

func TestMediaRejectsUnsupportedCombinations(t *testing.T) {
	client := &mediaClient{http: http.DefaultClient, openAIBase: "http://invalid", geminiBase: "http://invalid"}
	cases := []MediaRequest{
		{Provider: "openai", Model: "m", APIKey: "k", Kind: MediaKindVideo, MimeType: "video/mp4", Data: []byte("v")},
		{Provider: "openai", Model: "m", APIKey: "k", Kind: MediaKindDocument, MimeType: "application/msword", Data: []byte("d")},
		{Provider: "glm", Model: "m", APIKey: "k", Kind: MediaKindVision, MimeType: "image/png", Data: []byte("i")},
	}
	for _, req := range cases {
		if _, err := client.AnalyzeMedia(context.Background(), req); !errors.Is(err, ErrMediaUnsupported) {
			t.Fatalf("%s/%s deveria ser nao suportado: %v", req.Provider, req.Kind, err)
		}
	}
	if _, err := client.AnalyzeMedia(context.Background(), MediaRequest{Provider: "openai", Model: "m", Kind: MediaKindVision, Data: []byte("i")}); !errors.Is(err, ErrKeyMissing) {
		t.Fatalf("sem chave deveria falhar: %v", err)
	}
}

func TestMediaProviderErrorNeverEchoesBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"key sk-secret invalid"}`)
	}))
	defer server.Close()
	_, err := testMediaClient(server).AnalyzeMedia(context.Background(), MediaRequest{Provider: "openai",
		Model: "m", APIKey: "sk-secret", Kind: MediaKindVision, MimeType: "image/png", Data: []byte("i")})
	var status *StatusError
	if !errors.As(err, &status) || status.StatusCode != http.StatusUnauthorized || strings.Contains(err.Error(), "sk-secret") {
		t.Fatalf("erro inesperado: %v", err)
	}
}
