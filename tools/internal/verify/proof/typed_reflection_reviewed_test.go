package proof

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReviewedReflectionWalkerSources(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "compiler")
	for _, tc := range []struct{ file, key, name string }{
		{"internal/semantics/closure_environment_ast_v7.go",
			"tetra_language/compiler/internal/semantics.cloneClosureWorldV7", "cloneClosureWorldV7"},
		{"internal/lower/closure_aggregate_v10.go",
			"tetra_language/compiler/internal/lower.visitErasedCallExpressionsV10",
			"visitErasedCallExpressionsV10"},
		{"internal/semantics/owned_string_fixed_array_v10.go",
			"tetra_language/compiler/internal/semantics.cloneStringArrayNodesV10",
			"cloneStringArrayNodesV10"},
		{"compiler_surface_web_dev_session.go", "tetra_language/compiler.countASTStringLiteral",
			"countASTStringLiteral"},
		{"compiler_surface_web_dev_session.go", "tetra_language/compiler.countASTNumberLiteral",
			"countASTNumberLiteral"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, tc.file, raw, 0)
			if err != nil {
				t.Fatal(err)
			}
			pkg := &typedPackage{fset: fset, sources: map[string][]byte{tc.file: raw}}
			review := reviewedReflectionWalkers[tc.key]
			found := map[string]string{}
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					found[fn.Name.Name] = sourceNodeDigest(pkg, fn)
				}
			}
			if found[tc.name] != review.digest ||
				review.helper != "" && found[review.helper] != review.helperDigest {
				t.Fatal("reviewed walker or helper source changed")
			}
		})
	}
}

func TestReviewedReflectionCallbackFlow(t *testing.T) {
	const source = `package lower
func visitErasedCallExpressionsV10(int, func(int)) {}
func named(int) {}
func fixture(param func(int)) {
 var safe func(int)
 safe = func(int) {}
 visitErasedCallExpressionsV10(1, safe)
 visitErasedCallExpressionsV10(1, func(int) {})
 visitErasedCallExpressionsV10(1, named)
 visitErasedCallExpressionsV10(1, param)
 var changed func(int)
 changed = func(int) {}
 changed = param
 visitErasedCallExpressionsV10(1, changed)
}`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "callback.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := new(types.Config).Check("tetra_language/compiler/internal/lower", fset,
		[]*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	fn := file.Decls[2].(*ast.FuncDecl)
	parents := nodeParents(fn)
	var callbacks []ast.Expr
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && len(call.Args) == 2 {
			callbacks = append(callbacks, call.Args[1])
		}
		return true
	})
	want := []bool{true, true, true, false, false}
	if len(callbacks) != len(want) {
		t.Fatalf("callbacks = %d, want %d", len(callbacks), len(want))
	}
	for i, expr := range callbacks {
		if got := reviewedWalkerCallback(info, fn, parents, expr); got != want[i] {
			t.Errorf("callback %d: got %t, want %t", i, got, want[i])
		}
	}
}

func TestStandardErrorCanCarryReflectedProjectValue(t *testing.T) {
	type result struct{ CacheHits int }
	var err error = &json.UnsupportedValueError{Value: reflect.ValueOf(result{CacheHits: 7})}
	field := reflect.ValueOf(err).Elem().FieldByName("Value").Interface().(reflect.Value)
	if got := field.Interface().(result).CacheHits; got != 7 {
		t.Fatalf("reflected process field = %d", got)
	}
}
