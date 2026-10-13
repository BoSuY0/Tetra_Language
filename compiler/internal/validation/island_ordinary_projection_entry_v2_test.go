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

func ordinaryIslandProjectionFixtureV2(t *testing.T) (*allocplan.Plan, *ir.IRProgram, int) {
	t.Helper()
	source := `struct Box:
    owner: island
struct Outer:
    unused: island
    value: Box
func take(value: consume Outer) -> Box:
    return value.value
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let input: Outer = Outer(unused: core.island_new(32),
            value: Box(owner: core.island_new(64)))
        let box: Box = take(input)
        drop(box)
        return 0
`
	file, err := frontend.ParseFile([]byte(source), "ordinary-projection.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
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
	for index, fn := range result.Program.Funcs {
		if fn.Name == "take" {
			return state.Plan, result.Program, index
		}
	}
	t.Fatal("missing physical projection function")
	return nil, nil, 0
}

func TestOrdinaryIslandProjectionEntryV2ExactBranch(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*ir.IRFunc)
		valid  bool
	}{
		{name: "checked struct field named value", valid: true},
		{name: "default retains old refusal", mutate: func(fn *ir.IRFunc) {
			fn.ExplicitMemoryRuntimeV2 = false
		}},
		{name: "missing entry", mutate: func(fn *ir.IRFunc) {
			fn.OwnedParams = fn.OwnedParams[:1]
		}},
		{name: "duplicate entry slot", mutate: func(fn *ir.IRFunc) {
			fn.OwnedParams[1].Local = fn.OwnedParams[0].Local
		}},
		{name: "extra discriminator slot", mutate: func(fn *ir.IRFunc) { fn.ParamSlots++ }},
		{name: "binding digest", mutate: func(fn *ir.IRFunc) {
			fn.OwnedParams[1].ReleaseBinding.BindingDigest = "invalid"
		}},
		{name: "descriptor identity", mutate: func(fn *ir.IRFunc) {
			fn.OwnedParams[1].ReleaseBinding.DescriptorID = "invalid"
		}},
		{name: "heap domain", mutate: func(fn *ir.IRFunc) {
			fn.OwnedParams[1].OwnershipDomain = ir.IROwnershipDomainHeap
		}},
		{name: "owner token", mutate: func(fn *ir.IRFunc) { fn.OwnedParams[1].HasOwnerToken = true }},
		{name: "missing guards for guarded root", mutate: func(fn *ir.IRFunc) {
			fn.OwnedParams[1].GuardedRootDescriptor = fn.OwnedParams[1].ReleaseBinding.DescriptorID
		}},
		{name: "contract authority", mutate: func(fn *ir.IRFunc) { fn.ContractDigest = "" }},
		{name: "hidden frame", mutate: func(fn *ir.IRFunc) { fn.SourceValueBaseLocal = 1 }},
		{name: "wrong cleanup operand", mutate: func(fn *ir.IRFunc) { fn.Instrs[1].Local = 1 }},
		{name: "cleanup plan substitution", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[3].ReleasePlan = fn.Instrs[4].ReleaseTransferPlan
		}},
		{name: "return slot", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[4].IslandResultPlansV2[0].Slot = 1
		}},
		{name: "throw status", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[4].IslandResultPlansV2[0].StatusSlot = 1
		}},
		{name: "returned binding substitution", mutate: func(fn *ir.IRFunc) {
			fn.Instrs[4].ReleaseTransferPlan = fn.Instrs[2].ReleasePlan
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, program, index := ordinaryIslandProjectionFixtureV2(t)
			if test.mutate != nil {
				test.mutate(&program.Funcs[index])
			}
			err := ValidateAllocationLowering(plan, program)
			if (err == nil) != test.valid {
				t.Fatalf("valid=%t, allocation validation=%v", test.valid, err)
			}
			if test.name == "default retains old refusal" &&
				!strings.Contains(err.Error(), "take unguarded nested owned entry") {
				t.Fatalf("default diagnostic changed: %v", err)
			}
		})
	}
}
