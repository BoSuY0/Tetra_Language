package x64core

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/machine"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/ssair"
)

func emitRegisterConstant(e *x64.Emitter, reg byte, value uint64) {
	if value > uint64(^uint32(0)) {
		e.Emit(0x48|reg>>3, 0xb8|reg&7)
		e.Buf = binary.LittleEndian.AppendUint64(e.Buf, value)
		return
	}
	if reg >= 8 {
		e.Emit(0x41)
	}
	e.Emit(0xb8|reg&7, byte(value), byte(value>>8), byte(value>>16), byte(value>>24))
}

func emitRegPrefix(e *x64.Emitter, reg, rm byte, wide bool) {
	rex := byte(0x40) | (reg>>3)<<2 | rm>>3
	if wide {
		rex |= 8
	}
	if rex != 0x40 {
		e.Emit(rex)
	}
}

func emitImmInstruction(e *x64.Emitter, short, long, ext, rm byte, immediate int32) {
	modrm := 0xc0 | ext<<3 | rm&7
	if immediate >= -128 && immediate <= 127 {
		e.Emit(short, modrm, byte(immediate))
	} else {
		e.Emit(long, modrm, byte(immediate), byte(immediate>>8), byte(immediate>>16), byte(immediate>>24))
	}
}

func emitALUImmediate(e *x64.Emitter, ext, dst byte, wide bool, immediate int32) {
	emitRegPrefix(e, 0, dst, wide)
	emitImmInstruction(e, 0x83, 0x81, ext, dst, immediate)
}

func emitSetRegister(e *x64.Emitter, dst, condition byte) {
	if dst >= 8 || dst&7 >= 4 {
		e.Emit(0x40 | dst>>3)
	}
	e.Emit(0x0f, condition, 0xc0|dst&7)
	if dst >= 4 && dst < 8 {
		e.Emit(0x40)
	} else {
		emitRegPrefix(e, dst, dst, false)
	}
	e.Emit(0x0f, 0xb6, 0xc0|(dst&7)<<3|dst&7)
}

func (f *nativeFrame) emitRegisterCast(
	use, def ssair.NativeValue, from, to scalar.Kind,
) bool {
	if !from.Integer() || !to.Integer() {
		return false
	}
	src, dst := f.getGPR(use, nativeRAX), f.gprHome(def)
	bits := min(from.Bits(), to.Bits())
	signed := to.Signed()
	if to.Bits() > from.Bits() {
		signed = from.Signed()
	}
	switch {
	case bits == 64:
		emitNativeMove(f.e, dst, src)
	case bits == 32 && signed && to.Bits() == 64:
		emitRegPrefix(f.e, dst, src, true)
		f.e.Emit(0x63, 0xc0|(dst&7)<<3|src&7) // movsxd
	case bits == 32:
		emitRegPrefix(f.e, dst, src, false)
		f.e.Emit(0x8b, 0xc0|(dst&7)<<3|src&7) // mov r32, r32
	default:
		var opcode byte
		if bits == 8 {
			opcode = 0xb6 // movzx from byte
		} else {
			opcode = 0xb7 // movzx from word
		}
		if signed {
			opcode |= 8 // movsx
		}
		if src >= 4 && src < 8 && dst < 8 && to.Bits() < 64 && bits == 8 {
			f.e.Emit(0x40)
		} else {
			emitRegPrefix(f.e, dst, src, signed && to.Bits() == 64)
		}
		f.e.Emit(0x0f, opcode, 0xc0|(dst&7)<<3|src&7)
		if bits < to.Bits() && to.Bits() == 16 && signed && !to.Signed() {
			emitRegPrefix(f.e, dst, dst, false)
			f.e.Emit(0x0f, 0xb7, 0xc0|(dst&7)<<3|dst&7)
		}
	}
	f.write(def, dst)
	return true
}

func (f *nativeFrame) getGPR(v ssair.NativeValue, scratch byte) byte {
	if reg := f.gprHome(v); reg != nativeRAX {
		return reg
	}
	f.read(v, scratch)
	return scratch
}

func (f *nativeFrame) emitCompare(left, right ssair.NativeValue, wide bool) {
	lhs := f.getGPR(left, nativeRAX)
	if bits, ok := f.a.Immediates[right]; ok && (!wide || uint64(int64(int32(bits))) == bits) {
		emitALUImmediate(f.e, 7, lhs, wide, int32(bits))
	} else {
		rhs := f.getGPR(right, nativeRCX)
		emitRegisterCompare(f.e, lhs, rhs, wide)
	}
}

// A single-use integer comparison can leave its result in flags for its
// branch. Keep the value materialized if any instruction or edge needs it.
func (f *nativeFrame) branchComparison(
	op, branch *machine.NativeInstruction,
) (ir.ScalarInstructionInfo, bool) {
	if len(f.useCount) == 0 || branch.Fallthrough || branch.Encoding.Kind != ir.IRJmpIfZero ||
		len(branch.Uses) != 1 || len(op.Defs) != 1 || len(op.Uses) != 2 ||
		op.Defs[0] != branch.Uses[0] || f.useCount[op.Defs[0]] != 1 {
		return ir.ScalarInstructionInfo{}, false
	}
	sc, ok := ir.LegacyIntegerOperation(op.Encoding.Kind)
	if op.Encoding.Kind == ir.IRScalar {
		var err error
		sc, err = ir.DecodeScalar(op.Encoding)
		ok = err == nil
	}
	return sc, ok && sc.Kind.Integer() && sc.Op.Comparison()
}

func nativeUseCounts(body *machine.NativeFunction) []uint8 {
	out := make([]uint8, len(body.Types))
	add := func(v ssair.NativeValue) {
		if out[v] < 2 {
			out[v]++
		}
	}
	for _, op := range body.Ops {
		for _, v := range op.Uses {
			add(v)
		}
	}
	for _, block := range body.Blocks {
		for _, edge := range block.Edges {
			for _, v := range edge.Args {
				add(v)
			}
		}
	}
	return out
}

// A local in a saved register can supply the uses of a same-block load
// directly until the generator writes that local again.
func (f *nativeFrame) bindLocalAliases(body *machine.NativeFunction) {
	if len(f.a.LocalHomes) == 0 {
		return
	}
	last := make([]int, len(body.Types))
	for i, op := range body.Ops {
		for _, v := range op.Uses {
			last[v] = i + 1
		}
	}
	for _, b := range body.Blocks {
		for _, edge := range b.Edges {
			for _, v := range edge.Args {
				last[v] = max(last[v], b.End+1)
			}
		}
	}
	f.localAliases = make(map[ssair.NativeValue]byte)
	written := make(map[int]int, len(f.a.LocalHomes))
	for _, b := range body.Blocks {
		clear(written)
		for i := b.End - 1; i >= b.Start; i-- {
			op := &body.Ops[i]
			switch op.Encoding.Kind {
			case ir.IRStoreLocal:
				if f.a.LocalHomes[op.Encoding.Local] != "" {
					written[op.Encoding.Local] = i + 1
				}
			case ir.IRLoadLocal:
				slot, v := op.Encoding.Local, op.Defs[0]
				if reg := f.a.LocalHomes[slot]; reg != "" && last[v] > i+1 && last[v] <= b.End &&
					(written[slot] == 0 || last[v] <= written[slot]) {
					f.localAliases[v] = nativeRegCode(reg)
				}
			}
		}
	}
}

func (f *nativeFrame) foldArithmeticStore(op, store *machine.NativeInstruction) bool {
	if len(f.useCount) == 0 || store.Encoding.Kind != ir.IRStoreLocal ||
		len(op.Defs) != 1 || op.Defs[0] != store.Uses[0] || f.useCount[op.Defs[0]] != 1 {
		return false
	}
	reg := f.a.LocalHomes[store.Encoding.Local]
	if reg == "" {
		return false
	}
	sc, ok := ir.LegacyIntegerOperation(op.Encoding.Kind)
	if op.Encoding.Kind == ir.IRScalar {
		var err error
		sc, err = ir.DecodeScalar(op.Encoding)
		ok = err == nil
	}
	return ok && f.emitRegisterArithmetic(op, sc, nativeRegCode(reg))
}
