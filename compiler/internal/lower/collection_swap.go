package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) lowerCollectionSwap(call *frontend.CallExpr) (int, error) {
	if len(call.Args) != 3 {
		return 0, lowerUnsupportedError(call.At, "collection_swap needs a slice and two indexes")
	}
	name, err := l.inferExprType(call.Args[0])
	if err != nil {
		return 0, err
	}
	width, managed := semantics.CollectionSwapWidth(name, l.types)
	if width == 0 {
		return 0, lowerUnsupportedError(call.At, "unsupported collection_swap layout for %q", name)
	}
	for i, arg := range call.Args {
		want, slots := "i32", 1
		if i == 0 {
			want, slots = name, 2
		}
		actual, err := l.lowerExprAs(arg, want)
		if err != nil {
			return 0, err
		}
		if actual != slots {
			return 0, lowerUnsupportedError(arg.Pos(), "invalid collection_swap operand slots")
		}
	}
	if managed {
		if l.canonicalRelease == nil || l.memoryDomainLocal < 0 ||
			l.allocatorAuthorityLocal < 0 {
			return 0, lowerUnsupportedError(call.At, "owned collection_swap needs a memory binding")
		}
		instr := ir.IRInstr{
			Kind:                    ir.IRCollectionSwap,
			Pos:                     call.At,
			RequiresMemDomain:       true,
			MemoryDomainLocal:       l.memoryDomainLocal,
			AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
			RequirementUses:         ir.IRRequirementUsesMemoryV1,
		}
		applyCollectionLayoutV1(&instr, l.types[name].CollectionElement)
		l.emit(instr)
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
