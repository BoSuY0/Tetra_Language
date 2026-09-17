package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// VerifyAggregateReleaseContinuityV1 lets native lowering reuse the same
// constructor/token provenance proof after binding release plans to PLIR.
func VerifyAggregateReleaseContinuityV1(fn Function, pool ReleaseDescriptorPoolV1) error {
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		if _, duplicate := bindings[binding.ID]; duplicate {
			return fmt.Errorf("plir verifier: duplicate aggregate release binding %q", binding.ID)
		}
		bindings[binding.ID] = binding
	}
	return verifyAggregateReleaseContinuityV1(fn, bindings, releaseDescriptorsInPool(pool))
}

func verifyAggregateReleaseContinuityV1(
	fn Function, bindings map[string]ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if err := verifyAggregateFieldRestoresV1(fn, bindings, descriptors); err != nil {
		return err
	}
	if err := VerifyPendingAggregateFieldReplacementsV1(fn); err != nil {
		return err
	}
	constructors := map[string]Operation{}
	positions := map[string]int{}
	for position, op := range fn.Ops {
		if len(op.AggregateConstructor) != 0 {
			if op.Kind != OpAggregate || len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 ||
				len(op.AggregateTransfers) != 0 || op.AggregateOrigin != "" {
				return fmt.Errorf("plir verifier: invalid aggregate constructor %s", op.ID)
			}
			previous := ""
			for _, row := range op.AggregateConstructor {
				if row.TargetLeafPath == "" || row.TargetLeafPath <= previous ||
					row.SourceBindingID == "" || row.SourceTokenValueID == "" {
					return fmt.Errorf("plir verifier: noncanonical constructor fields in %s", op.ID)
				}
				previous = row.TargetLeafPath
			}
			constructors[op.ID] = op
			positions[op.ID] = position
		}
		if len(op.AggregateTransfers) == 0 {
			if op.AggregateOrigin != "" {
				return fmt.Errorf("plir verifier: aggregate origin without ownership claim")
			}
			continue
		}
		fail := func(reason string) error {
			return fmt.Errorf("plir verifier: %s operation %s aggregate continuity: %s",
				fn.Name, op.ID, reason)
		}
		if op.Kind != OpAggregate || len(op.Outputs) != 1 {
			return fail("requires one aggregate output")
		}
		transfers := map[string]bool{}
		var targetID string
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseTransfer:
				if transfers[use.BindingID] {
					return fail("duplicate source transfer")
				}
				transfers[use.BindingID] = true
			case ReleaseUseProduce:
				if targetID != "" {
					return fail("multiple destination bindings")
				}
				targetID = use.BindingID
			default:
				return fail("unsupported release role")
			}
		}
		target, ok := bindings[targetID]
		if !ok || target.BirthID != op.ID+":output:0" ||
			!releaseOperationValueMatches(target.ValueID, op.Outputs[0]) {
			return fail("destination lacks exact aggregate birth")
		}
		origin, known := constructors[op.AggregateOrigin]
		if !known || !releaseOperationValueMatches(target.ValueID, origin.Outputs[0]) ||
			len(origin.AggregateConstructor) != len(op.AggregateTransfers) {
			return fail("missing exact preceding constructor origin")
		}
		constructed := map[string]ReleaseAggregateTransferV1{}
		for _, row := range origin.AggregateConstructor {
			if _, duplicate := constructed[row.TargetLeafPath]; duplicate {
				return fail("duplicate constructor field")
			}
			constructed[row.TargetLeafPath] = row
		}
		leafDescriptors := map[string]string{}
		if !unconditionalStructAllocationLeavesV1(target.DescriptorID, "", descriptors,
			leafDescriptors, map[string]bool{}) ||
			descriptors[target.DescriptorID].Layout.Kind != releasecontract.ReleaseLayoutStruct {
			return fail("unsupported conditional or non-struct layout")
		}
		if len(op.AggregateTransfers) != len(target.Tokens) ||
			len(op.AggregateTransfers) != len(transfers) ||
			len(op.AggregateTransfers) != len(op.Inputs) {
			return fail("source/destination leaf coverage differs")
		}
		seen := map[string]bool{}
		if !aggregateClaimStateIsCanonicalV1(target, op, descriptors) {
			return fail("aggregate claim drop state has no canonical initialization")
		}
		for i, row := range op.AggregateTransfers {
			if constructed[row.TargetLeafPath] != row {
				return fail("claim changes constructor field provenance")
			}
			if i >= len(target.Tokens) || target.Tokens[i].LeafPath != row.TargetLeafPath ||
				seen[row.SourceBindingID] || !transfers[row.SourceBindingID] {
				return fail("noncanonical, duplicate or untransferred source mapping")
			}
			seen[row.SourceBindingID] = true
			source, ok := bindings[row.SourceBindingID]
			if !ok || len(source.Tokens) != 1 || source.Tokens[0].LeafPath != "" ||
				source.Tokens[0].TokenValueID != row.SourceTokenValueID ||
				source.DescriptorID != leafDescriptors[row.TargetLeafPath] ||
				!releaseOperationValueMatches(source.ValueID, op.Inputs[i]) ||
				!aggregateConstructorSourceMatchesV1(origin, row, source.ValueID,
					constructors, positions, map[string]bool{}) {
				return fail("source token, descriptor or input differs")
			}
			if source.Tokens[0].Allocation != target.Tokens[i].Allocation {
				return fail("allocation authority changed")
			}
			for _, flag := range source.DropFlags {
				if flag.Mode != releasecontract.ReleaseDropFlagAlwaysSet {
					return fail("conditional source drop state is not materialized")
				}
			}
		}
	}
	return nil
}

func aggregateConstructorSourceMatchesV1(
	origin Operation, row ReleaseAggregateTransferV1, value string,
	constructors map[string]Operation, positions map[string]int, visiting map[string]bool,
) bool {
	if row.SourceOrigin == "" {
		return row.SourceLeafPath == "" && releaseOperationValuesContain(value, origin.Inputs)
	}
	nested, known := constructors[row.SourceOrigin]
	if !known || visiting[nested.ID] || positions[nested.ID] >= positions[origin.ID] ||
		len(nested.Outputs) != 1 || !releaseOperationValuesContain(nested.Outputs[0], origin.Inputs) {
		return false
	}
	preservedField := origin.AggregateFieldReplacement != nil &&
		origin.AggregateFieldReplacement.PreviousOrigin == nested.ID &&
		row.TargetLeafPath != origin.AggregateFieldReplacement.LeafPath &&
		row.SourceLeafPath == row.TargetLeafPath
	suffix := "/" + row.SourceLeafPath
	if !preservedField && (row.SourceLeafPath == "" ||
		!strings.HasSuffix(row.TargetLeafPath, suffix) ||
		strings.TrimSuffix(row.TargetLeafPath, suffix) == "" ||
		strings.Contains(strings.TrimSuffix(row.TargetLeafPath, suffix), "/")) {
		return false
	}
	visiting[nested.ID] = true
	defer delete(visiting, nested.ID)
	for _, field := range nested.AggregateConstructor {
		if field.TargetLeafPath == row.SourceLeafPath && field.SourceBindingID == row.SourceBindingID &&
			field.SourceTokenValueID == row.SourceTokenValueID {
			return aggregateConstructorSourceMatchesV1(nested, field, value,
				constructors, positions, visiting)
		}
	}
	return false
}

func unconditionalStructAllocationLeavesV1(
	id, path string, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	leaves map[string]string, visiting map[string]bool,
) bool {
	descriptor, ok := descriptors[id]
	if !ok || visiting[id] {
		return false
	}
	for _, guard := range descriptor.Guards {
		if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
			return false
		}
	}
	if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
		if _, duplicate := leaves[path]; duplicate {
			return false
		}
		leaves[path] = id
		return true
	}
	if descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct {
		return false
	}
	visiting[id] = true
	defer delete(visiting, id)
	for _, child := range descriptor.Children {
		if child.Repeat != nil || child.TypeParamIndex != nil {
			return false
		}
		for _, guard := range child.Guards {
			if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
				return false
			}
		}
		if !unconditionalStructAllocationLeavesV1(child.DescriptorID,
			releasecontract.AppendReleasePathSegmentV1(path, child.Path),
			descriptors, leaves, visiting) {
			return false
		}
	}
	return true
}
