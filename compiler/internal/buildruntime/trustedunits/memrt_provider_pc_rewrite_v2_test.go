package trustedunits_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

func TestStandaloneStaticV2RemapsOnlyCanonicalTrimBridge(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	oldUnits, err := trustedunits.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	oldWires := make([][]byte, len(oldUnits))
	for index, unit := range oldUnits {
		oldWires[index], err = tobj.MarshalObject(unit.Object)
		if err != nil {
			t.Fatal(err)
		}
	}
	newUnits, err := trustedunits.BuildRuntimeTrustedUnitsStandaloneStaticV2(provider)
	if err != nil {
		t.Fatal(err)
	}
	if len(newUnits) != 4 || newUnits[0].GeneratorVersion != 2 ||
		newUnits[1].GeneratorVersion != 1 {
		t.Fatal("standalone successor changed the role inventory")
	}
	for index := 1; index < 4; index++ {
		wire, err := tobj.MarshalObject(newUnits[index].Object)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(wire, oldWires[index]) {
			t.Fatalf("V1 unit %d changed", index)
		}
	}
	before, after := oldUnits[0].Object.Code, newUnits[0].Object.Code
	if len(before) != len(after) || !bytes.Equal(before[:90], after[:90]) ||
		!bytes.Equal(before[94:], after[94:]) {
		t.Fatal("standalone successor changed Code outside the trim CALL displacement")
	}
	if !bytes.Equal(before[89:94], []byte{0xe8, 0x4d, 0x4d, 0x03, 0x00}) ||
		!bytes.Equal(after[89:94], []byte{0xe8, 0xe2, 0x5a, 0x03, 0x00}) {
		t.Fatalf("trim CALL bytes changed: before=%x after=%x", before[89:94], after[89:94])
	}
	var target int = -1
	for _, symbol := range newUnits[0].Object.Symbols {
		if symbol.Name == "__tetra_memory_trim_v2" {
			target = int(symbol.Offset)
		}
	}
	decoded := 94 + int(int32(binary.LittleEndian.Uint32(after[90:94])))
	if target != 219968 || decoded != target {
		t.Fatalf("trim CALL target=%d, symbol=%d", decoded, target)
	}
	oldAgain, err := trustedunits.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	for index, unit := range oldAgain {
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(wire, oldWires[index]) {
			t.Fatalf("frozen V1 unit %d changed after V2 construction", index)
		}
	}
}

func TestStandaloneStaticV2RejectsChangedConsumedProviderFields(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		change func(*tobj.Object)
	}{
		{"call-field", func(o *tobj.Object) { o.Code[90] ^= 1 }},
		{"nearby-code", func(o *tobj.Object) { o.Code[211070] ^= 1 }},
		{"symbol", func(o *tobj.Object) {
			for i := range o.Symbols {
				if o.Symbols[i].Name == "__tetra_memory_trim_v2" {
					o.Symbols[i].Offset++
					return
				}
			}
		}},
		{"relocation", func(o *tobj.Object) { o.Relocs[0].At++ }},
		{"rdata", func(o *tobj.Object) { o.RData[0] ^= 1 }},
		{"data", func(o *tobj.Object) { o.Data[0] ^= 1 }},
		{"compiler-version", func(o *tobj.Object) { o.CompilerVersion += "-forged" }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			wire, err := tobj.MarshalObject(provider)
			if err != nil {
				t.Fatal(err)
			}
			candidate, err := tobj.ParseObject(wire)
			if err != nil {
				t.Fatal(err)
			}
			test.change(candidate)
			if _, err := trustedunits.BuildRuntimeTrustedUnitsStandaloneStaticV2(candidate); err == nil {
				t.Fatal("changed constructor payload was accepted")
			}
		})
	}
}
