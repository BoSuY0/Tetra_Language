package arm64

import (
	"math/bits"

	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
)

func (f *frame) vectorBinary(op *machine.NativeInstruction) error {
	vector, err := ir.DecodeVectorBinary(op.Encoding)
	if err != nil {
		return err
	}
	shift := uint32(bits.TrailingZeros(uint(vector.Kind.Bits() / 8)))
	width := neonLanes(vector)
	stage := vector.Lanes > width
	for start := 0; start < vector.Lanes; start += width {
		size := min(width, vector.Lanes-start)
		for side := range 2 {
			reg := uint32(side)
			f.read(op.Uses[side*vector.Lanes+start], t0)
			// Duplicate a live lane so padding cannot introduce a new FP exception.
			f.p.emit(0x4e000c00 | (1<<shift)<<16 | t0<<5 | reg) // dup
			for lane := 1; lane < size; lane++ {
				imm := uint32(2*lane+1) << shift
				f.read(op.Uses[side*vector.Lanes+start+lane], t0)
				f.p.emit(0x4e001c00 | imm<<16 | t0<<5 | reg) // ins
			}
		}
		f.p.emit(neonVectorBinaryOp(vector, shift) | 1<<16)
		extract := uint32(0x0e003c00) // umov wD
		if vector.Kind.Bits() == 64 {
			extract |= 1 << 30 // umov xD
		}
		for lane := 0; lane < size; lane++ {
			imm := uint32(2*lane+1) << shift
			f.p.emit(extract | imm<<16 | t0)
			f.p.narrow(t0, vector.Kind.Bits(), vector.Kind.Signed())
			if stage {
				f.p.loadStore(false, 8, t0, sp, f.outgoingResults+(start+lane)*8)
			} else {
				f.put(op.Defs[start+lane], t0)
			}
		}
	}
	if stage {
		for lane, value := range op.Defs {
			f.p.loadStore(true, 8, t0, sp, f.outgoingResults+lane*8)
			f.put(value, t0)
		}
	}
	return nil
}

func neonLanes(vector ir.VectorBinaryInfo) int { return 128 / vector.Kind.Bits() }

func neonVectorBinaryOp(vector ir.VectorBinaryInfo, shift uint32) uint32 {
	if vector.Kind.Float() {
		ops := [...]uint32{
			ir.ScalarAdd: 0x4e20d400, ir.ScalarSub: 0x4ea0d400,
			ir.ScalarMul: 0x6e20dc00, ir.ScalarDiv: 0x6e20fc00,
		}
		return ops[vector.Op] | (shift-2)<<22
	}
	switch vector.Op {
	case ir.ScalarAnd:
		return 0x4e201c00
	case ir.ScalarOr:
		return 0x4ea01c00
	case ir.ScalarXor:
		return 0x6e201c00
	}
	ops := [...]uint32{ir.ScalarAdd: 0x4e208400, ir.ScalarSub: 0x6e208400,
		ir.ScalarMul: 0x4e209c00}
	return ops[vector.Op] | shift<<22
}
