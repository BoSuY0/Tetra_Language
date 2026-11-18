package linkcore

import (
	"bytes"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

// placeSectionsByAppendForTest is the placement loop's own growth: the three
// sections start from the entry stub, the contract table and an empty data
// buffer and grow by append, one object at a time.
func placeSectionsByAppendForTest(
	entryStub, table []byte, objs []*tobj.Object,
) (text, rdata, data []byte) {
	text = append([]byte(nil), entryStub...)
	rdata = append([]byte(nil), table...)
	data = make([]byte, 0)
	for _, obj := range objs {
		text = appendAlignment(text, objectCodeAlignment)
		text = append(text, obj.Code...)
		if len(obj.RData) != 0 {
			rdata = appendAlignment(rdata, objectRDataAlignment)
		}
		rdata = append(rdata, obj.RData...)
		if len(obj.Data) != 0 {
			data = appendAlignment(data, objectDataAlignment)
		}
		data = append(data, obj.Data...)
	}
	return text, rdata, data
}

// The lengths computed up front are the lengths the placement loop reaches,
// and a section of no bytes is nil exactly when the loop leaves it nil. Sizes
// sit on both sides of each alignment, and each object leaves out one section
// in turn so the two "only when not empty" alignment rules are met.
func TestLinkedSectionLengthsV1MatchThePlacementLoop(t *testing.T) {
	sizes := []int{0, 1, 15, 16, 17, 63, 64, 65, 127, 128, 129}
	starts := []int{0, 1, 6, 16, 63, 64, 65}
	fill := func(n int, value byte) []byte {
		if n == 0 {
			return nil
		}
		return bytes.Repeat([]byte{value}, n)
	}
	cases, nilText, nilRData, emptyData := 0, 0, 0, 0
	check := func(label string, stub, table []byte, objs []*tobj.Object) {
		t.Helper()
		cases++
		wantText, wantRData, wantData := placeSectionsByAppendForTest(stub, table, objs)
		text, rdata, data := linkedSectionLengthsV1(len(stub), len(table), objs)
		if text != len(wantText) || rdata != len(wantRData) || data != len(wantData) {
			t.Fatalf("%s: lengths = %d, %d, %d; the placement loop reaches %d, %d, %d",
				label, text, rdata, data, len(wantText), len(wantRData), len(wantData))
		}
		gotText := append(linkedSectionBufferV1(text), stub...)
		gotRData := append(linkedSectionBufferV1(rdata), table...)
		for _, obj := range objs {
			gotText = append(appendAlignment(gotText, objectCodeAlignment), obj.Code...)
			if len(obj.RData) != 0 {
				gotRData = appendAlignment(gotRData, objectRDataAlignment)
			}
			gotRData = append(gotRData, obj.RData...)
		}
		if (gotText == nil) != (wantText == nil) || (gotRData == nil) != (wantRData == nil) ||
			!bytes.Equal(gotText, wantText) || !bytes.Equal(gotRData, wantRData) {
			t.Fatalf("%s: a presized section differs from the grown one", label)
		}
		if cap(gotText) != len(gotText) || cap(gotRData) != len(gotRData) {
			t.Fatalf("%s: a presized section has %d and %d bytes of room for %d and %d bytes",
				label, cap(gotText), cap(gotRData), len(gotText), len(gotRData))
		}
		if wantText == nil {
			nilText++
		}
		if wantRData == nil {
			nilRData++
		}
		if len(wantData) == 0 {
			emptyData++
		}
	}
	for _, stubLen := range starts {
		for _, tableLen := range starts {
			stub, table := fill(stubLen, 0x90), fill(tableLen, 0x11)
			check(fmt.Sprintf("stub %d, table %d, no objects", stubLen, tableLen), stub, table, nil)
			for _, first := range sizes {
				for _, second := range sizes {
					for skip := 0; skip < 4; skip++ {
						size := func(section int, n int) []byte {
							if section == skip {
								return nil
							}
							return fill(n, byte(0x20+section))
						}
						objs := []*tobj.Object{
							{Code: size(0, first), RData: size(1, second), Data: size(2, first)},
							{Code: size(1, second), RData: size(2, first), Data: size(0, second)},
							{Code: size(2, 1), RData: size(0, 1), Data: size(1, 1)},
						}
						check(
							fmt.Sprintf("stub %d, table %d, sizes %d and %d, skip %d",
								stubLen, tableLen, first, second, skip),
							stub, table, objs,
						)
					}
				}
			}
		}
	}
	if cases < 20000 || nilText == 0 || nilRData == 0 || emptyData == 0 {
		t.Fatalf("%d cases; %d with no text, %d with no read-only data, %d with no data",
			cases, nilText, nilRData, emptyData)
	}
}

// A link allocates each section once, at its final size, and keeps the data
// section non-nil when no object has data.
func TestLinkX64ObjectsAllocatesSectionsAtTheirFinalSize(t *testing.T) {
	stub := []byte{0xE8, 0, 0, 0, 0, 0xC3}
	for _, withData := range []bool{true, false} {
		objs := []*tobj.Object{}
		for index, module := range []string{"a", "b", "c", "d", "e"} {
			obj := &tobj.Object{
				Target: "linux-x64", Module: module,
				Code:    bytes.Repeat([]byte{0xC3}, 1+37*index),
				RData:   bytes.Repeat([]byte{0x11}, 29*index),
				Symbols: []tobj.Symbol{{Name: "f" + module, Offset: 0}},
			}
			if withData {
				obj.Data = bytes.Repeat([]byte{0x22}, 3+71*index)
			}
			if module == "a" {
				obj.Symbols[0].Name = "main"
			}
			objs = append(objs, obj)
		}
		res, err := linkX64ObjectsV8ForTest(t, objs, "main", stub, 1, 0)
		if err != nil {
			t.Fatalf("LinkX64Objects: %v", err)
		}
		wantText, wantRData, wantData := linkedSectionLengthsV1(len(stub), 0, objs)
		if len(res.Text) != wantText || cap(res.Text) != len(res.Text) {
			t.Fatalf("text has %d bytes in room for %d, want %d", len(res.Text), cap(res.Text),
				wantText)
		}
		if len(res.RData) < wantRData || cap(res.RData) != len(res.RData) {
			t.Fatalf("read-only data has %d bytes in room for %d, want at least %d",
				len(res.RData), cap(res.RData), wantRData)
		}
		if res.Data == nil || len(res.Data) != wantData || cap(res.Data) != len(res.Data) {
			t.Fatalf("data (nil: %v) has %d bytes in room for %d, want %d",
				res.Data == nil, len(res.Data), cap(res.Data), wantData)
		}
		if withData == (len(res.Data) == 0) {
			t.Fatalf("data has %d bytes with data objects: %v", len(res.Data), withData)
		}
	}
}
