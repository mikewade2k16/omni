package omnichannel

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Status ao vivo do mapa do cerebro: le a configuracao real da conta com as MESMAS funcoes
// que o fluxo usa (ActiveAgentForInstance, versionAPIKey, parse* da versao) e devolve, por
// chave Live do mapa, se aquele passo esta ligado, desligado ou merece atencao.

// brainLiveKeys sao as chaves aceitas em BrainMapNode.Live.
var brainLiveKeys = []string{
	"agents", "debounce", "rollout", "provider", "monthly", "turns", "history",
	"funnel", "version", "situations", "tools", "knowledge", "confidence", "media",
}

// Estados de um passo: on (ligado), off (desligado), warn (atencao), info (so informa).
const (
	BrainLiveOn   = "on"
	BrainLiveOff  = "off"
	BrainLiveWarn = "warn"
	BrainLiveInfo = "info"
)

type BrainLiveStatus struct {
	State string `json:"state"`
	Text  string `json:"text"`
}

type BrainAgentOption struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Instances []string `json:"instances"`
}

type BrainView struct {
	Map         BrainMap                   `json:"map"`
	Agents      []BrainAgentOption         `json:"agents"`
	AgentID     string                     `json:"agentId"`
	Live        map[string]BrainLiveStatus `json:"live"`
	GeneratedAt time.Time                  `json:"generatedAt"`
}

// BrainService serve o mapa e o status. Somente leitura.
type BrainService struct {
	store *Store
	ai    *AIService
}

func NewBrainService(store *Store, ai *AIService) *BrainService {
	return &BrainService{store: store, ai: ai}
}

func (s *BrainService) Get(ctx context.Context, accountID, userID, agentID string) (BrainView, error) {
	scope, err := s.store.LoadConversationAccessScope(ctx, accountID, userID)
	if err != nil {
		return BrainView{}, err
	}
	if !scope.Eligible || (!scope.allowsPermission("omnichannel.agents.manage") &&
		!scope.allowsPermission("omnichannel.settings.manage") && !scope.allowsPermission("omnichannel.audit.view")) {
		return BrainView{}, ErrForbidden
	}
	view := BrainView{Map: BuildBrainMap(), Live: map[string]BrainLiveStatus{}, GeneratedAt: time.Now().UTC()}
	agents, err := s.store.ListAgents(ctx, accountID)
	if err != nil {
		return BrainView{}, err
	}
	profiles, err := s.store.ListAutomationProfiles(ctx, accountID)
	if err != nil {
		return BrainView{}, err
	}
	// Mesma regra do inbound: um numero so tem agente se ActiveAgentForInstance disser.
	instancesByAgent := map[string][]string{}
	blockedByAgent := map[string][]string{}
	for _, profile := range profiles {
		active, ok, lookupErr := s.store.ActiveAgentForInstance(ctx, accountID, profile.WhatsAppInstanceID)
		if lookupErr != nil {
			return BrainView{}, lookupErr
		}
		switch {
		case ok:
			instancesByAgent[active.ID] = append(instancesByAgent[active.ID], instanceLabel(profile))
		case !profile.Enabled:
			blockedByAgent[profile.AIAgentID] = append(blockedByAgent[profile.AIAgentID], instanceLabel(profile)+" (IA geral desligada)")
		default:
			blockedByAgent[profile.AIAgentID] = append(blockedByAgent[profile.AIAgentID], instanceLabel(profile)+" (numero, vinculo ou versao inativos)")
		}
	}
	for _, agent := range agents {
		instances := instancesByAgent[agent.ID]
		sort.Strings(instances)
		view.Agents = append(view.Agents, BrainAgentOption{ID: agent.ID, Name: agent.Name, Enabled: agent.Enabled, Instances: instances})
	}
	selected, found := pickBrainAgent(agents, instancesByAgent, agentID)
	if strings.TrimSpace(agentID) != "" && !found {
		return BrainView{}, ErrNotFound
	}
	if err := s.fillAccountLive(ctx, accountID, view.Live); err != nil {
		return BrainView{}, err
	}
	if !found {
		view.Live["agents"] = BrainLiveStatus{BrainLiveOff, "Nenhum agente de IA criado."}
		return view, nil
	}
	view.AgentID = selected.ID
	if err := s.fillAgentLive(ctx, accountID, selected, instancesByAgent[selected.ID], blockedByAgent[selected.ID], view.Live); err != nil {
		return BrainView{}, err
	}
	return view, nil
}

func instanceLabel(profile automationProfileRow) string {
	if profile.InstanceDisplayName != nil && strings.TrimSpace(*profile.InstanceDisplayName) != "" {
		return strings.TrimSpace(*profile.InstanceDisplayName)
	}
	return profile.InstanceName
}

// pickBrainAgent usa o agente pedido; sem pedido, o primeiro que atende algum numero.
func pickBrainAgent(agents []agentRow, instances map[string][]string, requested string) (agentRow, bool) {
	requested = strings.TrimSpace(requested)
	for _, agent := range agents {
		if requested != "" && agent.ID == requested {
			return agent, true
		}
	}
	if requested != "" {
		return agentRow{}, false
	}
	for _, agent := range agents {
		if len(instances[agent.ID]) > 0 {
			return agent, true
		}
	}
	if len(agents) > 0 {
		return agents[0], true
	}
	return agentRow{}, false
}

func (s *BrainService) fillAccountLive(ctx context.Context, accountID string, live map[string]BrainLiveStatus) error {
	rollout, err := s.store.GetRolloutConfig(ctx, accountID)
	if err != nil {
		return err
	}
	live["rollout"] = rolloutLive(rollout)
	count, err := s.store.CountRunsThisMonth(ctx, accountID)
	if err != nil {
		return err
	}
	live["monthly"] = BrainLiveStatus{BrainLiveInfo, fmt.Sprintf("%d execucoes neste mes; sem teto configurado.", count)}
	if s.ai != nil && s.ai.limits != nil {
		limit, limitErr := s.ai.limits.Resolve(ctx, accountID, aiRunModuleID, monthlyAIRunsKey)
		if limitErr != nil {
			return limitErr
		}
		if limit.Set {
			state := BrainLiveOn
			if count >= limit.Value {
				state = BrainLiveWarn
			}
			live["monthly"] = BrainLiveStatus{state, fmt.Sprintf("%d de %d execucoes neste mes.", count, limit.Value)}
		}
	}
	return nil
}

func rolloutLive(cfg RolloutConfigView) BrainLiveStatus {
	switch cfg.Mode {
	case RolloutModeActive:
		text := "Ativo: a IA responde sozinha"
		if cfg.AutoReplyPercent < 100 {
			text += fmt.Sprintf(" em %d%% das conversas", cfg.AutoReplyPercent)
		}
		if cfg.MaxDailyAutoReplies > 0 {
			text += fmt.Sprintf(", ate %d por dia", cfg.MaxDailyAutoReplies)
		}
		return BrainLiveStatus{BrainLiveOn, text + "."}
	case RolloutModeAssist:
		return BrainLiveStatus{BrainLiveWarn, "Assistido: a IA so sugere rascunhos ao atendente."}
	case RolloutModeShadow:
		return BrainLiveStatus{BrainLiveWarn, "Sombra: a IA roda e registra, mas nao envia."}
	case RolloutModeAutoPilot:
		return BrainLiveStatus{BrainLiveWarn, "Piloto automatico: avalia, sem envio automatico."}
	case RolloutModePaused:
		return BrainLiveStatus{BrainLiveOff, "Pausado: tudo vai para humano."}
	case RolloutModeObserve:
		return BrainLiveStatus{BrainLiveOff, "Observar: a IA nao roda."}
	default:
		return BrainLiveStatus{BrainLiveOff, "Desligado: tudo vai para humano."}
	}
}

func (s *BrainService) fillAgentLive(ctx context.Context, accountID string, agent agentRow, instances, blocked []string, live map[string]BrainLiveStatus) error {
	switch {
	case !agent.Enabled:
		live["agents"] = BrainLiveStatus{BrainLiveOff, agent.Name + " esta desligado."}
	case len(instances) == 0:
		live["agents"] = BrainLiveStatus{BrainLiveWarn, agent.Name + " nao atende nenhum numero (perfil, vinculo ou versao)."}
	default:
		live["agents"] = BrainLiveStatus{BrainLiveOn, agent.Name + " atende: " + strings.Join(instances, ", ") + "."}
	}
	if len(blocked) > 0 {
		status := live["agents"]
		if status.State == BrainLiveOn {
			status.State = BrainLiveWarn
		}
		status.Text += " Parados: " + strings.Join(blocked, ", ") + "."
		live["agents"] = status
	}
	if agent.ActiveVersionID == nil {
		live["version"] = BrainLiveStatus{BrainLiveOff, "Sem versao publicada."}
		return nil
	}
	version, err := s.store.GetVersionByID(ctx, accountID, agent.ID, *agent.ActiveVersionID)
	if err != nil {
		return translate(err)
	}
	live["version"] = BrainLiveStatus{BrainLiveOn, fmt.Sprintf("Versao %d publicada.", version.Version)}
	live["provider"] = s.providerLive(ctx, accountID, agent, version)
	live["debounce"] = BrainLiveStatus{BrainLiveInfo, fmt.Sprintf("Espera %.1f s.", float64(orDefaultInt(version.DebounceMS, defaultAIInboundDebounceMS))/1000)}
	live["history"] = BrainLiveStatus{BrainLiveInfo, fmt.Sprintf("Le as ultimas %d mensagens.", orDefaultInt(version.MaxContextMessages, historyWindow))}
	if version.MaxAITurns > 0 {
		live["turns"] = BrainLiveStatus{BrainLiveOn, fmt.Sprintf("Ate %d respostas da IA por conversa.", version.MaxAITurns)}
	} else {
		live["turns"] = BrainLiveStatus{BrainLiveInfo, "Sem teto de respostas por conversa."}
	}
	live["confidence"] = BrainLiveStatus{BrainLiveInfo, fmt.Sprintf("Confianca minima %.0f%%.", version.MinConfidence*100)}
	live["funnel"] = funnelLive(parseFunnelConfig(version.FunnelConfig))
	live["situations"] = situationsLive(parsePromptSituations(version.PromptSituations))
	live["media"] = mediaLive(version.MediaConfig)
	return s.fillToolsLive(ctx, accountID, agent.ID, live)
}

func (s *BrainService) providerLive(ctx context.Context, accountID string, agent agentRow, version versionRow) BrainLiveStatus {
	if version.Provider == "" || version.Model == "" {
		return BrainLiveStatus{BrainLiveOff, "Modelo nao escolhido na versao."}
	}
	label := version.Provider + " / " + version.Model
	if s.ai == nil {
		return BrainLiveStatus{BrainLiveInfo, label}
	}
	key, err := s.ai.versionAPIKey(ctx, accountID, agent, version)
	if err != nil || strings.TrimSpace(key) == "" {
		return BrainLiveStatus{BrainLiveOff, label + ": sem chave valida."}
	}
	return BrainLiveStatus{BrainLiveOn, label + "."}
}

func (s *BrainService) fillToolsLive(ctx context.Context, accountID, agentID string, live map[string]BrainLiveStatus) error {
	toolIDs, err := s.store.ListEnabledAIToolIDs(ctx, accountID, agentID)
	if err != nil {
		return err
	}
	if len(toolIDs) == 0 {
		live["tools"] = BrainLiveStatus{BrainLiveOff, "Nenhuma ferramenta ligada."}
	} else {
		live["tools"] = BrainLiveStatus{BrainLiveOn, "Ligadas: " + strings.Join(toolIDs, ", ") + "."}
	}
	bindings, err := s.store.ListAIKnowledgeBindings(ctx, accountID, agentID)
	if err != nil {
		return err
	}
	bases := make([]string, 0, len(bindings))
	for _, binding := range bindings {
		if binding.IsEnabled {
			bases = append(bases, binding.BaseName)
		}
	}
	live["knowledge"] = knowledgeLive(containsFold(toolIDs, "knowledge.search"), bases)
	return nil
}

func knowledgeLive(searchEnabled bool, bases []string) BrainLiveStatus {
	switch {
	case searchEnabled && len(bases) > 0:
		return BrainLiveStatus{BrainLiveOn, "Consulta: " + strings.Join(bases, ", ") + "."}
	case len(bases) > 0:
		return BrainLiveStatus{BrainLiveWarn, "Bases vinculadas, mas a ferramenta knowledge.search esta desligada."}
	case searchEnabled:
		return BrainLiveStatus{BrainLiveWarn, "Ferramenta ligada, mas nenhuma base vinculada."}
	default:
		return BrainLiveStatus{BrainLiveOff, "Sem base de conhecimento."}
	}
}

func funnelLive(cfg FunnelConfig) BrainLiveStatus {
	if !cfg.active() {
		return BrainLiveStatus{BrainLiveOff, "Funil desligado."}
	}
	return BrainLiveStatus{BrainLiveOn, fmt.Sprintf("Funil com %d etapas.", len(cfg.Stages))}
}

func situationsLive(cfg PromptSituationsConfig) BrainLiveStatus {
	names := make([]string, 0, len(cfg.Items))
	for _, item := range cfg.Items {
		if item.Enabled {
			names = append(names, firstNonEmpty(item.Name, item.Key))
		}
	}
	if len(names) == 0 {
		return BrainLiveStatus{BrainLiveOff, "Nenhuma situacao: o prompt e o mesmo em todo turno."}
	}
	return BrainLiveStatus{BrainLiveOn, "Ativas: " + strings.Join(names, ", ") + "."}
}

func mediaLive(raw json.RawMessage) BrainLiveStatus {
	var root map[string]json.RawMessage
	_ = json.Unmarshal(raw, &root)
	labels := map[string]string{"audio": "audio", "image": "imagem", "video": "video", "document": "documento"}
	enabled := make([]string, 0, 4)
	for _, section := range []string{"audio", "image", "video", "document"} {
		var cfg struct {
			Enabled  bool   `json:"enabled"`
			Provider string `json:"provider"`
		}
		if json.Unmarshal(root[section], &cfg) == nil && cfg.Enabled {
			enabled = append(enabled, labels[section]+" ("+cfg.Provider+")")
		}
	}
	if len(enabled) == 0 {
		return BrainLiveStatus{BrainLiveOff, "Midia nao e interpretada: a IA ve so a legenda."}
	}
	return BrainLiveStatus{BrainLiveOn, "Interpreta: " + strings.Join(enabled, ", ") + "."}
}

func orDefaultInt(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}
