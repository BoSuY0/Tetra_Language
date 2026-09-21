package plir

import (
	"strings"
	"testing"
)

// blockLocalBranchProgram is the smallest function the block-local proof
// accepts and the loop proof does not: an owner born and released inside one
// arm of a branch nested in a loop.
const blockLocalBranchProgram = `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            a[0] = 5
            total = total + a[0]
            drop(a)
        index = index + 1
    return total - 10
`

func blockLocalProgram(t *testing.T, source string) *Program {
	t.Helper()
	prog, err := FromCheckedProgram(checkedProgram(t, source))
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	return prog
}

// The proof has to accept the shape it exists for, or every rejection below
// would pass for the wrong reason.
func TestCanonicalBlockLocalProofAcceptsABranchArmOwner(t *testing.T) {
	prog := blockLocalProgram(t, blockLocalBranchProgram)
	fn := findFunction(t, prog, "main")
	if err := verifyCanonicalBlockLocalReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("verifyCanonicalBlockLocalReleaseLifecycleV1 = %v, want nil", err)
	}
	if !ReleaseLifecycleHasCanonicalBlockLocalReleaseV1(fn) {
		t.Fatal("ReleaseLifecycleHasCanonicalBlockLocalReleaseV1 = false, want true")
	}
	// The loop proof must not be what accepted it: the whole point of the
	// block proof is the shapes the loop proof cannot reach.
	if verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil {
		t.Fatal("the loop proof accepted the fixture, so it proves nothing about the block proof")
	}
}

// An owner released in a block other than the one that produced it is live on
// at least one edge, which is exactly what this proof does not cover.
func TestCanonicalBlockLocalProofRejectsACrossBlockRelease(t *testing.T) {
	prog := blockLocalProgram(t, blockLocalBranchProgram)
	fn := findFunction(t, prog, "main")
	moved := moveReleaseAcrossBlocks(t, fn)
	err := verifyCanonicalBlockLocalReleaseLifecycleV1(moved)
	if err == nil {
		t.Fatal("verifyCanonicalBlockLocalReleaseLifecycleV1 = nil, want a cross-block rejection")
	}
	if !strings.Contains(err.Error(), "is not confined to one block") {
		t.Fatalf("error = %q, want the cross-block rejection", err)
	}
}

// The block argument only holds while nothing between the birth and the
// release can leave the block. A call is the ordinary way that happens, so an
// inserted call must take the function out of the proof even though it never
// touches the owner.
func TestCanonicalBlockLocalProofRejectsASkippableWindow(t *testing.T) {
	prog := blockLocalProgram(t, blockLocalBranchProgram)
	fn := findFunction(t, prog, "main")
	spliced := spliceOperationBeforeRelease(t, fn, OpCall, "spliced_call")
	err := verifyCanonicalBlockLocalReleaseLifecycleV1(spliced)
	if err == nil {
		t.Fatal("verifyCanonicalBlockLocalReleaseLifecycleV1 = nil, want a skippable-window rejection")
	}
	if !strings.Contains(err.Error(), "can be skipped by call") {
		t.Fatalf("error = %q, want the skippable-window rejection", err)
	}
	// An inert operation in the same position must still be accepted, so the
	// rejection above is about the opcode and not about the splice itself.
	inert := spliceOperationBeforeRelease(t, fn, OpAssign, "spliced_assign")
	if err := verifyCanonicalBlockLocalReleaseLifecycleV1(inert); err != nil {
		t.Fatalf("an inert splice was rejected: %v", err)
	}
}

// A placeholder for an unexpanded region makes a position inside a block
// meaningless, and the whole proof is positional.
func TestCanonicalBlockLocalProofRejectsUnmaterializedControlFlow(t *testing.T) {
	prog := blockLocalProgram(t, blockLocalBranchProgram)
	fn := findFunction(t, prog, "main")
	spliced := spliceOperationBeforeRelease(
		t,
		fn,
		OpControlFlowBoundary,
		"spliced_boundary",
	)
	err := verifyCanonicalBlockLocalReleaseLifecycleV1(spliced)
	if err == nil {
		t.Fatal("verifyCanonicalBlockLocalReleaseLifecycleV1 = nil, want an unmaterialized CFG rejection")
	}
	if !strings.Contains(err.Error(), "unmaterialized control flow") {
		t.Fatalf("error = %q, want the unmaterialized CFG rejection", err)
	}
}

// The proof reasons about an allocation born where it is released. A producer
// that is not an allocation means the storage came from somewhere else and this
// block only received it, so the binding is a transfer the proof cannot close.
func TestCanonicalBlockLocalProofRejectsANonAllocationBirth(t *testing.T) {
	prog := blockLocalProgram(t, blockLocalBranchProgram)
	fn := findFunction(t, prog, "main")
	rebirthed := retypeAllocationBirth(t, fn, OpCall)
	err := verifyCanonicalBlockLocalReleaseLifecycleV1(rebirthed)
	if err == nil {
		t.Fatal("the proof accepted a birth that is not an allocation")
	}
	if !strings.Contains(err.Error(), "is not born by an allocation") {
		t.Fatalf("error = %q, want the non-allocation birth rejection", err)
	}
}

// retypeAllocationBirth returns a copy of the function whose single
// alloc_intent operation carries the given opcode instead. Nothing else moves,
// so a rejection can only be about the producer's kind.
func retypeAllocationBirth(t *testing.T, fn Function, kind OperationKind) Function {
	t.Helper()
	copied := fn
	copied.Ops = append([]Operation(nil), fn.Ops...)
	births := 0
	for index := range copied.Ops {
		if copied.Ops[index].Kind != OpAllocIntent {
			continue
		}
		copied.Ops[index].Kind = kind
		births++
	}
	if births != 1 {
		t.Fatalf("fixture has %d alloc_intent operations, want exactly 1", births)
	}
	return copied
}

// The inert classification is the load-bearing half of the block argument, and
// it is the half a future opcode can silently invalidate. This pins every
// opcode PLIR has today, and pins the default arm with a kind that does not
// exist, so an unclassified addition is denied rather than admitted.
func TestCanonicalBlockLocalInertOpcodeClassification(t *testing.T) {
	inert := map[OperationKind]bool{
		OpAllocIntent:         true,
		OpAggregate:           true,
		OpAssign:              true,
		OpClosure:             true,
		OpGlobalStore:         true,
		OpIndexLoad:           true,
		OpIndexStore:          true,
		OpPrint:               true,
		OpRelease:             true,
		OpSliceWindow:         true,
		OpActorSend:           false,
		OpCall:                false,
		OpControlFlowBoundary: false,
		OpForSlice:            false,
		OpGuard:               false,
		OpReturn:              false,
		OpThrow:               false,
		OpUnsafe:              false,
	}
	for kind, want := range inert {
		if got := canonicalBlockLocalInertOpcodeV1(kind); got != want {
			t.Errorf("canonicalBlockLocalInertOpcodeV1(%q) = %t, want %t", kind, got, want)
		}
	}
	if canonicalBlockLocalInertOpcodeV1(OperationKind("opcode_added_later")) {
		t.Fatal("an unclassified opcode was treated as inert")
	}
}

// moveReleaseAcrossBlocks relocates the release operation into the function's
// entry block, leaving the produce where it is.
func moveReleaseAcrossBlocks(t *testing.T, fn Function) Function {
	t.Helper()
	releaseID := blockLocalSingleReleaseID(t, fn)
	target := ""
	for _, block := range fn.Blocks {
		if block.Entry {
			target = block.ID
		}
	}
	if target == "" {
		t.Fatalf("function %s has no entry block", fn.Name)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		kept := make([]string, 0, len(block.Ops))
		for _, opID := range block.Ops {
			if opID != releaseID {
				kept = append(kept, opID)
			}
		}
		if block.ID == target {
			kept = append([]string{releaseID}, kept...)
		}
		block.Ops = kept
		blocks = append(blocks, block)
	}
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == releaseID {
			op.Block = target
		}
		ops = append(ops, op)
	}
	fn.Blocks = blocks
	fn.Ops = ops
	return fn
}

// spliceOperationBeforeRelease inserts one operation of the given kind into the
// release's own block, immediately before the release. The operation mentions
// no value, so only its opcode can make the proof object.
func spliceOperationBeforeRelease(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	releaseID := blockLocalSingleReleaseID(t, fn)
	host := ""
	for _, op := range fn.Ops {
		if op.ID == releaseID {
			host = op.Block
		}
	}
	if host == "" {
		t.Fatalf("release %q has no block", releaseID)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block.ID != host {
			blocks = append(blocks, block)
			continue
		}
		spliced := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			if opID == releaseID {
				spliced = append(spliced, id)
			}
			spliced = append(spliced, opID)
		}
		block.Ops = spliced
		blocks = append(blocks, block)
	}
	fn.Blocks = blocks
	fn.Ops = append(
		append([]Operation(nil), fn.Ops...),
		Operation{ID: id, Kind: kind, Block: host},
	)
	return fn
}

func blockLocalSingleReleaseID(t *testing.T, fn Function) string {
	t.Helper()
	releaseID := ""
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role != ReleaseUseDrop {
				continue
			}
			if releaseID != "" && releaseID != op.ID {
				t.Fatalf("function %s has more than one release", fn.Name)
			}
			releaseID = op.ID
		}
	}
	if releaseID == "" {
		t.Fatalf("function %s has no release", fn.Name)
	}
	return releaseID
}
