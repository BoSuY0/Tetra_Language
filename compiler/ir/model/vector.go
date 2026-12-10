package ir

import (
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
)

type VectorBinaryInfo struct {
	Op    ScalarOp
	Kind  scalar.Kind
	Lanes int
}

func VectorBinaryInstruction(
	op ScalarOp, kind scalar.Kind, lanes int, at frontend.Position,
) IRInstr {
	return IRInstr{
		Kind: IRVectorBinary, Imm: int32(op), Imm64: uint64(kind),
		ArgSlots: 2 * lanes, RetSlots: lanes, Pos: at,
	}
}

// PackedVectorOperator admits only operations with no lane-specific traps.
// Integer division, shifts and unsupported multiplies use scalar lowering.
func PackedVectorOperator(op ScalarOp, kind scalar.Kind) bool {
	if kind.Float() {
		return op >= ScalarAdd && op <= ScalarDiv
	}
	if !kind.Integer() {
		return false
	}
	switch op {
	case ScalarAdd, ScalarSub, ScalarAnd, ScalarOr, ScalarXor:
		return true
	case ScalarMul:
		return kind.Bits() == 16 || kind.Bits() == 32
	default:
		return false
	}
}

func DecodeVectorBinary(in *IRInstr) (VectorBinaryInfo, error) {
	op, kind, lanes := ScalarOp(in.Imm), scalar.Kind(in.Imm64), in.RetSlots
	if in.Kind != IRVectorBinary || in.Imm64 != uint64(kind) ||
		lanes < 2 || lanes > frontend.MaxVectorLanes || in.ArgSlots != 2*lanes ||
		!PackedVectorOperator(op, kind) {
		return VectorBinaryInfo{}, fmt.Errorf("invalid vector binary instruction")
	}
	return VectorBinaryInfo{Op: op, Kind: kind, Lanes: lanes}, nil
}
