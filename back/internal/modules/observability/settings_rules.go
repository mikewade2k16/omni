package observability

// Catálogo das regras do motor e a aplicação das configurações por regra
// (ligada/desligada, severidade fixa e limite). Separado de settings.go.

// ruleCatalogItem descreve uma regra do motor para a tela de configuração. O limite
// padrão é o do código (nunca muda ao salvar outra coisa).
type ruleCatalogItem struct {
	Rule             string  `json:"rule"`
	Label            string  `json:"label"`
	Area             string  `json:"area"`
	HasThreshold     bool    `json:"hasThreshold"`
	DefaultThreshold float64 `json:"defaultThreshold"`
	Unit             string  `json:"unit"`
	Min              float64 `json:"min"`
	Max              float64 `json:"max"`
}

// rulesCatalog lista as 30 regras do motor, com os limites atuais do código.
var rulesCatalog = []ruleCatalogItem{
	{Rule: "api_5xx_rate", Label: "Taxa de erros 5xx da API", Area: "api", HasThreshold: true, DefaultThreshold: 5, Unit: "% de 5xx em 5 min", Min: 1, Max: 100},
	{Rule: "route_errors", Label: "Rota com erros 5xx", Area: "api", HasThreshold: true, DefaultThreshold: 5, Unit: "respostas 5xx em 5 min", Min: 1, Max: 1000},
	{Rule: "slow_route", Label: "Rota lenta (p95)", Area: "api", HasThreshold: true, DefaultThreshold: 2000, Unit: "ms", Min: 200, Max: 60000},
	{Rule: "goroutine_growth", Label: "Goroutines em excesso ou crescendo", Area: "api", HasThreshold: true, DefaultThreshold: 10000, Unit: "goroutines", Min: 1000, Max: 1000000},
	{Rule: "panic_detected", Label: "Panic recuperado na API", Area: "api"},
	{Rule: "collector_silent", Label: "Coletor de métricas parado", Area: "api"},
	{Rule: "pool_saturation", Label: "Pool de conexões saturado", Area: "database"},
	{Rule: "pg_idle_in_tx", Label: "Transações paradas (idle in transaction)", Area: "database"},
	{Rule: "pg_lock_wait", Label: "Consultas esperando lock", Area: "database"},
	{Rule: "pg_deadlock", Label: "Deadlock no Postgres", Area: "database"},
	{Rule: "pg_connections", Label: "Conexões do Postgres perto do limite", Area: "database", HasThreshold: true, DefaultThreshold: 85, Unit: "% das conexões", Min: 50, Max: 99},
	{Rule: "job_backlog", Label: "Fila de jobs com atraso", Area: "workers", HasThreshold: true, DefaultThreshold: 300, Unit: "s de atraso", Min: 30, Max: 86400},
	{Rule: "job_dead", Label: "Jobs mortos", Area: "workers"},
	{Rule: "container_down", Label: "Container fora do ar", Area: "containers"},
	{Rule: "container_restarts", Label: "Container reiniciando", Area: "containers"},
	{Rule: "agent_silent", Label: "Agente de containers parado", Area: "containers"},
	{Rule: "disk_low", Label: "Pouco espaço em disco", Area: "containers", HasThreshold: true, DefaultThreshold: 85, Unit: "% usado", Min: 50, Max: 99},
	{Rule: "image_drift", Label: "Container rodando imagem diferente da do compose", Area: "containers", HasThreshold: true, DefaultThreshold: 15, Unit: "min com a imagem defasada", Min: 5, Max: 1440},
	{Rule: "automation_whatsapp_down", Label: "WhatsApp do robô da Automação fora do ar", Area: "automation", HasThreshold: true, DefaultThreshold: 5, Unit: "min fora de WORKING", Min: 1, Max: 1440},
	{Rule: "tls_expiring", Label: "Certificado TLS perto de vencer", Area: "containers", HasThreshold: true, DefaultThreshold: 14, Unit: "dias", Min: 1, Max: 90},
	{Rule: "frontend_errors", Label: "Erros de JavaScript no front", Area: "pages", HasThreshold: true, DefaultThreshold: 20, Unit: "erros em 15 min", Min: 1, Max: 10000},
	{Rule: "contract_errors", Label: "Recurso quebrado (front e back fora de contrato)", Area: "api", HasThreshold: true, DefaultThreshold: 2, Unit: "respostas invalid_body em 15 min", Min: 1, Max: 1000},
	{Rule: "route_4xx_spike", Label: "Rota recusando a maioria das requisições (400/422)", Area: "api", HasThreshold: true, DefaultThreshold: 50, Unit: "% de 400/422 em 15 min", Min: 5, Max: 100},
	{Rule: "deploy_regression", Label: "Erros novos depois do deploy", Area: "api", HasThreshold: true, DefaultThreshold: 3, Unit: "erros por rota em 15 min após o deploy", Min: 1, Max: 1000},
	{Rule: "omni_ai_down", Label: "IA do atendimento fora do ar", Area: "omnichannel", HasThreshold: true, DefaultThreshold: 2, Unit: "falhas seguidas sem nenhuma resposta ok", Min: 1, Max: 100},
	{Rule: "omni_ai_unanswered", Label: "Clientes sem resposta com a IA ligada", Area: "omnichannel", HasThreshold: true, DefaultThreshold: 1, Unit: "conversas esperando há mais de 5 min", Min: 1, Max: 10000},
	{Rule: "omni_ai_queue", Label: "Fila de respostas da IA travada", Area: "omnichannel"},
	{Rule: "omni_whatsapp_disconnected", Label: "WhatsApp desconectado com usuários com acesso", Area: "omnichannel", HasThreshold: true, DefaultThreshold: 10, Unit: "min desconectado", Min: 1, Max: 1440},
	{Rule: "omni_realtime_degraded", Label: "Tempo real do inbox degradado", Area: "omnichannel", HasThreshold: true, DefaultThreshold: 50, Unit: "descartes/falhas em 5 min", Min: 1, Max: 100000},
	{Rule: "omni_collector_silent", Label: "Monitor do omnichannel parado", Area: "omnichannel"},
	{Rule: "omni_cloud_token_invalid", Label: "API oficial do WhatsApp com token inválido", Area: "omnichannel"},
	{Rule: "omni_cloud_number_restricted", Label: "Número da API oficial bloqueado ou limitado pela Meta", Area: "omnichannel"},
	{Rule: "omni_cloud_send_failures", Label: "Envios falhando na API oficial do WhatsApp", Area: "omnichannel", HasThreshold: true, DefaultThreshold: 5, Unit: "envios com falha na última hora", Min: 1, Max: 10000},
	{Rule: "omni_cloud_templates_rejected", Label: "Modelos do WhatsApp recusados ou pausados", Area: "omnichannel"},
	{Rule: "omni_cloud_quality_low", Label: "Qualidade do número da API oficial caiu (amarelo/vermelho)", Area: "omnichannel"},
	{Rule: "omni_cloud_number_offline", Label: "Número da API oficial fora do ar na Meta", Area: "omnichannel"},
	{Rule: "omni_cloud_webhook_silent", Label: "Webhook da API oficial parou de chegar", Area: "omnichannel"},
	{Rule: "omni_health_error", Label: "Monitor do omnichannel sem dados do banco", Area: "omnichannel"},
	{Rule: "ai_down", Label: "IA fora do ar (chat, transcrição, finance, intelligence, automation)", Area: "api", HasThreshold: true, DefaultThreshold: 2, Unit: "falhas seguidas sem nenhuma resposta ok", Min: 1, Max: 100},
}

func catalogItem(rule string) (ruleCatalogItem, bool) {
	for _, item := range rulesCatalog {
		if item.Rule == rule {
			return item, true
		}
	}
	return ruleCatalogItem{}, false
}

// defaultThreshold é o limite do código para a regra (0 se não tem limite).
func defaultThreshold(rule string) float64 {
	item, ok := catalogItem(rule)
	if !ok || !item.HasThreshold {
		return 0
	}
	return item.DefaultThreshold
}

// RuleSetting é a configuração de uma regra. Enabled nil = ligada.
type RuleSetting struct {
	Enabled   *bool    `json:"enabled"`
	Severity  string   `json:"severity"`
	Threshold *float64 `json:"threshold"`
}

func (r RuleSetting) on() bool { return r.Enabled == nil || *r.Enabled }

// applyRuleSettings remove condições de regras desligadas e aplica a severidade fixa.
func applyRuleSettings(conds []condition, rules map[string]RuleSetting) []condition {
	if len(rules) == 0 {
		return conds
	}
	out := conds[:0:0]
	for _, c := range conds {
		rule, ok := rules[c.Rule]
		if ok && !rule.on() {
			continue
		}
		if ok && rule.Severity != "" && rule.Severity != severityAuto && severityRank(rule.Severity) > 0 {
			c.Severity = rule.Severity
		}
		out = append(out, c)
	}
	return out
}

// ruleThresholds extrai só os limites personalizados (para as regras puras).
func ruleThresholds(rules map[string]RuleSetting) map[string]float64 {
	out := map[string]float64{}
	for key, rule := range rules {
		if rule.Threshold != nil {
			out[key] = *rule.Threshold
		}
	}
	return out
}
