package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// A closed replacement frame has two direct births and one displaced-owner
// terminal. Its return must retire the successor, even when the legacy cleanup
// cursor skipped that birth while it walked an RHS at the same owner path.
// This proof adds the missing terminal. It changes no existing cleanup action.
func (b *builder) appendIslandReplacementCleanupV2(actions []CleanupAction) []CleanupAction {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.fn.Decl == nil || b.fn.ThrowsType != "" || len(b.fn.Decl.Params) != 0 ||
		len(actions) != 0 || len(b.releaseBindings) != 2 {
		return actions
	}
	body := b.fn.Decl.Body
	if len(body) == 1 {
		if unsafe, ok := body[0].(*frontend.UnsafeStmt); ok {
			body = unsafe.Body
		}
	}
	if len(body) != 3 {
		return actions
	}
	initial, declared := body[0].(*frontend.LetStmt)
	assignment, replaced := body[1].(*frontend.AssignStmt)
	exit, returned := body[2].(*frontend.ReturnStmt)
	if !declared || !replaced || !returned || !initial.Mutable ||
		assignment.Op != 0 || assignment.CompoundValue != nil ||
		!semantics.IslandLiteralBirthV2(assignment.Value) {
		return actions
	}
	if _, literal := exit.Value.(*frontend.NumberExpr); !literal {
		return actions
	}
	local, found := b.fn.Locals[initial.Name]
	if !found || local.ActorField || b.isGlobalName(initial.Name) {
		return actions
	}
	path := exprPath(assignment.Target)
	if semantics.IslandOptionalOwnerTypeV2(local.TypeName, b.types) {
		if path != initial.Name || !semantics.IslandLiteralBirthV2(initial.Value) {
			return actions
		}
		path += ".value"
	} else {
		literal, structValue := initial.Value.(*frontend.StructLitExpr)
		leaves, supported := semantics.OwnedReleaseLeavesV2(local.TypeName, b.types)
		if !structValue || !supported || len(leaves) != 1 || leaves[0].TypeName != "island" ||
			path != initial.Name+"."+leaves[0].Path {
			return actions
		}
		birthFound := false
		for _, field := range literal.Fields {
			if field.Name == leaves[0].Path && semantics.IslandLiteralBirthV2(field.Value) {
				birthFound = true
			}
		}
		if !birthFound {
			return actions
		}
	}
	births := b.releaseBirthByOwner[path]
	if len(births) != 2 {
		return actions
	}
	old, next := b.releaseBindingByID[births[0]], b.releaseBindingByID[births[1]]
	if old.TypeName != "island" || next.TypeName != old.TypeName || old.ID == next.ID ||
		old.DescriptorID == "" || next.DescriptorID != old.DescriptorID ||
		old.ValueID != next.ValueID || next.ValueID != "local:"+path {
		return actions
	}
	oldBirth, nextBirth, oldDrop, returnIndex := -1, -1, -1, -1
	for index, op := range b.ops {
		if op.Block != "entry" {
			return actions
		}
		for _, use := range op.ReleaseUses {
			switch {
			case use.BindingID == old.ID && use.Role == ReleaseUseProduce &&
				op.Kind == OpCall && op.CallTarget == "core.island_new" && oldBirth < 0:
				oldBirth = index
			case use.BindingID == next.ID && use.Role == ReleaseUseProduce &&
				op.Kind == OpCall && op.CallTarget == "core.island_new" && nextBirth < 0:
				nextBirth = index
			case use.BindingID == old.ID && use.Role == ReleaseUseDrop &&
				op.Kind == OpRelease && op.Source == sourceString(assignment.At) && oldDrop < 0:
				oldDrop = index
			default:
				return actions
			}
		}
		if op.Kind == OpReturn && op.Source == sourceString(exit.At) && returnIndex < 0 {
			returnIndex = index
		}
	}
	if oldBirth < 0 || nextBirth <= oldBirth || oldDrop <= nextBirth ||
		returnIndex <= oldDrop || returnIndex != len(b.ops)-1 {
		return actions
	}
	return append(actions, CleanupAction{
		Kind: cleanupKindOwnedValue, OwnerPath: path, Source: "return@" + sourceString(exit.At),
		Order: len(actions), ReleaseBindingID: next.ID, ReleaseDescriptorID: next.DescriptorID,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, next.DescriptorID),
	})
}
