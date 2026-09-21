package plir

import (
	"errors"
	"sort"
	"strings"
	"testing"
)

// The PLIR control-flow graph is read by path-sensitive release proofs, so an
// edge it draws is a claim that the program can make that transfer. These
// tests pin the terminator-derived edges: a break leaves the loop, a continue
// re-enters the header, and a path that already returned draws nothing.

func cfgFidelityFunction(t *testing.T, src string) Function {
	t.Helper()

	checked := checkedProgram(t, src)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	return findFunction(t, prog, "main")
}

func cfgFidelityBlock(t *testing.T, fn Function, id string) BasicBlock {
	t.Helper()

	for _, block := range fn.Blocks {
		if block.ID == id {
			return block
		}
	}
	t.Fatalf("missing block %q in %s: %s", id, fn.Name, cfgFidelityBlockIDs(fn))
	return BasicBlock{}
}

func cfgFidelityOnlyBlockOfKind(t *testing.T, fn Function, kind string) BasicBlock {
	t.Helper()

	var found BasicBlock
	matches := 0
	for _, block := range fn.Blocks {
		if block.Kind != kind {
			continue
		}
		found = block
		matches++
	}
	if matches != 1 {
		t.Fatalf(
			"%s has %d blocks of kind %q, want exactly one: %s",
			fn.Name,
			matches,
			kind,
			cfgFidelityBlockIDs(fn),
		)
	}
	return found
}

func cfgFidelityBlockIDs(fn Function) string {
	ids := make([]string, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		ids = append(ids, block.ID+"("+block.Kind+")")
	}
	return strings.Join(ids, " ")
}

func cfgFidelityAssertEdge(t *testing.T, fn Function, from, to string) {
	t.Helper()

	source := cfgFidelityBlock(t, fn, from)
	if !containsString(source.Succs, to) {
		t.Fatalf("block %q succs = %v, want to contain %q", from, source.Succs, to)
	}
	target := cfgFidelityBlock(t, fn, to)
	if !containsString(target.Preds, from) {
		t.Fatalf("block %q preds = %v, want to contain %q", to, target.Preds, from)
	}
}

func cfgFidelityAssertNoEdge(t *testing.T, fn Function, from, to string) {
	t.Helper()

	source := cfgFidelityBlock(t, fn, from)
	if containsString(source.Succs, to) {
		t.Fatalf("block %q succs = %v, want no edge to %q", from, source.Succs, to)
	}
	target := cfgFidelityBlock(t, fn, to)
	if containsString(target.Preds, from) {
		t.Fatalf("block %q preds = %v, want no edge from %q", to, target.Preds, from)
	}
}

func TestWhileBreakEdgesToLoopExit(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var index: Int = 0
    while index < 8:
        if index == 3:
            break
        index = index + 1
    return index
`)
	after := cfgFidelityOnlyBlockOfKind(t, fn, "while_after")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertEdge(t, fn, then.ID, after.ID)
	// The break never reaches the statement after the if, so the structural
	// fallthrough to the join must be gone.
	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestWhileContinueEdgesToLoopHeader(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var index: Int = 0
    var total: Int = 0
    while index < 8:
        index = index + 1
        if index == 3:
            continue
        total = total + 1
    return total
`)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "while_header")
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertEdge(t, fn, then.ID, header.ID)
	// The statement after the if is skipped by the continue, so the join must
	// not claim the continue path as an incoming edge.
	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestNestedWhileBreakEdgesToInnermostLoopExit(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var outer: Int = 0
    var inner: Int = 0
    while outer < 4:
        inner = 0
        while inner < 4:
            if inner == 2:
                break
            inner = inner + 1
        outer = outer + 1
    return inner
`)
	// Block ids carry the creation order, so the inner loop is the second
	// while triple. Identify it by the header that the break's own if sits
	// under rather than by position.
	var headers, afters []string
	for _, block := range fn.Blocks {
		switch block.Kind {
		case "while_header":
			headers = append(headers, block.ID)
		case "while_after":
			afters = append(afters, block.ID)
		}
	}
	sort.Strings(headers)
	sort.Strings(afters)
	if len(headers) != 2 || len(afters) != 2 {
		t.Fatalf("want two while triples, got headers %v afters %v", headers, afters)
	}
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	innerAfter := afters[1]
	outerAfter := afters[0]

	cfgFidelityAssertEdge(t, fn, then.ID, innerAfter)
	cfgFidelityAssertNoEdge(t, fn, then.ID, outerAfter)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestWhileBodyReturnDropsLoopBackedge(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var index: Int = 0
    while index < 4:
        return 5
    return 6
`)
	header := cfgFidelityOnlyBlockOfKind(t, fn, "while_header")
	body := cfgFidelityOnlyBlockOfKind(t, fn, "while_body")

	// The body returns, so it performs no further iteration.
	cfgFidelityAssertNoEdge(t, fn, body.ID, header.ID)
	if len(body.Succs) != 0 {
		t.Fatalf("while body succs = %v, want none", body.Succs)
	}
	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestIfThenReturnDropsJoinEdge(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var index: Int = 0
    if index == 0:
        return 7
    else:
        index = index + 1
    return index
`)
	then := cfgFidelityOnlyBlockOfKind(t, fn, "if_then")
	els := cfgFidelityOnlyBlockOfKind(t, fn, "if_else")
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")

	cfgFidelityAssertNoEdge(t, fn, then.ID, join.ID)
	// The branch that falls through keeps its edge.
	cfgFidelityAssertEdge(t, fn, els.ID, join.ID)

	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

func TestIfBothBranchesReturnLeaveJoinWithoutIncomingEdges(t *testing.T) {
	fn := cfgFidelityFunction(t, `
func main() -> Int:
    var index: Int = 0
    if index == 0:
        return 7
    else:
        return 8
`)
	join := cfgFidelityOnlyBlockOfKind(t, fn, "if_join")
	if len(join.Preds) != 0 {
		t.Fatalf("if join preds = %v, want none", join.Preds)
	}
	// The builder materializes the join before it walks the branches, so this
	// dead continuation survives. verifyCFG admits it, and only it.
	if err := VerifyFunction(fn); err != nil {
		t.Fatalf("VerifyFunction: %v", err)
	}
}

// verifyCFG is the structural gate every later proof reads through, so its
// rejections are pinned against hand-built graphs rather than compiled source.

func cfgFidelityVerifyError(t *testing.T, fn Function) string {
	t.Helper()

	_, _, err := verifyCFG(fn)
	if err == nil {
		t.Fatalf("verifyCFG(%s) = nil, want a structural rejection", fn.Name)
	}
	return err.Error()
}

func TestVerifyCFGRejectsAsymmetricSuccessor(t *testing.T) {
	fn := Function{
		Name: "asymmetric_succ",
		Blocks: []BasicBlock{
			{ID: "entry", Kind: "entry", Entry: true, Succs: []string{"body"}},
			{ID: "body", Kind: "body"},
		},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "does not list it as a predecessor") {
		t.Fatalf("verifyCFG error = %q, want an asymmetric successor rejection", got)
	}
}

func TestVerifyCFGRejectsAsymmetricPredecessor(t *testing.T) {
	fn := Function{
		Name: "asymmetric_pred",
		Blocks: []BasicBlock{
			{ID: "entry", Kind: "entry", Entry: true},
			{ID: "body", Kind: "body", Preds: []string{"entry"}},
		},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "does not list it as a successor") {
		t.Fatalf("verifyCFG error = %q, want an asymmetric predecessor rejection", got)
	}
}

func TestVerifyCFGRejectsSecondEntryBlock(t *testing.T) {
	fn := Function{
		Name: "two_entries",
		Blocks: []BasicBlock{
			{ID: "entry", Kind: "entry", Entry: true, Succs: []string{"body"}},
			{ID: "body", Kind: "body", Entry: true, Preds: []string{"entry"}},
		},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "want exactly one") {
		t.Fatalf("verifyCFG error = %q, want a duplicate entry rejection", got)
	}
}

func TestVerifyCFGRejectsMissingEntryBlock(t *testing.T) {
	fn := Function{
		Name: "no_entry",
		Blocks: []BasicBlock{
			{ID: "body", Kind: "body"},
		},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "has no entry block") {
		t.Fatalf("verifyCFG error = %q, want a missing entry rejection", got)
	}
}

func TestVerifyCFGRejectsEntryWithPredecessor(t *testing.T) {
	fn := Function{
		Name: "entry_with_pred",
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Preds: []string{"body"},
				Succs: []string{"body"},
			},
			{
				ID:    "body",
				Kind:  "body",
				Preds: []string{"entry"},
				Succs: []string{"entry"},
			},
		},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "entry block \"entry\" has predecessor") {
		t.Fatalf("verifyCFG error = %q, want an entry predecessor rejection", got)
	}
}

func TestVerifyCFGRejectsUnreachableBlock(t *testing.T) {
	// An orphan pair: neither block has a path from entry, and neither is a
	// dead continuation root, because each has the other as a predecessor.
	fn := Function{
		Name: "unreachable_cycle",
		Blocks: []BasicBlock{
			{ID: "entry", Kind: "entry", Entry: true},
			{
				ID:    "orphan_a",
				Kind:  "body",
				Preds: []string{"orphan_b"},
				Succs: []string{"orphan_b"},
			},
			{
				ID:    "orphan_b",
				Kind:  "body",
				Preds: []string{"orphan_a"},
				Succs: []string{"orphan_a"},
			},
		},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "is unreachable from entry block") {
		t.Fatalf("verifyCFG error = %q, want an unreachability rejection", got)
	}
}

func TestVerifyCFGAdmitsDeadContinuationRegion(t *testing.T) {
	// The shape an `if` whose branches all return leaves behind: a join with
	// no predecessors, plus whatever the source wrote after it. Rejecting this
	// would reject a legal program, so the region is admitted as long as it is
	// rooted at a block with no predecessors.
	fn := Function{
		Name: "dead_continuation",
		Blocks: []BasicBlock{
			{ID: "entry", Kind: "entry", Entry: true},
			{ID: "dead_join", Kind: "if_join", Succs: []string{"dead_tail"}},
			{ID: "dead_tail", Kind: "body", Preds: []string{"dead_join"}},
		},
	}
	if _, _, err := verifyCFG(fn); err != nil {
		t.Fatalf("verifyCFG = %v, want a dead continuation region to be admitted", err)
	}
}

func TestVerifyCFGRejectsOperationInTwoBlocks(t *testing.T) {
	fn := Function{
		Name: "shared_op",
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Succs: []string{"body"},
				Ops:   []string{"op0"},
			},
			{
				ID:    "body",
				Kind:  "body",
				Preds: []string{"entry"},
				Ops:   []string{"op0"},
			},
		},
		Ops: []Operation{{ID: "op0", Kind: OpIndexLoad}},
	}
	got := cfgFidelityVerifyError(t, fn)
	if !strings.Contains(got, "is listed by blocks") {
		t.Fatalf("verifyCFG error = %q, want a duplicate membership rejection", got)
	}
}

// The verifier must name the proof the function was reaching for. A loop over
// an owned slice is not a raw Memory lifecycle problem, and used to be
// reported as one.
//
// The fixture is built from a loop the compiler accepts, then moved out of
// shape by hand: the release is relocated to the loop exit block, which leaves
// the owner live across the backedge.
//
// It is built that way because no source program reaches this path any more.
// Every owned-slice loop the semantic predicates admit is now also proven by
// PLIR, and every one they decline keeps the quarantine and never reaches the
// verifier. Relocating the release reproduces the exact CFG the selector has to
// describe without depending on a semantics/PLIR disagreement that should not
// exist.

func TestLoopReleaseFailureReportsLoopLocalDiagnostic(t *testing.T) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 8:
        var a: []u8 = core.make_u8(16)
        drop(a)
        index = index + 1
    return index - 8
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram(accepted loop) = %v, want the fixture to start valid", err)
	}
	moveReleaseToLoopExit(t, prog)
	verifyErr := VerifyProgram(prog)
	if verifyErr == nil {
		t.Fatalf("VerifyProgram = nil, want the loop-local proof to reject")
	}
	got := verifyErr.Error()
	if strings.Contains(got, "raw Memory lifecycle") {
		t.Fatalf(
			"VerifyProgram error = %q, want no raw Memory diagnostic for an owned slice loop",
			got,
		)
	}
	if !strings.Contains(got, "loop binding") {
		t.Fatalf("VerifyProgram error = %q, want the loop-local diagnostic", got)
	}
	if strings.Contains(got, "block binding") {
		t.Fatalf(
			"VerifyProgram error = %q, want the loop proof named for a function with a while header",
			got,
		)
	}
}

func TestNonStraightLineReleaseLifecycleErrorSelection(t *testing.T) {
	loopErr := errors.New("loop-local failure")
	rawErr := errors.New("raw failure")
	blockErr := errors.New("block-local failure")
	branchErr := errors.New("branch failure")
	cleanupErr := errors.New("cleanup-only failure")

	for _, tc := range []struct {
		name string
		fn   Function
		want string
	}{
		{
			name: "while header picks the loop-local proof",
			fn: Function{
				Name:   "looped",
				Blocks: []BasicBlock{{ID: "h", Kind: "while_header"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "raw.Allocation"},
				},
			},
			want: "loop-local failure",
		},
		{
			name: "all raw bindings pick the closed raw proof",
			fn: Function{
				Name:   "rawed",
				Blocks: []BasicBlock{{ID: "entry", Kind: "entry"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "raw.Allocation"},
					{ID: "b1", TypeName: "raw.FreeResult"},
				},
			},
			want: "raw failure",
		},
		{
			name: "owned slice bindings with no loop pick the block-local proof",
			fn: Function{
				Name:   "branched",
				Blocks: []BasicBlock{{ID: "entry", Kind: "entry"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "[]u8"},
					{ID: "b1", TypeName: "[]i32"},
				},
			},
			want: "block-local failure",
		},
		{
			name: "owned slice bindings across a join pick the branch proof",
			fn: Function{
				Name: "diamond",
				Blocks: []BasicBlock{
					{ID: "entry", Kind: "entry"},
					{ID: "join", Kind: "if_join"},
				},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "[]u8"},
				},
			},
			want: "branch failure",
		},
		{
			name: "no signal reports every failure",
			fn: Function{
				Name:   "mixed",
				Blocks: []BasicBlock{{ID: "entry", Kind: "entry"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "raw.Allocation"},
					{ID: "b1", TypeName: "[]u8"},
				},
			},
			want: "loop-local: loop-local failure; closed raw Memory: raw failure; " +
				"block-local: block-local failure; branch: branch failure; " +
				"cleanup-only: cleanup-only failure",
		},
		{
			// A function that births a binding and never retires one was
			// never a candidate for the four proofs that start from a drop.
			// This signal is read before every other, including the while
			// header this row also carries, because a loop around a planned
			// release is still a planned release.
			name: "a birth with no drop picks the cleanup-only proof",
			fn: Function{
				Name:   "planned",
				Blocks: []BasicBlock{{ID: "h", Kind: "while_header"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "[]u8"},
				},
				Ops: []Operation{{
					ID:   "op0",
					Kind: OpAllocIntent,
					ReleaseUses: []ReleaseUseV1{
						{Role: ReleaseUseProduce, BindingID: "b0"},
					},
				}},
			},
			want: "cleanup-only failure",
		},
		{
			// One drop is enough to take it back out again, even though
			// every other use is a produce.
			name: "a drop beside a birth leaves the cleanup-only proof",
			fn: Function{
				Name:   "dropped",
				Blocks: []BasicBlock{{ID: "h", Kind: "while_header"}},
				ReleaseBindings: []ReleaseBindingV1{
					{ID: "b0", TypeName: "[]u8"},
				},
				Ops: []Operation{{
					ID:   "op0",
					Kind: OpAllocIntent,
					ReleaseUses: []ReleaseUseV1{
						{Role: ReleaseUseProduce, BindingID: "b0"},
						{Role: ReleaseUseDrop, BindingID: "b0"},
					},
				}},
			},
			want: "loop-local failure",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := nonStraightLineReleaseLifecycleError(
				tc.fn,
				loopErr,
				rawErr,
				blockErr,
				branchErr,
				cleanupErr,
			).Error()
			if !strings.Contains(got, tc.want) {
				t.Fatalf("error = %q, want it to contain %q", got, tc.want)
			}
		})
	}
}

// moveReleaseToLoopExit relocates the single release operation of the single
// function into the loop exit block. The operation keeps its identity and its
// release use, so the CFG stays structurally valid and only the lifecycle
// proofs can object.
func moveReleaseToLoopExit(t *testing.T, prog *Program) {
	t.Helper()
	if len(prog.Funcs) != 1 {
		t.Fatalf("program has %d functions, want 1", len(prog.Funcs))
	}
	fn := &prog.Funcs[0]
	releaseID := ""
	for index := range fn.Ops {
		if fn.Ops[index].Kind != OpRelease {
			continue
		}
		if releaseID != "" {
			t.Fatalf("function %s has more than one release operation", fn.Name)
		}
		releaseID = fn.Ops[index].ID
	}
	if releaseID == "" {
		t.Fatalf("function %s has no release operation", fn.Name)
	}
	exit := -1
	for index := range fn.Blocks {
		if fn.Blocks[index].Kind == "while_after" {
			exit = index
		}
	}
	if exit < 0 {
		t.Fatalf("function %s has no loop exit block", fn.Name)
	}
	for index := range fn.Blocks {
		kept := make([]string, 0, len(fn.Blocks[index].Ops))
		for _, opID := range fn.Blocks[index].Ops {
			if opID != releaseID {
				kept = append(kept, opID)
			}
		}
		fn.Blocks[index].Ops = kept
	}
	exitBlock := &fn.Blocks[exit]
	exitBlock.Ops = append([]string{releaseID}, exitBlock.Ops...)
	for index := range fn.Ops {
		if fn.Ops[index].ID == releaseID {
			fn.Ops[index].Block = exitBlock.ID
		}
	}
}
