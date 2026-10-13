package plir

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

const conditionalTryErrorDeclarationsV1 = `enum Failure:
    case failed
struct Box:
    bytes: []u8
func make(fail: Bool, size: Int) -> Box throws Failure uses alloc, mem:
    let result: []u8 = core.make_u8(size)
    if fail:
        throw Failure.failed
    return Box(bytes: result)
func make_other(fail: Bool, size: Int) -> Box throws Failure uses alloc, mem:
    let result: []u8 = core.make_u8(size)
    if fail:
        throw Failure.failed
    return Box(bytes: result)
`

func conditionalTryErrorDeferV1(owner, condition string) string {
	return "    defer:\n        if " + condition + ":\n            drop(" + owner +
		")\n        else:\n            drop(" + owner + ")\n"
}

func conditionalTryErrorSourceV1(body, result string) string {
	return conditionalTryErrorDeclarationsV1 + "func work(flag: Bool) -> " + result +
		" throws Failure uses alloc, mem:\n" + body +
		"func main() -> Int:\n    return 0\n"
}

func conditionalTryErrorBaseBodyV1() string {
	return "    let bytes: []u8 = core.make_u8(4)\n" + conditionalTryErrorDeferV1("bytes", "flag")
}

func conditionalTryErrorPositionsV1(
	t *testing.T,
	checked semantics.CheckedFunc,
) []frontend.Position {
	t.Helper()
	var positions []frontend.Position
	for _, stmt := range checked.Decl.Body {
		var expression frontend.Expr
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			expression = value.Value
		case *frontend.ReturnStmt:
			expression = value.Value
		}
		if attempt, ok := expression.(*frontend.TryExpr); ok {
			if _, direct := attempt.X.(*frontend.CallExpr); !direct {
				t.Fatal("fixture try is not a genuine direct call")
			}
			positions = append(positions, attempt.At)
		}
	}
	if len(positions) == 0 {
		t.Fatal("fixture has no actual checked try occurrence")
	}
	return positions
}

func TestConditionalDeferredOwnedSliceTryErrorCFGV1(t *testing.T) {
	base := conditionalTryErrorBaseBodyV1()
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
			"    let late: []u8 = core.make_u8(6)\n" + conditionalTryErrorDeferV1("late", "flag") +
			"    let second: Box = try make(flag, 3)\n    return first.bytes.len + second.bytes.len\n",
			"Int", [][]string{{"bytes", "bytes"}, {"late", "late", "bytes", "bytes", "first.bytes"}}},
		{"direct_return_try", base + "    return try make(flag, 2)\n",
			"Box", [][]string{{"bytes", "bytes"}}},
		{"preexisting_owner_read_in_call", base +
			"    let pair: Box = try make(flag, bytes.len)\n    return pair.bytes.len\n",
			"Int", [][]string{{"bytes", "bytes"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, program := conditionalDeferredProgramFixtureV1(
				t,
				conditionalTryErrorSourceV1(test.body, test.result),
			)
			fn := cleanupFindFunction(t, program, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("actual checked fixture is quarantined: %#v", fn.ReleaseUnsupported)
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("checked-source authentication: %v", err)
			}
			blocks, ops, _, groups, err := conditionalDeferredShapeV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			descriptors := releaseDescriptorsInPool(program.ReleaseDescriptorPool)
			if err := verifyTryOutcomeEdgesV1(fn, blocks, ops, descriptors); err != nil {
				t.Fatal(err)
			}
			positions := conditionalTryErrorPositionsV1(t, checkedFn)
			if len(positions) != len(test.owners) {
				t.Fatalf("actual try count = %d, want %d", len(positions), len(test.owners))
			}
			count := 0
			for _, group := range groups {
				if strings.HasPrefix(group.source, "try_error@") {
					count++
				}
			}
			if count != len(positions) {
				t.Fatalf("exceptional occurrences = %d, want %d", count, len(positions))
			}
			for occurrence, position := range positions {
				var group conditionalDeferredCleanupGroupV1
				for _, candidate := range groups {
					if candidate.source == "try_error@"+sourceString(position) {
						if group.root != "" {
							t.Fatal("actual source occurrence owns more than one corridor")
						}
						group = candidate
					}
				}
				root, terminal := blocks[group.root], ops[group.terminal]
				if root.Kind != "try_error" || root.Source != sourceString(position) ||
					len(root.Preds) != 1 || group.after != "" ||
					terminal.Block != group.continuation || !conditionalDeferredTryThrowV1(terminal, root.Source) {
					t.Fatal("exceptional cleanup lost its real root or pure propagation terminal")
				}
				parent := blocks[root.Preds[0]]
				call := ops[parent.Ops[len(parent.Ops)-1]]
				var owners []string
				produced := map[string]bool{}
				for _, use := range call.ReleaseUses {
					if use.Role == ReleaseUseProduce {
						produced[use.BindingID] = true
					}
				}
				if len(produced) == 0 {
					t.Fatal("actual aggregate call has no success-only result birth")
				}
				for _, index := range group.actions {
					action := fn.CleanupPlan[index]
					owners = append(owners, action.OwnerPath)
					if produced[action.ReleaseBindingID] || !group.nodes[action.Block] || action.AfterOp != "" {
						t.Fatal("exceptional cleanup owns a success birth or escaped its corridor")
					}
				}
				if !equalStrings(owners, test.owners[occurrence]) {
					t.Fatalf("exceptional complete LIFO inventory = %v, want %v", owners, test.owners[occurrence])
				}
				if test.name == "preexisting_owner_read_in_call" {
					read := false
					for _, input := range call.Inputs {
						read = read || strings.Contains(input, "bytes.len")
					}
					if !read || !containsString(parent.Succs, root.ID) {
						t.Fatal("actual owner scalar read was not kept in the call before its error cleanup")
					}
				}
				if test.name == "changed_bool" {
					for _, guard := range group.guards {
						if !equalStrings(ops[guard].Inputs, []string{"choice"}) {
							t.Fatal("exceptional cleanup does not read the current checked Bool")
						}
					}
				}
			}
		})
	}
}

// Every mutation starts with fresh parsed and genuinely checked source, and
// an accepted baseline. Mutated ASTs/signatures are never used to construct
// the baseline. The source-only cases must first pass the structural gates.
func TestConditionalDeferredOwnedSliceTryErrorSourceRefusalsV1(t *testing.T) {
	for _, test := range []struct {
		name       string
		want       string
		sourceOnly bool
	}{
		{"wrong_real_throwing_target", "genuine checked occurrence/signature", true},
		{"changed_call_argument", "genuine checked occurrence/signature", true},
		{"changed_call_contract", "genuine checked occurrence/signature", true},
		{"changed_result_binding_birth", "checked success birth", false},
		{"missing_conditional_arm", "source cleanup inventory identity", false},
		{"missing_direct_lifo_row", "source cleanup inventory identity", false},
		{"missing_automatic_owner_row", "source cleanup inventory identity", false},
		{"changed_lifo_order", "source cleanup inventory identity", false},
		{"automatic_cleanup_in_success", "source cleanup inventory escaped its exact corridor", false},
		{"direct_cleanup_in_success", "source cleanup inventory escaped its exact corridor", false},
		{"missing_success_edge", "checked source edges", false},
		{"missing_error_edge", "conditional try error occurrence is not exact", false},
		{"duplicated_error_edge", "checked source edges", false},
		{"nonthrowing_call", "genuine checked occurrence/signature", false},
		{"dead_root_entry", "conditional try error occurrence is not exact", false},
		{"dead_arm_entry", "conditional deferred cleanup is not an exact branch", false},
		{"dead_join_entry", "conditional deferred cleanup has an invalid join", false},
		{"dead_terminal_entry", "conditional cleanup continuation disagrees", false},
		{"dead_call_entry", "checked source anchor has an inexact entrance or edge", true},
		{"root_success_read", "conditional try error root is not pure cleanup", false},
		{"arm_success_birth", "conditional deferred cleanup is not an exact branch", false},
		{"join_success_read", "unexpected operation in conditional cleanup corridor", false},
		{"terminal_success_read", "forged conditional try error terminal", false},
		{"terminal_success_birth", "forged conditional try error terminal", false},
		{"forged_error_value", "forged conditional try error terminal", false},
		{"forged_after_anchor", "conditional try error occurrence is not exact", false},
		{"swapped_try_cleanup_placement", "conditional cleanup group contains another exit", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := "    if flag:\n        let marker: Int = 0\n" +
				"    let automatic: []u8 = core.make_u8(5)\n" +
				conditionalTryErrorBaseBodyV1() +
				"    let direct: []u8 = core.make_u8(3)\n    defer:\n        drop(direct)\n" +
				"    let first: Box = try make(flag, 2)\n" +
				"    let second: Box = try make(flag, 3)\n    return first.bytes.len + second.bytes.len\n"
			checked, program := conditionalDeferredProgramFixtureV1(
				t,
				conditionalTryErrorSourceV1(body, "Int"),
			)
			fn := cleanupFindFunction(t, program, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			blocks, ops, _, groups, err := conditionalDeferredShapeV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			positions := conditionalTryErrorPositionsV1(t, checkedFn)
			var group, other conditionalDeferredCleanupGroupV1
			for _, candidate := range groups {
				if candidate.source == "try_error@"+sourceString(positions[0]) {
					group = candidate
				}
				if candidate.source == "try_error@"+sourceString(positions[1]) {
					other = candidate
				}
			}
			root := blocks[group.root]
			callBlock := root.Preds[0]
			callID := blocks[callBlock].Ops[len(blocks[callBlock].Ops)-1]
			var success string
			for _, next := range blocks[callBlock].Succs {
				if next != root.ID {
					success = next
				}
			}
			pair := []CleanupAction(nil)
			var automatic, direct int
			automatic, direct = -1, -1
			for _, index := range group.actions {
				action := fn.CleanupPlan[index]
				if action.DeferredSource != "" {
					pair = append(pair, action)
				}
				if action.OwnerPath == "automatic" {
					automatic = index
				}
				if action.OwnerPath == "direct" {
					direct = index
				}
			}
			if len(pair) != 2 || automatic < 0 || direct < 0 {
				t.Fatal("fixture lacks its intended complete error inventory")
			}
			var produced ReleaseUseV1
			for _, use := range ops[callID].ReleaseUses {
				if use.Role == ReleaseUseProduce {
					produced = use
				}
			}
			if produced.BindingID == "" {
				t.Fatal("fixture call has no success result birth")
			}
			mutateOp := func(id string, mutate func(*Operation)) {
				for index := range fn.Ops {
					if fn.Ops[index].ID == id {
						mutate(&fn.Ops[index])
						return
					}
				}
				t.Fatalf("mutation operation %q is absent", id)
			}
			addOp := func(block string, birth bool) {
				op := Operation{ID: "forged:" + test.name, Kind: OpAssign, Block: block,
					Source: root.Source, Inputs: []string{"first.bytes.len"}}
				if birth {
					op.Inputs = nil
					op.ReleaseUses = []ReleaseUseV1{produced}
				}
				fn.Ops = append(fn.Ops, op)
				for index := range fn.Blocks {
					if fn.Blocks[index].ID == block {
						fn.Blocks[index].Ops = append([]string{op.ID}, fn.Blocks[index].Ops...)
					}
				}
			}
			removeAction := func(index int) {
				fn.CleanupPlan = append(fn.CleanupPlan[:index], fn.CleanupPlan[index+1:]...)
			}
			switch test.name {
			case "wrong_real_throwing_target":
				mutateOp(callID, func(op *Operation) { op.CallTarget = "make_other" })
			case "changed_call_argument":
				mutateOp(
					callID,
					func(op *Operation) { op.Inputs = append(append([]string(nil), op.Inputs...), "bytes.len") },
				)
			case "changed_call_contract":
				mutateOp(callID, func(op *Operation) { op.CallContractDigest += ":forged" })
			case "changed_result_binding_birth":
				for index := range fn.ReleaseBindings {
					if fn.ReleaseBindings[index].ID == produced.BindingID {
						fn.ReleaseBindings[index].BirthID = group.terminal + ":output:0"
					}
				}
			case "missing_conditional_arm":
				for _, index := range group.actions {
					if fn.CleanupPlan[index].DeferredArm == "else" {
						removeAction(index)
						break
					}
				}
			case "missing_direct_lifo_row":
				removeAction(direct)
			case "missing_automatic_owner_row":
				removeAction(automatic)
			case "changed_lifo_order":
				fn.CleanupPlan[direct].Order, fn.CleanupPlan[automatic].Order =
					fn.CleanupPlan[automatic].Order, fn.CleanupPlan[direct].Order
			case "automatic_cleanup_in_success":
				fn.CleanupPlan[automatic].Block = success
			case "direct_cleanup_in_success":
				fn.CleanupPlan[direct].Block = success
			case "missing_success_edge", "missing_error_edge":
				target := success
				if test.name == "missing_error_edge" {
					target = root.ID
				}
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					if block.ID == callBlock {
						var kept []string
						for _, next := range block.Succs {
							if next != target {
								kept = append(kept, next)
							}
						}
						block.Succs = kept
					}
					if block.ID == target {
						block.Preds = nil
					}
				}
			case "duplicated_error_edge":
				for index := range fn.Blocks {
					if fn.Blocks[index].ID == callBlock {
						fn.Blocks[index].Succs = append(fn.Blocks[index].Succs, root.ID)
					}
				}
			case "nonthrowing_call":
				mutateOp(callID, func(op *Operation) { op.CallNoUnwind = true })
			case "dead_root_entry",
				"dead_arm_entry",
				"dead_join_entry",
				"dead_terminal_entry",
				"dead_call_entry":
				target := root.ID
				switch test.name {
				case "dead_arm_entry":
					target = pair[0].Block
				case "dead_join_entry":
					target = blocks[pair[0].Block].Succs[0]
				case "dead_terminal_entry":
					target = group.continuation
				case "dead_call_entry":
					target = callBlock
				}
				dead := "forged_dead:" + test.name
				fn.Blocks = append(fn.Blocks, BasicBlock{ID: dead, Kind: "dead", Succs: []string{target}})
				for index := range fn.Blocks {
					if fn.Blocks[index].ID == target {
						fn.Blocks[index].Preds = append(fn.Blocks[index].Preds, dead)
						sort.Strings(fn.Blocks[index].Preds)
					}
				}
			case "root_success_read":
				addOp(root.ID, false)
			case "arm_success_birth":
				addOp(pair[0].Block, true)
			case "join_success_read":
				addOp(blocks[pair[0].Block].Succs[0], false)
			case "terminal_success_read":
				mutateOp(
					group.terminal,
					func(op *Operation) { op.Inputs = append(op.Inputs, "first.bytes.len") },
				)
			case "terminal_success_birth":
				mutateOp(group.terminal, func(op *Operation) { op.ReleaseUses = []ReleaseUseV1{produced} })
			case "forged_error_value":
				mutateOp(group.terminal, func(op *Operation) { op.Inputs = []string{"$other_error"} })
			case "forged_after_anchor":
				for _, guard := range group.guards {
					mutateOp(guard, func(op *Operation) {
						deferred, source, _, continuation, exact := conditionalDeferredGuardTupleV1(op.Note)
						if !exact {
							t.Fatal("baseline tuple is not exact")
						}
						op.Note = conditionalDeferredGuardNoteV1(deferred, source, group.terminal, continuation)
					})
				}
			case "swapped_try_cleanup_placement":
				if len(other.actions) < 2 {
					t.Fatal("second try has no genuine corridor")
				}
				fn.CleanupPlan[automatic].Block = fn.CleanupPlan[other.actions[0]].Block
			default:
				t.Fatalf("unimplemented mutation %q", test.name)
			}
			blocks, ops, err = verifyCFG(fn)
			if err != nil {
				t.Fatalf("mutation must retain a symmetric CFG: %v", err)
			}
			if test.sourceOnly {
				if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
					t.Fatalf("source-only mutation failed the structural corridor gate: %v", err)
				}
				if err := verifyTryOutcomeEdgesV1(
					fn,
					blocks,
					ops,
					releaseDescriptorsInPool(program.ReleaseDescriptorPool),
				); err != nil {
					t.Fatalf("source-only mutation failed the ordinary outcome gate: %v", err)
				}
				if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
					fn,
					releaseDescriptorsInPool(program.ReleaseDescriptorPool),
				); err != nil {
					t.Fatalf("source-only mutation failed the ordinary owner fixed point: %v", err)
				}
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("mutation %s did not reach its intended refusal %q: %v", test.name, test.want, err)
			}
		})
	}
	for _, mutation := range []string{
		"missing_callee_signature",
		"missing_result_descriptor",
		"different_result_descriptor",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, program := conditionalDeferredProgramFixtureV1(t, conditionalTryErrorSourceV1(
				conditionalTryErrorBaseBodyV1()+"    let pair: Box = try make(flag, 2)\n    return "+
					"pair.bytes.len\n",
				"Int",
			))
			fn := cleanupFindFunction(t, program, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			sig := checked.FuncSigs["make"]
			if sig.ReturnReleaseDescriptor == nil {
				t.Fatal("baseline has no genuine result descriptor")
			}
			switch mutation {
			case "missing_callee_signature":
				delete(checked.FuncSigs, "make")
			case "missing_result_descriptor":
				sig.ReturnReleaseDescriptor = nil
				checked.FuncSigs["make"] = sig
			case "different_result_descriptor":
				ref := *sig.ReturnReleaseDescriptor
				ref.DescriptorID = fmt.Sprintf("%s:forged", ref.DescriptorID)
				sig.ReturnReleaseDescriptor = &ref
				checked.FuncSigs["make"] = sig
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil {
				t.Fatalf("%s admitted cleanup without its genuine source signature/descriptor", mutation)
			}
		})
	}
}
