package lower

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
)

// rejectInheritedMemoryCallABIV3Body rejects body operations whose existing
// backend implementation cannot receive the inherited V3 binding. Typed
// worker-span allocation and cleanup are supported by marked IR functions.
func rejectInheritedMemoryCallABIV3Body(name string, instrs []ir.IRInstr) error {
	for _, instr := range instrs {
		if !inheritedMemoryCallABIV3ForbiddenInstr(instr) {
			continue
		}
		return fmt.Errorf(
			("lower: function %q inherited memory CallABI v3 does not support " +
				"process-bound, raw, or island memory operations"),
			name,
		)
	}
	return nil
}

func inheritedMemoryCallABIV3ForbiddenInstr(instr ir.IRInstr) bool {
	switch instr.Kind {
	case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRDropOwned, ir.IRReleaseAllocation:
		return instr.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2
	case ir.IRMemoryV2Init, ir.IRMemoryV2ProcessBinding:
		return true
	case ir.IRAllocBytes,
		ir.IRIslandNew,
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

func inheritedMemoryAllocationBuiltin(name string) bool {
	switch name {
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		return true
	default:
		return false
	}
}
