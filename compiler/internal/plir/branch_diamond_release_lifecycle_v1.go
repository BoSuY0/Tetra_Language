package plir

import (
	"fmt"
	"sort"
	"strings"
)

// verifyCanonicalBranchDiamondReleaseLifecycleV1 proves the first shape in
// which an owner is live on a control-flow edge: born once, then released on
// every path that can leave the function, at exactly one place on each.
//
// The block-local proof gets its answer from a block running to its end. That
// argument stops working the moment the birth and the release sit in different
// blocks, which is the case for every branch that allocates before it tests and
// releases inside its arms. What replaces it here is reachability, and two
// questions asked of the materialized CFG:
//
//   - Can control get from the birth to a function exit, or back around to the
//     birth itself, without passing a release? If so the allocation leaks.
//   - Can control get from one release to another without passing the birth
//     in between? If so the same allocation is released twice.
//
// A binding for which both answers are no is released exactly once on every
// path, which is what the canonical release lowering needs. The proof does not
// need dominators or a lattice to say that: a forward walk from the birth that
// treats release blocks as absorbing answers the first question, and a forward
// walk from each release that treats the birth block as absorbing answers the
// second.
//
// Returning to the birth is a leak and not a second life because the birth is
// an allocation: coming round a backedge to it produces a new allocation, and
// the previous one is then unreachable. Passing the birth on the way from one
// release to another is the opposite -- the second release closes that new
// allocation, not the one already closed.
//
// A hand-off ends the obligation the same way a release does, and this proof
// reads it the same way. The owner is given to a return, a throw or an
// assignment, and from there on the frame does not hold it; who frees it is the
// taker's affair. So both questions are asked of the hand-off instead: a path
// that reaches an exit without one leaks just as plainly, and a path that
// reaches a second one without passing the birth hands the same allocation out
// twice. This is the shape a constructor has -- allocate after a guard, pack
// the result, return it -- and the reachability argument is what says the
// allocation is made on the path that always runs and given away once.
//
// A binding that both releases and hands out is refused. Its releasing path
// frees storage that its handing path gives away, and nothing here can say
// whether the value returned on the releasing path is the freed one.
//
// What it deliberately does not prove: an owner whose release depends on a flag
// the proof cannot see, a release reached through an unmaterialized region, or
// anything born by something other than an allocation. Each stays quarantined.
func verifyCanonicalBranchDiamondReleaseLifecycleV1(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	if err := canonicalBranchDiamondMaterializedCFGV1(fn); err != nil {
		return err
	}
	if err := canonicalBlockLocalOperationMembershipV1(fn, blocks); err != nil {
		return err
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" {
			return fmt.Errorf(
				"plir verifier: %s branch release binding has cleanup",
				fn.Name,
			)
		}
	}
	positions := canonicalBlockLocalOperationOrderV1(fn.Blocks)
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	uses := make(map[string][]canonicalLoopReleaseEventV1, len(fn.ReleaseBindings))
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			uses[use.BindingID] = append(
				uses[use.BindingID],
				canonicalLoopReleaseEventV1{op: op, use: use},
			)
		}
	}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			return fmt.Errorf(
				"plir verifier: %s branch lifecycle has entry binding %q",
				fn.Name,
				binding.ID,
			)
		}
		value, exists := values[binding.ValueID]
		if !exists || canonicalLoopValueEscapesV1(value) ||
			value.Borrow != BorrowNone {
			return fmt.Errorf(
				"plir verifier: %s branch binding %q can escape or borrow",
				fn.Name,
				binding.ID,
			)
		}
		sites, err := canonicalBranchDiamondSitesV1From(
			fn,
			binding.ID,
			binding.ValueID,
			binding.BirthID,
			uses[binding.ID],
			positions,
		)
		if err != nil {
			return err
		}
		if err := canonicalBranchDiamondReleasesEveryPathV1(
			fn,
			binding.ID,
			blocks,
			sites,
		); err != nil {
			return err
		}
		if err := canonicalBranchDiamondReleasesOnlyOnceV1(
			fn,
			binding.ID,
			blocks,
			sites,
		); err != nil {
			return err
		}
		if err := canonicalBranchDiamondWindowIsInertV1(
			fn,
			binding.ID,
			blocks,
			ops,
			positions,
			sites,
		); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1 exposes the exact proof
// boundary to lowering. Callers must not infer it from any weaker signal, such
// as the presence of a branch.
func ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 &&
		verifyCanonicalBranchDiamondReleaseLifecycleV1(fn) == nil
}

// canonicalBranchDiamondSitesV1 is where one binding is born and where its
// ownership ends, by block and by position inside that block.
type canonicalBranchDiamondSitesV1 struct {
	produceBlock   string
	produceOrdinal int
	// dropOrdinals lists, per block, the positions at which that binding's
	// ownership ends in that block -- its releases, or its hand-offs --
	// ascending. A block ordinarily holds one.
	dropOrdinals map[string][]int
	// handOff records that the ends above are hand-offs and not releases. The
	// two never mix in one binding, so this is a flag and not a set.
	handOff bool
}

// canonicalBranchDiamondEndWordsV1 names how a binding's ownership ends. The
// two ways are one thing to this proof -- the place a path stops owning -- and
// two things to whoever reads the error, so the diagnostics below say the one
// that was actually written.
type canonicalBranchDiamondEndWordsV1 struct {
	noun       string
	verb       string
	participle string
}

func (s canonicalBranchDiamondSitesV1) endWords() canonicalBranchDiamondEndWordsV1 {
	if s.handOff {
		return canonicalBranchDiamondEndWordsV1{
			noun:       "hand-off",
			verb:       "hands out",
			participle: "handed out",
		}
	}
	return canonicalBranchDiamondEndWordsV1{
		noun:       "release",
		verb:       "releases",
		participle: "released",
	}
}

func (s canonicalBranchDiamondSitesV1) blockReleases(blockID string) bool {
	return len(s.dropOrdinals[blockID]) != 0
}

// firstDropAfter returns the earliest release position in a block strictly
// after the given one, and whether there is one.
func (s canonicalBranchDiamondSitesV1) firstDropAfter(
	blockID string,
	ordinal int,
) (int, bool) {
	for _, drop := range s.dropOrdinals[blockID] {
		if drop > ordinal {
			return drop, true
		}
	}
	return 0, false
}

func canonicalBranchDiamondSitesV1From(
	fn Function,
	bindingID string,
	valueID string,
	birthID string,
	events []canonicalLoopReleaseEventV1,
	positions map[string]map[string]int,
) (canonicalBranchDiamondSitesV1, error) {
	sites := canonicalBranchDiamondSitesV1{
		produceOrdinal: -1,
		dropOrdinals:   map[string][]int{},
	}
	drops, handOffs := 0, 0
	for _, event := range events {
		if event.op.Block == "" {
			return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
				"plir verifier: %s branch binding %q has an unplaced operation",
				fn.Name,
				bindingID,
			)
		}
		ordinal, exists := positions[event.op.Block][event.op.ID]
		if !exists {
			return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
				"plir verifier: %s branch binding %q has an unbound operation",
				fn.Name,
				bindingID,
			)
		}
		switch event.use.Role {
		case ReleaseUseProduce:
			if sites.produceBlock != "" {
				return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
					"plir verifier: %s branch binding %q has duplicate produce",
					fn.Name,
					bindingID,
				)
			}
			// Only an allocation counts as a birth. Any other producer means
			// the storage was created elsewhere and this function received it,
			// which is a transfer and not the lifecycle proved here.
			if event.op.Kind != OpAllocIntent {
				return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
					"plir verifier: %s branch binding %q is not born by an allocation",
					fn.Name,
					bindingID,
				)
			}
			birthOrdinal := exactReleaseOutputOrdinal(valueID, event.op.Outputs)
			wantBirth := fmt.Sprintf("%s:output:%d", event.op.ID, birthOrdinal)
			if birthOrdinal < 0 || birthID != wantBirth {
				return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
					"plir verifier: %s branch binding %q has invalid produce birth",
					fn.Name,
					bindingID,
				)
			}
			sites.produceBlock = event.op.Block
			sites.produceOrdinal = ordinal
		case ReleaseUseDrop:
			if event.op.Kind != OpRelease {
				return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
					"plir verifier: %s branch binding %q drops at a non-release %q",
					fn.Name,
					bindingID,
					event.op.ID,
				)
			}
			drops++
			sites.dropOrdinals[event.op.Block] = append(
				sites.dropOrdinals[event.op.Block],
				ordinal,
			)
		case ReleaseUseTransfer:
			// Lowering writes a transfer only at a return, a throw or an
			// assignment, so those are the three places one can stand here.
			if event.op.Kind != OpReturn && event.op.Kind != OpThrow &&
				event.op.Kind != OpAssign {
				return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
					"plir verifier: %s branch binding %q hands out at a %s",
					fn.Name,
					bindingID,
					event.op.Kind,
				)
			}
			if !releaseOperationValuesContain(valueID, event.op.Inputs) {
				return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
					"plir verifier: %s branch binding %q hands out what it does not hold",
					fn.Name,
					bindingID,
				)
			}
			handOffs++
			sites.dropOrdinals[event.op.Block] = append(
				sites.dropOrdinals[event.op.Block],
				ordinal,
			)
		default:
			return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
				"plir verifier: %s branch binding %q has unsupported role %q",
				fn.Name,
				bindingID,
				event.use.Role,
			)
		}
	}
	if drops != 0 && handOffs != 0 {
		return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
			"plir verifier: %s branch binding %q both releases and hands out",
			fn.Name,
			bindingID,
		)
	}
	sites.handOff = handOffs != 0
	if sites.produceBlock == "" || len(sites.dropOrdinals) == 0 {
		return canonicalBranchDiamondSitesV1{}, fmt.Errorf(
			("plir verifier: %s branch binding %q must have a produce and a " +
				"release or hand-off"),
			fn.Name,
			bindingID,
		)
	}
	for _, drops := range sites.dropOrdinals {
		sort.Ints(drops)
	}
	return sites, nil
}

// canonicalBranchDiamondMaterializedCFGV1 rejects a function whose control flow
// is still carried by a placeholder operation. Reachability over a CFG that
// does not yet describe the program proves nothing about the program.
//
// OpForSlice is no longer such a placeholder. It is the step of a collection
// range loop that now has a header with both its edges and a body with loop
// targets, so the reachability this proof walks is the program's. The backedge
// it draws is what the path proof below wants to see: an owner still live when
// control reaches its own birth again is stranded, and that is now visible for a
// for-range body exactly as it already was for a while body.
func canonicalBranchDiamondMaterializedCFGV1(fn Function) error {
	for _, op := range fn.Ops {
		if op.Kind != OpControlFlowBoundary {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s branch release lifecycle has unmaterialized " +
				"control flow at %q"),
			fn.Name,
			op.ID,
		)
	}
	return nil
}

// canonicalBranchDiamondReleasesEveryPathV1 answers the leak question: walking
// forward from the birth, with ending blocks absorbing, nothing that leaves
// the function and nothing that reaches the birth again may be found.
//
// A block ends the binding by releasing it or by handing it out; sites holds
// both under one name, because a path that has done either no longer owns.
//
// Reaching the birth again means going round a backedge, which allocates afresh
// and strands the allocation this binding names. That is a leak exactly as much
// as falling off the end of the function is.
func canonicalBranchDiamondReleasesEveryPathV1(
	fn Function,
	bindingID string,
	blocks map[string]BasicBlock,
	sites canonicalBranchDiamondSitesV1,
) error {
	// A release later in the birth's own block closes the lifecycle before any
	// edge is taken, so no successor of that block is on an open path.
	if _, closed := sites.firstDropAfter(
		sites.produceBlock,
		sites.produceOrdinal,
	); closed {
		return nil
	}
	seen := map[string]bool{}
	queue := append([]string(nil), blocks[sites.produceBlock].Succs...)
	if blocks[sites.produceBlock].Exit {
		return canonicalBranchDiamondLeakError(fn, bindingID, sites, sites.produceBlock)
	}
	for len(queue) != 0 {
		blockID := queue[0]
		queue = queue[1:]
		if seen[blockID] {
			continue
		}
		seen[blockID] = true
		if sites.blockReleases(blockID) {
			// Absorbed: every path through this block is closed here.
			continue
		}
		block, known := blocks[blockID]
		if !known {
			return fmt.Errorf(
				"plir verifier: %s branch binding %q reaches unknown block %q",
				fn.Name,
				bindingID,
				blockID,
			)
		}
		if block.Exit || len(block.Succs) == 0 ||
			blockID == sites.produceBlock {
			return canonicalBranchDiamondLeakError(fn, bindingID, sites, blockID)
		}
		queue = append(queue, block.Succs...)
	}
	return nil
}

func canonicalBranchDiamondLeakError(
	fn Function,
	bindingID string,
	sites canonicalBranchDiamondSitesV1,
	blockID string,
) error {
	return fmt.Errorf(
		("plir verifier: %s branch binding %q reaches %q with no %s, " +
			"so that path leaks"),
		fn.Name,
		bindingID,
		blockID,
		sites.endWords().noun,
	)
}

// canonicalBranchDiamondReleasesOnlyOnceV1 answers the double-release question:
// walking forward from each ending, with the birth block absorbing, no other
// ending may be found. For a handed-out binding the same walk says the same
// allocation is not given away twice.
//
// The birth absorbs because passing it means a new allocation is live, and a
// release found after it closes that one instead.
func canonicalBranchDiamondReleasesOnlyOnceV1(
	fn Function,
	bindingID string,
	blocks map[string]BasicBlock,
	sites canonicalBranchDiamondSitesV1,
) error {
	for blockID, drops := range sites.dropOrdinals {
		// Two releases of one binding in a single block are a double release
		// on the straight line between them, with no edge to reason about.
		if len(drops) > 1 {
			return canonicalBranchDiamondDoubleReleaseError(
				fn,
				bindingID,
				sites,
				blockID,
			)
		}
		if blockID == sites.produceBlock && drops[0] < sites.produceOrdinal {
			return fmt.Errorf(
				"plir verifier: %s branch binding %q is %s before it is born",
				fn.Name,
				bindingID,
				sites.endWords().participle,
			)
		}
		seen := map[string]bool{}
		queue := append([]string(nil), blocks[blockID].Succs...)
		for len(queue) != 0 {
			nextID := queue[0]
			queue = queue[1:]
			if seen[nextID] {
				continue
			}
			seen[nextID] = true
			if nextID == sites.produceBlock {
				// Reborn here, so anything beyond closes the new allocation.
				continue
			}
			if sites.blockReleases(nextID) {
				return canonicalBranchDiamondDoubleReleaseError(
					fn,
					bindingID,
					sites,
					nextID,
				)
			}
			queue = append(queue, blocks[nextID].Succs...)
		}
	}
	return nil
}

func canonicalBranchDiamondDoubleReleaseError(
	fn Function,
	bindingID string,
	sites canonicalBranchDiamondSitesV1,
	blockID string,
) error {
	words := sites.endWords()
	return fmt.Errorf(
		("plir verifier: %s branch binding %q can reach a second %s at " +
			"%q, so that path %s twice"),
		fn.Name,
		bindingID,
		words.noun,
		blockID,
		words.verb,
	)
}

// canonicalBranchDiamondWindowIsInertV1 judges the operations between the birth
// and the endings, on every path connecting them.
//
// The reachability argument above assumes control actually travels the edges
// the CFG draws. An operation that can leave the function without taking one of
// them -- a call whose callee throws is the ordinary way -- breaks that
// assumption and skips every release downstream of it. Such an operation is
// rejected by name, as it is in the block-local proof, with one addition: a
// guard is what makes a branch a branch, and the CFG already describes both of
// its outcomes.
//
// A call is admitted outright in a frame that cannot unwind at all. Measured
// at the call site: a bare call to a throwing function is refused with "call to
// throwing function 'f' requires try", and `try` is refused outside a throwing
// function with "try is only allowed in throwing functions". So in a function
// that declares no throws type every throwing call stands under a `catch`,
// whose two outcomes are CFG edges, and nothing else in the frame can leave it
// except by an edge this walk already follows. An async frame is excluded: a
// suspension leaves the frame by a route the CFG does not draw.
//
// This is the difference between a constructor that packs a struct and one that
// does not. `BlockTree(storage: s, root_id: tree_none(), ...)` calls two
// constant functions between the allocation and the hand-off, and refusing them
// would refuse the shape for a throw that the language will not let it perform.
func canonicalBranchDiamondWindowIsInertV1(
	fn Function,
	bindingID string,
	blocks map[string]BasicBlock,
	ops map[string]Operation,
	positions map[string]map[string]int,
	sites canonicalBranchDiamondSitesV1,
) error {
	noUnwind := canonicalBranchDiamondNoUnwindV1(fn)
	judge := func(blockID string, from int, to int) error {
		for _, opID := range blocks[blockID].Ops {
			ordinal, exists := positions[blockID][opID]
			if !exists || ordinal <= from || ordinal >= to {
				continue
			}
			if canonicalBranchDiamondInertOpcodeV1(ops[opID].Kind) ||
				canonicalBranchDiamondCaughtCallV1(
					blocks,
					blockID,
					opID,
					ops[opID].Kind,
				) ||
				(noUnwind && ops[opID].Kind == OpCall) {
				continue
			}
			return fmt.Errorf(
				("plir verifier: %s branch binding %q window can be skipped " +
					"by %s at %q"),
				fn.Name,
				bindingID,
				ops[opID].Kind,
				opID,
			)
		}
		return nil
	}
	if drop, closed := sites.firstDropAfter(
		sites.produceBlock,
		sites.produceOrdinal,
	); closed {
		return judge(sites.produceBlock, sites.produceOrdinal, drop)
	}
	// The tail of the birth block is on the path, then every block between it
	// and a release in full, then the head of each releasing block.
	if err := judge(
		sites.produceBlock,
		sites.produceOrdinal,
		len(blocks[sites.produceBlock].Ops),
	); err != nil {
		return err
	}
	seen := map[string]bool{}
	queue := append([]string(nil), blocks[sites.produceBlock].Succs...)
	for len(queue) != 0 {
		blockID := queue[0]
		queue = queue[1:]
		if seen[blockID] || blockID == sites.produceBlock {
			continue
		}
		seen[blockID] = true
		if drops := sites.dropOrdinals[blockID]; len(drops) != 0 {
			if err := judge(blockID, -1, drops[0]); err != nil {
				return err
			}
			continue
		}
		if err := judge(blockID, -1, len(blocks[blockID].Ops)); err != nil {
			return err
		}
		queue = append(queue, blocks[blockID].Succs...)
	}
	return nil
}

// canonicalBranchDiamondInertOpcodeV1 reports whether an operation is unable to
// transfer control anywhere the CFG does not already draw an edge to.
//
// Admitted: alloc_intent, aggregate, assign, closure_capture, global_store,
// index_load, index_store, print, release, slice_window -- each computes,
// stores or reads and then falls through -- and guard, whose two outcomes are
// both CFG edges.
//
// for_slice is admitted for both of those reasons at once, and it is here that
// `for v in a:` over a live owner becomes provable. It is a guard in its
// control: it sits alone in a for_header that has an edge to the body and an
// edge past the loop, so a step that finds no next element goes somewhere the
// CFG already draws. It is an index_load in its data: it reads one element
// through the iterable view, which walkForRangeStmt builds as an immutable
// non-escaping borrow dying at the end of the loop, so the owner is not handed
// anywhere and the release below it is still the only one. An earlier version
// of this list rejected it as an unexpanded region, which it was while a
// for-range body had no loop targets and its blocks could not say where a
// break went. It has both now -- canonicalBranchDiamondMaterializedCFGV1 above
// says so and stopped rejecting it -- and this list had not caught up.
//
// Rejected: call and actor_send, either of which can throw and unwind past
// every release downstream; return and throw, which leave the function without
// taking an edge; unsafe_boundary, whose contents this proof never reads;
// control_flow_boundary, which does stand for a region the CFG has not
// expanded. A kind added later reaches the default and is rejected until
// someone classifies it.
//
// A call is rejected here by kind alone. The one call whose unwind *is* a
// drawn edge is recognised separately, by canonicalBranchDiamondCaughtCallV1,
// because that is a fact about a position in the CFG and not about an opcode.
func canonicalBranchDiamondInertOpcodeV1(kind OperationKind) bool {
	switch kind {
	case OpAllocIntent, OpAggregate, OpAssign, OpClosure, OpForSlice,
		OpGlobalStore, OpGuard, OpIndexLoad, OpIndexStore, OpPrint, OpRelease,
		OpSliceWindow:
		return true
	default:
		return false
	}
}

// canonicalBranchDiamondCaughtCallV1 reports whether one call is a call whose
// throw the CFG already draws: the call a catch expression covers.
//
// The rule the opcode list enforces is not "no calls". It is that an operation
// may not transfer control anywhere the CFG has no edge to, and a bare call
// breaks it because a throwing callee unwinds straight past every release
// below. A call written inside a catch does not: walkCatchExprV1 ends the
// call's block there and gives it exactly two successors, the join for a normal
// return and a catch_test for a throw. Both are edges, so the reachability half
// of this proof already walks them and would refuse the function if either path
// reached the join without a release.
//
// Two conditions, and both are needed. The block must dispatch a catch, which
// only walkCatchExprV1 draws and only for the call it covers. And the call must
// be the last operation of that block, because the dispatch is what ends the
// block: an operation after it would be one the split did not cover, and the
// argument above would not be about it. Anything else fails closed.
// canonicalBranchDiamondNoUnwindV1 reports whether this frame has no exit but
// the ones its CFG draws.
//
// A function that declares no throws type cannot propagate one: it may hold
// neither a bare throwing call nor a `try`, and a `throw` of its own needs a
// declared type to throw. What is left is a `catch`, which is an edge. Async is
// excluded because a suspension gives up the frame without taking one.
//
// A missing summary answers no rather than yes. The absence of a fact is not
// the fact that there is nothing to propagate.
func canonicalBranchDiamondNoUnwindV1(fn Function) bool {
	return fn.Summary != nil && fn.Summary.ThrowsType == "" && !fn.Summary.Async
}

func canonicalBranchDiamondCaughtCallV1(
	blocks map[string]BasicBlock,
	blockID string,
	opID string,
	kind OperationKind,
) bool {
	if kind != OpCall {
		return false
	}
	block := blocks[blockID]
	if len(block.Ops) == 0 || block.Ops[len(block.Ops)-1] != opID {
		return false
	}
	for _, succ := range block.Succs {
		if blocks[succ].Kind == "catch_test" {
			return true
		}
	}
	return false
}
