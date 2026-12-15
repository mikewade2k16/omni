package omnichannel

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
)

// Simulador de clientes (canal de teste). O administrador conversa como CLIENTE por uma
// pagina propria; a mensagem entra pelo MESMO caminho de um webhook real (InboundService.
// Ingest com o provider "mock"): conversa, contato, fila, IA, card do funil, handoff e envio
// pela outbox sao os de verdade. So o transporte e falso: o mock "envia" sem rede e a resposta
// aparece aqui e no Inbox. Funciona apenas com numeros de provider mock da propria conta.
//
// Clientes simulados nao tem nome nem telefone (decisao do usuario, 2026-12-15): o contato e
// um lead, como um de Instagram ou de site; o atendente descobre o nome e pede o numero.
// A identidade do cliente de teste e um id "sim-" + 12 digitos.

type SimulatorService struct {
	store   *Store
	ai      *AIService
	inbound *InboundService
}

func NewSimulatorService(store *Store, ai *AIService, inbound *InboundService) *SimulatorService {
	return &SimulatorService{store: store, ai: ai, inbound: inbound}
}

type SimulatorChannel struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	AgentName   string `json:"agentName"`
	ClientName  string `json:"clientName"`
}

type SimulatorChat struct {
	ConversationID string     `json:"conversationId"`
	Contact        string     `json:"contact"`
	Phone          string     `json:"phone"`
	ContactName    string     `json:"contactName"`
	State          string     `json:"state"`
	LastText       string     `json:"lastText"`
	LastAt         *time.Time `json:"lastAt"`
	StageKey       string     `json:"stageKey"`
}

type SimulatorMessage struct {
	ID        string    `json:"id"`
	FromMe    bool      `json:"fromMe"`
	Origin    string    `json:"origin"`
	Text      string    `json:"text"`
	Type      string    `json:"type"`
	MediaURL  string    `json:"mediaUrl,omitempty"`
	FileName  string    `json:"fileName,omitempty"`
	MimeType  string    `json:"mimeType,omitempty"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type SimulatorSendInput struct {
	Contact string `json:"contact"`
	Text    string `json:"text"`
}

const (
	simulatorPermission  = "omnichannel.agents.manage"
	simulatorMaxText     = 4000
	simulatorContactPref = "sim-"
)

var simulatorContactPattern = regexp.MustCompile(`^sim-\d{12}$`)

func (s *SimulatorService) Channels(ctx context.Context, accountID string, p auth.Principal) ([]SimulatorChannel, error) {
	if err := s.ai.requireAgentPerm(ctx, accountID, p, simulatorPermission); err != nil {
		return nil, err
	}
	rows, err := s.store.pool.Query(ctx, `select i.id::text, i.instance_name, i.display_name,
			coalesce(a.name, ''), coalesce(ca.name, '')
		from messaging.whatsapp_instances i
		left join messaging.automation_profiles ap on ap.account_id=i.account_id and ap.whatsapp_instance_id=i.id and ap.enabled
		left join messaging.ai_agents a on a.id=ap.ai_agent_id
		left join core.accounts ca on ca.id=ap.client_account_id
		where i.account_id=$1::uuid and i.provider='mock' and i.is_active
		order by i.display_name`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SimulatorChannel{}
	for rows.Next() {
		var c SimulatorChannel
		if err := rows.Scan(&c.ID, &c.Name, &c.DisplayName, &c.AgentName, &c.ClientName); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// instance devolve o nome de uma instancia mock ativa da conta; qualquer outra coisa e 404.
func (s *SimulatorService) instance(ctx context.Context, accountID string, p auth.Principal, instanceID string) (string, error) {
	if err := s.ai.requireAgentPerm(ctx, accountID, p, simulatorPermission); err != nil {
		return "", err
	}
	if !omnichannelUUIDPattern.MatchString(instanceID) {
		return "", ErrNotFound
	}
	var name string
	err := s.store.pool.QueryRow(ctx, `select instance_name from messaging.whatsapp_instances
		where account_id=$1::uuid and id=$2::uuid and provider='mock' and is_active`, accountID, instanceID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// Send entra a mensagem como se o cliente tivesse escrito. Sem contato = cliente novo.
func (s *SimulatorService) Send(ctx context.Context, accountID string, p auth.Principal, instanceID string, in SimulatorSendInput) (string, error) {
	name, err := s.instance(ctx, accountID, p, instanceID)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(in.Text)
	if text == "" || len([]rune(text)) > simulatorMaxText {
		return "", fmt.Errorf("%w: escreva uma mensagem de ate %d caracteres", ErrValidation, simulatorMaxText)
	}
	contact, err := simulatorContact(in.Contact)
	if err != nil {
		return "", err
	}
	messageID, err := simulatorDigits(16)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(map[string]any{
		"event": "message", "instance": name, "messageId": "sim-" + messageID, "contactId": contact,
		"type": "text", "content": text, "timestamp": time.Now().Unix(),
	})
	if err != nil {
		return "", err
	}
	if _, err := s.inbound.Ingest(ctx, accountID, "mock", http.Header{}, body); err != nil {
		return "", err
	}
	return contact, nil
}

func (s *SimulatorService) Chats(ctx context.Context, accountID string, p auth.Principal, instanceID string) ([]SimulatorChat, error) {
	if _, err := s.instance(ctx, accountID, p, instanceID); err != nil {
		return nil, err
	}
	rows, err := s.store.pool.Query(ctx, `select c.id::text, c.external_id, coalesce(c.contact_phone, ''),
			coalesce(c.contact_name, ''), c.state, coalesce(m.content, ''), c.last_message_at, coalesce(lc.stage_key, '')
		from messaging.conversations c
		left join lateral (select content from messaging.messages
			where account_id=c.account_id and conversation_id=c.id order by created_at desc limit 1) m on true
		left join lateral (select stage_key from messaging.lead_cards
			where account_id=c.account_id and contact_id=c.contact_id order by (status='open') desc, updated_at desc limit 1) lc on true
		where c.account_id=$1::uuid and c.instance_id=$2::uuid
		order by c.last_message_at desc nulls last limit 100`, accountID, instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SimulatorChat{}
	for rows.Next() {
		var c SimulatorChat
		if err := rows.Scan(&c.ConversationID, &c.Contact, &c.Phone, &c.ContactName, &c.State, &c.LastText, &c.LastAt, &c.StageKey); err != nil {
			return nil, err
		}
		c.LastText = truncateRunes(c.LastText, 120)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *SimulatorService) Messages(ctx context.Context, accountID string, p auth.Principal, instanceID, conversationID string) ([]SimulatorMessage, error) {
	if _, err := s.instance(ctx, accountID, p, instanceID); err != nil {
		return nil, err
	}
	if !omnichannelUUIDPattern.MatchString(conversationID) {
		return nil, ErrNotFound
	}
	rows, err := s.store.pool.Query(ctx, `select m.id::text, m.direction='OUTBOUND', coalesce(m.origin, ''),
			coalesce(m.content, ''), coalesce(m.status, ''), m.created_at, m.message_type,
			case when m.media_storage_key is not null then coalesce(m.media_url, '') else '' end,
			coalesce(m.media_file_name, ''), coalesce(m.media_mime_type, '')
		from messaging.messages m
		join messaging.conversations c on c.id=m.conversation_id and c.account_id=m.account_id
		where m.account_id=$1::uuid and c.instance_id=$2::uuid and m.conversation_id=$3::uuid
		order by m.created_at asc limit 300`, accountID, instanceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SimulatorMessage{}
	for rows.Next() {
		var m SimulatorMessage
		if err := rows.Scan(&m.ID, &m.FromMe, &m.Origin, &m.Text, &m.Status, &m.CreatedAt, &m.Type,
			&m.MediaURL, &m.FileName, &m.MimeType); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Clear apaga TUDO o que o simulador criou neste numero: conversas (com mensagens, cards,
// dispatches etc. em cascata) e os contatos que so existem nele. Uso: limpar os testes.
func (s *SimulatorService) Clear(ctx context.Context, accountID string, p auth.Principal, instanceID string) (int, error) {
	if _, err := s.instance(ctx, accountID, p, instanceID); err != nil {
		return 0, err
	}
	tx, err := s.store.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	const convs = `select id from messaging.conversations where account_id=$1::uuid and instance_id=$2::uuid`
	const contacts = `select distinct c.contact_id from messaging.conversations c
		where c.account_id=$1::uuid and c.instance_id=$2::uuid and c.contact_id is not null
		  and not exists (select 1 from messaging.conversations o
			where o.account_id=c.account_id and o.contact_id=c.contact_id and o.instance_id is distinct from c.instance_id)`
	if _, err := tx.Exec(ctx, `create temp table sim_contacts on commit drop as `+contacts, accountID, instanceID); err != nil {
		return 0, err
	}
	steps := []string{
		`delete from messaging.customer_data_outbox where account_id=$1::uuid
			and (conversation_id in (` + convs + `) or contact_id in (select contact_id from sim_contacts))`,
		`delete from messaging.intelligence_decision_acceptances where conversation_id in (` + convs + `)`,
		// FKs compostas (account_id, conversa) com SET NULL tentariam anular account_id (not
		// null): anula so a referencia a conversa/mensagem antes de apagar.
		`update messaging.contact_intelligence set last_conversation_id=null
			where account_id=$1::uuid and last_conversation_id in (` + convs + `)`,
		`update messaging.contact_notes set conversation_id=null
			where account_id=$1::uuid and conversation_id in (` + convs + `)`,
		`update messaging.contact_touchpoints set conversation_id=null, message_id=null
			where account_id=$1::uuid and (conversation_id in (` + convs + `)
			or message_id in (select id from messaging.messages where account_id=$1::uuid and conversation_id in (` + convs + `)))`,
	}
	for _, step := range steps {
		if _, err := tx.Exec(ctx, step, accountID, instanceID); err != nil {
			return 0, err
		}
	}
	tag, err := tx.Exec(ctx, `delete from messaging.conversations where account_id=$1::uuid and instance_id=$2::uuid`, accountID, instanceID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `delete from messaging.contacts where account_id=$1::uuid
		and id in (select contact_id from sim_contacts)`, accountID); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func simulatorDigits(n int) (string, error) {
	var b strings.Builder
	for range n {
		d, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		b.WriteString(d.String())
	}
	return b.String(), nil
}
