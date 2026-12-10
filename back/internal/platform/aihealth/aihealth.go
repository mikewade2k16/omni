// Package aihealth mede se cada uso de IA do sistema esta respondendo: "falhas seguidas
// desde a ultima resposta ok", olhando so a ultima hora. O motor de alertas da
// observabilidade le Snapshot a cada rodada (regra ai_down, alvo = fonte).
//
// Duas formas de alimentar uma fonte:
//   - Record/RecordOK/RecordError: contador em memoria, para chamadores sem tabela de
//     runs (chat do Crow Assistant, transcricoes, automation). Reinicio da API zera.
//   - RegisterProbe: consulta agregada na tabela de runs do proprio modulo (finance plus,
//     intelligence runtime). Sobrevive a reinicio.
//
// E um pacote folha (sem dependencias internas), como platform/panics: qualquer modulo
// registra sem criar ciclo com a observabilidade. Nunca guarda prompt, resposta ou erro
// cru: so contagens e horarios.
package aihealth

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

// Window: so falhas da ultima hora contam (falha antiga nao alimenta o alerta).
const Window = time.Hour

// maxErrorsKept limita a memoria por fonte; o limite do painel vai ate 100.
const maxErrorsKept = 200

// Origem do dado de uma fonte.
const (
	OriginMemory   = "memory"
	OriginDatabase = "database"
)

// Fontes conhecidas (alvo do alerta ai_down). O omnichannel tem regra propria
// (omni_ai_down, sobre messaging.ai_runs) e nao entra aqui.
const (
	SourceCalendarChat        = "calendar_chat"        // Crow Assistant / chat do calendario (n8n calendar-chat)
	SourceCalendarTranscribe  = "calendar_transcribe"  // ditado do chat (n8n calendar-transcribe)
	SourceCalendarPlan        = "calendar_plan"        // plano mensal de conteudo (n8n + callback)
	SourceQueueTranscription  = "queue_transcription"  // Whisper das gravacoes de atendimento
	SourceQueueAnalysis       = "queue_analysis"       // resumo/analise do atendimento (n8n)
	SourceAutomationOmniChat  = "automation_omni_chat" // Omni Chat do painel de operacao (n8n omni-chat)
	SourceFinancePlus         = "finance_plus"         // finance.plus_llm_runs
	SourceIntelligenceRuntime = "intelligence_runtime" // intelligence.runtime_runs
)

var labels = map[string]string{
	SourceCalendarChat:        "Crow Assistant (chat)",
	SourceCalendarTranscribe:  "Crow Assistant (transcrição de voz)",
	SourceCalendarPlan:        "Plano de conteúdo do calendário",
	SourceQueueTranscription:  "Transcrição de atendimentos (Whisper)",
	SourceQueueAnalysis:       "Resumo de atendimentos (n8n)",
	SourceAutomationOmniChat:  "Omni Chat da operação",
	SourceFinancePlus:         "Finance Plus",
	SourceIntelligenceRuntime: "Intelligence runtime",
}

// Label e o nome legivel da fonte (a propria chave quando desconhecida).
func Label(source string) string {
	if label, ok := labels[source]; ok {
		return label
	}
	return source
}

// Status e o retrato de uma fonte de IA.
type Status struct {
	Source            string     `json:"source"`
	Origin            string     `json:"origin"`
	ConsecutiveErrors int        `json:"consecutiveErrors"` // falhas na ultima hora desde o ultimo ok
	LastOKAt          *time.Time `json:"lastOkAt"`
	LastErrorAt       *time.Time `json:"lastErrorAt"`
}

// Probe calcula o Status de uma fonte a partir da tabela de runs do modulo. since =
// inicio da janela (now - Window). Erro descarta a rodada de alertas inteira.
type Probe func(ctx context.Context, since time.Time) (Status, error)

type memState struct {
	lastOK    time.Time
	lastError time.Time
	errors    []time.Time // falhas desde o ultimo ok, mais antiga primeiro
}

// Tracker guarda as fontes em memoria e as sondas registradas.
type Tracker struct {
	mu     sync.Mutex
	mem    map[string]*memState
	probes map[string]Probe
}

func NewTracker() *Tracker {
	return &Tracker{mem: map[string]*memState{}, probes: map[string]Probe{}}
}

var std = NewTracker()

// Record registra o resultado de uma chamada de IA da fonte: err nil = resposta ok.
// Cancelamento do chamador (usuario fechou a tela, shutdown) nao conta: nao diz nada
// sobre o provider.
func Record(source string, err error) { std.Record(source, err, time.Now()) }

func RecordOK(source string) { std.Record(source, nil, time.Now()) }

func RecordError(source string) { std.recordFailure(source, time.Now()) }

// RegisterProbe registra (ou troca) a sonda SQL da fonte.
func RegisterProbe(source string, probe Probe) { std.RegisterProbe(source, probe) }

// Snapshot devolve todas as fontes conhecidas, ordenadas por nome.
func Snapshot(ctx context.Context, now time.Time) ([]Status, error) {
	return std.Snapshot(ctx, now)
}

func (t *Tracker) Record(source string, err error, at time.Time) {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		t.recordFailure(source, at)
		return
	}
	source = strings.TrimSpace(source)
	if source == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.state(source)
	state.lastOK = at
	state.errors = state.errors[:0]
}

func (t *Tracker) recordFailure(source string, at time.Time) {
	source = strings.TrimSpace(source)
	if source == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	state := t.state(source)
	state.lastError = at
	state.errors = append(state.errors, at)
	if len(state.errors) > maxErrorsKept {
		state.errors = append(state.errors[:0], state.errors[len(state.errors)-maxErrorsKept:]...)
	}
}

func (t *Tracker) state(source string) *memState {
	state, ok := t.mem[source]
	if !ok {
		state = &memState{}
		t.mem[source] = state
	}
	return state
}

func (t *Tracker) RegisterProbe(source string, probe Probe) {
	source = strings.TrimSpace(source)
	if source == "" || probe == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.probes[source] = probe
}

// Snapshot: fontes em memoria (contando so falhas desde now-Window) e o resultado de cada
// sonda. As sondas rodam fora do lock.
func (t *Tracker) Snapshot(ctx context.Context, now time.Time) ([]Status, error) {
	since := now.Add(-Window)
	t.mu.Lock()
	out := make([]Status, 0, len(t.mem)+len(t.probes))
	for source, state := range t.mem {
		status := Status{Source: source, Origin: OriginMemory}
		if !state.lastOK.IsZero() {
			at := state.lastOK
			status.LastOKAt = &at
		}
		if !state.lastError.IsZero() {
			at := state.lastError
			status.LastErrorAt = &at
		}
		for _, at := range state.errors {
			if !at.Before(since) {
				status.ConsecutiveErrors++
			}
		}
		out = append(out, status)
	}
	probes := make(map[string]Probe, len(t.probes))
	for source, probe := range t.probes {
		probes[source] = probe
	}
	t.mu.Unlock()

	for source, probe := range probes {
		status, err := probe(ctx, since)
		if err != nil {
			return nil, err
		}
		status.Source = source
		status.Origin = OriginDatabase
		out = append(out, status)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return out, nil
}
