package x64core

import (
	"math/bits"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

// A single LEA can multiply by one plus a supported index scale.
func multipliedIndexScale(coefficient uint64) (byte, bool) {
	scaledPart := coefficient - 1
	if scaledPart < 2 || scaledPart > 8 || bits.OnesCount64(scaledPart) != 1 {
		return 0, false
	}
	return byte(bits.TrailingZeros64(scaledPart)), true
}

func emitRegisterLEA(e *x64.Emitter, dst, base, index, scale byte, wide bool) {
	rex := byte(0x40) | dst>>3<<2 | index>>3<<1 | base>>3
	if wide {
		rex |= 8
	}
	if rex != 0x40 {
		e.Emit(rex)
	}
	mod := byte(0)
	if base&7 == 5 {
		mod = 0x40 // rbp and r13 need an explicit displacement.
	}
	e.Emit(0x8d, mod|(dst&7)<<3|4, scale<<6|(index&7)<<3|base&7)
	if mod != 0 {
		e.Emit(0)
	}
}

// emitDisplacedLEA adds a signed displacement without copying the base first.
func emitDisplacedLEA(e *x64.Emitter, dst, base byte, wide bool, offset int32) {
	emitRegPrefix(e, dst, base, wide)
	mode := byte(0x80)
	if int32(int8(offset)) == offset {
		mode = 0x40
	}
	e.Emit(0x8d, mode|(dst&7)<<3|base&7)
	if base&7 == 4 {
		e.Emit(0x24) // rsp and r12 need a SIB byte even without an index.
	}
	if mode == 0x40 {
		e.Emit(byte(offset))
	} else {
		e.Emit(byte(offset), byte(offset>>8), byte(offset>>16), byte(offset>>24))
	}
}

func (f *nativeFrame) emitDisplacedArithmetic(
	dst byte, left ssair.NativeValue, op ir.ScalarOp, wide bool, imm uint64,
) bool {
	src := f.gprHome(left)
	if src == nativeRAX || src == dst || op != ir.ScalarAdd && op != ir.ScalarSub {
		return false
	}
	signed := int64(int32(imm))
	if op == ir.ScalarSub {
		signed = -signed
	}
	if wide && int64(int32(signed)) != signed {
		return false
	}
	emitDisplacedLEA(f.e, dst, src, wide, int32(signed))
	return true
}
