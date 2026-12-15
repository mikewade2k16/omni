package omnichannel

// Valores iniciais do livro de regras: o fluxograma comercial aprovado em 2026-12-14
// (artefato "Jornada comercial da IA"), traduzido em configuracao. Sao o ponto de partida
// de cada agente novo; o que vale e o que esta salvo na versao.

// Sinais que a leitura (passo 4) e o cerebro produzem. A tabela de pontos so pode usar
// estes nomes; os valores sao texto ("true"/"false" ou o valor do enum).
var playbookSignals = []string{
	"knows_product", "deadline", "budget_fit", "decides_alone", "asked_price",
	"just_browsing", "returning_or_referral", "wants_to_buy_now",
}

func playbookSignalKnown(signal string) bool { return containsString(playbookSignals, signal) }

func defaultPlaybook() PlaybookConfig {
	return PlaybookConfig{
		Enabled:          false,
		Priorities:       append([]string(nil), playbookRules...),
		Qualify:          append([]string(nil), playbookQualifyFields...),
		MaxAttempts:      3,
		MinConfidence:    0.55,
		MaxOptions:       3,
		MaxReplyChars:    600,
		SellerSLAMinutes: 10,
		Scoring: PlaybookScoring{
			Rules: []PlaybookScoreRule{
				{Signal: "knows_product", Equals: "true", Points: 20, Label: "Sabe o produto ou o tipo que quer"},
				{Signal: "budget_fit", Equals: "true", Points: 20, Label: "Orcamento compativel"},
				{Signal: "budget_fit", Equals: "below", Points: -20, Label: "Orcamento bem abaixo do que atende"},
				{Signal: "decides_alone", Equals: "true", Points: 10, Label: "Decide sozinho"},
				{Signal: "returning_or_referral", Equals: "true", Points: 10, Label: "Ja e cliente ou veio por indicacao"},
				{Signal: "deadline", Equals: "hoje", Points: 25, Label: "Precisa hoje"},
				{Signal: "deadline", Equals: "7_dias", Points: 25, Label: "Precisa em ate 7 dias"},
				{Signal: "deadline", Equals: "30_dias", Points: 10, Label: "Precisa em ate 30 dias"},
				{Signal: "asked_price", Equals: "true", Points: 15, Label: "Pediu preco, frete, prazo ou pagamento"},
				{Signal: "wants_to_buy_now", Equals: "true", Points: 20, Label: "Disse que quer comprar"},
				{Signal: "just_browsing", Equals: "true", Points: -15, Label: "So olhando, sem prazo"},
			},
			Bands: PlaybookBands{Cold: 15, Warm: 40, Hot: 70},
		},
		Discount: PlaybookDiscount{Allowed: false, MaxPercent: 0},
		// Decisao do usuario (2026-12-15): o atendimento fecha a venda sozinho; humano so quando
		// o cliente pede, as tentativas acabam ou o pedido passa do limite (0 = sem limite).
		Closing: PlaybookClosing{AICanClose: true, MaxOrderValue: 0},
		Actions: defaultPlaybookActions(),
		// Decisao do usuario (2026-12-15): pedir uma pessoa nao basta; com 30 mil contatos a
		// automacao perderia o sentido. Passa com nome e motivo (e telefone, se faltar).
		ProductPriority:  []string{"destaque", "estoque", "menor_preco"},
		Handoff:          PlaybookHandoff{RequireFacts: []string{"name", "need"}, OnComplaint: true, AfterAttempts: true},
		Sectors:          []string{},
		Personality:      personalityDefault,
		PriceApproach:    priceValueFirst,
		Silence:          PlaybookSilence{Enabled: false, Seconds: 90, MaxNudges: 1},
		Length:           PlaybookLength{MaxMessages: lengthDefaultMessages, MaxChars: lengthDefaultChars},
		NameUse:          nameUseRare,
		PhotoMode:        photoModeAuto,
		MediaWaitSeconds: 20,
		Behaviors: []string{
			"Mensagens curtas, uma pergunta por vez.",
			"Fale como a marca, no tom do cliente, sem exagerar no nome da pessoa.",
			"Nunca invente preco, estoque, prazo ou desconto: use so os dados fornecidos.",
			"Quando nao souber, diga que vai confirmar ou ofereca um vendedor.",
			"Alternativa e apresentada como alternativa, com honestidade.",
			"Nao insista depois de um nao.",
			"Responda primeiro o que a pessoa perguntou; pergunte depois.",
			"Nunca peca documento, senha ou dados de cartao.",
		},
		Followups: []PlaybookFollowup{
			{Reason: "produto_em_falta", AfterDays: 0, Message: "Avisar quando o produto chegar."},
			{Reason: "vou_pensar", AfterDays: 3, Message: "Retomar a duvida que ficou."},
			{Reason: "preco", AfterDays: 30, Message: "Condicao nova ou opcao mais em conta."},
			{Reason: "sem_resposta", AfterDays: 1, Message: "Um lembrete curto, sem cobranca."},
			{Reason: "frio", AfterDays: 120, Message: "Novidade ligada ao interesse."},
		},
	}
}

func defaultPlaybookActions() map[string]PlaybookActionConfig {
	return map[string]PlaybookActionConfig{
		actHandoff:        {Level: 1, Instruction: "Avise com cordialidade que um vendedor vai continuar o atendimento e em quanto tempo. Nao faca perguntas."},
		actOptOut:         {Level: 0, Template: "Combinado, nao vamos mais te enviar mensagens. Se precisar, e so chamar por aqui."},
		actRouteSector:    {Level: 1, Instruction: "Explique que o assunto e com outro setor e que a conversa sera encaminhada. Seja breve."},
		actClarify:        {Level: 1, Instruction: "Faca uma pergunta curta para confirmar o que a pessoa quis dizer."},
		actDiscountOffer:  {Level: 2, Instruction: "Ofereca a menor condicao permitida que resolva, sem passar do limite informado. Nunca comece pelo maximo."},
		actDiscountRefuse: {Level: 1, Instruction: "Explique com gentileza que este produto nao tem desconto e mostre uma opcao mais em conta, se houver."},
		actObjection:      {Level: 2, Instruction: "Quebre a objecao: entenda o motivo real, responda com fatos dos dados fornecidos (valor, garantia, condicoes, comparacao honesta) e, se fizer sentido, uma pergunta que leve ao fechamento. Sem pressao."},
		actAskNext:        {Level: 1, Instruction: "Faca a proxima pergunta de qualificacao indicada, de forma natural, uma so."},
		actOfferSeller:    {Level: 1, Instruction: "Pergunte, sem empurrar, se a pessoa quer ajuda de um vendedor para achar a opcao certa."},
		actClose:          {Level: 1, Instruction: "Feche a venda: confirme produto, variacao, quantidade e entrega, e pergunte a forma de pagamento entre as que a loja aceita. Nao invente link nem dados de pagamento."},
		actPresent:        {Level: 1, Instruction: "Apresente o produto encontrado pelo beneficio ligado ao que a pessoa disse que precisa; o preco segue a regra de quando falar de preco."},
		actSimilar:        {Level: 1, Instruction: "Diga com honestidade que nao ha o produto pedido e apresente os mais parecidos dos dados fornecidos."},
		actSaveInterest:   {Level: 1, Instruction: "Diga que nao ha o produto agora e pergunte se pode avisar quando chegar."},
		actDiscover:       {Level: 1, Instruction: "Ajude a pessoa a descobrir o que precisa com uma pergunta sobre uso, gosto ou ocasiao."},
		actSuggest:        {Level: 1, Instruction: "Sugira as opcoes fornecidas, da mais indicada para a menos, explicando em uma linha cada."},
		actCurious:        {Level: 1, Instruction: "Responda a duvida com simpatia, sem perguntar orcamento e sem oferecer vendedor."},
		actShowOther:      {Level: 1, Instruction: "Pergunte o que nao agradou ou apresente outra opcao dos dados fornecidos."},
		actAnswer:         {Level: 1, Instruction: "Responda a duvida usando so as informacoes da loja fornecidas; se nao estiverem la, diga que vai confirmar."},
		actWait:           {Level: 1, Instruction: "So na retomada depois do silencio: nao mande nada agora e espere a pessoa."},
	}
}
