package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// A match and an if-let reach the branch scan as N-way and two-way joins, and
// the one question that decides a program is whether every path that leaves
// them agrees about the owner. These pin that merge where the shape can be
// stated exactly, together with the closedness answer both this scan and the
// PLIR builder read, because the two disagreeing is what would lift a
// quarantine from a function the verifier then refuses.

func matchIfLetIfLet(then []frontend.Stmt, els []frontend.Stmt) *frontend.IfLetStmt {
	return &frontend.IfLetStmt{
		Name:  "v",
		Value: &frontend.IdentExpr{Name: "maybe"},
		Then:  then,
		Else:  els,
	}
}

func matchIfLetCase(pattern frontend.Expr, body []frontend.Stmt) frontend.MatchCase {
	return frontend.MatchCase{Pattern: pattern, Body: body}
}

func matchIfLetDefaultCase(body []frontend.Stmt) frontend.MatchCase {
	return frontend.MatchCase{Default: true, Body: body}
}

func matchIfLetEnumPattern(caseName string, bindings []string) frontend.Expr {
	return &frontend.EnumCasePatternExpr{
		TypeName:   "Choice",
		CaseName:   caseName,
		Bindings:   bindings,
		HasPayload: len(bindings) != 0,
	}
}

func matchIfLetMatch(cases ...frontend.MatchCase) *frontend.MatchStmt {
	return &frontend.MatchStmt{
		Value: &frontend.IdentExpr{Name: "c"},
		Cases: cases,
	}
}

func TestBranchDiamondCloseOwnerMergesMatchAndIfLetArms(t *testing.T) {
	for _, test := range []struct {
		name       string
		stmts      []frontend.Stmt
		wantState  ownerLivenessV1
		wantLeft   bool
		wantProved bool
	}{
		{
			name: "both if-let arms release",
			stmts: []frontend.Stmt{
				matchIfLetIfLet(
					[]frontend.Stmt{branchDiamondDrop("a")},
					[]frontend.Stmt{branchDiamondDrop("a")},
				),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// With no else arm the path on which the pattern did not match
			// carries the owner past the if-let still held, so the two paths
			// disagree and the shape releases twice or leaks.
			name: "only the if-let then arm releases",
			stmts: []frontend.Stmt{
				matchIfLetIfLet([]frontend.Stmt{branchDiamondDrop("a")}, nil),
			},
			wantProved: false,
		},
		{
			name: "the releasing if-let arm returns",
			stmts: []frontend.Stmt{
				matchIfLetIfLet(
					[]frontend.Stmt{
						branchDiamondDrop("a"),
						branchDiamondReturn(),
					},
					nil,
				),
				branchDiamondDrop("a"),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// The payload is bound by the pattern, so nothing produced it as an
			// allocation and a release of it is a drop the plan never heard of.
			name: "an if-let arm releases its own payload",
			stmts: []frontend.Stmt{
				matchIfLetIfLet([]frontend.Stmt{branchDiamondDrop("v")}, nil),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			name: "every arm of a closed match releases",
			stmts: []frontend.Stmt{
				matchIfLetMatch(
					matchIfLetCase(
						matchIfLetEnumPattern("left", nil),
						[]frontend.Stmt{branchDiamondDrop("a")},
					),
					matchIfLetDefaultCase([]frontend.Stmt{branchDiamondDrop("a")}),
				),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// Without a default arm the match can fall past its last test, and
			// that path carries the owner out still held.
			name: "every written arm of an open match releases",
			stmts: []frontend.Stmt{
				matchIfLetMatch(
					matchIfLetCase(
						matchIfLetEnumPattern("left", nil),
						[]frontend.Stmt{branchDiamondDrop("a")},
					),
					matchIfLetCase(
						matchIfLetEnumPattern("right", nil),
						[]frontend.Stmt{branchDiamondDrop("a")},
					),
				),
			},
			wantProved: false,
		},
		{
			name: "one arm of a closed match does not release",
			stmts: []frontend.Stmt{
				matchIfLetMatch(
					matchIfLetCase(
						matchIfLetEnumPattern("left", nil),
						[]frontend.Stmt{branchDiamondDrop("a")},
					),
					matchIfLetDefaultCase([]frontend.Stmt{branchDiamondInert()}),
				),
			},
			wantProved: false,
		},
		{
			// Nothing reaches the join, so the owner's fate was settled on
			// every arm and the statements after the match are unreachable.
			name: "every arm of a closed match releases and returns",
			stmts: []frontend.Stmt{
				matchIfLetMatch(
					matchIfLetCase(
						matchIfLetEnumPattern("left", nil),
						[]frontend.Stmt{
							branchDiamondDrop("a"),
							branchDiamondReturn(),
						},
					),
					matchIfLetDefaultCase([]frontend.Stmt{
						branchDiamondDrop("a"),
						branchDiamondReturn(),
					}),
				),
			},
			wantLeft:   true,
			wantProved: true,
		},
		{
			name: "a match arm releases its own payload",
			stmts: []frontend.Stmt{
				matchIfLetMatch(
					matchIfLetCase(
						matchIfLetEnumPattern("left", []string{"moved"}),
						[]frontend.Stmt{branchDiamondDrop("moved")},
					),
					matchIfLetDefaultCase([]frontend.Stmt{branchDiamondInert()}),
				),
				branchDiamondDrop("a"),
			},
			wantProved: false,
		},
		{
			// The owner may be released inside a nested branch as long as every
			// path through the whole nest agrees.
			name: "a closed match nested in an if-let arm releases",
			stmts: []frontend.Stmt{
				matchIfLetIfLet(
					[]frontend.Stmt{
						matchIfLetMatch(
							matchIfLetCase(
								matchIfLetEnumPattern("left", nil),
								[]frontend.Stmt{branchDiamondDrop("a")},
							),
							matchIfLetDefaultCase(
								[]frontend.Stmt{branchDiamondDrop("a")},
							),
						),
					},
					[]frontend.Stmt{branchDiamondDrop("a")},
				),
			},
			wantState:  ownerClosedV1,
			wantProved: true,
		},
		{
			// The scrutinee runs before any arm, so reading the owner there is
			// a use the walk cannot place relative to the release.
			name: "the match scrutinee reads the owner",
			stmts: []frontend.Stmt{
				&frontend.MatchStmt{
					Value: &frontend.IdentExpr{Name: "a"},
					Cases: []frontend.MatchCase{
						matchIfLetCase(
							matchIfLetEnumPattern("left", nil),
							[]frontend.Stmt{branchDiamondDrop("a")},
						),
						matchIfLetDefaultCase(
							[]frontend.Stmt{branchDiamondDrop("a")},
						),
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

// matchIfLetEnumTypes is the type table the closedness answer reads. Choice is
// the plain two-case enum the rest of this file matches on; Shape carries a
// payload case so a pattern that names one without binding its values can be
// told apart from one that covers it.
func matchIfLetEnumTypes() map[string]*TypeInfo {
	choice := map[string]EnumCaseInfo{
		"left":  {Name: "left", Ordinal: 0},
		"right": {Name: "right", Ordinal: 1},
	}
	shape := map[string]EnumCaseInfo{
		"dot": {Name: "dot", Ordinal: 0},
		"pair": {
			Name:         "pair",
			Ordinal:      1,
			PayloadTypes: []string{"i32", "i32"},
		},
	}
	return map[string]*TypeInfo{
		"Choice": {
			Name:      "Choice",
			Kind:      TypeEnum,
			EnumCases: []EnumCaseInfo{choice["left"], choice["right"]},
			CaseMap:   choice,
		},
		"Shape": {
			Name:      "Shape",
			Kind:      TypeEnum,
			EnumCases: []EnumCaseInfo{shape["dot"], shape["pair"]},
			CaseMap:   shape,
		},
	}
}

func matchIfLetShapePattern(caseName string, bindings []string) frontend.Expr {
	return &frontend.EnumCasePatternExpr{
		TypeName:   "Shape",
		CaseName:   caseName,
		Bindings:   bindings,
		HasPayload: len(bindings) != 0,
	}
}

// MatchStatementIsClosedV1 is read by the PLIR builder as well, and a match it
// calls closed gets no fall-through edge at all. A wrong yes therefore deletes
// a path the program can take, so every row below is a path question, not a
// style question.
func TestMatchStatementClosednessCoversItsPatterns(t *testing.T) {
	types := matchIfLetEnumTypes()
	for _, test := range []struct {
		name  string
		stmt  *frontend.MatchStmt
		types map[string]*TypeInfo
		want  bool
	}{
		{
			name: "every enum case named, no default",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
				matchIfLetCase(matchIfLetEnumPattern("right", nil), nil),
			),
			types: types,
			want:  true,
		},
		{
			// The same match seen by a caller with no type table at all: the
			// answer falls back to open, which only ever adds an edge.
			name: "every enum case named, no type table",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
				matchIfLetCase(matchIfLetEnumPattern("right", nil), nil),
			),
			want: false,
		},
		{
			name: "one enum case left out",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
			),
			types: types,
			want:  false,
		},
		{
			// A guard can fail however well its pattern matched, so the arm
			// carrying one covers nothing.
			name: "the second case is reached only through a guard",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
				frontend.MatchCase{
					Pattern: matchIfLetEnumPattern("right", nil),
					Guard:   &frontend.BoolLitExpr{Value: true},
				},
			),
			types: types,
			want:  false,
		},
		{
			name: "cases of two different enums",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
				matchIfLetCase(matchIfLetShapePattern("dot", nil), nil),
			),
			types: types,
			want:  false,
		},
		{
			name: "a payload case bound by name covers it",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetShapePattern("dot", nil), nil),
				matchIfLetCase(
					matchIfLetShapePattern("pair", []string{"x", "y"}),
					nil,
				),
			),
			types: types,
			want:  true,
		},
		{
			// Written without its bindings the pattern is a diagnostic the body
			// pass raises; it must not be read here as a cover.
			name: "a payload case named without its bindings",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetShapePattern("dot", nil), nil),
				matchIfLetCase(matchIfLetShapePattern("pair", nil), nil),
			),
			types: types,
			want:  false,
		},
		{
			name: "a default arm",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
				matchIfLetDefaultCase(nil),
			),
			want: true,
		},
		{
			name: "a guarded default arm",
			stmt: matchIfLetMatch(
				matchIfLetCase(matchIfLetEnumPattern("left", nil), nil),
				frontend.MatchCase{
					Default: true,
					Guard:   &frontend.BoolLitExpr{Value: true},
				},
			),
			types: types,
			want:  false,
		},
		{
			name: "some and none together",
			stmt: matchIfLetMatch(
				matchIfLetCase(&frontend.SomePatternExpr{Name: "v"}, nil),
				matchIfLetCase(&frontend.NoneLitExpr{}, nil),
			),
			want: true,
		},
		{
			name:  "no cases at all",
			stmt:  matchIfLetMatch(),
			types: types,
			want:  false,
		},
		{
			name: "a missing match",
			want: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := MatchStatementIsClosedV1(test.stmt, test.types, "", nil)
			if got != test.want {
				t.Errorf("closed = %t, want %t", got, test.want)
			}
		})
	}
}

// The scan and the builder must reach the same answer, so the widened enum
// cover has to move the scan too: an owner released in every case of a complete
// enum match is closed, with no unmatched path left to leak on.
func TestBranchDiamondClosesAnEnumCompleteMatch(t *testing.T) {
	stmts := []frontend.Stmt{
		matchIfLetMatch(
			matchIfLetCase(
				matchIfLetEnumPattern("left", nil),
				[]frontend.Stmt{branchDiamondDrop("a")},
			),
			matchIfLetCase(
				matchIfLetEnumPattern("right", nil),
				[]frontend.Stmt{branchDiamondDrop("a")},
			),
		),
	}
	untyped := &branchDiamondReleaseScanV1{declared: map[string]bool{}}
	if _, _, proved := untyped.closeOwnerV1(stmts, "a", ownerLiveV1); proved {
		t.Error("a match read as open proved an owner released on every path")
	}
	typed := &branchDiamondReleaseScanV1{
		types:    matchIfLetEnumTypes(),
		declared: map[string]bool{},
	}
	state, left, proved := typed.closeOwnerV1(stmts, "a", ownerLiveV1)
	if !proved {
		t.Fatal("a complete enum match with a release in every arm was refused")
	}
	if state != ownerClosedV1 {
		t.Errorf("state = %d, want %d", state, ownerClosedV1)
	}
	if left {
		t.Error("the match was reported as leaving the run")
	}
}

// The payload guards are what keep a release the plan never heard of out of a
// function whose quarantine has been lifted.
func TestMatchAndIfLetPayloadGuards(t *testing.T) {
	if !ifLetPayloadIsInertV1(matchIfLetIfLet(nil, nil)) {
		t.Error("an if-let that touches nothing was refused")
	}
	if ifLetPayloadIsInertV1(
		matchIfLetIfLet([]frontend.Stmt{branchDiamondDrop("v")}, nil),
	) {
		t.Error("an if-let releasing its own payload was admitted")
	}
	if ifLetPayloadIsInertV1(
		matchIfLetIfLet(nil, []frontend.Stmt{branchDiamondDrop("v")}),
	) {
		t.Error("an if-let releasing its payload from the else arm was admitted")
	}
	if !ifLetPayloadIsInertV1(
		matchIfLetIfLet([]frontend.Stmt{branchDiamondDrop("a")}, nil),
	) {
		t.Error("an if-let releasing an enclosing owner was refused")
	}
	if !matchArmsAreProvableV1(matchIfLetMatch(
		matchIfLetCase(
			matchIfLetEnumPattern("left", []string{"moved"}),
			[]frontend.Stmt{branchDiamondDrop("a")},
		),
	)) {
		t.Error("a match arm releasing an enclosing owner was refused")
	}
	if matchArmsAreProvableV1(matchIfLetMatch(
		matchIfLetCase(
			matchIfLetEnumPattern("left", []string{"moved"}),
			[]frontend.Stmt{branchDiamondDrop("moved")},
		),
	)) {
		t.Error("a match arm releasing its own payload was admitted")
	}
	if matchArmsAreProvableV1(matchIfLetMatch(
		matchIfLetCase(&frontend.StructLitExpr{}, nil),
	)) {
		t.Error("an unclassified pattern was assumed to bind nothing")
	}
	if matchArmsAreProvableV1(nil) {
		t.Error("a missing match was called provable")
	}
}

// stmtDropsNameV1 decides both payload guards, so its fail-closed default is
// the thing that keeps a statement kind added later from slipping a release
// past them.
func TestStmtDropsNameIsFailClosed(t *testing.T) {
	if stmtDropsNameV1(branchDiamondInert(), "a") {
		t.Error("a plain assignment was read as a release")
	}
	if !stmtDropsNameV1(branchDiamondDrop("a"), "a") {
		t.Error("a release of the name was missed")
	}
	if stmtDropsNameV1(branchDiamondDrop("b"), "a") {
		t.Error("another owner's release was read as this one's")
	}
	if !stmtDropsNameV1(
		branchDiamondIf([]frontend.Stmt{branchDiamondDrop("a")}, nil),
		"a",
	) {
		t.Error("a release inside a branch arm was missed")
	}
	if !stmtDropsNameV1(
		matchIfLetMatch(matchIfLetDefaultCase(
			[]frontend.Stmt{branchDiamondDrop("a")},
		)),
		"a",
	) {
		t.Error("a release inside a match arm was missed")
	}
	if !stmtDropsNameV1(newFailClosedUnknownStmt(), "a") {
		t.Error("an unclassified statement was assumed to release nothing")
	}
}
