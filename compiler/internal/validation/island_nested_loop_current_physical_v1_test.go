package validation

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

// This fixture exercises only the row-free refusal census. It does not
// supply a checked source, a physical row, or candidate admission evidence.
func loopCurrentRowFreeCensusFixtureV1(localRelease bool) *ir.IRProgram {
	instrs := []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 64},
		{Kind: ir.IRIslandNew},
		{Kind: ir.IRStoreLocal, Local: 0},
		{Kind: ir.IRLabel, Label: 1},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRJmpIfZero, Label: 2},
		{Kind: ir.IRConstI32, Imm: 128},
		{Kind: ir.IRIslandNew},
		{Kind: ir.IRStoreLocal, Local: 0},
	}
	if localRelease {
		instrs[8].Local = 1
		instrs = append(instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1},
			ir.IRInstr{Kind: ir.IRIslandFree},
		)
	}
	instrs = append(instrs,
		ir.IRInstr{Kind: ir.IRJmp, Label: 1},
		ir.IRInstr{Kind: ir.IRLabel, Label: 2},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
		ir.IRInstr{Kind: ir.IRIslandFree},
		ir.IRInstr{Kind: ir.IRReturn},
	)
	return &ir.IRProgram{Funcs: []ir.IRFunc{{
		Name: "step", LocalSlots: 2, Instrs: instrs,
	}}}
}

func TestLoopCurrentRowFreeCyclicOwnerCensusV1(t *testing.T) {
	crossing, err := loopCurrentCyclicOwnerCensusV1(loopCurrentRowFreeCensusFixtureV1(false))
	if err != nil {
		t.Fatal(err)
	}
	if len(crossing) != 1 || crossing[0].function != "step" ||
		crossing[0].birth != 7 || crossing[0].backedge.to != 3 {
		t.Fatalf("cyclic body-born owner census = %#v", crossing)
	}
	// A born-and-freed body-local owner does not cross the backedge. This
	// is a census property, not physical or source admission.
	crossing, err = loopCurrentCyclicOwnerCensusV1(loopCurrentRowFreeCensusFixtureV1(true))
	if err != nil {
		t.Fatal(err)
	}
	if len(crossing) != 0 {
		t.Fatalf("body-local lifetime reported as cyclic: %#v", crossing)
	}
	// Overwriting the only local copy without a Free loses the handle but
	// does not retire the live body incarnation.
	lost := loopCurrentRowFreeCensusFixtureV1(false)
	instrs := lost.Funcs[0].Instrs
	lost.Funcs[0].Instrs = append(
		append(append([]ir.IRInstr(nil), instrs[:9]...),
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 0}),
		instrs[9:]...,
	)
	crossing, err = loopCurrentCyclicOwnerCensusV1(lost)
	if err != nil {
		t.Fatal(err)
	}
	if len(crossing) != 1 || crossing[0].birth != 7 ||
		crossing[0].backedge.to != 3 {
		t.Fatalf("lost live body owner crossed without Free: %#v", crossing)
	}
}

func TestLoopCurrentBodyLocalIslandLoopKeepsCensusEmptyV1(t *testing.T) {
	const source = `func step(limit: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        var index: Int = 0
        while index < limit:
            let owner: island = core.island_new(64)
            drop(owner)
            index = index + 1
        return index
func main() -> Int
uses alloc, islands, mem:
    return step(0)
`
	file, err := frontend.ParseFile([]byte(source), "body-local-island.tetra")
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
	if len(state.Plan.LoopCurrentOwnerPhisV1) != 0 {
		t.Fatal("body-local owner unexpectedly became a loop-current phi")
	}
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || result.Program == nil {
		t.Fatal("lower returned no IR")
	}
	matchedBodyBirth := false
	for _, fn := range result.Program.Funcs {
		if fn.Name != "step" {
			continue
		}
		control, err := loopCurrentControlForFuncV1(fn)
		if err != nil {
			t.Fatal(err)
		}
		for _, edge := range control.backedges {
			for index := edge.to; index <= edge.from; index++ {
				if fn.Instrs[index].Kind == ir.IRIslandNew {
					matchedBodyBirth = true
				}
			}
		}
	}
	if !matchedBodyBirth {
		t.Fatal("genuine loop did not contain a body-born Island")
	}
	crossing, err := loopCurrentCyclicOwnerCensusV1(result.Program)
	if err != nil {
		t.Fatal(err)
	}
	if len(crossing) != 0 {
		t.Fatalf("body-local Island was reported live across a backedge: %#v", crossing)
	}
}

// This is an IR-level refusal probe, not a checked-source positive. The call
// returns a different capability from the one sent to the global slot.
func TestLoopCurrentRowFreeEscapedOriginSurvivesCallResultFreeV1(t *testing.T) {
	program := &ir.IRProgram{MainName: "step", Funcs: []ir.IRFunc{
		{
			Name: "step", LocalSlots: 2,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 64},
				{Kind: ir.IRIslandNew},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRJmpIfZero, Label: 2},
				{Kind: ir.IRConstI32, Imm: 128},
				{Kind: ir.IRIslandNew},
				{Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRStoreGlobal, Local: 0},
				{Kind: ir.IRLoadLocal, Local: 1},
				{Kind: ir.IRCall, Name: "replacement", ArgSlots: 1, RetSlots: 1},
				{Kind: ir.IRIslandFree},
				{Kind: ir.IRJmp, Label: 1},
				{Kind: ir.IRLabel, Label: 2},
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRIslandFree},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name: "replacement", ParamSlots: 1, LocalSlots: 1,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 32},
				{Kind: ir.IRIslandNew},
				{Kind: ir.IRReturn},
			},
		},
	}}
	if err := lower.VerifyProgram(program); err != nil {
		t.Fatalf("ambiguous transport is not structurally valid IR: %v", err)
	}
	crossing, err := loopCurrentCyclicOwnerCensusV1(program)
	if err != nil {
		t.Fatal(err)
	}
	if len(crossing) != 1 || crossing[0].function != "step" ||
		crossing[0].birth != 7 || crossing[0].backedge.to != 3 {
		t.Fatalf("escaped body owner lost across call result: %#v", crossing)
	}
}

func TestLoopCurrentRowFreeLocalAddressRefusesV1(t *testing.T) {
	program := loopCurrentRowFreeCensusFixtureV1(true)
	program.MainName = "step"
	fn := &program.Funcs[0]
	fn.LocalSlots = 4
	instrs := fn.Instrs
	address := []ir.IRInstr{
		{Kind: ir.IRLocalAddr, Local: 1},
		{Kind: ir.IRStoreLocal, Local: 2},
	}
	write := []ir.IRInstr{
		{Kind: ir.IRCapMem},
		{Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRMemWritePtr},
		{Kind: ir.IRStoreLocal, Local: 3},
	}
	fn.Instrs = append(append(append(append([]ir.IRInstr(nil), instrs[:9]...),
		address...), instrs[9:11]...), append(write, instrs[11:]...)...)
	if err := lower.VerifyProgram(program); err != nil {
		t.Fatalf("address and indirect write are not structurally valid IR: %v", err)
	}
	_, err := loopCurrentCyclicOwnerCensusV1(program)
	if err == nil || !strings.Contains(err.Error(), "invalid stack effect") {
		t.Fatalf("reachable owner address did not fail closed: %v", err)
	}
}

// The only positive physical fixture starts at checked source and uses the
// normal, verified lower return. The copied row below is not a State seal or
// permission to pass the public final-output quarantine.
func loopCurrentGenuinePhysicalCandidateV1(
	t *testing.T, source string, explicitV2 ...bool,
) (*allocplan.Plan, *ir.IRProgram) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-current-physical.tetra")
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
	if len(state.Plan.LoopCurrentOwnerPhisV1) != 1 {
		t.Fatalf("genuine logical rows = %d, want 1", len(state.Plan.LoopCurrentOwnerPhisV1))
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
		t.Fatal("normal lower did not return one verified physical row")
	}
	plan := allocplan.ClonePlan(state.Plan)
	plan.LoopCurrentOwnerPhysicalV1 = []allocplan.LoopCurrentOwnerPhysicalV1{
		allocplan.CloneLoopCurrentOwnerPhysicalV1(
			result.Evidence.LoopCurrentOwnerPhysicalV1[0],
		),
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(plan, result.Program); err != nil {
		t.Fatalf("genuine lower row and complete IR differ: %v", err)
	}
	return plan, result.Program
}

func cloneLoopCurrentIRProgramV1(t *testing.T, source *ir.IRProgram) *ir.IRProgram {
	t.Helper()
	raw, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	var copy ir.IRProgram
	if err := json.Unmarshal(raw, &copy); err != nil {
		t.Fatal(err)
	}
	return &copy
}

func TestLiteralIslandLoopIndependentPhysicalV2(t *testing.T) {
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
				basePlan, base := loopCurrentGenuinePhysicalCandidateV1(t, source, true)
				if err := verifyLoopCurrentOwnerPhysicalCandidateV1(
					basePlan, base, cloneLoopCurrentIRProgramV1(t, base)); err != nil {
					t.Fatal(err)
				}
				step := *loopCurrentStepFuncV1(t, base)
				for _, selected := range []struct {
					name string
					want bool
				}{{"step", true}, {"", false}, {"main", false}} {
					if got := provenLiteralIslandLoopLifetimeV2(basePlan,
						base, cloneLoopCurrentIRProgramV1(t, base), step, selected.name); got != selected.want {
						t.Fatalf("literal lifetime selection %q = %t, want %t", selected.name, got, selected.want)
					}
				}
				for _, test := range []struct {
					name   string
					change func(*ir.IRFunc)
				}{
					{"memory-domain", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRIslandNew {
								fn.Instrs[i].MemoryDomainLocal = 1
								break
							}
						}
					}},
					{"missing-free", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRIslandFree {
								fn.Instrs[i].Kind = ir.IRDropOwned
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
					{"stale-root-move", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].ReleaseTransferPlan.PlanID != "" {
								fn.Instrs[i].Local = basePlan.LoopCurrentOwnerPhysicalV1[0].LiteralV2.RootBase
								break
							}
						}
					}},
					{"scratch-not-zero", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].ReleaseProducePlan.PlanID != "" {
								at := i + 1
								if !bare {
									at = i + 5
								}
								fn.Instrs[at].Imm = 1
								break
							}
						}
					}},
					{"literal-limit", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRLabel &&
								fn.Instrs[i].Label == basePlan.LoopCurrentOwnerPhysicalV1[0].LiteralV2.HeaderLabel {
								fn.Instrs[i+2].Imm++
								break
							}
						}
					}},
					{"wrong-backedge", func(fn *ir.IRFunc) {
						for i := range fn.Instrs {
							if fn.Instrs[i].Kind == ir.IRJmp {
								fn.Instrs[i].Label = basePlan.LoopCurrentOwnerPhysicalV1[0].LiteralV2.AfterLabel
								break
							}
						}
					}},
				} {
					t.Run(test.name, func(t *testing.T) {
						actual := cloneLoopCurrentIRProgramV1(t, base)
						fn := loopCurrentStepFuncV1(t, actual)
						test.change(fn)
						plan := allocplan.ClonePlan(basePlan)
						redigestLoopCurrentPhysicalRowV1(t, plan, *fn)
						control, err := loopCurrentControlForFuncV1(*fn)
						if err == nil {
							if err := proveLoopCurrentPhysicalFunctionV1(plan, plan.
								LoopCurrentOwnerPhisV1[0], plan.LoopCurrentOwnerPhysicalV1[0], *fn, control); err == nil {
								t.Fatal("independent physical proof admitted mutation")
							}
						}
						if err := verifyLoopCurrentOwnerPhysicalCandidateV1(
							plan, actual, cloneLoopCurrentIRProgramV1(t, actual)); err == nil {
							t.Fatal("final physical candidate admitted redigested mutation")
						}
						if provenLiteralIslandLoopLifetimeV2(
							plan, actual, cloneLoopCurrentIRProgramV1(t, actual), *fn, "step") {
							t.Fatal("literal lifetime selection admitted redigested mutation")
						}
						if err := ValidateAllocationLowering(plan, actual); err == nil {
							t.Fatal("partial loop escaped the existing State-origin refusal")
						}
					})
				}
			})
		}
	}
}

func TestLoopCurrentGenuinePrivateFinalCandidateV1(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"held-last", loopCurrentOwnerFinalSourceV1},
		{"held-first", strings.Replace(loopCurrentOwnerFinalSourceV1,
			"case empty\n    case held(island)",
			"case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, actual := loopCurrentGenuinePhysicalCandidateV1(t, test.source)
			summary := cloneLoopCurrentIRProgramV1(t, actual)
			if err := verifyLoopCurrentOwnerPhysicalCandidateV1(plan, actual, summary); err != nil {
				t.Fatalf("private final candidate refused genuine lower: %v", err)
			}
			if err := ValidateAllocationLowering(plan, actual); err == nil ||
				!strings.Contains(err.Error(), "loop current owner physical proof") {
				t.Fatalf("public final quarantine did not hold: %v", err)
			}
		})
	}
}

func loopCurrentStepFuncV1(t *testing.T, program *ir.IRProgram) *ir.IRFunc {
	t.Helper()
	for index := range program.Funcs {
		if program.Funcs[index].Name == "step" {
			return &program.Funcs[index]
		}
	}
	t.Fatal("genuine lower returned no step function")
	return nil
}

// Rehashing an editable physical row is an adversary, not source authority.
func redigestLoopCurrentPhysicalRowV1(
	t *testing.T, plan *allocplan.Plan, fn ir.IRFunc,
) {
	t.Helper()
	row := plan.LoopCurrentOwnerPhysicalV1[0]
	wire, err := json.Marshal(fn)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := allocplan.LoopCurrentOwnerIRFuncDigestV1(fn)
	if err != nil {
		t.Fatal(err)
	}
	row.PreOptIRFuncWire = wire
	row.PreOptIRFuncDigest = digest
	row, err = allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
	if err != nil {
		t.Fatal(err)
	}
	plan.LoopCurrentOwnerPhysicalV1[0] = row
}

func TestLoopCurrentGenuinePrivateFinalMutationsV1(t *testing.T) {
	basePlan, baseProgram := loopCurrentGenuinePhysicalCandidateV1(
		t, loopCurrentOwnerFinalSourceV1,
	)
	for _, test := range []struct {
		name   string
		mutate func(*ir.IRFunc)
	}{
		{"scratch-zero", func(fn *ir.IRFunc) { fn.Instrs[41].Imm = 1 }},
		{"wrong-root-store", func(fn *ir.IRFunc) {
			fn.Instrs[36].Local = basePlan.LoopCurrentOwnerPhysicalV1[0].Scratch.Capability
		}},
		{"latch-to-exit", func(fn *ir.IRFunc) {
			fn.Instrs[51].Label = fn.Instrs[52].Label
		}},
		{"old-drop-binding", func(fn *ir.IRFunc) {
			fn.Instrs[32].ReleasePlan.BindingID = "forged-old"
		}},
		{"missing-exit-free", func(fn *ir.IRFunc) {
			local := fn.LocalSlots
			fn.LocalSlots++
			fn.LocalScalarKinds = append(fn.LocalScalarKinds, ir.IRScalarI32V1)
			fn.Instrs[62] = ir.IRInstr{
				Kind: ir.IRStoreLocal, Local: local, Pos: fn.Instrs[62].Pos,
			}
		}},
		{"extra-capability-alias", func(fn *ir.IRFunc) {
			local := fn.LocalSlots
			fn.LocalSlots++
			fn.LocalScalarKinds = append(fn.LocalScalarKinds, ir.IRScalarI32V1)
			at := 25
			copy := []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: basePlan.LoopCurrentOwnerPhysicalV1[0].Scratch.Capability},
				{Kind: ir.IRStoreLocal, Local: local},
			}
			fn.Instrs = append(fn.Instrs[:at], append(copy, fn.Instrs[at:]...)...)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			actual := cloneLoopCurrentIRProgramV1(t, baseProgram)
			fn := loopCurrentStepFuncV1(t, actual)
			test.mutate(fn)
			if err := lower.VerifyProgram(actual); err != nil {
				t.Fatalf("mutation did not reach final proof as valid IR: %v", err)
			}
			plan := allocplan.ClonePlan(basePlan)
			redigestLoopCurrentPhysicalRowV1(t, plan, *fn)
			control, err := loopCurrentControlForFuncV1(*fn)
			if err != nil {
				t.Fatalf("mutation did not reach rebuilt CFG: %v", err)
			}
			if err := proveLoopCurrentPhysicalFunctionV1(
				plan, plan.LoopCurrentOwnerPhisV1[0],
				plan.LoopCurrentOwnerPhysicalV1[0], *fn, control,
			); err == nil {
				t.Fatal("independent physical proof accepted changed genuine IR")
			}
			if err := verifyLoopCurrentOwnerPhysicalCandidateV1(
				plan, actual, cloneLoopCurrentIRProgramV1(t, actual),
			); err == nil {
				t.Fatal("rehashing the physical row bypassed complete candidate proof")
			}
		})
	}
	t.Run("summary-substitution", func(t *testing.T) {
		summary := cloneLoopCurrentIRProgramV1(t, baseProgram)
		loopCurrentStepFuncV1(t, summary).Instrs[41].Imm = 1
		if err := verifyLoopCurrentOwnerPhysicalCandidateV1(
			basePlan, baseProgram, summary,
		); err == nil || !strings.Contains(err.Error(), "summary") {
			t.Fatalf("changed summary escaped complete-wire check: %v", err)
		}
	})
	t.Run("other-summary-function", func(t *testing.T) {
		summary := cloneLoopCurrentIRProgramV1(t, baseProgram)
		changed := false
		for fnIndex := range summary.Funcs {
			if summary.Funcs[fnIndex].Name != "main" {
				continue
			}
			for index := range summary.Funcs[fnIndex].Instrs {
				if summary.Funcs[fnIndex].Instrs[index].Kind == ir.IRConstI32 {
					summary.Funcs[fnIndex].Instrs[index].Imm++
					changed = true
					break
				}
			}
		}
		if !changed {
			t.Fatal("genuine caller has no scalar argument to substitute")
		}
		if err := lower.VerifyProgram(summary); err != nil {
			t.Fatalf("summary substitution is not structurally valid IR: %v", err)
		}
		if err := verifyLoopCurrentOwnerPhysicalCandidateV1(
			basePlan, baseProgram, summary,
		); err == nil || !strings.Contains(err.Error(), "summary function \"main\" differs") {
			t.Fatalf("unproved caller summary substitution escaped: %v", err)
		}
	})
	t.Run("source-plan-digest", func(t *testing.T) {
		plan := allocplan.ClonePlan(basePlan)
		row := plan.LoopCurrentOwnerPhysicalV1[0]
		row.SourcePlanDigest = "other-source"
		var err error
		row, err = allocplan.FinalizeLoopCurrentOwnerPhysicalV1(row)
		if err != nil {
			t.Fatal(err)
		}
		plan.LoopCurrentOwnerPhysicalV1[0] = row
		if err := verifyLoopCurrentOwnerPhysicalCandidateV1(
			plan, baseProgram, cloneLoopCurrentIRProgramV1(t, baseProgram),
		); err == nil {
			t.Fatal("foreign source-plan digest escaped row replay")
		}
	})
}
