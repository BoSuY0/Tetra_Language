package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// A local aggregate that does not escape claims its exact original leaf births
// before scope cleanup. The semantic map names only owned local roots; nested
// candidates that belong to another root must never create another cleanup.
func (b *builder) materializeLocalAggregateCleanupV1(pos frontend.Position) {
	if b.releaseErr != nil || len(b.fn.LocalReleaseDescriptors) == 0 ||
		b.funcs[b.fn.Name].ReleaseLifecycleUnsupported != "" {
		return
	}
	positions := map[string]int{}
	for i, op := range b.ops {
		positions[op.ID] = i
	}
	var roots []string
	seen := map[string]bool{}
	for root, ref := range b.fn.LocalReleaseDescriptors {
		if b.localAggregateHasTerminalUseV1(root, ref) {
			continue
		}
		if b.localAggregateHasForwardedConstructorV1(root) {
			continue // Final verification requires an exact claim of the complete subtree.
		}
		if _, live := b.releaseBindingForValue(root); live {
			continue
		}
		candidate, ok := b.aggregateReleaseCandidates[root]
		if !ok || ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
			candidate.typeName != b.fn.Locals[root].TypeName {
			b.setReleaseError("plir: local aggregate %q lacks its semantic cleanup origin", root)
			return
		}
		for _, source := range candidate.leaves {
			if seen[source.ID] {
				b.setReleaseError("plir: local aggregates share allocation authority %q", source.ID)
				return
			}
			seen[source.ID] = true
		}
		roots = append(roots, root)
	}
	sort.Slice(roots, func(i, j int) bool {
		left := positions[b.aggregateReleaseCandidates[roots[i]].origin]
		right := positions[b.aggregateReleaseCandidates[roots[j]].origin]
		if left != right {
			return left < right
		}
		return roots[i] < roots[j]
	})
	for _, root := range roots {
		ref := b.fn.LocalReleaseDescriptors[root]
		if err := b.materializeStructReleaseCandidateV1(
			root, b.aggregateReleaseCandidates[root], ref.DescriptorID, pos,
		); err != nil {
			b.setReleaseError("plir: local aggregate cleanup: %v", err)
			return
		}
	}
}

func (b *builder) materializeLocalAggregateDropV1(input string, pos frontend.Position) {
	root, _, _ := strings.Cut(input, ".")
	if b.releaseErr != nil ||
		b.funcs[b.fn.Name].ReleaseLifecycleUnsupported != "" {
		return
	}
	ref := b.fn.LocalReleaseDescriptors[root]
	if ref == nil {
		return
	}
	if _, live := b.releaseBindingForValue(root); live {
		return
	}
	candidate, exists := b.aggregateReleaseCandidates[root]
	if !exists {
		b.setReleaseError("plir: local aggregate %q lacks its drop origin", root)
		return
	}
	if err := b.materializeStructReleaseCandidateV1(
		root, candidate, ref.DescriptorID, pos,
	); err != nil {
		b.setReleaseError("plir: local aggregate drop: %v", err)
	}
}

func (b *builder) verifyLocalAggregateCleanupBindingsV1() error {
	for root, ref := range b.fn.LocalReleaseDescriptors {
		births := b.releaseBirthByOwner[root]
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete || len(births) == 0 {
			return fmt.Errorf("plir: local aggregate %q has no materialized cleanup binding", root)
		}
		current, live := b.releaseBindingForValue(root)
		if _, pending := b.aggregateReleaseCandidates[root]; pending &&
			(live || !b.localAggregateHasForwardedClaimV1(root)) {
			return fmt.Errorf("plir: local aggregate %q pending generation lacks forwarding", root)
		}
		for index, id := range births {
			binding := b.releaseBindingByID[id]
			if binding.DescriptorID != ref.DescriptorID ||
				binding.TypeName != b.fn.Locals[root].TypeName ||
				!releaseOperationValueMatches(binding.ValueID, root) {
				return fmt.Errorf("plir: local aggregate %q has invalid generation %q", root, id)
			}
			if live && current.ID == id && index == len(births)-1 {
				continue
			}
			if !b.localAggregateBindingTerminatedV1(binding) {
				return fmt.Errorf("plir: local aggregate %q generation %q lacks cleanup", root, id)
			}
		}
	}
	return nil
}

func (b *builder) localAggregateHasTerminalUseV1(
	root string, ref *releasecontract.ReleaseDescriptorRefV1,
) bool {
	births := b.releaseBirthByOwner[root]
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete || len(births) == 0 {
		return false
	}
	if _, pending := b.aggregateReleaseCandidates[root]; pending {
		return false
	}
	if _, live := b.releaseBindingForValue(root); live {
		return false
	}
	binding, exists := b.releaseBindingByID[births[len(births)-1]]
	if !exists || binding.DescriptorID != ref.DescriptorID ||
		binding.TypeName != b.fn.Locals[root].TypeName {
		return false
	}
	return b.localAggregateBindingTerminatedV1(binding)
}

func (b *builder) localAggregateBindingTerminatedV1(binding ReleaseBindingV1) bool {
	terminals := 0
	for _, op := range b.ops {
		if op.AggregateFieldRestore != nil &&
			op.AggregateFieldRestore.PreviousBindingID == binding.ID {
			terminals++ // Dedicated continuity verification proves complete restoration.
			continue
		}
		if op.Kind != OpRelease && op.Kind != OpCall && op.Kind != OpReturn {
			continue
		}
		inputMatches := false
		for _, input := range op.Inputs {
			inputMatches = inputMatches || releaseOperationValueMatches(binding.ValueID, input)
		}
		for _, use := range op.ReleaseUses {
			terminal := op.Kind == OpRelease && use.Role == ReleaseUseDrop && len(op.Inputs) == 1 ||
				op.Kind == OpCall && use.Role == ReleaseUseConsume
			if op.Kind == OpReturn && use.Role == ReleaseUseTransfer && len(op.Inputs) == 1 {
				sig := b.funcs[b.fn.Name]
				terminal = sig.ReturnReleaseDescriptor != nil &&
					sig.ReturnReleaseDescriptor.Kind == releasecontract.DescriptorRefConcrete &&
					sig.ReturnReleaseDescriptor.DescriptorID == binding.DescriptorID &&
					sig.ReturnType == binding.TypeName && sig.ReturnOwnership != "borrow"
			}
			if terminal && inputMatches && use.LeafPath == "" && use.BindingID == binding.ID &&
				use.DescriptorID == binding.DescriptorID {
				terminals++
			}
		}
	}
	return terminals == 1
}
