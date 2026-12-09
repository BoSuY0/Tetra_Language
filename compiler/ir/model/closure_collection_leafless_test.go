package ir

import "testing"

func leaflessEnumInstrV15(kind IRInstrKind, valueBytes uint32) IRInstr {
	slots := int(valueBytes / 8)
	offsets := make([]uint32, slots)
	active := []uint32{}
	for slot := range offsets {
		offsets[slot] = uint32(slot) * 8
		if slot > 0 {
			active = append(active, uint32(slot)*8)
		}
	}
	return IRInstr{
		Kind: kind, ArgSlots: slots, CollectionStride: valueBytes + 8,
		CollectionSlotOffsets: offsets,
		CollectionEnumV7: &CollectionEnumElementV7{
			ValueBytes: valueBytes, FilledOffset: valueBytes, Stride: valueBytes + 8,
			SingleCaseV12: true,
			Cases:         []CollectionEnumCaseV7{{Ordinal: 0, ValueOffsets: active}},
		},
	}
}

func TestCollectionEnumLeaflessV15(t *testing.T) {
	for _, kind := range []IRInstrKind{
		IRCollectionMakeV1, IRCollectionPutV1, IRCollectionLoadV1, IRCollectionTakeV1, IRDropOwned,
	} {
		if err := ValidateCollectionEnumInstructionV7(leaflessEnumInstrV15(kind, 16)); err != nil {
			t.Fatalf("kind %v: leafless filled-word record was refused: %v", kind, err)
		}
	}
	if err := ValidateCollectionEnumInstructionV7(
		leaflessEnumInstrV15(IRCollectionPutV1, 8)); err == nil {
		t.Fatal("tag-only leafless record was accepted")
	}
	take := leaflessEnumInstrV15(IRCollectionTakeV1, 16)
	take.CollectionTokenLocals = []int{4}
	if err := ValidateCollectionEnumInstructionV7(take); err == nil {
		t.Fatal("leafless take accepted a token local")
	}
	stride := leaflessEnumInstrV15(IRCollectionPutV1, 16)
	stride.CollectionStride, stride.CollectionEnumV7.Stride = 40, 40
	if err := ValidateCollectionEnumInstructionV7(stride); err == nil {
		t.Fatal("leafless record accepted a token/live pair stride")
	}
}

func TestCollectionEnumLeafMinimumV15(t *testing.T) {
	instr := leaflessEnumInstrV15(IRCollectionPutV1, 16)
	layout := instr.CollectionEnumV7
	layout.Leaves = []CollectionEnumLeafV7{{
		Ordinal: 0, ValueOffset: 8, TokenOffset: 24, LiveOffset: 32,
	}}
	layout.Stride, instr.CollectionStride = 40, 40
	instr.CollectionValueOffsets = []uint32{8}
	instr.CollectionTokenOffsets = []uint32{24}
	instr.CollectionLiveOffsets = []uint32{32}
	if err := ValidateCollectionEnumInstructionV7(instr); err == nil {
		t.Fatal("an owned leaf was accepted in a 16-byte record")
	}
}
