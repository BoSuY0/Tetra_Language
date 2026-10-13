package linkcore

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func p68CallFixtureV2() (*Result, p68RetainedCallV2) {
	source := &tobj.Object{
		Code: []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "source", Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 1, Name: "target",
		}},
	}
	target := &tobj.Object{
		Code: []byte{0xc3},
		Symbols: []tobj.Symbol{{
			Name: "target", Section: tobj.SymbolSectionCodeV1,
		}},
	}
	image := &Result{
		Text:    make([]byte, 17),
		Symbols: map[string]int{"source": 0, "target": 16},
	}
	copy(image.Text, source.Code)
	image.Text[16] = 0xc3
	binary.LittleEndian.PutUint32(image.Text[1:5], 11)
	return image, p68RetainedCallV2{
		source: source, sourceSymbol: "source", at: 1,
		target: target, targetSymbol: "target",
	}
}

func TestP68RetainedCallV2DecodesActualSameImageEdge(t *testing.T) {
	image, edge := p68CallFixtureV2()
	if err := validateP68RetainedCallV2(image, edge); err != nil {
		t.Fatal(err)
	}
	if err := validateP68RetainedCallSetV2(
		image, edge.source, edge.sourceSymbol, []p68RetainedCallV2{edge},
	); err != nil {
		t.Fatal(err)
	}
	image.Text[1]++
	if err := validateP68RetainedCallV2(image, edge); err == nil {
		t.Fatal("changed final displacement retained the expected target")
	}
}

func TestP68RetainedCallV2RejectsSubstitutedInputAndPlacement(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Result, *p68RetainedCallV2)
	}{
		{"missing image", func(image *Result, edge *p68RetainedCallV2) {
			*image = Result{}
		}},
		{"input opcode", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Code[0] = 0x90
		}},
		{"patched input", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Code[1] = 1
		}},
		{"missing relocation", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Relocs = nil
		}},
		{"duplicate relocation", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Relocs = append(edge.source.Relocs, edge.source.Relocs[0])
		}},
		{"wrong relocation target", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Relocs[0].Name = "other"
		}},
		{"nonzero addend", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Relocs[0].Addend = 1
		}},
		{"wrong relocation kind", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Relocs[0].Kind = tobj.RelocFuncAddrDisp32
		}},
		{"final opcode", func(image *Result, _ *p68RetainedCallV2) {
			image.Text[0] = 0x90
		}},
		{"final source body", func(image *Result, _ *p68RetainedCallV2) {
			image.Text[5] = 0xe8
		}},
		{"final target body", func(image *Result, _ *p68RetainedCallV2) {
			image.Text[16] = 0x90
		}},
		{"wrong final target", func(image *Result, _ *p68RetainedCallV2) {
			image.Symbols["target"] = 15
		}},
		{"out of image target", func(image *Result, _ *p68RetainedCallV2) {
			image.Symbols["target"] = 17
		}},
		{"interior source symbol", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Symbols = append(edge.source.Symbols, tobj.Symbol{
				Name: "interior", Section: tobj.SymbolSectionCodeV1, Offset: 1,
			})
		}},
		{"symbol starts inside call displacement", func(_ *Result, edge *p68RetainedCallV2) {
			edge.source.Symbols = append(edge.source.Symbols, tobj.Symbol{
				Name: "interior", Section: tobj.SymbolSectionCodeV1, Offset: 3,
			})
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			image, edge := p68CallFixtureV2()
			test.mutate(image, &edge)
			if err := validateP68RetainedCallV2(image, edge); err == nil {
				t.Fatal("substituted edge was accepted")
			}
		})
	}
}

func TestP68RetainedCallSetV2RejectsExtraOrRepeatedEdges(t *testing.T) {
	image, edge := p68CallFixtureV2()
	edge.source.Relocs = append(edge.source.Relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: 5, Name: "target",
	})
	if err := validateP68RetainedCallSetV2(
		image, edge.source, edge.sourceSymbol, []p68RetainedCallV2{edge},
	); err == nil {
		t.Fatal("extra retained direct call was accepted")
	}
	image, edge = p68CallFixtureV2()
	edge.source.Relocs = append(edge.source.Relocs, tobj.Reloc{
		Kind: tobj.RelocImportCallRel32, At: 5, Name: "import",
	})
	if err := validateP68RetainedCallSetV2(
		image, edge.source, edge.sourceSymbol, []p68RetainedCallV2{edge},
	); err == nil {
		t.Fatal("extra retained import call was accepted")
	}
	image, edge = p68CallFixtureV2()
	if err := validateP68RetainedCallSetV2(
		image, edge.source, edge.sourceSymbol, []p68RetainedCallV2{edge, edge},
	); err == nil {
		t.Fatal("repeated expected direct call was accepted")
	}
}
