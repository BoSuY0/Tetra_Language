package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// Each earlier slice taught one construct to the release proofs, and each one
// stopped at its own edge: a match was read, but not a match written inside a
// match; a catch was read, but not a catch inside an arm. The refusal was
// written into the predicate as a floor -- below the first arm the question
// changed from "does this come back" to "is there any control flow here at
// all", and the answer below that floor was always no.
//
// There is no such floor now. The question is asked at every depth, which is
// the only version of it that was ever true: an inner join sits inside one arm
// of the outer construct, and that arm ends at the outer join. These pin that
// the recursion is the gate applied again and not a waiver of it -- the
// shapes each level would refuse standing alone are still refused when they
// are buried.

// nestedInMatchArm and nestedInCatchArm bury an expression one level down, in
// the arm of a construct that is otherwise the simplest closed one available.
func nestedInMatchArm(value frontend.Expr) frontend.Expr {
	return matchExprOver(frontend.MatchExprCase{Default: true, Value: value})
}

func nestedInCatchArm(value frontend.Expr) frontend.Expr {
	return catchOver(frontend.CatchExprCase{Default: true, Value: value})
}

func closedCatchValue() frontend.Expr {
	return catchOver(catchDefaultArm(nil))
}

func TestNestedControlFlowRejoins(t *testing.T) {
	openMatch := matchExprOver(matchExprArm(&frontend.NumberExpr{}, nil))
	openCatch := catchOver(catchArm(&frontend.SomePatternExpr{}, nil))
	guardedFirstArm := matchExprOver(
		frontend.MatchExprCase{
			Pattern: &frontend.NumberExpr{},
			Guard:   closedMatchValue(),
			Value:   &frontend.NumberExpr{},
		},
		matchExprDefaultArm(nil),
	)

	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{
			// The shape the whole slice is about. Both joins are real blocks
			// and the inner one is inside an arm of the outer one, so control
			// that entered the outer match leaves it through the outer join
			// however deep it went first.
			name: "a closed match inside a match arm",
			expr: nestedInMatchArm(closedMatchValue()),
			want: true,
		},
		{
			// The two constructs do not have to be the same one. A catch
			// rejoins for its own reason -- its arms are exhaustive over the
			// callee's declared throws type -- and that reason does not stop
			// holding because a match arm is what encloses it.
			name: "an exhaustive catch inside a match arm",
			expr: nestedInMatchArm(closedCatchValue()),
			want: true,
		},
		{
			name: "a closed match inside a catch arm",
			expr: nestedInCatchArm(closedMatchValue()),
			want: true,
		},
		{
			name: "a catch inside a catch arm",
			expr: nestedInCatchArm(closedCatchValue()),
			want: true,
		},
		{
			name: "a short circuit inside a match arm",
			expr: nestedInMatchArm(
				shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q")),
			),
			want: true,
		},
		{
			// Nesting runs the other way too: the operand of a short circuit
			// is asked the same question as an arm value.
			name: "a closed match as a short-circuit operand",
			expr: shortCircuit(
				frontend.TokenPipePipe, boolIdent("p"), closedMatchValue(),
			),
			want: true,
		},
		{
			// A call argument is evaluated in this frame before the callee
			// runs, so control flow written there comes back here.
			name: "a closed match as a call argument",
			expr: &frontend.CallExpr{
				Name: "pick",
				Args: []frontend.Expr{closedMatchValue()},
			},
			want: true,
		},
		{
			// A guard runs before its arm is chosen, and it is asked the same
			// question for the same reason. The arm carrying the guard is not
			// the last one, so the match still closes.
			name: "a closed match in a match guard",
			expr: guardedFirstArm,
			want: true,
		},
		{
			// Depth is not a special case of anything: the third level is
			// asked exactly what the first was.
			name: "three levels of nesting",
			expr: nestedInMatchArm(nestedInCatchArm(closedMatchValue())),
			want: true,
		},
		{
			// The recursion is the gate applied again. An open match could
			// fall past its last test wherever it is written, and an arm is
			// not a place to put that path.
			name: "an open match inside an arm",
			expr: nestedInMatchArm(openMatch),
			want: false,
		},
		{
			name: "an open catch inside an arm",
			expr: nestedInMatchArm(openCatch),
			want: false,
		},
		{
			// A closure carries a whole function body nothing on this path
			// walks into, and burying it does not make it readable.
			name: "a closure inside an arm",
			expr: nestedInMatchArm(&frontend.ClosureExpr{}),
			want: false,
		},
		{
			name: "a closure inside a nested arm three levels down",
			expr: nestedInMatchArm(
				nestedInCatchArm(nestedInMatchArm(&frontend.ClosureExpr{})),
			),
			want: false,
		},
		{
			name: "a closure as a call argument",
			expr: &frontend.CallExpr{
				Name: "pick",
				Args: []frontend.Expr{&frontend.ClosureExpr{}},
			},
			want: false,
		},
		{
			// A bare call in an arm answers true here, and that is not this
			// predicate being careless. It decides whether control comes back,
			// and a callee that throws without a `try` or a `catch` over it is
			// not a program that compiles. Whether a call may sit between a
			// birth and a release is inertness, the separate walk pinned
			// below, which still says no.
			name: "a bare call inside an arm",
			expr: nestedInMatchArm(&frontend.CallExpr{Name: "other"}),
			want: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := releaseQuarantineExprControlFlowRejoinsV1(
				test.expr, nil, "app.main", nil,
			)
			if got != test.want {
				t.Fatalf("rejoins = %t, want %t", got, test.want)
			}
		})
	}
}

// The entry gate is untouched, as it was for every slice before this one. It
// still reports that a function containing any of these shapes has control
// flow, so the quarantine is entered and one of the carve-outs has to earn the
// way out. Widening the gate would skip that entirely.
func TestNestedControlFlowStaysControlFlowAtTheQuarantineGate(t *testing.T) {
	for _, test := range []struct {
		name string
		stmt frontend.Stmt
	}{
		{
			name: "a match inside a match arm",
			stmt: matchExprLet("n", nestedInMatchArm(closedMatchValue())),
		},
		{
			name: "a catch inside a match arm",
			stmt: matchExprLet("n", nestedInMatchArm(closedCatchValue())),
		},
		{
			name: "a match inside a catch arm",
			stmt: catchLet("n", nestedInCatchArm(closedMatchValue())),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !releaseQuarantineStmtsContainControlFlow(
				[]frontend.Stmt{test.stmt},
			) {
				t.Fatal("nested control flow is not reported as control flow")
			}
			if releaseQuarantineStmtIsStraightLineV1(test.stmt) {
				t.Fatal("nested control flow passed the straight-line walker")
			}
		})
	}
}

// Inertness was already asked at every depth, because it was never a question
// about shape: it asks whether anything written here could leave the frame
// before the release below runs. These rows exist to pin that the two walks
// stayed different after this slice made them look alike -- the same nested
// expression can rejoin and still not be inert.
func TestNestedControlFlowInertness(t *testing.T) {
	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{
			name: "a catch nested inside a match arm",
			expr: nestedInMatchArm(closedCatchValue()),
			want: true,
		},
		{
			name: "a match nested inside a catch arm",
			expr: nestedInCatchArm(closedMatchValue()),
			want: true,
		},
		{
			// The row that matters: this expression rejoins, and it is still
			// not inert. An uncovered call three levels down can throw, and
			// the unwind skips the release below just as it would at the top.
			name: "a bare call nested three levels down",
			expr: nestedInMatchArm(
				nestedInCatchArm(
					nestedInMatchArm(&frontend.CallExpr{Name: "other"}),
				),
			),
			want: false,
		},
		{
			// A catch nested in an arm covers its own callee and nothing else,
			// so a second call written in the inner catch's arm is uncovered.
			name: "a nested catch whose own arm calls",
			expr: nestedInMatchArm(
				nestedInCatchArm(&frontend.CallExpr{Name: "other"}),
			),
			want: false,
		},
		{
			// Reading through an element path produces a byte, not the owner,
			// and it produces it without leaving the frame.
			name: "an element read nested two levels down",
			expr: nestedInMatchArm(nestedInCatchArm(&frontend.IndexExpr{
				Base:  &frontend.IdentExpr{Name: "a"},
				Index: &frontend.NumberExpr{},
			})),
			want: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := blockLocalExprIsInertV1(test.expr)
			if got != test.want {
				t.Fatalf("blockLocalExprIsInertV1 = %t, want %t", got, test.want)
			}
		})
	}
}

// The two walks meeting: around a live owner a nested construct is judged by
// both, and the owner is closed only when both agree.
func TestBranchDiamondCloseOwnerAcrossNestedControlFlow(t *testing.T) {
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantProved bool
	}{
		{
			name: "a nested construct before the release",
			stmts: []frontend.Stmt{
				matchExprLet("n", nestedInMatchArm(closedCatchValue())),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// The owner is read, not handed anywhere, and what the arm
			// produces is a byte.
			name: "a nested arm reads through an element path",
			stmts: []frontend.Stmt{
				matchExprLet("n", nestedInMatchArm(
					nestedInCatchArm(&frontend.IndexExpr{
						Base:  &frontend.IdentExpr{Name: "a"},
						Index: &frontend.NumberExpr{},
					}),
				)),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Handing the bare name to a callee passes the owner on unchanged,
			// and depth does not launder that.
			name: "a nested arm passes the owner to a call",
			stmts: []frontend.Stmt{
				matchExprLet("n", nestedInMatchArm(&frontend.CallExpr{
					Name: "keep",
					Args: []frontend.Expr{&frontend.IdentExpr{Name: "a"}},
				})),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// An uncovered call in a nested arm unwinds past the release.
			name: "a nested arm calls while the owner is live",
			stmts: []frontend.Stmt{
				matchExprLet("n", nestedInMatchArm(
					nestedInCatchArm(&frontend.CallExpr{Name: "other"}),
				)),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// Past the release the owner may not be read at all, at any depth.
			name: "a nested arm reads the owner after the release",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				matchExprLet("n", nestedInMatchArm(
					nestedInCatchArm(&frontend.IndexExpr{
						Base:  &frontend.IdentExpr{Name: "a"},
						Index: &frontend.NumberExpr{},
					}),
				)),
			},
			wantProved: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, _, proved := branchDiamondClose(t, test.stmts)
			if proved != test.wantProved {
				t.Fatalf("proved = %t, want %t", proved, test.wantProved)
			}
			if proved && state != test.wantState {
				t.Errorf("state = %d, want %d", state, test.wantState)
			}
		})
	}
}
