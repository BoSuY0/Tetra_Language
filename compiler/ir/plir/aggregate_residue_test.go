package plir

import (
	"fmt"
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

func guardedSumJoinBuilderV17(canonical bool) *cleanupPlanBuilder {
	base := valueID(ValueLocal, "o")
	binding := func(id, typeName string) ReleaseBindingV1 {
		return ReleaseBindingV1{ID: id, ValueID: base, TypeName: typeName, DescriptorID: "d-tri"}
	}
	return &cleanupPlanBuilder{builder: &builder{
		fn: semantics.CheckedFunc{CanonicalAggregateReleaseV1: canonical},
		types: map[string]*semantics.TypeInfo{
			"Tri": {Kind: semantics.TypeEnum}, "Box": {Kind: semantics.TypeStruct},
		},
		releaseBindingByID: map[string]ReleaseBindingV1{
			"b0": binding("b0", "Tri"), "b1": binding("b1", "Tri"),
			"b2": binding("b2", "Box"), "s0": binding("s0", "Box"),
		},
	}}
}

func guardedSumJoinOwnerV17(bindingID string) cleanupPlanItem {
	return cleanupPlanItem{
		kind: "release", ownerPath: "o", releaseBindingID: bindingID,
		releaseDescriptorID: "d-tri", guardIDs: []string{"g0"},
	}
}

func guardedSumJoinArmV17(items ...cleanupPlanItem) cleanupPlanState {
	return cleanupPlanState{owners: items}
}

// A direct enum local that one arm overwrote joins with the incoming
// generation under its one guarded descriptor. A join where no arm changed
// the generation, a non-canonical function, a field owner, a struct local,
// a binding of another type, a duplicate or missing owner and a loop body
// are not this proof.
func TestAggregateResidueV17GuardedSumBranchJoin(t *testing.T) {
	incoming := guardedSumJoinOwnerV17("b0")
	overwritten := guardedSumJoinArmV17(guardedSumJoinOwnerV17("b1"))
	kept := guardedSumJoinArmV17(guardedSumJoinOwnerV17("b0"))
	if !guardedSumJoinBuilderV17(true).guardedSumBranchSuccessorV17(
		incoming, []cleanupPlanState{overwritten, kept}) {
		t.Fatal("overwritten enum local join refused")
	}
	field := incoming
	field.ownerPath = "h.msg"
	otherGuard := guardedSumJoinOwnerV17("b1")
	otherGuard.guardIDs = []string{"g1"}
	looped := guardedSumJoinBuilderV17(true)
	looped.loops = []cleanupPlanLoopScope{{}}
	for _, row := range []struct {
		name     string
		p        *cleanupPlanBuilder
		incoming cleanupPlanItem
		arms     []cleanupPlanState
	}{
		{"unchanged", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{kept, kept}},
		{"non_canonical", guardedSumJoinBuilderV17(false), incoming,
			[]cleanupPlanState{overwritten, kept}},
		{"loop", looped, incoming, []cleanupPlanState{overwritten, kept}},
		{"one_arm", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{overwritten}},
		{"field_owner", guardedSumJoinBuilderV17(true), field,
			[]cleanupPlanState{overwritten, kept}},
		{"struct_local", guardedSumJoinBuilderV17(true), guardedSumJoinOwnerV17("s0"),
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("b2")), kept}},
		{"other_type", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("b2")), kept}},
		{"other_guard", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(otherGuard), kept}},
		{"duplicate_owner", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("b1"),
				guardedSumJoinOwnerV17("b0")), kept}},
		{"missing_owner", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(), kept}},
		{"unknown_binding", guardedSumJoinBuilderV17(true), incoming,
			[]cleanupPlanState{guardedSumJoinArmV17(guardedSumJoinOwnerV17("bx")), kept}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.p.guardedSumBranchSuccessorV17(row.incoming, row.arms) {
				t.Fatal("join accepted")
			}
		})
	}
}

func sumOverwriteNoLeafBuilderV18(bound map[string]ReleaseBindingV1) *builder {
	byValue := map[string]string{}
	byID := map[string]ReleaseBindingV1{}
	for value, binding := range bound {
		byValue[value] = binding.ID
		byID[binding.ID] = binding
	}
	return &builder{
		fn: semantics.CheckedFunc{
			Name: "step", CanonicalAggregateReleaseV1: true,
			Locals: map[string]semantics.LocalInfo{
				"v": {TypeName: "Wrapped"}, "q": {TypeName: "Wrapped?"},
			},
		},
		types: map[string]*semantics.TypeInfo{
			"Wrapped": {Kind: semantics.TypeEnum, CaseMap: map[string]semantics.EnumCaseInfo{
				"box": {Name: "box", PayloadTypes: []string{"Box"}}, "empty": {Name: "empty"},
			}},
			"Wrapped?": {Kind: semantics.TypeOptional, ElemType: "Wrapped"},
		},
		releaseBindingByValue: byValue,
		releaseBindingByID:    byID,
	}
}

// A sum overwrite whose RHS moved no release leaf never returns silently. A
// value that is not a checked zero-owner RHS, or a previous root generation
// that is still bound, is refused with a stable diagnostic and no operation.
func TestAggregateResidueV18NoLeafOverwriteRefuses(t *testing.T) {
	root := ReleaseBindingV1{ID: "b0", ValueID: valueID(ValueLocal, "v"), TypeName: "Wrapped"}
	leaf := ReleaseBindingV1{ID: "b1", ValueID: valueID(ValueLocal, "v$overwrite1.box.0.data")}
	for _, row := range []struct {
		name, target string
		value        frontend.Expr
		bound        map[string]ReleaseBindingV1
		want         string
	}{
		{"call_rhs", "v", &frontend.CallExpr{Name: "mk"}, nil, sumOverwriteNoLeafNoteV18},
		{"local_rhs", "v", &frontend.IdentExpr{Name: "e"}, nil, sumOverwriteNoLeafNoteV18},
		{"other_enum_case", "v", &frontend.FieldAccessExpr{
			Field: "empty", EnumType: "Other",
		}, nil, sumOverwriteNoLeafNoteV18},
		{"payload_case", "v", &frontend.FieldAccessExpr{
			Field: "box", EnumType: "Wrapped",
		}, nil, sumOverwriteNoLeafNoteV18},
		{"none_for_enum", "v", &frontend.NoneLitExpr{}, nil, sumOverwriteNoLeafNoteV18},
		{"bound_rhs_leaf", "v", &frontend.FieldAccessExpr{Field: "empty", EnumType: "Wrapped"},
			map[string]ReleaseBindingV1{"local:v$overwrite1.box.0.data": leaf},
			sumOverwriteNoLeafNoteV18},
		{"root_left_live", "v", &frontend.FieldAccessExpr{Field: "empty", EnumType: "Wrapped"},
			map[string]ReleaseBindingV1{"local:v": root}, sumOverwriteRootLeftLiveNoteV18},
	} {
		t.Run(row.name, func(t *testing.T) {
			b := sumOverwriteNoLeafBuilderV18(row.bound)
			stmt := &frontend.AssignStmt{Target: &frontend.IdentExpr{Name: row.target},
				Value: row.value}
			b.finishSumOverwriteNoLeafV18(stmt, row.target, row.target+"$overwrite1", false)
			want := fmt.Sprintf(row.want, row.target)
			if b.releaseErr == nil || b.releaseErr.Error() != want {
				t.Fatalf("release error = %v, want %q", b.releaseErr, want)
			}
			if len(b.ops) != 0 {
				t.Fatalf("refusal emitted operations: %+v", b.ops)
			}
		})
	}
	for _, row := range []struct {
		name, target string
		value        frontend.Expr
	}{
		{"payload_less_case", "v", &frontend.FieldAccessExpr{Field: "empty", EnumType: "Wrapped"}},
		{"none_for_optional", "q", &frontend.NoneLitExpr{}},
	} {
		t.Run(row.name, func(t *testing.T) {
			b := sumOverwriteNoLeafBuilderV18(nil)
			if !b.sumOverwriteZeroOwnerRHSV18(row.value, row.target, row.target+"$overwrite1") {
				t.Fatal("checked zero-owner RHS was not proved")
			}
		})
	}
}

func sumOverwriteOpsV18(t *testing.T, step string) []Operation {
	t.Helper()
	program, err := buildGuardedSumPLIRV14(t, step)
	if err != nil {
		t.Fatalf("build PLIR: %v", err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	for _, fn := range program.Funcs {
		if fn.Name == "step" {
			return fn.Ops
		}
	}
	t.Fatal("no step function")
	return nil
}

func sumOverwriteNotesV18(ops []Operation, note string) []Operation {
	var out []Operation
	for _, op := range ops {
		if op.Note == note {
			out = append(out, op)
		}
	}
	return out
}

const sumOverwriteMakeV18 = `func mk(k: Int) -> Wrapped uses alloc, mem:
    if k == 0:
        return Wrapped.empty
    return Wrapped.box(Box(data: fill()))
`

// Each overwrite records one exact operation for the new value. A second
// zero-owner overwrite of a zero-owner local records the zero-to-zero rebind
// instead of returning with no operation; it mints no release authority.
func TestAggregateResidueV18ZeroToZeroRebind(t *testing.T) {
	ops := sumOverwriteOpsV18(t, `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    value = Wrapped.empty
    match value:
    case Wrapped.box(box):
        return 1
    case Wrapped.empty:
        return 0
`)
	first := sumOverwriteNotesV18(ops, guardedSumZeroOwnerRebindNoteV14)
	second := sumOverwriteNotesV18(ops, sumOverwriteZeroToZeroNoteV18)
	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("rebinds = %d V14, %d V18, want 1 and 1", len(first), len(second))
	}
	op := second[0]
	if op.Kind != OpAssign || len(op.ReleaseUses) != 0 || len(op.Outputs) != 1 ||
		op.Outputs[0] != "value" || len(op.Inputs) != 1 ||
		!strings.HasPrefix(op.Inputs[0], "value$overwrite") {
		t.Fatalf("zero-to-zero rebind = %+v", op)
	}
}

const sumOverwriteScoreV18 = `func score(w: borrow Wrapped) -> Int:
    match w:
    case Wrapped.box(box):
        return box.data[0] - 7
    case Wrapped.empty:
        return 0
`

// A direct enum local bound as one root by a call releases that root once
// after the RHS when a constructor or a payload-less case replaces it.
func TestAggregateResidueV18LocalCallRootDrop(t *testing.T) {
	for _, row := range []struct {
		name, rhs, rebind string
	}{
		{"constructor", "Wrapped.box(Box(data: fill()))", ""},
		{"payload_less", "Wrapped.empty", guardedSumZeroOwnerRebindNoteV14},
	} {
		t.Run(row.name, func(t *testing.T) {
			ops := sumOverwriteOpsV18(t, sumOverwriteMakeV18+sumOverwriteScoreV18+
				`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = mk(i)
    value = `+row.rhs+`
    return score(value)
`)
			drops := 0
			for _, op := range ops {
				if op.Kind == OpRelease && len(op.Inputs) == 1 &&
					op.Inputs[0] == valueID(ValueLocal, "value") &&
					op.Note == "owned overwrite drops previous value after RHS evaluation" {
					drops++
				}
			}
			if drops != 1 {
				t.Fatalf("root drops = %d, want 1", drops)
			}
			if row.rebind != "" && len(sumOverwriteNotesV18(ops, row.rebind)) != 1 {
				t.Fatalf("missing %q", row.rebind)
			}
		})
	}
}

func structLeafJoinBuilderV18(canonical bool) *cleanupPlanBuilder {
	binding := func(id, value, typeName string) ReleaseBindingV1 {
		return ReleaseBindingV1{ID: id, ValueID: valueID(ValueLocal, value),
			TypeName: typeName, DescriptorID: "d-slice"}
	}
	return &cleanupPlanBuilder{builder: &builder{
		fn: semantics.CheckedFunc{CanonicalAggregateReleaseV1: canonical,
			Locals: map[string]semantics.LocalInfo{
				"b": {TypeName: "Box"}, "o": {TypeName: "Outer"}, "t": {TypeName: "Tri"},
			}},
		types: map[string]*semantics.TypeInfo{
			"Box": {Kind: semantics.TypeStruct, Fields: []semantics.FieldInfo{
				{Name: "data", TypeName: "[]u8"}, {Name: "text", TypeName: "String"},
			}, FieldMap: map[string]semantics.FieldInfo{
				"data": {Name: "data", TypeName: "[]u8"},
				"text": {Name: "text", TypeName: "String"},
			}},
			"Outer": {Kind: semantics.TypeStruct, Fields: []semantics.FieldInfo{
				{Name: "inner", TypeName: "Box"},
			}, FieldMap: map[string]semantics.FieldInfo{
				"inner": {Name: "inner", TypeName: "Box"},
			}},
			"Tri": {Kind: semantics.TypeEnum, CaseMap: map[string]semantics.EnumCaseInfo{
				"bytes": {Name: "bytes", PayloadTypes: []string{"[]u8"}},
			}},
		},
		releaseBindingByID: map[string]ReleaseBindingV1{
			"b0": binding("b0", "b.data", "[]u8"), "b1": binding("b1", "b.data", "[]u8"),
			"n0": binding("n0", "o.inner.data", "[]u8"),
			"n1": binding("n1", "o.inner.data", "[]u8"),
			"x0": binding("x0", "b.text", "String"), "x1": binding("x1", "b.text", "String"),
			"t0": binding("t0", "t.bytes.0", "[]u8"), "t1": binding("t1", "t.bytes.0", "[]u8"),
			"w0": binding("w0", "c.data", "[]u8"),
		},
	}}
}

func structLeafJoinOwnerV18(path, bindingID string) cleanupPlanItem {
	return cleanupPlanItem{kind: "release", ownerPath: path, releaseBindingID: bindingID,
		releaseDescriptorID: "d-slice"}
}

// A dotted owner that names one owned slice field of a direct struct local
// joins when every reaching arm holds one generation of that same field.
// guardedSumBranchSuccessorV17 dispatches dotted owners to this proof.
func TestAggregateResidueV18StructLeafJoin(t *testing.T) {
	arm := guardedSumJoinArmV17
	owner := structLeafJoinOwnerV18
	for _, row := range []struct {
		name      string
		canonical bool
		loops     int
		incoming  cleanupPlanItem
		arms      []cleanupPlanState
		want      bool
	}{
		{"field_overwrite_one_arm", true, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b1")), arm(owner("b.data", "b0"))}, true},
		{"nested_field", true, 0, owner("o.inner.data", "n0"), []cleanupPlanState{
			arm(owner("o.inner.data", "n1")), arm(owner("o.inner.data", "n0"))}, true},
		{"unchanged", true, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b0")), arm(owner("b.data", "b0"))}, false},
		{"not_canonical", false, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b1")), arm(owner("b.data", "b0"))}, false},
		{"loop_body", true, 1, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b1")), arm(owner("b.data", "b0"))}, false},
		{"string_leaf", true, 0, owner("b.text", "x0"), []cleanupPlanState{
			arm(owner("b.text", "x1")), arm(owner("b.text", "x0"))}, false},
		{"enum_payload_leaf", true, 0, owner("t.bytes.0", "t0"), []cleanupPlanState{
			arm(owner("t.bytes.0", "t1")), arm(owner("t.bytes.0", "t0"))}, false},
		{"not_a_local", true, 0, owner("c.data", "w0"), []cleanupPlanState{
			arm(owner("c.data", "w0")), arm(owner("c.data", "w0"))}, false},
		{"missing_in_arm", true, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b1")), arm()}, false},
		{"duplicate_in_arm", true, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b1"), owner("b.data", "b0")), arm(owner("b.data", "b0"))},
			false},
		{"other_binding_value", true, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "n1")), arm(owner("b.data", "b0"))}, false},
		{"guarded_owner", true, 0, cleanupPlanItem{kind: "release", ownerPath: "b.data",
			releaseBindingID: "b0", releaseDescriptorID: "d-slice", guardIDs: []string{"g"}},
			[]cleanupPlanState{arm(owner("b.data", "b1")), arm(owner("b.data", "b0"))}, false},
		{"single_arm", true, 0, owner("b.data", "b0"), []cleanupPlanState{
			arm(owner("b.data", "b1"))}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			p := structLeafJoinBuilderV18(row.canonical)
			for range row.loops {
				p.loops = append(p.loops, cleanupPlanLoopScope{})
			}
			if got := p.guardedSumBranchSuccessorV17(row.incoming, row.arms); got != row.want {
				t.Fatalf("successor = %v, want %v", got, row.want)
			}
		})
	}
}

// The admitted struct-leaf join verifies end to end: the overwrite releases
// the incoming field generation on its arm and the join cleanup closes
// whichever generation reached it.
func TestAggregateResidueV18StructLeafJoinVerifies(t *testing.T) {
	for _, step := range []string{`func step(i: Int) -> Int uses alloc, mem:
    var b: Box = Box(data: fill())
    if i % 2 == 0:
        b = Box(data: fill())
    return b.data[0] - 7
`, `func step(i: Int) -> Int uses alloc, mem:
    var b: Box = Box(data: fill())
    if i % 2 == 0:
        b = Box(data: fill())
    else:
        b = Box(data: fill())
    return b.data[0] - 7
`} {
		ops := sumOverwriteOpsV18(t, step)
		drops := 0
		for _, op := range ops {
			if op.Kind == OpRelease && len(op.Inputs) == 1 &&
				op.Inputs[0] == valueID(ValueLocal, "b.data") {
				drops++
			}
		}
		if drops == 0 {
			t.Fatalf("no release of b.data in %q", step)
		}
	}
}

// A direct match of the local after its call root was replaced by a
// constructor still reads the released root generation, so the verifier
// keeps the refusal; the overwrite does not hide it.
func TestAggregateResidueV18RootDropThenMatchRefused(t *testing.T) {
	program, err := buildGuardedSumPLIRV14(t, sumOverwriteMakeV18+
		`func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = mk(i)
    value = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        return box.data[0] - 7
    case Wrapped.empty:
        return 0
`)
	if err == nil {
		err = VerifyProgram(program)
	}
	if err == nil || !strings.Contains(err.Error(), "'value' is used after release") {
		t.Fatalf("error = %v, want the root use after release", err)
	}
}
