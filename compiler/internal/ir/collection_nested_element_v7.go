package ir

import "fmt"

// The child map is indexed by the parent record's physical owner leaves.
// Each non-nil entry is a finite, checked record walk inside that owner.
type CollectionNestedElementV7 struct {
	Children []*CollectionNestedRecordV7
}

type CollectionNestedRecordV7 struct {
	Stride, ValueBytes         uint32
	SlotOffsets                []uint32
	ValueOffsets, TokenOffsets []uint32
	LiveOffsets                []uint32
	OptionalV4                 *CollectionOptionalElementV4
	EnumV7                     *CollectionEnumElementV7 `json:",omitempty"`
	NestedV7                   *CollectionNestedElementV7
	FrameLocal                 int
}

func CloneCollectionNestedV7(tree *CollectionNestedElementV7) *CollectionNestedElementV7 {
	if tree == nil {
		return nil
	}
	copy := &CollectionNestedElementV7{Children: make([]*CollectionNestedRecordV7, len(tree.Children))}
	for i, record := range tree.Children {
		if record == nil {
			continue
		}
		next := *record
		next.SlotOffsets = append([]uint32(nil), record.SlotOffsets...)
		next.ValueOffsets = append([]uint32(nil), record.ValueOffsets...)
		next.TokenOffsets = append([]uint32(nil), record.TokenOffsets...)
		next.LiveOffsets = append([]uint32(nil), record.LiveOffsets...)
		next.NestedV7 = CloneCollectionNestedV7(record.NestedV7)
		next.EnumV7 = CloneCollectionEnumV7(record.EnumV7)
		if record.OptionalV4 != nil {
			guard := *record.OptionalV4
			guard.Leaves = append([]CollectionOptionalLeafV4(nil), guard.Leaves...)
			next.OptionalV4 = &guard
		}
		copy.Children[i] = &next
	}
	return copy
}

func ValidateCollectionNestedInstructionV7(instr IRInstr, locals int) error {
	if instr.CollectionNestedV7 == nil {
		return nil
	}
	switch instr.Kind {
	case IRCollectionMakeV1, IRCollectionLoadV1, IRCollectionTakeV1,
		IRCollectionPutV1, IRDropOwned:
	default:
		return fmt.Errorf("nested collection metadata on an unrelated instruction")
	}
	needsFrame := instr.Kind == IRDropOwned || instr.Kind == IRCollectionPutV1
	used := map[int]bool{}
	if needsFrame {
		reserved := []int{instr.CollectionAddressLocal}
		if instr.Kind == IRDropOwned {
			reserved = append(reserved, instr.CollectionBaseLocal,
				instr.CollectionLengthLocal, instr.CollectionIndexLocal)
		}
		reserved = append(reserved, instr.CollectionValueLocals...)
		reserved = append(reserved, instr.CollectionTokenLocals...)
		for _, local := range reserved {
			if local < 0 || local >= locals || used[local] {
				return fmt.Errorf("nested collection root has overlapping walk or transport locals")
			}
			used[local] = true
		}
	}
	active := map[*CollectionNestedElementV7]bool{}
	var walk func(*CollectionNestedElementV7, []uint32, int) error
	walk = func(tree *CollectionNestedElementV7, leaves []uint32, depth int) error {
		if tree == nil {
			return nil
		}
		if active[tree] || depth > 8 || len(tree.Children) != len(leaves) {
			return fmt.Errorf("invalid recursive collection child mapping or nesting")
		}
		active[tree] = true
		defer delete(active, tree)
		found := false
		for _, child := range tree.Children {
			if child == nil {
				continue
			}
			found = true
			if child.Stride < child.ValueBytes || child.Stride > 1<<31-1 ||
				child.ValueBytes < 16 || child.ValueBytes%8 != 0 || child.Stride%8 != 0 ||
				len(child.SlotOffsets) != int(child.ValueBytes/8) ||
				len(child.ValueOffsets) == 0 || len(child.TokenOffsets) != len(child.ValueOffsets) ||
				len(child.LiveOffsets) != len(child.ValueOffsets) {
				return fmt.Errorf("invalid nested collection child record")
			}
			for i, offset := range child.SlotOffsets {
				if offset != uint32(i)*8 {
					return fmt.Errorf("invalid nested collection value slots")
				}
			}
			for i, offset := range child.ValueOffsets {
				if offset%8 != 0 || offset > child.ValueBytes-16 ||
					child.TokenOffsets[i] != child.ValueBytes+uint32(i)*16 ||
					child.LiveOffsets[i] != child.TokenOffsets[i]+8 ||
					child.LiveOffsets[i] > child.Stride-8 {
					if child.OptionalV4 == nil && child.EnumV7 == nil {
						return fmt.Errorf("invalid nested collection owner offsets")
					}
				}
			}
			if child.OptionalV4 != nil {
				physical := IRInstr{Kind: IRCollectionLoadV1, ArgSlots: len(child.SlotOffsets),
					CollectionStride: child.Stride, CollectionSlotOffsets: child.SlotOffsets,
					CollectionValueOffsets: child.ValueOffsets, CollectionTokenOffsets: child.TokenOffsets,
					CollectionLiveOffsets: child.LiveOffsets, CollectionOptionalV4: child.OptionalV4}
				if err := ValidateCollectionOptionalInstructionV4(physical); err != nil {
					return err
				}
			} else if child.EnumV7 != nil {
				physical := IRInstr{Kind: IRCollectionLoadV1, ArgSlots: len(child.SlotOffsets),
					CollectionStride: child.Stride, CollectionSlotOffsets: child.SlotOffsets,
					CollectionValueOffsets: child.ValueOffsets, CollectionTokenOffsets: child.TokenOffsets,
					CollectionLiveOffsets: child.LiveOffsets, CollectionEnumV7: child.EnumV7}
				if err := ValidateCollectionEnumInstructionV7(physical); err != nil {
					return err
				}
			} else if child.Stride != child.ValueBytes+uint32(len(child.LiveOffsets))*16 {
				return fmt.Errorf("nested collection record has unbound metadata")
			}
			if needsFrame {
				if child.FrameLocal < 0 || child.FrameLocal > locals-4 {
					return fmt.Errorf("nested collection walk has invalid scratch frame")
				}
				for slot := child.FrameLocal; slot < child.FrameLocal+4; slot++ {
					if used[slot] {
						return fmt.Errorf("nested collection walk has overlapping scratch frames")
					}
					used[slot] = true
				}
			} else if child.FrameLocal != -1 {
				return fmt.Errorf("nested collection transport invents a drop frame")
			}
			if err := walk(child.NestedV7, child.ValueOffsets, depth+1); err != nil {
				return err
			}
		}
		if !found {
			return fmt.Errorf("nested collection metadata has no nested owner")
		}
		return nil
	}
	return walk(instr.CollectionNestedV7, instr.CollectionValueOffsets, 1)
}
