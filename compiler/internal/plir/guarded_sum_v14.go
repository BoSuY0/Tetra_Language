package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// guardedSumZeroOwnerRebindNoteV14 marks the root rebind after a guarded sum
// local released every owned leaf of its old case and its new case owns none.
const guardedSumZeroOwnerRebindNoteV14 = "guarded sum checked zero-owner root rebind"

// recordGuardedSumZeroOwnerRebindV14 records that the root now holds a
// payload-less case. The old leaves stay released and no owner is minted.
// The release verifier retires aliases of the old leaves at this assignment,
// so a later tag test of the root is not a read of released storage, while a
// read through a binder bound before the overwrite stays a use after release.
func (b *builder) recordGuardedSumZeroOwnerRebindV14(
	stmt *frontend.AssignStmt,
	target string,
	temporary string,
) {
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At),
		Inputs: []string{temporary}, Outputs: []string{target},
		Note: guardedSumZeroOwnerRebindNoteV14,
	})
}

// inoutGuardedEnumLeafAliasedV14 reports whether a name outside the lent
// root, such as a match binder or a let view of the payload, still holds the
// lent leaf's binding. The callee releases that leaf, so such a view would be
// read after release once the call returns; the lend keeps its refusal.
func (b *builder) inoutGuardedEnumLeafAliasedV14(root, bindingID string) bool {
	for name, id := range b.releaseBindingByValue {
		if prefix, path, found := strings.Cut(name, ":"); found && guardedSumValueKindV14(prefix) {
			name = path
		}
		if id == bindingID && name != root && !strings.HasPrefix(name, root+".") {
			return true
		}
	}
	return false
}

func guardedSumValueKindV14(prefix string) bool {
	switch ValueKind(prefix) {
	case ValueView, ValueAllocIntent, ValueLocal, ValueParam:
		return true
	}
	return false
}
