package plir

import (
	"strings"

	"tetra_language/compiler/internal/releasecontract"
)

// Count the actual root markers, not temporary names. The canonical lifecycle
// verifier checks operation membership before it asks for this count.
func releaseDataflowNestedIslandRootMarkerCountV4(fn Function, root string) int {
	count := 0
	for _, op := range fn.Ops {
		if op.Note == nestedIslandActiveRootRebindNoteV2 &&
			len(op.Outputs) == 1 && op.Outputs[0] == root {
			count++
		}
	}
	return count
}

// The V3 helper remains the fixed two-site proof. For a longer direct chain,
// fold the existing binding/action identities in block order. The caller and
// the outer marker walk still check every site's full descriptor grammar;
// this fold proves the generation relation between those sites.
func releaseDataflowNestedIslandGenerationBirthV4(
	fn Function, currentOld ReleaseBindingV1, currentBirth Operation,
	block BasicBlock, markerIndex int, ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	root, oldCase, found := releaseDataflowNestedIslandOldRootV2(currentOld)
	if !found || oldCase != "held" || markerIndex < 5 ||
		currentBirth.Kind != OpAssign || currentBirth.Block != block.ID {
		return false
	}
	bindings := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == "" || bindings[binding.ID].ID != "" {
			return false
		}
		bindings[binding.ID] = binding
	}
	var markers []int
	for _, candidateBlock := range fn.Blocks {
		for index, id := range candidateBlock.Ops {
			marker := ops[id]
			if marker.Note != nestedIslandActiveRootRebindNoteV2 ||
				len(marker.Outputs) != 1 || marker.Outputs[0] != root {
				continue
			}
			if candidateBlock.ID != block.ID {
				return false
			}
			markers = append(markers, index)
		}
	}
	if len(markers) < 3 || len(markers) !=
		releaseDataflowNestedIslandRootMarkerCountV4(fn, root) {
		return false
	}
	seenAssignmentSource := map[string]bool{}
	seenProducerSource := map[string]bool{}
	seenProducer := map[string]bool{}
	seenBinding := map[string]bool{}
	previousTarget, previousMove := "", Operation{}
	firstDescriptor, firstValue, firstMarkerInput := "", "", ""
	currentFound := false
	for site, index := range markers {
		if index < 5 || index >= len(block.Ops) ||
			site != 0 && index <= markers[site-1]+5 {
			return false
		}
		producer := ops[block.Ops[index-5]]
		inner := ops[block.Ops[index-4]]
		outer := ops[block.Ops[index-3]]
		drop := ops[block.Ops[index-2]]
		move := ops[block.Ops[index-1]]
		marker := ops[block.Ops[index]]
		if producer.Kind != OpCall || producer.Note != "core.island_new" ||
			len(producer.Inputs) != 1 || len(producer.Outputs) != 1 ||
			len(producer.ReleaseUses) != 1 ||
			producer.ReleaseUses[0].Role != ReleaseUseProduce ||
			inner.Kind != OpAggregate || inner.Note != sumAggregateBirthNoteV1 ||
			len(inner.Inputs) != 1 || len(inner.Outputs) != 1 ||
			len(inner.ReleaseUses) != 0 ||
			outer.Kind != OpAggregate || outer.Note != sumAggregateBirthNoteV1 ||
			len(outer.Inputs) != 1 || len(outer.Outputs) != 1 ||
			len(outer.ReleaseUses) != 0 ||
			drop.Kind != OpRelease ||
			drop.Note != "owned overwrite drops previous value after RHS evaluation" ||
			len(drop.Inputs) != 1 || len(drop.ReleaseUses) != 1 ||
			drop.ReleaseUses[0].Role != ReleaseUseDrop ||
			move.Kind != OpAssign || move.Note != "local assignment" ||
			len(move.Inputs) != 1 || len(move.Outputs) != 1 ||
			len(move.ReleaseUses) != 2 ||
			move.ReleaseUses[0].Role != ReleaseUseTransfer ||
			move.ReleaseUses[1].Role != ReleaseUseProduce ||
			marker.Kind != OpAssign || marker.Note != nestedIslandActiveRootRebindNoteV2 ||
			len(marker.Inputs) != 1 || len(marker.Outputs) != 1 ||
			marker.Outputs[0] != root || len(marker.ReleaseUses) != 0 ||
			producer.Source == "" || marker.Source == "" ||
			marker.Source != drop.Source || marker.Source != move.Source ||
			seenAssignmentSource[marker.Source] ||
			seenProducerSource[producer.Source] || seenProducer[producer.ID] {
			return false
		}
		seenAssignmentSource[marker.Source] = true
		seenProducerSource[producer.Source] = true
		seenProducer[producer.ID] = true
		old := bindings[drop.ReleaseUses[0].BindingID]
		staged := bindings[producer.ReleaseUses[0].BindingID]
		next := bindings[move.ReleaseUses[1].BindingID]
		if old.ID == "" || staged.ID == "" || next.ID == "" ||
			old.TypeName != "island" || staged.TypeName != "island" ||
			next.TypeName != "island" ||
			old.DescriptorID == "" || old.DescriptorID != staged.DescriptorID ||
			old.DescriptorID != next.DescriptorID ||
			drop.ReleaseUses[0].DescriptorID != old.DescriptorID ||
			move.ReleaseUses[0].BindingID != staged.ID ||
			move.ReleaseUses[0].DescriptorID != old.DescriptorID ||
			move.ReleaseUses[1].DescriptorID != old.DescriptorID ||
			drop.Inputs[0] != old.ValueID ||
			move.Outputs[0] != releaseDataflowValuePathV1(old.ValueID) ||
			next.ValueID != old.ValueID ||
			staged.ValueID != producer.Outputs[0] ||
			staged.BirthID != producer.ID+":output:0" ||
			next.BirthID != move.ID+":output:0" ||
			seenBinding[staged.ID] || seenBinding[next.ID] ||
			old.ID == staged.ID || old.ID == next.ID || staged.ID == next.ID {
			return false
		}
		stagedLeaf := releaseDataflowValuePathV1(producer.Outputs[0])
		stagedRoot, suffix, exact := strings.Cut(stagedLeaf, ".value.held.0")
		if !exact || suffix != "" ||
			!strings.HasPrefix(stagedRoot, root+"$overwrite") ||
			inner.Inputs[0] != stagedLeaf ||
			inner.Outputs[0] != stagedRoot+".value" ||
			outer.Inputs[0] != inner.Outputs[0] ||
			outer.Outputs[0] != stagedRoot || move.Inputs[0] != stagedLeaf {
			return false
		}
		if site == 0 {
			initialBirthID := strings.TrimSuffix(old.BirthID, ":output:0")
			initialBirth, present := ops[initialBirthID]
			if initialBirthID == old.BirthID || !present ||
				initialBirth.Kind != OpCall || initialBirth.Note != "core.island_new" ||
				len(initialBirth.Outputs) != 1 || initialBirth.Outputs[0] != old.ValueID ||
				!releaseDataflowNestedIslandActiveRebindV2(
					fn, old, block, index, ops, descriptors) {
				return false
			}
			firstDescriptor, firstValue, firstMarkerInput =
				old.DescriptorID, old.ValueID, marker.Inputs[0]
			seenBinding[old.ID] = true
		} else if old.ID != previousTarget ||
			old.BirthID != previousMove.ID+":output:0" ||
			old.ValueID != firstValue || old.DescriptorID != firstDescriptor ||
			marker.Inputs[0] != firstMarkerInput {
			return false
		}
		oldBirthID := strings.TrimSuffix(old.BirthID, ":output:0")
		oldBirth, present := ops[oldBirthID]
		if !present || oldBirthID == old.BirthID ||
			!releaseDataflowNestedIslandOldPathV2(
				fn, old, oldBirth, block, index, ops) ||
			!releaseDataflowNestedIslandRetiresOldV2(
				fn, old.ID, block, index, ops) {
			return false
		}
		if index == markerIndex {
			currentFound = old.ID == currentOld.ID && oldBirth.ID == currentBirth.ID
		}
		seenBinding[staged.ID] = true
		seenBinding[next.ID] = true
		previousTarget, previousMove = next.ID, move
	}
	return currentFound
}
