package deps

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestDropStmtCollectsExternalCalleeDependency(t *testing.T) {
	checked := &semantics.CheckedProgram{Funcs: []semantics.CheckedFunc{{
		Module: "app.main",
		Decl: &frontend.FuncDecl{Body: []frontend.Stmt{
			&frontend.DropStmt{Value: &frontend.CallExpr{Name: "lib.memory.make"}},
		}},
	}}}

	got := CollectExternalCalleesByModule(checked)
	if _, ok := got["app.main"]["lib.memory.make"]; !ok {
		t.Fatalf("app.main deps = %#v, want drop operand callee", got["app.main"])
	}
}

func TestDropStmtCollectsExternalTypeDependency(t *testing.T) {
	checked := &semantics.CheckedProgram{Funcs: []semantics.CheckedFunc{{
		Module: "app.main",
		Decl: &frontend.FuncDecl{Body: []frontend.Stmt{
			&frontend.DropStmt{Value: &frontend.StructLitExpr{
				Type: frontend.TypeRef{Name: "lib.memory.Owner"},
			}},
		}},
	}}}

	got := CollectExternalTypesByModule(checked)
	if _, ok := got["app.main"]["lib.memory.Owner"]; !ok {
		t.Fatalf("app.main type deps = %#v, want drop operand type", got["app.main"])
	}
}
