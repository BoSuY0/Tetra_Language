package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

const (
	kernelNormalCoreWireV2       = "10268eb05eac97fdbb8ebeea1c288f2efea1285a317b9703a107b5729cc850f0"
	kernelNormalNativeIOWireV2   = "0ca5bb8a08ddc749137806dd66fd7486797a25e7ad0c46dbcb466e32d1e0235d"
	kernelNormalGovernorWireV2   = "4e7a758121a34ea62a3578419885428074fc36534246bdd437c028e8c356611d"
	kernelNormalGenerationWireV2 = "f6d75ff56d82c9d87303c6fb77b7b668a4ec71ae519f7381fc106731a80d3afd"
)

// LinkX64ObjectsWithKernelNormalStackOriginCandidateV2 is an explicit,
// unselected ordinary-link inspection route. It emits the same image bytes as
// LinkX64Objects and only retains private source-placement evidence. It does
// not select a trusted provider, grant a permit, or enable reactor launch.
func LinkX64ObjectsWithKernelNormalStackOriginCandidateV2(
	objects []*tobj.Object,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	return linkX64ObjectsWithNormalStackOriginCandidateV2(
		objects, nil, nil, false, true, mainName, entryStub,
		entryStubCallAt, entryOffset, expectedEntryParamSlots...,
	)
}

type kernelNormalStackOriginLedgerV2 struct {
	placement *p68OriginLedgerV3
	finalSHA  [32]byte
	finalWire []byte
	sources   map[*tobj.Object][]byte
	bssBases  map[*tobj.Object]int
	rootAt    int
	hasRoot   bool
}

func captureKernelNormalStackOriginLedgerV2(
	result *Result,
	objects []*tobj.Object,
	placements map[*tobj.Object]p68ObjectPlacementV3,
) (*kernelNormalStackOriginLedgerV2, error) {
	if result == nil || result.runtimeTrustOrdinary != nil ||
		result.p68OriginLedgerV3 != nil || result.normalStackOriginLedgerV2 != nil {
		return nil, fmt.Errorf("normal-stack candidate: ordinary origin is not private")
	}
	placement, err := captureP68OriginLedgerV3(result, objects, placements)
	if err != nil {
		return nil, fmt.Errorf("normal-stack candidate: %w", err)
	}
	wire, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("normal-stack candidate: final linked image is not serializable: %w", err)
	}
	ledger := &kernelNormalStackOriginLedgerV2{
		placement: placement, finalSHA: sha256.Sum256(wire),
		finalWire: append([]byte(nil), wire...),
		sources:   make(map[*tobj.Object][]byte, len(objects)),
		bssBases:  make(map[*tobj.Object]int, len(result.objectBSSBases)),
		rootAt:    result.privateMemrtRootDataOffset,
		hasRoot:   result.hasPrivateMemrtRoot,
	}
	for _, object := range objects {
		source, err := tobj.MarshalObject(object)
		if err != nil {
			return nil, fmt.Errorf("normal-stack candidate: source wire is invalid: %w", err)
		}
		ledger.sources[object] = append([]byte(nil), source...)
	}
	for object, base := range result.objectBSSBases {
		ledger.bssBases[object] = base
	}
	return ledger, nil
}

func (ledger *kernelNormalStackOriginLedgerV2) validateCurrent(result *Result) error {
	if ledger == nil || result == nil || ledger.placement == nil ||
		ledger.placement.image != result || result.runtimeTrustOrdinary != nil ||
		result.p68OriginLedgerV3 != nil ||
		result.normalStackOriginLedgerV2 != ledger {
		return fmt.Errorf("normal-stack candidate: retained ordinary origin is absent")
	}
	if err := ledger.placement.validateCurrentV3(); err != nil {
		return fmt.Errorf("normal-stack candidate: retained placement changed: %w", err)
	}
	if result.privateMemrtRootDataOffset != ledger.rootAt ||
		result.hasPrivateMemrtRoot != ledger.hasRoot ||
		len(ledger.sources) != len(ledger.placement.entries) {
		return fmt.Errorf("normal-stack candidate: private source state changed")
	}
	for _, entry := range ledger.placement.entries {
		original, ok := ledger.sources[entry.object]
		current, err := tobj.MarshalObject(entry.object)
		if !ok || err != nil || !bytes.Equal(current, original) {
			return fmt.Errorf("normal-stack candidate: immutable source wire changed")
		}
	}
	if len(result.objectBSSBases) != len(ledger.bssBases) {
		return fmt.Errorf("normal-stack candidate: private NOBITS map changed")
	}
	for object, base := range ledger.bssBases {
		if current, ok := result.objectBSSBases[object]; !ok || current != base {
			return fmt.Errorf("normal-stack candidate: private NOBITS placement changed")
		}
	}
	wire, err := json.Marshal(result)
	if err != nil || sha256.Sum256(wire) != ledger.finalSHA ||
		!bytes.Equal(wire, ledger.finalWire) {
		return fmt.Errorf("normal-stack candidate: immutable final linked image changed")
	}
	return nil
}

// KernelNormalStackOriginCandidateSourcesV2 names retained constructor inputs.
// FullMemory and MemoryService are constructor inputs, not separate linked
// objects. OrdinaryProvider is the only linked Memory composite in this
// candidate. The separate V5 corrected RTM provider is not part of this API.
type KernelNormalStackOriginCandidateSourcesV2 struct {
	FullMemory, MemoryService, OrdinaryProvider *tobj.Object
	KernelCore, KernelNativeIO                  *tobj.Object
	Governor, Generation, Stage, Origin         *tobj.Object
}

type kernelNormalStackSymbolV2 struct {
	object *tobj.Object
	symbol tobj.Symbol
	place  p68ObjectPlacementV3
}

// InspectKernelNormalStackOriginCandidateV2 checks retained constructor wires,
// ordinary-link placement, final image bytes, and every relocation field in
// the new candidate bodies and appended Memory service. It grants no RTM,
// P68, privileged-site, ELF, or reactor-launch authority.
func InspectKernelNormalStackOriginCandidateV2(
	result *Result, sources KernelNormalStackOriginCandidateSourcesV2,
) error {
	if result == nil || result.normalStackOriginLedgerV2 == nil {
		return fmt.Errorf("normal-stack candidate: explicit ordinary placement is absent")
	}
	ledger := result.normalStackOriginLedgerV2
	if err := ledger.validateCurrent(result); err != nil {
		return err
	}
	linked := []*tobj.Object{sources.OrdinaryProvider, sources.KernelCore,
		sources.KernelNativeIO, sources.Governor, sources.Generation,
		sources.Stage, sources.Origin}
	seen := make(map[*tobj.Object]struct{}, len(linked))
	for _, object := range linked {
		if object == nil {
			return fmt.Errorf("normal-stack candidate: required constructor is absent")
		}
		if _, duplicate := seen[object]; duplicate {
			return fmt.Errorf("normal-stack candidate: retained constructors alias")
		}
		seen[object] = struct{}{}
	}
	for _, item := range []struct {
		object *tobj.Object
		wire   string
		label  string
	}{
		{sources.KernelCore, kernelNormalCoreWireV2, "Kernel core"},
		{sources.KernelNativeIO, kernelNormalNativeIOWireV2, "Kernel native IO"},
		{sources.Governor, kernelNormalGovernorWireV2, "governor"},
		{sources.Generation, kernelNormalGenerationWireV2, "generation"},
	} {
		if err := kernelNormalStackPinWireV2(item.object, item.wire, item.label); err != nil {
			return err
		}
	}
	if err := trustedunits.ValidateKernelNormalStackStageCandidateV1(sources.Stage); err != nil {
		return fmt.Errorf("normal-stack candidate: stage constructor: %w", err)
	}
	if err := trustedunits.ValidateKernelNormalStackOriginStageCandidateV2(
		sources.Origin,
	); err != nil {
		return fmt.Errorf("normal-stack candidate: origin constructor: %w", err)
	}
	wantProvider, err := trustedunits.BuildKernelNormalStackOrdinaryProviderCandidateV2(
		sources.FullMemory, sources.MemoryService)
	if err != nil {
		return fmt.Errorf("normal-stack candidate: Memory constructor: %w", err)
	}
	wantWire, err := tobj.MarshalObject(wantProvider)
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(sources.OrdinaryProvider)
	if err != nil || !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("normal-stack candidate: canonical ordinary provider wire changed")
	}
	if result.hasPrivateMemrtRoot || result.privateMemrtRootDataOffset != 0 {
		return fmt.Errorf("normal-stack candidate: ordinary provider acquired a private root")
	}
	placements := make(map[*tobj.Object]p68ObjectPlacementV3, len(linked))
	for _, object := range linked {
		place, err := ledger.placement.placementForV3(object)
		if err != nil {
			return fmt.Errorf("normal-stack candidate: retained constructor: %w", err)
		}
		placements[object] = place
		if err := p68MatchFinalCodeV2(result, object, uint64(place.codeBase)); err != nil ||
			!p68ExactSectionBytesV3(result.RData, place.rdataBase, object.RData) ||
			!p68ExactSectionBytesV3(result.Data, place.dataBase, object.Data) {
			return fmt.Errorf("normal-stack candidate: final constructor section changed")
		}
	}
	symbols := make(map[string]kernelNormalStackSymbolV2)
	for _, object := range linked {
		for _, symbol := range object.Symbols {
			if _, duplicate := symbols[symbol.Name]; duplicate {
				return fmt.Errorf("normal-stack candidate: source symbol aliases another constructor")
			}
			symbols[symbol.Name] = kernelNormalStackSymbolV2{object, symbol, placements[object]}
		}
	}
	for _, object := range linked[3:] {
		if err := kernelNormalStackReplayCodeV2(result, object, placements[object],
			0, len(object.Code), symbols); err != nil {
			return err
		}
	}
	provider := sources.OrdinaryProvider
	service := sources.MemoryService
	codeSuffix := len(provider.Code) - len(service.Code)
	if codeSuffix < 0 || !bytes.Equal(provider.Code[codeSuffix:], service.Code) {
		return fmt.Errorf("normal-stack candidate: Memory service Code suffix changed")
	}
	return kernelNormalStackReplayCodeV2(result, provider, placements[provider],
		codeSuffix, len(provider.Code), symbols)
}

func kernelNormalStackPinWireV2(object *tobj.Object, want, label string) error {
	if object == nil {
		return fmt.Errorf("normal-stack candidate: %s is absent", label)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(wire)) != want {
		return fmt.Errorf("normal-stack candidate: %s constructor wire changed", label)
	}
	return nil
}

func kernelNormalStackReplayCodeV2(
	result *Result, object *tobj.Object, place p68ObjectPlacementV3,
	from, to int, symbols map[string]kernelNormalStackSymbolV2,
) error {
	if from < 0 || to > len(object.Code) || from >= to {
		return fmt.Errorf("normal-stack candidate: relocation source extent is invalid")
	}
	expectedData := make(map[int]int)
	expectedBSS := make(map[int]int)
	count := 0
	for _, reloc := range object.Relocs {
		field := int(reloc.At)
		if field < from || field >= to {
			continue
		}
		count++
		at := place.codeBase + field
		if field+4 > to || at < 1 || at+4 > len(result.Text) ||
			binary.LittleEndian.Uint32(object.Code[field:field+4]) != 0 {
			return fmt.Errorf("normal-stack candidate: relocation field is not bounded and zero")
		}
		switch reloc.Kind {
		case tobj.RelocCallRel32:
			target, ok := symbols[reloc.Name]
			if !ok || target.symbol.Section != tobj.SymbolSectionCodeV1 ||
				reloc.Addend != 0 || field < 1 || object.Code[field-1] != 0xe8 ||
				result.Text[at-1] != 0xe8 {
				return fmt.Errorf("normal-stack candidate: CALL source or constructor target changed")
			}
			want := target.place.codeBase + int(target.symbol.Offset)
			decoded := int64(at) + 4 + int64(int32(binary.LittleEndian.Uint32(result.Text[at:at+4])))
			if result.Symbols[reloc.Name] != want || decoded != int64(want) {
				return fmt.Errorf("normal-stack candidate: final CALL does not reach its retained target")
			}
		case tobj.RelocDataDisp32:
			want := place.dataBase + int(reloc.Addend)
			if reloc.Name == "" && uint64(reloc.Addend) >= uint64(len(object.Data)) {
				return fmt.Errorf("normal-stack candidate: own Data target exceeds constructor")
			}
			if reloc.Name != "" {
				target, ok := symbols[reloc.Name]
				if !ok || target.symbol.Section != tobj.SymbolSectionDataV1 ||
					uint64(target.symbol.Offset)+uint64(reloc.Addend) >= uint64(len(target.object.Data)) {
					return fmt.Errorf("normal-stack candidate: Data source target is not retained")
				}
				want = target.place.dataBase + int(target.symbol.Offset) + int(reloc.Addend)
			}
			placed, present := result.DataSymbols[reloc.Name]
			if want < 0 || want >= len(result.Data) ||
				binary.LittleEndian.Uint32(result.Text[at:at+4]) != 0 ||
				(reloc.Name != "" && (!present || placed+int(reloc.Addend) != want)) {
				return fmt.Errorf("normal-stack candidate: Data LEA target changed")
			}
			if _, duplicate := expectedData[at]; duplicate {
				return fmt.Errorf("normal-stack candidate: duplicate Data LEA")
			}
			expectedData[at] = want
		case tobj.RelocBSSDisp32:
			want := place.bssBase + int(reloc.Addend)
			if reloc.Name != "" || place.bssBase < 0 ||
				uint64(reloc.Addend) >= uint64(object.BSSBytes) || want >= result.BSSSize ||
				binary.LittleEndian.Uint32(result.Text[at:at+4]) != 0 {
				return fmt.Errorf("normal-stack candidate: lifecycle NOBITS target changed")
			}
			if _, duplicate := expectedBSS[at]; duplicate {
				return fmt.Errorf("normal-stack candidate: duplicate lifecycle LEA")
			}
			expectedBSS[at] = want
		default:
			return fmt.Errorf("normal-stack candidate: new-body relocation kind is unsupported")
		}
	}
	if count == 0 {
		return fmt.Errorf("normal-stack candidate: constructor has no relocation edges")
	}
	seenData := make(map[int]bool)
	for _, reloc := range result.DataRelocs {
		if !p68InSectionV3(reloc.At, place.codeBase+from, to-from) {
			continue
		}
		want, ok := expectedData[reloc.At]
		if !ok || seenData[reloc.At] || reloc.TargetOff != want {
			return fmt.Errorf("normal-stack candidate: final Data edge changed")
		}
		seenData[reloc.At] = true
	}
	seenBSS := make(map[int]bool)
	for _, reloc := range result.BSSRelocs {
		if !p68InSectionV3(reloc.At, place.codeBase+from, to-from) {
			continue
		}
		want, ok := expectedBSS[reloc.At]
		if !ok || seenBSS[reloc.At] || reloc.TargetOff != want {
			return fmt.Errorf("normal-stack candidate: final lifecycle edge changed")
		}
		seenBSS[reloc.At] = true
	}
	if len(seenData) != len(expectedData) || len(seenBSS) != len(expectedBSS) {
		return fmt.Errorf("normal-stack candidate: final deferred edge inventory is incomplete")
	}
	return nil
}
