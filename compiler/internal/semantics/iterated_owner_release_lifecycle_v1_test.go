package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// `var a: []u8 = core.make_u8(n)` ... `for v in a:` ... `drop(a)` is the reason
// a program allocates a buffer at all, and it was refused. The branch-diamond
// scan walked a range loop with a blanket rule -- none of the three expressions
// evaluated before the body may mention the owner -- which is right for the two
// bounds and wrong for the iterable written as a bare name.
//
// Iterating is a read. classifyLocal admits only []u8, []u16, []i32 and []bool
// as owners, so the loop variable is a scalar copy of one element and cannot
// carry the buffer anywhere; walkForRangeStmt builds the iterable as an
// immutable non-escaping view that dies at the end of the loop; and the body is
// still walked by loopBodyLeavesOwnerV1. These pin that one widening and the
// four refusals standing around it.

// iteratedOwnerLoop is `for v in <iterable>:` over the given body.
func iteratedOwnerLoop(iterable frontend.Expr, body []frontend.Stmt) frontend.Stmt {
	return &frontend.ForRangeStmt{
		Name:          "v",
		IndexLocal:    "v:index",
		IterableLocal: "v:iterable",
		Iterable:      iterable,
		Body:          body,
	}
}

// iteratedOwnerCloseFrom drives closeOwnerV1 from a chosen liveness, which is
// the only way to reach the closed-owner rows: a program that iterates an owner
// after dropping it is refused by the ownership checker long before any release
// proof is consulted, so the guard is exercised here or nowhere.
func iteratedOwnerCloseFrom(
	t *testing.T,
	stmts []frontend.Stmt,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	t.Helper()
	scan := &branchDiamondReleaseScanV1{declared: map[string]bool{}}
	return scan.closeOwnerV1(stmts, "a", state)
}

func TestBranchDiamondCloseOwnerIteratesALiveOwner(t *testing.T) {
	for _, test := range []struct {
		name       string
		state      ownerLivenessV1
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantProved bool
	}{
		{
			// The shape the slice unlocks.
			name:  "the owner iterated by bare name, then released",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Iterating something else was always fine, and this row is here
			// so the table shows the widening did not create it.
			name:  "another collection iterated with the owner live",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "xs"},
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Two loops over the same owner are two reads, and reads do not
			// interfere with each other.
			name:  "the owner iterated twice, then released",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{branchDiamondInert()},
				),
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// A loop over the owner nested in a loop over the owner is still
			// only reads, and the inner one is reached through the body walk.
			name:  "the owner iterated inside a loop over itself",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{
						iteratedOwnerLoop(
							&frontend.IdentExpr{Name: "a"},
							[]frontend.Stmt{branchDiamondInert()},
						),
					},
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// The body is still walked. A release inside it runs once per
			// element, and the one after the loop would then be the second.
			name:  "the owner released inside the loop over it",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{branchDiamondDrop("a")},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// A bare name is the whole rule. A call taking the owner hands it
			// to a callee that may hold it past the release.
			name:  "the owner passed to a call that produces the iterable",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					callOver(&frontend.IdentExpr{Name: "a"}),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// Nor is an element of the owner a bare name, whatever it would
			// mean to iterate one.
			name:  "an element of the owner as the iterable",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IndexExpr{
						Base:  &frontend.IdentExpr{Name: "a"},
						Index: &frontend.NumberExpr{},
					},
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// The bounds keep the blanket refusal: a bound naming the owner is
			// read once per loop rather than once per path.
			name:  "the owner named in an upper bound",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				forRangeBounded(
					callOver(&frontend.IdentExpr{Name: "a"}),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			name:  "the owner named in a lower bound",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				&frontend.ForRangeStmt{
					Name:       "i",
					IndexLocal: "i",
					Start:      callOver(&frontend.IdentExpr{Name: "a"}),
					End:        &frontend.NumberExpr{},
					Body:       []frontend.Stmt{branchDiamondInert()},
				},
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// Past the release the owner may not be read at all, and
			// iterating it is the plainest read there is.
			name:  "the owner iterated after its release",
			state: ownerClosedV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{branchDiamondInert()},
				),
			},
			wantProved: false,
		},
		{
			// Iterating something else after the release stays admitted, so
			// the row above is about the owner and not about loops.
			name:  "another collection iterated after the release",
			state: ownerClosedV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "xs"},
					[]frontend.Stmt{branchDiamondInert()},
				),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// A closure in the body can outlive the loop, so the body walk
			// refuses it whatever the iterable is.
			name:  "a closure in the body of a loop over the owner",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{&frontend.AssignStmt{
						Target: &frontend.IdentExpr{Name: "f"},
						Value:  &frontend.ClosureExpr{},
					}},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// A return inside the body leaves the function with the owner
			// still held, which is the leak this proof exists to refuse.
			name:  "a return in the body of a loop over the owner",
			state: ownerLiveV1,
			stmts: []frontend.Stmt{
				iteratedOwnerLoop(
					&frontend.IdentExpr{Name: "a"},
					[]frontend.Stmt{branchDiamondReturn()},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, _, proved := iteratedOwnerCloseFrom(t, test.stmts, test.state)
			if proved != test.wantProved {
				t.Fatalf("proved = %t, want %t", proved, test.wantProved)
			}
			if proved && state != test.wantState {
				t.Errorf("state = %d, want %d", state, test.wantState)
			}
		})
	}
}

// The widening is exactly one predicate wide, so it is worth one table of its
// own: anything wrapped around the name is not the name.
func TestLoopLocalExprIsBareName(t *testing.T) {
	for _, test := range []struct {
		name string
		expr frontend.Expr
		want bool
	}{
		{
			name: "the owner",
			expr: &frontend.IdentExpr{Name: "a"},
			want: true,
		},
		{
			name: "a different identifier",
			expr: &frontend.IdentExpr{Name: "xs"},
		},
		{
			name: "an element of the owner",
			expr: &frontend.IndexExpr{
				Base:  &frontend.IdentExpr{Name: "a"},
				Index: &frontend.NumberExpr{},
			},
		},
		{
			name: "a call taking the owner",
			expr: callOver(&frontend.IdentExpr{Name: "a"}),
		},
		{
			name: "a field of the owner",
			expr: &frontend.FieldAccessExpr{
				Base:  &frontend.IdentExpr{Name: "a"},
				Field: "len",
			},
		},
		{
			name: "nothing at all",
			expr: nil,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := loopLocalExprIsBareNameV1(test.expr, "a"); got != test.want {
				t.Fatalf("loopLocalExprIsBareNameV1 = %t, want %t", got, test.want)
			}
		})
	}
}

// The entry gate is untouched, as in every slice since the fourth.
func TestALoopOverTheOwnerStaysControlFlowAtTheQuarantineGate(t *testing.T) {
	stmt := iteratedOwnerLoop(
		&frontend.IdentExpr{Name: "a"},
		[]frontend.Stmt{branchDiamondInert()},
	)
	if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
		t.Fatal("a loop over the owner is not reported as control flow")
	}
	if releaseQuarantineStmtIsStraightLineV1(stmt) {
		t.Fatal("a loop over the owner passed the straight-line walker")
	}
}
