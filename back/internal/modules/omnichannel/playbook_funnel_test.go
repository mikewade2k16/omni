package omnichannel

import (
	"encoding/json"
	"os"
	"testing"
)

// Funil padrao do atendente-vendedor: as etapas usam as MESMAS chaves dos estados da ficha
// do cerebro hibrido, entao o card anda sozinho quando a ficha muda de estado (ver
// playbookFunnelProposal). Os campos sao os dados da ficha em texto. "Venda fechada" so e
// marcada por uma pessoa (a IA leva ate aguardando pagamento). O administrador pode editar
// tudo no painel; este e so o ponto de partida.

func playbookSellerFunnel() FunnelConfig {
	open := func(key, name, color, goal string, extract ...FunnelField) FunnelStage {
		if extract == nil {
			extract = []FunnelField{}
		}
		return FunnelStage{Key: key, Name: name, Kind: FunnelStageOpen, Color: color, Goal: goal, Extract: extract}
	}
	field := func(key, label, description string) FunnelField {
		return FunnelField{Key: key, Label: label, Description: description}
	}
	return FunnelConfig{
		Enabled: true,
		Stages: []FunnelStage{
			open(leadQualifying, "Em qualificação", "sky", "Entender o que o cliente procura.",
				field("nome", "Nome", "Como o cliente se chama"),
				field("telefone", "Telefone", "WhatsApp do cliente, quando o contato chegou sem numero"),
				field("cidade", "Cidade", "Onde o cliente está"),
				field("necessidade", "Necessidade", "Para que o cliente quer o produto"),
				field("origem", "Origem", "Como o cliente chegou"),
				field("orcamento", "Orçamento", "Quanto o cliente pode gastar"),
				field("prazo", "Prazo", "Para quando o cliente precisa"),
				field("tipo_cliente", "Jeito de comprar", "decidido, pesquisador de preço, inseguro, com pressa ou curioso"),
				field("temperatura", "Temperatura", "curioso, frio, morno ou quente (calculada pelo sistema)"),
				field("nota", "Nota", "Nota de 0 a 100 calculada pelo sistema")),
			open(leadPresenting, "Em apresentação", "blue", "Mostrar o produto certo.",
				field("produto_interesse", "Produto de interesse", "O que o cliente pediu por último")),
			open(leadProposal, "Proposta", "violet", "Cliente gostou; levar ao fechamento."),
			open(leadAwaitingPay, "Aguardando pagamento", "orange", "Pedido confirmado; falta pagar."),
			open(leadWithSeller, "Com vendedor", "yellow", "Uma pessoa assumiu o atendimento."),
			open(leadNurturing, "Em nutrição", "teal", "Sem o produto agora; voltar a falar depois."),
			open(leadCurious, "Curioso", "gray", "Só olhando; responder sem pressionar."),
			{Key: "venda_fechada", Name: "Venda fechada", Kind: FunnelStageWon, Color: "green", Extract: []FunnelField{}},
			{Key: leadDoNotReach, Name: "Não contatar", Kind: FunnelStageLost, Color: "red", Extract: []FunnelField{}},
			{Key: leadNonSales, Name: "Não comercial", Kind: FunnelStageLost, Color: "gray", Extract: []FunnelField{}},
		},
		Objections: []FunnelObjection{},
	}
}

func TestPlaybookSellerFunnelIsValid(t *testing.T) {
	raw, err := json.Marshal(playbookSellerFunnel())
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := normalizeFunnelConfig(raw)
	if err != nil {
		t.Fatalf("funil do vendedor invalido: %v", err)
	}
	if out := os.Getenv("PLAYBOOK_FUNNEL_OUT"); out != "" {
		if err := os.WriteFile(out, normalized, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPlaybookTriageOutputMapsDecision(t *testing.T) {
	funnel := parseFunnelConfig(mustJSON(t, playbookSellerFunnel()))
	base := playbookRunResult{Reply: "Temos a Classic 350.", Status: playbookReplyReady,
		Lead: PlaybookLead{State: leadPresenting, Score: 55, Temperature: tempWarm, LastQuery: "classic 350",
			Facts: PlaybookFacts{Name: "Rafael", BudgetMax: 25000}}}
	base.Trace.Decision = PlaybookDecision{Action: actPresent, Reason: "pediu um produto"}

	out := playbookTriageOutput(base, funnel)
	if out.NeedsHuman || out.ReplyDraft == "" || out.Confidence != 1 {
		t.Fatalf("texto pronto deve ser enviado: %+v", out)
	}
	if out.Funnel == nil || out.Funnel.StageKey != leadPresenting {
		t.Fatalf("etapa deve seguir o estado da ficha: %+v", out.Funnel)
	}
	if out.Funnel.Fields["nome"].Value != "Rafael" || out.Funnel.Fields["orcamento"].Value == "" ||
		out.Funnel.Fields["produto_interesse"].Value != "classic 350" {
		t.Fatalf("campos da ficha no card: %+v", out.Funnel.Fields)
	}

	handoff := base
	handoff.Trace.Decision.Action = actHandoff
	handoff.Trace.Reading.Intent = "humano"
	handoff.Lead.State = leadWithSeller
	out = playbookTriageOutput(handoff, funnel)
	if !out.NeedsHuman || !out.HumanRequested || out.ReplyDraft == "" || out.Funnel.StageKey != leadWithSeller {
		t.Fatalf("passar_vendedor vira handoff com aviso: %+v", out)
	}

	draft := base
	draft.Status = playbookReplyDraft
	out = playbookTriageOutput(draft, funnel)
	if out.NeedsHuman || out.ReplyDraft != "" {
		t.Fatalf("rascunho nunca e enviado nem vira fila humana: %+v", out)
	}

	newLead := base
	newLead.Lead.State = leadNew
	if out = playbookTriageOutput(newLead, funnel); out.Funnel.StageKey != "" {
		t.Fatalf("estado sem etapa nao move o card: %+v", out.Funnel)
	}
	if out = playbookTriageOutput(base, FunnelConfig{}); out.Funnel != nil {
		t.Fatalf("sem funil, sem proposta: %+v", out.Funnel)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
