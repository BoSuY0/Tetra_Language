package linkcore

import (
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func p68OriginLedgerPlacementsForTestV3(
	ledger *p68OriginLedgerV3,
) map[*tobj.Object]p68ObjectPlacementV3 {
	placements := make(map[*tobj.Object]p68ObjectPlacementV3, len(ledger.entries))
	for _, entry := range ledger.entries {
		placements[entry.object] = entry.placement
	}
	return placements
}

func TestP68OriginLedgerV3RetainsTheDigestOfEachObjectWire(t *testing.T) {
	ledger, objects := p68OriginLedgerFixtureV3(t)
	for index, object := range objects {
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			t.Fatal(err)
		}
		if ledger.entries[index].wireSHA != sha256.Sum256(wire) {
			t.Fatalf("entry %d does not hold the SHA-256 of its object wire", index)
		}
	}
}

func TestP68OriginLedgerV3CaptureRejectsInvalidWireAndPlacement(t *testing.T) {
	ledger, objects := p68OriginLedgerFixtureV3(t)
	placements := p68OriginLedgerPlacementsForTestV3(ledger)

	objects[1].Target = "linux-x64-other"
	_, wireErr := tobj.MarshalObject(objects[1])
	if wireErr == nil {
		t.Fatal("the object wire is still valid")
	}
	_, err := captureP68OriginLedgerV3(ledger.image, objects, placements)
	if want := "P68 origin: object wire is invalid: " + wireErr.Error(); err == nil ||
		err.Error() != want {
		t.Fatalf("capture of an invalid wire = %v, want %s", err, want)
	}
	objects[1].Target = "linux-x64"

	ledger.image.Symbols["second"] = 0
	_, err = captureP68OriginLedgerV3(ledger.image, objects, placements)
	if want := `P68 origin: symbol "second" is not at its object offset`; err == nil ||
		err.Error() != want {
		t.Fatalf("capture of a moved symbol = %v, want %s", err, want)
	}
	ledger.image.Symbols["second"] = 16

	if _, err := captureP68OriginLedgerV3(ledger.image, objects, placements); err != nil {
		t.Fatalf("capture of the restored fixture: %v", err)
	}
}

func TestP68OriginLedgerV3ReportsChangedAndInvalidWireAfterCapture(t *testing.T) {
	const want = "P68 origin: retained object wire changed"
	for name, mutate := range map[string]func(*tobj.Object){
		"changed section":  func(object *tobj.Object) { object.Data = []byte{0x23} },
		"changed NOBITS":   func(object *tobj.Object) { object.BSSBytes = 8192 },
		"invalid wire":     func(object *tobj.Object) { object.Target = "linux-x64-other" },
		"renamed module":   func(object *tobj.Object) { object.Module = "third" },
		"dropped contract": func(object *tobj.Object) { object.RequirementProfile = nil },
	} {
		t.Run(name, func(t *testing.T) {
			ledger, objects := p68OriginLedgerFixtureV3(t)
			mutate(objects[0])
			if err := ledger.validateCurrentV3(); err == nil || err.Error() != want {
				t.Fatalf("validation = %v, want %s", err, want)
			}
			if _, err := ledger.placementForV3(objects[1]); err == nil || err.Error() != want {
				t.Fatalf("placement lookup = %v, want %s", err, want)
			}
		})
	}
}
