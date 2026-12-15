package omnichannel

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/llm"
)

// Motor do cerebro: a IA E O CEREBRO (refeito em 2026-12-15, pedido do usuario).
//   IA entende + consulta (catalogo, destaques, equipe; ate 2 rodadas) -> IA decide e
//   escreve -> codigo confere a decisao contra as regras duras do livro (playbook_guard.go):
//   violacao volta para a IA com o motivo (ate 2 vezes) -> codigo atualiza ficha, nota e
//   temperatura. Nada aqui grava ou envia: quem chama (simulador ou dispatch) decide.

// playbookEngine recebe a chamada ao modelo por funcao para os testes nao usarem rede.
type playbookEngine struct {
	complete func(ctx context.Context, req llm.Request) (llm.Response, error)
}

type playbookRunInput struct {
	Cfg       PlaybookConfig
	Version   versionRow
	APIKey    string
	AccountID string
	History   []SimMessage
	Lead      PlaybookLead
	Catalog   CatalogSearcher // nil = agente sem catalogo
	Store     CatalogStore    // perfil da loja do catalogo (vazio = sem perfil)
	HasPhone  bool            // o contato ja tem telefone (WhatsApp); sem ele a IA pede
	// Silence > 0: turno de retomada (a pessoa ficou esse tanto de segundos sem responder).
	Silence int
	// Media lista fotos e fichas dos itens consultados (nil = loja sem anexos).
	Media func(ctx context.Context, itemIDs []string) ([]CatalogMediaRef, error)
	// Team lista quem atende este numero (nil = desconhecido, ex.: simulador do painel).
	Team func(ctx context.Context) ([]string, error)
}

// PlaybookTrace e o caminho do turno, passo a passo, para o painel mostrar.
type PlaybookTrace struct {
	Understanding string            `json:"understanding"`
	Reading       PlaybookReading   `json:"reading"`
	Tools         []string          `json:"tools"`
	CatalogQuery  string            `json:"catalogQuery"`
	CatalogFound  []CatalogItem     `json:"catalogFound"`
	CatalogError  string            `json:"catalogError,omitempty"`
	Signals       map[string]string `json:"signals"`
	Decision      PlaybookDecision  `json:"decision"`
	Level         int               `json:"level"`
	Model         string            `json:"model"`
	Problems      []string          `json:"problems"`
	Rewritten     bool              `json:"rewritten"`
}

// PlaybookDecision e a decisao final do turno (tomada pela IA, conferida pelo codigo).
type PlaybookDecision struct {
	Rule      string        `json:"rule"`
	Action    string        `json:"action"`
	Items     []CatalogItem `json:"items"`
	NextState string        `json:"nextState"`
	Sector    string        `json:"sector,omitempty"`
	Person    string        `json:"person,omitempty"`
	Reason    string        `json:"reason"`
	// Attachments sao as fotos/fichas que vao junto (ja sem as repetidas).
	Attachments []CatalogMediaRef `json:"attachments,omitempty"`
}

// Status do texto final: ready = decisao dentro das regras; draft = a IA nao conseguiu
// decidir dentro das regras (o dispatch nao envia nada e nao passa para humano).
const (
	playbookReplyReady = "ready"
	playbookReplyDraft = "draft"
	playbookToolRounds = 2
	playbookFixRounds  = 2
	playbookDecidedBy  = "ia"
)

type playbookRunResult struct {
	Reply   string   // as mensagens juntas (resumo, moderacao, aviso de handoff)
	Replies []string // as mensagens, na ordem de envio
	// Attachments: fotos/fichas a mandar depois das mensagens.
	Attachments []CatalogMediaRef
	Status      string
	Lead        PlaybookLead
	Trace       PlaybookTrace
	Usage       llm.Usage
	LatencyMs   int
}

var errPlaybookReading = errors.New("decisao invalida")

// brainTurn guarda o que o turno ja consultou (as consultas valem entre as tentativas).
type brainTurn struct {
	media    map[string][]CatalogMediaRef // por item consultado
	consult  map[string]CatalogItem
	results  []string
	team     []string
	teamSeen bool
}

func (e playbookEngine) Run(ctx context.Context, in playbookRunInput) (playbookRunResult, error) {
	res := playbookRunResult{Lead: in.Lead}
	trace := &res.Trace
	trace.Model = in.Version.Model
	trace.Tools, trace.Problems, trace.CatalogFound = []string{}, []string{}, []CatalogItem{}
	turn := &brainTurn{consult: map[string]CatalogItem{}, media: map[string][]CatalogMediaRef{}}
	req := llm.Request{
		Provider: in.Version.Provider, Model: in.Version.Model, Temperature: in.Version.Temperature,
		SystemPrompt: buildPlaybookBrainPrompt(in, in.Lead), Schema: playbookBrainSchema(),
		APIKey: in.APIKey, AccountID: in.AccountID, MaxOutputTokens: 1200,
	}
	var feedback []string
	toolRounds, fixRounds := 0, 0
	for {
		req.UserPrompt = playbookBrainUserPrompt(in.History, turn.results, feedback, in.Silence)
		call, err := e.callBrain(ctx, req, &res)
		if err != nil {
			return res, err
		}
		if len(call.Consultas) > 0 && toolRounds < playbookToolRounds {
			toolRounds++
			e.runTools(ctx, in, call.Consultas, turn, trace)
			feedback = nil
			continue
		}
		if call.Acao == "" {
			if fixRounds >= playbookFixRounds {
				return res, errors.Join(errPlaybookReading, errors.New("sem decisao"))
			}
			fixRounds++
			feedback = []string{"devolva a decisao agora, sem novas consultas"}
			continue
		}
		lead := applyReadingToLead(in.Lead, call.Leitura)
		problems := checkBrainDecision(playbookGuardInput{Cfg: in.Cfg, Call: call, Lead: lead, History: in.History, Silence: in.Silence > 0,
			Media: turn.media, Consult: turn.consult, Team: turn.team, TeamSeen: turn.teamSeen, HasPhone: in.HasPhone})
		trace.Problems = append(trace.Problems, problems...)
		if len(problems) > 0 && fixRounds < playbookFixRounds {
			fixRounds++
			trace.Rewritten = true
			feedback = problems
			continue
		}
		e.finish(in, call, lead, turn, problems, &res)
		return res, nil
	}
}

func (e playbookEngine) callBrain(ctx context.Context, req llm.Request, res *playbookRunResult) (playbookBrainCall, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := e.complete(ctx, req)
		res.Usage = addUsage(res.Usage, resp.Usage)
		res.LatencyMs += resp.LatencyMs
		if err != nil {
			if !errors.Is(err, llm.ErrSchemaViolation) {
				return playbookBrainCall{}, err
			}
			lastErr = err
			continue
		}
		call, err := parseBrainCall(resp.JSON)
		if err == nil {
			return call, nil
		}
		lastErr = err
	}
	return playbookBrainCall{}, errors.Join(errPlaybookReading, lastErr)
}

// runTools executa as consultas pedidas. Erro de fonte vira texto para a IA (nao derruba).
func (e playbookEngine) runTools(ctx context.Context, in playbookRunInput, calls []playbookToolCall, turn *brainTurn, trace *PlaybookTrace) {
	for _, call := range calls {
		text := truncateRunes(strings.TrimSpace(call.Texto), catalogSearchMaxLen)
		var result string
		switch call.Ferramenta {
		case toolSearchCatalog, toolHighlights:
			if in.Catalog == nil {
				result = call.Ferramenta + ": esta loja nao tem catalogo ligado; nao cite produto nem preco."
				break
			}
			var items []CatalogItem
			var err error
			if call.Ferramenta == toolHighlights {
				items, err = highlightItems(ctx, in.Catalog, in.Store, in.Cfg.ProductPriority, in.Cfg.MaxOptions+2)
			} else {
				items, err = in.Catalog.Search(ctx, text, min(20, in.Cfg.MaxOptions+5))
				trace.CatalogQuery = strings.TrimSpace(strings.Join([]string{trace.CatalogQuery, text}, " | "))
				trace.CatalogQuery = strings.TrimPrefix(trace.CatalogQuery, "| ")
			}
			if err != nil {
				trace.CatalogError = err.Error()
				result = call.Ferramenta + ": a consulta falhou agora; nao cite produto nem preco."
				break
			}
			for _, item := range items {
				if _, seen := turn.consult[item.ID]; !seen {
					trace.CatalogFound = append(trace.CatalogFound, item)
				}
				turn.consult[item.ID] = item
			}
			result = catalogToolText(call.Ferramenta+" \""+text+"\"", items)
			if extra := e.loadMedia(ctx, in, items, turn); extra != "" {
				result += "\n" + extra
			}
		case toolTeam:
			if in.Team != nil {
				team, err := in.Team(ctx)
				if err == nil {
					turn.team, turn.teamSeen = team, true
				}
			}
			result = teamToolText(text, turn.team)
		default:
			result = fmt.Sprintf("%s: ferramenta desconhecida", call.Ferramenta)
		}
		turn.results = append(turn.results, result)
		trace.Tools = append(trace.Tools, truncateRunes(strings.ReplaceAll(result, "\n", " / "), 300))
	}
}

// finish aplica a decisao: texto (ou o pronto do nivel 0), ficha, nota e estado.
// Com violacao que sobrou depois das tentativas: valor fora do catalogo sai da frase;
// qualquer outra deixa o turno como rascunho (o dispatch nao envia e nao passa adiante).
func (e playbookEngine) finish(in playbookRunInput, call playbookBrainCall, lead PlaybookLead, turn *brainTurn, problems []string, res *playbookRunResult) {
	cfg := in.Cfg
	action := cfg.Actions[call.Acao]
	msgs := call.Mensagens
	if call.Acao == actWait {
		msgs = nil
	}
	if action.Level == 0 && strings.TrimSpace(action.Template) != "" {
		msgs = []string{renderPlaybookTemplate(action.Template, lead)}
	}
	status := playbookReplyReady
	if len(problems) > 0 {
		cleaned := cleanMessages(msgs, turn.consult, allowedDiscount(cfg), cfg, in.Silence > 0)
		// Anexo errado nao segura a resposta: ele so nao vai (resolveAttachments confere de novo).
		recheck := checkBrainDecision(playbookGuardInput{Cfg: cfg, Call: withoutAttachments(withMessages(call, cleaned)), History: in.History, SkipSoft: true, Silence: in.Silence > 0,
			Lead: lead, Consult: turn.consult, Team: turn.team, TeamSeen: turn.teamSeen, HasPhone: in.HasPhone})
		if len(recheck) == 0 {
			msgs = cleaned
		} else {
			status = playbookReplyDraft
		}
	}
	// Garantia final do livro: uso do nome e tamanho (a guarda ja pediu para a IA; aqui e certeza).
	if action.Level != 0 {
		maxMsgs, maxChars := messageLimits(cfg, in.Silence > 0)
		msgs = enforceLength(applyNameUse(msgs, cfg, lead.Facts.Name, in.History), maxMsgs, maxChars)
	}
	items := []CatalogItem{}
	for _, id := range call.Itens {
		if item, ok := turn.consult[id]; ok {
			items = append(items, item)
		}
	}
	res.Trace.Understanding = call.Entendimento
	res.Trace.Reading = call.Leitura
	res.Trace.Level = action.Level
	res.Trace.Signals = playbookSignalValues(lead, cheapestAvailable(res.Trace.CatalogFound))
	lead.Score, lead.ScoreReasons = scoreLead(cfg, res.Trace.Signals)
	lead.Temperature = temperatureFor(cfg, lead.Score, lead.Facts)
	state := nextLeadState(call, lead.State)
	res.Trace.Decision = PlaybookDecision{Rule: playbookDecidedBy, Action: call.Acao, Items: items, NextState: state,
		Sector: call.Setor, Person: call.Pessoa, Reason: call.Motivo}
	lead.State, lead.LastAction, lead.LastRule = state, call.Acao, playbookDecidedBy
	lead.Offered = appendOffered(lead.Offered, items)
	res.Lead = lead
	attachments := []CatalogMediaRef{}
	if status == playbookReplyReady && len(msgs) > 0 && len(attachProblems(call.Anexos, turn.media, maxAttachments(cfg))) == 0 {
		attachments = resolveAttachments(autoPhotoCalls(cfg, call, turn.media, lead.SentMedia), turn.media, lead.SentMedia, maxAttachments(cfg))
	}
	res.Trace.Decision.Attachments = attachments
	res.Attachments = attachments
	res.Lead.SentMedia = appendSentMedia(res.Lead.SentMedia, attachments)
	res.Replies = msgs
	res.Reply = strings.Join(msgs, "\n")
	res.Status = status
}

// loadMedia busca fotos/fichas dos itens consultados. Falha nao derruba o turno: sem anexos.
func (e playbookEngine) loadMedia(ctx context.Context, in playbookRunInput, items []CatalogItem, turn *brainTurn) string {
	if in.Media == nil || len(items) == 0 {
		return ""
	}
	ids := []string{}
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	refs, err := in.Media(ctx, ids)
	if err != nil {
		return ""
	}
	for _, ref := range refs {
		if !containsMediaID(turn.media[ref.ItemID], ref.ID) {
			turn.media[ref.ItemID] = append(turn.media[ref.ItemID], ref)
		}
	}
	return mediaToolText(refs)
}

func containsMediaID(refs []CatalogMediaRef, id string) bool {
	for _, ref := range refs {
		if ref.ID == id {
			return true
		}
	}
	return false
}

func withoutAttachments(call playbookBrainCall) playbookBrainCall {
	call.Anexos = nil
	return call
}

func withMessages(call playbookBrainCall, msgs []string) playbookBrainCall {
	call.Mensagens = msgs
	call.Resposta = strings.Join(msgs, "\n")
	return call
}

// cleanMessages e o ultimo recurso: tira as frases com valor fora do catalogo e limpa o estilo.
func cleanMessages(msgs []string, consult map[string]CatalogItem, discount float64, cfg PlaybookConfig, silence bool) []string {
	out := []string{}
	for _, msg := range msgs {
		if msg = stripUncheckedPrices(msg, consult, discount); msg != "" {
			out = append(out, msg)
		}
	}
	maxMsgs, maxChars := messageLimits(cfg, silence)
	return sanitizeStyle(out, maxMsgs, maxChars)
}

// nextLeadState: o estado que a IA indicou, se for valido; alguns movimentos fixam o estado.
func nextLeadState(call playbookBrainCall, current string) string {
	switch call.Acao {
	case actHandoff:
		return leadWithSeller
	case actOptOut:
		return leadDoNotReach
	case actRouteSector:
		return leadNonSales
	}
	valid := []string{leadQualifying, leadPresenting, leadProposal, leadAwaitingPay, leadNurturing, leadCurious, leadNonSales}
	if containsString(valid, call.Estado) {
		return call.Estado
	}
	return stateAfter(current)
}

// applyReadingToLead e o passo 5: completa a ficha e conta tentativas (nao gostou/objecao).
func applyReadingToLead(lead PlaybookLead, r PlaybookReading) PlaybookLead {
	facts := r.Facts
	if r.Intent == "preco" {
		facts.AskedPrice = true
	}
	if r.Intent == "comprar" {
		facts.WantsToBuyNow = true
	}
	lead.Facts = mergeFacts(lead.Facts, facts)
	if r.ProductQuery != "" {
		lead.KnowsProduct = true // disse o produto ou o tipo que procura
		lead.LastQuery = r.ProductQuery
	}
	if r.BuyerType != "" {
		lead.BuyerType = r.BuyerType // o mais recente vale: a pessoa pode mudar no meio
	}
	if isRejection(r) {
		lead.Attempts++
	}
	return lead
}

func cheapestAvailable(items []CatalogItem) float64 {
	cheapest := 0.0
	for _, item := range items {
		if item.available() && item.Price > 0 && (cheapest == 0 || item.Price < cheapest) {
			cheapest = item.Price
		}
	}
	return cheapest
}

func appendOffered(offered []string, items []CatalogItem) []string {
	out := append([]string{}, offered...)
	for _, item := range items {
		if !containsString(out, item.ID) {
			out = append(out, item.ID)
		}
	}
	if len(out) > 30 {
		out = out[len(out)-30:]
	}
	return out
}
