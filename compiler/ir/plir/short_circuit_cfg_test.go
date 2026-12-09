package plir

import (
	"testing"
)

// `&&` and `||` are the one construct whose CFG was wrong rather than missing.
// Every other shape the builder learned to draw had stood behind an opaque
// boundary operation, which is a refusal to describe control flow. Short
// circuit had no boundary: both operands were walked into one block, in order,
// which is a description, and a false one. Lowering emits a jump over the
// right operand, so the right operand is conditional in the emitted code and
// was unconditional in the proof.
//
// These tests pin the edges that replaced that. The shape is deliberately the
// one an `if` with no `else` draws: the block the left operand ends in goes
// both to the right operand's block and to the join.

// cfgShortCircuitOperands is the preamble every test below shares: three plain
// locals, so a test can compose them without an allocation, a call or an
// effect declaration getting in the way of what is being asserted.
const cfgShortCircuitOperands = `    let p: Bool = true
    let q: Bool = false
    let r: Bool = true
`

func TestShortCircuitAndMaterializesItsSkipEdge(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
`+cfgShortCircuitOperands+`    let both: Bool = p && q
    if both:
        return 1
    return 0
`)
	cfgAssertNoBoundary(t, fn)
	rhs := cfgFidelityOnlyBlockOfKind(t, fn, "and_rhs")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")

	// The two exits of the test: the right operand, and the join it is
	// skipped to. Both have to be there -- with only the first, the walk
	// claims the right operand always runs, which is the bug this replaced;
	// with only the second, it claims it never does.
	cfgFidelityAssertEdge(t, fn, "entry", rhs.ID)
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)
	cfgFidelityAssertEdge(t, fn, rhs.ID, join.ID)

	// The right operand is not on the path to itself, and the join does not
	// go back into the operand it joined.
	cfgFidelityAssertNoEdge(t, fn, join.ID, rhs.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// `||` skips on true where `&&` skips on false, and that difference is not in
// the CFG: which value took which edge is a fact about the operands, and the
// release proofs ask only whether every path through the expression reaches
// the join. So the two operators draw the same graph under different names,
// and the names are what let a reader of a dump tell them apart.
func TestShortCircuitOrDrawsTheSameShape(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
`+cfgShortCircuitOperands+`    let either: Bool = p || q
    if either:
        return 1
    return 0
`)
	cfgAssertNoBoundary(t, fn)
	cfgAssertBlockCount(t, fn, "and_rhs", 0)
	cfgAssertBlockCount(t, fn, "and_join", 0)
	rhs := cfgFidelityOnlyBlockOfKind(t, fn, "or_rhs")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "or_join")

	cfgFidelityAssertEdge(t, fn, "entry", rhs.ID)
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)
	cfgFidelityAssertEdge(t, fn, rhs.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// `p && q && r` parses as `(p && q) && r`, so the outer operator's left
// operand is itself a branch. The walker reads its test out of b.current
// rather than out of the block it started in, which is what makes the second
// test sit in the first join instead of in the entry block.
func TestNestedShortCircuitChainsItsJoins(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
`+cfgShortCircuitOperands+`    let all: Bool = p && q && r
    if all:
        return 1
    return 0
`)
	cfgAssertNoBoundary(t, fn)
	rhs := cfgAssertBlockCount(t, fn, "and_rhs", 2)
	joins := cfgAssertBlockCount(t, fn, "and_join", 2)

	// The inner short circuit is the one written first, so its blocks are
	// numbered first. Its join is where the outer test runs.
	cfgFidelityAssertEdge(t, fn, "entry", rhs[0].ID)
	cfgFidelityAssertEdge(t, fn, "entry", joins[0].ID)
	cfgFidelityAssertEdge(t, fn, rhs[0].ID, joins[0].ID)
	cfgFidelityAssertEdge(t, fn, joins[0].ID, rhs[1].ID)
	cfgFidelityAssertEdge(t, fn, joins[0].ID, joins[1].ID)
	cfgFidelityAssertEdge(t, fn, rhs[1].ID, joins[1].ID)

	// The outer test is not in the entry block, which is the whole point of
	// reading it from b.current.
	cfgFidelityAssertNoEdge(t, fn, "entry", rhs[1].ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// The left operand's test is an operation, not only an edge, and it is the
// last thing its block does. A proof that reasons about what may sit between
// two points in a block reads that position, so it is pinned here rather than
// left to follow from the edges.
func TestShortCircuitTestIsTheLastOperationOfItsBlock(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
`+cfgShortCircuitOperands+`    let both: Bool = p && q
    if both:
        return 1
    return 0
`)
	entry := cfgFidelityBlock(t, fn, "entry")
	if len(entry.Ops) == 0 {
		t.Fatalf("entry block has no operations: %s", cfgFidelityBlockIDs(fn))
	}
	last := entry.Ops[len(entry.Ops)-1]
	for _, op := range fn.Ops {
		if op.ID != last {
			continue
		}
		if op.Kind != OpGuard {
			t.Fatalf("last op of entry is %q, want %q", op.Kind, OpGuard)
		}
		if op.Note != "p" {
			t.Fatalf("short-circuit guard note = %q, want %q", op.Note, "p")
		}
		return
	}
	t.Fatalf("entry's last op %q is not in fn.Ops", last)
}

// A short circuit inside an `if` condition rejoins before the `if` tests
// anything, so the branch leaves from the short-circuit join and not from the
// entry block. That is the fact the release quarantine was widened on: the
// condition still ends in exactly one block.
func TestShortCircuitInAnIfConditionPrecedesTheBranch(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
`+cfgShortCircuitOperands+`    if p && q:
        return 1
    return 0
`)
	cfgAssertNoBoundary(t, fn)
	rhs := cfgFidelityOnlyBlockOfKind(t, fn, "and_rhs")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	ifJoin := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertEdge(t, fn, "entry", rhs.ID)
	cfgFidelityAssertEdge(t, fn, "entry", join.ID)
	cfgFidelityAssertEdge(t, fn, rhs.ID, join.ID)

	// The branch leaves from the join of the condition.
	cfgFidelityAssertEdge(t, fn, join.ID, then.ID)
	cfgFidelityAssertEdge(t, fn, join.ID, ifJoin.ID)
	cfgFidelityAssertNoEdge(t, fn, "entry", then.ID)
	cfgFidelityAssertNoEdge(t, fn, "entry", ifJoin.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// A while condition is walked in the header, so a short circuit there splits
// the header and leaves the loop's own test in the short-circuit join. The
// backedge still targets the header, because that is where the condition
// starts over -- both of its operands, not just the second.
//
// The loop's own guard therefore sits in a different block from the header.
// Neither loop release proof minds: both read the body as a statement list,
// and neither asks the header to carry the test as one of its own operations.
func TestShortCircuitInAWhileConditionSplitsTheHeader(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var i: Int = 0
    let ok: Bool = true
    while i < 3 && ok:
        i = i + 1
    return i
`)
	cfgAssertNoBoundary(t, fn)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "while_header")
	rhs := cfgFidelityOnlyBlockOfKind(t, fn, "and_rhs")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "and_join")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "while_body")
	after := cfgFidelityOnlyBlockOfKind(t, fn, "while_after")

	cfgFidelityAssertEdge(t, fn, header.ID, rhs.ID)
	cfgFidelityAssertEdge(t, fn, header.ID, join.ID)
	cfgFidelityAssertEdge(t, fn, rhs.ID, join.ID)
	cfgFidelityAssertEdge(t, fn, join.ID, body.ID)
	cfgFidelityAssertEdge(t, fn, join.ID, after.ID)
	cfgFidelityAssertEdge(t, fn, body.ID, header.ID)

	// The loop does not re-enter at the join, which would skip the first
	// operand on every iteration after the first.
	cfgFidelityAssertNoEdge(t, fn, body.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
