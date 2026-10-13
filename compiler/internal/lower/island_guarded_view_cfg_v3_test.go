package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const guardedViewTwoExitSourceV3 = `enum Inner:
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

func TestGuardedConsumedViewPhysicalShapeV3(t *testing.T) {
	fn, releaseFn := guardedViewPhysicalFixtureV2(t, guardedViewTwoExitSourceV3)
	if releaseFn.guardedViewV3 == nil {
		t.Fatal("checked two-view source did not select the V3 lower shape")
	}
	physical, err := releaseFn.guardedConsumedViewPhysicalRowV3(fn)
	if err != nil {
		t.Fatal(err)
	}
	if len(physical.Views) != 2 || len(physical.Terminals) != 4 {
		t.Fatalf("physical anchors = %d views, %d exits", len(physical.Views), len(physical.Terminals))
	}
	if !releaseFn.guardedConsumedViewSourceAccessesV3(fn, physical) {
		t.Fatal("checked view write/read did not match physical index accesses")
	}
	plan := &allocplan.Plan{
		GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{releaseFn.guardedViewV3.row},
		GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{physical},
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
		&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedConsumedViewCanonicalEvidenceV3(t *testing.T) {
	_, state, result, _ := guardedConsumePhysicalLowerSourceV2(t,
		guardedViewTwoExitSourceV3)
	if len(state.Plan.GuardedConsumeViewCFGV3) != 1 ||
		len(state.Plan.GuardedConsumeViewPhysicalV3) != 0 ||
		len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatalf("checked, planned physical, and lower evidence rows = %d, %d, %d",
			len(state.Plan.GuardedConsumeViewCFGV3),
			len(state.Plan.GuardedConsumeViewPhysicalV3),
			len(result.Evidence.GuardedConsumeViewPhysicalV3))
	}
	plan := allocplan.ClonePlan(state.Plan)
	plan.GuardedConsumeViewPhysicalV3 = []allocplan.GuardedConsumeViewPhysicalV3{
		allocplan.CloneGuardedConsumeViewPhysicalV3(
			result.Evidence.GuardedConsumeViewPhysicalV3[0]),
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
		result.Program); err != nil {
		t.Fatalf("canonical V3 lowering lost the complete physical proof: %v", err)
	}
}

func TestGuardedConsumedViewIncrementalRebuildsProtectedCalleeV3(t *testing.T) {
	checked, state, previous, _ := guardedConsumePhysicalLowerSourceV2(t,
		guardedViewTwoExitSourceV3)
	corrupted := false
	for index := range previous.Program.Funcs {
		if previous.Program.Funcs[index].Name != "take" {
			continue
		}
		previous.Program.Funcs[index].LocalSlots = -1
		corrupted = true
	}
	if !corrupted {
		t.Fatal("missing guarded two-view callee")
	}
	result, err := LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, Options{Target: "linux-x64",
			CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true},
		previous, map[string]bool{}, map[string]bool{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 {
		t.Fatal("incremental guarded callee lacked fresh physical evidence")
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "take" && fn.LocalSlots <= 0 {
			t.Fatal("incremental lowering reused corrupted guarded callee")
		}
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	ticket, err := state.GuardedConsumeViewOptimizerTicketV3()
	if err != nil || ticket == nil {
		t.Fatalf("incremental V3 ticket=%v, error=%v", ticket, err)
	}
	if err := ticket.VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedConsumedViewBothEnumOrdinalsPhysicalV3(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		ordinal      int32
	}{
		{"held-last", guardedViewTwoExitSourceV3, 1},
		{"held-first", strings.Replace(guardedViewTwoExitSourceV3,
			"    case empty\n    case held(island, []u8)",
			"    case held(island, []u8)\n    case empty", 1), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn, releaseFn := guardedViewPhysicalFixtureV2(t, tc.source)
			if releaseFn.guardedViewV3 == nil ||
				releaseFn.guardedViewV3.ordinal != tc.ordinal {
				t.Fatal("checked enum ordinal did not reach guarded lower shape")
			}
			row, err := releaseFn.guardedConsumedViewPhysicalRowV3(fn)
			if err != nil {
				t.Fatal(err)
			}
			if !releaseFn.guardedConsumedViewSourceAccessesV3(fn, row) {
				t.Fatal("source-bound view accesses changed")
			}
			plan := &allocplan.Plan{
				GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{releaseFn.guardedViewV3.row},
				GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{row},
			}
			if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
				&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGuardedConsumedViewPhysicalMutationsV3(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*ir.IRFunc, allocplan.GuardedConsumeViewPhysicalV3)
	}{
		{"wrong-entry-case", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			fn.Instrs[row.Entry.PresentLoadIndex+3].Imm ^= 1
		}},
		{"wrong-make-owner", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			fn.Instrs[row.Views[1].MakeIndex-2].Local = row.Views[0].TokenLocal
		}},
		{"wrong-second-clear", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			fn.Instrs[row.Terminals[0].ViewClearStores[1][0]].Local = row.Views[0].TokenLocal
		}},
		{"wrong-heap-token", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			fn.Instrs[row.Terminals[0].HeapDropIndex].OwnerTokenLocal = row.Views[0].TokenLocal
		}},
		{"throw-status-becomes-success", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			fn.Instrs[row.Terminals[0].HeapDropIndex-8].Imm = 0
		}},
		{"active-branch-skips-cleanup", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			for index := range fn.Instrs {
				if fn.Instrs[index].Kind == ir.IRJmpIfZero && fn.Instrs[index].Pos.Line == 16 {
					fn.Instrs[index].Label = fn.Instrs[row.Terminals[0].IslandDropIndex+2].Label
					return
				}
			}
		}},
		{
			"active-branch-enters-inactive-arm",
			func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
				for index := range fn.Instrs {
					if fn.Instrs[index].Kind == ir.IRJmpIfZero && fn.Instrs[index].Pos.Line == 16 {
						fn.Instrs[index].Label = row.Entry.OtherLabel
						return
					}
				}
			},
		},
		{"stale-owner-read", func(fn *ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3) {
			for index := range fn.Instrs {
				if fn.Instrs[index].Kind == ir.IRLoadLocal && fn.Instrs[index].Pos.Line == 16 {
					fn.Instrs[index].Local = row.IslandCapabilityLocal
					return
				}
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn, releaseFn := guardedViewPhysicalFixtureV2(t, guardedViewTwoExitSourceV3)
			row, err := releaseFn.guardedConsumedViewPhysicalRowV3(fn)
			if err != nil {
				t.Fatal(err)
			}
			tc.change(&fn, row)
			row.PreOptFunctionDigest, err = allocplan.GuardedConsumeViewIRFuncDigestV3(fn)
			if err != nil {
				t.Fatal(err)
			}
			row, err = allocplan.FinalizeGuardedConsumeViewPhysicalV3(row)
			if err != nil {
				t.Fatal(err)
			}
			plan := &allocplan.Plan{
				GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{releaseFn.guardedViewV3.row},
				GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{row},
			}
			if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
				&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err == nil {
				t.Fatal("redigested physical mutation passed CFG and owner proof")
			}
		})
	}
}

func TestGuardedConsumedViewThrowCaseOrdinalMutationV3(t *testing.T) {
	source := strings.Replace(guardedViewTwoExitSourceV3,
		"enum Failure:\n    case bad\n",
		"enum Failure:\n    case bad\n    case other\n", 1)
	if source == guardedViewTwoExitSourceV3 {
		t.Fatal("two-case throwing source was not built")
	}
	fn, releaseFn := guardedViewPhysicalFixtureV2(t, source)
	row, err := releaseFn.guardedConsumedViewPhysicalRowV3(fn)
	if err != nil {
		t.Fatal(err)
	}
	plan := &allocplan.Plan{
		GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{releaseFn.guardedViewV3.row},
		GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{row},
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
		&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err != nil {
		t.Fatal(err)
	}
	throwIndex := -1
	for _, terminal := range row.Terminals {
		if terminal.Kind != "throw" {
			continue
		}
		throwIndex = terminal.HeapDropIndex - 9
	}
	if throwIndex < 0 || fn.Instrs[throwIndex].Kind != ir.IRConstI32 ||
		fn.Instrs[throwIndex].Imm != 0 {
		t.Fatalf("missing checked bad-case ordinal at IR %d", throwIndex)
	}
	fn.Instrs[throwIndex].Imm = 1 // Other valid Failure case, not checked bad.
	row.PreOptFunctionDigest, err = allocplan.GuardedConsumeViewIRFuncDigestV3(fn)
	if err != nil {
		t.Fatal(err)
	}
	row, err = allocplan.FinalizeGuardedConsumeViewPhysicalV3(row)
	if err != nil {
		t.Fatal(err)
	}
	plan.GuardedConsumeViewPhysicalV3[0] = row
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
		&ir.IRProgram{Funcs: []ir.IRFunc{fn}}); err == nil {
		t.Fatal("different valid thrown enum case passed redigested physical proof")
	}
}

func TestGuardedConsumedViewThrowCaseSourceReplayV3(t *testing.T) {
	source := strings.Replace(guardedViewTwoExitSourceV3,
		"enum Failure:\n    case bad\n",
		"enum Failure:\n    case bad\n    case other\n", 1)
	_, releaseFn := guardedViewPhysicalFixtureV2(t, source)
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
	var take semantics.CheckedFunc
	var allocations []allocplan.Allocation
	for _, candidate := range checked.Funcs {
		if candidate.Name == "take" {
			take = candidate
		}
	}
	for _, candidate := range state.Plan.Functions {
		if candidate.Name == "take" {
			allocations = candidate.Allocations
		}
	}
	if take.Decl == nil {
		t.Fatal("missing checked callee")
	}
	baseline := []allocplan.GuardedConsumeViewCFGV3{releaseFn.guardedViewV3.row}
	if guardedConsumedViewShapeFromCheckedV3(take, releaseFn.bindings,
		checked.Types, allocations, baseline) == nil {
		t.Fatal("canonical checked throw case did not replay")
	}
	for _, tc := range []struct {
		name string
		edit func(*allocplan.GuardedConsumeViewCFGV3, int)
	}{
		{"missing", func(row *allocplan.GuardedConsumeViewCFGV3, index int) {
			row.Source.Terminals[index].ThrowCase = nil
		}},
		{"stale-ordinal", func(row *allocplan.GuardedConsumeViewCFGV3, index int) {
			row.Source.Terminals[index].ThrowCase.Ordinal = 1
		}},
		{"foreign-type", func(row *allocplan.GuardedConsumeViewCFGV3, index int) {
			row.Source.Terminals[index].ThrowCase.Type = "Other"
		}},
		{"foreign-case", func(row *allocplan.GuardedConsumeViewCFGV3, index int) {
			row.Source.Terminals[index].ThrowCase.Case = "other"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := allocplan.CloneGuardedConsumeViewCFGV3(baseline[0])
			index := -1
			for slot, terminal := range row.Source.Terminals {
				if terminal.Kind == "throw" {
					index = slot
				}
			}
			if index < 0 {
				t.Fatal("missing checked throw terminal")
			}
			tc.edit(&row, index)
			if guardedConsumedViewShapeFromCheckedV3(take, releaseFn.bindings,
				checked.Types, allocations,
				[]allocplan.GuardedConsumeViewCFGV3{row}) != nil {
				t.Fatal("changed throw metadata passed independent checked AST replay")
			}
		})
	}
}

func TestGuardedConsumedViewCheckedWriteV3(t *testing.T) {
	fn, releaseFn := guardedViewPhysicalFixtureV2(t, guardedViewTwoExitSourceV3)
	row, err := releaseFn.guardedConsumedViewPhysicalRowV3(fn)
	if err != nil {
		t.Fatal(err)
	}
	for index := range fn.Instrs {
		if fn.Instrs[index].Kind != ir.IRIndexStoreU8 || fn.Instrs[index].Pos.Line != 14 {
			continue
		}
		fn.Instrs[index-1].Imm = 8
		if releaseFn.guardedConsumedViewSourceAccessesV3(fn, row) {
			t.Fatal("changed view write value kept its checked AST origin")
		}
		return
	}
	t.Fatal("missing source-bound view write")
}
