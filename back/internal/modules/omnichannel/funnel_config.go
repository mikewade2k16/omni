package omnichannel

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Funil de leads no TREINAMENTO do agente (ai_agent_versions.funnel_config).
//
// O administrador descreve, por etapa, o objetivo da conversa, o que extrair e quando avancar.
// Nao existe automacao de pergunta: a IA conduz a conversa de forma natural e PROPOE a etapa e
// os campos (com o trecho que comprova). O Go valida contra esta configuracao e aplica; acao
// manual sempre prevalece (funnel_store.go).

const (
	funnelMaxStages        = 12
	funnelMaxFieldsTotal   = 60
	funnelMaxFieldsStage   = 15
	funnelMaxObjections    = 30
	funnelMaxInactivityHrs = 720
	funnelFieldValueMax    = 500
	funnelEvidenceMax      = 300
	funnelReasonMax        = 500
)

// Tipos de etapa: aberta (o lead segue no funil) ou terminal (ganho/perdido encerra o card).
const (
	FunnelStageOpen = "open"
	FunnelStageWon  = "won"
	FunnelStageLost = "lost"
)

var funnelKeyPattern = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// funnelColors e a paleta aceita para as etapas (o front mapeia cada chave para a cor).
var funnelColors = map[string]bool{
	"sky": true, "blue": true, "violet": true, "pink": true, "red": true, "orange": true,
	"yellow": true, "lime": true, "green": true, "teal": true, "gray": true,
}

// FunnelConfig e o funil versionado do agente.
type FunnelConfig struct {
	Enabled            bool              `json:"enabled"`
	Stages             []FunnelStage     `json:"stages"`
	Objections         []FunnelObjection `json:"objections"`
	InactivityHours    int               `json:"inactivityHours"`
	InactivityStageKey string            `json:"inactivityStageKey"`
}

// FunnelStage e uma fase do atendimento.
type FunnelStage struct {
	Key         string        `json:"key"`
	Name        string        `json:"name"`
	Kind        string        `json:"kind"`
	Goal        string        `json:"goal"`
	AdvanceWhen string        `json:"advanceWhen"`
	Extract     []FunnelField `json:"extract"`
	// Color e a chave da paleta do board (visual apenas; vazio = cor pela posicao).
	Color string `json:"color,omitempty"`
}

// FunnelField e um dado que a IA deve obter conversando nesta etapa.
type FunnelField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// FunnelObjection e uma resistencia comum com a resposta aprovada pelo administrador.
type FunnelObjection struct {
	Objection string `json:"objection"`
	Response  string `json:"response"`
}

// parseFunnelConfig le o jsonb salvo (ja normalizado). Malformado => funil desligado.
func parseFunnelConfig(raw json.RawMessage) FunnelConfig {
	var cfg FunnelConfig
	if len(raw) == 0 || json.Unmarshal(raw, &cfg) != nil {
		return FunnelConfig{}
	}
	return cfg
}

// active diz se o funil deve conduzir a IA.
func (c FunnelConfig) active() bool { return c.Enabled && len(c.Stages) > 0 }

func (c FunnelConfig) stage(key string) (FunnelStage, bool) {
	for _, stage := range c.Stages {
		if stage.Key == key {
			return stage, true
		}
	}
	return FunnelStage{}, false
}

func (c FunnelConfig) field(key string) (FunnelField, bool) {
	for _, stage := range c.Stages {
		for _, field := range stage.Extract {
			if field.Key == key {
				return field, true
			}
		}
	}
	return FunnelField{}, false
}

// firstStage e onde um lead novo comeca (sempre uma etapa aberta, garantido na validacao).
func (c FunnelConfig) firstStage() FunnelStage { return c.Stages[0] }

// normalizeFunnelConfig valida o funil enviado pelo painel e devolve o jsonb canonico.
// Vazio/null => {} (funil desligado). Regras fechadas: chaves slug, limites de tamanho, etapas
// e campos unicos, primeira etapa aberta, inatividade apontando para etapa "perdido".
func normalizeFunnelConfig(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "{}" {
		return json.RawMessage(`{}`), nil
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	var cfg FunnelConfig
	if err := decoder.Decode(&cfg); err != nil {
		return nil, ErrValidation
	}
	if err := validateFunnelConfig(&cfg); err != nil {
		return nil, err
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, ErrValidation
	}
	return out, nil
}

func validateFunnelConfig(cfg *FunnelConfig) error {
	if len(cfg.Stages) > funnelMaxStages || len(cfg.Objections) > funnelMaxObjections ||
		cfg.InactivityHours < 0 || cfg.InactivityHours > funnelMaxInactivityHrs {
		return ErrValidation
	}
	if cfg.Enabled && len(cfg.Stages) == 0 {
		return ErrValidation
	}
	stageKeys := map[string]bool{}
	fieldKeys := map[string]bool{}
	totalFields := 0
	for i := range cfg.Stages {
		stage := &cfg.Stages[i]
		stage.Key = strings.TrimSpace(stage.Key)
		stage.Name = strings.TrimSpace(stage.Name)
		stage.Goal = strings.TrimSpace(stage.Goal)
		stage.AdvanceWhen = strings.TrimSpace(stage.AdvanceWhen)
		stage.Color = strings.TrimSpace(stage.Color)
		if stage.Color != "" && !funnelColors[stage.Color] {
			return ErrValidation
		}
		if !funnelKeyPattern.MatchString(stage.Key) || stageKeys[stage.Key] || stage.Name == "" ||
			len([]rune(stage.Name)) > 60 || len([]rune(stage.Goal)) > 2000 || len([]rune(stage.AdvanceWhen)) > 2000 ||
			len(stage.Extract) > funnelMaxFieldsStage {
			return ErrValidation
		}
		switch stage.Kind {
		case FunnelStageOpen, FunnelStageWon, FunnelStageLost:
		default:
			return ErrValidation
		}
		if i == 0 && stage.Kind != FunnelStageOpen {
			return ErrValidation
		}
		stageKeys[stage.Key] = true
		for j := range stage.Extract {
			field := &stage.Extract[j]
			field.Key = strings.TrimSpace(field.Key)
			field.Label = strings.TrimSpace(field.Label)
			field.Description = strings.TrimSpace(field.Description)
			if !funnelKeyPattern.MatchString(field.Key) || fieldKeys[field.Key] || field.Label == "" ||
				len([]rune(field.Label)) > 80 || len([]rune(field.Description)) > 300 {
				return ErrValidation
			}
			fieldKeys[field.Key] = true
			totalFields++
		}
		if stage.Extract == nil {
			stage.Extract = []FunnelField{}
		}
	}
	if totalFields > funnelMaxFieldsTotal {
		return ErrValidation
	}
	for i := range cfg.Objections {
		item := &cfg.Objections[i]
		item.Objection = strings.TrimSpace(item.Objection)
		item.Response = strings.TrimSpace(item.Response)
		if item.Objection == "" || item.Response == "" || len([]rune(item.Objection)) > 1000 || len([]rune(item.Response)) > 1000 {
			return ErrValidation
		}
	}
	cfg.InactivityStageKey = strings.TrimSpace(cfg.InactivityStageKey)
	if cfg.InactivityHours > 0 {
		stage, ok := cfg.stage(cfg.InactivityStageKey)
		if !ok || stage.Kind != FunnelStageLost {
			return ErrValidation
		}
	} else {
		cfg.InactivityStageKey = ""
	}
	if cfg.Stages == nil {
		cfg.Stages = []FunnelStage{}
	}
	if cfg.Objections == nil {
		cfg.Objections = []FunnelObjection{}
	}
	return nil
}

// FunnelFieldValue e um dado coletado: valor, trecho que comprova e quem gravou.
type FunnelFieldValue struct {
	Value    string `json:"value"`
	Evidence string `json:"evidence,omitempty"`
	Source   string `json:"source"`
	At       string `json:"at,omitempty"`
}

// FunnelPromptState e o estado do card que a IA recebe no prompt.
type FunnelPromptState struct {
	StageKey string                      `json:"stageKey"`
	Status   string                      `json:"status"`
	Fields   map[string]FunnelFieldValue `json:"fields"`
}

// appendFunnelInstructions acrescenta ao prompt de sistema o funil do treinamento e o estado
// atual do card. state nil = lead sem card (comeca na primeira etapa).
func appendFunnelInstructions(systemPrompt string, cfg FunnelConfig, state *FunnelPromptState) string {
	if !cfg.active() {
		return systemPrompt
	}
	var b strings.Builder
	b.WriteString(strings.TrimSpace(systemPrompt))
	b.WriteString("\n\n## 10. Funil de atendimento (treinamento do administrador)\n")
	b.WriteString("Conduza uma conversa natural, nunca um questionario. Obtenha os dados de cada etapa " +
		"aos poucos, no maximo uma pergunta por mensagem e somente quando fizer sentido no papo. " +
		"Registre um dado apenas quando o proprio cliente o disser; nunca deduza nem invente.\n")

	switch {
	case state == nil:
		fmt.Fprintf(&b, "Situacao atual: lead novo, etapa inicial `%s` (%s).\n", cfg.firstStage().Key, cfg.firstStage().Name)
	case state.Status != "open":
		b.WriteString("Situacao atual: o atendimento deste lead foi ENCERRADO no funil. " +
			"Nao proponha mudanca de etapa (funnel.stage_key = null) e nao registre campos.\n")
	default:
		current, ok := cfg.stage(state.StageKey)
		name := state.StageKey
		if ok {
			name = current.Name
		}
		fmt.Fprintf(&b, "Situacao atual: etapa `%s` (%s).\n", state.StageKey, name)
	}
	if state != nil && len(state.Fields) > 0 {
		if raw, err := json.Marshal(funnelValuesOnly(state.Fields)); err == nil {
			b.WriteString("Dados ja coletados (nao pergunte de novo): " + string(raw) + "\n")
		}
	}

	b.WriteString("\nEtapas, em ordem:\n")
	for _, stage := range cfg.Stages {
		kind := "aberta"
		switch stage.Kind {
		case FunnelStageWon:
			kind = "encerra como GANHO"
		case FunnelStageLost:
			kind = "encerra como PERDIDO"
		}
		fmt.Fprintf(&b, "- `%s` — %s (%s)\n", stage.Key, stage.Name, kind)
		if stage.Goal != "" {
			b.WriteString("  Objetivo: " + stage.Goal + "\n")
		}
		for _, field := range stage.Extract {
			req := "opcional"
			if field.Required {
				req = "obrigatorio"
			}
			line := fmt.Sprintf("  Extrair `%s` (%s, %s)", field.Key, field.Label, req)
			if field.Description != "" {
				line += ": " + field.Description
			}
			b.WriteString(line + "\n")
		}
		if stage.AdvanceWhen != "" {
			b.WriteString("  Avancar/entrar quando: " + stage.AdvanceWhen + "\n")
		}
	}
	if len(cfg.Objections) > 0 {
		b.WriteString("\nObjecoes conhecidas e respostas aprovadas (adapte o tom, nao invente condicoes):\n")
		for _, item := range cfg.Objections {
			b.WriteString("- Se o cliente disser: " + item.Objection + "\n  Responda com base em: " + item.Response + "\n")
		}
	}
	b.WriteString("\nNo JSON de saida, preencha `funnel`: stage_key = chave da etapa para onde o lead deve ir " +
		"(ou null para continuar na atual); stage_reason = motivo curto; fields = somente dados novos ou " +
		"corrigidos nesta mensagem, no formato {\"chave\": {\"value\": \"...\", \"evidence\": \"trecho do cliente\"}}. " +
		"Use apenas chaves listadas acima. Ao mover para uma etapa que encerra, a resposta ao cliente deve " +
		"ser coerente com o encerramento. Um humano pode corrigir o funil a qualquer momento: respeite a etapa atual.")
	return b.String()
}

func funnelValuesOnly(fields map[string]FunnelFieldValue) map[string]string {
	out := make(map[string]string, len(fields))
	for key, value := range fields {
		out[key] = value.Value
	}
	return out
}

// withFunnelOutputSchema acrescenta o objeto `funnel` ao schema de saida, so quando o funil
// do treinamento esta ativo (agentes sem funil seguem com o contrato antigo).
func withFunnelOutputSchema(raw json.RawMessage, cfg FunnelConfig) json.RawMessage {
	if !cfg.active() {
		return raw
	}
	var schema map[string]any
	if json.Unmarshal(raw, &schema) != nil {
		return raw
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		return raw
	}
	properties["funnel"] = map[string]any{
		"type": "object",
		"properties": map[string]any{
			"stage_key":    map[string]any{"type": []any{"string", "null"}},
			"stage_reason": map[string]any{"type": []any{"string", "null"}},
			"fields":       map[string]any{"type": "object"},
		},
		"additionalProperties": false,
	}
	updated, err := json.Marshal(schema)
	if err != nil {
		return raw
	}
	return updated
}

// funnelOutputJSON e o objeto `funnel` cru devolvido pelo modelo.
type funnelOutputJSON struct {
	StageKey    *string                    `json:"stage_key"`
	StageReason *string                    `json:"stage_reason"`
	Fields      map[string]json.RawMessage `json:"fields"`
}

// FunnelProposal e a proposta da IA ja filtrada contra o funil do treinamento.
type FunnelProposal struct {
	StageKey string                      `json:"stageKey,omitempty"`
	Reason   string                      `json:"reason,omitempty"`
	Fields   map[string]FunnelFieldValue `json:"fields,omitempty"`
	Rejected []string                    `json:"rejected,omitempty"`
}

// toProposal valida a saida do modelo: etapa e campos fora do treinamento sao descartados
// (e listados em Rejected para o simulador mostrar ao administrador).
func (j *funnelOutputJSON) toProposal(cfg FunnelConfig) *FunnelProposal {
	if j == nil || !cfg.active() {
		return nil
	}
	proposal := &FunnelProposal{Fields: map[string]FunnelFieldValue{}}
	if j.StageKey != nil {
		key := strings.TrimSpace(*j.StageKey)
		if _, ok := cfg.stage(key); ok {
			proposal.StageKey = key
		} else if key != "" {
			proposal.Rejected = append(proposal.Rejected, "etapa:"+truncateRunes(key, 40))
		}
	}
	if j.StageReason != nil {
		proposal.Reason = truncateRunes(strings.TrimSpace(*j.StageReason), funnelReasonMax)
	}
	for key, raw := range j.Fields {
		if _, ok := cfg.field(key); !ok {
			proposal.Rejected = append(proposal.Rejected, "campo:"+truncateRunes(key, 40))
			continue
		}
		value, evidence := parseFunnelFieldOutput(raw)
		if value == "" {
			continue
		}
		proposal.Fields[key] = FunnelFieldValue{
			Value: truncateRunes(value, funnelFieldValueMax), Evidence: truncateRunes(evidence, funnelEvidenceMax), Source: "ai",
		}
	}
	return proposal
}

// parseFunnelFieldOutput aceita {"value","evidence"} ou um valor simples.
func parseFunnelFieldOutput(raw json.RawMessage) (string, string) {
	var structured struct {
		Value    any    `json:"value"`
		Evidence string `json:"evidence"`
	}
	if json.Unmarshal(raw, &structured) == nil && structured.Value != nil {
		return strings.TrimSpace(fmt.Sprint(structured.Value)), strings.TrimSpace(structured.Evidence)
	}
	var plain any
	if json.Unmarshal(raw, &plain) == nil && plain != nil {
		switch plain.(type) {
		case map[string]any, []any:
			return "", ""
		default:
			return strings.TrimSpace(fmt.Sprint(plain)), ""
		}
	}
	return "", ""
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
