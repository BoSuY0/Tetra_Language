package lower

import (
	"strconv"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// This source shape is a lowering candidate only. The release-plan and final
// IR verifiers must independently prove its owner, guards, and view lifetime.
type guardedConsumedViewShapeV2 struct {
	ifLet            *frontend.IfLetStmt
	match            *frontend.MatchStmt
	heldCase         int
	otherCase        int
	ownerName        string
	viewName         string
	rootName         string
	rootType         string
	bindingID        string
	heapBindingID    string
	ordinal          int32
	ownerLocal       int
	viewLocal        int
	viewTokenLocal   int
	viewDropPlanID   string
	viewCleared      bool
	makeAllocationID string
	makeLength       int32
	hasWrite         bool
	writeValue       int32
}

func guardedConsumedViewShapeFromCheckedV2(
	checked semantics.CheckedFunc,
	bindings map[string]canonicalReleaseBinding,
	types map[string]*semantics.TypeInfo,
	allocations []allocplan.Allocation,
) *guardedConsumedViewShapeV2 {
	if checked.Decl == nil || len(bindings) == 0 {
		return nil
	}
	var island canonicalReleaseBinding
	rootName, rootType, rootDescriptor := "", "", ""
	islandCount := 0
	heapCount := 0
	for _, binding := range bindings {
		entry := binding.guardedParam
		if !binding.entry || binding.composite || entry == nil || len(entry.guards) != 2 ||
			(binding.storage != canonicalReleaseStorageIsland &&
				binding.storage != canonicalReleaseStorageAllocation) {
			return nil
		}
		if rootName == "" {
			rootName, rootType, rootDescriptor = entry.rootName, entry.rootType, entry.rootDescriptorID
		}
		if entry.rootName != rootName || entry.rootType != rootType ||
			entry.rootDescriptorID != rootDescriptor || rootName == "" || rootDescriptor == "" {
			return nil
		}
		if binding.storage == canonicalReleaseStorageIsland {
			island, islandCount = binding, islandCount+1
		} else {
			heapCount++
			if heapCount > 1 {
				return nil
			}
		}
	}
	if islandCount != 1 {
		return nil
	}
	root := types[rootType]
	if root == nil || root.Kind != semantics.TypeOptional {
		return nil
	}
	enum := types[root.ElemType]
	if enum == nil || enum.Kind != semantics.TypeEnum || len(enum.EnumCases) != 2 {
		return nil
	}
	stmts := checked.Decl.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return nil
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 2 || !guardedViewNumberReturnV2(stmts[1]) {
		return nil
	}
	outer, ok := stmts[0].(*frontend.IfLetStmt)
	if !ok || outer.Pattern != nil || len(outer.Else) != 0 || len(outer.Then) != 1 ||
		outer.Name == "" || outer.ValueLocal == "" || !guardedViewIdentV2(outer.Value, rootName) {
		return nil
	}
	inner, ok := outer.Then[0].(*frontend.MatchStmt)
	if !ok || len(inner.Cases) != 2 || inner.ScrutineeLocal == "" ||
		!guardedViewIdentV2(inner.Value, outer.Name) {
		return nil
	}
	if local, found := checked.Locals[rootName]; !found || local.TypeName != rootType ||
		local.Mutable {
		return nil
	}
	if local, found := checked.Locals[outer.Name]; !found || local.TypeName != root.ElemType {
		return nil
	}
	if island.guardedParam == nil || len(island.guardedParam.guards) != 2 {
		return nil
	}
	ordinal := island.guardedParam.guards[1].ExpectedOrdinal
	if ordinal < 0 || ordinal >= int32(len(enum.EnumCases)) {
		return nil
	}
	result := &guardedConsumedViewShapeV2{
		ifLet: outer, match: inner, heldCase: -1, otherCase: -1,
		rootName: rootName, rootType: rootType, bindingID: island.binding.ID,
		ordinal: ordinal,
	}
	for _, binding := range bindings {
		if binding.storage == canonicalReleaseStorageAllocation {
			result.heapBindingID = binding.binding.ID
		}
	}
	for index, candidate := range inner.Cases {
		if candidate.Default || candidate.Guard != nil {
			return nil
		}
		pattern, ok := candidate.Pattern.(*frontend.EnumCasePatternExpr)
		if ok && pattern.EnumType == root.ElemType && pattern.EnumOrdinal == ordinal {
			caseInfo := enum.EnumCases[ordinal]
			if pattern.CaseName != caseInfo.Name ||
				len(pattern.Bindings) != len(caseInfo.PayloadTypes) {
				return nil
			}
			ownerIndex := -1
			for payloadIndex := range pattern.Bindings {
				if island.guardedParam.leafPath == rootName+"."+pattern.CaseName+"."+strconv.Itoa(
					payloadIndex,
				) &&
					caseInfo.PayloadTypes[payloadIndex] == "island" {
					ownerIndex = payloadIndex
				}
			}
			if ownerIndex < 0 {
				return nil
			}
			result.ownerName = pattern.Bindings[ownerIndex]
			owner, found := checked.Locals[result.ownerName]
			if !found || owner.TypeName != "island" || owner.SlotCount != 1 {
				return nil
			}
			if len(candidate.Body) < 2 || len(candidate.Body) > 3 {
				return nil
			}
			view, ok := candidate.Body[0].(*frontend.LetStmt)
			if !ok || view.Name == "" || view.Type.Name != "[]u8" || view.Const {
				return nil
			}
			makeCall, ok := view.Value.(*frontend.CallExpr)
			if !ok || makeCall.Name != "core.island_make_u8" || len(makeCall.Args) != 2 ||
				!guardedViewIdentV2(makeCall.Args[0], result.ownerName) {
				return nil
			}
			length, ok := guardedViewI32V2(makeCall.Args[1])
			if !ok || length < 1 {
				return nil
			}
			result.makeLength = length
			for _, allocation := range allocations {
				if allocation.Builtin != makeCall.Name ||
					allocation.Source != frontend.FormatPos(makeCall.At) ||
					allocationStorageForLowering(allocation) != allocplan.StorageExplicitIsland {
					continue
				}
				if result.makeAllocationID != "" || allocation.ID == "" {
					return nil
				}
				result.makeAllocationID = allocation.ID
			}
			if result.makeAllocationID == "" {
				return nil
			}
			result.viewName = view.Name
			if len(candidate.Body) == 3 {
				assign, ok := candidate.Body[1].(*frontend.AssignStmt)
				if !ok || !view.Mutable || !guardedViewIndexZeroV2(assign.Target, result.viewName) {
					return nil
				}
				value, ok := guardedViewI32V2(assign.Value)
				if !ok || value < 0 || value > 255 {
					return nil
				}
				result.hasWrite, result.writeValue = true, value
			}
			ret, ok := candidate.Body[len(candidate.Body)-1].(*frontend.ReturnStmt)
			if !ok || !guardedViewIndexZeroV2(ret.Value, result.viewName) {
				return nil
			}
			result.heldCase = index
			continue
		}
		if len(candidate.Body) != 1 || !guardedViewNumberReturnV2(candidate.Body[0]) {
			return nil
		}
		otherOrdinal, otherOK := guardedViewCaseOrdinalV2(candidate.Pattern, root.ElemType)
		if !otherOK || otherOrdinal == ordinal ||
			otherOrdinal < 0 || otherOrdinal >= int32(len(enum.EnumCases)) {
			return nil
		}
		result.otherCase = index
	}
	if result.heldCase < 0 || result.otherCase < 0 {
		return nil
	}
	return result
}

func guardedViewCaseOrdinalV2(pattern frontend.Expr, enumType string) (int32, bool) {
	switch value := pattern.(type) {
	case *frontend.FieldAccessExpr:
		return value.EnumOrdinal, value.EnumType == enumType
	case *frontend.EnumCasePatternExpr:
		return value.EnumOrdinal, value.EnumType == enumType
	default:
		return 0, false
	}
}

func guardedViewNumberReturnV2(stmt frontend.Stmt) bool {
	ret, ok := stmt.(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	_, ok = ret.Value.(*frontend.NumberExpr)
	return ok
}

func guardedViewIdentV2(expr frontend.Expr, name string) bool {
	ident, ok := expr.(*frontend.IdentExpr)
	return ok && ident.Name == name
}

func guardedViewI32V2(expr frontend.Expr) (int32, bool) {
	number, ok := expr.(*frontend.NumberExpr)
	if !ok {
		return 0, false
	}
	return number.Int32Value()
}

func guardedViewIndexZeroV2(expr frontend.Expr, name string) bool {
	index, ok := expr.(*frontend.IndexExpr)
	if !ok || !guardedViewIdentV2(index.Base, name) {
		return false
	}
	value, ok := guardedViewI32V2(index.Index)
	return ok && value == 0
}

func (l *lowerer) lowerGuardedConsumedViewIfLetV2(stmt *frontend.IfLetStmt) (bool, error) {
	if l == nil || l.canonicalRelease == nil || l.canonicalRelease.guardedView == nil ||
		l.canonicalRelease.guardedView.ifLet != stmt {
		return false, nil
	}
	shape := l.canonicalRelease.guardedView
	viewLet := shape.match.Cases[shape.heldCase].Body[0].(*frontend.LetStmt)
	makeCall := viewLet.Value.(*frontend.CallExpr)
	if l.allocationNameForBuiltinCall(makeCall.Name, makeCall.At,
		allocplan.StorageExplicitIsland) != shape.makeAllocationID {
		return true, canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"guarded view allocation-site identity",
		)
	}
	binding, found := l.canonicalRelease.bindings[shape.bindingID]
	root, rootFound := l.locals[shape.rootName]
	owner, ownerFound := l.locals[shape.ownerName]
	view, viewFound := l.locals[shape.viewName]
	if !found || !rootFound || !ownerFound || binding.guardedParam == nil ||
		!viewFound || view.TypeName != "[]u8" || view.SlotCount != 2 ||
		binding.guardedRootLocal != root.Base || owner.SlotCount != 1 ||
		len(binding.islandGuards) != 2 ||
		binding.islandGuards[0].valueLocal != root.Base+root.SlotCount-1 ||
		binding.islandGuards[1].valueLocal != root.Base ||
		binding.islandGuards[1].expectedOrdinal != shape.ordinal {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view root layout")
	}
	shape.ownerLocal = owner.Base
	shape.viewLocal = view.Base
	noneLabel, otherLabel := l.newLabel(), l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.islandGuards[0].valueLocal, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: noneLabel, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.islandGuards[1].valueLocal, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: shape.ordinal, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: otherLabel, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: owner.Base, Pos: stmt.At})
	if l.islandLocalAliases == nil {
		l.islandLocalAliases = map[string]string{}
	}
	l.islandLocalAliases[shape.ownerName] = binding.localName
	start := len(l.instrs)
	if err := l.lowerBlock(shape.match.Cases[shape.heldCase].Body, stmt.At); err != nil {
		return true, err
	}
	makeIndex := -1
	for index := start; index < len(l.instrs); index++ {
		instr := l.instrs[index]
		if instr.Kind != ir.IRIslandMakeSliceU8 {
			continue
		}
		if instr.Name != shape.makeAllocationID || makeIndex >= 0 {
			return true, canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view make identity")
		}
		makeIndex = index
	}
	if makeIndex < 0 {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view make missing")
	}
	l.instrs[makeIndex].Pos = makeCall.At
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: otherLabel, Pos: stmt.At})
	if err := l.lowerBlock(shape.match.Cases[shape.otherCase].Body, stmt.At); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: noneLabel, Pos: stmt.At})
	return true, nil
}

func (l *lowerer) emitGuardedConsumedViewIslandDropV2(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil || l.canonicalRelease.guardedView == nil ||
		binding.guardedParam == nil || len(binding.islandGuards) != 2 {
		return canonicalReleaseUnsupported("", "guarded view cleanup shape")
	}
	skip := l.newLabel()
	if err := l.emitCanonicalReleaseLeafGuards(
		canonicalReleaseLeaf{guards: binding.islandGuards}, skip, pos,
	); err != nil {
		return err
	}
	root := l.canonicalIslandLocalName(binding.localName)
	matching := make([]string, 0)
	for path, owner := range l.islandSliceLocals {
		if l.canonicalIslandLocalName(owner) == root {
			matching = append(matching, path)
		}
	}
	if len(matching) > 1 {
		return canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"guarded view has multiple scoped aliases",
		)
	}
	if len(matching) == 1 {
		if l.canonicalRelease.guardedView.viewCleared {
			return canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view cleared twice")
		}
		path := matching[0]
		if path != l.canonicalRelease.guardedView.viewName {
			return canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view path mismatch")
		}
		base, slots, typeName, found := l.islandSliceLocalStorage(path)
		if !found || slots != 2 || typeName != "[]u8" {
			return canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view physical slots")
		}
		tokenLocal, found := l.islandSliceOwnerTokens[path]
		if !found || l.canonicalRelease.ownsTokenLocal(tokenLocal) {
			return canonicalReleaseUnsupported(l.canonicalRelease.name, "guarded view token origin")
		}
		l.canonicalRelease.guardedView.viewTokenLocal = tokenLocal
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
		for slot := 0; slot < slots; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
		}
		delete(l.islandSliceLocals, path)
		delete(l.islandSliceOwnerTokens, path)
		l.canonicalRelease.guardedView.viewDropPlanID = ref.PlanID
		l.canonicalRelease.guardedView.viewCleared = true
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
	l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, ref, pos))
	l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, ref, pos))
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	return nil
}

// The useful-view route has its own physical grammar. The old terminal-only
// guard rule stays exact for all other consumed-parameter releases.
func (f *canonicalReleaseFunction) guardedConsumedViewPhysicalV2(
	fn ir.IRFunc, dropIndex int, binding canonicalReleaseBinding,
) bool {
	shape := f.guardedView
	if shape == nil || !shape.viewCleared || shape.viewDropPlanID == "" ||
		binding.guardedParam == nil || binding.binding.ID != shape.bindingID ||
		binding.storage != canonicalReleaseStorageIsland ||
		shape.ownerLocal < fn.ParamSlots || shape.ownerLocal >= fn.LocalSlots ||
		shape.viewLocal < fn.ParamSlots || shape.viewLocal+1 >= fn.LocalSlots ||
		shape.viewTokenLocal < fn.ParamSlots || shape.viewTokenLocal >= fn.LocalSlots ||
		dropIndex < 0 || dropIndex >= len(fn.Instrs) ||
		fn.Instrs[dropIndex].Kind != ir.IRDropOwned {
		return false
	}
	viewDrop := -1
	ownerCopy := -1
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, exists := labels[instr.Label]; exists {
				return false
			}
			labels[instr.Label] = index
		}
		if instr.Kind == ir.IRDropOwned && instr.ReleasePlan.PlanID == shape.viewDropPlanID {
			if viewDrop >= 0 {
				return false
			}
			viewDrop = index
		}
		if index+1 < len(fn.Instrs) && instr.Kind == ir.IRLoadLocal &&
			instr.Local == binding.local && fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
			fn.Instrs[index+1].Local == shape.ownerLocal {
			if ownerCopy >= 0 {
				return false
			}
			ownerCopy = index
		}
	}
	bodyEnd := ownerCopy + 13
	if shape.hasWrite {
		bodyEnd += 5
	}
	guardStart := bodyEnd
	if shape.heapBindingID != "" {
		guardStart += 10
	}
	if ownerCopy < 6 || viewDrop != guardStart+13 || viewDrop+3 >= len(fn.Instrs) {
		return false
	}
	copyGuard := fn.Instrs[ownerCopy-6 : ownerCopy]
	if copyGuard[0].Kind != ir.IRLoadLocal ||
		copyGuard[0].Local != binding.islandGuards[0].valueLocal ||
		copyGuard[1].Kind != ir.IRJmpIfZero ||
		copyGuard[2].Kind != ir.IRLoadLocal || copyGuard[2].Local != binding.islandGuards[1].valueLocal ||
		copyGuard[3].Kind != ir.IRConstI32 || copyGuard[3].Imm != shape.ordinal ||
		copyGuard[4].Kind != ir.IRCmpEqI32 || copyGuard[5].Kind != ir.IRJmpIfZero {
		return false
	}
	none := labels[copyGuard[1].Label]
	other := labels[copyGuard[5].Label]
	if none <= other || other <= viewDrop+3 ||
		fn.Instrs[viewDrop+3].Kind != ir.IRReturn {
		return false
	}
	view := fn.Instrs[ownerCopy+2 : ownerCopy+9]
	if view[0].Kind != ir.IRLoadLocal || view[0].Local != shape.ownerLocal ||
		view[1].Kind != ir.IRConstI32 || view[1].Imm != shape.makeLength ||
		view[2].Kind != ir.IRIslandMakeSliceU8 || view[2].Name != shape.makeAllocationID ||
		view[3].Kind != ir.IRStoreLocal || view[3].Local != shape.viewLocal+1 ||
		view[4].Kind != ir.IRStoreLocal || view[4].Local != shape.viewLocal ||
		view[5].Kind != ir.IRLoadLocal || view[5].Local != binding.local ||
		view[6].Kind != ir.IRStoreLocal || view[6].Local != shape.viewTokenLocal {
		return false
	}
	readStart := ownerCopy + 9
	if shape.hasWrite {
		write := fn.Instrs[readStart : readStart+5]
		if write[0].Kind != ir.IRLoadLocal || write[0].Local != shape.viewLocal ||
			write[1].Kind != ir.IRLoadLocal || write[1].Local != shape.viewLocal+1 ||
			write[2].Kind != ir.IRConstI32 || write[2].Imm != 0 ||
			write[3].Kind != ir.IRConstI32 || write[3].Imm != shape.writeValue ||
			write[4].Kind != ir.IRIndexStoreU8 {
			return false
		}
		readStart += 5
	}
	read := fn.Instrs[readStart : readStart+4]
	if read[0].Kind != ir.IRLoadLocal || read[0].Local != shape.viewLocal ||
		read[1].Kind != ir.IRLoadLocal || read[1].Local != shape.viewLocal+1 ||
		read[2].Kind != ir.IRConstI32 || read[2].Imm != 0 ||
		read[3].Kind != ir.IRIndexLoadU8 && read[3].Kind != ir.IRIndexLoadU8Unchecked {
		return false
	}
	if shape.heapBindingID != "" {
		heap, found := f.bindings[shape.heapBindingID]
		if !found || heap.storage != canonicalReleaseStorageAllocation ||
			heap.guardedParam == nil || heap.guardedRootLocal != binding.guardedRootLocal {
			return false
		}
		heapDrop := bodyEnd + 7
		if fn.Instrs[bodyEnd+6].Kind != ir.IRLoadLocal ||
			fn.Instrs[bodyEnd+6].Local != heap.local ||
			fn.Instrs[heapDrop].Kind != ir.IRDropOwned ||
			fn.Instrs[heapDrop].ReleasePlan.BindingID != heap.binding.ID ||
			fn.Instrs[heapDrop+1].Kind != ir.IRReleaseAllocation ||
			fn.Instrs[heapDrop+1].ReleasePlan != fn.Instrs[heapDrop].ReleasePlan ||
			fn.Instrs[heapDrop+2].Kind != ir.IRLabel ||
			!canonicalReleaseLeafGuardedAtV1(fn, heapDrop,
				canonicalReleaseLeaf{guards: heap.guardedIRPhysicalGuardsV2()}) {
			return false
		}
	}
	cleanup := fn.Instrs[guardStart : viewDrop+3]
	if len(cleanup) != 16 ||
		cleanup[0].Kind != ir.IRLoadLocal || cleanup[0].Local != binding.islandGuards[0].valueLocal ||
		cleanup[1].Kind != ir.IRJmpIfZero ||
		cleanup[2].Kind != ir.IRLoadLocal || cleanup[2].Local != binding.islandGuards[1].valueLocal ||
		cleanup[3].Kind != ir.IRConstI32 || cleanup[3].Imm != shape.ordinal ||
		cleanup[4].Kind != ir.IRCmpEqI32 || cleanup[5].Kind != ir.IRJmpIfZero ||
		cleanup[6].Kind != ir.IRConstI32 || cleanup[6].Imm != 0 ||
		cleanup[7].Kind != ir.IRStoreLocal || cleanup[7].Local != shape.viewTokenLocal ||
		cleanup[8].Kind != ir.IRConstI32 || cleanup[8].Imm != 0 ||
		cleanup[9].Kind != ir.IRStoreLocal || cleanup[9].Local != shape.viewLocal ||
		cleanup[10].Kind != ir.IRConstI32 || cleanup[10].Imm != 0 ||
		cleanup[11].Kind != ir.IRStoreLocal || cleanup[11].Local != shape.viewLocal+1 ||
		cleanup[12].Kind != ir.IRLoadLocal || cleanup[12].Local != binding.local ||
		cleanup[13].Kind != ir.IRDropOwned || cleanup[13].ReleasePlan.PlanID != shape.viewDropPlanID ||
		cleanup[14].Kind != ir.IRIslandFree || cleanup[14].ReleasePlan != cleanup[13].ReleasePlan ||
		cleanup[15].Kind != ir.IRLabel || cleanup[1].Label != cleanup[15].Label ||
		cleanup[5].Label != cleanup[15].Label {
		return false
	}
	if dropIndex == viewDrop {
		if fn.Instrs[dropIndex].ReleasePlan.BindingID != binding.binding.ID {
			return false
		}
	} else if !canonicalReleaseLeafGuardedAtV1(fn, dropIndex,
		canonicalReleaseLeaf{guards: binding.islandGuards}) {
		return false
	}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, found := labels[instr.Label]
			if !found {
				return false
			}
			if target > ownerCopy && target < viewDrop+3 &&
				!(target == viewDrop+2 && (index == guardStart+1 || index == guardStart+5)) &&
				!(shape.heapBindingID != "" && target == bodyEnd+9 &&
					(index == bodyEnd+1 || index == bodyEnd+5)) {
				return false
			}
		}
		if instr.Kind == ir.IRLocalAddr &&
			(instr.Local == binding.local || instr.Local == shape.ownerLocal ||
				instr.Local == shape.viewLocal || instr.Local == shape.viewLocal+1 ||
				instr.Local == shape.viewTokenLocal) {
			return false
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == binding.local {
			return false
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == binding.local {
			if index == ownerCopy || index == ownerCopy+7 || index == viewDrop-1 {
				continue
			}
			if index+1 >= len(fn.Instrs) || fn.Instrs[index+1].Kind != ir.IRDropOwned {
				return false
			}
			owner, found := f.bindings[fn.Instrs[index+1].ReleasePlan.BindingID]
			if !found || owner.guardedParam == nil || owner.guardedRootLocal != binding.guardedRootLocal ||
				owner.local != instr.Local ||
				!canonicalReleaseLeafGuardedAtV1(fn, index+1,
					canonicalReleaseLeaf{guards: owner.guardedIRPhysicalGuardsV2()}) {
				return false
			}
		}
		if instr.Kind == ir.IRLoadLocal &&
			(instr.Local == shape.viewLocal || instr.Local == shape.viewLocal+1) &&
			index != readStart && index != readStart+1 &&
			!(shape.hasWrite && (index == ownerCopy+9 || index == ownerCopy+10)) {
			return false
		}
		if instr.Kind == ir.IRLoadLocal && instr.Local == shape.ownerLocal &&
			index != ownerCopy+2 {
			return false
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == shape.ownerLocal && index != ownerCopy+1 {
			return false
		}
		if instr.Kind == ir.IRStoreLocal && instr.Local == shape.viewTokenLocal &&
			index != ownerCopy+8 && index != guardStart+7 &&
			!(index > 0 && fn.Instrs[index-1].Kind == ir.IRConstI32 &&
				fn.Instrs[index-1].Imm == 0 && index < ownerCopy-6) {
			return false
		}
		if instr.Kind == ir.IRStoreLocal &&
			(instr.Local == shape.viewLocal || instr.Local == shape.viewLocal+1) &&
			index != ownerCopy+5 && index != ownerCopy+6 &&
			index != guardStart+9 && index != guardStart+11 {
			return false
		}
		if instr.Kind == ir.IRIslandMakeSliceU8 && index != ownerCopy+4 {
			return false
		}
		if (instr.Kind == ir.IRIndexLoadU8 || instr.Kind == ir.IRIndexLoadU8Unchecked) &&
			index != readStart+3 {
			return false
		}
		if instr.Kind == ir.IRIndexStoreU8 &&
			(!shape.hasWrite || index != ownerCopy+13) {
			return false
		}
	}
	return true
}
