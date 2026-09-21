package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// A for-range loop is now a shape the release scans walk rather than one they
// refuse outright. The question it raises is the same one a while loop raises:
// its body runs an unknown number of times, so a release inside it happens once
// per iteration and not once per path. These pin both halves -- what the loop
// may do around an owner, and what it may not.

func forRangeNumeric(body []frontend.Stmt) frontend.Stmt {
	return &frontend.ForRangeStmt{
		Name:       "i",
		IndexLocal: "i",
		Start:      &frontend.NumberExpr{},
		End:        &frontend.NumberExpr{},
		Body:       body,
	}
}

func forRangeOver(iterable string, body []frontend.Stmt) frontend.Stmt {
	return &frontend.ForRangeStmt{
		Name:          "x",
		IndexLocal:    "x:index",
		IterableLocal: "x:iterable",
		Iterable:      &frontend.IdentExpr{Name: iterable},
		Body:          body,
	}
}

func TestBranchDiamondCloseOwnerAcrossARangeLoop(t *testing.T) {
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantLeft   bool
		wantProved bool
	}{
		{
			// A loop that leaves the owner alone is inert for it, exactly as a
			// run of inert statements is.
			name: "an untouching numeric range before the release",
			stmts: []frontend.Stmt{
				forRangeNumeric([]frontend.Stmt{branchDiamondInert()}),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			name: "an untouching collection range before the release",
			stmts: []frontend.Stmt{
				forRangeOver("xs", []frontend.Stmt{branchDiamondInert()}),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// The shape that releases once per iteration. Accepting it would
			// emit a second release on the second trip round the backedge.
			name: "released inside a numeric range",
			stmts: []frontend.Stmt{
				forRangeNumeric([]frontend.Stmt{branchDiamondDrop("a")}),
			},
			wantProved: false,
		},
		{
			name: "released inside a collection range",
			stmts: []frontend.Stmt{
				forRangeOver("xs", []frontend.Stmt{branchDiamondDrop("a")}),
			},
			wantProved: false,
		},
		{
			// This row used to read "iterating the owner reads it once per
			// loop rather than once per path, which this scan has no place to
			// record", and it was refused. The premise was about the bounds,
			// where it is still true; a bare-name iterable is a read that
			// borrows for the length of the loop and hands the buffer to
			// nobody, so there is nothing to record. See
			// iterated_owner_release_lifecycle_v1_test.go for the widening and
			// the shapes around it that stayed refused.
			name: "the owner is the iterable",
			stmts: []frontend.Stmt{
				forRangeOver("a", []frontend.Stmt{branchDiamondInert()}),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Only the bare name. The owner reached through anything else is
			// refused exactly as it was, which is why the row above is a
			// widening and not a hole.
			name: "an element of the owner is the iterable",
			stmts: []frontend.Stmt{
				&frontend.ForRangeStmt{
					Name:          "x",
					IndexLocal:    "x:index",
					IterableLocal: "x:iterable",
					Iterable: &frontend.IndexExpr{
						Base:  &frontend.IdentExpr{Name: "a"},
						Index: &frontend.NumberExpr{},
					},
					Body: []frontend.Stmt{branchDiamondInert()},
				},
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// And the body is still walked, so the release that runs once per
			// element is refused whatever is being iterated.
			name: "the owner is the iterable and is released inside",
			stmts: []frontend.Stmt{
				forRangeOver("a", []frontend.Stmt{branchDiamondDrop("a")}),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// The bounds are evaluated before the body, so a bound naming the
			// owner is a read of it just as the iterable is.
			name: "the owner is the upper bound",
			stmts: []frontend.Stmt{
				&frontend.ForRangeStmt{
					Name:       "i",
					IndexLocal: "i",
					Start:      &frontend.NumberExpr{},
					End: &frontend.FieldAccessExpr{
						Base:  &frontend.IdentExpr{Name: "a"},
						Field: "len",
					},
					Body: []frontend.Stmt{branchDiamondInert()},
				},
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// Past the release the owner may not be read, and a loop body is
			// not an exception to that.
			name: "the owner is read inside a range after the release",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				forRangeNumeric([]frontend.Stmt{
					&frontend.LetStmt{
						Name: "k",
						Value: &frontend.CallExpr{
							Name: "touch",
							Args: []frontend.Expr{&frontend.IdentExpr{Name: "a"}},
						},
					},
				}),
			},
			wantProved: false,
		},
		{
			// A statement shape the walkers do not name keeps the owner
			// unproved wherever it sits, the loop body included.
			name: "an unclassified statement inside the range",
			stmts: []frontend.Stmt{
				forRangeNumeric([]frontend.Stmt{newFailClosedUnknownStmt()}),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state, left, proved := branchDiamondClose(t, test.stmts)
			if proved != test.wantProved {
				t.Fatalf("proved = %t, want %t", proved, test.wantProved)
			}
			if !proved {
				return
			}
			if state != test.wantState {
				t.Errorf("state = %d, want %d", state, test.wantState)
			}
			if left != test.wantLeft {
				t.Errorf("left the run = %t, want %t", left, test.wantLeft)
			}
		})
	}
}

// The quarantine's entry gate must keep answering true for a range loop. The
// carve-outs below it are what admit the provable shapes; widening the gate
// itself would let every for-range function past the whole quarantine.
func TestRangeLoopStaysControlFlowAtTheQuarantineGate(t *testing.T) {
	for _, stmt := range []frontend.Stmt{
		forRangeNumeric(nil),
		forRangeOver("xs", nil),
	} {
		if !releaseQuarantineStmtsContainControlFlow([]frontend.Stmt{stmt}) {
			t.Fatalf("%T is not reported as control flow", stmt)
		}
	}
}

// A range loop adds control flow of its own, so the straight-line walker must
// refuse it. Both release scans name it before reaching that walker; if one
// ever stops, the walker is the backstop that keeps the shape out.
func TestRangeLoopIsNotStraightLine(t *testing.T) {
	for _, stmt := range []frontend.Stmt{
		forRangeNumeric(nil),
		forRangeOver("xs", nil),
	} {
		if releaseQuarantineStmtIsStraightLineV1(stmt) {
			t.Fatalf("%T is accepted as a straight-line statement", stmt)
		}
	}
}
