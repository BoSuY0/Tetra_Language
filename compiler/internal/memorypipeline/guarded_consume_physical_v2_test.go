package memorypipeline_test

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/loweringevidence"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memoryfacts/fromlowering"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const guardedPhysicalPipelineSourceV2 = `enum Inner:
    case empty
    case held(island, []u8)
func take(value: consume Inner?) -> Int:
    return 0
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func main() -> Int uses alloc, islands, mem:
    return absent()
`

func guardedPhysicalPipelineV2(t *testing.T) (*memorypipeline.State, *lower.ProgramResult, string) {
	return guardedPhysicalPipelineFromSourceV2(t, guardedPhysicalPipelineSourceV2)
}

func guardedPhysicalPipelineFromSourceV2(
	t *testing.T,
	source string,
) (*memorypipeline.State, *lower.ProgramResult, string) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "physical-pipeline.tetra")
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
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return state, result, file.Module
}

func TestGuardedConsumePhysicalV2ApplyLoweringLateAttachmentAtomicity(t *testing.T) {
	source := strings.Replace(guardedPhysicalPipelineSourceV2,
		"    return absent()\n",
		"    let bytes: []u8 = core.make_u8(0)\n    drop(bytes)\n    return absent()\n", 1)
	if source == guardedPhysicalPipelineSourceV2 {
		t.Fatal("allocation fixture was not inserted")
	}
	state, result, _ := guardedPhysicalPipelineFromSourceV2(t, source)
	var allocation *allocplan.Allocation
	for fnIndex := range state.Plan.Functions {
		fn := &state.Plan.Functions[fnIndex]
		if fn.Name != "main" {
			continue
		}
		if len(fn.Allocations) != 1 {
			t.Fatalf("main allocations = %d, want one", len(fn.Allocations))
		}
		allocation = &fn.Allocations[0]
	}
	if allocation == nil || len(result.Evidence.Allocations) != 1 {
		t.Fatalf(
			"missing real allocation plan/evidence: plan=%v evidence=%v",
			allocation,
			result.Evidence.Allocations,
		)
	}
	const lateFactID = memoryfacts.FactID("late-attachment-source-v2")
	if _, err := state.Graph.AddFact(memoryfacts.Fact{
		ID: lateFactID, SourceStage: memoryfacts.StageAllocPlan,
		Claim:           memoryfacts.ClaimStorageLowering,
		ProvenanceClass: memoryfacts.ProvenanceSafeOwned,
		UnsafeClass:     memoryfacts.UnsafeSafe,
		ValidationState: memoryfacts.ValidationNotRun,
		CostClass:       memoryfacts.CostConservativeFallback,
	}); err != nil {
		t.Fatal(err)
	}
	allocation.SourceFactIDs = append(allocation.SourceFactIDs, string(lateFactID))
	if err := allocplan.VerifyPlanned(state.Plan); err != nil {
		t.Fatalf("planned fixture: %v", err)
	}
	originalPlan, originalGraph := state.Plan, state.Graph
	originalPlanValue := allocplan.ClonePlan(state.Plan)
	// ClonePlan canonicalizes an absent physical row slice to an empty slice.
	originalPlanValue.GuardedConsumePhysicalV2 = nil
	if !reflect.DeepEqual(state.Plan, originalPlanValue) {
		t.Fatal("plan snapshot differs before lowering")
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	originalGraphDigest := snapshot.Digest()
	stagedGraph := state.Graph.Clone()
	if err := fromlowering.AddFacts(stagedGraph, result.Evidence); err != nil {
		t.Fatalf("lowering fact staging must succeed before attachment: %v", err)
	}
	if _, ok := stagedGraph.Fact(memoryfacts.FactID("lowering:main:" + allocation.ID)); !ok {
		t.Fatal("lowering fact was not staged")
	}
	err = state.ApplyLowering(result.Program, result.Evidence)
	if err == nil ||
		!strings.Contains(
			err.Error(),
			"storage/conservative fallback fact \""+string(lateFactID)+"\" requires reason",
		) {
		t.Fatalf("ApplyLowering error = %v, want late attachment validation error", err)
	}
	if state.Plan != originalPlan || state.Graph != originalGraph ||
		state.Phase != memorypipeline.PhasePlanned || !reflect.DeepEqual(state.Plan, originalPlanValue) ||
		len(state.Plan.GuardedConsumePhysicalV2) != 0 {
		t.Fatalf(
			"late attachment failure changed Plan, Graph, phase or physical authority: plan_pointer=%t "+
				"graph_pointer=%t phase=%q plan_value=%t physical_rows=%d",
			state.Plan == originalPlan,
			state.Graph == originalGraph,
			state.Phase,
			reflect.DeepEqual(state.Plan, originalPlanValue),
			len(state.Plan.GuardedConsumePhysicalV2),
		)
	}
	snapshot, err = state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Digest() != originalGraphDigest {
		t.Fatal("late attachment failure changed fact graph contents")
	}
}

func TestGuardedConsumePhysicalV2ApplyLoweringAtomicity(t *testing.T) {
	for _, mutation := range []struct {
		name   string
		change func(*loweringevidence.Evidence)
	}{
		{"missing-row", func(e *loweringevidence.Evidence) {
			e.GuardedConsumePhysicalV2 = nil
		}},
		{"extra-row", func(e *loweringevidence.Evidence) {
			e.GuardedConsumePhysicalV2 = append(e.GuardedConsumePhysicalV2,
				allocplan.CloneGuardedConsumePhysicalV2(e.GuardedConsumePhysicalV2[0]))
		}},
		{"pre-delta-malformed-fact", func(e *loweringevidence.Evidence) {
			e.Allocations = append(e.Allocations, loweringevidence.Allocation{
				Function: "absent", AllocationID: "forged-extra",
			})
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			state, result, _ := guardedPhysicalPipelineV2(t)
			originalPlan, originalGraph := state.Plan, state.Graph
			snapshot, err := state.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			originalGraphDigest := snapshot.Digest()
			evidence := result.Evidence
			evidence.GuardedConsumePhysicalV2 = append(
				[]allocplan.GuardedConsumePhysicalV2(nil),
				result.Evidence.GuardedConsumePhysicalV2...,
			)
			mutation.change(&evidence)
			if err := state.ApplyLowering(result.Program, evidence); err == nil {
				t.Fatal("malformed lowering evidence was published")
			}
			if state.Plan != originalPlan || state.Graph != originalGraph ||
				state.Phase != memorypipeline.PhasePlanned ||
				len(state.Plan.GuardedConsumePhysicalV2) != 0 {
				t.Fatal("failed lowering changed Plan, Graph, phase or physical authority")
			}
			snapshot, err = state.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.Digest() != originalGraphDigest {
				t.Fatal("failed lowering changed fact graph contents")
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatalf("valid retry after rejected evidence: %v", err)
			}
		})
	}
}

func TestGuardedConsumePhysicalV2OneShotAndModuleDigest(t *testing.T) {
	state, result, moduleName := guardedPhysicalPipelineV2(t)
	before, err := state.ModulePlanDigest(moduleName)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	after, err := state.ModulePlanDigest(moduleName)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("lowered physical row did not change module plan digest")
	}
	plan, graph := state.Plan, state.Graph
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	graphDigest := snapshot.Digest()
	if err := state.ApplyLowering(result.Program, result.Evidence); err == nil {
		t.Fatal("second guarded lowering replaced retained physical layout")
	}
	if state.Plan != plan || state.Graph != graph || state.Phase != memorypipeline.PhaseLowered {
		t.Fatal("replayed lowering changed captured state")
	}
	snapshot, err = state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Digest() != graphDigest {
		t.Fatal("replayed lowering changed graph")
	}
	if err := state.SkipOptimization(); err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err == nil {
		t.Fatal("optimized guarded state accepted recapture")
	}
}

func TestGuardedConsumePhysicalV2OrdinaryLoweringControl(t *testing.T) {
	file, err := frontend.ParseFile([]byte("func main() -> Int:\n    return 0\n"),
		"ordinary-physical-control.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{RequireMain: true})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Evidence.GuardedConsumePhysicalV2) != 0 {
		t.Fatal("ordinary lowering minted guarded row")
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if len(state.Plan.GuardedConsumePhysicalV2) != 0 {
		t.Fatal("ordinary plan gained guarded row")
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err == nil {
		t.Fatal("ordinary lowered phase accepted second ApplyLowering")
	}
}
