package lower

import (
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestConditionalDeferredOwnedSliceCleanupOnExitV1(t *testing.T) {
	const cleanup = `    defer:
        if flag:
            drop(bytes)
        else:
            drop(bytes)
`
	work := func(body string) string {
		return "func work(flag: Bool) -> Int\nuses alloc, mem:\n" + body +
			"func main() -> Int:\n    return 0\n"
	}
	base := work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup + "    return bytes.len - 4\n")
	for _, test := range []struct {
		name   string
		source string
		path   string
		loop   bool
	}{
		{name: "return", source: base, path: "bytes"},
		{name: "consume_parameter", source: `
func work(bytes: consume []u8, flag: Bool) -> Int
uses alloc, mem:
    defer:
        if flag:
            drop(bytes)
        else:
            drop(bytes)
    return bytes.len - 4
func main() -> Int:
    return 0
`, path: "bytes"},
		{name: "literal_true", source: strings.Replace(base, "if flag:", "if true:", 1), path: "bytes"},
		{name: "literal_false", source: strings.Replace(base, "if flag:", "if false:", 1), path: "bytes"},
		{name: "changed_bool_is_read_at_exit", source: work(
			"    var choice: Bool = false\n    let bytes: []u8 = core.make_u8(4)\n" +
				strings.Replace(cleanup, "if flag:", "if choice:", 1) +
				"    choice = true\n    return bytes.len - 4\n"), path: "bytes"},
		{name: "throw", source: "enum Failure:\n    case bad\n" +
			strings.Replace(
				work("    let bytes: []u8 = core.make_u8(4)\n"+cleanup+"    throw Failure.bad\n"),
				"work(flag: Bool) -> Int",
				"work(flag: Bool) -> Int throws Failure",
				1,
			), path: "bytes"},
		{name: "block_fallthrough", source: work(`    if flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(bytes)
            else:
                drop(bytes)
        let before: Int = bytes.len
    return 0
`)},
		{name: "same_block_lexical_exit_then_return", source: work(`    unsafe:
        let inner: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(inner)
            else:
                drop(inner)
        let before: Int = inner.len
    let bytes: []u8 = core.make_u8(4)
` + cleanup + "    return bytes.len - 4\n")},
		{name: "break", source: work(`    while flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(bytes)
            else:
                drop(bytes)
        break
    return 0
`), loop: true},
		{name: "continue", source: work(`    while flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(bytes)
            else:
                drop(bytes)
        continue
    return 0
`), loop: true},
		{name: "outer_defer_stays_pending_on_break", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    while flag:\n        break\n    return bytes.len - 4\n"), loop: true},
		{name: "two_return_sites", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    if flag:\n        return bytes.len - 4\n    return bytes.len - 4\n"), path: "bytes"},
		{name: "conditional_then_direct_lifo", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n    return " +
				"bytes.len - 4\n"),
			path: "second,bytes"},
		{name: "direct_then_conditional_lifo", source: work(
			"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n" +
				"    let bytes: []u8 = core.make_u8(4)\n" + cleanup + "    return bytes.len - 4\n"),
			path: "bytes,second"},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, test.source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "work")
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			checkedFn, logical, planned := conditionalDeferredLowerFixturePartsV1(
				t,
				checked,
				state.PLIR,
				state.Plan,
			)
			owners := map[string]string{}
			for _, binding := range planned.ReleaseBindings {
				_, owner, _ := strings.Cut(binding.ValueID, ":")
				owners[binding.ID] = owner
			}
			plans := map[string]allocplan.ReleasePlanV1{}
			for _, release := range planned.Releases {
				plans[release.ID] = release
			}
			drops, releases := map[string]int{}, map[string]int{}
			tokens := map[string]int{}
			for _, instr := range fn.Instrs {
				if instr.Kind == ir.IRDropOwned {
					drops[instr.ReleasePlan.PlanID]++
					tokens[instr.ReleasePlan.PlanID] = instr.OwnerTokenLocal
					if !instr.HasOwnerToken || instr.ReleasePlan.PlanID == "" {
						t.Fatal("deferred drop has no authenticated token plan")
					}
				}
				if instr.Kind == ir.IRReleaseAllocation {
					releases[instr.ReleasePlan.PlanID]++
				}
			}
			pairs := map[string][]string{}
			for _, action := range logical.CleanupPlan {
				if action.DeferredSource == "" {
					continue
				}
				for _, release := range planned.Releases {
					if release.ActionID == "cleanup:"+strconv.Itoa(action.Order) {
						pairs[action.DeferredConditionOp] = append(pairs[action.DeferredConditionOp], release.ID)
					}
				}
			}
			if len(pairs) == 0 {
				t.Fatal("no conditional deferred plans were produced")
			}
			for _, pair := range pairs {
				if len(pair) != 2 || pair[0] == pair[1] || tokens[pair[0]] != tokens[pair[1]] ||
					drops[pair[0]] != 1 ||
					drops[pair[1]] != 1 ||
					releases[pair[0]] != 1 ||
					releases[pair[1]] != 1 {
					t.Fatalf("physical alternatives do not share one token with distinct complete plans: %v", pair)
				}
				conditionalDeferredIRArmLayoutV1(t, fn, pair[0], pair[1])
			}
			if strings.Contains(test.name, "lifo") {
				var order []string
				for _, instr := range fn.Instrs {
					if instr.Kind == ir.IRDropOwned {
						order = append(order, owners[plans[instr.ReleasePlan.PlanID].BindingID])
					}
				}
				want := strings.Replace(test.path, "bytes", "bytes,bytes", 1)
				if strings.Join(order, ",") != want {
					t.Fatalf("physical cleanup groups = %v, want %s", order, want)
				}
			}
			if test.name == "changed_bool_is_read_at_exit" {
				physicalChecked := conditionalDeferredPhysicalCheckedFunctionV1(t, checked, checkedFn, fn)
				choice, exists := physicalChecked.Locals["choice"]
				if !exists || choice.SlotCount != 1 {
					t.Fatal("changed Bool has no mapped scalar local")
				}
				var assignment *frontend.AssignStmt
				for _, stmt := range checkedFn.Decl.Body {
					if candidate, ok := stmt.(*frontend.AssignStmt); ok {
						if target, ok := candidate.Target.(*frontend.IdentExpr); ok && target.Name == "choice" {
							value, literal := candidate.Value.(*frontend.BoolLitExpr)
							if assignment != nil || !literal || !value.Value {
								t.Fatal("fixture has no unique later true assignment to the Bool")
							}
							assignment = candidate
						}
					}
				}
				sources, err := plir.CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, logical, checked)
				if err != nil {
					t.Fatal(err)
				}
				if assignment == nil || len(sources) != 1 {
					t.Fatal("fixture has no exact assignment and deferred source")
				}
				var branch *frontend.IfStmt
				for _, source := range sources {
					branch = source.Branch
				}
				if branch == nil {
					t.Fatal("fixture has no checked deferred branch")
				}
				condition, scalar := branch.Cond.(*frontend.IdentExpr)
				if !scalar || condition.Name != "choice" {
					t.Fatal("deferred condition does not read the assigned Bool")
				}
				lastStore, conditionalRead, conditionalJump := -1, -1, -1
				for index, instr := range fn.Instrs {
					if instr.Kind == ir.IRStoreLocal && instr.Local == choice.Base && instr.Pos == assignment.At {
						if lastStore >= 0 {
							t.Fatal("later Bool assignment has multiple physical stores")
						}
						lastStore = index
					}
					if instr.Kind == ir.IRLoadLocal && instr.Local == choice.Base && instr.Pos == condition.Pos() {
						if conditionalRead >= 0 {
							t.Fatal("deferred Bool has multiple physical reads")
						}
						conditionalRead = index
					}
					if instr.Kind == ir.IRJmpIfZero && instr.Pos == branch.At {
						if conditionalJump >= 0 {
							t.Fatal("deferred Bool has multiple physical branches")
						}
						conditionalJump = index
					}
				}
				if lastStore < 0 || conditionalRead <= lastStore || conditionalJump != conditionalRead+1 {
					t.Fatal("deferred Bool was evaluated before the later scalar assignment")
				}
			}
			if !test.loop && test.name != "block_fallthrough" {
				sources, err := plir.CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, logical, checked)
				if err != nil {
					t.Fatal(err)
				}
				for _, exit := range conditionalDeferredExitExpressionsV1(checkedFn.Decl.Body) {
					exitIndex := -1
					for index, instr := range fn.Instrs {
						if instr.Kind == ir.IRReturn && instr.Pos == exit.position {
							exitIndex = index
							break
						}
					}
					guardIndex := -1
					for _, action := range logical.CleanupPlan {
						if action.DeferredSource == "" ||
							action.Source != "return@"+frontend.FormatPos(exit.position) &&
								action.Source != "throw@"+frontend.FormatPos(exit.position) {
							continue
						}
						shape := sources[action.DeferredSource]
						for index, instr := range fn.Instrs {
							if index > guardIndex && index < exitIndex && instr.Kind == ir.IRJmpIfZero &&
								instr.Pos == shape.Branch.At {
								guardIndex = index
							}
						}
					}
					valueBeforeGuard := false
					for index, instr := range fn.Instrs {
						valueBeforeGuard = valueBeforeGuard || index < guardIndex && instr.Pos == exit.value.Pos()
					}
					if exitIndex < 0 || guardIndex < 0 || !valueBeforeGuard {
						t.Fatal("return/throw value was not evaluated before its deferred condition and release")
					}
				}
			}
		})
	}
	for _, mutation := range []string{
		"missing_arm_plan",
		"shared_arm_plan_id",
		"sequential_arm_order",
		"different_source_condition",
		"all_source_markers_removed",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, base, true)
			checkedFn, logical, planned := conditionalDeferredLowerFixturePartsV1(
				t,
				checked,
				state.PLIR,
				state.Plan,
			)
			f, err := buildCanonicalReleaseFunctionWithSourceV1(
				checkedFn,
				logical,
				planned,
				state.Plan,
				checked.Types,
				checked,
				nil,
				state.PLIR,
			)
			if err != nil {
				t.Fatal(err)
			}
			if mutation == "sequential_arm_order" {
				for _, pair := range f.cleanupBySource {
					if len(pair) == 2 {
						if err := f.verifyConditionalDeferredCleanupOrderV1(
							[]allocplan.ReleasePlanV1{pair[1], pair[0]},
						); err == nil {
							t.Fatal("swapped sequential arm plans were accepted")
						}
						return
					}
				}
				t.Fatal("baseline did not contain an ordered conditional pair")
			}
			planned.Releases = append([]allocplan.ReleasePlanV1(nil), planned.Releases...)
			var arms []int
			for index, release := range planned.Releases {
				if strings.HasPrefix(release.ActionID, "cleanup:") {
					arms = append(arms, index)
				}
			}
			if len(arms) != 2 {
				t.Fatalf("baseline has %d arm plans, want two", len(arms))
			}
			switch mutation {
			case "missing_arm_plan":
				planned.Releases = append(planned.Releases[:arms[1]], planned.Releases[arms[1]+1:]...)
			case "shared_arm_plan_id":
				planned.Releases[arms[1]].ID = planned.Releases[arms[0]].ID
			case "all_source_markers_removed":
				for index := range logical.CleanupPlan {
					logical.CleanupPlan[index].DeferredSource = ""
					logical.CleanupPlan[index].DeferredArm = ""
					logical.CleanupPlan[index].DeferredConditionOp = ""
				}
				for index := range logical.Ops {
					if strings.HasPrefix(logical.Ops[index].Note, "conditional-defer:") {
						logical.Ops[index].Note = ""
					}
					if logical.Ops[index].DeferredExitStageOpV1 != "" {
						logical.Ops[index].Inputs[0] = logical.Ops[index].DeferredExitOriginalV1
						logical.Ops[index].DeferredExitOriginalV1 = ""
						logical.Ops[index].DeferredExitStagedV1 = ""
						logical.Ops[index].DeferredExitStageOpV1 = ""
					}
				}
			case "different_source_condition":
				// This mutation owns the fresh checked fixture created above.
				for index, op := range logical.Ops {
					if strings.HasPrefix(op.Note, "conditional-defer:") {
						logical.Ops[index].Inputs = []string{"bool:false"}
					}
				}
			}
			if err := f.bindConditionalDeferredCleanupPlansV1(checkedFn, logical, planned); err == nil {
				t.Fatal("conditional cleanup binder accepted a missing, shared, or different-source arm plan")
			}
		})
	}
}

func conditionalDeferredLowerFixturePartsV1(
	t *testing.T,
	checked *semantics.CheckedProgram,
	prog *plir.Program,
	plan *allocplan.Plan,
) (semantics.CheckedFunc, plir.Function, allocplan.FunctionPlan) {
	t.Helper()
	var checkedFn semantics.CheckedFunc
	var logical plir.Function
	var planned allocplan.FunctionPlan
	for _, fn := range checked.Funcs {
		if fn.Name == "work" {
			checkedFn = fn
		}
	}
	for _, fn := range prog.Funcs {
		if fn.Name == "work" {
			logical = fn
		}
	}
	for _, fn := range plan.Functions {
		if fn.Name == "work" {
			planned = fn
		}
	}
	if checkedFn.Decl == nil || logical.Name == "" || planned.Name == "" {
		t.Fatal("work is absent from the checked source, PLIR, or plan")
	}
	return checkedFn, logical, planned
}

// Replay the same checked CallABI and local mapping used by real lowering.
// The emitted function must bind that ABI before a test reads local operands.
func conditionalDeferredPhysicalCheckedFunctionV1(
	t *testing.T,
	checked *semantics.CheckedProgram,
	checkedFn semantics.CheckedFunc,
	fn ir.IRFunc,
) semantics.CheckedFunc {
	t.Helper()
	sig, exists := checked.FuncSigs[checkedFn.Name]
	if !exists || fn.Name != checkedFn.Name {
		t.Fatal("physical observation has no exact checked function signature")
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		checkedFn.Name, sig, checked.Types, checked.ReleaseDescriptors, "linux-x64", true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if abi == nil || !fn.RequiresCallABIDigest ||
		fn.CallABIDigest != physicalCallABIDigest(abi) ||
		fn.LogicalCallABIDigest != logicalCallABIDigest(abi) ||
		fn.ParamSlots != physicalParamSlots(checkedFn.ParamSlots, abi) ||
		fn.SourceValueBaseLocal != physicalSourceValueBaseSlot(abi) {
		t.Fatal("physical local observation is not bound to the actual checked CallABI")
	}
	return shiftCheckedFuncLocalsForCallABIV3(checkedFn, abi, nil)
}

type conditionalDeferredExitExpressionV1 struct {
	position frontend.Position
	value    frontend.Expr
}

func conditionalDeferredExitExpressionsV1(
	body []frontend.Stmt,
) []conditionalDeferredExitExpressionV1 {
	var out []conditionalDeferredExitExpressionV1
	for _, stmt := range body {
		switch value := stmt.(type) {
		case *frontend.ReturnStmt:
			out = append(out, conditionalDeferredExitExpressionV1{value.At, value.Value})
		case *frontend.ThrowStmt:
			out = append(out, conditionalDeferredExitExpressionV1{value.At, value.Value})
		case *frontend.IfStmt:
			out = append(out, conditionalDeferredExitExpressionsV1(value.Then)...)
			out = append(out, conditionalDeferredExitExpressionsV1(value.Else)...)
		}
	}
	return out
}

// The two complete physical pairs must be alternatives in the actual IR.
func conditionalDeferredIRArmLayoutV1(t *testing.T, fn ir.IRFunc, thenPlan, elsePlan string) {
	t.Helper()
	labels := map[int]int{}
	thenDrop, thenRelease, elseDrop, elseRelease := -1, -1, -1, -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = index
		}
		if instr.ReleasePlan.PlanID == thenPlan && instr.Kind == ir.IRDropOwned {
			thenDrop = index
		}
		if instr.ReleasePlan.PlanID == thenPlan && instr.Kind == ir.IRReleaseAllocation {
			thenRelease = index
		}
		if instr.ReleasePlan.PlanID == elsePlan && instr.Kind == ir.IRDropOwned {
			elseDrop = index
		}
		if instr.ReleasePlan.PlanID == elsePlan && instr.Kind == ir.IRReleaseAllocation {
			elseRelease = index
		}
	}
	if thenDrop < 0 || thenRelease != thenDrop+1 || elseDrop <= thenRelease ||
		elseRelease != elseDrop+1 {
		t.Fatal("conditional arms do not contain contiguous complete drop/release pairs")
	}
	guard, elseLabel, joinLabel := -1, -1, -1
	for index, instr := range fn.Instrs {
		if index < thenDrop && instr.Kind == ir.IRJmpIfZero {
			if label, found := labels[instr.Label]; found && label > thenRelease && label < elseDrop {
				guard, elseLabel = index, label
			}
		}
		if index > thenRelease && index < elseDrop && instr.Kind == ir.IRJmp {
			if label, found := labels[instr.Label]; found && label > elseRelease {
				joinLabel = label
			}
		}
	}
	if guard < 0 || elseLabel < 0 || joinLabel < 0 {
		t.Fatal("both arm releases were emitted sequentially instead of behind a condition and join")
	}
}
