package plir

import (
	"strings"
	"testing"
)

// Allocate a buffer, read it with a range loop, free it. The semantics scan
// refused the shape and so did this proof, for different reasons written years
// apart: the scan refused any mention of the owner before a loop body, and the
// inert opcode list here refused for_slice as a region the CFG had not
// expanded. The CFG expanded it some slices ago -- canonicalBranchDiamond
// MaterializedCFGV1 stopped rejecting it then -- and the opcode list had not
// caught up.
//
// These tests pin what the proof now rests on: a materialized for loop whose
// header has both its edges, a release after it that every path reaches, and a
// window whose only non-trivial occupant is the loop step itself.

// iteratedOwnerProgram is the archetype: born in the entry block, read once per
// element, released after the loop.
const iteratedOwnerProgram = `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 3
    var total: Int = 0
    for v in xs:
        total = total + v
    drop(xs)
    return total - 3
`

// iteratedOwnerThrowingProgram is the same loop in a frame that can unwind.
// The window check refuses a call only where one could leave without taking a
// CFG edge, and a frame declaring no throws type may not hold such a call at
// all, so the refusal below is asked of this fixture.
const iteratedOwnerThrowingProgram = `
enum Boom:
    case bad

func run() -> Int throws Boom
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 3
    var total: Int = 0
    for v in xs:
        total = total + v
    drop(xs)
    return total - 3

func main() -> Int:
    return 0
`

func TestCanonicalBranchDiamondProofAcceptsAnIteratedOwner(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, iteratedOwnerProgram), "main")
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("verifyCanonicalBranchDiamondReleaseLifecycleV1 = %v, want nil", err)
	}
	if !ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1(fn) {
		t.Fatal("ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1 = false, want true")
	}

	// Neither other proof may be what accepted it, or these assertions would
	// say nothing about the branch proof.
	if verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil {
		t.Fatal("the loop proof accepted the fixture")
	}
	if verifyCanonicalBlockLocalReleaseLifecycleV1(fn) == nil {
		t.Fatal("the block-local proof accepted the fixture")
	}
	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// The reachability argument is only as good as the CFG it walks, so the shape
// of that CFG is asserted rather than assumed: a header with an edge into the
// body and an edge past the loop, a backedge out of the body, and the release
// in the block after the loop.
func TestIteratedOwnerReleaseSitsAfterAMaterializedLoop(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, iteratedOwnerProgram), "main")
	cfgAssertNoBoundary(t, fn)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "for_header")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "for_body")
	after := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")
	cfgFidelityAssertEdge(t, fn, "entry", header.ID)
	cfgFidelityAssertEdge(t, fn, header.ID, body.ID)
	cfgFidelityAssertEdge(t, fn, header.ID, after.ID)
	cfgFidelityAssertEdge(t, fn, body.ID, header.ID)
	cfgFidelityAssertNoEdge(t, fn, body.ID, after.ID)

	// The birth is in the entry block and the release is past the loop, which
	// is what takes this function out of the block-local proof and into this
	// one.
	birth, release := "", ""
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseProduce:
				birth = op.Block
			case ReleaseUseDrop:
				release = op.Block
			}
		}
	}
	if birth != "entry" {
		t.Fatalf("birth block = %q, want entry", birth)
	}
	if release != after.ID {
		t.Fatalf("release block = %q, want %q", release, after.ID)
	}

	// The loop step is the operation the widened list admits, and it is in the
	// header alone -- not in the window's own block, where it would have had
	// to answer to the block-local list instead.
	steps := 0
	for _, op := range fn.Ops {
		if op.Kind != OpForSlice {
			continue
		}
		steps++
		if op.Block != header.ID {
			t.Fatalf("for_slice %q is in %q, want the header", op.ID, op.Block)
		}
	}
	if steps != 1 {
		t.Fatalf("for_slice count = %d, want 1", steps)
	}
}

// Admitting the loop step did not admit everything that can sit between a birth
// and a release. A call in the same window is still refused, in the same
// function, so the difference is the opcode and not the fixture.
func TestIteratedOwnerWindowStillRejectsACall(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, iteratedOwnerProgram), "main")
	unwinding := findFunction(
		t,
		blockLocalProgram(t, iteratedOwnerThrowingProgram),
		"run",
	)
	spliced := spliceOperationAfterBirth(t, unwinding, OpCall, "spliced_call")
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(spliced)
	if err == nil {
		t.Fatal("the proof accepted a call in a window that spans a loop")
	}
	if !strings.Contains(err.Error(), "window can be skipped by call") {
		t.Fatalf("error = %q, want the skippable-window rejection", err)
	}
	boundary := spliceOperationAfterBirth(
		t,
		fn,
		OpControlFlowBoundary,
		"spliced_boundary",
	)
	err = verifyCanonicalBranchDiamondReleaseLifecycleV1(boundary)
	if err == nil {
		t.Fatal("the proof accepted an unexpanded region around a loop")
	}
	if !strings.Contains(err.Error(), "unmaterialized control flow") {
		t.Fatalf("error = %q, want the unmaterialized CFG rejection", err)
	}
}

// An owner born inside the loop body and released after it is a different shape
// and must stay refused: control reaches the birth again through the backedge,
// so the allocation of one iteration is stranded by the next. No such program
// can be written -- the local goes out of scope at the end of the body -- so
// the shape is built by moving the release out of the body, which is exactly
// the mistake a future lowering could make.
func TestOwnerBornInsideALoopBodyIsStillALeak(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, perIterationOwnerProgram), "main")
	after := cfgFidelityOnlyBlockOfKind(t, fn, "for_after")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "for_body")
	moved := moveReleaseToBlock(t, fn, body.ID, after.ID)
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(moved)
	if err == nil {
		t.Fatal("the proof accepted an owner stranded by a backedge")
	}
	if !strings.Contains(err.Error(), "so that path leaks") {
		t.Fatalf("error = %q, want the leak rejection", err)
	}
}

// moveReleaseToBlock relocates the single release operation of one block to the
// front of another, leaving its birth where it is.
func moveReleaseToBlock(t *testing.T, fn Function, from string, to string) Function {
	t.Helper()
	moving := ""
	for _, op := range fn.Ops {
		if op.Kind != OpRelease || op.Block != from {
			continue
		}
		if moving != "" {
			t.Fatalf("block %q holds more than one release", from)
		}
		moving = op.ID
	}
	if moving == "" {
		t.Fatalf("block %q holds no release", from)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		switch block.ID {
		case from:
			kept := make([]string, 0, len(block.Ops))
			for _, opID := range block.Ops {
				if opID != moving {
					kept = append(kept, opID)
				}
			}
			block.Ops = kept
		case to:
			block.Ops = append([]string{moving}, block.Ops...)
		}
		blocks = append(blocks, block)
	}
	fn.Blocks = blocks
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == moving {
			op.Block = to
		}
		ops = append(ops, op)
	}
	fn.Ops = ops
	return fn
}

// A second owner born and released inside the body, while the first is live
// across the whole loop, is the shape that puts both halves of this proof to
// work at once: the inner one is closed inside a block, the outer one across
// the loop, and neither may be confused for the other.
const perIterationOwnerProgram = `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for v in xs:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    drop(xs)
    return total - 12
`

func TestIteratedOwnerCoexistsWithAPerIterationOwner(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, perIterationOwnerProgram), "main")
	if len(fn.ReleaseBindings) != 2 {
		t.Fatalf("release bindings = %d, want 2", len(fn.ReleaseBindings))
	}
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("verifyCanonicalBranchDiamondReleaseLifecycleV1 = %v, want nil", err)
	}
	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}
