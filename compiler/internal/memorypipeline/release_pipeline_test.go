package memorypipeline

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memoryfacts/fromplir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestOwnedSliceZeroLengthReleaseLinksExactEliminatedAllocation(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(0)
    drop(bytes)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	state, err := Build(checked, Options{
		Target: "linux-x64",
		AllocPlan: allocplan.Options{
			EnableStackLowering: true,
		},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var binding plir.ReleaseBindingV1
	for _, fn := range state.PLIR.Funcs {
		if fn.Name == "main" && len(fn.ReleaseBindings) == 1 {
			binding = fn.ReleaseBindings[0]
		}
	}
	if binding.ID == "" || len(binding.Tokens) != 1 ||
		binding.Tokens[0].Allocation.AllocationValueID != "alloc_intent:bytes" {
		t.Fatalf("PLIR allocation token = %#v", binding)
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	evidence, err := snapshot.ResolveRelease(memoryfacts.ReleaseBindingKey{
		FunctionID: "main",
		BindingID:  binding.ID,
	})
	if err != nil {
		t.Fatalf("ResolveRelease: %v", err)
	}
	if len(evidence.Tokens) != 1 ||
		evidence.Tokens[0].AllocationKind != "alloc_intent" ||
		evidence.Tokens[0].AllocationValueID != "alloc_intent:bytes" {
		t.Fatalf("memoryfacts release tokens = %#v", evidence.Tokens)
	}

	var allocation allocplan.Allocation
	var release allocplan.ReleasePlanV1
	found := false
	for _, fn := range state.Plan.Functions {
		if fn.Name != "main" {
			continue
		}
		if len(fn.Allocations) != 1 {
			t.Fatalf("main allocations = %#v, want one", fn.Allocations)
		}
		allocation = fn.Allocations[0]
		for _, candidate := range fn.Releases {
			if candidate.Role == plir.ReleaseUseDrop {
				release = candidate
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("missing owned-slice drop release: %#v", state.Plan.Functions)
	}
	if allocation.Storage != allocplan.StorageEliminated {
		t.Fatalf("zero-length allocation = %#v, want Eliminated", allocation)
	}
	if len(release.Tokens) != 1 || release.Tokens[0].Allocation == nil {
		t.Fatalf("release tokens = %#v", release.Tokens)
	}
	link := release.Tokens[0].Allocation
	if link.ValueID != allocation.ValueID || link.PlanID != allocation.ID ||
		link.SiteID != allocation.SiteID || link.PlanDigest != allocation.PlanDigest {
		t.Fatalf("release allocation link = %#v, want exact %#v", link, allocation)
	}
}

func TestOwnedSliceReleaseRejectsTamperedAllocationPlanDigest(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    drop(bytes)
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
	plan := allocplan.ClonePlan(state.Plan)
	mutated := false
	for functionIndex := range plan.Functions {
		fn := &plan.Functions[functionIndex]
		for releaseIndex := range fn.Releases {
			candidate := fn.Releases[releaseIndex]
			if candidate.Role != plir.ReleaseUseDrop || len(candidate.Tokens) != 1 ||
				candidate.Tokens[0].Allocation == nil {
				continue
			}
			candidate.Tokens[0].Allocation.PlanDigest =
				"alloc-plan:sha256:" + strings.Repeat("9", 64)
			candidate, err = allocplan.FinalizeReleasePlanV1(candidate)
			if err != nil {
				t.Fatalf("FinalizeReleasePlanV1: %v", err)
			}
			fn.Releases[releaseIndex] = candidate
			mutated = true
		}
	}
	if !mutated {
		t.Fatalf("missing allocation-backed release: %#v", plan.Functions)
	}
	err = allocplan.VerifyPlanned(plan)
	if err == nil || !strings.Contains(err.Error(), "allocation link") {
		t.Fatalf("VerifyPlanned error = %v, want allocation link rejection", err)
	}
}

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
