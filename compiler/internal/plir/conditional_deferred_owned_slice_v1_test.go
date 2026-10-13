package plir

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

func TestConditionalDeferredOwnedSliceCleanupCFGV1(t *testing.T) {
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
		name       string
		source     string
		pairs      int
		noLoopExit bool
	}{
		{name: "return", source: base, pairs: 1},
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
`, pairs: 1},
		{name: "literal_true", source: strings.Replace(base, "if flag:", "if true:", 1), pairs: 1},
		{name: "literal_false", source: strings.Replace(base, "if flag:", "if false:", 1), pairs: 1},
		{name: "changed_bool_is_read_at_exit", source: work(
			"    var choice: Bool = false\n    let bytes: []u8 = core.make_u8(4)\n" +
				strings.Replace(cleanup, "if flag:", "if choice:", 1) +
				"    choice = true\n    return bytes.len - 4\n"), pairs: 1},
		{name: "throw", source: "enum Failure:\n    case bad\n" +
			strings.Replace(
				work("    let bytes: []u8 = core.make_u8(4)\n"+cleanup+"    throw Failure.bad\n"),
				"work(flag: Bool) -> Int",
				"work(flag: Bool) -> Int throws Failure",
				1,
			), pairs: 1},
		{name: "block_fallthrough", source: work(`    if flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(bytes)
            else:
                drop(bytes)
        let before: Int = bytes.len
    return 0
`), pairs: 1},
		{name: "same_block_lexical_exit_then_return", source: work(`    unsafe:
        let inner: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(inner)
            else:
                drop(inner)
        let before: Int = inner.len
    let bytes: []u8 = core.make_u8(4)
` + cleanup + "    return bytes.len - 4\n"), pairs: 2},
		{name: "break", source: work(`    while flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(bytes)
            else:
                drop(bytes)
        break
    return 0
`), pairs: 1},
		{name: "continue", source: work(`    while flag:
        let bytes: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(bytes)
            else:
                drop(bytes)
        continue
    return 0
`), pairs: 1},
		{name: "outer_defer_stays_pending_on_break", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    while flag:\n        break\n    return bytes.len - 4\n"), pairs: 1, noLoopExit: true},
		{name: "two_return_sites", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    if flag:\n        return bytes.len - 4\n    return bytes.len - 4\n"), pairs: 2},
		{name: "conditional_then_direct_lifo", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n    return " +
				"bytes.len - 4\n"),
			pairs: 1},
		{name: "direct_then_conditional_lifo", source: work(
			"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n" +
				"    let bytes: []u8 = core.make_u8(4)\n" + cleanup + "    return bytes.len - 4\n"), pairs: 1},
		{
			name:   "constant_return_without_snapshot",
			source: strings.Replace(base, "return bytes.len - 4", "return 0", 1),
			pairs:  1,
		},
		{name: "lexical_cleanup_then_later_constant_return", source: work(`    unsafe:
        let inner: []u8 = core.make_u8(4)
        defer:
            if flag:
                drop(inner)
            else:
                drop(inner)
        let before: Int = inner.len
    return 0
`), pairs: 1},
		{name: "conditional_then_direct_owner_snapshot", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n    return " +
				"second.len - 8\n"),
			pairs: 1},
		{name: "direct_then_conditional_owner_snapshot", source: work(
			"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n" +
				"    let bytes: []u8 = core.make_u8(4)\n" + cleanup + "    return second.len - 8\n"), pairs: 1},
		{name: "conditional_then_automatic_constant_return", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    return 0\n"), pairs: 1},
		{
			name:   "independent_owned_allocation_return",
			source: conditionalDeferredOwnedReturnFixtureV1(cleanup),
			pairs:  1,
		},
		{name: "automatic_owner_exit_snapshot", source: work(
			"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    return second.len - 8\n"), pairs: 1},
		{
			name:   "closed_enum_match_return_occurrences",
			source: conditionalDeferredClosedEnumFixtureV1(cleanup),
			pairs:  2,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(t, test.source)
			fn := cleanupFindFunction(t, prog, "work")
			if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
				t.Fatal(err)
			}
			var checkedFn semantics.CheckedFunc
			for _, candidate := range checked.Funcs {
				if candidate.Name == "work" {
					checkedFn = candidate
				}
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatal(err)
			}
			pairs := map[string][]CleanupAction{}
			for _, action := range fn.CleanupPlan {
				if action.DeferredSource != "" {
					pairs[action.DeferredConditionOp] = append(pairs[action.DeferredConditionOp], action)
					if test.noLoopExit &&
						(strings.HasPrefix(action.Source, "break@") ||
							strings.HasPrefix(action.Source, "continue@")) {
						t.Fatal("loop transfer executed an outer deferred reservation")
					}
				}
			}
			if len(pairs) != test.pairs {
				t.Fatalf("conditional exit pairs = %d, want %d", len(pairs), test.pairs)
			}
			for _, pair := range pairs {
				if len(pair) != 2 || pair[0].Block == pair[1].Block ||
					pair[0].ReleaseBindingID != pair[1].ReleaseBindingID {
					t.Fatalf("not two paths to the same reserved token: %#v", pair)
				}
				for _, action := range fn.CleanupPlan {
					if action.ReleaseBindingID == pair[0].ReleaseBindingID &&
						action.Kind != cleanupKindDeferredOwned {
						t.Fatal("reserved token also has automatic cleanup")
					}
				}
			}
			for _, op := range fn.Ops {
				if op.Kind == OpRelease {
					t.Fatal("deferred arm became an explicit drop at registration")
				}
			}
			if strings.Contains(test.name, "lifo") {
				var owners []string
				for _, action := range fn.CleanupPlan {
					if strings.HasPrefix(action.Source, "return@") {
						owners = append(owners, action.OwnerPath)
					}
				}
				want := "second,bytes,bytes"
				if test.name == "direct_then_conditional_lifo" {
					want = "bytes,bytes,second"
				}
				if strings.Join(owners, ",") != want {
					t.Fatalf("cleanup order = %v, want %s", owners, want)
				}
			}
		})
	}
	for _, mutation := range []string{
		"missing_else_action", "swapped_arm", "sequential_double_release",
		"different_binding",
		"exit_copy_after_cleanup",
		"condition_source_mismatch",
		"duplicate_arm_action",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(t, base)
			// Each mutation owns a fresh source-checked, verified fixture.
			fn := cleanupFindFunction(t, prog, "work")
			thenIndex, elseIndex := -1, -1
			for index, action := range fn.CleanupPlan {
				if action.DeferredArm == "then" {
					thenIndex = index
				}
				if action.DeferredArm == "else" {
					elseIndex = index
				}
			}
			if thenIndex < 0 || elseIndex < 0 {
				t.Fatal("baseline did not contain both arms")
			}
			switch mutation {
			case "missing_else_action":
				fn.CleanupPlan = append(fn.CleanupPlan[:elseIndex], fn.CleanupPlan[elseIndex+1:]...)
			case "swapped_arm":
				fn.CleanupPlan[elseIndex].DeferredArm = "then"
			case "different_binding":
				fn.CleanupPlan[elseIndex].ReleaseBindingID += ":wrong"
			case "duplicate_arm_action":
				duplicate := fn.CleanupPlan[thenIndex]
				duplicate.Order = len(fn.CleanupPlan)
				fn.CleanupPlan = append(fn.CleanupPlan, duplicate)
			case "sequential_double_release":
				left, right := fn.CleanupPlan[thenIndex], fn.CleanupPlan[elseIndex]
				var guardBlock, join string
				for _, op := range fn.Ops {
					if op.ID == left.DeferredConditionOp {
						guardBlock = op.Block
					}
				}
				for _, block := range fn.Blocks {
					if block.ID == left.Block {
						join = block.Succs[0]
					}
				}
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					switch block.ID {
					case guardBlock:
						block.Succs = []string{left.Block}
					case left.Block:
						block.Succs = []string{right.Block}
					case right.Block:
						block.Preds = []string{left.Block}
					case join:
						block.Preds = []string{right.Block}
					}
				}
			case "exit_copy_after_cleanup":
				terminalIndex := -1
				for index, op := range fn.Ops {
					if op.DeferredExitStageOpV1 != "" {
						terminalIndex = index
					}
				}
				if terminalIndex < 0 {
					t.Fatal("baseline did not stage its length read before cleanup")
				}
				terminal := fn.Ops[terminalIndex]
				stageID := terminal.DeferredExitStageOpV1
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					var kept []string
					for _, id := range block.Ops {
						if id != stageID {
							kept = append(kept, id)
						}
					}
					block.Ops = kept
					if block.ID == terminal.Block {
						block.Ops = append([]string{stageID}, block.Ops...)
					}
				}
				for index := range fn.Ops {
					if fn.Ops[index].ID == stageID {
						fn.Ops[index].Block = terminal.Block
					}
				}
			case "condition_source_mismatch":
				for index := range fn.Ops {
					if fn.Ops[index].ID == fn.CleanupPlan[thenIndex].DeferredConditionOp {
						fn.Ops[index].Inputs = []string{"bool:false"}
					}
				}
			}
			if mutation == "condition_source_mismatch" {
				var checkedFn semantics.CheckedFunc
				for _, candidate := range checked.Funcs {
					if candidate.Name == "work" {
						checkedFn = candidate
					}
				}
				if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil {
					t.Fatal("a different Bool condition was accepted as the checked deferred condition")
				}
				return
			}
			if err := verifyCanonicalReleaseLifecycleV1(fn); err == nil {
				t.Fatal("release verifier accepted a broken deferred alternative or exit copy")
			}
		})
	}
	for _, mutation := range []string{
		"constant_return_both_sources_relabelled", "non_owner_throw_both_sources_relabelled",
		"swapped_valid_exit_occurrences", "omitted_required_snapshot",
		"direct_owner_required_snapshot_omitted", "missing_required_exit_pair",
		"incomplete_direct_lifo_group", "enum_missing_checked_types", "all_optional_markers_removed",
	} {
		t.Run(mutation, func(t *testing.T) {
			source := strings.Replace(base, "return bytes.len - 4", "return 0", 1)
			switch mutation {
			case "non_owner_throw_both_sources_relabelled":
				source = "enum Failure:\n    case bad\n" +
					strings.Replace(
						work("    let bytes: []u8 = core.make_u8(4)\n"+cleanup+"    throw Failure.bad\n"),
						"work(flag: Bool) -> Int",
						"work(flag: Bool) -> Int throws Failure",
						1,
					)
			case "swapped_valid_exit_occurrences", "missing_required_exit_pair":
				source = work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
					"    if flag:\n        return 0\n    return 0\n")
			case "omitted_required_snapshot":
				source = base
			case "direct_owner_required_snapshot_omitted", "incomplete_direct_lifo_group":
				source = work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
					"    let second: []u8 = core.make_u8(8)\n    defer:\n        drop(second)\n    return " +
					"second.len - 8\n")
			case "enum_missing_checked_types":
				source = conditionalDeferredClosedEnumFixtureV1(cleanup)
			}
			// This fixture is independently parsed, checked and verified for
			// this mutation. No JSON clone or shared baseline is involved.
			checked, prog := conditionalDeferredProgramFixtureV1(t, source)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			blocks, ops, pairs, groups, err := conditionalDeferredShapeV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			var guards []string
			for _, action := range fn.CleanupPlan {
				if action.DeferredArm == "then" {
					guards = append(guards, action.DeferredConditionOp)
				}
			}
			if len(guards) == 0 {
				t.Fatal("baseline did not contain a conditional cleanup occurrence")
			}
			first := pairs[guards[0]][0]
			_, _, _, continuation, _ := conditionalDeferredGuardTupleV1(ops[guards[0]].Note)
			group := groups[continuation]
			want := ""
			switch mutation {
			case "constant_return_both_sources_relabelled", "non_owner_throw_both_sources_relabelled":
				var after string
				for _, id := range blocks[group.root].Ops {
					op := ops[id]
					if !strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) &&
						!strings.HasPrefix(op.Note, conditionalDeferredExitPrefixV1) {
						after = id
					}
				}
				conditionalDeferredRelabelExitV1(&fn, guards[0],
					"block@"+sourceString(checkedFn.Decl.Body[0].Pos()), after)
				// The forged tuple is structurally coherent. Only checked-source
				// occurrence authentication may reject this mutation.
				if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
					t.Fatalf("mutation did not reach checked-source authentication: %v", err)
				}
				want = "required-site multiset"
			case "swapped_valid_exit_occurrences":
				if len(guards) != 2 {
					t.Fatalf("baseline has %d exits, want two", len(guards))
				}
				second := pairs[guards[1]][0]
				_, _, _, otherContinuation, _ := conditionalDeferredGuardTupleV1(ops[guards[1]].Note)
				other := groups[otherContinuation]
				conditionalDeferredRelabelExitV1(&fn, guards[0], second.Source, group.after)
				conditionalDeferredRelabelExitV1(&fn, guards[1], first.Source, other.after)
				for index := range fn.Ops {
					if fn.Ops[index].ID == group.terminal {
						fn.Ops[index].Source = strings.TrimPrefix(second.Source, "return@")
					}
					if fn.Ops[index].ID == other.terminal {
						fn.Ops[index].Source = strings.TrimPrefix(first.Source, "return@")
					}
				}
				if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
					t.Fatalf("mutation did not reach checked occurrence authentication: %v", err)
				}
				want = "required-site multiset"
			case "omitted_required_snapshot", "direct_owner_required_snapshot_omitted":
				found := false
				for index := range fn.Ops {
					op := &fn.Ops[index]
					if op.ID != group.terminal || op.DeferredExitStageOpV1 == "" {
						continue
					}
					op.Inputs[0] = op.DeferredExitOriginalV1
					op.DeferredExitOriginalV1, op.DeferredExitStagedV1, op.DeferredExitStageOpV1 = "", "", ""
					found = true
				}
				if !found {
					t.Fatal("baseline did not require a staged owner read")
				}
				// Keep the copy operation and its note. The source-derived
				// requirement must fail before the later orphan-note check.
				want = "omits a required checked exit snapshot"
			case "missing_required_exit_pair":
				var kept []CleanupAction
				for _, action := range fn.CleanupPlan {
					if action.DeferredConditionOp != guards[0] {
						kept = append(kept, action)
					}
				}
				fn.CleanupPlan = kept
				for index := range fn.Ops {
					if fn.Ops[index].ID == guards[0] {
						fn.Ops[index].Note = ""
					}
				}
				want = "required-site multiset"
			case "incomplete_direct_lifo_group":
				removed := false
				var kept []CleanupAction
				for _, action := range fn.CleanupPlan {
					if action.Source == group.source && action.Kind == cleanupKindDeferredOwned &&
						action.DeferredSource == "" {
						removed = true
						continue
					}
					kept = append(kept, action)
				}
				if !removed {
					t.Fatal("baseline did not contain a composing direct defer")
				}
				fn.CleanupPlan = kept
				want = "complete checked LIFO group"
			case "all_optional_markers_removed":
				for index := range fn.CleanupPlan {
					fn.CleanupPlan[index].DeferredSource = ""
					fn.CleanupPlan[index].DeferredArm = ""
					fn.CleanupPlan[index].DeferredConditionOp = ""
				}
				for index := range fn.Ops {
					if strings.HasPrefix(fn.Ops[index].Note, conditionalDeferredGuardPrefixV1) {
						fn.Ops[index].Note = ""
					}
				}
				want = "required-site multiset"
			case "enum_missing_checked_types":
				checked.Types = nil
				if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil {
					t.Fatal("closed enum reachability was accepted without the genuine checked Types")
				}
				return
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				want != "" && !strings.Contains(err.Error(), want) {
				t.Fatalf("source mutation did not reach its intended refusal %q: %v", want, err)
			}
		})
	}

	for _, mutation := range []string{
		"dead_root_into_trailing_automatic_cleanup", "dead_root_into_checked_source_anchor",
		"trailing_automatic_cleanup_moved_to_join",
	} {
		t.Run(mutation, func(t *testing.T) {
			source := work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    return 0\n")
			if mutation == "dead_root_into_checked_source_anchor" {
				source = work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
					"    if flag:\n        return 0\n    return 0\n")
			}
			checked, prog := conditionalDeferredProgramFixtureV1(t, source)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			blocks, ops, _, groups, err := conditionalDeferredShapeV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			var firstGuard string
			for _, action := range fn.CleanupPlan {
				if action.DeferredArm == "then" {
					firstGuard = action.DeferredConditionOp
					break
				}
			}
			_, _, _, continuation, exact := conditionalDeferredGuardTupleV1(ops[firstGuard].Note)
			if !exact {
				t.Fatal("baseline has no exact cleanup occurrence")
			}
			group := groups[continuation]
			if mutation == "trailing_automatic_cleanup_moved_to_join" {
				automatic, join := -1, ""
				for _, index := range group.actions {
					action := fn.CleanupPlan[index]
					if action.OwnerPath == "second" && action.Kind != cleanupKindDeferredOwned &&
						action.DeferredSource == "" {
						automatic = index
					}
					if action.DeferredConditionOp == firstGuard && action.DeferredArm == "then" {
						join = blocks[action.Block].Succs[0]
					}
				}
				if automatic < 0 || join == "" {
					t.Fatal("baseline lacks an automatic cleanup and diamond join")
				}
				fn.CleanupPlan[automatic].Block = join
				if _, _, err := verifyCFG(fn); err != nil {
					t.Fatalf("action relocation changed CFG validity: %v", err)
				}
				if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
					checkedFn,
					fn,
					checked,
				); err == nil ||
					!strings.Contains(err.Error(), "conditional cleanup actions do not match the exact corridor") {
					t.Fatalf("action relocation did not reach its intended refusal: %v", err)
				}
				return
			}
			target := group.root
			want := "checked source anchor has an inexact entrance or edge"
			if mutation == "dead_root_into_trailing_automatic_cleanup" {
				target = ""
				for _, index := range group.actions {
					action := fn.CleanupPlan[index]
					if action.OwnerPath == "second" && action.Kind != cleanupKindDeferredOwned &&
						action.DeferredSource == "" && blocks[action.Block].Kind == "defer_cleanup" &&
						equalStrings(blocks[action.Block].Succs, []string{continuation}) {
						target = action.Block
					}
				}
				if target == "" {
					t.Fatal("baseline has no trailing automatic cleanup step")
				}
				want = "conditional cleanup corridor has an inexact entrance or edge"
			} else if blocks[target].Entry || blocks[target].Kind != "if_then" {
				t.Fatal("baseline anchor is not the checked non-entry return arm")
			}
			dead := fn.Name + ":dead_conditional_entrance"
			if _, exists := blocks[dead]; exists {
				t.Fatal("dead-root fixture ID already exists")
			}
			fn.Blocks = append(fn.Blocks, BasicBlock{
				ID: dead, Kind: "dead_continuation", Source: blocks[target].Source, Succs: []string{target},
			})
			for index := range fn.Blocks {
				if fn.Blocks[index].ID == target {
					fn.Blocks[index].Preds = append(fn.Blocks[index].Preds, dead)
					sort.Strings(fn.Blocks[index].Preds)
				}
			}
			if _, _, err := verifyCFG(fn); err != nil {
				t.Fatalf("forged entrance did not reach the bounded corridor/source gate: %v", err)
			}
			if mutation == "dead_root_into_checked_source_anchor" {
				if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
					t.Fatalf("source-anchor mutation did not reach checked-source authentication: %v", err)
				}
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("forged entrance did not reach its intended refusal %q: %v", want, err)
			}
		})
	}
	for _, mutation := range []string{
		"owned_exit_producer_source_mismatch",
		"owned_exit_binding_birth_mismatch",
		"owned_exit_transfer_missing",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(
				t,
				conditionalDeferredOwnedReturnFixtureV1(cleanup),
			)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			terminalIndex, bindingIndex, producerIndex := -1, -1, -1
			for index, op := range fn.Ops {
				if op.Kind == OpReturn && len(op.Inputs) != 0 {
					terminalIndex = index
				}
			}
			if terminalIndex < 0 {
				t.Fatal("baseline has no owned return")
			}
			terminal := fn.Ops[terminalIndex]
			for index, binding := range fn.ReleaseBindings {
				if binding.ValueID == terminal.Inputs[0] {
					bindingIndex = index
				}
			}
			if bindingIndex < 0 || terminal.Inputs[0] != valueID(ValueAllocIntent, "$return") {
				t.Fatal("baseline does not use the actual alloc_intent:$return binding")
			}
			binding := fn.ReleaseBindings[bindingIndex]
			for index, op := range fn.Ops {
				for ordinal, output := range op.Outputs {
					if output == binding.ValueID &&
						binding.BirthID == fmt.Sprintf("%s:output:%d", op.ID, ordinal) {
						producerIndex = index
					}
				}
			}
			if producerIndex < 0 {
				t.Fatal("baseline has no exact owned producer")
			}
			want := "owned exit result has no exact checked producer/binding"
			switch mutation {
			case "owned_exit_producer_source_mismatch":
				fn.Ops[producerIndex].Source += ":forged"
			case "owned_exit_binding_birth_mismatch":
				fn.ReleaseBindings[bindingIndex].BirthID += ":forged"
			case "owned_exit_transfer_missing":
				var kept []ReleaseUseV1
				removed := false
				for _, use := range terminal.ReleaseUses {
					if use.BindingID == binding.ID && use.Role == ReleaseUseTransfer {
						removed = true
						continue
					}
					kept = append(kept, use)
				}
				if !removed {
					t.Fatal("baseline has no owned return transfer")
				}
				fn.Ops[terminalIndex].ReleaseUses = kept
				want = "owned exit result has no exact checked transfer"
			}
			if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
				t.Fatalf("owned-result mutation did not reach source/binding authentication: %v", err)
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("owned-result mutation did not reach its intended refusal %q: %v", want, err)
			}
		})
	}
	for _, test := range []struct {
		name  string
		inout bool
	}{
		{name: "ordinary_open_match_direct_fallthrough"},
		{name: "inout_owned_open_match_else_fallthrough", inout: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(
				t,
				conditionalDeferredOpenMatchFixtureV1(cleanup, test.inout),
			)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			ownsInout := false
			for index := range checkedFn.Decl.Params {
				ownsInout = ownsInout ||
					semantics.InoutOwnedReleaseWritebackV1(checked.FuncSigs[checkedFn.Name], index)
			}
			if ownsInout != test.inout {
				t.Fatal("fixture did not retain the expected genuine inout signature")
			}
			_, _, fall := conditionalDeferredOpenMatchBlocksV1(t, checkedFn, fn)
			if (fall != "") != test.inout {
				t.Fatal("builder did not retain the genuine open-match route")
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, mutation := range []string{
		"inout_match_without_checked_signature",
		"inout_match_bypasses_checked_else",
		"ordinary_match_fabricated_else",
	} {
		t.Run(mutation, func(t *testing.T) {
			inout := mutation != "ordinary_match_fabricated_else"
			checked, prog := conditionalDeferredProgramFixtureV1(
				t,
				conditionalDeferredOpenMatchFixtureV1(cleanup, inout),
			)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			if mutation == "inout_match_without_checked_signature" {
				checked.FuncSigs = nil
				if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
					checkedFn,
					fn,
					checked,
				); err == nil ||
					!strings.Contains(err.Error(), "has no genuine checked function signature") {
					t.Fatalf("inout route did not require the genuine checked signature: %v", err)
				}
				return
			}
			testBlock, join, fall := conditionalDeferredOpenMatchBlocksV1(t, checkedFn, fn)
			if inout && fall == "" {
				t.Fatal("baseline has no genuine match_else")
			}
			if !inout && fall != "" {
				t.Fatal("ordinary baseline unexpectedly has match_else")
			}
			if inout {
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					if block.ID == testBlock {
						for edge := range block.Succs {
							if block.Succs[edge] == fall {
								block.Succs[edge] = join
							}
						}
					}
					if block.ID == fall {
						block.Preds = nil
					}
					if block.ID == join {
						block.Preds = append(block.Preds, testBlock)
						sort.Strings(block.Preds)
					}
				}
			} else {
				fall = fn.Name + ":forged_match_else"
				var source string
				for _, stmt := range checkedFn.Decl.Body {
					if match, ok := stmt.(*frontend.MatchStmt); ok {
						source = sourceString(match.At)
					}
				}
				fn.Blocks = append(fn.Blocks, BasicBlock{ID: fall, Kind: "match_else",
					Source: source, Preds: []string{testBlock}, Succs: []string{join}})
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					if block.ID == testBlock {
						for edge := range block.Succs {
							if block.Succs[edge] == join {
								block.Succs[edge] = fall
							}
						}
					}
					if block.ID == join {
						for edge := range block.Preds {
							if block.Preds[edge] == testBlock {
								block.Preds[edge] = fall
							}
						}
						sort.Strings(block.Preds)
					}
				}
			}
			if _, _, err := verifyCFG(fn); err != nil {
				t.Fatalf("match mutation is not a symmetric CFG: %v", err)
			}
			if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
				t.Fatalf("match mutation did not reach checked-signature route authentication: %v", err)
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				!strings.Contains(err.Error(), "continuation is outside its checked CFG edge") {
				t.Fatalf("forged match route did not reach its intended refusal: %v", err)
			}
		})
	}

	t.Run("automatic_root_relocation_with_tail_splice", func(t *testing.T) {
		source := work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
			"    let second: []u8 = core.make_u8(8)\n    if flag:\n        return 0\n    else:\n        " +
			"return 0\n")
		checked, prog := conditionalDeferredProgramFixtureV1(t, source)
		fn := cleanupFindFunction(t, prog, "work")
		checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
		if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
			t.Fatalf("source-authenticated baseline: %v", err)
		}
		blocks, _, _, groups, err := conditionalDeferredShapeV1(fn)
		if err != nil {
			t.Fatal(err)
		}
		var group conditionalDeferredCleanupGroupV1
		for _, candidate := range groups {
			if blocks[candidate.root].Kind == "if_then" {
				group = candidate
			}
		}
		if group.continuation == "" {
			t.Fatal("baseline has no then-return cleanup")
		}
		automatic := -1
		for _, index := range group.actions {
			action := fn.CleanupPlan[index]
			if action.OwnerPath == "second" && action.Kind != cleanupKindDeferredOwned &&
				action.DeferredSource == "" {
				automatic = index
			}
		}
		if automatic < 0 {
			t.Fatal("baseline has no second automatic owner")
		}
		tail := blocks[fn.CleanupPlan[automatic].Block]
		if tail.Kind != "defer_cleanup" || len(tail.Ops) != 0 || len(tail.Preds) != 1 ||
			!equalStrings(tail.Succs, []string{group.continuation}) {
			t.Fatal("baseline automatic action is not the empty trailing direct step")
		}
		for _, op := range fn.Ops {
			if op.Block == group.root && !strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) {
				t.Fatal("return root has an original producer or expression operation")
			}
		}
		fn.CleanupPlan[automatic].Block, fn.CleanupPlan[automatic].AfterOp = group.root, ""
		var kept []BasicBlock
		for _, block := range fn.Blocks {
			if block.ID == tail.ID {
				continue
			}
			if block.ID == tail.Preds[0] {
				for index := range block.Succs {
					if block.Succs[index] == tail.ID {
						block.Succs[index] = group.continuation
					}
				}
			}
			if block.ID == group.continuation {
				for index := range block.Preds {
					if block.Preds[index] == tail.ID {
						block.Preds[index] = tail.Preds[0]
					}
				}
			}
			kept = append(kept, block)
		}
		fn.Blocks = kept
		fn.CleanupDigest, err = CleanupPlanDigest(fn.CleanupPlan)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := verifyCFG(fn); err != nil {
			t.Fatalf("splice did not reach ordinary owner replay: %v", err)
		}
		if err := verifyCanonicalReleaseLifecycleV1(fn); err != nil {
			t.Fatalf("splice did not pass ordinary owner/token replay before source authentication: %v", err)
		}
		if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
			!strings.Contains(err.Error(), "source cleanup inventory escaped its exact corridor") {
			t.Fatalf("root relocation escaped the complete source inventory refusal: %v", err)
		}
	})
	for _, test := range []struct {
		name     string
		inout    bool
		iflet    bool
		withElse bool
	}{
		{name: "ordinary_if_without_else"},
		{name: "ordinary_if_with_else", withElse: true},
		{name: "inout_if_requires_empty_else", inout: true},
		{name: "ordinary_iflet_without_else", iflet: true},
		{name: "ordinary_iflet_with_else", iflet: true, withElse: true},
		{name: "inout_iflet_without_else", inout: true, iflet: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(t,
				conditionalDeferredBranchFixtureV1(cleanup, test.inout, test.iflet, test.withElse))
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			_, _, _, fall := conditionalDeferredBranchBlocksV1(t, checkedFn, fn, test.iflet)
			ownsInout := false
			for index := range checkedFn.Decl.Params {
				ownsInout = ownsInout ||
					semantics.InoutOwnedReleaseWritebackV1(checked.FuncSigs[checkedFn.Name], index)
			}
			if ownsInout != test.inout {
				t.Fatal("fixture lacks its genuine expected inout authority")
			}
			wantElse := test.withElse || test.inout && !test.iflet
			if (fall != "") != wantElse {
				t.Fatal("builder route differs from actual syntax/signature")
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, mutation := range []struct {
		name     string
		inout    bool
		iflet    bool
		withElse bool
	}{
		{name: "ordinary_if_fabricated_else"},
		{name: "inout_if_bypassed_required_else", inout: true},
		{name: "ordinary_iflet_fabricated_else", iflet: true},
		{name: "inout_iflet_fabricated_else", inout: true, iflet: true},
		{name: "iflet_bypassed_actual_else", iflet: true, withElse: true},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(t,
				conditionalDeferredBranchFixtureV1(cleanup, mutation.inout, mutation.iflet, mutation.withElse))
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			testBlock, join, source, fall := conditionalDeferredBranchBlocksV1(
				t,
				checkedFn,
				fn,
				mutation.iflet,
			)
			if fall != "" {
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					if block.ID == testBlock {
						for edge := range block.Succs {
							if block.Succs[edge] == fall {
								block.Succs[edge] = join
							}
						}
					}
					if block.ID == fall {
						block.Preds = nil
					}
					if block.ID == join {
						block.Preds = append(block.Preds, testBlock)
						sort.Strings(block.Preds)
					}
				}
			} else {
				kind := "if_else"
				if mutation.iflet {
					kind = "if_let_else"
				}
				fall = fn.Name + ":forged_branch_else"
				fn.Blocks = append(fn.Blocks, BasicBlock{ID: fall, Kind: kind,
					Source: source, Preds: []string{testBlock}, Succs: []string{join}})
				for index := range fn.Blocks {
					block := &fn.Blocks[index]
					if block.ID == testBlock {
						for edge := range block.Succs {
							if block.Succs[edge] == join {
								block.Succs[edge] = fall
							}
						}
					}
					if block.ID == join {
						for edge := range block.Preds {
							if block.Preds[edge] == testBlock {
								block.Preds[edge] = fall
							}
						}
						sort.Strings(block.Preds)
					}
				}
			}
			if _, _, err := verifyCFG(fn); err != nil {
				t.Fatalf("branch mutation is not a symmetric CFG: %v", err)
			}
			if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
				t.Fatalf("branch mutation did not reach genuine source-route authentication: %v", err)
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				!strings.Contains(err.Error(), "continuation is outside its checked CFG edge") {
				t.Fatalf("branch route did not reach its intended refusal: %v", err)
			}
		})
	}
	for _, mutation := range []string{
		"candidate_name_is_not_original",
		"candidate_module_is_not_original",
		"checked_decl_is_not_original",
		"duplicate_original_checked_function",
		"missing_genuine_source_context",
		"context_from_another_source",
		"automatic_source_identity_changed",
		"automatic_order_changed",
		"snapshot_uses_replay_owner_binding",
		"snapshot_uses_replay_automatic_binding",
	} {
		t.Run(mutation, func(t *testing.T) {
			source := work("    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
				"    let second: []u8 = core.make_u8(8)\n    return bytes.len - 4\n")
			if mutation == "snapshot_uses_replay_automatic_binding" {
				source = strings.Replace(source, "return bytes.len - 4", "return second.len - 8", 1)
			}
			checked, prog := conditionalDeferredProgramFixtureV1(t, source)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			context, err := NewConditionalDeferredSourceContextV1(checked)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
				checkedFn,
				fn,
				checked,
				context,
			); err != nil {
				t.Fatalf("source-authenticated baseline: %v", err)
			}
			want := "no unique original checked Decl/name/module"
			switch mutation {
			case "candidate_name_is_not_original":
				fn.Name += ":forged"
			case "candidate_module_is_not_original":
				fn.Module += ":forged"
			case "checked_decl_is_not_original":
				other, _ := conditionalDeferredProgramFixtureV1(t, source)
				checkedFn = conditionalDeferredCheckedFunctionV1(t, other, "work")
			case "duplicate_original_checked_function":
				checked.Funcs = append(append([]semantics.CheckedFunc(nil), checked.Funcs...), checkedFn)
			case "missing_genuine_source_context":
				checked = nil
				want = "no genuine checked function signature or source context"
			case "context_from_another_source":
				other, _ := conditionalDeferredProgramFixtureV1(t, source)
				context, err = NewConditionalDeferredSourceContextV1(other)
				if err != nil {
					t.Fatal(err)
				}
				want = "context is not its genuine checked source"
			case "automatic_source_identity_changed", "automatic_order_changed":
				found := false
				for index := range fn.CleanupPlan {
					action := &fn.CleanupPlan[index]
					if action.OwnerPath == "second" && action.Kind != cleanupKindDeferredOwned {
						if mutation == "automatic_source_identity_changed" {
							action.OwnerPath += ":forged"
						} else {
							action.Order++
						}
						found = true
					}
				}
				if !found {
					t.Fatal("baseline has no automatic identity")
				}
				want = "source cleanup inventory identity"
			case "snapshot_uses_replay_owner_binding", "snapshot_uses_replay_automatic_binding":
				owner := "bytes"
				if mutation == "snapshot_uses_replay_automatic_binding" {
					owner = "second"
				}
				foundBinding, foundSnapshot := false, false
				for index := range fn.ReleaseBindings {
					binding := &fn.ReleaseBindings[index]
					if releaseOperationValueMatches(binding.ValueID, owner) {
						binding.ValueID = valueID(ValueParam, "flag")
						foundBinding = true
					}
				}
				for index := range fn.Ops {
					op := &fn.Ops[index]
					if op.Kind == OpReturn && op.DeferredExitOriginalV1 != "" {
						op.Inputs[0] = op.DeferredExitOriginalV1
						op.DeferredExitOriginalV1, op.DeferredExitStagedV1, op.DeferredExitStageOpV1 = "", "", ""
						foundSnapshot = true
					}
				}
				if !foundBinding || !foundSnapshot {
					t.Fatal("baseline lacks the owner binding/required snapshot")
				}
				want = "omits a required checked exit snapshot"
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
				checkedFn,
				fn,
				checked,
				context,
			); err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("source/context mutation did not reach its intended refusal %q: %v", want, err)
			}
		})
	}
	for _, test := range []string{
		"canonical_context_default_output_parity", "source_replay_does_not_mutate_checked_inputs",
		"copied_checked_metadata_has_no_authority", "same_call_context_has_fresh_function_state",
	} {
		t.Run(test, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(t, base)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			before := conditionalDeferredSourceSnapshotV1(t, checked)
			context, err := NewConditionalDeferredSourceContextV1(checked)
			if err != nil {
				t.Fatal(err)
			}
			if test == "copied_checked_metadata_has_no_authority" {
				copied := checkedFn
				copied.CanonicalAggregateReleaseV1 = false
				copied.Locals = map[string]semantics.LocalInfo{}
				copied.Imports = map[string]string{"forged": "elsewhere"}
				if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
					copied,
					fn,
					checked,
					context,
				); err != nil {
					t.Fatalf("detached copied metadata overrode the original source entry: %v", err)
				}
			} else {
				original, reference, err := replayCanonicalCheckedFunctionV1(context, checkedFn, fn)
				if err != nil {
					t.Fatal(err)
				}
				if original.Decl != checkedFn.Decl || original.Name != fn.Name || original.Module != fn.Module {
					t.Fatal("replay did not return the original checked function identity")
				}
				if test == "canonical_context_default_output_parity" {
					expected := *prog
					expected.Funcs = append([]Function(nil), prog.Funcs...)
					for index := range expected.Funcs {
						if expected.Funcs[index].Name == reference.Name {
							expected.Funcs[index] = reference
						}
						expected.Funcs[index].Facts = append([]Fact(nil), expected.Funcs[index].Facts...)
					}
					propagateReleaseOptimizationInvalidation(&expected)
					if !reflect.DeepEqual(cleanupFindFunction(t, &expected, "work"), fn) {
						t.Fatal("shared canonical replay differs from the default full-build function")
					}
					if !reflect.DeepEqual(context.canonical.releasePool, prog.ReleaseDescriptorPool) ||
						!reflect.DeepEqual(context.canonical.actorRegistry, prog.ActorSendableRegistry) {
						t.Fatal("context metadata differs from the normal canonical setup")
					}
				}
				if test == "same_call_context_has_fresh_function_state" {
					if len(reference.Ops) == 0 || len(reference.Blocks) == 0 {
						t.Fatal("baseline has no builder state")
					}
					reference.Ops[0].Note = "forged-state"
					reference.Blocks[0].Source = "forged-state"
					reference.CleanupPlan[0].OwnerPath = "forged-state"
					_, again, err := replayCanonicalCheckedFunctionV1(context, checkedFn, fn)
					if err != nil {
						t.Fatal(err)
					}
					if again.Ops[0].Note == "forged-state" || again.Blocks[0].Source == "forged-state" ||
						again.CleanupPlan[0].OwnerPath == "forged-state" {
						t.Fatal("same-call replay builders share mutable function state")
					}
				}
				if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
					checkedFn,
					fn,
					checked,
					context,
				); err != nil {
					t.Fatal(err)
				}
			}
			if string(before) != string(conditionalDeferredSourceSnapshotV1(t, checked)) {
				t.Fatal("context/replay/source validation mutated the checked source")
			}
		})
	}
	t.Run("public_nil_precedes_previous_schema", func(t *testing.T) {
		if _, err := FromCheckedProgramIncremental(nil, &Program{Schema: "stale"}, nil); err == nil ||
			!strings.Contains(err.Error(), "missing checked program") {
			t.Fatalf("nil ordering changed: %v", err)
		}
	})
	t.Run("public_previous_schema_precedes_context", func(t *testing.T) {
		checked, _ := conditionalDeferredProgramFixtureV1(t, base)
		checked.ReleaseABI = "stale"
		if _, err := FromCheckedProgramIncremental(checked, &Program{Schema: "stale"}, nil); err == nil ||
			!strings.Contains(err.Error(), "stale incremental program schema/Memory CallABI") {
			t.Fatalf("previous-schema/context ordering changed: %v", err)
		}
	})
	t.Run("public_unchanged_cache_branch_is_preserved", func(t *testing.T) {
		checked, previous := conditionalDeferredProgramFixtureV1(t, base)
		cached, err := FromCheckedProgramIncremental(checked, previous, map[string]bool{})
		if err != nil {
			t.Fatal(err)
		}
		oldFn, reused := cleanupFindFunction(t, previous, "work"), cleanupFindFunction(t, cached, "work")
		if len(oldFn.CleanupPlan) == 0 || len(reused.CleanupPlan) == 0 ||
			&oldFn.CleanupPlan[0] != &reused.CleanupPlan[0] {
			t.Fatal("default verified-unchanged cache branch stopped reusing the existing function")
		}
	})

	t.Run("unbound_rows_keep_complete_source_identity", func(t *testing.T) {
		checked, prog := conditionalDeferredProgramFixtureV1(t, work(
			"    defer:\n        let note: Int = 0\n    return 0\n"))
		fn := cleanupFindFunction(t, prog, "work")
		checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
		context, err := NewConditionalDeferredSourceContextV1(checked)
		if err != nil {
			t.Fatal(err)
		}
		_, reference, err := replayCanonicalCheckedFunctionV1(context, checkedFn, fn)
		if err != nil {
			t.Fatal(err)
		}
		if len(fn.CleanupPlan) == 0 || fn.CleanupPlan[0].ReleaseBindingID != "" {
			t.Fatal("genuine default fixture has no unbound cleanup row")
		}
		if _, _, _, groups, err := conditionalDeferredShapeV1(fn); err != nil || len(groups) != 0 {
			t.Fatalf("non-binding cleanup was forced into a conditional corridor: %v", err)
		}
		if err := conditionalDeferredSourceCleanupIdentityV1(fn, reference); err != nil {
			t.Fatal(err)
		}
		fn.CleanupPlan[0].Source += ":forged"
		if err := conditionalDeferredSourceCleanupIdentityV1(fn, reference); err == nil ||
			!strings.Contains(err.Error(), "source cleanup inventory identity") {
			t.Fatalf("unbound source identity was omitted: %v", err)
		}
	})
	t.Run("genuine_module_globals_reach_replay", func(t *testing.T) {
		source := "const answer: Int = 7\n" + strings.Replace(
			base,
			"return bytes.len - 4",
			"return answer",
			1,
		)
		checked, prog := conditionalDeferredProgramFixtureV1(t, source)
		fn := cleanupFindFunction(t, prog, "work")
		checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
		if _, found := checked.GlobalsByModule[checkedFn.Module]["answer"]; !found {
			t.Fatal("fixture did not retain its actual module global")
		}
		before := conditionalDeferredSourceSnapshotV1(t, checked)
		context, err := NewConditionalDeferredSourceContextV1(checked)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(
			checkedFn,
			fn,
			checked,
			context,
		); err != nil {
			t.Fatal(err)
		}
		if string(before) != string(conditionalDeferredSourceSnapshotV1(t, checked)) {
			t.Fatal("replay changed the genuine module context")
		}
	})

	for _, test := range []struct {
		name   string
		caught bool
		nested bool
	}{
		{name: "scalar_enum_match_cleanup_join"},
		{name: "exhaustive_handled_catch_cleanup_join", caught: true},
		{name: "nested_scalar_match_arm_cleanup_join", nested: true},
		{name: "nested_match_in_catch_arm_cleanup_join", caught: true, nested: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(
				t,
				conditionalDeferredExpressionJoinFixtureV1(cleanup, test.caught, test.nested),
			)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if !checkedFn.CanonicalAggregateReleaseV1 ||
				!CheckedFunctionHasConditionalDeferredOwnedSliceV1(checkedFn) {
				t.Fatal("genuine expression fixture lost its admitted conditional cleanup")
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("genuine expression join is not source-authenticated: %v", err)
			}
			route := conditionalDeferredExpressionJoinBlocksV1(t, checkedFn, fn)
			blocks, _, _, groups, err := conditionalDeferredShapeV1(fn)
			if err != nil {
				t.Fatal(err)
			}
			if len(groups) != 1 {
				t.Fatalf("cleanup groups = %d, want one", len(groups))
			}
			for _, group := range groups {
				if group.root != route.join {
					t.Fatal("cleanup root is not the genuine expression join")
				}
			}
			wantPreds := 2
			if test.caught {
				wantPreds++
			}
			if len(blocks[route.join].Preds) != wantPreds {
				t.Fatalf("expression join predecessors = %v, want %d", blocks[route.join].Preds, wantPreds)
			}
			if test.caught && !containsString(blocks[route.entry].Succs, route.join) {
				t.Fatal("handled catch lost its genuine call-success edge")
			}
			if test.nested {
				fromNestedJoin := false
				for _, block := range fn.Blocks {
					fromNestedJoin = fromNestedJoin || block.Kind == "match_join" && block.ID != route.join &&
						containsString(block.Succs, route.join)
				}
				if !fromNestedJoin || containsString(blocks[route.firstArm].Succs, route.join) {
					t.Fatal("outer arm did not reach its join from the nested expression join")
				}
			}
		})
	}
	for _, mutation := range []struct {
		name      string
		caught    bool
		kind      string
		ownerPass bool
	}{
		{name: "match_missing_arm_join_edge", kind: "missing_arm"},
		{name: "match_extra_join_entrance", kind: "extra_entrance", ownerPass: true},
		{name: "match_forged_arm_join_route", kind: "forged_arm", ownerPass: true},
		{name: "closed_match_forged_test_fallthrough", kind: "closed_fallthrough", ownerPass: true},
		{name: "catch_missing_arm_join_edge", caught: true, kind: "missing_arm"},
		{name: "catch_missing_call_success_edge", caught: true, kind: "missing_success", ownerPass: true},
		{name: "catch_missing_error_test_edge", caught: true, kind: "missing_error"},
		{name: "catch_extra_join_entrance", caught: true, kind: "extra_entrance", ownerPass: true},
		{name: "catch_forged_arm_join_route", caught: true, kind: "forged_arm", ownerPass: true},
		{
			name:      "exhaustive_catch_forged_test_fallthrough",
			caught:    true,
			kind:      "closed_fallthrough",
			ownerPass: true,
		},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			checked, prog := conditionalDeferredProgramFixtureV1(
				t,
				conditionalDeferredExpressionJoinFixtureV1(cleanup, mutation.caught, false),
			)
			fn := cleanupFindFunction(t, prog, "work")
			checkedFn := conditionalDeferredCheckedFunctionV1(t, checked, "work")
			if !checkedFn.CanonicalAggregateReleaseV1 ||
				!CheckedFunctionHasConditionalDeferredOwnedSliceV1(checkedFn) {
				t.Fatal("expression mutation fixture lost its admitted conditional cleanup")
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err != nil {
				t.Fatalf("source-authenticated expression baseline: %v", err)
			}
			route := conditionalDeferredExpressionJoinBlocksV1(t, checkedFn, fn)
			want := "continuation is outside its checked CFG edge"
			switch mutation.kind {
			case "missing_arm":
				conditionalDeferredRemoveExpressionEdgeV1(t, &fn, route.firstArm, route.join)
			case "missing_success":
				conditionalDeferredRemoveExpressionEdgeV1(t, &fn, route.entry, route.join)
			case "missing_error":
				conditionalDeferredRemoveExpressionEdgeV1(t, &fn, route.entry, route.firstTest)
			case "extra_entrance":
				dead := fn.Name + ":forged_expression_dead_root"
				fn.Blocks = append(
					fn.Blocks,
					BasicBlock{ID: dead, Kind: "expr_dead_root", Source: fn.Name + ":forged"},
				)
				conditionalDeferredAddExpressionEdgeV1(t, &fn, dead, route.join)
				want = "checked source anchor has an inexact entrance or edge"
			case "forged_arm":
				conditionalDeferredRemoveExpressionEdgeV1(t, &fn, route.firstArm, route.join)
				fake := fn.Name + ":forged_expression_arm_route"
				fn.Blocks = append(
					fn.Blocks,
					BasicBlock{ID: fake, Kind: "expr_forged_route", Source: fn.Name + ":forged"},
				)
				conditionalDeferredAddExpressionEdgeV1(t, &fn, route.firstArm, fake)
				conditionalDeferredAddExpressionEdgeV1(t, &fn, fake, route.join)
			case "closed_fallthrough":
				conditionalDeferredAddExpressionEdgeV1(t, &fn, route.lastTest, route.join)
				want = "checked source anchor has an inexact entrance or edge"
			}
			if _, _, err := verifyCFG(fn); err != nil {
				t.Fatalf("expression edge mutation is not a symmetric CFG: %v", err)
			}
			if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
				t.Fatalf("expression mutation did not reach strict checked-source edges: %v", err)
			}
			// Missing arm paths and a missing catch-error entrance can already
			// fail ordinary ownership/unwind checks. Other forgeries must first
			// pass those checks so only the source route rejects them here.
			if mutation.ownerPass {
				if err := verifyCanonicalReleaseLifecycleV1(fn); err != nil {
					t.Fatalf("expression forgery did not pass ordinary owner replay: %v", err)
				}
			}
			if _, err := CheckedConditionalDeferredOwnedSliceSourcesV1(checkedFn, fn, checked); err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("expression edge mutation did not reach its intended refusal %q: %v", want, err)
			}
		})
	}

}

func conditionalDeferredProgramFixtureV1(
	t *testing.T,
	source string,
) (*semantics.CheckedProgram, *Program) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "")
	if err != nil {
		t.Fatal(err)
	}
	if file.Module != "" || len(file.Imports) != 0 || len(file.Capsules) != 0 {
		t.Fatal("fixture module/import/capsule declarations are unsupported")
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	return checked, prog
}

func conditionalDeferredCheckedFunctionV1(
	t *testing.T,
	checked *semantics.CheckedProgram,
	name string,
) semantics.CheckedFunc {
	t.Helper()
	for _, fn := range checked.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("checked function %s is absent", name)
	return semantics.CheckedFunc{}
}

func conditionalDeferredRelabelExitV1(fn *Function, guardID, source, after string) {
	var deferred string
	for index := range fn.CleanupPlan {
		action := &fn.CleanupPlan[index]
		if action.DeferredConditionOp == guardID {
			action.Source = source
			deferred = action.DeferredSource
		}
	}
	for index := range fn.Ops {
		guard := &fn.Ops[index]
		if guard.ID == guardID {
			_, _, _, continuation, _ := conditionalDeferredGuardTupleV1(guard.Note)
			guard.Note = conditionalDeferredGuardNoteV1(deferred, source, after, continuation)
		}
	}
}

func conditionalDeferredClosedEnumFixtureV1(cleanup string) string {
	return "enum Choice:\n    case one\n    case two\n" +
		"func work(flag: Bool, choice: Choice) -> Int\nuses alloc, mem:\n" +
		"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
		"    match choice:\n    case Choice.one:\n        return 0\n    case Choice.two:\n        " +
		"return 0\n" +
		"func main() -> Int:\n    return 0\n"
}

func conditionalDeferredOwnedReturnFixtureV1(cleanup string) string {
	return "func work(flag: Bool) -> []u8\nuses alloc, mem:\n" +
		"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
		"    return core.make_u8(8)\nfunc main() -> Int:\n    return 0\n"
}

func conditionalDeferredOpenMatchFixtureV1(cleanup string, inout bool) string {
	prefix := ""
	params := "choice: Int, flag: Bool"
	arm := "        let before: Int = bytes.len\n"
	if inout {
		prefix = "struct Box:\n    bytes: []u8\n"
		params = "box: inout Box, choice: Int, flag: Bool"
		arm = "        box.bytes = core.make_u8(8)\n"
	}
	return prefix + "func work(" + params + ") -> Int\nuses alloc, mem:\n" +
		"    let bytes: []u8 = core.make_u8(4)\n" + cleanup +
		"    match choice:\n    case 1:\n" + arm +
		"    return 0\nfunc main() -> Int:\n    return 0\n"
}

func conditionalDeferredOpenMatchBlocksV1(
	t *testing.T,
	checked semantics.CheckedFunc,
	fn Function,
) (string, string, string) {
	t.Helper()
	var match *frontend.MatchStmt
	for _, stmt := range checked.Decl.Body {
		if value, ok := stmt.(*frontend.MatchStmt); ok {
			match = value
		}
	}
	if match == nil || len(match.Cases) != 1 {
		t.Fatal("fixture does not have one open match")
	}
	var testBlock, join, fall string
	for _, block := range fn.Blocks {
		if block.Kind == "match_join" && block.Source == sourceString(match.At) {
			join = block.ID
		}
		if block.Kind == "match_else" && block.Source == sourceString(match.At) {
			fall = block.ID
		}
	}
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Source == sourceString(match.Cases[0].At) &&
			!strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) {
			testBlock = op.Block
		}
	}
	if testBlock == "" || join == "" {
		t.Fatal("fixture lacks the actual open-match test/join")
	}
	return testBlock, join, fall
}

func conditionalDeferredBranchFixtureV1(cleanup string, inout, iflet, withElse bool) string {
	prefix, params := "", "flag: Bool"
	if inout {
		prefix = "struct Box:\n    bytes: []u8\n"
		params = "box: inout Box, flag: Bool"
	}
	if iflet {
		params += ", maybe: Int?"
	}
	body := "    let bytes: []u8 = core.make_u8(4)\n" + cleanup
	if iflet {
		if inout {
			body += "    box.bytes = core.make_u8(8)\n"
		}
		body += "    if let found = maybe:\n        let before: Int = found\n"
	} else {
		body += "    if flag:\n"
		if inout {
			body += "        box.bytes = core.make_u8(8)\n"
		} else {
			body += "        let before: Int = bytes.len\n"
		}
	}
	if withElse {
		body += "    else:\n        let otherwise: Int = bytes.len\n"
	}
	return prefix + "func work(" + params + ") -> Int\nuses alloc, mem:\n" + body +
		"    return 0\nfunc main() -> Int:\n    return 0\n"
}

func conditionalDeferredBranchBlocksV1(
	t *testing.T,
	checked semantics.CheckedFunc,
	fn Function,
	iflet bool,
) (string, string, string, string) {
	t.Helper()
	var source string
	kind := "if"
	for _, stmt := range checked.Decl.Body {
		if iflet {
			if branch, ok := stmt.(*frontend.IfLetStmt); ok {
				source, kind = sourceString(branch.At), "if_let"
			}
		} else if branch, ok := stmt.(*frontend.IfStmt); ok {
			source = sourceString(branch.At)
		}
	}
	var testBlock, join, fall string
	for _, block := range fn.Blocks {
		if block.Source != source {
			continue
		}
		if block.Kind == kind+"_join" {
			join = block.ID
		}
		if block.Kind == kind+"_else" {
			fall = block.ID
		}
	}
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Source == source &&
			!strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) {
			testBlock = op.Block
		}
	}
	if source == "" || testBlock == "" || join == "" {
		t.Fatal("fixture lacks its genuine branch/test/join")
	}
	return testBlock, join, source, fall
}

// Marshal only. This is an immutable source fingerprint, never a JSON clone
// or a production PLIR round trip. Fact rows retain source positions and
// values, but cannot supply original node identities or checker authority.
func conditionalDeferredSourceSnapshotV1(t *testing.T, checked *semantics.CheckedProgram) []byte {
	t.Helper()
	var functions []map[string]any
	for _, fn := range checked.Funcs {
		row := map[string]any{}
		value := reflect.ValueOf(fn)
		for index := 0; index < value.NumField(); index++ {
			name := value.Type().Field(index).Name
			row[name] = conditionalDeferredSourceFactSnapshotV3(t, value.Field(index))
		}
		functions = append(functions, row)
	}
	payload := map[string]any{}
	value := reflect.ValueOf(*checked)
	for index := 0; index < value.NumField(); index++ {
		name := value.Type().Field(index).Name
		if name != "Funcs" {
			payload[name] = value.Field(index).Interface()
		}
	}
	payload["Funcs"] = functions
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type conditionalDeferredSourceFactRowV3 struct {
	File   string          `json:"file"`
	Line   int             `json:"line"`
	Column int             `json:"column"`
	Kind   string          `json:"kind"`
	Value  json.RawMessage `json:"value"`
}

func conditionalDeferredSourceFactSnapshotV3(t *testing.T, field reflect.Value) any {
	t.Helper()
	if field.Kind() != reflect.Map ||
		field.Type().Key().Kind() != reflect.Pointer && field.Type().Key().Kind() != reflect.Interface {
		return field.Interface()
	}
	if field.IsNil() {
		return []conditionalDeferredSourceFactRowV3(nil)
	}
	rows := make([]conditionalDeferredSourceFactRowV3, 0, field.Len())
	iterator := field.MapRange()
	for iterator.Next() {
		key := iterator.Key().Interface()
		node, positioned := key.(interface{ Pos() frontend.Position })
		identity := reflect.ValueOf(key)
		if !positioned || !identity.IsValid() ||
			identity.Kind() == reflect.Pointer && identity.IsNil() {
			t.Fatalf("source fact has no real node position: %T", key)
		}
		position := node.Pos()
		value, err := json.Marshal(iterator.Value().Interface())
		if err != nil {
			t.Fatalf("source fact value for %T: %v", key, err)
		}
		rows = append(rows, conditionalDeferredSourceFactRowV3{
			File: position.File, Line: position.Line, Column: position.Col,
			Kind: reflect.TypeOf(key).String(), Value: value,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return string(a.Value) < string(b.Value)
	})
	return rows
}

func TestConditionalDeferredSourceFactSnapshotV3(t *testing.T) {
	early := frontend.Position{File: "a-facts.tetra", Line: 2, Col: 3}
	late := frontend.Position{File: "z-facts.tetra", Line: 1, Col: 1}
	matchEarly, matchLate := &frontend.MatchCase{At: early}, &frontend.MatchCase{At: late}
	ifEarly, ifLate := &frontend.IfLetStmt{At: early}, &frontend.IfLetStmt{At: late}
	argEarly, argLate := &frontend.CallExpr{At: early}, &frontend.CallExpr{At: late}
	dropEarly, dropLate := &frontend.DropStmt{At: early}, &frontend.DropStmt{At: late}
	for _, test := range []struct {
		name  string
		facts any
	}{
		{"match", map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3{
			matchLate: {Scrutinee: "late"}, matchEarly: {Scrutinee: "early"}}},
		{"if_let", map[*frontend.IfLetStmt]*model.OwnedSumPayloadArmV3{
			ifLate: {Scrutinee: "late"}, ifEarly: {Scrutinee: "early"}}},
		{"borrow_argument", map[frontend.Expr]model.BorrowArgTemporaryV2{
			argLate: {Name: "late"}, argEarly: {Name: "early"}}},
		{"consume_argument", map[frontend.Expr]model.ConsumeArgTemporaryV2{
			argLate: {Name: "late"}, argEarly: {Name: "early"}}},
		{"send_typed", model.SendTypedOwnedCallsV2{
			argLate: {PayloadOwner: "late"}, argEarly: {PayloadOwner: "early"}}},
		{"aggregate_drop", map[*frontend.DropStmt][]string{
			dropLate: {"late"}, dropEarly: {"early"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			field := reflect.ValueOf(test.facts)
			first := conditionalDeferredSourceFactSnapshotV3(t, field).([]conditionalDeferredSourceFactRowV3)
			if len(first) != 2 || first[0].File != early.File || first[0].Line != early.Line ||
				first[0].Column != early.Col || first[0].Kind == "" || len(first[0].Value) == 0 {
				t.Fatalf("fact rows lack sorted position, kind or value: %+v", first)
			}
			baseline, err := json.Marshal(first)
			if err != nil {
				t.Fatal(err)
			}
			for count := 0; count < 16; count++ {
				again, err := json.Marshal(conditionalDeferredSourceFactSnapshotV3(t, field))
				if err != nil || string(again) != string(baseline) {
					t.Fatalf("source fact snapshot is not deterministic: %v", err)
				}
			}
			var auditCopy []conditionalDeferredSourceFactRowV3
			if err := json.Unmarshal(baseline, &auditCopy); err != nil {
				t.Fatal(err)
			}
			auditCopy[0].Value = json.RawMessage(`"forged-audit-value"`)
			after, err := json.Marshal(conditionalDeferredSourceFactSnapshotV3(t, field))
			if err != nil || string(after) != string(baseline) {
				t.Fatal("detached JSON audit rows changed the original checker facts")
			}
		})
	}
	for _, test := range []struct {
		name, want string
		facts      any
	}{
		{"nil_pointer_map", "null", (map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3)(nil)},
		{"nil_interface_map", "null", (map[frontend.Expr]model.BorrowArgTemporaryV2)(nil)},
		{"empty_pointer_map", "[]", map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3{}},
		{"empty_interface_map", "[]", map[frontend.Expr]model.BorrowArgTemporaryV2{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw, err := json.Marshal(conditionalDeferredSourceFactSnapshotV3(t, reflect.ValueOf(test.facts)))
			if err != nil || string(raw) != test.want {
				t.Fatalf("empty fact snapshot = %s, %v; want %s", raw, err, test.want)
			}
		})
	}
}

func conditionalDeferredExpressionJoinFixtureV1(cleanup string, caught, nested bool) string {
	prefix := "enum Choice:\n    case one\n    case two\n"
	params := "flag: Bool, choice: Choice"
	firstValue := "        16\n"
	if nested {
		firstValue = "        match choice:\n        case Choice.one:\n            16\n        case " +
			"Choice.two:\n            24\n"
	}
	expression := "    let number: Int = match choice:\n    case Choice.one:\n" + firstValue +
		"    case Choice.two:\n        32\n"
	if caught {
		prefix += "enum Failure:\n    case one\n    case two\n" +
			"func risky(flag: Bool) -> Int throws Failure:\n    if flag:\n        return 16\n    throw " +
			"Failure.one\n"
		expression = "    let number: Int = catch risky(flag):\n    case Failure.one:\n" + firstValue +
			"    case Failure.two:\n        32\n"
	}
	return prefix + "func work(" + params + ") -> Int\nuses alloc, mem:\n" +
		"    let bytes: []u8 = core.make_u8(4)\n" + cleanup + expression +
		"    return 0\nfunc main() -> Int:\n    return 0\n"
}

type conditionalDeferredExpressionJoinRouteV1 struct {
	join      string
	entry     string
	firstTest string
	lastTest  string
	firstArm  string
}

func conditionalDeferredExpressionJoinBlocksV1(
	t *testing.T,
	checked semantics.CheckedFunc,
	fn Function,
) conditionalDeferredExpressionJoinRouteV1 {
	t.Helper()
	var at, firstAt, lastAt frontend.Position
	kind, callSource := "", ""
	for _, stmt := range checked.Decl.Body {
		binding, ok := stmt.(*frontend.LetStmt)
		if !ok {
			continue
		}
		switch expression := binding.Value.(type) {
		case *frontend.MatchExpr:
			if kind != "" || len(expression.Cases) != 2 {
				t.Fatal("fixture does not have one outer two-arm expression")
			}
			kind, at, firstAt, lastAt = "match",
				expression.At,
				expression.Cases[0].At,
				expression.Cases[1].At
		case *frontend.CatchExpr:
			if kind != "" || len(expression.Cases) != 2 {
				t.Fatal("fixture does not have one outer two-arm expression")
			}
			kind, at, firstAt, lastAt = "catch",
				expression.At,
				expression.Cases[0].At,
				expression.Cases[1].At
			callSource = sourceString(expression.Call.Pos())
		}
	}
	if kind == "" {
		t.Fatal("fixture has no genuine checked expression")
	}
	var route conditionalDeferredExpressionJoinRouteV1
	for _, block := range fn.Blocks {
		if block.Kind == kind+"_join" && block.Source == sourceString(at) {
			route.join = block.ID
		}
		if block.Kind == kind+"_case" && block.Source == sourceString(firstAt) {
			route.firstArm = block.ID
		}
		if block.Kind == kind+"_test" && block.Source == sourceString(lastAt) {
			route.lastTest = block.ID
		}
		if kind == "catch" && block.Kind == "catch_test" && block.Source == sourceString(at) {
			route.firstTest = block.ID
		}
	}
	for _, op := range fn.Ops {
		if kind == "match" && op.Kind == OpGuard && op.Source == sourceString(firstAt) &&
			!strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) {
			route.entry = op.Block
		}
		if kind == "catch" && op.Kind == OpCall && op.Source == callSource {
			route.entry = op.Block
		}
	}
	if route.join == "" || route.entry == "" || route.lastTest == "" || route.firstArm == "" ||
		kind == "catch" && route.firstTest == "" {
		t.Fatal("fixture lacks its genuine expression route")
	}
	return route
}

func conditionalDeferredRemoveExpressionEdgeV1(t *testing.T, fn *Function, from, to string) {
	t.Helper()
	removedSuccessor, removedPredecessor := 0, 0
	for index := range fn.Blocks {
		block := &fn.Blocks[index]
		if block.ID == from {
			var kept []string
			for _, edge := range block.Succs {
				if edge == to {
					removedSuccessor++
				} else {
					kept = append(kept, edge)
				}
			}
			block.Succs = kept
		}
		if block.ID == to {
			var kept []string
			for _, edge := range block.Preds {
				if edge == from {
					removedPredecessor++
				} else {
					kept = append(kept, edge)
				}
			}
			block.Preds = kept
		}
	}
	if removedSuccessor != 1 || removedPredecessor != 1 {
		t.Fatal("mutation did not remove exactly one genuine symmetric edge")
	}
}

func conditionalDeferredAddExpressionEdgeV1(t *testing.T, fn *Function, from, to string) {
	t.Helper()
	addedSuccessor, addedPredecessor := false, false
	for index := range fn.Blocks {
		block := &fn.Blocks[index]
		if block.ID == from {
			if containsString(block.Succs, to) {
				t.Fatal("mutation edge already exists")
			}
			block.Succs = append(append([]string(nil), block.Succs...), to)
			sort.Strings(block.Succs)
			addedSuccessor = true
		}
		if block.ID == to {
			if containsString(block.Preds, from) {
				t.Fatal("mutation predecessor already exists")
			}
			block.Preds = append(append([]string(nil), block.Preds...), from)
			sort.Strings(block.Preds)
			addedPredecessor = true
		}
	}
	if !addedSuccessor || !addedPredecessor {
		t.Fatal("mutation edge has no exact existing endpoints")
	}
}
