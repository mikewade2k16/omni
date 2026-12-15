package omnichannel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Livro de regras (playbook) do cerebro hibrido.
//
// O codigo decide a proxima acao; a IA so entende a mensagem (leitura estruturada),
// escreve a resposta da acao escolhida e devolve ao cerebro. Tudo o que muda entre testes
// e clientes fica AQUI, como configuracao versionada em ai_agent_versions.playbook:
// prioridades, limites, pontos da temperatura, desconto, fechamento, instrucoes de cada
// acao e comportamentos. Mudar o fluxo = mudar este JSON (e publicar), nao o codigo.
// Codigo novo so e preciso para um TIPO novo de regra ou de acao.
//
// '{}' (ou enabled=false) mantem o agente no cerebro classico (service_triage.go).

// Regras do passo 6, na ordem padrao de prioridade. A primeira que casar define a acao.
const (
	ruleHuman      = "pediu_humano"
	ruleStop       = "parar"
	ruleOther      = "outro_assunto"
	ruleUnsure     = "leitura_insegura"
	ruleDiscount   = "desconto"
	ruleObjection  = "objecao"
	ruleQualify    = "qualificar"
	ruleAttempts   = "tentativas"
	ruleStage      = "estagio"
	playbookMaxTxt = 1500
)

var playbookRules = []string{ruleHuman, ruleStop, ruleOther, ruleUnsure, ruleDiscount, ruleObjection, ruleQualify, ruleAttempts, ruleStage}

// Acoes que o cerebro pode escolher. Cada uma tem instrucao e nivel de modelo no livro.
const (
	actHandoff        = "passar_vendedor"
	actOptOut         = "confirmar_parada"
	actRouteSector    = "encaminhar_setor"
	actClarify        = "esclarecer"
	actDiscountOffer  = "oferecer_desconto"
	actDiscountRefuse = "recusar_desconto"
	actObjection      = "tratar_objecao"
	actAskNext        = "perguntar"
	actOfferSeller    = "oferecer_vendedor"
	actClose          = "confirmar_pedido"
	actPresent        = "apresentar_produto"
	actSimilar        = "apresentar_parecido"
	actSaveInterest   = "guardar_interesse"
	actDiscover       = "descobrir"
	actSuggest        = "sugerir_opcoes"
	actCurious        = "atender_curioso"
	actShowOther      = "mostrar_outro"
	actAnswer         = "responder_duvida"
	actWait           = "aguardar" // so na retomada depois do silencio: nao manda nada
)

var (
	playbookProductPriorities = []string{"destaque", "estoque", "menor_preco", "maior_preco"}
	playbookHandoffFacts      = []string{"name", "need", "phone", "origin", "budget", "deadline"}
)

// Campos que a qualificacao procura, na ordem padrao (CHAMP: necessidade primeiro).
var playbookQualifyFields = []string{"need", "name", "origin", "deadline", "budget", "decides"}

// PlaybookConfig e o livro de regras salvo na versao do agente.
type PlaybookConfig struct {
	Enabled          bool                            `json:"enabled"`
	CatalogSourceID  string                          `json:"catalogSourceId"`
	Priorities       []string                        `json:"priorities"`
	Qualify          []string                        `json:"qualify"`
	MaxAttempts      int                             `json:"maxAttempts"`
	MinConfidence    float64                         `json:"minConfidence"`
	MaxOptions       int                             `json:"maxOptions"`
	MaxReplyChars    int                             `json:"maxReplyChars"`
	SellerSLAMinutes int                             `json:"sellerSlaMinutes"`
	AdvancedModel    string                          `json:"advancedModel"`
	Scoring          PlaybookScoring                 `json:"scoring"`
	Discount         PlaybookDiscount                `json:"discount"`
	Closing          PlaybookClosing                 `json:"closing"`
	Actions          map[string]PlaybookActionConfig `json:"actions"`
	Behaviors        []string                        `json:"behaviors"`
	// ProductPriority e a ordem em que a loja quer vender quando o cliente nao escolhe
	// ("tanto faz"): destaque, estoque, menor_preco, maior_preco.
	ProductPriority []string `json:"productPriority"`
	// Handoff diz quando a IA PODE passar para uma pessoa (a guarda confere).
	Handoff PlaybookHandoff `json:"handoff"`
	// Sectors sao os unicos setores para onde a IA pode encaminhar (vazio = nenhum).
	Sectors []string `json:"sectors"`
	// Personality e o temperamento do atendimento (playbook_style.go): serio, simpatico,
	// engracado, descolado ou formal. Vazio = simpatico.
	Personality string `json:"personality"`
	// PriceApproach: quando falar de preco (gerar_valor, direto, quando_perguntar).
	PriceApproach string `json:"priceApproach"`
	// Style troca os textos de estilo e de descoberta do prompt (vazio = texto padrao).
	Style PlaybookStyle `json:"style"`
	// Silence: depois de responder, espera a pessoa; sem resposta, a IA decide se retoma.
	Silence PlaybookSilence `json:"silence"`
	// Length, NameUse e PhotoMode: regras de conversa garantidas pelo codigo
	// (playbook_conversation.go). Vazio = padrao (2 mensagens de 160, raramente, automatica).
	Length    PlaybookLength `json:"length"`
	NameUse   string         `json:"nameUse"`
	PhotoMode string         `json:"photoMode"`
	// MediaWaitSeconds: depois de foto/video/arquivo sem texto, espera a pessoa explicar
	// antes de responder (ai_media_wait.go). 0 = nao espera.
	MediaWaitSeconds int `json:"mediaWaitSeconds"`
	// MaxAttachments: fotos/fichas por resposta (1 a 10; 0 = 2).
	MaxAttachments int                `json:"maxAttachments"`
	Followups      []PlaybookFollowup `json:"followups"`
}

// PlaybookScoring e a tabela de pontos aplicada PELO CODIGO aos sinais que a IA extraiu.
type PlaybookScoring struct {
	Rules []PlaybookScoreRule `json:"rules"`
	Bands PlaybookBands       `json:"bands"`
}

// PlaybookScoreRule soma Points quando o sinal tem o valor Equals ("true" quando vazio).
type PlaybookScoreRule struct {
	Signal string `json:"signal"`
	Equals string `json:"equals"`
	Points int    `json:"points"`
	Label  string `json:"label"`
}

// PlaybookBands sao os limites inferiores de cada faixa: abaixo de Cold e curioso.
type PlaybookBands struct {
	Cold int `json:"cold"`
	Warm int `json:"warm"`
	Hot  int `json:"hot"`
}

// PlaybookHandoff: pedir uma pessoa nao basta. Passa quando a ficha tem RequireFacts (e o
// telefone, se o contato chegou sem numero), ou numa reclamacao (OnComplaint), ou quando as
// tentativas acabaram (AfterAttempts), ou quando o pedido passa do que a IA pode fechar.
type PlaybookHandoff struct {
	RequireFacts  []string `json:"requireFacts"`
	OnComplaint   bool     `json:"onComplaint"`
	AfterAttempts bool     `json:"afterAttempts"`
}

type PlaybookDiscount struct {
	Allowed    bool    `json:"allowed"`
	MaxPercent float64 `json:"maxPercent"`
}

type PlaybookClosing struct {
	AICanClose    bool    `json:"aiCanClose"`
	MaxOrderValue float64 `json:"maxOrderValue"`
}

// PlaybookActionConfig: Level 0 = texto pronto (Template), 1 = modelo da versao,
// 2 = modelo avancado (AdvancedModel, mesma chave). Instruction orienta a escrita.
type PlaybookActionConfig struct {
	Level       int    `json:"level"`
	Instruction string `json:"instruction"`
	Template    string `json:"template"`
}

// PlaybookFollowup fica guardado para a fase de retorno agendado (ainda nao envia nada).
type PlaybookFollowup struct {
	Reason    string `json:"reason"`
	AfterDays int    `json:"afterDays"`
	Message   string `json:"message"`
}

func (c PlaybookConfig) active() bool { return c.Enabled }

// parsePlaybook le a coluna (best-effort: invalido => desligado, cerebro classico).
func parsePlaybook(raw json.RawMessage) PlaybookConfig {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return PlaybookConfig{}
	}
	cfg := defaultPlaybook()
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return PlaybookConfig{}
	}
	fillPlaybookActions(&cfg)
	return cfg
}

// playbookOrEmpty garante jsonb valido para a coluna not null.
func playbookOrEmpty(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage(`{}`)
	}
	return raw
}

// normalizePlaybook valida o que o painel enviou. Campos ausentes assumem o padrao do
// livro (o mesmo que GET /v1/omnichannel/playbook/default mostra). Campo desconhecido e
// erro: evita salvar configuracao que o motor ignoraria em silencio.
func normalizePlaybook(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return json.RawMessage(`{}`), nil
	}
	cfg := defaultPlaybook()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("%w: livro de regras invalido", ErrValidation)
	}
	fillPlaybookActions(&cfg)
	if err := validatePlaybook(cfg); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	return json.Marshal(cfg)
}

func fillPlaybookActions(cfg *PlaybookConfig) {
	def := defaultPlaybookActions()
	if cfg.Actions == nil {
		cfg.Actions = map[string]PlaybookActionConfig{}
	}
	for key, value := range def {
		if _, ok := cfg.Actions[key]; !ok {
			cfg.Actions[key] = value
		}
	}
}

func validatePlaybook(c PlaybookConfig) error {
	if c.CatalogSourceID != "" && !omnichannelUUIDPattern.MatchString(c.CatalogSourceID) {
		return fmt.Errorf("catalogo invalido")
	}
	if err := validateOrderedSubset(c.Priorities, playbookRules, "prioridade"); err != nil {
		return err
	}
	if len(c.Priorities) == 0 || c.Priorities[len(c.Priorities)-1] != ruleStage {
		return fmt.Errorf("a regra %q precisa ser a ultima", ruleStage)
	}
	if err := validateOrderedSubset(c.Qualify, playbookQualifyFields, "campo de qualificacao"); err != nil {
		return err
	}
	switch {
	case c.MaxAttempts < 1 || c.MaxAttempts > 10:
		return fmt.Errorf("tentativas deve ficar entre 1 e 10")
	case c.MinConfidence < 0 || c.MinConfidence > 1:
		return fmt.Errorf("confianca minima deve ficar entre 0 e 1")
	case c.MaxOptions < 1 || c.MaxOptions > 5:
		return fmt.Errorf("opcoes por vez deve ficar entre 1 e 5")
	case c.MaxReplyChars < 80 || c.MaxReplyChars > 2000:
		return fmt.Errorf("tamanho da resposta deve ficar entre 80 e 2000")
	case c.SellerSLAMinutes < 0 || c.SellerSLAMinutes > 1440:
		return fmt.Errorf("prazo do vendedor invalido")
	case c.Discount.MaxPercent < 0 || c.Discount.MaxPercent > 90:
		return fmt.Errorf("desconto maximo deve ficar entre 0 e 90%%")
	case c.Closing.MaxOrderValue < 0:
		return fmt.Errorf("valor maximo de pedido invalido")
	case len(c.AdvancedModel) > 120:
		return fmt.Errorf("modelo avancado invalido")
	}
	b := c.Scoring.Bands
	if b.Cold < 0 || b.Cold >= b.Warm || b.Warm >= b.Hot || b.Hot > 100 {
		return fmt.Errorf("faixas de temperatura fora de ordem")
	}
	if len(c.Scoring.Rules) > 40 {
		return fmt.Errorf("pontos: no maximo 40 regras")
	}
	for _, r := range c.Scoring.Rules {
		if !playbookSignalKnown(r.Signal) || r.Points < -100 || r.Points > 100 || len(r.Label) > 120 || len(r.Equals) > 40 {
			return fmt.Errorf("regra de pontos invalida: %s", r.Signal)
		}
	}
	for key, a := range c.Actions {
		if _, ok := defaultPlaybookActions()[key]; !ok {
			return fmt.Errorf("acao desconhecida: %s", key)
		}
		if a.Level < 0 || a.Level > 2 || len(a.Instruction) > playbookMaxTxt || len(a.Template) > playbookMaxTxt {
			return fmt.Errorf("acao invalida: %s", key)
		}
		if a.Level == 0 && strings.TrimSpace(a.Template) == "" {
			return fmt.Errorf("acao %s no nivel 0 precisa de texto pronto", key)
		}
	}
	if err := validateOrderedSubset(c.ProductPriority, playbookProductPriorities, "prioridade de produto"); err != nil {
		return err
	}
	if err := validateOrderedSubset(c.Handoff.RequireFacts, playbookHandoffFacts, "dado para passar a uma pessoa"); err != nil {
		return err
	}
	if err := validatePlaybookStyle(c); err != nil {
		return err
	}
	if err := validatePlaybookConversation(c); err != nil {
		return err
	}
	if len(c.Sectors) > 20 {
		return fmt.Errorf("setores demais")
	}
	for _, item := range c.Sectors {
		if strings.TrimSpace(item) == "" || len(item) > 80 {
			return fmt.Errorf("setor invalido")
		}
	}
	if len(c.Behaviors) > 30 || len(c.Followups) > 20 {
		return fmt.Errorf("comportamentos ou retornos demais")
	}
	for _, item := range c.Behaviors {
		if len(item) > 300 {
			return fmt.Errorf("comportamento longo demais")
		}
	}
	return nil
}

// validateOrderedSubset aceita qualquer ordem, sem repeticao, so com itens conhecidos.
func validateOrderedSubset(items, known []string, label string) error {
	seen := map[string]bool{}
	for _, item := range items {
		if seen[item] || !containsString(known, item) {
			return fmt.Errorf("%s invalida: %s", label, item)
		}
		seen[item] = true
	}
	return nil
}
