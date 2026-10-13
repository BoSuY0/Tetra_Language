package lower

import (
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) emitIslandFieldReplacementV2(
	stmt *frontend.AssignStmt, target lvalueInfo,
) (bool, error) {
	f := l.canonicalRelease
	if f == nil || stmt == nil || target.Global || target.TypeName != "island" ||
		target.SlotCount != 1 || !semantics.IslandLiteralBirthV2(stmt.Value) {
		return false, nil
	}
	field, exact := stmt.Target.(*frontend.FieldAccessExpr)
	if !exact {
		return false, nil
	}
	path, named := islandLocalPath(field)
	call := stmt.Value.(*frontend.CallExpr)
	drops, births := f.dropBySource[releaseSource(stmt.At)], f.produceBySource[releaseSource(call.At)]
	if !named || len(drops) != 1 || len(births) != 1 ||
		len(f.transferBySource[releaseSource(stmt.At)]) != 0 ||
		len(f.produceBySource[releaseSource(stmt.At)]) != 0 {
		return false, nil
	}
	old, next := f.bindings[drops[0].BindingID], f.bindings[births[0].BindingID]
	if old.localName != path || next.localName != path || old.local != target.Base ||
		next.local != target.Base || old.storage != canonicalReleaseStorageIsland ||
		next.storage != canonicalReleaseStorageIsland || old.binding.ID == next.binding.ID ||
		old.binding.
			ValueID != next.binding.ValueID || old.binding.DescriptorID != next.binding.DescriptorID {
		return false, nil
	}
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 1 {
		return true, canonicalReleaseUnsupported(f.name, "Island field replacement RHS slot")
	}
	if err := l.emitAggregateOverwriteDropsV1(stmt.At); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base, Pos: stmt.At})
	return true, nil
}

func (l *lowerer) bindIslandFieldReplacementDropV2(
	drop allocplan.ReleasePlanV1, binding canonicalReleaseBinding,
) (canonicalReleaseBinding, bool, error) {
	root, path, field := strings.Cut(binding.localName, ".")
	local, found := l.locals[root]
	info := l.types[local.TypeName]
	if !field || !found || info == nil || info.Kind != semantics.TypeStruct {
		return binding, false, nil
	}
	leaves, supported := semantics.OwnedReleaseLeavesV2(local.TypeName, l.types)
	for _, leaf := range leaves {
		if supported && leaf.Path == path && leaf.TypeName == "island" &&
			binding.local == local.Base+leaf.Offset && binding.slots == 1 &&
			leaf.Offset >= 0 && leaf.Offset < local.SlotCount {
			binding.islandGuards = nil
			l.canonicalRelease.bindings[drop.BindingID] = binding
			return binding, true, nil
		}
	}
	return binding, true, canonicalReleaseUnsupported(l.canonicalRelease.name,
		"Island field replacement has no exact local leaf layout")
}

// Prove a direct field replacement without minting authority at a handle
// copy. The new call result stays on the stack until the old field is freed.
// Only that exact call/load/drop/free/store sequence gains this proof.
func (f *canonicalReleaseFunction) islandFieldReplacementStoredV2(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding,
) bool {
	if f == nil || dropIndex < 2 || dropIndex+2 >= len(fn.Instrs) ||
		old.storage != canonicalReleaseStorageIsland || len(old.islandGuards) != 0 ||
		!strings.Contains(old.localName, ".") || strings.Contains(old.localName, "$overwrite") ||
		fn.Instrs[dropIndex-1].Kind != ir.IRLoadLocal || fn.Instrs[dropIndex-1].Local != old.local ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+1].ReleasePlan != fn.Instrs[dropIndex].ReleasePlan ||
		fn.Instrs[dropIndex+2].Kind != ir.IRStoreLocal ||
		fn.Instrs[dropIndex+2].Local != old.local {
		return false
	}
	birth := fn.Instrs[dropIndex-2]
	produce, found := f.expected[birth.ReleasePlan.PlanID]
	next := f.bindings[produce.BindingID]
	if birth.Kind != ir.IRIslandNew || !found || produce.Role != plir.ReleaseUseProduce ||
		next.storage != canonicalReleaseStorageIsland || next.local != old.local ||
		next.binding.ID == old.binding.ID || next.binding.ValueID != old.binding.ValueID ||
		next.binding.DescriptorID != old.binding.DescriptorID ||
		birth.ReleasePlan != releasePlanIRRef(produce) ||
		!f.islandProduceMatchesV2(fn, dropIndex-2, next, birth.ReleasePlan) {
		return false
	}
	oldBirth := -1
	for index := 0; index < dropIndex-2; index++ {
		instr := fn.Instrs[index]
		if instr.Kind != ir.IRIslandNew || instr.ReleasePlan.BindingID != old.binding.ID {
			continue
		}
		if oldBirth >= 0 || !f.islandProduceMatchesV2(fn, index, old, instr.ReleasePlan) {
			return false
		}
		oldBirth = index
	}
	return oldBirth >= 0 && canonicalIslandOverwriteDominatesV2(fn, oldBirth, dropIndex) &&
		canonicalIslandInputLocalV2(fn, dropIndex, old.local)
}
