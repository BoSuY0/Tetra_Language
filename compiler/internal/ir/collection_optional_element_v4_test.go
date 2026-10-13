package ir

import "testing"

func TestCollectionOptionalElementGuardV4(t *testing.T) {
	valid := CollectionOptionalElementV4{
		ValueBytes: 24, Stride: 48, TagOffset: 16, FilledOffset: 24, PresentValue: 1,
		Leaves: []CollectionOptionalLeafV4{{
			ValueOffset: 0, TokenOffset: 32, LiveOffset: 40, TagOffset: 16, PresentValue: 1,
		}},
	}
	if err := ValidateCollectionOptionalElementV4(valid); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*CollectionOptionalElementV4)
	}{
		{"wrong root tag", func(x *CollectionOptionalElementV4) { x.TagOffset = 8 }},
		{"wrong root presence", func(x *CollectionOptionalElementV4) { x.PresentValue = 0 }},
		{"filled aliases tag", func(x *CollectionOptionalElementV4) { x.FilledOffset = 16 }},
		{"wrong stride", func(x *CollectionOptionalElementV4) { x.Stride = 64 }},
		{"wrong leaf tag", func(x *CollectionOptionalElementV4) { x.Leaves[0].TagOffset = 8 }},
		{"wrong leaf presence", func(x *CollectionOptionalElementV4) { x.Leaves[0].PresentValue = 0 }},
		{"token aliases payload", func(x *CollectionOptionalElementV4) { x.Leaves[0].TokenOffset = 0 }},
		{"live aliases token", func(x *CollectionOptionalElementV4) { x.Leaves[0].LiveOffset = 32 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			clone := valid
			clone.Leaves = append([]CollectionOptionalLeafV4(nil), valid.Leaves...)
			test.mutate(&clone)
			if err := ValidateCollectionOptionalElementV4(clone); err == nil {
				t.Fatal("mismatched guard was admitted")
			}
		})
	}
}

func TestCollectionOptionalInstructionGuardV4(t *testing.T) {
	layout := CollectionOptionalElementV4{
		ValueBytes: 24, Stride: 48, TagOffset: 16, FilledOffset: 24, PresentValue: 1,
		Leaves: []CollectionOptionalLeafV4{{
			ValueOffset: 0, TokenOffset: 32, LiveOffset: 40, TagOffset: 16, PresentValue: 1,
		}},
	}
	valid := IRInstr{
		Kind: IRCollectionTakeV1, ArgSlots: 3, CollectionStride: 48,
		CollectionOptionalV4: &layout, CollectionSlotOffsets: []uint32{0, 8, 16},
		CollectionValueOffsets: []uint32{0}, CollectionTokenOffsets: []uint32{32},
		CollectionLiveOffsets: []uint32{40},
	}
	if err := ValidateCollectionOptionalInstructionV4(valid); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		kind IRInstrKind
	}{
		{"make", IRCollectionMakeV1}, {"read", IRCollectionLoadV1},
		{"take", IRCollectionTakeV1}, {"put", IRCollectionPutV1}, {"drop", IRDropOwned},
	} {
		t.Run(test.name, func(t *testing.T) {
			instr := valid
			instr.Kind, instr.ReleaseKind = test.kind, IRReleaseKindWorkerSpanHeapV2
			if err := ValidateCollectionOptionalInstructionV4(instr); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, test := range []struct {
		name   string
		mutate func(*IRInstr)
	}{
		{"missing guard", func(x *IRInstr) { x.CollectionOptionalV4 = nil }},
		{"wrong operation", func(x *IRInstr) { x.Kind = IRConstI32 }},
		{"wrong stride", func(x *IRInstr) { x.CollectionStride = 64 }},
		{"wrong slots", func(x *IRInstr) { x.ArgSlots = 2 }},
		{"wrong tag slot", func(x *IRInstr) { x.CollectionSlotOffsets = []uint32{0, 8, 24} }},
		{"wrong payload", func(x *IRInstr) { x.CollectionValueOffsets = []uint32{8} }},
		{"wrong token", func(x *IRInstr) { x.CollectionTokenOffsets = []uint32{24} }},
		{"wrong live", func(x *IRInstr) { x.CollectionLiveOffsets = []uint32{32} }},
		{"legacy make", func(x *IRInstr) { x.Kind = IRCollectionMakeV1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			clone := valid
			test.mutate(&clone)
			if err := ValidateCollectionOptionalInstructionV4(clone); err == nil {
				t.Fatal("mismatched instruction guard was admitted")
			}
		})
	}
}
