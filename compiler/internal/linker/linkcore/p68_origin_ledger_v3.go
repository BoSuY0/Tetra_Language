package linkcore

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/format/tobj"
)

// p68ObjectPlacementV3 uses offsets captured from linkX64ObjectsV1's local
// section-base maps. A BSS base of -1 means the object has no NOBITS section.
// Supplying offsets later from symbol names is not an origin proof.
type p68ObjectPlacementV3 struct {
	codeBase  int
	rdataBase int
	dataBase  int
	bssBase   int
}

type p68OriginEntryV3 struct {
	object    *tobj.Object
	placement p68ObjectPlacementV3
	wireSHA   [32]byte
}

// p68OriginLedgerV3 retains actual ordinary-link placement and exact input
// wires. It is only a prerequisite. It does not prove compiler constructor
// origin, injected RTM placement, private-root authority, or a ready P68
// permit. Production must capture it inside the linker placement loop, then
// bind it to the complete final-image transaction. The only final ELF address
// it can retain is the one NOBITS placement appended by PlaceP68NOBITSFinalV3.
type p68OriginLedgerV3 struct {
	image   *Result
	entries []p68OriginEntryV3
	sealed  []p68OriginEntryV3
	// nobitsFinal holds at most one versioned final NOBITS placement.
	nobitsFinal []p68NOBITSFinalRecordV3
}

func captureP68OriginLedgerV3(
	image *Result,
	objects []*tobj.Object,
	placements map[*tobj.Object]p68ObjectPlacementV3,
) (*p68OriginLedgerV3, error) {
	if image == nil || len(objects) == 0 || len(placements) != len(objects) {
		return nil, fmt.Errorf("P68 origin: complete linker placement is absent")
	}
	ledger := &p68OriginLedgerV3{image: image, entries: make([]p68OriginEntryV3, 0, len(objects))}
	seen := make(map[*tobj.Object]struct{}, len(objects))
	for _, object := range objects {
		placement, ok := placements[object]
		if object == nil || !ok {
			return nil, fmt.Errorf("P68 origin: object has no exact placement")
		}
		if _, duplicate := seen[object]; duplicate {
			return nil, fmt.Errorf("P68 origin: object placement is duplicated")
		}
		seen[object] = struct{}{}
		wireSHA, err := tobj.ObjectWireSHA256(object)
		if err != nil {
			return nil, fmt.Errorf("P68 origin: object wire is invalid: %w", err)
		}
		ledger.entries = append(ledger.entries, p68OriginEntryV3{
			object: object, placement: placement, wireSHA: wireSHA,
		})
	}
	ledger.sealed = append([]p68OriginEntryV3(nil), ledger.entries...)
	// The loop above hashed every wire a moment ago, so hashing megabytes of
	// section data again here could only return the same digests.
	if err := ledger.validateV3(p68WiresHashedByCaptureV3); err != nil {
		return nil, err
	}
	return ledger, nil
}

func (ledger *p68OriginLedgerV3) placementForV3(
	object *tobj.Object,
) (p68ObjectPlacementV3, error) {
	if ledger == nil || object == nil {
		return p68ObjectPlacementV3{}, fmt.Errorf("P68 origin: object is missing")
	}
	for _, entry := range ledger.entries {
		if entry.object == object {
			if err := ledger.validateCurrentV3(); err != nil {
				return p68ObjectPlacementV3{}, err
			}
			return entry.placement, nil
		}
	}
	return p68ObjectPlacementV3{}, fmt.Errorf("P68 origin: object is not in the linker ledger")
}

// validateCurrentV3 rejects changed input objects, symbol placement, section
// geometry and aliases between retained objects. A later final-image check
// must still verify every relocation field and every unpatched byte.
func (ledger *p68OriginLedgerV3) validateCurrentV3() error {
	return ledger.validateV3(p68WiresHashedAgainV3)
}

// p68WireCheckV3 says whether a validation hashes the object wires again.
type p68WireCheckV3 bool

const (
	p68WiresHashedAgainV3 p68WireCheckV3 = true
	// p68WiresHashedByCaptureV3 is for captureP68OriginLedgerV3 alone, which
	// validates the entries it has just hashed.
	p68WiresHashedByCaptureV3 p68WireCheckV3 = false
)

func (ledger *p68OriginLedgerV3) validateV3(wires p68WireCheckV3) error {
	if ledger == nil || ledger.image == nil || len(ledger.entries) == 0 {
		return fmt.Errorf("P68 origin: retained linker image is missing")
	}
	if len(ledger.entries) != len(ledger.sealed) {
		return fmt.Errorf("P68 origin: retained entry set changed")
	}
	if len(ledger.nobitsFinal) > 1 {
		return fmt.Errorf("P68 origin: final NOBITS placement is not unique")
	}
	for index, entry := range ledger.entries {
		if entry != ledger.sealed[index] {
			return fmt.Errorf("P68 origin: retained entry changed")
		}
	}
	type extent struct{ start, end int }
	var code, rdata, data, bss []extent
	for _, entry := range ledger.entries {
		object, placement := entry.object, entry.placement
		if object == nil {
			return fmt.Errorf("P68 origin: retained object is missing")
		}
		if wires == p68WiresHashedAgainV3 {
			wireSHA, err := tobj.ObjectWireSHA256(object)
			if err != nil || wireSHA != entry.wireSHA {
				return fmt.Errorf("P68 origin: retained object wire changed")
			}
		}
		if err := p68PlacementRangeV3(placement.codeBase, len(object.Code),
			len(ledger.image.Text), objectCodeAlignment); err != nil {
			return fmt.Errorf("P68 origin: Code placement: %w", err)
		}
		if err := p68PlacementRangeV3(placement.rdataBase, len(object.RData),
			len(ledger.image.RData), objectRDataAlignment); err != nil {
			return fmt.Errorf("P68 origin: RData placement: %w", err)
		}
		if err := p68PlacementRangeV3(placement.dataBase, len(object.Data),
			len(ledger.image.Data), objectDataAlignment); err != nil {
			return fmt.Errorf("P68 origin: Data placement: %w", err)
		}
		if object.BSSBytes == 0 {
			if placement.bssBase != -1 {
				return fmt.Errorf("P68 origin: empty object has a NOBITS placement")
			}
		} else {
			align, err := tobj.SectionAlignment(object.BSSAlign)
			if err != nil || p68PlacementRangeV3(placement.bssBase,
				int(object.BSSBytes), ledger.image.BSSSize, align) != nil {
				return fmt.Errorf("P68 origin: NOBITS placement is invalid")
			}
			bss = append(bss, extent{placement.bssBase,
				placement.bssBase + int(object.BSSBytes)})
		}
		for _, symbol := range object.Symbols {
			var base, bytes int
			var symbols map[string]int
			switch symbol.Section {
			case tobj.SymbolSectionCodeV1:
				base, bytes, symbols = placement.codeBase, len(object.Code), ledger.image.Symbols
			case tobj.SymbolSectionRDataV1:
				base, bytes, symbols = placement.rdataBase, len(object.RData), ledger.image.RDataSymbols
			case tobj.SymbolSectionDataV1:
				base, bytes, symbols = placement.dataBase, len(object.Data), ledger.image.DataSymbols
			default:
				return fmt.Errorf("P68 origin: object symbol has invalid section")
			}
			want := uint64(base) + uint64(symbol.Offset)
			placed, ok := symbols[symbol.Name]
			if uint64(symbol.Offset) >= uint64(bytes) || !ok || placed < 0 ||
				uint64(placed) != want {
				return fmt.Errorf("P68 origin: symbol %q is not at its object offset", symbol.Name)
			}
		}
		if len(object.Code) != 0 {
			code = append(code, extent{placement.codeBase, placement.codeBase + len(object.Code)})
		}
		if len(object.RData) != 0 {
			rdata = append(rdata, extent{placement.rdataBase,
				placement.rdataBase + len(object.RData)})
		}
		if len(object.Data) != 0 {
			data = append(data, extent{placement.dataBase, placement.dataBase + len(object.Data)})
		}
	}
	for _, section := range [][]extent{code, rdata, data, bss} {
		sort.Slice(section, func(i, j int) bool { return section[i].start < section[j].start })
		for index := 1; index < len(section); index++ {
			if section[index].start < section[index-1].end {
				return fmt.Errorf("P68 origin: object section placements overlap")
			}
		}
	}
	return nil
}

func p68PlacementRangeV3(base, bytes, limit, alignment int) error {
	if base < 0 || bytes < 0 || limit < 0 || alignment <= 0 ||
		(bytes != 0 && base%alignment != 0) || base > limit || bytes > limit-base {
		return fmt.Errorf("section range is unbounded or unaligned")
	}
	return nil
}
