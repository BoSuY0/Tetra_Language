package plir

import (
	"testing"
)

// Each construct the builder learned to draw was drawn on its own: a match
// expression, then a catch, then a short circuit, each measured in a function
// that held one of them. Nesting was the part left over -- not because the
// builder could not draw it (an arm value is walked by walkExpr like any other
// expression, so the inner construct's blocks were always emitted) but because
// the quarantine predicate cut its recursion off at an arm and refused the
// outer construct on sight of the inner one.
//
// These pin what the builder actually emits for the nested shapes, which is
// what that predicate is now allowed to believe.

func TestNestedMatchExpressionsEachGetTheirOwnJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    let k: Choice = Choice.left
    let j: Choice = Choice.right
    let n: Int = match k:
    case Choice.left:
        match j:
        case Choice.left:
            1
        case Choice.right:
            2
    case Choice.right:
        9
    return n - 2
`)
	cfgAssertNoBoundary(t, fn)
	// A closed match tests its first arm in the block it starts in and makes a
	// test block only for each arm after the first, so a two-arm match
	// contributes one `match_test`, two `match_case` and one `match_join`.
	joins := cfgAssertBlockCount(t, fn, "match_join", 2)
	tests := cfgAssertBlockCount(t, fn, "match_test", 2)
	cases := cfgAssertBlockCount(t, fn, "match_case", 4)
	outerJoin, innerJoin := joins[0], joins[1]
	outerTest, innerTest := tests[0], tests[1]
	outerFirst, innerFirst := cases[0], cases[1]
	innerSecond, outerSecond := cases[2], cases[3]

	// The outer match is written first, so its first arm is tested in `entry`.
	cfgFidelityAssertEdge(t, fn, "entry", outerFirst.ID)
	cfgFidelityAssertEdge(t, fn, "entry", outerTest.ID)
	cfgFidelityAssertEdge(t, fn, outerTest.ID, outerSecond.ID)
	cfgFidelityAssertEdge(t, fn, outerSecond.ID, outerJoin.ID)

	// The inner match runs inside the outer arm, so that arm's block is where
	// the inner chain begins, exactly as `entry` was for the outer one.
	cfgFidelityAssertEdge(t, fn, outerFirst.ID, innerFirst.ID)
	cfgFidelityAssertEdge(t, fn, outerFirst.ID, innerTest.ID)
	cfgFidelityAssertEdge(t, fn, innerTest.ID, innerSecond.ID)
	cfgFidelityAssertEdge(t, fn, innerFirst.ID, innerJoin.ID)
	cfgFidelityAssertEdge(t, fn, innerSecond.ID, innerJoin.ID)

	// Two joins, not one: the inner construct rejoins inside the outer arm,
	// and only then does the outer arm rejoin. Collapsing them would make the
	// inner arms look like arms of the outer match.
	cfgFidelityAssertEdge(t, fn, innerJoin.ID, outerJoin.ID)
	cfgFidelityAssertNoEdge(t, fn, innerFirst.ID, outerJoin.ID)
	cfgFidelityAssertNoEdge(t, fn, innerSecond.ID, outerJoin.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// A short circuit written inside a match arm is the same fact from the other
// side: the arm's value is walked where the arm runs, so its blocks belong to
// the arm and its join is reached before the arm's own join.
func TestShortCircuitInsideAMatchArmStaysInsideIt(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    let k: Choice = Choice.left
    let p: Bool = true
    let q: Bool = true
    let n: Bool = match k:
    case Choice.left:
        p && q
    case Choice.right:
        false
    if n:
        return 0
    return 1
`)
	cfgAssertNoBoundary(t, fn)
	matchJoin := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")
	cases := cfgAssertBlockCount(t, fn, "match_case", 2)
	rhs := cfgFidelityOnlyBlockOfKind(t, fn, "and_rhs")
	andJoin := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")

	cfgFidelityAssertEdge(t, fn, cases[0].ID, rhs.ID)
	cfgFidelityAssertEdge(t, fn, cases[0].ID, andJoin.ID)
	cfgFidelityAssertEdge(t, fn, rhs.ID, andJoin.ID)
	cfgFidelityAssertEdge(t, fn, andJoin.ID, matchJoin.ID)

	// The other arm never touches the short circuit.
	cfgFidelityAssertNoEdge(t, fn, cases[1].ID, rhs.ID)
	cfgFidelityAssertNoEdge(t, fn, cases[1].ID, andJoin.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
