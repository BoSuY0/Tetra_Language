package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// Only the reserved observe put at the exact position names a restore root.
func TestCollectionEnumBorrowRestoreRootV18(t *testing.T) {
	at := frontend.Position{Line: 4, Col: 7}
	put := func(value string, pos frontend.Position) frontend.Stmt {
		return &frontend.AssignStmt{At: pos, Target: &frontend.IndexExpr{At: pos,
			Base:  &frontend.IdentExpr{At: pos, Name: "values"},
			Index: &frontend.NumberExpr{At: pos}},
			Value: &frontend.IdentExpr{At: pos, Name: value}}
	}
	nested := &frontend.IfStmt{Then: []frontend.Stmt{put("__v7_closure_observe_4_18_0", at)}}
	if got := collectionEnumBorrowRestoreRootV18([]frontend.Stmt{nested}, at); got != "values" {
		t.Fatalf("restore root = %q", got)
	}
	for _, body := range [][]frontend.Stmt{
		{put("held", at)},
		{put("__v7_closure_observe_4_18_0", frontend.Position{Line: 4, Col: 8})},
	} {
		if got := collectionEnumBorrowRestoreRootV18(body, at); got != "" {
			t.Fatalf("unexpected restore root %q", got)
		}
	}
}
