package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const scopedIslandCalleeEarlyReturnSourceV12 = `
func exercise() -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var bytes: []u8 = core.island_make_u8(isl, 1)
        bytes[0] = 7
        if bytes[0] == 7:
            return 42
    return 1

func main() -> Int
uses alloc, islands, mem:
    return exercise() - 42
`

func TestScopedIslandCalleeEarlyReturnLoweringV12(t *testing.T) {
	file, err := frontend.ParseFile(
		[]byte(scopedIslandCalleeEarlyReturnSourceV12),
		"scoped-island-callee-exit-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	exerciseMarker := checked.FuncSigs["exercise"].ReleaseLifecycleUnsupported
	if exerciseMarker != semantics.ReleaseLifecycleUnsupportedControlFlowV1 {
		t.Fatalf("exercise marker = %q", exerciseMarker)
	}
	if got := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("main inherited callee marker %q", got)
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		memoryRuntimeV2LowerOptions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	exercise := findIRFuncByName(t, result.Program.Funcs, "exercise")
	if !exercise.NativeIslandCapabilityV2 {
		t.Fatal("exercise did not select native Island capability V2")
	}
	var births, releases, returns []int
	for index, instr := range exercise.Instrs {
		switch instr.Kind {
		case ir.IRIslandNew:
			births = append(births, index)
		case ir.IRIslandFree:
			releases = append(releases, index)
		case ir.IRReturn:
			returns = append(returns, index)
		}
	}
	if len(births) != 1 || len(releases) != 2 || len(returns) != 2 {
		t.Fatalf(
			"exercise lifecycle indices: births=%v releases=%v returns=%v",
			births,
			releases,
			returns,
		)
	}
	if births[0] >= releases[0] || releases[0] >= returns[0] ||
		returns[0] >= releases[1] || releases[1] >= returns[1] {
		t.Fatalf(
			"exercise does not release before each exit: births=%v releases=%v returns=%v",
			births,
			releases,
			returns,
		)
	}
}
