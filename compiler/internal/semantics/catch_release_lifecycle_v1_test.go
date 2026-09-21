package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// A catch expression was the last construct behind an opaque PLIR boundary, so
// every release proof refused any function containing one. What it brings that
// no earlier slice did is a *call* the proofs may walk past: the callee's throw
// is handled here rather than unwinding past the release below.
//
// These pin both halves of that: what an exhaustive catch may do around a live
// owner, and what it may not.

func catchArm(pattern frontend.Expr, guard frontend.Expr) frontend.CatchExprCase {
	return frontend.CatchExprCase{
		Pattern: pattern,
		Guard:   guard,
		Value:   &frontend.NumberExpr{},
	}
}

func catchDefaultArm(guard frontend.Expr) frontend.CatchExprCase {
	return frontend.CatchExprCase{
		Default: true,
		Guard:   guard,
		Value:   &frontend.NumberExpr{},
	}
}

// catchOver puts a catch over a call with no arguments, which is the shape
// every rule below is about: the one call a release proof may walk past.
func catchOver(cases ...frontend.CatchExprCase) *frontend.CatchExpr {
	return &frontend.CatchExpr{
		Call:        &frontend.CallExpr{Name: "risky"},
		ErrorLocal:  "risky:error",
		ResultLocal: "risky:result",
		ErrorType:   "ReadError",
		Cases:       cases,
	}
}

func catchLet(name string, expr frontend.Expr) frontend.Stmt {
	return &frontend.LetStmt{Name: name, Value: expr}
}

// Closedness decides whether the builder draws a fall-through edge out of the
// last arm test. The checker already refuses an inexhaustive catch, so in a
// well-typed program every answer here is true; the open rows exist because the
// predicate also runs in the signature pass, where a type may not resolve and
// the honest answer is "assume it can fall through".
func TestCatchExpressionClosedness(t *testing.T) {
	for _, test := range []struct {
		name string
		expr *frontend.CatchExpr
		want bool
	}{
		{
			name: "an unguarded default closes it",
			expr: catchOver(
				catchArm(&frontend.NumberExpr{}, nil),
				catchDefaultArm(nil),
			),
			want: true,
		},
		{
			// A guard can fail at run time however well the pattern matched,
			// so a guarded default leaves the catch open.
			name: "a guarded default does not",
			expr: catchOver(
				catchArm(&frontend.NumberExpr{}, nil),
				catchDefaultArm(&frontend.BoolLitExpr{Value: true}),
			),
			want: false,
		},
		{
			name: "none and some together close an optional error",
			expr: catchOver(
				catchArm(&frontend.NoneLitExpr{}, nil),
				catchArm(&frontend.SomePatternExpr{}, nil),
			),
			want: true,
		},
		{
			name: "some alone does not",
			expr: catchOver(
				catchArm(&frontend.SomePatternExpr{}, nil),
			),
			want: false,
		},
		{
			// The last arm is the one the builder stops testing, so a guard
			// there is exactly the case that must keep the catch open.
			name: "a guarded last arm does not",
			expr: catchOver(
				catchArm(&frontend.NoneLitExpr{}, nil),
				catchArm(
					&frontend.SomePatternExpr{},
					&frontend.BoolLitExpr{Value: true},
				),
			),
			want: false,
		},
		{
			name: "no arms at all close nothing",
			expr: catchOver(),
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := CatchExpressionIsClosedV1(test.expr, nil, "app.main", nil)
			if got != test.want {
				t.Fatalf("CatchExpressionIsClosedV1 = %t, want %t", got, test.want)
			}
		})
	}
	// A nil expression is not a closed catch, and asking must not panic.
	if CatchExpressionIsClosedV1(nil, nil, "app.main", nil) {
		t.Fatal("a nil catch expression is reported as closed")
	}
}

// The statement gate is what the two release scans consult. It admits a catch
// written as the whole of a statement's expression and nothing wider, because
// a wider shape is one these slices never measured.
func TestExhaustiveCatchStatementGate(t *testing.T) {
	closed := catchOver(catchDefaultArm(nil))
	open := catchOver(catchArm(&frontend.SomePatternExpr{}, nil))
	argumentBranches := &frontend.CatchExpr{
		Call: &frontend.CallExpr{
			Name: "risky",
			Args: []frontend.Expr{matchExprOver(matchExprDefaultArm(nil))},
		},
		ErrorLocal: "risky:error",
		Cases:      []frontend.CatchExprCase{catchDefaultArm(nil)},
	}
	armBranches := catchOver(frontend.CatchExprCase{
		Default: true,
		Value:   matchExprOver(matchExprDefaultArm(nil)),
	})
	openInArm := catchOver(frontend.CatchExprCase{
		Default: true,
		Value:   open,
	})
	nestedCatch := catchOver(frontend.CatchExprCase{
		Default: true,
		Value:   catchOver(catchDefaultArm(nil)),
	})

	for _, test := range []struct {
		name string
		stmt frontend.Stmt
		want bool
	}{
		{
			name: "an exhaustive catch in a let",
			stmt: catchLet("n", closed),
			want: true,
		},
		{
			name: "an exhaustive catch in a return",
			stmt: &frontend.ReturnStmt{Value: closed},
			want: true,
		},
		{
			// An open catch could fall past its last test, and the scans have
			// no place to put that path.
			name: "an inexhaustive catch",
			stmt: catchLet("n", open),
			want: false,
		},
		{
			// The arguments are evaluated before the callee runs, so the catch
			// does not cover them -- but "covered" is about throwing, not
			// about branching. A closed match written as an argument computes
			// a value and falls into the call like any other argument, and
			// this predicate is the one that asks about control flow. Whether
			// something there may throw past a release is inertness, a
			// separate rule that still refuses a bare call.
			name: "a closed match in a call argument",
			stmt: catchLet("n", argumentBranches),
			want: true,
		},
		{
			// An arm value is asked the same question the catch was, so a
			// branch inside a branch is admitted exactly when the inner branch
			// is one the gate would admit standing alone.
			name: "a closed match inside an arm",
			stmt: catchLet("n", armBranches),
			want: true,
		},
		{
			// Including another catch: the inner one closes over its own call
			// and rejoins at its own join, inside one arm of the outer one.
			name: "a catch nested inside an arm",
			stmt: catchLet("n", nestedCatch),
			want: true,
		},
		{
			// The recursion is the gate applied again, not a waiver of it.
			name: "an open catch inside an arm",
			stmt: catchLet("n", openInArm),
			want: false,
		},
		{
			// A statement kind the straight-line walker refuses stays refused:
			// this gate widens expression shapes and nothing else.
			name: "a statement kind neither walker names",
			stmt: newFailClosedUnknownStmt(),
			want: false,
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

// The quarantine's entry gate must keep answering true for a catch. The
// carve-outs below it admit the provable shapes; widening the gate itself would
// let every function containing one past the whole quarantine.
func TestCatchExpressionStaysControlFlowAtTheQuarantineGate(t *testing.T) {
	stmt := catchLet("n", catchOver(catchDefaultArm(nil)))
	if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
		t.Fatal("a catch expression is not reported as control flow")
	}
	if releaseQuarantineStmtIsStraightLineV1(stmt) {
		t.Fatal("a catch expression passed the straight-line walker")
	}
}

// Inertness is the rule a catch changes. Every earlier slice refused a call
// between a birth and a release because a throwing callee unwinds past it; an
// exhaustive catch is the one place a call cannot. Everything around it is
// still judged as before.
func TestCatchExpressionInertness(t *testing.T) {
	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{
			name: "a catch over a call with literal arms",
			expr: catchOver(catchDefaultArm(nil)),
			want: true,
		},
		{
			// A bare call is the thing the catch exists to contain. Without
			// one wrapped around it, nothing has changed.
			name: "the same call written bare",
			expr: &frontend.CallExpr{Name: "risky"},
			want: false,
		},
		{
			// The arguments run before the callee, outside the catch.
			name: "a call argument that is itself a call",
			expr: &frontend.CatchExpr{
				Call: &frontend.CallExpr{
					Name: "risky",
					Args: []frontend.Expr{&frontend.CallExpr{Name: "other"}},
				},
				Cases: []frontend.CatchExprCase{catchDefaultArm(nil)},
			},
			want: false,
		},
		{
			// An arm value runs in this frame after the catch has handled the
			// error, so a throwing call there still unwinds past the release.
			name: "an arm value that calls",
			expr: catchOver(frontend.CatchExprCase{
				Default: true,
				Value:   &frontend.CallExpr{Name: "other"},
			}),
			want: false,
		},
		{
			name: "a guard that calls",
			expr: catchOver(frontend.CatchExprCase{
				Default: true,
				Guard:   &frontend.CallExpr{Name: "other"},
				Value:   &frontend.NumberExpr{},
			}),
			want: false,
		},
		{
			// An element read through the owner is the ordinary thing an arm
			// does, and it computes and falls through.
			name: "an arm reading an element",
			expr: catchOver(frontend.CatchExprCase{
				Default: true,
				Value: &frontend.IndexExpr{
					Base:  &frontend.IdentExpr{Name: "a"},
					Index: &frontend.NumberExpr{},
				},
			}),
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

// Around a live owner a catch is judged twice: it must not unwind past the
// release, and it must not hand the owner itself anywhere. Reading through an
// element path is the one thing it may do, because that produces something
// other than the owner.
func TestBranchDiamondCloseOwnerAcrossACatch(t *testing.T) {
	armReading := func(value frontend.Expr) *frontend.CatchExpr {
		return catchOver(frontend.CatchExprCase{Default: true, Value: value})
	}
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantProved bool
	}{
		{
			name: "a literal-armed catch before the release",
			stmts: []frontend.Stmt{
				catchLet("n", catchOver(catchDefaultArm(nil))),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// An element read produces a byte, not the buffer, so the owner is
			// still held on every path out of the catch.
			name: "an arm reads through an element path",
			stmts: []frontend.Stmt{
				catchLet("n", armReading(&frontend.IndexExpr{
					Base:  &frontend.IdentExpr{Name: "a"},
					Index: &frontend.NumberExpr{},
				})),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Handing the bare name to the covered call passes the owner on
			// unchanged, and the callee may hold it past the release below.
			name: "the covered call takes the owner",
			stmts: []frontend.Stmt{
				catchLet("n", &frontend.CatchExpr{
					Call: &frontend.CallExpr{
						Name: "risky",
						Args: []frontend.Expr{&frontend.IdentExpr{Name: "a"}},
					},
					Cases: []frontend.CatchExprCase{catchDefaultArm(nil)},
				}),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// A call in an arm can throw, and an unwind out of the arm skips
			// the release below it.
			name: "an arm calls while the owner is live",
			stmts: []frontend.Stmt{
				catchLet("n", armReading(&frontend.CallExpr{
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
				catchLet("n", armReading(&frontend.IndexExpr{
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
