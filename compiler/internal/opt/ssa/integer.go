package ssa

import (
	"math/bits"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
)

func literal(instr *ir.IRInstr) (uint64, bool) {
	switch instr.Kind {
	case ir.IRConstI32:
		return uint64(uint32(instr.Imm)), true
	case ir.IRConstI64:
		return instr.Imm64, true
	case ir.IRConstU32:
		return uint64(uint32(instr.Imm64)), true
	default:
		return 0, false
	}
}

func scalarOperation(instr *ir.IRInstr) (ir.ScalarInstructionInfo, bool) {
	if instr.Kind == ir.IRScalar {
		sc, err := ir.DecodeScalar(instr)
		return sc, err == nil
	}
	return ir.LegacyIntegerOperation(instr.Kind)
}

func evaluateInteger(instr *ir.IRInstr, first, second uint64) (uint64, bool) {
	if value, ok := literal(instr); ok {
		return value, true
	}
	switch instr.Kind {
	case ir.IRTestBitI64:
		if instr.Imm >= 0 && instr.Imm < 64 {
			return first >> instr.Imm & 1, true
		}
		return 0, false
	case ir.IRI64FromI32:
		return uint64(int64(int32(first))), true
	case ir.IRI64FromU32:
		return uint64(uint32(first)), true
	}
	sc, ok := scalarOperation(instr)
	if !ok || !sc.Kind.Integer() {
		return 0, false
	}
	width := sc.Kind.Bits()
	a, b := truncate(first, width), truncate(second, width)
	sa, sb := signed(a, width), signed(b, width)
	var n uint64
	switch sc.Op {
	case ir.ScalarAdd:
		n = a + b
	case ir.ScalarSub:
		n = a - b
	case ir.ScalarMul:
		n = a * b
	case ir.ScalarDiv, ir.ScalarRem:
		if b == 0 {
			return 0, false // Keep the trap in the executable program.
		}
		switch {
		case sc.Kind.Signed() && sc.Op == ir.ScalarDiv:
			n = uint64(sa / sb)
		case sc.Kind.Signed():
			n = uint64(sa % sb)
		case sc.Op == ir.ScalarDiv:
			n = a / b
		default:
			n = a % b
		}
	case ir.ScalarAnd:
		n = a & b
	case ir.ScalarOr:
		n = a | b
	case ir.ScalarXor:
		n = a ^ b
	case ir.ScalarNeg:
		n = -a
	case ir.ScalarNot:
		n = ^a
	case ir.ScalarShl, ir.ScalarShr, ir.ScalarRotl, ir.ScalarRotr:
		distance := int(second & uint64(width-1))
		switch sc.Op {
		case ir.ScalarShl:
			n = a << distance
		case ir.ScalarShr:
			if sc.Kind.Signed() {
				n = uint64(sa >> distance)
			} else {
				n = a >> distance
			}
		case ir.ScalarRotl:
			n = a<<distance | a>>(width-distance)
		case ir.ScalarRotr:
			n = a>>distance | a<<(width-distance)
		}
	case ir.ScalarClz:
		n = uint64(bits.LeadingZeros64(a) - (64 - width))
	case ir.ScalarCtz:
		n = uint64(min(bits.TrailingZeros64(a), width))
	case ir.ScalarPopcnt:
		n = uint64(bits.OnesCount64(a))
	case ir.ScalarBswap:
		n = bits.ReverseBytes64(a) >> (64 - width)
	case ir.ScalarCast:
		if !sc.Other.Integer() {
			return 0, false
		}
		if sc.Kind.Signed() {
			a = uint64(sa)
		}
		return integerSlot(a, sc.Other), true
	default:
		if !sc.Op.Comparison() {
			return 0, false
		}
		less := a < b
		if sc.Kind.Signed() {
			less = sa < sb
		}
		equal := a == b
		var result bool
		switch sc.Op {
		case ir.ScalarEq:
			result = equal
		case ir.ScalarNe:
			result = !equal
		case ir.ScalarLt:
			result = less
		case ir.ScalarLe:
			result = less || equal
		case ir.ScalarGt:
			result = !less && !equal
		case ir.ScalarGe:
			result = !less
		}
		if result {
			return 1, true
		}
		return 0, true
	}
	return integerSlot(n, sc.Kind), true
}

func truncate(n uint64, width int) uint64 {
	return n & (^uint64(0) >> (64 - width))
}

func signed(n uint64, width int) int64 {
	return int64(n<<(64-width)) >> (64 - width)
}

func integerSlot(n uint64, kind scalar.Kind) uint64 {
	width := kind.Bits()
	n = truncate(n, width)
	if kind.Signed() && width < 32 {
		n = uint64(uint32(signed(n, width)))
	}
	return n
}
