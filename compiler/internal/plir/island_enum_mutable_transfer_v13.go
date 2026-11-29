package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) directIslandEnumActiveRebindInputV13(
	typeName string,
	expr frontend.Expr,
) string {
	if b == nil || !semantics.DirectIslandEnumShapeV13(typeName, b.types) ||
		!semantics.DirectIslandEnumBirthV13(expr, typeName, b.types) {
		return ""
	}
	held := b.types[typeName].CaseMap["held"]
	return fmt.Sprintf("active_sum:enum:%s.held:%d", typeName, held.Ordinal)
}

func releaseDataflowDirectIslandEnumActiveRebindV13(
	fn Function,
	old ReleaseBindingV1,
	block BasicBlock,
	index int,
	ops map[string]Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	root, found := directIslandEnumOldRootV13(old)
	if !found || index < 4 || descriptors == nil ||
		releaseDataflowNestedIslandRootMarkerCountV4(fn, root) != 1 {
		return false
	}
	producer := ops[block.Ops[index-4]]
	aggregate := ops[block.Ops[index-3]]
	drop := ops[block.Ops[index-2]]
	move := ops[block.Ops[index-1]]
	marker := ops[block.Ops[index]]
	if marker.Kind != OpAssign || marker.Note != nestedIslandActiveRootRebindNoteV2 ||
		len(marker.Inputs) != 1 || len(marker.Outputs) != 1 ||
		marker.Outputs[0] != root || len(marker.ReleaseUses) != 0 ||
		marker.Source == "" || marker.Source != drop.Source ||
		marker.Source != move.Source || producer.Source == "" ||
		producer.Source == marker.Source || producer.Kind != OpCall ||
		producer.Note != "core.island_new" || len(producer.Inputs) != 1 ||
		!positiveIslandSizeInputV13(producer.Inputs[0]) ||
		len(producer.Outputs) != 1 || len(producer.ReleaseUses) != 1 ||
		producer.ReleaseUses[0].Role != ReleaseUseProduce ||
		aggregate.Kind != OpAggregate || aggregate.Note != sumAggregateBirthNoteV1 ||
		len(aggregate.Inputs) != 1 || len(aggregate.Outputs) != 1 ||
		len(aggregate.ReleaseUses) != 0 || drop.Kind != OpRelease ||
		drop.Note != "owned overwrite drops previous value after RHS evaluation" ||
		len(drop.Inputs) != 1 || drop.Inputs[0] != old.ValueID ||
		len(drop.Outputs) != 0 || len(drop.ReleaseUses) != 1 ||
		drop.ReleaseUses[0].Role != ReleaseUseDrop ||
		drop.ReleaseUses[0].BindingID != old.ID ||
		drop.ReleaseUses[0].DescriptorID != old.DescriptorID ||
		move.Kind != OpAssign || move.Note != "local assignment" ||
		len(move.Inputs) != 1 || len(move.Outputs) != 1 ||
		move.Outputs[0] != releaseDataflowValuePathV1(old.ValueID) ||
		len(move.ReleaseUses) != 2 ||
		move.ReleaseUses[0].Role != ReleaseUseTransfer ||
		move.ReleaseUses[1].Role != ReleaseUseProduce {
		return false
	}
	stagedLeaf := releaseDataflowValuePathV1(producer.Outputs[0])
	stagedRoot, suffix, exact := strings.Cut(stagedLeaf, ".held.0")
	if !exact || suffix != "" ||
		!strings.HasPrefix(stagedRoot, root+"$overwrite") ||
		aggregate.Inputs[0] != stagedLeaf || aggregate.Outputs[0] != stagedRoot ||
		move.Inputs[0] != stagedLeaf {
		return false
	}
	var staged, next ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == producer.ReleaseUses[0].BindingID {
			staged = binding
		}
		if binding.ID == move.ReleaseUses[1].BindingID {
			next = binding
		}
	}
	if staged.ID == "" || next.ID == "" || old.ID == staged.ID ||
		old.ID == next.ID || staged.ID == next.ID ||
		staged.ValueID != producer.Outputs[0] ||
		staged.BirthID != producer.ID+":output:0" ||
		staged.TypeName != "island" || staged.DescriptorID != old.DescriptorID ||
		move.ReleaseUses[0].BindingID != staged.ID ||
		move.ReleaseUses[0].DescriptorID != old.DescriptorID ||
		next.ValueID != old.ValueID || next.BirthID != move.ID+":output:0" ||
		next.TypeName != "island" || next.DescriptorID != old.DescriptorID ||
		move.ReleaseUses[1].DescriptorID != old.DescriptorID {
		return false
	}
	rootType := ""
	for _, value := range fn.Values {
		if value.ID != valueID(ValueLocal, root) || value.Kind != ValueLocal {
			continue
		}
		if rootType != "" || !value.Mutable {
			return false
		}
		rootType = value.Type
	}
	if rootType == "" || !directIslandEnumDescriptorV13(
		rootType, old.DescriptorID, marker.Inputs[0], descriptors,
	) {
		return false
	}
	oldBirth := Operation{}
	oldBirthIndex := -1
	oldBirthCount := 0
	for candidateIndex, id := range block.Ops {
		candidate := ops[id]
		for _, use := range candidate.ReleaseUses {
			if use.BindingID == old.ID && use.Role == ReleaseUseProduce {
				oldBirth = candidate
				oldBirthIndex = candidateIndex
				oldBirthCount++
			}
		}
	}
	if oldBirthCount != 1 || oldBirthIndex < 0 || oldBirthIndex >= index-4 ||
		oldBirth.Kind != OpCall || oldBirth.Note != "core.island_new" ||
		len(oldBirth.Inputs) != 1 || !positiveIslandSizeInputV13(oldBirth.Inputs[0]) ||
		len(oldBirth.Outputs) != 1 || oldBirth.Outputs[0] != old.ValueID ||
		old.BirthID != oldBirth.ID+":output:0" ||
		!Dominates(fn, oldBirth.Block, block.ID) {
		return false
	}
	return directIslandEnumOldPathV13(
		fn, old, oldBirth, oldBirthIndex, block, index, ops,
	) && releaseDataflowNestedIslandRetiresOldV2(fn, old.ID, block, index, ops)
}

func directIslandEnumOldPathV13(
	fn Function,
	old ReleaseBindingV1,
	birth Operation,
	birthIndex int,
	block BasicBlock,
	markerIndex int,
	ops map[string]Operation,
) bool {
	if birth.Block != block.ID || birthIndex < 0 || markerIndex < 4 ||
		birthIndex+2 != markerIndex-4 {
		return false
	}
	root, found := directIslandEnumOldRootV13(old)
	if !found {
		return false
	}
	aggregate := ops[block.Ops[birthIndex+1]]
	if aggregate.Kind != OpAggregate || aggregate.Note != sumAggregateBirthNoteV1 ||
		len(aggregate.Inputs) != 1 || aggregate.Inputs[0] != root+".held.0" ||
		len(aggregate.Outputs) != 1 || aggregate.Outputs[0] != root ||
		len(aggregate.ReleaseUses) != 0 {
		return false
	}
	for candidateIndex, id := range block.Ops {
		candidate := ops[id]
		for _, use := range candidate.ReleaseUses {
			if use.BindingID != old.ID {
				continue
			}
			if candidateIndex == birthIndex && use.Role == ReleaseUseProduce ||
				candidateIndex == markerIndex-2 && use.Role == ReleaseUseDrop {
				continue
			}
			return false
		}
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == old.ID {
			return false
		}
	}
	return true
}

func directIslandEnumOldRootV13(
	binding ReleaseBindingV1,
) (string, bool) {
	if binding.TypeName != "island" ||
		!strings.HasPrefix(binding.ValueID, "local:") {
		return "", false
	}
	path := releaseDataflowValuePathV1(binding.ValueID)
	root, suffix, found := strings.Cut(path, ".held.0")
	return root, found && suffix == "" && root != "" &&
		!strings.Contains(root, ".") && !strings.Contains(root, "$overwrite")
}

func positiveIslandSizeInputV13(input string) bool {
	value, err := strconv.ParseInt(input, 10, 32)
	return err == nil && value > 0
}

func directIslandEnumDescriptorV13(
	typeName string,
	leafDescriptor string,
	markerInput string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	shape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutEnum, typeName, 2,
	)
	matches := 0
	for _, descriptor := range descriptors {
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			descriptor.Layout.ShapeID != shape || descriptor.Layout.Arity != 2 ||
			descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
			len(descriptor.Children) != 1 {
			continue
		}
		child := descriptor.Children[0]
		if child.Path != "held.0" || child.DescriptorID != leafDescriptor ||
			len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			child.Guards[0].ValuePath != "tag" ||
			child.Guards[0].ExpectedOrdinal == nil ||
			markerInput != fmt.Sprintf(
				"active_sum:enum:%s.held:%d",
				typeName,
				*child.Guards[0].ExpectedOrdinal,
			) {
			continue
		}
		matches++
	}
	return matches == 1
}
