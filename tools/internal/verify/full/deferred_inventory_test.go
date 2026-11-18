package full

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The tiered fixtures either run directly in a test, or are table callbacks.
// Bind their current Go names to the explicitly listed historical cases.
func TestDeferredSoakInventoryMatchesSources(t *testing.T) {
	root, inventory := readTestInventory(t)
	dir := filepath.Join(root, "compiler/tests/memory")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	functions := make(map[string]*ast.FuncDecl)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, entry.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil {
				functions[fn.Name.Name] = fn
			}
		}
	}
	isTiered := func(fn *ast.FuncDecl) bool {
		return fn != nil && callsName(fn.Body, "soakSourceV19") &&
			callsName(fn.Body, "runTieredSoakRSSV19")
	}
	var expected []string
	for name, fn := range functions {
		if !strings.HasPrefix(name, "Test") {
			continue
		}
		prefix := "./compiler/tests/memory/" + name
		var cases []string
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			value, ok := node.(*ast.CompositeLit)
			if !ok {
				return true
			}
			var rowName, callback string
			var rowSource ast.Expr
			for _, element := range value.Elts {
				field, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := field.Key.(*ast.Ident)
				if !ok {
					continue
				}
				switch key.Name {
				case "name":
					if str, ok := field.Value.(*ast.BasicLit); ok && str.Kind == token.STRING {
						rowName, _ = strconv.Unquote(str.Value)
					}
				case "run":
					if ident, ok := field.Value.(*ast.Ident); ok {
						callback = ident.Name
					}
				case "source":
					rowSource = field.Value
				}
			}
			if rowName != "" && (isTiered(functions[callback]) ||
				(isTiered(fn) && rowSource != nil && callsName(rowSource, "soakSourceV19"))) {
				cases = append(cases, prefix+"/"+rowName)
			}
			return true
		})
		if isTiered(fn) && len(cases) == 0 {
			cases = append(cases, prefix)
		}
		expected = append(expected, cases...)
	}
	var actual []string
	for _, leg := range inventory.Legs {
		if leg.ID == "cold.sharded-historical-soaks" {
			actual = append(actual, leg.Cases...)
			if leg.DeferredBasis == "" || leg.NativePlanBasis == "" ||
				leg.NativePlanDeferredCases == nil ||
				len(leg.NativePlanDeferredCases) != 0 {
				t.Fatal("deferred-case basis or empty native-plan class is missing")
			}
		}
	}
	sort.Strings(actual)
	sort.Strings(expected)
	if len(expected) == 0 || !reflect.DeepEqual(actual, expected) {
		t.Fatalf("deferred cases differ: got %v; want %v", actual, expected)
	}
}

func callsName(node ast.Node, name string) bool {
	found := false
	ast.Inspect(node, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if ok {
			if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}
