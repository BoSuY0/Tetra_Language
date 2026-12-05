package compiler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// The P3 compiler origin is unselected: it refuses an incomplete checked
// transaction, and no production compiler file creates or links one.
func TestAsyncAuthorityOriginV3StaysUnselected(t *testing.T) {
	t.Parallel()
	receipt, err := prepareCompilerAsyncAuthorityOriginV3(compilerAsyncAuthorityInputV3{})
	if err == nil || receipt != nil ||
		!strings.Contains(err.Error(), "checked transaction is absent") {
		t.Fatalf("prepare = %v, %v; want absent transaction refusal", receipt, err)
	}
	var none *compilerAsyncAuthorityOriginV3
	if _, _, err := none.linkSourceV3(compilerAsyncAuthorityInputV3{}); err == nil {
		t.Fatal("absent async authority receipt produced a link source")
	}
	packages, err := parser.ParseDir(token.NewFileSet(), ".", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	guarded := map[string]bool{
		"prepareCompilerAsyncAuthorityOriginV3": true,
		"linkSourceV3":                          true,
	}
	files := 0
	for _, pkg := range packages {
		for name, file := range pkg.Files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			files++
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				var callee string
				switch fn := call.Fun.(type) {
				case *ast.Ident:
					callee = fn.Name
				case *ast.SelectorExpr:
					callee = fn.Sel.Name
				}
				if guarded[callee] {
					t.Errorf("%s calls unselected P3 origin entry %s", name, callee)
				}
				return true
			})
		}
	}
	if files == 0 {
		t.Fatal("scan found no production compiler files")
	}
}
