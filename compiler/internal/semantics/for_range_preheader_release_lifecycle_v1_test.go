package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// A range loop evaluates its bounds and its iterable once, before the body.
// Both release scans refused control flow written in any of the three, on the
// reasoning that a branch there "would put a block boundary where this scan
// assumes none". The boundary is real; the conclusion was not. walkForRange
// Stmt reads its preheader from `b.current` *after* walking those three, so a
// branch that rejoins simply moves the preheader to its own join, and the
// header still has one entry from outside the loop.
//
// These pin the widened question and, as carefully, what it still refuses: the
// bounds and the iterable may branch, they may not hide a closure, and they may
// not name the owner.

// forRangeBounded builds a numeric range whose upper bound is an arbitrary
// expression, which is the only place in this construct where a short circuit
// can be written at all -- a bound is an Int, so the operator has to sit inside
// a call argument.
func forRangeBounded(end frontend.Expr, body []frontend.Stmt) *frontend.ForRangeStmt {
	return &frontend.ForRangeStmt{
		Name:       "i",
		IndexLocal: "i",
		Start:      &frontend.NumberExpr{},
		End:        end,
		Body:       body,
	}
}

func forRangeIterating(iterable frontend.Expr, body []frontend.Stmt) *frontend.ForRangeStmt {
	return &frontend.ForRangeStmt{
		Name:          "x",
		IndexLocal:    "x:index",
		IterableLocal: "x:iterable",
		Iterable:      iterable,
		Body:          body,
	}
}

// callOver is the wrapper every writable shape needs: control flow reaches a
// bound or an iterable only as an argument to something.
func callOver(args ...frontend.Expr) frontend.Expr {
	return &frontend.CallExpr{Name: "pick", Args: args}
}

func forRangeScans(t *testing.T, stmts []frontend.Stmt) (bool, bool) {
	t.Helper()
	blockLocal := &blockLocalReleaseScanV1{declared: map[string]bool{}}
	branchDiamond := &branchDiamondReleaseScanV1{declared: map[string]bool{}}
	return blockLocal.run(stmts), branchDiamond.run(stmts)
}

// Both scans ask the same question of the same three expressions, so one table
// drives both. A row where they disagreed would be a bug in one of them.
func TestRangeLoopBoundsAndIterableControlFlow(t *testing.T) {
	shortCircuitArg := shortCircuit(
		frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q"),
	)
	for _, test := range []struct {
		name string
		stmt frontend.Stmt
		want bool
	}{
		{
			// The shape the slice unlocks. The call is the only way to write
			// a Bool operator where an Int is wanted, and the branch it makes
			// comes back before the loop is entered.
			name: "a short circuit in a call in the upper bound",
			stmt: forRangeBounded(
				callOver(shortCircuitArg),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: true,
		},
		{
			name: "a short circuit in a call in the lower bound",
			stmt: &frontend.ForRangeStmt{
				Name:       "i",
				IndexLocal: "i",
				Start:      callOver(shortCircuitArg),
				End:        &frontend.NumberExpr{},
				Body:       []frontend.Stmt{branchDiamondInert()},
			},
			want: true,
		},
		{
			name: "a short circuit in a call in the iterable",
			stmt: forRangeIterating(
				callOver(shortCircuitArg, &frontend.IdentExpr{Name: "xs"}),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: true,
		},
		{
			// A closed match reaches a bound only through a call argument
			// too, and it is admitted for the reason every other construct is.
			name: "a closed match in a call in the upper bound",
			stmt: forRangeBounded(
				callOver(closedMatchValue()),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: true,
		},
		{
			// A plain call with no control flow in it was always admitted, and
			// this row is here so the table shows the widening did not create
			// that.
			name: "a plain call in the upper bound",
			stmt: forRangeBounded(
				callOver(),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: true,
		},
		{
			// A closure carries a whole function body nothing here walks
			// into, which is the case the strict test was really protecting.
			name: "a closure in a call in the upper bound",
			stmt: forRangeBounded(
				callOver(&frontend.ClosureExpr{}),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: false,
		},
		{
			name: "a closure in a call in the iterable",
			stmt: forRangeIterating(
				callOver(&frontend.ClosureExpr{}),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: false,
		},
		{
			// An open match could fall past its last test, wherever it is
			// written. The recursion is the gate applied again here too.
			name: "an open match in a call in the upper bound",
			stmt: forRangeBounded(
				callOver(matchExprOver(matchExprArm(&frontend.NumberExpr{}, nil))),
				[]frontend.Stmt{branchDiamondInert()},
			),
			want: false,
		},
		{
			// The body is judged as it always was: a statement kind neither
			// walker names keeps the loop out whatever the bounds say.
			name: "an unclassified statement in the body",
			stmt: forRangeBounded(
				callOver(shortCircuitArg),
				[]frontend.Stmt{newFailClosedUnknownStmt()},
			),
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			blockLocal, branchDiamond := forRangeScans(
				t, []frontend.Stmt{test.stmt},
			)
			if blockLocal != test.want {
				t.Errorf("block-local run = %t, want %t", blockLocal, test.want)
			}
			if branchDiamond != test.want {
				t.Errorf("branch-diamond run = %t, want %t", branchDiamond, test.want)
			}
		})
	}
}

// The third site is the branch scan's owner walk, which asks the same question
// and then one more: the bounds and the iterable may branch, but they may not
// name the owner. A bound that reads it is read once per loop rather than once
// per path, and this scan has nowhere to record that.
func TestBranchDiamondCloseOwnerAcrossARangeLoopPreheader(t *testing.T) {
	shortCircuitArg := shortCircuit(
		frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q"),
	)
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantProved bool
	}{
		{
			name: "a short circuit in the upper bound, owner untouched",
			stmts: []frontend.Stmt{
				forRangeBounded(
					callOver(shortCircuitArg),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			name: "a closed match in the iterable, owner untouched",
			stmts: []frontend.Stmt{
				forRangeIterating(
					callOver(closedMatchValue(), &frontend.IdentExpr{Name: "xs"}),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Branching is allowed; naming the owner inside the branch is not,
			// and the mention rule is checked on the whole expression rather
			// than on whichever operand happens to run.
			name: "the owner read inside a short circuit in the bound",
			stmts: []frontend.Stmt{
				forRangeBounded(
					callOver(shortCircuit(
						frontend.TokenAmpAmp,
						boolIdent("p"),
						&frontend.IndexExpr{
							Base:  &frontend.IdentExpr{Name: "a"},
							Index: &frontend.NumberExpr{},
						},
					)),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			name: "the owner is the iterable behind a branching argument",
			stmts: []frontend.Stmt{
				forRangeIterating(
					callOver(shortCircuitArg, &frontend.IdentExpr{Name: "a"}),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			name: "a closure in the bound with the owner live",
			stmts: []frontend.Stmt{
				forRangeBounded(
					callOver(&frontend.ClosureExpr{}),
					[]frontend.Stmt{branchDiamondInert()},
				),
				branchDiamondDrop("a"),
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

// The entry gate is untouched, as in every slice since the fourth.
func TestRangeLoopWithABranchingBoundStaysControlFlowAtTheQuarantineGate(t *testing.T) {
	stmt := forRangeBounded(
		callOver(shortCircuit(frontend.TokenAmpAmp, boolIdent("p"), boolIdent("q"))),
		[]frontend.Stmt{branchDiamondInert()},
	)
	if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
		t.Fatal("a range loop is not reported as control flow")
	}
	if releaseQuarantineStmtIsStraightLineV1(stmt) {
		t.Fatal("a range loop passed the straight-line walker")
	}
}
