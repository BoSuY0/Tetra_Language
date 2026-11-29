package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// The restore pass binds a returned observation to a result local, puts each
// observe local back into its borrowed slot, then returns the local. The
// synthetic statements sit inside the `return` keyword, and only those puts
// satisfy the checker predicate.
func TestCollectionEnumBorrowRestoreShapeV18(t *testing.T) {
	at := func(col int) frontend.Position { return frontend.Position{Line: 4, Col: col} }
	observe := closureNamespaceV7 + "observe_4_18_0"
	let := &frontend.LetStmt{At: at(12), Name: observe, Value: &frontend.IndexExpr{
		At:   at(12),
		Base: &frontend.IdentExpr{At: at(12), Name: "values"}, Index: &frontend.IdentExpr{
			At: at(19), Name: "k"},
	}}
	ret := &frontend.ReturnStmt{At: at(5), Value: &frontend.CallExpr{At: at(12), Name: "invoke"}}
	fn := &frontend.FuncDecl{Name: "run",
		ReturnType: frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "Int"}}
	restore := &collectionEnumBorrowRestoreV18{fn: fn, borrowed: map[string]bool{"values": true}}
	out := restore.block([]frontend.Stmt{let, ret})
	if len(out) != 4 || out[0] != let || out[3] != ret {
		t.Fatalf("restored block = %#v", out)
	}
	result, bound := out[1].(*frontend.LetStmt)
	put, restored := out[2].(*frontend.AssignStmt)
	if !bound || !restored || result.At != at(6) || put.At != at(7) {
		t.Fatalf("restore statements = %#v %#v", out[1], out[2])
	}
	if value, ok := ret.Value.(*frontend.IdentExpr); !ok || value.Name != result.Name {
		t.Fatalf("return value = %#v", ret.Value)
	}
	borrowed := map[string]struct{}{"values": {}}
	if !collectionEnumBorrowRestorePutV18(put, borrowed) {
		t.Fatal("synthesized put was not admitted")
	}
	user := &frontend.AssignStmt{At: at(5), Target: put.Target,
		Value: &frontend.IdentExpr{At: at(16), Name: "other"}}
	if collectionEnumBorrowRestorePutV18(user, borrowed) ||
		collectionEnumBorrowRestorePutV18(put, map[string]struct{}{}) {
		t.Fatal("a put the pass did not synthesize was admitted")
	}
	// A borrow root that is not a transport parameter is left alone.
	other := &collectionEnumBorrowRestoreV18{fn: fn, borrowed: map[string]bool{}}
	if got := other.block([]frontend.Stmt{let, ret}); len(got) != 2 {
		t.Fatalf("unborrowed block = %#v", got)
	}
}
