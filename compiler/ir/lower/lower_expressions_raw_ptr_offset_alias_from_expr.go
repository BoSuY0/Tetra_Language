package lower

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) rawPtrOffsetAliasFromExpr(
	expr frontend.Expr,
) (rawPtrOffsetLocal, bool) {
	call, ok := rawPtrAddCall(expr)
	if !ok || len(call.Args) != 3 {
		return rawPtrOffsetLocal{}, false
	}
	base, ok := call.Args[0].(*frontend.IdentExpr)
	if !ok {
		return rawPtrOffsetLocal{}, false
	}
	baseInfo, ok := l.locals[base.Name]
	if !ok || baseInfo.SlotCount != 1 {
		return rawPtrOffsetLocal{}, false
	}
	alias := rawPtrOffsetLocal{BaseLocal: baseInfo.Base, OffsetLocal: -1}
	if prior, ok := l.rawPtrOffsetLocals[baseInfo.Base]; ok {
		alias = prior
	} else if binding, ok := l.memoryRawBorrowLocals[baseInfo.Base]; ok {
		alias.BaseLocal = binding.BaseLocal
	}
	if bytes, ok := l.rawPtrAllocationBytes[alias.BaseLocal]; ok && bytes > 0 {
		alias.BaseBytes = bytes
		alias.HasBaseBytes = true
	}
	switch offset := call.Args[1].(type) {
	case *frontend.NumberExpr:
		offsetValue, exact := offset.Int32Value()
		if !exact {
			return rawPtrOffsetLocal{}, false
		}
		if alias.HasOffsetImm {
			sum := int64(alias.OffsetImm) + int64(offsetValue)
			if sum > int64(^uint32(0)>>1) {
				return rawPtrOffsetLocal{}, false
			}
			alias.OffsetImm = int32(sum)
		} else if alias.OffsetLocal < 0 {
			alias.OffsetImm = offsetValue
			alias.HasOffsetImm = true
		} else {
			return rawPtrOffsetLocal{}, false
		}
	case *frontend.IdentExpr:
		if alias.HasOffsetImm || alias.OffsetLocal >= 0 {
			return rawPtrOffsetLocal{}, false
		}
		offsetInfo, ok := l.locals[offset.Name]
		if !ok || offsetInfo.SlotCount != 1 {
			return rawPtrOffsetLocal{}, false
		}
		alias.OffsetLocal = offsetInfo.Base
	default:
		return rawPtrOffsetLocal{}, false
	}
	return alias, true
}

func (l *lowerer) rememberRawPtrOffsetAlias(local int, expr frontend.Expr) {
	binding, hasMemoryRawBorrow := l.memoryRawBorrowForExpr(expr)
	alias, hasAlias := l.rawPtrOffsetAliasFromExpr(expr)
	bytes, hasAllocationBytes := rawAllocBytesConst(expr)
	l.clearRawPtrOffsetAliasesForLocal(local)
	if hasAllocationBytes {
		l.rawPtrAllocationBytes[local] = bytes
	}
	if hasAlias {
		l.rawPtrOffsetLocals[local] = alias
	}
	if hasMemoryRawBorrow {
		l.memoryRawBorrowLocals[local] = binding
	}
}

type rawPtrLocalMetadata struct {
	alias              rawPtrOffsetLocal
	hasAlias           bool
	allocationBytes    int64
	hasAllocationBytes bool
	memoryRawBorrow    memoryRawBorrowBindingV1
	hasMemoryRawBorrow bool
}

func (l *lowerer) rawPtrMetadataForLocal(local int) rawPtrLocalMetadata {
	metadata := rawPtrLocalMetadata{}
	metadata.alias, metadata.hasAlias = l.rawPtrOffsetLocals[local]
	metadata.allocationBytes, metadata.hasAllocationBytes = l.rawPtrAllocationBytes[local]
	metadata.memoryRawBorrow, metadata.hasMemoryRawBorrow = l.memoryRawBorrowLocals[local]
	return metadata
}

func (l *lowerer) setRawPtrMetadataForLocal(local int, metadata rawPtrLocalMetadata) {
	l.clearRawPtrOffsetAliasesForLocal(local)
	if metadata.hasAlias {
		l.rawPtrOffsetLocals[local] = metadata.alias
	}
	if metadata.hasAllocationBytes {
		l.rawPtrAllocationBytes[local] = metadata.allocationBytes
	}
	if metadata.hasMemoryRawBorrow {
		l.memoryRawBorrowLocals[local] = metadata.memoryRawBorrow
	}
}

func (l *lowerer) copyRawPtrMetadataRange(destination, source, slots int) {
	if slots <= 0 || destination == source {
		return
	}
	metadata := make([]rawPtrLocalMetadata, slots)
	for slot := 0; slot < slots; slot++ {
		metadata[slot] = l.rawPtrMetadataForLocal(source + slot)
	}
	for slot := 0; slot < slots; slot++ {
		l.setRawPtrMetadataForLocal(destination+slot, metadata[slot])
	}
}

func (l *lowerer) rememberRawPtrMetadataForLocalValue(
	info semantics.LocalInfo,
	expr frontend.Expr,
) {
	if info.SlotCount <= 0 {
		return
	}
	if info.SlotCount == 1 {
		l.rememberRawPtrOffsetAlias(info.Base, expr)
		return
	}
	if source, ok := expr.(*frontend.IdentExpr); ok {
		if sourceInfo, found := l.locals[source.Name]; found &&
			sourceInfo.SlotCount == info.SlotCount {
			l.copyRawPtrMetadataRange(info.Base, sourceInfo.Base, info.SlotCount)
			return
		}
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		if paramIndex, proven := l.rawPointerIdentityReturnParamForCall(call); proven {
			for slot := 0; slot < info.SlotCount; slot++ {
				l.clearRawPtrOffsetAliasesForLocal(info.Base + slot)
				binding, hasBounds := l.memoryRawBorrowForExprSlot(
					call.Args[paramIndex],
					slot,
				)
				if hasBounds {
					l.memoryRawBorrowLocals[info.Base+slot] = binding
				}
			}
			return
		}
	}
	if typeInfo, ok := l.types[info.TypeName]; ok &&
		typeInfo.Kind == semantics.TypeOptional {
		for slot := 0; slot < info.SlotCount; slot++ {
			l.clearRawPtrOffsetAliasesForLocal(info.Base + slot)
		}
		payloadSlots := info.SlotCount - 1
		if isNoneExpr(expr) {
			return
		}
		if source, err := l.resolveLValue(expr); err == nil && !source.Global &&
			(source.SlotCount == payloadSlots || source.SlotCount == info.SlotCount) {
			l.copyRawPtrMetadataRange(info.Base, source.Base, payloadSlots)
			return
		}
		if payloadSlots == 1 {
			l.rememberRawPtrOffsetAlias(info.Base, expr)
		}
		return
	}
	for slot := 0; slot < info.SlotCount; slot++ {
		l.clearRawPtrOffsetAliasesForLocal(info.Base + slot)
	}
	if typeInfo, ok := l.types[info.TypeName]; ok &&
		typeInfo.Kind == semantics.TypeStruct {
		literal, ok := expr.(*frontend.StructLitExpr)
		if !ok {
			return
		}
		for _, field := range literal.Fields {
			fieldInfo, ok := typeInfo.FieldMap[field.Name]
			if !ok {
				continue
			}
			for slot := 0; slot < fieldInfo.SlotCount; slot++ {
				binding, hasBounds := l.memoryRawBorrowForExprSlot(field.Value, slot)
				if hasBounds {
					l.memoryRawBorrowLocals[info.Base+fieldInfo.Offset+slot] = binding
				}
			}
		}
		return
	}
	constructor, ok := expr.(*frontend.CallExpr)
	if !ok {
		return
	}
	typeName, caseInfo, ok := l.resolveEnumCaseConstructor(constructor)
	if !ok || typeName != info.TypeName {
		return
	}
	payloadOffset := 1
	for index, arg := range constructor.Args {
		if index >= len(caseInfo.PayloadSlots) {
			return
		}
		payloadSlots := caseInfo.PayloadSlots[index]
		if payloadSlots == 1 && payloadOffset < info.SlotCount {
			l.rememberRawPtrOffsetAlias(info.Base+payloadOffset, arg)
		}
		payloadOffset += payloadSlots
	}
}

func (l *lowerer) clearRawPtrOffsetAliasesForLocal(local int) {
	delete(l.rawPtrOffsetLocals, local)
	delete(l.rawPtrAllocationBytes, local)
	delete(l.memoryRawBorrowLocals, local)
	for aliasLocal, alias := range l.rawPtrOffsetLocals {
		if alias.BaseLocal == local ||
			(!alias.HasOffsetImm && alias.OffsetLocal == local) {
			delete(l.rawPtrOffsetLocals, aliasLocal)
		}
	}
}

func (l *lowerer) memoryRawBorrowForExpr(
	expr frontend.Expr,
) (memoryRawBorrowBindingV1, bool) {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		info, ok := l.locals[value.Name]
		if !ok || info.SlotCount != 1 {
			return memoryRawBorrowBindingV1{}, false
		}
		binding, ok := l.memoryRawBorrowLocals[info.Base]
		return binding, ok
	case *frontend.CallExpr:
		if binding, ok := l.callResultMemoryRawBorrows[value]; ok {
			return binding, true
		}
		name := value.Name
		if builtin, ok := semantics.ResolveBuiltinAlias(name); ok {
			name = builtin
		}
		if name == "core.ptr_add" && len(value.Args) == 3 {
			return l.memoryRawBorrowForExpr(value.Args[0])
		}
	case *frontend.MatchExpr:
		info, ok := l.locals[value.ResultLocal]
		if !ok || info.SlotCount != 1 {
			return memoryRawBorrowBindingV1{}, false
		}
		binding, ok := l.memoryRawBorrowLocals[info.Base]
		return binding, ok
	case *frontend.FieldAccessExpr:
		target, err := l.resolveLValue(value)
		if err != nil || target.SlotCount != 1 {
			return memoryRawBorrowBindingV1{}, false
		}
		binding, ok := l.memoryRawBorrowLocals[target.Base]
		return binding, ok
	}
	return memoryRawBorrowBindingV1{}, false
}

func rawAllocBytesConst(expr frontend.Expr) (int64, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) != 1 {
		return 0, false
	}
	name := call.Name
	if builtin, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = builtin
	}
	if name != "core.__alloc_bytes_internal" {
		return 0, false
	}
	n, ok := call.Args[0].(*frontend.NumberExpr)
	if !ok {
		return 0, false
	}
	value, exact := n.Int64Value()
	return value, exact && value > 0
}

func (l *lowerer) lowerRawOffsetAlias(alias rawPtrOffsetLocal, pos frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: alias.BaseLocal, Pos: pos})
	if alias.HasOffsetImm {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: alias.OffsetImm, Pos: pos})
		return
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: alias.OffsetLocal, Pos: pos})
}

func (l *lowerer) lowerRawOffsetAddress(
	expr frontend.Expr,
	pos frontend.Position,
) (memoryRawBorrowBindingV1, bool, bool, error) {
	binding, hasMemoryRawBounds := l.memoryRawBorrowForExpr(expr)
	if !hasMemoryRawBounds {
		sliceBinding, ok, err := l.lowerMemorySlicePointerBorrowV1(expr, pos)
		if err != nil {
			return memoryRawBorrowBindingV1{}, false, true, err
		}
		if ok {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
			return sliceBinding, true, true, nil
		}
	}
	if id, ok := expr.(*frontend.IdentExpr); ok {
		if info, ok := l.locals[id.Name]; ok {
			if alias, ok := l.rawPtrOffsetLocals[info.Base]; ok {
				l.lowerRawOffsetAlias(alias, pos)
				return binding, hasMemoryRawBounds, true, nil
			}
			if hasMemoryRawBounds {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base, Pos: pos})
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
				return binding, true, true, nil
			}
			if _, ok := l.rawPtrAllocationBytes[info.Base]; ok {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base, Pos: pos})
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
				return memoryRawBorrowBindingV1{}, false, true, nil
			}
		}
	}
	call, ok := rawPtrAddCall(expr)
	if !ok {
		call, isCall := expr.(*frontend.CallExpr)
		if !isCall {
			return memoryRawBorrowBindingV1{}, false, false, nil
		}
		name := call.Name
		if builtin, resolved := semantics.ResolveBuiltinAlias(name); resolved {
			name = builtin
		}
		if name != "core.borrow_raw" {
			return memoryRawBorrowBindingV1{}, false, false, nil
		}
		slots, err := l.lowerExpr(expr)
		if err != nil {
			return memoryRawBorrowBindingV1{}, false, true, err
		}
		if slots != 1 {
			return memoryRawBorrowBindingV1{}, false, true, fmt.Errorf(
				"%s: borrow_raw must lower one pointer slot",
				frontend.FormatPos(expr.Pos()),
			)
		}
		binding, ok = l.memoryRawBorrowForExpr(expr)
		if !ok {
			return memoryRawBorrowBindingV1{}, false, true, fmt.Errorf(
				"%s: borrow_raw lacks exact bounds producer",
				frontend.FormatPos(expr.Pos()),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		return binding, true, true, nil
	}
	if len(call.Args) != 3 {
		return memoryRawBorrowBindingV1{}, false, true, fmt.Errorf(
			"%s: ptr_add expects 3 arguments",
			frontend.FormatPos(call.At),
		)
	}
	baseSlots := 0
	if !hasMemoryRawBounds {
		sliceBinding, ok, err := l.lowerMemorySlicePointerBorrowV1(call.Args[0], pos)
		if err != nil {
			return memoryRawBorrowBindingV1{}, false, true, err
		}
		if ok {
			binding = sliceBinding
			hasMemoryRawBounds = true
			baseSlots = 1
		}
	}
	if baseSlots == 0 {
		var err error
		baseSlots, err = l.lowerExpr(call.Args[0])
		if err != nil {
			return memoryRawBorrowBindingV1{}, false, true, err
		}
	}
	if baseSlots != 1 {
		return memoryRawBorrowBindingV1{}, false, true, fmt.Errorf(
			"%s: ptr_add expects a 1-slot base pointer",
			frontend.FormatPos(call.Args[0].Pos()),
		)
	}
	offsetSlots, err := l.lowerExpr(call.Args[1])
	if err != nil {
		return memoryRawBorrowBindingV1{}, false, true, err
	}
	if offsetSlots != 1 {
		return memoryRawBorrowBindingV1{}, false, true, fmt.Errorf(
			"%s: ptr_add expects a 1-slot offset",
			frontend.FormatPos(call.Args[1].Pos()),
		)
	}
	memSlots, err := l.lowerExpr(call.Args[2])
	if err != nil {
		return memoryRawBorrowBindingV1{}, false, true, err
	}
	if memSlots != 1 {
		return memoryRawBorrowBindingV1{}, false, true, fmt.Errorf(
			"%s: ptr_add expects a 1-slot memory capability",
			frontend.FormatPos(call.Args[2].Pos()),
		)
	}
	discard := l.ensureDiscardLocal()
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: pos})
	return binding, hasMemoryRawBounds, true, nil
}

func (l *lowerer) lowerMemorySlicePointerBorrowV1(
	expr frontend.Expr,
	pos frontend.Position,
) (memoryRawBorrowBindingV1, bool, error) {
	if l.target != "linux-x64" {
		return memoryRawBorrowBindingV1{}, false, nil
	}
	field, ok := expr.(*frontend.FieldAccessExpr)
	if !ok || field.Field != "ptr" {
		return memoryRawBorrowBindingV1{}, false, nil
	}
	target, err := l.resolveLValue(field.Base)
	if err != nil || target.SlotCount != 2 ||
		(target.TypeName != "[]u8" && target.TypeName != "[]i32") {
		return memoryRawBorrowBindingV1{}, false, nil
	}
	if !target.Global {
		if err := l.rejectMovedOwnedLocalUse(target, pos); err != nil {
			return memoryRawBorrowBindingV1{}, true, err
		}
	}
	loadKind := ir.IRLoadLocal
	if target.Global {
		loadKind = ir.IRLoadGlobal
	}
	l.emit(ir.IRInstr{Kind: loadKind, Local: target.Base, Pos: pos})
	l.emit(ir.IRInstr{Kind: loadKind, Local: target.Base + 1, Pos: pos})
	if target.TypeName == "[]i32" {
		// The existing raw-borrow instruction takes a byte extent.
		l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: 4, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRMulI64, Pos: pos})
	}
	boundsBase := l.allocScratchSlots(2)
	binding := memoryRawBorrowBindingV1{
		BaseLocal:   boundsBase,
		UsableLocal: boundsBase + 1,
	}
	l.emit(ir.IRInstr{
		Kind:                 ir.IRMemorySliceU8BorrowV1,
		MemoryRawBaseLocal:   binding.BaseLocal,
		MemoryRawUsableLocal: binding.UsableLocal,
		HasMemoryRawBounds:   true,
		RequirementUses:      ir.IRRequirementUsesMemoryV1,
		Pos:                  pos,
	})
	return binding, true, nil
}

func (l *lowerer) lowerSurfaceRuntimeCall(
	e *frontend.CallExpr,
	runtimeName string,
	expectedArgSlots int,
) (int, error) {
	total := 0
	for _, arg := range e.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		total += slots
	}
	if total != expectedArgSlots {
		return 0, fmt.Errorf(
			"%s: %s lowered %d argument slots, want %d",
			frontend.FormatPos(e.At),
			e.Name,
			total,
			expectedArgSlots,
		)
	}
	l.emit(
		ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     runtimeName,
			ArgSlots: total,
			RetSlots: 1,
			Pos:      e.At,
		},
	)
	return 1, nil
}

func (l *lowerer) lowerSurfaceRuntimeCallWithPointerOnlySlice(
	e *frontend.CallExpr,
	runtimeName string,
	expectedArgSlots int,
	pointerOnlyArg int,
) (int, error) {
	total := 0
	for index, arg := range e.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if index == pointerOnlyArg {
			if slots != 2 {
				return 0, fmt.Errorf(
					"%s: %s pointer-only argument lowered %d slots, want 2",
					frontend.FormatPos(e.At), e.Name, slots,
				)
			}
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: arg.Pos()})
			slots--
		}
		total += slots
	}
	if total != expectedArgSlots {
		return 0, fmt.Errorf(
			"%s: %s lowered %d argument slots, want %d",
			frontend.FormatPos(e.At), e.Name, total, expectedArgSlots,
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: runtimeName, ArgSlots: total, RetSlots: 1, Pos: e.At})
	return 1, nil
}

func (l *lowerer) lowerRawOffsetCall(e *frontend.CallExpr) (int, bool, error) {
	switch e.Name {
	case "core.load_i32", "core.load_u8", "core.load_ptr":
		if len(e.Args) != 2 {
			return 0, true, fmt.Errorf(
				"%s: %s expects 2 arguments",
				frontend.FormatPos(e.At),
				strings.TrimPrefix(e.Name, "core."),
			)
		}
		binding, hasMemoryRawBounds, ok, err := l.lowerRawOffsetAddress(e.Args[0], e.At)
		if err != nil || !ok {
			return 0, ok, err
		}
		memSlots, err := l.lowerExpr(e.Args[1])
		if err != nil {
			return 0, true, err
		}
		if memSlots != 1 {
			return 0, true, fmt.Errorf(
				"%s: %s expects a 1-slot memory capability",
				frontend.FormatPos(e.Args[1].Pos()),
				strings.TrimPrefix(e.Name, "core."),
			)
		}
		switch e.Name {
		case "core.load_i32":
			l.emit(memoryRawAccessInstrV1(ir.IRMemReadI32Offset, binding, hasMemoryRawBounds, e.At))
		case "core.load_u8":
			l.emit(memoryRawAccessInstrV1(ir.IRMemReadU8Offset, binding, hasMemoryRawBounds, e.At))
		default:
			l.emit(memoryRawAccessInstrV1(ir.IRMemReadPtrOffset, binding, hasMemoryRawBounds, e.At))
		}
		return 1, true, nil
	case "core.store_i32", "core.store_u8", "core.store_ptr", "core.store_arch_ptr":
		if len(e.Args) != 3 {
			return 0, true, fmt.Errorf(
				"%s: %s expects 3 arguments",
				frontend.FormatPos(e.At),
				strings.TrimPrefix(e.Name, "core."),
			)
		}
		binding, hasMemoryRawBounds, ok, err := l.lowerRawOffsetAddress(e.Args[0], e.At)
		if err != nil || !ok {
			return 0, ok, err
		}
		valueSlots, err := l.lowerExpr(e.Args[1])
		if err != nil {
			return 0, true, err
		}
		if valueSlots != 1 {
			return 0, true, fmt.Errorf(
				"%s: %s expects a 1-slot value",
				frontend.FormatPos(e.Args[1].Pos()),
				strings.TrimPrefix(e.Name, "core."),
			)
		}
		memSlots, err := l.lowerExpr(e.Args[2])
		if err != nil {
			return 0, true, err
		}
		if memSlots != 1 {
			return 0, true, fmt.Errorf(
				"%s: %s expects a 1-slot memory capability",
				frontend.FormatPos(e.Args[2].Pos()),
				strings.TrimPrefix(e.Name, "core."),
			)
		}
		switch e.Name {
		case "core.store_i32":
			l.emit(memoryRawAccessInstrV1(ir.IRMemWriteI32Offset, binding, hasMemoryRawBounds, e.At))
		case "core.store_u8":
			l.emit(memoryRawAccessInstrV1(ir.IRMemWriteU8Offset, binding, hasMemoryRawBounds, e.At))
		case "core.store_arch_ptr":
			l.emit(memoryRawAccessInstrV1(ir.IRMemWriteArchPtrOffset, binding, hasMemoryRawBounds, e.At))
		default:
			l.emit(memoryRawAccessInstrV1(ir.IRMemWritePtrOffset, binding, hasMemoryRawBounds, e.At))
		}
		return 1, true, nil
	default:
		return 0, false, nil
	}
}

func memoryRawAccessInstrV1(
	kind ir.IRInstrKind,
	binding memoryRawBorrowBindingV1,
	hasBounds bool,
	pos frontend.Position,
) ir.IRInstr {
	instr := ir.IRInstr{
		Kind:            kind,
		RequirementUses: ir.IRRequirementUsesMemoryV1,
		Pos:             pos,
	}
	if hasBounds {
		instr.MemoryRawBaseLocal = binding.BaseLocal
		instr.MemoryRawUsableLocal = binding.UsableLocal
		instr.HasMemoryRawBounds = true
	}
	return instr
}

func (l *lowerer) lowerPtrAddValueCall(e *frontend.CallExpr) (int, bool, error) {
	if e.Name != "core.ptr_add" {
		return 0, false, nil
	}
	if len(e.Args) != 3 {
		return 0, true, fmt.Errorf(
			"%s: ptr_add expects 3 arguments",
			frontend.FormatPos(e.At),
		)
	}
	if binding, ok, err := l.lowerMemorySlicePointerBorrowV1(e.Args[0], e.At); err != nil {
		return 0, true, err
	} else if ok {
		offsetSlots, err := l.lowerExpr(e.Args[1])
		if err != nil {
			return 0, true, err
		}
		if offsetSlots != 1 {
			return 0, true, fmt.Errorf(
				"%s: ptr_add expects a 1-slot offset",
				frontend.FormatPos(e.Args[1].Pos()),
			)
		}
		memSlots, err := l.lowerExpr(e.Args[2])
		if err != nil {
			return 0, true, err
		}
		if memSlots != 1 {
			return 0, true, fmt.Errorf(
				"%s: ptr_add expects a 1-slot memory capability",
				frontend.FormatPos(e.Args[2].Pos()),
			)
		}
		l.emit(memoryRawAccessInstrV1(ir.IRPtrAdd, binding, true, e.At))
		l.callResultMemoryRawBorrows[e] = binding
		return 1, true, nil
	}
	alias, ok := l.rawPtrOffsetAliasFromExpr(e)
	if ok {
		l.lowerRawOffsetAlias(alias, e.At)
		memSlots, err := l.lowerExpr(e.Args[2])
		if err != nil {
			return 0, true, err
		}
		if memSlots != 1 {
			return 0, true, fmt.Errorf(
				"%s: ptr_add expects a 1-slot memory capability",
				frontend.FormatPos(e.Args[2].Pos()),
			)
		}
		binding, hasMemoryRawBounds := l.memoryRawBorrowForExpr(e.Args[0])
		l.emit(memoryRawAccessInstrV1(ir.IRPtrAdd, binding, hasMemoryRawBounds, e.At))
		if hasMemoryRawBounds {
			l.callResultMemoryRawBorrows[e] = binding
		}
		return 1, true, nil
	}
	binding, hasMemoryRawBounds := l.memoryRawBorrowForExpr(e.Args[0])
	if !hasMemoryRawBounds {
		return 0, false, nil
	}
	baseSlots, err := l.lowerExpr(e.Args[0])
	if err != nil {
		return 0, true, err
	}
	if baseSlots != 1 {
		return 0, true, fmt.Errorf(
			"%s: ptr_add expects a 1-slot base pointer",
			frontend.FormatPos(e.Args[0].Pos()),
		)
	}
	offsetSlots, err := l.lowerExpr(e.Args[1])
	if err != nil {
		return 0, true, err
	}
	if offsetSlots != 1 {
		return 0, true, fmt.Errorf(
			"%s: ptr_add expects a 1-slot offset",
			frontend.FormatPos(e.Args[1].Pos()),
		)
	}
	memSlots, err := l.lowerExpr(e.Args[2])
	if err != nil {
		return 0, true, err
	}
	if memSlots != 1 {
		return 0, true, fmt.Errorf(
			"%s: ptr_add expects a 1-slot memory capability",
			frontend.FormatPos(e.Args[2].Pos()),
		)
	}
	l.emit(memoryRawAccessInstrV1(ir.IRPtrAdd, binding, true, e.At))
	l.callResultMemoryRawBorrows[e] = binding
	return 1, true, nil
}
