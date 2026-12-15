package omnichannel

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Fotos e fichas dos produtos (messaging.catalog_media, migration 0350). A IA ve na consulta
// quais itens tem foto ou ficha e decide mandar (campo "anexos"); o codigo confere que o item
// foi consultado e que o arquivo existe, nao reenvia o que ja foi mandado e entrega pelo outbox.

const (
	catalogMediaImage    = "image"
	catalogMediaDocument = "document"
	playbookMaxAttach    = 2  // padrao quando o livro nao diz (maxAttachments = 0)
	playbookAttachCeil   = 10 // teto de seguranca: nao inundar a conversa
)

// CatalogMediaRef descreve o arquivo sem o conteudo (o conteudo so e lido na hora do envio).
type CatalogMediaRef struct {
	ID       string `json:"id"`
	ItemID   string `json:"itemId"`
	Kind     string `json:"kind"`
	MimeType string `json:"mimeType"`
	FileName string `json:"fileName"`
	Caption  string `json:"caption,omitempty"`
}

// playbookAttachCall e o pedido da IA: o item e o tipo (foto ou ficha).
type playbookAttachCall struct {
	Item string `json:"item"`
	Tipo string `json:"tipo"`
}

func (s *Store) CatalogMediaForItems(ctx context.Context, accountID, sourceID string, itemIDs []string) ([]CatalogMediaRef, error) {
	if len(itemIDs) == 0 || !omnichannelUUIDPattern.MatchString(sourceID) {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `select id::text, item_id, kind, mime_type, file_name, caption
		from messaging.catalog_media
		where account_id = $1::uuid and source_id = $2::uuid and item_id = any($3::text[])
		order by item_id, kind, position, created_at`, accountID, sourceID, itemIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogMediaRef{}
	for rows.Next() {
		var ref CatalogMediaRef
		if err := rows.Scan(&ref.ID, &ref.ItemID, &ref.Kind, &ref.MimeType, &ref.FileName, &ref.Caption); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// CatalogMediaData le o arquivo, sempre filtrado pela conta.
func (s *Store) CatalogMediaData(ctx context.Context, accountID, mediaID string) (CatalogMediaRef, []byte, error) {
	var ref CatalogMediaRef
	var data []byte
	err := s.pool.QueryRow(ctx, `select id::text, item_id, kind, mime_type, file_name, caption, data
		from messaging.catalog_media where account_id = $1::uuid and id = $2::uuid`, accountID, mediaID).
		Scan(&ref.ID, &ref.ItemID, &ref.Kind, &ref.MimeType, &ref.FileName, &ref.Caption, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return ref, nil, ErrNotFound
	}
	return ref, data, err
}

// mediaToolText resume para a IA o que cada item consultado tem para mandar.
func mediaToolText(refs []CatalogMediaRef) string {
	byItem := map[string][]string{}
	order := []string{}
	for _, ref := range refs {
		label := "foto"
		if ref.Kind == catalogMediaDocument {
			label = "ficha"
		}
		if _, seen := byItem[ref.ItemID]; !seen {
			order = append(order, ref.ItemID)
		}
		if !containsString(byItem[ref.ItemID], label) {
			byItem[ref.ItemID] = append(byItem[ref.ItemID], label)
		}
	}
	lines := []string{}
	for _, id := range order {
		lines = append(lines, fmt.Sprintf("- id=%s tem para mandar: %s", id, strings.Join(byItem[id], " e ")))
	}
	if len(lines) == 0 {
		return ""
	}
	return "anexos disponiveis:\n" + strings.Join(lines, "\n")
}

// attachProblems confere o pedido de anexos contra o que foi consultado.
func attachProblems(calls []playbookAttachCall, media map[string][]CatalogMediaRef, limit int) []string {
	problems := []string{}
	if len(calls) > limit {
		problems = append(problems, fmt.Sprintf("mande no maximo %d anexos por resposta", limit))
	}
	for _, call := range calls {
		if pickMedia(media[call.Item], call.Tipo).ID == "" {
			problems = append(problems, fmt.Sprintf("o item %q nao tem %s na consulta deste turno; use so anexos listados", call.Item, orDefault(call.Tipo, "anexo")))
		}
	}
	return problems
}

func pickMedia(refs []CatalogMediaRef, tipo string) CatalogMediaRef {
	kind := catalogMediaImage
	if tipo == "ficha" || tipo == "arquivo" {
		kind = catalogMediaDocument
	}
	for _, ref := range refs {
		if ref.Kind == kind {
			return ref
		}
	}
	return CatalogMediaRef{}
}

// resolveAttachments troca o pedido pelos arquivos, sem repetir o que a pessoa ja recebeu.
func resolveAttachments(calls []playbookAttachCall, media map[string][]CatalogMediaRef, sent []string, limit int) []CatalogMediaRef {
	out := []CatalogMediaRef{}
	for _, call := range calls {
		ref := pickMedia(media[call.Item], call.Tipo)
		if ref.ID == "" || containsString(sent, ref.ID) || len(out) >= limit {
			continue
		}
		sent = append(sent, ref.ID)
		out = append(out, ref)
	}
	return out
}

func appendSentMedia(sent []string, refs []CatalogMediaRef) []string {
	out := append([]string{}, sent...)
	for _, ref := range refs {
		if !containsString(out, ref.ID) {
			out = append(out, ref.ID)
		}
	}
	if len(out) > 40 {
		out = out[len(out)-40:]
	}
	return out
}

// maxAttachments: quantos anexos por resposta o livro permite (painel, bloco Conversa).
func maxAttachments(cfg PlaybookConfig) int {
	if cfg.MaxAttachments < 1 || cfg.MaxAttachments > playbookAttachCeil {
		return playbookMaxAttach
	}
	return cfg.MaxAttachments
}
