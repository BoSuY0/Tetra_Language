package linkcore

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/format/tobj"
)

// p68RetainedCallV2 names one constructor-owned CallRel32 record. It is an
// expected edge, not evidence that the source object was compiler-generated.
// The caller must derive the record from the closed role/source constructor.
type p68RetainedCallV2 struct {
	source       *tobj.Object
	sourceSymbol string
	at           uint32
	target       *tobj.Object
	targetSymbol string
}

// validateP68RetainedCallV2 checks a retained input relocation, unchanged
// nonrelocation Code bytes, and the decoded final same-image displacement.
// It does not prove instruction boundaries or object origin. A permit creator
// must first match the complete role Code to its closed native constructor.
func validateP68RetainedCallV2(image *Result, edge p68RetainedCallV2) error {
	if image == nil || edge.source == nil || edge.target == nil {
		return fmt.Errorf("P68 permit: retained call has no complete image or objects")
	}
	source, err := p68UniqueCodeSymbolV2(edge.source, edge.sourceSymbol)
	if err != nil {
		return err
	}
	target, err := p68UniqueCodeSymbolV2(edge.target, edge.targetSymbol)
	if err != nil {
		return err
	}
	if edge.at == 0 || uint64(edge.at)+4 > uint64(len(edge.source.Code)) ||
		edge.at <= source.Offset || !p68SymbolOwnsOffsetV2(edge.source, source, edge.at+3) {
		return fmt.Errorf("P68 permit: call site is outside its source role")
	}
	if edge.source.Code[edge.at-1] != 0xe8 ||
		binary.LittleEndian.Uint32(edge.source.Code[edge.at:edge.at+4]) != 0 {
		return fmt.Errorf("P68 permit: input call is not an unpatched direct E8")
	}
	count := 0
	for _, relocation := range edge.source.Relocs {
		if relocation.At != edge.at {
			continue
		}
		count++
		if relocation.Kind != tobj.RelocCallRel32 || relocation.Addend != 0 ||
			relocation.Name != edge.targetSymbol {
			return fmt.Errorf("P68 permit: retained call relocation is not exact")
		}
	}
	if count != 1 {
		return fmt.Errorf("P68 permit: retained call has %d relocation records", count)
	}
	sourceBase, err := p68ObjectCodeBaseV2(image, edge.source, source)
	if err != nil {
		return err
	}
	targetBase, err := p68ObjectCodeBaseV2(image, edge.target, target)
	if err != nil {
		return err
	}
	if err := p68MatchFinalCodeV2(image, edge.source, sourceBase); err != nil {
		return err
	}
	if err := p68MatchFinalCodeV2(image, edge.target, targetBase); err != nil {
		return err
	}
	if sourceBase > math.MaxInt-uint64(edge.at) {
		return fmt.Errorf("P68 permit: final call offset overflows int")
	}
	finalAt := int(sourceBase + uint64(edge.at))
	if finalAt == 0 || finalAt+4 > len(image.Text) || image.Text[finalAt-1] != 0xe8 {
		return fmt.Errorf("P68 permit: final call opcode is not E8")
	}
	displacement := int32(binary.LittleEndian.Uint32(image.Text[finalAt : finalAt+4]))
	decoded := int64(finalAt) + 4 + int64(displacement)
	want := int64(targetBase) + int64(target.Offset)
	if decoded != want || decoded < 0 || decoded >= int64(len(image.Text)) {
		return fmt.Errorf("P68 permit: final call does not target its exact same-image role")
	}
	return nil
}

// validateP68RetainedCallSetV2 inventories retained direct-call relocations
// in one owned source symbol. It cannot find a call with no relocation. The
// complete role Code must also match its closed constructor before a permit.
func validateP68RetainedCallSetV2(
	image *Result,
	source *tobj.Object,
	sourceSymbol string,
	expected []p68RetainedCallV2,
) error {
	owned, err := p68UniqueCodeSymbolV2(source, sourceSymbol)
	if err != nil {
		return err
	}
	actualCount := 0
	for _, relocation := range source.Relocs {
		if (relocation.Kind == tobj.RelocCallRel32 ||
			relocation.Kind == tobj.RelocImportCallRel32) &&
			p68SymbolOwnsOffsetV2(source, owned, relocation.At) {
			actualCount++
		}
	}
	if actualCount != len(expected) {
		return fmt.Errorf("P68 permit: direct-call inventory %d, want %d",
			actualCount, len(expected))
	}
	seen := make(map[uint32]struct{}, len(expected))
	for _, edge := range expected {
		if edge.source != source || edge.sourceSymbol != sourceSymbol {
			return fmt.Errorf("P68 permit: expected call source is substituted")
		}
		if _, duplicate := seen[edge.at]; duplicate {
			return fmt.Errorf("P68 permit: duplicate expected call site")
		}
		seen[edge.at] = struct{}{}
		if err := validateP68RetainedCallV2(image, edge); err != nil {
			return err
		}
	}
	return nil
}

func p68UniqueCodeSymbolV2(object *tobj.Object, name string) (tobj.Symbol, error) {
	if object == nil || name == "" {
		return tobj.Symbol{}, fmt.Errorf("P68 permit: Code symbol is missing")
	}
	var found tobj.Symbol
	count := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			found = symbol
			count++
		}
	}
	if count != 1 || found.Section != tobj.SymbolSectionCodeV1 ||
		uint64(found.Offset) >= uint64(len(object.Code)) {
		return tobj.Symbol{}, fmt.Errorf("P68 permit: Code symbol %q is not unique and bounded", name)
	}
	return found, nil
}

func p68SymbolOwnsOffsetV2(object *tobj.Object, symbol tobj.Symbol, at uint32) bool {
	if object == nil || at < symbol.Offset || uint64(at) >= uint64(len(object.Code)) {
		return false
	}
	for _, other := range object.Symbols {
		if other.Section == tobj.SymbolSectionCodeV1 &&
			other.Offset > symbol.Offset && other.Offset <= at {
			return false
		}
	}
	return true
}

func p68ObjectCodeBaseV2(
	image *Result,
	object *tobj.Object,
	symbol tobj.Symbol,
) (uint64, error) {
	if image == nil || object == nil || image.Symbols == nil {
		return 0, fmt.Errorf("P68 permit: final Code placement is missing")
	}
	placed, ok := image.Symbols[symbol.Name]
	if !ok || placed < 0 || uint64(placed) < uint64(symbol.Offset) {
		return 0, fmt.Errorf("P68 permit: final Code symbol placement is invalid")
	}
	base := uint64(placed) - uint64(symbol.Offset)
	if base > uint64(len(image.Text)) ||
		uint64(len(object.Code)) > uint64(len(image.Text))-base {
		return 0, fmt.Errorf("P68 permit: complete object Code is outside the image")
	}
	return base, nil
}

// p68MatchFinalCodeV2 compares every byte that the linker has no authority
// to patch. A relocation field is excluded only when it is a bounded,
// nonoverlapping Code relocation. The caller must separately validate each
// excluded field against its expected same-image target.
func p68MatchFinalCodeV2(image *Result, object *tobj.Object, base uint64) error {
	if image == nil || object == nil || base > uint64(len(image.Text)) ||
		uint64(len(object.Code)) > uint64(len(image.Text))-base {
		return fmt.Errorf("P68 permit: final Code extent is invalid")
	}
	patched := make([]bool, len(object.Code))
	for _, relocation := range object.Relocs {
		switch relocation.Kind {
		case tobj.RelocCallRel32, tobj.RelocFuncAddrDisp32,
			tobj.RelocFuncAddrAbs32, tobj.RelocBSSDisp32,
			tobj.RelocRDataDisp32, tobj.RelocDataDisp32,
			tobj.RelocDataAbs32, tobj.RelocIATDisp32,
			tobj.RelocImportCallRel32:
		default:
			continue
		}
		if uint64(relocation.At)+4 > uint64(len(object.Code)) {
			return fmt.Errorf("P68 permit: Code relocation exceeds object")
		}
		for index := int(relocation.At); index < int(relocation.At)+4; index++ {
			if patched[index] {
				return fmt.Errorf("P68 permit: overlapping Code relocations")
			}
			patched[index] = true
		}
	}
	for index, codeByte := range object.Code {
		if !patched[index] && image.Text[int(base)+index] != codeByte {
			return fmt.Errorf("P68 permit: final Code differs outside relocation fields")
		}
	}
	return nil
}
