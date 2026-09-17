package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// Cleanup keeps the partially restored root at its original lexical position.
// Staged allocations retain their original tokens; old live leaves keep theirs.
func (p *cleanupPlanBuilder) appendAggregateStageCleanupV1(
	item cleanupPlanItem, source string,
) bool {
	stages := p.builder.aggregateFieldStages[item.releaseBindingID]
	if len(stages) == 0 {
		return false
	}
	p.appendAction(item, source)
	root := p.actions[len(p.actions)-1]
	p.actions = p.actions[:len(p.actions)-1]
	for _, stage := range stages {
		root.AggregateFieldCleanup = append(root.AggregateFieldCleanup, stage)
	}
	sort.Slice(root.AggregateFieldCleanup, func(i, j int) bool {
		return root.AggregateFieldCleanup[i].LeafPath < root.AggregateFieldCleanup[j].LeafPath
	})
	actions, err := aggregateStageCleanupActionsV1(root, p.builder.ops,
		p.builder.releaseBindingByID, releaseDescriptorsInPool(p.builder.releasePool))
	if err != nil {
		p.builder.setReleaseError("plir: staged cleanup: %v", err)
		return true
	}
	for i := range actions {
		actions[i].Order = len(p.actions)
		p.actions = append(p.actions, actions[i])
	}
	return true
}

func aggregateStageCleanupActionsV1(
	root CleanupAction, ops []Operation, bindings map[string]ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) ([]CleanupAction, error) {
	old, exists := bindings[root.ReleaseBindingID]
	leaves := map[string]string{}
	if !exists || len(root.AggregateFieldCleanup) == 0 || root.LeafPath != "" ||
		root.Kind != cleanupKindOwnedValue ||
		!releaseOperationValueMatches(old.ValueID, root.OwnerPath) ||
		old.DescriptorID != root.ReleaseDescriptorID ||
		!unconditionalStructAllocationLeavesV1(old.DescriptorID, "", descriptors,
			leaves, map[string]bool{}) || len(leaves) != len(old.Tokens) {
		return nil, fmt.Errorf("incomplete staged cleanup root")
	}
	retired := map[string]bool{}
	for _, op := range ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID == old.ID && use.Role == ReleaseUseDrop && use.LeafPath != "" {
				retired[use.LeafPath] = true
			}
		}
	}
	staged := map[string]ReleaseBindingV1{}
	seen := map[string]bool{old.ID: true}
	previous := ""
	for _, row := range root.AggregateFieldCleanup {
		binding, exists := bindings[row.BindingID]
		if !exists || seen[binding.ID] || row.LeafPath <= previous ||
			!retired[row.LeafPath] || leaves[row.LeafPath] != binding.DescriptorID ||
			len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" {
			return nil, fmt.Errorf("invalid staged cleanup source coverage")
		}
		for _, flag := range binding.DropFlags {
			if flag.Mode != releasecontract.ReleaseDropFlagAlwaysSet {
				return nil, fmt.Errorf("staged cleanup source is not initialized")
			}
		}
		previous = row.LeafPath
		seen[binding.ID] = true
		staged[row.LeafPath] = binding
	}
	if len(staged) >= len(retired) {
		return nil, fmt.Errorf("staged cleanup requires a still-incomplete root")
	}
	var actions []CleanupAction
	// Descriptor children already encode reverse construction order. Token
	// ordinals encode storage and must not be used to derive cleanup order.
	var order []string
	var visit func(string, string)
	visit = func(id, path string) {
		if _, allocation := leaves[path]; allocation {
			order = append(order, path)
			return
		}
		for _, child := range descriptors[id].Children {
			visit(child.DescriptorID, releasecontract.AppendReleasePathSegmentV1(path, child.Path))
		}
	}
	visit(old.DescriptorID, "")
	for _, path := range order {
		if binding, restored := staged[path]; restored {
			_, name, _ := strings.Cut(binding.ValueID, ":")
			actions = append(actions, CleanupAction{
				Kind: cleanupKindOwnedValue, OwnerPath: name, Source: root.Source,
				ReleaseBindingID: binding.ID, ReleaseDescriptorID: binding.DescriptorID,
				GuardIDs: append([]string(nil),
					descriptorScopedReleaseGuardIDs(binding.DescriptorID, descriptors)...),
			})
		} else if !retired[path] {
			action := root
			action.LeafPath, action.AggregateFieldCleanup = path, nil
			actions = append(actions, action)
		}
	}
	actions = append(actions, root)
	return actions, nil
}
