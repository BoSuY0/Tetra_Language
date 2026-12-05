package wasmscalar

import (
	"bytes"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
)

// Integer carriers keep each source value in one slot at control-flow joins
// and calls. Floats are reinterpreted only at an arithmetic or cast site.
func emitScalar(body *bytes.Buffer, s ir.ScalarInstructionInfo, trap uint32, temps Temps) error {
	if s.Op == ir.ScalarCast {
		emitScalarCast(body, s.Kind, s.Other, temps)
		return nil
	}
	if s.Kind.Float() {
		emitFloatOperation(body, s, temps)
		return nil
	}
	return emitIntegerOperation(body, s, trap, temps)
}

func unpackFloat(body *bytes.Buffer, kind scalar.Kind) {
	if kind == scalar.F32 {
		body.WriteByte(0xbe) // f32.reinterpret_i32
	} else {
		body.WriteByte(0xbf) // f64.reinterpret_i64
	}
}

func packFloat(body *bytes.Buffer, kind scalar.Kind) {
	if kind == scalar.F32 {
		body.WriteByte(0xbc) // i32.reinterpret_f32
	} else {
		body.WriteByte(0xbd) // i64.reinterpret_f64
	}
}

func emitFloatOperation(body *bytes.Buffer, s ir.ScalarInstructionInfo, temps Temps) {
	wide := s.Kind == scalar.F64
	if s.Operands == 2 {
		rhs := temps.I32B
		if wide {
			rhs = temps.I64B
		}
		localSet(body, rhs)
		unpackFloat(body, s.Kind)
		localGet(body, rhs)
	}
	unpackFloat(body, s.Kind)
	if s.Op.Comparison() {
		opcode := [...]byte{
			ir.ScalarEq: 0x5b, ir.ScalarNe: 0x5c, ir.ScalarLt: 0x5d,
			ir.ScalarLe: 0x5f, ir.ScalarGt: 0x5e, ir.ScalarGe: 0x60,
		}
		op := opcode[s.Op]
		if wide {
			op += 6
		}
		body.WriteByte(op)
		return
	}
	opcode := [...]byte{
		ir.ScalarNeg: 0x8c,
		ir.ScalarAdd: 0x92, ir.ScalarSub: 0x93, ir.ScalarMul: 0x94, ir.ScalarDiv: 0x95,
	}
	op := opcode[s.Op]
	if wide {
		op += 0x0e
	}
	body.WriteByte(op)
	packFloat(body, s.Kind)
}

func emitIntegerOperation(
	body *bytes.Buffer, s ir.ScalarInstructionInfo, trap uint32, temps Temps,
) error {
	kind, op := s.Kind, s.Op
	wide := kind.Bits() == 64
	switch {
	case op.Comparison():
		emitIntComparison(body, op, wide, kind.Signed())
		return nil
	case op == ir.ScalarDiv || op == ir.ScalarRem:
		if err := emitIntegerDivRem(body, kind, op == ir.ScalarRem, trap, temps); err != nil {
			return err
		}
	case op.Shift():
		emitIntegerShift(body, s, temps)
	case op == ir.ScalarNot:
		writeIntegerConst(body, wide, -1)
		emitIntOpcode(body, wide, 0x73, 0x85) // xor
	case op == ir.ScalarNeg:
		// 0 - operand, with one value already on the stack. The equivalent
		// two's complement sequence does not need a temporary.
		writeIntegerConst(body, wide, -1)
		emitIntOpcode(body, wide, 0x73, 0x85) // xor
		writeIntegerConst(body, wide, 1)
		emitIntOpcode(body, wide, 0x6a, 0x7c) // add
	case op == ir.ScalarClz || op == ir.ScalarCtz || op == ir.ScalarPopcnt:
		emitIntegerBitCount(body, kind, op)
	case op == ir.ScalarBswap:
		emitByteSwap(body, kind, temps)
	default:
		opcode := [...][2]byte{
			ir.ScalarAdd: {0x6a, 0x7c}, ir.ScalarSub: {0x6b, 0x7d}, ir.ScalarMul: {0x6c, 0x7e},
			ir.ScalarAnd: {0x71, 0x83}, ir.ScalarOr: {0x72, 0x84}, ir.ScalarXor: {0x73, 0x85},
		}
		emitIntOpcode(body, wide, opcode[op][0], opcode[op][1])
	}
	normalizeInteger(body, kind)
	return nil
}

func emitIntComparison(body *bytes.Buffer, op ir.ScalarOp, wide, signed bool) {
	signedOp := [...]byte{
		ir.ScalarEq: 0x46, ir.ScalarNe: 0x47, ir.ScalarLt: 0x48,
		ir.ScalarLe: 0x4c, ir.ScalarGt: 0x4a, ir.ScalarGe: 0x4e,
	}
	opcode := signedOp[op]
	if wide {
		opcode += 0x0b
	}
	if !signed && op != ir.ScalarEq && op != ir.ScalarNe {
		opcode++
	}
	body.WriteByte(opcode)
}

func emitIntOpcode(body *bytes.Buffer, wide bool, i32, i64 byte) {
	if wide {
		body.WriteByte(i64)
	} else {
		body.WriteByte(i32)
	}
}

func writeIntegerConst(body *bytes.Buffer, wide bool, n int64) {
	if wide {
		WriteI64Const(body, n)
	} else {
		writeI32Const(body, int32(n))
	}
}

func normalizeInteger(body *bytes.Buffer, kind scalar.Kind) {
	switch kind {
	case scalar.I8:
		body.WriteByte(0xc0) // i32.extend8_s
	case scalar.I16:
		body.WriteByte(0xc1) // i32.extend16_s
	case scalar.U8, scalar.U16:
		writeI32Const(body, int32(kind.MaxInteger()))
		body.WriteByte(0x71)
	}
}

func emitIntegerDivRem(
	body *bytes.Buffer, kind scalar.Kind, remainder bool, trap uint32, temps Temps,
) error {
	if kind.Bits() != 64 {
		if kind.Signed() {
			return emitSignedI32DivRem(body, remainder, trap, temps)
		}
		return emitUnsignedI32DivRem(body, remainder, trap, temps)
	}
	if kind.Signed() {
		return emitSignedI64DivRem(body, remainder, trap, temps)
	}
	localSet(body, temps.I64B)
	localSet(body, temps.I64A)
	if err := emitZeroGuard(body, temps.I64B, true, trap); err != nil {
		return err
	}
	localGet(body, temps.I64A)
	localGet(body, temps.I64B)
	if remainder {
		body.WriteByte(0x82) // i64.rem_u
	} else {
		body.WriteByte(0x80) // i64.div_u
	}
	return nil
}

func emitIntegerShift(body *bytes.Buffer, s ir.ScalarInstructionInfo, temps Temps) {
	width := s.Kind.Bits()
	wide := width == 64
	emitWidthConversion(body, s.Other, wide)
	if width < 32 {
		writeI32Const(body, int32(width-1))
		body.WriteByte(0x71)
		if s.Op == ir.ScalarRotl || s.Op == ir.ScalarRotr {
			emitNarrowRotate(body, width, s.Op == ir.ScalarRotl, temps)
			return
		}
	}
	opcode := byte(0x74) // i32.shl
	switch s.Op {
	case ir.ScalarShr:
		opcode = 0x76 // i32.shr_u
		if s.Kind.Signed() {
			opcode = 0x75
		}
	case ir.ScalarRotl:
		opcode = 0x77
	case ir.ScalarRotr:
		opcode = 0x78
	}
	if wide {
		opcode += 0x12
	}
	body.WriteByte(opcode)
}

func emitNarrowRotate(body *bytes.Buffer, width int, left bool, temps Temps) {
	localSet(body, temps.I32B)
	writeI32Const(body, (1<<width)-1)
	body.WriteByte(0x71) // and: unsigned source bits
	localSet(body, temps.I32A)
	direct, inverse := byte(0x74), byte(0x76)
	if !left {
		direct, inverse = inverse, direct
	}
	localGet(body, temps.I32A)
	localGet(body, temps.I32B)
	body.WriteByte(direct)
	localGet(body, temps.I32A)
	writeI32Const(body, 0)
	localGet(body, temps.I32B)
	body.WriteByte(0x6b) // sub
	writeI32Const(body, int32(width-1))
	body.WriteByte(0x71) // and: inverse count modulo width
	body.WriteByte(inverse)
	body.WriteByte(0x72) // or
}

func emitIntegerBitCount(body *bytes.Buffer, kind scalar.Kind, op ir.ScalarOp) {
	width := kind.Bits()
	wide := width == 64
	if width < 32 {
		writeI32Const(body, (1<<width)-1)
		body.WriteByte(0x71)
		if op == ir.ScalarCtz {
			writeI32Const(body, 1<<width)
			body.WriteByte(0x72) // A set bit just past the word defines ctz(0).
		}
	}
	opcode := byte(0x67 + op - ir.ScalarClz)
	if wide {
		opcode += 0x12
	}
	body.WriteByte(opcode)
	if op == ir.ScalarClz && width < 32 {
		writeI32Const(body, int32(32-width))
		body.WriteByte(0x6b)
	}
}

func emitByteSwap(body *bytes.Buffer, kind scalar.Kind, temps Temps) {
	wide := kind.Bits() == 64
	source := temps.I32A
	if wide {
		source = temps.I64A
	}
	localSet(body, source)
	for i := 0; i < kind.Bits(); i += 8 {
		localGet(body, source)
		if i != 0 {
			writeIntegerConst(body, wide, int64(i))
			emitIntOpcode(body, wide, 0x76, 0x88) // shr_u
		}
		writeIntegerConst(body, wide, 0xff)
		emitIntOpcode(body, wide, 0x71, 0x83) // and
		if shift := kind.Bits() - 8 - i; shift != 0 {
			writeIntegerConst(body, wide, int64(shift))
			emitIntOpcode(body, wide, 0x74, 0x86) // shl
		}
		if i != 0 {
			emitIntOpcode(body, wide, 0x72, 0x84) // or
		}
	}
}

func emitWidthConversion(body *bytes.Buffer, from scalar.Kind, wide bool) {
	if from.Bits() == 64 && !wide {
		body.WriteByte(0xa7) // i32.wrap_i64
	}
	if from.Bits() != 64 && wide {
		if from.Signed() {
			body.WriteByte(0xac)
		} else {
			body.WriteByte(0xad)
		}
	}
}

func emitScalarCast(body *bytes.Buffer, from, to scalar.Kind, temps Temps) {
	wide := to.Bits() == 64
	switch {
	case from.Float() && to.Float():
		unpackFloat(body, from)
		if from != to {
			emitIntOpcode(body, wide, 0xb6, 0xbb) // demote or promote
		}
		packFloat(body, to)
	case from.Float():
		unpackFloat(body, from)
		opcode := byte(0) // i32.trunc_sat_f32_s
		if wide {
			opcode += 4
		}
		if from == scalar.F64 {
			opcode += 2
		}
		if !to.Signed() {
			opcode++
		}
		body.Write([]byte{0xfc, opcode})
		if to.Bits() < 32 {
			emitNarrowFloatCastClamp(body, to, temps.I32A)
		}
	case to.Float():
		opcode := byte(0xb2) // f32.convert_i32_s
		if wide {
			opcode += 5
		}
		if from.Bits() == 64 {
			opcode += 2
		}
		if !from.Signed() {
			opcode++
		}
		body.WriteByte(opcode)
		packFloat(body, to)
	case to == scalar.Char:
		emitIntegerToChar(body, from, temps)
	default:
		emitWidthConversion(body, from, wide)
		normalizeInteger(body, to)
	}
}

func emitNarrowFloatCastClamp(body *bytes.Buffer, to scalar.Kind, temp uint32) {
	localSet(body, temp)
	if to.Signed() {
		minimum := int32(-to.MinSignedMagnitude())
		localGet(body, temp)
		writeI32Const(body, minimum)
		emitIntComparison(body, ir.ScalarLt, false, true)
		body.Write([]byte{0x04, I32ValueType}) // if (result i32)
		writeI32Const(body, minimum)
		body.WriteByte(0x05)
	}
	maximum := int32(to.MaxInteger())
	localGet(body, temp)
	writeI32Const(body, maximum)
	emitIntComparison(body, ir.ScalarGt, false, to.Signed())
	body.Write([]byte{0x04, I32ValueType})
	writeI32Const(body, maximum)
	body.WriteByte(0x05)
	localGet(body, temp)
	body.WriteByte(0x0b)
	if to.Signed() {
		body.WriteByte(0x0b)
	}
}

func emitIntegerToChar(body *bytes.Buffer, from scalar.Kind, temps Temps) {
	wide := from.Bits() == 64
	temp := temps.I32A
	if wide {
		temp = temps.I64A
	}
	localSet(body, temp)
	localGet(body, temp)
	writeIntegerConst(body, wide, 0x10ffff)
	emitIntComparison(body, ir.ScalarGt, wide, false)
	localGet(body, temp)
	writeIntegerConst(body, wide, 0xd800)
	emitIntOpcode(body, wide, 0x6b, 0x7d) // sub
	writeIntegerConst(body, wide, 0x7ff)
	emitIntComparison(body, ir.ScalarLe, wide, false)
	body.Write([]byte{0x72, 0x04, I32ValueType}) // i32.or; if (result i32)
	writeI32Const(body, 0xfffd)
	body.WriteByte(0x05)
	localGet(body, temp)
	emitWidthConversion(body, from, false)
	body.WriteByte(0x0b)
}
