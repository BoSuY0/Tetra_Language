package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// Views supply data headers without allocation cleanup authority. Only a
// verified inout boundary can replace them with a newly owned generation.
type AggregateViewFieldV1 struct {
	LeafPath   string `json:"leaf_path"`
	ValueID    string `json:"value_id"`
	InputIndex int    `json:"input_index"`
}

type InactiveInoutArgumentV1 struct {
	ParamIndex    int    `json:"param_index"`
	ValueID       string `json:"value_id"`
	DescriptorID  string `json:"descriptor_id"`
	ConstructorID string `json:"constructor_id"`
}

func inactiveViewSliceTypeV1(name string) bool {
	switch name {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	}
	return false
}

func (b *builder) inactiveInoutCandidateV1(
	candidate aggregateReleaseCandidateV1, descriptorID string,
) bool {
	leaves := releaseAllocationLeafPaths(b.releasePool, descriptorID)
	if len(candidate.views) == 0 || len(leaves) == 0 ||
		len(candidate.views)+len(candidate.leaves) != len(leaves) {
		return false
	}
	paths := make([]string, len(candidate.views))
	for index, field := range candidate.views {
		paths[index] = field.LeafPath
	}
	for path := range candidate.leaves {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	sort.Strings(leaves)
	for index := range leaves {
		if paths[index] != leaves[index] {
			return false
		}
	}
	return true
}

// This proof separates borrowed leaves from existing owned leaves. It does not
// mint a release binding for borrowed inputs. The checked callee signature
// must additionally authenticate the inout descriptor before native lowering.
func VerifyInactiveInoutInputsV1(fn Function, pool ReleaseDescriptorPoolV1) error {
	hasInactive := false
	for _, op := range fn.Ops {
		hasInactive = hasInactive || len(op.InactiveInout) != 0
	}
	if !hasInactive {
		return nil
	}
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(pool); err != nil {
		return err
	}
	values := map[string]Value{}
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		if _, duplicate := bindings[binding.ID]; duplicate {
			return fmt.Errorf("plir: duplicate inactive inout release binding")
		}
		bindings[binding.ID] = binding
	}
	for _, value := range fn.Values {
		if _, duplicate := values[value.ID]; duplicate {
			return fmt.Errorf("plir: duplicate inactive inout source value")
		}
		values[value.ID] = value
	}
	operations, positions := map[string]Operation{}, map[string]int{}
	for index, op := range fn.Ops {
		if _, duplicate := operations[op.ID]; duplicate || op.ID == "" {
			return fmt.Errorf("plir: invalid inactive inout operation identity")
		}
		operations[op.ID], positions[op.ID] = op, index
	}
	for callIndex, call := range fn.Ops {
		previous := -1
		for _, input := range call.InactiveInout {
			fail := func() error { return fmt.Errorf("plir: invalid inactive inout proof at %s", call.ID) }
			if call.Kind != OpCall || input.ParamIndex <= previous ||
				input.ParamIndex >= len(call.Inputs) ||
				!releaseOperationValueMatches(input.ValueID, call.Inputs[input.ParamIndex]) {
				return fail()
			}
			previous = input.ParamIndex
			origin, known := operations[input.ConstructorID]
			if !known || origin.Kind != OpAggregate || len(origin.Outputs) != 1 ||
				positions[origin.ID] >= callIndex || origin.Block != call.Block ||
				!releaseOperationValueMatches(input.ValueID, origin.Outputs[0]) ||
				len(origin.AggregateTransfers)+len(origin.ReleaseUses) != 0 {
				return fail()
			}
			leaves := releaseAllocationLeafPaths(pool, input.DescriptorID)
			if len(leaves) == 0 || len(origin.AggregateViews) == 0 ||
				len(origin.AggregateViews)+len(origin.AggregateConstructor) != len(leaves) ||
				len(origin.Inputs) != len(leaves) {
				return fail()
			}
			fields, indexes := map[string]bool{}, map[int]bool{}
			for _, field := range origin.AggregateViews {
				borrowed := inactiveBorrowedSliceAtV1(field.ValueID, values, fn.Ops, positions[origin.ID],
					origin.Block, fn.ReleaseBindings, map[string]bool{}) ||
					inactiveRegionSliceAtV1(field.ValueID, values, fn.Ops, positions[origin.ID],
						callIndex, origin.Block, fn.ReleaseBindings, pool)
				if !borrowed ||
					field.InputIndex < 0 || field.InputIndex >= len(origin.Inputs) ||
					fields[field.LeafPath] || indexes[field.InputIndex] ||
					!releaseOperationValueMatches(field.ValueID, origin.Inputs[field.InputIndex]) {
					return fail()
				}
				fields[field.LeafPath], indexes[field.InputIndex] = true, true
			}
			if err := verifyInactiveOwnedFieldsV1(fn, pool, input, origin, call,
				bindings, operations, positions, fields, indexes); err != nil {
				return err
			}
			for _, leaf := range leaves {
				if !fields[leaf] {
					return fail()
				}
			}
			for _, op := range fn.Ops[positions[origin.ID]+1 : callIndex] {
				if op.Block != call.Block || inactiveViewPathWrittenV1(input.ValueID, op.Outputs) ||
					op.Kind == OpCall && inactiveViewPathWrittenV1(input.ValueID, op.Inputs) {
					return fail()
				}
			}
			produced := 0
			for _, use := range call.ReleaseUses {
				for _, binding := range fn.ReleaseBindings {
					if binding.ID != use.BindingID ||
						!releaseOperationValueMatches(binding.ValueID, input.ValueID) {
						continue
					}
					birth, _, exact := releaseBindingBirthOperation(binding, operations)
					if use.Role != ReleaseUseProduce || use.DescriptorID != input.DescriptorID ||
						binding.DescriptorID != input.DescriptorID || !exact || birth.ID != call.ID {
						return fail()
					}
					produced++
				}
			}
			if produced != 1 {
				return fail()
			}
		}
	}
	return nil
}

// Immutable aliases copy borrowed headers. Their proof is the exact chain of
// earlier same-block assignments back to an immutable parameter, not the local
// slice type or its stack provenance alone. Mutable/rebound locals need SSA.
func inactiveBorrowedSliceAtV1(
	id string, values map[string]Value, ops []Operation, before int, block string,
	bindings []ReleaseBindingV1, visiting map[string]bool,
) bool {
	value, known := values[id]
	if !known || visiting[id] || value.Alloc != nil || !inactiveViewSliceTypeV1(value.Type) ||
		before < 0 || before > len(ops) {
		return false
	}
	for _, binding := range bindings {
		if releaseOperationValueMatches(binding.ValueID, id) {
			return false
		}
	}
	assignment := -1
	for index, op := range ops[:before] {
		if !inactiveViewPathWrittenV1(id, op.Outputs) {
			continue
		}
		if assignment >= 0 {
			return false
		}
		assignment = index
	}
	if value.Kind == ValueParam {
		return assignment < 0 && value.Borrow == BorrowImm &&
			value.Provenance.Kind == ProvenanceParam && value.Lifetime.Birth == "entry"
	}
	if value.Kind != ValueLocal || value.Mutable || value.Borrow != BorrowNone ||
		value.Provenance.Kind != ProvenanceStack || assignment < 0 {
		return false
	}
	origin := ops[assignment]
	if origin.Kind != OpAssign || origin.Block != block || len(origin.Inputs) != 1 ||
		len(origin.Outputs) != 1 || len(origin.ReleaseUses) != 0 ||
		!releaseOperationValueMatches(id, origin.Outputs[0]) {
		return false
	}
	var sourceID string
	for _, source := range values {
		if !releaseOperationValueMatches(source.ID, origin.Inputs[0]) {
			continue
		}
		if sourceID != "" || source.Type != value.Type {
			return false
		}
		sourceID = source.ID
	}
	visiting[id] = true
	defer delete(visiting, id)
	return inactiveBorrowedSliceAtV1(sourceID, values, ops, assignment, block, bindings, visiting)
}

func verifyInactiveOwnedFieldsV1(
	fn Function, pool ReleaseDescriptorPoolV1, input InactiveInoutArgumentV1,
	origin, call Operation, bindings map[string]ReleaseBindingV1,
	operations map[string]Operation, positions map[string]int, fields map[string]bool,
	indexes map[int]bool,
) error {
	leaves := map[string]string{}
	if !unconditionalStructAllocationLeavesV1(input.DescriptorID, "",
		releaseDescriptorsInPool(pool), leaves, map[string]bool{}) {
		return fmt.Errorf("plir: inactive inout requires unconditional allocation leaves")
	}
	seen := map[string]bool{}
	for _, row := range origin.AggregateConstructor {
		fail := func() error { return fmt.Errorf("plir: invalid mixed inout leaf at %s", call.ID) }
		source, known := bindings[row.SourceBindingID]
		if !known || seen[source.ID] || fields[row.TargetLeafPath] ||
			row.SourceOrigin != "" || row.SourceLeafPath != "" ||
			source.DescriptorID != leaves[row.TargetLeafPath] || len(source.Tokens) != 1 ||
			source.Tokens[0].LeafPath != "" || source.Tokens[0].TokenValueID != row.SourceTokenValueID {
			return fail()
		}
		for _, flag := range source.DropFlags {
			if flag.Mode != releasecontract.ReleaseDropFlagAlwaysSet {
				return fail()
			}
		}
		index := -1
		for i, value := range origin.Inputs {
			if releaseOperationValueMatches(source.ValueID, value) {
				if index != -1 || indexes[i] {
					return fail()
				}
				index = i
			}
		}
		if index < 0 || !releaseOperationValuesContain(source.ValueID, call.Inputs) {
			return fail()
		}
		consumes := 0
		for _, use := range call.ReleaseUses {
			if use.BindingID == source.ID {
				if use.Role != ReleaseUseConsume || use.DescriptorID != source.DescriptorID {
					return fail()
				}
				consumes++
			}
		}
		birth, _, exact := releaseBindingBirthOperation(source, operations)
		if consumes != 1 || !exact || positions[birth.ID] >= positions[origin.ID] {
			return fail()
		}
		for _, op := range fn.Ops[positions[birth.ID]+1 : positions[call.ID]] {
			for _, use := range op.ReleaseUses {
				if use.BindingID == source.ID {
					return fail()
				}
			}
		}
		fields[row.TargetLeafPath], indexes[index], seen[source.ID] = true, true, true
	}
	return nil
}

func inactiveViewPathWrittenV1(root string, paths []string) bool {
	_, root, _ = strings.Cut(root, ":")
	for _, path := range paths {
		if _, value, prefixed := strings.Cut(path, ":"); prefixed {
			path = value
		}
		if path == root || strings.HasPrefix(path, root+".") {
			return true
		}
	}
	return false
}
