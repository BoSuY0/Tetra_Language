package plir

import "strings"

func aggregateConstructorsV1(ops []Operation) (map[string]Operation, map[string]int) {
	constructors, positions := map[string]Operation{}, map[string]int{}
	for index, op := range ops {
		positions[op.ID] = index
		if len(op.AggregateConstructor) != 0 {
			constructors[op.ID] = op
		}
	}
	return constructors, positions
}

// A pending constructor can forward ownership into exactly one complete
// subtree. Every leaf keeps its original binding/token and constructor chain.
func aggregateConstructionForwardsV1(
	parent, child Operation, constructors map[string]Operation, positions map[string]int,
	bindings map[string]ReleaseBindingV1,
) bool {
	if parent.ID == child.ID || parent.Kind != OpAggregate || child.Kind != OpAggregate ||
		len(parent.Outputs) != 1 || len(child.Outputs) != 1 || len(child.AggregateConstructor) == 0 ||
		positions[child.ID] >= positions[parent.ID] {
		return false
	}
	seen := map[string]bool{}
	subtree := ""
	for _, row := range parent.AggregateConstructor {
		leaf, prefix, found := aggregateForwardedLeafV1(parent, row, child.ID, constructors,
			map[string]bool{})
		if !found {
			continue
		}
		source, exists := bindings[row.SourceBindingID]
		if !exists || prefix == "" || seen[leaf] || subtree != "" && subtree != prefix ||
			!aggregateConstructorSourceMatchesV1(parent, row, source.ValueID,
				constructors, positions, map[string]bool{}) {
			return false
		}
		seen[leaf], subtree = true, prefix
	}
	if len(seen) != len(child.AggregateConstructor) {
		return false
	}
	for _, row := range child.AggregateConstructor {
		if !seen[row.TargetLeafPath] {
			return false
		}
	}
	return true
}

func aggregateForwardedLeafV1(
	from Operation, row ReleaseAggregateTransferV1, target string,
	constructors map[string]Operation, visiting map[string]bool,
) (string, string, bool) {
	if from.ID == target {
		return row.TargetLeafPath, "", true
	}
	if visiting[from.ID] || row.SourceOrigin == "" || row.SourceLeafPath == "" {
		return "", "", false
	}
	visiting[from.ID] = true
	defer delete(visiting, from.ID)
	nested, exists := constructors[row.SourceOrigin]
	suffix := "/" + row.SourceLeafPath
	if !exists || !strings.HasSuffix(row.TargetLeafPath, suffix) {
		return "", "", false
	}
	for _, field := range nested.AggregateConstructor {
		if field.TargetLeafPath != row.SourceLeafPath || field.SourceBindingID != row.SourceBindingID ||
			field.SourceTokenValueID != row.SourceTokenValueID {
			continue
		}
		leaf, prefix, found := aggregateForwardedLeafV1(nested, field, target, constructors, visiting)
		if found {
			path := strings.TrimSuffix(row.TargetLeafPath, suffix)
			if prefix != "" {
				path += "/" + prefix
			}
			return leaf, path, true
		}
	}
	return "", "", false
}

func aggregateClaimForwardsV1(
	claim, child Operation, constructors map[string]Operation, positions map[string]int,
	bindings map[string]ReleaseBindingV1,
) bool {
	parent, exists := constructors[claim.AggregateOrigin]
	claimPosition, positioned := positions[claim.ID]
	if !exists || claim.Kind != OpAggregate || len(claim.Outputs) != 1 || len(parent.Outputs) != 1 ||
		!positioned || positions[parent.ID] >= claimPosition ||
		len(claim.AggregateTransfers) != len(parent.AggregateConstructor) ||
		!releaseOperationValueMatches(claim.Outputs[0], parent.Outputs[0]) {
		return false
	}
	produces := 0
	transfers := map[string]bool{}
	for _, use := range claim.ReleaseUses {
		binding, exists := bindings[use.BindingID]
		if !exists || use.DescriptorID != binding.DescriptorID || use.LeafPath != "" {
			return false
		}
		switch use.Role {
		case ReleaseUseProduce:
			if binding.BirthID != claim.ID+":output:0" ||
				!releaseOperationValueMatches(binding.ValueID, claim.Outputs[0]) {
				return false
			}
			produces++
		case ReleaseUseTransfer:
			if transfers[use.BindingID] {
				return false
			}
			transfers[use.BindingID] = true
		default:
			return false
		}
	}
	if produces != 1 || len(transfers) != len(claim.AggregateTransfers) {
		return false
	}
	rows := map[string]ReleaseAggregateTransferV1{}
	for _, row := range parent.AggregateConstructor {
		rows[row.TargetLeafPath] = row
	}
	for _, row := range claim.AggregateTransfers {
		if expected, exists := rows[row.TargetLeafPath]; !exists || expected != row ||
			!transfers[row.SourceBindingID] {
			return false
		}
		delete(rows, row.TargetLeafPath)
		delete(transfers, row.SourceBindingID)
	}
	return len(rows) == 0 && aggregateConstructionForwardsV1(
		parent, child, constructors, positions, bindings)
}

func (b *builder) localAggregateHasForwardedConstructorV1(root string) bool {
	candidate, pending := b.aggregateReleaseCandidates[root]
	if !pending {
		return false
	}
	constructors, positions := aggregateConstructorsV1(b.ops)
	child := constructors[candidate.origin]
	for _, parent := range constructors {
		if aggregateConstructionForwardsV1(parent, child, constructors, positions, b.releaseBindingByID) {
			return true
		}
	}
	return false
}

func (b *builder) localAggregateHasForwardedClaimV1(root string) bool {
	candidate, pending := b.aggregateReleaseCandidates[root]
	if !pending {
		return false
	}
	constructors, positions := aggregateConstructorsV1(b.ops)
	child, exists := constructors[candidate.origin]
	if !exists {
		return false
	}
	claims := 0
	for _, claim := range b.ops {
		if aggregateClaimForwardsV1(claim, child, constructors, positions, b.releaseBindingByID) {
			claims++
		}
	}
	return claims == 1
}
