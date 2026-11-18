package lower

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// collectionLeaflessClosureLayoutV15 reports whether a slice holds a checked
// filled-word-only closure element: an erased closure or closure record whose
// captures own no heap leaf. Its backing release is a flat free.
func collectionLeaflessClosureLayoutV15(
	info *semantics.TypeInfo,
	types map[string]*semantics.TypeInfo,
) bool {
	return info != nil && info.Kind == semantics.TypeSlice &&
		semantics.CollectionLeaflessClosureLayoutV15(info.ElemType, info.CollectionElement, types)
}

// lowerClosureCollectionLeaflessStoreV15 lowers `values[i] = element` for a
// leafless closure element. The element owns no heap leaf, so the put carries
// no transfer plan and no token locals; the backend stores the tag, the value
// words and the filled word. With a memory domain the put may overwrite a
// filled slot (the old element owns nothing); without one it needs an empty
// slot (CollectionPutEmptyOnly).
func (l *lowerer) lowerClosureCollectionLeaflessStoreV15(
	stmt *frontend.AssignStmt,
	index *frontend.IndexExpr,
) (bool, error) {
	if l == nil || stmt == nil || index == nil || l.canonicalRelease == nil {
		return false, nil
	}
	baseType, err := l.inferExprType(index.Base)
	info := l.types[baseType]
	if err != nil || !collectionLeaflessClosureLayoutV15(info, l.types) {
		return false, err
	}
	f := l.canonicalRelease
	layout := info.CollectionElement
	if len(f.transferBySource[releaseSource(stmt.At)]) != 0 {
		return true, canonicalReleaseUnsupported(f.name, "leafless closure collection transfer")
	}
	if slots, lowerErr := l.lowerExpr(index.Base); lowerErr != nil || slots != 2 {
		return true, canonicalReleaseUnsupported(f.name, "leafless closure collection put base")
	}
	if slots, lowerErr := l.lowerExpr(index.Index); lowerErr != nil || slots != 1 {
		return true, canonicalReleaseUnsupported(f.name, "leafless closure collection put index")
	}
	stageStart := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, layout.EnumV7.ElementType)
	if err != nil {
		return true, err
	}
	if slots != int(layout.ValueBytes/8) {
		return true, canonicalReleaseUnsupported(f.name, "leafless closure collection value slots")
	}
	values := make([]int, slots)
	base := l.allocScratchSlots(slots)
	for slot := slots - 1; slot >= 0; slot-- {
		values[slot] = base + slot
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[slot], Pos: stmt.At})
	}
	hasMemory := l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0
	instr := ir.IRInstr{
		Kind:                    ir.IRCollectionPutV1,
		ArgSlots:                slots,
		CollectionValueLocals:   values,
		CollectionAddressLocal:  l.allocScratchSlots(1),
		CollectionPutEmptyOnly:  !hasMemory,
		RequiresMemDomain:       hasMemory,
		MemoryDomainLocal:       l.memoryDomainLocal,
		AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
		Pos:                     stmt.At,
	}
	if hasMemory {
		instr.RequirementUses = ir.IRRequirementUsesMemoryV1
	}
	applyCollectionLayoutV1(&instr, layout)
	l.emit(instr)
	putIndex := len(l.instrs) - 1
	site, found := f.collectionEnumSitesV7[putIndex]
	if !found || putIndex < stageStart {
		return true, canonicalReleaseUnsupported(f.name, "leafless closure collection guarded site")
	}
	site.Stage = append([]ir.IRInstr(nil), l.instrs[stageStart:putIndex]...)
	f.collectionEnumSitesV7[putIndex] = site
	return true, nil
}

// closureCollectionLeaflessPutAtV15 validates a leafless closure put: no
// transfer plan, no leaf plan site, no tokens, and the staged value stores
// match the put value locals exactly.
func (f *canonicalReleaseFunction) closureCollectionLeaflessPutAtV15(
	fn ir.IRFunc,
	index int,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if f == nil || index < 0 || index >= len(fn.Instrs) || layout == nil ||
		layout.EnumV7 == nil || !semantics.CollectionLeaflessClosureLayoutV15(
		layout.EnumV7.ElementType, layout, f.types) {
		return false
	}
	instr := fn.Instrs[index]
	proof, proved := f.collectionEnumSitesV7[index]
	_, planned := f.leafPlanSites[index]
	if !proved || planned || instr.Kind != ir.IRCollectionPutV1 ||
		instr.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{}) ||
		len(instr.CollectionTokenLocals) != 0 || len(instr.CollectionValueOffsets) != 0 ||
		instr.ArgSlots != int(layout.ValueBytes/8) ||
		len(instr.CollectionValueLocals) != instr.ArgSlots ||
		len(proof.Stage) < instr.ArgSlots || index < len(proof.Stage) ||
		!reflect.DeepEqual(proof.Stage, fn.Instrs[index-len(proof.Stage):index]) {
		return false
	}
	for emitted, slot := 0, instr.ArgSlots-1; slot >= 0; emitted, slot = emitted+1, slot-1 {
		stage := proof.Stage[len(proof.Stage)-instr.ArgSlots+emitted]
		if stage.Kind != ir.IRStoreLocal || stage.Local != instr.CollectionValueLocals[slot] {
			return false
		}
	}
	return true
}

// collectionLeaflessEnumInstrV15 reports a guarded enum collection instruction
// whose element has the filled word and no owned leaf.
func collectionLeaflessEnumInstrV15(instr ir.IRInstr) bool {
	enum := instr.CollectionEnumV7
	return enum != nil && len(enum.Leaves) == 0 && len(instr.CollectionValueOffsets) == 0 &&
		len(instr.CollectionTokenOffsets) == 0 && len(instr.CollectionTokenLocals) == 0 &&
		len(instr.CollectionIslandLeavesV12) == 0 && instr.CollectionOptionalV4 == nil &&
		instr.CollectionNestedV7 == nil && enum.Stride == instr.CollectionStride &&
		enum.FilledOffset == enum.ValueBytes && enum.Stride == enum.ValueBytes+8
}
