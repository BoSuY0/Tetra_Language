package memorypipeline

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/loweringevidence"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const guardedViewSealCheckedSourceV3 = `enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                var first: []u8 = core.island_make_u8(owner, 1)
                var second: []u8 = core.island_make_u8(owner, 1)
                first[0] = 3
                second[0] = 4
                if fail:
                    throw Failure.bad
                return second[0]
            case Inner.empty:
                return 0
        return 0
func main() -> Int:
    return 0
`

// This fixture tests the State-owned seal mechanics only. It does not mint
// lowering authority or substitute for checked PLIR and physical IR replay.
func syntheticGuardedViewSealStateV3(t *testing.T) (*State, *ir.IRProgram) {
	t.Helper()
	plan := &allocplan.Plan{
		GuardedConsumeViewCFGV3: []allocplan.GuardedConsumeViewCFGV3{{}},
		Functions: []allocplan.FunctionPlan{{Name: "take", Allocations: []allocplan.Allocation{{
			ID: "explicit", ExplicitIslandHandleParamSlotKnown: true,
			ExplicitIslandHandleParamSlot: 2,
		}}}},
	}
	program := &plir.Program{Funcs: []plir.Function{{
		Name: "take", Module: "main", Ops: []plir.Operation{{ID: "checked-op"}},
	}}}
	irProgram := &ir.IRProgram{MainIndex: 1, MainName: "main", Funcs: []ir.IRFunc{
		{
			Name: "take",
			OwnedParams: []ir.IROwnedParam{{
				Guards: []ir.IRIslandResultGuardV2{{Slot: 1}},
			}},
			Instrs: []ir.IRInstr{{Kind: ir.IRStrLit, Str: []byte("owner")}},
		},
		{Name: "main", Instrs: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 0}}},
	}}
	planWire, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	plirWire, err := json.Marshal(program)
	if err != nil {
		t.Fatal(err)
	}
	retainedPlan, retainedPlanWire, err := deepCopyGuardedViewPlanV3(plan)
	if err != nil || !bytes.Equal(retainedPlanWire, planWire) {
		t.Fatal(err)
	}
	var retainedPLIR plir.Program
	if err := json.Unmarshal(plirWire, &retainedPLIR); err != nil {
		t.Fatal(err)
	}
	protectedWire, err := json.Marshal(irProgram.Funcs[0])
	if err != nil {
		t.Fatal(err)
	}
	var protectedCopy ir.IRFunc
	if err := json.Unmarshal(protectedWire, &protectedCopy); err != nil {
		t.Fatal(err)
	}
	graph := memoryfacts.NewGraph("synthetic-v3-seal")
	if err := graph.AdvanceTo(memoryfacts.StageLowering); err != nil {
		t.Fatal(err)
	}
	graphSnapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	state := &State{Plan: plan, PLIR: program, Graph: graph, Phase: PhaseLowered}
	state.guardedViewSealV3 = &guardedConsumeViewSealV3{
		planPointer: plan, plirPointer: program, graphPointer: graph,
		planCopy: retainedPlan, plirCopy: &retainedPLIR,
		planWire: planWire, plirWire: plirWire,
		graphDigest: graphSnapshot.Digest(), graphStage: graph.CurrentStage(),
		mainIndex: irProgram.MainIndex, mainName: irProgram.MainName,
		functionOrder:      []string{"take", "main"},
		protectedFunctions: map[string][]byte{"take": protectedWire},
		protectedCopies:    map[string]ir.IRFunc{"take": protectedCopy},
	}
	return state, irProgram
}

func TestGuardedViewSealRefusesUnknownPrivateState(t *testing.T) {
	type unknown struct{ collectionFieldCleanupsV1 []int }
	value := reflect.ValueOf(unknown{[]int{1}})
	if _, err := deepCloneGuardedViewValueV3(value, nil); err == nil ||
		!strings.Contains(err.Error(), "unexported V3 PLIR field") {
		t.Fatalf("seal clone accepted an unknown private layout: %v", err)
	}
}

func TestGuardedConsumeViewOptimizerTicketUnavailableWithoutPhysicalSealV3(t *testing.T) {
	state := &State{
		Plan:  &allocplan.Plan{GuardedConsumeViewCFGV3: []allocplan.GuardedConsumeViewCFGV3{{}}},
		Phase: PhaseLowered,
		Graph: memoryfacts.NewGraph("unsealed-v3"),
	}
	if ticket, err := state.GuardedConsumeViewOptimizerTicketV3(); err == nil || ticket != nil {
		t.Fatalf("unsealed guarded source got ticket=%v, error=%v", ticket, err)
	}
	if err := state.SkipOptimization(); err == nil {
		t.Fatal("legacy optimization accepted an unsealed guarded source")
	}
	ordinary := &State{Plan: &allocplan.Plan{}, Phase: PhaseLowered}
	if ticket, err := ordinary.GuardedConsumeViewOptimizerTicketV3(); err != nil || ticket != nil {
		t.Fatalf("ordinary plan got ticket=%v, error=%v", ticket, err)
	}
}

func TestGuardedConsumeViewOptimizerDeepCopiesFullSourcesV3(t *testing.T) {
	t.Run("physical-plan-nested-live-sets", func(t *testing.T) {
		plan := &allocplan.Plan{
			GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{
				{Terminals: []allocplan.GuardedConsumeViewPhysicalTerminalV3{{
					LiveViewSets: [][]string{{"first", "second"}},
				}}},
			},
		}
		copy, wire, err := deepCopyGuardedViewPlanV3(plan)
		if err != nil {
			t.Fatal(err)
		}
		plan.GuardedConsumeViewPhysicalV3[0].Terminals[0].LiveViewSets[0][0] = "changed"
		retained, err := json.Marshal(copy)
		if err != nil || !bytes.Equal(retained, wire) {
			t.Fatal("private Plan copy aliases nested live-view sets")
		}
	})
	t.Run("plan-fields-omitted-from-json", func(t *testing.T) {
		plan := &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
			Name: "take", Allocations: []allocplan.Allocation{{
				ID: "explicit", ExplicitIslandHandleParamSlotKnown: true,
				ExplicitIslandHandleParamSlot: 2,
			}},
		}}}
		copy, wire, err := deepCopyGuardedViewPlanV3(plan)
		if err != nil {
			t.Fatal(err)
		}
		plan.Functions[0].Allocations[0].ExplicitIslandHandleParamSlotKnown = false
		plan.Functions[0].Allocations[0].ExplicitIslandHandleParamSlot = 7
		changedWire, err := json.Marshal(plan)
		if err != nil || !bytes.Equal(changedWire, wire) {
			t.Fatal("omitted-field adversary unexpectedly changed the JSON wire")
		}
		if reflect.DeepEqual(plan, copy) ||
			!copy.Functions[0].Allocations[0].ExplicitIslandHandleParamSlotKnown ||
			copy.Functions[0].Allocations[0].ExplicitIslandHandleParamSlot != 2 {
			t.Fatal("typed Plan copy lost an omitted explicit-Island handle field")
		}
	})
	t.Run("whole-ir-function-nested-fields", func(t *testing.T) {
		fn := &ir.IRFunc{
			Name: "take", ParamScalarKinds: []ir.IRScalarKindV1{ir.IRScalarI32V1},
			OwnedParams: []ir.IROwnedParam{{
				Guards: []ir.IRIslandResultGuardV2{{Slot: 1}},
			}},
			Instrs: []ir.IRInstr{{
				Kind: ir.IRStrLit, Str: []byte("bytes"),
				GuardedConsumeTransportV2: ir.IRGuardedConsumeTransportV2{
					Tokens: []ir.IRGuardedConsumeTokenV2{{Slot: 1}},
				},
				IslandResultPlansV2: []ir.IRIslandResultPlanV2{{
					Guards: []ir.IRIslandResultGuardV2{{Slot: 2}},
				}},
				CollectionSlotOffsets: []uint32{8},
				AsyncSuspendPoint: ir.IRAsyncSuspendPointV1{
					ReleaseBindings: []ir.IRAsyncFrameReleaseBindingV1{{
						TokenLocals: []int{3}, LiveStateLocals: []int{4},
					}},
				},
			}},
		}
		copy, wire, err := deepCopyGuardedViewJSONV3(fn)
		if err != nil {
			t.Fatal(err)
		}
		fn.ParamScalarKinds[0] = ir.IRScalarI64V1
		fn.OwnedParams[0].Guards[0].Slot = 7
		fn.Instrs[0].Str[0] = 'X'
		fn.Instrs[0].GuardedConsumeTransportV2.Tokens[0].Slot = 8
		fn.Instrs[0].IslandResultPlansV2[0].Guards[0].Slot = 9
		fn.Instrs[0].CollectionSlotOffsets[0] = 16
		fn.Instrs[0].AsyncSuspendPoint.ReleaseBindings[0].TokenLocals[0] = 10
		fn.Instrs[0].AsyncSuspendPoint.ReleaseBindings[0].LiveStateLocals[0] = 11
		retained, err := json.Marshal(copy)
		if err != nil || !bytes.Equal(retained, wire) {
			t.Fatal("private IRFunc copy aliases a nested physical field")
		}
	})
}

func TestGuardedConsumeViewOptimizerCheckedSourceNeedsPhysicalEvidenceV3(t *testing.T) {
	file, err := frontend.ParseFile([]byte(guardedViewSealCheckedSourceV3),
		"guarded-view-seal.tetra")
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
	state, err := Build(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Plan.GuardedConsumeViewCFGV3) != 1 {
		t.Fatalf("checked V3 source rows=%d, want one", len(state.Plan.GuardedConsumeViewCFGV3))
	}
	if _, _, err := deepCopyGuardedViewPlanV3(state.Plan); err != nil {
		t.Fatalf("checked V3 Plan cannot be independently retained: %v", err)
	}
	plirCopy, plirWire, err := deepCopyGuardedViewPLIRV3(state.PLIR)
	if err != nil {
		t.Fatalf("checked V3 PLIR cannot be independently retained: %v", err)
	}
	plan, graph := state.Plan, state.Graph
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	err = state.ApplyLowering(&ir.IRProgram{Funcs: []ir.IRFunc{{Name: "take"}}},
		loweringevidence.Evidence{})
	if err == nil || !strings.Contains(err.Error(), "physical") {
		t.Fatalf("missing V3 physical evidence error=%v", err)
	}
	after, err := graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if state.Plan != plan || state.Graph != graph || state.Phase != PhasePlanned ||
		state.guardedViewSealV3 != nil || snapshot.Digest() != after.Digest() {
		t.Fatal("failed V3 lowering published Plan, Graph, phase, or optimizer seal")
	}
	for index := range state.PLIR.Funcs {
		fn := &state.PLIR.Funcs[index]
		if fn.Name != "take" {
			continue
		}
		if len(fn.GuardedViewPatternAliasesV3) != 1 || fn.Summary == nil ||
			len(fn.Summary.ParamNames) == 0 {
			t.Fatal("checked V3 PLIR lacks required nested clone adversaries")
		}
		fn.GuardedViewPatternAliasesV3[0].OwnerDefinitionV3 = "changed-owner"
		fn.Summary.ParamNames[0] = "changed-parameter"
		changedInput := false
		for op := range fn.Ops {
			if len(fn.Ops[op].Inputs) == 0 {
				continue
			}
			fn.Ops[op].Inputs[0] = "changed-input"
			changedInput = true
			break
		}
		if !changedInput {
			t.Fatal("checked V3 PLIR has no nested operation input")
		}
		retained, err := json.Marshal(plirCopy)
		if err != nil || !bytes.Equal(retained, plirWire) {
			t.Fatal("typed V3 PLIR clone aliases checked binder, summary, or operation")
		}
		return
	}
	t.Fatal("checked V3 PLIR lacks take function")
}

func TestGuardedConsumeViewOptimizerCheckedSourceMintsPhysicalSealV3(t *testing.T) {
	file, err := frontend.ParseFile([]byte(guardedViewSealCheckedSourceV3),
		"guarded-view-seal.tetra")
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
	state, err := Build(checked, Options{Target: "linux-x64"})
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
	if len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatalf("canonical V3 lower evidence rows=%d, want one",
			len(result.Evidence.GuardedConsumeViewPhysicalV3))
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatalf("genuine checked-source V3 ApplyLowering: %v", err)
	}
	if state.Phase != PhaseLowered || len(state.Plan.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatal("genuine V3 lower evidence was not published once")
	}
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil || ticket == nil {
		t.Fatalf("genuine V3 optimizer ticket=%v, error=%v", ticket, err)
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("genuine protected V3 program changed before optimization: %v", err)
	}
	if protects, err := ticket.ProtectsFunction("take"); err != nil || !protects {
		t.Fatalf("genuine V3 take protection=%t, error=%v", protects, err)
	}
	if protects, err := ticket.ProtectsFunction("main"); err != nil || protects {
		t.Fatalf("ordinary main protection=%t, error=%v", protects, err)
	}
}

func TestGuardedConsumeViewOptimizerSyntheticSealV3(t *testing.T) {
	t.Run("exact-program-and-unprotected-change", func(t *testing.T) {
		state, program := syntheticGuardedViewSealStateV3(t)
		ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
		if err != nil || ticket == nil {
			t.Fatalf("synthetic seal ticket=%v, error=%v", ticket, err)
		}
		if err := ticket.VerifyProgram(program); err != nil {
			t.Fatalf("unchanged protected function: %v", err)
		}
		if protects, err := ticket.ProtectsFunction("take"); err != nil || !protects {
			t.Fatalf("protected function=%t, error=%v", protects, err)
		}
		if protects, err := ticket.ProtectsFunction("main"); err != nil || protects {
			t.Fatalf("ordinary function=%t, error=%v", protects, err)
		}
		program.Funcs[1].Instrs[0].Imm = 7
		if err := ticket.VerifyProgram(program); err != nil {
			t.Fatalf("ordinary function optimization rejected: %v", err)
		}
	})
	for _, mutation := range []struct {
		name   string
		change func(*State, *ir.IRProgram)
	}{
		{"nested-guard", func(_ *State, program *ir.IRProgram) {
			program.Funcs[0].OwnedParams[0].Guards[0].Slot = 2
		}},
		{"nested-instruction-bytes", func(_ *State, program *ir.IRProgram) {
			program.Funcs[0].Instrs[0].Str[0] = 'X'
		}},
		{"missing-function", func(_ *State, program *ir.IRProgram) {
			program.Funcs = program.Funcs[:1]
		}},
		{"reordered-functions", func(_ *State, program *ir.IRProgram) {
			program.Funcs[0], program.Funcs[1] = program.Funcs[1], program.Funcs[0]
		}},
		{"duplicate-function", func(_ *State, program *ir.IRProgram) {
			program.Funcs[1].Name = program.Funcs[0].Name
		}},
		{"coherent-main-swap", func(_ *State, program *ir.IRProgram) {
			program.MainIndex, program.MainName = 0, "take"
		}},
		{"plan-mutation", func(state *State, _ *ir.IRProgram) {
			state.Plan.GuardedConsumeViewCFGV3 = append(
				state.Plan.GuardedConsumeViewCFGV3, allocplan.GuardedConsumeViewCFGV3{})
		}},
		{"omitted-handle-slot-known", func(state *State, _ *ir.IRProgram) {
			state.Plan.Functions[0].Allocations[0].ExplicitIslandHandleParamSlotKnown = false
		}},
		{"omitted-handle-slot", func(state *State, _ *ir.IRProgram) {
			state.Plan.Functions[0].Allocations[0].ExplicitIslandHandleParamSlot = 3
		}},
		{"plir-mutation", func(state *State, _ *ir.IRProgram) {
			state.PLIR.Funcs[0].Ops[0].ID = "changed-op"
		}},
		{"plan-replacement", func(state *State, _ *ir.IRProgram) {
			state.Plan = allocplan.ClonePlan(state.Plan)
		}},
		{"plir-replacement", func(state *State, _ *ir.IRProgram) {
			copy := *state.PLIR
			state.PLIR = &copy
		}},
		{"graph-replacement", func(state *State, _ *ir.IRProgram) {
			state.Graph = state.Graph.Clone()
		}},
		{"graph-content-change", func(state *State, _ *ir.IRProgram) {
			if _, err := state.Graph.AddFact(memoryfacts.Fact{
				ID: "coherent-change", SourceStage: memoryfacts.StageLowering,
				Claim:           "coherent_test_fact",
				ProvenanceClass: memoryfacts.ProvenanceSafeOwned,
				UnsafeClass:     memoryfacts.UnsafeSafe,
				ValidationState: memoryfacts.ValidationNotRun,
				CostClass:       memoryfacts.CostConservativeFallback,
			}); err != nil {
				panic(err)
			}
		}},
		{"graph-stage-change", func(state *State, _ *ir.IRProgram) {
			if err := state.Graph.AdvanceTo(memoryfacts.StageOptimization); err != nil {
				panic(err)
			}
		}},
		{"phase-forgery", func(state *State, _ *ir.IRProgram) {
			state.Phase = PhaseOptimized
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			state, program := syntheticGuardedViewSealStateV3(t)
			ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
			if err != nil {
				t.Fatal(err)
			}
			mutation.change(state, program)
			if err := ticket.VerifyProgram(program); err == nil {
				t.Fatal("changed source, function inventory, or protected body kept ticket")
			}
		})
	}
}

func TestGuardedConsumeViewOptimizerPrecommitPhaseForgeryV3(t *testing.T) {
	state, program := syntheticGuardedViewSealStateV3(t)
	state.Phase = PhaseOptimized
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(program); err == nil {
		t.Fatal("exported optimized phase bypassed checked commit")
	}
}

func TestGuardedConsumeViewOptimizerSyntheticCommitAtomicityV3(t *testing.T) {
	state, program := syntheticGuardedViewSealStateV3(t)
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil {
		t.Fatal(err)
	}
	beforeGraph := state.Graph
	before, err := state.Graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	err = state.ApplyOptimizationWithGuardedConsumeViewTicketV3(
		ticket, program, memoryfacts.Delta{
			Stage:      memoryfacts.StageOptimization,
			Invalidate: []memoryfacts.Invalidation{{FactID: "missing-fact"}},
		},
	)
	if err == nil || !strings.Contains(err.Error(), "missing-fact") {
		t.Fatalf("invalid optimization delta error=%v", err)
	}
	after, err := state.Graph.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if state.Graph != beforeGraph || state.Phase != PhaseLowered || after.Digest() != before.Digest() {
		t.Fatal("failed optimization published graph or phase")
	}
	if err := state.SkipOptimizationWithGuardedConsumeViewTicketV3(ticket, program); err != nil {
		t.Fatalf("checked optimization commit: %v", err)
	}
	if state.Phase != PhaseOptimized || state.Graph == beforeGraph {
		t.Fatal("checked commit did not publish optimized graph and phase")
	}
	if err := ticket.VerifyProgram(program); err == nil {
		t.Fatal("lowered-phase ticket replayed after commit")
	}
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(program); err != nil {
		t.Fatalf("post-commit verification: %v", err)
	}
	program.Funcs[0].OwnedParams[0].Guards[0].Slot = 3
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(program); err == nil {
		t.Fatal("post-commit verification accepted changed protected function")
	}
	if err := state.SkipOptimizationWithGuardedConsumeViewTicketV3(ticket, program); err == nil {
		t.Fatal("one-shot optimizer ticket replayed")
	}
}

func TestGuardedConsumeViewOptimizerPostcommitStateMutationsV3(t *testing.T) {
	for _, mutation := range []struct {
		name   string
		change func(*State)
	}{
		{"lowered-phase-replay", func(state *State) { state.Phase = PhaseLowered }},
		{"graph-replacement", func(state *State) { state.Graph = state.Graph.Clone() }},
		{"graph-stage-change", func(state *State) {
			if err := state.Graph.AdvanceTo(memoryfacts.StageValidation); err != nil {
				panic(err)
			}
		}},
		{"graph-content-change", func(state *State) {
			if _, err := state.Graph.AddFact(memoryfacts.Fact{
				ID: "postcommit-change", SourceStage: memoryfacts.StageOptimization,
				Claim:           "coherent_test_fact",
				ProvenanceClass: memoryfacts.ProvenanceSafeOwned,
				UnsafeClass:     memoryfacts.UnsafeSafe,
				ValidationState: memoryfacts.ValidationNotRun,
				CostClass:       memoryfacts.CostConservativeFallback,
			}); err != nil {
				panic(err)
			}
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			state, program := syntheticGuardedViewSealStateV3(t)
			ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
			if err != nil {
				t.Fatal(err)
			}
			if err := state.SkipOptimizationWithGuardedConsumeViewTicketV3(ticket, program); err != nil {
				t.Fatal(err)
			}
			mutation.change(state)
			if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(program); err == nil {
				t.Fatal("changed committed State passed V3 post-optimization verification")
			}
			if err := ticket.VerifyProgram(program); err == nil {
				t.Fatal("committed ticket replayed after State mutation")
			}
		})
	}
}
