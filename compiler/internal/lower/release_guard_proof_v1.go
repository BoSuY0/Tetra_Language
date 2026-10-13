package lower

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// The release descriptor authenticates the condition as well as the leaf.
// Match the complete emitted guard prefix and its exact post-release target.
// No branch can enter this prefix after a guard: the sequence has no labels.
func canonicalReleaseLeafGuardedAtV1(
	fn ir.IRFunc, index int, leaf canonicalReleaseLeaf,
) bool {
	if len(leaf.guards) == 0 {
		return true
	}
	if index < 0 || index >= len(fn.Instrs) {
		return false
	}
	loads, after := 1, index+2
	if fn.Instrs[index].Kind == ir.IRMemoryRawDropV1 {
		loads, after = leaf.slots, index+1
	} else if fn.Instrs[index].Kind != ir.IRDropOwned {
		return false
	}
	if loads <= 0 || index < loads || after >= len(fn.Instrs) ||
		fn.Instrs[after].Kind != ir.IRLabel {
		return false
	}
	skip := fn.Instrs[after].Label
	for i, instr := range fn.Instrs {
		if i != after && instr.Kind == ir.IRLabel && instr.Label == skip {
			return false
		}
	}
	end := index - loads
	for i := len(leaf.guards) - 1; i >= 0; i-- {
		guard := leaf.guards[i]
		width := 0
		switch guard.kind {
		case "", releasecontract.ReleaseGuardDropFlagSet:
			width = 3
		case releasecontract.ReleaseGuardEnumTagEq:
			width = 4
		case releasecontract.ReleaseGuardOptionalPresent:
			width = 2
		default:
			return false
		}
		if end < width {
			return false
		}
		part := fn.Instrs[end-width : end]
		if part[0].Kind != ir.IRLoadLocal || part[0].Local < 0 ||
			part[0].Local >= fn.LocalSlots || part[width-1].Kind != ir.IRJmpIfZero ||
			part[width-1].Label != skip {
			return false
		}
		switch guard.kind {
		case "", releasecontract.ReleaseGuardDropFlagSet:
			if part[0].Local != guard.stateLocal || guard.bitIndex >= 64 ||
				part[1].Kind != ir.IRTestBitI64 || part[1].Imm != int32(guard.bitIndex) {
				return false
			}
		case releasecontract.ReleaseGuardEnumTagEq:
			if part[0].Local != guard.valueLocal || guard.expectedOrdinal < 0 ||
				part[1].Kind != ir.IRConstI32 || part[1].Imm != guard.expectedOrdinal ||
				part[2].Kind != ir.IRCmpEqI32 {
				return false
			}
		case releasecontract.ReleaseGuardOptionalPresent:
			if part[0].Local != guard.valueLocal {
				return false
			}
		}
		end -= width
	}
	return true
}
