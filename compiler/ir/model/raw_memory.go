package ir

import (
	"fmt"
	"math"
)

// PlainRawAccess identifies accesses whose only address input is explicit.
// Volatile accesses and instructions carrying authority keep their own paths.
func PlainRawAccess(instr *IRInstr) bool {
	if instr.Kind != IRRawLoad && instr.Kind != IRRawStore {
		return false
	}
	return !instr.OrderedDeviceEffect() && !instr.HasMemoryRawBounds &&
		instr.ProofID == "" && !instr.BoundsProven && !instr.HasReleaseAuthorityV1()
}

func DecodeRawAccess(instr IRInstr) (width int32, offset int32, signExtend bool, err error) {
	width, signExtend = instr.Imm, instr.Imm < 0
	if signExtend {
		width = -width
	}
	if (width != 1 && width != 2 && width != 4 && width != 8) ||
		(instr.Kind != IRRawLoad && instr.Kind != IRRawStore) ||
		(signExtend && (instr.Kind != IRRawLoad || width > 2)) || instr.Imm64 > math.MaxInt32 {
		return 0, 0, false, fmt.Errorf("invalid raw memory access")
	}
	return width, int32(instr.Imm64), signExtend, nil
}
