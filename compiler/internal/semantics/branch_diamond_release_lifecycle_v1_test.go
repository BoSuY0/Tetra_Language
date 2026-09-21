package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// The branch scan's answer to "is this owner closed on every path" is the one
// thing standing between a program that releases twice and a compiler that
// emits the second release. The end-to-end tests exercise it through the whole
// pipeline; these pin the walk itself, where a shape can be stated exactly.

func branchDiamondDrop(name string) frontend.Stmt {
	return &frontend.DropStmt{Value: &frontend.IdentExpr{Name: name}}
}

func branchDiamondIf(then []frontend.Stmt, els []frontend.Stmt) frontend.Stmt {
	return &frontend.IfStmt{
		Cond: &frontend.BoolLitExpr{Value: true},
		Then: then,
		Else: els,
	}
}

func branchDiamondReturn() frontend.Stmt {
	return &frontend.ReturnStmt{Value: &frontend.NumberExpr{}}
}

// branchDiamondInert is a statement that computes and falls through, touching
// no owner: the background noise a real window is full of.
func branchDiamondInert() frontend.Stmt {
	return &frontend.AssignStmt{
		Target: &frontend.IdentExpr{Name: "total"},
		Value:  &frontend.NumberExpr{},
	}
}

func branchDiamondClose(
	t *testing.T,
	stmts []frontend.Stmt,
) (ownerLivenessV1, bool, bool) {
	t.Helper()
	scan := &branchDiamondReleaseScanV1{declared: map[string]bool{}}
	return scan.closeOwnerV1(stmts, "a", ownerLiveV1)
}

func TestBranchDiamondCloseOwnerMergesTheArmsOfABranch(t *testing.T) {
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantLeft   bool
		wantProved bool
	}{
		{
			name: "both arms release",
			stmts: []frontend.Stmt{
				branchDiamondIf(
					[]frontend.Stmt{branchDiamondDrop("a")},
					[]frontend.Stmt{branchDiamondDrop("a")},
				),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// The shape that releases twice at run time. Nothing else in the
			// walk refuses it, so this arm of the merge is the whole defence.
			name: "only the then arm releases",
			stmts: []frontend.Stmt{
				branchDiamondIf([]frontend.Stmt{branchDiamondDrop("a")}, nil),
			},
			wantProved: false,
		},
		{
			name: "only the else arm releases",
			stmts: []frontend.Stmt{
				branchDiamondIf(
					[]frontend.Stmt{branchDiamondInert()},
					[]frontend.Stmt{branchDiamondDrop("a")},
				),
			},
			wantProved: false,
		},
		{
			// An arm that returns never reaches the join, so it is left out of
			// the merge and the state there is the one the other arm carries.
			name: "the releasing arm returns",
			stmts: []frontend.Stmt{
				branchDiamondIf(
					[]frontend.Stmt{branchDiamondDrop("a"), branchDiamondReturn()},
					nil,
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Both arms leave, so nothing reaches the join at all.
			name: "both arms release and return",
			stmts: []frontend.Stmt{
				branchDiamondIf(
					[]frontend.Stmt{branchDiamondDrop("a"), branchDiamondReturn()},
					[]frontend.Stmt{branchDiamondDrop("a"), branchDiamondReturn()},
				),
			},
			wantState:  ownerLiveV1,
			wantLeft:   true,
			wantProved: true,
		},
		{
			// Returning with the owner still held is a leak, and it is a leak
			// whichever arm does it.
			name: "an arm returns without releasing",
			stmts: []frontend.Stmt{
				branchDiamondIf([]frontend.Stmt{branchDiamondReturn()}, nil),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			name: "released twice on one path",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// A release inside a loop runs once per iteration, not once per
			// path, so the loop may not change the owner's state.
			name: "released inside a loop",
			stmts: []frontend.Stmt{
				&frontend.WhileStmt{
					Cond: &frontend.BoolLitExpr{Value: true},
					Body: []frontend.Stmt{branchDiamondDrop("a")},
				},
			},
			wantProved: false,
		},
		{
			// A loop that leaves the owner alone is inert for it, exactly as a
			// run of inert statements is.
			name: "an untouching loop before the release",
			stmts: []frontend.Stmt{
				&frontend.WhileStmt{
					Cond: &frontend.BoolLitExpr{Value: true},
					Body: []frontend.Stmt{branchDiamondInert()},
				},
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// A statement shape the walkers do not name has to keep the owner
			// unproved, or an AST node added later silently widens the lane.
			name: "an unclassified statement in the window",
			stmts: []frontend.Stmt{
				newFailClosedUnknownStmt(),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// Past the release the window rule no longer applies -- there is
			// no release left to skip -- but the mention rule does, and it is
			// fail-closed too: a statement whose shape the walkers cannot read
			// might be reading the owner after it was handed back.
			name: "an unclassified statement after the release",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				newFailClosedUnknownStmt(),
			},
			wantProved: false,
		},
		{
			// What the window rule does stop admitting past the release is a
			// call, which can unwind but no longer has a release below it to
			// skip. The same call before the release is refused, two cases up.
			name: "a call after the release",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				&frontend.LetStmt{
					Name:  "k",
					Value: &frontend.CallExpr{Name: "touch", Args: nil},
				},
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// A call before the release stays refused: an unwind there skips
			// every release the walk found below it.
			name: "a call before the release",
			stmts: []frontend.Stmt{
				&frontend.LetStmt{
					Name:  "k",
					Value: &frontend.CallExpr{Name: "touch", Args: nil},
				},
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// The owner itself may not be read after it is handed back, and a
			// call that takes it is the plainest way to try.
			name: "the owner is read after the release",
			stmts: []frontend.Stmt{
				branchDiamondDrop("a"),
				&frontend.LetStmt{
					Name: "k",
					Value: &frontend.CallExpr{
						Name: "touch",
						Args: []frontend.Expr{&frontend.IdentExpr{Name: "a"}},
					},
				},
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

// The window rule is what keeps an unwind from skipping a release, and the one
// call-shaped statement it admits is a sibling owner's birth. Both halves are
// pinned here, along with the fail-closed default.
func TestBranchDiamondStmtIsInertClassification(t *testing.T) {
	allocation := &frontend.LetStmt{
		Name:  "sibling",
		Value: &frontend.CallExpr{Name: "core.make_u8", Args: nil},
	}
	if !branchDiamondStmtIsInertV1(allocation) {
		t.Error("a sibling owner's allocation was refused in the window")
	}
	call := &frontend.LetStmt{
		Name:  "k",
		Value: &frontend.CallExpr{Name: "touch", Args: nil},
	}
	if branchDiamondStmtIsInertV1(call) {
		t.Error("a call was admitted in the window, so an unwind can skip a release")
	}
	if !branchDiamondStmtIsInertV1(branchDiamondInert()) {
		t.Error("a plain assignment was refused in the window")
	}
	if branchDiamondStmtIsInertV1(newFailClosedUnknownStmt()) {
		t.Error("an unclassified statement was treated as inert")
	}
}
