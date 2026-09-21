package plir

import (
	"testing"
)

// A catch expression was the last construct the builder stood in for with an
// opaque boundary operation. Its call, its guards and every arm's value were
// walked one after another into the block the catch started in, and one
// operation carrying the note "catch expression CFG is not materialized" stood
// for the whole thing.
//
// These tests pin the CFG that replaced it. The shape is a match chain with one
// extra edge in front of it: the call block goes to the join when the callee
// returns and to the first arm test when it throws. Both of those are the
// claims the release proofs now rest on, so both are asserted here.

// cfgCatchSource is a throwing function and the enum it throws, written once so
// every test below can put a catch over it.
const cfgCatchSource = `
enum ReadError:
    case eof
    case busy

func risky(flag: Bool) -> Int throws ReadError:
    if flag:
        return 16
    throw ReadError.eof
`

func TestCatchExpressionMaterializesItsArmsAndJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgCatchSource+`
func main() -> Int:
    let n: Int = catch risky(true):
    case ReadError.eof:
        1
    case ReadError.busy:
        2
    return n - 16
`)
	cfgAssertNoBoundary(t, fn)
	cases := cfgAssertBlockCount(t, fn, "catch_case", 2)
	tests := cfgAssertBlockCount(t, fn, "catch_test", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "catch_join")

	// The call runs in the block the catch started in, and that block has
	// exactly two exits: the join, for a callee that returned, and the first
	// arm test, for a callee that threw.
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)
	cfgFidelityAssertEdge(t, fn, "entry", tests[0].ID)
	cfgFidelityAssertNoEdge(t, fn, "entry", cases[0].ID)

	cfgFidelityAssertEdge(t, fn, tests[0].ID, cases[0].ID)
	cfgFidelityAssertEdge(t, fn, tests[0].ID, tests[1].ID)
	cfgFidelityAssertEdge(t, fn, tests[1].ID, cases[1].ID)
	cfgFidelityAssertEdge(t, fn, cases[0].ID, join.ID)
	cfgFidelityAssertEdge(t, fn, cases[1].ID, join.ID)

	// The arms are alternatives, so neither is reachable from the other.
	cfgFidelityAssertNoEdge(t, fn, cases[0].ID, cases[1].ID)
	cfgFidelityAssertNoEdge(t, fn, cases[0].ID, tests[1].ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// The success edge is the one thing a catch has that a match does not, and it
// is drawn whatever the arms say: a callee that returns normally runs none of
// them. Without it the join would look reachable only through an arm, and a
// release placed after the catch would look unreachable on the path the
// program takes most often.
func TestCatchExpressionSuccessEdgeSkipsEveryArm(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgCatchSource+`
func main() -> Int:
    let n: Int = catch risky(true):
    case _:
        1
    return n - 16
`)
	cfgAssertNoBoundary(t, fn)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "catch_join")
	entry := cfgFidelityBlock(t, fn, "entry")
	if len(entry.Succs) != 2 {
		t.Fatalf("entry succs = %v, want the join and one test", entry.Succs)
	}
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)

	// The call is the last operation of the block it ends, which is what
	// canonicalBranchDiamondCaughtCallV1 reads to tell a covered call from a
	// bare one.
	if len(entry.Ops) == 0 {
		t.Fatalf("entry has no operations")
	}
	last := entry.Ops[len(entry.Ops)-1]
	for _, op := range fn.Ops {
		if op.ID == last && op.Kind != OpCall {
			t.Fatalf("entry ends in %s at %q, want the covered call", op.Kind, op.ID)
		}
	}
}

// An exhaustive catch always enters an arm once the callee has thrown, so the
// last test is not a test: every error that reached it goes into that arm. An
// edge from there to the join would describe a path the program never takes,
// and an owner released in the arms would look as if it escaped them alive.
func TestExhaustiveCatchHasNoFallThroughToItsJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgCatchSource+`
func main() -> Int:
    let n: Int = catch risky(false):
    case ReadError.eof:
        1
    case ReadError.busy:
        2
    return n - 1
`)
	tests := cfgAssertBlockCount(t, fn, "catch_test", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "catch_join")
	last := tests[len(tests)-1]
	cfgFidelityAssertNoEdge(t, fn, last.ID, join.ID)
	if len(last.Succs) != 1 {
		t.Fatalf("last test succs = %v, want exactly the last arm", last.Succs)
	}

	// The last arm carries no guard operation, for the same reason: there is
	// no choice left to test there.
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Block == last.ID {
			t.Fatalf("last test of an exhaustive catch holds guard %q", op.ID)
		}
	}
}

// A default arm closes a catch the same way it closes a match, and one arm
// means there is nothing to test at all.
func TestCatchExpressionWithOnlyADefaultArmTestsNothing(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgCatchSource+`
func main() -> Int:
    let n: Int = catch risky(true):
    case _:
        1
    return n - 16
`)
	tests := cfgAssertBlockCount(t, fn, "catch_test", 1)
	cfgAssertBlockCount(t, fn, "catch_case", 1)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "catch_join")
	cfgFidelityAssertNoEdge(t, fn, tests[0].ID, join.ID)
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Block == tests[0].ID {
			t.Fatalf("the only test of a closed catch holds guard %q", op.ID)
		}
	}
}

// There is no test here for a catch with a fall-through edge to its join,
// because no such program compiles. A guarded arm never closes a catch, and a
// catch that does not close is refused by the checker as inexhaustive -- so the
// !closed branch of walkCatchExprV1 is reachable only from a malformed tree.
// CatchExpressionIsClosedV1's own table in the semantics package covers that
// side; see match_closedness_v1.go and catch_release_lifecycle_v1_test.go.

// A catch inside a loop body must back-edge from its join and not from the
// block the call ended in: the next iteration starts after the whole catch, not
// in the middle of one.
func TestCatchExpressionInALoopBodyBacksEdgeFromItsJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgCatchSource+`
func main() -> Int:
    var i: Int = 0
    while i < 3:
        let n: Int = catch risky(true):
        case _:
            1
        i = i + n - 15
    return i - 3
`)
	cfgAssertNoBoundary(t, fn)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "while_header")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "catch_join")
	cfgFidelityAssertEdge(t, fn, join.ID, header.ID)

	body := cfgFidelityOnlyBlockOfKind(t, fn, "while_body")
	cfgFidelityAssertNoEdge(t, fn, body.ID, header.ID)
}
