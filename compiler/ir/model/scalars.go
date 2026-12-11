package ir

import (
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
)

type ScalarOp = scalar.Op

const (
	ScalarAdd    = scalar.Add
	ScalarSub    = scalar.Sub
	ScalarMul    = scalar.Mul
	ScalarDiv    = scalar.Div
	ScalarRem    = scalar.Rem
	ScalarEq     = scalar.Eq
	ScalarNe     = scalar.Ne
	ScalarLt     = scalar.Lt
	ScalarLe     = scalar.Le
	ScalarGt     = scalar.Gt
	ScalarGe     = scalar.Ge
	ScalarAnd    = scalar.And
	ScalarOr     = scalar.Or
	ScalarXor    = scalar.Xor
	ScalarShl    = scalar.Shl
	ScalarShr    = scalar.Shr
	ScalarRotl   = scalar.Rotl
	ScalarRotr   = scalar.Rotr
	ScalarNeg    = scalar.Neg
	ScalarNot    = scalar.Not
	ScalarClz    = scalar.Clz
	ScalarCtz    = scalar.Ctz
	ScalarPopcnt = scalar.Popcnt
	ScalarBswap  = scalar.Bswap
	ScalarCast   = scalar.Cast
)

// ScalarInstruction records two representation fields in the immediate:
// operand type, then either the shift count type or the cast destination.
// The first type is sufficient for all other operations.
func ScalarInstruction(op ScalarOp, kind, other scalar.Kind, pos frontend.Position) IRInstr {
	return IRInstr{Kind: IRScalar, Imm: int32(op), Imm64: uint64(kind) | uint64(other)<<8, Pos: pos}
}

type ScalarInstructionInfo struct {
	Op          ScalarOp
	Kind, Other scalar.Kind
	Operands    int
}

func (s ScalarInstructionInfo) CanTrap() bool {
	return s.Kind.Integer() && (s.Op == ScalarDiv || s.Op == ScalarRem)
}

// LegacyIntegerOperation decodes the older, type-specific scalar opcodes.
func LegacyIntegerOperation(kind IRInstrKind) (ScalarInstructionInfo, bool) {
	ops := [...]ScalarOp{
		IRAddI32: ScalarAdd, IRAddI64: ScalarAdd, IRAddU32: ScalarAdd,
		IRSubI32: ScalarSub, IRSubI64: ScalarSub, IRSubU32: ScalarSub,
		IRMulI32: ScalarMul, IRMulI64: ScalarMul, IRMulU32: ScalarMul,
		IRDivI32: ScalarDiv, IRDivI64: ScalarDiv, IRDivU32: ScalarDiv,
		IRModI32: ScalarRem, IRModI64: ScalarRem, IRModU32: ScalarRem,
		IRNegI32: ScalarNeg, IRNegI64: ScalarNeg,
		IRCmpEqI32: ScalarEq, IRCmpEqI64: ScalarEq, IRCmpEqU32: ScalarEq,
		IRCmpNeI32: ScalarNe, IRCmpNeI64: ScalarNe, IRCmpNeU32: ScalarNe,
		IRCmpLtI32: ScalarLt, IRCmpLtI64: ScalarLt, IRCmpLtU32: ScalarLt,
		IRCmpLeI32: ScalarLe, IRCmpLeI64: ScalarLe, IRCmpLeU32: ScalarLe,
		IRCmpGtI32: ScalarGt, IRCmpGtI64: ScalarGt, IRCmpGtU32: ScalarGt,
		IRCmpGeI32: ScalarGe, IRCmpGeI64: ScalarGe, IRCmpGeU32: ScalarGe,
	}
	if kind < 0 || int(kind) >= len(ops) || ops[kind] == 0 {
		return ScalarInstructionInfo{}, false
	}
	typ := scalar.I32
	switch {
	case kind == IRCmpEqI64, kind >= IRAddI64 && kind <= IRCmpNeI64:
		typ = scalar.I64
	case kind >= IRAddU32 && kind <= IRCmpNeU32:
		typ = scalar.U32
	}
	return ScalarInstructionInfo{Kind: typ, Op: ops[kind]}, true
}

func DecodeScalar(instr *IRInstr) (ScalarInstructionInfo, error) {
	s := ScalarInstructionInfo{
		Op: ScalarOp(instr.Imm), Kind: scalar.Kind(instr.Imm64), Other: scalar.Kind(instr.Imm64 >> 8),
	}
	sig, ok := s.Op.Check(s.Kind, s.Other)
	if !ok || instr.Kind != IRScalar || instr.Imm64 > 0xffff {
		return ScalarInstructionInfo{}, fmt.Errorf(
			"invalid scalar instruction: op %d, types %d", instr.Imm, instr.Imm64,
		)
	}
	s.Operands = sig.Arity
	return s, nil
}
