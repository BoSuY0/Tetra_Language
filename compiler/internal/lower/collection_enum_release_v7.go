package lower

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

type collectionEnumSiteV7 struct {
	Kind           ir.IRInstrKind
	Source         string
	Guard          *ir.CollectionEnumElementV7
	Stage          []ir.IRInstr
	Values, Tokens []int
	Frame          [4]int
}

func collectionEnumIRLayoutV7(layout *model.CollectionEnumElementV7) *ir.CollectionEnumElementV7 {
	if layout == nil {
		return nil
	}
	value := &ir.CollectionEnumElementV7{
		ValueBytes: layout.ValueBytes, FilledOffset: layout.FilledOffset, Stride: layout.Stride,
		SingleCaseV12: layout.SingleCaseV12,
	}
	for _, variant := range layout.Cases {
		value.Cases = append(value.Cases, ir.CollectionEnumCaseV7{
			Ordinal: variant.Ordinal, ValueOffsets: append([]uint32(nil), variant.ValueOffsets...),
		})
	}
	for _, leaf := range layout.Leaves {
		value.Leaves = append(value.Leaves, ir.CollectionEnumLeafV7{
			Ordinal: leaf.Ordinal, ValueOffset: leaf.ValueOffset,
			TokenOffset: leaf.TokenOffset, LiveOffset: leaf.LiveOffset,
		})
	}
	collectionSumIRGuardsV10(layout, value)
	return value
}

func (f *canonicalReleaseFunction) collectionEnumBindingV7(
	binding canonicalReleaseBinding, layout *semantics.CollectionElementLayoutV1,
) ([]int, bool) {
	if f == nil || layout == nil || layout.EnumV7 == nil || !binding.composite ||
		binding.binding.TypeName != layout.EnumV7.ElementType ||
		binding.slots != int(layout.ValueBytes/8) || binding.local < 0 ||
		len(binding.binding.DropFlags) != 0 || len(binding.leaves) != len(layout.OwnedLeaves) {
		return nil, false
	}
	id, err := semantics.CollectionEnumReleaseDescriptorV7(layout, f.types, f.descriptors)
	if err != nil || id != binding.binding.DescriptorID {
		return nil, false
	}
	tokens := make([]int, len(layout.OwnedLeaves))
	for i, physical := range layout.EnumV7.Leaves {
		leaf, found := collectionEnumLeafForSourcePathV10(binding.leaves, physical.Path)
		id, err := semantics.OwnedAllocationDescriptorIDV1(physical.TypeName)
		if !found || err != nil || leaf.descriptorID != id || leaf.slots != 2 ||
			leaf.storage != canonicalReleaseStorageAllocation || leaf.tokenLocal < 0 ||
			leaf.local != binding.local+int(physical.ValueOffset/8) ||
			!collectionSumBindingGuardsV10(binding.local, leaf.guards, physical) {
			return nil, false
		}
		tokens[i] = leaf.tokenLocal
	}
	return tokens, true
}

func (f *canonicalReleaseFunction) collectionEnumTransferSourceV7(
	checked semantics.CheckedFunc, op plir.Operation, binding canonicalReleaseBinding,
) bool {
	if !checked.ExplicitMemoryRuntimeV2 || !checked.CanonicalAggregateReleaseV1 ||
		op.Kind != plir.OpIndexStore || len(op.Inputs) != 3 ||
		op.Inputs[2] != binding.binding.ValueID || op.CollectionElementStoreV2 == nil {
		return false
	}
	fact := op.CollectionElementStoreV2
	info := f.types[fact.CollectionType]
	if info == nil || info.CollectionElement == nil || info.CollectionElement.EnumV7 == nil {
		return false
	}
	layout := info.CollectionElement
	id, err := semantics.CollectionEnumReleaseDescriptorV7(layout, f.types, f.descriptors)
	rootID, rootErr := semantics.OwnedAllocationDescriptorIDV1(info.Name)
	if err != nil || rootErr != nil || binding.binding.DescriptorID != id ||
		fact.DescriptorID != rootID || fact.Stride != layout.Stride ||
		!reflect.DeepEqual(fact.LeafDescriptorIDs, []string{id}) {
		return false
	}
	found := false
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.AssignStmt:
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				value, named := stmt.Value.(*frontend.IdentExpr)
				if !indexed || !named || releaseSource(stmt.At) != op.Source ||
					value.Name != binding.localName {
					continue
				}
				base, direct := index.Base.(*frontend.IdentExpr)
				found = direct && checked.Locals[base.Name].TypeName == fact.CollectionType &&
					op.Inputs[0] == base.Name ||
					f.closureCollectionFieldBaseV12(
						checked, index.Base, fact.CollectionType, op.Inputs[0],
					)
				found = found || f.collectionEnumStructFieldBaseV14(
					checked, index.Base, fact.CollectionType, op.Inputs[0],
				)
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			}
		}
	}
	walk(f.sourceBody)
	return found
}

func (l *lowerer) lowerCollectionEnumStoreV7(
	stmt *frontend.AssignStmt, index *frontend.IndexExpr,
) (bool, error) {
	baseType, err := l.inferExprType(index.Base)
	info := l.types[baseType]
	if err != nil || info == nil || info.CollectionElement == nil ||
		info.CollectionElement.EnumV7 == nil {
		return false, err
	}
	layout := info.CollectionElement
	f := l.canonicalRelease
	plans := l.takeCollectionTransferPlansV1(stmt.At)
	if f == nil || len(plans) != 1 {
		return true, canonicalReleaseUnsupported(baseType, "enum put claim")
	}
	binding := f.bindings[plans[0].BindingID]
	tokens, proved := f.collectionEnumBindingV7(binding, layout)
	if !proved {
		return true, canonicalReleaseUnsupported(f.name, "enum put guarded tokens")
	}
	if slots, err := l.lowerExpr(index.Base); err != nil || slots != 2 {
		return true, canonicalReleaseUnsupported(f.name, "enum put base")
	}
	if slots, err := l.lowerExpr(index.Index); err != nil || slots != 1 {
		return true, canonicalReleaseUnsupported(f.name, "enum put index")
	}
	stageStart := len(l.instrs)
	values := make([]int, binding.slots)
	base := l.allocScratchSlots(binding.slots)
	for slot := range values {
		values[slot] = base + slot
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[slot], Pos: stmt.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[0], Pos: stmt.At})
	if len(layout.EnumV7.ValuesV10) != 0 {
		l.stageCollectionSumValuesV10(stmt.At, binding.local, values, layout.EnumV7)
	} else {
		for _, variant := range layout.EnumV7.Cases {
			next := l.newLabel()
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: values[0], Pos: stmt.At})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: variant.Ordinal, Pos: stmt.At})
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: stmt.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: next, Pos: stmt.At})
			for _, offset := range variant.ValueOffsets {
				slot := int(offset / 8)
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + slot, Pos: stmt.At})
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[slot], Pos: stmt.At})
			}
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: next, Pos: stmt.At})
		}
	}
	stage := append([]ir.IRInstr(nil), l.instrs[stageStart:]...)
	hasMemory := l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0
	instr := ir.IRInstr{Kind: ir.IRCollectionPutV1, Pos: stmt.At,
		CollectionValueLocals: values, CollectionTokenLocals: tokens,
		CollectionAddressLocal: l.allocScratchSlots(1), CollectionPutEmptyOnly: !hasMemory,
		RequiresMemDomain: hasMemory, MemoryDomainLocal: l.memoryDomainLocal,
		AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
		ReleaseTransferPlan:     releasePlanIRRef(plans[0]),
	}
	if hasMemory {
		instr.RequirementUses = ir.IRRequirementUsesMemoryV1
	}
	applyCollectionLayoutV1(&instr, layout)
	l.emit(instr)
	site := f.collectionEnumSitesV7[len(l.instrs)-1]
	site.Stage = stage
	f.collectionEnumSitesV7[len(l.instrs)-1] = site
	return true, nil
}

func (l *lowerer) prepareCollectionEnumInstructionV7(instr *ir.IRInstr) {
	f := l.canonicalRelease
	if f == nil || !f.collectionOptionalExplicitV4() {
		return
	}
	layout := f.collectionNestedSourceLayoutV7(*instr)
	if layout == nil {
		layout = f.collectionEnumBorrowRestoreLayoutV18(*instr)
	}
	if layout == nil || layout.EnumV7 == nil {
		return
	}
	if leafLayout, local := f.collectionNestedDropLeafLayoutV7(*instr); leafLayout != nil &&
		leafLayout.NestedV7 == nil {
		instr.CollectionLengthLocal = local + 1
		frame := l.allocScratchSlots(3)
		instr.CollectionBaseLocal, instr.CollectionIndexLocal = frame, frame+1
		instr.CollectionAddressLocal = frame + 2
	}
	instr.CollectionValueOffsets, instr.CollectionTokenOffsets = nil, nil
	instr.CollectionLiveOffsets = nil
	applyCollectionLayoutV1(instr, layout)
	instr.ArgSlots = len(layout.ValueSlotOffsets)
	instr.CollectionEnumV7 = collectionEnumIRLayoutV7(layout.EnumV7)
	if f.collectionEnumSitesV7 == nil {
		f.collectionEnumSitesV7 = map[int]collectionEnumSiteV7{}
	}
	f.collectionEnumSitesV7[len(l.instrs)] = collectionEnumSiteV7{
		Kind: instr.Kind, Source: releaseSource(instr.Pos),
		Guard:  ir.CloneCollectionEnumV7(instr.CollectionEnumV7),
		Values: append([]int(nil), instr.CollectionValueLocals...),
		Tokens: append([]int(nil), instr.CollectionTokenLocals...),
		Frame: [4]int{instr.CollectionBaseLocal, instr.CollectionLengthLocal,
			instr.CollectionIndexLocal, instr.CollectionAddressLocal},
	}
}

func (f *canonicalReleaseFunction) collectionEnumPlanAtV7(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || index < 0 || index >= len(fn.Instrs) {
		return false
	}
	instr := fn.Instrs[index]
	info := f.types[binding.binding.TypeName]
	if instr.Kind != ir.IRCollectionPutV1 || instr.CollectionEnumV7 == nil ||
		info == nil || info.CollectionValue == nil || instr.ReleaseTransferPlan != ref {
		return false
	}
	op, found := f.operations[ref.ActionID]
	plan, planned := f.expected[ref.PlanID]
	if !found || !planned || plan.Role != plir.ReleaseUseTransfer || releasePlanIRRef(plan) != ref ||
		op.Source != releaseSource(instr.Pos) {
		return false
	}
	tokens, proved := f.collectionEnumBindingV7(binding, info.CollectionValue)
	if !proved || !reflect.DeepEqual(tokens, instr.CollectionTokenLocals) {
		return false
	}
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name == f.name {
			return f.collectionEnumTransferSourceV7(checked, op, binding)
		}
	}
	return false
}

func (f *canonicalReleaseFunction) validateCollectionEnumIRV7(fn ir.IRFunc) error {
	seen := 0
	for index, instr := range fn.Instrs {
		proof, required := f.collectionEnumSitesV7[index]
		layout := f.collectionNestedSourceLayoutV7(instr)
		if layout == nil {
			layout = f.collectionEnumBorrowRestoreLayoutV18(instr)
		}
		expected := layout != nil && layout.EnumV7 != nil
		if !required && !expected && instr.CollectionEnumV7 == nil {
			continue
		}
		if !required || !expected || !f.collectionOptionalExplicitV4() || instr.Kind != proof.Kind ||
			releaseSource(instr.Pos) != proof.Source ||
			!reflect.DeepEqual(instr.CollectionValueLocals, proof.Values) ||
			!reflect.DeepEqual(instr.CollectionTokenLocals, proof.Tokens) ||
			proof.Frame != ([4]int{instr.CollectionBaseLocal, instr.CollectionLengthLocal,
				instr.CollectionIndexLocal, instr.CollectionAddressLocal}) ||
			!reflect.DeepEqual(instr.CollectionEnumV7, proof.Guard) ||
			!reflect.DeepEqual(instr.CollectionEnumV7, collectionEnumIRLayoutV7(layout.EnumV7)) {
			return canonicalReleaseUnsupported(f.name, "enum collection source guard changed")
		}
		seen++
		if err := ir.ValidateCollectionEnumInstructionV7(instr); err != nil {
			return err
		}
		if _, err := semantics.CollectionEnumReleaseDescriptorV7(
			layout, f.types, f.descriptors,
		); err != nil {
			return err
		}
		if instr.Kind == ir.IRCollectionPutV1 {
			if f.closureCollectionRecordLeafPutAtV12(fn, index, layout) {
				continue
			}
			binding := f.bindings[instr.ReleaseTransferPlan.BindingID]
			if !f.collectionEnumPlanAtV7(fn, index, binding, instr.ReleaseTransferPlan) ||
				len(proof.Stage) == 0 || index < len(proof.Stage) ||
				!reflect.DeepEqual(proof.Stage, fn.Instrs[index-len(proof.Stage):index]) {
				return canonicalReleaseUnsupported(f.name, "enum collection guarded source transport changed")
			}
		}
		if instr.Kind == ir.IRCollectionTakeV1 && !f.collectionEnumTakeAtV8(
			fn, index, f.bindings[instr.ReleaseProducePlan.BindingID], instr.ReleaseProducePlan,
		) {
			return canonicalReleaseUnsupported(f.name, "enum collection take claim changed")
		}
	}
	if seen != len(f.collectionEnumSitesV7) {
		return canonicalReleaseUnsupported(f.name, "enum collection guard was removed")
	}
	return nil
}
