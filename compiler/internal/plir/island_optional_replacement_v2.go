package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) walkIslandOptionalReplacementV2(stmt *frontend.AssignStmt) bool {
	if b == nil || stmt == nil || !b.fn.CanonicalAggregateReleaseV1 || !b.fn.ExplicitMemoryRuntimeV2 ||
		b.frameIsReleaseQuarantinedV1() {
		return false
	}
	name, named := stmt.Target.(*frontend.IdentExpr)
	if !named {
		return false
	}
	local, found := b.fn.Locals[name.Name]
	if !found || !local.Mutable || local.ActorField || b.isGlobalName(name.Name) ||
		!semantics.IslandOptionalOwnerTypeV2(local.TypeName, b.types) ||
		!semantics.IslandLiteralBirthV2(stmt.Value) {
		return false
	}
	path := name.Name + ".value"
	old, live := b.releaseBindingForValue(path)
	if !live || old.TypeName != "island" || !b.nestedIslandOverwriteOldUniqueV2(path, old) {
		return false
	}
	drop, ok := b.terminalReleaseUseForValue(path, ReleaseUseDrop, old.DescriptorID)
	if !ok {
		return true
	}
	b.walkExpr(stmt.Value, name.Name)
	if b.releaseErr != nil {
		return true
	}
	next, born := b.releaseBindingForValue(path)
	if !born || next.ID == old.ID || next.ValueID != old.ValueID ||
		next.DescriptorID != old.DescriptorID || next.TypeName != "island" {
		b.setReleaseError("plir: optional Island replacement lacks a distinct direct birth")
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	b.rememberLocalProofMetadata(name.Name, stmt.Value)
	b.rememberAliasMetadata(name.Name, stmt.Value)
	b.invalidateActiveProofForLocal(name.Name)
	return true
}
