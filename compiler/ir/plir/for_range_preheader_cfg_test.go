package plir

import (
	"testing"
)

// The block a range loop is entered from is not a block the builder names. It
// is whatever `b.current` happens to be when walkForRangeStmt runs, read after
// the bounds and the iterable have been walked -- so control flow written in
// any of the three moves the preheader without renaming anything.
//
// The release scans used to refuse that outright, on the reasoning that a
// branch there "would put a block boundary where this scan assumes none".
// These pin what the boundary actually is: the edge into the header comes from
// the join of whatever branched, the header still has exactly one entry, and
// the loop below it is untouched.

const cfgPreheaderCallee = `
func pick(b: Bool) -> Int:
    if b:
        return 4
    return 1
`

func TestShortCircuitInANumericRangeBoundSplitsThePreheader(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgPreheaderCallee+`
func main() -> Int:
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for i in 0..<pick(p && q):
        total = total + i
    return total
`)
	cfgAssertNoBoundary(t, fn)
	entry := cfgFidelityBlock(t, fn, "entry")
	rhs := cfgFidelityOnlyBlockOfKind(t, fn, "and_rhs")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")
	header := cfgFidelityOnlyBlockOfKind(t, fn, "for_header")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "for_body")
	after := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")

	// The short circuit is drawn where it is written, which is before the loop
	// exists at all.
	cfgFidelityAssertEdge(t, fn, entry.ID, rhs.ID)
	cfgFidelityAssertEdge(t, fn, entry.ID, join.ID)
	cfgFidelityAssertEdge(t, fn, rhs.ID, join.ID)

	// The loop is entered from the join and from nowhere else. This is the
	// whole claim the widened scans rest on: the preheader moved, and it is
	// still a single block arriving at a header with one entry from outside.
	cfgFidelityAssertEdge(t, fn, join.ID, header.ID)
	cfgFidelityAssertNoEdge(t, fn, entry.ID, header.ID)
	if len(header.Preds) != 2 {
		t.Fatalf("header preds = %v, want the join and the backedge", header.Preds)
	}

	// Below the header nothing changed.
	cfgFidelityAssertEdge(t, fn, header.ID, body.ID)
	cfgFidelityAssertEdge(t, fn, header.ID, after.ID)
	cfgFidelityAssertEdge(t, fn, body.ID, header.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// The collection form reads its preheader at the same point, after the
// iterable has been walked, so a branch in the iterable moves it the same way.
func TestShortCircuitInACollectionIterableSplitsThePreheader(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func pass(b: Bool, xs: borrow []i32) -> borrow []i32:
    if b:
        return xs
    return xs

func main() -> Int
uses alloc, mem:
    var xs: []i32 = core.make_i32(8)
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for x in pass(p && q, xs):
        total = total + x
    return total
`)
	entry := cfgFidelityBlock(t, fn, "entry")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")
	header := cfgFidelityOnlyBlockOfKind(t, fn, "for_header")

	cfgFidelityAssertEdge(t, fn, join.ID, header.ID)
	cfgFidelityAssertNoEdge(t, fn, entry.ID, header.ID)
	if len(header.Preds) != 2 {
		t.Fatalf("header preds = %v, want the join and the backedge", header.Preds)
	}

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// A `for` nested in another `for`, with a short circuit in the inner bound.
// The inner preheader is then the outer body split in two, which is the case
// where naming the preheader by block kind would have gone wrong.
func TestShortCircuitInANestedRangeBoundSplitsTheOuterBody(t *testing.T) {
	fn := cfgFidelityFunction(t, cfgPreheaderCallee+`
func main() -> Int:
    let p: Bool = true
    let q: Bool = true
    var total: Int = 0
    for i in 0..<4:
        for k in 0..<pick(p && q):
            total = total + k
    return total
`)
	cfgAssertNoBoundary(t, fn)
	headers := cfgAssertBlockCount(t, fn, "for_header", 2)
	bodies := cfgAssertBlockCount(t, fn, "for_body", 2)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")
	outerBody, innerHeader := bodies[0], headers[1]

	// The outer body no longer runs straight into the inner header: the short
	// circuit is between them.
	cfgFidelityAssertNoEdge(t, fn, outerBody.ID, innerHeader.ID)
	cfgFidelityAssertEdge(t, fn, join.ID, innerHeader.ID)
	cfgFidelityAssertEdge(t, fn, outerBody.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
