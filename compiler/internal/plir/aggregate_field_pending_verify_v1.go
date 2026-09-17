package plir

import "fmt"

// VerifyPendingAggregateFieldReplacementsV1 proves the complete constructor
// delta and the exact old leaf destruction. No partial aggregate transfer is
// authorized by this operation.
func VerifyPendingAggregateFieldReplacementsV1(fn Function) error {
	constructors, positions := aggregateConstructorsV1(fn.Ops)
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for index, op := range fn.Ops {
		change := op.AggregateFieldReplacement
		if change == nil {
			continue
		}
		fail := func(reason string) error {
			return fmt.Errorf("plir: field replacement %s: %s", op.ID, reason)
		}
		previous, known := constructors[change.PreviousOrigin]
		if !releaseLifecycleIsStraightLine(fn) || index == 0 || !known ||
			positions[previous.ID] >= index || op.Kind != OpAggregate ||
			len(op.Inputs) != 2 || len(op.Outputs) != 1 || len(previous.Outputs) != 1 ||
			op.Outputs[0] != previous.Outputs[0] || op.Inputs[0] != previous.Outputs[0] ||
			len(op.ReleaseUses) != 0 || len(op.AggregateTransfers) != 0 ||
			op.AggregateOrigin != "" || op.AggregateOverwriteOrigin != "" ||
			len(op.AggregateConstructor) == 0 ||
			len(op.AggregateConstructor) != len(previous.AggregateConstructor) {
			return fail("missing exact previous constructor and complete field coverage")
		}
		oldRows := map[string]ReleaseAggregateTransferV1{}
		for _, row := range previous.AggregateConstructor {
			binding, exists := bindings[row.SourceBindingID]
			if !exists || len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" ||
				binding.Tokens[0].TokenValueID != row.SourceTokenValueID ||
				!aggregateConstructorSourceMatchesV1(previous, row, binding.ValueID,
					constructors, positions, map[string]bool{}) {
				return fail("previous constructor lacks exact original leaf provenance")
			}
			oldRows[row.TargetLeafPath] = row
		}
		oldRow, replaced := oldRows[change.LeafPath]
		old, exists := bindings[oldRow.SourceBindingID]
		drop := fn.Ops[index-1]
		if !replaced || !exists || len(old.Tokens) != 1 || old.Tokens[0].LeafPath != "" ||
			drop.ID != change.DropOperation || drop.Kind != OpRelease || drop.Source != op.Source ||
			len(drop.Inputs) != 1 || drop.Inputs[0] != old.ValueID || len(drop.ReleaseUses) != 1 ||
			drop.ReleaseUses[0].Role != ReleaseUseDrop || drop.ReleaseUses[0].LeafPath != "" ||
			drop.ReleaseUses[0].BindingID != old.ID ||
			drop.ReleaseUses[0].DescriptorID != old.DescriptorID {
			return fail("missing exact preceding old leaf drop")
		}
		seen := map[string]bool{}
		for _, row := range op.AggregateConstructor {
			prior, found := oldRows[row.TargetLeafPath]
			if !found || seen[row.TargetLeafPath] {
				return fail("duplicate or invented destination leaf")
			}
			seen[row.TargetLeafPath] = true
			if row.TargetLeafPath != change.LeafPath {
				if row.SourceBindingID != prior.SourceBindingID ||
					row.SourceTokenValueID != prior.SourceTokenValueID ||
					row.SourceOrigin != previous.ID || row.SourceLeafPath != row.TargetLeafPath {
					return fail("unchanged sibling lost its original token ancestry")
				}
				continue
			}
			next, exists := bindings[row.SourceBindingID]
			if !exists || next.ID == old.ID || len(next.Tokens) != 1 ||
				next.Tokens[0].LeafPath != "" || next.Tokens[0].TokenValueID != row.SourceTokenValueID ||
				next.DescriptorID != old.DescriptorID ||
				!releaseOperationValueMatches(next.ValueID, op.Inputs[1]) ||
				row.SourceOrigin != "" || row.SourceLeafPath != "" {
				return fail("replacement is not a distinct exact input allocation")
			}
			for _, sibling := range oldRows {
				if sibling.SourceBindingID == next.ID {
					return fail("replacement aliases previous allocation authority")
				}
			}
		}
	}
	return nil
}

// Every intervening delta already proves a drop of its replaced allocation and
// exact preservation of its other leaves. The terminal claim may own the last
// constructor in this chain rather than the original whole-root replacement.
func aggregateFieldDescendsFromV1(
	current, ancestor string, constructors map[string]Operation, positions map[string]int,
) bool {
	seen := map[string]bool{}
	for current != "" && !seen[current] {
		if current == ancestor {
			return true
		}
		seen[current] = true
		op, exists := constructors[current]
		if !exists || op.AggregateFieldReplacement == nil {
			return false
		}
		previous := op.AggregateFieldReplacement.PreviousOrigin
		if _, known := constructors[previous]; !known || positions[previous] >= positions[current] {
			return false
		}
		current = previous
	}
	return false
}
