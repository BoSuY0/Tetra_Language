package plir

import (
	"testing"
)

// A match expression used to reach PLIR as one opaque boundary operation
// standing for the whole construct, with its scrutinee, its guards and every
// arm's value walked one after another into the block the match started in.
// That is not what the program does: the arms are alternatives, only one of
// them runs, and the statements after the match are reached from a join. Every
// release proof refused a function containing one on sight.
//
// These tests pin the CFG that replaced it. Every edge here is a claim about
// what the program can do, and the leak proofs are only as good as those claims.

func TestMatchExpressionMaterializesItsArmsAndJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    let c: Choice = Choice.right
    let n: Int = match c:
    case Choice.left:
        16
    case Choice.right:
        64
    return n - 64
`)
	cfgAssertNoBoundary(t, fn)
	cases := cfgAssertBlockCount(t, fn, "match_case", 2)
	tests := cfgAssertBlockCount(t, fn, "match_test", 1)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	// The scrutinee is evaluated once, in the block the match started in, and
	// that block is the first test.
	cfgFidelityAssertEdge(t, fn, "entry", cases[0].ID)
	cfgFidelityAssertEdge(t, fn, "entry", tests[0].ID)
	cfgFidelityAssertEdge(t, fn, tests[0].ID, cases[1].ID)
	cfgFidelityAssertEdge(t, fn, cases[0].ID, join.ID)
	cfgFidelityAssertEdge(t, fn, cases[1].ID, join.ID)

	// The arms are alternatives, so neither may be reachable from the other.
	cfgFidelityAssertNoEdge(t, fn, cases[0].ID, cases[1].ID)
	cfgFidelityAssertNoEdge(t, fn, cases[0].ID, tests[0].ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// A match over every case of an enum always enters an arm, so the last test is
// not a test at all: everything that reached it goes into that arm. An edge
// from there to the join would describe a path the program never takes, and
// every owner released in the arms would look as if it escaped them unreleased.
func TestClosedMatchExpressionHasNoFallThroughToItsJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgTripleEnumSource+`
func main() -> Int:
    let value: Triple = Triple.two
    let n: Int = match value:
    case Triple.one:
        1
    case Triple.two:
        2
    case Triple.three:
        3
    return n - 2
`)
	cfgAssertNoBoundary(t, fn)
	tests := cfgAssertBlockCount(t, fn, "match_test", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")
	last := tests[len(tests)-1]
	cfgFidelityAssertNoEdge(t, fn, last.ID, join.ID)
	if len(last.Succs) != 1 {
		t.Fatalf("last test succs = %v, want exactly the last arm", last.Succs)
	}

	// The last arm carries no guard operation for the same reason: there is no
	// choice left to test there.
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Block == last.ID {
			t.Fatalf("last test of a closed match holds guard %q", op.ID)
		}
	}

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// An arm's value is an expression, and an expression can now leave the walk in
// a different block than it started in. A match nested inside an arm must
// therefore edge into the outer join from its own join, not from the arm block
// the outer walk created.
func TestNestedMatchExpressionEdgesFromItsOwnJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    let c: Choice = Choice.left
    let n: Int = match c:
    case Choice.left:
        match c:
        case Choice.left:
            16
        case Choice.right:
            32
    case Choice.right:
        64
    return n - 16
`)
	cfgAssertNoBoundary(t, fn)
	joins := cfgAssertBlockCount(t, fn, "match_join", 2)
	outer, inner := joins[0], joins[1]
	// The outer join is created first, so the inner one is the nested match's.
	cfgFidelityAssertEdge(t, fn, inner.ID, outer.ID)

	// Every block must still reach the join it belongs to: a nested match that
	// left an arm block with no outgoing edge would strand the outer join.
	for _, block := range fn.Blocks {
		if block.Kind == "match_case" && len(block.Succs) == 0 {
			t.Fatalf("arm block %q has no successor", block.ID)
		}
	}

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// Inside a loop body the same movement decides where the backedge starts. The
// body no longer ends in the block it began in, so an unconditional edge from
// that block would claim an iteration the program does not perform and would
// leave the match's join with nowhere to go.
func TestMatchExpressionInALoopBodyBacksEdgeFromItsJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    let c: Choice = Choice.right
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        let step: Int = match c:
        case Choice.left:
            1
        case Choice.right:
            2
        total = total + step
        index = index + 1
    return total - 8
`)
	cfgAssertNoBoundary(t, fn)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "while_header")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "while_body")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	cfgFidelityAssertEdge(t, fn, join.ID, header.ID)
	cfgFidelityAssertNoEdge(t, fn, body.ID, header.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
