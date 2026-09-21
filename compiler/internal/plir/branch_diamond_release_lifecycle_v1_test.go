package plir

import (
	"sort"
	"strings"
	"testing"
)

// branchDiamondProgram is the smallest function no earlier proof reaches: the
// owner is born before the branch, so it is live on the edge into both arms,
// and each arm releases it.
const branchDiamondProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(16)
    a[0] = 7
    if flag:
        var x: Int = a[0]
        drop(a)
    else:
        drop(a)
    return 0
`

// branchDiamondEarlyReturnProgram pairs a release before an early return with
// the release on the path that falls through. The two are alternatives just as
// the arms of a diamond are, but only one of them is written inside the branch.
const branchDiamondEarlyReturnProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(16)
    a[0] = 7
    if flag:
        drop(a)
        return 0
    drop(a)
    return 0
`

// branchDiamondThrowingProgram is the same diamond in a frame that can unwind.
// The window check exists for a call that leaves without taking a CFG edge, and
// only a frame declaring a throws type may hold one: measured at the call site,
// a bare call to a throwing function is refused with "call to throwing function
// 'f' requires try", and `try` outside a throwing function with "try is only
// allowed in throwing functions". So the refusal has to be asked here, and the
// admission of the same splice in `main` asked of the fixture above.
const branchDiamondThrowingProgram = `
enum Boom:
    case bad

func run(flag: Bool) -> Int throws Boom
uses alloc, mem:
    var a: []u8 = core.make_u8(16)
    a[0] = 7
    if flag:
        var x: Int = a[0]
        drop(a)
    else:
        drop(a)
    return 0

func main() -> Int:
    return 0
`

// branchDiamondHandOffProgram is the constructor: guard the argument, allocate
// on the path that always runs, pack the result and hand it out. Nothing in
// `tree_init` is released, so the diamond's two questions are asked of the
// hand-off instead -- and `stride()` sits in the window between the allocation
// and the return, which is why a call that cannot unwind has to be admitted.
const branchDiamondHandOffProgram = `
struct Tree:
    storage: []i32
    len: Int

func stride() -> Int:
    return 4

func tree_init(capacity: Int) -> Tree
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    let storage: []i32 = core.make_i32(safe * stride())
    return Tree(storage: storage, len: 0)

func main() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(4)
    return tree.len + tree.storage.len - 16
`

// The proof has to accept the shape it exists for, and no earlier proof may be
// what accepts it, or every rejection below would pass for the wrong reason.
func TestCanonicalBranchDiamondProofAcceptsACrossEdgeOwner(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
	}{
		{name: "both arms release", source: branchDiamondProgram},
		{name: "early return releases", source: branchDiamondEarlyReturnProgram},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := findFunction(t, blockLocalProgram(t, tc.source), "main")
			if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(fn); err != nil {
				t.Fatalf("the branch proof rejected its own shape: %v", err)
			}
			if !ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1(fn) {
				t.Fatal("ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1 = false")
			}
			if releaseLifecycleIsStraightLine(fn) {
				t.Fatal("the fixture is straight-line, so it proves nothing")
			}
			if verifyCanonicalBlockLocalReleaseLifecycleV1(fn) == nil {
				t.Fatal("the block-local proof accepted the fixture")
			}
			if verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil {
				t.Fatal("the loop-local proof accepted the fixture")
			}
		})
	}
}

// An arm that does not release leaves the allocation live at the join and then
// at the exit. This is the shape that compiled only because the quarantine hid
// it, and it must be the proof that refuses it now.
func TestCanonicalBranchDiamondProofRejectsAnUnreleasedArm(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, branchDiamondProgram), "main")
	leaked := removeOneArmRelease(t, fn)
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(leaked)
	if err == nil {
		t.Fatal("the proof accepted an arm that never releases")
	}
	if !strings.Contains(err.Error(), "with no release, so that path leaks") {
		t.Fatalf("error = %q, want the leak rejection", err)
	}
}

// A release both arms reach is a release that runs twice on one of them. The
// birth is the only thing that makes a second release legitimate, and it is
// upstream of the join rather than between the two.
func TestCanonicalBranchDiamondProofRejectsASecondReleaseAtTheJoin(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, branchDiamondProgram), "main")
	doubled := moveOneArmReleaseToTheJoin(t, fn)
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(doubled)
	if err == nil {
		t.Fatal("the proof accepted a path that releases twice")
	}
	if !strings.Contains(err.Error(), "so that path releases twice") {
		t.Fatalf("error = %q, want the double-release rejection", err)
	}
}

// Reachability only describes the program while every operation between the
// birth and the releases falls through to the next one. A call can throw, and
// unwinding skips every release the CFG says is downstream -- in a frame that
// can unwind at all.
func TestCanonicalBranchDiamondProofRejectsASkippableWindow(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, branchDiamondThrowingProgram), "run")
	spliced := spliceOperationAfterBirth(t, fn, OpCall, "spliced_call")
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(spliced)
	if err == nil {
		t.Fatal("the proof accepted a call between the birth and the releases")
	}
	if !strings.Contains(err.Error(), "window can be skipped by call") {
		t.Fatalf("error = %q, want the skippable-window rejection", err)
	}
	// The same splice with an inert opcode must still be accepted, so the
	// rejection above is about the opcode and not about the splice.
	inert := spliceOperationAfterBirth(t, fn, OpAssign, "spliced_assign")
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(inert); err != nil {
		t.Fatalf("an inert splice was rejected: %v", err)
	}
	// And the fixture itself, unspliced, must still be accepted, so the
	// rejection is about the call and not about the throws declaration.
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("the throwing fixture was rejected unspliced: %v", err)
	}
}

// The same splice in a frame that cannot unwind is admitted. This is what lets
// a constructor call a helper between allocating and handing the result out:
// `BlockTree(storage: s, root_id: tree_none(), ...)` is two calls in the
// window, and neither can leave the frame by a route the CFG does not draw.
func TestCanonicalBranchDiamondProofAdmitsACallThatCannotUnwind(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, branchDiamondProgram), "main")
	if !canonicalBranchDiamondNoUnwindV1(fn) {
		t.Fatal("canonicalBranchDiamondNoUnwindV1 = false for a frame with no throws")
	}
	spliced := spliceOperationAfterBirth(t, fn, OpCall, "spliced_call")
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(spliced); err != nil {
		t.Fatalf("the proof rejected a call that cannot unwind: %v", err)
	}
	// The throwing twin is the control: same splice, same shape, and the one
	// difference is the declaration that makes an unwind possible.
	throwing := findFunction(
		t,
		blockLocalProgram(t, branchDiamondThrowingProgram),
		"run",
	)
	if canonicalBranchDiamondNoUnwindV1(throwing) {
		t.Fatal("canonicalBranchDiamondNoUnwindV1 = true for a throwing frame")
	}
	// A missing summary answers no, so an absent fact never widens the window.
	throwing.Summary = nil
	if canonicalBranchDiamondNoUnwindV1(throwing) {
		t.Fatal("canonicalBranchDiamondNoUnwindV1 = true with no summary")
	}
}

// A placeholder for an unexpanded region means the CFG does not yet describe
// the program, and every question this proof asks is asked of the CFG.
func TestCanonicalBranchDiamondProofRejectsUnmaterializedControlFlow(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, branchDiamondProgram), "main")
	spliced := spliceOperationAfterBirth(
		t,
		fn,
		OpControlFlowBoundary,
		"spliced_boundary",
	)
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(spliced)
	if err == nil {
		t.Fatal("the proof accepted an unexpanded region")
	}
	if !strings.Contains(err.Error(), "unmaterialized control flow") {
		t.Fatalf("error = %q, want the unmaterialized CFG rejection", err)
	}
}

// The proof closes an allocation. A producer that is not one means the storage
// arrived from elsewhere, which is a transfer this proof says nothing about.
func TestCanonicalBranchDiamondProofRejectsANonAllocationBirth(t *testing.T) {
	fn := findFunction(t, blockLocalProgram(t, branchDiamondProgram), "main")
	rebirthed := retypeAllocationBirth(t, fn, OpCall)
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(rebirthed)
	if err == nil {
		t.Fatal("the proof accepted a birth that is not an allocation")
	}
	if !strings.Contains(err.Error(), "is not born by an allocation") {
		t.Fatalf("error = %q, want the non-allocation birth rejection", err)
	}
}

// The inert classification is the load-bearing half of the reachability
// argument and the half a future opcode can silently invalidate. This pins
// every opcode PLIR has today, and pins the default arm with a kind that does
// not exist, so an unclassified addition is denied rather than admitted.
func TestCanonicalBranchDiamondInertOpcodeClassification(t *testing.T) {
	inert := map[OperationKind]bool{
		OpAllocIntent:         true,
		OpAggregate:           true,
		OpAssign:              true,
		OpClosure:             true,
		OpForSlice:            true,
		OpGlobalStore:         true,
		OpGuard:               true,
		OpIndexLoad:           true,
		OpIndexStore:          true,
		OpPrint:               true,
		OpRelease:             true,
		OpSliceWindow:         true,
		OpActorSend:           false,
		OpCall:                false,
		OpControlFlowBoundary: false,
		OpReturn:              false,
		OpThrow:               false,
		OpUnsafe:              false,
	}
	for kind, want := range inert {
		if got := canonicalBranchDiamondInertOpcodeV1(kind); got != want {
			t.Errorf(
				"canonicalBranchDiamondInertOpcodeV1(%q) = %t, want %t",
				kind, got, want,
			)
		}
	}
	// A guard and a for_slice are the two opcodes this proof admits and the
	// block-local proof does not. Both branch, and both branches are edges the
	// CFG already draws -- which is a fact about walking between blocks, and so
	// means nothing to a proof whose whole window is inside one. The block-local
	// list is therefore not stale for omitting them, and these two assertions
	// say so rather than leaving the difference to be rediscovered.
	if canonicalBlockLocalInertOpcodeV1(OpGuard) {
		t.Fatal("the block-local proof admits a guard, so the pin above is stale")
	}
	if canonicalBlockLocalInertOpcodeV1(OpForSlice) {
		t.Fatal("the block-local proof admits a for_slice, so the pin above is stale")
	}
	if canonicalBranchDiamondInertOpcodeV1(OperationKind("opcode_added_later")) {
		t.Fatal("an unclassified opcode was treated as inert")
	}
}

// branchDiamondReleaseIDs returns the release operations that drop a binding,
// ordered by identity so a mutation below picks the same one every run.
func branchDiamondReleaseIDs(t *testing.T, fn Function) []string {
	t.Helper()
	ids := []string(nil)
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseDrop {
				ids = append(ids, op.ID)
				break
			}
		}
	}
	if len(ids) != 2 {
		t.Fatalf("fixture has %d releases, want exactly 2", len(ids))
	}
	sort.Strings(ids)
	return ids
}

// removeOneArmRelease deletes the first of the two releases outright, so one
// arm of the diamond carries the owner to the join and out of the function.
func removeOneArmRelease(t *testing.T, fn Function) Function {
	t.Helper()
	target := branchDiamondReleaseIDs(t, fn)[0]
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID != target {
			ops = append(ops, op)
		}
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		kept := make([]string, 0, len(block.Ops))
		for _, opID := range block.Ops {
			if opID != target {
				kept = append(kept, opID)
			}
		}
		block.Ops = kept
		blocks = append(blocks, block)
	}
	fn.Ops = ops
	fn.Blocks = blocks
	return fn
}

// moveOneArmReleaseToTheJoin relocates the first release into the block both
// arms fall through to, leaving the other arm's release where it is.
func moveOneArmReleaseToTheJoin(t *testing.T, fn Function) Function {
	t.Helper()
	target := branchDiamondReleaseIDs(t, fn)[0]
	join := ""
	for _, block := range fn.Blocks {
		if block.Kind == "if_join" {
			join = block.ID
		}
	}
	if join == "" {
		t.Fatalf("function %s has no branch join", fn.Name)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		kept := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			if opID != target {
				kept = append(kept, opID)
			}
		}
		if block.ID == join {
			kept = append([]string{target}, kept...)
		}
		block.Ops = kept
		blocks = append(blocks, block)
	}
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == target {
			op.Block = join
		}
		ops = append(ops, op)
	}
	fn.Blocks = blocks
	fn.Ops = ops
	return fn
}

// spliceOperationAfterBirth inserts one operation of the given kind directly
// after the allocation, which puts it in the window on every path to every
// release. The operation mentions no value, so only its opcode can be objected
// to.
func spliceOperationAfterBirth(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	birth := ""
	host := ""
	for _, op := range fn.Ops {
		if op.Kind != OpAllocIntent {
			continue
		}
		if birth != "" {
			t.Fatalf("fixture has more than one allocation")
		}
		birth = op.ID
		host = op.Block
	}
	if birth == "" || host == "" {
		t.Fatalf("fixture has no placed allocation")
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block.ID != host {
			blocks = append(blocks, block)
			continue
		}
		spliced := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			spliced = append(spliced, opID)
			if opID == birth {
				spliced = append(spliced, id)
			}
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

// A binding handed out rather than released is the constructor's lifecycle, and
// it reaches this proof for the same reason a released one does: the birth and
// the exit sit in different blocks, so only reachability can say the allocation
// is made once and given away once.
func TestCanonicalBranchDiamondProofAcceptsAHandOff(t *testing.T) {
	fn := findFunction(
		t,
		blockLocalProgram(t, branchDiamondHandOffProgram),
		"tree_init",
	)
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("binding count = %d, want 1", len(fn.ReleaseBindings))
	}
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(fn); err != nil {
		t.Fatalf("the branch proof rejected a hand-off: %v", err)
	}
	if releaseLifecycleIsStraightLine(fn) {
		t.Fatal("the fixture is straight-line, so it proves nothing")
	}
	if verifyCanonicalBlockLocalReleaseLifecycleV1(fn) == nil {
		t.Fatal("the block-local proof accepted the fixture")
	}
	if verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil {
		t.Fatal("the loop-local proof accepted the fixture")
	}
	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// A binding that both releases and hands out frees storage on one path and
// gives the same storage away on another. Nothing here can say whether the
// value returned on the freeing path is the freed one, so it is refused.
func TestCanonicalBranchDiamondProofRejectsAMixedEnding(t *testing.T) {
	fn := findFunction(
		t,
		blockLocalProgram(t, branchDiamondHandOffProgram),
		"tree_init",
	)
	mixed := spliceDropUseAfterBirth(t, fn, "spliced_release")
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(mixed)
	if err == nil {
		t.Fatal("the proof accepted a binding that releases and hands out")
	}
	if !strings.Contains(err.Error(), "both releases and hands out") {
		t.Fatalf("error = %q, want the mixed-ending rejection", err)
	}
}

// Lowering writes a hand-off only at a return, a throw or an assignment. A
// hand-off anywhere else is a claim this proof cannot place, so it is refused
// by the site rather than carried into the reachability walk.
func TestCanonicalBranchDiamondProofRejectsAHandOffAtAnOddSite(t *testing.T) {
	fn := findFunction(
		t,
		blockLocalProgram(t, branchDiamondHandOffProgram),
		"tree_init",
	)
	moved := moveHandOffTo(t, fn, OpPrint, "spliced_print")
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(moved)
	if err == nil {
		t.Fatal("the proof accepted a hand-off at a print")
	}
	if !strings.Contains(err.Error(), "hands out at a print") {
		t.Fatalf("error = %q, want the hand-off site rejection", err)
	}
	// An assignment is one of the three, so the same move must be accepted
	// there: the rejection above is about the site and not about the move.
	assigned := moveHandOffTo(t, fn, OpAssign, "spliced_assign_handoff")
	if err := verifyCanonicalBranchDiamondReleaseLifecycleV1(assigned); err != nil {
		t.Fatalf("the proof rejected a hand-off at an assignment: %v", err)
	}
}

// With the hand-off gone the binding is born and never ends, which is the leak
// the first question asks about -- and the diagnostic has to say hand-off,
// because there is no release in this frame to look for.
func TestCanonicalBranchDiamondProofRejectsADroppedHandOff(t *testing.T) {
	fn := findFunction(
		t,
		blockLocalProgram(t, branchDiamondHandOffProgram),
		"tree_init",
	)
	stripped := removeHandOff(t, fn)
	err := verifyCanonicalBranchDiamondReleaseLifecycleV1(stripped)
	if err == nil {
		t.Fatal("the proof accepted a binding that never ends")
	}
	if !strings.Contains(err.Error(), "must have a produce and a release or hand-off") {
		t.Fatalf("error = %q, want the missing-ending rejection", err)
	}
}

// handOffBinding is the fixture's single binding, named once so the mutations
// below cannot disagree about which one they are changing.
func handOffBinding(t *testing.T, fn Function) ReleaseBindingV1 {
	t.Helper()
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("fixture has %d bindings, want 1", len(fn.ReleaseBindings))
	}
	return fn.ReleaseBindings[0]
}

// takeHandOff removes the binding's hand-off from whatever operation carries
// it and reports the use and the block it stood in.
func takeHandOff(
	t *testing.T,
	fn Function,
	bindingID string,
) (Function, ReleaseUseV1, string) {
	t.Helper()
	taken := ReleaseUseV1{}
	host := ""
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		kept := make([]ReleaseUseV1, 0, len(op.ReleaseUses))
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseTransfer && use.BindingID == bindingID {
				taken = use
				host = op.Block
				continue
			}
			kept = append(kept, use)
		}
		op.ReleaseUses = kept
		ops = append(ops, op)
	}
	if host == "" {
		t.Fatal("fixture has no hand-off")
	}
	fn.Ops = ops
	return fn, taken, host
}

// removeHandOff leaves the binding with a birth and nothing that ends it.
func removeHandOff(t *testing.T, fn Function) Function {
	t.Helper()
	stripped, _, _ := takeHandOff(t, fn, handOffBinding(t, fn).ID)
	return stripped
}

// moveHandOffTo puts the binding's hand-off on a freshly spliced operation of
// the given kind, so the site rule is measured on the site alone.
func moveHandOffTo(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	binding := handOffBinding(t, fn)
	fn, use, host := takeHandOff(t, fn, binding.ID)
	fn.Ops = append(fn.Ops, Operation{
		ID:          id,
		Kind:        kind,
		Block:       host,
		Inputs:      []string{binding.ValueID},
		ReleaseUses: []ReleaseUseV1{use},
	})
	return spliceIDBeforeTerminator(t, fn, host, id)
}

// spliceDropUseAfterBirth adds a release of the same binding, so a frame that
// hands out also releases.
func spliceDropUseAfterBirth(t *testing.T, fn Function, id string) Function {
	t.Helper()
	binding := handOffBinding(t, fn)
	host := ""
	for _, op := range fn.Ops {
		if op.Kind == OpAllocIntent && op.Block != "" {
			host = op.Block
		}
	}
	if host == "" {
		t.Fatal("fixture has no placed allocation")
	}
	fn.Ops = append(fn.Ops, Operation{
		ID:     id,
		Kind:   OpRelease,
		Block:  host,
		Inputs: []string{binding.ValueID},
		ReleaseUses: []ReleaseUseV1{{
			Role:         ReleaseUseDrop,
			BindingID:    binding.ID,
			DescriptorID: binding.DescriptorID,
		}},
	})
	return spliceIDBeforeTerminator(t, fn, host, id)
}

// spliceIDBeforeTerminator places an operation id last but one in its block, so
// it stands after the birth and before whatever ends the block.
func spliceIDBeforeTerminator(
	t *testing.T,
	fn Function,
	blockID string,
	id string,
) Function {
	t.Helper()
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	placed := false
	for _, block := range fn.Blocks {
		if block.ID != blockID || len(block.Ops) == 0 {
			blocks = append(blocks, block)
			continue
		}
		cut := len(block.Ops) - 1
		spliced := make([]string, 0, len(block.Ops)+1)
		spliced = append(spliced, block.Ops[:cut]...)
		spliced = append(spliced, id)
		spliced = append(spliced, block.Ops[cut:]...)
		block.Ops = spliced
		blocks = append(blocks, block)
		placed = true
	}
	if !placed {
		t.Fatalf("block %q has no operations to splice into", blockID)
	}
	fn.Blocks = blocks
	return fn
}
