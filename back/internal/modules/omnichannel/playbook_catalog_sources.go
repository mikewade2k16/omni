package omnichannel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikewade2k16/lista-da-vez/back/internal/modules/auth"
	"github.com/mikewade2k16/lista-da-vez/back/internal/platform/secretbox"
)

// Fontes de catalogo (messaging.catalog_sources, migration 0347). CRUD por conta, permissao
// omnichannel.agents.manage. O segredo da API do cliente e so de escrita: o painel ve os
// 4 ultimos caracteres, nunca o valor. Outra conta => 404 (nunca 403, nao revela existencia).

type CatalogSourceView struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Kind        string             `json:"kind"`
	Config      *CatalogHTTPConfig `json:"config,omitempty"`
	Items       []CatalogItem      `json:"items"`
	ItemCount   int                `json:"itemCount"`
	HasSecret   bool               `json:"hasSecret"`
	SecretLast4 string             `json:"secretLast4,omitempty"`
	Enabled     bool               `json:"enabled"`
	Store       CatalogStore       `json:"store"`
	Revision    int                `json:"revision"`
	UpdatedAt   time.Time          `json:"updatedAt"`
}

// CatalogSourceInput: criar envia tudo; editar envia so o que muda (ponteiros).
// Secret "" apaga o segredo; ausente mantem.
type CatalogSourceInput struct {
	Name    *string            `json:"name"`
	Kind    string             `json:"kind"`
	Config  *CatalogHTTPConfig `json:"config"`
	Items   *[]CatalogItem     `json:"items"`
	Secret  *string            `json:"secret"`
	Enabled *bool              `json:"enabled"`
	Store   *CatalogStore      `json:"store"`
}

type catalogSourceRow struct {
	CatalogSourceView
	SecretCiphertext string
}

var catalogHeaderPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,60}$`)

const catalogSourceCols = `id::text,name,kind,config,items,coalesce(secret_ciphertext,''),coalesce(secret_last4,''),enabled,store,revision,updated_at`

func scanCatalogSource(row rowScanner) (catalogSourceRow, error) {
	var out catalogSourceRow
	var config, items, store []byte
	err := row.Scan(&out.ID, &out.Name, &out.Kind, &config, &items, &out.SecretCiphertext, &out.SecretLast4,
		&out.Enabled, &store, &out.Revision, &out.UpdatedAt)
	if err != nil {
		return out, err
	}
	out.Items = []CatalogItem{}
	_ = json.Unmarshal(items, &out.Items) //nolint:errcheck // gravado validado pelo proprio servico
	if out.Kind == "http" {
		cfg := CatalogHTTPConfig{}
		_ = json.Unmarshal(config, &cfg) //nolint:errcheck // idem
		out.Config = &cfg
	}
	_ = json.Unmarshal(store, &out.Store) //nolint:errcheck // idem
	out.ItemCount = len(out.Items)
	out.HasSecret = out.SecretCiphertext != ""
	return out, nil
}

// ---------------------------------------------------------------- store

func (s *Store) ListCatalogSources(ctx context.Context, accountID string) ([]catalogSourceRow, error) {
	rows, err := s.pool.Query(ctx, `select `+catalogSourceCols+` from messaging.catalog_sources
		where account_id=$1::uuid order by lower(name),id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []catalogSourceRow{}
	for rows.Next() {
		row, err := scanCatalogSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) GetCatalogSource(ctx context.Context, accountID, id string) (catalogSourceRow, error) {
	row, err := scanCatalogSource(s.pool.QueryRow(ctx, `select `+catalogSourceCols+`
		from messaging.catalog_sources where account_id=$1::uuid and id=$2::uuid`, accountID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	return row, err
}

// SaveCatalogSource cria (id vazio) ou atualiza; secret nil mantem o atual.
func (s *Store) SaveCatalogSource(ctx context.Context, accountID, userID, id string, v catalogSourceRow, secret *[2]string) (catalogSourceRow, error) {
	config, err := json.Marshal(v.Config)
	if err != nil || v.Config == nil {
		config = []byte(`{}`)
	}
	items, err := json.Marshal(v.Items)
	if err != nil {
		return catalogSourceRow{}, err
	}
	store, err := json.Marshal(v.Store)
	if err != nil {
		return catalogSourceRow{}, err
	}
	keepSecret := secret == nil
	cipher, last4 := "", ""
	if secret != nil {
		cipher, last4 = secret[0], secret[1]
	}
	var row catalogSourceRow
	if id == "" {
		row, err = scanCatalogSource(s.pool.QueryRow(ctx, `insert into messaging.catalog_sources
			(account_id,name,kind,config,items,secret_ciphertext,secret_last4,enabled,created_by,store)
			values ($1::uuid,$2,$3,$4,$5,nullif($6,''),nullif($7,''),$8,nullif($9,'')::uuid,$10)
			returning `+catalogSourceCols, accountID, v.Name, v.Kind, config, items, cipher, last4, v.Enabled, userID, store))
	} else {
		row, err = scanCatalogSource(s.pool.QueryRow(ctx, `update messaging.catalog_sources set
			name=$3,config=$4,items=$5,enabled=$6,store=$10,revision=revision+1,updated_at=now(),
			secret_ciphertext=case when $7 then secret_ciphertext else nullif($8,'') end,
			secret_last4=case when $7 then secret_last4 else nullif($9,'') end
			where account_id=$1::uuid and id=$2::uuid returning `+catalogSourceCols,
			accountID, id, v.Name, config, items, v.Enabled, keepSecret, cipher, last4, store))
	}
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return row, ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return row, ErrConflict
	}
	return row, err
}

func (s *Store) DeleteCatalogSource(ctx context.Context, accountID, id string) error {
	result, err := s.pool.Exec(ctx, `delete from messaging.catalog_sources where account_id=$1::uuid and id=$2::uuid`, accountID, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------- service

func (s *AIService) ListCatalogSources(ctx context.Context, accountID string, p auth.Principal) ([]CatalogSourceView, error) {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return nil, err
	}
	rows, err := s.store.ListCatalogSources(ctx, accountID)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogSourceView, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.CatalogSourceView)
	}
	return out, nil
}

func (s *AIService) SaveCatalogSource(ctx context.Context, accountID string, p auth.Principal, id string, in CatalogSourceInput) (CatalogSourceView, error) {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return CatalogSourceView{}, err
	}
	base := catalogSourceRow{CatalogSourceView: CatalogSourceView{Kind: in.Kind, Enabled: true, Items: []CatalogItem{}}}
	if id != "" {
		if !omnichannelUUIDPattern.MatchString(id) {
			return CatalogSourceView{}, ErrNotFound
		}
		current, err := s.store.GetCatalogSource(ctx, accountID, id)
		if err != nil {
			return CatalogSourceView{}, err
		}
		base = current
	}
	next, err := applyCatalogInput(ctx, base, in)
	if err != nil {
		return CatalogSourceView{}, err
	}
	var secret *[2]string
	if in.Secret != nil {
		secret = &[2]string{"", ""}
		if raw := strings.TrimSpace(*in.Secret); raw != "" {
			if len(raw) > 4096 || s.box == nil {
				return CatalogSourceView{}, fmt.Errorf("%w: segredo invalido", ErrValidation)
			}
			cipher, err := s.box.Encrypt(raw)
			if err != nil {
				return CatalogSourceView{}, err
			}
			secret = &[2]string{cipher, secretbox.Mask(raw).Last4}
		}
	}
	row, err := s.store.SaveCatalogSource(ctx, accountID, p.UserID, id, next, secret)
	if err != nil {
		return CatalogSourceView{}, err
	}
	return row.CatalogSourceView, nil
}

// applyCatalogInput valida e mescla o pedido na fonte atual.
func applyCatalogInput(ctx context.Context, row catalogSourceRow, in CatalogSourceInput) (catalogSourceRow, error) {
	if in.Name != nil {
		row.Name = strings.TrimSpace(*in.Name)
	}
	if n := len([]rune(row.Name)); n < 1 || n > 80 {
		return row, fmt.Errorf("%w: nome deve ter de 1 a 80 caracteres", ErrValidation)
	}
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	if in.Store != nil {
		store, err := normalizeCatalogStore(*in.Store)
		if err != nil {
			return row, err
		}
		row.Store = store
	}
	switch row.Kind {
	case "static":
		if in.Items != nil {
			items, err := normalizeCatalogItems(*in.Items)
			if err != nil {
				return row, err
			}
			row.Items = items
		}
		row.Config = nil
	case "http":
		if in.Config != nil {
			cfg, err := normalizeCatalogHTTPConfig(ctx, *in.Config)
			if err != nil {
				return row, err
			}
			row.Config = &cfg
		}
		if row.Config == nil {
			return row, fmt.Errorf("%w: informe a url de busca da api", ErrValidation)
		}
		row.Items = []CatalogItem{}
	default:
		return row, fmt.Errorf("%w: tipo deve ser http ou static", ErrValidation)
	}
	return row, nil
}

func normalizeCatalogItems(items []CatalogItem) ([]CatalogItem, error) {
	if len(items) > catalogMaxItems {
		return nil, fmt.Errorf("%w: no maximo %d itens", ErrValidation, catalogMaxItems)
	}
	seen := map[string]bool{}
	out := make([]CatalogItem, 0, len(items))
	for i, item := range items {
		item.ID = truncateRunes(strings.TrimSpace(item.ID), 80)
		item.Name = truncateRunes(strings.TrimSpace(item.Name), 200)
		item.Category = truncateRunes(strings.TrimSpace(item.Category), 120)
		item.Description = truncateRunes(strings.TrimSpace(item.Description), 600)
		item.URL = truncateRunes(strings.TrimSpace(item.URL), 500)
		if item.ID == "" || item.Name == "" || item.Price < 0 || seen[item.ID] || len(item.Attributes) > 20 {
			return nil, fmt.Errorf("%w: item %d precisa de id unico, nome e preco >= 0", ErrValidation, i+1)
		}
		seen[item.ID] = true
		out = append(out, item)
	}
	return out, nil
}

func normalizeCatalogHTTPConfig(ctx context.Context, cfg CatalogHTTPConfig) (CatalogHTTPConfig, error) {
	cfg.SearchURL = strings.TrimSpace(cfg.SearchURL)
	cfg.AuthHeader = strings.TrimSpace(cfg.AuthHeader)
	cfg.ItemsPath = strings.TrimSpace(cfg.ItemsPath)
	if len(cfg.SearchURL) > 500 || !strings.Contains(cfg.SearchURL, "{query}") {
		return cfg, fmt.Errorf("%w: a url de busca precisa conter {query}", ErrValidation)
	}
	probe := strings.NewReplacer("{query}", "teste", "{limit}", "1").Replace(cfg.SearchURL)
	if err := validatePublicURL(ctx, probe); err != nil {
		return cfg, fmt.Errorf("%w: a url precisa ser publica (http ou https)", ErrValidation)
	}
	if cfg.AuthHeader != "" && !catalogHeaderPattern.MatchString(cfg.AuthHeader) {
		return cfg, fmt.Errorf("%w: nome do cabecalho invalido", ErrValidation)
	}
	if len(cfg.ItemsPath) > 120 || len(cfg.Fields) > len(catalogFieldKeys) {
		return cfg, fmt.Errorf("%w: mapeamento invalido", ErrValidation)
	}
	for key, path := range cfg.Fields {
		if !containsString(catalogFieldKeys, key) || len(path) > 120 {
			return cfg, fmt.Errorf("%w: campo %q nao existe no catalogo", ErrValidation, key)
		}
	}
	return cfg, nil
}

func (s *AIService) DeleteCatalogSource(ctx context.Context, accountID string, p auth.Principal, id string) error {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return err
	}
	if !omnichannelUUIDPattern.MatchString(id) {
		return ErrNotFound
	}
	return s.store.DeleteCatalogSource(ctx, accountID, id)
}

// SearchCatalogSource e o botao "testar busca" do painel: mesma ferramenta que o cerebro usa.
func (s *AIService) SearchCatalogSource(ctx context.Context, accountID string, p auth.Principal, id, query string) ([]CatalogItem, error) {
	if err := s.requireAgentPerm(ctx, accountID, p, "omnichannel.agents.manage"); err != nil {
		return nil, err
	}
	searcher, err := s.catalogSearcher(ctx, accountID, id)
	if err != nil {
		return nil, err
	}
	if searcher == nil {
		return nil, fmt.Errorf("%w: fonte desligada", ErrValidation)
	}
	items, err := searcher.Search(ctx, query, 10)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrValidation, err.Error())
	}
	return items, nil
}

// catalogSearcher monta a ferramenta da fonte. Fonte desligada => nil (sem catalogo).
func (s *AIService) catalogSearcher(ctx context.Context, accountID, id string) (CatalogSearcher, error) {
	searcher, _, err := s.catalogSource(ctx, accountID, id)
	return searcher, err
}

// catalogSource devolve a ferramenta de busca e o perfil da loja da fonte.
func (s *AIService) catalogSource(ctx context.Context, accountID, id string) (CatalogSearcher, CatalogStore, error) {
	if !omnichannelUUIDPattern.MatchString(id) {
		return nil, CatalogStore{}, ErrNotFound
	}
	row, err := s.store.GetCatalogSource(ctx, accountID, id)
	if err != nil || !row.Enabled {
		return nil, CatalogStore{}, err
	}
	if row.Kind == "static" {
		return staticCatalog{items: row.Items}, row.Store, nil
	}
	secret := ""
	if row.SecretCiphertext != "" && s.box != nil {
		raw, err := s.box.Decrypt(row.SecretCiphertext)
		if err != nil {
			return nil, CatalogStore{}, fmt.Errorf("%w: segredo da api ilegivel; cadastre de novo", ErrValidation)
		}
		secret = raw
	}
	return newHTTPCatalog(*row.Config, secret), row.Store, nil
}
