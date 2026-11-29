package ir

import "fmt"

type CollectionEnumElementV7 struct {
	ValueBytes, FilledOffset, Stride uint32
	SingleCaseV12                    bool `json:",omitempty"`
	Cases                            []CollectionEnumCaseV7
	Leaves                           []CollectionEnumLeafV7
	ValuesV10                        []CollectionGuardedValueV10 `json:",omitempty"`
	TagsV10                          []CollectionGuardedTagV10   `json:",omitempty"`
}

type CollectionEnumCaseV7 struct {
	Ordinal      int32
	ValueOffsets []uint32
}

type CollectionEnumLeafV7 struct {
	Ordinal                              int32
	ValueOffset, TokenOffset, LiveOffset uint32
	GuardsV10                            []CollectionElementGuardV10 `json:",omitempty"`
}

func CloneCollectionEnumV7(value *CollectionEnumElementV7) *CollectionEnumElementV7 {
	if value == nil {
		return nil
	}
	copy := *value
	copy.Cases = append([]CollectionEnumCaseV7(nil), value.Cases...)
	for i := range copy.Cases {
		copy.Cases[i].ValueOffsets = append([]uint32(nil), value.Cases[i].ValueOffsets...)
	}
	copy.Leaves = append([]CollectionEnumLeafV7(nil), value.Leaves...)
	cloneCollectionSumGuardsV10(&copy)
	return &copy
}

func ValidateCollectionEnumInstructionV7(instr IRInstr) error {
	layout := instr.CollectionEnumV7
	if layout == nil {
		return nil
	}
	if instr.Kind != IRCollectionMakeV1 && instr.Kind != IRCollectionPutV1 &&
		instr.Kind != IRCollectionLoadV1 && instr.Kind != IRCollectionTakeV1 &&
		instr.Kind != IRDropOwned {
		return fmt.Errorf("enum collection guard on an unrelated instruction")
	}
	if instr.Kind == IRCollectionTakeV1 {
		if len(instr.CollectionTokenLocals) != len(layout.Leaves) {
			return fmt.Errorf("enum collection take token count differs from its guarded leaves")
		}
		used := map[int]bool{}
		for _, local := range instr.CollectionTokenLocals {
			if local < 0 || used[local] {
				return fmt.Errorf("enum collection take aliases guarded token storage")
			}
			used[local] = true
		}
	}
	if len(layout.Cases) == 0 {
		return validateClosureCollectionRecordV12(instr)
	}
	validCases := len(layout.Cases) >= 2 && len(layout.Cases) <= 64 ||
		layout.SingleCaseV12 && len(layout.Cases) == 1
	if instr.CollectionOptionalV4 != nil ||
		layout.ValueBytes < collectionEnumMinValueBytesV15(layout) || layout.ValueBytes%8 != 0 ||
		layout.ValueBytes/8 != uint32(instr.ArgSlots) || layout.FilledOffset != layout.ValueBytes ||
		layout.Stride != layout.ValueBytes+8+uint32(len(layout.Leaves))*16 ||
		layout.Stride > 1<<31-1 || instr.CollectionStride != layout.Stride ||
		!validCases ||
		len(instr.CollectionSlotOffsets) != instr.ArgSlots ||
		len(instr.CollectionValueOffsets) != len(layout.Leaves) ||
		len(instr.CollectionTokenOffsets) != len(layout.Leaves) ||
		len(instr.CollectionLiveOffsets) != len(layout.Leaves) {
		return fmt.Errorf("invalid guarded enum collection record")
	}
	for slot, offset := range instr.CollectionSlotOffsets {
		if offset != uint32(slot)*8 {
			return fmt.Errorf("invalid enum collection value slot")
		}
	}
	for index, variant := range layout.Cases {
		if variant.Ordinal != int32(index) {
			return fmt.Errorf("invalid enum collection case tag")
		}
		for slot, offset := range variant.ValueOffsets {
			if offset != uint32(slot+1)*8 || offset >= layout.ValueBytes {
				return fmt.Errorf("invalid enum collection active value slots")
			}
		}
	}
	used := map[[2]int64][]CollectionEnumLeafV7{}
	for i, leaf := range layout.Leaves {
		if leaf.Ordinal < 0 || int(leaf.Ordinal) >= len(layout.Cases) ||
			leaf.ValueOffset < 8 || leaf.ValueOffset%8 != 0 ||
			leaf.ValueOffset/8+1 > uint32(len(layout.Cases[leaf.Ordinal].ValueOffsets)) ||
			leaf.TokenOffset != layout.ValueBytes+8+uint32(i)*16 ||
			leaf.LiveOffset != leaf.TokenOffset+8 ||
			instr.CollectionValueOffsets[i] != leaf.ValueOffset ||
			instr.CollectionTokenOffsets[i] != leaf.TokenOffset ||
			instr.CollectionLiveOffsets[i] != leaf.LiveOffset {
			return fmt.Errorf("enum collection leaf differs from its active case")
		}
		for slot := leaf.ValueOffset; slot < leaf.ValueOffset+16; slot += 8 {
			key := [2]int64{int64(leaf.Ordinal), int64(slot)}
			for _, prior := range used[key] {
				if !CollectionGuardsExclusiveV10(CollectionLeafGuardsV10(prior),
					CollectionLeafGuardsV10(leaf)) {
					return fmt.Errorf("enum collection case aliases an owner")
				}
			}
			used[key] = append(used[key], leaf)
		}
	}
	return validateCollectionSumGuardsV10(layout)
}
