package x64core

import (
	"encoding/binary"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/ssair"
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
	if rhs := f.gprHome(right); rhs != nativeRAX {
		if slot, ok := f.compareMemorySlot(left); ok {
			emitNativeRBPWidth(f.e, 0x39, rhs, -int32((slot+1)*8), wide)
			return
		}
	}
	f.compareRegisterToValue(f.getGPR(left, nativeRAX), right, wide)
}

func (f *nativeFrame) compareRegisterToValue(lhs byte, right ssair.NativeValue, wide bool) {
	if bits, ok := f.a.Immediates[right]; ok && (!wide || uint64(int64(int32(bits))) == bits) {
		emitALUImmediate(f.e, 7, lhs, wide, int32(bits))
		return
	}
	if slot, ok := f.compareMemorySlot(right); ok {
		emitNativeRBPWidth(f.e, 0x3b, lhs, -int32((slot+1)*8), wide)
		return
	}
	rhs := f.getGPR(right, nativeRCX)
	emitRegisterCompare(f.e, lhs, rhs, wide)
}

func (f *nativeFrame) compareMemorySlot(value ssair.NativeValue) (int, bool) {
	// Keep the same precedence as read: a saved local wins over its frame
	// copy, and a rematerialized value has no initialized spill slot.
	if !f.fast || f.a.LocalAliases[value] != "" {
		return 0, false
	}
	if slot, ok := f.a.FrameHomes[value]; ok {
		return slot, true
	}
	if _, ok := f.a.Immediates[value]; ok {
		return 0, false
	}
	home := f.a.Homes[value]
	return f.base + home.Spill, home.Register == "" && home.Spill >= 0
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

// Positive i32 divisors cannot raise either x86 signed division exception.
// Use the SSA operand, so a neighboring literal from another path cannot
// suppress a trap.
func nativePositiveDivisors(body *machine.NativeFunction) map[int]bool {
	var candidates map[int]bool // value is true for a remainder
	for i, op := range body.Ops {
		var kind ir.ScalarOp
		switch op.Encoding.Kind {
		case ir.IRDivI32:
			kind = ir.ScalarDiv
		case ir.IRModI32:
			kind = ir.ScalarRem
		case ir.IRScalar:
			if op.Encoding.Imm != int32(ir.ScalarDiv) && op.Encoding.Imm != int32(ir.ScalarRem) {
				continue
			}
			data, err := ir.DecodeScalar(op.Encoding)
			if err == nil && data.Kind == scalar.I32 && data.CanTrap() {
				kind = data.Op
			}
		}
		if kind == 0 {
			continue
		}
		if candidates == nil {
			candidates = make(map[int]bool)
		}
		candidates[i] = kind == ir.ScalarRem
	}
	if len(candidates) == 0 {
		return nil
	}
	literals := make(map[ssair.NativeValue]bool)
	for _, op := range body.Ops {
		if op.Encoding.Kind == ir.IRConstI32 && op.Encoding.Imm > 0 {
			literals[op.Defs[0]] = true
		}
	}
	for i := range candidates {
		if !literals[body.Ops[i].Uses[1]] {
			delete(candidates, i)
		}
	}
	return candidates
}

// A stack-IR bulk copy cannot implement the parallel copies on machine CFG
// edges. Retain the selected scalar loop if a value travels through it.
func nativeBulkKeepsPhi(body *machine.NativeFunction, block, start int) bool {
	end := start + ir.CopyBulkProofLoopInstructionsV1
	for j := block + 1; j < len(body.Blocks) && body.Blocks[j].Start < end; j++ {
		if len(body.Blocks[j].Params) != 0 {
			return false
		}
	}
	return true
}
