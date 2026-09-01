package buildreports

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestDropStmtTraversesActorTransferCall(t *testing.T) {
	checked := &semantics.CheckedProgram{
		Funcs: []semantics.CheckedFunc{{
			Name: "main",
			Decl: &frontend.FuncDecl{Body: []frontend.Stmt{
				&frontend.DropStmt{Value: &frontend.CallExpr{
					Name: "core.send",
					Args: []frontend.Expr{
						frontend.NewDecimalNumberExpr(frontend.Position{}, 1),
						frontend.NewDecimalNumberExpr(frontend.Position{}, 2),
					},
				}},
			}},
		}},
	}

	report := BuildActorTransferReport(checked, "linux-x64")
	if len(report.Sends) != 1 {
		t.Fatalf("send rows = %#v, want one nested drop call", report.Sends)
	}
}

func TestDropStmtTraversesBoundsIndex(t *testing.T) {
	pos := frontend.Position{File: "main.tetra", Line: 7, Col: 9}
	reasons := map[boundsLeftReasonKey]string{}
	builder := boundsLeftReasonBuilder{
		function: "main",
		reasons:  reasons,
	}
	ctx := boundsLeftReasonContext{
		missingLowerBoundGuards: []boundsBranchGuard{{Base: "xs", Index: "i"}},
	}
	builder.walkBoundsReasonStmts([]frontend.Stmt{
		&frontend.DropStmt{Value: &frontend.IndexExpr{
			At:    pos,
			Base:  &frontend.IdentExpr{Name: "xs"},
			Index: &frontend.IdentExpr{Name: "i"},
		}},
	}, ctx)

	key := boundsLeftReasonKeyFor("main", pos)
	if got := reasons[key]; got != "left_missing_non_negative_lower_bound" {
		t.Fatalf("bounds reason = %q, want drop expression index reason", got)
	}
}
