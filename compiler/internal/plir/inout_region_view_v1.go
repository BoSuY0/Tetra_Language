package plir

import (
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// Region allocations supply borrowed headers. Their island retains cleanup
// authority until after the call replaces those headers with owned results.
func inactiveRegionSliceAtV1(
	id string, values map[string]Value, ops []Operation, constructor, call int, block string,
	bindings []ReleaseBindingV1, pool ReleaseDescriptorPoolV1,
) bool {
	local, known := values[id]
	if !known || local.Kind != ValueLocal || local.Alloc != nil ||
		!inactiveViewSliceTypeV1(local.Type) || local.Provenance.Kind != ProvenanceStack ||
		constructor < 0 || constructor > call || call > len(ops) {
		return false
	}
	_, localName, _ := strings.Cut(id, ":")
	var allocation Value
	for _, value := range values {
		if value.Kind != ValueAllocIntent || !releaseOperationValueMatches(value.ID, localName) {
			continue
		}
		if allocation.ID != "" {
			return false
		}
		allocation = value
	}
	intent := allocation.Alloc
	if intent == nil || allocation.Type != local.Type ||
		allocation.Provenance.Kind != ProvenanceIsland ||
		intent.Builtin != "core.island_make_"+strings.TrimPrefix(local.Type, "[]") ||
		intent.ElementType != strings.TrimPrefix(local.Type, "[]") ||
		intent.Source != allocation.Source || allocation.Lifetime.Birth != allocation.Source {
		return false
	}
	allocationIndex := -1
	operations := map[string]Operation{}
	positions := map[string]int{}
	for index, op := range ops[:call] {
		operations[op.ID], positions[op.ID] = op, index
		if index >= constructor || !inactiveViewPathWrittenV1(id, op.Outputs) {
			continue
		}
		if allocationIndex != -1 || op.Kind != OpAllocIntent || op.Block != block ||
			len(op.Outputs) != 1 || op.Outputs[0] != allocation.ID ||
			op.Source != allocation.Source || len(op.Inputs) != 2 || len(op.ReleaseUses) != 0 {
			return false
		}
		allocationIndex = index
	}
	if allocationIndex < 0 {
		return false
	}
	owner := ops[allocationIndex].Inputs[0]
	if _, path, prefixed := strings.Cut(owner, ":"); prefixed {
		owner = path
	}
	if allocation.Provenance.Root != owner || allocation.Region != "island:"+owner {
		return false
	}
	var authority ReleaseBindingV1
	for _, binding := range bindings {
		if releaseOperationValueMatches(binding.ValueID, localName) {
			return false // A region slice cannot have independent allocation cleanup.
		}
		if releaseOperationValueMatches(binding.ValueID, owner) {
			if authority.ID != "" {
				return false
			}
			authority = binding
		}
	}
	descriptor := releaseDescriptorsInPool(pool)[authority.DescriptorID]
	if authority.ID == "" || authority.TypeName != "island" || len(authority.Tokens) != 0 ||
		descriptor.Action.Kind != releasecontract.ReleaseActionIsland ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		releasecontract.ValidateReleaseBindingV1(authority, pool) != nil {
		return false
	}
	birth, _, exact := releaseBindingBirthOperation(authority, operations)
	if !exact || birth.Kind != OpCall || birth.CallTarget != "core.island_new" ||
		birth.Block != block || positions[birth.ID] >= allocationIndex {
		return false
	}
	produces := 0
	for _, use := range birth.ReleaseUses {
		if use.BindingID != authority.ID {
			continue
		}
		if use.Role != ReleaseUseProduce || use.DescriptorID != authority.DescriptorID {
			return false
		}
		produces++
	}
	if produces != 1 {
		return false
	}
	for _, op := range ops[positions[birth.ID]+1 : call] {
		if op.Block != block || op.Kind == OpControlFlowBoundary ||
			inactiveViewPathWrittenV1(authority.ValueID, op.Outputs) ||
			op.Kind == OpCall && inactiveViewPathWrittenV1(authority.ValueID, op.Inputs) {
			return false
		}
		for _, use := range op.ReleaseUses {
			if use.BindingID == authority.ID {
				return false
			}
		}
	}
	return true
}
