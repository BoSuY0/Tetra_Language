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
	corerangeproof "tetra_language/compiler/internal/rangeproof"
	"tetra_language/compiler/internal/semantics"
)

const guardedViewSourceV2 = `enum Inner:
    case empty
    case held(island)
func take(value: consume Inner?) -> Int
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner):
                let bytes: []u8 = core.island_make_u8(owner, 1)
                return bytes[0]
            case Inner.empty:
                return 0
        return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64))
        return take(value)
`

func guardedViewWriteSourceV2(t *testing.T) string {
	t.Helper()
	source := strings.Replace(
		guardedViewSourceV2,
		"let bytes: []u8 = core.island_make_u8(owner, 1)\n                return bytes[0]",
		"var bytes: []u8 = core.island_make_u8(owner, 1)\n                bytes[0] = 7\n               "+
			" return bytes[0]",
		1,
	)
	if source == guardedViewSourceV2 {
		t.Fatal("write/read source replacement failed")
	}
	return source
}

func TestGuardedConsumedParamLiveViewNeedsPhysicalCleanupV2(t *testing.T) {
	file, err := frontend.ParseFile([]byte(guardedViewSourceV2), "guarded-view.tetra")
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
	_, err = LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGuardedConsumedParamLiveViewWriteReadLowerV2(t *testing.T) {
	file, err := frontend.ParseFile([]byte(guardedViewWriteSourceV2(t)), "guarded-view-write.tetra")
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
	if _, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedConsumedParamLiveViewMixedHeapLowerV2(t *testing.T) {
	source := strings.NewReplacer(
		"case held(island)", "case held(island, []u8)",
		"case Inner.held(owner):", "case Inner.held(owner, heap):",
		"Inner.held(core.island_new(64))", "Inner.held(core.island_new(64), core.make_u8(3))",
	).Replace(guardedViewWriteSourceV2(t))
	file, err := frontend.ParseFile([]byte(source), "guarded-view-mixed.tetra")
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
	if _, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedViewPhysicalProofV2(t *testing.T) {
	guardedViewPhysicalProofV2(t, guardedViewWriteSourceV2(t))
}

func TestGuardedViewMixedPhysicalProofV2(t *testing.T) {
	source := strings.NewReplacer(
		"case held(island)", "case held(island, []u8)",
		"case Inner.held(owner):", "case Inner.held(owner, heap):",
		"Inner.held(core.island_new(64))", "Inner.held(core.island_new(64), core.make_u8(3))",
	).Replace(guardedViewWriteSourceV2(t))
	guardedViewPhysicalProofV2(t, source)
}

func TestGuardedViewOtherArmHeapPhysicalProofV2(t *testing.T) {
	source := strings.NewReplacer(
		"case empty", "case spare([]u8)",
		"case Inner.empty:", "case Inner.spare(heap):",
	).Replace(guardedViewWriteSourceV2(t))
	guardedViewPhysicalProofV2(t, source)
}

func guardedViewPhysicalProofV2(t *testing.T, source string) {
	fn, releaseFn := guardedViewPhysicalFixtureV2(t, source)
	count := 0
	for i, instr := range fn.Instrs {
		if instr.Kind != ir.IRDropOwned {
			continue
		}
		binding := releaseFn.bindings[instr.ReleasePlan.BindingID]
		if binding.guardedParam == nil {
			continue
		}
		count++
		if !releaseFn.guardedConsumedParamCleanupPhysicalV2(fn, i, binding) {
			t.Fatalf("guarded cleanup %d lost exact physical proof", i)
		}
	}
	if count < 3 {
		t.Fatalf("guarded cleanup sites=%d, want at least 3", count)
	}
}

func guardedViewPhysicalFixtureV2(
	t *testing.T,
	source string,
) (ir.IRFunc, *canonicalReleaseFunction) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "guarded-view-probe.tetra")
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
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	var take semantics.CheckedFunc
	var takePLIR plir.Function
	var takePlan allocplan.FunctionPlan
	for _, candidate := range checked.Funcs {
		if candidate.Name == "take" {
			take = candidate
		}
	}
	for _, candidate := range program.Funcs {
		if candidate.Name == "take" {
			takePLIR = candidate
		}
	}
	for _, candidate := range state.Plan.Functions {
		if candidate.Name == "take" {
			takePlan = candidate
		}
	}
	releaseFn, err := buildCanonicalReleaseFunction(
		take,
		takePLIR,
		takePlan,
		state.Plan,
		checked.Types,
	)
	if err != nil {
		t.Fatal(err)
	}
	fn, err := lowerCheckedFuncWithOptions(take, checked.Types,
		checked.ReleaseDescriptors, checked.FuncSigs, nil,
		typedTaskStagedTarget{}, nil, nil, nil, nil,
		Options{Target: "linux-x64", CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI: true}, releaseFn,
		allocationPlanByFunction(state.Plan)["take"],
		corerangeproof.CallBoundaryLenProof{},
		corerangeproof.HelperSummaryProof{},
		corerangeproof.HelperOffsetProof{})
	if err != nil {
		t.Fatal(err)
	}
	return fn, releaseFn
}

func TestGuardedViewCheckedPhysicalMutationsV2(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*ir.IRFunc)
	}{
		{"changed-write-value", func(fn *ir.IRFunc) { fn.Instrs[20].Imm = 8 }},
		{"wrong-make-length", func(fn *ir.IRFunc) { fn.Instrs[11].Imm = 0 }},
		{"wrong-allocation-id", func(fn *ir.IRFunc) { fn.Instrs[12].Name = "other" }},
		{"wrong-root-token", func(fn *ir.IRFunc) { fn.Instrs[15].Local = fn.Instrs[9].Local }},
		{"wrong-view-read", func(fn *ir.IRFunc) { fn.Instrs[22].Local = fn.Instrs[9].Local }},
		{"wrong-clear-order", func(fn *ir.IRFunc) {
			fn.Instrs[33], fn.Instrs[35] = fn.Instrs[35], fn.Instrs[33]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn, releaseFn := guardedViewPhysicalFixtureV2(t, guardedViewWriteSourceV2(t))
			shape := releaseFn.guardedView
			dropIndex := -1
			for index, instr := range fn.Instrs {
				if instr.Kind == ir.IRDropOwned && instr.ReleasePlan.PlanID == shape.viewDropPlanID {
					dropIndex = index
				}
			}
			if dropIndex < 0 {
				t.Fatal("missing active view Drop")
			}
			tc.mutate(&fn)
			if releaseFn.guardedConsumedViewPhysicalV2(
				fn, dropIndex, releaseFn.bindings[shape.bindingID],
			) {
				t.Fatal("changed checked source/view relation passed physical proof")
			}
		})
	}
}

func TestGuardedViewCleanupPreservesNonmatchingRegistryV2(t *testing.T) {
	fn, releaseFn := guardedViewPhysicalFixtureV2(t, guardedViewWriteSourceV2(t))
	shape := releaseFn.guardedView
	binding := releaseFn.bindings[shape.bindingID]
	var ref ir.IRReleasePlanRefV1
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned && instr.ReleasePlan.PlanID == shape.viewDropPlanID {
			ref = instr.ReleasePlan
		}
	}
	if ref.PlanID == "" {
		t.Fatal("missing checked view release")
	}
	shape.viewCleared = false
	shape.viewDropPlanID = ""
	spareBase, spareToken := fn.LocalSlots+2, fn.LocalSlots+4
	l := &lowerer{
		canonicalRelease: releaseFn,
		types:            releaseFn.types,
		locals: map[string]semantics.LocalInfo{
			shape.viewName: {Base: shape.viewLocal, SlotCount: 2, TypeName: "[]u8"},
			"spare":        {Base: spareBase, SlotCount: 2, TypeName: "[]u8"},
		},
		islandSliceLocals: map[string]string{
			shape.viewName: binding.localName, "spare": "unrelated-owner",
		},
		islandSliceOwnerTokens: map[string]int{
			shape.viewName: shape.viewTokenLocal, "spare": spareToken,
		},
		islandLocalAliases: map[string]string{shape.ownerName: binding.localName},
	}
	if err := l.emitGuardedConsumedViewIslandDropV2(binding, ref, frontend.Position{}); err != nil {
		t.Fatal(err)
	}
	if _, found := l.islandSliceLocals[shape.viewName]; found {
		t.Fatal("matching view was not invalidated")
	}
	if l.islandSliceLocals["spare"] != "unrelated-owner" ||
		l.islandSliceOwnerTokens["spare"] != spareToken {
		t.Fatal("nonmatching view registry was changed")
	}
	for _, instr := range l.instrs {
		if instr.Kind == ir.IRStoreLocal &&
			(instr.Local == spareBase || instr.Local == spareBase+1 || instr.Local == spareToken) {
			t.Fatal("nonmatching view storage was cleared")
		}
	}
}

func TestGuardedViewUnprovedSecondViewRefusedV2(t *testing.T) {
	source := strings.Replace(
		guardedViewSourceV2,
		"let bytes: []u8 = core.island_make_u8(owner, 1)\n                return bytes[0]",
		"let bytes: []u8 = core.island_make_u8(owner, 1)\n                let second: []u8 = "+
			"core.island_make_u8(owner, 1)\n                return bytes[0]",
		1,
	)
	if source == guardedViewSourceV2 {
		t.Fatal("second view source replacement failed")
	}
	file, err := frontend.ParseFile([]byte(source), "guarded-view-second.tetra")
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
	if _, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	}); err == nil || !strings.Contains(err.Error(), "guarded consumed parameter") {
		t.Fatalf("unproved second view was admitted: %v", err)
	}
}
