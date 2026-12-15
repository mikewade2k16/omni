package omnichannel

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Situacoes do prompt (ai_agent_versions.prompt_situations, migration 0346): regras do
// treinamento que acrescentam instrucoes ao prompt de sistema somente quando o contexto do
// atendimento casa com elas. O prompt base continua valendo sempre; a situacao soma, nunca
// substitui. Ficam versionadas junto do agente (publicar/rollback como o resto do prompt).

const (
	maxPromptSituations        = 20
	maxPromptSituationsApplied = 3
	maxSituationInstructions   = 4000
	maxSituationKeywords       = 30
)

// Valores de when.contact.
const (
	SituationContactAny       = "any"
	SituationContactNew       = "new"
	SituationContactReturning = "returning"
)

var situationKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type PromptSituationWhen struct {
	Contact      string   `json:"contact"`
	Channels     []string `json:"channels"`
	FunnelStages []string `json:"funnelStages"`
	Keywords     []string `json:"keywords"`
}

type PromptSituation struct {
	Key          string              `json:"key"`
	Name         string              `json:"name"`
	Enabled      bool                `json:"enabled"`
	When         PromptSituationWhen `json:"when"`
	Instructions string              `json:"instructions"`
}

type PromptSituationsConfig struct {
	Items []PromptSituation `json:"items"`
}

// promptSituationContext e o que o cerebro sabe do atendimento no momento da chamada.
type promptSituationContext struct {
	Channel        string
	ReturningLead  bool
	FunnelStageKey string
	LastContactMsg string
}

func parsePromptSituations(raw json.RawMessage) PromptSituationsConfig {
	var cfg PromptSituationsConfig
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	return cfg
}

// normalizePromptSituations valida o que o painel envia. Situacao invalida e erro de
// validacao (400), nunca descartada em silencio.
func normalizePromptSituations(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return json.RawMessage(`{"items":[]}`), nil
	}
	var cfg PromptSituationsConfig
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cfg) != nil || len(cfg.Items) > maxPromptSituations {
		return nil, ErrValidation
	}
	seen := map[string]bool{}
	for i := range cfg.Items {
		item := &cfg.Items[i]
		item.Key = strings.TrimSpace(item.Key)
		item.Name = strings.TrimSpace(item.Name)
		item.Instructions = strings.TrimSpace(item.Instructions)
		item.When.Contact = strings.TrimSpace(item.When.Contact)
		if item.When.Contact == "" {
			item.When.Contact = SituationContactAny
		}
		if !situationKeyPattern.MatchString(item.Key) || seen[item.Key] || item.Name == "" ||
			len([]rune(item.Name)) > 80 || item.Instructions == "" ||
			len([]rune(item.Instructions)) > maxSituationInstructions {
			return nil, ErrValidation
		}
		seen[item.Key] = true
		switch item.When.Contact {
		case SituationContactAny, SituationContactNew, SituationContactReturning:
		default:
			return nil, ErrValidation
		}
		var ok bool
		if item.When.Channels, ok = cleanSituationList(item.When.Channels, 4, true); !ok {
			return nil, ErrValidation
		}
		if item.When.FunnelStages, ok = cleanSituationList(item.When.FunnelStages, 30, false); !ok {
			return nil, ErrValidation
		}
		if item.When.Keywords, ok = cleanSituationList(item.When.Keywords, maxSituationKeywords, false); !ok {
			return nil, ErrValidation
		}
		for _, channel := range item.When.Channels {
			if channel != "WHATSAPP" && channel != "INSTAGRAM" {
				return nil, ErrValidation
			}
		}
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, ErrValidation
	}
	return out, nil
}

func cleanSituationList(values []string, limit int, upper bool) ([]string, bool) {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if upper {
			value = strings.ToUpper(value)
		}
		if len([]rune(value)) > 80 {
			return nil, false
		}
		out = append(out, value)
	}
	return out, len(out) <= limit
}

// matchPromptSituations devolve as situacoes ativas que casam com o contexto, na ordem do
// treinamento, ate o teto aplicado por turno. Condicao vazia nao restringe.
func matchPromptSituations(cfg PromptSituationsConfig, ctx promptSituationContext) []PromptSituation {
	out := make([]PromptSituation, 0, maxPromptSituationsApplied)
	message := strings.ToLower(ctx.LastContactMsg)
	for _, item := range cfg.Items {
		if !item.Enabled || len(out) == maxPromptSituationsApplied {
			continue
		}
		switch item.When.Contact {
		case SituationContactNew:
			if ctx.ReturningLead {
				continue
			}
		case SituationContactReturning:
			if !ctx.ReturningLead {
				continue
			}
		}
		if len(item.When.Channels) > 0 && !containsFold(item.When.Channels, ctx.Channel) {
			continue
		}
		if len(item.When.FunnelStages) > 0 && !containsFold(item.When.FunnelStages, ctx.FunnelStageKey) {
			continue
		}
		if len(item.When.Keywords) > 0 && !anyKeywordIn(item.When.Keywords, message) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func anyKeywordIn(keywords []string, message string) bool {
	for _, keyword := range keywords {
		if keyword = strings.ToLower(strings.TrimSpace(keyword)); keyword != "" && strings.Contains(message, keyword) {
			return true
		}
	}
	return false
}

// appendPromptSituations acrescenta as situacoes casadas como a secao 10 do prompt.
func appendPromptSituations(prompt string, matched []PromptSituation) string {
	if len(matched) == 0 {
		return prompt
	}
	var b strings.Builder
	b.WriteString(prompt)
	b.WriteString("\n\n## 10. Situacao atual do atendimento\n")
	b.WriteString("As regras abaixo valem somente para este momento do atendimento e somam-se as secoes anteriores. " +
		"Em conflito, as secoes 6 (guardrails) e 9 (prompt mestre) prevalecem.\n")
	for _, item := range matched {
		b.WriteString("\n### ")
		b.WriteString(item.Name)
		b.WriteString("\n")
		b.WriteString(item.Instructions)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// situationContextFor monta o contexto das situacoes a partir do que a triagem ja carregou.
// Lead recorrente = contato com interacao anterior registrada na memoria do contato.
func situationContextFor(p triageParams, funnel *FunnelPromptState) promptSituationContext {
	ctx := promptSituationContext{Channel: strings.ToUpper(strings.TrimSpace(p.Channel))}
	if p.ContactIntelligence != nil && p.ContactIntelligence.InteractionCount > 1 {
		ctx.ReturningLead = true
	}
	if funnel != nil {
		ctx.FunnelStageKey = funnel.StageKey
	}
	for i := len(p.History) - 1; i >= 0; i-- {
		if p.History[i].Role == "contact" {
			ctx.LastContactMsg = p.History[i].Text
			break
		}
	}
	return ctx
}

func situationKeys(items []PromptSituation) []string {
	keys := make([]string, 0, len(items))
	for _, item := range items {
		keys = append(keys, item.Key)
	}
	return keys
}
