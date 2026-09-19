package plir

import (
	"fmt"
	"strings"
)

// verifyCanonicalLoopLocalAllocationDropLifecycle proves the one bounded-loop
// CFG the canonical release lowering admits. The header sees an absent owner on
// the preheader edge. The body transfer is absent -> present -> absent, so the
// backedge reaches the header in the same state and, by induction, so does the
// zero-iteration exit. Anything else keeps the old quarantine: this is a proof
// of one shape, not a CFG dataflow lattice.
func verifyCanonicalLoopLocalAllocationDropLifecycle(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	if len(blocks) != 4 {
		return fmt.Errorf(
			"plir verifier: %s non-linear release lifecycle is not a canonical loop",
			fn.Name,
		)
	}
	header, body, after, err := canonicalLoopBlocksV1(fn)
	if err != nil {
		return err
	}
	if err := canonicalLoopEdgesV1(fn, header, body, after); err != nil {
		return err
	}
	if err := verifyCanonicalLoopOperationMembership(fn, blocks); err != nil {
		return err
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" {
			return fmt.Errorf("plir verifier: %s loop-local release binding has cleanup", fn.Name)
		}
	}
	uses, guardCount, err := canonicalLoopReleaseUsesV1(fn, header)
	if err != nil {
		return err
	}
	if guardCount != 1 {
		return fmt.Errorf(
			"plir verifier: %s canonical release loop must have one header guard",
			fn.Name,
		)
	}
	bodyOrder := make(map[string]int, len(body.Ops))
	for index, id := range body.Ops {
		bodyOrder[id] = index
	}
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			return fmt.Errorf(
				"plir verifier: %s loop lifecycle has entry binding %q",
				fn.Name,
				binding.ID,
			)
		}
		value, exists := values[binding.ValueID]
		if !exists || canonicalLoopValueEscapesV1(value) ||
			value.Borrow != BorrowNone {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q can escape or borrow",
				fn.Name,
				binding.ID,
			)
		}
		bindingUses := uses[binding.ID]
		if len(bindingUses) != 2 {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q must have one produce and one drop",
				fn.Name,
				binding.ID,
			)
		}
		produce, drop, err := canonicalLoopProduceDropV1(
			fn,
			binding.ID,
			binding.ValueID,
			binding.BirthID,
			bindingUses,
			body.ID,
			bodyOrder,
		)
		if err != nil {
			return err
		}
		if produce >= drop {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q does not return to the absent state",
				fn.Name,
				binding.ID,
			)
		}
		if err := verifyCanonicalLoopBindingDoesNotEscape(
			fn,
			binding.ValueID,
			bindingUses[0].op.ID,
			bindingUses[1].op.ID,
		); err != nil {
			return err
		}
		// The unique produce/drop pair has no bypass and no escape, so an
		// absent owner on the preheader edge stays absent on every backedge.
	}
	return nil
}

// ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1 exposes the exact proof
// boundary to lowering. Callers must not infer CFG soundness from any weaker
// signal, such as the mere presence of a while header.
func ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 &&
		verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil
}

func canonicalLoopBlocksV1(fn Function) (BasicBlock, BasicBlock, BasicBlock, error) {
	var header, body, after BasicBlock
	for _, block := range fn.Blocks {
		switch block.Kind {
		case "while_header":
			if header.ID != "" {
				return header, body, after, fmt.Errorf(
					"plir verifier: %s has multiple release loop headers",
					fn.Name,
				)
			}
			header = block
		case "while_body":
			if body.ID != "" {
				return header, body, after, fmt.Errorf(
					"plir verifier: %s has multiple release loop bodies",
					fn.Name,
				)
			}
			body = block
		case "while_after":
			if after.ID != "" {
				return header, body, after, fmt.Errorf(
					"plir verifier: %s has multiple release loop exits",
					fn.Name,
				)
			}
			after = block
		}
	}
	if header.ID == "" || body.ID == "" || after.ID == "" {
		return header, body, after, fmt.Errorf(
			"plir verifier: %s non-linear release lifecycle is not a canonical loop",
			fn.Name,
		)
	}
	return header, body, after, nil
}

func canonicalLoopEdgesV1(fn Function, header, body, after BasicBlock) error {
	var entry BasicBlock
	for _, block := range fn.Blocks {
		if !block.Entry {
			continue
		}
		if entry.ID != "" {
			return fmt.Errorf("plir verifier: %s has multiple loop entries", fn.Name)
		}
		entry = block
	}
	if entry.ID == "" || entry.Kind != "entry" || len(entry.Preds) != 0 ||
		len(body.Succs) != 1 || len(after.Succs) != 0 ||
		!sameUniquePLIRIDs(entry.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(header.Preds, []string{entry.ID, body.ID}) ||
		!sameUniquePLIRIDs(header.Succs, []string{body.ID, after.ID}) ||
		!sameUniquePLIRIDs(body.Preds, []string{header.ID}) ||
		!sameUniquePLIRIDs(body.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(after.Preds, []string{header.ID}) {
		return fmt.Errorf(
			"plir verifier: %s has invalid canonical release loop edges",
			fn.Name,
		)
	}
	return nil
}

type canonicalLoopReleaseEventV1 struct {
	op  Operation
	use ReleaseUseV1
}

func canonicalLoopReleaseUsesV1(
	fn Function,
	header BasicBlock,
) (map[string][]canonicalLoopReleaseEventV1, int, error) {
	uses := make(map[string][]canonicalLoopReleaseEventV1, len(fn.ReleaseBindings))
	guardCount := 0
	for _, op := range fn.Ops {
		if op.Kind == OpGuard {
			guardCount++
		}
		if op.Kind == OpForSlice || op.Kind == OpControlFlowBoundary ||
			(op.Kind == OpGuard && op.Block != header.ID) {
			return nil, 0, fmt.Errorf(
				"plir verifier: %s has unsupported release control flow",
				fn.Name,
			)
		}
		for _, use := range op.ReleaseUses {
			uses[use.BindingID] = append(
				uses[use.BindingID],
				canonicalLoopReleaseEventV1{op: op, use: use},
			)
		}
	}
	return uses, guardCount, nil
}

func canonicalLoopProduceDropV1(
	fn Function,
	bindingID string,
	valueID string,
	birthID string,
	events []canonicalLoopReleaseEventV1,
	bodyID string,
	bodyOrder map[string]int,
) (int, int, error) {
	produce, drop := -1, -1
	for _, event := range events {
		if event.op.Block != bodyID || event.op.Kind == OpReturn {
			return 0, 0, fmt.Errorf(
				"plir verifier: %s loop binding %q escapes its body",
				fn.Name,
				bindingID,
			)
		}
		ordinal, exists := bodyOrder[event.op.ID]
		if !exists {
			return 0, 0, fmt.Errorf(
				"plir verifier: %s loop binding %q has an unbound body operation",
				fn.Name,
				bindingID,
			)
		}
		switch event.use.Role {
		case ReleaseUseProduce:
			if produce >= 0 {
				return 0, 0, fmt.Errorf(
					"plir verifier: %s loop binding %q has duplicate produce",
					fn.Name,
					bindingID,
				)
			}
			birthOrdinal := exactReleaseOutputOrdinal(valueID, event.op.Outputs)
			wantBirth := fmt.Sprintf("%s:output:%d", event.op.ID, birthOrdinal)
			if birthOrdinal < 0 || birthID != wantBirth {
				return 0, 0, fmt.Errorf(
					"plir verifier: %s loop binding %q has invalid produce birth",
					fn.Name,
					bindingID,
				)
			}
			produce = ordinal
		case ReleaseUseDrop:
			if drop >= 0 {
				return 0, 0, fmt.Errorf(
					"plir verifier: %s loop binding %q has duplicate drop",
					fn.Name,
					bindingID,
				)
			}
			drop = ordinal
		default:
			return 0, 0, fmt.Errorf(
				"plir verifier: %s loop binding %q has unsupported role %q",
				fn.Name,
				bindingID,
				event.use.Role,
			)
		}
	}
	if produce < 0 || drop < 0 {
		return 0, 0, fmt.Errorf(
			"plir verifier: %s loop binding %q must have one produce and one drop",
			fn.Name,
			bindingID,
		)
	}
	return produce, drop, nil
}

func verifyCanonicalLoopOperationMembership(fn Function, blocks map[string]BasicBlock) error {
	counts := map[string]int{}
	for _, block := range fn.Blocks {
		for _, opID := range block.Ops {
			counts[opID]++
		}
	}
	for _, op := range fn.Ops {
		if op.Block == "" || counts[op.ID] != 1 {
			return fmt.Errorf(
				"plir verifier: %s loop operation %q has invalid block membership",
				fn.Name,
				op.ID,
			)
		}
		if !containsString(blocks[op.Block].Ops, op.ID) {
			return fmt.Errorf(
				"plir verifier: %s loop operation %q is not in its block",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func verifyCanonicalLoopBindingDoesNotEscape(fn Function, valueID, firstID, secondID string) error {
	for _, op := range fn.Ops {
		if op.ID == firstID || op.ID == secondID {
			continue
		}
		if releaseOperationValuesContain(valueID, op.Inputs) ||
			releaseOperationValuesContain(valueID, op.Outputs) {
			return fmt.Errorf(
				"plir verifier: %s loop owner value %q escapes through %s",
				fn.Name,
				valueID,
				op.ID,
			)
		}
	}
	return nil
}

func sameUniquePLIRIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := make(map[string]bool, len(got))
	for _, id := range got {
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			return false
		}
	}
	return true
}

// canonicalLoopValueEscapesV1 reports whether a value is known to escape. A
// fresh allocation intent carries EscapeConservative until the memory-facts
// pass refines it, so an unrefined state is not evidence of an escape here;
// verifyCanonicalLoopBindingDoesNotEscape supplies the real proof by showing
// the owner value reaches no operation but its own produce and drop.
func canonicalLoopValueEscapesV1(value Value) bool {
	switch value.Escape {
	case EscapeNoEscape, EscapeUnknown, EscapeConservative:
		return false
	default:
		return true
	}
}
