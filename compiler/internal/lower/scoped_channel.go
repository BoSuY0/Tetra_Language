package lower

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func scopedChannelTypeID(name string) (uint64, uint64) {
	// The closed image has one checked layout per canonical type name.
	digest := sha256.Sum256([]byte("tetra.native.scope-channel.element\x00" + name))
	return binary.LittleEndian.Uint64(digest[:8]), binary.LittleEndian.Uint64(digest[8:16])
}

func (l *lowerer) lowerScopedChannel(e *frontend.CallExpr) (int, error) {
	if l.target != "linux-x64" || !l.explicitMemoryRuntimeV2 || len(e.TypeArgs) != 1 {
		return 0, fmt.Errorf("lower: scoped channel requires Linux x64 Memory runtime v2")
	}
	elem := e.TypeArgs[0].Name
	if e.Name == semantics.ScopedChannelSend || e.Name == semantics.ScopedChannelReceive {
		return l.lowerScopedChannelRecordMove(e, elem)
	}
	low, high := scopedChannelTypeID(elem)
	symbol := runtimeabi.ActorChannelOpenSymbol
	params := 1
	if e.Name == semantics.ScopedChannelOpen {
		if len(e.Args) != 4 {
			return 0, fmt.Errorf("lower: invalid scoped channel registration")
		}
		stride, _ := semantics.CollectionRecordWidth("[]"+elem, l.types)
		if stride == 0 {
			return 0, fmt.Errorf("lower: unsupported scoped channel backing %q", elem)
		}
		// [scope, control slice, data slice, layout identity, stride]. The
		// capability is checked at the source boundary and is not in the record.
		base := l.nativeRuntimeScratch(10)
		at := base
		for ordinal, arg := range e.Args {
			width := 2
			if ordinal == 3 {
				width = 1
				at = base + 9
			}
			slots, err := l.lowerExpr(arg)
			if err != nil {
				return 0, err
			}
			if width != slots {
				return 0, fmt.Errorf("lower: invalid scoped channel registration layout")
			}
			for i := slots - 1; i >= 0; i-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: at + i, Pos: e.At})
			}
			at += slots
		}
		for i, word := range []uint64{low, high, uint64(stride)} {
			l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: word, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 6 + i, Pos: e.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: base, Pos: e.At})
	} else {
		if len(e.Args) != 2 {
			return 0, fmt.Errorf("lower: invalid scoped channel lookup")
		}
		for _, arg := range e.Args {
			slots, err := l.lowerExpr(arg)
			if err != nil {
				return 0, err
			}
			if slots != 1 {
				return 0, fmt.Errorf("lower: invalid scoped channel lookup layout")
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.nativeRuntimeScratch(1), Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: low, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: high, Pos: e.At})
		symbol, params = runtimeabi.ActorChannelControlSymbol, 3
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRCall, Name: symbol, ArgSlots: params, RetSlots: 1, Pos: e.At,
		RequirementUses: ir.IRRequirementUsesMemoryV1,
	})
	if e.Name == semantics.ScopedChannelControl {
		// Expose a borrowed slice. The registry admits exactly this many
		// aligned words; a missing loan returns the empty slice.
		base := l.nativeRuntimeScratch(1)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI64, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpNeI64, Pos: e.At})
		l.emit(ir.IRInstr{
			Kind: ir.IRConstI32, Imm: runtimeabi.ScopedChannelControlWords, Pos: e.At,
		})
		l.emit(ir.IRInstr{Kind: ir.IRMulI32, Pos: e.At})
		return 2, nil
	}
	return 1, nil
}

// A channel send or receive moves one slot between a private staging slice
// and a checked index of the registered slice. The caller holds the channel
// gate for the whole operation. Reuse the ordinary collection transfer so an
// owner record moves intact and its source becomes vacant before return.
func (l *lowerer) lowerScopedChannelRecordMove(e *frontend.CallExpr, elem string) (int, error) {
	name := "[]" + elem
	stride, managed := semantics.CollectionRecordWidth(name, l.types)
	if len(e.Args) != 4 || stride == 0 || l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 {
		return 0, fmt.Errorf("lower: invalid scoped channel record transfer")
	}
	base := l.nativeRuntimeScratch(6)
	load := func(at int) {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + at, Pos: e.At})
	}
	store := func(at int) {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + at, Pos: e.At})
	}
	value := func(n int32) {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: n, Pos: e.At})
	}
	at := 0
	for ordinal, arg := range e.Args {
		want := 1
		if ordinal == 2 {
			want = 2
		}
		count, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if count != want {
			return 0, fmt.Errorf("lower: wrong slot count for scoped channel transfer")
		}
		for i := count - 1; i >= 0; i-- {
			store(at + i)
		}
		at += count
	}
	failed, done := l.newLabel(), l.newLabel()
	load(3)
	value(1)
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: failed, Pos: e.At})
	low, high := scopedChannelTypeID(elem)
	load(0)
	l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: low, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: high, Pos: e.At})
	load(1)
	l.emit(ir.IRInstr{
		Kind: ir.IRCall, Name: runtimeabi.ActorChannelSlotSymbol, ArgSlots: 4, RetSlots: 1,
		RequirementUses: ir.IRRequirementUsesMemoryV1, Pos: e.At,
	})
	store(5)
	load(5)
	l.emit(ir.IRInstr{Kind: ir.IRConstI64, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRCmpNeI64, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: failed, Pos: e.At})
	staging := func() { load(2); value(1); value(0) }
	channel := func() { load(5); value(1); value(0) }
	destination, source := channel, staging
	if e.Name == semantics.ScopedChannelReceive {
		destination, source = source, destination
	}
	destination()
	source()
	if managed {
		value(1)
		instr := ir.IRInstr{
			Kind: ir.IRCollectionTransfer, RequiresMemDomain: true,
			MemoryDomainLocal: l.memoryDomainLocal, AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
			RequirementUses: ir.IRRequirementUsesMemoryV1, Pos: e.At,
		}
		applyCollectionLayoutV1(&instr, l.types[name].CollectionElement)
		l.emit(instr)
	} else {
		read, write := ir.IRIndexLoadI32, ir.IRIndexStoreI32
		switch stride {
		case 1:
			read, write = ir.IRIndexLoadU8, ir.IRIndexStoreU8
		case 2:
			read, write = ir.IRIndexLoadU16, ir.IRIndexStoreU16
		}
		l.emit(ir.IRInstr{Kind: read, Pos: e.At})
		l.emit(ir.IRInstr{Kind: write, Pos: e.At})
		source()
		value(0)
		l.emit(ir.IRInstr{Kind: write, Pos: e.At})
	}
	value(1)
	l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: done, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: failed, Pos: e.At})
	value(0)
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: done, Pos: e.At})
	return 1, nil
}
