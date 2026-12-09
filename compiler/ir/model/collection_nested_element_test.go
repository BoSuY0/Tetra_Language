package ir

import "testing"

func TestCollectionNestedPhysicalLayoutV7(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_child", "cycle", "token", "stride", "frame", "transport_frame",
		"frame_alias",
	} {
		t.Run(mutation, func(t *testing.T) {
			child := &CollectionNestedRecordV7{
				ValueBytes: 16, Stride: 32, SlotOffsets: []uint32{0, 8},
				ValueOffsets: []uint32{0}, TokenOffsets: []uint32{16}, LiveOffsets: []uint32{24},
				FrameLocal: 20,
			}
			instr := IRInstr{Kind: IRDropOwned, CollectionValueOffsets: []uint32{0},
				CollectionBaseLocal: 0, CollectionLengthLocal: 1,
				CollectionIndexLocal: 2, CollectionAddressLocal: 3,
				CollectionNestedV7: &CollectionNestedElementV7{
					Children: []*CollectionNestedRecordV7{child},
				}}
			switch mutation {
			case "missing_child":
				instr.CollectionNestedV7.Children = nil
			case "cycle":
				child.NestedV7 = instr.CollectionNestedV7
			case "token":
				child.TokenOffsets[0] = 24
			case "stride":
				child.Stride = 31
			case "frame":
				child.FrameLocal = 30
			case "frame_alias":
				child.FrameLocal = 0
			case "transport_frame":
				instr.Kind = IRCollectionTakeV1
			}
			err := ValidateCollectionNestedInstructionV7(instr, 32)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("nested physical validation = %v", err)
			}
		})
	}
}
