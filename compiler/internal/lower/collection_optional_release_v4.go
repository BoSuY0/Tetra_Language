package lower

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func collectionOptionalIRLayoutV4(
	layout *semantics.CollectionOptionalElementLayoutV4,
) *ir.CollectionOptionalElementV4 {
	if layout == nil {
		return nil
	}
	out := &ir.CollectionOptionalElementV4{
		ValueBytes: layout.ValueBytes, Stride: layout.Stride, TagOffset: layout.TagOffset,
		FilledOffset: layout.FilledOffset, PresentValue: 1,
	}
	for _, leaf := range layout.Leaves {
		out.Leaves = append(out.Leaves, ir.CollectionOptionalLeafV4{
			ValueOffset: leaf.ValueOffset, TokenOffset: leaf.TokenOffset,
			LiveOffset: leaf.LiveOffset,
			TagOffset:  leaf.TagOffset, PresentValue: leaf.PresentValue,
		})
	}
	return out
}

func annotateCollectionMakeLayoutV4(
	instr *ir.IRInstr, layout *semantics.CollectionElementLayoutV1,
) {
	instr.CollectionStride = layout.Stride
	if layout.OptionalV4 != nil {
		applyCollectionLayoutV1(instr, layout)
	}
}

func (l *lowerer) collectionOptionalPlanTokensV4(
	plans []allocplan.ReleasePlanV1, leaves []semantics.CollectionOwnedLeafLayoutV1,
	layout *semantics.CollectionElementLayoutV1,
) ([]int, bool, error) {
	if l == nil || l.canonicalRelease == nil || len(plans) != 1 {
		return nil, false, nil
	}
	f := l.canonicalRelease
	binding := f.bindings[plans[0].BindingID]
	if !binding.composite {
		return nil, false, nil
	}
	if layout == nil {
		info := l.types[binding.binding.TypeName]
		if info == nil || info.CollectionValue == nil || info.CollectionValue.OptionalV4 == nil {
			return nil, false, nil
		}
		layout = info.CollectionValue
	}
	if !reflect.DeepEqual(leaves, layout.OwnedLeaves) ||
		!f.collectionOptionalBindingV4(binding, layout) {
		return nil, true, canonicalReleaseUnsupported(f.name, "guarded collection sum binding")
	}
	locals := make([]int, len(binding.leaves))
	for index, leaf := range binding.leaves {
		locals[index] = leaf.tokenLocal
		l.islandSliceOwnerTokens[binding.localName+"."+leaf.path] = leaf.tokenLocal
	}
	return locals, true, nil
}

// The base and index are already on the stack. An observation has no token
// claim. A take produces one guarded sum claim, including its absent state.
func (l *lowerer) lowerCollectionOptionalIndexV4(
	index *frontend.IndexExpr, elemType string,
) (bool, int, error) {
	baseType, err := l.inferExprType(index.Base)
	if err != nil {
		return false, 0, err
	}
	info := l.types[baseType]
	if info == nil || info.CollectionElement == nil || info.CollectionElement.OptionalV4 == nil {
		return false, 0, nil
	}
	layout := info.CollectionElement
	if layout.OptionalV4.ElementType != elemType || info.Kind != semantics.TypeSlice {
		return true, 0, canonicalReleaseUnsupported(l.canonicalRelease.name,
			"guarded collection index source layout")
	}
	plans := l.takeCollectionProducePlansV1(index.At)
	instr := ir.IRInstr{Kind: ir.IRCollectionLoadV1, Pos: index.At}
	applyCollectionLayoutV1(&instr, layout)
	if len(plans) != 0 {
		var takeLayout *semantics.CollectionElementLayoutV1
		if semantics.IsNominalOptionalCollectionV4(info) && len(plans) == 1 {
			f := l.canonicalRelease
			takeLayout = f.collectionOptionalActionLayoutV4(
				f.operations[plans[0].ActionID], f.bindings[plans[0].BindingID],
				plir.ReleaseUseProduce,
			)
			if takeLayout != layout {
				return true, 0, canonicalReleaseUnsupported(f.name, "unchecked nominal take layout")
			}
		}
		tokens, proved, tokenErr := l.collectionOptionalPlanTokensV4(
			plans, layout.OwnedLeaves, takeLayout,
		)
		if tokenErr != nil || !proved {
			return true, 0, canonicalReleaseUnsupported(l.canonicalRelease.name,
				"guarded collection take token transport")
		}
		instr.Kind = ir.IRCollectionTakeV1
		instr.CollectionTokenLocals = tokens
		instr.ReleaseProducePlan = releasePlanIRRef(plans[0])
	}
	l.emit(instr)
	return true, int(layout.ValueBytes / 8), nil
}

func (l *lowerer) lowerCollectionOptionalStoreV4(
	stmt *frontend.AssignStmt, index *frontend.IndexExpr,
) (bool, error) {
	baseType, err := l.inferExprType(index.Base)
	info := l.types[baseType]
	if err != nil || info == nil || info.CollectionElement == nil ||
		info.CollectionElement.OptionalV4 == nil {
		return false, err
	}
	layout := info.CollectionElement
	plans := l.takeCollectionTransferPlansV1(stmt.At)
	var nominalLayout *semantics.CollectionElementLayoutV1
	if semantics.IsNominalOptionalCollectionV4(info) {
		nominalLayout = layout
	}
	tokens, proved, err := l.collectionOptionalPlanTokensV4(plans, layout.OwnedLeaves, nominalLayout)
	if err != nil || !proved || len(plans) != 1 {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name,
			"guarded optional collection put needs one source claim")
	}
	binding := l.canonicalRelease.bindings[plans[0].BindingID]
	if slots, err := l.lowerExpr(index.Base); err != nil || slots != 2 {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name,
			"guarded optional collection put base")
	}
	if slots, err := l.lowerExpr(index.Index); err != nil || slots != 1 {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name,
			"guarded optional collection put index")
	}
	valueBase := l.allocScratchSlots(binding.slots)
	values := make([]int, binding.slots)
	for slot := range values {
		values[slot] = valueBase + slot
	}
	tag := int(layout.OptionalV4.TagOffset / 8)
	for slot := 0; slot < tag; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[slot], Pos: stmt.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + tag, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[tag], Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: values[tag], Pos: stmt.At})
	absent := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: absent, Pos: stmt.At})
	for slot := 0; slot < tag; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + slot, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: values[slot], Pos: stmt.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: absent, Pos: stmt.At})
	hasMemory := l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0
	store := l.canonicalRelease.operations[plans[0].ActionID].CollectionElementStoreV2
	refill := store != nil && store.RefillV4 != nil
	instr := ir.IRInstr{
		Kind: ir.IRCollectionPutV1, Pos: stmt.At,
		CollectionValueLocals: values, CollectionTokenLocals: tokens,
		CollectionAddressLocal: l.allocScratchSlots(1), CollectionPutEmptyOnly: !hasMemory || refill,
		RequiresMemDomain: hasMemory, MemoryDomainLocal: l.memoryDomainLocal,
		AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
		ReleaseTransferPlan:     releasePlanIRRef(plans[0]),
	}
	if hasMemory {
		instr.RequirementUses = ir.IRRequirementUsesMemoryV1
	}
	applyCollectionLayoutV1(&instr, layout)
	l.emit(instr)
	return true, nil
}

func (f *canonicalReleaseFunction) collectionOptionalBindingV4(
	binding canonicalReleaseBinding, layout *semantics.CollectionElementLayoutV1,
) bool {
	if f == nil || layout == nil || layout.OptionalV4 == nil || !binding.composite ||
		binding.binding.TypeName != layout.OptionalV4.ElementType ||
		binding.slots != int(layout.ValueBytes/8) || binding.local < 0 ||
		len(binding.binding.DropFlags) != 0 || len(binding.leaves) != len(layout.OwnedLeaves) {
		return false
	}
	id, err := semantics.CollectionOptionalReleaseDescriptorV4(layout, f.types, f.descriptors)
	if err != nil || binding.binding.DescriptorID != id {
		return false
	}
	for index, leaf := range binding.leaves {
		physical := layout.OptionalV4.Leaves[index]
		id, err := semantics.OwnedAllocationDescriptorIDV1(physical.TypeName)
		if err != nil || leaf.path != physical.Path || leaf.descriptorID != id ||
			leaf.storage != canonicalReleaseStorageAllocation || leaf.slots != 2 ||
			leaf.local != binding.local+int(physical.ValueOffset/8) || leaf.tokenLocal < 0 ||
			len(leaf.guards) != 1 || leaf.guards[0].kind !=
			releasecontract.ReleaseGuardOptionalPresent ||
			leaf.guards[0].valueLocal != binding.local+int(physical.TagOffset/8) {
			return false
		}
	}
	return true
}

// Scheduling a whole optional put requires the checked source and the exact
// sum descriptor. A flat leaf marker cannot authorize this transfer.
func (f *canonicalReleaseFunction) collectionOptionalTransferSourceV4(
	checked semantics.CheckedFunc, op plir.Operation, binding canonicalReleaseBinding,
) bool {
	if !checked.ExplicitMemoryRuntimeV2 || !checked.CanonicalAggregateReleaseV1 ||
		op.Kind != plir.OpIndexStore || len(op.Inputs) != 3 ||
		op.Inputs[2] != binding.binding.ValueID || op.CollectionElementStoreV2 == nil {
		return false
	}
	fact := op.CollectionElementStoreV2
	info := f.types[fact.CollectionType]
	if info == nil || info.Kind != semantics.TypeSlice || info.CollectionElement == nil ||
		info.CollectionElement.OptionalV4 == nil || info.ElemType != binding.binding.TypeName {
		return false
	}
	layout := info.CollectionElement
	id, err := semantics.CollectionOptionalReleaseDescriptorV4(layout, f.types, f.descriptors)
	rootID, rootErr := semantics.OwnedAllocationDescriptorIDV1(info.Name)
	if err != nil || rootErr != nil || binding.binding.DescriptorID != id ||
		fact.DescriptorID != rootID || fact.Stride != layout.Stride ||
		!reflect.DeepEqual(fact.LeafDescriptorIDs, []string{id}) ||
		binding.slots != int(layout.ValueBytes/8) || len(binding.binding.DropFlags) != 0 {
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
				if direct {
					local := checked.Locals[base.Name]
					found = local.TypeName == fact.CollectionType && op.Inputs[0] == base.Name
				}
			case *frontend.WhileStmt:
				walk(stmt.Body)
			case *frontend.IfStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.IfLetStmt:
				walk(stmt.Then)
				walk(stmt.Else)
			}
		}
	}
	walk(f.sourceBody)
	return found
}

func (f *canonicalReleaseFunction) collectionOptionalPlanAtV4(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
	role plir.ReleaseUseRole,
) bool {
	if f == nil || index < 0 || index >= len(fn.Instrs) {
		return false
	}
	instr := fn.Instrs[index]
	op, found := f.operations[ref.ActionID]
	plan, planned := f.expected[ref.PlanID]
	layout := f.collectionOptionalActionLayoutV4(op, binding, role)
	if !found || !planned || plan.Role != role || releasePlanIRRef(plan) != ref ||
		layout == nil || instr.CollectionOptionalV4 == nil ||
		!f.collectionOptionalBindingV4(binding, layout) ||
		op.Source != releaseSource(instr.Pos) || len(op.Inputs) < 2 ||
		!reflect.DeepEqual(instr.CollectionOptionalV4,
			collectionOptionalIRLayoutV4(layout.OptionalV4)) ||
		ir.ValidateCollectionOptionalInstructionV4(instr) != nil ||
		len(instr.CollectionTokenLocals) != len(binding.leaves) {
		return false
	}
	for leafIndex, leaf := range binding.leaves {
		if instr.CollectionTokenLocals[leafIndex] != leaf.tokenLocal {
			return false
		}
	}
	switch role {
	case plir.ReleaseUseProduce:
		if instr.Kind != ir.IRCollectionTakeV1 || op.Kind != plir.OpIndexLoad ||
			op.Note != fmt.Sprintf("collection_optional_take_v4 stride:%d",
				layout.Stride) || len(op.Outputs) != 1 ||
			op.Outputs[0] != binding.binding.ValueID || instr.ReleaseProducePlan != ref ||
			!canonicalReleaseBindingRangeStoredAfter(fn, index, binding) {
			return false
		}
		for _, token := range binding.binding.Tokens {
			if token.Allocation != (releasecontract.ReleaseAllocationRefV1{
				Kind: releasecontract.ReleaseAllocationInherited,
			}) {
				return false
			}
		}
		return true
	case plir.ReleaseUseTransfer:
		if instr.Kind != ir.IRCollectionPutV1 || op.Kind != plir.OpIndexStore ||
			len(op.Inputs) != 3 || op.Inputs[2] != binding.binding.ValueID ||
			instr.ReleaseTransferPlan != ref || len(instr.CollectionValueLocals) != binding.slots ||
			index < 13 || binding.slots != 3 {
			return false
		}
		if store := op.CollectionElementStoreV2; store != nil && store.RefillV4 != nil &&
			(!instr.CollectionPutEmptyOnly || !instr.RequiresMemDomain) {
			return false
		}
		return collectionOptionalPutInputsV4(fn, index, binding)
	}
	return false
}

func collectionOptionalPutInputsV4(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) bool {
	if index < 13 || index >= len(fn.Instrs) || binding.slots != 3 {
		return false
	}
	values := fn.Instrs[index].CollectionValueLocals
	if len(values) != 3 {
		return false
	}
	for slot := 0; slot < 2; slot++ {
		zero, store := fn.Instrs[index-13+slot*2], fn.Instrs[index-12+slot*2]
		load, copy := fn.Instrs[index-5+slot*2], fn.Instrs[index-4+slot*2]
		if zero.Kind != ir.IRConstI32 || zero.Imm != 0 ||
			store.Kind != ir.IRStoreLocal || store.Local != values[slot] ||
			load.Kind != ir.IRLoadLocal || load.Local != binding.local+slot ||
			copy.Kind != ir.IRStoreLocal || copy.Local != values[slot] {
			return false
		}
	}
	tag, store := fn.Instrs[index-9], fn.Instrs[index-8]
	test, branch, label := fn.Instrs[index-7], fn.Instrs[index-6], fn.Instrs[index-1]
	return tag.Kind == ir.IRLoadLocal && tag.Local == binding.local+2 &&
		store.Kind == ir.IRStoreLocal && store.Local == values[2] &&
		test.Kind == ir.IRLoadLocal && test.Local == values[2] &&
		branch.Kind == ir.IRJmpIfZero && label.Kind == ir.IRLabel && branch.Label == label.Label
}

// Source-backed proof applies to make, read, take, put and drop. An annotation
// cannot create its own optional layout, descriptor, tag or source owner.
func (f *canonicalReleaseFunction) validateCollectionOptionalIRV4(fn ir.IRFunc) error {
	for index, instr := range fn.Instrs {
		expected := f.collectionOptionalSourceLayoutV4(instr)
		if expected == nil && instr.CollectionOptionalV4 == nil {
			continue
		}
		if expected == nil || instr.CollectionOptionalV4 == nil ||
			!f.collectionOptionalExplicitV4() {
			return canonicalReleaseUnsupported(
				f.name, "guarded collection annotation missing or invented",
			)
		}
		if err := ir.ValidateCollectionOptionalInstructionV4(instr); err != nil {
			return err
		}
		var layout *semantics.CollectionElementLayoutV1
		switch instr.Kind {
		case ir.IRCollectionMakeV1, ir.IRDropOwned:
			binding := f.bindings[instr.ReleasePlan.BindingID]
			info := f.types[binding.binding.TypeName]
			if info != nil && binding.storage == canonicalReleaseStorageAllocation &&
				binding.slots == 2 {
				layout = info.CollectionElement
			}
		case ir.IRCollectionTakeV1, ir.IRCollectionPutV1:
			ref, role := instr.ReleaseProducePlan, plir.ReleaseUseProduce
			if instr.Kind == ir.IRCollectionPutV1 {
				ref, role = instr.ReleaseTransferPlan, plir.ReleaseUseTransfer
			}
			binding := f.bindings[ref.BindingID]
			if !f.collectionOptionalPlanAtV4(fn, index, binding, ref, role) {
				return canonicalReleaseUnsupported(
					f.name, "guarded collection source claim changed",
				)
			}
			layout = expected
		case ir.IRCollectionLoadV1:
			for _, op := range f.operations {
				if op.Source != releaseSource(instr.Pos) || op.CollectionElementReadV2 == nil {
					continue
				}
				info := f.types[op.CollectionElementReadV2.CollectionType]
				if info != nil {
					layout = info.CollectionElement
				}
			}
		}
		if layout == nil || layout.OptionalV4 == nil ||
			!reflect.DeepEqual(
				instr.CollectionOptionalV4, collectionOptionalIRLayoutV4(layout.OptionalV4),
			) {
			return canonicalReleaseUnsupported(f.name, "guarded collection source layout changed")
		}
		if _, err := semantics.CollectionOptionalReleaseDescriptorV4(
			layout, f.types, f.descriptors,
		); err != nil {
			return err
		}
		if instr.Kind != ir.IRDropOwned && !f.collectionOptionalSourceIndexV4(instr, layout) {
			return canonicalReleaseUnsupported(f.name, "guarded collection checked source missing")
		}
	}
	return nil
}

func (f *canonicalReleaseFunction) collectionOptionalExplicitV4() bool {
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return false
	}
	if f.optionalSourceIndexedV19 {
		fn := f.optionalSourceFunctionV19
		return fn != nil && fn.ExplicitMemoryRuntimeV2 && fn.CanonicalAggregateReleaseV1
	}
	// Isolated fixtures can construct a function without the production builder.
	for _, fn := range f.sourceCheckedProgramV1.Funcs {
		if fn.Name == f.name {
			return fn.ExplicitMemoryRuntimeV2 && fn.CanonicalAggregateReleaseV1
		}
	}
	return false
}

func (f *canonicalReleaseFunction) indexCollectionOptionalSourceV19() {
	f.optionalSourceIndexedV19 = true
	if f.sourceCheckedProgramV1 == nil {
		return
	}
	for i := range f.sourceCheckedProgramV1.Funcs {
		fn := &f.sourceCheckedProgramV1.Funcs[i]
		if fn.Name == f.name {
			f.optionalSourceFunctionV19 = fn
			return
		}
	}
}

func (f *canonicalReleaseFunction) collectionOptionalSourceLayoutV4(
	instr ir.IRInstr,
) *semantics.CollectionElementLayoutV1 {
	var layout *semantics.CollectionElementLayoutV1
	switch instr.Kind {
	case ir.IRCollectionMakeV1, ir.IRDropOwned:
		binding := f.bindings[instr.ReleasePlan.BindingID]
		if info := f.types[binding.binding.TypeName]; info != nil {
			layout = info.CollectionElement
		}
	case ir.IRCollectionTakeV1, ir.IRCollectionPutV1:
		ref, role := instr.ReleaseProducePlan, plir.ReleaseUseProduce
		if instr.Kind == ir.IRCollectionPutV1 {
			ref, role = instr.ReleaseTransferPlan, plir.ReleaseUseTransfer
		}
		layout = f.collectionOptionalActionLayoutV4(
			f.operations[ref.ActionID], f.bindings[ref.BindingID], role,
		)
	case ir.IRCollectionLoadV1:
		for _, op := range f.operations {
			if op.Source == releaseSource(instr.Pos) && op.CollectionElementReadV2 != nil {
				if info := f.types[op.CollectionElementReadV2.CollectionType]; info != nil {
					layout = info.CollectionElement
				}
			}
		}
	}
	if layout != nil && layout.OptionalV4 != nil {
		return layout
	}
	return nil
}

func (f *canonicalReleaseFunction) collectionOptionalActionLayoutV4(
	op plir.Operation, binding canonicalReleaseBinding, role plir.ReleaseUseRole,
) *semantics.CollectionElementLayoutV1 {
	if fact := op.CollectionOptionalMoveOutV4; role == plir.ReleaseUseProduce && fact != nil {
		backing := f.bindings[fact.BackingBindingID]
		root := f.types[backing.binding.TypeName]
		if semantics.IsNominalOptionalCollectionV4(root) && root.Kind == semantics.TypeSlice &&
			root.ElemType == binding.binding.TypeName && fact.TakenBindingID == binding.binding.ID {
			return root.CollectionElement
		}
		return nil
	}
	if role == plir.ReleaseUseTransfer {
		if store := op.CollectionElementStoreV2; store != nil {
			root := f.types[store.CollectionType]
			if semantics.IsNominalOptionalCollectionV4(root) && root.Kind == semantics.TypeSlice &&
				root.ElemType == binding.binding.TypeName {
				return root.CollectionElement
			}
		}
	}
	if info := f.types[binding.binding.TypeName]; info != nil {
		return info.CollectionValue
	}
	return nil
}

func (f *canonicalReleaseFunction) collectionOptionalSourceIndexV4(
	instr ir.IRInstr, layout *semantics.CollectionElementLayoutV1,
) bool {
	source := releaseSource(instr.Pos)
	found := false
	checked := semantics.CheckedFunc{}
	for _, candidate := range f.sourceCheckedProgramV1.Funcs {
		if candidate.Name == f.name {
			checked = candidate
			break
		}
	}
	indexSource := func(index *frontend.IndexExpr) bool {
		base, direct := index.Base.(*frontend.IdentExpr)
		if !direct {
			return false
		}
		local, declared := checked.Locals[base.Name]
		info := f.types[local.TypeName]
		if !declared || info == nil || !reflect.DeepEqual(info.CollectionElement, layout) {
			return false
		}
		for _, op := range f.operations {
			if op.Source != source || len(op.Inputs) < 2 || op.Inputs[0] != base.Name {
				continue
			}
			if instr.Kind == ir.IRCollectionLoadV1 && op.CollectionElementReadV2 != nil {
				return op.CollectionElementReadV2.CollectionType == local.TypeName
			}
			if instr.Kind == ir.IRCollectionTakeV1 && op.ID == instr.ReleaseProducePlan.ActionID {
				return op.Kind == plir.OpIndexLoad
			}
			if instr.Kind == ir.IRCollectionPutV1 && op.ID == instr.ReleaseTransferPlan.ActionID &&
				op.CollectionElementStoreV2 != nil {
				return op.CollectionElementStoreV2.CollectionType == local.TypeName
			}
		}
		return false
	}
	var expr func(frontend.Expr)
	expr = func(raw frontend.Expr) {
		if raw == nil {
			return
		}
		switch e := raw.(type) {
		case *frontend.CallExpr:
			if instr.Kind == ir.IRCollectionMakeV1 && releaseSource(e.At) == source &&
				e.Name == "core.collection_new" && strings.HasPrefix(e.ResolvedType, "[](") &&
				e.ResolvedType == f.bindings[instr.ReleasePlan.BindingID].binding.TypeName {
				info := f.types[e.ResolvedType]
				found = info != nil && reflect.DeepEqual(info.CollectionElement, layout)
			}
			for _, arg := range e.Args {
				expr(arg)
			}
		case *frontend.IndexExpr:
			if instr.Kind != ir.IRCollectionMakeV1 && releaseSource(e.At) == source {
				found = indexSource(e)
			}
			expr(e.Base)
			expr(e.Index)
		case *frontend.FieldAccessExpr:
			expr(e.Base)
		case *frontend.BinaryExpr:
			expr(e.Left)
			expr(e.Right)
		case *frontend.UnaryExpr:
			expr(e.X)
		}
	}
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.LetStmt:
				expr(stmt.Value)
			case *frontend.AssignStmt:
				if instr.Kind == ir.IRCollectionPutV1 && releaseSource(stmt.At) == source {
					index, indexed := stmt.Target.(*frontend.IndexExpr)
					value, named := stmt.Value.(*frontend.IdentExpr)
					binding := f.bindings[instr.ReleaseTransferPlan.BindingID]
					found = indexed && named && value.Name == binding.localName && indexSource(index)
				}
				expr(stmt.Target)
				expr(stmt.Value)
			case *frontend.ReturnStmt:
				expr(stmt.Value)
			case *frontend.WhileStmt:
				expr(stmt.Cond)
				walk(stmt.Body)
			case *frontend.IfStmt:
				expr(stmt.Cond)
				walk(stmt.Then)
				walk(stmt.Else)
			case *frontend.IfLetStmt:
				expr(stmt.Value)
				walk(stmt.Then)
				walk(stmt.Else)
			}
		}
	}
	walk(f.sourceBody)
	return found
}
