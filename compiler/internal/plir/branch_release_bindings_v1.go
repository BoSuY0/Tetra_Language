package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Release-binding liveness across a branch.
//
// The builder walks statements in source order and retires a binding the
// moment it sees a terminal use of it. That is right for a straight line: a
// value released once is gone. It is wrong for a branch, whose arms are
// alternatives and not a sequence. Walking `if c: drop(a) else: drop(a)` in
// source order retires the binding on the first arm, so the second arm finds
// nothing live and emits a release operation carrying no release use at all --
// a drop the plan has never heard of, which lowering then refuses as an
// unplanned drop.
//
// The three helpers below give a branch the same save, restore and merge the
// range proofs already get. Each arm starts from the state at the branch, so
// each arm's release is recorded against the one binding, and the join keeps
// only what every arm that reaches it agrees on.
//
// None of this decides whether the shape is legal. It makes the arms describe
// what the program actually does; proving that every path releases the owner
// exactly once is the verifier's job.

// releaseBindingsAtBranchV1 is the live value-to-binding map captured at one
// point in the walk.
type releaseBindingsAtBranchV1 struct {
	bindings map[string]string
	leaves   map[string]string
	expected map[string]string
	// origin identifies one snapshot, so a merge can tell the branch state
	// reused as the path that bypassed every arm from an arm's own end state.
	origin *int
	// block and ops are the current block and operation count when taken.
	block string
	ops   int
}

func (b *builder) snapshotReleaseBindingsV1() releaseBindingsAtBranchV1 {
	if b == nil {
		return releaseBindingsAtBranchV1{}
	}
	return releaseBindingsAtBranchV1{
		bindings: cloneReleaseValueBindingsV1(b.releaseBindingByValue),
		leaves:   cloneReleaseValueBindingsV1(b.releaseLeafByValue),
		expected: cloneReleaseValueBindingsV1(b.releaseExpectedByValue),
		origin:   new(int),
		block:    b.current,
		ops:      len(b.ops),
	}
}

func (b *builder) restoreReleaseBindingsV1(state releaseBindingsAtBranchV1) {
	if b == nil {
		return
	}
	b.releaseBindingByValue = cloneReleaseValueBindingsV1(state.bindings)
	b.releaseLeafByValue = cloneReleaseValueBindingsV1(state.leaves)
	b.releaseExpectedByValue = cloneReleaseValueBindingsV1(state.expected)
}

// mergeReleaseBindingsV1 sets the state at a join from the arms that reach it.
//
// An arm that returned, threw, broke or continued never reaches the join, so
// its state says nothing about what is live there and is left out. What
// survives is the agreement of the rest: a value stays live only where every
// contributing arm still holds it under the same binding identity. A value one
// arm released and another did not is therefore retired at the join, which is
// the safe direction -- a later use finds nothing live and is refused, rather
// than being planned against a binding that is already gone on some path.
//
// With every arm terminated the join is unreachable, and the state kept is the
// one at the branch, which no operation there can consult.
func (b *builder) mergeReleaseBindingsV1(
	branchState releaseBindingsAtBranchV1,
	arms []releaseBindingsAtBranchV1,
) {
	if b == nil {
		return
	}
	if len(arms) == 0 {
		b.restoreReleaseBindingsV1(branchState)
		return
	}
	// An owner one arm consumed and another kept is released on the keeping
	// arm's edge into the join; the merge below then retires it everywhere.
	b.releaseConditionalConsumeAtIfJoinV1(branchState, arms)
	merged := cloneReleaseValueBindingsV1(arms[0].bindings)
	for _, arm := range arms[1:] {
		for value, binding := range merged {
			if arm.bindings[value] != binding {
				left := b.releaseBindingByID[binding]
				right := b.releaseBindingByID[arm.bindings[value]]
				if b.fn.CanonicalAggregateReleaseV1 && left.ID != "" && right.ID != "" &&
					releaseOperationValueMatches(left.ValueID, value) &&
					releaseOperationValueMatches(right.ValueID, value) &&
					left.TypeName == right.TypeName && left.DescriptorID == right.DescriptorID &&
					len(left.DropFlags) == 0 && len(right.DropFlags) == 0 {
					continue
				}
				delete(merged, value)
			}
		}
	}
	expected := map[string]string{}
	leaves := map[string]string{}
	for value := range merged {
		// The descriptor rides along with the binding it belongs to, so it is
		// kept exactly where the binding survived the merge.
		if descriptor := arms[0].expected[value]; descriptor != "" {
			expected[value] = descriptor
		}
		leaf := arms[0].leaves[value]
		if leaf == "" {
			continue
		}
		same := true
		for _, arm := range arms[1:] {
			same = same && arm.leaves[value] == leaf
		}
		if same {
			leaves[value] = leaf
		}
	}
	b.releaseBindingByValue = merged
	b.releaseLeafByValue = leaves
	b.releaseExpectedByValue = expected
}

// Conditional consume at an if join.
//
// `if flag: sink(xs)` hands xs to a callee on one path and keeps it on the
// other, so the join is reached with xs released on some paths and live on the
// rest. The checker already refuses any later use of xs. The release lane used
// to refuse the shape as well, because no exit released the path that kept it.
//
// The canonical lane closes that path where it leaves the branch instead. The
// arm that kept the owner releases it on its own edge into the join: after the
// last operation of a then or else arm, or in a block split onto the edge that
// skips an if without else. Lowering already emits `if_then` and `if_else`
// cleanup on exactly those edges, so the release is an ordinary planned
// cleanup action and no runtime drop flag is introduced.
//
// Only a consume retires the owner on the other arm. An explicit drop on one
// arm keeps its refusal, and so does every shape the helpers below do not
// recognise: the dataflow verifier still proves that each path releases the
// owner once. The pending releases reach the planner through
// recordConditionalConsumeJoinReleaseV1 and are appended to the plan by
// flushConditionalConsumeJoinReleasesV1.

// conditionalConsumeArmV1 is one arm that reaches an if join.
type conditionalConsumeArmV1 struct {
	state releaseBindingsAtBranchV1
	edge  string
	// site is the source position a catch arm's cleanup is keyed by. An if
	// arm leaves it empty: its cleanup is keyed by the if itself.
	site string
	// opStart and opEnd bound the operations the arm's walk appended.
	opStart, opEnd int
	// skipsThen marks the path of an if without else that bypasses the then
	// arm. It has no block of its own until a release is placed on it.
	skipsThen bool
}

type conditionalConsumeIfShapeV1 struct {
	cond string
	arms []conditionalConsumeArmV1
}

// releaseConditionalConsumeAtIfJoinV1 places a release on every arm of an if
// that still holds an owner the other arm consumed. b.current is the join.
// It runs from mergeReleaseBindingsV1, before the merge retires the owner.
// Only a build that explicitly selected the V2 memory runtime admits it
// (decision D-02a): the auto memory-runtime route also checks with
// CanonicalAggregateReleaseV1, and there the shape keeps its source refusal.
func (b *builder) releaseConditionalConsumeAtIfJoinV1(
	branch releaseBindingsAtBranchV1,
	arms []releaseBindingsAtBranchV1,
) {
	if b == nil || !b.fn.CanonicalAggregateReleaseV1 || !b.fn.ExplicitMemoryRuntimeV2 ||
		b.releaseErr != nil || len(arms) != 2 || b.frameIsReleaseQuarantinedV1() ||
		len(b.conditionalDeferredSourcesV1) != 0 || b.loopCurrentOwnerPhiV1 != nil {
		return
	}
	joinIndex, found := b.blockIndex[b.current]
	if !found || b.blocks[joinIndex].Kind != "if_join" {
		return
	}
	join := b.blocks[joinIndex]
	shape, ok := b.conditionalConsumeIfShapeV1(join, branch, arms)
	if !ok || !b.conditionalConsumeRuntimeConditionV1(branch, shape.cond, join.Source) {
		return
	}
	candidates := b.conditionalConsumeCandidatesV1(branch, shape.arms)
	if len(candidates) == 0 || stmtListHasClosedConditionalDeferV1(b.fn, b.fn.Decl.Body) {
		// A closed conditional defer anywhere in the function moves its
		// cleanup onto split exits, and the flush stands down for it. Refuse
		// here, before the CFG is split, rather than leave a split edge whose
		// release is never planned.
		return
	}
	splitBlock := ""
	for _, candidate := range candidates {
		for _, arm := range shape.arms {
			if !releaseBindingsHoldV1(arm.state, candidate.ID) {
				continue
			}
			point := releaseCleanupPointV1{block: arm.state.block}
			if arm.skipsThen {
				if splitBlock == "" {
					splitBlock = b.splitIfSkipEdgeV1(shape.cond, join.ID)
				}
				point.block = splitBlock
			} else if ops := b.blocks[b.blockIndex[point.block]].Ops; len(ops) != 0 {
				point.after = ops[len(ops)-1]
			}
			b.recordConditionalConsumeJoinReleaseV1(conditionalConsumeJoinReleaseV1{
				source:    arm.edge + "@" + join.Source,
				ownerPath: b.conditionalConsumeOwnerPathV1(candidate.ID),
				binding:   candidate,
				point:     point,
			})
		}
	}
}

// Conditional consume at a catch join.
//
// `catch fail(): case Err.failed: sink(xs)` hands xs to a callee when the call
// throws and keeps it when the call returns, so the catch join is reached with
// xs released on one path and live on the other. That is the if join's shape:
// the success edge runs none of the arms and carries no operations, exactly
// like the edge that skips an if without else, and it is closed the same way.
// A `catch_success` block is split onto it and releases the owner at its
// entry; lowering emits that cleanup on the success path, after the call
// result is stored. A further arm that keeps the owner releases it after its
// last operation, which lowering emits as `catch_case` cleanup at the end of
// that arm. No runtime drop flag is introduced.
//
// The limits are the if join's: only a build that explicitly selected the V2
// memory runtime admits it (decision D-02a), only for a heap owner that a
// direct call consumes at one site, and never in a function with a closed
// conditional defer or a loop-current owner phi. A catch that is not closed
// has an edge from its last test into the join with no cleanup site, and a
// guarded arm can fail into the next test, so both keep their refusal. The
// dataflow verifier still proves that every path releases the owner once.

// releaseConditionalConsumeAtCatchJoinV1 places a release on every path into
// a catch join that still holds an owner one catch arm consumed. b.current is
// the join, callBlock ends in the throwing call, and caseArms are the arms in
// source order. It runs before mergeReleaseBindingsV1 retires the owner.
func (b *builder) releaseConditionalConsumeAtCatchJoinV1(
	e *frontend.CatchExpr,
	callBlock string,
	closed bool,
	branch releaseBindingsAtBranchV1,
	caseArms []conditionalConsumeArmV1,
) {
	if b == nil || e == nil || !closed || len(caseArms) == 0 ||
		len(caseArms) != len(e.Cases) || !b.fn.CanonicalAggregateReleaseV1 ||
		!b.fn.ExplicitMemoryRuntimeV2 || b.releaseErr != nil ||
		b.frameIsReleaseQuarantinedV1() || len(b.conditionalDeferredSourcesV1) != 0 ||
		b.loopCurrentOwnerPhiV1 != nil {
		return
	}
	for _, catchCase := range e.Cases {
		if catchCase.Guard != nil {
			return
		}
	}
	join, ok := b.catchJoinShapeV1(callBlock, branch, caseArms)
	if !ok {
		return
	}
	success := conditionalConsumeArmV1{
		state: branch, edge: "catch_success", site: join.Source,
		opStart: branch.ops, opEnd: branch.ops,
	}
	arms := append([]conditionalConsumeArmV1{success}, caseArms...)
	candidates := b.conditionalConsumeCandidatesV1(branch, arms)
	if len(candidates) == 0 || stmtListHasClosedConditionalDeferV1(b.fn, b.fn.Decl.Body) {
		return
	}
	splitBlock := ""
	for _, candidate := range candidates {
		// The arm tests between the arms carry no release use of their own;
		// an owner they touch is not the shape this places releases for.
		armUses := 0
		for _, arm := range arms {
			armUses += b.conditionalConsumeArmUsesV1(arm, candidate.ID)
		}
		whole := conditionalConsumeArmV1{opStart: branch.ops, opEnd: len(b.ops)}
		if b.conditionalConsumeArmUsesV1(whole, candidate.ID) != armUses {
			continue
		}
		for _, arm := range arms {
			if !releaseBindingsHoldV1(arm.state, candidate.ID) {
				continue
			}
			point := releaseCleanupPointV1{block: arm.state.block}
			if arm.edge == "catch_success" {
				if splitBlock == "" {
					splitBlock = b.splitJoinEdgeV1(callBlock, join.ID, "catch_success")
				}
				point.block = splitBlock
			} else if ops := b.blocks[b.blockIndex[point.block]].Ops; len(ops) != 0 {
				point.after = ops[len(ops)-1]
			}
			b.recordConditionalConsumeJoinReleaseV1(conditionalConsumeJoinReleaseV1{
				source:    arm.edge + "@" + arm.site,
				ownerPath: b.conditionalConsumeOwnerPathV1(candidate.ID),
				binding:   candidate,
				point:     point,
			})
		}
	}
}

// catchJoinShapeV1 matches the paths walkCatchExprV1 hands the merge against
// the CFG it drew: the success edge from the call block, then one edge from
// the end of each arm, each arm walked after the one above it. Anything else
// is left to the verifier.
func (b *builder) catchJoinShapeV1(
	callBlock string,
	branch releaseBindingsAtBranchV1,
	caseArms []conditionalConsumeArmV1,
) (BasicBlock, bool) {
	joinIndex, found := b.blockIndex[b.current]
	callIndex, callFound := b.blockIndex[callBlock]
	if !found || !callFound || b.blocks[joinIndex].Kind != "catch_join" {
		return BasicBlock{}, false
	}
	join := b.blocks[joinIndex]
	if branch.origin == nil || branch.block != callBlock ||
		len(join.Preds) != len(caseArms)+1 || !containsString(join.Preds, callBlock) ||
		!containsString(b.blocks[callIndex].Succs, join.ID) {
		return BasicBlock{}, false
	}
	seen := map[string]bool{callBlock: true}
	previousEnd := branch.ops
	for _, arm := range caseArms {
		if arm.edge != "catch_case" || arm.site == "" || arm.state.origin == nil ||
			arm.state.origin == branch.origin || seen[arm.state.block] ||
			!containsString(join.Preds, arm.state.block) ||
			arm.opStart < previousEnd || arm.opEnd < arm.opStart ||
			arm.state.ops != arm.opEnd {
			return BasicBlock{}, false
		}
		seen[arm.state.block] = true
		previousEnd = arm.opEnd
	}
	return join, true
}

// conditionalConsumeIfShapeV1 matches the two arms walkIfStmt hands the merge
// against the CFG it drew: the then arm first, then the else arm or the path
// that bypassed the then arm. Anything else is left to the verifier.
func (b *builder) conditionalConsumeIfShapeV1(
	join BasicBlock,
	branch releaseBindingsAtBranchV1,
	arms []releaseBindingsAtBranchV1,
) (conditionalConsumeIfShapeV1, bool) {
	thenID, elseID := "", ""
	for _, block := range b.blocks {
		if block.Source != join.Source {
			continue
		}
		switch block.Kind {
		case "if_then":
			if thenID != "" {
				return conditionalConsumeIfShapeV1{}, false
			}
			thenID = block.ID
		case "if_else":
			if elseID != "" {
				return conditionalConsumeIfShapeV1{}, false
			}
			elseID = block.ID
		}
	}
	if thenID == "" || len(join.Preds) != 2 {
		return conditionalConsumeIfShapeV1{}, false
	}
	then := b.blocks[b.blockIndex[thenID]]
	if len(then.Preds) != 1 {
		return conditionalConsumeIfShapeV1{}, false
	}
	shape := conditionalConsumeIfShapeV1{cond: then.Preds[0]}
	thenArm, otherArm := arms[0], arms[1]
	if thenArm.origin == nil || thenArm.origin == branch.origin ||
		!containsString(join.Preds, thenArm.block) || thenArm.block == shape.cond ||
		thenArm.ops < branch.ops {
		return conditionalConsumeIfShapeV1{}, false
	}
	shape.arms = append(shape.arms, conditionalConsumeArmV1{
		state: thenArm, edge: "if_then", opStart: branch.ops, opEnd: thenArm.ops,
	})
	if elseID == "" {
		cond := b.blocks[b.blockIndex[shape.cond]]
		if otherArm.origin != branch.origin || !containsString(join.Preds, shape.cond) ||
			!containsString(cond.Succs, thenID) || !containsString(cond.Succs, join.ID) {
			return conditionalConsumeIfShapeV1{}, false
		}
		shape.arms = append(shape.arms, conditionalConsumeArmV1{
			state: otherArm, edge: "if_else",
			opStart: thenArm.ops, opEnd: thenArm.ops, skipsThen: true,
		})
		return shape, true
	}
	if otherArm.origin == nil || otherArm.origin == branch.origin ||
		!containsString(join.Preds, otherArm.block) || otherArm.block == thenArm.block ||
		otherArm.ops < thenArm.ops {
		return conditionalConsumeIfShapeV1{}, false
	}
	shape.arms = append(shape.arms, conditionalConsumeArmV1{
		state: otherArm, edge: "if_else", opStart: thenArm.ops, opEnd: otherArm.ops,
	})
	return shape, true
}

// conditionalConsumeRuntimeConditionV1 reports whether the if is a runtime
// branch that lowering emits with its `if_then` and `if_else` cleanup. The
// guard is the last operation before the then arm. Lowering folds a condition
// that is a call of core.surface_inspector_enabled, negated or not, and emits
// only the selected arm with none of that cleanup, so an arm release there
// would never run. Such an if, and any guard this cannot find, keeps its
// refusal.
func (b *builder) conditionalConsumeRuntimeConditionV1(
	branch releaseBindingsAtBranchV1,
	cond string,
	source string,
) bool {
	guard := branch.ops - 1
	if guard < 0 || guard >= len(b.ops) || b.ops[guard].Kind != OpGuard ||
		b.ops[guard].Source != source || b.ops[guard].Block != cond {
		return false
	}
	if guard == 0 {
		return true
	}
	last := b.ops[guard-1]
	return last.Block != cond || last.Kind != OpCall ||
		last.CallTarget != "core.surface_inspector_enabled" &&
			last.Note != "core.surface_inspector_enabled"
}

// conditionalConsumeCandidatesV1 returns, in a stable order, the bindings
// live at the branch that one arm consumed while another still holds them.
func (b *builder) conditionalConsumeCandidatesV1(
	branch releaseBindingsAtBranchV1,
	arms []conditionalConsumeArmV1,
) []ReleaseBindingV1 {
	values := map[string][]string{}
	for value, id := range branch.bindings {
		values[id] = append(values[id], value)
	}
	ids := make([]string, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []ReleaseBindingV1
	for _, id := range ids {
		binding, found := b.releaseBindingByID[id]
		if !found || binding.ID != id || len(binding.DropFlags) != 0 ||
			len(releaseDescriptorGuardIDs(b.releasePool, binding.DescriptorID)) != 0 ||
			b.conditionalConsumeOwnerPathV1(id) == "" {
			continue
		}
		if b.ownsInoutReleaseV1() && strings.HasPrefix(binding.BirthID, "entry:param:") {
			// closeInoutBranchOwnersV1 already retires a parameter owner on
			// the arms that keep it.
			continue
		}
		held, consumed, ok := 0, 0, true
		for _, arm := range arms {
			live := false
			for _, value := range values[id] {
				switch arm.state.bindings[value] {
				case id:
					live = true
				case "":
				default:
					// A rebinding on the arm is a generation change, not a
					// conditional consume.
					ok = false
				}
			}
			uses := b.conditionalConsumeArmUsesV1(arm, id)
			switch {
			case live && uses == 0:
				held++
			case !live && uses == 1 && b.conditionalConsumeArmConsumesV1(arm, id):
				consumed++
			default:
				ok = false
			}
		}
		// An Island or non-heap owner, and an owner consumed at another site
		// too, keep their refusal; both checks scan whole tables, so they run
		// only for an owner the arms otherwise admit.
		if ok && held != 0 && consumed != 0 &&
			conditionalConsumeHeapDescriptorV1(b.releasePool, binding.DescriptorID) &&
			b.conditionalConsumeSitesV1(id) == 1 {
			out = append(out, binding)
		}
	}
	return out
}

// conditionalConsumeArmUsesV1 counts the uses of one binding that an arm's
// operations make other than reads.
func (b *builder) conditionalConsumeArmUsesV1(arm conditionalConsumeArmV1, id string) int {
	count := 0
	for index := arm.opStart; index < arm.opEnd && index < len(b.ops); index++ {
		for _, use := range b.ops[index].ReleaseUses {
			if use.BindingID == id {
				count++
			}
		}
	}
	return count
}

func (b *builder) conditionalConsumeArmConsumesV1(arm conditionalConsumeArmV1, id string) bool {
	for index := arm.opStart; index < arm.opEnd && index < len(b.ops); index++ {
		op := b.ops[index]
		if b.collectionEnumBranchTransferV8(op, id) {
			return true
		}
		if op.Kind != OpCall || op.CallDispatch != CallDispatchDirect || op.CallTarget == "" {
			continue
		}
		for _, use := range op.ReleaseUses {
			if use.BindingID == id && use.Role == ReleaseUseConsume {
				return true
			}
		}
	}
	return false
}

// conditionalConsumeSitesV1 counts the operations walked so far that consume
// one binding. Lowering resolves the owner token of a consumed owner at one
// consume site only: an owner consumed on both arms of an if/else, or in an
// arm that returns and again in a later arm, refuses there with "cannot
// resolve physical owner token" even with no join release. Such an owner
// keeps the source refusal instead. The builder checks the count when it
// places a release, and the flush checks it again over the whole walk, which
// also covers a consume site the walk reaches after the join.
func (b *builder) conditionalConsumeSitesV1(id string) int {
	count := 0
	for _, op := range b.ops {
		if b.collectionEnumBranchTransferV8(op, id) {
			count++
			continue
		}
		for _, use := range op.ReleaseUses {
			if use.BindingID == id && use.Role == ReleaseUseConsume {
				count++
				break
			}
		}
	}
	return count
}

// conditionalConsumeHeapDescriptorV1 reports whether every descriptor in one
// release tree is a known heap descriptor. An Island owner, or one that
// holds an Island, keeps its refusal: lowering releases it through the
// closed Island source path, whose link check rejects an arm release (the
// Island conditional consume is a1-compiler-15). Raw runtime-owned storage
// and a generic child are not proven here either.
func conditionalConsumeHeapDescriptorV1(
	pool releasecontract.ReleaseDescriptorPoolV1,
	descriptorID string,
) bool {
	byID := releaseDescriptorsInPool(pool)
	seen := map[string]bool{}
	var heap func(string) bool
	heap = func(id string) bool {
		if seen[id] {
			return true
		}
		seen[id] = true
		descriptor, found := byID[id]
		if !found || descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned {
			return false
		}
		switch descriptor.Layout.Kind {
		case releasecontract.ReleaseLayoutIsland, releasecontract.ReleaseLayoutRuntime:
			return false
		}
		switch descriptor.Action.Kind {
		case releasecontract.ReleaseActionAllocation, releasecontract.ReleaseActionChildren:
		default:
			return false
		}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil || !heap(child.DescriptorID) {
				return false
			}
		}
		return true
	}
	return descriptorID != "" && heap(descriptorID)
}

// stmtListHasClosedConditionalDeferV1 reports whether a statement list holds,
// at any depth, a defer that registerConditionalDeferredOwnedSliceV1 would
// register as a closed conditional deferred owner.
func stmtListHasClosedConditionalDeferV1(fn semantics.CheckedFunc, stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.DeferStmt:
			if _, closed := semantics.CheckedConditionalDeferredOwnedSliceV1(fn, s); closed ||
				stmtListHasClosedConditionalDeferV1(fn, s.Body) {
				return true
			}
		case *frontend.IfStmt:
			if stmtListHasClosedConditionalDeferV1(fn, s.Then) ||
				stmtListHasClosedConditionalDeferV1(fn, s.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if stmtListHasClosedConditionalDeferV1(fn, s.Then) ||
				stmtListHasClosedConditionalDeferV1(fn, s.Else) {
				return true
			}
		case *frontend.WhileStmt:
			if stmtListHasClosedConditionalDeferV1(fn, s.Body) {
				return true
			}
		case *frontend.ForRangeStmt:
			if stmtListHasClosedConditionalDeferV1(fn, s.Body) {
				return true
			}
		case *frontend.MatchStmt:
			for _, matchCase := range s.Cases {
				if stmtListHasClosedConditionalDeferV1(fn, matchCase.Body) {
					return true
				}
			}
		case *frontend.IslandStmt:
			if stmtListHasClosedConditionalDeferV1(fn, s.Body) {
				return true
			}
		case *frontend.UnsafeStmt:
			if stmtListHasClosedConditionalDeferV1(fn, s.Body) {
				return true
			}
		}
	}
	return false
}

// conditionalConsumeOwnerPathV1 names the planner owner of one binding: the
// single owner path whose births include it.
func (b *builder) conditionalConsumeOwnerPathV1(id string) string {
	owner := ""
	for path, births := range b.releaseBirthByOwner {
		if !containsString(births, id) {
			continue
		}
		if owner != "" {
			return ""
		}
		owner = path
	}
	return owner
}

// splitIfSkipEdgeV1 puts an else block on the edge from the condition to the
// join of an if without else, which is where lowering emits `if_else`
// cleanup.
func (b *builder) splitIfSkipEdgeV1(cond string, join string) string {
	return b.splitJoinEdgeV1(cond, join, "if_else")
}

// splitJoinEdgeV1 replaces the edge from one block to a join with a new empty
// block of the given kind, carrying the join's source, between them.
func (b *builder) splitJoinEdgeV1(from string, join string, kind string) string {
	fromIndex, joinIndex := b.blockIndex[from], b.blockIndex[join]
	b.blocks[fromIndex].Succs = removeReleaseEdgeV1(b.blocks[fromIndex].Succs, join)
	b.blocks[joinIndex].Preds = removeReleaseEdgeV1(b.blocks[joinIndex].Preds, from)
	id := fmt.Sprintf("%s:%d", kind, b.blockSeq)
	b.blockSeq++
	b.blockIndex[id] = len(b.blocks)
	b.blocks = append(b.blocks, BasicBlock{
		ID: id, Kind: kind, Source: b.blocks[joinIndex].Source,
	})
	b.addEdge(from, id)
	b.addEdge(id, join)
	return id
}

func removeReleaseEdgeV1(items []string, drop string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item != drop {
			out = append(out, item)
		}
	}
	return out
}

func releaseBindingsHoldV1(state releaseBindingsAtBranchV1, id string) bool {
	for _, held := range state.bindings {
		if held == id {
			return true
		}
	}
	return false
}
