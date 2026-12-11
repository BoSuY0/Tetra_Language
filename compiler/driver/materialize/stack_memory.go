package materialize

import (
	"math/bits"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
)

type bufferEmitter struct {
	emit    func(ir.IRInstr)
	trap    int
	wasm    bool
	checked bool
}

func (b *bufferEmitter) load(local int) {
	b.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local})
}

func (b *bufferEmitter) constant(n int) {
	b.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(n)})
}

func (b *bufferEmitter) checkedLength(local int, maximum func()) {
	b.load(local)
	maximum()
	b.emit(ir.IRInstr{Kind: ir.IRCmpLeU32})
	b.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: b.trap})
	b.checked = true
}

func (b *bufferEmitter) lower(in tsir.Instr, homes []valueHome) bool {
	if in.Op < tsir.NewBuffer || in.Op > tsir.WindowBuffer {
		return false
	}
	arg := func(i int) valueHome { return homes[in.Args[i]-1] }
	switch in.Op {
	case tsir.NewBuffer:
		stride := in.Buffer.ElementBytes()
		count := arg(0).base
		// Treat negative counts as unsigned overflow. Keep the zero-length
		// owner valid with a byte of backing storage that is never addressed.
		b.checkedLength(count, func() { b.constant(tsir.MaxBufferBytes / stride) })
		b.load(count)
		if stride > 1 {
			b.constant(stride)
			b.emit(ir.IRInstr{Kind: ir.IRMulI32})
		}
		b.constant(1)
		b.emit(ir.IRInstr{Kind: ir.IRAddI32})
		kind := ir.IRAllocBytes
		if b.wasm {
			kind = ir.IRScopedBufferAlloc
		}
		b.emit(ir.IRInstr{Kind: kind})
		b.load(count)
	case tsir.DropBuffer:
		b.load(arg(0).base)
		if b.wasm {
			b.emit(ir.IRInstr{Kind: ir.IRScopedBufferDrop})
		} else {
			b.emit(ir.IRInstr{
				Kind: ir.IRReleaseAllocation, LayoutID: "tsir.buffer",
				OwnershipDomain: ir.IROwnershipDomainHeap, ReleaseKind: ir.IRReleaseKindLinuxMmap,
			})
		}
	case tsir.ReadBuffer, tsir.WriteBuffer, tsir.WindowBuffer:
		span, count := arg(0), arg(1).base
		// Only the verified span supplies authority. A scalar count may
		// restrict an access, but cannot extend the allocation's bounds.
		b.checkedLength(count, func() { b.load(span.bound) })
		b.load(span.base)
		b.load(count)
		b.load(arg(2).base)
		stride := span.kind.ElementBytes()
		load, store := indexKinds(stride)
		switch in.Op {
		case tsir.ReadBuffer:
			b.emit(ir.IRInstr{Kind: load})
		case tsir.WriteBuffer:
			b.load(arg(3).base)
			b.emit(ir.IRInstr{Kind: store})
		case tsir.WindowBuffer:
			b.load(arg(3).base)
			shift := int32(bits.TrailingZeros(uint(stride)))
			b.emit(ir.IRInstr{Kind: ir.IRSliceWindow, Imm: shift})
		}
	}
	return true
}

func indexKinds(stride int) (load, store ir.IRInstrKind) {
	switch stride {
	case 2:
		return ir.IRIndexLoadU16, ir.IRIndexStoreU16
	case 4:
		return ir.IRIndexLoadI32, ir.IRIndexStoreI32
	default:
		return ir.IRIndexLoadU8, ir.IRIndexStoreU8
	}
}
