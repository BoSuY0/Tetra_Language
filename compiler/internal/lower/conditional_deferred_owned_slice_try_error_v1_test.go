package lower

import (
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

const conditionalTryErrorLowerDeclarationsV1 = `enum Failure:
    case failed
struct Box:
    bytes: []u8
func make(fail: Bool, size: Int) -> Box throws Failure uses alloc, mem:
    let result: []u8 = core.make_u8(size)
    if fail:
        throw Failure.failed
    return Box(bytes: result)
`

func conditionalTryErrorLowerDeferV1(owner, condition string) string {
	return "    defer:\n        if " + condition + ":\n            drop(" + owner +
		")\n        else:\n            drop(" + owner + ")\n"
}

func TestConditionalDeferredOwnedSliceTryErrorLoweringV1(t *testing.T) {
	base := "    let bytes: []u8 = core.make_u8(4)\n" + conditionalTryErrorLowerDeferV1(
		"bytes",
		"flag",
	)
	direct := "    let direct: []u8 = core.make_u8(3)\n    defer:\n        drop(direct)\n"
	one := "    let pair: Box = try make(flag, 2)\n    return pair.bytes.len\n"
	for _, test := range []struct {
		name   string
		body   string
		result string
		owners [][]string
	}{
		{"one_try", base + one, "Int", [][]string{{"bytes", "bytes"}}},
		{
			"changed_bool",
			"    var choice: Bool = false\n" + strings.Replace(base, "if flag:", "if choice:", 1) +
				"    choice = true\n" + one,
			"Int",
			[][]string{{"bytes", "bytes"}},
		},
		{
			"conditional_then_direct_lifo",
			base + direct + one,
			"Int",
			[][]string{{"direct", "bytes", "bytes"}},
		},
		{
			"direct_then_conditional_lifo",
			direct + base + one,
			"Int",
			[][]string{{"bytes", "bytes", "direct"}},
		},
		{"automatic_owner", "    let automatic: []u8 = core.make_u8(5)\n" + base + one,
			"Int", [][]string{{"bytes", "bytes", "automatic"}}},
		{"two_sequential_tries", base + "    let first: Box = try make(flag, 2)\n" +
			"    let second: Box = try make(flag, 3)\n    return first.bytes.len + second.bytes.len\n",
			"Int", [][]string{{"bytes", "bytes"}, {"bytes", "bytes", "first.bytes"}}},
		{"later_registration", base + "    let first: Box = try make(flag, 2)\n" +
			"    let late: []u8 = core.make_u8(6)\n" + conditionalTryErrorLowerDeferV1("late", "flag") +
			"    let second: Box = try make(flag, 3)\n    return first.bytes.len + second.bytes.len\n",
			"Int", [][]string{{"bytes", "bytes"}, {"late", "late", "bytes", "bytes", "first.bytes"}}},
		{
			"direct_return_try",
			base + "    return try make(flag, 2)\n",
			"Box",
			[][]string{{"bytes", "bytes"}},
		},
		{"preexisting_owner_read_in_call", base +
			"    let pair: Box = try make(flag, bytes.len)\n    return pair.bytes.len\n",
			"Int", [][]string{{"bytes", "bytes"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := conditionalTryErrorLowerDeclarationsV1 + "func work(flag: Bool) -> " + test.result +
				" throws Failure uses alloc, mem:\n" + test.body + "func main() -> Int:\n    return 0\n"
			checked, state := aggregateDataflowCheckedStateV1(t, source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := allocplan.VerifyReleasePlanForProgram(state.Plan, state.PLIR); err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "work")
			checkedFn, logical, planned := conditionalDeferredLowerFixturePartsV1(
				t,
				checked,
				state.PLIR,
				state.Plan,
			)
			physicalChecked := conditionalDeferredPhysicalCheckedFunctionV1(t, checked, checkedFn, fn)
			sources, err := plir.CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, logical, checked)
			if err != nil {
				t.Fatal(err)
			}
			var positions []frontend.Position
			var resultNames []string
			for _, stmt := range checkedFn.Decl.Body {
				var value frontend.Expr
				name := "$return"
				switch current := stmt.(type) {
				case *frontend.LetStmt:
					value, name = current.Value, current.Name
				case *frontend.ReturnStmt:
					value = current.Value
				}
				if attempt, ok := value.(*frontend.TryExpr); ok {
					if _, direct := attempt.X.(*frontend.CallExpr); !direct {
						t.Fatal("fixture try is not direct")
					}
					positions = append(positions, attempt.At)
					resultNames = append(resultNames, name)
				}
			}
			if len(positions) != len(test.owners) {
				t.Fatal("actual checked try occurrence count changed")
			}
			plans := map[string]allocplan.ReleasePlanV1{}
			planForOrder := map[int]string{}
			owners := map[string]string{}
			for _, binding := range planned.ReleaseBindings {
				_, owner, _ := strings.Cut(binding.ValueID, ":")
				owners[binding.ID] = owner
			}
			for _, plan := range planned.Releases {
				plans[plan.ID] = plan
				if order, found := strings.CutPrefix(plan.ActionID, "cleanup:"); found {
					value, err := strconv.Atoi(order)
					if err != nil || planForOrder[value] != "" {
						t.Fatal("ambiguous cleanup release plan")
					}
					planForOrder[value] = plan.ID
				}
			}
			labels := map[int]int{}
			dropAt, releaseAt, token := map[string]int{}, map[string]int{}, map[string]int{}
			dropCount, releaseCount := map[string]int{}, map[string]int{}
			for index, instruction := range fn.Instrs {
				if instruction.Kind == ir.IRLabel {
					labels[instruction.Label] = index
				}
				id := instruction.ReleasePlan.PlanID
				if instruction.Kind == ir.IRDropOwned {
					dropCount[id]++
					dropAt[id], token[id] = index, instruction.OwnerTokenLocal
					if id == "" || !instruction.HasOwnerToken {
						t.Fatal("physical drop lacks its exact token plan")
					}
				}
				if instruction.Kind == ir.IRReleaseAllocation {
					releaseCount[id]++
					releaseAt[id] = index
				}
			}
			for occurrence, position := range positions {
				outcomeJump, propagation := -1, -1
				var successLabel int
				for index, instruction := range fn.Instrs {
					if instruction.Pos != position {
						continue
					}
					if instruction.Kind == ir.IRJmpIfZero && outcomeJump < 0 {
						outcomeJump, successLabel = index, instruction.Label
					}
					if instruction.Kind == ir.IRReturn {
						if propagation >= 0 {
							t.Fatal("ambiguous actual try propagation return")
						}
						propagation = index
					}
				}
				success, found := labels[successLabel]
				if outcomeJump < 0 || propagation <= outcomeJump || !found || success <= propagation {
					t.Fatal("success does not bypass a separate exceptional propagation return")
				}
				var actions []plir.CleanupAction
				errorPlans := map[string]bool{}
				pairs := map[string][]string{}
				for _, action := range logical.CleanupPlan {
					if action.Source != "try_error@"+frontend.FormatPos(position) ||
						action.ReleaseBindingID == "" {
						continue
					}
					actions = append(actions, action)
					id := planForOrder[action.Order]
					plan, exists := plans[id]
					if !exists || id == "" || plan.BindingID != action.ReleaseBindingID {
						t.Fatal("exceptional action has no exact plan")
					}
					if errorPlans[id] {
						t.Fatal("exceptional source reuses a release plan")
					}
					errorPlans[id] = true
					if dropCount[id] != 1 || releaseCount[id] != 1 ||
						dropAt[id] <= outcomeJump || releaseAt[id] != dropAt[id]+1 || releaseAt[id] >= propagation {
						t.Fatal("exact exceptional drop/release is absent, repeated or outside the error path")
					}
					if action.DeferredSource != "" {
						pairs[action.DeferredConditionOp] = append(pairs[action.DeferredConditionOp], id)
					}
				}
				if len(actions) != len(test.owners[occurrence]) || len(pairs) == 0 {
					t.Fatal("incomplete actual exceptional inventory")
				}
				var physicalOrder []string
				for _, instruction := range fn.Instrs[outcomeJump+1 : propagation] {
					if instruction.Kind == ir.IRDropOwned {
						id := instruction.ReleasePlan.PlanID
						if !errorPlans[id] {
							t.Fatal("unplanned owner release was inserted in the exceptional interval")
						}
						physicalOrder = append(physicalOrder, owners[plans[id].BindingID])
					}
				}
				if strings.Join(physicalOrder, ",") != strings.Join(test.owners[occurrence], ",") {
					t.Fatalf("physical exceptional LIFO = %v, want %v", physicalOrder, test.owners[occurrence])
				}
				for _, pair := range pairs {
					if len(pair) != 2 || pair[0] == pair[1] || token[pair[0]] != token[pair[1]] {
						t.Fatal("exceptional alternatives do not have distinct complete plans and one owner token")
					}
					conditionalDeferredIRArmLayoutV1(t, fn, pair[0], pair[1])
				}
				// The result at this occurrence is success-only. An earlier
				// result may legitimately be preexisting at a later try.
				resultName := resultNames[occurrence]
				resultTokens := map[int]bool{}
				for id, plan := range plans {
					owner := owners[plan.BindingID]
					if owner == resultName || strings.HasPrefix(owner, resultName+".") {
						if dropCount[id] != 0 {
							resultTokens[token[id]] = true
						}
					}
				}
				local, localFound := physicalChecked.Locals[resultName]
				for _, instruction := range fn.Instrs[outcomeJump+1 : propagation] {
					if (instruction.Kind == ir.IRLoadLocal || instruction.Kind == ir.IRStoreLocal) &&
						(resultTokens[instruction.Local] ||
							localFound &&
								instruction.Local >= local.Base &&
								instruction.Local < local.Base+local.SlotCount) {
						t.Fatal("exceptional path reads, stores or acquires a success-only result/token")
					}
				}
				if test.name == "changed_bool" {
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
					if assignment == nil {
						t.Fatal("fixture has no actual later Bool assignment")
					}
					lastStore := -1
					for index := 0; index < outcomeJump; index++ {
						if fn.Instrs[index].Kind == ir.IRStoreLocal && fn.Instrs[index].Local == choice.Base &&
							fn.Instrs[index].Pos == assignment.At {
							if lastStore >= 0 {
								t.Fatal("later Bool assignment has multiple physical stores")
							}
							lastStore = index
						}
					}
					guard := -1
					var conditionPosition frontend.Position
					for _, action := range actions {
						if action.DeferredSource == "" {
							continue
						}
						if action.DeferredArm != "then" {
							continue
						}
						shape := sources[action.DeferredSource]
						if shape.Branch == nil {
							t.Fatal("fixture has no checked deferred branch")
						}
						condition, scalar := shape.Branch.Cond.(*frontend.IdentExpr)
						if !scalar || condition.Name != "choice" {
							t.Fatal("deferred condition does not read the assigned Bool")
						}
						conditionPosition = condition.Pos()
						for index := outcomeJump + 1; index < propagation; index++ {
							if fn.Instrs[index].Kind == ir.IRJmpIfZero && fn.Instrs[index].Pos == shape.Branch.At {
								if guard >= 0 {
									t.Fatal("deferred Bool has multiple exceptional branches")
								}
								guard = index
							}
						}
					}
					if lastStore < 0 || guard <= lastStore || guard < 1 ||
						fn.Instrs[guard-1].Kind != ir.IRLoadLocal || fn.Instrs[guard-1].Local != choice.Base ||
						fn.Instrs[guard-1].Pos != conditionPosition {
						t.Fatal("exceptional cleanup captured the Bool before its later source assignment")
					}
				}
				if test.name == "preexisting_owner_read_in_call" {
					call := -1
					for index := 0; index < outcomeJump; index++ {
						if fn.Instrs[index].Kind == ir.IRCall && fn.Instrs[index].Name == "make" {
							call = index
						}
					}
					owner := physicalChecked.Locals["bytes"]
					read := false
					for index := 0; index < call; index++ {
						instruction := fn.Instrs[index]
						read = read || instruction.Kind == ir.IRLoadLocal && instruction.Local >= owner.Base &&
							instruction.Local < owner.Base+owner.SlotCount
					}
					if call < 0 || !read {
						t.Fatal("call argument owner read was moved after exceptional cleanup")
					}
				}
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}
