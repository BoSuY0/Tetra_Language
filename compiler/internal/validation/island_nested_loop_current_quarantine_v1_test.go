package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestLoopCurrentOwnerFinalPublicEntriesRefusePlanRowV1(t *testing.T) {
	// The gate must run before planned-only or mainless validation can return.
	// A genuine source-derived row is covered by the integration fixture once
	// the checked PLIR producer is enabled.
	plan := &allocplan.Plan{LoopCurrentOwnerPhisV1: []allocplan.LoopCurrentOwnerPhiPlanV1{{}}}
	actual := &ir.IRProgram{}
	summary := &ir.IRProgram{}
	for _, test := range []struct {
		name string
		call func() error
	}{
		{"normal-mainless", func() error { return ValidateAllocationLowering(plan, actual) }},
		{"summary-program", func() error {
			return ValidateAllocationLoweringWithSummaryProgram(plan, actual, summary)
		}},
		{"summary-cache", func() error {
			return ValidateAllocationLoweringWithSummaryCache(plan, actual, &AllocationSummaryCache{})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("loop phi row reached final validation: %v", err)
			}
		})
	}
}

const loopCurrentOwnerFinalSourceV1 = `enum Inner:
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

func TestLoopCurrentOwnerGenuineFinalPublicEntriesRefuseV1(t *testing.T) {
	file, err := frontend.ParseFile([]byte(loopCurrentOwnerFinalSourceV1), "loop-current-owner.tetra")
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
	if len(state.Plan.LoopCurrentOwnerPhisV1) != 1 {
		t.Fatalf("genuine Plan rows = %d, want 1", len(state.Plan.LoopCurrentOwnerPhisV1))
	}
	if err := allocplan.VerifyReleasePlanForProgram(state.Plan, state.PLIR); err != nil {
		t.Fatalf("genuine Plan/PLIR replay: %v", err)
	}
	// There is no physical phi IR in phase 1. The final gate must run before
	// IR verification and before every summary shortcut.
	actual := &ir.IRProgram{MainName: "main"}
	mainless := &ir.IRProgram{}
	summary := &ir.IRProgram{MainName: "main"}
	for _, test := range []struct {
		name string
		call func() error
	}{
		{"actual", func() error { return ValidateAllocationLowering(state.Plan, actual) }},
		{"summary-program", func() error {
			return ValidateAllocationLoweringWithSummaryProgram(state.Plan, actual, summary)
		}},
		{"summary-cache", func() error {
			return ValidateAllocationLoweringWithSummaryCache(state.Plan, actual, &AllocationSummaryCache{})
		}},
		{"mainless", func() error { return ValidateAllocationLowering(state.Plan, mainless) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("genuine loop Plan reached physical final validation: %v", err)
			}
		})
	}
	// Island births do not create allocation records in the genuine Plan, so
	// that Plan does not satisfy the separate planned-only shortcut predicate.
	// Derive a branch-order probe while retaining its genuine loop phi row.
	// This mutated Plan is not claimed to be canonical Build output.
	plannedOnly := allocplan.ClonePlan(state.Plan)
	if len(plannedOnly.Functions) == 0 {
		t.Fatal("genuine Plan has no function to carry the planned-only probe")
	}
	for index := range plannedOnly.Functions {
		plannedOnly.Functions[index].Allocations = nil
	}
	plannedOnly.Functions[0].Allocations = []allocplan.Allocation{{
		ActualLoweringStorage: allocplan.StorageUnknownConservative,
		LoweringStatus:        "pending",
	}}
	if !allocationPlanIsPlannedOnly(plannedOnly) {
		t.Fatal("derived Plan did not exercise the planned-only shortcut predicate")
	}
	t.Run("derived-planned-only", func(t *testing.T) {
		if err := ValidateAllocationLowering(plannedOnly, actual); err == nil ||
			!strings.Contains(err.Error(), "loop current owner physical proof") {
			t.Fatalf("loop phi row reached planned-only final shortcut: %v", err)
		}
	})
}
