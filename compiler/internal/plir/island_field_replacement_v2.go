package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A literal direct Island birth cannot read the displaced field. Retire its
// builder alias before registering the successor at the same path, but emit
// the old terminal only after the complete RHS operation. The two bindings
// remain distinct and retain their original call births.
func (b *builder) walkIslandFieldReplacementV2(stmt *frontend.AssignStmt) bool {
	if b == nil || stmt == nil || !b.fn.CanonicalAggregateReleaseV1 || !b.fn.ExplicitMemoryRuntimeV2 ||
		b.frameIsReleaseQuarantinedV1() {
		return false
	}
	field, ok := stmt.Target.(*frontend.FieldAccessExpr)
	if !ok {
		return false
	}
	path := exprPath(field)
	root, _, nested := strings.Cut(path, ".")
	local, found := b.fn.Locals[root]
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !nested || !found || !local.Mutable || local.ActorField || b.isGlobalName(root) ||
		b.typeNameForValuePath(path) != "island" || !direct ||
		call.Name != "core.island_new" || len(call.Args) != 1 {
		return false
	}
	size, literal := call.Args[0].(*frontend.NumberExpr)
	if !literal {
		return false
	}
	count, valid := size.Int32Value()
	if !valid || count <= 0 {
		return false
	}
	old, live := b.releaseBindingForValue(path)
	if !live || old.TypeName != "island" || !b.nestedIslandOverwriteOldUniqueV2(path, old) {
		return false
	}
	drop, ok := b.terminalReleaseUseForValue(path, ReleaseUseDrop, old.DescriptorID)
	if !ok {
		return true
	}
	b.walkExpr(stmt.Value, path)
	if b.releaseErr != nil {
		return true
	}
	next, born := b.releaseBindingForValue(path)
	if !born || next.ID == old.ID || next.ValueID != old.ValueID ||
		next.DescriptorID != old.DescriptorID || next.TypeName != "island" {
		b.setReleaseError("plir: Island field replacement lacks a distinct direct birth")
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	b.rememberLocalProofMetadata(path, stmt.Value)
	b.rememberAliasMetadata(path, stmt.Value)
	b.invalidateActiveProofForLocal(path)
	return true
}
