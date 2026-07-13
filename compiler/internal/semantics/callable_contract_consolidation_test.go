package semantics

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestCallableCaptureClassifierProductionCallSites(t *testing.T) {
	root := filepath.Join("..", "..", "internal", "semantics")
	matches, err := filepath.Glob(filepath.Join(root, "*.go"))
	if err != nil {
		t.Fatalf("glob semantics sources: %v", err)
	}
	if len(matches) == 0 {
		t.Fatalf("no semantics sources matched %s", root)
	}

	allowed := map[string]bool{
		"classifyCallableEscapeForClosureConstruction": true,
		"configureClosureCaptures":                     true,
	}
	var unexpected []string
	for _, path := range matches {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				name, ok := call.Fun.(*ast.Ident)
				if !ok || name.Name != "classifyCallableEscape" {
					return true
				}
				if allowed[fn.Name.Name] {
					return true
				}
				pos := fset.Position(call.Pos())
				unexpected = append(
					unexpected,
					pos.String()+": direct classifyCallableEscape call in "+fn.Name.Name,
				)
				return true
			})
		}
	}
	if len(unexpected) > 0 {
		t.Fatalf(
			"classifyCallableEscape must only run during closure construction analysis:\n%s",
			strings.Join(unexpected, "\n"),
		)
	}
}

func TestCallableABIConstantsUnchanged(t *testing.T) {
	if FnPtrEnvSlotCount != 8 {
		t.Fatalf("FnPtrEnvSlotCount = %d, want 8", FnPtrEnvSlotCount)
	}
	if FnPtrSlotCount != 9 {
		t.Fatalf("FnPtrSlotCount = %d, want 9", FnPtrSlotCount)
	}
	if CallableHandleSlotCount != 4 {
		t.Fatalf("CallableHandleSlotCount = %d, want 4", CallableHandleSlotCount)
	}
}

func TestCallableContractConsolidationClosureConstructionStoresContract(t *testing.T) {
	captureNames := []string{"a0", "a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8"}
	locals := make(map[string]LocalInfo, len(captureNames))
	for i, name := range captureNames {
		locals[name] = LocalInfo{
			Base:      i,
			SlotCount: 1,
			TypeName:  "i32",
		}
	}
	types := map[string]*TypeInfo{
		"i32": &TypeInfo{Name: "i32", Kind: TypeI32, SlotCount: 1},
	}
	closure := &frontend.ClosureExpr{
		At:   frontend.Position{Line: 10, Col: 5},
		Name: "worker",
		Decl: &frontend.FuncDecl{
			Pos:        frontend.Position{Line: 10, Col: 5},
			Name:       "worker",
			Closure:    true,
			ReturnType: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "i32"},
			Params: []frontend.ParamDecl{{
				At:   frontend.Position{Line: 10, Col: 12},
				Name: "x",
				Type: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "i32"},
			}},
			Body: []frontend.Stmt{&frontend.ReturnStmt{
				At:    frontend.Position{Line: 11, Col: 9},
				Value: captureExpression(captureNames),
			}},
		},
	}
	funcs := map[string]FuncSig{
		"app.worker": {
			ParamNames:  []string{"x"},
			ParamTypes:  []string{"i32"},
			ParamSlots:  1,
			ReturnType:  "i32",
			ReturnSlots: 1,
		},
	}

	if err := configureClosureCaptures(
		closure,
		locals,
		funcs,
		types,
		"app",
		callableBoundaryReturn,
		true,
		"function-typed return",
	); err != nil {
		t.Fatalf("configureClosureCaptures: %v", err)
	}
	contract := funcs["app.worker"].CallableContract
	if contract == nil {
		t.Fatalf("CallableContract was not stored on closure FuncSig")
	}
	if got := len(contract.Captures); got != len(captureNames) {
		t.Fatalf(
			"contract captures = %d, want %d: %#v",
			got,
			len(captureNames),
			contract.Captures,
		)
	}
	if got := CallableEscapeKind(contract.EscapeKind); got != CallableEscapeHeap {
		t.Fatalf("contract escape kind = %q, want %q", got, CallableEscapeHeap)
	}
	if !contract.HandleValue {
		t.Fatalf("contract HandleValue = false, want true for 9-slot capture")
	}
	if got := contract.Symbol; got != "app.worker" {
		t.Fatalf("contract symbol = %q, want app.worker", got)
	}
}

func captureExpression(names []string) frontend.Expr {
	var expr frontend.Expr
	for i, name := range names {
		ident := &frontend.IdentExpr{
			At:   frontend.Position{Line: 11, Col: 16 + i},
			Name: name,
		}
		if expr == nil {
			expr = ident
			continue
		}
		expr = &frontend.BinaryExpr{
			At:    ident.At,
			Op:    frontend.TokenPlus,
			Left:  expr,
			Right: ident,
		}
	}
	return expr
}
