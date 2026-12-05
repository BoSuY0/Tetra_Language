package compiler

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const loopCurrentOwnerFacadeSourceV1 = `enum Inner:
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

func loopCurrentOwnerFacadeCheckedV1(
	t *testing.T,
	source string,
	canonical bool,
) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-current-facade.tetra")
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

func TestLoopCurrentOwnerFacadeRefusesBeforePreparedLoweringV1(t *testing.T) {
	t.Parallel()
	loopChecked := loopCurrentOwnerFacadeCheckedV1(t, loopCurrentOwnerFacadeSourceV1, false)
	ordinary := loopCurrentOwnerFacadeCheckedV1(t, "func main() -> Int:\n    return 0\n", false)
	state, err := memorypipeline.Build(ordinary, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	state.Phase = memorypipeline.PhaseLowered
	prepared := &lower.ProgramResult{Program: &ir.IRProgram{}}
	check := func(checked *semantics.CheckedProgram) {
		t.Helper()
		_, _, err := lowerMemoryStateForBuildWithSummaryCache(
			checked, state, "linux-x64", BuildOptions{}, prepared, nil, nil,
		)
		if err == nil || !strings.Contains(err.Error(), "loop current owner physical proof") {
			t.Fatalf("prepared/PhaseLowered shortcut was not quarantined: %v", err)
		}
	}
	if len(state.Plan.LoopCurrentOwnerPhisV1) != 0 || len(state.PLIR.Funcs) == 0 {
		t.Fatal("ordinary state is not a row-free test input")
	}
	check(loopChecked) // Checked source must still refuse when both rows are absent.
	state.Plan.LoopCurrentOwnerPhisV1 = []allocplan.LoopCurrentOwnerPhiPlanV1{{}}
	check(ordinary)
	state.Plan.LoopCurrentOwnerPhisV1 = nil
	state.PLIR.Funcs[0].LoopCurrentOwnerPhisV1 = []plir.LoopCurrentOwnerPhiV1{{}}
	check(ordinary)
}

func TestLoopCurrentOwnerGenuineFacadeShortcutsRefuseV1(t *testing.T) {
	t.Parallel()
	checked := loopCurrentOwnerFacadeCheckedV1(t, loopCurrentOwnerFacadeSourceV1, true)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Plan.LoopCurrentOwnerPhisV1) != 1 {
		t.Fatalf("genuine Plan rows = %d, want 1", len(state.Plan.LoopCurrentOwnerPhisV1))
	}
	prepared := &lower.ProgramResult{Program: &ir.IRProgram{}}
	check := func(name string, source *semantics.CheckedProgram) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			result, cache, err := lowerMemoryStateForBuildWithSummaryCache(
				source, state, "linux-x64", BuildOptions{}, prepared, nil, nil,
			)
			if result != nil || cache != nil || err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("prepared shortcut result=%v cache=%v error=%v, want quarantine", result, cache, err)
			}
		})
	}
	check("prepared-planned", checked)
	state.Phase = memorypipeline.PhaseLowered
	check("prepared-phase-lowered", checked)
	retainedRows := make([][]plir.LoopCurrentOwnerPhiV1, len(state.PLIR.Funcs))
	for index := range state.PLIR.Funcs {
		retainedRows[index] = state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1
		state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1 = nil
	}
	check("stripped-plir-row", checked)
	for index := range state.PLIR.Funcs {
		state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1 = retainedRows[index]
	}
	state.Plan.LoopCurrentOwnerPhisV1 = nil
	check("stripped-plan-row", checked)
	for index := range state.PLIR.Funcs {
		state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1 = nil
	}
	check("stripped-both-public-rows", checked)
	// A direct checked-object substitution isolates the private State latch.
	// It is not a valid compiler source-to-State pairing.
	ordinary := loopCurrentOwnerFacadeCheckedV1(t, "func main() -> Int:\n    return 0\n", false)
	check("private-latch-after-slice-removal", ordinary)
}
