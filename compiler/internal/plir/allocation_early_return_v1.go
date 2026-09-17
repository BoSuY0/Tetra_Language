package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/semantics"
)

func (b *builder) canonicalAllocationEarlyReturnSourceV1() bool {
	if b == nil {
		return false
	}
	sig, ok := b.funcs[b.fn.Name]
	return ok && semantics.HasCanonicalAllocationEarlyReturnV1(b.fn.Decl, sig, b.types)
}

func (b *builder) hasCanonicalAllocationEarlyReturnV1() bool {
	if !b.canonicalAllocationEarlyReturnSourceV1() || len(b.releaseBindings) != 1 {
		return false
	}
	fn := Function{Name: b.fn.Name, Blocks: b.blocks, Ops: b.ops,
		ReleaseBindings: b.releaseBindings, CleanupPlan: b.cleanupPlan()}
	value, ok := b.values[b.releaseBindings[0].ValueID]
	if !ok {
		return false
	}
	// The exact checked source permits only scalar length reads of this owner.
	// Publish that fact only after the independent CFG proof also succeeds.
	value.Escape, value.Borrow = EscapeNoEscape, BorrowNone
	fn.Values = []Value{value}
	if verifyCanonicalAllocationEarlyReturnV1(fn) != nil {
		return false
	}
	b.values[value.ID] = value
	return true
}

// ReleaseLifecycleHasCanonicalAllocationEarlyReturnV1 proves the closed
// absent -> live -> released branch. One allocation dominates both returns;
// each terminal has its own authenticated cleanup action. No owner crosses a
// merge or backedge, and no terminal has an outgoing edge.
func ReleaseLifecycleHasCanonicalAllocationEarlyReturnV1(fn Function) bool {
	return verifyCanonicalAllocationEarlyReturnV1(fn) == nil
}

func verifyCanonicalAllocationEarlyReturnV1(fn Function) error {
	fail := func() error {
		return fmt.Errorf("plir verifier: %s is not a canonical allocation early return", fn.Name)
	}
	if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 1 ||
		len(fn.Blocks) != 3 || len(fn.Ops) != 4 || len(fn.CleanupPlan) != 2 {
		return fail()
	}
	blocks := map[string]BasicBlock{}
	var entry BasicBlock
	for _, block := range fn.Blocks {
		if block.ID == "" {
			return fail()
		}
		if _, exists := blocks[block.ID]; exists {
			return fail()
		}
		blocks[block.ID] = block
		if block.Entry {
			if entry.ID != "" || block.Kind != "entry" {
				return fail()
			}
			entry = block
		}
	}
	if entry.ID == "" || entry.Exit || len(entry.Preds) != 0 || len(entry.Ops) != 2 {
		return fail()
	}
	var terminals []BasicBlock
	for _, block := range fn.Blocks {
		if block.ID == entry.ID {
			continue
		}
		if block.Kind != "if_then" && block.Kind != "if_join" ||
			!block.Exit || len(block.Ops) != 1 || len(block.Succs) != 0 ||
			!sameUniquePLIRIDs(block.Preds, []string{entry.ID}) {
			return fail()
		}
		terminals = append(terminals, block)
	}
	if terminals[0].Kind == terminals[1].Kind ||
		!sameUniquePLIRIDs(entry.Succs, []string{terminals[0].ID, terminals[1].ID}) {
		return fail()
	}
	if err := verifyCanonicalLoopOperationMembership(fn, blocks); err != nil {
		return err
	}
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		if _, exists := ops[op.ID]; exists {
			return fail()
		}
		ops[op.ID] = op
	}
	binding := fn.ReleaseBindings[0]
	valueCount := 0
	for _, value := range fn.Values {
		if value.ID != binding.ValueID {
			continue
		}
		valueCount++
		if value.Escape != EscapeNoEscape || value.Borrow != BorrowNone {
			return fail()
		}
	}
	if valueCount != 1 {
		return fail()
	}
	if strings.HasPrefix(binding.BirthID, "entry:") || len(binding.DropFlags) != 0 {
		return fail()
	}
	produce, guard := ops[entry.Ops[0]], ops[entry.Ops[1]]
	if produce.Kind != OpAllocIntent || len(produce.ReleaseUses) != 1 ||
		len(produce.Outputs) != 1 || guard.Kind != OpGuard || len(guard.Inputs) != 1 ||
		len(guard.ReleaseUses) != 0 || len(guard.Outputs) != 0 {
		return fail()
	}
	use := produce.ReleaseUses[0]
	ordinal := exactReleaseOutputOrdinal(binding.ValueID, produce.Outputs)
	if ordinal < 0 || binding.BirthID != fmt.Sprintf("%s:output:%d", produce.ID, ordinal) ||
		use.Role != ReleaseUseProduce || use.BindingID != binding.ID ||
		use.DescriptorID != binding.DescriptorID || use.LeafPath != "" || len(use.GuardIDs) != 0 {
		return fail()
	}
	owner := ""
	cleanups := map[string]bool{}
	for index, action := range fn.CleanupPlan {
		if action.Kind != cleanupKindOwnedValue || action.Order != index ||
			action.OwnerPath == "" || action.ReleaseBindingID != binding.ID ||
			action.ReleaseDescriptorID != binding.DescriptorID || action.LeafPath != "" ||
			len(action.GuardIDs) != 0 || len(action.AggregateFieldCleanup) != 0 ||
			cleanups[action.Source] {
			return fail()
		}
		if owner == "" {
			owner = action.OwnerPath
		}
		if action.OwnerPath != owner {
			return fail()
		}
		cleanups[action.Source] = true
	}
	if !releaseOperationValueMatches(binding.ValueID, owner) {
		return fail()
	}
	for _, input := range guard.Inputs {
		if releaseOperationValueMatches(binding.ValueID, input) {
			return fail()
		}
	}
	for _, block := range terminals {
		ret := ops[block.Ops[0]]
		if ret.Kind != OpReturn || ret.Source == "" || len(ret.ReleaseUses) != 0 ||
			len(ret.Inputs) != 1 || len(ret.Outputs) != 0 || !cleanups["return@"+ret.Source] {
			return fail()
		}
		delete(cleanups, "return@"+ret.Source)
		if !allocationLengthPathV1(ret.Inputs[0], owner) {
			return fail()
		}
	}
	if len(cleanups) != 0 {
		return fail()
	}
	return nil
}

// exprPath flattens checked plus/minus trees into space-separated operands.
// Accept only exact length reads and decimal literals, with alternating binary
// operators. No calls, aliases, pointer fields or unknown expressions qualify.
func allocationLengthPathV1(path, owner string) bool {
	parts := strings.Split(path, " ")
	if owner == "" || len(parts)%2 != 1 {
		return false
	}
	for index, part := range parts {
		if index%2 == 1 {
			if part != "+" && part != "-" {
				return false
			}
			continue
		}
		if part == owner+".len" {
			continue
		}
		number, err := strconv.ParseInt(part, 10, 64)
		if err != nil || strconv.FormatInt(number, 10) != part {
			return false
		}
	}
	return true
}
