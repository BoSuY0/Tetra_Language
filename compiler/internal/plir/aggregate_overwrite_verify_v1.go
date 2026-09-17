package plir

import "fmt"

// An implicit overwrite drop must sit between the replacement constructor and
// its installation. A later claim must own that exact replacement generation.
func VerifyAggregateOverwriteContinuityV1(fn Function) error {
	if err := VerifyPendingAggregateFieldReplacementsV1(fn); err != nil {
		return err
	}
	constructors, positions := aggregateConstructorsV1(fn.Ops)
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for index, op := range fn.Ops {
		if op.AggregateOverwriteOrigin == "" {
			continue
		}
		fail := func(reason string) error {
			return fmt.Errorf("plir: aggregate overwrite %s lacks replacement continuity: %s",
				op.ID, reason)
		}
		if !releaseLifecycleIsStraightLine(fn) || op.Kind != OpRelease || index == 0 ||
			index+1 >= len(fn.Ops) || len(op.ReleaseUses) != 1 || len(op.Inputs) != 1 {
			return fail("invalid release operation shape")
		}
		use := op.ReleaseUses[0]
		old, exists := bindings[use.BindingID]
		constructor, install := fn.Ops[index-1], fn.Ops[index+1]
		if !exists || use.Role != ReleaseUseDrop || use.LeafPath != "" ||
			use.DescriptorID != old.DescriptorID || op.Inputs[0] != old.ValueID ||
			constructor.ID != op.AggregateOverwriteOrigin || constructor.Kind != OpAggregate ||
			len(constructor.AggregateConstructor) == 0 || len(constructor.Outputs) != 1 ||
			!releaseOperationValueMatches(old.ValueID, constructor.Outputs[0]) || install.Kind != OpAssign ||
			install.Source != op.Source || len(install.Outputs) != 1 || len(install.Inputs) != 1 ||
			!releaseOperationValueMatches(old.ValueID, install.Outputs[0]) ||
			!releaseOperationValueMatches(old.ValueID, install.Inputs[0]) {
			return fail("constructor, destruction, and installation do not match")
		}
		claims := 0
		for _, claim := range fn.Ops[index+2:] {
			direct := aggregateFieldDescendsFromV1(claim.AggregateOrigin, constructor.ID,
				constructors, positions)
			forwarded := aggregateClaimForwardsV1(claim, constructor, constructors, positions, bindings)
			if (!direct && !forwarded) || claim.Kind != OpAggregate || len(claim.Outputs) != 1 ||
				len(claim.AggregateTransfers) == 0 {
				continue
			}
			for _, produce := range claim.ReleaseUses {
				if produce.Role != ReleaseUseProduce {
					continue
				}
				next, exists := bindings[produce.BindingID]
				if exists && next.ID != old.ID && next.BirthID == claim.ID+":output:0" &&
					releaseOperationValueMatches(next.ValueID, claim.Outputs[0]) &&
					(forwarded || next.ValueID == old.ValueID &&
						next.DescriptorID == old.DescriptorID && next.TypeName == old.TypeName) {
					claims++
				}
			}
		}
		if claims != 1 {
			return fail(fmt.Sprintf("replacement claim count %d", claims))
		}
	}
	return nil
}
