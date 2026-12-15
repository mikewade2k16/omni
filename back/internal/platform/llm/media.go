package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Tipos de analise de midia. Os nomes acompanham messaging.media_analyses.analysis_kind.
const (
	MediaKindTranscription = "transcription"
	MediaKindVision        = "vision"
	MediaKindVideo         = "video_summary"
	MediaKindDocument      = "document_text"
)

// ErrMediaUnsupported: o provider escolhido nao analisa este tipo de midia.
var ErrMediaUnsupported = errors.New("llm: provider nao suporta este tipo de midia")

// MediaRequest e uma analise de midia. Data sao os bytes ja lidos do storage privado;
// provider/modelo/chave vem do painel (media_config da versao do agente).
type MediaRequest struct {
	Provider  string
	Model     string
	APIKey    string
	Kind      string
	MimeType  string
	FileName  string
	Data      []byte
	AccountID string
}

// MediaResponse e o texto devolvido pelo provider, sem interpretacao de negocio.
type MediaResponse struct {
	Text            string
	Language        string
	DurationSeconds float64
	Usage           Usage
	LatencyMs       int
}

// MediaAnalyzer e o contrato de analise multimodal.
type MediaAnalyzer interface {
	AnalyzeMedia(ctx context.Context, req MediaRequest) (MediaResponse, error)
}

// Os prompts sao os mesmos do antigo workflow multimodal do n8n (omnibrain0000001).
const (
	mediaPromptImageOpenAI = "Voce ajuda num atendimento por WhatsApp. Descreva de forma objetiva e neutra o conteudo " +
		"visual da imagem que o cliente enviou: objetos, produto (se houver), cenario, cores, vestuario/acessorios e " +
		"QUALQUER texto visivel (transcreva o texto literalmente). Pode descrever pessoas de forma generica sem tentar " +
		"identificar quem e. NUNCA recuse: descreva o que da pra ver, em 1 a 3 frases curtas."
	mediaPromptAudio    = "Transcreva fielmente este áudio em português. Retorne apenas a transcrição."
	mediaPromptDocument = "Extraia o texto e faça um resumo objetivo deste documento em português."
	mediaPromptVideo    = "Analise este vídeo. Resuma cenas, falas e textos visíveis em português, sem inventar informações."
	mediaPromptImage    = "Descreva objetivamente a imagem e transcreva todo texto visível em português."
)

const (
	openAIBaseURL = "https://api.openai.com/v1"
	geminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	maxMediaBytes = 20 << 20
)

type mediaClient struct {
	http       *http.Client
	openAIBase string
	geminiBase string
}

// NewMediaAnalyzer cria o cliente multimodal com os endpoints canonicos dos providers.
func NewMediaAnalyzer() MediaAnalyzer {
	return &mediaClient{http: &http.Client{Timeout: 2 * time.Minute}, openAIBase: openAIBaseURL, geminiBase: geminiBaseURL}
}

func (c *mediaClient) AnalyzeMedia(ctx context.Context, req MediaRequest) (MediaResponse, error) {
	if strings.TrimSpace(req.APIKey) == "" {
		return MediaResponse{}, ErrKeyMissing
	}
	if strings.TrimSpace(req.Model) == "" {
		return MediaResponse{}, ErrInvalidModel
	}
	if len(req.Data) == 0 || len(req.Data) > maxMediaBytes {
		return MediaResponse{}, ErrMediaUnsupported
	}
	start := time.Now()
	var out MediaResponse
	var err error
	switch normalizeProvider(req.Provider) {
	case "openai":
		out, err = c.openAI(ctx, req)
	case "gemini":
		out, err = c.gemini(ctx, req)
	default:
		return MediaResponse{}, ErrMediaUnsupported
	}
	out.LatencyMs = elapsedMs(start)
	return out, err
}

func (c *mediaClient) openAI(ctx context.Context, req MediaRequest) (MediaResponse, error) {
	switch req.Kind {
	case MediaKindTranscription:
		return c.openAITranscription(ctx, req)
	case MediaKindVision:
		return c.openAIChat(ctx, req, []map[string]any{
			{"type": "text", "text": mediaPromptImageOpenAI},
			{"type": "image_url", "image_url": map[string]string{"url": dataURL(req.MimeType, req.Data)}},
		})
	case MediaKindDocument:
		part, ok := openAIDocumentPart(req)
		if !ok {
			return MediaResponse{}, ErrMediaUnsupported
		}
		return c.openAIChat(ctx, req, []map[string]any{{"type": "text", "text": mediaPromptDocument}, part})
	default:
		return MediaResponse{}, ErrMediaUnsupported
	}
}

// openAIDocumentPart: PDF vai como arquivo; texto puro (txt/csv/json) vai como texto.
func openAIDocumentPart(req MediaRequest) (map[string]any, bool) {
	mime := strings.ToLower(strings.TrimSpace(req.MimeType))
	if mime == "application/pdf" {
		name := strings.TrimSpace(req.FileName)
		if name == "" {
			name = "documento.pdf"
		}
		return map[string]any{"type": "file", "file": map[string]string{"filename": name, "file_data": dataURL(mime, req.Data)}}, true
	}
	if strings.HasPrefix(mime, "text/") || mime == "application/json" {
		if !utf8.Valid(req.Data) {
			return nil, false
		}
		return map[string]any{"type": "text", "text": "Conteudo do documento:\n" + string(req.Data)}, true
	}
	return nil, false
}

func (c *mediaClient) openAITranscription(ctx context.Context, req MediaRequest) (MediaResponse, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	name := strings.TrimSpace(req.FileName)
	if name == "" {
		name = "audio" + audioExtension(req.MimeType)
	}
	file, err := form.CreateFormFile("file", name)
	if err != nil {
		return MediaResponse{}, err
	}
	if _, err := file.Write(req.Data); err != nil {
		return MediaResponse{}, err
	}
	if err := form.WriteField("model", req.Model); err != nil {
		return MediaResponse{}, err
	}
	if err := form.Close(); err != nil {
		return MediaResponse{}, err
	}
	raw, err := c.post(ctx, c.openAIBase+"/audio/transcriptions", form.FormDataContentType(),
		map[string]string{"Authorization": "Bearer " + req.APIKey}, body.Bytes())
	if err != nil {
		return MediaResponse{}, err
	}
	var parsed struct {
		Text     string  `json:"text"`
		Language string  `json:"language"`
		Duration float64 `json:"duration"`
		Usage    *struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		return MediaResponse{}, fmt.Errorf("%w: resposta ilegivel", ErrProviderUnavailable)
	}
	out := MediaResponse{Text: strings.TrimSpace(parsed.Text), Language: parsed.Language, DurationSeconds: parsed.Duration}
	if parsed.Usage != nil {
		out.Usage = Usage{PromptTokens: parsed.Usage.InputTokens, CompletionTokens: parsed.Usage.OutputTokens,
			TotalTokens: parsed.Usage.InputTokens + parsed.Usage.OutputTokens}
	}
	return out, nil
}

func (c *mediaClient) openAIChat(ctx context.Context, req MediaRequest, content []map[string]any) (MediaResponse, error) {
	payload, err := json.Marshal(map[string]any{
		"model":                 req.Model,
		"messages":              []map[string]any{{"role": "user", "content": content}},
		"max_completion_tokens": 1200,
	})
	if err != nil {
		return MediaResponse{}, err
	}
	raw, err := c.post(ctx, c.openAIBase+"/chat/completions", "application/json",
		map[string]string{"Authorization": "Bearer " + req.APIKey}, payload)
	if err != nil {
		return MediaResponse{}, err
	}
	var parsed chatResponse
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Choices) == 0 {
		return MediaResponse{}, fmt.Errorf("%w: resposta sem choices", ErrProviderUnavailable)
	}
	out := MediaResponse{Text: strings.TrimSpace(parsed.Choices[0].Message.Content)}
	if u := parsed.Usage; u != nil && u.PromptTokens != nil && u.CompletionTokens != nil {
		out.Usage = Usage{PromptTokens: *u.PromptTokens, CompletionTokens: *u.CompletionTokens,
			TotalTokens: *u.PromptTokens + *u.CompletionTokens}
	}
	return out, nil
}

func (c *mediaClient) gemini(ctx context.Context, req MediaRequest) (MediaResponse, error) {
	prompt := mediaPromptImage
	switch req.Kind {
	case MediaKindTranscription:
		prompt = mediaPromptAudio
	case MediaKindDocument:
		prompt = mediaPromptDocument
	case MediaKindVideo:
		prompt = mediaPromptVideo
	}
	payload, err := json.Marshal(map[string]any{
		"contents": []map[string]any{{"parts": []map[string]any{
			{"text": prompt},
			{"inline_data": map[string]string{"mime_type": req.MimeType, "data": base64.StdEncoding.EncodeToString(req.Data)}},
		}}},
		"generationConfig": map[string]any{"temperature": 0.1, "maxOutputTokens": 2048},
	})
	if err != nil {
		return MediaResponse{}, err
	}
	endpoint := c.geminiBase + "/models/" + url.PathEscape(req.Model) + ":generateContent"
	raw, err := c.post(ctx, endpoint, "application/json", map[string]string{"x-goog-api-key": req.APIKey}, payload)
	if err != nil {
		return MediaResponse{}, err
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Candidates) == 0 {
		return MediaResponse{}, fmt.Errorf("%w: resposta sem candidatos", ErrProviderUnavailable)
	}
	texts := make([]string, 0, len(parsed.Candidates[0].Content.Parts))
	for _, part := range parsed.Candidates[0].Content.Parts {
		texts = append(texts, part.Text)
	}
	return MediaResponse{
		Text: strings.TrimSpace(strings.Join(texts, "\n")),
		Usage: Usage{PromptTokens: parsed.UsageMetadata.PromptTokenCount,
			CompletionTokens: parsed.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      parsed.UsageMetadata.PromptTokenCount + parsed.UsageMetadata.CandidatesTokenCount},
	}, nil
}

func (c *mediaClient) post(ctx context.Context, endpoint, contentType string, headers map[string]string, body []byte) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", contentType)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProviderUnavailable, errors.Unwrap(err))
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: leitura falhou", ErrProviderUnavailable)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		// Nunca anexa o corpo: alguns providers ecoam o pedido.
		return nil, &StatusError{StatusCode: response.StatusCode, Err: ErrProviderUnavailable}
	}
	return raw, nil
}

func dataURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func audioExtension(mime string) string {
	switch {
	case strings.Contains(mime, "ogg"):
		return ".ogg"
	case strings.Contains(mime, "mpeg"), strings.Contains(mime, "mp3"):
		return ".mp3"
	case strings.Contains(mime, "mp4"), strings.Contains(mime, "m4a"), strings.Contains(mime, "aac"):
		return ".m4a"
	case strings.Contains(mime, "wav"):
		return ".wav"
	case strings.Contains(mime, "webm"):
		return ".webm"
	default:
		return ".ogg"
	}
}
