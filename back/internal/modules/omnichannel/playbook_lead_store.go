package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Ficha do cerebro hibrido no card do lead (lead_cards.playbook_lead, migration 0349).
// Le do card mais recente do contato neste agente (aberto primeiro); grava so no card
// aberto. Sem card (funil desligado ou contato novo) a ficha comeca do zero a cada turno:
// os fatos continuam vindo do historico da conversa, que o motor le inteiro.

func (s *Store) PlaybookLeadForContact(ctx context.Context, accountID, agentID, contactID string) (PlaybookLead, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `select playbook_lead from messaging.lead_cards
		where account_id=$1::uuid and agent_id=$2::uuid and contact_id=$3::uuid
		order by (status='open') desc, updated_at desc limit 1`, accountID, agentID, contactID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlaybookLead{}, nil
	}
	if err != nil {
		return PlaybookLead{}, err
	}
	var lead PlaybookLead
	if len(raw) > 2 {
		// Ficha ilegivel (versao antiga) nao trava o atendimento: recomeca.
		_ = json.Unmarshal(raw, &lead)
	}
	return lead, nil
}

func (s *Store) SavePlaybookLead(ctx context.Context, accountID, agentID, contactID string, lead PlaybookLead) error {
	raw, err := json.Marshal(lead)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `update messaging.lead_cards set playbook_lead=$4::jsonb, updated_at=now()
		where account_id=$1::uuid and agent_id=$2::uuid and contact_id=$3::uuid and status='open'`,
		accountID, agentID, contactID, string(raw))
	return err
}

// TeamNamesForInstance: primeiros nomes de quem tem acesso ativo ao numero (ferramenta
// consultar_equipe do cerebro). So nomes: nada de e-mail ou contato da equipe vai ao modelo.
func (s *Store) TeamNamesForInstance(ctx context.Context, accountID, instanceID string) ([]string, error) {
	if !omnichannelUUIDPattern.MatchString(instanceID) {
		return []string{}, nil
	}
	rows, err := s.pool.Query(ctx, `select distinct coalesce(nullif(u.nick, ''), u.display_name)
		from messaging.whatsapp_instance_user_grants g
		join core.users u on u.id=g.user_id and u.is_active
		where g.account_id=$1::uuid and g.instance_id=$2::uuid and g.is_active
		order by 1 limit 30`, accountID, instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out, rows.Err()
}

// FillContactNameIfEmpty grava o nome que a IA aprendeu na conversa e no contato, so onde o
// nome esta vazio. A mensagem da IA enviada em seguida leva a conversa atualizada pelo socket.
func (s *Store) FillContactNameIfEmpty(ctx context.Context, accountID, conversationID, name string) error {
	_, err := s.pool.Exec(ctx, `with conv as (
			update messaging.conversations set contact_name = $3, updated_at = now()
			where account_id = $1::uuid and id = $2::uuid and coalesce(btrim(contact_name), '') = ''
			returning contact_id
		)
		update messaging.contacts set name = $3, updated_at = now()
		where account_id = $1::uuid and id = (select contact_id from messaging.conversations
			where account_id = $1::uuid and id = $2::uuid)
		  and coalesce(btrim(name), '') = ''`, accountID, conversationID, name)
	return err
}
