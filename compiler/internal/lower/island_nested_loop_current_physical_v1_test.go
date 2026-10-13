package lower

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func loopCurrentOwnerPrivateFixtureV1(t *testing.T, source string) (
	*semantics.CheckedProgram, *allocplan.Plan, *ProgramResult,
	*canonicalReleaseFunction,
) {
	t.Helper()
	checked := loopCurrentOwnerQuarantineCheckedV1(t, source, true)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target: "linux-x64",
	})
	if err != nil {
		t.Fatal(err)
	}
	before := allocplan.ClonePlan(state.Plan)
	// ClonePlan currently turns an absent V2 physical slice into an empty
	// slice. Keep the exact input shape for this no-mutation comparison.
	if state.Plan.GuardedConsumePhysicalV2 == nil {
		before.GuardedConsumePhysicalV2 = nil
	}
	if !reflect.DeepEqual(state.Plan, before) {
		t.Fatal("Plan clone differs before private candidate")
	}
	result, err := lowerLoopCurrentOwnerCandidateV1(checked, state.Plan, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.Program == nil ||
		len(result.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatal("private candidate returned no verified physical row")
	}
	step := loopCurrentOwnerPrivateStepV1(t, result)
	matchedSummary := 0
	for _, fn := range state.PLIR.Funcs {
		if fn.Name != "step" {
			continue
		}
		matchedSummary++
		if fn.Summary == nil ||
			fn.Summary.ContractDigest != step.ContractDigest ||
			fn.Summary.LogicalCallABIDigest != step.LogicalCallABIDigest {
			t.Fatal("private candidate lost checked function summary identity")
		}
	}
	if matchedSummary != 1 {
		t.Fatal("private candidate has no unique checked function summary")
	}
	if !reflect.DeepEqual(state.Plan, before) ||
		len(state.Plan.LoopCurrentOwnerPhysicalV1) != 0 {
		t.Fatal("private candidate changed the caller's logical Plan")
	}
	schedule, err := buildCanonicalReleaseProgramWithOptions(
		checked, state.PLIR, state.Plan, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	// A new schedule has no physical local assignments. Run the same private
	// canonical core to obtain its post-lowering proof for mutation checks.
	candidate := allocplan.CloneLoopCurrentOwnerPhiPlanV1(
		state.Plan.LoopCurrentOwnerPhisV1[0],
	)
	replay, err := lowerWithVerifiedPlanIncrementalCore(
		checked, state.Plan, Options{
			Target: "linux-x64", CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI: true,
		}, schedule, nil, nil, nil, &candidate,
	)
	if err != nil || replay == nil || replay.Program == nil {
		t.Fatalf("private canonical replay result=%v error=%v", replay, err)
	}
	if !reflect.DeepEqual(result.Program, replay.Program) ||
		!reflect.DeepEqual(result.Evidence, replay.Evidence) {
		t.Fatal("private entry and canonical core produced different results")
	}
	return checked, state.Plan, result, schedule.function("step")
}

func loopCurrentOwnerPrivateStepV1(t *testing.T, result *ProgramResult) ir.IRFunc {
	t.Helper()
	var step *ir.IRFunc
	for index := range result.Program.Funcs {
		if result.Program.Funcs[index].Name != "step" {
			continue
		}
		if step != nil {
			t.Fatal("duplicate step function")
		}
		step = &result.Program.Funcs[index]
	}
	if step == nil {
		t.Fatal("missing step function")
	}
	return cloneIRFunc(*step)
}

func TestLoopCurrentOwnerPrivateCandidateV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{name: "held-last", source: loopCurrentOwnerQuarantineSourceV1},
		{name: "held-first", source: strings.Replace(
			loopCurrentOwnerQuarantineSourceV1,
			"case empty\n    case held(island)",
			"case held(island)\n    case empty", 1,
		)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, plan, result, proof := loopCurrentOwnerPrivateFixtureV1(
				t, test.source,
			)
			fn := loopCurrentOwnerPrivateStepV1(t, result)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			row := result.Evidence.LoopCurrentOwnerPhysicalV1[0]
			wire, err := json.Marshal(fn)
			if err != nil {
				t.Fatal(err)
			}
			digest, err := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			if row.SourcePlanDigest != plan.LoopCurrentOwnerPhisV1[0].Digest ||
				row.ReleaseABI != plan.ReleaseABI ||
				row.PreOptIRFuncDigest != digest ||
				!bytes.Equal(row.PreOptIRFuncWire, wire) ||
				row.Entry.ProducerIndex != 4 ||
				row.Loop.BodyProducerIndex != 20 ||
				row.Loop.OldDropIndex != 32 ||
				row.Loop.OldFreeIndex != 33 ||
				row.Loop.TransferLoadIndex != 35 ||
				row.Loop.ProduceStoreIndex != 36 ||
				row.Loop.ScratchZeroIndices != [3]int{42, 44, 46} ||
				row.Exit.DropIndex != 61 || row.Exit.FreeIndex != 62 {
				t.Fatal("physical row did not retain the proved source and body")
			}
			physicalPlan := allocplan.ClonePlan(plan)
			physicalPlan.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{
				allocplan.CloneLoopCurrentOwnerPhysicalV1(row),
			}
			if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(
				physicalPlan, result.Program,
			); err != nil {
				t.Fatal(err)
			}
			if checked.MainName != result.Program.MainName ||
				checked.MainIndex != result.Program.MainIndex {
				t.Fatal("private candidate changed the checked main selector")
			}
			t.Logf(
				"step metadata: Policy=%+v ExportName=%q ContractDigest=%q RequiresContractDigest=%t "+
					"CallABIDigest=%q LogicalCallABIDigest=%q LocalSlots=%d",
				fn.Policy,
				fn.ExportName,
				fn.ContractDigest,
				fn.RequiresContractDigest,
				fn.CallABIDigest,
				fn.LogicalCallABIDigest,
				fn.LocalSlots,
			)
		})
	}
}

func TestLoopCurrentOwnerNormalRouteUsesVerifiedProducerV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{"held-last", loopCurrentOwnerQuarantineSourceV1},
		{"held-first", strings.Replace(loopCurrentOwnerQuarantineSourceV1,
			"case empty\n    case held(island)",
			"case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, plan, private, _ := loopCurrentOwnerPrivateFixtureV1(t, test.source)
			before := allocplan.ClonePlan(plan)
			if plan.GuardedConsumePhysicalV2 == nil {
				before.GuardedConsumePhysicalV2 = nil
			}
			result, err := LowerPlannedProgram(checked, plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true,
			})
			if err != nil || result == nil || result.Program == nil {
				t.Fatalf("normal lower result=%v error=%v", result, err)
			}
			if !reflect.DeepEqual(result.Program, private.Program) ||
				!reflect.DeepEqual(result.Evidence, private.Evidence) ||
				!reflect.DeepEqual(plan, before) {
				t.Fatal("normal lower differed from verified private producer or changed Plan")
			}
		})
	}
}

func TestLoopCurrentOwnerNormalRouteRejectsSubstitutionsV1(t *testing.T) {
	checked := loopCurrentOwnerQuarantineCheckedV1(
		t, loopCurrentOwnerQuarantineSourceV1, true,
	)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	otherSource := strings.Replace(loopCurrentOwnerQuarantineSourceV1,
		"case empty\n    case held(island)",
		"case held(island)\n    case empty", 1)
	otherChecked := loopCurrentOwnerQuarantineCheckedV1(t, otherSource, true)
	otherState, err := memorypipeline.Build(otherChecked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	private, err := lowerLoopCurrentOwnerCandidateV1(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil || private == nil ||
		len(private.Evidence.LoopCurrentOwnerPhysicalV1) != 1 {
		t.Fatalf("missing genuine physical row for stale-input negative: %v", err)
	}
	for _, test := range []struct {
		name    string
		checked *semantics.CheckedProgram
		plan    *allocplan.Plan
		options Options
	}{
		{"removed-logical-row", checked, func() *allocplan.Plan {
			plan := allocplan.ClonePlan(state.Plan)
			plan.LoopCurrentOwnerPhisV1 = nil
			return plan
		}(), Options{Target: "linux-x64", CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI: true}},
		{"other-valid-logical-row", checked, func() *allocplan.Plan {
			plan := allocplan.ClonePlan(state.Plan)
			plan.LoopCurrentOwnerPhisV1[0] = allocplan.CloneLoopCurrentOwnerPhiPlanV1(
				otherState.Plan.LoopCurrentOwnerPhisV1[0])
			return plan
		}(), Options{Target: "linux-x64", CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI: true}},
		{"changed-checked-source", otherChecked, allocplan.ClonePlan(state.Plan),
			Options{Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true}},
		{"preexisting-physical-row", checked, func() *allocplan.Plan {
			plan := allocplan.ClonePlan(state.Plan)
			plan.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{
				allocplan.CloneLoopCurrentOwnerPhysicalV1(
					private.Evidence.LoopCurrentOwnerPhysicalV1[0]),
			}
			return plan
		}(), Options{Target: "linux-x64", CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI: true}},
		{"missing-native-capability-mode", checked, allocplan.ClonePlan(state.Plan),
			Options{Target: "linux-x64", CanonicalReleaseLowering: true}},
		{"legacy-owned-drop-conflict", checked, allocplan.ClonePlan(state.Plan),
			Options{Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true, OwnedAllocDropLowering: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := allocplan.ClonePlan(test.plan)
			result, err := LowerPlannedProgram(test.checked, test.plan, test.options)
			if result != nil || err == nil {
				t.Fatalf("normal lower accepted substituted source/evidence: result=%v error=%v",
					result, err)
			}
			if !reflect.DeepEqual(test.plan, before) {
				t.Fatal("failed normal lower changed caller Plan")
			}
		})
	}
}

func TestLoopCurrentOwnerPrivateCandidateRejectsSourceAndRowV1(t *testing.T) {
	checked := loopCurrentOwnerQuarantineCheckedV1(
		t, loopCurrentOwnerQuarantineSourceV1, true,
	)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target: "linux-x64",
	})
	if err != nil {
		t.Fatal(err)
	}
	otherSource := strings.Replace(loopCurrentOwnerQuarantineSourceV1,
		"case empty\n    case held(island)",
		"case held(island)\n    case empty", 1,
	)
	otherChecked := loopCurrentOwnerQuarantineCheckedV1(t, otherSource, true)
	otherState, err := memorypipeline.Build(otherChecked, memorypipeline.Options{
		Target: "linux-x64",
	})
	if err != nil {
		t.Fatal(err)
	}
	options := Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	}
	for _, test := range []struct {
		name    string
		checked *semantics.CheckedProgram
		plan    *allocplan.Plan
	}{
		{"changed-checked-source", otherChecked, allocplan.ClonePlan(state.Plan)},
		{"different-valid-row", checked, func() *allocplan.Plan {
			plan := allocplan.ClonePlan(state.Plan)
			plan.LoopCurrentOwnerPhisV1[0] = allocplan.CloneLoopCurrentOwnerPhiPlanV1(
				otherState.Plan.LoopCurrentOwnerPhisV1[0],
			)
			return plan
		}()},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := allocplan.ClonePlan(test.plan)
			result, err := lowerLoopCurrentOwnerCandidateV1(
				test.checked, test.plan, options,
			)
			if result != nil || err == nil {
				t.Fatalf("source/row substitution admitted: result=%v error=%v",
					result, err)
			}
			if !reflect.DeepEqual(test.plan, before) ||
				len(test.plan.LoopCurrentOwnerPhysicalV1) != 0 {
				t.Fatal("rejected candidate changed its caller Plan or published a row")
			}
		})
	}
}

func TestLoopCurrentOwnerPrivatePhysicalMutationsV1(t *testing.T) {
	_, plan, result, proof := loopCurrentOwnerPrivateFixtureV1(
		t, loopCurrentOwnerQuarantineSourceV1,
	)
	original := loopCurrentOwnerPrivateStepV1(t, result)
	for _, test := range []struct {
		name   string
		change func(*ir.IRFunc)
	}{
		{"old-release-ref", func(fn *ir.IRFunc) {
			fn.Instrs[32].ReleasePlan.ActionID += ":forged"
		}},
		{"scratch-zero", func(fn *ir.IRFunc) {
			fn.Instrs[42].Local = fn.Instrs[42].Local + 1
		}},
		{"false-edge", func(fn *ir.IRFunc) {
			fn.Instrs[15].Label = fn.Instrs[11].Label
		}},
		{"latch-edge", func(fn *ir.IRFunc) {
			fn.Instrs[51].Label = fn.Instrs[52].Label
		}},
		{"hidden-memory-authority", func(fn *ir.IRFunc) {
			fn.Instrs[20].AllocatorAuthorityLocal = fn.MemoryDomainLocal
		}},
		{"stale-root-transfer", func(fn *ir.IRFunc) {
			fn.Instrs[35].Local = fn.Instrs[7].Local
		}},
		{"protected-scratch-address", func(fn *ir.IRFunc) {
			fn.Instrs[41].Kind = ir.IRLocalAddr
			fn.Instrs[41].Local = fn.Instrs[42].Local
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := cloneIRFunc(original)
			test.change(&fn)
			if err := VerifyFunc(fn); err != nil {
				t.Fatalf("mutation is not structurally valid IR: %v", err)
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("lower physical proof admitted mutated IR")
			}
			wire, err := json.Marshal(fn)
			if err != nil {
				t.Fatal(err)
			}
			digest, err := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			row := allocplan.CloneLoopCurrentOwnerPhysicalV1(
				result.Evidence.LoopCurrentOwnerPhysicalV1[0],
			)
			row.PreOptIRFuncWire = wire
			row.PreOptIRFuncDigest = digest
			row, err = allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
			if err != nil {
				t.Fatalf("physical row did not remain structurally valid: %v", err)
			}
			physicalPlan := allocplan.ClonePlan(plan)
			physicalPlan.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{row}
			if err := allocplan.VerifyLoopCurrentOwnerPhysicalRowsV1(physicalPlan); err != nil {
				t.Fatalf("redigested row failed before executable proof: %v", err)
			}
			program := *result.Program
			program.Funcs = append([]ir.IRFunc(nil), result.Program.Funcs...)
			for index := range program.Funcs {
				if program.Funcs[index].Name == fn.Name {
					program.Funcs[index] = fn
				}
			}
			if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(
				physicalPlan, &program,
			); err == nil {
				t.Fatal("shared physical proof admitted redigested mutated IR")
			}
		})
	}
}

func TestLoopCurrentOwnerNoRowModuleDigestV1(t *testing.T) {
	payload := moduleLoweringDigestPayload{
		Schema: "tetra.lowering.module.v1", Module: "",
		Funcs: []ir.IRFunc{{Name: "main"}},
	}
	actual, err := moduleLoweringPayloadSHA256(payload)
	if err != nil {
		t.Fatal(err)
	}
	legacyWire, err := json.Marshal(struct {
		Schema   string                       `json:"schema"`
		Module   string                       `json:"module"`
		Funcs    []ir.IRFunc                  `json:"funcs"`
		Evidence []AllocationLoweringEvidence `json:"evidence"`
	}{payload.Schema, payload.Module, payload.Funcs, payload.Evidence})
	if err != nil {
		t.Fatal(err)
	}
	if actual != sha256.Sum256(legacyWire) {
		t.Fatal("no-row module digest changed its prior wire")
	}
}

func literalIslandLoopLowerFixtureV2(t *testing.T, bare bool, count int) (
	*semantics.CheckedProgram, *allocplan.Plan, *ProgramResult, *canonicalReleaseFunction) {
	t.Helper()
	typeName, value := "Inner?", "Inner.held(core.island_new(64))"
	if bare {
		typeName, value = "island", "core.island_new(64)"
	}
	source := ("enum Inner:\n    case empty\n    case held(island)\nfunc" +
		" step() -> Int\nuses alloc, islands, mem:\n    unsafe:\n") +
		"        var owner: " +
		typeName + " = " + value + "\n        var index: Int = 0\n        while index < 1000:\n" +
		strings.Repeat(
			"            owner = "+value+"\n", count) + "            index = index + 1\n        return 0\n" +
		"func main() -> Int\nuses alloc, islands, mem:\n    return step()\n"
	file, err := frontend.ParseFile([]byte(source), "literal-loop.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{EntryModule: file.Module,
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{file.Module: file}},
		semantics.CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgramWithOptions(checked, state.PLIR, state.Plan, false)
	if err != nil {
		t.Fatal(err)
	}
	candidate := allocplan.CloneLoopCurrentOwnerPhiPlanV1(state.Plan.LoopCurrentOwnerPhisV1[0])
	result,
		err := lowerWithVerifiedPlanIncrementalCore(checked, state.Plan, Options{Target: "linux-x64",
		CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true}, schedule, nil, nil, nil, &candidate)
	if err != nil {
		t.Fatal(err)
	}
	return checked, state.Plan, result, schedule.function("step")
}

func TestLiteralIslandLoopPhysicalV2(t *testing.T) {
	for _, bare := range []bool{false, true} {
		for _, count := range []int{1, 2} {
			t.Run(fmt.Sprintf("bare_%t/sites_%d", bare, count), func(t *testing.T) {
				checked, plan, result, proof := literalIslandLoopLowerFixtureV2(t, bare, count)
				if len(result.Evidence.LoopCurrentOwnerPhysicalV1) !=
					1 || result.Evidence.LoopCurrentOwnerPhysicalV1[0].LiteralV2 == nil {
					t.Fatal("missing exact physical extension")
				}
				fn := loopCurrentOwnerPrivateStepV1(t, result)
				if err := proof.validateIR(fn); err != nil {
					t.Fatal(err)
				}
				if err := verifyLoopCurrentOwnerCheckedABIV1(checked, fn); err != nil {
					t.Fatal(err)
				}
				physical := allocplan.ClonePlan(plan)
				physical.LoopCurrentOwnerPhysicalV1 = result.Evidence.LoopCurrentOwnerPhysicalV1
				if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(physical, result.Program); err != nil {
					t.Fatal(err)
				}
				for _, test := range []struct {
					name   string
					change func(*ir.IRFunc)
				}{
					{"explicit-policy", func(fn *ir.IRFunc) { fn.ExplicitMemoryRuntimeV2 = false }},
					{"hidden-domain", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRIslandNew {
								fn.Instrs[i].MemoryDomainLocal = 1
								break
							}
						}
					}},
					{"producer-size", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRIslandNew {
								fn.Instrs[i-3].Imm++
								break
							}
						}
					}},
					{"old-drop-ref", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRDropOwned {
								fn.Instrs[i].ReleasePlan.BindingID = "foreign"
								break
							}
						}
					}},
					{"release-twice", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRIslandFree {
								fn.Instrs[i].Kind = ir.IRDropOwned
								break
							}
						}
					}},
					{"stale-root-transfer", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].ReleaseTransferPlan.PlanID != "" {
								fn.Instrs[i].Local = physical.LoopCurrentOwnerPhysicalV1[0].LiteralV2.RootBase
								break
							}
						}
					}},
					{"scratch-zero", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].ReleaseProducePlan.PlanID != "" {
								offset := 1
								if !bare {
									offset = 5
								}
								fn.Instrs[i+offset].Imm = 1
								break
							}
						}
					}},
					{"backedge", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRJmp {
								fn.Instrs[i].Label = physical.LoopCurrentOwnerPhysicalV1[0].LiteralV2.AfterLabel
								break
							}
						}
					}},
					{"wrong-exit-owner", func(fn *ir.IRFunc) {
						for i := len(fn.Instrs) - 1; i >= 0; i-- {
							if fn.Instrs[i].Kind == ir.IRIslandFree {
								fn.Instrs[i].ReleasePlan = physical.LoopCurrentOwnerPhysicalV1[0].LiteralV2.EntryRef
								break
							}
						}
					}},
				} {
					t.Run(test.name, func(t *testing.T) {
						mutated := cloneIRFunc(fn)
						test.change(&mutated)
						if err := proof.validateIR(mutated); err == nil {
							t.Fatal("lower admitted mutated physical grammar")
						}
						row :=
							allocplan.CloneLoopCurrentOwnerPhysicalV1(result.Evidence.LoopCurrentOwnerPhysicalV1[0])
						row.PreOptIRFuncWire, _ = json.Marshal(mutated)
						row.PreOptIRFuncDigest, _ = allocplan.LoopCurrentOwnerIRFuncDigestV1(mutated)
						row, err := allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
						if err != nil {
							t.Fatal(err)
						}
						copy := allocplan.ClonePlan(plan)
						copy.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{row}
						program := *result.Program
						program.Funcs = append([]ir.IRFunc(nil), result.Program.Funcs...)
						for i := range program.Funcs {
							if program.Funcs[i].Name == "step" {
								program.Funcs[i] = mutated
							}
						}
						if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(copy, &program); err == nil {
							t.Fatal("allocation plan admitted redigested mutated physical grammar")
						}
					})
				}
			})
		}
	}
}
