package islandv2

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/ir"
)

const UnavailableDiagnosticV1 = "ISLANDV2001"

// islandBackingProviderUnitV1 names the TD-004-I runtime module every physical
// Island lowering has to call. It does not exist. Its two SysV symbols
// __tetra_memrt_island_backing_open_v1 (9 param slots) and
// __tetra_memrt_island_backing_close_v1 (8 param slots) are specified only in
// islandContractDocV1; no backend emits, imports or links them.
const islandBackingProviderUnitV1 = "tetra.memrt.island-backing.v1"

// islandContractDocV1 holds the frozen open/close symbol and physical-ABI
// contracts, including the 32-byte normal header that the current x64 Island
// emitters do not write.
const islandContractDocV1 = "docs/architecture/island_runtime_v1.md"

// ValidateCodegenTarget rejects every Island instruction until the exact
// TD-004-I physical runtime is active for the selected target. V1-024 removes
// the superseded pointer and heap/no-op lowerings. V1-042 owns the Linux x64
// owner-arena mapping and one-time typed-owner directory activation required
// before a native lowering can safely become reachable.
//
// The diagnostic names the missing provider unit, its contract and the real
// distance of the selected target because the previous wording ("until its
// exact TD-004-I physical binding is active") read as "shipped, probably behind
// a flag": readers reached for --memory-runtime-v2 and got the same refusal
// with no explanation. The accepted and rejected program sets, the diagnostic
// code and every emitted byte are unchanged by that wording.
func ValidateCodegenTarget(target string, funcs []ir.IRFunc) error {
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if !IsIslandInstruction(instr.Kind) {
				continue
			}
			return fmt.Errorf(
				"%s target %q cannot lower %s in function %q: islands are unimplemented\n"+
					"  missing provider unit: %s (TD-004-I); no backend emits it\n"+
					"  contract: %s\n"+
					"  this target: %s\n"+
					"  flags: no flag or build mode enables islands; "+
					"--memory-runtime-v2 does not apply",
				UnavailableDiagnosticV1,
				target,
				IslandInstructionName(instr.Kind),
				fn.Name,
				islandBackingProviderUnitV1,
				islandContractDocV1,
				strings.Join(islandTargetStatusV1(target), "\n    "),
			)
		}
	}
	return nil
}

// islandTargetStatusV1 reports how far the selected target actually is from a
// physical Island lowering, as continuation lines under the "this target"
// detail. The three Linux targets are not equally close and must not share one
// sentence. The four non-Linux targets carry a second blocker that is
// independent of this gate -- lower_owner_token_abi.go refuses a function that
// needs the hidden Memory domain there, and every Island program declares
// "uses mem" -- so their text must not let a reader conclude that the missing
// provider is the only thing in the way.
func islandTargetStatusV1(target string) []string {
	switch target {
	case "linux-x64":
		return []string{
			"nearest to done; V1-042 activates the owner arena on the Kernel-combined",
			"path only, and the backing provider is absent on every path",
		}
	case "linux-x86":
		return []string{
			"island lowering exists but encodes the superseded 16-byte region header;",
			"TD-004-I requires a 32-byte header",
		}
	case "linux-x32":
		return []string{"no island lowering exists at all, only this gate"}
	case "windows-x64", "macos-x64", "wasm32-wasi", "wasm32-web":
		return []string{
			"blocked independently by a missing physical owner-token or hidden-Memory",
			`adapter; lowering already refuses every island program ("uses mem") before`,
			"this gate, so lifting this gate alone would not help",
		}
	default:
		return []string{"the TD-004-I contract defines no physical island binding for it"}
	}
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
