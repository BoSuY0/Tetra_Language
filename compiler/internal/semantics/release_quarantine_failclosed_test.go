package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// The release quarantine walkers are safety predicates: an answer they cannot
// prove has to keep the quarantine, never lift it. These tests pin the
// fail-closed answer for every node type the walkers learned to handle, and
// for a node type they do not name at all.

// failClosedUnknownExpr embeds a frontend expression so it satisfies
// frontend.Expr through method promotion — the interface's exprNode method is
// unexported, so no type declared outside the frontend package can implement
// it directly. Its dynamic type is not one the walkers name, so it lands on
// the default arm and stands in for an AST node added after they were written.
type failClosedUnknownExpr struct {
	*frontend.IdentExpr
}

// failClosedUnknownStmt is the statement counterpart.
type failClosedUnknownStmt struct {
	*frontend.ReturnStmt
}

func newFailClosedUnknownExpr() frontend.Expr {
	return failClosedUnknownExpr{IdentExpr: &frontend.IdentExpr{Name: "unknown"}}
}

func newFailClosedUnknownStmt() frontend.Stmt {
	return failClosedUnknownStmt{ReturnStmt: &frontend.ReturnStmt{}}
}

// failClosedMaterializingCall is an owned-allocation builtin, which
// releaseQuarantineExprMaterializesLifecycle recognises without needing a
// resolved signature.
func failClosedMaterializingCall() frontend.Expr {
	return &frontend.CallExpr{
		Name: "core.make_u8",
		Args: []frontend.Expr{&frontend.NumberExpr{}},
	}
}

func failClosedBenignIdent() frontend.Expr {
	return &frontend.IdentExpr{Name: "buffer"}
}

func failClosedMaterializes(t *testing.T, expr frontend.Expr) bool {
	t.Helper()
	return releaseQuarantineExprMaterializesLifecycle(
		expr,
		map[string]FuncSig{},
		"test.module",
		map[string]string{},
	)
}

func failClosedStmtsMaterialize(t *testing.T, stmts []frontend.Stmt) bool {
	t.Helper()
	return releaseQuarantineStmtsMaterializeLifecycle(
		stmts,
		map[string]FuncSig{},
		"test.module",
		map[string]string{},
	)
}

func TestReleaseQuarantineFloatLiteralIsInert(t *testing.T) {
	literal := &frontend.FloatExpr{Bits: 0x3ff0000000000000}
	if releaseQuarantineExprContainsControlFlow(literal) || failClosedMaterializes(t, literal) {
		t.Fatal("a float literal introduces neither control flow nor release authority")
	}
}

func TestReleaseQuarantineUnitIsInert(t *testing.T) {
	literal := &frontend.UnitExpr{}
	if releaseQuarantineExprContainsControlFlow(literal) || failClosedMaterializes(t, literal) {
		t.Fatal("the unit value in a void return has no internal control flow or owner")
	}
}

func TestReleaseQuarantineControlFlowClosureFailsClosed(t *testing.T) {
	// A closure carries its own FuncDecl body and this walker never enters it,
	// so the closure counts as control flow whatever the body holds.
	cases := []struct {
		name    string
		closure *frontend.ClosureExpr
	}{
		{"nil decl", &frontend.ClosureExpr{Name: "cb"}},
		{"straight line body", &frontend.ClosureExpr{
			Name: "cb",
			Decl: &frontend.FuncDecl{
				Name: "cb",
				Body: []frontend.Stmt{
					&frontend.ReturnStmt{Value: &frontend.NumberExpr{}},
				},
			},
		}},
		{"branching body", &frontend.ClosureExpr{
			Name: "cb",
			Decl: &frontend.FuncDecl{
				Name: "cb",
				Body: []frontend.Stmt{
					&frontend.IfStmt{Cond: &frontend.BoolLitExpr{Value: true}},
				},
			},
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if !releaseQuarantineExprContainsControlFlow(testCase.closure) {
				t.Fatal("closure must count as control flow: its body is never" +
					" analysed here, so admitting it would lift the quarantine" +
					" on an unproven release lifecycle")
			}
		})
	}
}

func TestOwnedStringStaticLiteralQuarantineV9(t *testing.T) {
	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{"literal", &frontend.StringLitExpr{Value: []byte("static")}, true},
		{"empty-literal", &frontend.StringLitExpr{}, true},
		{"nil-literal", (*frontend.StringLitExpr)(nil), false},
		{"alias", &frontend.IdentExpr{Name: "owner"}, false},
		{"copy", &frontend.CallExpr{Name: "core.copy_str"}, false},
		{"unknown", newFailClosedUnknownExpr(), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			types := map[string]*TypeInfo{"str": {OwnedStringAggregateV7: true}}
			if got := ownedStringStaticLiteralV9("str", test.expr, types); got != test.want {
				t.Fatalf("static literal proof = %t, want %t", got, test.want)
			}
			if ownedStringStaticLiteralV9("str", test.expr, nil) ||
				ownedStringStaticLiteralV9("str?", test.expr, types) {
				t.Fatal("literal proof accepted a missing lane fact or a different value type")
			}
		})
	}
}

func TestNativeForeignTLSBoundaryV9(t *testing.T) {
	for _, name := range []string{
		"core.surface_v2_vulkan_abi_version", "core.surface_v2_vulkan_probe",
		"core.surface_v2_vulkan_device_create", "core.surface_v2_vulkan_device_destroy",
		"core.surface_v2_vulkan_submit_empty", "core.surface_v2_vulkan_shader_probe",
		"core.surface_v2_vulkan_compute_probe", "core.surface_v2_vulkan_fill_bgra",
		"core.surface_v2_vulkan_fill_bgra_batch", "core.surface_v2_vulkan_stats",
		"core.surface_host_v2_present_scene",
	} {
		t.Run(name, func(t *testing.T) {
			selected := &regionState{
				explicitMemoryRuntimeV2: true, canonicalAggregateReleaseV1: true,
			}
			if err := checkNativeForeignTLSV9(name, frontend.Position{}, selected); err == nil {
				t.Fatal("selected V2 accepted an unproved foreign TLS boundary")
			}
			for _, state := range []*regionState{nil, {}, {canonicalAggregateReleaseV1: true}} {
				if err := checkNativeForeignTLSV9(name, frontend.Position{}, state); err != nil {
					t.Fatalf("previous/default source checker changed: %v", err)
				}
			}
		})
	}
}

func TestReleaseQuarantineControlFlowUnknownNodeFailsClosed(t *testing.T) {
	if !releaseQuarantineExprContainsControlFlow(newFailClosedUnknownExpr()) {
		t.Fatal("an expression shape this walker cannot decompose must count" +
			" as control flow")
	}
}

func TestReleaseQuarantineControlFlowNestedUnknownNodeFailsClosed(t *testing.T) {
	// The default arm has to survive nesting: an unknown node buried in an
	// argument or a field initialiser must still reject.
	nested := []frontend.Expr{
		&frontend.CallExpr{
			Name: "helper",
			Args: []frontend.Expr{newFailClosedUnknownExpr()},
		},
		&frontend.StructLitExpr{
			Fields: []frontend.StructFieldInit{
				{Name: "field", Value: newFailClosedUnknownExpr()},
			},
		},
		&frontend.IndexExpr{
			Base:  failClosedBenignIdent(),
			Index: newFailClosedUnknownExpr(),
		},
		&frontend.FieldAccessExpr{Base: newFailClosedUnknownExpr()},
	}
	for index, expr := range nested {
		if !releaseQuarantineExprContainsControlFlow(expr) {
			t.Fatalf("nested unknown node %d must reject", index)
		}
	}
}

// TestReleaseQuarantineControlFlowLeavesStayProven guards the other direction:
// the leaves carry no nested expression and are proven free of control flow.
// If they ever started answering true, every function in the corpus would be
// quarantined and the predicate would stop discriminating at all.
func TestReleaseQuarantineControlFlowLeavesStayProven(t *testing.T) {
	leaves := map[string]frontend.Expr{
		"nil":          nil,
		"ident":        &frontend.IdentExpr{Name: "b"},
		"number":       &frontend.NumberExpr{},
		"string":       &frontend.StringLitExpr{Value: []byte("s")},
		"bool":         &frontend.BoolLitExpr{Value: true},
		"none":         &frontend.NoneLitExpr{},
		"some pattern": &frontend.SomePatternExpr{Name: "p"},
		"enum pattern": &frontend.EnumCasePatternExpr{CaseName: "C"},
		"benign call": &frontend.CallExpr{
			Name: "helper",
			Args: []frontend.Expr{&frontend.NumberExpr{}},
		},
		"benign struct literal": &frontend.StructLitExpr{
			Fields: []frontend.StructFieldInit{
				{Name: "field", Value: &frontend.NumberExpr{}},
			},
		},
		"benign index": &frontend.IndexExpr{
			Base:  &frontend.IdentExpr{Name: "b"},
			Index: &frontend.NumberExpr{},
		},
	}
	for name, expr := range leaves {
		if releaseQuarantineExprContainsControlFlow(expr) {
			t.Fatalf("%s carries no control flow and must stay proven", name)
		}
	}
}

func TestReleaseQuarantineMaterializeIndexExprWalksBothSides(t *testing.T) {
	if !failClosedMaterializes(t, &frontend.IndexExpr{
		Base:  failClosedMaterializingCall(),
		Index: &frontend.NumberExpr{},
	}) {
		t.Fatal("an allocation in the indexed base must be seen")
	}
	if !failClosedMaterializes(t, &frontend.IndexExpr{
		Base:  failClosedBenignIdent(),
		Index: failClosedMaterializingCall(),
	}) {
		t.Fatal("an allocation in the index must be seen")
	}
	if failClosedMaterializes(t, &frontend.IndexExpr{
		Base:  failClosedBenignIdent(),
		Index: &frontend.NumberExpr{},
	}) {
		t.Fatal("reading an element materialises nothing on its own")
	}
}

func TestReleaseQuarantineMaterializeFieldAccessWalksBase(t *testing.T) {
	if !failClosedMaterializes(t, &frontend.FieldAccessExpr{
		Base:  failClosedMaterializingCall(),
		Field: "data",
	}) {
		t.Fatal("an allocation in the field base must be seen")
	}
	if failClosedMaterializes(t, &frontend.FieldAccessExpr{
		Base:  failClosedBenignIdent(),
		Field: "data",
	}) {
		t.Fatal("reading a field materialises nothing on its own")
	}
}

// TestReleaseQuarantineMaterializeClosureIsWalked pins the narrowed closure
// answer. An unconditional reject here quarantines every function that merely
// defines a closure — including one capturing a single Int, which regressed
// the P22 first-class callable witness — so the body is walked instead. A
// closure with no body to inspect still rejects.
func TestReleaseQuarantineMaterializeClosureIsWalked(t *testing.T) {
	if !failClosedMaterializes(t, &frontend.ClosureExpr{Name: "cb"}) {
		t.Fatal("a closure with no decl cannot be ruled out and must reject")
	}
	allocating := &frontend.ClosureExpr{
		Name: "cb",
		Decl: &frontend.FuncDecl{
			Name: "cb",
			Body: []frontend.Stmt{
				&frontend.LetStmt{
					Name:  "buffer",
					Value: failClosedMaterializingCall(),
				},
			},
		},
	}
	if !failClosedMaterializes(t, allocating) {
		t.Fatal("an allocation inside a closure body must be seen")
	}
	unknownBody := &frontend.ClosureExpr{
		Name: "cb",
		Decl: &frontend.FuncDecl{
			Name: "cb",
			Body: []frontend.Stmt{newFailClosedUnknownStmt()},
		},
	}
	if !failClosedMaterializes(t, unknownBody) {
		t.Fatal("an undecomposable statement in a closure body must reject")
	}
	// The shape from the P22 fnptr witness: captures an Int, allocates
	// nothing. It must stay provably free of a release lifecycle.
	pure := &frontend.ClosureExpr{
		Name: "cb",
		Decl: &frontend.FuncDecl{
			Name: "cb",
			Body: []frontend.Stmt{
				&frontend.ReturnStmt{
					Value: &frontend.BinaryExpr{
						Left:  &frontend.IdentExpr{Name: "x"},
						Right: &frontend.IdentExpr{Name: "base"},
					},
				},
			},
		},
	}
	if failClosedMaterializes(t, pure) {
		t.Fatal("a closure that allocates nothing materialises no lifecycle")
	}
}

func TestReleaseQuarantineMaterializeUnknownNodeFailsClosed(t *testing.T) {
	if !failClosedMaterializes(t, newFailClosedUnknownExpr()) {
		t.Fatal("an expression shape this walker cannot decompose must reject")
	}
	nested := []frontend.Expr{
		&frontend.CallExpr{
			Name: "helper",
			Args: []frontend.Expr{newFailClosedUnknownExpr()},
		},
		&frontend.StructLitExpr{
			Fields: []frontend.StructFieldInit{
				{Name: "field", Value: newFailClosedUnknownExpr()},
			},
		},
		&frontend.MatchExpr{
			Cases: []frontend.MatchExprCase{
				{Value: newFailClosedUnknownExpr()},
			},
		},
		&frontend.CatchExpr{
			Cases: []frontend.CatchExprCase{
				{Value: newFailClosedUnknownExpr()},
			},
		},
	}
	for index, expr := range nested {
		if !failClosedMaterializes(t, expr) {
			t.Fatalf("nested unknown node %d must reject", index)
		}
	}
}

func TestReleaseQuarantineMaterializeLeavesStayProven(t *testing.T) {
	leaves := map[string]frontend.Expr{
		"nil":          nil,
		"ident":        &frontend.IdentExpr{Name: "b"},
		"number":       &frontend.NumberExpr{},
		"string":       &frontend.StringLitExpr{Value: []byte("s")},
		"bool":         &frontend.BoolLitExpr{Value: true},
		"none":         &frontend.NoneLitExpr{},
		"some pattern": &frontend.SomePatternExpr{Name: "p"},
		"enum pattern": &frontend.EnumCasePatternExpr{CaseName: "C"},
	}
	for name, expr := range leaves {
		if failClosedMaterializes(t, expr) {
			t.Fatalf("%s materialises nothing and must stay proven", name)
		}
	}
}

func TestReleaseQuarantineMaterializePrintStmtIsWalked(t *testing.T) {
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.PrintStmt{Value: failClosedMaterializingCall()},
	}) {
		t.Fatal("an allocation inside print must be seen")
	}
	if failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.PrintStmt{Value: failClosedBenignIdent()},
	}) {
		t.Fatal("printing a name materialises nothing")
	}
}

func TestReleaseQuarantineMaterializeExpectStmtIsWalked(t *testing.T) {
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.ExpectStmt{Cond: failClosedMaterializingCall()},
	}) {
		t.Fatal("an allocation inside an expect condition must be seen")
	}
}

func TestReleaseQuarantineMaterializeMatchStmtScrutineeIsWalked(t *testing.T) {
	// The scrutinee is evaluated before any arm runs, so walking only the arm
	// bodies would miss an allocation that has already happened.
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.MatchStmt{
			Value: failClosedMaterializingCall(),
			Cases: []frontend.MatchCase{{Default: true}},
		},
	}) {
		t.Fatal("an allocation in the match scrutinee must be seen")
	}
}

func TestReleaseQuarantineMaterializeMatchStmtGuardIsWalked(t *testing.T) {
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.MatchStmt{
			Value: failClosedBenignIdent(),
			Cases: []frontend.MatchCase{
				{Guard: failClosedMaterializingCall()},
			},
		},
	}) {
		t.Fatal("an allocation in a match guard must be seen")
	}
	if failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.MatchStmt{
			Value: failClosedBenignIdent(),
			Cases: []frontend.MatchCase{
				{
					Guard: &frontend.BoolLitExpr{Value: true},
					Body: []frontend.Stmt{
						&frontend.ReturnStmt{Value: &frontend.NumberExpr{}},
					},
				},
			},
		},
	}) {
		t.Fatal("a match over proven parts materialises nothing")
	}
}

func TestReleaseQuarantineMaterializeMatchStmtBodyStillWalked(t *testing.T) {
	// Guard against the scrutinee and guard walks displacing the arm bodies.
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.MatchStmt{
			Value: failClosedBenignIdent(),
			Cases: []frontend.MatchCase{
				{
					Body: []frontend.Stmt{
						&frontend.ReturnStmt{Value: failClosedMaterializingCall()},
					},
				},
			},
		},
	}) {
		t.Fatal("an allocation in a match arm body must still be seen")
	}
}

func TestReleaseQuarantineMaterializeUnknownStmtFailsClosed(t *testing.T) {
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		newFailClosedUnknownStmt(),
	}) {
		t.Fatal("a statement shape this walker cannot decompose must reject")
	}
	// Nested inside a body the walker does descend into.
	if !failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.WhileStmt{
			Cond: &frontend.BoolLitExpr{Value: true},
			Body: []frontend.Stmt{newFailClosedUnknownStmt()},
		},
	}) {
		t.Fatal("an unknown statement nested in a loop body must reject")
	}
}

// TestReleaseQuarantineMaterializeInertStmtsStayProven guards the leaves of
// the statement walker. break and continue carry no expression and no body, so
// they must not be swept up by the default arm.
func TestReleaseQuarantineMaterializeInertStmtsStayProven(t *testing.T) {
	if failClosedStmtsMaterialize(t, []frontend.Stmt{
		&frontend.BreakStmt{},
		&frontend.ContinueStmt{},
	}) {
		t.Fatal("break and continue materialise nothing")
	}
	if failClosedStmtsMaterialize(t, nil) {
		t.Fatal("an empty body materialises nothing")
	}
}

// releaseQuarantineStmtsContainControlFlow is the entry gate of the whole
// control-flow quarantine: answering false there skips every check below it.
// These pin the fail-closed answers it gained after the walker was found to
// return false for statement kinds it simply did not name.

func TestReleaseQuarantineContainsControlFlowUnknownStmtFailsClosed(t *testing.T) {
	if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{
		newFailClosedUnknownStmt(),
	}) {
		t.Fatal("a statement shape this walker cannot decompose must count as" +
			" control flow: a false answer here lifts the whole quarantine")
	}
	// The default arm has to survive the bodies the walker descends into.
	nested := map[string][]frontend.Stmt{
		"island": {&frontend.IslandStmt{Body: []frontend.Stmt{newFailClosedUnknownStmt()}}},
		"unsafe": {&frontend.UnsafeStmt{Body: []frontend.Stmt{newFailClosedUnknownStmt()}}},
		"defer":  {&frontend.DeferStmt{Body: []frontend.Stmt{newFailClosedUnknownStmt()}}},
	}
	for name, stmts := range nested {
		if !releaseQuarantineStmtsContainControlFlow(stmts) {
			t.Fatalf("an unknown statement in a %s body must reject", name)
		}
	}
}

// break and continue leave the enclosing body. They are legal only inside a
// loop, which the walker already answers true for, but it also descends into
// island, unsafe and defer bodies, where nothing else would catch them.
func TestReleaseQuarantineContainsControlFlowJumpsAreControlFlow(t *testing.T) {
	jumps := map[string]frontend.Stmt{
		"break":    &frontend.BreakStmt{},
		"continue": &frontend.ContinueStmt{},
	}
	for name, stmt := range jumps {
		if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
			t.Fatalf("%s must count as control flow", name)
		}
		if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{
			&frontend.UnsafeStmt{Body: []frontend.Stmt{stmt}},
		}) {
			t.Fatalf("%s nested in an unsafe body must count as control flow", name)
		}
	}
}

// An assignment holds three expressions, not one. The target is a path that can
// carry an arbitrary index expression, and a compound assignment keeps its
// original right-hand side in a second field.
func TestReleaseQuarantineAssignStmtJudgesEveryExpression(t *testing.T) {
	controlFlow := func() frontend.Expr {
		return &frontend.CatchExpr{
			Cases: []frontend.CatchExprCase{{Value: &frontend.NumberExpr{}}},
		}
	}
	benign := func() frontend.Expr { return &frontend.IdentExpr{Name: "b"} }
	cases := map[string]*frontend.AssignStmt{
		"target": {
			Target: &frontend.IndexExpr{Base: benign(), Index: controlFlow()},
			Value:  benign(),
		},
		"value": {Target: benign(), Value: controlFlow()},
		"compound value": {
			Target:        benign(),
			Value:         benign(),
			CompoundValue: controlFlow(),
		},
	}
	for name, stmt := range cases {
		if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
			t.Fatalf("control flow in the assignment %s must be seen", name)
		}
		if releaseQuarantineStmtIsStraightLineV1(stmt) {
			t.Fatalf("an assignment with control flow in its %s is not straight line", name)
		}
	}
	// The other direction: an assignment over proven parts must stay proven,
	// or every function that assigns anything would be quarantined.
	plain := &frontend.AssignStmt{
		Target: &frontend.IndexExpr{Base: benign(), Index: &frontend.NumberExpr{}},
		Value:  &frontend.NumberExpr{},
	}
	if releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{plain}) {
		t.Fatal("a plain element assignment carries no control flow")
	}
	if !releaseQuarantineStmtIsStraightLineV1(plain) {
		t.Fatal("a plain element assignment is straight line")
	}
}

// An expect condition is an expression like any other, and an expect that
// fails leaves the function, so control flow hidden in it must be seen.
func TestReleaseQuarantineContainsControlFlowExpectCondIsWalked(t *testing.T) {
	if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{
		&frontend.ExpectStmt{Cond: &frontend.MatchExpr{
			Cases: []frontend.MatchExprCase{{Value: &frontend.NumberExpr{}}},
		}},
	}) {
		t.Fatal("control flow in an expect condition must be seen")
	}
	if releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{
		&frontend.ExpectStmt{Cond: &frontend.BoolLitExpr{Value: true}},
	}) {
		t.Fatal("an expect over a literal carries no control flow")
	}
}
