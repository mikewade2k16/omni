package omnichannel

// Mapa do cerebro do atendimento. E a descricao, no codigo, do caminho que uma mensagem
// percorre ate a IA responder (ou nao). Cada no aponta para as funcoes que o implementam e
// o teste brain_map_test.go quebra se uma delas sumir ou mudar de nome: mudou o fluxo, o
// mapa precisa mudar junto. O painel (Omnichannel > Cerebro) desenha este grafo e pinta
// cada no com o status real da conta (brain_status.go).

// BrainCodeRef aponta para uma funcao/metodo do pacote: Symbol e "func" ou "Tipo.Metodo".
type BrainCodeRef struct {
	File   string `json:"file"`
	Symbol string `json:"symbol"`
}

// BrainMapLane e uma faixa do fluxograma (etapa do atendimento).
type BrainMapLane struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// BrainMapNode e um passo. Kind: start | step | decision | prompt | tool | outcome.
// Summary e a frase para cliente; Detail e a regra exata do codigo (modo tecnico).
// Live liga o no ao status da conta; Caution registra um comportamento que merece atencao.
type BrainMapNode struct {
	ID      string         `json:"id"`
	Lane    string         `json:"lane"`
	Kind    string         `json:"kind"`
	Title   string         `json:"title"`
	Summary string         `json:"summary"`
	Detail  string         `json:"detail"`
	Code    []BrainCodeRef `json:"code"`
	Live    string         `json:"live,omitempty"`
	Caution string         `json:"caution,omitempty"`
}

// BrainMapEdge liga dois nos. Tone: flow | yes | no | human | parallel.
type BrainMapEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
	Tone  string `json:"tone"`
}

// BrainMap e o grafo completo servido ao painel.
type BrainMap struct {
	Version string         `json:"version"`
	Lanes   []BrainMapLane `json:"lanes"`
	Nodes   []BrainMapNode `json:"nodes"`
	Edges   []BrainMapEdge `json:"edges"`
}

// brainMapVersion muda quando o fluxo muda de forma relevante para quem le o mapa.
const brainMapVersion = "2026-12-12.2"

func ref(file, symbol string) BrainCodeRef { return BrainCodeRef{File: file, Symbol: symbol} }

func flow(from, to string) BrainMapEdge { return BrainMapEdge{From: from, To: to, Tone: "flow"} }

func edge(from, to, label, tone string) BrainMapEdge {
	return BrainMapEdge{From: from, To: to, Label: label, Tone: tone}
}

// BuildBrainMap devolve o grafo. E deterministico e nao depende da conta.
func BuildBrainMap() BrainMap {
	return BrainMap{
		Version: brainMapVersion,
		Lanes:   brainMapLanes(),
		Nodes:   brainMapNodes(),
		Edges:   brainMapEdges(),
	}
}

func brainMapLanes() []BrainMapLane {
	return []BrainMapLane{
		{ID: "entrada", Title: "Chegada", Summary: "A mensagem chega e o sistema decide se a IA pode entrar."},
		{ID: "fila", Title: "Espera", Summary: "A IA espera o cliente terminar de digitar."},
		{ID: "liberacao", Title: "Liberacao", Summary: "Regras de operacao da conta liberam ou seguram a IA."},
		{ID: "porteiros", Title: "Porteiros", Summary: "Bloqueios antes de gastar uma chamada ao modelo."},
		{ID: "contexto", Title: "O que a IA le", Summary: "Conversa, memoria do contato, negocio e funil."},
		{ID: "prompt", Title: "Prompt", Summary: "Como as instrucoes sao montadas a cada turno."},
		{ID: "execucao", Title: "Execucao", Summary: "Modelo, base de conhecimento e ferramentas."},
		{ID: "decisao", Title: "Decisao", Summary: "Responder, transferir, encerrar ou deixar rascunho."},
		{ID: "midia", Title: "Midia", Summary: "Audio, imagem e documento sao interpretados em paralelo."},
		{ID: "resultado", Title: "Resultados", Summary: "Onde cada caminho termina quando a IA nao responde sozinha."},
	}
}

func brainMapEdges() []BrainMapEdge {
	return []BrainMapEdge{
		flow("inbound", "from_me"),
		edge("from_me", "human_active", "sim: atendente respondeu pelo aparelho", "human"),
		edge("from_me", "group", "nao", "no"),
		edge("group", "routing", "sim: grupo nunca vai para a IA", "human"),
		edge("group", "agent_active", "nao", "no"),
		flow("agent_active", "conversation_state"),
		edge("conversation_state", "routing", "sem agente", "human"),
		edge("conversation_state", "inbound_state", "com agente", "yes"),
		edge("inbound_state", "routing", "em roteamento", "human"),
		edge("inbound_state", "stop", "com humano / na fila", "human"),
		edge("inbound_state", "debounce", "com a IA", "yes"),
		flow("debounce", "superseded"),
		edge("superseded", "stop", "sim: o turno novo assume", "no"),
		edge("superseded", "rollout", "nao", "yes"),
		edge("rollout", "human_fallback", "desligado / observar / pausado", "human"),
		edge("rollout", "agent_same", "sombra / assistido / ativo", "yes"),
		edge("agent_same", "human_fallback", "mudou", "human"),
		edge("agent_same", "gate_contact", "igual", "yes"),
		edge("gate_contact", "handoff", "bloqueado", "human"),
		edge("gate_contact", "gate_state", "liberado", "yes"),
		edge("gate_state", "stop", "humano assumiu", "human"),
		edge("gate_state", "gate_provider", "IA ativa", "yes"),
		edge("gate_provider", "handoff", "sem chave", "human"),
		edge("gate_provider", "gate_monthly", "ok", "yes"),
		edge("gate_monthly", "handoff", "estourou", "human"),
		edge("gate_monthly", "gate_turns", "ok", "yes"),
		edge("gate_turns", "handoff", "atingiu", "human"),
		edge("gate_turns", "history", "ok", "yes"),
		flow("history", "contact_memory"),
		flow("contact_memory", "business"),
		flow("business", "catalog"),
		flow("catalog", "funnel_state"),
		flow("funnel_state", "layers"),
		flow("layers", "funnel_prompt"),
		flow("funnel_prompt", "situations"),
		flow("situations", "force_reply"),
		flow("force_reply", "tools_available"),
		edge("tools_available", "model_call", "nao", "no"),
		edge("tools_available", "tool_loop", "sim", "yes"),
		edge("tool_loop", "rag", "knowledge.search", "flow"),
		edge("tool_loop", "tool_approval", "escrita", "flow"),
		edge("tool_loop", "model_call", "resposta final", "yes"),
		edge("rag", "tool_loop", "trechos encontrados", "flow"),
		edge("tool_approval", "tool_loop", "aprovado ou pendente", "flow"),
		flow("model_call", "validate"),
		edge("validate", "handoff", "invalido 2x / erro", "human"),
		edge("validate", "save_run", "valido", "yes"),
		flow("save_run", "confidence"),
		edge("confidence", "handoff", "abaixo do minimo", "human"),
		edge("confidence", "auto_send", "ok", "yes"),
		edge("auto_send", "draft", "modo assistido", "flow"),
		edge("auto_send", "stop", "modo sombra", "no"),
		edge("auto_send", "needs_human", "modo ativo", "yes"),
		edge("needs_human", "handoff", "sim", "human"),
		edge("needs_human", "close_requested", "nao", "no"),
		edge("close_requested", "auto_close", "sim", "yes"),
		edge("close_requested", "has_reply", "nao", "no"),
		edge("has_reply", "moderated", "sim", "yes"),
		edge("has_reply", "routing", "nao: encaminha", "human"),
		edge("auto_close", "handoff", "regra bloqueou", "human"),
		edge("moderated", "draft", "comentario moderado", "flow"),
		edge("moderated", "send_reply", "nao", "yes"),
		flow("media_fetch", "media_policy"),
		edge("media_policy", "media_analyze", "ligado para o tipo", "yes"),
		edge("media_policy", "history", "desligado: so a legenda", "no"),
		edge("media_analyze", "history", "entra no historico", "parallel"),
	}
}
