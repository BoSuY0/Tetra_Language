package linkcore

import (
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func p68OriginLedgerFixtureV3(t *testing.T) (*p68OriginLedgerV3, []*tobj.Object) {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	first := &tobj.Object{
		Target: "linux-x64", Module: "first", Code: []byte{0xc3},
		RequirementProfile: &profile,
		RData:              []byte{0x11}, Data: []byte{0x22},
		Symbols: []tobj.Symbol{{Name: "first", Section: tobj.SymbolSectionCodeV1}},
	}
	second := &tobj.Object{
		Target: "linux-x64", Module: "second", Code: []byte{0xc3},
		RequirementProfile: &profile,
		BSSBytes:           4096, BSSAlign: 4096,
		Symbols: []tobj.Symbol{{Name: "second", Section: tobj.SymbolSectionCodeV1}},
	}
	objects := []*tobj.Object{first, second}
	text := make([]byte, 17)
	text[0], text[16] = 0xc3, 0xc3
	image := &Result{
		Text: text, RData: []byte{0x11}, Data: []byte{0x22},
		BSSSize: 4096, BSSAlign: 4096,
		Symbols:      map[string]int{"first": 0, "second": 16},
		RDataSymbols: map[string]int{}, DataSymbols: map[string]int{},
	}
	// The second object's empty RData/Data sections start after one byte.
	// Only occupied sections require alignment.
	placements := map[*tobj.Object]p68ObjectPlacementV3{
		first:  {codeBase: 0, rdataBase: 0, dataBase: 0, bssBase: -1},
		second: {codeBase: 16, rdataBase: 1, dataBase: 1, bssBase: 0},
	}
	ledger, err := captureP68OriginLedgerV3(image, objects, placements)
	if err != nil {
		t.Fatal(err)
	}
	return ledger, objects
}

func TestP68OriginLedgerV3RetainsExactObjectAndPlacement(t *testing.T) {
	ledger, objects := p68OriginLedgerFixtureV3(t)
	placement, err := ledger.placementForV3(objects[1])
	if err != nil || placement.codeBase != 16 || placement.bssBase != 0 {
		t.Fatalf("retained placement = %#v, %v", placement, err)
	}
	if _, err := ledger.placementForV3(&tobj.Object{}); err == nil {
		t.Fatal("unretained object acquired a linker placement")
	}
	if err := ledger.validateCurrentV3(); err != nil {
		t.Fatal(err)
	}
}

func TestP68OriginLedgerV3RejectsChangedWireSymbolAndAlias(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*p68OriginLedgerV3, []*tobj.Object)
	}{
		{"wire", func(_ *p68OriginLedgerV3, objects []*tobj.Object) {
			objects[1].Code[0] ^= 1
		}},
		{"symbol", func(ledger *p68OriginLedgerV3, _ []*tobj.Object) {
			ledger.image.Symbols["second"] = 0
		}},
		{"code alias", func(ledger *p68OriginLedgerV3, _ []*tobj.Object) {
			ledger.entries[1].placement.codeBase = 0
		}},
		{"NOBITS alias", func(ledger *p68OriginLedgerV3, _ []*tobj.Object) {
			ledger.entries[0].placement.bssBase = 0
		}},
		{"NOBITS misalignment", func(ledger *p68OriginLedgerV3, _ []*tobj.Object) {
			ledger.entries[1].placement.bssBase = 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger, objects := p68OriginLedgerFixtureV3(t)
			test.mutate(ledger, objects)
			if err := ledger.validateCurrentV3(); err == nil {
				t.Fatal("changed linker origin was accepted")
			}
		})
	}
}

func TestP68OriginLedgerV3RequiresCompletePlacementMap(t *testing.T) {
	ledger, objects := p68OriginLedgerFixtureV3(t)
	if _, err := captureP68OriginLedgerV3(ledger.image, objects,
		map[*tobj.Object]p68ObjectPlacementV3{
			objects[0]: ledger.entries[0].placement,
		}); err == nil {
		t.Fatal("incomplete linker placement map was accepted")
	}
}
