package validation

import (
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

const guardedViewFinalSourceV3 = `enum Inner:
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

func guardedViewFinalPlannedStateV3(
	t *testing.T,
	source string,
) (*semantics.CheckedProgram, *memorypipeline.State) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "guarded-view-final-v3.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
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
	if len(state.Plan.GuardedConsumeViewCFGV3) != 1 ||
		len(state.Plan.GuardedConsumeViewPhysicalV3) != 0 {
		t.Fatalf("planned V3 source/physical rows = %d/%d, want 1/0",
			len(state.Plan.GuardedConsumeViewCFGV3), len(state.Plan.GuardedConsumeViewPhysicalV3))
	}
	return checked, state
}

func TestGuardedConsumeViewV3FinalRefusesPlannedSource(t *testing.T) {
	_, state := guardedViewFinalPlannedStateV3(t, guardedViewFinalSourceV3)
	actual := &ir.IRProgram{}
	for _, tc := range []struct {
		name  string
		check func() error
	}{
		{"direct", func() error { return ValidateAllocationLowering(state.Plan, actual) }},
		{"distinct-summary", func() error {
			return ValidateAllocationLoweringWithSummaryProgram(state.Plan, actual, &ir.IRProgram{})
		}},
		{"cached-summary", func() error {
			return ValidateAllocationLoweringWithSummaryCache(state.Plan, actual, &AllocationSummaryCache{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check()
			if err == nil || !strings.Contains(err.Error(), "guarded consume view physical") {
				t.Fatalf("planned V3 reached final success or missed the V3 gate: %v", err)
			}
		})
	}
}

func guardedViewFinalLoweredStateV3(
	t *testing.T,
	source string,
) (*memorypipeline.State, *ir.IRProgram) {
	t.Helper()
	checked, state := guardedViewFinalPlannedStateV3(t, source)
	result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatalf("canonical lower physical rows = %d, want 1",
			len(result.Evidence.GuardedConsumeViewPhysicalV3))
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if len(state.Plan.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatal("ApplyLowering did not publish exactly one checked physical row")
	}
	return state, result.Program
}

func guardedViewFinalFunctionV3(t *testing.T, program *ir.IRProgram, name string) ir.IRFunc {
	t.Helper()
	for _, fn := range program.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing genuine lowered function %q", name)
	return ir.IRFunc{}
}

func TestGuardedConsumeViewV3RealEvidencePassesFinalValidation(t *testing.T) {
	state, actual := guardedViewFinalLoweredStateV3(t, guardedViewFinalSourceV3)
	source := state.Plan.GuardedConsumeViewCFGV3[0]
	row := state.Plan.GuardedConsumeViewPhysicalV3[0]
	fn := guardedViewFinalFunctionV3(t, actual, row.Function)
	if err := guardedConsumeViewFinalFuncV3(source, row, fn); err != nil {
		t.Fatalf("independent final CFG/reaching-def proof rejected genuine lower: %v", err)
	}
	calls := newIslandCallLifetimesV2(state.Plan, actual)
	group, err := calls.guardedNestedParamGroupV2(fn)
	if err != nil || group == nil {
		t.Fatalf("V2 guarded caller transport group changed: %v", err)
	}
	if err := calls.guardedNestedParamPhysicalReadsV2(fn, group); err != nil {
		t.Fatalf("V2 terminal transport or V3 protected view loads changed: %v", err)
	}
	for _, tc := range []struct {
		name  string
		check func() error
	}{
		{"direct", func() error { return ValidateAllocationLowering(state.Plan, actual) }},
		{"distinct-summary", func() error {
			summary := *actual
			return ValidateAllocationLoweringWithSummaryProgram(state.Plan, actual, &summary)
		}},
		{"cached-summary", func() error {
			return ValidateAllocationLoweringWithSummaryCache(state.Plan, actual, &AllocationSummaryCache{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.check(); err != nil {
				t.Fatalf("valid physical V3 evidence failed final validation: %v", err)
			}
		})
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(state.Plan, actual); err != nil {
		t.Fatalf("genuine physical evidence changed during refusal checks: %v", err)
	}
}

func TestGuardedConsumeViewV3FinalProofBothEnumOrdinals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		ordinal int32
	}{
		{"held-last", guardedViewFinalSourceV3, 1},
		{"held-first", strings.Replace(guardedViewFinalSourceV3,
			"    case empty\n    case held(island, []u8)",
			"    case held(island, []u8)\n    case empty", 1), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, actual := guardedViewFinalLoweredStateV3(t, tc.source)
			source := state.Plan.GuardedConsumeViewCFGV3[0]
			row := state.Plan.GuardedConsumeViewPhysicalV3[0]
			if source.Source.PatternAlias.CaseOrdinal != tc.ordinal {
				t.Fatalf("checked held ordinal = %d, want %d",
					source.Source.PatternAlias.CaseOrdinal, tc.ordinal)
			}
			fn := guardedViewFinalFunctionV3(t, actual, row.Function)
			if err := guardedConsumeViewFinalFuncV3(source, row, fn); err != nil {
				t.Fatalf("actual held/other/None, success/throw CFG refused: %v", err)
			}
			if err := ValidateAllocationLowering(state.Plan, actual); err != nil {
				t.Fatalf("V3 final validation rejected %s: %v", tc.name, err)
			}
		})
	}
}

func TestGuardedConsumeViewV3FinalBindsCheckedThrowOrdinal(t *testing.T) {
	for _, tc := range []struct {
		name    string
		source  string
		ordinal int32
	}{
		{"first-error-case", guardedViewFinalSourceV3, 0},
		{"second-error-case", strings.Replace(guardedViewFinalSourceV3,
			"enum Failure:\n    case bad", "enum Failure:\n    case other\n    case bad", 1), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, actual := guardedViewFinalLoweredStateV3(t, tc.source)
			checked := state.Plan.GuardedConsumeViewCFGV3[0]
			row := state.Plan.GuardedConsumeViewPhysicalV3[0]
			fn := guardedViewFinalFunctionV3(t, actual, row.Function)
			throwCount := 0
			for index, terminal := range checked.Source.Terminals {
				if terminal.ThrowCase == nil {
					continue
				}
				throwCount++
				if terminal.ThrowCase.Type != "Failure" || terminal.ThrowCase.Case != "bad" ||
					terminal.ThrowCase.Ordinal != tc.ordinal {
					t.Fatalf(
						"checked throw case = %+v, want Failure.bad ordinal %d",
						terminal.ThrowCase,
						tc.ordinal,
					)
				}
				ordinalSite := row.Terminals[index].HeapDropIndex - 9
				if ordinalSite < 0 || fn.Instrs[ordinalSite].Kind != ir.IRConstI32 ||
					fn.Instrs[ordinalSite].Imm != tc.ordinal {
					t.Fatalf(
						"actual throw ordinal site %d differs from checked ordinal %d",
						ordinalSite,
						tc.ordinal,
					)
				}
			}
			if throwCount != 1 {
				t.Fatalf("checked throw count = %d, want 1", throwCount)
			}
			if err := guardedConsumeViewFinalFuncV3(checked, row, fn); err != nil {
				t.Fatalf("independent final throw status/ordinal proof rejected genuine lower: %v", err)
			}
			if err := ValidateAllocationLowering(state.Plan, actual); err != nil {
				t.Fatalf("genuine throw ordinal failed final validation: %v", err)
			}
		})
	}
}

func cloneGuardedViewFinalProgramV3(program *ir.IRProgram) *ir.IRProgram {
	copy := *program
	copy.Funcs = append([]ir.IRFunc(nil), program.Funcs...)
	for index := range copy.Funcs {
		copy.Funcs[index].Instrs = append([]ir.IRInstr(nil), program.Funcs[index].Instrs...)
	}
	return &copy
}

func TestGuardedConsumeViewV3FinalRejectsRedigestedReachableMutations(t *testing.T) {
	state, actual := guardedViewFinalLoweredStateV3(t, guardedViewFinalSourceV3)
	source := state.Plan.GuardedConsumeViewCFGV3[0]
	base := state.Plan.GuardedConsumeViewPhysicalV3[0]
	for _, tc := range []struct {
		name   string
		change func(*ir.IRFunc, allocplan.GuardedConsumeViewPhysicalV3) bool
	}{
		{
			"held-branch-enters-inactive-arm",
			func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) bool {
				for index :=
					row.Views[1].TokenStoreIndex + 1; index < row.Terminals[0].HeapDropIndex-8; index++ {
					if fn.Instrs[index].Kind == ir.IRJmpIfZero {
						fn.Instrs[index].Label = row.Entry.OtherLabel
						return true
					}
				}
				return false
			},
		},
		{
			"second-view-clear-rebound",
			func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) bool {
				fn.Instrs[row.Terminals[0].ViewClearStores[1][0]].Local = row.Views[0].TokenLocal
				return true
			},
		},
		{"heap-token-rebound", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) bool {
			fn.Instrs[row.Terminals[0].HeapDropIndex].OwnerTokenLocal = row.Views[0].TokenLocal
			return true
		}},
		{"throw-becomes-success", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) bool {
			fn.Instrs[row.Terminals[0].HeapDropIndex-8].Imm = 0
			return true
		}},
		{"throw-ordinal-rebound", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) bool {
			fn.Instrs[row.Terminals[0].HeapDropIndex-9].Imm = 1
			return true
		}},
		{"owner-copy-rebound", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) bool {
			fn.Instrs[row.Entry.OwnerLoadIndex].Local = row.HeapPointerLocal
			return true
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := cloneGuardedViewFinalProgramV3(actual)
			plan := allocplan.ClonePlan(state.Plan)
			row := allocplan.CloneGuardedConsumeViewPhysicalV3(base)
			fnIndex := -1
			for index := range program.Funcs {
				if program.Funcs[index].Name == row.Function {
					fnIndex = index
					break
				}
			}
			if fnIndex < 0 || !tc.change(&program.Funcs[fnIndex], row) {
				t.Fatal("mutation did not reach the genuine lowered V3 body")
			}
			digest, err := allocplan.GuardedConsumeViewIRFuncDigestV3(program.Funcs[fnIndex])
			if err != nil {
				t.Fatal(err)
			}
			row.PreOptFunctionDigest = digest
			row, err = allocplan.FinalizeGuardedConsumeViewPhysicalV3(row)
			if err != nil {
				t.Fatal(err)
			}
			plan.GuardedConsumeViewPhysicalV3[0] = row
			if err := guardedConsumeViewFinalFuncV3(source, row, program.Funcs[fnIndex]); err == nil {
				t.Fatal("independent final CFG/reaching-definition check accepted redigested mutation")
			}
			if err := ValidateAllocationLowering(plan, program); err == nil ||
				strings.Contains(err.Error(), "V3 final admission remains closed") {
				t.Fatalf("reachable mutation reached the valid-row quarantine: %v", err)
			}
		})
	}
}

func TestGuardedConsumeViewV3FinalRejectsMissingAndChangedInputs(t *testing.T) {
	state, actual := guardedViewFinalLoweredStateV3(t, guardedViewFinalSourceV3)
	t.Run("missing-physical-row", func(t *testing.T) {
		plan := allocplan.ClonePlan(state.Plan)
		plan.GuardedConsumeViewPhysicalV3 = nil
		if err := ValidateAllocationLowering(plan, actual); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("missing physical row reached valid-row quarantine: %v", err)
		}
	})
	t.Run("changed-summary-body", func(t *testing.T) {
		summary := cloneGuardedViewFinalProgramV3(actual)
		row := state.Plan.GuardedConsumeViewPhysicalV3[0]
		for index := range summary.Funcs {
			if summary.Funcs[index].Name != row.Function {
				continue
			}
			for site := row.Views[1].TokenStoreIndex + 1; site < row.Terminals[0].HeapDropIndex; site++ {
				if summary.Funcs[index].Instrs[site].Kind == ir.IRConstI32 &&
					summary.Funcs[index].Instrs[site].Imm == 4 {
					summary.Funcs[index].Instrs[site].Imm = 5
					break
				}
			}
		}
		if err := ValidateAllocationLoweringWithSummaryProgram(state.Plan, actual, summary); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("changed V3 summary reached valid-row quarantine: %v", err)
		}
	})
	t.Run("missing-actual-function", func(t *testing.T) {
		program := cloneGuardedViewFinalProgramV3(actual)
		row := state.Plan.GuardedConsumeViewPhysicalV3[0]
		kept := program.Funcs[:0]
		for _, fn := range program.Funcs {
			if fn.Name != row.Function {
				kept = append(kept, fn)
			}
		}
		program.Funcs = kept
		program.MainIndex = 0
		if err := ValidateAllocationLowering(state.Plan, program); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("missing V3 actual function reached valid-row quarantine: %v", err)
		}
	})
	t.Run("extra-physical-row", func(t *testing.T) {
		plan := allocplan.ClonePlan(state.Plan)
		plan.GuardedConsumeViewPhysicalV3 = append(plan.GuardedConsumeViewPhysicalV3,
			allocplan.CloneGuardedConsumeViewPhysicalV3(plan.GuardedConsumeViewPhysicalV3[0]))
		if err := ValidateAllocationLowering(plan, actual); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("extra physical row reached valid-row quarantine: %v", err)
		}
	})
	t.Run("rebound-physical-function", func(t *testing.T) {
		plan := allocplan.ClonePlan(state.Plan)
		row := allocplan.CloneGuardedConsumeViewPhysicalV3(plan.GuardedConsumeViewPhysicalV3[0])
		row.Function = actual.MainName
		var err error
		row, err = allocplan.FinalizeGuardedConsumeViewPhysicalV3(row)
		if err != nil {
			t.Fatal(err)
		}
		plan.GuardedConsumeViewPhysicalV3[0] = row
		if err := ValidateAllocationLowering(plan, actual); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("rebound physical row reached valid-row quarantine: %v", err)
		}
	})
	t.Run("extra-unrecorded-view-function", func(t *testing.T) {
		program := cloneGuardedViewFinalProgramV3(actual)
		row := state.Plan.GuardedConsumeViewPhysicalV3[0]
		copy := guardedViewFinalFunctionV3(t, program, row.Function)
		copy.Name = "unrecorded_guarded_view"
		program.Funcs = append(program.Funcs, copy)
		if err := ValidateAllocationLowering(state.Plan, program); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("unrecorded V3 function reached valid-row quarantine: %v", err)
		}
	})
	t.Run("changed-retained-whole-function", func(t *testing.T) {
		program := cloneGuardedViewFinalProgramV3(actual)
		row := state.Plan.GuardedConsumeViewPhysicalV3[0]
		for index := range program.Funcs {
			if program.Funcs[index].Name != row.Function {
				continue
			}
			program.Funcs[index].Instrs[row.Views[1].MakeIndex-1].Imm++
		}
		if err := ValidateAllocationLowering(state.Plan, program); err == nil ||
			strings.Contains(err.Error(), "V3 final admission remains closed") {
			t.Fatalf("optimized V3 body change reached valid-row quarantine: %v", err)
		}
	})
}

func TestGuardedConsumeViewV3TerminalReleaseRetainsV2PlanIdentity(t *testing.T) {
	state, actual := guardedViewFinalLoweredStateV3(t, guardedViewFinalSourceV3)
	program := cloneGuardedViewFinalProgramV3(actual)
	plan := allocplan.ClonePlan(state.Plan)
	row := allocplan.CloneGuardedConsumeViewPhysicalV3(plan.GuardedConsumeViewPhysicalV3[0])
	fnIndex := -1
	for index := range program.Funcs {
		if program.Funcs[index].Name == row.Function {
			fnIndex = index
			break
		}
	}
	if fnIndex < 0 {
		t.Fatal("genuine V3 function is missing")
	}
	terminal := row.Terminals[0]
	program.Funcs[fnIndex].Instrs[terminal.IslandDropIndex].ReleasePlan.PlanID = "forged-v3-" +
		"terminal-plan"
	program.Funcs[fnIndex].Instrs[terminal.IslandFreeIndex].ReleasePlan.PlanID = "forged-v3-" +
		"terminal-plan"
	digest, err := allocplan.GuardedConsumeViewIRFuncDigestV3(program.Funcs[fnIndex])
	if err != nil {
		t.Fatal(err)
	}
	row.PreOptFunctionDigest = digest
	row, err = allocplan.FinalizeGuardedConsumeViewPhysicalV3(row)
	if err != nil {
		t.Fatal(err)
	}
	plan.GuardedConsumeViewPhysicalV3[0] = row
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan, program); err != nil {
		t.Fatalf("mutation did not isolate the V2 release-plan join: %v", err)
	}
	calls := newIslandCallLifetimesV2(plan, program)
	group, err := calls.guardedNestedParamGroupV2(program.Funcs[fnIndex])
	if err != nil || group == nil {
		t.Fatalf("V2 guarded source identity changed: %v", err)
	}
	if err := calls.guardedNestedParamPhysicalReadsV2(program.Funcs[fnIndex], group); err == nil ||
		!strings.Contains(err.Error(), "checked Island terminal release") {
		t.Fatalf("forged V3 terminal plan bypassed V2 release transport: %v", err)
	}
}

func TestGuardedConsumeViewV3FinalValidationAfterOptimizerCommit(t *testing.T) {
	state, program := guardedViewFinalLoweredStateV3(t, guardedViewFinalSourceV3)
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil || ticket == nil {
		t.Fatalf("genuine V3 lower has no protected optimizer ticket: %v", err)
	}
	if err := state.SkipOptimizationWithGuardedConsumeViewTicketV3(ticket, program); err != nil {
		t.Fatal(err)
	}
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(program); err != nil {
		t.Fatalf("unchanged optimized-phase V3 body was not retained: %v", err)
	}
	if err := ValidateAllocationLowering(state.Plan, program); err != nil {
		t.Fatalf("optimized-phase V3 failed final validation: %v", err)
	}
	mutated := cloneGuardedViewFinalProgramV3(program)
	row := state.Plan.GuardedConsumeViewPhysicalV3[0]
	for index := range mutated.Funcs {
		if mutated.Funcs[index].Name == row.Function {
			mutated.Funcs[index].Instrs[row.Views[0].MakeIndex-1].Imm++
		}
	}
	if err := state.VerifyOptimizedGuardedConsumeViewProgramV3(mutated); err == nil {
		t.Fatal("optimized-phase retained whole-function check accepted a changed V3 body")
	}
	if err := ValidateAllocationLowering(state.Plan, mutated); err == nil ||
		strings.Contains(err.Error(), "V3 final admission remains closed") {
		t.Fatalf("changed optimized-phase V3 body reached valid-row quarantine: %v", err)
	}
}
