package compiler

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

func loopCurrentOwnerFreshFacadeInputsV1(
	t *testing.T, source string,
) (*semantics.CheckedProgram, *memorypipeline.State, BuildOptions) {
	t.Helper()
	checked := loopCurrentOwnerFacadeCheckedV1(t, source, true)
	opt := BuildOptions{
		MemoryRuntimePolicy: MemoryRuntimeV2,
		MemoryRuntimeV2:     true,
		Emit:                EmitExe,
	}
	state, err := buildMemoryStateForTarget(checked, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	return checked, state, opt
}

func TestLoopCurrentOwnerFreshFacadeOutputFenceV1(t *testing.T) {
	t.Parallel()
	checked := loopCurrentOwnerFacadeCheckedV1(t, loopCurrentOwnerFacadeSourceV1, true)
	state, err := buildMemoryStateForTarget(checked, "linux-x64", BuildOptions{
		MemoryRuntimePolicy: MemoryRuntimeV2,
		MemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "loop current owner"
	if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, state); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("preplanning output fence = %v", err)
	}
	if _, _, err := planNativeModuleBuildWithCodegenSelection(
		nil, checked, "linux-x64", BuildOptions{}, nil, state, nil,
		buildnative.CodegenSelection{},
	); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("module planning output fence = %v", err)
	}
	if _, err := compileNativeModulePlanWithCodegenSelection(
		nil, checked, nativeBuildTarget{}, BuildOptions{}, moduleBuildPlan{},
		nil, nil, state, nil, buildnative.CodegenSelection{},
	); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("codegen stage output fence = %v", err)
	}
	state.Plan.LoopCurrentOwnerPhisV1 = nil
	for index := range state.PLIR.Funcs {
		state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1 = nil
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(nil, state); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("private-latch output fence = %v", err)
	}
	ordinary := loopCurrentOwnerFacadeCheckedV1(t, "func main() -> Int:\n    return 0\n", false)
	ordinaryState, err := memorypipeline.Build(ordinary, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := refuseLoopCurrentOwnerSelectedOutputV1(ordinary, ordinaryState); err != nil {
		t.Fatalf("ordinary output fence = %v", err)
	}
}

func TestLoopCurrentOwnerFreshFacadeFinalV1(t *testing.T) {
	t.Parallel()
	heldFirst := strings.Replace(loopCurrentOwnerFacadeSourceV1,
		"    case empty\n    case held(island)",
		"    case held(island)\n    case empty", 1)
	ordinaryCaller := strings.Replace(loopCurrentOwnerFacadeSourceV1,
		"    return step(0)",
		"    let bytes: []u8 = core.make_u8(3)\n    return step(0)", 1)
	for _, test := range []struct {
		name, source string
		optimize     bool
	}{
		{"held-last-unoptimized", loopCurrentOwnerFacadeSourceV1, false},
		{"held-last-optimized", loopCurrentOwnerFacadeSourceV1, true},
		{"held-first-unoptimized", heldFirst, false},
		{"held-first-optimized", heldFirst, true},
		{"ordinary-caller-allocation-optimized", ordinaryCaller, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state, opt := loopCurrentOwnerFreshFacadeInputsV1(t, test.source)
			opt.ReleaseOptimize = test.optimize
			result, cache, err := lowerMemoryStateForBuildWithSummaryCache(
				checked, state, "linux-x64", opt, nil, nil, nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			if result == nil || result.Program == nil || cache == nil ||
				len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 ||
				len(state.Plan.LoopCurrentOwnerPhysicalV1) != 1 ||
				state.Phase != memorypipeline.PhaseOptimized {
				t.Fatalf("fresh final result=%v cache=%v phase=%s", result, cache, state.Phase)
			}
			if _, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program); err != nil {
				t.Fatalf("committed final program changed: %v", err)
			}
			if err := refuseLoopCurrentOwnerSelectedOutputV1(checked, state); err == nil {
				t.Fatal("fresh final route opened selected output")
			}
		})
	}
}

func TestLoopCurrentOwnerFreshFacadeRefusalsV1(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		edit     func(*memorypipeline.State, *BuildOptions)
		prepared bool
		previous bool
		changed  bool
		target   string
		source   string
	}{
		{name: "auto-policy", edit: func(_ *memorypipeline.State, opt *BuildOptions) {
			opt.MemoryRuntimePolicy = MemoryRuntimeAuto
			opt.MemoryRuntimeV2 = false
		}},
		{name: "bool-only-policy", edit: func(_ *memorypipeline.State, opt *BuildOptions) {
			opt.MemoryRuntimePolicy = MemoryRuntimeAuto
			opt.MemoryRuntimeV2 = true
		}},
		{name: "missing-v2-selection", edit: func(_ *memorypipeline.State, opt *BuildOptions) {
			opt.MemoryRuntimeV2 = false
		}},
		{name: "linked-object-path", edit: func(_ *memorypipeline.State, opt *BuildOptions) {
			opt.LinkObjectPaths = []string{"unread-object.tobj"}
		}},
		{name: "external-runtime-object", edit: func(_ *memorypipeline.State, opt *BuildOptions) {
			opt.RuntimeObjectPath = "unread-runtime.tobj"
		}},
		{name: "trusted-runtime-bundle", edit: func(_ *memorypipeline.State, opt *BuildOptions) {
			opt.TrustedRuntimeBundleID = "unread-bundle"
		}},
		{name: "wrong-target", target: "linux-x86"},
		{name: "prepared", prepared: true},
		{name: "previous-cache", previous: true},
		{name: "changed-functions", changed: true},
		{name: "reused-lowered-phase", edit: func(state *memorypipeline.State, _ *BuildOptions) {
			state.Phase = memorypipeline.PhaseLowered
		}},
		{name: "reused-optimized-phase", edit: func(state *memorypipeline.State, _ *BuildOptions) {
			state.Phase = memorypipeline.PhaseOptimized
		}},
		{name: "missing-plan-row", edit: func(state *memorypipeline.State, _ *BuildOptions) {
			state.Plan.LoopCurrentOwnerPhisV1 = nil
		}},
		{name: "missing-plir-row", edit: func(state *memorypipeline.State, _ *BuildOptions) {
			for index := range state.PLIR.Funcs {
				state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1 = nil
			}
		}},
		{name: "stale-plan-source", edit: func(state *memorypipeline.State, _ *BuildOptions) {
			state.Plan.LoopCurrentOwnerPhisV1[0].Source.RootName = "forged-root"
		}},
		{name: "substituted-checked-source", source: strings.Replace(
			loopCurrentOwnerFacadeSourceV1,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1,
		)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state, opt := loopCurrentOwnerFreshFacadeInputsV1(t,
				loopCurrentOwnerFacadeSourceV1)
			if test.source != "" {
				checked = loopCurrentOwnerFacadeCheckedV1(t, test.source, true)
			}
			if test.edit != nil {
				test.edit(state, &opt)
			}
			var prepared *lower.ProgramResult
			if test.prepared {
				prepared = &lower.ProgramResult{}
			}
			var previous *validation.AllocationSummaryCache
			if test.previous {
				previous = &validation.AllocationSummaryCache{}
			}
			var changed map[string]bool
			if test.changed {
				changed = map[string]bool{}
			}
			target := test.target
			if target == "" {
				target = "linux-x64"
			}
			result, cache, err := lowerMemoryStateForBuildWithSummaryCache(
				checked, state, target, opt, prepared, previous, changed,
			)
			if result != nil || cache != nil || err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("refusal result=%v cache=%v error=%v", result, cache, err)
			}
		})
	}
}

func TestLoopCurrentOwnerFreshFacadePolicyOriginV1(t *testing.T) {
	t.Parallel()
	checked := loopCurrentOwnerFacadeCheckedV1(t, loopCurrentOwnerFacadeSourceV1, true)
	if err := requireExplicitLoopCurrentOwnerPolicyV1(checked, false); err == nil ||
		!strings.Contains(err.Error(), "explicit MemoryRuntimeV2 policy") {
		t.Fatalf("implicit source policy = %v", err)
	}
	if err := requireExplicitLoopCurrentOwnerPolicyV1(checked, true); err != nil {
		t.Fatalf("explicit source policy = %v", err)
	}
	ordinary := loopCurrentOwnerFacadeCheckedV1(t,
		"func main() -> Int:\n    return 0\n", false)
	if err := requireExplicitLoopCurrentOwnerPolicyV1(ordinary, false); err != nil {
		t.Fatalf("ordinary implicit policy = %v", err)
	}
}

func TestLoopCurrentOwnerFreshFacadeOrdinaryNoRowV1(t *testing.T) {
	t.Parallel()
	checked := loopCurrentOwnerFacadeCheckedV1(t,
		"func main() -> Int:\n    return 0\n", true)
	opt := BuildOptions{MemoryRuntimePolicy: MemoryRuntimeV2,
		MemoryRuntimeV2: true, Emit: EmitExe}
	state, err := buildMemoryStateForTarget(checked, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	result, cache, err := lowerMemoryStateForBuildWithSummaryCache(
		checked, state, "linux-x64", opt, nil, nil, nil,
	)
	if err != nil || result == nil || result.Program == nil || cache == nil {
		t.Fatalf("ordinary no-row result=%v cache=%v error=%v", result, cache, err)
	}
}
