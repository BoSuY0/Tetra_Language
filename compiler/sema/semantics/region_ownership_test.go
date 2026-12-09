package semantics

import (
	"fmt"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/t4iface"
)

func TestCheckNoConsumedDescendantsCanonicalizesAliasPaths(t *testing.T) {
	t.Run("query_path_is_alias_to_consumed_parent", func(t *testing.T) {
		state := newRegionState(nil)
		state.bindOwnershipAlias("raw", "msg")
		state.markConsumed("msg", frontend.Position{})

		err := state.checkNoConsumedDescendants("raw", frontend.Position{})
		if err == nil {
			t.Fatalf("expected consumed value error, got nil")
		}
		if !strings.Contains(err.Error(), "'msg'") {
			t.Fatalf("error = %q, want canonical path 'msg'", err.Error())
		}
		if strings.Contains(err.Error(), "'raw'") {
			t.Fatalf("error = %q, should not use alias name 'raw'", err.Error())
		}
	})

	t.Run("query_nested_alias_resolves_to_canonical_descendant", func(t *testing.T) {
		state := newRegionState(nil)
		state.bindOwnershipAlias("raw", "msg")
		state.markConsumed("msg.$case0.payload0", frontend.Position{})

		err := state.checkNoConsumedDescendants(
			"raw.$case0.payload0",
			frontend.Position{},
		)
		if err == nil {
			t.Fatalf("expected consumed value error, got nil")
		}
		if !strings.Contains(err.Error(), "msg.$case0.payload0") {
			t.Fatalf(
				"error = %q, want canonical path 'msg.$case0.payload0'",
				err.Error(),
			)
		}
		if strings.Contains(err.Error(), "raw.$case0.payload0") {
			t.Fatalf(
				"error = %q, should not use alias path 'raw.$case0.payload0'",
				err.Error(),
			)
		}
	})
}

func TestCheckNoConsumedDescendantsUsesDeterministicLeafOrder(t *testing.T) {
	orders := [][]string{
		{"pair.right", "pair.left"},
		{"pair.left", "pair.right"},
	}
	for iteration := 0; iteration < 32; iteration++ {
		for _, order := range orders {
			state := newRegionState(nil)
			for index, path := range order {
				state.markConsumed(path, frontend.Position{
					Line: iteration + 1,
					Col:  index + 1,
				})
			}

			err := state.checkNoConsumedDescendants("pair", frontend.Position{})
			if err == nil {
				t.Fatalf("expected consumed descendant error for order %v", order)
			}
			if !strings.Contains(err.Error(), "'pair.left'") {
				t.Fatalf(
					"order %v diagnostic = %q, want deterministic leaf 'pair.left'",
					order,
					err.Error(),
				)
			}
		}
	}
}

func TestCheckNoConsumedProperDescendantsUsesDeterministicLeafOrder(t *testing.T) {
	orders := [][]string{
		{"pair", "pair.right", "pair.left"},
		{"pair.left", "pair.right", "pair"},
	}
	for iteration := 0; iteration < 32; iteration++ {
		for _, order := range orders {
			state := newRegionState(nil)
			for index, path := range order {
				state.markConsumed(path, frontend.Position{
					Line: iteration + 1,
					Col:  index + 1,
				})
			}

			err := state.checkNoConsumedProperDescendants("pair", frontend.Position{})
			if err == nil {
				t.Fatalf("expected proper descendant error for order %v", order)
			}
			if !strings.Contains(err.Error(), "'pair.left'") {
				t.Fatalf(
					"order %v diagnostic = %q, want deterministic leaf 'pair.left'",
					order,
					err.Error(),
				)
			}
		}
	}
}

func TestCheckNotConsumedCanonicalizesAliasPaths(t *testing.T) {
	state := newRegionState(nil)
	state.bindOwnershipAlias("raw", "msg")
	state.markConsumed("msg", frontend.Position{
		File: "app/main.t4",
		Line: 12,
		Col:  3,
	})

	err := state.checkNotConsumed("raw", frontend.Position{})
	if err == nil {
		t.Fatalf("expected consumed value error, got nil")
	}
	if !strings.Contains(err.Error(), "'msg'") {
		t.Fatalf("error = %q, want canonical path 'msg'", err.Error())
	}
	if strings.Contains(err.Error(), "'raw'") {
		t.Fatalf("error = %q, should not use alias name 'raw'", err.Error())
	}
}

func TestCheckNotConsumedCanonicalizesAliasPathsWhenConsumedBeforeAlias(t *testing.T) {
	state := newRegionState(nil)
	state.markConsumed("raw", frontend.Position{
		File: "app/main.t4",
		Line: 7,
		Col:  2,
	})
	state.bindOwnershipAlias("raw", "msg")

	err := state.checkNotConsumed("raw", frontend.Position{})
	if err == nil {
		t.Fatalf("expected consumed value error, got nil")
	}
	if !strings.Contains(err.Error(), "msg") {
		t.Fatalf("error = %q, want canonical path 'msg'", err.Error())
	}
	if strings.Contains(err.Error(), "raw") {
		t.Fatalf("error = %q, should not use alias name 'raw'", err.Error())
	}
}

func TestCheckNotConsumedNestedAliasCanonicalizesPath(t *testing.T) {
	state := newRegionState(nil)
	state.bindOwnershipAlias("raw", "msg")
	state.markConsumed("msg.$case0.payload0", frontend.Position{})

	err := state.checkNotConsumed("raw.$case0.payload0", frontend.Position{})
	if err == nil {
		t.Fatalf("expected consumed value error, got nil")
	}
	if !strings.Contains(err.Error(), "msg.$case0.payload0") {
		t.Fatalf("error = %q, want canonical path 'msg.$case0.payload0'", err.Error())
	}
	if strings.Contains(err.Error(), "raw.$case0.payload0") {
		t.Fatalf(
			"error = %q, should not use alias path 'raw.$case0.payload0'",
			err.Error(),
		)
	}
}

func TestClearConsumedTreeClearsAliasEquivalentPaths(t *testing.T) {
	state := newRegionState(nil)
	state.bindOwnershipAlias("raw", "msg")
	state.markConsumed("msg.$case0.payload0", frontend.Position{})
	state.markConsumed("msg", frontend.Position{})

	state.clearConsumedTree("raw.$case0.payload0")
	if _, ok := state.consumedVars["msg.$case0.payload0"]; ok {
		t.Fatalf("expected 'msg.$case0.payload0' to be cleared")
	}
	if _, ok := state.consumedVars["raw.$case0.payload0"]; ok {
		t.Fatalf("expected 'raw.$case0.payload0' to be cleared")
	}
	if _, ok := state.consumedVars["msg"]; !ok {
		t.Fatalf(
			"expected 'msg' to remain when clearing descendant only? got %v",
			state.consumedVars["msg"],
		)
	}
}

func TestClearConsumedTreeClearsAliasForConsumedBasePath(t *testing.T) {
	state := newRegionState(nil)
	state.bindOwnershipAlias("raw", "msg")
	state.markConsumed("raw", frontend.Position{})

	state.clearConsumedTree("msg")
	if _, ok := state.consumedVars["raw"]; ok {
		t.Fatalf("expected alias key 'raw' to be cleared")
	}
	if _, ok := state.consumedVars["msg"]; ok {
		t.Fatalf("expected canonical key 'msg' to be cleared")
	}
}

func TestClearLocalFlowTreePrunesUnreferencedResourceState(t *testing.T) {
	state := newRegionState(nil)
	state.resourceVars["loop_task"] = 1
	state.resourceVars["persistent_alias"] = 1
	state.consumedResources[1] = frontend.Position{Line: 10, Col: 3}
	state.consumedResources[2] = frontend.Position{Line: 11, Col: 3}
	state.unknownResources[1] = true
	state.unknownResources[2] = true
	state.finalizedResources[1] = resourceFinalization{state: "joined"}
	state.finalizedResources[2] = resourceFinalization{state: "joined"}
	state.resourceParamIndex[1] = 0
	state.resourceParamPath[1] = "loop_task"
	state.resourceParamIndex[2] = 1
	state.resourceParamPath[2] = "orphan"

	state.clearLocalFlowTree("loop_task")

	if _, ok := state.resourceVars["loop_task"]; ok {
		t.Fatalf("loop-local resource binding was not cleared")
	}
	if _, ok := state.consumedResources[1]; !ok || !state.unknownResources[1] {
		t.Fatalf("metadata for a resource with a live alias was pruned")
	}
	if _, ok := state.finalizedResources[1]; !ok {
		t.Fatalf("finalization for a resource with a live alias was pruned")
	}
	if got := state.resourceParamPath[1]; got != "loop_task" {
		t.Fatalf("parameter provenance for a resource with a live alias = %q", got)
	}
	if _, ok := state.consumedResources[2]; ok || state.unknownResources[2] {
		t.Fatalf("unreferenced resource metadata was not pruned")
	}
	if _, ok := state.finalizedResources[2]; ok {
		t.Fatalf("unreferenced finalization metadata was not pruned")
	}
	if _, ok := state.resourceParamIndex[2]; ok || state.resourceParamPath[2] != "" {
		t.Fatalf("unreferenced parameter provenance was not pruned")
	}
}

func TestClearLocalFlowSnapshotTreePrunesUnreferencedResourceState(t *testing.T) {
	flow := flowSnapshot{
		resourceVars: map[string]int{
			"loop_task":       1,
			"persistent_task": 2,
		},
		consumedResources: map[int]frontend.Position{
			1: {Line: 10, Col: 3},
			2: {Line: 11, Col: 3},
		},
		unknownResources: map[int]bool{1: true, 2: true},
		finalizedResources: map[int]resourceFinalization{
			1: {state: "joined"},
			2: {state: "joined"},
		},
	}

	clearLocalFlowSnapshotTree("loop_task", nil, &flow)

	if _, ok := flow.consumedResources[1]; ok {
		t.Fatalf("snapshot retained unreferenced consumed resource metadata")
	}
	if flow.unknownResources[1] {
		t.Fatalf("snapshot retained unreferenced unknown resource metadata")
	}
	if _, ok := flow.finalizedResources[1]; ok {
		t.Fatalf("snapshot retained unreferenced finalization metadata")
	}
	if _, ok := flow.consumedResources[2]; !ok || !flow.unknownResources[2] {
		t.Fatalf("snapshot pruned metadata for a still-referenced resource")
	}
	if _, ok := flow.finalizedResources[2]; !ok {
		t.Fatalf("snapshot pruned finalization for a still-referenced resource")
	}
}

func TestMergeFlowWithLabelsIntersectsOwnershipAliases(t *testing.T) {
	state := newRegionState(nil)
	left := flowSnapshot{
		reachable: true,
		consumedVars: map[string]frontend.Position{
			"raw": {},
		},
		maybeConsumedVars: map[string]ownershipJoinConflict{},
		ownershipAliases: map[string]string{
			"common":   "root",
			"leftOnly": "msg",
		},
		borrowedPtrAliases: map[string]string{},
		consumedResources:  map[int]frontend.Position{},
		resourceVars:       map[string]int{},
		unknownResources:   map[int]bool{},
		finalizedResources: map[int]resourceFinalization{},
	}
	right := flowSnapshot{
		reachable: true,
		consumedVars: map[string]frontend.Position{
			"raw": {},
		},
		maybeConsumedVars: map[string]ownershipJoinConflict{},
		ownershipAliases: map[string]string{
			"common":    "root",
			"rightOnly": "other",
		},
		borrowedPtrAliases: map[string]string{},
		consumedResources:  map[int]frontend.Position{},
		resourceVars:       map[string]int{},
		unknownResources:   map[int]bool{},
		finalizedResources: map[int]resourceFinalization{},
	}

	mergeFlowWithLabels(state, left, right, "left", "right")
	if len(state.ownershipAliases) != 1 {
		t.Fatalf(
			"expected exactly one ownership alias after merge, got %d (%v)",
			len(state.ownershipAliases),
			state.ownershipAliases,
		)
	}
	if value, ok := state.ownershipAliases["common"]; !ok || value != "root" {
		t.Fatalf(
			"expected alias common->root, got %v (ok=%v)",
			state.ownershipAliases["common"],
			ok,
		)
	}
	if _, ok := state.ownershipAliases["leftOnly"]; ok {
		t.Fatalf(
			"did not expect leftOnly alias after merge: %v",
			state.ownershipAliases,
		)
	}
	if _, ok := state.ownershipAliases["rightOnly"]; ok {
		t.Fatalf(
			"did not expect rightOnly alias after merge: %v",
			state.ownershipAliases,
		)
	}
}

func TestWhileLoopConsumeRequiresFixedPointHeader(t *testing.T) {
	src := []byte(`
func take(value: consume Int) -> Int:
    return value

func main() -> Int:
    let value = 1
    while 1:
        let _ = take(value)
    return 0
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(prog)
	if err == nil {
		t.Fatalf("expected loop fixed-point consumed value error")
	}
	if !strings.Contains(err.Error(), "may have been consumed after ownership join") {
		t.Fatalf("error = %v, want loop fixed-point maybe-consumed diagnostic", err)
	}
}

func TestPartialMoveReinitializeChildAfterWholeConsume(t *testing.T) {
	requireTetraCheckPass(t, `
struct Pair:
    left: Int
    right: Int

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = takePair(pair)
    pair.left = 3
    return pair.left
`)
}

func TestPartialMoveRejectsWholeUseUntilAllChildrenReinitialized(t *testing.T) {
	requireTetraOwnershipError(t, `
struct Pair:
    left: Int
    right: Int

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = takePair(pair)
    pair.left = 3
    return takePair(pair)
`, "cannot use consumed value", "pair.right")
}

func TestPartialMoveWholeUseAfterAllChildrenReinitialized(t *testing.T) {
	requireTetraCheckPass(t, `
struct Pair:
    left: Int
    right: Int

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = takePair(pair)
    pair.left = 3
    pair.right = 4
    return takePair(pair)
`)
}

func TestPartialMoveMatrixSameModuleOwnershipPaths(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{
			name: "struct child consume leaves sibling available",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let moved = take(pair.left)
    return pair.right + moved
`,
		},
		{
			name: "struct child exact reinitialize restores whole",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = take(pair.left)
    pair.left = 3
    return takePair(pair)
`,
		},
		{
			name: "ancestor reinitialize clears child consumption",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = take(pair.left)
    pair = Pair(left: 3, right: 4)
    return takePair(pair)
`,
		},
		{
			name: "nested struct child reinitialize after nested whole consume",
			src: `
struct Inner:
    value: Int
    other: Int

struct Outer:
    inner: Inner
    flag: Int

func takeInner(value: consume Inner) -> Int:
    return value.value + value.other

func main() -> Int:
    var outer: Outer = Outer(inner: Inner(value: 1, other: 2), flag: 3)
    let _moved = takeInner(outer.inner)
    outer.inner.value = 4
    return outer.inner.value + outer.flag
`,
		},
		{
			name: "optional payload none reinitialize removes old payload state",
			src: `
struct Pair:
    left: Int
    right: Int

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var holder: Pair? = Pair(left: 1, right: 2)
    if let some(payload) = holder:
        let _moved = takePair(payload)
    holder = none
    holder = Pair(left: 3, right: 4)
    if let some(next) = holder:
        return takePair(next)
    return 0
`,
		},
		{
			name: "enum payload whole reinitialize clears old payload state",
			src: `
struct Pair:
    left: Int
    right: Int

enum Choice:
    case left(Pair)
    case right(Pair)

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var choice: Choice = Choice.left(Pair(left: 1, right: 2))
    match choice:
    case Choice.left(payload):
        let _moved = takePair(payload)
    case Choice.right(payload):
        let _keep = payload.left
    choice = Choice.right(Pair(left: 3, right: 4))
    match choice:
    case Choice.left(payload):
        return payload.left
    case Choice.right(payload):
        return takePair(payload)
`,
		},
		{
			name: "generic monomorphized struct child reinitialize",
			src: `
struct Box<T>:
    value: T
    other: Int

func takeBox(value: consume Box<Int>) -> Int:
    return value.value + value.other

func main() -> Int:
    var box: Box<Int> = Box<Int>(value: 1, other: 2)
    let _moved = takeBox(box)
    box.value = 3
    return box.value
`,
		},
		{
			name: "callable struct field reinitialize",
			src: `
struct Handler:
    cb: fn(Int) -> Int
    other: Int

func inc(value: Int) -> Int:
    return value + 1

func takeHandler(value: consume Handler) -> Int:
    return value.cb(1) + value.other

func main() -> Int:
    var handler: Handler = Handler(cb: inc, other: 2)
    let _moved = takeHandler(handler)
    handler.cb = inc
    return handler.cb(1)
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireTetraCheckPass(t, tc.src)
		})
	}
}

func TestPartialMoveMatrixRejectsInvalidUses(t *testing.T) {
	cases := []struct {
		name  string
		src   string
		wants []string
	}{
		{
			name: "struct child reuse rejected",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = take(pair.left)
    return pair.left
`,
			wants: []string{"cannot use consumed value", "pair.left"},
		},
		{
			name: "struct whole use rejected after child consume",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func takePair(value: consume Pair) -> Int:
    return value.left + value.right

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = take(pair.left)
    return takePair(pair)
`,
			wants: []string{"cannot use consumed value", "pair.left"},
		},
		{
			name: "branch maybe-consumed child rejected",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    if 1:
        let _moved = take(pair.left)
    return pair.left
`,
			wants: []string{"may have been consumed after ownership join", "pair.left"},
		},
		{
			name: "loop maybe-consumed child rejected",
			src: `
struct Pair:
    left: Int
    right: Int

func take(value: consume Int) -> Int:
    return value

func main() -> Int:
    var pair: Pair = Pair(left: 1, right: 2)
    while 1:
        let _moved = take(pair.left)
    return pair.left
`,
			wants: []string{"may have been consumed after ownership join", "pair.left"},
		},
		{
			name: "throw after consume rejected at invalid use",
			src: `
struct Pair:
    left: Int
    right: Int

enum Boom:
    case oops(Int)

func take(value: consume Int) -> Int:
    return value

func fail() -> Int throws Boom:
    var pair: Pair = Pair(left: 1, right: 2)
    let _moved = take(pair.left)
    throw Boom.oops(pair.left)

func main() -> Int:
    return try fail()
`,
			wants: []string{"cannot use consumed value", "pair.left"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireTetraOwnershipError(t, tc.src, tc.wants...)
		})
	}
}

func TestPartialMoveStateResourceAndSyntheticPaths(t *testing.T) {
	state := newRegionState(nil)
	state.markConsumed("root.$case0.payload0.left", frontend.Position{Line: 3, Col: 5})
	if err := state.checkNotConsumed("root.$case1.payload0.left", frontend.Position{}); err != nil {
		t.Fatalf("sibling enum payload aliases consumed path: %v", err)
	}
	if err := state.checkNotConsumed("root.$case0.payload0.left", frontend.Position{}); err == nil {
		t.Fatalf("expected matching enum payload to remain consumed")
	}

	state.clearConsumedTree("root.$case0.payload0.left")
	if err := state.checkNotConsumed("root.$case0.payload0.left", frontend.Position{}); err != nil {
		t.Fatalf("exact enum payload child reinit did not clear matching path: %v", err)
	}

	state.markConsumed("maybe.$elem.value", frontend.Position{Line: 4, Col: 5})
	state.clearConsumedTree("maybe")
	if err := state.checkNotConsumed("maybe.$elem.value", frontend.Position{}); err != nil {
		t.Fatalf("whole optional reinit did not clear prior payload state: %v", err)
	}
}

func TestPartialMoveCrossModuleInterfaceOnlyMatrix(t *testing.T) {
	api := []byte(`module lib.api

pub struct Pair:
    left: Int
    right: Int

pub struct Box<T>:
    value: T
    other: Int

pub enum Choice:
    case left(Pair)
    case right(Pair)

pub func takePair(value: consume Pair) -> Int:
    return value.left + value.right

pub func takeBox(value: consume Box<Int>) -> Int:
    return value.value + value.other
`)
	pass := []byte(`module app.main
import lib.api as api

func main() -> Int:
    var pair: api.Pair = api.Pair(left: 1, right: 2)
    let _pair_moved = api.takePair(pair)
    pair.left = 3
    pair.right = 4

    var box: api.Box<Int> = api.Box<Int>(value: 5, other: 6)
    let _box_moved = api.takeBox(box)
    box.value = 7

    var choice: api.Choice = api.Choice.left(api.Pair(left: 8, right: 9))
    match choice:
    case api.Choice.left(payload):
        let _choice_moved = api.takePair(payload)
    case api.Choice.right(payload):
        let _keep = payload.left
    choice = api.Choice.right(api.Pair(left: 10, right: 11))
    match choice:
    case api.Choice.left(payload):
        return payload.left
    case api.Choice.right(payload):
        return api.takePair(payload) + pair.left + box.value
`)
	reject := []byte(`module app.main
import lib.api as api

func main() -> Int:
    var pair: api.Pair = api.Pair(left: 1, right: 2)
    let _pair_moved = api.takePair(pair)
    pair.left = 3
    return api.takePair(pair)
`)

	requireTetraWorldCheckPass(t, api, pass)
	requireTetraWorldOwnershipError(
		t,
		api,
		reject,
		"cannot use consumed value",
		"pair.right",
	)
}

func requireTetraCheckPass(t *testing.T, src string) {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(prog); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func requireTetraWorldCheckPass(t *testing.T, apiSrc []byte, appSrc []byte) {
	t.Helper()
	if _, err := checkPartialMoveWorld(apiSrc, appSrc); err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
}

func requireTetraWorldOwnershipError(
	t *testing.T,
	apiSrc []byte,
	appSrc []byte,
	wants ...string,
) {
	t.Helper()
	_, err := checkPartialMoveWorld(apiSrc, appSrc)
	if err == nil {
		t.Fatalf("expected ownership diagnostic")
	}
	if diagnosticCode(err) != DiagnosticCodeSafetyOwnership {
		t.Fatalf(
			"diagnostic code = %q, want %q; error = %v",
			diagnosticCode(err),
			DiagnosticCodeSafetyOwnership,
			err,
		)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want substring %q", err, want)
		}
	}
}

func checkPartialMoveWorld(apiSrc []byte, appSrc []byte) (*CheckedProgram, error) {
	var err error
	apiSrc, err = t09InterfaceFixtureWithContracts(apiSrc, "lib/api.t4")
	if err != nil {
		return nil, err
	}
	api, err := frontend.ParseFile(apiSrc, "lib/api.t4i")
	if err != nil {
		return nil, err
	}
	app, err := frontend.ParseFile(appSrc, "app/main.t4")
	if err != nil {
		return nil, err
	}
	return CheckWorldOpt(&module.World{
		EntryModule:      "app.main",
		Files:            []*frontend.FileAST{api, app},
		InterfaceModules: map[string]bool{"lib.api": true},
		ByModule: map[string]*frontend.FileAST{
			"lib.api":  api,
			"app.main": app,
		},
	}, CheckOptions{RequireMain: true})
}

func mustT09InterfaceFixtureWithContracts(
	t *testing.T,
	src []byte,
	filename string,
) []byte {
	t.Helper()
	out, err := t09InterfaceFixtureWithContracts(src, filename)
	if err != nil {
		t.Fatalf("t09InterfaceFixtureWithContracts: %v", err)
	}
	return out
}

func t09InterfaceFixtureWithContracts(src []byte, filename string) ([]byte, error) {
	file, err := frontend.ParseFile(src, filename)
	if err != nil {
		return nil, fmt.Errorf("parse contract source: %w", err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{RequireMain: false})
	if err != nil {
		return nil, fmt.Errorf("check contract source: %w", err)
	}
	report := t4iface.InterfaceFunctionContractsV1{
		Schema:        t4iface.InterfaceContractsSchemaV6,
		Module:        file.Module,
		ReleaseABI:    checked.ReleaseABI,
		OwnerTokenABI: callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI: callabi.MemoryCallABIContractDigestV3,
	}
	for _, fn := range checked.Funcs {
		if fn.Module != file.Module || fn.Decl == nil || fn.Decl.Synthetic ||
			!declarationIsPublic(file, fn.Decl.Public) {
			continue
		}
		sig, ok := checked.FuncSigs[fn.Name]
		if !ok {
			return nil, fmt.Errorf("checked function signature %q missing", fn.Name)
		}
		contract, err := ProjectFunctionContractV1(fn.Name, sig)
		if err != nil {
			return nil, fmt.Errorf("ProjectFunctionContractV1(%s): %w", fn.Name, err)
		}
		entry := t4iface.InterfaceFunctionContractV1{
			Name:     fn.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}
		for _, effect := range contract.Effects {
			if effect != "mem" {
				continue
			}
			entry.RequiresMemDomain = true
			entry.LogicalCallABIDigest, err = callabi.DeriveLogicalCallABIDigestV3(
				callabi.LogicalCallABIRequestV3{
					FunctionContractDigest: contract.Digest,
					RequiresMemDomain:      true,
				},
			)
			if err != nil {
				return nil, fmt.Errorf("logical CallABI for %s: %w", fn.Name, err)
			}
			break
		}
		report.Functions = append(report.Functions, entry)
	}
	pool, err := t09PublicReleaseDescriptorPool(report.Functions, checked)
	if err != nil {
		return nil, err
	}
	report.ReleaseDescriptorPool = &pool
	block, err := t4iface.EncodeInterfaceContractBlock(report)
	if err != nil {
		return nil, fmt.Errorf("encode interface contract block: %w", err)
	}
	out := append([]byte{}, src...)
	out = append(out, '\n', '\n')
	out = append(out, block...)
	return out, nil
}

func t09PublicReleaseDescriptorPool(
	functions []t4iface.InterfaceFunctionContractV1,
	checked *CheckedProgram,
) (releasecontract.ReleaseDescriptorPoolV1, error) {
	byID := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(checked.ReleaseDescriptors))
	for _, descriptor := range checked.ReleaseDescriptors {
		byID[descriptor.ID] = descriptor
	}
	reachable := map[string]struct{}{}
	var visit func(string) error
	visit = func(id string) error {
		if _, seen := reachable[id]; seen {
			return nil
		}
		descriptor, ok := byID[id]
		if !ok {
			return fmt.Errorf("interface release root names missing descriptor %q", id)
		}
		reachable[id] = struct{}{}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil {
				continue
			}
			if err := visit(child.DescriptorID); err != nil {
				return err
			}
		}
		return nil
	}
	appendRef := func(ref *releasecontract.ReleaseDescriptorRefV1) error {
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete {
			return nil
		}
		return visit(ref.DescriptorID)
	}
	for _, function := range functions {
		for _, param := range function.Contract.Params {
			if err := appendRef(param.ReleaseDescriptor); err != nil {
				return releasecontract.ReleaseDescriptorPoolV1{}, err
			}
		}
		if err := appendRef(function.Contract.Result.ReleaseDescriptor); err != nil {
			return releasecontract.ReleaseDescriptorPoolV1{}, err
		}
		if function.Contract.Throws != nil {
			if err := appendRef(function.Contract.Throws.ReleaseDescriptor); err != nil {
				return releasecontract.ReleaseDescriptorPoolV1{}, err
			}
		}
	}
	descriptors := make([]releasecontract.ReleaseDescriptorV1, 0, len(reachable))
	for id := range reachable {
		descriptors = append(descriptors, byID[id])
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(descriptors)
	if err != nil {
		return releasecontract.ReleaseDescriptorPoolV1{}, fmt.Errorf(
			"interface release descriptor closure: %w",
			err,
		)
	}
	return pool, nil
}

func requireTetraOwnershipError(t *testing.T, src string, wants ...string) {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	_, err = Check(prog)
	if err == nil {
		t.Fatalf("expected ownership diagnostic")
	}
	if diagnosticCode(err) != DiagnosticCodeSafetyOwnership {
		t.Fatalf(
			"diagnostic code = %q, want %q; error = %v",
			diagnosticCode(err),
			DiagnosticCodeSafetyOwnership,
			err,
		)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want substring %q", err, want)
		}
	}
}

func diagnosticCode(err error) string {
	if diag, ok := err.(*diagnosticError); ok {
		return diag.code
	}
	return ""
}
