package ir

import (
	"fmt"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/scalar"
)

type ScalarOp int32

const (
	ScalarAdd ScalarOp = iota + 1
	ScalarSub
	ScalarMul
	ScalarDiv
	ScalarRem
	ScalarEq
	ScalarNe
	ScalarLt
	ScalarLe
	ScalarGt
	ScalarGe
	ScalarAnd
	ScalarOr
	ScalarXor
	ScalarShl
	ScalarShr
	ScalarRotl
	ScalarRotr
	ScalarNeg
	ScalarNot
	ScalarClz
	ScalarCtz
	ScalarPopcnt
	ScalarBswap
	ScalarCast
)

func (op ScalarOp) Comparison() bool { return op >= ScalarEq && op <= ScalarGe }
func (op ScalarOp) Shift() bool      { return op >= ScalarShl && op <= ScalarRotr }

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
	valid := instr.Kind == IRScalar && instr.Imm64 <= 0xffff && s.Kind.Bits() != 0
	if s.Op != ScalarCast && !s.Op.Shift() && s.Other != scalar.Invalid {
		valid = false
	}
	ints := s.Kind.Integer()
	number := ints || s.Kind.Float()
	switch {
	case s.Op >= ScalarAdd && s.Op <= ScalarDiv:
		valid, s.Operands = valid && number, 2
	case s.Op == ScalarRem || s.Op >= ScalarAnd && s.Op <= ScalarXor:
		valid, s.Operands = valid && ints, 2
	case s.Op.Comparison():
		s.Operands = 2
	case s.Op.Shift():
		valid, s.Operands = valid && ints && s.Other.Integer(), 2
	case s.Op == ScalarNeg:
		valid, s.Operands = valid && (s.Kind.Signed() || s.Kind.Float()), 1
	case s.Op >= ScalarNot && s.Op <= ScalarPopcnt:
		valid, s.Operands = valid && ints, 1
	case s.Op == ScalarBswap:
		valid, s.Operands = valid && ints && s.Kind.Bits() >= 16, 1
	case s.Op == ScalarCast:
		valid = valid && s.Other.Bits() != 0 &&
			!(s.Kind == scalar.Char && s.Other.Float()) && !(s.Kind.Float() && s.Other == scalar.Char)
		s.Operands = 1
	default:
		valid = false
	}
	if !valid {
		return ScalarInstructionInfo{}, fmt.Errorf(
			"invalid scalar instruction: op %d, types %d", instr.Imm, instr.Imm64,
		)
	}
	return s, nil
}
