package plir

import (
	"testing"
)

// A match arm and an if-let arm used to be covered by one opaque boundary
// operation instead of blocks and edges. These tests pin the CFG that replaced
// it, because every release proof reads those edges as claims about what the
// program can do: an edge that is missing hides a path, and an edge the program
// never takes invents one.

func cfgBlocksOfKind(fn Function, kind string) []BasicBlock {
	found := []BasicBlock(nil)
	for _, block := range fn.Blocks {
		if block.Kind == kind {
			found = append(found, block)
		}
	}
	return found
}

func cfgAssertBlockCount(t *testing.T, fn Function, kind string, want int) []BasicBlock {
	t.Helper()

	found := cfgBlocksOfKind(fn, kind)
	if len(found) != want {
		t.Fatalf(
			"%s has %d blocks of kind %q, want %d: %s",
			fn.Name,
			len(found),
			kind,
			want,
			cfgFidelityBlockIDs(fn),
		)
	}
	return found
}

func cfgAssertNoBoundary(t *testing.T, fn Function) {
	t.Helper()

	for _, op := range fn.Ops {
		if op.Kind == OpControlFlowBoundary {
			t.Fatalf("control flow is still carried by %q: %s", op.ID, op.Note)
		}
	}
}

const cfgChoiceEnumSource = `
enum Choice:
    case left
    case right
`

// A three-case enum is the only way to write a match over an enum that is
// genuinely open: name two of the cases and the third has nowhere to go.
const cfgTripleEnumSource = `
enum Triple:
    case one
    case two
    case three
`

func TestIfLetMaterializesBothArmsAndTheJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int:
    var maybe: Int? = find(1)
    var total: Int = 0
    if let v = maybe:
        total = total + v
    else:
        total = total + 1
    return total
`)
	cfgAssertNoBoundary(t, fn)
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_then")
	other := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_else")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_join")

	cfgFidelityAssertEdge(t, fn, "entry", then.ID)
	cfgFidelityAssertEdge(t, fn, "entry", other.ID)
	cfgFidelityAssertEdge(t, fn, then.ID, join.ID)
	cfgFidelityAssertEdge(t, fn, other.ID, join.ID)
	// Both arms are alternatives, so neither may be reachable from the other.
	cfgFidelityAssertNoEdge(t, fn, then.ID, other.ID)
	// With an else arm the test block hands control to an arm and never
	// straight to the join.
	cfgFidelityAssertNoEdge(t, fn, "entry", join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestIfLetWithoutElseFallsThroughToTheJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int:
    var maybe: Int? = find(1)
    var total: Int = 0
    if let v = maybe:
        total = total + v
    return total
`)
	cfgAssertNoBoundary(t, fn)
	cfgAssertBlockCount(t, fn, "if_let_else", 0)
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_join")

	// The path on which the pattern did not match is the edge from the test
	// straight to the join. Without it that path would vanish from the CFG.
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)
	cfgFidelityAssertEdge(t, fn, "entry", then.ID)
	cfgFidelityAssertEdge(t, fn, then.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestIfLetArmThatReturnsDrawsNoJoinEdge(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func find(x: Int) -> Int?:
    if x > 0:
        return x
    return none

func main() -> Int:
    var maybe: Int? = find(1)
    if let v = maybe:
        return v
    return 0
`)
	cfgAssertNoBoundary(t, fn)
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_let_join")

	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestMatchChainsItsTestsAndSharesOneJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    var c: Choice = Choice.left
    var total: Int = 0
    match c:
    case Choice.left:
        total = total + 1
    case Choice.right:
        total = total + 2
    return total
`)
	cfgAssertNoBoundary(t, fn)
	arms := cfgAssertBlockCount(t, fn, "match_case", 2)
	tests := cfgAssertBlockCount(t, fn, "match_test", 1)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	// The first test runs in the block the match started in; the second is
	// reached only when the first pattern did not accept.
	cfgFidelityAssertEdge(t, fn, "entry", arms[0].ID)
	cfgFidelityAssertEdge(t, fn, "entry", tests[0].ID)
	cfgFidelityAssertEdge(t, fn, tests[0].ID, arms[1].ID)
	cfgFidelityAssertNoEdge(t, fn, "entry", arms[1].ID)
	cfgFidelityAssertEdge(t, fn, arms[0].ID, join.ID)
	cfgFidelityAssertEdge(t, fn, arms[1].ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestOpenMatchFallsThroughItsLastTest(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgTripleEnumSource+`
func main() -> Int:
    var c: Triple = Triple.one
    var total: Int = 0
    match c:
    case Triple.one:
        total = total + 1
    case Triple.two:
        total = total + 2
    return total
`)
	tests := cfgAssertBlockCount(t, fn, "match_test", 1)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	// Triple.three matches no arm, so the path that accepts nothing is real and
	// has to stay in the CFG. Losing it would hide a leak on that path.
	cfgFidelityAssertEdge(t, fn, tests[0].ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestEnumCompleteMatchDrawsNoFallthroughToTheJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    var c: Choice = Choice.left
    var total: Int = 0
    match c:
    case Choice.left:
        total = total + 1
    case Choice.right:
        total = total + 2
    return total
`)
	cfgAssertNoBoundary(t, fn)
	tests := cfgAssertBlockCount(t, fn, "match_test", 1)
	arms := cfgAssertBlockCount(t, fn, "match_case", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	// Both cases of Choice are named without a guard, so the scrutinee always
	// enters an arm and there is no path past the last test.
	cfgFidelityAssertNoEdge(t, fn, tests[0].ID, join.ID)
	cfgFidelityAssertEdge(t, fn, tests[0].ID, arms[1].ID)

	// The last test is not a test at all, so it carries no guard operation.
	// Every other arm still does, because control can still go two ways there.
	guards := 0
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Block == tests[0].ID {
			guards++
		}
	}
	if guards != 0 {
		t.Errorf("the unconditional last arm carried %d guards", guards)
	}

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestClosedMatchDrawsNoFallthroughToTheJoin(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    var c: Choice = Choice.left
    var total: Int = 0
    match c:
    case Choice.left:
        total = total + 1
    case _:
        total = total + 2
    return total
`)
	cfgAssertNoBoundary(t, fn)
	tests := cfgAssertBlockCount(t, fn, "match_test", 1)
	arms := cfgAssertBlockCount(t, fn, "match_case", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	// The default arm accepts everything that reached it, so no path leaves the
	// last test without entering an arm. Drawing that edge would give the join
	// a predecessor carrying whatever the arms released.
	cfgFidelityAssertNoEdge(t, fn, tests[0].ID, join.ID)
	cfgFidelityAssertEdge(t, fn, tests[0].ID, arms[1].ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestMatchBreakInsideAnArmEdgesToTheLoopExit(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgChoiceEnumSource+`
func main() -> Int:
    var c: Choice = Choice.left
    var index: Int = 0
    while index < 8:
        match c:
        case Choice.left:
            break
        case _:
            index = index + 1
    return index
`)
	cfgAssertNoBoundary(t, fn)
	after := cfgFidelityOnlyBlockOfKind(t, fn, "while_after")
	arms := cfgAssertBlockCount(t, fn, "match_case", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "match_join")

	// The arm is a materialized block inside a materialized loop, so the break
	// now draws its own edge instead of hiding behind a boundary marker.
	cfgFidelityAssertEdge(t, fn, arms[0].ID, after.ID)
	cfgFidelityAssertNoEdge(t, fn, arms[0].ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
