package plir

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

func VerifyAggregateFieldRestoresV1(fn Function, pool ReleaseDescriptorPoolV1) error {
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	return verifyAggregateFieldRestoresV1(fn, bindings, releaseDescriptorsInPool(pool))
}

func verifyAggregateFieldRestoresV1(
	fn Function, bindings map[string]ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if err := verifyAggregateFieldStagesV1(fn, bindings, descriptors); err != nil {
		return err
	}
	for index, op := range fn.Ops {
		restore := op.AggregateFieldRestore
		if restore == nil {
			continue
		}
		fail := func(reason string) error {
			return fmt.Errorf("plir: field restoration %s: %s", op.ID, reason)
		}
		old, oldOK := bindings[restore.PreviousBindingID]
		next, nextOK := bindings[restore.ReplacementBindingID]
		if !releaseLifecycleIsStraightLine(fn) || op.Kind != OpAggregate ||
			len(op.Inputs) != 2+len(restore.Stages) || len(op.Outputs) != 1 ||
			len(op.ReleaseUses) != 3+len(restore.Stages) || op.AggregateFieldStage != nil ||
			op.AggregateStageDrop != nil ||
			len(op.AggregateTransfers) != 0 || len(op.AggregateConstructor) != 0 ||
			op.AggregateOrigin != "" || op.AggregateOverwriteOrigin != "" ||
			op.AggregateFieldReplacement != nil || !oldOK || !nextOK || old.ID == next.ID ||
			!strings.HasPrefix(old.ValueID, "local:") ||
			!releaseOperationValueMatches(old.ValueID, op.Inputs[0]) ||
			!releaseOperationValueMatches(next.ValueID, op.Inputs[1]) ||
			!releaseOperationValueMatches(old.ValueID, op.Outputs[0]) ||
			len(next.Tokens) != 1 || next.Tokens[0].LeafPath != "" {
			return fail("incomplete exact old/new binding operation")
		}
		replacements := map[string]ReleaseBindingV1{restore.LeafPath: next}
		inputBindings := map[string]bool{old.ID: true, next.ID: true}
		for ordinal, stage := range restore.Stages {
			binding, exists := bindings[stage.BindingID]
			if !exists || inputBindings[binding.ID] || replacements[stage.LeafPath].ID != "" ||
				len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" ||
				!releaseOperationValueMatches(binding.ValueID, op.Inputs[ordinal+2]) {
				return fail("staged allocation coverage is stale, repeated, or inconsistent")
			}
			inputBindings[binding.ID] = true
			replacements[stage.LeafPath] = binding
		}
		var target ReleaseBindingV1
		seen := map[string]bool{}
		for _, use := range op.ReleaseUses {
			binding, exists := bindings[use.BindingID]
			if !exists || seen[use.BindingID] || use.DescriptorID != binding.DescriptorID ||
				use.LeafPath != "" {
				return fail("duplicate or inconsistent lifecycle use")
			}
			seen[use.BindingID] = true
			switch use.Role {
			case ReleaseUseTransfer:
				if !inputBindings[binding.ID] {
					return fail("transfer does not name a restoration input")
				}
			case ReleaseUseProduce:
				if target.ID != "" || inputBindings[binding.ID] {
					return fail("restoration does not create a distinct generation")
				}
				target = binding
			default:
				return fail("unsupported restoration lifecycle role")
			}
		}
		if target.ID == "" || !seen[old.ID] || !seen[next.ID] ||
			target.BirthID != op.ID+":output:0" || target.ValueID != old.ValueID ||
			target.DescriptorID != old.DescriptorID || target.TypeName != old.TypeName ||
			len(target.Tokens) != len(old.Tokens) {
			return fail("new generation changes the root descriptor or physical leaf coverage")
		}
		leaves := map[string]string{}
		if descriptors[old.DescriptorID].Layout.Kind != releasecontract.ReleaseLayoutStruct ||
			!unconditionalStructAllocationLeavesV1(old.DescriptorID, "", descriptors,
				leaves, map[string]bool{}) || len(leaves) != len(old.Tokens) {
			return fail("replacement does not match a concrete allocation leaf")
		}
		newAllocations := map[string]bool{}
		newTokens := map[string]bool{}
		for path, binding := range replacements {
			allocation := binding.Tokens[0].Allocation
			tokenID := binding.Tokens[0].TokenValueID
			if leaves[path] != binding.DescriptorID || !seen[binding.ID] ||
				tokenID == "" || newTokens[tokenID] {
				return fail("replacement descriptor, unique allocation or transfer differs")
			}
			// Inherited refs carry no allocation identity. Their authority comes
			// from distinct live bindings and exact token transfers, not ref equality.
			if allocation.Kind == releasecontract.ReleaseAllocationIntent {
				if newAllocations[allocation.AllocationValueID] {
					return fail("replacement allocations alias")
				}
				newAllocations[allocation.AllocationValueID] = true
			}
			newTokens[tokenID] = true
			for _, flag := range binding.DropFlags {
				if flag.Mode != releasecontract.ReleaseDropFlagAlwaysSet {
					return fail("replacement allocation is not definitely initialized")
				}
			}
		}
		retired := map[string]bool{}
		for _, prior := range fn.Ops[:index] {
			for _, use := range prior.ReleaseUses {
				if use.BindingID != old.ID || use.Role == ReleaseUseProduce {
					continue
				}
				if prior.Kind != OpRelease || use.Role != ReleaseUseDrop ||
					use.LeafPath == "" || retired[use.LeafPath] {
					return fail("old generation has a non-leaf or repeated terminal")
				}
				retired[use.LeafPath] = true
			}
		}
		if len(retired) != len(replacements) {
			return fail("restoration does not replace every retired leaf")
		}
		for path := range replacements {
			if !retired[path] {
				return fail("restoration replaces a live leaf without retirement")
			}
		}
		for ordinal, previous := range old.Tokens {
			actual := target.Tokens[ordinal]
			expected := previous.Allocation
			if replacement, exists := replacements[previous.LeafPath]; exists {
				expected = replacement.Tokens[0].Allocation
			}
			if (previous.Allocation.Kind == releasecontract.ReleaseAllocationIntent &&
				newAllocations[previous.Allocation.AllocationValueID]) ||
				actual.LeafPath != previous.LeafPath || actual.TokenOrdinal != previous.TokenOrdinal ||
				actual.Allocation != expected || actual.TokenValueID == previous.TokenValueID ||
				newTokens[actual.TokenValueID] {
				return fail("old token revived, sibling authority changed, or replacement aliased")
			}
		}
		pool := releasecontract.ReleaseDescriptorPoolV1{}
		for _, descriptor := range descriptors {
			pool.Descriptors = append(pool.Descriptors, descriptor)
		}
		if !reflect.DeepEqual(target.DropFlags,
			releaseIncomingDropFlags(pool, target.DescriptorID, "aggregate-state:"+op.ID)) {
			return fail("restored state does not belong to the new generation")
		}
	}
	return nil
}
