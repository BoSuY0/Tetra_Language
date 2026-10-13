package islandv2

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/ir"
)

const UnavailableDiagnosticV1 = "ISLANDV2001"

// islandBackingProviderUnitV1 names the TD-004-I runtime module every physical
// Island lowering has to call. Linux x64 has an exact executable selection
// closure and standalone activation. Its two SysV symbols
// __tetra_memrt_island_backing_open_v1 (9 param slots) and
// __tetra_memrt_island_backing_close_v1 (8 param slots) have exact contracts in
// islandContractDocV1. Source operations reach them only through the consumer.
const islandBackingProviderUnitV1 = "tetra.memrt.island-backing.v1"

// islandContractDocV1 holds the frozen open/close symbol and physical-ABI
// contracts, including the 32-byte normal header. Source lowering must use the
// authenticated native consumer rather than the superseded pointer emitters.
const islandContractDocV1 = "docs/architecture/island_runtime_v1.md"

// ValidateCodegenTarget admits only the canonical Linux x64 capability lane.
// Superseded pointer IR and targets without the native binding remain closed.
// Private source calls are forbidden even in the admitted lane.
func ValidateCodegenTarget(target string, funcs []ir.IRFunc) error {
	if err := validateSourceCallsV2(funcs); err != nil {
		return err
	}
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if !IsIslandInstruction(instr.Kind) {
				continue
			}
			if target == "linux-x64" && fn.NativeIslandCapabilityV2 &&
				fn.RequiresContractDigest && fn.ContractDigest != "" &&
				islandCallABIAdmittedV2(fn, instr) {
				continue
			}
			selection := "source selection is disabled"
			flags := "no flag or build mode enables islands; --memory-runtime-v2 does not apply"
			if target == "linux-x64" {
				selection = "legacy source lowering is disabled"
				flags = "use --memory-runtime-v2 for the canonical capability ABI"
			}
			return fmt.Errorf(
				"%s target %q cannot lower %s in function %q: "+
					"islands are unimplemented for this lowering\n"+
					"  required provider unit: %s (TD-004-I); %s\n"+
					"  contract: %s\n"+
					"  this target: %s\n"+
					"  flags: %s",
				UnavailableDiagnosticV1,
				target,
				IslandInstructionName(instr.Kind),
				fn.Name,
				islandBackingProviderUnitV1,
				selection,
				islandContractDocV1,
				strings.Join(islandTargetStatusV1(target), "\n    "),
				flags,
			)
		}
	}
	return nil
}

func islandCallABIAdmittedV2(fn ir.IRFunc, instr ir.IRInstr) bool {
	if fn.RequiresCallABIDigest && fn.CallABIDigest != "" {
		return true
	}
	// A consume-only helper needs no hidden Memory pair: the capability itself
	// authenticates teardown. Its canonical drop plan still binds the owner.
	return !fn.RequiresCallABIDigest && !fn.RequiresMemDomain &&
		fn.CallABIDigest == "" && fn.LogicalCallABIDigest == "" &&
		fn.SourceValueBaseLocal == 0 && instr.Kind == ir.IRIslandFree &&
		instr.ReleasePlan.DescriptorAction == "release_island" &&
		instr.ReleasePlan.PlanDigest != ""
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
			"V1-042 owner activation works on Kernel-combined and standalone paths;",
			"native backing transactions and sealed selection are implemented;",
			"the physical capability adapter is implemented;",
			"native source admission requires canonical release lowering and the physical CallABI;",
			"legacy pointer-shaped Island IR remains disabled",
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
