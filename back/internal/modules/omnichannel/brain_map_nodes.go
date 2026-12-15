package omnichannel

// Nos do mapa do cerebro. O texto Summary e para apresentar a cliente; Detail descreve a
// regra exata do codigo. Ao mudar uma regra, atualizar o no correspondente aqui.

func brainMapNodes() []BrainMapNode {
	nodes := make([]BrainMapNode, 0, 64)
	nodes = append(nodes, brainEntryNodes()...)
	nodes = append(nodes, brainQueueNodes()...)
	nodes = append(nodes, brainGateNodes()...)
	nodes = append(nodes, brainContextNodes()...)
	nodes = append(nodes, brainPromptNodes()...)
	nodes = append(nodes, brainExecutionNodes()...)
	nodes = append(nodes, brainDecisionNodes()...)
	nodes = append(nodes, brainMediaNodes()...)
	nodes = append(nodes, brainOutcomeNodes()...)
	return nodes
}

func brainEntryNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "inbound", Lane: "entrada", Kind: "start", Title: "Mensagem chega",
			Summary: "O cliente manda mensagem pelo WhatsApp ou Instagram. Cliente novo e cadastrado na hora e atendido normalmente.",
			Detail:  "Contato desconhecido vira cadastro (contato + identidade) na mesma gravacao da mensagem; eventos repetidos sao descartados.",
			Code:    []BrainCodeRef{ref("service_inbound.go", "InboundService.Ingest"), ref("service_inbound.go", "InboundService.ingestOne")}},
		{ID: "from_me", Lane: "entrada", Kind: "decision", Title: "Enviada pela empresa?",
			Summary: "Se alguem respondeu pelo celular, a conversa passa para atendimento humano.",
			Detail:  "fromMe vira evento msg.outbound_human: a IA nao e acionada.",
			Code:    []BrainCodeRef{ref("service_inbound.go", "InboundService.ingestOne")}},
		{ID: "group", Lane: "entrada", Kind: "decision", Title: "E grupo?",
			Summary: "Grupos nunca sao respondidos pela IA.",
			Detail:  "Regra deterministica antes de qualquer provider, prompt ou ferramenta.",
			Code:    []BrainCodeRef{ref("store_ai_eligibility.go", "isWhatsAppGroupExternalID")}},
		{ID: "agent_active", Lane: "entrada", Kind: "step", Title: "Numero tem agente de IA?",
			Summary: "O numero precisa estar ligado a um agente de IA ativo.",
			Detail: "Exige: perfil de automacao ligado, vinculo de canal vigente do cliente, agente ligado " +
				"com versao publicada e numero ativo. Falha na consulta vai para humano.",
			Code: []BrainCodeRef{ref("automation_store.go", "Store.ActiveAgentForInstance")}, Live: "agents"},
		{ID: "conversation_state", Lane: "entrada", Kind: "step", Title: "Estado da conversa",
			Summary: "Conversa nova ou reaberta vai para a IA se houver agente; senao, para a fila.",
			Detail: "msg.inbound em nova/fechada: ai_active com agente, routing sem. Conversa ja com humano, " +
				"na fila ou pendente continua onde esta. A mensagem e o pedido para a IA sao gravados juntos.",
			Code: []BrainCodeRef{ref("statemachine.go", "Apply"), ref("store_webhook_events.go", "Store.PersistInboundWithTransition"),
				ref("ai_inbound_job.go", "enqueueAIInboundJobTx")}},
	}
}

func brainQueueNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "inbound_state", Lane: "fila", Kind: "decision", Title: "Conversa esta com a IA?",
			Summary: "Le o estado gravado para nunca desfazer uma acao humana feita no meio tempo.",
			Detail:  "routing: encaminha para fila. human_active/queued/pending: encerra sem chamar o modelo.",
			Code:    []BrainCodeRef{ref("ai_inbound_job.go", "aiInboundHandler.Handle")}},
		{ID: "debounce", Lane: "fila", Kind: "step", Title: "Espera o cliente terminar",
			Summary: "Mensagens seguidas viram um unico turno de resposta.",
			Detail:  "Espera configurada na versao do agente (padrao 2,5 s). Cada mensagem nova reinicia a espera.",
			Code:    []BrainCodeRef{ref("store_ai_dispatch.go", "Store.UpsertAIDispatch")}, Live: "debounce"},
		{ID: "superseded", Lane: "liberacao", Kind: "decision", Title: "Chegou mensagem nova?",
			Summary: "Se o cliente escreveu de novo, o turno antigo da lugar ao novo.",
			Detail:  "Geracao do dispatch diferente da conversa: o turno e cancelado sem efeito.",
			Code:    []BrainCodeRef{ref("ai_dispatch_job.go", "aiDispatchHandler.Handle")}},
		{ID: "rollout", Lane: "liberacao", Kind: "decision", Title: "Modo de operacao da IA",
			Summary: "Define se a IA responde sozinha, so sugere ou fica desligada.",
			Detail: "off/observe/paused: humano. shadow: roda e nao envia. assist: rascunho para o atendente. " +
				"active: envia, respeitando numeros, filas, tags excluidas, horario, percentual e teto diario.",
			Code: []BrainCodeRef{ref("rollout.go", "evaluateAIRollout")}, Live: "rollout"},
		{ID: "agent_same", Lane: "liberacao", Kind: "decision", Title: "Agente ainda e o mesmo?",
			Summary: "Se o agente foi desligado ou trocou de versao durante a espera, vai para humano.",
			Detail:  "Versao ativa precisa ser a mesma gravada no inicio do turno.",
			Code:    []BrainCodeRef{ref("ai_dispatch_job.go", "aiDispatchHandler.Handle")}},
	}
}

func brainGateNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "gate_contact", Lane: "porteiros", Kind: "decision", Title: "IA bloqueada para o contato?",
			Summary: "Contatos marcados para nao falar com IA vao direto para humano.",
			Code:    []BrainCodeRef{ref("store_contact_privacy.go", "Store.IsConversationAIBlocked")}},
		{ID: "gate_state", Lane: "porteiros", Kind: "decision", Title: "Estado permite IA?",
			Summary: "Se um atendente assumiu, a IA para na hora.",
			Detail:  "So ai_active passa. Qualquer outro estado bloqueia e grava o run como blocked.",
			Code:    []BrainCodeRef{ref("statemachine.go", "AIAllowed")}},
		{ID: "gate_provider", Lane: "porteiros", Kind: "decision", Title: "Modelo e chave configurados?",
			Summary: "Sem modelo ou chave valida, a IA nao responde.",
			Detail:  "Grava provider_error; transfere ou silencia conforme 'transferir em erro' da versao.",
			Code:    []BrainCodeRef{ref("service_ai_credentials.go", "AIService.versionAPIKey")}, Live: "provider"},
		{ID: "gate_monthly", Lane: "porteiros", Kind: "decision", Title: "Limite mensal do plano",
			Summary: "Respeita a quantidade de respostas de IA contratada no mes.",
			Detail:  "Estourou: nao chama o modelo; transfere ou silencia conforme 'transferir no limite'.",
			Code:    []BrainCodeRef{ref("store_ai_runtime.go", "Store.CountRunsThisMonth")}, Live: "monthly"},
		{ID: "gate_turns", Lane: "porteiros", Kind: "decision", Title: "Maximo de respostas na conversa",
			Summary: "Evita a IA ficar em loop com o mesmo cliente.",
			Detail:  "Conta respostas da IA ja enviadas na conversa (falhas nao contam). Comando do operador ignora o teto.",
			Code:    []BrainCodeRef{ref("service_triage.go", "aiTurnLimitReached"), ref("store_ai_runtime.go", "Store.CountAIOutboundTurns")}, Live: "turns"},
	}
}

func brainContextNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "history", Lane: "contexto", Kind: "step", Title: "Historico da conversa",
			Summary: "A IA le as ultimas mensagens, incluindo audios transcritos e imagens descritas.",
			Detail:  "Ultimas N mensagens (versao; padrao 20). Analises de midia concluidas entram como texto.",
			Code:    []BrainCodeRef{ref("store_ai_runtime.go", "Store.RecentMessages")}, Live: "history"},
		{ID: "contact_memory", Lane: "contexto", Kind: "step", Title: "Memoria do contato",
			Summary: "Nome preferido e o que ja se sabe do cliente.",
			Detail:  "Nome so entra se for nome pessoal seguro; memoria suprimida nunca entra.",
			Code:    []BrainCodeRef{ref("store_ai_runtime.go", "Store.GetOperationalContactIntelligence")}},
		{ID: "business", Lane: "contexto", Kind: "step", Title: "Dados do negocio",
			Summary: "Informacoes da empresa cadastradas no perfil de automacao.",
			Detail:  "Indisponivel nao bloqueia: a IA segue sem esse bloco.",
			Code:    []BrainCodeRef{ref("automation_store.go", "Store.AutomationClientForInstance")}},
		{ID: "catalog", Lane: "contexto", Kind: "step", Title: "Destinos e campos",
			Summary: "Setores para onde pode encaminhar e dados que deve coletar.",
			Code:    []BrainCodeRef{ref("store_ai_runtime.go", "Store.RoutingCatalog"), ref("store_ai.go", "Store.ListCollectFields")}},
		{ID: "funnel_state", Lane: "contexto", Kind: "step", Title: "Etapa no funil",
			Summary: "Em que fase do funil de vendas o cliente esta.",
			Detail:  "So com funil ligado na versao e contato identificado.",
			Code:    []BrainCodeRef{ref("funnel_store.go", "Store.FunnelPromptStateForContact")}, Live: "funnel"},
	}
}

func brainPromptNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "layers", Lane: "prompt", Kind: "prompt", Title: "Prompt do agente",
			Summary: "Identidade, objetivo, regras e o prompt mestre da versao publicada.",
			Detail: "Secoes 0 a 9: precedencia, identidade, objetivo, contexto, destinos, campos, regras, " +
				"continuidade, memoria, contrato de saida e prompt mestre. Fixo por versao.",
			Code: []BrainCodeRef{ref("ai_prompt.go", "buildSystemPrompt"), ref("ai_prompt.go", "buildUserPromptWithContactIntelligence")},
			Live: "version"},
		{ID: "funnel_prompt", Lane: "prompt", Kind: "prompt", Title: "Instrucoes do funil",
			Summary: "Diz a etapa atual e o que a IA deve buscar para avancar.",
			Code:    []BrainCodeRef{ref("funnel_config.go", "appendFunnelInstructions")}, Live: "funnel"},
		{ID: "situations", Lane: "prompt", Kind: "prompt", Title: "Situacoes",
			Summary: "Aqui o prompt muda conforme o contexto: contato novo, recorrente, canal, etapa ou palavra.",
			Detail:  "Ate 3 situacoes que casarem entram como secao 10. As aplicadas ficam registradas no run.",
			Code:    []BrainCodeRef{ref("prompt_situations.go", "matchPromptSituations"), ref("prompt_situations.go", "appendPromptSituations")},
			Live:    "situations"},
		{ID: "force_reply", Lane: "prompt", Kind: "prompt", Title: "Pedido do operador",
			Summary: "Quando o atendente pede uma resposta da IA, ela responde mesmo com limites atingidos.",
			Code:    []BrainCodeRef{ref("ai_prompt.go", "appendOperatorForceReplyInstructions")}},
	}
}

func brainExecutionNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "tools_available", Lane: "execucao", Kind: "decision", Title: "Agente tem ferramentas?",
			Summary: "Ferramentas ligadas no agente ficam disponiveis para a IA consultar.",
			Code:    []BrainCodeRef{ref("ai_brain_loop.go", "AIService.triageTools")}, Live: "tools"},
		{ID: "tool_loop", Lane: "execucao", Kind: "tool", Title: "Ciclo de ferramentas",
			Summary: "A IA pede uma consulta, o sistema executa e devolve o resultado, ate 4 vezes.",
			Detail:  "Resultado volta como dado nao confiavel. Chamada idempotente e auditada; argumentos com segredo sao negados.",
			Code:    []BrainCodeRef{ref("ai_brain_loop.go", "AIService.completeTriage"), ref("ai_tool_executor.go", "aiToolExecutor.Execute")}},
		{ID: "model_call", Lane: "execucao", Kind: "step", Title: "Chamada ao modelo",
			Summary: "O modelo escolhido na versao gera a resposta estruturada.",
			Code:    []BrainCodeRef{ref("ai_brain_loop.go", "AIService.completeModel")}, Live: "provider"},
		{ID: "validate", Lane: "execucao", Kind: "decision", Title: "Resposta valida?",
			Summary: "A saida precisa seguir o formato combinado; tenta uma segunda vez.",
			Code:    []BrainCodeRef{ref("service_triage.go", "AIService.runTriage")}},
		{ID: "save_run", Lane: "execucao", Kind: "step", Title: "Registra e aprende",
			Summary: "Grava a execucao, os dados coletados e move o card no funil.",
			Code: []BrainCodeRef{ref("service_triage.go", "AIService.persistRun"), ref("service_triage.go", "AIService.applyExtracted"),
				ref("service_triage.go", "AIService.applyFunnelAfterRun")}},
		{ID: "rag", Lane: "execucao", Kind: "tool", Title: "Base de conhecimento (RAG)",
			Summary: "Busca nos documentos da empresa os trechos que respondem a pergunta.",
			Detail:  "Precisa da ferramenta knowledge.search ligada e de ao menos uma base vinculada ao agente.",
			Code:    []BrainCodeRef{ref("ai_tool_builtin.go", "registerBuiltinAITools"), ref("knowledge_bridge.go", "Store.SearchKnowledge")},
			Live:    "knowledge"},
		{ID: "tool_approval", Lane: "execucao", Kind: "tool", Title: "Aprovacao humana",
			Summary: "Ferramentas que alteram dados pedem aprovacao antes de executar.",
			Code:    []BrainCodeRef{ref("ai_tool_executor.go", "aiToolExecutor.Execute")}},
	}
}

func brainDecisionNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "confidence", Lane: "decisao", Kind: "decision", Title: "Confianca minima",
			Summary: "Se a IA nao tem certeza suficiente, nao responde sozinha.",
			Code:    []BrainCodeRef{ref("service_triage.go", "confidenceBelowReplyMinimum")}, Live: "confidence"},
		{ID: "auto_send", Lane: "decisao", Kind: "decision", Title: "Pode enviar sozinha?",
			Summary: "No modo assistido vira sugestao; no modo sombra so fica registrado.",
			Detail:  "O modo e reavaliado depois da chamada: mudou no meio, vale o modo novo.",
			Code:    []BrainCodeRef{ref("store_ai_reply_drafts.go", "Store.CompleteAIDispatchWithReplyDraft")}, Live: "rollout"},
		{ID: "needs_human", Lane: "decisao", Kind: "decision", Title: "Pediu humano?",
			Summary: "Cliente pediu atendente ou o assunto exige uma pessoa.",
			Code:    []BrainCodeRef{ref("ai_dispatch_job.go", "aiDispatchHandler.handoff")}},
		{ID: "close_requested", Lane: "decisao", Kind: "decision", Title: "Pode encerrar?",
			Summary: "A IA sugere encerrar quando o atendimento terminou.",
			Code:    []BrainCodeRef{ref("ai_dispatch_job.go", "aiDispatchHandler.Handle")}},
		{ID: "has_reply", Lane: "decisao", Kind: "decision", Title: "Tem resposta para enviar?",
			Summary: "Sem texto de resposta, a IA encaminha a conversa para o setor indicado.",
			Code:    []BrainCodeRef{ref("service_inbound.go", "triageEventFor")}},
		{ID: "moderated", Lane: "decisao", Kind: "decision", Title: "Comentario moderado?",
			Summary: "Comentarios do Instagram em moderacao ficam como rascunho.",
			Code:    []BrainCodeRef{ref("store_instagram_moderation.go", "Store.SaveInstagramAIDraft")}},
		{ID: "send_reply", Lane: "decisao", Kind: "outcome", Title: "IA responde",
			Summary: "A resposta e enviada ao cliente pela fila de saida.",
			Code:    []BrainCodeRef{ref("service_outbound.go", "SendService.SendAIMessage")}},
		{ID: "auto_close", Lane: "decisao", Kind: "outcome", Title: "Encerramento automatico",
			Summary: "Encerra com a mensagem final se as regras do perfil permitirem.",
			Detail:  "Confianca, campos obrigatorios, pedido de humano e tema sensivel podem bloquear; bloqueado vai para humano.",
			Code:    []BrainCodeRef{ref("service_auto_close.go", "Service.SystemTryAutoClose")}},
	}
}

func brainMediaNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "media_fetch", Lane: "midia", Kind: "start", Title: "Midia recebida",
			Summary: "Audio, imagem, video ou documento e baixado para o armazenamento privado.",
			Code:    []BrainCodeRef{ref("media_fetch_handler.go", "MediaFetchHandler.Handle")}},
		{ID: "media_policy", Lane: "midia", Kind: "decision", Title: "Analise ligada para o tipo?",
			Summary: "Cada tipo de midia pode ser ligado na versao do agente, com modelo proprio.",
			Code:    []BrainCodeRef{ref("media_analysis_policy.go", "mediaAnalysisPolicyFor")}, Live: "media"},
		{ID: "media_analyze", Lane: "midia", Kind: "tool", Title: "Interpreta a midia",
			Summary: "Transcreve audio, descreve imagem e extrai texto de documento.",
			Detail:  "OpenAI: audio, imagem e PDF/texto. Gemini: todos os tipos. Video na OpenAI nao e suportado.",
			Code:    []BrainCodeRef{ref("media_analysis.go", "mediaAnalyzer.AnalyzeMessage")},
			Caution: "A resposta nao espera a analise: se ela terminar depois da espera do turno, a IA responde sem ela."},
	}
}

func brainOutcomeNodes() []BrainMapNode {
	return []BrainMapNode{
		{ID: "human_active", Lane: "resultado", Kind: "outcome", Title: "Atendimento humano",
			Summary: "A conversa segue com o atendente.", Code: []BrainCodeRef{ref("statemachine.go", "Apply")}},
		{ID: "routing", Lane: "resultado", Kind: "outcome", Title: "Vai para a fila",
			Summary: "Encaminha para o setor certo e um atendente assume.",
			Code:    []BrainCodeRef{ref("service_transition.go", "Service.SystemRoute"), ref("service_inbound.go", "triageEventFor")}},
		{ID: "stop", Lane: "resultado", Kind: "outcome", Title: "Sem resposta da IA",
			Summary: "A IA nao age neste turno; nada e enviado."},
		{ID: "human_fallback", Lane: "resultado", Kind: "outcome", Title: "Humano por seguranca",
			Summary: "Na duvida, a conversa vai para um atendente.",
			Code:    []BrainCodeRef{ref("ai_dispatch_job.go", "aiDispatchHandler.failOpenToHuman")}},
		{ID: "handoff", Lane: "resultado", Kind: "outcome", Title: "Transfere para humano",
			Summary: "Avisa o cliente e deixa um resumo para o atendente.",
			Detail:  "Limites e erros so transferem se a versao mandar; senao a IA fica em silencio.",
			Code:    []BrainCodeRef{ref("ai_dispatch_job.go", "aiDispatchHandler.handoff")}},
		{ID: "draft", Lane: "resultado", Kind: "outcome", Title: "Rascunho para o atendente",
			Summary: "A resposta aparece pronta para o atendente revisar e enviar."},
	}
}
