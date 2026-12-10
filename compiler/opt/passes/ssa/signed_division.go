package ssa

import (
	"math/bits"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/ssair"
)

func signedPowerOfTwoDivisor(sc ir.ScalarInstructionInfo, divisor uint64) bool {
	return sc.Op == ir.ScalarDiv && (sc.Kind == scalar.I32 || sc.Kind == scalar.I64) &&
		bits.OnesCount64(divisor) == 1 && signed(divisor, sc.Kind.Bits()) > 0
}

// Signed division rounds toward zero. Bias a negative dividend before the
// arithmetic shift so a discarded nonzero remainder rounds toward zero too.
func replaceSignedPowerOfTwoDivision(
	fn *ssair.NativeFunction, out []ssair.NativeInstruction, op ssair.NativeInstruction,
	in *ir.IRInstr, kind scalar.Kind, divisor uint64,
) []ssair.NativeInstruction {
	x := op.Uses[0]
	typ := fn.Types[op.Defs[0]]
	constant := func(n uint64) ssair.NativeValue {
		v := fn.NewValue(ssair.TypeU64)
		out = append(out, constantAt(op.Source, in, v, n))
		return v
	}
	binary := func(
		code ir.ScalarOp, width, other scalar.Kind, a, b ssair.NativeValue,
	) ssair.NativeValue {
		v := fn.NewValue(typ)
		ins := ir.ScalarInstruction(code, width, other, in.Pos)
		out = append(out, ssair.NativeInstruction{
			Source: op.Source, Replacement: &ins, Uses: []ssair.NativeValue{a, b},
			Defs: []ssair.NativeValue{v},
		})
		return v
	}
	switch {
	case divisor == 2:
		unsigned := kind + (scalar.U8 - scalar.I8)
		sign := binary(ir.ScalarShr, unsigned, scalar.U64, x, constant(uint64(kind.Bits()-1)))
		x = binary(ir.ScalarAdd, kind, scalar.Invalid, x, sign)
	case divisor > 2:
		sign := binary(ir.ScalarShr, kind, scalar.U64, x, constant(uint64(kind.Bits()-1)))
		bias := binary(ir.ScalarAnd, kind, scalar.Invalid, sign, constant(divisor-1))
		x = binary(ir.ScalarAdd, kind, scalar.Invalid, x, bias)
	}
	amount := constant(uint64(bits.TrailingZeros64(divisor)))
	shift := ir.ScalarInstruction(ir.ScalarShr, kind, scalar.U64, in.Pos)
	op.Replacement, op.Uses = &shift, []ssair.NativeValue{x, amount}
	op.Effect, op.MemoryIn, op.MemoryOut = ssair.EffectNone, 0, 0
	return append(out, op)
}
