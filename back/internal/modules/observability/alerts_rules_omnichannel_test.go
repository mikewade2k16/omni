package observability

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// omniAt monta uma amostra a partir do JSON gravado pelo coletor (o mesmo contrato do SPEC).
func omniAt(t *testing.T, offset time.Duration, raw string) omniSample {
	t.Helper()
	s := omniSample{At: t0.Add(-offset)}
	if err := json.Unmarshal([]byte(raw), &s.Metrics); err != nil {
		t.Fatal(err)
	}
	return s
}

const omniHealthy = `{"realtime":{"enabled":true,"connections":3},"health":{"ai":{"runs15m":4,"runsOk15m":4},"whatsapp":{"disconnectedList":[]},"outbox":{}}}`

func TestOmnichannelHealthySampleRaisesNothing(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0.Add(-30 * time.Second))
	m.OmniSamples = []omniSample{omniAt(t, 30*time.Second, omniHealthy), omniAt(t, 90*time.Second, omniHealthy)}
	for _, c := range ruleOmnichannel(m) {
		t.Fatalf("amostra saudavel gerou alerta: %+v", c)
	}
}

func TestOmnichannelAIDown(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	// 1 falha isolada nao alerta (pode ser um soluco do provider).
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"ai":{"consecutiveErrors":1}}}`)}
	if findRule(evaluateRules(m), "omni_ai_down", "") != nil {
		t.Fatal("uma falha so nao e IA fora do ar")
	}
	// 2 falhas seguidas sem ok: alerta na hora, sem esperar janela de 15 min.
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"ai":{"consecutiveErrors":2,"runsOk15m":3}}}`)}
	if c := findRule(evaluateRules(m), "omni_ai_down", ""); c == nil || c.Severity != sevCritical {
		t.Fatalf("2 falhas seguidas nao alertaram: %+v", c)
	}
	// Resposta ok depois das falhas zera a sequencia e resolve.
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"ai":{"consecutiveErrors":0,"runsError15m":5}}}`)}
	if findRule(evaluateRules(m), "omni_ai_down", "") != nil {
		t.Fatal("depois de um ok nao e IA fora do ar")
	}
}

func TestOmnichannelUnansweredNeedsTwoSamples(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	waiting := `{"health":{"ai":{"unanswered":2}}}`
	m.OmniSamples = []omniSample{omniAt(t, 0, waiting), omniAt(t, time.Minute, omniHealthy)}
	if findRule(evaluateRules(m), "omni_ai_unanswered", "") != nil {
		t.Fatal("uma amostra so nao deveria alertar")
	}
	m.OmniSamples = []omniSample{omniAt(t, 0, waiting), omniAt(t, time.Minute, waiting)}
	if findRule(evaluateRules(m), "omni_ai_unanswered", "") == nil {
		t.Fatal("cliente esperando a IA em 2 amostras nao alertou")
	}
}

func TestOmnichannelWhatsAppDisconnectedPerInstance(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	raw := `{"health":{"whatsapp":{"disconnected":3,"disconnectedList":[
		{"accountId":"a1","instanceId":"i-old","since":"` + t0.Add(-3*time.Hour).Format(time.RFC3339) + `","usersWithAccess":4},
		{"accountId":"a1","instanceId":"i-new","since":"` + t0.Add(-2*time.Minute).Format(time.RFC3339) + `","usersWithAccess":4},
		{"accountId":"a2","instanceId":"i-nobody","since":"` + t0.Add(-5*time.Hour).Format(time.RFC3339) + `","usersWithAccess":0}]}}}`
	m.OmniSamples = []omniSample{omniAt(t, 0, raw)}
	conds := evaluateRules(m)
	if c := findRule(conds, "omni_whatsapp_disconnected", "i-old"); c == nil || c.Severity != sevHigh {
		t.Fatalf("instancia caida ha 3 h com usuarios: %+v", c)
	}
	if findRule(conds, "omni_whatsapp_disconnected", "i-new") != nil {
		t.Fatal("queda de 2 min (reconexao) nao deveria alertar")
	}
	if findRule(conds, "omni_whatsapp_disconnected", "i-nobody") != nil {
		t.Fatal("instancia sem ninguem com acesso nao deveria alertar")
	}
}

func TestOmnichannelQueueAndRealtime(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	m.OmniSamples = []omniSample{
		omniAt(t, 0, `{"realtime":{"dropped":30},"health":{"ai":{"dispatchStuck":1},"outbox":{}}}`),
		omniAt(t, time.Minute, `{"realtime":{"queueFull":25}}`),
		omniAt(t, 10*time.Minute, `{"realtime":{"dropped":1000}}`), // fora da janela de 5 min
	}
	conds := evaluateRules(m)
	if findRule(conds, "omni_ai_queue", "") == nil {
		t.Fatal("despacho parado nao alertou")
	}
	c := findRule(conds, "omni_realtime_degraded", "")
	if c == nil || c.Detail["dropped"].(int64) != 30 {
		t.Fatalf("realtime degradado deveria somar so os ultimos 5 min: %+v", c)
	}
}

func TestOmnichannelSilentAndStaleSamples(t *testing.T) {
	m := baseMetrics()
	if findRule(evaluateRules(m), "omni_collector_silent", "") != nil {
		t.Fatal("sem coletor nunca rodado nao alerta (deploy anterior)")
	}
	m.LastOmniAt = ptr(t0.Add(-10 * time.Minute))
	m.OmniSamples = []omniSample{omniAt(t, 10*time.Minute, `{"health":{"ai":{"consecutiveErrors":9}}}`)}
	conds := evaluateRules(m)
	if findRule(conds, "omni_collector_silent", "") == nil {
		t.Fatal("coletor parado ha 10 min nao alertou")
	}
	if findRule(conds, "omni_ai_down", "") != nil {
		t.Fatal("amostra velha nao pode alimentar alerta de IA")
	}
}

func TestOmnichannelHealthErrorThreeInARow(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	bad := `{"healthError":"timeout"}`
	m.OmniSamples = []omniSample{omniAt(t, 0, bad), omniAt(t, time.Minute, bad), omniAt(t, 2*time.Minute, bad)}
	if findRule(evaluateRules(m), "omni_health_error", "") == nil {
		t.Fatal("3 falhas seguidas do retrato nao alertaram")
	}
}

func TestOmnichannelCloudRules(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	// Sem numero na API oficial: nada, mesmo com contagens (amostra antiga/inconsistente).
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"cloud":{"instances":0,"authErrors1h":3}}}`)}
	if findRule(evaluateRules(m), "omni_cloud_token_invalid", "") != nil {
		t.Fatal("sem numero oficial nao alerta")
	}
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"cloud":{"instances":1,"authErrors1h":1,"numberRestricted1h":2,"sendFailed1h":6,"rateLimited1h":2,"templatesRejected":1}}}`)}
	conds := evaluateRules(m)
	for _, rule := range []string{"omni_cloud_token_invalid", "omni_cloud_number_restricted", "omni_cloud_send_failures", "omni_cloud_templates_rejected"} {
		if findRule(conds, rule, "") == nil {
			t.Fatalf("%s nao alertou", rule)
		}
	}
	if c := findRule(conds, "omni_cloud_number_restricted", ""); c.Severity != sevCritical {
		t.Fatalf("bloqueio deve ser critico: %+v", c)
	}
	// Abaixo do limite de falhas (5): so os sinais especificos.
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"cloud":{"instances":1,"sendFailed1h":4}}}`)}
	if findRule(evaluateRules(m), "omni_cloud_send_failures", "") != nil {
		t.Fatal("4 falhas nao passam do limite padrao 5")
	}
}

func TestOmnichannelCloudNumberRules(t *testing.T) {
	m := baseMetrics()
	m.LastOmniAt = ptr(t0)
	since := t0.Add(-3 * time.Hour).Format(time.RFC3339)
	first := t0.Add(-40 * time.Minute).Format(time.RFC3339)
	sample := `{"health":{
		"whatsapp":{"disconnected":2,"disconnectedList":[
			{"accountId":"acc","instanceId":"meta-off","since":"` + since + `","usersWithAccess":2},
			{"accountId":"acc","instanceId":"evo-off","since":"` + since + `","usersWithAccess":2}]},
		"cloud":{"instances":3,
			"numberIssues":[
				{"accountId":"acc","instanceId":"meta-yellow","quality":"YELLOW","previousQuality":"GREEN","numberStatus":"CONNECTED"},
				{"accountId":"acc","instanceId":"meta-red","quality":"RED","numberStatus":"CONNECTED"},
				{"accountId":"acc","instanceId":"meta-off","quality":"GREEN","numberStatus":"","checkErrorCode":"meta_190"}],
			"webhookSilent":[{"accountId":"acc","instanceId":"meta-silent","unconfirmed":4,"firstSentAt":"` + first + `"}]}}}`
	m.OmniSamples = []omniSample{omniAt(t, 0, sample)}
	conds := evaluateRules(m)

	yellow := findRule(conds, "omni_cloud_quality_low", "meta-yellow")
	if yellow == nil || yellow.Severity != sevMedium || !strings.Contains(yellow.Measured, "caiu de green para amarela") {
		t.Fatalf("qualidade amarela: %+v", yellow)
	}
	if red := findRule(conds, "omni_cloud_quality_low", "meta-red"); red == nil || red.Severity != sevHigh {
		t.Fatalf("qualidade vermelha deve ser alta: %+v", red)
	}
	off := findRule(conds, "omni_cloud_number_offline", "meta-off")
	if off == nil || !strings.Contains(off.Measured, "token") {
		t.Fatalf("numero fora do ar com token invalido: %+v", off)
	}
	// O mesmo numero nao alerta duas vezes: o generico de desconexao cede para o da Meta.
	if findRule(conds, "omni_whatsapp_disconnected", "meta-off") != nil {
		t.Fatal("numero Meta fora do ar nao pode repetir omni_whatsapp_disconnected")
	}
	if findRule(conds, "omni_whatsapp_disconnected", "evo-off") == nil {
		t.Fatal("numero Evolution desconectado continua alertando")
	}
	// Qualidade verde nao alerta qualidade.
	if findRule(conds, "omni_cloud_quality_low", "meta-off") != nil {
		t.Fatal("qualidade verde nao alerta")
	}
	silent := findRule(conds, "omni_cloud_webhook_silent", "meta-silent")
	if silent == nil || !strings.Contains(silent.Measured, "40 min") {
		t.Fatalf("webhook silencioso: %+v", silent)
	}

	// Sem problemas listados: nenhum alerta de numero.
	m.OmniSamples = []omniSample{omniAt(t, 0, `{"health":{"cloud":{"instances":1,"numberIssues":[],"webhookSilent":[]}}}`)}
	for _, rule := range []string{"omni_cloud_quality_low", "omni_cloud_number_offline", "omni_cloud_webhook_silent"} {
		for _, c := range evaluateRules(m) {
			if c.Rule == rule {
				t.Fatalf("%s alertou sem problema: %+v", rule, c)
			}
		}
	}
}
