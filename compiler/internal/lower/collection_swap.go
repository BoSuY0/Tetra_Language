package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) lowerCollectionOperation(
	call *frontend.CallExpr, kind ir.IRInstrKind,
) (int, error) {
	relocate := call.Name == "core.__collection_relocate_internal"
	transfer := kind == ir.IRCollectionTransfer && !relocate
	count := 3
	if transfer {
		count = 5
	} else if kind == ir.IRCollectionSlotLive {
		count = 2
	}
	if len(call.Args) != count {
		return 0, lowerUnsupportedError(call.At, "invalid operand count for %s", call.Name)
	}
	name, err := l.inferExprType(call.Args[0])
	if err != nil {
		return 0, err
	}
	width, managed := semantics.CollectionRecordWidth(name, l.types)
	if width == 0 || !managed && kind != ir.IRCollectionSwap {
		return 0, lowerUnsupportedError(call.At, "unsupported %s layout for %q", call.Name, name)
	}
	if transfer {
		source, err := l.inferExprType(call.Args[2])
		if err != nil {
			return 0, err
		}
		if source != name {
			return 0, lowerUnsupportedError(call.At, "%s requires matching slices", call.Name)
		}
	}
	header := -1
	loadHeader := func() {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: header, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: header + 1, Pos: call.At})
	}
	for i, arg := range call.Args {
		if relocate && i == 2 {
			loadHeader()
		}
		want, slots := "i32", 1
		if i == 0 || transfer && i == 2 {
			want, slots = name, 2
		}
		actual, err := l.lowerExprAs(arg, want)
		if err != nil {
			return 0, err
		}
		if actual != slots {
			return 0, lowerUnsupportedError(arg.Pos(), "invalid operand slots for %s", call.Name)
		}
		if relocate && i == 0 {
			// Both operands use the same checked header; evaluate it only once.
			header = l.allocScratchSlots(2)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: header + 1, Pos: call.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: header, Pos: call.At})
			loadHeader()
		}
	}
	if relocate {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: call.At})
	}
	if managed {
		if l.canonicalRelease == nil || l.memoryDomainLocal < 0 ||
			l.allocatorAuthorityLocal < 0 {
			return 0, lowerUnsupportedError(call.At, "owned %s needs a memory binding", call.Name)
		}
		instr := ir.IRInstr{
			Kind:                    kind,
			Pos:                     call.At,
			RequiresMemDomain:       true,
			MemoryDomainLocal:       l.memoryDomainLocal,
			AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
			RequirementUses:         ir.IRRequirementUsesMemoryV1,
		}
		applyCollectionLayoutV1(&instr, l.types[name].CollectionElement)
		l.emit(instr)
		if kind == ir.IRCollectionSlotLive {
			return 1, nil
		}
		return 0, nil
	}
	l.lowerScalarCollectionSwap(width, call.At)
	return 0, nil
}

func (l *lowerer) lowerScalarCollectionSwap(width uint32, at frontend.Position) {
	load, store := ir.IRIndexLoadI32, ir.IRIndexStoreI32
	switch width {
	case 1:
		load, store = ir.IRIndexLoadU8, ir.IRIndexStoreU8
	case 2:
		load, store = ir.IRIndexLoadU16, ir.IRIndexStoreU16
	}
	locals := l.allocScratchSlots(6)
	operand := func(kind ir.IRInstrKind, slot int) {
		l.emit(ir.IRInstr{Kind: kind, Local: locals + slot, Pos: at})
	}
	loadIndex := func(side int) {
		operand(ir.IRLoadLocal, 0)
		operand(ir.IRLoadLocal, 1)
		operand(ir.IRLoadLocal, 2+side)
	}
	for i := 3; i >= 0; i-- {
		operand(ir.IRStoreLocal, i)
	}
	// Check both indexes before either store.
	for side := 0; side < 2; side++ {
		loadIndex(side)
		l.emit(ir.IRInstr{Kind: load, Pos: at})
		operand(ir.IRStoreLocal, 4+side)
	}
	for side := 0; side < 2; side++ {
		loadIndex(side)
		operand(ir.IRLoadLocal, 5-side)
		l.emit(ir.IRInstr{Kind: store, Pos: at})
	}
}
