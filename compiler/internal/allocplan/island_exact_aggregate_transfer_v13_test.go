package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const islandEnumMutablePlanV13 = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(64))
        frame = Frame.held(core.island_new(128))
        return 0
`

const islandHeapBorrowedPlanV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 8)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
`

func islandExactAggregatePlanV13(
	t *testing.T,
	name string,
	source string,
) (*plir.Program, *Plan) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), name+".tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	plan := buildReleasePlanForTest(t, program)
	if err := VerifyReleasePlanForProgram(plan, program); err != nil {
		t.Fatal(err)
	}
	return program, plan
}

func mainIslandExactAggregatePlanV13(t *testing.T, plan *Plan) FunctionPlan {
	t.Helper()
	for _, fn := range plan.Functions {
		if fn.Name == "main" {
			return fn
		}
	}
	t.Fatal("main plan is absent")
	return FunctionPlan{}
}

func TestIslandEnumMutableTransferPlanV13(t *testing.T) {
	program, plan := islandExactAggregatePlanV13(
		t, "island-enum-mutable", islandEnumMutablePlanV13,
	)
	fn := mainIslandExactAggregatePlanV13(t, plan)
	roles := map[plir.ReleaseUseRole]int{}
	for _, release := range fn.Releases {
		roles[release.Role]++
		if release.DescriptorAction.Kind != releasecontract.ReleaseActionIsland {
			t.Fatalf("mutable enum release action=%q, want Island",
				release.DescriptorAction.Kind)
		}
	}
	if roles[plir.ReleaseUseProduce] != 3 ||
		roles[plir.ReleaseUseTransfer] != 1 ||
		roles[plir.ReleaseUseDrop] != 2 {
		t.Fatalf("mutable enum release roles=%v", roles)
	}

	changed := ClonePlan(plan)
	changedFn := mainIslandExactAggregatePlanV13(t, changed)
	changedFn.Releases[0].ActionID = "changed"
	for index := range changed.Functions {
		if changed.Functions[index].Name == "main" {
			changed.Functions[index] = changedFn
		}
	}
	if err := VerifyReleasePlanForProgram(changed, program); err == nil {
		t.Fatal("changed mutable enum release plan was accepted")
	}
}

func TestIslandBorrowedAggregatePlanHasOneOwnerV13(t *testing.T) {
	_, plan := islandExactAggregatePlanV13(
		t, "island-heap-borrowed", islandHeapBorrowedPlanV13,
	)
	fn := mainIslandExactAggregatePlanV13(t, plan)
	islandDrops := 0
	for _, release := range fn.Releases {
		if release.DescriptorAction.Kind == releasecontract.ReleaseActionAllocation {
			t.Fatal("Island-backed borrowed slice gained heap release authority")
		}
		if release.Role == plir.ReleaseUseDrop &&
			release.DescriptorAction.Kind == releasecontract.ReleaseActionIsland {
			islandDrops++
		}
	}
	if islandDrops != 1 {
		t.Fatalf("Island owner drops=%d, want 1", islandDrops)
	}
}
