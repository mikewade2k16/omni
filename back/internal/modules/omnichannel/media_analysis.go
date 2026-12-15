package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/jobs"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

type mediaAnalysisSource struct {
	MessageID      string
	ConversationID string
	InstanceID     string
	ExternalID     string
	MessageType    string
	MIMEType       string
	FileName       string
	SizeBytes      int64
	ContentHash    string
}

// mediaAnalyzer interpreta audio, imagem, video e documento recebidos do cliente. O modelo
// de cada tipo vem de ai_agent_versions.media_config (um provider/modelo/credencial por
// tipo). O arquivo e lido do storage privado dentro do lease da mensagem e enviado direto
// ao provider; o resultado fica em messaging.media_analyses e entra no historico do prompt.
type mediaAnalyzer struct {
	store    *Store
	ai       *AIService
	media    *DiskMediaStorage
	provider llm.MediaAnalyzer
}

func newMediaAnalyzer(store *Store, ai *AIService, media *DiskMediaStorage, provider llm.MediaAnalyzer) *mediaAnalyzer {
	if store == nil || ai == nil || media == nil || provider == nil {
		return nil
	}
	return &mediaAnalyzer{store: store, ai: ai, media: media, provider: provider}
}

func (a *mediaAnalyzer) AnalyzeMessage(ctx context.Context, accountID, messageID string) error {
	if a == nil {
		return nil
	}
	source, err := a.store.GetMediaAnalysisSource(ctx, accountID, messageID)
	if err != nil {
		return err
	}
	if isWhatsAppGroupExternalID(source.ExternalID) {
		return nil
	}
	agent, ok, err := a.store.ActiveAgentForInstance(ctx, accountID, source.InstanceID)
	if err != nil || !ok || agent.ActiveVersionID == nil {
		return err
	}
	version, err := a.store.GetVersionByID(ctx, accountID, agent.ID, *agent.ActiveVersionID)
	if err != nil {
		return err
	}
	plan, enabled, err := planMediaAnalysis(mediaAnalysisPlanInput{
		MessageID: source.MessageID, ConversationID: source.ConversationID,
		MessageType: source.MessageType, MimeType: source.MIMEType, SizeBytes: source.SizeBytes,
		ContentHash: source.ContentHash, AgentVersionID: version.ID, MediaConfig: version.MediaConfig,
	})
	if err != nil || !enabled {
		return err
	}
	binding, err := mediaCredentialForRole(version.MediaConfig, mediaRoleForKind(plan.Create.Kind))
	if err != nil {
		// Versoes publicadas antes do cofre global nao possuem credentialId.
		// A midia continua disponivel e passa a ser analisada depois que a versao
		// for salva novamente com uma credencial nomeada, sem enfileirar retries.
		if errors.Is(err, ErrValidation) {
			return nil
		}
		return err
	}
	plan.Create.CredentialID = &binding.CredentialID
	plan.Create.ExpiresAt = mediaAnalysisExpiry(version.MediaConfig)
	analysis, _, err := a.store.CreateMediaAnalysis(ctx, accountID, plan.Create)
	if err != nil {
		return err
	}
	if analysis.Status == MediaAnalysisStatusCompleted || analysis.Status == MediaAnalysisStatusBlocked {
		return nil
	}
	if plan.Blocked {
		_, err = a.store.FailMediaAnalysis(ctx, accountID, analysis.ID, MediaAnalysisStatusBlocked, plan.Code)
		return err
	}
	analysis, claimed, err := a.store.ClaimMediaAnalysis(ctx, accountID, analysis.ID)
	if err != nil || !claimed {
		return err
	}
	apiKey, err := a.ai.credentialAPIKey(ctx, accountID, binding.CredentialID, binding.Provider)
	if err != nil {
		return a.fail(ctx, accountID, analysis.ID, "provider_error", err)
	}
	started := time.Now()
	var callErr, persistErr error
	allowed, leaseErr := a.store.WithMessageExternalEffectLease(ctx, accountID, source.ConversationID, source.MessageID, func() error {
		data, readErr := a.readMedia(ctx, accountID, analysis.ID, source.MessageID)
		if readErr != nil {
			callErr = readErr
			_, persistErr = a.store.FailMediaAnalysis(ctx, accountID, analysis.ID, MediaAnalysisStatusFailed, "content_unavailable")
			return nil
		}
		response, externalErr := a.provider.AnalyzeMedia(ctx, llm.MediaRequest{
			Provider: analysis.Provider, Model: analysis.Model, APIKey: apiKey, Kind: analysis.Kind,
			MimeType: source.MIMEType, FileName: source.FileName, Data: data, AccountID: accountID,
		})
		if externalErr != nil {
			callErr = externalErr
			_, persistErr = a.store.FailMediaAnalysis(ctx, accountID, analysis.ID,
				MediaAnalysisStatusFailed, mediaAnalysisErrorCode(externalErr))
			return nil
		}
		resultText, resultJSON, ok := normalizeMediaAnalysisResult(analysis.Kind, response)
		if !ok {
			_, persistErr = a.store.FailMediaAnalysis(ctx, accountID, analysis.ID, MediaAnalysisStatusFailed, "schema_invalid")
			return nil
		}
		cost := a.ai.cost(ctx, analysis.Provider, analysis.Model, response.Usage)
		_, persistErr = a.store.CompleteMediaAnalysis(ctx, accountID, analysis.ID, mediaAnalysisComplete{
			ResultText: &resultText, ResultJSON: resultJSON,
			PromptTokens: response.Usage.PromptTokens, CompletionTokens: response.Usage.CompletionTokens,
			CostUSD: cost, LatencyMS: int(time.Since(started).Milliseconds()),
		})
		return nil
	})
	if leaseErr != nil {
		return a.fail(ctx, accountID, analysis.ID, "content_unavailable", leaseErr)
	}
	if !allowed {
		return a.fail(ctx, accountID, analysis.ID, "content_unavailable", ErrHistoryResetInvalidated)
	}
	if persistErr != nil {
		return persistErr
	}
	if callErr != nil {
		if errors.Is(callErr, ErrHistoryResetInvalidated) {
			return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
		}
		// Midia sem suporte no provider ou fora do storage nao melhora com retry: a analise
		// ja ficou registrada como falha e a conversa segue sem ela.
		if errors.Is(callErr, llm.ErrMediaUnsupported) || errors.Is(callErr, ErrMediaAnalysisInvalid) ||
			errors.Is(callErr, ErrNotFound) {
			return nil
		}
		return callErr
	}
	return nil
}

// readMedia rele o descriptor sob o lease e devolve os bytes do storage privado. Midia
// que nao esta mais em analise (reset, outra execucao) ou fora do disco nao e lida.
func (a *mediaAnalyzer) readMedia(ctx context.Context, accountID, analysisID, messageID string) ([]byte, error) {
	descriptor, status, err := a.store.GetMediaDescriptorForAnalysis(ctx, accountID, analysisID, messageID)
	if err != nil {
		return nil, err
	}
	if status != MediaAnalysisStatusQueued && status != MediaAnalysisStatusProcessing {
		return nil, ErrNotFound
	}
	key := deref(descriptor.StorageKey)
	if key == "" || !strings.EqualFold(deref(descriptor.SourceKind), "disk") {
		return nil, ErrMediaAnalysisInvalid
	}
	file, info, err := a.media.Open(key)
	if err != nil {
		return nil, ErrNotFound
	}
	defer func() { _ = file.Close() }()
	if info.Size() <= 0 || info.Size() > maxMediaAnalysisBytes {
		return nil, ErrMediaAnalysisInvalid
	}
	return io.ReadAll(io.LimitReader(file, maxMediaAnalysisBytes))
}

func (a *mediaAnalyzer) fail(ctx context.Context, accountID, analysisID, code string, cause error) error {
	_, _ = a.store.FailMediaAnalysis(ctx, accountID, analysisID, MediaAnalysisStatusFailed, code)
	if errors.Is(cause, ErrHistoryResetInvalidated) {
		return &jobs.StatusError{Unrecoverable: true, Err: ErrHistoryResetInvalidated}
	}
	return cause
}

func mediaAnalysisErrorCode(err error) string {
	var statusErr *llm.StatusError
	switch {
	case errors.Is(err, llm.ErrMediaUnsupported):
		return "provider_capability_unsupported"
	case errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &statusErr) && statusErr.StatusCode == 408:
		return "timeout"
	default:
		return "provider_error"
	}
}

// maxMediaAnalysisBytes e o teto de leitura do arquivo para analise (o planner ja aplica
// os limites configurados por tipo; este e o limite fisico do processo).
const maxMediaAnalysisBytes = 20 << 20

// normalizeMediaAnalysisResult monta o resultado tipado por tipo de analise, igual ao
// antigo workflow multimodal: o texto do provider vira o campo principal do tipo.
func normalizeMediaAnalysisResult(kind string, response llm.MediaResponse) (string, json.RawMessage, bool) {
	text := strings.TrimSpace(response.Text)
	if text == "" {
		return "", nil, false
	}
	if runes := []rune(text); len(runes) > 20000 {
		text = string(runes[:20000])
	}
	var result map[string]any
	switch kind {
	case MediaAnalysisKindTranscription:
		language := strings.TrimSpace(response.Language)
		if language == "" {
			language = "pt"
		}
		duration := response.DurationSeconds
		if duration < 0 {
			duration = 0
		}
		if duration > 600 {
			duration = 600
		}
		result = map[string]any{"text": text, "language": language, "durationSeconds": duration}
	case MediaAnalysisKindVision:
		result = map[string]any{"summary": text, "visibleText": "", "objects": []string{}, "safetyFlags": []string{}}
	case MediaAnalysisKindVideo:
		result = map[string]any{"summary": text, "visibleText": "", "scenes": []string{}, "safetyFlags": []string{}}
	case MediaAnalysisKindDocument:
		summary := text
		if runes := []rune(summary); len(runes) > 4000 {
			summary = string(runes[:4000])
		}
		result = map[string]any{"summary": summary, "extractedText": text, "pageCount": 0, "truncated": false, "warnings": []string{}}
	default:
		return "", nil, false
	}
	raw, err := json.Marshal(result)
	if err != nil || validateMediaAnalysisShape(kind, raw) != nil {
		return "", nil, false
	}
	return text, raw, true
}

func mediaRoleForKind(kind string) string {
	switch kind {
	case MediaAnalysisKindTranscription:
		return "audio"
	case MediaAnalysisKindVision:
		return "image"
	case MediaAnalysisKindVideo:
		return "video"
	default:
		return "document"
	}
}

func mediaCredentialForRole(config json.RawMessage, role string) (mediaCredentialBinding, error) {
	bindings, err := mediaCredentialBindings(config)
	if err != nil {
		return mediaCredentialBinding{}, err
	}
	for _, binding := range bindings {
		if binding.Role == role {
			return binding, nil
		}
	}
	return mediaCredentialBinding{}, ErrValidation
}

func mediaAnalysisExpiry(config json.RawMessage) *time.Time {
	var root struct {
		RetentionDays int `json:"retentionDays"`
	}
	_ = json.Unmarshal(config, &root)
	if root.RetentionDays <= 0 {
		return nil
	}
	expires := time.Now().UTC().Add(time.Duration(root.RetentionDays) * 24 * time.Hour)
	return &expires
}
