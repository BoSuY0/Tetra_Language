package lower

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	lowerlets "tetra_language/compiler/ir/lower/lets"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) ensureDiscardLocal() int {
	if l.discardLocal >= 0 {
		return l.discardLocal
	}
	l.discardLocal = l.localSlots
	l.localSlots++
	return l.discardLocal
}

func (l *lowerer) allocScratchSlots(slots int) int {
	base := l.localSlots
	l.localSlots += slots
	return base
}

func (l *lowerer) lowerUnusedCopyLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
	pos frontend.Position,
) (bool, int, error) {
	if !l.stackAllocationLowering || info.SlotCount != 2 {
		return false, 0, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false, 0, nil
	}
	call = lowerCallExprWithBuiltinAlias(call)
	if len(call.Args) != 1 {
		return false, 0, nil
	}
	if _, ok := freshCopyBuiltinElement(call.Name); !ok {
		return false, 0, nil
	}
	alloc, ok := l.allocationPlan[name]
	if !ok || allocationStorageForLowering(alloc) != allocplan.StorageEliminated ||
		!allocationDecisionHasDetail(alloc, "unused_copy") {
		return false, 0, nil
	}
	sourceSlots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return false, 0, err
	}
	if sourceSlots != 2 {
		return false, 0, fmt.Errorf(
			"%s: %s expects one view source argument",
			frontend.FormatPos(pos),
			call.Name,
		)
	}
	// Preserve effects and bounds checks on the source but retain neither word.
	discard := l.ensureDiscardLocal()
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	return true, 2, nil
}

func (l *lowerer) lowerScalarReplacementLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
	pos frontend.Position,
) (bool, int, error) {
	if !l.stackAllocationLowering || info.SlotCount != 2 {
		return false, 0, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false, 0, nil
	}
	call = lowerCallExprWithBuiltinAlias(call)
	if len(call.Args) != 1 {
		return false, 0, nil
	}
	elem, isMake := stackAllocationElementByBuiltin(call.Name)
	if !isMake {
		var ok bool
		elem, ok = freshCopyBuiltinElement(call.Name)
		if !ok {
			return false, 0, nil
		}
	}
	isCopy := !isMake
	alloc, ok := l.allocationPlan[name]
	if !ok || allocationStorageForLowering(alloc) != allocplan.StorageEliminated ||
		!allocationDecisionHasDetail(alloc, "scalar_replacement") {
		return false, 0, nil
	}
	if alloc.ElementSize <= 0 || alloc.ByteSize <= 0 ||
		alloc.ByteSize%alloc.ElementSize != 0 {
		return false, 0, nil
	}
	length := int64(alloc.ByteSize / alloc.ElementSize)
	if isMake {
		var known bool
		length, known = evalConstInt64ForAllocation(call.Args[0])
		if !known {
			return false, 0, nil
		}
	}
	if length <= 0 || length > int64(alloc.ByteSize) {
		return false, 0, nil
	}
	if alloc.ElementSize <= 0 || int(length)*alloc.ElementSize != alloc.ByteSize {
		return false, 0, nil
	}
	loadKind, ok := lowerIndexLoadKind(elem, l.types)
	if !ok {
		return false, 0, nil
	}
	srcPtr, srcLen := -1, -1
	if isCopy {
		sourceSlots, err := l.lowerExpr(call.Args[0])
		if err != nil {
			return false, 0, err
		}
		if sourceSlots != 2 {
			return false, 0, fmt.Errorf(
				"%s: %s expects one view source argument",
				frontend.FormatPos(pos),
				call.Name,
			)
		}
		srcLen = l.allocScratchSlots(1)
		srcPtr = l.allocScratchSlots(1)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: srcLen, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: srcPtr, Pos: pos})
	}
	elementBase := l.allocScratchSlots(int(length))
	for i := int64(0); i < length; i++ {
		if isCopy {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: srcPtr, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: srcLen, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i), Pos: pos})
			l.emit(ir.IRInstr{Kind: loadKind, Pos: pos})
		} else {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: elementBase + int(i), Pos: pos})
	}
	l.scalarSlices[name] = scalarSliceLocal{
		elemType:    elem,
		length:      length,
		elementBase: elementBase,
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(length), Pos: pos})
	return true, 2, nil
}

func (l *lowerer) lowerScalarIndexStore(
	index *frontend.IndexExpr,
	value frontend.Expr,
	pos frontend.Position,
) (bool, error) {
	meta, indexValue, ok, err := l.scalarSliceIndex(index)
	if err != nil || !ok {
		return ok, err
	}
	slots, err := l.lowerExprAs(value, meta.elemType)
	if err != nil {
		return true, err
	}
	if slots != 1 {
		return true, fmt.Errorf(
			"%s: scalar-replaced slice store expects single-slot element",
			frontend.FormatPos(pos),
		)
	}
	l.emit(
		ir.IRInstr{
			Kind:  ir.IRStoreLocal,
			Local: meta.elementBase + int(indexValue),
			Pos:   pos,
		},
	)
	return true, nil
}

func (l *lowerer) lowerScalarIndexLoad(index *frontend.IndexExpr) (bool, int, error) {
	meta, indexValue, ok, err := l.scalarSliceIndex(index)
	if err != nil || !ok {
		return ok, 0, err
	}
	l.emit(
		ir.IRInstr{
			Kind:  ir.IRLoadLocal,
			Local: meta.elementBase + int(indexValue),
			Pos:   index.At,
		},
	)
	return true, 1, nil
}

func (l *lowerer) scalarSliceIndex(
	index *frontend.IndexExpr,
) (scalarSliceLocal, int64, bool, error) {
	if index == nil {
		return scalarSliceLocal{}, 0, false, nil
	}
	base, ok := index.Base.(*frontend.IdentExpr)
	if !ok || base == nil {
		return scalarSliceLocal{}, 0, false, nil
	}
	meta, ok := l.scalarSlices[base.Name]
	if !ok {
		return scalarSliceLocal{}, 0, false, nil
	}
	indexValue, known := evalConstInt64ForAllocation(index.Index)
	if !known {
		return scalarSliceLocal{}, 0, true, fmt.Errorf(
			"%s: scalar-replaced slice '%s' has non-constant index after allocation planning",
			frontend.FormatPos(index.At),
			base.Name,
		)
	}
	if indexValue < 0 || indexValue >= meta.length {
		return scalarSliceLocal{}, 0, true, fmt.Errorf(
			"%s: scalar-replaced slice '%s' has out-of-range constant index %d",
			frontend.FormatPos(index.At),
			base.Name,
			indexValue,
		)
	}
	return meta, indexValue, true, nil
}

func (l *lowerer) lowerFunctionTempRegionCopyLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
	pos frontend.Position,
) (bool, int, error) {
	if !l.functionTempRegionLowering || info.SlotCount != 2 {
		return false, 0, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false, 0, nil
	}
	call = lowerCallExprWithBuiltinAlias(call)
	if len(call.Args) != 1 {
		return false, 0, nil
	}
	elem, ok := copyBuiltinElement(call.Name)
	if !ok {
		return false, 0, nil
	}
	alloc, ok := l.allocationPlan[name]
	if !ok ||
		allocationStorageForLowering(alloc) != allocplan.StorageFunctionTempRegion {
		return false, 0, nil
	}
	_, loadKind, storeKind, ok := copyElementIRKinds(elem, l.types)
	if !ok {
		return false, 0, nil
	}
	regionKind, ok := regionSliceKindByElement(elem)
	if !ok {
		return false, 0, nil
	}
	sourceSlots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return false, 0, err
	}
	if sourceSlots != 2 {
		return false, 0, fmt.Errorf(
			"%s: %s expects one view source argument",
			frontend.FormatPos(pos),
			call.Name,
		)
	}
	srcLen := l.allocScratchSlots(1)
	srcPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: srcLen, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: srcPtr, Pos: pos})

	l.ensureFunctionTempRegion(pos)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: srcLen, Pos: pos})
	l.emit(ir.IRInstr{Kind: regionKind, Name: name, Pos: pos})
	dstLen := l.allocScratchSlots(1)
	dstPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dstLen, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dstPtr, Pos: pos})

	l.emitCopyLoop(
		srcPtr,
		srcLen,
		dstPtr,
		dstLen,
		loadKind,
		storeKind,
		copyLoopBoundsProofID(name, call.At),
		call.At,
	)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstPtr, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstLen, Pos: pos})
	return true, 2, nil
}

func (l *lowerer) lowerExplicitIslandAllocationLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
	pos frontend.Position,
) (bool, int, error) {
	if info.SlotCount != 2 {
		return false, 0, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false, 0, nil
	}
	call = lowerCallExprWithBuiltinAlias(call)
	if len(call.Args) != 2 {
		return false, 0, nil
	}
	kind, ok := islandSliceKindByBuiltin(call.Name)
	if !ok {
		return false, 0, nil
	}
	alloc, ok := l.allocationPlan[name]
	if !ok {
		return false, 0, nil
	}
	storage := allocationStorageForLowering(alloc)
	if storage != allocplan.StorageExplicitIsland &&
		storage != allocplan.StorageEliminated {
		return false, 0, nil
	}
	islandSlots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return false, 0, err
	}
	if islandSlots != 1 {
		return false, 0, fmt.Errorf(
			"%s: %s expects island handle argument",
			frontend.FormatPos(pos),
			call.Name,
		)
	}
	if storage == allocplan.StorageEliminated {
		l.emit(
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: pos},
		)
	}
	lengthSlots, err := l.lowerExpr(call.Args[1])
	if err != nil {
		return false, 0, err
	}
	if lengthSlots != 1 {
		return false, 0, fmt.Errorf(
			"%s: %s expects length argument",
			frontend.FormatPos(pos),
			call.Name,
		)
	}
	if storage == allocplan.StorageEliminated {
		stackKind, ok := stackSliceKindForIslandSliceKind(kind)
		if !ok {
			return false, 0, nil
		}
		l.emit(
			ir.IRInstr{
				Kind:     stackKind,
				Local:    -1,
				ArgSlots: 0,
				Imm:      0,
				Name:     name,
				Pos:      pos,
			},
		)
		return true, 2, nil
	}
	l.emit(ir.IRInstr{Kind: kind, Name: name, Pos: pos})
	return true, 2, nil
}

func (l *lowerer) ensureFunctionTempRegion(pos frontend.Position) {
	if l.functionTempRegionEntered {
		return
	}
	l.emit(ir.IRInstr{Kind: ir.IRRegionEnter, Pos: pos})
	l.functionTempRegionEntered = true
}

func (l *lowerer) emitFunctionTempRegionReset(pos frontend.Position) {
	if !l.functionTempRegionEntered {
		return
	}
	l.emit(ir.IRInstr{Kind: ir.IRRegionReset, Pos: pos})
}

func (l *lowerer) lowerStackCopyLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
	pos frontend.Position,
) (bool, int, error) {
	if !l.stackAllocationLowering || info.SlotCount != 2 {
		return false, 0, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false, 0, nil
	}
	call = lowerCallExprWithBuiltinAlias(call)
	if len(call.Args) != 1 {
		return false, 0, nil
	}
	elem, ok := copyBuiltinElement(call.Name)
	if !ok {
		return false, 0, nil
	}
	alloc, ok := l.allocationPlan[name]
	if !ok || allocationStorageForLowering(alloc) != allocplan.StorageStack ||
		alloc.ByteSize <= 0 ||
		alloc.ElementSize <= 0 {
		return false, 0, nil
	}
	_, loadKind, storeKind, ok := copyElementIRKinds(elem, l.types)
	if !ok {
		return false, 0, nil
	}
	stackKind, ok := stackSliceKindByElement(elem)
	if !ok {
		return false, 0, nil
	}
	sourceSlots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return false, 0, err
	}
	if sourceSlots != 2 {
		return false, 0, fmt.Errorf(
			"%s: %s expects one view source argument",
			frontend.FormatPos(pos),
			call.Name,
		)
	}
	srcLen := l.allocScratchSlots(1)
	srcPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: srcLen, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: srcPtr, Pos: pos})

	backingSlots := (alloc.ByteSize + 7) / 8
	backingBase := l.allocScratchSlots(backingSlots)
	logicalLen := alloc.ByteSize / alloc.ElementSize
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: srcLen, Pos: pos})
	l.emit(
		ir.IRInstr{
			Kind:     stackKind,
			Local:    backingBase,
			ArgSlots: backingSlots,
			Imm:      int32(logicalLen),
			Name:     name,
			Pos:      pos,
		},
	)
	dstLen := l.allocScratchSlots(1)
	dstPtr := l.allocScratchSlots(1)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dstLen, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: dstPtr, Pos: pos})

	l.emitCopyLoop(
		srcPtr,
		srcLen,
		dstPtr,
		dstLen,
		loadKind,
		storeKind,
		copyLoopBoundsProofID(name, call.At),
		call.At,
	)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstPtr, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: dstLen, Pos: pos})
	return true, 2, nil
}

func (l *lowerer) lowerStackAllocationLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
	pos frontend.Position,
) (bool, int, error) {
	if !l.stackAllocationLowering || info.SlotCount != 2 {
		return false, 0, nil
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false, 0, nil
	}
	call = lowerCallExprWithBuiltinAlias(call)
	if len(call.Args) != 1 {
		return false, 0, nil
	}
	alloc, ok := l.allocationPlan[name]
	if !ok {
		return false, 0, nil
	}
	storage := allocationStorageForLowering(alloc)
	if storage != allocplan.StorageStack && storage != allocplan.StorageEliminated {
		return false, 0, nil
	}
	length, known := l.proofConstIntValue(call.Args[0])
	if !known {
		return false, 0, nil
	}
	kind, ok := stackSliceKindByBuiltin(call.Name)
	if !ok {
		return false, 0, nil
	}
	lengthSlots, err := l.lowerExpr(call.Args[0])
	if err != nil {
		return false, 0, err
	}
	if lengthSlots != 1 {
		return false, 0, fmt.Errorf(
			"%s: allocation length must be i32",
			frontend.FormatPos(pos),
		)
	}
	if storage == allocplan.StorageEliminated {
		if length != 0 {
			return false, 0, fmt.Errorf(
				"%s: eliminated allocation %q has non-zero length %d",
				frontend.FormatPos(pos),
				name,
				length,
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     kind,
				Local:    -1,
				ArgSlots: 0,
				Imm:      0,
				Name:     name,
				Pos:      pos,
			},
		)
		return true, 2, nil
	}
	if length <= 0 || alloc.ByteSize <= 0 {
		return false, 0, nil
	}
	backingSlots := (alloc.ByteSize + 7) / 8
	backingBase := l.allocScratchSlots(backingSlots)
	l.emit(
		ir.IRInstr{
			Kind:     kind,
			Local:    backingBase,
			ArgSlots: backingSlots,
			Imm:      int32(length),
			Name:     name,
			Pos:      pos,
		},
	)
	return true, 2, nil
}

func stackSliceKindByBuiltin(name string) (ir.IRInstrKind, bool) {
	return lowerlets.StackSliceKindByBuiltin(name)
}

func stackAllocationElementByBuiltin(name string) (string, bool) {
	return lowerlets.StackAllocationElementByBuiltin(name)
}

func stackSliceKindByElement(elem string) (ir.IRInstrKind, bool) {
	return lowerlets.StackSliceKindByElement(elem)
}

func regionSliceKindByElement(elem string) (ir.IRInstrKind, bool) {
	return lowerlets.RegionSliceKindByElement(elem)
}

func islandSliceKindByBuiltin(name string) (ir.IRInstrKind, bool) {
	return lowerlets.IslandSliceKindByBuiltin(name)
}

func stackSliceKindForIslandSliceKind(kind ir.IRInstrKind) (ir.IRInstrKind, bool) {
	switch kind {
	case ir.IRIslandMakeSliceU8:
		return ir.IRStackSliceU8, true
	case ir.IRIslandMakeSliceU16:
		return ir.IRStackSliceU16, true
	case ir.IRIslandMakeSliceI32:
		return ir.IRStackSliceI32, true
	default:
		return 0, false
	}
}

func (l *lowerer) allocationNameForBuiltinCall(
	name string,
	pos frontend.Position,
	storage allocplan.StorageClass,
) string {
	if len(l.allocationPlan) == 0 {
		return ""
	}
	source := frontend.FormatPos(pos)
	for id, alloc := range l.allocationPlan {
		if alloc.Builtin == name && alloc.Source == source &&
			allocationStorageForLowering(alloc) == storage {
			return id
		}
	}
	return ""
}

func (l *lowerer) allocationNameForAnyBuiltinCall(
	name string,
	pos frontend.Position,
) string {
	if len(l.allocationPlan) == 0 {
		return ""
	}
	source := frontend.FormatPos(pos)
	matches := make([]string, 0, 1)
	for id, alloc := range l.allocationPlan {
		if alloc.Builtin == name && alloc.Source == source {
			matches = append(matches, id)
		}
	}
	if len(matches) != 1 {
		return ""
	}
	return matches[0]
}

func allocationStorageForLowering(alloc allocplan.Allocation) allocplan.StorageClass {
	if alloc.ActualLoweringStorage != "" &&
		alloc.ActualLoweringStorage != allocplan.StorageUnknownConservative &&
		alloc.LoweringStatus != "pending" {
		return alloc.ActualLoweringStorage
	}
	if alloc.PlannedStorage != "" {
		return alloc.PlannedStorage
	}
	return alloc.Storage
}

func allocationDecisionHasDetail(alloc allocplan.Allocation, detail string) bool {
	if strings.Contains(alloc.DecisionCode, ":"+detail) {
		return true
	}
	switch detail {
	case "scalar_replacement":
		return alloc.LoweringStatus == "scalar_replacement" ||
			strings.Contains(alloc.Reason, "scalar_replacement")
	case "unused_copy":
		return alloc.LoweringStatus == "eliminated_unused_copy" ||
			strings.Contains(alloc.Reason, "copy result is unused")
	default:
		return false
	}
}

func (l *lowerer) lowerMatchExpr(e *frontend.MatchExpr) (int, error) {
	info, ok := l.locals[e.ScrutineeLocal]
	if !ok {
		return 0, fmt.Errorf(
			"%s: unknown match expression scrutinee local",
			frontend.FormatPos(e.At),
		)
	}
	resultInfo, ok := l.locals[e.ResultLocal]
	if !ok {
		return 0, fmt.Errorf(
			"%s: unknown match expression result local",
			frontend.FormatPos(e.At),
		)
	}
	if err := l.rejectLocalStagedOwnedEnumPayloadValue(e.Value, info.TypeName, e.At); err != nil {
		return 0, err
	}
	valueSlots, err := l.lowerExpr(e.Value)
	if err != nil {
		return 0, err
	}
	if valueSlots != info.SlotCount {
		return 0, fmt.Errorf("%s: match value slot mismatch", frontend.FormatPos(e.At))
	}
	for i := info.SlotCount - 1; i >= 0; i-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: info.Base + i, Pos: e.At})
	}
	l.rememberRawPtrMetadataForLocalValue(info, e.Value)
	if err := l.rememberIslandSliceLocalForLet(
		e.ScrutineeLocal,
		info,
		e.Value,
	); err != nil {
		return 0, err
	}
	endLabel := l.newLabel()
	defaultLabel := -1
	caseLabels := make([]int, len(e.Cases))
	guardFailLabels := make([]int, len(e.Cases))
	scrutTypeInfo, scrutTypeOK := l.types[info.TypeName]
	rawResultCases := 0
	rawResultBinding := memoryRawBorrowBindingV1{}
	rawResultBindingConsistent := true
	for i, c := range e.Cases {
		guardFailLabels[i] = endLabel
		caseLabels[i] = l.newLabel()
		if c.Default {
			defaultLabel = caseLabels[i]
			continue
		}
		nextLabel := l.newLabel()
		guardFailLabels[i] = nextLabel
		if frontend.RichPattern(c.Pattern) {
			if err := l.emitRichPattern(c.Pattern, info, nextLabel); err != nil {
				return 0, err
			}
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
			continue
		}
		if scrutTypeOK && scrutTypeInfo.Kind == semantics.TypeOptional {
			if _, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: info.Base + info.SlotCount - 1,
						Pos:   c.At,
					},
				)
				l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: c.At})
				l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
				l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
				continue
			}
			if !isNoneExpr(c.Pattern) {
				return 0, fmt.Errorf(
					"%s: optional match supports only 'none', 'some(name)', and '_' patterns",
					frontend.FormatPos(c.At),
				)
			}
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRLoadLocal,
					Local: info.Base + info.SlotCount - 1,
					Pos:   c.At,
				},
			)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: c.At})
		} else if scrutTypeOK && scrutTypeInfo.Kind == semantics.TypeEnum {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base, Pos: c.At})
			switch pat := c.Pattern.(type) {
			case *frontend.FieldAccessExpr:
				if pat.EnumType == "" {
					return 0, fmt.Errorf("%s: enum match pattern was not resolved", frontend.FormatPos(c.At))
				}
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: c.At})
			case *frontend.EnumCasePatternExpr:
				if pat.EnumType == "" {
					return 0, fmt.Errorf("%s: enum match pattern was not resolved", frontend.FormatPos(c.At))
				}
				if err := l.validateEnumPatternLayout(pat, info); err != nil {
					return 0, err
				}
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: c.At})
			default:
				return 0, fmt.Errorf(
					"%s: enum match supports enum case patterns and '_'",
					frontend.FormatPos(c.At),
				)
			}
		} else {
			if info.SlotCount != 1 {
				return 0, fmt.Errorf("%s: match value slot mismatch", frontend.FormatPos(e.At))
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base, Pos: c.At})
			patSlots, err := l.lowerExpr(c.Pattern)
			if err != nil {
				return 0, err
			}
			if patSlots != 1 {
				return 0, fmt.Errorf("%s: match pattern slot mismatch", frontend.FormatPos(c.At))
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: c.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: c.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
	}
	if defaultLabel >= 0 {
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: defaultLabel, Pos: e.At})
	} else {
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
	}
	for i, c := range e.Cases {
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: caseLabels[i], Pos: c.At})
		if some, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
			bindInfo, ok := l.locals[some.Name]
			if !ok {
				return 0, fmt.Errorf(
					"%s: unknown some binding '%s'",
					frontend.FormatPos(some.At),
					some.Name,
				)
			}
			if bindInfo.SlotCount != info.SlotCount-1 {
				return 0, fmt.Errorf(
					"%s: optional some binding slot mismatch",
					frontend.FormatPos(some.At),
				)
			}
			for slot := 0; slot < bindInfo.SlotCount; slot++ {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: info.Base + slot,
						Pos:   some.At,
					},
				)
			}
			for slot := bindInfo.SlotCount - 1; slot >= 0; slot-- {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRStoreLocal,
						Local: bindInfo.Base + slot,
						Pos:   some.At,
					},
				)
			}
			l.copyRawPtrMetadataRange(bindInfo.Base, info.Base, bindInfo.SlotCount)
		}
		if enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr); ok {
			if err := l.emitIfLetPatternBindings(enumPat, info); err != nil {
				return 0, err
			}
		}
		if err := l.bindPatternIslandSliceLocalTrees(
			c.Pattern,
			"",
			e.ScrutineeLocal,
			info.TypeName,
			c.At,
		); err != nil {
			return 0, err
		}
		if c.Guard != nil {
			slots, err := l.lowerExpr(c.Guard)
			if err != nil {
				return 0, err
			}
			if slots != 1 {
				return 0, fmt.Errorf(
					"%s: match guard must be single-slot",
					frontend.FormatPos(c.Guard.Pos()),
				)
			}
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRJmpIfZero,
					Label: guardFailLabels[i],
					Pos:   c.Guard.Pos(),
				},
			)
		}
		if err := l.rejectLocalStagedOwnedEnumPayloadValue(c.Value, e.ResultType, c.At); err != nil {
			return 0, err
		}
		slots, err := l.lowerExprAs(c.Value, e.ResultType)
		if err != nil {
			return 0, err
		}
		if slots != resultInfo.SlotCount {
			return 0, fmt.Errorf(
				"%s: match expression result slot mismatch",
				frontend.FormatPos(c.At),
			)
		}
		for slot := resultInfo.SlotCount - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: resultInfo.Base + slot,
					Pos:   c.At,
				},
			)
		}
		if resultInfo.SlotCount == 1 && e.ResultType == "ptr" {
			if binding, hasBounds := l.memoryRawBorrowForExpr(c.Value); hasBounds {
				if rawResultCases == 0 {
					rawResultBinding = binding
				} else if binding != rawResultBinding {
					rawResultBindingConsistent = false
				}
				rawResultCases++
			}
		}
		l.clearIslandSliceLocalTree(e.ResultLocal, c.At)
		if err := l.bindIslandSliceLocalTree(
			e.ResultLocal,
			e.ResultType,
			c.Value,
		); err != nil {
			return 0, err
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: c.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
	if resultInfo.SlotCount == 1 && e.ResultType == "ptr" {
		l.clearRawPtrOffsetAliasesForLocal(resultInfo.Base)
		if len(e.Cases) != 0 && rawResultCases == len(e.Cases) &&
			rawResultBindingConsistent {
			l.memoryRawBorrowLocals[resultInfo.Base] = rawResultBinding
		}
	}
	for slot := 0; slot < resultInfo.SlotCount; slot++ {
		l.emit(
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultInfo.Base + slot, Pos: e.At},
		)
	}
	return resultInfo.SlotCount, nil
}

func (l *lowerer) lowerCatchExpr(e *frontend.CatchExpr) (int, error) {
	call, ok := e.Call.(*frontend.CallExpr)
	if !ok {
		return 0, fmt.Errorf(
			"%s: catch expects a throwing function call",
			frontend.FormatPos(e.At),
		)
	}
	errorInfo, ok := l.locals[e.ErrorLocal]
	if !ok {
		return 0, fmt.Errorf("%s: unknown catch error local", frontend.FormatPos(e.At))
	}
	resultInfo, ok := l.locals[e.ResultLocal]
	if !ok {
		return 0, fmt.Errorf("%s: unknown catch result local", frontend.FormatPos(e.At))
	}
	call = lowerCallExprWithBuiltinAlias(call)
	var callSuccessSlots int
	var callErrorSlots int
	var callCompact bool
	var expectedReturnSlots int
	if isTypedTaskJoinCall(call.Name) {
		if len(call.TypeArgs) != 1 || call.TypeArgs[0].Name == "" {
			return 0, fmt.Errorf(
				"%s: task_join_i32_typed missing resolved error type",
				frontend.FormatPos(call.At),
			)
		}
		errorInfo, ok := l.types[call.TypeArgs[0].Name]
		if !ok || errorInfo.Kind != semantics.TypeEnum {
			return 0, fmt.Errorf(
				"%s: typed task error argument must be an enum",
				frontend.FormatPos(call.TypeArgs[0].At),
			)
		}
		_, handleInfo, err := semantics.EnsureTypedTaskHandleType(
			call.TypeArgs[0].Name,
			l.types,
		)
		if err != nil {
			return 0, fmt.Errorf("%s: %v", frontend.FormatPos(call.TypeArgs[0].At), err)
		}
		callSuccessSlots = 1
		callErrorSlots = errorInfo.SlotCount
		callCompact = errorInfo.SlotCount == 1
		expectedReturnSlots = handleInfo.SlotCount
	} else {
		sig, ok := l.funcs[call.Name]
		if !ok {
			return 0, fmt.Errorf("%s: unknown function '%s'", frontend.FormatPos(call.At), call.Name)
		}
		if sig.ThrowsType == "" {
			return 0, fmt.Errorf("%s: catch expects a throwing function call", frontend.FormatPos(e.At))
		}
		var err error
		callSuccessSlots, callErrorSlots, callCompact, err = throwingLayout(
			sig.ReturnType,
			sig.ThrowsType,
			l.types,
		)
		if err != nil {
			return 0, err
		}
		expectedReturnSlots = sig.ReturnSlots
	}
	if callSuccessSlots != resultInfo.SlotCount ||
		callErrorSlots != errorInfo.SlotCount {
		return 0, fmt.Errorf("%s: catch slot mismatch", frontend.FormatPos(e.At))
	}
	ownedErrorCleanup := ownedAllocCleanup{}
	hasOwnedErrorCleanup := false
	ownedCatchRelayCleanup,
		ownedCatchRelayResultSlot,
		hasOwnedCatchRelayCleanup := l.ownedAllocCleanupForCatchRelayResult(

		e,
	)
	ownedCatchRelaySourcePlan := catchRelayLocalCleanupPlan{}
	hasOwnedCatchRelaySourcePlan := false
	ownedCatchRelayAlwaysThrows := false
	ownedCatchResultCleanup,
		_,
		hasOwnedCatchResultCleanup := l.ownedAllocCleanupForNonOwnedErrorCatchResult(

		e,
	)
	if !hasOwnedCatchResultCleanup {
		ownedCatchResultCleanup,
			_,
			hasOwnedCatchResultCleanup = l.ownedAllocCleanupForOwnedErrorMixedCatchResult(

			e,
		)
	}
	if summary, ok := l.ownedThrowSummaryForCallExpr(call); ok {
		ownedCatchRelayAlwaysThrows = summary.alwaysThrows
		if ownedReturnStorageType(e.ResultType, l.types) &&
			!hasOwnedCatchRelayCleanup &&
			!hasOwnedCatchResultCleanup {
			return 0, fmt.Errorf(
				("%s: catch of owned thrown value returning owned-capable result" +
					" requires typed ownership summaries"),
				frontend.FormatPos(e.At),
			)
		}
		if summary.errorSlot >= 0 && summary.errorSlot < errorInfo.SlotCount {
			ownedErrorCleanup = ownedAllocCleanup{
				local:       errorInfo.Base + summary.errorSlot,
				layoutID:    summary.layoutID,
				domain:      summary.domain,
				releaseKind: summary.releaseKind,
			}
			hasOwnedErrorCleanup = true
		}
		if hasOwnedCatchRelayCleanup {
			if sourcePlan, ok := l.catchRelayLocalCleanupPlan(e, ownedCatchRelayResultSlot); ok {
				ownedCatchRelaySourcePlan = sourcePlan
				hasOwnedCatchRelaySourcePlan = true
			}
		}
	}
	var slots int
	var err error
	if isTypedTaskJoinCall(call.Name) {
		slots, err = l.lowerTypedTaskJoinForCatch(call, e.At)
	} else {
		slots, err = l.lowerExpr(call)
	}
	if err != nil {
		return 0, err
	}
	if slots != expectedReturnSlots {
		return 0, fmt.Errorf(
			"%s: catch call result slot mismatch",
			frontend.FormatPos(e.At),
		)
	}
	if hasOwnedErrorCleanup {
		ref, exact, err := l.throwingOwnedErrorCatchReleaseRefV12(e, call)
		if err != nil {
			return 0, err
		}
		if exact {
			tokenLocal, found := l.callErrorOwnerTokens[call]
			if !found || tokenLocal < 0 {
				return 0, fmt.Errorf(
					"%s: throwing owned error V12 catch has no physical owner token",
					frontend.FormatPos(e.At),
				)
			}
			ownedErrorCleanup.releasePlan = ref
			ownedErrorCleanup.ownerTokenLocal = tokenLocal
			ownedErrorCleanup.hasOwnerToken = true
			// A multi-variant error enum owns its payload only in the
			// owned case, so every cleanup edge checks the exact tag.
			if info := l.types[e.ErrorType]; info != nil &&
				info.Kind == semantics.TypeEnum && len(info.EnumCases) > 1 {
				_, ordinal, _, ok := semantics.ThrowingOwnedErrorLayoutV12(
					e.ErrorType, l.types,
				)
				if !ok {
					return 0, fmt.Errorf(
						"%s: throwing owned error V12 catch lost its owned case",
						frontend.FormatPos(e.At),
					)
				}
				ownedErrorCleanup.hasConditionalLocal = true
				ownedErrorCleanup.conditionalLocal = errorInfo.Base
				ownedErrorCleanup.hasConditionalTagExactValue = true
				ownedErrorCleanup.conditionalTagExactValue = ordinal
			}
		}
	}

	successLabel := l.newLabel()
	endLabel := l.newLabel()
	payload := l.saveThrowOperands(
		resultInfo.TypeName, errorInfo.TypeName, callSuccessSlots, callErrorSlots, callCompact, e.At,
	)
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: successLabel, Pos: e.At})
	if payload.active {
		l.loadStoredSlots(payload.failure, callErrorSlots, e.At)
	}

	if callCompact {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: errorInfo.Base, Pos: e.At})
	} else {
		for slot := callErrorSlots - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: errorInfo.Base + slot, Pos: e.At})
		}
		if !payload.active {
			discard := l.ensureDiscardLocal()
			for slot := 0; slot < callSuccessSlots; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
			}
		}
	}

	defaultLabel := -1
	caseLabels := make([]int, len(e.Cases))
	guardFailLabels := make([]int, len(e.Cases))
	errorTypeInfo, errorTypeOK := l.types[errorInfo.TypeName]
	for i, c := range e.Cases {
		guardFailLabels[i] = endLabel
		caseLabels[i] = l.newLabel()
		if c.Default {
			defaultLabel = caseLabels[i]
			continue
		}
		nextLabel := l.newLabel()
		guardFailLabels[i] = nextLabel
		if errorTypeOK && errorTypeInfo.Kind == semantics.TypeOptional {
			if _, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: errorInfo.Base + errorInfo.SlotCount - 1,
						Pos:   c.At,
					},
				)
				l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: c.At})
				l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
				l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
				continue
			}
			if !isNoneExpr(c.Pattern) {
				return 0, fmt.Errorf(
					"%s: optional catch supports only 'none', 'some(name)', and '_' patterns",
					frontend.FormatPos(c.At),
				)
			}
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRLoadLocal,
					Local: errorInfo.Base + errorInfo.SlotCount - 1,
					Pos:   c.At,
				},
			)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: c.At})
		} else if errorTypeOK && errorTypeInfo.Kind == semantics.TypeEnum {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: errorInfo.Base, Pos: c.At})
			switch pat := c.Pattern.(type) {
			case *frontend.FieldAccessExpr:
				if pat.EnumType == "" {
					return 0, fmt.Errorf("%s: enum catch pattern was not resolved", frontend.FormatPos(c.At))
				}
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: c.At})
			case *frontend.EnumCasePatternExpr:
				if pat.EnumType == "" {
					return 0, fmt.Errorf("%s: enum catch pattern was not resolved", frontend.FormatPos(c.At))
				}
				if err := l.validateEnumPatternLayout(pat, errorInfo); err != nil {
					return 0, err
				}
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: c.At})
			default:
				return 0, fmt.Errorf(
					"%s: enum catch supports enum case patterns and '_'",
					frontend.FormatPos(c.At),
				)
			}
		} else {
			if errorInfo.SlotCount != 1 {
				return 0, fmt.Errorf("%s: catch error slot mismatch", frontend.FormatPos(e.At))
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: errorInfo.Base, Pos: c.At})
			patSlots, err := l.lowerExpr(c.Pattern)
			if err != nil {
				return 0, err
			}
			if patSlots != 1 {
				return 0, fmt.Errorf("%s: catch pattern slot mismatch", frontend.FormatPos(c.At))
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: c.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: c.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
	}
	if defaultLabel >= 0 {
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: defaultLabel, Pos: e.At})
	} else {
		if hasOwnedErrorCleanup {
			if !hasOwnedCatchRelayCleanup && !hasOwnedCatchResultCleanup {
				l.emitOwnedAllocCleanupFor(ownedErrorCleanup, e.At)
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
	}
	for i, c := range e.Cases {
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: caseLabels[i], Pos: c.At})
		if err := l.emitIfLetPatternBindings(c.Pattern, errorInfo); err != nil {
			return 0, err
		}
		if c.Guard != nil {
			slots, err := l.lowerExpr(c.Guard)
			if err != nil {
				return 0, err
			}
			if slots != 1 {
				return 0, fmt.Errorf(
					"%s: catch guard must be single-slot",
					frontend.FormatPos(c.Guard.Pos()),
				)
			}
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRJmpIfZero,
					Label: guardFailLabels[i],
					Pos:   c.Guard.Pos(),
				},
			)
		}
		if err := l.rejectLocalStagedOwnedEnumPayloadValue(c.Value, e.ResultType, c.At); err != nil {
			return 0, err
		}
		slots, err := l.lowerExprAs(c.Value, e.ResultType)
		if err != nil {
			return 0, err
		}
		if slots != resultInfo.SlotCount {
			return 0, fmt.Errorf(
				"%s: catch expression result slot mismatch",
				frontend.FormatPos(c.At),
			)
		}
		for slot := resultInfo.SlotCount - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: resultInfo.Base + slot,
					Pos:   c.At,
				},
			)
		}
		l.clearIslandSliceLocalTree(e.ResultLocal, c.At)
		if err := l.bindIslandSliceLocalTree(
			e.ResultLocal,
			e.ResultType,
			c.Value,
		); err != nil {
			return 0, err
		}
		l.lowerThrowingOptionalCatchEmptyTokensV14(e, call, c.At)
		if hasOwnedErrorCleanup {
			errorCleanupSlot := ownedErrorCleanup.local - errorInfo.Base
			if (!hasOwnedCatchRelayCleanup && !hasOwnedCatchResultCleanup) ||
				catchCaseNeedsOwnedErrorCleanup(
					c,
					e.ErrorType,
					e.ResultType,
					errorCleanupSlot,
					l.types,
				) ||
				(c.Default &&
					(defaultCoversOnlySingleOwnedEnumPayload(e.Cases, e.ErrorType, errorCleanupSlot, l.types) ||
						defaultCoversOnlyOptionalSomeOwnedPayload(e.Cases, e.ErrorType, errorCleanupSlot, l.types))) {
				l.emitOwnedAllocCleanupFor(ownedErrorCleanup, c.At)
			} else if c.Default {
				if caseInfo, ok := defaultCoversSingleOwnedEnumPayloadCaseAllowingNonOwned(
					e.Cases,
					e.ErrorType,
					errorCleanupSlot,
					"",
					l.types,
				); ok {
					l.emitOwnedAllocCleanupForEnumTag(ownedErrorCleanup, errorInfo.Base, caseInfo.Ordinal, c.At)
				}
			}
		}
		if hasOwnedCatchRelaySourcePlan {
			l.emitCatchRelayUnselectedLocalCleanups(ownedCatchRelaySourcePlan, i, c.At)
		}
		// An arm that keeps an owner another arm consumed releases it on its
		// own edge into the join.
		if err := l.emitCanonicalReleaseCleanup("catch_case", c.At); err != nil {
			return 0, err
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: c.At})
	}

	successEntrySlots := callSuccessSlots
	if !callCompact {
		successEntrySlots += callErrorSlots
	}
	if !payload.active {
		l.emitZeroSlots(successEntrySlots, e.At)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: successLabel, Pos: e.At})
	if payload.active {
		l.loadStoredSlots(payload.success, callSuccessSlots, e.At)
	} else if !callCompact {
		discard := l.ensureDiscardLocal()
		for slot := 0; slot < callErrorSlots; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
		}
	}
	for slot := resultInfo.SlotCount - 1; slot >= 0; slot-- {
		l.emit(
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultInfo.Base + slot, Pos: e.At},
		)
	}
	l.clearIslandSliceLocalTree(e.ResultLocal, e.At)
	if handled, err := l.bindIslandSliceTreeFromCallSummary(
		e.ResultLocal,
		e.ResultType,
		call,
	); err != nil {
		return 0, err
	} else if !handled {
		if err := l.bindIslandSliceLocalTree(
			e.ResultLocal,
			e.ResultType,
			call,
		); err != nil {
			return 0, err
		}
	}
	if hasOwnedCatchRelaySourcePlan && !ownedCatchRelayAlwaysThrows {
		l.emitCatchRelayAllLocalCleanups(ownedCatchRelaySourcePlan, e.At)
	}
	// The success edge runs no arm, so it releases each owner a catch arm
	// consumes: the canonical plan puts that cleanup on this edge only.
	if err := l.emitCanonicalReleaseCleanup("catch_success", e.At); err != nil {
		return 0, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})

	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
	if hasOwnedCatchRelayCleanup {
		if hasOwnedCatchRelaySourcePlan {
			l.forgetCatchRelayLocalCleanups(ownedCatchRelaySourcePlan)
		}
		l.forgetOwnedAllocCleanupLocal(ownedCatchRelayCleanup.local)
		l.ownedAllocCleanups = append(l.ownedAllocCleanups, ownedCatchRelayCleanup)
	}
	if hasOwnedCatchResultCleanup {
		l.forgetOwnedAllocCleanupLocal(ownedCatchResultCleanup.local)
		l.ownedAllocCleanups = append(l.ownedAllocCleanups, ownedCatchResultCleanup)
	}
	for slot := 0; slot < resultInfo.SlotCount; slot++ {
		l.emit(
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultInfo.Base + slot, Pos: e.At},
		)
	}
	return resultInfo.SlotCount, nil
}

func (l *lowerer) emitIfLetPatternCheck(
	pattern frontend.Expr,
	valueInfo semantics.LocalInfo,
	elseLabel int,
	pos frontend.Position,
) error {
	scrutTypeInfo, scrutTypeOK := l.types[valueInfo.TypeName]
	if scrutTypeOK && scrutTypeInfo.Kind == semantics.TypeOptional {
		if _, ok := pattern.(*frontend.SomePatternExpr); ok {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRLoadLocal,
					Local: valueInfo.Base + valueInfo.SlotCount - 1,
					Pos:   pos,
				},
			)
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: elseLabel, Pos: pos})
			return nil
		}
		if !isNoneExpr(pattern) {
			return fmt.Errorf(
				"%s: optional if let supports only 'none' and 'some(name)' patterns",
				frontend.FormatPos(pos),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:  ir.IRLoadLocal,
				Local: valueInfo.Base + valueInfo.SlotCount - 1,
				Pos:   pos,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: elseLabel, Pos: pos})
		return nil
	}
	if scrutTypeOK && scrutTypeInfo.Kind == semantics.TypeEnum {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: valueInfo.Base, Pos: pos})
		switch pat := pattern.(type) {
		case *frontend.FieldAccessExpr:
			if pat.EnumType == "" {
				return fmt.Errorf("%s: enum if-let pattern was not resolved", frontend.FormatPos(pos))
			}
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: pos})
		case *frontend.EnumCasePatternExpr:
			if pat.EnumType == "" {
				return fmt.Errorf("%s: enum if-let pattern was not resolved", frontend.FormatPos(pos))
			}
			if err := l.validateEnumPatternLayout(pat, valueInfo); err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: pos})
		default:
			return fmt.Errorf("%s: enum if let supports enum case patterns", frontend.FormatPos(pos))
		}
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: elseLabel, Pos: pos})
		return nil
	}
	return fmt.Errorf(
		"%s: if let pattern requires optional or enum value",
		frontend.FormatPos(pos),
	)
}

func enumPayloadSlotCount(
	pat *frontend.EnumCasePatternExpr,
	fallbackBindings map[string]semantics.LocalInfo,
) (int, error) {
	if pat == nil {
		return 0, nil
	}
	if len(pat.PayloadSlots) > 0 {
		if len(pat.PayloadSlots) != len(pat.Bindings) {
			return 0, fmt.Errorf(
				"%s: enum payload pattern slot metadata mismatch",
				frontend.FormatPos(pat.At),
			)
		}
		total := 0
		for _, slots := range pat.PayloadSlots {
			if slots <= 0 {
				return 0, fmt.Errorf(
					"%s: enum payload pattern slot metadata mismatch",
					frontend.FormatPos(pat.At),
				)
			}
			total += slots
		}
		return total, nil
	}
	total := 0
	for _, binding := range pat.Bindings {
		bindInfo, ok := fallbackBindings[binding]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown enum payload binding '%s'",
				frontend.FormatPos(pat.At),
				binding,
			)
		}
		if bindInfo.SlotCount <= 0 {
			return 0, fmt.Errorf(
				"%s: enum payload binding '%s' slot mismatch",
				frontend.FormatPos(pat.At),
				binding,
			)
		}
		total += bindInfo.SlotCount
	}
	return total, nil
}

func (l *lowerer) validateEnumPatternLayout(
	pattern frontend.Expr,
	valueInfo semantics.LocalInfo,
) error {
	enumPat, ok := pattern.(*frontend.EnumCasePatternExpr)
	if !ok {
		return nil
	}
	if valueInfo.TypeName == "raw.FreeResult" {
		return l.validateRawFreeResultRejectedPatternV1(enumPat, valueInfo)
	}
	payloadSlots, err := enumPayloadSlotCount(enumPat, l.locals)
	if err != nil {
		return err
	}
	if payloadSlots > valueInfo.SlotCount-1 {
		return fmt.Errorf(
			"%s: enum payload pattern exceeds value layout",
			frontend.FormatPos(enumPat.At),
		)
	}
	return nil
}

func (l *lowerer) validateRawFreeResultRejectedPatternV1(
	pattern *frontend.EnumCasePatternExpr,
	valueInfo semantics.LocalInfo,
) error {
	if pattern == nil || valueInfo.SlotCount != 6 ||
		pattern.EnumType != "raw.FreeResult" || pattern.CaseName != "rejected" ||
		pattern.EnumOrdinal != 1 || len(pattern.Bindings) != 2 ||
		len(pattern.PayloadSlots) != 2 || pattern.PayloadSlots[0] != 5 ||
		pattern.PayloadSlots[1] != 1 {
		return fmt.Errorf(
			"%s: raw.FreeResult.rejected pattern does not match the packed owner-return ABI",
			frontend.FormatPos(pattern.At),
		)
	}
	returned, returnedOK := l.locals[pattern.Bindings[0]]
	freeError, errorOK := l.locals[pattern.Bindings[1]]
	if !returnedOK || returned.TypeName != "raw.Allocation" || returned.SlotCount != 5 ||
		!errorOK || freeError.TypeName != "raw.FreeError" || freeError.SlotCount != 1 {
		return fmt.Errorf(
			"%s: raw.FreeResult.rejected bindings do not match the packed owner-return ABI",
			frontend.FormatPos(pattern.At),
		)
	}
	return nil
}

func (l *lowerer) emitIfLetPatternBindings(
	pattern frontend.Expr,
	valueInfo semantics.LocalInfo,
) error {
	if some, ok := pattern.(*frontend.SomePatternExpr); ok {
		bindInfo, ok := l.locals[some.Name]
		if !ok {
			return fmt.Errorf(
				"%s: unknown some binding '%s'",
				frontend.FormatPos(some.At),
				some.Name,
			)
		}
		for slot := 0; slot < bindInfo.SlotCount; slot++ {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRLoadLocal,
					Local: valueInfo.Base + slot,
					Pos:   some.At,
				},
			)
		}
		for slot := bindInfo.SlotCount - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: bindInfo.Base + slot,
					Pos:   some.At,
				},
			)
		}
		l.copyRawPtrMetadataRange(bindInfo.Base, valueInfo.Base, bindInfo.SlotCount)
	}
	if enumPat, ok := pattern.(*frontend.EnumCasePatternExpr); ok {
		if valueInfo.TypeName == "raw.FreeResult" {
			if err := l.validateRawFreeResultRejectedPatternV1(enumPat, valueInfo); err != nil {
				return err
			}
			returned := l.locals[enumPat.Bindings[0]]
			freeError := l.locals[enumPat.Bindings[1]]
			for slot := 0; slot < returned.SlotCount; slot++ {
				l.emit(ir.IRInstr{
					Kind:  ir.IRLoadLocal,
					Local: valueInfo.Base + 1 + slot,
					Pos:   enumPat.At,
				})
			}
			for slot := returned.SlotCount - 1; slot >= 0; slot-- {
				l.emit(ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: returned.Base + slot,
					Pos:   enumPat.At,
				})
			}
			l.emit(ir.IRInstr{
				Kind:  ir.IRLoadLocal,
				Local: valueInfo.Base,
				Pos:   enumPat.At,
			})
			l.emit(ir.IRInstr{Kind: ir.IRMemoryRawFreeErrorV1, Pos: enumPat.At})
			l.emit(ir.IRInstr{
				Kind:  ir.IRStoreLocal,
				Local: freeError.Base,
				Pos:   enumPat.At,
			})
			return nil
		}
		payloadOffset := 1
		var sumKinds []ir.IRScalarKindV1
		if strings.HasPrefix(l.target, "wasm32-") {
			sumKinds = irScalarKindsForTypeV1(valueInfo.TypeName, l.types, make(map[string]bool))
		}
		for i, binding := range enumPat.Bindings {
			bindInfo, ok := l.locals[binding]
			if !ok {
				return fmt.Errorf(
					"%s: unknown enum payload binding '%s'",
					frontend.FormatPos(enumPat.At),
					binding,
				)
			}
			wantSlots := bindInfo.SlotCount
			if i < len(enumPat.PayloadSlots) {
				wantSlots = enumPat.PayloadSlots[i]
			}
			if bindInfo.SlotCount != wantSlots {
				return fmt.Errorf(
					"%s: enum payload binding '%s' slot mismatch",
					frontend.FormatPos(enumPat.At),
					binding,
				)
			}
			var bindingKinds []ir.IRScalarKindV1
			if len(sumKinds) != 0 {
				bindingKinds = irScalarKindsForTypeV1(bindInfo.TypeName, l.types, make(map[string]bool))
			}
			for slot := 0; slot < bindInfo.SlotCount; slot++ {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: valueInfo.Base + payloadOffset + slot,
						Pos:   enumPat.At,
					},
				)
				if slot < len(bindingKinds) && payloadOffset+slot < len(sumKinds) {
					l.reshapeStorageCarrier(sumKinds[payloadOffset+slot], bindingKinds[slot], enumPat.At)
				}
			}
			for slot := bindInfo.SlotCount - 1; slot >= 0; slot-- {
				l.emit(
					ir.IRInstr{
						Kind:  ir.IRStoreLocal,
						Local: bindInfo.Base + slot,
						Pos:   enumPat.At,
					},
				)
			}
			l.copyRawPtrMetadataRange(
				bindInfo.Base,
				valueInfo.Base+payloadOffset,
				bindInfo.SlotCount,
			)
			payloadOffset += wantSlots
		}
	}
	return nil
}

func rawPtrAddCall(expr frontend.Expr) (*frontend.CallExpr, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return nil, false
	}
	name := call.Name
	if builtin, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = builtin
	}
	if name != "core.ptr_add" {
		return nil, false
	}
	return call, true
}
