package plir

import (
	"fmt"
	"strings"
)

// verifyCanonicalBlockLocalReleaseLifecycleV1 proves the release shape that
// needs no merge-point reasoning: every owner is born and released inside one
// basic block, and nothing between the two can leave that block.
//
// A basic block runs to its end once it is entered. So if the produce and the
// drop of an owner sit in the same block, in that order, with no operation in
// between that can transfer control out of the block, then the pair executes
// together on every path that reaches the block, and however many times the
// block is entered. The owner is therefore absent on every control-flow edge of
// the function, which is what the release lowering needs and all it needs.
//
// This subsumes no existing proof and replaces none. The canonical loop proof
// still owns the shapes where an owner is reasoned about across a backedge, and
// the closed raw Memory proof still owns the raw boundary. The quarantine lifts
// when any one of the three accepts.
//
// What it deliberately does not prove: an owner live across any edge. Two arms
// that each release the same owner, a release after an early return, a release
// after the loop that allocated -- all of those need a per-binding lattice with
// a "maybe consumed" state at merge points, and all of them stay quarantined.
func verifyCanonicalBlockLocalReleaseLifecycleV1(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	if err := canonicalBlockLocalMaterializedCFGV1(fn); err != nil {
		return err
	}
	if err := canonicalBlockLocalOperationMembershipV1(fn, blocks); err != nil {
		return err
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" {
			return fmt.Errorf(
				"plir verifier: %s block-local release binding has cleanup",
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
				"plir verifier: %s block lifecycle has entry binding %q",
				fn.Name,
				binding.ID,
			)
		}
		value, exists := values[binding.ValueID]
		if !exists || canonicalLoopValueEscapesV1(value) ||
			value.Borrow != BorrowNone {
			return fmt.Errorf(
				"plir verifier: %s block binding %q can escape or borrow",
				fn.Name,
				binding.ID,
			)
		}
		window, blockID, err := canonicalBlockLocalOwnerWindowV1(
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
		if err := canonicalBlockLocalWindowIsInertV1(
			fn,
			binding.ID,
			blocks[blockID],
			ops,
			positions[blockID],
			window,
		); err != nil {
			return err
		}
		if err := canonicalBlockLocalOwnerDoesNotEscapeV1(
			fn,
			binding.ValueID,
			binding.TypeName,
			window,
			blockID,
			positions[blockID],
		); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseLifecycleHasCanonicalBlockLocalReleaseV1 exposes the exact proof
// boundary to lowering. Callers must not infer it from any weaker signal, such
// as the mere absence of a loop.
func ReleaseLifecycleHasCanonicalBlockLocalReleaseV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 &&
		verifyCanonicalBlockLocalReleaseLifecycleV1(fn) == nil
}

// canonicalBlockLocalMaterializedCFGV1 rejects a function whose control flow is
// still carried by a placeholder operation. A position inside a block proves
// nothing while an operation in that block stands for an unexpanded region.
//
// OpForSlice used to be refused here alongside the boundary, and that was the
// right call while a for-range body had no loop targets: a break inside it drew
// no edge, so the body's blocks did not say where control actually went. The
// body has those targets now, and the operation itself sits in a real for_header
// with an edge to the body and an edge past the loop. It is the loop's step, not
// a region left unexpanded, so it no longer disqualifies the positions around it.
func canonicalBlockLocalMaterializedCFGV1(fn Function) error {
	for _, op := range fn.Ops {
		if op.Kind != OpControlFlowBoundary {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s block-local release lifecycle has " +
				"unmaterialized control flow at %q"),
			fn.Name,
			op.ID,
		)
	}
	return nil
}

// canonicalBlockLocalOperationMembershipV1 requires every operation to belong
// to exactly one block and to be listed by it. The proof reads an operation's
// position inside a block as a position in time, which is meaningless for an
// operation that is in no block or in two.
func canonicalBlockLocalOperationMembershipV1(
	fn Function,
	blocks map[string]BasicBlock,
) error {
	counts := map[string]int{}
	for _, block := range fn.Blocks {
		for _, opID := range block.Ops {
			counts[opID]++
		}
	}
	for _, op := range fn.Ops {
		if op.Block == "" || counts[op.ID] != 1 ||
			!containsString(blocks[op.Block].Ops, op.ID) {
			return fmt.Errorf(
				"plir verifier: %s block operation %q has invalid block membership",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func canonicalBlockLocalOperationOrderV1(
	blocks []BasicBlock,
) map[string]map[string]int {
	positions := make(map[string]map[string]int, len(blocks))
	for _, block := range blocks {
		order := make(map[string]int, len(block.Ops))
		for index, opID := range block.Ops {
			order[opID] = index
		}
		positions[block.ID] = order
	}
	return positions
}

// canonicalBlockLocalOwnerWindowV1 names the single produce/drop pair of one
// owner and the block both halves live in. The window type is shared with the
// canonical loop proof because it describes the same thing: the two operations
// that carry a lifecycle, by block position and by identity.
func canonicalBlockLocalOwnerWindowV1(
	fn Function,
	bindingID string,
	valueID string,
	birthID string,
	events []canonicalLoopReleaseEventV1,
	positions map[string]map[string]int,
) (canonicalLoopOwnerWindowV1, string, error) {
	window := canonicalLoopOwnerWindowV1{produceOrdinal: -1, dropOrdinal: -1}
	blockID := ""
	for _, event := range events {
		if event.op.Kind == OpReturn || event.op.Kind == OpThrow {
			return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
				"plir verifier: %s block binding %q leaves the function at %q",
				fn.Name,
				bindingID,
				event.op.ID,
			)
		}
		if blockID == "" {
			blockID = event.op.Block
		}
		if event.op.Block == "" || event.op.Block != blockID {
			return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
				"plir verifier: %s block binding %q is not confined to one block",
				fn.Name,
				bindingID,
			)
		}
		ordinal, exists := positions[blockID][event.op.ID]
		if !exists {
			return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
				"plir verifier: %s block binding %q has an unbound operation",
				fn.Name,
				bindingID,
			)
		}
		switch event.use.Role {
		case ReleaseUseProduce:
			if window.produceOpID != "" {
				return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
					"plir verifier: %s block binding %q has duplicate produce",
					fn.Name,
					bindingID,
				)
			}
			// Only an allocation counts as a birth. A call result, an
			// aggregate field or any other producer means the storage was
			// created outside this block, so releasing it here is a transfer
			// and not the local lifecycle this proof reasons about.
			if event.op.Kind != OpAllocIntent {
				return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
					"plir verifier: %s block binding %q is not born by an allocation",
					fn.Name,
					bindingID,
				)
			}
			birthOrdinal := exactReleaseOutputOrdinal(valueID, event.op.Outputs)
			wantBirth := fmt.Sprintf("%s:output:%d", event.op.ID, birthOrdinal)
			if birthOrdinal < 0 || birthID != wantBirth {
				return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
					"plir verifier: %s block binding %q has invalid produce birth",
					fn.Name,
					bindingID,
				)
			}
			window.produceOrdinal = ordinal
			window.produceOpID = event.op.ID
		case ReleaseUseDrop:
			if window.dropOpID != "" {
				return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
					"plir verifier: %s block binding %q has duplicate drop",
					fn.Name,
					bindingID,
				)
			}
			window.dropOrdinal = ordinal
			window.dropOpID = event.op.ID
		default:
			return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
				"plir verifier: %s block binding %q has unsupported role %q",
				fn.Name,
				bindingID,
				event.use.Role,
			)
		}
	}
	// An empty operation identity, not a negative ordinal, is the test for a
	// missing half: block ordinal zero is a legitimate position.
	if window.produceOpID == "" || window.dropOpID == "" ||
		window.produceOpID == window.dropOpID {
		return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
			"plir verifier: %s block binding %q must have one produce and one drop",
			fn.Name,
			bindingID,
		)
	}
	if window.produceOrdinal >= window.dropOrdinal {
		return canonicalLoopOwnerWindowV1{}, "", fmt.Errorf(
			"plir verifier: %s block binding %q is released before it is born",
			fn.Name,
			bindingID,
		)
	}
	return window, blockID, nil
}

// canonicalBlockLocalWindowIsInertV1 is the half of the proof the canonical
// loop proof never needed. The loop proof judges only the operations that
// mention the owner; this one also judges the operations that do not.
//
// The whole argument rests on the block running to its end once entered, so an
// operation between the produce and the drop that can transfer control out of
// the block -- a call whose callee throws, a return, a throw -- would skip the
// drop and leak the allocation. Every such operation is rejected by name below.
func canonicalBlockLocalWindowIsInertV1(
	fn Function,
	bindingID string,
	block BasicBlock,
	ops map[string]Operation,
	positions map[string]int,
	window canonicalLoopOwnerWindowV1,
) error {
	for _, opID := range block.Ops {
		ordinal, exists := positions[opID]
		if !exists || ordinal <= window.produceOrdinal ||
			ordinal >= window.dropOrdinal {
			continue
		}
		op := ops[opID]
		if canonicalBlockLocalInertOpcodeV1(op.Kind) {
			continue
		}
		return fmt.Errorf(
			"plir verifier: %s block binding %q can be skipped by %s at %q",
			fn.Name,
			bindingID,
			op.Kind,
			opID,
		)
	}
	return nil
}

// canonicalBlockLocalInertOpcodeV1 is the allow-list of operations that may sit
// between a produce and its drop inside one block.
//
// The question here is only about control: an operation qualifies when it
// cannot hand control to anywhere but the next operation in the same block.
// Whether it could retain the owner is a separate question, answered per value
// by canonicalBlockLocalOwnerDoesNotEscapeV1.
//
// An operation that faults -- an allocation the runtime cannot satisfy, an
// index outside its bounds, a malformed release token -- ends the process
// rather than resuming somewhere else, so it does not skip the drop in any
// sense this proof cares about.
//
// The rejected opcodes and why:
//
//	call            a callee that throws unwinds past the drop
//	actor_send      delivery can suspend or fail out of the block
//	return          leaves the function before the drop
//	throw           leaves the function before the drop
//	guard           the block branches here, so later operations are on an edge
//	unsafe_boundary unconstrained by construction
//	control_flow_boundary, for_slice
//	                unmaterialized CFG, already rejected function-wide
//
// The default arm rejects, so an opcode added to PLIR after this proof was
// written is denied until someone classifies it here by hand.
func canonicalBlockLocalInertOpcodeV1(kind OperationKind) bool {
	switch kind {
	case OpAllocIntent, OpAggregate, OpAssign, OpClosure, OpGlobalStore,
		OpIndexLoad, OpIndexStore, OpPrint, OpRelease, OpSliceWindow:
		return true
	default:
		return false
	}
}

// canonicalBlockLocalOwnerDoesNotEscapeV1 proves that the owner value cannot
// outlive its drop, reusing the canonical loop confinement rule: outside its
// own produce and drop, the owner may appear only as the base of a confined
// element access in the same block, strictly between the two.
func canonicalBlockLocalOwnerDoesNotEscapeV1(
	fn Function,
	valueID string,
	typeName string,
	window canonicalLoopOwnerWindowV1,
	blockID string,
	positions map[string]int,
) error {
	for _, op := range fn.Ops {
		if op.ID == window.produceOpID || op.ID == window.dropOpID {
			continue
		}
		if !releaseOperationValuesContain(valueID, op.Inputs) &&
			!releaseOperationValuesContain(valueID, op.Outputs) {
			continue
		}
		if canonicalLoopOwnerUseIsConfinedV1(
			op,
			valueID,
			typeName,
			window,
			blockID,
			positions,
		) {
			continue
		}
		return fmt.Errorf(
			"plir verifier: %s block owner value %q escapes through %s",
			fn.Name,
			valueID,
			op.ID,
		)
	}
	return nil
}
