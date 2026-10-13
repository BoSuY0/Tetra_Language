package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestThrowingAggregateResultCarriesBothOwnerTokensV1(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(t, `
struct Pair:
    first: []u8
    second: []u8
func make(fail: Bool) -> Pair throws Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    let second: []u8 = core.make_u8(5)
    if fail:
        throw 1
    let pair: Pair = Pair(first: first, second: second)
    return pair
func main() -> Int:
    return 0
`, true)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", PhysicalOwnerTokenABI: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower throwing aggregate: %v", err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatalf("verify throwing aggregate: %v", err)
	}
	producer := findIRFuncByName(t, result.Program.Funcs, "make")
	if producer.ReturnSlots != 8 {
		t.Fatalf("physical return slots = %d, want 8", producer.ReturnSlots)
	}
	if producer.ReturnScalarKinds[4] != ir.IRScalarI64V1 ||
		producer.ReturnScalarKinds[5] != ir.IRScalarI64V1 {
		t.Fatalf("result authority lanes are missing: %v", producer.ReturnScalarKinds)
	}
}

func TestThrowingAggregateResultUsesSRetForThreeOwnerTokensV1(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(t, `
struct Triple:
    first: []u8
    second: []u8
    third: []u8
func make() -> Triple throws Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    let second: []u8 = core.make_u8(5)
    let third: []u8 = core.make_u8(7)
    let triple: Triple = Triple(first: first, second: second, third: third)
    return triple
func main() -> Int:
    return 0
`, true)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", PhysicalOwnerTokenABI: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower throwing SRet aggregate: %v", err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatalf("verify throwing SRet aggregate: %v", err)
	}
	producer := findIRFuncByName(t, result.Program.Funcs, "make")
	if producer.ReturnSlots != 11 {
		t.Fatalf("physical return slots = %d, want 11", producer.ReturnSlots)
	}
	for _, slot := range []int{6, 7, 8} {
		if producer.ReturnScalarKinds[slot] != ir.IRScalarI64V1 {
			t.Fatalf("result authority lane %d is missing: %v", slot, producer.ReturnScalarKinds)
		}
	}
}

func TestThrowingAggregateCallCapturesEachResultAuthorityV1(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(t, `
struct Pair:
    first: []u8
    second: []u8
func make(fail: Bool) -> Pair throws Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    let second: []u8 = core.make_u8(5)
    if fail:
        throw 1
    let pair: Pair = Pair(first: first, second: second)
    return pair
func use(fail: Bool) -> Int throws Int uses alloc, mem:
    let pair: Pair = try make(fail)
    return pair.first.len + pair.second.len - 8
func main() -> Int:
    return 0
`, true)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", PhysicalOwnerTokenABI: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower throwing aggregate call: %v", err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatalf("verify throwing aggregate call: %v", err)
	}
	use := findIRFuncByName(t, result.Program.Funcs, "use")
	callIndex := -1
	for index, instr := range use.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "make" {
			callIndex = index
			break
		}
	}
	if callIndex < 0 {
		t.Fatal("throwing aggregate call is missing")
	}
	stores := make(map[int]bool)
	drops := make(map[int]bool)
	for _, instr := range use.Instrs[callIndex+1:] {
		if instr.Kind == ir.IRStoreLocal {
			stores[instr.Local] = true
		}
		if instr.Kind == ir.IRDropOwned && instr.HasOwnerToken {
			if !stores[instr.OwnerTokenLocal] {
				t.Fatalf("drop token local %d was not bound after the call", instr.OwnerTokenLocal)
			}
			drops[instr.OwnerTokenLocal] = true
		}
	}
	if len(drops) != 2 {
		t.Fatalf("bound drop tokens = %d, want 2", len(drops))
	}
}

func TestThrowingSingleLeafAggregateCallKeepsLeafIdentityV1(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(t, `
struct Box:
    bytes: []u8
func make() -> Box throws Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(3)
    let box: Box = Box(bytes: bytes)
    return box
func use() -> Int throws Int uses alloc, mem:
    let box: Box = try make()
    return box.bytes.len - 3
func main() -> Int:
    return 0
`, true)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", PhysicalOwnerTokenABI: true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower throwing single-leaf call: %v", err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatalf("verify throwing single-leaf call: %v", err)
	}
}

func TestThrowingAggregateCallRejectsDuplicateLeafTokenPathsV1(t *testing.T) {
	checked := checkCallableProgram(t, `
struct Pair:
    first: []u8
    second: []u8
func main() -> Int:
    return 0
`)
	resultToken := func(slot int) callabi.LinuxX64ReturnSlotV2 {
		return callabi.LinuxX64ReturnSlotV2{
			Slot: slot, Kind: callabi.LinuxX64SlotResultTokenV2,
			Token: &callabi.OwnerTokenLaneV1{LeafPath: "first"},
		}
	}
	slots := make([]callabi.LinuxX64ReturnSlotV2, 11)
	for slot := range slots {
		slots[slot] = callabi.LinuxX64ReturnSlotV2{
			Slot: slot, Kind: callabi.LinuxX64SlotResultValueV2,
		}
	}
	slots[4] = resultToken(4)
	slots[5] = resultToken(5)
	for slot := 6; slot < 10; slot++ {
		slots[slot].Kind = callabi.LinuxX64SlotErrorValueV2
	}
	slots[10].Kind = callabi.LinuxX64SlotStatusV2
	abi := &linuxX64OwnerTokenLoweringABI{contract: callabi.LinuxX64CallABIV3{
		Throws: true, ResultSlotCount: len(slots), StatusSlot: 10,
		ResultSlots: slots,
	}}
	l := &lowerer{types: checked.Types}
	err := l.normalizeLinuxX64ThrowCallResultV3(
		&frontend.CallExpr{Name: "make"},
		semantics.FuncSig{ReturnType: "Pair", ThrowsType: "Pair"},
		abi,
	)
	if err == nil || !strings.Contains(err.Error(), "duplicate throwing result token leaf") {
		t.Fatalf("duplicate result-token path = %v", err)
	}
}

func TestThrowingAggregateReturnRejectsAliasedLeafAuthorityV1(t *testing.T) {
	l := &lowerer{
		physicalOwnerTokenABI: &linuxX64OwnerTokenLoweringABI{
			contract: callabi.LinuxX64CallABIV3{ResultSlots: []callabi.LinuxX64ReturnSlotV2{
				{Kind: callabi.LinuxX64SlotResultTokenV2,
					Token: &callabi.OwnerTokenLaneV1{LeafPath: "first"}},
				{Kind: callabi.LinuxX64SlotResultTokenV2,
					Token: &callabi.OwnerTokenLaneV1{LeafPath: "second"}},
			}},
		},
		islandSliceOwnerTokens: map[string]int{
			"pair.first": 7, "pair.second": 7,
		},
	}
	handled, err := l.emitAggregateExitTokensV1(
		&frontend.IdentExpr{Name: "pair"},
		frontend.Position{},
		callabi.LinuxX64SlotResultTokenV2,
	)
	if !handled || err == nil || !strings.Contains(err.Error(), "aliased return leaves") {
		t.Fatalf("aliased return authority = (%t, %v)", handled, err)
	}
}

func TestAggregateCallLeafBindingUsesCurrentProduceActionV1(t *testing.T) {
	call := &frontend.CallExpr{At: frontend.Position{
		File: "test.tetra", Line: 3, Col: 7,
	}}
	currentSource := releaseSource(call.At)
	makeLowerer := func(ambiguous bool) *lowerer {
		expected := map[string]allocplan.ReleasePlanV1{
			"old": {Role: plir.ReleaseUseProduce, ActionSource: "test.tetra:1:1",
				BindingID: "old"},
			"current": {Role: plir.ReleaseUseProduce, ActionSource: currentSource,
				BindingID: "current"},
		}
		if ambiguous {
			expected["duplicate"] = allocplan.ReleasePlanV1{
				Role: plir.ReleaseUseProduce, ActionSource: currentSource,
				BindingID: "old",
			}
		}
		return &lowerer{
			physicalOwnerTokenEnabled: true,
			callResultLeafOwnerTokens: map[*frontend.CallExpr]map[string]int{
				call: {"first": 11},
			},
			islandSliceOwnerTokens: map[string]int{},
			canonicalRelease: &canonicalReleaseFunction{
				expected: expected,
				bindings: map[string]canonicalReleaseBinding{
					"old": {localName: "pair.first",
						storage:      canonicalReleaseStorageAllocation,
						tokenValueID: "old-token"},
					"current": {localName: "pair.first",
						storage:      canonicalReleaseStorageAllocation,
						tokenValueID: "current-token"},
				},
				tokenLocals: map[string]int{"old-token": 8, "current-token": 7},
			},
		}
	}
	valid := makeLowerer(false)
	handled, err := valid.bindAggregateCallLeafTokensV1("pair", call)
	if !handled || err != nil || len(valid.instrs) != 2 ||
		valid.instrs[1].Kind != ir.IRStoreLocal || valid.instrs[1].Local != 7 {
		t.Fatalf("current produce binding = (%t, %v, %v)", handled, err, valid.instrs)
	}
	ambiguous := makeLowerer(true)
	handled, err = ambiguous.bindAggregateCallLeafTokensV1("pair", call)
	if !handled || err == nil || !strings.Contains(err.Error(), "ambiguous") ||
		len(ambiguous.instrs) != 0 {
		t.Fatalf("ambiguous produce binding = (%t, %v)", handled, err)
	}
}

func TestAggregateCallLeafBindingHandlesNonThrowingReleaseShapesV1(t *testing.T) {
	call := &frontend.CallExpr{At: frontend.Position{
		File: "test.tetra", Line: 3, Col: 7,
	}}
	source := releaseSource(call.At)
	tests := []struct {
		name     string
		root     string
		leaves   map[string]int
		bindings map[string]canonicalReleaseBinding
		plans    map[string]allocplan.ReleasePlanV1
		locals   map[string]int
		want     map[string]int
	}{
		{
			name: "passed-through leaf has no new produce",
			root: "cat", leaves: map[string]int{"words": 11, "bytes": 12},
			bindings: map[string]canonicalReleaseBinding{
				"old": {localName: "cat.words", storage: canonicalReleaseStorageAllocation,
					tokenValueID: "old-words"},
				"current": {localName: "cat.bytes", storage: canonicalReleaseStorageAllocation,
					tokenValueID: "current-bytes"},
			},
			plans: map[string]allocplan.ReleasePlanV1{
				"old":     {Role: plir.ReleaseUseProduce, ActionSource: "test.tetra:1:1", BindingID: "old"},
				"current": {Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "current"},
			},
			locals: map[string]int{"old-words": 8, "current-bytes": 7},
			want:   map[string]int{"bytes": 7},
		},
		{
			name: "current overwrite generation",
			root: "pair", leaves: map[string]int{"first": 11, "second": 12},
			bindings: map[string]canonicalReleaseBinding{
				"first": {localName: "pair$overwrite1.first", storage: canonicalReleaseStorageAllocation,
					tokenValueID: "first-token"},
				"second": {localName: "pair$overwrite1.second", storage: canonicalReleaseStorageAllocation,
					tokenValueID: "second-token"},
			},
			plans: map[string]allocplan.ReleasePlanV1{
				"first":  {Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "first"},
				"second": {Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "second"},
			},
			locals: map[string]int{"first-token": 7, "second-token": 8},
			want:   map[string]int{"first": 7, "second": 8},
		},
		{
			name: "sum composite root",
			root: "result", leaves: map[string]int{"left.0": 11, "right.0": 12},
			bindings: map[string]canonicalReleaseBinding{
				"sum": {localName: "result", composite: true,
					leaves: []canonicalReleaseLeaf{
						{path: "left.0", tokenValueID: "left-token"},
						{path: "right.0", tokenValueID: "right-token"},
					}},
			},
			plans: map[string]allocplan.ReleasePlanV1{
				"sum": {Role: plir.ReleaseUseProduce, ActionSource: source, BindingID: "sum"},
			},
			locals: map[string]int{"left-token": 7, "right-token": 8},
			want:   map[string]int{"left.0": 7, "right.0": 8},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			l := &lowerer{
				physicalOwnerTokenEnabled: true,
				trackIslandSliceOwners:    true,
				callResultLeafOwnerTokens: map[*frontend.CallExpr]map[string]int{call: test.leaves},
				islandSliceOwnerTokens:    map[string]int{},
				canonicalRelease: &canonicalReleaseFunction{
					expected: test.plans, bindings: test.bindings, tokenLocals: test.locals,
				},
			}
			handled, err := l.bindAggregateCallLeafTokensV1(test.root, call)
			if !handled || err != nil || len(l.instrs) != 2*len(test.leaves) {
				t.Fatalf("bind aggregate result = (%t, %v, %v)", handled, err, l.instrs)
			}
			for leaf, want := range test.want {
				path := joinIslandSlicePath(test.root, leaf)
				if l.islandSliceOwnerTokens[path] != want {
					t.Fatalf("%s token local = %d, want %d", path, l.islandSliceOwnerTokens[path], want)
				}
			}
			if test.name == "passed-through leaf has no new produce" {
				local, found := l.islandSliceOwnerTokens["cat.words"]
				if !found || local < 0 || local == 8 {
					t.Fatalf("passed-through leaf token local = (%d, %t); stale authority is 8", local, found)
				}
			}
		})
	}
}

func TestThrowingAggregateCallRequiresEachCurrentLeafProduceV1(t *testing.T) {
	call := &frontend.CallExpr{Name: "make", At: frontend.Position{
		File: "test.tetra", Line: 3, Col: 7,
	}}
	l := &lowerer{
		physicalOwnerTokenEnabled: true,
		funcs:                     map[string]semantics.FuncSig{"make": {ThrowsType: "Int"}},
		callResultLeafOwnerTokens: map[*frontend.CallExpr]map[string]int{
			call: {"first": 11, "second": 12},
		},
		islandSliceOwnerTokens: map[string]int{},
		canonicalRelease: &canonicalReleaseFunction{
			expected: map[string]allocplan.ReleasePlanV1{
				"first": {
					Role:         plir.ReleaseUseProduce,
					ActionSource: releaseSource(call.At),
					BindingID:    "first",
				},
			},
			bindings: map[string]canonicalReleaseBinding{
				"first": {localName: "pair.first", storage: canonicalReleaseStorageAllocation,
					tokenValueID: "first-token"},
			},
			tokenLocals: map[string]int{"first-token": 7},
		},
	}
	handled, err := l.bindAggregateCallLeafTokensV1("pair", call)
	if !handled || err == nil || !strings.Contains(err.Error(), "no release binding") {
		t.Fatalf("missing throwing result release leaf = (%t, %v)", handled, err)
	}
}
