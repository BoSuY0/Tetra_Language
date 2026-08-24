package islandv2

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

const UnavailableDiagnosticV1 = "ISLANDV2001"

// ValidateCodegenTarget rejects every Island instruction until the exact
// TD-004-I physical runtime is active for the selected target. V1-024 removes
// the superseded pointer and heap/no-op lowerings. V1-042 owns the Linux x64
// owner-arena mapping and one-time typed-owner directory activation required
// before a native lowering can safely become reachable.
func ValidateCodegenTarget(target string, funcs []ir.IRFunc) error {
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if !IsIslandInstruction(instr.Kind) {
				continue
			}
			return fmt.Errorf(
				"%s target %q cannot lower %s in function %q until its exact TD-004-I physical bindi"+
					"ng is active",
				UnavailableDiagnosticV1,
				target,
				IslandInstructionName(instr.Kind),
				fn.Name,
			)
		}
	}
	return nil
}

func IsIslandInstruction(kind ir.IRInstrKind) bool {
	switch kind {
	case ir.IRIslandNew,
		ir.IRIslandMakeSliceU8,
		ir.IRIslandMakeSliceU16,
		ir.IRIslandMakeSliceI32,
		ir.IRIslandFree,
		ir.IRIslandReset:
		return true
	default:
		return false
	}
}

func IslandInstructionName(kind ir.IRInstrKind) string {
	switch kind {
	case ir.IRIslandNew:
		return "island_new"
	case ir.IRIslandMakeSliceU8:
		return "island_make_slice_u8"
	case ir.IRIslandMakeSliceU16:
		return "island_make_slice_u16"
	case ir.IRIslandMakeSliceI32:
		return "island_make_slice_i32"
	case ir.IRIslandFree:
		return "island_drop"
	case ir.IRIslandReset:
		return "island_reset"
	default:
		return fmt.Sprintf("IR instruction %d", kind)
	}
}
