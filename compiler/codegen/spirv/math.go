package spirv

import (
	"math"

	ir "tetra_language/compiler/ir/renderir"
)

var arithmetic = map[ir.Op][2]uint16{
	ir.Add: {opIAdd, opFAdd},
	ir.Sub: {opISub, opFSub},
	ir.Mul: {opIMul, opFMul},
	ir.Div: {0, opFDiv},
	ir.Neg: {opSNegate, opFNegate},
}

var compare = map[ir.Op][4]uint16{
	ir.Eq: {opIEqual, opIEqual, opFOrdEqual, opLogicalEqual},
	ir.Ne: {opINotEqual, opINotEqual, opFUnordNotEqual, opLogicalNotEqual},
	ir.Lt: {opULessThan, opSLessThan, opFOrdLessThan, 0},
	ir.Le: {opULessEqual, opSLessEqual, opFOrdLessEqual, 0},
	ir.Gt: {opUGreaterThan, opSGreaterThan, opFOrdGreaterThan, 0},
	ir.Ge: {opUGreaterEqual, opSGreaterEqual, opFOrdGreaterEqual, 0},
}

func coreOp(op ir.Op, t ir.Type) uint16 {
	if ops, ok := arithmetic[op]; ok {
		if t.IsFloat() {
			return ops[1]
		}
		return ops[0]
	}
	if ops, ok := compare[op]; ok {
		switch t {
		case ir.I32:
			return ops[1]
		case ir.F32:
			return ops[2]
		case ir.Bool:
			return ops[3]
		default:
			return ops[0]
		}
	}
	switch op {
	case ir.And:
		return opLogicalAnd
	case ir.Or:
		return opLogicalOr
	case ir.Not:
		return opLogicalNot
	case ir.Dot:
		return opDot
	default:
		return 0
	}
}

func extendedOp(op ir.Op, t ir.Type) uint32 {
	switch op {
	case ir.Abs:
		return glslFAbs
	case ir.Sin:
		return glslSin
	case ir.Cos:
		return glslCos
	case ir.Exp:
		return glslExp
	case ir.Pow:
		return glslPow
	case ir.Sqrt:
		return glslSqrt
	case ir.Length:
		return glslLength
	case ir.Norm:
		return glslNormalize
	case ir.Mix:
		return glslFMix
	case ir.Smooth:
		return glslSmoothStep
	case ir.Min:
		return extByType(t, glslFMin, glslUMin, glslSMin)
	case ir.Max:
		return extByType(t, glslFMax, glslUMax, glslSMax)
	case ir.Clamp:
		return extByType(t, glslFClamp, glslUClamp, glslSClamp)
	default:
		return 0
	}
}

func extByType(t ir.Type, floatOp, unsignedOp, signedOp uint32) uint32 {
	switch t.Element() {
	case ir.F32:
		return floatOp
	case ir.I32:
		return signedOp
	default:
		return unsignedOp
	}
}

func (m *emitter) integerDivision(op ir.Op, t ir.Type, a, b uint32) uint32 {
	typ, boolType := m.typ(t), m.booleanType(t)
	zero, one := m.zero(t), m.one(t)
	isZero := m.result(opIEqual, boolType, b, zero)
	needsGuard := isZero
	div, rem := uint16(opUDiv), uint16(opUMod)
	if t == ir.I32 {
		minusOne := m.literal(t, math.MaxUint32)
		min := m.literal(t, 1<<31)
		isMin := m.result(opIEqual, boolType, a, min)
		isMinusOne := m.result(opIEqual, boolType, b, minusOne)
		overflow := m.result(opLogicalAnd, boolType, isMin, isMinusOne)
		needsGuard = m.result(opLogicalOr, boolType, isZero, overflow)
		div, rem = opSDiv, opSRem
	}
	safe := m.result(opSelect, typ, needsGuard, one, b)
	if op == ir.Rem {
		div = rem
	}
	result := m.result(div, typ, a, safe)
	return m.result(opSelect, typ, isZero, zero, result)
}

func (m *emitter) cast(id uint32, from, to ir.Type) uint32 {
	switch {
	case from == to:
		return id
	case to == ir.F32:
		op := uint16(opConvertUToF)
		if from == ir.I32 {
			op = opConvertSToF
		}
		return m.result(op, m.typ(to), id)
	case from == ir.F32:
		// Replace out-of-range inputs before the conversion, including NaN.
		low, high := float32(0), float32(1<<32)
		op := uint16(opConvertFToU)
		if to == ir.I32 {
			low, high = -1<<31, 1<<31
			op = opConvertFToS
		}
		boolType := m.typ(ir.Bool)
		ge := m.result(opFOrdGreaterEqual, boolType, id, m.literal(from, math.Float32bits(low)))
		lt := m.result(opFOrdLessThan, boolType, id, m.literal(from, math.Float32bits(high)))
		inRange := m.result(opLogicalAnd, boolType, ge, lt)
		safe := m.result(opSelect, m.typ(from), inRange, id, m.zero(from))
		return m.result(op, m.typ(to), safe)
	default:
		return m.result(opBitcast, m.typ(to), id)
	}
}
