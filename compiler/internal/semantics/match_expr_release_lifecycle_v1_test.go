package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// A match expression is a branch that produces a value. Until its CFG was
// materialized it stood behind one opaque boundary, so every release proof
// refused any function containing one. The carve-outs read it now, and these
// pin both halves: what a closed match expression may do around an owner, and
// what it may not.

// matchExprArm builds one arm with a literal value.
func matchExprArm(pattern frontend.Expr, guard frontend.Expr) frontend.MatchExprCase {
	return frontend.MatchExprCase{
		Pattern: pattern,
		Guard:   guard,
		Value:   &frontend.NumberExpr{},
	}
}

func matchExprDefaultArm(guard frontend.Expr) frontend.MatchExprCase {
	return frontend.MatchExprCase{
		Default: true,
		Guard:   guard,
		Value:   &frontend.NumberExpr{},
	}
}

func matchExprOver(cases ...frontend.MatchExprCase) *frontend.MatchExpr {
	return &frontend.MatchExpr{
		Value:          &frontend.IdentExpr{Name: "tag"},
		ScrutineeLocal: "tag:scrutinee",
		ResultLocal:    "tag:result",
		Cases:          cases,
	}
}

func matchExprLet(name string, expr frontend.Expr) frontend.Stmt {
	return &frontend.LetStmt{Name: name, Value: expr}
}

// Closedness is what decides whether the builder draws a fall-through edge out
// of the last test. The checker already refuses an inexhaustive match
// expression, so in a well-typed program every answer here is true; the open
// rows exist because this predicate also runs in the signature pass, where a
// type may not resolve and the honest answer is "assume it can fall through".
func TestMatchExpressionClosedness(t *testing.T) {
	for _, test := range []struct {
		name string
		expr *frontend.MatchExpr
		want bool
	}{
		{
			name: "an unguarded default closes it",
			expr: matchExprOver(
				matchExprArm(&frontend.NumberExpr{}, nil),
				matchExprDefaultArm(nil),
			),
			want: true,
		},
		{
			// A guard can fail at run time however well the pattern matched,
			// so a guarded default leaves the match open.
			name: "a guarded default does not",
			expr: matchExprOver(
				matchExprArm(&frontend.NumberExpr{}, nil),
				matchExprDefaultArm(&frontend.BoolLitExpr{Value: true}),
			),
			want: false,
		},
		{
			name: "none and some together close an optional",
			expr: matchExprOver(
				matchExprArm(&frontend.NoneLitExpr{}, nil),
				matchExprArm(&frontend.SomePatternExpr{}, nil),
			),
			want: true,
		},
		{
			name: "some alone does not",
			expr: matchExprOver(
				matchExprArm(&frontend.SomePatternExpr{}, nil),
			),
			want: false,
		},
		{
			name: "a guarded some does not",
			expr: matchExprOver(
				matchExprArm(&frontend.NoneLitExpr{}, nil),
				matchExprArm(&frontend.SomePatternExpr{}, &frontend.BoolLitExpr{Value: true}),
			),
			want: false,
		},
		{
			name: "no arms at all close nothing",
			expr: matchExprOver(),
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := MatchExpressionIsClosedV1(test.expr, nil, "app.main", nil)
			if got != test.want {
				t.Fatalf("MatchExpressionIsClosedV1 = %t, want %t", got, test.want)
			}
		})
	}
	// A nil expression is not a closed match, and asking must not panic.
	if MatchExpressionIsClosedV1(nil, nil, "app.main", nil) {
		t.Fatal("a nil match expression is reported as closed")
	}
}

// The statement form is the gate the two release scans consult. It must admit
// exactly one thing beyond the straight-line walker -- a closed match
// expression written as the whole of a statement's expression -- and nothing
// else.
func TestClosedMatchStatementGate(t *testing.T) {
	closed := matchExprOver(
		matchExprArm(&frontend.NumberExpr{}, nil),
		matchExprDefaultArm(nil),
	)
	open := matchExprOver(matchExprArm(&frontend.NumberExpr{}, nil))
	nestedArm := matchExprOver(
		frontend.MatchExprCase{Default: true, Value: matchExprOver(
			matchExprDefaultArm(nil),
		)},
	)
	nestedOpenArm := matchExprOver(
		frontend.MatchExprCase{Default: true, Value: open},
	)
	nestedScrutinee := &frontend.MatchExpr{
		Value: matchExprOver(matchExprDefaultArm(nil)),
		Cases: []frontend.MatchExprCase{matchExprDefaultArm(nil)},
	}

	for _, test := range []struct {
		name string
		stmt frontend.Stmt
		want bool
	}{
		{
			name: "a closed match expression in a let",
			stmt: matchExprLet("n", closed),
			want: true,
		},
		{
			name: "a closed match expression in a return",
			stmt: &frontend.ReturnStmt{Value: closed},
			want: true,
		},
		{
			// Nothing beyond the one shape: an open match could fall past its
			// last test, and the scans have no place to put that path.
			name: "an open match expression",
			stmt: matchExprLet("n", open),
			want: false,
		},
		{
			// A match nested inside an arm is control flow inside control
			// flow, and it is the shape this slice measured. The predicate
			// asks an arm value the same question it was asked rather than
			// the gate's, so a closed match inside a closed match rejoins for
			// exactly the reason the outer one does: every path through the
			// inner arms ends at the inner join, which is inside one arm of
			// the outer construct, which ends at the outer join.
			name: "a closed match nested inside an arm",
			stmt: matchExprLet("n", nestedArm),
			want: true,
		},
		{
			// The recursion is the gate applied again, not a waiver of it. An
			// open match could fall past its last test wherever it is written,
			// and nesting it inside an arm does not give that path a home.
			name: "an open match nested inside an arm",
			stmt: matchExprLet("n", nestedOpenArm),
			want: false,
		},
		{
			// The scrutinee is asked too, and for a plainer reason: it runs
			// before any arm, in the block the match started in.
			name: "a closed match as the scrutinee",
			stmt: matchExprLet("n", nestedScrutinee),
			want: true,
		},
		{
			// A statement kind the straight-line walker refuses stays refused:
			// this gate widens one expression shape and nothing else.
			name: "a statement kind neither walker names",
			stmt: newFailClosedUnknownStmt(),
			want: false,
		},
		{
			// An ordinary straight-line statement passes, because the gate
			// falls back to the strict test when no match is present.
			name: "a plain inert statement",
			stmt: branchDiamondInert(),
			want: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := releaseQuarantineStmtControlFlowRejoinsV1(
				test.stmt,
				nil,
				"app.main",
				nil,
			)
			if got != test.want {
				t.Fatalf("gate = %t, want %t", got, test.want)
			}
		})
	}
}

// The quarantine's entry gate must keep answering true for a match expression.
// The carve-outs below it are what admit the provable shapes; widening the gate
// itself would let every function containing one past the whole quarantine.
func TestMatchExpressionStaysControlFlowAtTheQuarantineGate(t *testing.T) {
	stmt := matchExprLet("n", matchExprOver(matchExprDefaultArm(nil)))
	if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
		t.Fatal("a match expression is not reported as control flow")
	}
	if releaseQuarantineStmtIsStraightLineV1(stmt) {
		t.Fatal("a match expression passed the straight-line walker")
	}
}

// Around a live owner a match expression is judged twice: it must not unwind
// past the release, and it must not hand the owner itself anywhere. Reading
// through an element path is the one thing it may do, because that produces
// something other than the owner.
func TestBranchDiamondCloseOwnerAcrossAMatchExpression(t *testing.T) {
	armReading := func(value frontend.Expr) *frontend.MatchExpr {
		return matchExprOver(
			frontend.MatchExprCase{Default: true, Value: value},
		)
	}
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantProved bool
	}{
		{
			name: "a literal-armed match before the release",
			stmts: []frontend.Stmt{
				matchExprLet("n", matchExprOver(matchExprDefaultArm(nil))),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// An element read produces a byte, not the buffer, so the owner is
			// still held on every path out of the match.
			name: "an arm reads through an element path",
			stmts: []frontend.Stmt{
				matchExprLet("n", armReading(&frontend.IndexExpr{
					Base:  &frontend.IdentExpr{Name: "a"},
					Index: &frontend.NumberExpr{},
				})),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Handing the bare name to a call passes the owner on unchanged,
			// and the callee may hold it past the release below.
			name: "an arm hands the owner to a call",
			stmts: []frontend.Stmt{
				matchExprLet("n", armReading(&frontend.CallExpr{
					Name: "head",
					Args: []frontend.Expr{&frontend.IdentExpr{Name: "a"}},
				})),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// A call in an arm can throw, and an unwind out of the match skips
			// the release below it.
			name: "an arm calls while the owner is live",
			stmts: []frontend.Stmt{
				matchExprLet("n", armReading(&frontend.CallExpr{
					Name: "pick",
					Args: []frontend.Expr{&frontend.NumberExpr{}},
				})),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// Past the release the owner may not be read at all, and an arm is
			// no exception.
			name: "an arm reads the owner after the release",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				matchExprLet("n", armReading(&frontend.IndexExpr{
					Base:  &frontend.IdentExpr{Name: "a"},
					Index: &frontend.NumberExpr{},
				})),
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
