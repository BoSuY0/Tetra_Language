package ir

import (
	"fmt"
)

func closureCollectionGuardChainsEqualV12(
	left []CollectionElementGuardV10,
	right []CollectionElementGuardV10,
) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func validateClosureCollectionRecordV12(instr IRInstr) error {
	layout := instr.CollectionEnumV7
	if layout == nil || len(layout.Cases) != 0 || layout.SingleCaseV12 ||
		instr.CollectionOptionalV4 != nil || len(layout.ValuesV10) == 0 ||
		len(layout.TagsV10) == 0 ||
		layout.ValueBytes < collectionEnumMinValueBytesV15(layout) || layout.ValueBytes%8 != 0 ||
		layout.ValueBytes/8 != uint32(instr.ArgSlots) ||
		layout.FilledOffset != layout.ValueBytes ||
		layout.Stride != layout.ValueBytes+8+uint32(len(layout.Leaves))*16 ||
		layout.Stride > 1<<31-1 || instr.CollectionStride != layout.Stride ||
		len(instr.CollectionSlotOffsets) != instr.ArgSlots ||
		len(instr.CollectionValueOffsets) != len(layout.Leaves) ||
		len(instr.CollectionTokenOffsets) != len(layout.Leaves) ||
		len(instr.CollectionLiveOffsets) != len(layout.Leaves) {
		return fmt.Errorf("invalid guarded closure collection record")
	}
	for slot, offset := range instr.CollectionSlotOffsets {
		if offset != uint32(slot)*8 {
			return fmt.Errorf("invalid closure collection value slot")
		}
	}
	tagFor := func(guard CollectionElementGuardV10, prior []CollectionElementGuardV10) bool {
		for _, tag := range layout.TagsV10 {
			if tag.Offset == guard.Offset && tag.Kind == guard.Kind &&
				uint32(guard.Expected) < tag.CaseCount &&
				(guard.Kind != CollectionOptionalTagV10 || guard.Expected == 1) &&
				closureCollectionGuardChainsEqualV12(tag.Guards, prior) {
				return true
			}
		}
		return false
	}
	chain := func(guards []CollectionElementGuardV10) bool {
		if len(guards) == 0 || len(guards) > 8 {
			return false
		}
		for index, guard := range guards {
			if guard.Offset%8 != 0 || guard.Offset >= layout.ValueBytes || guard.Expected < 0 ||
				!tagFor(guard, guards[:index]) {
				return false
			}
		}
		return true
	}
	seenTags := map[[2]uint32]bool{}
	for _, tag := range layout.TagsV10 {
		kind := uint32(1)
		if tag.Kind == CollectionOptionalTagV10 {
			kind = 2
		}
		key := [2]uint32{tag.Offset, kind}
		if seenTags[key] || tag.Offset%8 != 0 || tag.Offset >= layout.ValueBytes ||
			len(tag.Guards) > 8 || len(tag.Guards) != 0 && !chain(tag.Guards) ||
			!(tag.Kind == CollectionEnumTagV10 && tag.CaseCount >= 1 && tag.CaseCount <= 64 ||
				tag.Kind == CollectionOptionalTagV10 && tag.CaseCount == 2) {
			return fmt.Errorf("closure collection tag lacks an exact ordered guard")
		}
		seenTags[key] = true
	}
	values := map[uint32][][]CollectionElementGuardV10{}
	for _, value := range layout.ValuesV10 {
		if value.Offset%8 != 0 || value.Offset >= layout.ValueBytes ||
			len(value.Guards) != 0 && !chain(value.Guards) {
			return fmt.Errorf("closure collection value lacks an exact active path")
		}
		for _, prior := range values[value.Offset] {
			if len(prior) == 0 || len(value.Guards) == 0 ||
				!CollectionGuardsExclusiveV10(prior, value.Guards) {
				return fmt.Errorf("closure collection value paths overlap")
			}
		}
		values[value.Offset] = append(values[value.Offset], value.Guards)
	}
	for slot := uint32(0); slot < layout.ValueBytes; slot += 8 {
		if len(values[slot]) == 0 {
			return fmt.Errorf("closure collection omits a value slot")
		}
	}
	owners := map[uint32][]CollectionEnumLeafV7{}
	for i, leaf := range layout.Leaves {
		guards := leaf.GuardsV10
		if len(guards) == 0 || !chain(guards) || leaf.ValueOffset%8 != 0 ||
			leaf.ValueOffset+16 > layout.ValueBytes ||
			leaf.TokenOffset != layout.ValueBytes+8+uint32(i)*16 ||
			leaf.LiveOffset != leaf.TokenOffset+8 ||
			instr.CollectionValueOffsets[i] != leaf.ValueOffset ||
			instr.CollectionTokenOffsets[i] != leaf.TokenOffset ||
			instr.CollectionLiveOffsets[i] != leaf.LiveOffset {
			return fmt.Errorf("closure collection leaf differs from its guarded owner")
		}
		for slot := leaf.ValueOffset; slot < leaf.ValueOffset+16; slot += 8 {
			for _, prior := range owners[slot] {
				if !CollectionGuardsExclusiveV10(prior.GuardsV10, guards) {
					return fmt.Errorf("closure collection leaves alias an owner")
				}
			}
			owners[slot] = append(owners[slot], leaf)
		}
	}
	return nil
}
