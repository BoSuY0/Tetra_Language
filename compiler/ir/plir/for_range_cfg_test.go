package plir

import (
	"testing"
)

// A for-range loop used to reach PLIR in one of two broken shapes. A numeric
// range was one opaque boundary operation standing for the whole construct, and
// a collection range had real blocks but no loop targets, so a break or a
// continue inside its body drew no edge at all. Neither shape could be read by a
// release proof, and the second was actively wrong: the blocks claimed a
// fallthrough the program does not take.
//
// These tests pin the CFG that replaced both. Every edge here is a claim about
// what the program can do, and the leak proofs are only as good as those claims.

func TestNumericRangeLoopMaterializesItsHeaderBodyAndExit(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var total: Int = 0
    for i in 0..<4:
        total = total + i
    return total
`)
	cfgAssertNoBoundary(t, fn)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "for_header")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "for_body")
	after := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")

	cfgFidelityAssertEdge(t, fn, "entry", header.ID)
	cfgFidelityAssertEdge(t, fn, header.ID, body.ID)
	cfgFidelityAssertEdge(t, fn, header.ID, after.ID)
	// The backedge is what makes this a loop rather than a branch, and it is
	// what tells the leak proof that an owner still live at the end of the body
	// reaches its own birth again.
	cfgFidelityAssertEdge(t, fn, body.ID, header.ID)
	// The header is the test, so it must edge to both continuations and to
	// nothing else.
	if len(header.Succs) != 2 {
		t.Fatalf("header succs = %v, want exactly the body and the exit", header.Succs)
	}

	guards := 0
	for _, op := range fn.Ops {
		if op.Kind == OpGuard && op.Block == header.ID {
			guards++
		}
	}
	if guards != 1 {
		t.Fatalf("header holds %d guard operations, want exactly one", guards)
	}

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestNumericRangeBreakEdgesToLoopExit(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var total: Int = 0
    for i in 0..<8:
        if i == 3:
            break
        total = total + i
    return total
`)
	cfgAssertNoBoundary(t, fn)
	after := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertEdge(t, fn, then.ID, after.ID)
	// The break never reaches the statement after the if, so the structural
	// fallthrough to the join must be gone. Before this loop had targets the
	// edge to the exit was missing and this one was present, which is exactly
	// backwards.
	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestNumericRangeContinueEdgesToLoopHeader(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var total: Int = 0
    for i in 0..<8:
        if i == 3:
            continue
        total = total + i
    return total
`)
	cfgAssertNoBoundary(t, fn)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "for_header")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertEdge(t, fn, then.ID, header.ID)
	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestCollectionRangeBreakEdgesToLoopExit(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(8)
    var total: Int = 0
    for x in xs:
        if x == 3:
            break
        total = total + x
    return total
`)
	after := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertEdge(t, fn, then.ID, after.ID)
	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// A range loop nested in a while body must edge to its own exit, not to the
// enclosing loop's. Loop targets are pushed per construct, and a transfer that
// left the wrong loop would let the leak proof skip a release that does run.
func TestNestedRangeBreakEdgesToTheRangeExit(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var outer: Int = 0
    var total: Int = 0
    while outer < 4:
        for i in 0..<4:
            if i == 2:
                break
            total = total + i
        outer = outer + 1
    return total
`)
	cfgAssertNoBoundary(t, fn)
	rangeAfter := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")
	whileAfter := cfgFidelityOnlyBlockOfKind(t, fn, "while_after")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")

	cfgFidelityAssertEdge(t, fn, then.ID, rangeAfter.ID)
	cfgFidelityAssertNoEdge(t, fn, then.ID, whileAfter.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
