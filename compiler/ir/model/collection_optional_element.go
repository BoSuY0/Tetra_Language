package ir

import "fmt"

// CollectionOptionalElementV4 is an unselected physical transport contract.
// A caller must separately prove conditional ownership and explicit V2
// admission. This layout alone creates no owner and authorizes no instruction.
type CollectionOptionalElementV4 struct {
	ValueBytes   uint32
	Stride       uint32
	TagOffset    uint32
	FilledOffset uint32
	PresentValue int32
	Leaves       []CollectionOptionalLeafV4
}

type CollectionOptionalLeafV4 struct {
	ValueOffset  uint32
	TokenOffset  uint32
	LiveOffset   uint32
	TagOffset    uint32
	PresentValue int32
}

// ValidateCollectionOptionalElementV4 binds every leaf to the optional's
// physical final-slot tag and canonical present value. The filled flag remains
// separate so a stored none is distinguishable from a taken or unfilled slot.
func ValidateCollectionOptionalElementV4(layout CollectionOptionalElementV4) error {
	if layout.ValueBytes < 24 || layout.ValueBytes%8 != 0 ||
		layout.Stride > 1<<31-1 || len(layout.Leaves) == 0 ||
		uint64(layout.Stride) != uint64(layout.ValueBytes)+8+uint64(len(layout.Leaves))*16 ||
		layout.TagOffset != layout.ValueBytes-8 || layout.FilledOffset != layout.ValueBytes ||
		layout.PresentValue != 1 {
		return fmt.Errorf("invalid guarded optional collection layout")
	}
	occupied := map[uint32]bool{}
	for index, leaf := range layout.Leaves {
		if leaf.TagOffset != layout.TagOffset || leaf.PresentValue != 1 ||
			leaf.ValueOffset%8 != 0 || leaf.ValueOffset > layout.TagOffset-16 ||
			leaf.TokenOffset != layout.FilledOffset+8+uint32(index)*16 ||
			leaf.LiveOffset != leaf.TokenOffset+8 {
			return fmt.Errorf("mismatched guarded optional collection leaf %d", index)
		}
		for _, offset := range []uint32{leaf.ValueOffset, leaf.ValueOffset + 8} {
			if occupied[offset] {
				return fmt.Errorf("overlapping guarded optional collection leaf %d", index)
			}
			occupied[offset] = true
		}
	}
	return nil
}

// ValidateCollectionOptionalInstructionV4 requires the ordinary collection
// offsets to describe exactly the guarded record. The backend must reject a
// guard annotation that disagrees with the operands it will actually access.
func ValidateCollectionOptionalInstructionV4(instr IRInstr) error {
	if instr.CollectionOptionalV4 == nil {
		return fmt.Errorf("missing guarded optional collection layout")
	}
	layout := *instr.CollectionOptionalV4
	if err := ValidateCollectionOptionalElementV4(layout); err != nil {
		return err
	}
	switch instr.Kind {
	case IRCollectionMakeV1, IRCollectionLoadV1, IRCollectionTakeV1,
		IRCollectionPutV1, IRDropOwned:
	default:
		return fmt.Errorf("guarded optional collection layout on unrelated instruction")
	}
	if (instr.Kind == IRCollectionMakeV1 || instr.Kind == IRDropOwned) &&
		instr.ReleaseKind != IRReleaseKindWorkerSpanHeapV2 {
		return fmt.Errorf("guarded optional collection requires memory runtime v2 release")
	}
	if instr.CollectionStride != layout.Stride ||
		instr.ArgSlots != int(layout.ValueBytes/8) ||
		len(instr.CollectionSlotOffsets) != instr.ArgSlots ||
		len(instr.CollectionValueOffsets) != len(layout.Leaves) ||
		len(instr.CollectionTokenOffsets) != len(layout.Leaves) ||
		len(instr.CollectionLiveOffsets) != len(layout.Leaves) {
		return fmt.Errorf("mismatched guarded optional collection instruction layout")
	}
	for slot, offset := range instr.CollectionSlotOffsets {
		if offset != uint32(slot)*8 {
			return fmt.Errorf("mismatched guarded optional collection value slot %d", slot)
		}
	}
	for index, leaf := range layout.Leaves {
		if instr.CollectionValueOffsets[index] != leaf.ValueOffset ||
			instr.CollectionTokenOffsets[index] != leaf.TokenOffset ||
			instr.CollectionLiveOffsets[index] != leaf.LiveOffset {
			return fmt.Errorf("mismatched guarded optional collection operand leaf %d", index)
		}
	}
	return nil
}
