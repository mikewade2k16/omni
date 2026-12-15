package omnichannel

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// packageSymbols indexa as funcoes e metodos de cada arquivo (nao-teste) do pacote.
func packageSymbols(t *testing.T) map[string]map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	out := map[string]map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		symbols := map[string]bool{}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			symbol := fn.Name.Name
			if fn.Recv != nil && len(fn.Recv.List) == 1 {
				recv := fn.Recv.List[0].Type
				if star, isStar := recv.(*ast.StarExpr); isStar {
					recv = star.X
				}
				if ident, isIdent := recv.(*ast.Ident); isIdent {
					symbol = ident.Name + "." + symbol
				}
			}
			symbols[symbol] = true
		}
		out[name] = symbols
	}
	return out
}

func TestBrainMapCodeReferencesExist(t *testing.T) {
	symbols := packageSymbols(t)
	for _, node := range BuildBrainMap().Nodes {
		for _, code := range node.Code {
			fileSymbols, ok := symbols[code.File]
			if !ok {
				t.Errorf("no %s: arquivo %s nao existe no pacote", node.ID, code.File)
				continue
			}
			if !fileSymbols[code.Symbol] {
				t.Errorf("no %s: %s nao declara %s (o fluxo mudou? atualize o mapa)", node.ID, code.File, code.Symbol)
			}
		}
	}
}

func TestBrainMapGraphIsConsistent(t *testing.T) {
	m := BuildBrainMap()
	lanes := map[string]bool{}
	for _, lane := range m.Lanes {
		lanes[lane.ID] = true
	}
	kinds := map[string]bool{"start": true, "step": true, "decision": true, "prompt": true, "tool": true, "outcome": true}
	tones := map[string]bool{"flow": true, "yes": true, "no": true, "human": true, "parallel": true}
	live := map[string]bool{}
	for _, key := range brainLiveKeys {
		live[key] = true
	}
	nodes := map[string]BrainMapNode{}
	for _, node := range m.Nodes {
		if _, dup := nodes[node.ID]; dup {
			t.Errorf("no duplicado: %s", node.ID)
		}
		nodes[node.ID] = node
		if !lanes[node.Lane] || !kinds[node.Kind] || strings.TrimSpace(node.Summary) == "" {
			t.Errorf("no invalido: %+v", node)
		}
		if node.Live != "" && !live[node.Live] {
			t.Errorf("no %s usa status desconhecido %q", node.ID, node.Live)
		}
	}
	incoming, outgoing := map[string]int{}, map[string]int{}
	for _, e := range m.Edges {
		if _, ok := nodes[e.From]; !ok {
			t.Errorf("aresta de no inexistente: %+v", e)
		}
		if _, ok := nodes[e.To]; !ok {
			t.Errorf("aresta para no inexistente: %+v", e)
		}
		if !tones[e.Tone] {
			t.Errorf("tom invalido: %+v", e)
		}
		incoming[e.To]++
		outgoing[e.From]++
	}
	for id, node := range nodes {
		if node.Kind != "start" && incoming[id] == 0 {
			t.Errorf("no %s nao tem entrada", id)
		}
		if node.Kind != "outcome" && outgoing[id] == 0 {
			t.Errorf("no %s nao tem saida", id)
		}
		if node.Kind == "decision" && outgoing[id] < 2 {
			t.Errorf("decisao %s precisa de ao menos dois caminhos", id)
		}
	}
}
