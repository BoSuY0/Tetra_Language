package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) walkHeapEnumFrameOverwriteV10c(stmt *frontend.AssignStmt) bool {
	target, named := stmt.Target.(*frontend.IdentExpr)
	if !named || !semantics.HeapEnumFrameRootV10c(b.fn, target.Name, b.types) ||
		b.frameIsReleaseQuarantinedV1() {
		return false
	}
	old, live := b.releaseBindingForValue(target.Name)
	if !live || old.TypeName != b.typeNameForValuePath(target.Name) {
		b.setReleaseError("plir: guarded enum replacement lacks an incoming root claim")
		return true
	}
	source, named := stmt.Value.(*frontend.IdentExpr)
	if !named || source.Name == target.Name {
		b.setReleaseError("plir: guarded enum replacement requires a distinct staged owner")
		return true
	}
	b.walkExpr(stmt.Value, "")
	newBinding, born := b.releaseBindingForValue(source.Name)
	if !born || newBinding.DescriptorID != old.DescriptorID || newBinding.ID == old.ID {
		b.setReleaseError("plir: guarded enum replacement lacks distinct staged authority")
		return true
	}
	drop, found := b.terminalReleaseUseForValue(target.Name, ReleaseUseDrop, old.DescriptorID)
	if !found {
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	index := b.recordLocalAssignmentPath(target.Name, source.Name, stmt.At)
	b.attachLocalMoveReleaseLifecycle(index, source.Name, target.Name)
	return true
}

func (p *cleanupPlanBuilder) heapEnumFrameHeldV10c(
	owners []cleanupPlanItem, want cleanupPlanItem,
) bool {
	if p == nil || p.builder == nil ||
		!semantics.HeapEnumFrameRootV10c(p.builder.fn, want.ownerPath, p.builder.types) {
		return false
	}
	prior := p.builder.releaseBindingByID[want.releaseBindingID]
	for _, owner := range owners {
		next := p.builder.releaseBindingByID[owner.releaseBindingID]
		if owner.ownerPath == want.ownerPath && owner.kind == want.kind &&
			prior.ValueID == next.ValueID && prior.TypeName == next.TypeName &&
			prior.DescriptorID == next.DescriptorID && prior.ID != "" && next.ID != "" &&
			len(prior.DropFlags) == 0 && len(next.DropFlags) == 0 &&
			len(prior.Tokens) == len(next.Tokens) && len(prior.Tokens) != 0 {
			return true
		}
	}
	return false
}

func (p *cleanupPlanBuilder) heapEnumFrameCleanupGenerationV10c(
	item cleanupPlanItem,
) cleanupPlanItem {
	if !p.heapEnumFrameHeldV10c([]cleanupPlanItem{item}, item) {
		return item
	}
	births := p.builder.releaseBirthByOwner[item.ownerPath]
	index := p.releaseBirthIndex[item.ownerPath] - 1
	if index < 0 || index >= len(births) {
		return item
	}
	latest := item
	latest.releaseBindingID = births[index]
	if p.heapEnumFrameHeldV10c([]cleanupPlanItem{latest}, item) {
		return latest
	}
	return item
}
