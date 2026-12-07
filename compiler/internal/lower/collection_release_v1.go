package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) takeCollectionProducePlansV1(
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	source := releaseSource(pos)
	plans := l.canonicalRelease.produceBySource[source]
	delete(l.canonicalRelease.produceBySource, source)
	return plans
}

func (l *lowerer) takeCollectionTransferPlansV1(
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	source := releaseSource(pos)
	plans := l.canonicalRelease.transferBySource[source]
	delete(l.canonicalRelease.transferBySource, source)
	return plans
}

func (l *lowerer) collectionPlanTokenLocalsV1(
	plans []allocplan.ReleasePlanV1,
	leaves []semantics.CollectionOwnedLeafLayoutV1,
) ([]int, error) {
	if locals, handled, err := l.collectionOptionalPlanTokensV4(plans, leaves, nil); handled {
		return locals, err
	}
	if l == nil || l.canonicalRelease == nil || len(plans) != len(leaves) {
		return nil, canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"collection element authority count",
		)
	}
	locals := make([]int, len(leaves))
	used := make([]bool, len(plans))
	for leafIndex, leaf := range leaves {
		match := -1
		for planIndex, plan := range plans {
			if used[planIndex] {
				continue
			}
			binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(
				releasePlanIRRef(plan),
			)
			if !ok || binding.binding.TypeName != leaf.TypeName {
				continue
			}
			if leaf.IslandV12 {
				if binding.storage != canonicalReleaseStorageIsland || binding.local < 0 {
					continue
				}
				match = planIndex
				locals[leafIndex] = binding.local
				break
			}
			if binding.storage != canonicalReleaseStorageAllocation {
				continue
			}
			if leaf.Path != "" && !strings.HasSuffix(binding.localName, "."+leaf.Path) &&
				!l.collectionNestedLeafSourceV7(plan, leaf, binding) &&
				!l.canonicalRelease.closureCollectionRecordLeafSourceV12(plan, leaf, binding) &&
				!l.globalCollectionLeafSourceV8(plan, leaf, binding) {
				continue
			}
			match = planIndex
			locals[leafIndex] = tokenLocal
			l.islandSliceOwnerTokens[binding.localName] = tokenLocal
			break
		}
		if match < 0 {
			return nil, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"collection element authority layout",
			)
		}
		used[match] = true
	}
	return locals, nil
}

func collectionOwnedLayoutV1(
	typeName string,
	types map[string]*semantics.TypeInfo,
) (*semantics.CollectionElementLayoutV1, bool) {
	info := types[typeName]
	if info == nil || info.Kind != semantics.TypeSlice || info.CollectionElement == nil {
		return nil, false
	}
	if len(info.CollectionElement.OwnedLeaves) == 0 &&
		!collectionLeaflessClosureLayoutV15(info, types) {
		return nil, false
	}
	return info.CollectionElement, true
}

func applyCollectionLayoutV1(
	instr *ir.IRInstr,
	layout *semantics.CollectionElementLayoutV1,
) {
	if instr == nil || layout == nil {
		return
	}
	instr.CollectionStride = layout.Stride
	instr.CollectionOptionalV4 = collectionOptionalIRLayoutV4(layout.OptionalV4)
	if instr.ArgSlots == 0 {
		instr.ArgSlots = len(layout.ValueSlotOffsets)
	}
	instr.CollectionSlotOffsets = append(
		[]uint32(nil),
		layout.ValueSlotOffsets...,
	)
	for _, leaf := range layout.OwnedLeaves {
		instr.CollectionValueOffsets = append(
			instr.CollectionValueOffsets,
			leaf.ValueOffset,
		)
		instr.CollectionTokenOffsets = append(
			instr.CollectionTokenOffsets,
			leaf.TokenOffset,
		)
		instr.CollectionLiveOffsets = append(
			instr.CollectionLiveOffsets,
			leaf.LiveOffset,
		)
	}
	for _, leaf := range layout.OwnedLeaves {
		if leaf.IslandV12 {
			instr.CollectionIslandLeavesV12 = make([]bool, len(layout.OwnedLeaves))
			for index, candidate := range layout.OwnedLeaves {
				instr.CollectionIslandLeavesV12[index] = candidate.IslandV12
			}
			break
		}
	}
}

func (l *lowerer) annotateCollectionDropV1(
	instr *ir.IRInstr,
	ref ir.IRReleasePlanRefV1,
) {
	if l == nil || instr == nil || instr.Kind != ir.IRDropOwned ||
		l.canonicalRelease == nil {
		return
	}
	binding, _, ok := l.canonicalRelease.bindingForRef(ref)
	if !ok || binding.local < 0 || binding.slots != 2 {
		return
	}
	proved, fieldResult := l.canonicalRelease.collectionFieldLayoutsV1[binding.binding.ID]
	layout := &proved
	if !fieldResult {
		var ok bool
		layout, ok = collectionOwnedLayoutV1(binding.binding.TypeName, l.types)
		if !ok {
			return
		}
	}
	applyCollectionLayoutV1(instr, layout)
	l.setCollectionDropScratch(instr, binding.local+1)
}

func (l *lowerer) setCollectionDropScratch(instr *ir.IRInstr, length int) {
	instr.CollectionLengthLocal = length
	scratch := l.allocScratchSlots(3)
	instr.CollectionBaseLocal = scratch
	instr.CollectionIndexLocal = scratch + 1
	instr.CollectionAddressLocal = scratch + 2
}

func (l *lowerer) lowerCollectionDrop(call *frontend.CallExpr, span bool) (int, error) {
	count := 2
	if span {
		count = 3
	}
	if len(call.Args) != count {
		return 0, lowerUnsupportedError(call.At, "collection drop needs %d operands", count)
	}
	name, err := l.inferExprType(call.Args[0])
	if err != nil {
		return 0, err
	}
	width, managed := semantics.CollectionRecordWidth(name, l.types)
	if width == 0 {
		return 0, lowerUnsupportedError(call.At, "collection prefix drop has no layout for %q", name)
	}
	if managed && (l.canonicalRelease == nil || l.memoryDomainLocal < 0 ||
		l.allocatorAuthorityLocal < 0) {
		return 0, lowerUnsupportedError(call.At, "collection prefix drop needs a memory binding")
	}
	for index, arg := range call.Args {
		typ, expected := "i32", 1
		if index == 0 {
			typ, expected = name, 2
		}
		slots, err := l.lowerExprAs(arg, typ)
		if err != nil {
			return 0, err
		}
		if slots != expected {
			return 0, lowerUnsupportedError(call.At, "invalid collection drop operands")
		}
	}
	view := ir.IRInstr{Kind: ir.IRSlicePrefix, Pos: call.At}
	if span {
		view.Kind = ir.IRSliceWindow
		switch {
		case managed:
			view.CollectionStride = width
		case width == 4:
			view.Imm = 2
		case width == 2:
			view.Imm = 1
		}
	}
	l.emit(view)
	length := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: length, Pos: call.At})
	if !managed {
		// Packed elements have no per-element Drop. Consume the pointer too.
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: length, Pos: call.At})
		return 0, nil
	}
	instr := ir.IRInstr{
		Kind:                    ir.IRCollectionDropPrefix,
		Pos:                     call.At,
		RequiresMemDomain:       true,
		MemoryDomainLocal:       l.memoryDomainLocal,
		AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
		RequirementUses:         ir.IRRequirementUsesMemoryV1,
	}
	applyCollectionLayoutV1(&instr, l.types[name].CollectionElement)
	l.setCollectionDropScratch(&instr, length)
	l.emit(instr)
	return 0, nil
}

func (l *lowerer) lowerCollectionIndexStoreV1(
	stmt *frontend.AssignStmt,
	index *frontend.IndexExpr,
) (bool, error) {
	if l == nil || stmt == nil || index == nil {
		return false, nil
	}
	if handled, err := l.lowerClosureCollectionLeaflessStoreV15(stmt, index); handled || err != nil {
		return handled, err
	}
	if handled, err := l.lowerClosureCollectionRecordLeafStoreV12(stmt, index); handled || err != nil {
		return handled, err
	}
	if handled, err := l.lowerCollectionEnumStoreV7(stmt, index); handled || err != nil {
		return handled, err
	}
	if handled, err := l.lowerCollectionOptionalStoreV4(stmt, index); handled || err != nil {
		return handled, err
	}
	elemType, err := l.indexElemType(index.Base)
	if err != nil {
		return false, err
	}
	layout, slots, ok := l.collectionIndexLayoutV1(index.Base, elemType)
	if !ok || len(layout.ownedLeaves) == 0 {
		return false, nil
	}
	baseSlots, err := l.lowerExpr(index.Base)
	if err != nil {
		return true, err
	}
	if baseSlots != 2 {
		return true, fmt.Errorf(
			"%s: index base slot mismatch",
			frontend.FormatPos(index.At),
		)
	}
	indexSlots, err := l.lowerExpr(index.Index)
	if err != nil {
		return true, err
	}
	if indexSlots != 1 {
		return true, fmt.Errorf(
			"%s: index must be i32",
			frontend.FormatPos(index.At),
		)
	}
	valueSlots, err := l.lowerExprAs(stmt.Value, elemType)
	if err != nil {
		return true, err
	}
	if valueSlots != slots {
		return true, fmt.Errorf(
			"%s: collection element slot mismatch",
			frontend.FormatPos(stmt.At),
		)
	}
	valueLocals := make([]int, slots)
	valueBase := l.allocScratchSlots(slots)
	for slot := slots - 1; slot >= 0; slot-- {
		valueLocals[slot] = valueBase + slot
		l.emit(ir.IRInstr{
			Kind:  ir.IRStoreLocal,
			Local: valueBase + slot,
			Pos:   stmt.At,
		})
	}
	plans := l.takeCollectionTransferPlansV1(stmt.At)
	if len(plans) == 0 {
		return true, canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"unplanned collection element transfer",
		)
	}
	tokenLocals, err := l.collectionPlanTokenLocalsV1(plans, layout.ownedLeaves)
	if err != nil {
		return true, err
	}
	hasMemoryBinding := l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0
	instr := ir.IRInstr{
		Kind:                      ir.IRCollectionPutV1,
		ArgSlots:                  slots,
		CollectionStride:          layout.stride,
		CollectionSlotOffsets:     layout.slotOffsets,
		CollectionValueOffsets:    layout.valueOffsets,
		CollectionTokenOffsets:    layout.tokenOffsets,
		CollectionLiveOffsets:     layout.liveOffsets,
		CollectionIslandLeavesV12: layout.islandLeavesV12,
		CollectionValueLocals:     valueLocals,
		CollectionTokenLocals:     tokenLocals,
		CollectionAddressLocal:    l.allocScratchSlots(1),
		RequiresMemDomain:         hasMemoryBinding,
		MemoryDomainLocal:         l.memoryDomainLocal,
		AllocatorAuthorityLocal:   l.allocatorAuthorityLocal,
		CollectionPutEmptyOnly:    !hasMemoryBinding || len(layout.islandLeavesV12) != 0,
		Pos:                       stmt.At,
	}
	if hasMemoryBinding {
		instr.RequirementUses = ir.IRRequirementUsesMemoryV1
	}
	plansAtSite := plans
	if len(layout.islandLeavesV12) == 1 && layout.islandLeavesV12[0] && len(plans) == 1 {
		instr.ReleaseTransferPlan = releasePlanIRRef(plans[0])
		plansAtSite = nil
	}
	l.emitWithLeafPlansV1(instr, plansAtSite)
	if sourceLocal, moved := l.ownedAllocCleanupLocalForExpr(stmt.Value); moved {
		l.markMovedOwnedLocal(sourceLocal, -1)
		l.forgetOwnedAllocCleanupLocal(sourceLocal)
	}
	return true, nil
}
