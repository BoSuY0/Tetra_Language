package memorypipeline

import (
	"reflect"
	"sort"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/memoryfacts/fromplir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestIslandReleaseContractTraversesCanonicalMemoryPipeline(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	programIR, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	graph, err := fromplir.Build("release-pipeline", programIR)
	if err != nil {
		t.Fatalf("fromplir.Build: %v", err)
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	plan, err := allocplan.Build(allocplan.Input{
		Program:  programIR,
		Snapshot: snapshot,
	})
	if err != nil {
		t.Fatalf("allocplan.Build: %v", err)
	}
	for _, function := range plan.Functions {
		if function.Name != "dispose" {
			continue
		}
		if len(function.ReleaseBindings) != 1 || len(function.Releases) != 1 {
			t.Fatalf("dispose release plan = %#v", function)
		}
		release := function.Releases[0]
		if release.BindingID != function.ReleaseBindings[0].ID ||
			release.Role != plir.ReleaseUseDrop || len(release.ActionFactIDs) != 1 {
			t.Fatalf("dispose release action = %#v", release)
		}
		return
	}
	t.Fatalf("missing dispose release plan: %#v", plan.Functions)
}

func TestStraightLineOwnedIslandLifecycleTraversesCanonicalMemoryPipeline(
	t *testing.T,
) {
	program, err := frontend.Parse([]byte(`
func origin() -> island
uses alloc, islands, mem:
    unsafe:
        let value: island = core.island_new(16)
        return value

func relay(value: consume island) -> island:
    return value

func sink(value: consume island) -> Int:
    drop(value)
    return 0

func abandon(value: consume island) -> Int:
    return 0

func main() -> Int
uses alloc, islands, mem:
    let born: island = origin()
    let moved: island = relay(born)
    return sink(moved)
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	state, err := Build(checked, Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := map[string][]plir.ReleaseUseRole{
		"origin":  {plir.ReleaseUseProduce, plir.ReleaseUseTransfer},
		"relay":   {plir.ReleaseUseTransfer},
		"sink":    {plir.ReleaseUseDrop},
		"abandon": {plir.ReleaseUseDrop},
		"main": {
			plir.ReleaseUseConsume,
			plir.ReleaseUseConsume,
			plir.ReleaseUseProduce,
			plir.ReleaseUseProduce,
		},
	}
	for _, function := range state.Plan.Functions {
		expected, ok := want[function.Name]
		if !ok {
			continue
		}
		got := make([]plir.ReleaseUseRole, 0, len(function.Releases))
		for _, release := range function.Releases {
			got = append(got, release.Role)
			if release.BindingID == "" || release.BindingDigest == "" ||
				release.DescriptorID == "" || len(release.ActionFactIDs) != 1 {
				t.Fatalf("%s unauthenticated release action: %#v", function.Name, release)
			}
		}
		sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
		sort.Slice(expected, func(i, j int) bool { return expected[i] < expected[j] })
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s release roles = %v, want %v", function.Name, got, expected)
		}
		delete(want, function.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing lifecycle function plans: %v", want)
	}
}

func TestModulePlanDigestIncludesCanonicalReleasePlan(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	state, err := Build(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	module := state.PLIR.Funcs[0].Module
	before, err := state.ModulePlanDigest(module)
	if err != nil {
		t.Fatalf("ModulePlanDigest before: %v", err)
	}
	changed := *state
	changed.Plan = allocplan.ClonePlan(state.Plan)
	found := false
	for functionIndex := range changed.Plan.Functions {
		function := &changed.Plan.Functions[functionIndex]
		if function.Name != "dispose" || len(function.Releases) != 1 {
			continue
		}
		release := function.Releases[0]
		release.ActionSource += ":digest-sensitive"
		function.Releases[0], err = allocplan.FinalizeReleasePlanV1(release)
		if err != nil {
			t.Fatalf("FinalizeReleasePlanV1: %v", err)
		}
		found = true
	}
	if !found {
		t.Fatalf("missing dispose release plan: %#v", changed.Plan.Functions)
	}
	after, err := changed.ModulePlanDigest(module)
	if err != nil {
		t.Fatalf("ModulePlanDigest after: %v", err)
	}
	if before == after {
		t.Fatalf("module plan digest ignored release plan change: %s", before)
	}
}
