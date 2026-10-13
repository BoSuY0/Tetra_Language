package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const loopCurrentOwnerQuarantineSourceV1 = `enum Inner:
    case empty
    case held(island)
func step(limit: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        var index: Int = 0
        while index < limit:
            value = Inner.held(core.island_new(128))
            index = index + 1
        return index
func main() -> Int
uses alloc, islands, mem:
    return step(0)
`

func loopCurrentOwnerQuarantineCheckedV1(
	t *testing.T,
	source string,
	canonical bool,
) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-current-quarantine.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: canonical,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestLoopCurrentOwnerSourceQuarantineBeforeNormalAndIncrementalLoweringV1(t *testing.T) {
	checked := loopCurrentOwnerQuarantineCheckedV1(t, loopCurrentOwnerQuarantineSourceV1, false)
	ordinary := loopCurrentOwnerQuarantineCheckedV1(t, "func main() -> Int:\n    return 0\n", false)
	state, err := memorypipeline.Build(ordinary, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Plan.LoopCurrentOwnerPhisV1) != 0 {
		t.Fatal("ordinary plan unexpectedly has a loop phi row")
	}
	if err := refuseLoopCurrentOwnerPhysicalV1(checked, state.Plan, nil); err == nil {
		t.Fatal("checked source lost its row-independent refusal signal")
	}
	options := Options{Target: "linux-x64"}
	if _, err := lowerWithVerifiedPlan(checked, state.Plan, options, nil); err == nil ||
		!strings.Contains(err.Error(), "loop current owner physical proof") {
		t.Fatalf("private lowering helper minted loop owner IR: %v", err)
	}
	if _, err := LowerPlannedProgram(checked, state.Plan, options); err == nil ||
		!strings.Contains(err.Error(), "loop current owner physical proof") {
		t.Fatalf("normal row-free fallback was not quarantined: %v", err)
	}
	previous := &ProgramResult{Program: &ir.IRProgram{}}
	if _, err := LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, options, previous, map[string]bool{}, map[string]bool{},
	); err == nil || !strings.Contains(err.Error(), "loop current owner physical proof") {
		t.Fatalf("incremental row-free fallback was not quarantined: %v", err)
	}
	if err := refuseLoopCurrentOwnerPhysicalV1(ordinary, state.Plan, nil); err != nil {
		t.Fatalf("ordinary row-free source was quarantined: %v", err)
	}
	if result, err := LowerPlannedProgram(ordinary, state.Plan, options); err != nil ||
		result == nil || result.Program == nil {
		t.Fatalf("ordinary row-free lowering result=%v error=%v", result, err)
	}
}

func TestLoopCurrentOwnerEitherRowQuarantineV1(t *testing.T) {
	ordinary := loopCurrentOwnerQuarantineCheckedV1(t, "func main() -> Int:\n    return 0\n", false)
	if err := refuseLoopCurrentOwnerPhysicalV1(ordinary,
		&allocplan.Plan{LoopCurrentOwnerPhisV1: []allocplan.LoopCurrentOwnerPhiPlanV1{{}}}, nil,
	); err == nil {
		t.Fatal("Plan-only loop phi row was not quarantined")
	}
	if err := refuseLoopCurrentOwnerPhysicalV1(ordinary, &allocplan.Plan{},
		&plir.Program{Funcs: []plir.Function{{LoopCurrentOwnerPhisV1: []plir.LoopCurrentOwnerPhiV1{{}}}}},
	); err == nil {
		t.Fatal("PLIR-only loop phi row was not quarantined")
	}
}

func TestLoopCurrentOwnerGenuineCanonicalLoweringQuarantineV1(t *testing.T) {
	for _, test := range []struct {
		name, source string
	}{
		{"held-last", loopCurrentOwnerQuarantineSourceV1},
		{"held-first", strings.Replace(loopCurrentOwnerQuarantineSourceV1,
			"case empty\n    case held(island)", "case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked := loopCurrentOwnerQuarantineCheckedV1(t, test.source, true)
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			if len(state.Plan.LoopCurrentOwnerPhisV1) != 1 {
				t.Fatalf("genuine Plan rows = %d, want 1", len(state.Plan.LoopCurrentOwnerPhisV1))
			}
			if err := allocplan.VerifyReleasePlanForProgram(state.Plan, state.PLIR); err != nil {
				t.Fatalf("genuine Plan/PLIR replay: %v", err)
			}
			options := Options{Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true}
			result, err := LowerPlannedProgram(checked, state.Plan, options)
			if err != nil || result == nil || result.Program == nil ||
				len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
				t.Fatalf("normal canonical lowering result=%v error=%v, want one proved row", result, err)
			}
			physicalPlan := allocplan.ClonePlan(state.Plan)
			physicalPlan.LoopCurrentOwnerPhysicalV1 = result.Evidence.LoopCurrentOwnerPhysicalV1
			if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(
				physicalPlan, result.Program,
			); err != nil {
				t.Fatalf("normal candidate lost its physical proof: %v", err)
			}
			previous := &ProgramResult{Program: &ir.IRProgram{}}
			if result, err := LowerPlannedProgramIncrementalFunctions(
				checked, state.Plan, options, previous, map[string]bool{}, map[string]bool{},
			); result != nil || err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf(
					"incremental canonical lowering result=%v error=%v, want physical quarantine",
					result,
					err,
				)
			}
			if result, err := LowerPlannedProgramIncrementalFunctions(
				checked, state.Plan, options, nil, nil, nil,
			); result != nil || err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("nil-previous incremental result=%v error=%v, want physical quarantine", result, err)
			}
			options.CanonicalReleaseLowering = false
			if result, err := LowerPlannedProgram(checked, state.Plan, options); result != nil ||
				err == nil || !strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("canonical-disabled lowering result=%v error=%v, want source quarantine", result, err)
			}
			withoutPlanRow := allocplan.ClonePlan(state.Plan)
			withoutPlanRow.LoopCurrentOwnerPhisV1 = nil
			options.CanonicalReleaseLowering = true
			if result, err := LowerPlannedProgram(checked, withoutPlanRow, options); result != nil ||
				err == nil || !strings.Contains(err.Error(), "loop current owner candidate requires") {
				t.Fatalf(
					"stripped Plan row result=%v error=%v, want source-bound candidate refusal",
					result,
					err,
				)
			}
		})
	}
}
