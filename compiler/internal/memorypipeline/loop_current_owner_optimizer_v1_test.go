package memorypipeline

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/loweringevidence"
	"tetra_language/compiler/internal/memoryfacts"
)

func loopCurrentOwnerGenuineCandidateV1(
	t *testing.T,
	source string,
) (*State, *lower.ProgramResult) {
	t.Helper()
	checked, state := loopCurrentOwnerCheckedPipelineV1(t, source)
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatalf("genuine checked-source planned lower: %v", err)
	}
	if result == nil || result.Program == nil ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("normal planned lower did not return one physical loop row")
	}
	return state, result
}

func loopCurrentOwnerGenuineTicketV1(t *testing.T, source string) (
	*State, *lower.ProgramResult, *LoopCurrentOwnerOptimizerTicketV1,
) {
	t.Helper()
	state, result := loopCurrentOwnerGenuineCandidateV1(t, source)
	if err := state.ApplyLoopCurrentOwnerCandidateLoweringV1(
		result.Program, result.Evidence,
	); err != nil {
		t.Fatalf("genuine candidate ApplyLowering: %v", err)
	}
	if state.Phase != PhaseLowered || len(state.Plan.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("candidate did not publish one physical row and lowered phase")
	}
	ticket, err := state.LoopCurrentOwnerOptimizerTicketV1()
	if err != nil || ticket == nil {
		t.Fatalf("genuine candidate ticket = %v, error = %v", ticket, err)
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatalf("genuine candidate program changed before optimization: %v", err)
	}
	return state, result, ticket
}

func TestLoopCurrentOwnerCandidateV1GenuineBuildSealRefusesUnprovedBody(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*State)
		want   string
	}{
		{"missing-physical-row", nil, "no physical row"},
		{"mutated-plan", func(s *State) {
			s.Plan.Functions[0].Name = "forged"
		}, "Build seal changed"},
		{"replaced-plan", func(s *State) {
			s.Plan = allocplan.ClonePlan(s.Plan)
		}, "Build seal changed"},
		{"mutated-plir", func(s *State) {
			s.PLIR.Funcs[0].Name = "forged"
		}, "Build seal changed"},
		{"replaced-graph", func(s *State) {
			s.Graph = s.Graph.Clone()
		}, "Build seal changed"},
		{"forged-phase", func(s *State) {
			s.Phase = PhaseLowered
		}, "lowering requires planned phase"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, state := loopCurrentOwnerCheckedPipelineV1(t,
				loopCurrentOwnerPipelineSourceV1)
			if state.loopCurrentOwnerBuildSealV1 == nil {
				t.Fatal("genuine checked Build did not retain private source seal")
			}
			if test.mutate != nil {
				test.mutate(state)
			}
			plan, graph, phase := state.Plan, state.Graph, state.Phase
			err := state.ApplyLoopCurrentOwnerCandidateLoweringV1(
				&ir.IRProgram{}, loweringevidence.Evidence{},
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("candidate error = %v, want %q", err, test.want)
			}
			if state.Plan != plan || state.Graph != graph || state.Phase != phase {
				t.Fatal("failed candidate changed Plan, Graph or Phase")
			}
			if test.mutate != nil {
				if _, err := state.ModulePlanDigest(""); err == nil {
					t.Fatal("mutated checked loop State received a cache digest")
				}
			}
		})
	}
}

func TestLoopCurrentOwnerCandidateV1CannotIssueTicketFromLogicalRow(t *testing.T) {
	_, state := loopCurrentOwnerCheckedPipelineV1(t,
		loopCurrentOwnerPipelineSourceV1)
	if _, err := state.LoopCurrentOwnerOptimizerTicketV1(); err == nil {
		t.Fatal("unlowered logical row issued optimizer authority")
	}
	zero := &LoopCurrentOwnerOptimizerTicketV1{}
	if err := zero.VerifyProgram(&ir.IRProgram{}); err == nil {
		t.Fatal("zero loop ticket verified a program")
	}
	if _, err := zero.ProtectsFunction("step"); err == nil {
		t.Fatal("zero loop ticket protected a function")
	}
}

func TestLoopCurrentOwnerCandidateV1GenuineOneShotTicket(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"held-last", loopCurrentOwnerPipelineSourceV1},
		{"held-first", strings.Replace(loopCurrentOwnerPipelineSourceV1,
			"case empty\n    case held(island)", "case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result := loopCurrentOwnerGenuineCandidateV1(t, test.source)
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
				t.Fatal("public State lowering opened facade/output refusal")
			}
			ticket, err := state.LoopCurrentOwnerOptimizerTicketV1()
			if err != nil || ticket == nil {
				t.Fatalf("genuine candidate ticket = %v, error = %v", ticket, err)
			}
			if err := ticket.VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if protected, err := ticket.ProtectsFunction("step"); err != nil || !protected {
				t.Fatalf("checked loop step protection = %t, error = %v", protected, err)
			}
			if protected, err := ticket.ProtectsFunction("main"); err != nil || protected {
				t.Fatalf("ordinary main protection = %t, error = %v", protected, err)
			}
			if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
				nil, result.Program, memoryfacts.Delta{},
			); err == nil {
				t.Fatal("missing ticket committed optimization")
			}
			otherState, otherResult, otherTicket := loopCurrentOwnerGenuineTicketV1(t,
				test.source)
			if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
				otherTicket, result.Program, memoryfacts.Delta{},
			); err == nil {
				t.Fatal("another State's ticket committed this State")
			}
			if err := otherState.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
				ticket, otherResult.Program, memoryfacts.Delta{},
			); err == nil {
				t.Fatal("this State's ticket committed another State")
			}
			beforeGraph := state.Graph
			beforeSnapshot, err := state.Graph.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			err = state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
				ticket, result.Program, memoryfacts.Delta{
					Stage:      memoryfacts.StageOptimization,
					Invalidate: []memoryfacts.Invalidation{{FactID: "missing-fact"}},
				},
			)
			if err == nil || !strings.Contains(err.Error(), "missing-fact") {
				t.Fatalf("invalid delta error = %v", err)
			}
			afterSnapshot, err := state.Graph.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			if state.Graph != beforeGraph || state.Phase != PhaseLowered ||
				afterSnapshot.Digest() != beforeSnapshot.Digest() {
				t.Fatal("failed checked commit changed graph or phase")
			}
			if err := state.SkipOptimizationWithLoopCurrentOwnerTicketV1(
				ticket, result.Program,
			); err != nil {
				t.Fatalf("one-shot checked commit: %v", err)
			}
			if state.Phase != PhaseOptimized || state.Graph == beforeGraph {
				t.Fatal("checked commit did not stage optimized graph")
			}
			if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(result.Program); err != nil {
				t.Fatalf("post-commit replay: %v", err)
			}
			if err := ticket.VerifyProgram(result.Program); err == nil {
				t.Fatal("lowered-phase ticket replayed after commit")
			}
			if err := state.SkipOptimizationWithLoopCurrentOwnerTicketV1(
				ticket, result.Program,
			); err == nil {
				t.Fatal("one-shot ticket committed twice")
			}
		})
	}
}

func TestLoopCurrentOwnerCandidateV1GenuineEvidenceRefusals(t *testing.T) {
	_, foreign := loopCurrentOwnerGenuineCandidateV1(t,
		strings.Replace(loopCurrentOwnerPipelineSourceV1,
			"case empty\n    case held(island)", "case held(island)\n    case empty", 1))
	for _, test := range []struct {
		name   string
		change func(*testing.T, *loweringevidence.Evidence)
	}{
		{"stripped", func(_ *testing.T, evidence *loweringevidence.Evidence) {
			evidence.LoopCurrentOwnerPhysicalV1 = nil
		}},
		{"duplicate", func(_ *testing.T, evidence *loweringevidence.Evidence) {
			evidence.LoopCurrentOwnerPhysicalV1 = append(evidence.LoopCurrentOwnerPhysicalV1,
				allocplan.CloneLoopCurrentOwnerPhysicalV1(evidence.LoopCurrentOwnerPhysicalV1[0]))
		}},
		{"stale-other-enum-order", func(_ *testing.T, evidence *loweringevidence.Evidence) {
			evidence.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{
				allocplan.CloneLoopCurrentOwnerPhysicalV1(foreign.Evidence.LoopCurrentOwnerPhysicalV1[0]),
			}
		}},
		{"redigested-source-plan", func(t *testing.T, evidence *loweringevidence.Evidence) {
			row := allocplan.CloneLoopCurrentOwnerPhysicalV1(evidence.LoopCurrentOwnerPhysicalV1[0])
			row.SourcePlanDigest = "foreign-source-digest"
			var err error
			row, err = allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
			if err != nil {
				t.Fatal(err)
			}
			evidence.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{row}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result := loopCurrentOwnerGenuineCandidateV1(t,
				loopCurrentOwnerPipelineSourceV1)
			evidence := result.Evidence
			evidence.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{
				allocplan.CloneLoopCurrentOwnerPhysicalV1(result.Evidence.LoopCurrentOwnerPhysicalV1[0]),
			}
			test.change(t, &evidence)
			plan, graph, phase := state.Plan, state.Graph, state.Phase
			if err := state.ApplyLoopCurrentOwnerCandidateLoweringV1(
				result.Program, evidence,
			); err == nil {
				t.Fatal("unproved physical evidence published a candidate")
			}
			if state.Plan != plan || state.Graph != graph || state.Phase != phase ||
				len(state.Plan.LoopCurrentOwnerPhysicalV1) != 0 ||
				state.loopCurrentOwnerSealV1 != nil {
				t.Fatal("failed physical evidence changed State or minted a seal")
			}
		})
	}
}

func TestLoopCurrentOwnerCandidateV1GenuineTicketMutations(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*testing.T, *State, *ir.IRProgram)
	}{
		{"protected-body", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.Funcs[0].Instrs[0].Imm++
		}},
		{"protected-contract", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.Funcs[0].ContractDigest = "forged"
		}},
		{"missing-function", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.Funcs = program.Funcs[:1]
		}},
		{"reordered-functions", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.Funcs[0], program.Funcs[1] = program.Funcs[1], program.Funcs[0]
		}},
		{"duplicate-function", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.Funcs[1].Name = program.Funcs[0].Name
		}},
		{"main-selector", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.MainIndex, program.MainName = 0, "step"
		}},
		{"plan-row", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Plan.LoopCurrentOwnerPhysicalV1[0].Module = "foreign"
		}},
		{"plan-function", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Plan.LoopCurrentOwnerPhysicalV1[0].Function = "main"
		}},
		{"stripped-plan-row", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Plan.LoopCurrentOwnerPhysicalV1 = nil
		}},
		{"plan-replacement", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Plan = allocplan.ClonePlan(state.Plan)
		}},
		{"plir-source", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.PLIR.Funcs[0].LoopCurrentOwnerPhisV1[0].WhileSource = "foreign"
		}},
		{"plir-module", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.PLIR.Funcs[0].Module = "foreign"
		}},
		{"stripped-plir-row", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.PLIR.Funcs[0].LoopCurrentOwnerPhisV1 = nil
		}},
		{"plir-replacement", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			copy := *state.PLIR
			state.PLIR = &copy
		}},
		{"graph-replacement", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Graph = state.Graph.Clone()
		}},
		{"graph-content", func(t *testing.T, state *State, _ *ir.IRProgram) {
			if _, err := state.Graph.AddFact(memoryfacts.Fact{
				ID: "loop-ticket-forgery", SourceStage: memoryfacts.StageLowering,
				Claim:           "coherent_test_fact",
				ProvenanceClass: memoryfacts.ProvenanceSafeOwned,
				UnsafeClass:     memoryfacts.UnsafeSafe,
				ValidationState: memoryfacts.ValidationNotRun,
				CostClass:       memoryfacts.CostConservativeFallback,
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"graph-stage", func(t *testing.T, state *State, _ *ir.IRProgram) {
			if err := state.Graph.AdvanceTo(memoryfacts.StageOptimization); err != nil {
				t.Fatal(err)
			}
		}},
		{"program-id", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.ProgramID = "foreign"
		}},
		{"target", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Target = "foreign"
		}},
		{"function-digest", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			for key := range state.functionDigests {
				state.functionDigests[key] = "foreign"
				break
			}
		}},
		{"forged-phase", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Phase = PhaseOptimized
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result, ticket := loopCurrentOwnerGenuineTicketV1(t,
				loopCurrentOwnerPipelineSourceV1)
			if len(result.Program.Funcs) != 2 || result.Program.Funcs[0].Name != "step" ||
				result.Program.Funcs[1].Name != "main" {
				t.Fatal("unexpected genuine loop function inventory")
			}
			test.change(t, state, result.Program)
			if err := ticket.VerifyProgram(result.Program); err == nil {
				t.Fatal("changed checked source, State, or protected program kept ticket")
			}
		})
	}
}

func TestLoopCurrentOwnerCandidateV1PostcommitMutations(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*testing.T, *State, *ir.IRProgram)
	}{
		{"protected-body", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.Funcs[0].Instrs[0].Imm++
		}},
		{"main-selector", func(_ *testing.T, _ *State, program *ir.IRProgram) {
			program.MainIndex, program.MainName = 0, "step"
		}},
		{"plan", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Plan.LoopCurrentOwnerPhisV1 = nil
		}},
		{"plir", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.PLIR.Funcs[0].Name = "foreign"
		}},
		{"graph-replacement", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Graph = state.Graph.Clone()
		}},
		{"graph-stage", func(t *testing.T, state *State, _ *ir.IRProgram) {
			if err := state.Graph.AdvanceTo(memoryfacts.StageValidation); err != nil {
				t.Fatal(err)
			}
		}},
		{"phase-replay", func(_ *testing.T, state *State, _ *ir.IRProgram) {
			state.Phase = PhaseLowered
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, result, ticket := loopCurrentOwnerGenuineTicketV1(t,
				loopCurrentOwnerPipelineSourceV1)
			if err := state.SkipOptimizationWithLoopCurrentOwnerTicketV1(
				ticket, result.Program,
			); err != nil {
				t.Fatal(err)
			}
			if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(result.Program); err != nil {
				t.Fatal(err)
			}
			test.change(t, state, result.Program)
			if err := state.VerifyOptimizedLoopCurrentOwnerProgramV1(result.Program); err == nil {
				t.Fatal("changed committed State or protected program passed replay")
			}
		})
	}
}
