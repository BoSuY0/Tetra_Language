package x64core

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestCollectionSwapLayout(t *testing.T) {
	element := func() ir.IRInstr {
		return ir.IRInstr{
			Kind:                   ir.IRCollectionSwap,
			ArgSlots:               2,
			CollectionStride:       32,
			CollectionSlotOffsets:  []uint32{0, 8},
			CollectionValueOffsets: []uint32{0},
			CollectionTokenOffsets: []uint32{16},
			CollectionLiveOffsets:  []uint32{24},
		}
	}
	if err := validateFlatHeapCollectionLayout(element()); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name   string
		change func(*ir.IRInstr)
	}{
		{"short record", func(in *ir.IRInstr) { in.CollectionStride = 24 }},
		{"shifted value", func(in *ir.IRInstr) { in.CollectionValueOffsets[0] = 8 }},
		{"overlapping slots", func(in *ir.IRInstr) { in.CollectionSlotOffsets[1] = 0 }},
		{"overlapping token", func(in *ir.IRInstr) { in.CollectionTokenOffsets[0] = 8 }},
		{"overlapping live flag", func(in *ir.IRInstr) { in.CollectionLiveOffsets[0] = 16 }},
		{"island leaf", func(in *ir.IRInstr) { in.CollectionIslandLeavesV12 = []bool{true} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			in := element()
			row.change(&in)
			if err := validateFlatHeapCollectionLayout(in); err == nil {
				t.Fatalf("accepted %s", row.name)
			}
		})
	}
}
