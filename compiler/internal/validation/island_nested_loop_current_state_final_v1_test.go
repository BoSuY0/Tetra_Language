package validation_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	optimizer "tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

const loopCurrentStateFinalSourceV1 = `enum Inner:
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

func loopCurrentCommittedFinalV1(t *testing.T, source string, explicitV2 ...bool) (
	*memorypipeline.State, *ir.IRProgram,
	*memorypipeline.LoopCurrentOwnerFinalCapabilityV1,
) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-final-state.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: len(explicitV2) != 0 && explicitV2[0],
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
	if result == nil || result.Program == nil ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("normal lower did not produce a genuine physical row")
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatalf("public State ApplyLowering: %v", err)
	}
	ticket, err := state.LoopCurrentOwnerOptimizerTicketV1()
	if err != nil || ticket == nil {
		t.Fatalf("State optimizer ticket = %v, error = %v", ticket, err)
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
	if err != nil || len(report.Passes) != len(passes) {
		t.Fatalf("six real optimizer passes = %d, error = %v", len(report.Passes), err)
	}
	if err := state.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, result.Program, report.MemoryDelta,
	); err != nil {
		t.Fatal(err)
	}
	capability, err := state.LoopCurrentOwnerFinalCapabilityV1(result.Program)
	if err != nil || capability == nil {
		t.Fatalf("committed final capability = %v, error = %v", capability, err)
	}
	return state, result.Program, capability
}

func cloneLoopCurrentFinalProgramV1(t *testing.T, program *ir.IRProgram) *ir.IRProgram {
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
		t.Fatal("summary copy changed a typed field")
	}
	return &copy
}

func TestLiteralIslandLoopStateFinalV2(t *testing.T) {
	for _, bare := range []bool{false, true} {
		for _, count := range []int{1, 2} {
			t.Run(fmt.Sprintf("bare_%t/sites_%d", bare, count), func(t *testing.T) {
				typeName, value := "Inner?", "Inner.held(core.island_new(64))"
				if bare {
					typeName, value = "island", "core.island_new(64)"
				}
				source := ("enum Inner:\n    case empty\n    case held(island)\nfunc" +
					" step() -> Int\nuses alloc, islands, mem:\n    unsafe:\n") +
					"        var owner: " +
					typeName + " = " + value + "\n        var index: Int = 0\n        while index < 1000:\n" +
					strings.Repeat("            owner = "+
						value+"\n", count) + "            index = index + 1\n        return 0\n" +
					"func main() -> Int\nuses alloc, islands, mem:\n    return step()\n"
				state, actual, capability := loopCurrentCommittedFinalV1(t, source, true)
				summary := cloneLoopCurrentFinalProgramV1(t, actual)
				if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
					capability, state.Plan, actual, summary); err != nil {
					t.Fatal(err)
				}
				for _, test := range []struct {
					name   string
					change func(*ir.IRProgram)
				}{
					{"remove-explicit-policy",
						func(p *ir.IRProgram) { p.Funcs[0].ExplicitMemoryRuntimeV2 = false }},
					{"change-authority", func(p *ir.IRProgram) {
						for i := range p.Funcs[0].Instrs {
							if p.Funcs[0].Instrs[i].Kind == ir.IRIslandNew {
								p.Funcs[0].Instrs[i].AllocatorAuthorityLocal = 0
								break
							}
						}
					}},
					{"missing-free", func(p *ir.IRProgram) {
						for i := range p.Funcs[0].Instrs {
							if p.Funcs[0].Instrs[i].Kind == ir.IRIslandFree {
								p.Funcs[0].Instrs[i].Kind = ir.IRDropOwned
								break
							}
						}
					}},
					{"wrong-backedge", func(p *ir.IRProgram) {
						for i := range p.Funcs[0].Instrs {
							if p.Funcs[0].Instrs[i].Kind == ir.IRJmp {
								p.Funcs[0].Instrs[i].Label = state.Plan.LoopCurrentOwnerPhysicalV1[0].LiteralV2.AfterLabel
								break
							}
						}
					}},
				} {
					t.Run(test.name, func(t *testing.T) {
						mutated := cloneLoopCurrentFinalProgramV1(t, actual)
						test.change(mutated)
						if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
							capability, state.Plan, mutated, cloneLoopCurrentFinalProgramV1(t, mutated)); err == nil {
							t.Fatal("State-final validator admitted mutation")
						}
					})
				}
				if err := validation.ValidateAllocationLowering(state.Plan, actual); err == nil {
					t.Fatal("public Plan-only validator bypassed State-origin proof")
				}
			})
		}
	}
}

func TestLoopCurrentOwnerStateFinalCandidateV1Genuine(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"held-last", loopCurrentStateFinalSourceV1},
		{"held-first", strings.Replace(loopCurrentStateFinalSourceV1,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)},
		{"ordinary-caller-allocation", strings.Replace(loopCurrentStateFinalSourceV1,
			"    return step(0)",
			"    let bytes: []u8 = core.make_u8(3)\n    return step(0)", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, actual, capability := loopCurrentCommittedFinalV1(t, test.source)
			summary := cloneLoopCurrentFinalProgramV1(t, actual)
			if err := validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
				capability, state.Plan, actual, summary,
			); err != nil {
				t.Fatalf("State-origin final candidate: %v", err)
			}
			if err := validation.ValidateAllocationLowering(state.Plan, actual); err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("direct Plan API lost public quarantine: %v", err)
			}
			if err := state.RefuseLoopCurrentOwnerPhysicalV1(); err == nil {
				t.Fatal("State output refusal unexpectedly opened")
			}
		})
	}
}

func TestLoopCurrentOwnerStateFinalCandidateV1OriginRefusals(t *testing.T) {
	state, actual, capability := loopCurrentCommittedFinalV1(t,
		strings.Replace(loopCurrentStateFinalSourceV1,
			"    return step(0)",
			"    let bytes: []u8 = core.make_u8(3)\n    return step(0)", 1))
	summary := cloneLoopCurrentFinalProgramV1(t, actual)
	validate := func(cap *memorypipeline.LoopCurrentOwnerFinalCapabilityV1,
		plan *allocplan.Plan, program, summary *ir.IRProgram) error {
		return validation.ValidateAllocationLoweringWithLoopCurrentOwnerFinalCapabilityV1(
			cap, plan, program, summary,
		)
	}
	t.Run("nil-and-zero-capability", func(t *testing.T) {
		if err := validate(nil, state.Plan, actual, summary); err == nil {
			t.Fatal("nil State capability authorized loop final")
		}
		if err := validate(&memorypipeline.LoopCurrentOwnerFinalCapabilityV1{},
			state.Plan, actual, summary); err == nil {
			t.Fatal("zero State capability authorized loop final")
		}
	})
	t.Run("manual-plan", func(t *testing.T) {
		copy := allocplan.ClonePlan(state.Plan)
		if err := validate(capability, copy, actual, summary); err == nil {
			t.Fatal("copied public Plan authorized loop final")
		}
	})
	t.Run("foreign-state", func(t *testing.T) {
		foreign, other, _ := loopCurrentCommittedFinalV1(t, loopCurrentStateFinalSourceV1)
		if err := validate(capability, foreign.Plan, other,
			cloneLoopCurrentFinalProgramV1(t, other)); err == nil {
			t.Fatal("foreign committed State authorized loop final")
		}
	})
	t.Run("changed-summary-caller", func(t *testing.T) {
		changed := cloneLoopCurrentFinalProgramV1(t, summary)
		for index := range changed.Funcs {
			if changed.Funcs[index].Name != "main" {
				continue
			}
			for instr := range changed.Funcs[index].Instrs {
				if changed.Funcs[index].Instrs[instr].Kind == ir.IRConstI32 {
					changed.Funcs[index].Instrs[instr].Imm++
					if err := lower.VerifyProgram(changed); err != nil {
						t.Fatalf("ordinary caller mutation is not valid IR: %v", err)
					}
					if err := validate(capability, state.Plan, actual, changed); err == nil {
						t.Fatal("changed ordinary caller summary authorized loop final")
					}
					return
				}
			}
		}
		t.Fatal("genuine ordinary caller has no scalar argument")
	})
	t.Run("changed-ordinary-allocation", func(t *testing.T) {
		changed := cloneLoopCurrentFinalProgramV1(t, actual)
		for index := range changed.Funcs {
			if changed.Funcs[index].Name != "main" {
				continue
			}
			for instr := range changed.Funcs[index].Instrs {
				if changed.Funcs[index].Instrs[instr].Kind == ir.IRMakeSliceU8 {
					changed.Funcs[index].Instrs[instr].Name = "forged-caller-allocation"
					if err := lower.VerifyProgram(changed); err != nil {
						t.Fatalf("ordinary allocation mutation is not valid IR: %v", err)
					}
					if err := validate(capability, state.Plan, changed, summary); err == nil {
						t.Fatal("changed ordinary allocation authorized loop final")
					}
					return
				}
			}
		}
		t.Fatal("genuine ordinary caller emitted no U8 allocation")
	})
	t.Run("direct-Plan-APIs", func(t *testing.T) {
		for _, err := range []error{
			validation.ValidateAllocationLowering(state.Plan, actual),
			validation.ValidateAllocationLoweringWithSummaryProgram(state.Plan, actual, summary),
			validation.ValidateAllocationLoweringWithSummaryCache(state.Plan, actual,
				validation.BuildAllocationSummaryCache(summary, nil, nil)),
		} {
			if err == nil || !strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("direct Plan API lost first quarantine: %v", err)
			}
		}
	})
	t.Run("stale-capability-after-row-change", func(t *testing.T) {
		row := state.Plan.LoopCurrentOwnerPhysicalV1[0]
		row.SourcePlanDigest = "forged-source"
		var err error
		row, err = allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
		if err != nil {
			t.Fatal(err)
		}
		state.Plan.LoopCurrentOwnerPhysicalV1[0] = row
		if err := validate(capability, state.Plan, actual, summary); err == nil {
			t.Fatal("re-finalized stale State row authorized loop final")
		}
	})
}
