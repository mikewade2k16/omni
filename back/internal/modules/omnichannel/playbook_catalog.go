package omnichannel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Catalogo do cerebro hibrido (passo 6, ferramenta direta, NAO RAG).
// Produto, preco e estoque mudam toda hora: o cerebro consulta a fonte na hora e a IA so
// pode citar o que veio daqui (o passo 9 confere precos). Fontes plug-and-play:
//   - static: itens guardados na propria fonte (catalogos de teste, lojas pequenas);
//   - http:   API do cliente, com URL de busca, cabecalho de autenticacao (segredo cifrado)
//             e mapa de campos, sem codigo novo por cliente.

// CatalogItem e o formato unico que o cerebro entende, venha de onde vier.
type CatalogItem struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Category    string            `json:"category,omitempty"`
	Description string            `json:"description,omitempty"`
	Price       float64           `json:"price"`
	Stock       *int              `json:"stock,omitempty"` // nil = a fonte nao informa
	URL         string            `json:"url,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

func (i CatalogItem) available() bool { return i.Stock == nil || *i.Stock > 0 }

// CatalogSearcher e a ferramenta que o motor chama. Implementacoes: static e http.
type CatalogSearcher interface {
	Search(ctx context.Context, query string, limit int) ([]CatalogItem, error)
}

const (
	catalogMaxItems     = 2000
	catalogMaxBody      = 2 << 20
	catalogHTTPTimeout  = 8 * time.Second
	catalogSearchMaxLen = 120
)

// ---------------------------------------------------------------- static

type staticCatalog struct{ items []CatalogItem }

// List devolve os itens da fonte (ferramenta "destaques" do cerebro).
func (c staticCatalog) List(limit int) []CatalogItem { return firstItems(c.items, limit) }

// Search pontua por palavra (sem acento): nome vale 3, categoria 2, resto 1.
func (c staticCatalog) Search(_ context.Context, query string, limit int) ([]CatalogItem, error) {
	tokens := catalogTokens(query)
	if len(tokens) == 0 {
		return []CatalogItem{}, nil
	}
	type hit struct {
		item  CatalogItem
		score int
	}
	hits := []hit{}
	for _, item := range c.items {
		name, category := foldText(item.Name), foldText(item.Category)
		rest := foldText(item.Description)
		for k, v := range item.Attributes {
			rest += " " + foldText(k) + " " + foldText(v)
		}
		score := 0
		for _, t := range tokens {
			switch {
			case strings.Contains(name, t):
				score += 3
			case strings.Contains(category, t):
				score += 2
			case strings.Contains(rest, t):
				score++
			}
		}
		if score > 0 {
			hits = append(hits, hit{item, score})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].score > hits[b].score })
	out := []CatalogItem{}
	for _, h := range hits {
		if len(out) == limit {
			break
		}
		out = append(out, h.item)
	}
	return out, nil
}

// catalogStopWords sao palavras que nao ajudam a achar produto.
var catalogStopWords = map[string]bool{"de": true, "da": true, "do": true, "um": true, "uma": true, "para": true,
	"pra": true, "com": true, "que": true, "tem": true, "voces": true, "quero": true, "o": true, "a": true, "e": true}

func catalogTokens(query string) []string {
	out := []string{}
	for _, t := range strings.Fields(foldText(query)) {
		if len([]rune(t)) >= 2 && !catalogStopWords[t] {
			out = append(out, t)
		}
	}
	return out
}

// foldText: minusculo, sem acento, so letras/numeros/espaco.
func foldText(raw string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(raw)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- http

// CatalogHTTPConfig descreve a API do cliente. searchUrl aceita {query} e {limit}.
// fields mapeia o formato do cliente para CatalogItem (caminho com ponto: "preco.valor").
type CatalogHTTPConfig struct {
	SearchURL  string            `json:"searchUrl"`
	AuthHeader string            `json:"authHeader"`
	ItemsPath  string            `json:"itemsPath"`
	Fields     map[string]string `json:"fields"`
}

var catalogFieldKeys = []string{"id", "name", "price", "stock", "category", "description", "url"}

type httpCatalog struct {
	cfg    CatalogHTTPConfig
	secret string
	client *http.Client
	// validate confere a URL antes do fetch (SSRF). Testes trocam por um no-op.
	validate func(ctx context.Context, raw string) error
}

func newHTTPCatalog(cfg CatalogHTTPConfig, secret string) httpCatalog {
	return httpCatalog{cfg: cfg, secret: secret, client: ssrfSafeClient(catalogHTTPTimeout), validate: validatePublicURL}
}

func (c httpCatalog) Search(ctx context.Context, query string, limit int) ([]CatalogItem, error) {
	target := strings.NewReplacer(
		"{query}", url.QueryEscape(truncateRunes(query, catalogSearchMaxLen)),
		"{limit}", strconv.Itoa(limit),
	).Replace(c.cfg.SearchURL)
	if err := c.validate(ctx, target); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("catalogo: url invalida")
	}
	req.Header.Set("Accept", "application/json")
	if c.cfg.AuthHeader != "" && c.secret != "" {
		req.Header.Set(c.cfg.AuthHeader, c.secret)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("catalogo: sem resposta da api")
	}
	defer resp.Body.Close() //nolint:errcheck // leitura ja concluida
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("catalogo: api respondeu %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, catalogMaxBody+1))
	if err != nil || len(body) > catalogMaxBody {
		return nil, fmt.Errorf("catalogo: resposta grande demais ou ilegivel")
	}
	items, err := mapCatalogResponse(body, c.cfg)
	if err != nil {
		return nil, err
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

// mapCatalogResponse aplica itemsPath e o mapa de campos. Campo ausente nao e erro;
// item sem id ou nome e ignorado (o cerebro nao cita o que nao consegue identificar).
func mapCatalogResponse(body []byte, cfg CatalogHTTPConfig) ([]CatalogItem, error) {
	var root any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("catalogo: resposta nao e json")
	}
	list, ok := jsonPath(root, cfg.ItemsPath).([]any)
	if !ok {
		return nil, fmt.Errorf("catalogo: lista de itens nao encontrada em %q", cfg.ItemsPath)
	}
	field := func(key string) string {
		if v := strings.TrimSpace(cfg.Fields[key]); v != "" {
			return v
		}
		return key
	}
	out := []CatalogItem{}
	for _, raw := range list {
		if len(out) == catalogMaxItems {
			break
		}
		item := CatalogItem{
			ID:          jsonString(jsonPath(raw, field("id"))),
			Name:        truncateRunes(jsonString(jsonPath(raw, field("name"))), 200),
			Category:    truncateRunes(jsonString(jsonPath(raw, field("category"))), 120),
			Description: truncateRunes(jsonString(jsonPath(raw, field("description"))), 600),
			URL:         truncateRunes(jsonString(jsonPath(raw, field("url"))), 500),
		}
		if price, ok := jsonNumber(jsonPath(raw, field("price"))); ok {
			item.Price = price
		}
		if stock, ok := jsonNumber(jsonPath(raw, field("stock"))); ok {
			n := int(stock)
			item.Stock = &n
		}
		if item.ID != "" && item.Name != "" {
			out = append(out, item)
		}
	}
	return out, nil
}

// jsonPath segue "a.b.c" num JSON decodificado; caminho vazio devolve a raiz.
func jsonPath(value any, path string) any {
	if strings.TrimSpace(path) == "" {
		return value
	}
	for _, part := range strings.Split(path, ".") {
		obj, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = obj[part]
	}
	return value
}

func jsonString(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// jsonNumber aceita numero ou texto ("199,90" e "199.90").
func jsonNumber(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case string:
		clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "R$"))
		if strings.Contains(clean, ",") { // formato brasileiro: 1.299,90
			clean = strings.ReplaceAll(strings.ReplaceAll(clean, ".", ""), ",", ".")
		}
		n, err := strconv.ParseFloat(clean, 64)
		return n, err == nil
	}
	return 0, false
}
