package memorypipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/loweringevidence"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const loopCurrentOwnerPipelineSourceV1 = `enum Inner:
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

func loopCurrentOwnerCheckedPipelineV1(
	t *testing.T,
	source string,
) (*semantics.CheckedProgram, *State) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-current-owner.tetra")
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
	return checked, state
}

func TestLoopCurrentOwnerPhiV1GenuinePlanMirrorAndPhysicalRefusal(t *testing.T) {
	for _, test := range []struct {
		name, source string
		ordinal      int32
	}{
		{"held-last", loopCurrentOwnerPipelineSourceV1, 1},
		{"held-first", strings.Replace(loopCurrentOwnerPipelineSourceV1,
			"case empty\n    case held(island)", "case held(island)\n    case empty", 1), 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, state := loopCurrentOwnerCheckedPipelineV1(t, test.source)
			if len(state.Plan.LoopCurrentOwnerPhisV1) != 1 {
				t.Fatalf("Plan loop rows = %d, want 1", len(state.Plan.LoopCurrentOwnerPhisV1))
			}
			row := state.Plan.LoopCurrentOwnerPhisV1[0]
			if row.Source.Module != "" {
				t.Fatalf("unnamed checked source module = %q, want empty", row.Source.Module)
			}
			if row.Source.HeldOrdinal != test.ordinal || len(row.Source.Incoming) != 2 ||
				row.Source.Incoming[0].Kind != "entry" || row.Source.Incoming[1].Kind != "backedge" {
				t.Fatalf("Plan lost ordered predecessor selection: %+v", row.Source)
			}
			if err := allocplan.VerifyReleasePlanForProgram(state.Plan, state.PLIR); err != nil {
				t.Fatalf("whole Plan/PLIR replay: %v", err)
			}
			foreign := allocplan.ClonePlan(state.Plan)
			foreign.LoopCurrentOwnerPhisV1[0].Source.Module = "foreign.module"
			foreign.LoopCurrentOwnerPhisV1[0].Digest = ""
			raw, err := json.Marshal(foreign.LoopCurrentOwnerPhisV1[0])
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(raw)
			foreign.LoopCurrentOwnerPhisV1[0].Digest = "loop-current-owner-phi:sha256:" + hex.EncodeToString(
				sum[:],
			)
			if err := allocplan.VerifyReleasePlanForProgram(foreign, state.PLIR); err == nil ||
				!strings.Contains(err.Error(), "plan and checked PLIR rows differ") {
				t.Fatalf("redigested foreign module error = %v, want PLIR replay refusal", err)
			}
			if _, err := state.ModulePlanDigest(row.Source.Module); err != nil {
				t.Fatalf("module Plan digest: %v", err)
			}
			originalPlan, originalGraph, originalPhase := state.Plan, state.Graph, state.Phase
			err = state.ApplyLowering(&ir.IRProgram{}, loweringevidence.Evidence{})
			if err == nil {
				t.Fatal("ApplyLowering accepted a loop without physical evidence")
			}
			if state.Plan != originalPlan || state.Graph != originalGraph || state.Phase != originalPhase {
				t.Fatal("failed lowering published state")
			}
		})
	}
}

func cloneLoopCurrentPLIRProgramV1(prog *plir.Program) *plir.Program {
	copy := *prog
	copy.Funcs = make([]plir.Function, len(prog.Funcs))
	for index, fn := range prog.Funcs {
		copy.Funcs[index] = cloneFunction(fn)
	}
	return &copy
}

func stripLoopCurrentPLIRRowsV1(prog *plir.Program) {
	for index := range prog.Funcs {
		prog.Funcs[index].LoopCurrentOwnerPhisV1 = nil
	}
}

func TestLoopCurrentOwnerPhiV1GenuineReplayMutations(t *testing.T) {
	checked, state := loopCurrentOwnerCheckedPipelineV1(t, loopCurrentOwnerPipelineSourceV1)
	for _, test := range []struct {
		name   string
		change func(*allocplan.Plan)
	}{
		{"missing-plan-row", func(plan *allocplan.Plan) { plan.LoopCurrentOwnerPhisV1 = nil }},
		{"duplicate-plan-row", func(plan *allocplan.Plan) {
			plan.LoopCurrentOwnerPhisV1 = append(plan.LoopCurrentOwnerPhisV1,
				allocplan.CloneLoopCurrentOwnerPhiPlanV1(plan.LoopCurrentOwnerPhisV1[0]))
		}},
		{"missing-function-plan", func(plan *allocplan.Plan) {
			for index, fn := range plan.Functions {
				if fn.Name == "step" {
					plan.Functions = append(plan.Functions[:index], plan.Functions[index+1:]...)
					return
				}
			}
			t.Fatal("missing step function plan fixture")
		}},
		{"missing-current-binding", func(plan *allocplan.Plan) {
			for index := range plan.Functions {
				if plan.Functions[index].Name == "step" {
					plan.Functions[index].ReleaseBindings = nil
					return
				}
			}
			t.Fatal("missing step function plan fixture")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan := allocplan.ClonePlan(state.Plan)
			test.change(plan)
			if err := allocplan.VerifyLoopCurrentOwnerPhiForPLIRV1(plan, state.PLIR); err == nil {
				t.Fatal("mutated Plan passed exact PLIR row replay")
			}
		})
	}

	program := cloneLoopCurrentPLIRProgramV1(state.PLIR)
	stripLoopCurrentPLIRRowsV1(program)
	if err := allocplan.VerifyLoopCurrentOwnerPhiForPLIRV1(state.Plan, program); err == nil {
		t.Fatal("stripped PLIR row passed Plan replay")
	}
	if err := plir.VerifyProgram(program); err == nil {
		t.Fatal("row-stripped synthetic loop PLIR passed upstream program verification")
	}
	rebuilt, err := Build(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("fresh canonical checked-source Build: %v", err)
	}
	rows, err := plir.CheckedLoopCurrentOwnerPhisV1(rebuilt.PLIR)
	if err != nil || len(rows) != 1 || len(rebuilt.Plan.LoopCurrentOwnerPhisV1) != 1 {
		t.Fatalf("fresh canonical Build lost checked loop row: PLIR rows=%d Plan rows=%d err=%v",
			len(rows), len(rebuilt.Plan.LoopCurrentOwnerPhisV1), err)
	}
	state.PLIR = program
	state.Plan = allocplan.ClonePlan(state.Plan)
	state.Plan.LoopCurrentOwnerPhisV1 = nil
	if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
		t.Fatal("both exported row slices erased the private refusal")
	}
	if _, err := state.ModulePlanDigest(""); err == nil {
		t.Fatal("both removed rows passed module digest with private source latch")
	}
}

func TestLoopCurrentOwnerPhiV1GenuineIncrementalRemint(t *testing.T) {
	checked, previous := loopCurrentOwnerCheckedPipelineV1(t, loopCurrentOwnerPipelineSourceV1)
	key := ""
	for index := range previous.PLIR.Funcs {
		fn := &previous.PLIR.Funcs[index]
		if fn.Name != "step" {
			continue
		}
		key = functionKey(*fn)
		fn.LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID = "stale"
	}
	if key == "" {
		t.Fatal("missing checked step")
	}
	previous.functionDigests[key] = "stale-cached-digest"
	rebuilt, err := BuildIncremental(checked, Options{Target: "linux-x64"}, previous, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rebuilt.functionDigests[key] == "stale-cached-digest" ||
		len(rebuilt.Plan.LoopCurrentOwnerPhisV1) != 1 ||
		rebuilt.Plan.LoopCurrentOwnerPhisV1[0].Source.Incoming[1].BindingID == "stale" {
		t.Fatal("incremental candidate reused stale PLIR row or function digest")
	}
	if err := allocplan.VerifyReleasePlanForProgram(rebuilt.Plan, rebuilt.PLIR); err != nil {
		t.Fatalf("fresh incremental Plan/PLIR replay: %v", err)
	}
}

func loopCurrentOwnerDigestFunctionV1() plir.Function {
	return plir.Function{
		Module: "app", Name: "step",
		LoopCurrentOwnerPhisV1: []plir.LoopCurrentOwnerPhiV1{{
			Schema: plir.LoopCurrentOwnerPhiSchemaV1,
			Module: "app", FunctionID: "step", WhileSource: "app.tetra:9:1",
			GuardIDs: []string{"held"},
			Incoming: []plir.LoopCurrentOwnerPhiIncomingV1{
				{Kind: "entry", BindingID: "g0"},
				{Kind: "backedge", BindingID: "g1"},
			},
		}},
	}
}

func TestLoopCurrentOwnerPhiV1FunctionCloneAndIncrementalDigest(t *testing.T) {
	withRow := loopCurrentOwnerDigestFunctionV1()
	cloned := cloneFunction(withRow)
	cloned.LoopCurrentOwnerPhisV1[0].GuardIDs[0] = "changed"
	cloned.LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID = "wrong"
	if withRow.LoopCurrentOwnerPhisV1[0].GuardIDs[0] != "held" ||
		withRow.LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID != "g1" {
		t.Fatal("PLIR function clone aliases loop row")
	}

	key := functionKey(withRow)
	previous := &State{
		PLIR:            &plir.Program{Funcs: []plir.Function{withRow}},
		functionDigests: map[string]string{key: "cached-old-digest"},
	}
	current := &plir.Program{Funcs: []plir.Function{withRow}}
	digests, err := incrementalPLIRFunctionDigests(current, previous, nil)
	if err != nil {
		t.Fatal(err)
	}
	if digests[key] == "cached-old-digest" {
		t.Fatal("row-bearing function reused cached digest")
	}
	withoutRow := withRow
	withoutRow.LoopCurrentOwnerPhisV1 = nil
	digests, err = incrementalPLIRFunctionDigests(
		&plir.Program{Funcs: []plir.Function{withoutRow}}, previous, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if digests[key] == "cached-old-digest" {
		t.Fatal("removed row reused cached digest")
	}
	previous.PLIR = &plir.Program{Funcs: []plir.Function{withoutRow}}
	digests, err = incrementalPLIRFunctionDigests(
		&plir.Program{Funcs: []plir.Function{withoutRow}}, previous, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if digests[key] != "cached-old-digest" {
		t.Fatal("no-row unchanged function lost existing cache behavior")
	}
	previous.loopCurrentOwnerPhiV1 = true
	digests, err = incrementalPLIRFunctionDigests(
		&plir.Program{Funcs: []plir.Function{withoutRow}}, previous, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if digests[key] == "cached-old-digest" {
		t.Fatal("private checked-loop latch did not invalidate erased public rows")
	}
	raw, err := json.Marshal(withoutRow)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "loop_current_owner_phis_v1") {
		t.Fatalf("no-row function added loop field: %s", raw)
	}
}

func TestLoopCurrentOwnerPhiV1RefusalIsEarlyAndSurvivesPublicSliceRemoval(t *testing.T) {
	row := loopCurrentOwnerDigestFunctionV1().LoopCurrentOwnerPhisV1[0]
	for _, test := range []struct {
		name  string
		state State
	}{
		{"private-latch", State{loopCurrentOwnerPhiV1: true}},
		{
			"retained-PLIR",
			State{
				PLIR: &plir.Program{
					Funcs: []plir.Function{{LoopCurrentOwnerPhisV1: []plir.LoopCurrentOwnerPhiV1{row}}},
				},
			},
		},
		{
			"retained-Plan",
			State{Plan: &allocplan.Plan{LoopCurrentOwnerPhisV1: []allocplan.LoopCurrentOwnerPhiPlanV1{{}}}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := test.state
			state.Phase = PhasePlanned
			if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
				t.Fatal("loop row did not refuse")
			}
			originalPlan, originalPLIR := state.Plan, state.PLIR
			err := state.ApplyLowering(&ir.IRProgram{}, loweringevidence.Evidence{})
			if err == nil {
				t.Fatal("ApplyLowering accepted an unsealed loop State")
			}
			if state.Phase != PhasePlanned || state.Plan != originalPlan || state.PLIR != originalPLIR {
				t.Fatal("failed lowering changed State")
			}
		})
	}
	state := State{
		Phase:                 PhasePlanned,
		loopCurrentOwnerPhiV1: true,
		PLIR: &plir.Program{
			Funcs: []plir.Function{{LoopCurrentOwnerPhisV1: []plir.LoopCurrentOwnerPhiV1{row}}},
		},
		Plan: &allocplan.Plan{LoopCurrentOwnerPhisV1: []allocplan.LoopCurrentOwnerPhiPlanV1{{}}},
	}
	copy := state
	copy.PLIR = &plir.Program{}
	copy.Plan = &allocplan.Plan{}
	if err := copy.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
		t.Fatal("removing both exported row slices erased private refusal")
	}
	if err := (&State{}).RefuseLoopCurrentOwnerPhysicalV1(); err != nil {
		t.Fatalf("no-row State was refused: %v", err)
	}
}
