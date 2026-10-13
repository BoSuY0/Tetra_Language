package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

const nestedThrowingIslandResultSourceV2 = `enum Inner:
    case empty
    case held(island)
enum Failure:
    case failed
func make(which: Int, fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail && which == 0:
            throw Failure.failed
        if which == 0:
            return none
        if which == 1:
            return Inner.empty
        let value: Inner? = Inner.held(core.island_new(64))
        if fail:
            throw Failure.failed
        return value
func inspect(which: Int, fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let prior: island = core.island_new(32)
        let value: Inner? = try make(which, fail)
        drop(value)
        drop(prior)
        return 0
func main() -> Int:
    return 0
`

const nestedMixedThrowingIslandResultSourceV2 = `enum Inner:
    case empty
    case held(island, []u8)
    case bytes([]u8)
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
func make(which: Int, fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail && which == 0:
            throw Failure.failed
        if fail:
            let owner: island = core.island_new(64)
            let bytes: []u8 = fill()
            throw Failure.failed
        if which == 0:
            return none
        if which == 1:
            return Inner.empty
        if which == 2:
            return Inner.held(core.island_new(64), fill())
        return Inner.bytes(fill())
func inspect(which: Int, fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let prior: island = core.island_new(32)
        let value: Inner? = try make(which, fail)
        drop(value)
        drop(prior)
        return 0
func main() -> Int:
    return 0
`

func TestNestedThrowingIslandResultSourceV2(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"nested-island", nestedThrowingIslandResultSourceV2},
		{"nested-mixed", nestedMixedThrowingIslandResultSourceV2},
		{"nested-mixed-separate-local", strings.Replace(nestedMixedThrowingIslandResultSourceV2,
			"return Inner.held(core.island_new(64), fill())",
			"let activeOwner: island = core.island_new(64)\n            let activeBytes: []u8 = fill()\n  "+
				"          return Inner.held(activeOwner, activeBytes)",
			1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, test.source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNestedThrowingMixedResultPhysicalGuardsV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "status-store", "outer-guard-store", "inner-guard-store",
		"pointer-store", "length-store", "root-witness",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(
				t,
				nestedMixedThrowingIslandResultSourceV2,
				true,
			)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked,
				state.Plan,
				memoryRuntimeV2LowerOptions(),
				schedule,
			)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "inspect")
			proof := schedule.function("inspect")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			if mutation == "none" {
				return
			}
			call := -1
			for index, instr := range fn.Instrs {
				if instr.Kind == ir.IRCall && instr.Name == "make" && len(instr.IslandResultPlansV2) != 0 {
					call = index
					break
				}
			}
			if call < 0 {
				t.Fatal("missing authenticated nested throwing call")
			}
			var guardLocals []int
			heapLocal := -1
			for _, binding := range proof.bindings {
				if binding.storage == canonicalReleaseStorageAllocation &&
					len(binding.heapResultGuards) == 2 && binding.slots == 2 {
					heapLocal = binding.local
					for _, guard := range binding.heapResultGuards {
						guardLocals = append(guardLocals, guard.valueLocal)
					}
					break
				}
			}
			if len(guardLocals) != 2 || guardLocals[0] == guardLocals[1] || heapLocal < 0 {
				t.Fatal("missing distinct optional and enum guard slots for heap leaf")
			}
			if mutation == "root-witness" {
				site := proof.leafPlanSites[call]
				if !site.islandResultRootKnown {
					t.Fatal("local throwing result has no checked root witness")
				}
				site.islandResultRootKnown = false
				proof.leafPlanSites[call] = site
				if err := proof.validateIR(fn); err == nil {
					t.Fatal("unresolved local result skipped its physical guards")
				}
				return
			}
			target := -1
			if mutation == "pointer-store" {
				target = heapLocal
			} else if mutation == "length-store" {
				target = heapLocal + 1
			} else if mutation != "status-store" {
				target = guardLocals[0]
				if mutation == "inner-guard-store" {
					target = guardLocals[1]
				}
			}
			changed := false
			for index := call + 1; index < len(fn.Instrs); index++ {
				instr := fn.Instrs[index]
				if instr.Kind != ir.IRStoreLocal || target >= 0 && instr.Local != target {
					continue
				}
				replacement := fn.LocalSlots - 1
				if replacement == instr.Local {
					replacement = 0
				}
				fn.Instrs[index].Local = replacement
				changed = true
				break
			}
			if !changed {
				t.Fatal("mutation did not reach a throwing result store")
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("changed throwing-result status or nested guard store retained owner authority")
			}
		})
	}
}

func TestNestedThrowingSeparateLocalTokenAndInactiveArmsV2(t *testing.T) {
	checked, _ := aggregateDataflowCheckedStateV1(t, nestedMixedThrowingIslandResultSourceV2, true)
	activeOwner := &frontend.IdentExpr{Name: "activeOwner"}
	activeBytes := &frontend.IdentExpr{Name: "activeBytes"}
	held := &frontend.CallExpr{Name: "Inner.held", Args: []frontend.Expr{activeOwner, activeBytes}}
	bytes := &frontend.CallExpr{Name: "Inner.bytes", Args: []frontend.Expr{activeBytes}}
	l := &lowerer{
		returnType: "Inner?", types: checked.Types,
		islandSliceOwnerTokens: map[string]int{"activeBytes": 7},
		canonicalRelease: &canonicalReleaseFunction{
			bindings: map[string]canonicalReleaseBinding{"active-bytes": {
				localName: "activeBytes", storage: canonicalReleaseStorageAllocation,
				tokenValueID: "active-token",
			}},
			tokenLocals: map[string]int{"active-token": 7},
		},
	}
	binding := l.canonicalRelease.bindings["active-bytes"]
	binding.binding.TypeName = "[]u8"
	l.canonicalRelease.bindings["active-bytes"] = binding
	if token, ok := l.aggregateLeafOwnerTokenV1(held, "value.held.1"); !ok || token != 7 {
		t.Fatalf("named held payload token = %d, matched=%t", token, ok)
	}
	for _, test := range []struct {
		name string
		call *frontend.CallExpr
		path string
	}{
		{"wrong-arm", bytes, "value.held.1"},
		{"wrong-index", held, "value.held.0"},
		{"out-of-range-index", held, "value.held.2"},
		{"wrong-type", &frontend.CallExpr{Name: "Failure.failed"}, "value.held.1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if token, ok := l.nestedOptionalEnumReturnTokenV2(test.call, test.path); ok {
				t.Fatalf("mismatched payload acquired token %d", token)
			}
		})
	}
	l.islandSliceOwnerTokens["activeBytes"] = 8
	if token, ok := l.nestedOptionalEnumReturnTokenV2(held, "value.held.1"); ok {
		t.Fatalf("nonmatching source token %d gained return authority", token)
	}
	l.islandSliceOwnerTokens["activeBytes"] = 7
	empty := &frontend.FieldAccessExpr{EnumType: "Inner", Field: "empty", EnumOrdinal: 0}
	for _, test := range []struct {
		name string
		expr frontend.Expr
		path string
		want bool
	}{
		{"empty-held", empty, "value.held.1", true},
		{"empty-bytes", empty, "value.bytes.0", true},
		{"held-active", held, "value.held.1", false},
		{"held-other-arm", held, "value.bytes.0", true},
		{"bytes-active", bytes, "value.bytes.0", false},
		{"bytes-other-arm", bytes, "value.held.1", true},
		{
			"wrong-type",
			&frontend.FieldAccessExpr{EnumType: "Failure", Field: "empty", EnumOrdinal: 0},
			"value.held.1",
			false,
		},
		{
			"wrong-ordinal",
			&frontend.FieldAccessExpr{EnumType: "Inner", Field: "empty", EnumOrdinal: 99},
			"value.held.1",
			false,
		},
		{
			"wrong-arity",
			&frontend.CallExpr{Name: "Inner.held", Args: []frontend.Expr{activeOwner}},
			"value.bytes.0",
			false,
		},
		{"wrong-path", empty, "value.held.2", false},
	} {
		t.Run("inactive-"+test.name, func(t *testing.T) {
			if got := l.conditionalHeapLeafInactiveV2(test.expr, "Inner?", test.path); got != test.want {
				t.Fatalf("inactive leaf proof = %t, want %t", got, test.want)
			}
		})
	}
}
