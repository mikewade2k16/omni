package observability

import (
	"fmt"
	"strings"
)

// alertCopy é o texto de um alerta em linguagem de quem usa o sistema: o que
// aconteceu (Headline), o que isso afeta (Impact) e o que fazer (Steps). O dado
// técnico (regra, alvo, medição) continua no rodapé do e-mail.
type alertCopy struct {
	Headline string
	Impact   string
	Steps    []string
}

// serviceNames traduz o nome do container para o que ele é para o usuário.
var serviceNames = map[string]string{
	"omni-web":                "O site do Omni",
	"omni-api":                "A API do Omni",
	"omni-postgres":           "O banco de dados do Omni",
	"omni-redis":              "O cache (Redis)",
	"omni-waha":               "O WhatsApp do inbox (WAHA)",
	"omni-evolution":          "O WhatsApp (Evolution)",
	"omni-evolution-db":       "O banco do WhatsApp (Evolution)",
	"omni-n8n":                "As automações (n8n)",
	"omni-whisper":            "A transcrição de áudio",
	"omni-meta-ads-assistant": "O assistente de anúncios",
	"omni-obs-agent":          "O agente de monitoramento",
	"omni-caddy":              "O servidor de entrada (Caddy)",
	"crow-web":                "O site da Crow",
	"crow-db":                 "O banco do site da Crow",
}

var serviceImpact = map[string]string{
	"omni-web":      "Painel, inbox e cardápios não abrem para ninguém.",
	"omni-api":      "Nada funciona: painel, inbox, IA e recebimento de mensagens.",
	"omni-postgres": "Nada salva nem carrega: o sistema inteiro para.",
	"omni-waha":     "Mensagens do WhatsApp não chegam nem saem pelo inbox.",
	"omni-n8n":      "Automações e partes da IA param de rodar.",
	"omni-whisper":  "Áudios deixam de ser transcritos.",
	"omni-caddy":    "Nenhum site do servidor abre.",
	"crow-web":      "O site da Crow não abre.",
}

// containerBase tira o sufixo de réplica do compose ("omni-web-1" -> "omni-web").
func containerBase(name string) string {
	if i := strings.LastIndex(name, "-"); i > 0 {
		suffix := name[i+1:]
		if suffix != "" && strings.Trim(suffix, "0123456789") == "" {
			return name[:i]
		}
	}
	return name
}

func serviceName(container string) string {
	if name, ok := serviceNames[containerBase(container)]; ok {
		return name
	}
	return "O serviço " + container
}

// routeNames: prefixo de rota -> o que é para quem usa (plural muda o verbo). Ordem
// importa (mais específico primeiro).
var routeNames = []struct {
	prefix, name string
	plural       bool
}{
	{"GET /uploads", "Fotos e arquivos", true},
	{"GET /v1/omnichannel/conversations/{id}/messages", "As mensagens de uma conversa", true},
	{"GET /v1/omnichannel/conversations", "A lista de conversas do inbox", false},
	{"GET /v1/omnichannel/tenant/whatsapp", "O status do WhatsApp no inbox", false},
	{"POST /v1/webhooks/omnichannel", "O recebimento de mensagens do WhatsApp", false},
	{"GET /v1/omnichannel/automation", "O painel de automação do inbox", false},
	{"GET /v1/omnichannel/simulator", "O simulador da IA", false},
	{"/v1/omnichannel", "O inbox", false},
	{"GET /v1/feedback", "A tela de feedback", false},
	{"GET /v1/notifications", "As notificações", true},
	{"GET /v1/alerts", "Os alertas do painel", true},
	{"/v1/admin/observability", "O painel de observabilidade", false},
	{"/v1/finance", "O Finance", false},
	{"/v1/calendar", "O calendário", false},
	{"/v1/tools", "As ferramentas (roteiros, links, QR)", true},
	{"/v1/cardapio", "O cardápio", false},
	{"/v1/auth", "O login", false},
}

// routeName devolve o nome amigável e se ele pede verbo no plural.
func routeName(route string) (string, bool) {
	for _, item := range routeNames {
		if strings.HasPrefix(route, item.prefix) || strings.HasPrefix(stripMethod(route), item.prefix) {
			return item.name, item.plural
		}
	}
	return "A rota " + route, false
}

// routeSays: "<nome> está|estão <singular|plural>".
func routeSays(route, singular, pluralForm string) string {
	name, plural := routeName(route)
	if plural {
		return name + " " + pluralForm
	}
	return name + " " + singular
}

func stripMethod(route string) string {
	if _, path, ok := strings.Cut(route, " "); ok {
		return path
	}
	return route
}

// alertTarget é o alvo do fingerprint ("regra:alvo"); vazio para regras globais.
func alertTarget(row alertRow) string {
	if _, target, ok := strings.Cut(row.Fingerprint, ":"); ok {
		return target
	}
	return ""
}

func detailString(detail map[string]any, key string) string {
	value, _ := detail[key].(string)
	return value
}

func detailNumber(detail map[string]any, key string) float64 {
	switch value := detail[key].(type) {
	case float64:
		return value
	case int64:
		return float64(value)
	case int:
		return float64(value)
	}
	return 0
}

func seconds(ms float64) string {
	if ms < 1000 {
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.0f s", ms/1000)
}

var openPanel = "Abra o painel de observabilidade e veja o detalhe."

// describeAlert devolve o texto simples do alerta. Regra sem texto próprio usa o
// rótulo do catálogo (nunca fica sem título).
func describeAlert(row alertRow) alertCopy {
	target := alertTarget(row)
	d := row.Detail
	switch row.Rule {
	case "container_down":
		name := serviceName(target)
		impact := serviceImpact[containerBase(target)]
		if impact == "" {
			impact = "As funções que dependem dele param até ele voltar."
		}
		return alertCopy{name + " está fora do ar", impact,
			[]string{"Abra o painel e confira o estado do serviço.", "Se não voltar sozinho em 5 minutos, reinicie o serviço na VPS."}}
	case "container_restarts":
		return alertCopy{serviceName(target) + " está reiniciando sem parar", "Enquanto reinicia, fica fora do ar por alguns segundos de cada vez.",
			[]string{"Veja os logs do serviço para achar o erro que o derruba."}}
	case "image_drift":
		return alertCopy{serviceName(target) + " está rodando uma versão antiga", "A correção publicada no último deploy ainda não está valendo para ele.",
			[]string{"Confira se o deploy terminou e recrie o serviço."}}
	case "api_5xx_rate":
		return alertCopy{"O Omni está dando erro em muitas ações", fmt.Sprintf("%.0f%% das ações dos últimos 5 minutos falharam.", detailNumber(d, "rate")*100),
			[]string{openPanel, "Se começou logo depois de um deploy, considere voltar a versão anterior."}}
	case "route_errors":
		return alertCopy{routeSays(target, "está dando erro", "estão dando erro"), fmt.Sprintf("%.0f tentativas falharam nos últimos 5 minutos.", detailNumber(d, "errors5xx")),
			[]string{openPanel}}
	case "slow_route":
		return alertCopy{routeSays(target, "está demorando para carregar", "estão demorando para carregar"), fmt.Sprintf("Leva até %s para carregar.", seconds(detailNumber(d, "p95Ms"))),
			[]string{"Se acontecer de novo, vale investigar a consulta dessa tela."}}
	case "contract_errors", "route_4xx_spike":
		return alertCopy{routeSays(target, "parou de funcionar", "pararam de funcionar"), "O sistema está recusando o que a tela envia: quem usa vê erro ao salvar.",
			[]string{"Confira o que mudou nessa tela no último deploy."}}
	case "deploy_regression":
		return alertCopy{routeSays(target, "começou a falhar depois do deploy", "começaram a falhar depois do deploy"), "O erro não acontecia antes da última publicação.",
			[]string{"Compare com a versão anterior e, se for grave, volte o deploy."}}
	case "frontend_errors":
		return alertCopy{"Telas estão quebrando no navegador", "Usuários podem ver botões que não respondem ou páginas em branco.",
			[]string{openPanel}}
	case "panic_detected":
		return alertCopy{"A API teve uma falha interna inesperada", "Ela se recuperou sozinha, mas a ação de alguém falhou.", []string{openPanel}}
	case "goroutine_growth":
		return alertCopy{"A API está acumulando tarefas", "Se continuar, ela fica lenta e pode cair.", []string{"Reinicie a API se a lentidão começar.", openPanel}}
	case "collector_silent", "omni_collector_silent", "omni_health_error":
		return alertCopy{"O monitoramento parou de medir", "Enquanto isso, o Omni não percebe se algo quebrar.", []string{openPanel}}
	case "agent_silent":
		return alertCopy{"O agente que vigia os serviços parou", "Quedas de serviço e disco cheio deixam de ser detectados.", []string{"Confira o serviço obs-agent na VPS."}}
	case "pool_saturation", "pg_connections":
		return alertCopy{"O banco de dados está sobrecarregado", "Telas ficam lentas e algumas ações podem falhar ao salvar.", []string{openPanel}}
	case "pg_idle_in_tx", "pg_lock_wait", "pg_deadlock":
		return alertCopy{"Há consultas travadas no banco de dados", "Algumas ações ficam esperando e podem falhar.", []string{openPanel}}
	case "job_backlog":
		return alertCopy{"Tarefas em segundo plano estão atrasadas", "Envios, análises ou sincronizações estão saindo com atraso.", []string{openPanel}}
	case "job_dead":
		if strings.Contains(target, "customer_data_outbox") {
			return alertCopy{"Contatos do WhatsApp não estão indo para a base de clientes",
				"As mensagens chegam normalmente no inbox; só o cadastro do contato na base de clientes falhou.", []string{openPanel}}
		}
		if strings.Contains(target, "outbox") {
			return alertCopy{"Algumas mensagens não foram enviadas", "Desistimos de enviar depois de várias tentativas.", []string{openPanel}}
		}
		return alertCopy{"Tarefas em segundo plano falharam de vez", "Desistimos delas depois de várias tentativas.", []string{openPanel}}
	case "disk_low":
		return alertCopy{"O disco do servidor está quase cheio", fmt.Sprintf("%.0f%% usado. Quando encher, o sistema para de salvar dados.", detailNumber(d, "usedPct")),
			[]string{"Libere espaço: logs, backups antigos e imagens Docker sem uso."}}
	case "tls_expiring":
		return alertCopy{"O certificado de segurança de " + target + " vence em breve", "Quando vencer, o navegador avisa que o site não é seguro.",
			[]string{"Confira se a renovação automática do Caddy está funcionando."}}
	case "automation_whatsapp_down":
		return alertCopy{"O WhatsApp da automação está fora do ar", "Mensagens automáticas não estão saindo.", []string{"Reconecte o número no painel de automação."}}
	case "omni_whatsapp_disconnected":
		return alertCopy{"O WhatsApp do inbox desconectou", "Mensagens de clientes não chegam no inbox.", []string{"Abra o inbox e leia o QR code de novo."}}
	case "omni_ai_down":
		return alertCopy{"A IA do atendimento parou de responder", "Clientes que escrevem agora ficam sem resposta automática.", []string{"Confira a chave e o saldo do provedor de IA.", openPanel}}
	case "ai_down":
		label := detailString(d, "label")
		if label == "" {
			label = target
		}
		return alertCopy{"A IA de " + label + " parou de responder", "Quem usa essa função recebe erro.", []string{"Confira a chave e o saldo do provedor de IA."}}
	case "omni_ai_unanswered":
		return alertCopy{"Clientes estão esperando resposta da IA", "Há conversas com a IA ligada esperando há mais de 5 minutos.", []string{"Abra o inbox e responda manualmente se precisar."}}
	case "omni_ai_queue":
		return alertCopy{"A fila de respostas da IA travou", "As respostas automáticas estão paradas.", []string{openPanel}}
	case "omni_realtime_degraded":
		return alertCopy{"O inbox não está atualizando sozinho", "Mensagens novas só aparecem ao recarregar a página.", []string{openPanel}}
	case "omni_cloud_token_invalid":
		return alertCopy{"A conexão com a API oficial do WhatsApp expirou", "Mensagens pela API oficial não saem.", []string{"Gere um novo token na Meta e salve no Omni."}}
	case "omni_cloud_number_restricted":
		return alertCopy{"A Meta limitou o número do WhatsApp", "Envios podem ser bloqueados.", []string{"Veja o motivo no gerenciador do WhatsApp da Meta."}}
	case "omni_cloud_send_failures":
		return alertCopy{"Mensagens pela API oficial estão falhando", "Clientes podem não estar recebendo as respostas.", []string{openPanel}}
	case "omni_cloud_templates_rejected":
		return alertCopy{"A Meta recusou modelos de mensagem", "Esses modelos não podem ser usados até serem corrigidos.", []string{"Revise os modelos no gerenciador da Meta."}}
	case "omni_cloud_quality_low":
		return alertCopy{"A qualidade do número caiu na Meta", "Se cair mais, a Meta limita os envios.", []string{"Reduza envios não solicitados e veja as denúncias na Meta."}}
	case "omni_cloud_number_offline":
		return alertCopy{"O número da API oficial está fora do ar", "Mensagens pela API oficial não chegam nem saem.", []string{"Veja o status do número no gerenciador da Meta."}}
	case "omni_cloud_webhook_silent":
		return alertCopy{"As mensagens da API oficial pararam de chegar", "Clientes podem estar escrevendo sem aparecer no inbox.", []string{"Confira o webhook no app da Meta."}}
	}
	title := row.Title
	if item, ok := catalogItem(row.Rule); ok && title == "" {
		title = item.Label
	}
	return alertCopy{Headline: title, Steps: []string{openPanel}}
}
