package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const islandCallLifetimeSourceV2 = `
func advance(owner: consume island, flag: bool) -> island
uses islands, mem:
    if flag:
        unsafe:
            return core.island_reset(owner)
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = advance(owner, true)
        let words: []i32 = core.island_make_i32(next, 2)
        let result: Int = words[0]
        drop(next)
        return result
`

func islandCallLifetimeProgramV2(t *testing.T, sources ...string) (*allocplan.Plan, *ir.IRProgram) {
	t.Helper()
	source := islandCallLifetimeSourceV2
	if len(sources) > 0 {
		source = sources[0]
	}
	file, err := frontend.ParseFile([]byte(source), "island.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	return state.Plan, result.Program
}

func TestValidateIslandCallLifetimesV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
}

func TestTranslationPreservesIslandAdmissionV2(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		before := singleReturnIR("main", 0, ir.IRInstr{Kind: ir.IRConstI32})
		after := singleReturnIR("main", 0, ir.IRInstr{Kind: ir.IRConstI32})
		before.Funcs[0].NativeIslandCapabilityV2 = enabled
		after.Funcs[0].NativeIslandCapabilityV2 = !enabled
		if _, err := ValidateTranslation(before, after); err == nil ||
			!strings.Contains(err.Error(), "Island capability lane changed") {
			t.Fatalf("changed Island admission: %v", err)
		}
	}
}

func TestValidateIslandCallAuthorityMutationsV2(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ir.IRInstr)
	}{
		{"missing-produce", func(i *ir.IRInstr) { i.ReleaseProducePlan = ir.IRReleasePlanRefV1{} }},
		{"missing-consume", func(i *ir.IRInstr) { i.ReleaseConsumePlan = ir.IRReleasePlanRefV1{} }},
		{"plan-id", func(i *ir.IRInstr) { i.ReleaseProducePlan.PlanID += "wrong" }},
		{"plan-digest", func(i *ir.IRInstr) { i.ReleaseProducePlan.PlanDigest += "wrong" }},
		{"action", func(i *ir.IRInstr) { i.ReleaseProducePlan.ActionID += "wrong" }},
		{"source", func(i *ir.IRInstr) { i.ReleaseProducePlan.ActionSource += "wrong" }},
		{"role", func(i *ir.IRInstr) { i.ReleaseProducePlan.Role = "consume" }},
		{"binding", func(i *ir.IRInstr) { i.ReleaseProducePlan.BindingID += "wrong" }},
		{"binding-digest", func(i *ir.IRInstr) { i.ReleaseProducePlan.BindingDigest += "wrong" }},
		{"descriptor", func(i *ir.IRInstr) { i.ReleaseProducePlan.DescriptorID += "wrong" }},
		{"descriptor-action", func(i *ir.IRInstr) { i.ReleaseProducePlan.DescriptorAction = "" }},
		{"early-release", func(i *ir.IRInstr) { i.ReleaseProducePlan.EarlyReleaseSafe = false }},
		{"physical-abi", func(i *ir.IRInstr) { i.CallABIDigest += "wrong" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, program := islandCallLifetimeProgramV2(t)
			mutated := false
			for f := range program.Funcs {
				for i := range program.Funcs[f].Instrs {
					instr := &program.Funcs[f].Instrs[i]
					if instr.Kind == ir.IRCall && instr.Name == "advance" {
						test.edit(instr)
						mutated = true
					}
				}
			}
			if !mutated {
				t.Fatal("missing call to mutate")
			}
			if err := ValidateAllocationLowering(plan, program); err == nil {
				t.Fatal("accepted forged Island call authority")
			}
		})
	}
}

func TestValidateIslandCallRejectsConsumedPredecessorV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t)
	mutated := false
	for f := range program.Funcs {
		fn := &program.Funcs[f]
		if fn.Name != "main" {
			continue
		}
		ownerLocal := -1
		for i, instr := range fn.Instrs {
			if instr.Kind == ir.IRIslandNew && i+1 < len(fn.Instrs) &&
				fn.Instrs[i+1].Kind == ir.IRStoreLocal {
				ownerLocal = fn.Instrs[i+1].Local
			}
			if instr.Kind == ir.IRCall && instr.Name == "advance" && ownerLocal >= 0 {
				tail := append([]ir.IRInstr(nil), fn.Instrs[i+1:]...)
				fn.Instrs = append(fn.Instrs[:i+1],
					ir.IRInstr{Kind: ir.IRLoadLocal, Local: ownerLocal},
					ir.IRInstr{Kind: ir.IRIslandFree})
				fn.Instrs = append(fn.Instrs, tail...)
				mutated = true
				break
			}
		}
	}
	if !mutated {
		t.Fatal("missing predecessor to mutate")
	}
	if err := ValidateAllocationLowering(plan, program); err == nil ||
		!strings.Contains(err.Error(), "double free") {
		t.Fatalf("consumed predecessor: %v", err)
	}
}

func TestValidateIslandCallRejectsForgedReturnV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t)
	mutated := false
	for f := range program.Funcs {
		fn := &program.Funcs[f]
		if fn.Name != "advance" {
			continue
		}
		for i, instr := range fn.Instrs {
			if i > 0 && instr.Kind == ir.IRReturn && fn.Instrs[i-1].Kind == ir.IRLoadLocal {
				fn.Instrs[i-1] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 7}
				mutated = true
			}
		}
	}
	if !mutated {
		t.Fatal("missing return to mutate")
	}
	if err := ValidateAllocationLowering(plan, program); err == nil ||
		!strings.Contains(err.Error(), "invalid Island return authority") {
		t.Fatalf("forged return: %v", err)
	}
}

func TestValidateIslandCallRejectsLiveBorrowV2(t *testing.T) {
	plan, program := islandCallLifetimeProgramV2(t, `
func dispose(owner: consume island) -> Int:
    drop(owner)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let words: []i32 = core.island_make_i32(owner, 2)
        let result: Int = words[0]
        return dispose(owner) + result
`)
	if err := ValidateAllocationLowering(plan, program); err != nil {
		t.Fatal(err)
	}
	mutated := false
	for f := range program.Funcs {
		fn := &program.Funcs[f]
		if fn.Name != "main" {
			continue
		}
		base := -1
		for i, instr := range fn.Instrs {
			if instr.Kind == ir.IRIslandMakeSliceI32 && i+2 < len(fn.Instrs) &&
				fn.Instrs[i+2].Kind == ir.IRStoreLocal {
				base = fn.Instrs[i+2].Local
			}
			if base >= 0 && i >= 3 && instr.Kind == ir.IRStoreLocal && instr.Local == base &&
				fn.Instrs[i-1].Kind == ir.IRStoreLocal && fn.Instrs[i-1].Local == base+1 &&
				fn.Instrs[i-3].Kind == ir.IRConstI32 && fn.Instrs[i-3].Imm == 0 {
				fn.Instrs[i-3] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: base}
				mutated = true
				break
			}
		}
	}
	if !mutated {
		t.Fatal("missing borrow invalidation to mutate")
	}
	if err := ValidateAllocationLowering(plan, program); err == nil ||
		!strings.Contains(err.Error(), "consume operand has a live slice") {
		t.Fatalf("live borrow at consume: %v", err)
	}
}
