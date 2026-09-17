package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
)

const rawAllocationSourceV1 = `
func exercise() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let first = try core.allocate_raw(raw.Layout{bytes: 19, alignment: 8}, allocator, mem)
        let second = try core.allocate_raw(raw.Layout{bytes: 33, alignment: 8}, allocator, mem)
    return 0
func main() -> Int:
    return 0
`

func TestRawAllocationSourceCanonicalConditionalCleanupV1(t *testing.T) {
	result := lowerRawAllocationSourceV1(t)
	fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
	counts := map[ir.IRInstrKind]int{}
	for _, instr := range fn.Instrs {
		counts[instr.Kind]++
	}
	if counts[ir.IRRawAllocateV1] != 2 || counts[ir.IRRawDropV1] != 3 ||
		counts[ir.IRRawAllocatorDropV1] != 3 || counts[ir.IRReturn] != 3 {
		t.Fatalf("conditional allocation/cleanup counts: %+v", counts)
	}
}

func lowerRawAllocationSourceV1(t *testing.T) *ProgramResult {
	t.Helper()
	return lowerRawAllocationTextV1(t, rawAllocationSourceV1)
}

func lowerRawAllocationTextV1(t *testing.T, source string) *ProgramResult {
	t.Helper()
	checked := checkCallableProgram(t, source)
	options := Options{Target: "linux-x64", PhysicalOwnerTokenABI: true,
		InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true}
	state, err := memorypipeline.Build(checked,
		memorypipeline.Options{AllocPlan: allocationPlannerOptions(options)})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := result.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRawAllocationSourceCanonicalRejectsForgedIRV1(t *testing.T) {
	for _, mutation := range []string{
		"birth-kind", "status-branch", "status-target", "owner-store", "error-tag",
		"clear-word", "clear-local", "drop-kind", "read-before-birth", "write-before-birth",
		"cleanup-after-return", "hidden-marker",
	} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationSourceV1(t)
			var fn *ir.IRFunc
			for i := range result.Program.Funcs {
				if result.Program.Funcs[i].Name == "exercise" {
					fn = &result.Program.Funcs[i]
				}
			}
			if fn == nil {
				t.Fatal("missing exercise")
			}
			f := result.releaseVerifier.function("exercise")
			birth, lastDrop := -1, -1
			for i, instr := range fn.Instrs {
				if instr.Kind == ir.IRRawAllocateV1 && birth < 0 {
					birth = i
				}
				if instr.Kind == ir.IRRawDropV1 {
					lastDrop = i
				}
			}
			if birth < 0 || lastDrop < 0 {
				t.Fatal("missing native lifecycle")
			}
			ref := fn.Instrs[birth].ReleasePlan
			binding, _, ok := f.bindingForRef(ref)
			if !ok {
				t.Fatal("missing allocation binding")
			}
			stores := birth + len(f.rawTryGroupsV1[ref.PlanID])
			switch mutation {
			case "birth-kind":
				fn.Instrs[birth].Kind = ir.IRRawFreeV1
			case "status-branch":
				fn.Instrs[birth+1].Kind = ir.IRJmp
			case "status-target":
				fn.Instrs[birth+1].Label++
			case "owner-store":
				fn.Instrs[stores].Local++
			case "error-tag":
				fn.Instrs[birth+3].Local++
			case "clear-word":
				fn.Instrs[lastDrop+1] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 1}
			case "clear-local":
				fn.Instrs[lastDrop+2].Local++
			case "drop-kind":
				fn.Instrs[lastDrop].Kind = ir.IRRawAllocatorDropV1
			case "read-before-birth":
				prefix := []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: binding.local}}
				fn.Instrs = append(prefix, fn.Instrs...)
			case "write-before-birth":
				prefix := []ir.IRInstr{{Kind: ir.IRConstU64},
					{Kind: ir.IRStoreLocal, Local: binding.local}}
				fn.Instrs = append(prefix, fn.Instrs...)
			case "cleanup-after-return":
				group := f.cleanupGroupsV1[fn.Instrs[lastDrop].ReleasePlan.PlanID]
				start := lastDrop - 5
				moved := append([]ir.IRInstr(nil), fn.Instrs[start:start+len(group)]...)
				fn.Instrs = append(fn.Instrs[:start], fn.Instrs[start+len(group):]...)
				fn.Instrs = append(fn.Instrs, moved...)
			case "hidden-marker":
				fn.UsesInheritedMemoryBindingV3 = false
			}
			if mutation == "cleanup-after-return" {
				err := f.verifyRawOwnerIRCFGV1(*fn)
				if err == nil || !strings.Contains(err.Error(), "live owner reaches return") {
					t.Fatalf("relocated intact cleanup escaped the CFG proof: %v", err)
				}
			}
			err := result.VerifyCanonicalReleaseV1()
			if err == nil {
				t.Fatal("forged native ownership path passed final verification")
			}
		})
	}
}
