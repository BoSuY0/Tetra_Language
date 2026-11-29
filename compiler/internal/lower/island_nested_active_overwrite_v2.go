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

const nestedIslandActiveRootRebindNoteLowerV2 = "nested Island checked active root rebind"

// Find the sole checked future overwrite for this old binding. Cleanup can
// run before the assignment on a terminating branch, so it must use the same
// physical guard layout before that assignment is lowered.
func (f *canonicalReleaseFunction) nestedIslandActiveFutureDropV2(
	binding canonicalReleaseBinding,
) (allocplan.ReleasePlanV1, bool, error) {
	var selected allocplan.ReleasePlanV1
	if f == nil || binding.storage != canonicalReleaseStorageIsland ||
		binding.binding.ID == "" {
		return selected, false, nil
	}
	root, suffix, found := strings.Cut(binding.localName, ".")
	if !found || root == "" || suffix != "value.held.0" {
		return selected, false, nil
	}
	for _, plan := range f.expected {
		if plan.BindingID != binding.binding.ID || plan.Role != plir.ReleaseUseDrop ||
			plan.DescriptorID != binding.binding.DescriptorID {
			continue
		}
		op, exists := f.operations[plan.ActionID]
		if !exists || op.Kind != plir.OpRelease ||
			op.Note != "owned overwrite drops previous value after RHS evaluation" ||
			op.Source != plan.ActionSource || len(op.Inputs) != 1 ||
			op.Inputs[0] != binding.binding.ValueID || len(op.ReleaseUses) != 1 ||
			op.ReleaseUses[0].Role != plir.ReleaseUseDrop ||
			op.ReleaseUses[0].BindingID != binding.binding.ID ||
			op.ReleaseUses[0].DescriptorID != binding.binding.DescriptorID {
			continue
		}
		markers := 0
		for _, marker := range f.operations {
			if marker.Note != nestedIslandActiveRootRebindNoteLowerV2 {
				continue
			}
			if marker.Kind == plir.OpAssign && marker.Source == op.Source &&
				len(marker.Outputs) == 1 && marker.Outputs[0] == root &&
				len(marker.Inputs) == 1 &&
				strings.HasPrefix(marker.Inputs[0], "active_sum:enum:") &&
				len(marker.ReleaseUses) == 0 {
				markers++
			}
		}
		if markers != 1 || selected.ID != "" {
			return selected, false, canonicalReleaseUnsupported(
				f.name,
				"nested Island active cleanup future marker",
			)
		}
		selected = plan
	}
	return selected, selected.ID != "", nil
}

func (l *lowerer) bindNestedIslandActiveEarlyCleanupV2(
	binding canonicalReleaseBinding,
) (canonicalReleaseBinding, error) {
	if l == nil || l.canonicalRelease == nil || len(binding.islandGuards) != 0 {
		return binding, nil
	}
	drop, found, err := l.canonicalRelease.nestedIslandActiveFutureDropV2(binding)
	if err != nil || !found {
		return binding, err
	}
	return l.bindNestedIslandNoneOverwriteV2(drop, binding)
}

// The pre-overwrite cleanup belongs to a terminating branch. It may read the
// old capability only if the checked birth filled the exact three root slots
// before that branch and no physical alias or later write can change them.
func (f *canonicalReleaseFunction) nestedIslandActiveEarlyCleanupStoredV2(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding,
) bool {
	future, found, err := f.nestedIslandActiveFutureDropV2(old)
	if err != nil || !found || len(old.islandGuards) != 2 ||
		old.islandGuards[1].valueLocal+1 != old.local ||
		old.local+1 != old.islandGuards[0].valueLocal ||
		dropIndex < 1 || dropIndex+2 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex-1].Kind != ir.IRLoadLocal ||
		fn.Instrs[dropIndex-1].Local != old.local ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		!canonicalReleaseLeafGuardedAtV1(
			fn, dropIndex, canonicalReleaseLeaf{guards: old.islandGuards},
		) {
		return false
	}
	activeDrop := -1
	oldBirth := -1
	stores := map[int]int{}
	oldTag, oldPresent := old.local-1, old.local+1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned && instr.ReleasePlan == releasePlanIRRef(future) {
			if activeDrop >= 0 {
				return false
			}
			activeDrop = index
		}
		if index >= dropIndex {
			continue
		}
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == oldTag || instr.Local == old.local || instr.Local == oldPresent) {
			return false
		}
		if instr.Kind == ir.IRIslandNew && instr.ReleasePlan.BindingID == old.binding.ID &&
			instr.ReleasePlan.Role == string(plir.ReleaseUseProduce) {
			if oldBirth >= 0 || !f.islandProduceMatchesV2(fn, index, old, instr.ReleasePlan) {
				return false
			}
			oldBirth = index
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == old.local &&
			index != dropIndex-1 {
			return false
		}
		if instr.Kind == ir.IRStoreLocal &&
			(instr.Local == oldTag || instr.Local == old.local || instr.Local == oldPresent) {
			if oldBirth < 0 || index <= oldBirth || stores[instr.Local] != 0 {
				return false
			}
			stores[instr.Local] = index
		}
	}
	if activeDrop <= dropIndex || oldBirth < 0 || len(stores) != 3 ||
		!canonicalIslandOverwriteDominatesV2(fn, oldBirth, dropIndex) ||
		canonicalNestedIslandActiveReachableV2(fn, dropIndex+2, activeDrop) {
		return false
	}
	for _, index := range stores {
		if !canonicalIslandOverwriteDominatesV2(fn, index, dropIndex) {
			return false
		}
	}
	one := int32(1)
	held := old.islandGuards[1].expectedOrdinal
	return canonicalIslandInputOriginV2(fn, stores[oldTag], -1, 0, &held) &&
		canonicalIslandInputOriginV2(fn, stores[oldPresent], -1, 0, &one) &&
		canonicalIslandInputOriginV2(fn, dropIndex-7+1, -1, 0, &one) &&
		canonicalIslandInputOriginV2(fn, dropIndex-5+1, -1, 0, &held)
}

func canonicalNestedIslandActiveReachableV2(fn ir.IRFunc, start, target int) bool {
	if start < 0 || start >= len(fn.Instrs) || target < 0 || target >= len(fn.Instrs) {
		return true
	}
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, found := labels[instr.Label]; found {
				return true
			}
			labels[instr.Label] = index
		}
	}
	seen := make([]bool, len(fn.Instrs))
	queue := []int{start}
	for len(queue) != 0 {
		index := queue[0]
		queue = queue[1:]
		if index == target {
			return true
		}
		if index < 0 || index >= len(fn.Instrs) || seen[index] {
			continue
		}
		seen[index] = true
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			to, found := labels[instr.Label]
			if !found {
				return true
			}
			queue = append(queue, to)
		}
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRReturn {
			queue = append(queue, index+1)
		}
	}
	return false
}

// Only the PLIR-verified direct producer may defer its physical Island slot.
// The default aggregate-field resolver intentionally maps other paths to the
// real target and cannot act as replacement scratch.
func canonicalNestedIslandActiveStagedBindingV2(
	prog plir.Function, binding releasecontract.ReleaseBindingV1,
) bool {
	if len(prog.LoopCurrentOwnerPhisV1) == 1 && prog.LoopCurrentOwnerPhisV1[0].LiteralV2 != nil {
		return literalIslandLoopStagedBindingV2(prog, binding)
	}
	if binding.TypeName != "island" ||
		!strings.HasPrefix(binding.ValueID, "local:") ||
		!strings.Contains(binding.ValueID, "$overwrite") {
		return false
	}
	path := strings.TrimPrefix(binding.ValueID, "local:")
	for index, op := range prog.Ops {
		if op.Kind != plir.OpAssign || len(op.Inputs) != 1 ||
			op.Inputs[0] != path || len(op.ReleaseUses) != 2 ||
			op.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
			op.ReleaseUses[0].BindingID != binding.ID ||
			op.ReleaseUses[1].Role != plir.ReleaseUseProduce ||
			index+1 >= len(prog.Ops) ||
			prog.Ops[index+1].Note != nestedIslandActiveRootRebindNoteLowerV2 {
			continue
		}
		return true
	}
	return false
}

// An Island capability may be produced by a local store only for the one
// authenticated scratch-to-target move. Other Island local copies are aliases
// and remain unable to mint release authority.
func canonicalNestedIslandActiveMoveBirthV2(
	prog plir.Function,
	op plir.Operation,
	binding releasecontract.ReleaseBindingV1,
) bool {
	if len(prog.LoopCurrentOwnerPhisV1) == 1 && prog.LoopCurrentOwnerPhisV1[0].LiteralV2 != nil {
		return literalIslandLoopMoveBirthV2(prog, op, binding)
	}
	if op.Kind != plir.OpAssign || len(op.Inputs) != 1 ||
		len(op.Outputs) != 1 || len(op.ReleaseUses) != 2 ||
		op.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
		op.ReleaseUses[1].Role != plir.ReleaseUseProduce ||
		op.ReleaseUses[1].BindingID != binding.ID ||
		!strings.Contains(op.Inputs[0], "$overwrite") ||
		binding.TypeName != "island" ||
		binding.ValueID != "local:"+op.Outputs[0] {
		return false
	}
	for index, candidate := range prog.Ops {
		if candidate.ID == op.ID && index+1 < len(prog.Ops) &&
			prog.Ops[index+1].Note == nestedIslandActiveRootRebindNoteLowerV2 {
			return true
		}
	}
	return false
}

// A complete RHS is staged in private locals before the target is read for
// release. No target slot changes until the new direct Island birth and all
// three result slots have been stored successfully.
func (l *lowerer) emitNestedIslandActiveOverwriteV2(
	stmt *frontend.AssignStmt, target lvalueInfo,
) (bool, error) {
	if handled, err := l.emitDirectIslandEnumActiveOverwriteV13(
		stmt, target,
	); handled {
		return true, err
	}
	f := l.canonicalRelease
	if f == nil || stmt == nil || target.Global || target.SlotCount != 3 {
		return false, nil
	}
	name, direct := stmt.Target.(*frontend.IdentExpr)
	if !direct || name.Name != target.Name {
		return false, nil
	}
	outer := l.types[target.TypeName]
	if outer == nil || outer.Kind != semantics.TypeOptional ||
		outer.SlotCount != 3 {
		return false, nil
	}
	inner := l.types[outer.ElemType]
	if inner == nil || inner.Kind != semantics.TypeEnum ||
		inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
		return false, nil
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 1 || held.PayloadTypes[0] != "island" ||
		len(empty.PayloadTypes) != 0 {
		return false, nil
	}
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !direct || len(call.Args) != 1 {
		return false, nil
	}
	caseType, variant, found := enumCaseConstructorInfo(call, outer.ElemType, l.types)
	if !found || caseType != outer.ElemType ||
		variant.Name != "held" || variant.Ordinal != held.Ordinal {
		return false, nil
	}
	producer, direct := call.Args[0].(*frontend.CallExpr)
	if !direct || producer.Name != "core.island_new" ||
		len(producer.Args) != 1 {
		return false, nil
	}
	size, direct := producer.Args[0].(*frontend.NumberExpr)
	value, valid := size.Int32Value()
	if !direct || !valid || value <= 0 {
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
	if old.storage != canonicalReleaseStorageIsland ||
		staged.storage != canonicalReleaseStorageIsland ||
		next.storage != canonicalReleaseStorageIsland ||
		old.local != target.Base+1 || next.local != target.Base+1 ||
		staged.local != -1 ||
		old.binding.ID == staged.binding.ID ||
		old.binding.ID == next.binding.ID ||
		staged.binding.ID == next.binding.ID ||
		old.binding.DescriptorID != staged.binding.DescriptorID ||
		old.binding.DescriptorID != next.binding.DescriptorID ||
		!strings.HasPrefix(staged.localName, target.Name+"$overwrite") ||
		old.localName != target.Name+".value.held.0" ||
		next.localName != old.localName ||
		transfers[0].ActionID != produces[0].ActionID ||
		transfers[0].ActionSource != produces[0].ActionSource ||
		transfers[0].ActionSource != source {
		return true, canonicalReleaseUnsupported(f.name, "nested Island active plan bindings")
	}
	marker := 0
	for _, op := range f.operations {
		if op.Note == nestedIslandActiveRootRebindNoteLowerV2 &&
			op.Source == source && len(op.Outputs) == 1 &&
			op.Outputs[0] == target.Name {
			marker++
		}
	}
	if marker != 1 {
		return true, canonicalReleaseUnsupported(f.name, "nested Island active root marker")
	}
	scratch := l.allocScratchSlots(3)
	staged.local = scratch + 1
	f.bindings[staged.binding.ID] = staged
	slots, err := l.lowerExprAs(stmt.Value, target.TypeName)
	if err != nil {
		return true, err
	}
	if slots != 3 {
		return true, canonicalReleaseUnsupported(f.name, "nested Island active RHS slots")
	}
	for slot := 2; slot >= 0; slot-- {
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
	for _, slot := range []int{0, 2} {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: scratch + slot, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base + slot, Pos: stmt.At})
	}
	for _, slot := range []int{1, 0, 2} {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch + slot, Pos: stmt.At})
	}
	delete(f.transferBySource, source)
	delete(f.produceBySource, source)
	return true, nil
}

func (f *canonicalReleaseFunction) hasNestedIslandActiveRootMarkerV2(
	drop plir.Operation, binding canonicalReleaseBinding,
) bool {
	root, _, found := strings.Cut(binding.localName, ".")
	if !found || root == "" || drop.Source == "" {
		return false
	}
	for _, op := range f.operations {
		if op.Note == nestedIslandActiveRootRebindNoteLowerV2 &&
			op.Source == drop.Source && len(op.Outputs) == 1 &&
			op.Outputs[0] == root {
			return true
		}
	}
	return false
}

func (f *canonicalReleaseFunction) nestedIslandActiveMoveAtV2(
	fn ir.IRFunc, index int,
) bool {
	if index < 3 || index+1 >= len(fn.Instrs) {
		return false
	}
	load := fn.Instrs[index]
	store := fn.Instrs[index+1]
	if load.Kind != ir.IRLoadLocal || store.Kind != ir.IRStoreLocal ||
		load.ReleaseTransferPlan.PlanID == "" ||
		store.ReleaseProducePlan.PlanID == "" ||
		load.HasOwnerToken || store.HasOwnerToken ||
		load.ReleaseTransferPlan.ActionID != store.ReleaseProducePlan.ActionID ||
		load.ReleaseTransferPlan.ActionSource != store.ReleaseProducePlan.ActionSource ||
		fn.Instrs[index-3].Kind != ir.IRDropOwned ||
		fn.Instrs[index-2].Kind != ir.IRIslandFree ||
		fn.Instrs[index-1].Kind != ir.IRLabel {
		return false
	}
	transfer, fromOK := f.expected[load.ReleaseTransferPlan.PlanID]
	produce, toOK := f.expected[store.ReleaseProducePlan.PlanID]
	from := f.bindings[transfer.BindingID]
	to := f.bindings[produce.BindingID]
	op, opOK := f.operations[transfer.ActionID]
	return fromOK && toOK && opOK &&
		transfer.Role == plir.ReleaseUseTransfer &&
		produce.Role == plir.ReleaseUseProduce &&
		transfer.ActionID == produce.ActionID &&
		transfer.ActionSource == produce.ActionSource &&
		load.ReleaseTransferPlan == releasePlanIRRef(transfer) &&
		store.ReleaseProducePlan == releasePlanIRRef(produce) &&
		from.storage == canonicalReleaseStorageIsland &&
		to.storage == canonicalReleaseStorageIsland &&
		from.local >= 0 && to.local >= 0 &&
		load.Local == from.local && store.Local == to.local &&
		strings.Contains(from.localName, "$overwrite") &&
		from.binding.DescriptorID == to.binding.DescriptorID &&
		op.Kind == plir.OpAssign && op.Note == "local assignment" &&
		len(op.Inputs) == 1 && op.Inputs[0] == from.localName &&
		len(op.Outputs) == 1 && op.Outputs[0] == to.localName &&
		len(op.ReleaseUses) == 2 &&
		op.ReleaseUses[0].BindingID == from.binding.ID &&
		op.ReleaseUses[1].BindingID == to.binding.ID
}

// Authenticate both generations and the physical move. Exact instruction
// order prevents an early target write, a stale scratch alias, or a forged
// guard from turning the old release into authority for another capability.
func (f *canonicalReleaseFunction) nestedIslandActiveOverwriteStoredV2(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding,
) bool {
	if len(old.islandGuards) == 1 {
		return f.directIslandEnumActiveOverwriteStoredV13(fn, dropIndex, old)
	}
	if birthID := strings.TrimSuffix(
		old.binding.BirthID,
		":output:0",
	); birthID != old.binding.BirthID {
		if birth, found := f.operations[birthID]; found &&
			birth.Kind == plir.OpAssign {
			_, previousBirth, _, linked := f.nestedIslandActivePriorRootV4(birth)
			if !linked {
				return false
			}
			if previousBirth.Kind == plir.OpAssign {
				return f.nestedIslandActiveOverwriteStoredLinkV4(
					fn, dropIndex, old, birth,
				)
			}
			return f.nestedIslandActiveOverwriteStoredChainV3(
				fn, dropIndex, old, birth,
			)
		}
	}
	if dropIndex < 0 || dropIndex+14 >= len(fn.Instrs) ||
		len(old.islandGuards) != 2 ||
		old.islandGuards[1].valueLocal+1 != old.local ||
		old.local+1 != old.islandGuards[0].valueLocal ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		!f.nestedIslandActiveMoveAtV2(fn, dropIndex+3) {
		return false
	}
	transferRef := fn.Instrs[dropIndex+3].ReleaseTransferPlan
	produceRef := fn.Instrs[dropIndex+4].ReleaseProducePlan
	staged := f.bindings[transferRef.BindingID]
	next := f.bindings[produceRef.BindingID]
	if staged.local < 1 || staged.local+1 >= fn.LocalSlots ||
		staged.local == old.local || staged.local-1 == old.local-1 ||
		staged.local+1 == old.local+1 ||
		next.local != old.local ||
		staged.binding.DescriptorID != old.binding.DescriptorID ||
		next.binding.DescriptorID != old.binding.DescriptorID ||
		old.binding.ID == staged.binding.ID ||
		old.binding.ID == next.binding.ID ||
		!canonicalReleaseLeafGuardedAtV1(
			fn, dropIndex, canonicalReleaseLeaf{guards: old.islandGuards},
		) {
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
	oldTag, oldPresent := old.local-1, old.local+1
	stagedTag, stagedPresent := staged.local-1, staged.local+1
	oldStores := map[int]int{}
	stagedStores := map[int]int{}
	for index := 0; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == oldTag || instr.Local == old.local ||
				instr.Local == oldPresent || instr.Local == stagedTag ||
				instr.Local == staged.local || instr.Local == stagedPresent) {
			return false
		}
		if instr.Kind == ir.IRLoadLocal {
			if instr.Local == staged.local {
				return false
			}
			if instr.Local == old.local && index != dropIndex-1 {
				if index+1 >= dropIndex || fn.Instrs[index+1].Kind != ir.IRDropOwned ||
					fn.Instrs[index+1].ReleasePlan.BindingID != old.binding.ID ||
					!strings.HasPrefix(fn.Instrs[index+1].ReleasePlan.ActionID, "cleanup:") ||
					!f.nestedIslandActiveEarlyCleanupStoredV2(fn, index+1, old) {
					return false
				}
			}
		}
		if instr.Kind != ir.IRStoreLocal {
			continue
		}
		if instr.Local == oldTag || instr.Local == old.local ||
			instr.Local == oldPresent {
			if index <= oldBirth || index >= stagedBirth || oldStores[instr.Local] != 0 {
				return false
			}
			oldStores[instr.Local] = index
		}
		if instr.Local == stagedTag || instr.Local == staged.local ||
			instr.Local == stagedPresent {
			if index <= stagedBirth || stagedStores[instr.Local] != 0 {
				return false
			}
			stagedStores[instr.Local] = index
		}
	}
	for _, stores := range []map[int]int{oldStores, stagedStores} {
		if len(stores) != 3 {
			return false
		}
		for _, index := range stores {
			if !canonicalIslandOverwriteDominatesV2(fn, index, dropIndex) {
				return false
			}
		}
	}
	one := int32(1)
	held := old.islandGuards[1].expectedOrdinal
	if !canonicalIslandInputOriginV2(fn, oldStores[oldTag], -1, 0, &held) ||
		!canonicalIslandInputOriginV2(fn, oldStores[oldPresent], -1, 0, &one) ||
		!canonicalIslandInputOriginV2(fn, stagedStores[stagedTag], -1, 0, &held) ||
		!canonicalIslandInputOriginV2(fn, stagedStores[stagedPresent], -1, 0, &one) {
		return false
	}
	for offset, pair := range []struct{ from, to int }{
		{stagedTag, oldTag}, {stagedPresent, oldPresent},
	} {
		load := fn.Instrs[dropIndex+5+offset*2]
		store := fn.Instrs[dropIndex+6+offset*2]
		if load.Kind != ir.IRLoadLocal || load.Local != pair.from ||
			store.Kind != ir.IRStoreLocal || store.Local != pair.to {
			return false
		}
	}
	zero := int32(0)
	for offset, local := range []int{staged.local, stagedTag, stagedPresent} {
		constant := fn.Instrs[dropIndex+9+offset*2]
		store := fn.Instrs[dropIndex+10+offset*2]
		if constant.Kind != ir.IRConstI32 || constant.Imm != zero ||
			store.Kind != ir.IRStoreLocal || store.Local != local ||
			!canonicalIslandInputOriginV2(
				fn, dropIndex+10+offset*2, -1, 0, &zero,
			) {
			return false
		}
	}
	for index := dropIndex + 15; index < len(fn.Instrs); index++ {
		instr := fn.Instrs[index]
		if (instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal ||
			instr.Kind == ir.IRLocalAddr) &&
			(instr.Local == stagedTag || instr.Local == staged.local ||
				instr.Local == stagedPresent) {
			return false
		}
	}
	return true
}

// Preserve the exact two-site V3 proof entry. Later generations use the
// recursive V4 link, but this entry still requires the initial IslandNew.
func (f *canonicalReleaseFunction) nestedIslandActiveOverwriteStoredChainV3(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding, birth plir.Operation,
) bool {
	_, previousBirth, _, linked := f.nestedIslandActivePriorRootV4(birth)
	if !linked ||
		previousBirth.Kind != plir.OpCall ||
		previousBirth.Note != "core.island_new" {
		return false
	}
	return f.nestedIslandActiveOverwriteStoredLinkV4(fn, dropIndex, old, birth)
}

// Authenticate one successor generation against its immediately preceding
// physical move. Recursive predecessor checks stop only at the V2 new-site
// proof, so no site count becomes an authority boundary.
func (f *canonicalReleaseFunction) nestedIslandActiveOverwriteStoredLinkV4(
	fn ir.IRFunc, dropIndex int, old canonicalReleaseBinding, birth plir.Operation,
) bool {
	if dropIndex < 0 || dropIndex+14 >= len(fn.Instrs) ||
		len(old.islandGuards) != 2 ||
		old.islandGuards[1].valueLocal+1 != old.local ||
		old.local+1 != old.islandGuards[0].valueLocal ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex+2].Kind != ir.IRLabel ||
		!f.nestedIslandActiveMoveAtV2(fn, dropIndex+3) ||
		!canonicalReleaseLeafGuardedAtV1(
			fn, dropIndex, canonicalReleaseLeaf{guards: old.islandGuards},
		) || birth.Kind != plir.OpAssign || birth.Note != "local assignment" ||
		len(birth.ReleaseUses) != 2 ||
		birth.ReleaseUses[1].Role != plir.ReleaseUseProduce ||
		birth.ReleaseUses[1].BindingID != old.binding.ID ||
		birth.ID+":output:0" != old.binding.BirthID {
		return false
	}
	transfer := f.expected[fn.Instrs[dropIndex+3].ReleaseTransferPlan.PlanID]
	produce := f.expected[fn.Instrs[dropIndex+4].ReleaseProducePlan.PlanID]
	staged := f.bindings[transfer.BindingID]
	next := f.bindings[produce.BindingID]
	if staged.local < 1 || staged.local+1 >= fn.LocalSlots ||
		staged.local == old.local || staged.local-1 == old.local-1 ||
		staged.local+1 == old.local+1 || next.local != old.local ||
		staged.binding.DescriptorID != old.binding.DescriptorID ||
		next.binding.DescriptorID != old.binding.DescriptorID ||
		old.binding.ID == staged.binding.ID || old.binding.ID == next.binding.ID {
		return false
	}
	priorStore := -1
	for index, instr := range fn.Instrs[:dropIndex] {
		if instr.ReleaseProducePlan.BindingID != old.binding.ID {
			continue
		}
		if priorStore >= 0 || instr.Kind != ir.IRStoreLocal ||
			instr.Local != old.local ||
			instr.ReleaseProducePlan.ActionID != birth.ID ||
			instr.ReleaseProducePlan.ActionSource != birth.Source {
			return false
		}
		priorStore = index
	}
	priorDrop := priorStore - 4
	if priorDrop < 0 || priorStore+10 >= dropIndex ||
		priorDrop >= dropIndex ||
		!f.nestedIslandActiveMoveAtV2(fn, priorStore-1) ||
		fn.Instrs[priorDrop].Kind != ir.IRDropOwned ||
		fn.Instrs[priorDrop+1].Kind != ir.IRIslandFree ||
		fn.Instrs[priorDrop+2].Kind != ir.IRLabel ||
		fn.Instrs[priorStore].ReleaseProducePlan.BindingID != old.binding.ID {
		return false
	}
	previous, previousBirth, priorDropID, linked :=
		f.nestedIslandActivePriorRootV4(birth)
	priorActual := fn.Instrs[priorDrop].ReleasePlan
	currentMove := fn.Instrs[dropIndex+4].ReleaseProducePlan
	// priorDrop is strictly less than dropIndex. Thus recursive predecessor
	// verification terminates at the V2 IslandNew site for a finite chain.
	if previous.binding.ID == "" || previous.binding.ID == old.binding.ID ||
		!linked || priorActual.BindingID != previous.binding.ID ||
		priorActual.ActionID != priorDropID ||
		priorActual.ActionSource != birth.Source ||
		currentMove.ActionID == birth.ID ||
		currentMove.ActionSource == birth.Source ||
		previous.local != old.local ||
		previous.binding.DescriptorID != old.binding.DescriptorID ||
		(previousBirth.Kind != plir.OpCall && previousBirth.Kind != plir.OpAssign) ||
		(previousBirth.Kind == plir.OpCall && previousBirth.Note != "core.island_new") ||
		!f.nestedIslandActiveOverwriteStoredV2(fn, priorDrop, previous) {
		return false
	}
	// The first checked move is the only root definition that can reach the
	// second drop. Its tag/present stores follow the capability store.
	oldTag, oldPresent := old.local-1, old.local+1
	rootStores := map[int]int{
		old.local:  priorStore,
		oldTag:     priorStore + 2,
		oldPresent: priorStore + 4,
	}
	for local, index := range rootStores {
		if index >= dropIndex || fn.Instrs[index].Kind != ir.IRStoreLocal ||
			fn.Instrs[index].Local != local ||
			!canonicalIslandOverwriteDominatesV2(fn, index, dropIndex) {
			return false
		}
	}
	stagedBirth := -1
	stagedTag, stagedPresent := staged.local-1, staged.local+1
	stagedStores := map[int]int{}
	// A scratch address can escape before its IslandNew. The later scoped
	// scan cannot prove that an indirect write through such an address did
	// not change the staged capability or either guard.
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == stagedTag || instr.Local == staged.local ||
				instr.Local == stagedPresent) {
			return false
		}
	}
	for index := priorStore + 11; index < dropIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == oldTag || instr.Local == old.local ||
				instr.Local == oldPresent || instr.Local == stagedTag ||
				instr.Local == staged.local || instr.Local == stagedPresent) {
			return false
		}
		if instr.Kind == ir.IRLoadLocal &&
			(instr.Local == staged.local ||
				instr.Local == old.local && index != dropIndex-1) {
			return false
		}
		if instr.Kind == ir.IRIslandNew &&
			instr.ReleasePlan.BindingID == staged.binding.ID {
			if stagedBirth >= 0 || !f.islandProduceMatchesV2(
				fn, index, staged, instr.ReleasePlan,
			) {
				return false
			}
			stagedBirth = index
		}
		if instr.Kind != ir.IRStoreLocal {
			continue
		}
		if instr.Local == oldTag || instr.Local == old.local ||
			instr.Local == oldPresent {
			return false
		}
		if instr.Local == stagedTag || instr.Local == staged.local ||
			instr.Local == stagedPresent {
			if stagedBirth < 0 || index <= stagedBirth ||
				stagedStores[instr.Local] != 0 {
				return false
			}
			stagedStores[instr.Local] = index
		}
	}
	if stagedBirth < priorStore+11 || len(stagedStores) != 3 ||
		!canonicalIslandOverwriteDominatesV2(fn, stagedBirth, dropIndex) {
		return false
	}
	for _, index := range stagedStores {
		if !canonicalIslandOverwriteDominatesV2(fn, index, dropIndex) {
			return false
		}
	}
	one := int32(1)
	held := old.islandGuards[1].expectedOrdinal
	if !canonicalIslandInputOriginV2(fn, stagedStores[stagedTag], -1, 0, &held) ||
		!canonicalIslandInputOriginV2(fn, stagedStores[stagedPresent], -1, 0, &one) {
		return false
	}
	for offset, pair := range []struct{ from, to int }{
		{stagedTag, oldTag}, {stagedPresent, oldPresent},
	} {
		load := fn.Instrs[dropIndex+5+offset*2]
		store := fn.Instrs[dropIndex+6+offset*2]
		if load.Kind != ir.IRLoadLocal || load.Local != pair.from ||
			store.Kind != ir.IRStoreLocal || store.Local != pair.to {
			return false
		}
	}
	zero := int32(0)
	for offset, local := range []int{staged.local, stagedTag, stagedPresent} {
		constant := fn.Instrs[dropIndex+9+offset*2]
		store := fn.Instrs[dropIndex+10+offset*2]
		if constant.Kind != ir.IRConstI32 || constant.Imm != zero ||
			store.Kind != ir.IRStoreLocal || store.Local != local ||
			!canonicalIslandInputOriginV2(
				fn, dropIndex+10+offset*2, -1, 0, &zero,
			) {
			return false
		}
	}
	for index := dropIndex + 15; index < len(fn.Instrs); index++ {
		instr := fn.Instrs[index]
		if (instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal ||
			instr.Kind == ir.IRLocalAddr) &&
			(instr.Local == stagedTag || instr.Local == staged.local ||
				instr.Local == stagedPresent) {
			return false
		}
	}
	return true
}
