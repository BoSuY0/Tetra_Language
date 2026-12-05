package x64core

import (
	"math"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
)

// Scalars travel in integer stack slots. XMM registers are scratch registers
// for IEEE-754 instructions, independent of the target's internal call ABI.
func emitScalar(e *x64.Emitter, s ir.ScalarInstructionInfo, trap emitScalarTrapV1Func) error {
	if s.Operands == 2 {
		e.PopRcx()
	}
	e.PopRax()
	switch {
	case s.Op == ir.ScalarCast:
		if err := emitScalarCast(e, s.Kind, s.Other); err != nil {
			return err
		}
	case s.Kind.Float():
		emitFloatOperation(e, s)
	default:
		if err := emitIntegerOperation(e, s, trap); err != nil {
			return err
		}
	}
	e.PushRax()
	return nil
}

func emitIntegerOperation(
	e *x64.Emitter, s ir.ScalarInstructionInfo, trap emitScalarTrapV1Func,
) error {
	kind, op := s.Kind, s.Op
	wide := kind.Bits() == 64
	switch op {
	case ir.ScalarAdd, ir.ScalarSub, ir.ScalarMul,
		ir.ScalarAnd, ir.ScalarOr, ir.ScalarXor, ir.ScalarNeg, ir.ScalarNot:
		opcode := [...][]byte{
			ir.ScalarAdd: {0x01, 0xc8}, ir.ScalarSub: {0x29, 0xc8}, ir.ScalarMul: {0x0f, 0xaf, 0xc1},
			ir.ScalarAnd: {0x21, 0xc8}, ir.ScalarOr: {0x09, 0xc8}, ir.ScalarXor: {0x31, 0xc8},
			ir.ScalarNeg: {0xf7, 0xd8}, ir.ScalarNot: {0xf7, 0xd0},
		}
		emitOperandWidth(e, wide, opcode[op]...)
	case ir.ScalarDiv, ir.ScalarRem:
		var err error
		remainder := op == ir.ScalarRem
		switch {
		case kind.Signed() && wide:
			err = emitScalarDivRemI64V1(e, trap, remainder)
		case kind.Signed():
			err = emitScalarDivRemI32V1(e, trap, remainder)
		case wide:
			e.TestRcxRcx()
			nonzero := e.JnzRel32()
			if err := trap(); err != nil {
				return err
			}
			if err := patchScalarRel32(e, nonzero, len(e.Buf)); err != nil {
				return err
			}
			e.XorEdxEdx()
			e.DivRcx()
		default:
			err = emitScalarDivRemU32V1(e, trap)
		}
		if err != nil {
			return err
		}
		if remainder {
			e.MovRaxRdx()
		}
	case ir.ScalarShl, ir.ScalarShr, ir.ScalarRotl, ir.ScalarRotr:
		emitShiftOrRotate(e, kind, op)
	case ir.ScalarClz, ir.ScalarCtz:
		return emitCountZeroes(e, kind, op == ir.ScalarClz)
	case ir.ScalarPopcnt:
		return emitPopulationCount(e, kind)
	case ir.ScalarBswap:
		if kind.Bits() == 16 {
			e.Emit(0x66, 0xc1, 0xc0, 8) // rol ax, 8
		} else {
			emitOperandWidth(e, wide, 0x0f, 0xc8) // bswap (r/e)ax
		}
	default: // Integer, unsigned or character comparison.
		emitOperandWidth(e, wide, 0x39, 0xc8) // cmp (r/e)ax, (r/e)cx
		emitScalarSet(e, op, kind.Signed())
		e.Emit(0x0f, 0xb6, 0xc0) // movzx eax, al
		return nil
	}
	normalizeInt(e, kind, kind.Signed())
	return nil
}

func emitOperandWidth(e *x64.Emitter, wide bool, opcode ...byte) {
	if wide {
		e.Emit(0x48) // REX.W
	}
	e.Emit(opcode...)
}

func normalizeInt(e *x64.Emitter, kind scalar.Kind, signed bool) {
	switch kind.Bits() {
	case 8:
		if signed {
			e.Emit(0x0f, 0xbe, 0xc0) // movsx eax, al
		} else {
			e.Emit(0x0f, 0xb6, 0xc0) // movzx eax, al
		}
	case 16:
		if signed {
			e.Emit(0x0f, 0xbf, 0xc0) // movsx eax, ax
		} else {
			e.Emit(0x0f, 0xb7, 0xc0) // movzx eax, ax
		}
	case 32:
		e.Emit(0x89, 0xc0) // mov eax, eax; clear the upper bits
	}
}

func emitShiftOrRotate(e *x64.Emitter, kind scalar.Kind, op ir.ScalarOp) {
	bits := kind.Bits()
	if bits < 32 {
		e.Emit(0x83, 0xe1, byte(bits-1)) // and ecx, width-1
	}
	switch bits {
	case 8:
		e.Emit(0xd2)
	case 16:
		e.Emit(0x66, 0xd3)
	default:
		emitOperandWidth(e, bits == 64, 0xd3)
	}
	modrm := byte(0xe0) // shl
	switch op {
	case ir.ScalarShr:
		modrm = 0xe8
		if kind.Signed() {
			modrm = 0xf8
		}
	case ir.ScalarRotl:
		modrm = 0xc0
	case ir.ScalarRotr:
		modrm = 0xc8
	}
	e.Emit(modrm)
}

func emitCountZeroes(e *x64.Emitter, kind scalar.Kind, leading bool) error {
	wide := kind.Bits() == 64
	normalizeInt(e, kind, false)
	opcode := byte(0xbc) // bsf
	if leading {
		opcode = 0xbd // bsr
	}
	emitOperandWidth(e, wide, 0x0f, opcode, 0xc0)
	nonzero := e.JnzRel32()
	e.MovEaxImm32(uint32(kind.Bits()))
	done := e.JmpRel32()
	if err := patchScalarRel32(e, nonzero, len(e.Buf)); err != nil {
		return err
	}
	if leading {
		e.MovEcxImm32(uint32(kind.Bits() - 1))
		e.Emit(0x29, 0xc1, 0x89, 0xc8) // sub ecx, eax; mov eax, ecx
	}
	return patchScalarRel32(e, done, len(e.Buf))
}

// Count set bits without requiring the optional x86 POPCNT feature.
func emitPopulationCount(e *x64.Emitter, kind scalar.Kind) error {
	wide := kind.Bits() == 64
	normalizeInt(e, kind, false)
	e.XorEdxEdx()
	loop := len(e.Buf)
	emitOperandWidth(e, wide, 0x85, 0xc0) // test (r/e)ax, (r/e)ax
	done := e.JzRel32()
	emitOperandWidth(e, wide, 0x8d, 0x48, 0xff) // lea (r/e)cx, [rax-1]
	emitOperandWidth(e, wide, 0x21, 0xc8)       // and (r/e)ax, (r/e)cx
	e.Emit(0xff, 0xc2)                          // inc edx
	if err := patchScalarRel32(e, e.JmpRel32(), loop); err != nil {
		return err
	}
	if err := patchScalarRel32(e, done, len(e.Buf)); err != nil {
		return err
	}
	e.MovRaxRdx()
	return nil
}

func emitScalarSet(e *x64.Emitter, op ir.ScalarOp, signed bool) {
	e.Emit(0x0f, scalarCondition(op, signed), 0xc0) // setcc al
}

func scalarCondition(op ir.ScalarOp, signed bool) byte {
	unsignedCode := [...]byte{
		ir.ScalarEq: 0x94, ir.ScalarNe: 0x95, ir.ScalarLt: 0x92,
		ir.ScalarLe: 0x96, ir.ScalarGt: 0x97, ir.ScalarGe: 0x93,
	}
	signedCode := [...]byte{
		ir.ScalarEq: 0x94, ir.ScalarNe: 0x95, ir.ScalarLt: 0x9c,
		ir.ScalarLe: 0x9e, ir.ScalarGt: 0x9f, ir.ScalarGe: 0x9d,
	}
	if signed {
		return signedCode[op]
	}
	return unsignedCode[op]
}

func scalarFloatPrefix(kind scalar.Kind) byte {
	if kind == scalar.F32 {
		return 0xf3
	}
	return 0xf2
}

func scalarToXMM(e *x64.Emitter, kind scalar.Kind, modrm byte) {
	e.Emit(0x66)
	emitOperandWidth(e, kind == scalar.F64, 0x0f, 0x6e, modrm)
}

func scalarFromXMM(e *x64.Emitter, kind scalar.Kind) {
	e.Emit(0x66)
	emitOperandWidth(e, kind == scalar.F64, 0x0f, 0x7e, 0xc0)
}

func emitFloatOperation(e *x64.Emitter, s ir.ScalarInstructionInfo) {
	kind := s.Kind
	if s.Op == ir.ScalarNeg {
		if kind == scalar.F64 {
			e.Emit(0x48, 0x0f, 0xba, 0xf8, 63) // btc rax, 63
		} else {
			e.Emit(0x35, 0, 0, 0, 0x80) // xor eax, sign bit
		}
		return
	}
	scalarToXMM(e, kind, 0xc0) // (r/e)ax -> xmm0
	scalarToXMM(e, kind, 0xc9) // (r/e)cx -> xmm1
	if s.Op.Comparison() {
		if kind == scalar.F64 {
			e.Emit(0x66)
		}
		e.Emit(0x0f, 0x2e, 0xc1) // ucomis{s,d} xmm0, xmm1
		emitScalarSet(e, s.Op, false)
		switch s.Op {
		case ir.ScalarEq, ir.ScalarLt, ir.ScalarLe:
			e.Emit(0x0f, 0x9b, 0xc2, 0x20, 0xd0) // setnp dl; and al, dl
		case ir.ScalarNe:
			e.Emit(0x0f, 0x9a, 0xc2, 0x08, 0xd0) // setp dl; or al, dl
		}
		e.Emit(0x0f, 0xb6, 0xc0) // movzx eax, al
		return
	}
	opcode := [...]byte{ir.ScalarAdd: 0x58, ir.ScalarSub: 0x5c, ir.ScalarMul: 0x59, ir.ScalarDiv: 0x5e}
	e.Emit(scalarFloatPrefix(kind), 0x0f, opcode[s.Op], 0xc1)
	scalarFromXMM(e, kind)
}

func emitScalarCast(e *x64.Emitter, from, to scalar.Kind) error {
	if from == to {
		return nil
	}
	switch {
	case from.Float() && to.Float():
		scalarToXMM(e, from, 0xc0)
		e.Emit(scalarFloatPrefix(from), 0x0f, 0x5a, 0xc0) // cvtss2sd or cvtsd2ss
		scalarFromXMM(e, to)
	case from.Float():
		return emitFloatToInt(e, from, to)
	case to.Float():
		return emitIntToFloat(e, from, to)
	default:
		extendIntToQword(e, from)
		if to == scalar.Char {
			return emitIntToChar(e)
		}
		normalizeInt(e, to, to.Signed())
	}
	return nil
}

func extendIntToQword(e *x64.Emitter, from scalar.Kind) {
	normalizeInt(e, from, from.Signed())
	if from.Bits() < 64 && from.Signed() {
		e.Emit(0x48, 0x63, 0xc0) // movsxd rax, eax
	}
}

func emitIntToChar(e *x64.Emitter) error {
	e.CmpRaxImm32(0x10ffff)
	tooLarge := e.JaRel32()
	e.CmpRaxImm32(0xd800)
	belowSurrogates := e.JbRel32()
	e.CmpRaxImm32(0xdfff)
	aboveSurrogates := e.JaRel32()
	if err := patchScalarRel32(e, tooLarge, len(e.Buf)); err != nil {
		return err
	}
	e.MovEaxImm32(0xfffd)
	if err := patchScalarRel32(e, belowSurrogates, len(e.Buf)); err != nil {
		return err
	}
	return patchScalarRel32(e, aboveSurrogates, len(e.Buf))
}

func emitIntToFloat(e *x64.Emitter, from, to scalar.Kind) error {
	extendIntToQword(e, from)
	convert := func() { e.Emit(scalarFloatPrefix(to), 0x48, 0x0f, 0x2a, 0xc0) } // cvtsi2s{s,d}
	if from != scalar.U64 {
		convert()
		scalarFromXMM(e, to)
		return nil
	}
	e.TestRaxRax()
	high := e.JlRel32()
	convert()
	done := e.JmpRel32()
	if err := patchScalarRel32(e, high, len(e.Buf)); err != nil {
		return err
	}
	// CVTSI handles signed values. Halve the unsigned input, preserving an
	// odd low bit as a sticky bit for correct rounding, then double the float.
	e.MovRcxRax()
	e.Emit(0x83, 0xe1, 1, 0x48, 0xd1, 0xe8, 0x48, 0x09, 0xc8) // and; shr; or
	convert()
	e.Emit(scalarFloatPrefix(to), 0x0f, 0x58, 0xc0)
	if err := patchScalarRel32(e, done, len(e.Buf)); err != nil {
		return err
	}
	scalarFromXMM(e, to)
	return nil
}

func emitFloatToInt(e *x64.Emitter, from, to scalar.Kind) error {
	scalarToXMM(e, from, 0xc0)
	if from == scalar.F32 {
		e.Emit(0xf3, 0x0f, 0x5a, 0xc0) // cvtss2sd xmm0, xmm0
	}
	e.Emit(0x66, 0x0f, 0x2e, 0xc0) // ucomisd xmm0, xmm0
	nan := scalarBranch(e, 0x8a)   // jp: unordered
	loadBound := func(number float64) {
		e.MovRdxImm64(math.Float64bits(number))
		scalarToXMM(e, scalar.F64, 0xca)
		e.Emit(0x66, 0x0f, 0x2e, 0xc1) // ucomisd xmm0, xmm1
	}
	minimum := -to.MinSignedMagnitude()
	loadBound(-float64(to.MinSignedMagnitude()))
	below := scalarBranch(e, 0x86) // jbe
	upperBits := to.Bits()
	if to.Signed() {
		upperBits--
	}
	loadBound(math.Ldexp(1, upperBits))
	above := e.JaeRel32()
	if to == scalar.U64 {
		loadBound(math.Ldexp(1, 63))
		direct := e.JbRel32()
		e.Emit(0xf2, 0x0f, 0x5c, 0xc1)       // subsd xmm0, xmm1
		e.Emit(0xf2, 0x48, 0x0f, 0x2c, 0xc0) // cvttsd2si rax, xmm0
		e.Emit(0x48, 0x0f, 0xba, 0xe8, 63)   // bts rax, 63
		upperHalf := e.JmpRel32()
		if err := patchScalarRel32(e, direct, len(e.Buf)); err != nil {
			return err
		}
		e.Emit(0xf2, 0x48, 0x0f, 0x2c, 0xc0) // cvttsd2si rax, xmm0
		if err := patchScalarRel32(e, upperHalf, len(e.Buf)); err != nil {
			return err
		}
	} else {
		e.Emit(0xf2, 0x48, 0x0f, 0x2c, 0xc0) // cvttsd2si rax, xmm0
	}
	done := []int{e.JmpRel32()}
	for _, bound := range []struct {
		branch int
		value  uint64
	}{{below, minimum}, {above, to.MaxInteger()}, {nan, 0}} {
		if err := patchScalarRel32(e, bound.branch, len(e.Buf)); err != nil {
			return err
		}
		e.MovRaxImm64(bound.value)
		done = append(done, e.JmpRel32())
	}
	for _, branch := range done {
		if err := patchScalarRel32(e, branch, len(e.Buf)); err != nil {
			return err
		}
	}
	normalizeInt(e, to, to.Signed())
	return nil
}

func scalarBranch(e *x64.Emitter, opcode byte) int {
	e.Emit(0x0f, opcode, 0, 0, 0, 0)
	return len(e.Buf) - 4
}
