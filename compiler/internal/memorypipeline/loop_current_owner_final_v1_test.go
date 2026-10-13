package memorypipeline_test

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
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	optimizer "tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/semantics"
)

const loopFinalCheckedSourceV1 = `enum Inner:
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

func loopFinalCheckedLowerV1(t *testing.T) (*memorypipeline.State, *lower.ProgramResult) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(loopFinalCheckedSourceV1),
		"loop-final-candidate.tetra")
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
	state, err := memorypipeline.Build(checked,
		memorypipeline.Options{Target: "linux-x64"})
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
	if result == nil || result.Program == nil ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("genuine normal lower did not produce one physical loop row")
	}
	return state, result
}

func loopFinalSixPassCandidateV1(t *testing.T) (
	*memorypipeline.State, *lower.ProgramResult,
	*memorypipeline.LoopCurrentOwnerOptimizerTicketV1, memoryfacts.Delta,
) {
	t.Helper()
	state, result := loopFinalCheckedLowerV1(t)
	if err := state.ApplyLoopCurrentOwnerCandidateLoweringV1(
		result.Program, result.Evidence,
	); err != nil {
		t.Fatal(err)
	}
	ticket, err := state.LoopCurrentOwnerOptimizerTicketV1()
	if err != nil || ticket == nil {
		t.Fatalf("genuine one-shot loop ticket = %v, error = %v", ticket, err)
	}
	passes := []optimizer.Pass{
		optimizer.InlineSmallPurePass(),
		optimizer.LICMPureInvariantPass(),
		optimizer.LoopCanonicalizationPass(),
		optimizer.Mem2RegPass(),
		optimizer.BasicScalarPass(),
		optimizer.SCCPPass(),
	}
	report, err := optimizer.NewManager().RunWithOptions(result.Program,
		optimizer.Options{LoopCurrentOwnerV1: ticket}, passes...)
	if err != nil {
		t.Fatalf("genuine loop six-pass optimizer: %v", err)
	}
	if len(report.Passes) != len(passes) {
		t.Fatalf("completed passes = %d, want %d", len(report.Passes), len(passes))
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	return state, result, ticket, report.MemoryDelta
}

func loopFinalCommittedV1(t *testing.T) (*memorypipeline.State, *lower.ProgramResult,
	*memorypipeline.LoopCurrentOwnerFinalCapabilityV1) {
	t.Helper()
	state, result, ticket, delta := loopFinalSixPassCandidateV1(t)
	if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, result.Program, delta,
	); err != nil {
		t.Fatal(err)
	}
	capability, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
	if err != nil || capability == nil {
		t.Fatalf("genuine final capability = %v, error = %v", capability, err)
	}
	return state, result, capability
}

func loopFinalCloneProgramV1(t *testing.T, program *ir.IRProgram) *ir.IRProgram {
	t.Helper()
	wire, err := json.Marshal(program)
	if err != nil {
		t.Fatal(err)
	}
	var copy ir.IRProgram
	if err := json.Unmarshal(wire, &copy); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(program, &copy) {
		t.Fatal("independent IRProgram copy changed a typed field")
	}
	return &copy
}

func TestLoopCurrentOwnerFinalCapabilityV1GenuineSixPassSnapshot(t *testing.T) {
	state, result, capability := loopFinalCommittedV1(t)
	actual := result.Program
	summary := loopFinalCloneProgramV1(t, actual)
	if summary == actual || len(summary.Funcs) == 0 ||
		&summary.Funcs[0].Instrs[0] == &actual.Funcs[0].Instrs[0] {
		t.Fatal("summary program aliases the committed optimizer result")
	}
	if err := capability.VerifyFinalProgramsV1(state.Plan, actual, summary); err != nil {
		t.Fatalf("genuine actual/summary final snapshot: %v", err)
	}
	if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(actual); err != nil {
		t.Fatalf("committed full program: %v", err)
	}
	copy := loopFinalCloneProgramV1(t, actual)
	for index := range actual.Funcs {
		if actual.Funcs[index].Name == "main" {
			actual.Funcs[index].ExportName = "mutated-caller"
		}
	}
	if err := capability.VerifyFinalProgramsV1(state.Plan, actual, summary); err == nil {
		t.Fatal("postcommit ordinary caller mutation retained final authority")
	}
	if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(actual); err == nil {
		t.Fatal("postcommit ordinary caller mutation passed State replay")
	}
	if err := capability.VerifyFinalProgramsV1(state.Plan, copy, summary); err != nil {
		t.Fatalf("byte-identical independent copy lost immutable authority: %v", err)
	}
	summary.Funcs[0].Instrs[0].Imm++
	if err := capability.VerifyFinalProgramsV1(state.Plan, copy, summary); err == nil {
		t.Fatal("mutated independent summary retained final authority")
	}
}

func TestLoopCurrentOwnerFinalCapabilityV1RefusesFailedCommit(t *testing.T) {
	state, result, ticket, delta := loopFinalSixPassCandidateV1(t)
	if _, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program); err == nil {
		t.Fatal("uncommitted optimizer State issued final capability")
	}
	plan, graph, phase := state.Plan, state.Graph, state.Phase
	bad := delta
	bad.Invalidate = []memoryfacts.Invalidation{{FactID: "missing-loop-final-fact"}}
	if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, result.Program, bad,
	); err == nil || !strings.Contains(err.Error(), "missing-loop-final-fact") {
		t.Fatalf("invalid commit delta error = %v", err)
	}
	if state.Plan != plan || state.Graph != graph || state.Phase != phase {
		t.Fatal("failed optimizer commit published State")
	}
	if _, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program); err == nil {
		t.Fatal("failed commit issued final capability")
	}
	if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, nil, delta,
	); err == nil {
		t.Fatal("missing final IRProgram committed optimization")
	}
	if state.Plan != plan || state.Graph != graph || state.Phase != phase {
		t.Fatal("missing program published State")
	}
	if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, result.Program, delta,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program); err != nil {
		t.Fatalf("valid commit failed after rejected attempts: %v", err)
	}
}

func TestLoopCurrentOwnerFinalCapabilityV1GenuineMutations(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*testing.T, *memorypipeline.State, *ir.IRProgram, *ir.IRProgram)
	}{
		{"caller-body", func(_ *testing.T, _ *memorypipeline.State, actual, _ *ir.IRProgram) {
			actual.Funcs[1].Instrs[0].Imm++
		}},
		{"caller-metadata", func(_ *testing.T, _ *memorypipeline.State, actual, _ *ir.IRProgram) {
			actual.Funcs[1].ExportName = "foreign"
		}},
		{"protected-function", func(_ *testing.T, _ *memorypipeline.State, actual, _ *ir.IRProgram) {
			actual.Funcs[0].Instrs[0].Imm++
		}},
		{"function-order", func(_ *testing.T, _ *memorypipeline.State, actual, _ *ir.IRProgram) {
			actual.Funcs[0], actual.Funcs[1] = actual.Funcs[1], actual.Funcs[0]
		}},
		{"duplicate-function", func(_ *testing.T, _ *memorypipeline.State, actual, _ *ir.IRProgram) {
			actual.Funcs[1].Name = actual.Funcs[0].Name
		}},
		{"main-selector", func(_ *testing.T, _ *memorypipeline.State, actual, _ *ir.IRProgram) {
			actual.MainIndex, actual.MainName = 0, "step"
		}},
		{"summary-caller", func(_ *testing.T, _ *memorypipeline.State, _, summary *ir.IRProgram) {
			summary.Funcs[1].ExportName = "foreign"
		}},
		{"plan-content", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.Plan.LoopCurrentOwnerPhysicalV1[0].Module = "foreign"
		}},
		{"plan-pointer", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.Plan = allocplan.ClonePlan(state.Plan)
		}},
		{"plir-source", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.PLIR.Funcs[0].LoopCurrentOwnerPhisV1[0].WhileSource = "foreign"
		}},
		{"graph-pointer", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.Graph = state.Graph.Clone()
		}},
		{"graph-stage", func(t *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			if err := state.Graph.AdvanceTo(memoryfacts.StageValidation); err != nil {
				t.Fatal(err)
			}
		}},
		{"program-id", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.ProgramID = "foreign"
		}},
		{"target", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.Target = "foreign"
		}},
		{"phase", func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
			state.Phase = memorypipeline.PhaseLowered
		}},
		{
			"both-public-rows-stripped",
			func(_ *testing.T, state *memorypipeline.State, _, _ *ir.IRProgram) {
				state.Plan.LoopCurrentOwnerPhisV1 = nil
				state.Plan.LoopCurrentOwnerPhysicalV1 = nil
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result, capability := loopFinalCommittedV1(t)
			if len(result.Program.Funcs) != 2 || result.Program.Funcs[0].Name != "step" ||
				result.Program.Funcs[1].Name != "main" {
				t.Fatal("unexpected genuine function order")
			}
			summary := loopFinalCloneProgramV1(t, result.Program)
			test.change(t, state, result.Program, summary)
			if err := capability.VerifyFinalProgramsV1(state.Plan, result.Program, summary); err == nil {
				t.Fatal("mutated complete final State, actual, or summary kept capability")
			}
			issued, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
			if test.name == "summary-caller" {
				if err != nil || issued == nil {
					t.Fatalf("independent summary changed actual-only issuance: %v", err)
				}
			} else if err == nil {
				t.Fatal("mutated committed State reissued final capability")
			}
		})
	}
}

func TestLoopCurrentOwnerFinalCapabilityV1ZeroForeignAndNoRow(t *testing.T) {
	state, result, capability := loopFinalCommittedV1(t)
	capabilityCopy := *capability
	if err := capabilityCopy.VerifyFinalProgramsV1(
		state.Plan, result.Program, result.Program,
	); err != nil {
		t.Fatalf("immutable copy of the same State capability changed authority: %v", err)
	}
	stateCopy := *state
	if _, err := stateCopy.LoopCurrentOwnerFinalCapabilityV1(result.Program); err == nil {
		t.Fatal("shallow State copy reused the original State's final seal")
	}
	zero := &memorypipeline.LoopCurrentOwnerFinalCapabilityV1{}
	if err := zero.VerifyFinalProgramsV1(state.Plan, result.Program, result.Program); err == nil {
		t.Fatal("zero-value final capability accepted a program")
	}
	foreign := &memorypipeline.State{Plan: allocplan.ClonePlan(state.Plan),
		PLIR: state.PLIR, Graph: state.Graph, Phase: memorypipeline.PhaseOptimized,
		ProgramID: state.ProgramID, Target: state.Target}
	if _, err := foreign.LoopCurrentOwnerFinalCapabilityV1(result.Program); err == nil {
		t.Fatal("caller-built State and copied Plan minted final authority")
	}
	otherState, otherResult, _ := loopFinalCommittedV1(t)
	if err := capability.VerifyFinalProgramsV1(
		otherState.Plan, otherResult.Program, otherResult.Program,
	); err == nil {
		t.Fatal("capability moved to another State and Plan")
	}
	if err := capability.VerifyFinalProgramsV1(
		allocplan.ClonePlan(state.Plan), result.Program, result.Program,
	); err == nil {
		t.Fatal("same-wire caller Plan copy replaced the issuing Plan")
	}
	file, err := frontend.ParseFile([]byte("func main() -> Int:\n    return 0\n"),
		"ordinary-final.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{RequireMain: true,
		CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatal(err)
	}
	ordinary, err := memorypipeline.Build(checked,
		memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if cap, err := ordinary.LoopCurrentOwnerFinalCapabilityV1(
		&ir.IRProgram{},
	); err != nil ||
		cap != nil {
		t.Fatalf("ordinary no-row State capability = %v, error = %v", cap, err)
	}
	ordinary.Plan.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{{}}
	if cap, err := ordinary.LoopCurrentOwnerFinalCapabilityV1(
		&ir.IRProgram{},
	); err == nil ||
		cap != nil {
		t.Fatalf("physical-only caller row capability = %v, error = %v", cap, err)
	}
}

func TestLoopCurrentOwnerFinalCapabilityV1PublicStateLowering(t *testing.T) {
	state, result := loopFinalCheckedLowerV1(t)
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatalf("genuine checked normal lower through public State: %v", err)
	}
	if state.Phase != memorypipeline.PhaseLowered ||
		len(state.Plan.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("public State route did not stage the verified physical row")
	}
	if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
		t.Fatal("public State lowering opened facade/output refusal")
	}
	if ticket, err := state.LoopCurrentOwnerOptimizerTicketV1(); err != nil || ticket == nil {
		t.Fatalf("public State route lost private optimizer seal: ticket=%v err=%v", ticket, err)
	}
	plan, graph := state.Plan, state.Graph
	if err := state.ApplyLowering(result.Program, result.Evidence); err == nil {
		t.Fatal("public State route replayed one-shot lowering")
	}
	if state.Plan != plan || state.Graph != graph || state.Phase != memorypipeline.PhaseLowered {
		t.Fatal("replayed public lowering changed State")
	}
}

func TestLoopCurrentOwnerFinalCapabilityV1PublicLoweringAtomicRefusals(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*memorypipeline.State, *lower.ProgramResult)
	}{
		{"missing-physical-row", func(_ *memorypipeline.State, result *lower.ProgramResult) {
			result.Evidence.LoopCurrentOwnerPhysicalV1 = nil
		}},
		{"duplicate-physical-row", func(_ *memorypipeline.State, result *lower.ProgramResult) {
			row := allocplan.CloneLoopCurrentOwnerPhysicalV1(result.Evidence.LoopCurrentOwnerPhysicalV1[0])
			result.Evidence.LoopCurrentOwnerPhysicalV1 = append(
				result.Evidence.LoopCurrentOwnerPhysicalV1,
				row,
			)
		}},
		{"forged-physical-row", func(_ *memorypipeline.State, result *lower.ProgramResult) {
			result.Evidence.LoopCurrentOwnerPhysicalV1[0].Function = "main"
		}},
		{"wrong-target", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Target = "foreign"
		}},
		{"wrong-abi", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Plan.ReleaseABI = "foreign"
		}},
		{"changed-plan", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Plan.LoopCurrentOwnerPhisV1[0].Source.Module = "foreign"
		}},
		{"changed-plir", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.PLIR.Funcs[0].LoopCurrentOwnerPhisV1[0].WhileSource = "foreign"
		}},
		{"replaced-graph", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Graph = state.Graph.Clone()
		}},
		{"both-public-rows-stripped", func(state *memorypipeline.State, _ *lower.ProgramResult) {
			state.Plan.LoopCurrentOwnerPhisV1 = nil
			for index := range state.PLIR.Funcs {
				state.PLIR.Funcs[index].LoopCurrentOwnerPhisV1 = nil
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result := loopFinalCheckedLowerV1(t)
			test.change(state, result)
			plan, plir, graph, phase := state.Plan, state.PLIR, state.Graph, state.Phase
			planWire, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			plirWire, err := json.Marshal(plir)
			if err != nil {
				t.Fatal(err)
			}
			graphBefore, err := graph.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err == nil {
				t.Fatal("invalid public loop lowering gained State authority")
			}
			planAfter, err := json.Marshal(state.Plan)
			if err != nil {
				t.Fatal(err)
			}
			plirAfter, err := json.Marshal(state.PLIR)
			if err != nil {
				t.Fatal(err)
			}
			graphAfter, err := graph.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			if state.Plan != plan || state.PLIR != plir || state.Graph != graph ||
				state.Phase != phase || !bytes.Equal(planWire, planAfter) ||
				!bytes.Equal(plirWire, plirAfter) ||
				graphBefore.Digest() != graphAfter.Digest() {
				t.Fatal("failed public loop lowering published or changed State")
			}
			if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
				t.Fatal("invalid public loop State escaped facade/output refusal")
			}
		})
	}
}

func TestLoopCurrentOwnerFinalCapabilityV1PublicNoRowKeepsOrdinaryOptimization(t *testing.T) {
	file, err := frontend.ParseFile([]byte("func main() -> Int:\n    return 0\n"),
		"ordinary-lowering.tetra")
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
	state, err := memorypipeline.Build(checked,
		memorypipeline.Options{Target: "linux-x64"})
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
	plan, graph := state.Plan, state.Graph
	forged := result.Evidence
	forged.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{{}}
	if err := state.ApplyLowering(result.Program, forged); err == nil {
		t.Fatal("caller-made physical row authorized an ordinary State")
	}
	if state.Plan != plan || state.Graph != graph || state.Phase != memorypipeline.PhasePlanned {
		t.Fatal("forged physical row changed ordinary State")
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatalf("ordinary public lowering: %v", err)
	}
	if ticket, err := state.LoopCurrentOwnerOptimizerTicketV1(); err != nil || ticket != nil {
		t.Fatalf("ordinary State loop ticket = %v, error = %v", ticket, err)
	}
	if err := state.SkipOptimization(); err != nil {
		t.Fatalf("ordinary no-row optimization: %v", err)
	}
	if state.Phase != memorypipeline.PhaseOptimized {
		t.Fatal("ordinary no-row State did not reach optimized phase")
	}
}
