package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const rawOwnedEntrySourceV3 = `
func exercise(v: consume raw.Allocation, a: consume raw.Allocator, m: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
    return 0
func main() -> Int:
    return 0
`

func TestRawOwnedEntrySourceV3(t *testing.T) {
	result := lowerRawAllocationTextV1(t, rawOwnedEntrySourceV3)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	if len(fn.OwnedParams) != 2 || fn.ParamSlots != 10 || !fn.UsesInheritedMemoryBindingV3 {
		t.Fatalf("raw entry physical layout: params=%d owners=%v", fn.ParamSlots, fn.OwnedParams)
	}
	for _, param := range fn.OwnedParams {
		if param.OwnershipDomain != ir.IROwnershipDomainRaw || param.HasOwnerToken ||
			param.ReleaseBinding.BindingID == "" {
			t.Fatalf("raw entry duplicated or lost authority: %+v", param)
		}
	}
}

func TestRawOwnedEntryRejectsForgedIRV3(t *testing.T) {
	for _, mutation := range []string{"missing-param", "duplicate-param", "binding", "layout", "kind",
		"domain", "token", "param-local", "param-width", "hidden-marker", "clear-word", "leaked-entry"} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationTextV1(t, rawOwnedEntrySourceV3)
			fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
			f := result.releaseVerifier.function("exercise")
			switch mutation {
			case "missing-param":
				fn.OwnedParams = fn.OwnedParams[:1]
			case "duplicate-param":
				fn.OwnedParams[1] = fn.OwnedParams[0]
			case "binding":
				fn.OwnedParams[0].ReleaseBinding.BindingDigest = "forged"
			case "layout":
				fn.OwnedParams[0].LayoutID = "layout:raw.Allocator:v1"
			case "kind":
				fn.OwnedParams[0].ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
			case "domain":
				fn.OwnedParams[0].OwnershipDomain = ir.IROwnershipDomainHeap
			case "token":
				fn.OwnedParams[0].HasOwnerToken = true
			case "param-local":
				fn.OwnedParams[0].Local++
			case "param-width":
				fn.ParamSlots = 8
			case "hidden-marker":
				fn.UsesInheritedMemoryBindingV3 = false
			case "clear-word":
				for i, instr := range fn.Instrs {
					if instr.Kind == ir.IRRawAllocatorDropV1 {
						fn.Instrs[i+1].ImmU64 = 1
					}
				}
			case "leaked-entry":
				for i, instr := range fn.Instrs {
					if instr.Kind != ir.IRRawAllocatorDropV1 {
						continue
					}
					group := f.cleanupGroupsV1[instr.ReleasePlan.PlanID]
					start := i - 2
					fn.Instrs = append(fn.Instrs[:start], fn.Instrs[start+len(group):]...)
					break
				}
			}
			if f.validateIR(fn) == nil {
				t.Fatal("forged incoming raw authority passed IR validation")
			}
		})
	}
}
