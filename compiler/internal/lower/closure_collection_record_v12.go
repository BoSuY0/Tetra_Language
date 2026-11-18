package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func closureCollectionRecordLayoutV12(layout *semantics.CollectionElementLayoutV1) bool {
	return layout != nil && layout.EnumV7 != nil && len(layout.EnumV7.Cases) == 0 &&
		len(layout.EnumV7.ValuesV10) != 0 && len(layout.EnumV7.TagsV10) != 0 &&
		len(layout.EnumV7.Leaves) == len(layout.OwnedLeaves) && len(layout.OwnedLeaves) != 0
}

func closureCollectionRecordBindingV12(
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
	types map[string]*semantics.TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	info := types[binding.TypeName]
	if info == nil || !closureCollectionRecordLayoutV12(info.CollectionValue) ||
		descriptor.ID != binding.DescriptorID ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(binding.DropFlags) != 0 || len(binding.Tokens) != len(info.CollectionValue.OwnedLeaves) {
		return false
	}
	id, err := semantics.CollectionEnumReleaseDescriptorV7(
		info.CollectionValue,
		types,
		descriptors,
	)
	return err == nil && id == binding.DescriptorID
}

func closureCollectionExprTypeV12(
	expr frontend.Expr,
	checked semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
) string {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		return checked.Locals[value.Name].TypeName
	case *frontend.FieldAccessExpr:
		base := closureCollectionExprTypeV12(value.Base, checked, types)
		info := types[base]
		if info != nil && info.Kind == semantics.TypeStruct {
			return info.FieldMap[value.Field].TypeName
		}
	}
	return ""
}

func checkedClosureCollectionRecordTakeV12(
	checked semantics.CheckedFunc,
	prog plir.Function,
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
	types map[string]*semantics.TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if checked.Decl == nil || !checked.ExplicitMemoryRuntimeV2 ||
		!checked.CanonicalAggregateReleaseV1 ||
		!closureCollectionRecordBindingV12(binding, descriptor, types, descriptors) {
		return false
	}
	_, localName, local := splitReleaseValueIDV12(binding.ValueID)
	if !local || checked.Locals[localName].TypeName != binding.TypeName {
		return false
	}
	info := types[binding.TypeName]
	matches := 0
	for _, op := range prog.Ops {
		if op.Kind != plir.OpIndexLoad || len(op.Inputs) != 2 || len(op.Outputs) != 1 ||
			op.Outputs[0] != binding.ValueID ||
			op.Note != fmt.Sprintf("collection_enum_take_v8 stride:%d", info.CollectionValue.Stride) {
			continue
		}
		var walk func([]frontend.Stmt)
		walk = func(body []frontend.Stmt) {
			for _, raw := range body {
				switch stmt := raw.(type) {
				case *frontend.LetStmt:
					index, indexed := stmt.Value.(*frontend.IndexExpr)
					if !indexed || stmt.Name != localName || releaseSource(index.At) != op.Source ||
						op.Inputs[0] != collectionNestedSourcePathV7(index.Base) {
						continue
					}
					base := types[closureCollectionExprTypeV12(index.Base, checked, types)]
					if base != nil && base.ElemType == binding.TypeName &&
						base.CollectionElement != nil &&
						reflect.DeepEqual(base.CollectionElement, info.CollectionValue) {
						matches++
					}
				case *frontend.WhileStmt:
					walk(stmt.Body)
				case *frontend.IfStmt:
					walk(stmt.Then)
					walk(stmt.Else)
				case *frontend.MatchStmt:
					for _, arm := range stmt.Cases {
						walk(arm.Body)
					}
				}
			}
		}
		walk(checked.Decl.Body)
	}
	return matches == 1
}

func splitReleaseValueIDV12(value string) (string, string, bool) {
	for index := 0; index < len(value); index++ {
		if value[index] == ':' {
			kind, name := value[:index], value[index+1:]
			return kind, name, kind == string(plir.ValueLocal) && name != ""
		}
	}
	return "", "", false
}

func (f *canonicalReleaseFunction) closureCollectionRecordWholePlanV12(
	plans []allocplan.ReleasePlanV1,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if f == nil || len(plans) != 1 || !closureCollectionRecordLayoutV12(layout) {
		return false
	}
	binding := f.bindings[plans[0].BindingID]
	descriptor := f.descriptors[binding.binding.DescriptorID]
	return binding.composite && binding.binding.TypeName == layout.EnumV7.ElementType &&
		closureCollectionRecordBindingV12(binding.binding, descriptor, f.types, f.descriptors)
}

func (f *canonicalReleaseFunction) closureCollectionRecordLeafSourceV12(
	plan allocplan.ReleasePlanV1,
	leaf semantics.CollectionOwnedLeafLayoutV1,
	binding canonicalReleaseBinding,
) bool {
	if f == nil || binding.composite || binding.storage != canonicalReleaseStorageAllocation ||
		binding.binding.TypeName != leaf.TypeName || binding.tokenValueID == "" {
		return false
	}
	op, found := f.operations[plan.ActionID]
	if !found || op.Kind != plir.OpIndexStore || op.Source != plan.ActionSource ||
		op.CollectionElementStoreV2 == nil || len(op.Inputs) < 3 ||
		len(op.ReleaseUses) != len(op.Inputs)-2 {
		return false
	}
	fact := op.CollectionElementStoreV2
	base := f.types[f.collectionNestedPathTypeV7(op.Inputs[0])]
	if base == nil || base.CollectionElement == nil ||
		!closureCollectionRecordLayoutV12(base.CollectionElement) ||
		fact.CollectionType != base.Name || fact.Stride != base.CollectionElement.Stride ||
		len(fact.LeafDescriptorIDs) != len(base.CollectionElement.OwnedLeaves) {
		return false
	}
	leafID, err := semantics.OwnedAllocationDescriptorIDV1(leaf.TypeName)
	if err != nil || binding.binding.DescriptorID != leafID {
		return false
	}
	useIndex := -1
	for index, use := range op.ReleaseUses {
		if use.Role == plir.ReleaseUseTransfer && use.BindingID == plan.BindingID &&
			use.DescriptorID == leafID && plan.DescriptorID == leafID &&
			op.Inputs[index+2] == binding.binding.ValueID {
			if useIndex >= 0 {
				return false
			}
			useIndex = index
		}
	}
	if useIndex < 0 {
		return false
	}
	matches := 0
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.AssignStmt:
				index, indexed := stmt.Target.(*frontend.IndexExpr)
				source, named := stmt.Value.(*frontend.IdentExpr)
				if !indexed || !named || releaseSource(stmt.At) != op.Source ||
					collectionNestedSourcePathV7(index.Base) != op.Inputs[0] {
					continue
				}
				path := source.Name
				if leaf.Path != "" {
					path += "." + leaf.Path
				}
				owner := f.aliases[path]
				if owner == "" && path == binding.localName {
					owner = path
				}
				if owner == binding.localName &&
					f.collectionNestedPathTypeV7(source.Name) == base.ElemType {
					matches++
				}
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.MatchStmt:
				for _, arm := range stmt.Cases {
					walk(arm.Body)
				}
			}
		}
	}
	walk(f.sourceBody)
	return matches == 1
}

func (l *lowerer) lowerClosureCollectionRecordLeafStoreV12(
	stmt *frontend.AssignStmt,
	index *frontend.IndexExpr,
) (bool, error) {
	if l == nil || stmt == nil || index == nil || l.canonicalRelease == nil {
		return false, nil
	}
	baseType, err := l.inferExprType(index.Base)
	info := l.types[baseType]
	if err != nil || info == nil || !closureCollectionRecordLayoutV12(info.CollectionElement) {
		return false, err
	}
	f := l.canonicalRelease
	plansAtSource := f.transferBySource[releaseSource(stmt.At)]
	if f.closureCollectionRecordWholePlanV12(plansAtSource, info.CollectionElement) {
		return false, nil
	}
	layout := info.CollectionElement
	if len(plansAtSource) != len(layout.OwnedLeaves) {
		return true, canonicalReleaseUnsupported(f.name, "closure collection record active leaf count")
	}
	if slots, lowerErr := l.lowerExpr(index.Base); lowerErr != nil || slots != 2 {
		return true, canonicalReleaseUnsupported(f.name, "closure collection record put base")
	}
	if slots, lowerErr := l.lowerExpr(index.Index); lowerErr != nil || slots != 1 {
		return true, canonicalReleaseUnsupported(f.name, "closure collection record put index")
	}
	stageStart := len(l.instrs)
	slots, err := l.lowerExprAs(stmt.Value, layout.EnumV7.ElementType)
	if err != nil {
		return true, err
	}
	if slots != int(layout.ValueBytes/8) {
		return true, canonicalReleaseUnsupported(f.name, "closure collection record value slots")
	}
	values := make([]int, slots)
	base := l.allocScratchSlots(slots)
	for slot := slots - 1; slot >= 0; slot-- {
		values[slot] = base + slot
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[slot], Pos: stmt.At})
	}
	plans := l.takeCollectionTransferPlansV1(stmt.At)
	tokens, err := l.collectionPlanTokenLocalsV1(plans, layout.OwnedLeaves)
	if err != nil {
		return true, err
	}
	hasMemory := l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0
	instr := ir.IRInstr{
		Kind:                    ir.IRCollectionPutV1,
		ArgSlots:                slots,
		CollectionValueLocals:   values,
		CollectionTokenLocals:   tokens,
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
	l.emitWithLeafPlansV1(instr, plans)
	putIndex := len(l.instrs) - 1
	site, found := f.collectionEnumSitesV7[putIndex]
	if !found || putIndex < stageStart {
		return true, canonicalReleaseUnsupported(f.name, "closure collection record guarded site")
	}
	site.Stage = append([]ir.IRInstr(nil), l.instrs[stageStart:putIndex]...)
	f.collectionEnumSitesV7[putIndex] = site
	if sourceLocal, moved := l.ownedAllocCleanupLocalForExpr(stmt.Value); moved {
		l.markMovedOwnedLocal(sourceLocal, -1)
		l.forgetOwnedAllocCleanupLocal(sourceLocal)
	}
	return true, nil
}

func (f *canonicalReleaseFunction) closureCollectionRecordLeafPutAtV12(
	fn ir.IRFunc,
	index int,
	layout *semantics.CollectionElementLayoutV1,
) bool {
	if f.closureCollectionLeaflessPutAtV15(fn, index, layout) {
		return true
	}
	if f == nil || index < 0 || index >= len(fn.Instrs) ||
		!closureCollectionRecordLayoutV12(layout) {
		return false
	}
	instr := fn.Instrs[index]
	proof, proved := f.collectionEnumSitesV7[index]
	site, planned := f.leafPlanSites[index]
	if !proved || !planned || instr.Kind != ir.IRCollectionPutV1 ||
		instr.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{}) ||
		len(site.leaves) != len(layout.OwnedLeaves) ||
		len(instr.CollectionTokenLocals) != len(layout.OwnedLeaves) ||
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
	used := make([]bool, len(site.leaves))
	for leafIndex, leaf := range layout.OwnedLeaves {
		matched := -1
		for planIndex, candidate := range site.leaves {
			if used[planIndex] {
				continue
			}
			plan, found := f.expected[candidate.Plan.PlanID]
			binding := f.bindings[candidate.Plan.BindingID]
			if !found || releasePlanIRRef(plan) != candidate.Plan ||
				plan.Role != plir.ReleaseUseTransfer ||
				!f.closureCollectionRecordLeafSourceV12(plan, leaf, binding) {
				continue
			}
			token, found := f.tokenLocals[binding.tokenValueID]
			if !found || token != candidate.TokenLocal || token != instr.CollectionTokenLocals[leafIndex] {
				return false
			}
			matched = planIndex
			break
		}
		if matched < 0 {
			return false
		}
		used[matched] = true
	}
	return true
}
