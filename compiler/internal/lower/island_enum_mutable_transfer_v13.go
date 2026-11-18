package lower

import (
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) bindDirectIslandEnumOverwriteV13(
	drop allocplan.ReleasePlanV1,
	binding canonicalReleaseBinding,
) (canonicalReleaseBinding, bool, error) {
	if l == nil || l.canonicalRelease == nil {
		return binding, false, nil
	}
	f := l.canonicalRelease
	op, found := f.operations[drop.ActionID]
	root, suffix, split := strings.Cut(binding.localName, ".")
	local, localFound := l.locals[root]
	if !found || op.Kind != plir.OpRelease ||
		op.Note != "owned overwrite drops previous value after RHS evaluation" ||
		binding.storage != canonicalReleaseStorageIsland || binding.slots != 1 ||
		!split || suffix != "held.0" || !localFound || local.Base < 0 ||
		!semantics.DirectIslandEnumShapeV13(local.TypeName, l.types) {
		return binding, false, nil
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
		local.TypeName, l.types,
	)
	if !supported || len(leaves) != 1 || leaves[0].Path != suffix ||
		leaves[0].TypeName != "island" || len(leaves[0].Guards) != 1 ||
		leaves[0].Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
		binding.local != local.Base+leaves[0].Offset {
		return binding, true, canonicalReleaseUnsupported(
			f.name, "direct Island enum overwrite leaf layout",
		)
	}
	guard := leaves[0].Guards[0]
	if guard.Offset < 0 || guard.Offset >= local.SlotCount {
		return binding, true, canonicalReleaseUnsupported(
			f.name, "direct Island enum overwrite guard offset",
		)
	}
	binding.islandRootTypeName = local.TypeName
	binding.islandGuards = []canonicalReleaseLeafGuard{{
		kind: guard.Kind, valueLocal: local.Base + guard.Offset,
		expectedOrdinal: guard.ExpectedOrdinal,
	}}
	if inactive, found := l.types[local.TypeName].CaseMap["empty"]; found &&
		len(inactive.PayloadTypes) == 0 && inactive.Ordinal != guard.ExpectedOrdinal {
		binding.islandInactiveOrdinal = inactive.Ordinal
		binding.hasIslandInactiveCase = true
	}
	f.bindings[drop.BindingID] = binding
	return binding, true, nil
}

func (l *lowerer) emitDirectIslandEnumActiveOverwriteV13(
	stmt *frontend.AssignStmt,
	target lvalueInfo,
) (bool, error) {
	f := l.canonicalRelease
	if f == nil || stmt == nil || target.Global || target.SlotCount != 2 ||
		!semantics.DirectIslandEnumShapeV13(target.TypeName, l.types) ||
		!semantics.DirectIslandEnumBirthV13(stmt.Value, target.TypeName, l.types) {
		return false, nil
	}
	name, direct := stmt.Target.(*frontend.IdentExpr)
	if !direct || name.Name != target.Name {
		return false, nil
	}
	source := releaseSource(stmt.At)
	drops := f.dropBySource[source]
	transfers := f.transferBySource[source]
	produces := f.produceBySource[source]
	if len(drops) != 1 || len(transfers) != 1 || len(produces) != 1 {
		return false, nil
	}
	old := f.bindings[drops[0].BindingID]
	staged := f.bindings[transfers[0].BindingID]
	next := f.bindings[produces[0].BindingID]
	leafPath := target.Name + ".held.0"
	if old.storage != canonicalReleaseStorageIsland ||
		staged.storage != canonicalReleaseStorageIsland ||
		next.storage != canonicalReleaseStorageIsland ||
		old.local != target.Base+1 || next.local != target.Base+1 ||
		staged.local != -1 || old.binding.ID == staged.binding.ID ||
		old.binding.ID == next.binding.ID || staged.binding.ID == next.binding.ID ||
		old.binding.DescriptorID != staged.binding.DescriptorID ||
		old.binding.DescriptorID != next.binding.DescriptorID ||
		!strings.HasPrefix(staged.localName, target.Name+"$overwrite") ||
		old.localName != leafPath || next.localName != leafPath ||
		transfers[0].ActionID != produces[0].ActionID ||
		transfers[0].ActionSource != produces[0].ActionSource ||
		transfers[0].ActionSource != source {
		return true, canonicalReleaseUnsupported(
			f.name, "direct Island enum overwrite plan bindings",
		)
	}
	markers := 0
	for _, op := range f.operations {
		if op.Note == nestedIslandActiveRootRebindNoteLowerV2 &&
			op.Source == source && len(op.Outputs) == 1 &&
			op.Outputs[0] == target.Name {
			markers++
		}
	}
	if markers != 1 {
		return true, canonicalReleaseUnsupported(
			f.name, "direct Island enum overwrite root marker",
		)
	}
	scratch := l.allocScratchSlots(2)
	staged.local = scratch + 1
	f.bindings[staged.binding.ID] = staged
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 2 {
		return true, canonicalReleaseUnsupported(
			f.name, "direct Island enum overwrite RHS slots",
		)
	}
	for slot := 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + slot, Pos: stmt.At})
	}
	if err := l.emitAggregateOverwriteDropsV1(stmt.At); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: scratch + 1, Pos: stmt.At,
		ReleaseTransferPlan: releasePlanIRRef(transfers[0]),
	})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: target.Base + 1, Pos: stmt.At,
		ReleaseProducePlan: releasePlanIRRef(produces[0]),
	})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base, Pos: stmt.At})
	for _, slot := range []int{1, 0} {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + slot, Pos: stmt.At})
	}
	delete(f.transferBySource, source)
	delete(f.produceBySource, source)
	return true, nil
}

func (f *canonicalReleaseFunction) directIslandEnumActiveOverwriteStoredV13(
	fn ir.IRFunc,
	dropIndex int,
	old canonicalReleaseBinding,
) bool {
	if f == nil || dropIndex < 0 || dropIndex+10 >= len(fn.Instrs) ||
		len(old.islandGuards) != 1 || old.islandGuards[0].valueLocal+1 != old.local ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		!f.nestedIslandActiveMoveAtV2(fn, dropIndex+3) ||
		!canonicalReleaseLeafGuardedAtV1(
			fn, dropIndex, canonicalReleaseLeaf{guards: old.islandGuards},
		) {
		return false
	}
	transferRef := fn.Instrs[dropIndex+3].ReleaseTransferPlan
	produceRef := fn.Instrs[dropIndex+4].ReleaseProducePlan
	staged := f.bindings[transferRef.BindingID]
	next := f.bindings[produceRef.BindingID]
	if staged.local < 1 || staged.local >= fn.LocalSlots ||
		staged.local == old.local || staged.local-1 == old.local-1 ||
		next.local != old.local || staged.binding.DescriptorID != old.binding.DescriptorID ||
		next.binding.DescriptorID != old.binding.DescriptorID ||
		old.binding.ID == staged.binding.ID || old.binding.ID == next.binding.ID {
		return false
	}
	oldBirth, stagedBirth := -1, -1
	for index := 0; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind != ir.IRIslandNew ||
			instr.ReleasePlan.Role != string(plir.ReleaseUseProduce) {
			continue
		}
		switch instr.ReleasePlan.BindingID {
		case old.binding.ID:
			if oldBirth >= 0 || !f.islandProduceMatchesV2(
				fn, index, old, instr.ReleasePlan,
			) {
				return false
			}
			oldBirth = index
		case staged.binding.ID:
			if stagedBirth >= 0 || !f.islandProduceMatchesV2(
				fn, index, staged, instr.ReleasePlan,
			) {
				return false
			}
			stagedBirth = index
		}
	}
	if oldBirth < 0 || stagedBirth <= oldBirth || stagedBirth >= dropIndex ||
		!canonicalIslandOverwriteDominatesV2(fn, oldBirth, dropIndex) ||
		!canonicalIslandOverwriteDominatesV2(fn, stagedBirth, dropIndex) {
		return false
	}
	oldTag := old.local - 1
	stagedTag := staged.local - 1
	oldStores := map[int]int{}
	stagedStores := map[int]int{}
	for index := 0; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == oldTag || instr.Local == old.local ||
				instr.Local == stagedTag || instr.Local == staged.local) {
			return false
		}
		if instr.Kind == ir.IRLoadLocal &&
			(instr.Local == staged.local || instr.Local == old.local && index != dropIndex-1) {
			return false
		}
		if instr.Kind != ir.IRStoreLocal {
			continue
		}
		if instr.Local == oldTag || instr.Local == old.local {
			if index <= oldBirth || index >= stagedBirth || oldStores[instr.Local] != 0 {
				return false
			}
			oldStores[instr.Local] = index
		}
		if instr.Local == stagedTag || instr.Local == staged.local {
			if index <= stagedBirth || stagedStores[instr.Local] != 0 {
				return false
			}
			stagedStores[instr.Local] = index
		}
	}
	for _, stores := range []map[int]int{oldStores, stagedStores} {
		if len(stores) != 2 {
			return false
		}
		for _, index := range stores {
			if !canonicalIslandOverwriteDominatesV2(fn, index, dropIndex) {
				return false
			}
		}
	}
	held := old.islandGuards[0].expectedOrdinal
	if !canonicalIslandInputOriginV2(fn, oldStores[oldTag], -1, 0, &held) ||
		!canonicalIslandInputOriginV2(fn, stagedStores[stagedTag], -1, 0, &held) {
		return false
	}
	if fn.Instrs[dropIndex+5].Kind != ir.IRLoadLocal ||
		fn.Instrs[dropIndex+5].Local != stagedTag ||
		fn.Instrs[dropIndex+6].Kind != ir.IRStoreLocal ||
		fn.Instrs[dropIndex+6].Local != oldTag {
		return false
	}
	zero := int32(0)
	for offset, local := range []int{staged.local, stagedTag} {
		constant := fn.Instrs[dropIndex+7+offset*2]
		store := fn.Instrs[dropIndex+8+offset*2]
		if constant.Kind != ir.IRConstI32 || constant.Imm != zero ||
			store.Kind != ir.IRStoreLocal || store.Local != local ||
			!canonicalIslandInputOriginV2(
				fn, dropIndex+8+offset*2, -1, 0, &zero,
			) {
			return false
		}
	}
	for index := dropIndex + 11; index < len(fn.Instrs); index++ {
		instr := fn.Instrs[index]
		if (instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal ||
			instr.Kind == ir.IRLocalAddr) &&
			(instr.Local == stagedTag || instr.Local == staged.local) {
			return false
		}
	}
	return true
}
