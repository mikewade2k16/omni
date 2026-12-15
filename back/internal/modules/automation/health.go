package automation

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// Saude do WhatsApp do robo para a observabilidade (amostra source='automation', regra
// automation_whatsapp_down). Caso real de 2026-12-12: a sessao da WAHA ficou FAILED
// ("Client outdated") e nada avisou. Somente leitura: nao grava status no canal.

const (
	healthStatusTimeout = 5 * time.Second
	healthMaxChannels   = 500
	// HealthCheckUnreachable: a API nao alcancou a WAHA (o erro cru nunca sai daqui).
	HealthCheckUnreachable = "unreachable"
)

// HealthSession e o estado de uma sessao fisica da WAHA. Com a WAHA Core todas as contas
// dividem a sessao "default", entao RobotOn vale se o robo de QUALQUER conta esta ligado.
type HealthSession struct {
	Session    string `json:"session"`
	RobotOn    bool   `json:"robotOn"`
	Accounts   int    `json:"accounts"`
	Status     string `json:"status"`
	CheckError string `json:"checkError,omitempty"`
}

type channelHealthRow struct {
	SessionName      string
	AutomationStatus string
}

// ListChannelHealth lista o canal e o estado do robo de cada automacao padrao. Leitura de
// plataforma (sem dado de cliente): so nome de sessao e status.
func (s *Store) ListChannelHealth(ctx context.Context) ([]channelHealthRow, error) {
	rows, err := s.pool.Query(ctx, `
		select c.session_name, a.status
		from automation.automations a
		join automation.channels c on c.automation_id = a.id
		where a.slug = $1
		order by a.account_id
		limit $2`, defaultSlug, healthMaxChannels)
	if err != nil {
		return nil, fmt.Errorf("automation health channels: %w", err)
	}
	defer rows.Close()
	var out []channelHealthRow
	for rows.Next() {
		var row channelHealthRow
		if err := rows.Scan(&row.SessionName, &row.AutomationStatus); err != nil {
			return nil, fmt.Errorf("automation health channels: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// HealthSnapshot consulta a WAHA uma vez por sessao fisica.
func (s *Service) HealthSnapshot(ctx context.Context) ([]HealthSession, error) {
	rows, err := s.store.ListChannelHealth(ctx)
	if err != nil {
		return nil, err
	}
	bySession := map[string]*HealthSession{}
	for _, row := range rows {
		name := s.sessionName(Channel{SessionName: row.SessionName})
		if name == "" {
			continue
		}
		item, ok := bySession[name]
		if !ok {
			item = &HealthSession{Session: name}
			bySession[name] = item
		}
		item.Accounts++
		item.RobotOn = item.RobotOn || row.AutomationStatus == statusActive
	}
	out := make([]HealthSession, 0, len(bySession))
	for _, item := range bySession {
		checkCtx, cancel := context.WithTimeout(ctx, healthStatusTimeout)
		status, _, err := s.waha.Status(checkCtx, item.Session)
		cancel()
		if err != nil {
			item.CheckError = HealthCheckUnreachable
		} else {
			item.Status = status
		}
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Session < out[j].Session })
	return out, nil
}
