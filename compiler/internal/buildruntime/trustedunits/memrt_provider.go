package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const runtimeTrustedMemrtControlDiagnosticV1 = "memrt_lifecycle_control_error\n"

const runtimeTrustedMemrtRootLoadBytesV1 = runtimeabi.MemoryRuntimePrivateProcessRootLoadBytesV1

const (
	runtimeTrustedMemrtRootBytesV1                = 16_384
	runtimeTrustedMemrtAuthorityArenaOffsetV1     = 11_736
	runtimeTrustedMemrtAuthorityArenaBytesV1      = 4_194_304
	runtimeTrustedShutdownStackBytesV1            = 120
	runtimeTrustedShutdownManifestDigestOffsetV1  = 0
	runtimeTrustedShutdownPlanDigestOffsetV1      = 32
	runtimeTrustedShutdownTimespecOffsetV1        = 64
	runtimeTrustedShutdownRootOffsetV1            = 80
	runtimeTrustedShutdownRootSlotOffsetV1        = 88
	runtimeTrustedShutdownDeadlineOffsetV1        = 96
	runtimeTrustedShutdownTargetStageOffsetV1     = 104
	runtimeTrustedShutdownBatchSuccessOffsetV1    = 108
	runtimeTrustedShutdownProductiveBatchOffsetV1 = 112
	runtimeTrustedShutdownFailureCountOffsetV1    = 116
	runtimeTrustedBootstrapValidationStackBytesV1 = 64
	runtimeTrustedBootstrapValidationDigestV1     = 0
	runtimeTrustedBootstrapValidationOutputV1     = 32
)

const (
	runtimeTrustedMemrtControlUnclaimedV1         uint64 = 0
	runtimeTrustedMemrtControlClaimingV1          uint64 = 1<<16 | 1<<8 | 1
	runtimeTrustedMemrtControlInitializingV1      uint64 = 1<<16 | 2<<8 | 2
	runtimeTrustedMemrtControlActiveV1            uint64 = 1<<16 | 3
	runtimeTrustedMemrtControlQuiescingV1         uint64 = 1<<16 | 1<<8 | 4
	runtimeTrustedMemrtControlFreezingV1          uint64 = 1<<16 | 1<<8 | 5
	runtimeTrustedMemrtControlFrozenV1            uint64 = 1<<16 | 1<<8 | 6
	runtimeTrustedMemrtControlMemrtTeardownV1     uint64 = 1<<16 | 2<<8 | 7
	runtimeTrustedMemrtControlRootCommitV1        uint64 = 1<<16 | 2<<8 | 8
	runtimeTrustedMemrtControlRootGoneV1          uint64 = 1<<16 | 1<<8 | 9
	runtimeTrustedMemrtControlExternalTeardownV1  uint64 = 1<<16 | 1<<8 | 10
	runtimeTrustedMemrtControlEvidenceV1          uint64 = 1<<16 | 3<<8 | 11
	runtimeTrustedMemrtControlSealedV1            uint64 = 1<<16 | 12
	runtimeTrustedMemrtControlInitializationAbort uint64 = 1<<16 | 13
)

type runtimeTrustedMemrtInsertionV1 struct {
	offset              uint32
	code                []byte
	diagnosticPatchAt   uint32
	rootSlotPatchAt     []uint32
	sites               []RuntimeTrustedSiteV1
	newInstructionStart uint32
}

type runtimeTrustedMemrtDispatcherV1 struct {
	code                []byte
	initCallPatchAt     uint32
	shutdownCallPatchAt uint32
	trimCallPatchAt     uint32
	diagnosticPatchAt   uint32
}

type runtimeTrustedGatePatchV1 struct {
	at    int
	label string
}

type runtimeTrustedGateEmitterV1 struct {
	code            []byte
	labels          map[string]int
	patches         []runtimeTrustedGatePatchV1
	rootSlotPatchAt []uint32
	sites           []RuntimeTrustedSiteV1
	actorTaskV2     bool
}

func buildRuntimeTrustedMemrtProviderWithActorTaskV2(
	profile uint32,
	provider *tobj.Object,
	codePrefix []byte,
	sites []RuntimeTrustedSiteV1,
	freezeRootSlotPatchAt []uint32,
	requirements *tobj.ObjectRequirementProfileV1,
	unit *RuntimeTrustedUnitV1,
	actorTaskV2 bool,
) (
	[]byte,
	[]byte,
	[]byte,
	[]tobj.Symbol,
	[]tobj.Reloc,
	[]RuntimeTrustedSiteV1,
	[]RuntimeTrustedClosedTargetV1,
	error,
) {
	if provider == nil || requirements == nil || unit == nil {
		return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
			"runtime trusted memrt provider is absent",
		)
	}

	data := append([]byte(nil), provider.Data...)
	diagnosticOffset := uint32(len(data))
	data = append(data, runtimeTrustedMemrtControlDiagnosticV1...)
	diagnosticName := runtimeTrustedMemrtDataTargetNameV1(diagnosticOffset)

	providerCodeSource := append([]byte(nil), provider.Code...)
	if err := rewriteRuntimeTrustedMemrtRootLoadsV1(providerCodeSource, provider.Relocs); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}
	insertions := make(
		[]runtimeTrustedMemrtInsertionV1,
		0,
		len(runtimeabi.MemoryRuntimeV2SymbolContracts()),
	)
	for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
		var source *tobj.Symbol
		for index := range provider.Symbols {
			if provider.Symbols[index].Name == contract.Name {
				source = &provider.Symbols[index]
				break
			}
		}
		if source == nil {
			return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
				"runtime trusted memrt provider omits %q",
				contract.Name,
			)
		}
		gate, diagnosticPatchAt, rootSlotPatchAt, gateSites, err :=
			buildRuntimeTrustedMemrtGateWithActorTaskV2(contract, profile, actorTaskV2)
		if err != nil {
			return nil, nil, nil, nil, nil, nil, nil, err
		}
		insertions = append(insertions, runtimeTrustedMemrtInsertionV1{
			offset: source.Offset, code: gate, diagnosticPatchAt: diagnosticPatchAt,
			rootSlotPatchAt: rootSlotPatchAt, sites: gateSites,
		})
	}
	sort.Slice(insertions, func(left, right int) bool {
		return insertions[left].offset < insertions[right].offset
	})
	for index := 1; index < len(insertions); index++ {
		if insertions[index-1].offset == insertions[index].offset {
			return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
				"runtime trusted memrt provider has overlapping entry offsets",
			)
		}
	}

	code := append([]byte(nil), codePrefix...)
	for len(code)%16 != 0 {
		code = append(code, 0)
	}
	providerCodeBase := uint32(len(code))
	providerCode, insertions, err := insertRuntimeTrustedMemrtGatesV1(
		providerCodeSource,
		insertions,
	)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}
	for len(providerCode)%16 != 0 {
		providerCode = append(providerCode, 0)
	}
	providerEntryOffset := uint32(len(providerCode))
	dispatcher, err := buildRuntimeTrustedMemrtDispatcherWithActorTaskV2(actorTaskV2)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}
	providerCode = append(providerCode, dispatcher.code...)
	code = append(code, providerCode...)

	symbols := make([]tobj.Symbol, 0, len(provider.Symbols)+22)
	entryContract, entryCallABI := runtimeTrustedProviderEntryDigestsV1()
	symbols = append(symbols, tobj.Symbol{
		Name: "__rtm_memrt_provider_entry_v1", Section: tobj.SymbolSectionCodeV1,
		Offset:       providerCodeBase + providerEntryOffset,
		HasSignature: true, ParamSlots: 2, ReturnSlots: 1,
		HasContractDigest: true, ContractDigest: entryContract,
		HasCallABIDigest: true, CallABIDigest: entryCallABI,
	})
	providerSymbols := make(map[string]tobj.Symbol, len(provider.Symbols))
	for _, source := range provider.Symbols {
		symbol := source
		if insertion, ok := runtimeTrustedMemrtInsertionForOffsetV1(insertions, source.Offset); ok {
			symbol.Offset = providerCodeBase + insertion.newInstructionStart
		} else {
			symbol.Offset = providerCodeBase + shiftRuntimeTrustedMemrtOffsetV1(
				insertions,
				source.Offset,
				false,
			)
		}
		if symbol.Section == tobj.SymbolSectionCodeV1 && symbol.HasSignature {
			symbol.HasCallABIDigest = true
			symbol.CallABIDigest = runtimeTrustedMemrtSymbolCallABIDigestV1(symbol)
		}
		providerSymbols[symbol.Name] = symbol
		symbols = append(symbols, symbol)
	}
	freezeSymbol, ok := providerSymbols[runtimeabi.MemoryRuntimeFreezeTeardownPlanV5Symbol]
	if !ok || freezeSymbol.Section != tobj.SymbolSectionCodeV1 {
		return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
			"runtime trusted memrt provider omits %q",
			runtimeabi.MemoryRuntimeFreezeTeardownPlanV5Symbol,
		)
	}
	unit.FreezeHelperCodeOffset = uint64(freezeSymbol.Offset)

	dataTargets := make(map[uint32]string)
	relocs := make(
		[]tobj.Reloc,
		0,
		len(provider.Relocs)+len(insertions)+len(freezeRootSlotPatchAt)+4,
	)
	for _, patchAt := range freezeRootSlotPatchAt {
		if patchAt+4 > providerCodeBase {
			return nil, nil, nil, nil, nil, nil, nil,
				fmt.Errorf("runtime trusted freeze root-slot patch is out of range")
		}
		relocs = append(relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   patchAt,
			Name: runtimeTrustedMemrtDataTargetNameV1(0),
		})
		dataTargets[0] = runtimeTrustedMemrtDataTargetNameV1(0)
	}
	rdataTargets := make(map[uint32]string)
	regionSites := make([]RuntimeTrustedSiteV1, 0, 32)
	internalCalls := make([]runtimeTrustedMemrtInternalCallV1, 0, 64)
	definedSymbols := make(map[string]tobj.Symbol, len(provider.Symbols))
	for _, symbol := range provider.Symbols {
		definedSymbols[symbol.Name] = symbol
	}
	for _, source := range provider.Relocs {
		at := providerCodeBase + shiftRuntimeTrustedMemrtOffsetV1(insertions, source.At, true)
		if uint64(at)+4 > uint64(len(code)) {
			return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
				"runtime trusted memrt provider relocation at %d is out of range",
				source.At,
			)
		}
		switch {
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "":
			if source.Addend >= uint32(len(provider.Data)) {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
					"runtime trusted memrt provider data target is out of range",
				)
			}
			name := runtimeTrustedMemrtDataTargetNameV1(source.Addend)
			dataTargets[source.Addend] = name
			relocs = append(relocs, tobj.Reloc{Kind: source.Kind, At: at, Name: name})
		case source.Kind == tobj.RelocRDataDisp32 && source.Name == "" &&
			runtimeTrustedMemrtIsRecordLoadV1(code, at, source.Addend):
			// The lifecycle profile and the teardown configuration are link-time
			// records with one copy each. The provider reads them through
			// `lea r11`, so the reference leaves its object as a privileged site
			// into the record the linker filled rather than a second image.
			site, err := runtimeTrustedMemrtRecordSiteV1(code, at, source.Addend)
			if err != nil {
				return nil, nil, nil, nil, nil, nil, nil, err
			}
			regionSites = append(regionSites, site)
		case source.Kind == tobj.RelocRDataDisp32 && source.Name == "":
			// The provider's read-only tables travel with it. Naming each one
			// turns an anonymous section-relative displacement into a declared
			// closed target, which is the only form the trusted lane admits.
			if source.Addend >= uint32(len(provider.RData)) {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
					"runtime trusted memrt provider rdata target is out of range",
				)
			}
			name := runtimeTrustedMemrtRDataTargetNameV1(source.Addend)
			rdataTargets[source.Addend] = name
			relocs = append(relocs, tobj.Reloc{Kind: source.Kind, At: at, Name: name})
		case source.Kind == tobj.RelocBSSDisp32 && source.Name == "":
			// The lifecycle regions are not part of the unit: the linker
			// synthesizes them and patches each declared site. The provider
			// reaches them through `lea r11`, so the NOBITS relocation becomes a
			// privileged site and leaves the object.
			site, err := runtimeTrustedMemrtLifecycleSiteV1(code, at, source.Addend)
			if err != nil {
				return nil, nil, nil, nil, nil, nil, nil, err
			}
			regionSites = append(regionSites, site)
		case source.Kind == tobj.RelocCallRel32 && source.Name != "":
			// A call the provider resolves inside itself never reaches the
			// linker: both ends are already placed in this unit's Code, so the
			// producer patches the displacement and the relocation disappears
			// instead of demanding a closed target for a private helper.
			target, ok := definedSymbols[source.Name]
			if !ok || target.Section != tobj.SymbolSectionCodeV1 {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
					"runtime trusted memrt provider call target %q is not local code",
					source.Name,
				)
			}
			internalCalls = append(internalCalls, runtimeTrustedMemrtInternalCallV1{
				at: at,
				target: providerCodeBase + shiftRuntimeTrustedMemrtOffsetV1(
					insertions,
					target.Offset,
					true,
				),
			})
		default:
			return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
				"runtime trusted memrt provider has unsupported relocation kind=%d name=%q",
				source.Kind,
				source.Name,
			)
		}
	}
	for _, call := range internalCalls {
		binary.LittleEndian.PutUint32(
			code[call.at:call.at+4],
			call.target-(call.at+4),
		)
	}
	dataTargets[diagnosticOffset] = diagnosticName
	relocs = append(relocs,
		tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   providerCodeBase + providerEntryOffset + dispatcher.initCallPatchAt,
			Name: runtimeabi.MemoryRuntimeInitV2Symbol,
		},
		tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   providerCodeBase + providerEntryOffset + dispatcher.shutdownCallPatchAt,
			Name: runtimeabi.MemoryRuntimeShutdownV2Symbol,
		},
		tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   providerCodeBase + providerEntryOffset + dispatcher.trimCallPatchAt,
			Name: runtimeabi.MemoryRuntimeTrimV2Symbol,
		},
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   providerCodeBase + providerEntryOffset + dispatcher.diagnosticPatchAt,
			Name: diagnosticName,
		},
	)
	for _, insertion := range insertions {
		relocs = append(relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   providerCodeBase + insertion.newInstructionStart + insertion.diagnosticPatchAt,
			Name: diagnosticName,
		})
		sites = append(sites, RuntimeTrustedSiteV1{
			SiteOrdinal: uint32(len(sites)), PatchKind: RuntimeTrustedPatchLEAR11V1,
			InstructionOffset: uint64(providerCodeBase + insertion.newInstructionStart),
			PatchOffset:       uint64(providerCodeBase + insertion.newInstructionStart + 3),
			PatchWidth:        4, TargetKind: 3, TargetOffset: 0,
			InstructionBytes: 7, DisplacementOffset: 3,
			AccessClass: 3, AccessBytes: 8,
		})
		for _, patchAt := range insertion.rootSlotPatchAt {
			relocs = append(relocs, tobj.Reloc{
				Kind: tobj.RelocDataDisp32,
				At:   providerCodeBase + insertion.newInstructionStart + patchAt,
				Name: runtimeTrustedMemrtDataTargetNameV1(0),
			})
		}
		for _, gateSite := range insertion.sites {
			gateSite.SiteOrdinal = uint32(len(sites))
			gateSite.InstructionOffset += uint64(providerCodeBase + insertion.newInstructionStart)
			gateSite.PatchOffset += uint64(providerCodeBase + insertion.newInstructionStart)
			sites = append(sites, gateSite)
		}
	}

	sites = append(sites, regionSites...)
	// The manifest partitions sites per entry in strictly ascending patch order,
	// so the producer publishes one canonical order regardless of the order the
	// freeze helper, the gates and the provider's own region loads were built in.
	sort.Slice(sites, func(left, right int) bool {
		return sites[left].PatchOffset < sites[right].PatchOffset
	})
	for index := range sites {
		sites[index].SiteOrdinal = uint32(index)
	}
	for index := 1; index < len(sites); index++ {
		if sites[index].PatchOffset <
			sites[index-1].PatchOffset+uint64(sites[index-1].PatchWidth) {
			return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf(
				"runtime trusted memrt provider privileged sites overlap at %d",
				sites[index].PatchOffset,
			)
		}
	}

	offsets := make([]uint32, 0, len(dataTargets))
	for offset := range dataTargets {
		offsets = append(offsets, offset)
	}
	sort.Slice(offsets, func(left, right int) bool { return offsets[left] < offsets[right] })
	rdataOffsets := make([]uint32, 0, len(rdataTargets))
	for offset := range rdataTargets {
		rdataOffsets = append(rdataOffsets, offset)
	}
	sort.Slice(rdataOffsets, func(left, right int) bool {
		return rdataOffsets[left] < rdataOffsets[right]
	})
	closed := make([]RuntimeTrustedClosedTargetV1, 0, len(offsets)+len(rdataOffsets)+2)
	for _, name := range []string{
		runtimeabi.MemoryRuntimeInitV2Symbol,
		runtimeabi.MemoryRuntimeShutdownV2Symbol,
		runtimeabi.MemoryRuntimeTrimV2Symbol,
	} {
		symbol, ok := providerSymbols[name]
		if !ok || !symbol.HasContractDigest || !symbol.HasCallABIDigest {
			return nil, nil, nil, nil, nil, nil, nil,
				fmt.Errorf(
					"runtime trusted memrt dispatcher target %q lacks exact call identity",
					name,
				)
		}
		closed = append(closed, RuntimeTrustedClosedTargetV1{
			Namespace: 1, RelocKindMask: 1, Name: name, UseMask: 1,
			ContractDigest: symbol.ContractDigest, CallABIDigest: symbol.CallABIDigest,
		})
	}
	for _, offset := range offsets {
		name := dataTargets[offset]
		symbols = append(symbols, tobj.Symbol{
			Name: name, Section: tobj.SymbolSectionDataV1, Offset: offset,
		})
		closed = append(closed, RuntimeTrustedClosedTargetV1{
			Namespace: 1, RelocKindMask: 1 << 7, Name: name, UseMask: 4,
		})
	}
	for _, offset := range rdataOffsets {
		name := rdataTargets[offset]
		symbols = append(symbols, tobj.Symbol{
			Name: name, Section: tobj.SymbolSectionRDataV1, Offset: offset,
		})
		closed = append(closed, RuntimeTrustedClosedTargetV1{
			Namespace: 1, RelocKindMask: 1 << 6, Name: name, UseMask: 4,
		})
	}
	sortRuntimeTrustedClosedTargetsV1(closed)
	return code, append([]byte(nil), provider.RData...), data, symbols, relocs, sites, closed, nil
}

func buildRuntimeTrustedMemrtDispatcherV1() (runtimeTrustedMemrtDispatcherV1, error) {
	return buildRuntimeTrustedMemrtDispatcherWithActorTaskV2(false)
}

func buildRuntimeTrustedMemrtDispatcherWithActorTaskV2(
	actorTaskV2 bool,
) (runtimeTrustedMemrtDispatcherV1, error) {
	emitter := runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	// Internal ABI: operation 1 initializes through out_binding16 in rsi;
	// operation 2 performs the already-authorized frozen shutdown handoff;
	// operation 3 performs the one final ACTIVE trim.
	emitter.code = append(emitter.code, 0x83, 0xff, 0x01) // cmp edi,1
	emitter.je("init")
	emitter.code = append(emitter.code, 0x83, 0xff, 0x02) // cmp edi,2
	if actorTaskV2 {
		emitter.je("fatal") // no Actor terminal proof or private shutdown authority
	} else {
		emitter.je("shutdown")
	}
	emitter.code = append(emitter.code, 0x83, 0xff, 0x03) // cmp edi,3
	emitter.je("trim")
	emitter.label("fatal")
	diagnosticPatchAt := uint32(emitter.appendFatalV1())
	emitter.label("init")
	emitter.code = append(emitter.code, 0x48, 0x89, 0xf7)             // mov rdi,rsi
	emitter.code = append(emitter.code, 0x48, 0x83, 0xec, 0x08, 0xe8) // align; call init
	initCallPatchAt := uint32(len(emitter.code))
	emitter.code = append(emitter.code, 0, 0, 0, 0)
	emitter.code = append(emitter.code, 0x48, 0x83, 0xc4, 0x08, 0xc3)
	emitter.label("trim")
	emitter.code = append(emitter.code, 0x48, 0x83, 0xec, 0x08, 0xe8) // align; call trim
	trimCallPatchAt := uint32(len(emitter.code))
	emitter.code = append(emitter.code, 0, 0, 0, 0)
	emitter.code = append(emitter.code, 0x48, 0x83, 0xc4, 0x08, 0xc3)
	emitter.label("shutdown")
	emitter.code = append(emitter.code, 0x48, 0x83, 0xec, 0x08, 0xe8) // align; call shutdown
	shutdownCallPatchAt := uint32(len(emitter.code))
	emitter.code = append(emitter.code, 0, 0, 0, 0)
	emitter.code = append(emitter.code, 0x48, 0x83, 0xc4, 0x08, 0xc3)
	if err := emitter.patch(); err != nil {
		return runtimeTrustedMemrtDispatcherV1{}, err
	}
	return runtimeTrustedMemrtDispatcherV1{
		code:                emitter.code,
		initCallPatchAt:     initCallPatchAt,
		shutdownCallPatchAt: shutdownCallPatchAt,
		trimCallPatchAt:     trimCallPatchAt,
		diagnosticPatchAt:   diagnosticPatchAt,
	}, nil
}

func rewriteRuntimeTrustedMemrtRootLoadsV1(code []byte, relocs []tobj.Reloc) error {
	want := runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()
	rootLoads := 0
	for _, reloc := range relocs {
		if reloc.Kind != tobj.RelocDataDisp32 || reloc.Name != "" || reloc.Addend != 0 {
			continue
		}
		start := int(reloc.At) - 3
		end := start + runtimeTrustedMemrtRootLoadBytesV1
		if start < 0 || end > len(code) || !bytes.Equal(code[start:end], want) {
			return fmt.Errorf("runtime trusted memrt root load at %d is not canonical", reloc.At)
		}
		replacement := make([]byte, runtimeTrustedMemrtRootLoadBytesV1)
		copy(replacement, []byte{0x48, 0x8b, 0x3d, 0, 0, 0, 0}) // mov rdi,[rip+root_slot]
		for index := 7; index < len(replacement); index++ {
			replacement[index] = 0x90
		}
		copy(code[start:end], replacement)
		rootLoads++
	}
	if rootLoads == 0 {
		return fmt.Errorf("runtime trusted memrt provider has no private root loads")
	}
	return nil
}

func insertRuntimeTrustedMemrtGatesV1(
	source []byte,
	insertions []runtimeTrustedMemrtInsertionV1,
) ([]byte, []runtimeTrustedMemrtInsertionV1, error) {
	result := make([]byte, 0, len(source)+len(insertions)*128)
	cursor := uint32(0)
	for index := range insertions {
		insertion := &insertions[index]
		if insertion.offset < cursor || insertion.offset >= uint32(len(source)) {
			return nil, nil, fmt.Errorf("runtime trusted memrt entry offset is out of range")
		}
		result = append(result, source[cursor:insertion.offset]...)
		insertion.newInstructionStart = uint32(len(result))
		result = append(result, insertion.code...)
		cursor = insertion.offset
	}
	result = append(result, source[cursor:]...)
	return result, insertions, nil
}

func runtimeTrustedMemrtInsertionForOffsetV1(
	insertions []runtimeTrustedMemrtInsertionV1,
	offset uint32,
) (runtimeTrustedMemrtInsertionV1, bool) {
	for _, insertion := range insertions {
		if insertion.offset == offset {
			return insertion, true
		}
	}
	return runtimeTrustedMemrtInsertionV1{}, false
}

func shiftRuntimeTrustedMemrtOffsetV1(
	insertions []runtimeTrustedMemrtInsertionV1,
	offset uint32,
	includeEqual bool,
) uint32 {
	shifted := uint64(offset)
	for _, insertion := range insertions {
		if insertion.offset > offset || (!includeEqual && insertion.offset == offset) {
			break
		}
		shifted += uint64(len(insertion.code))
	}
	if shifted > uint64(^uint32(0)) {
		panic("runtime trusted memrt code offset overflow")
	}
	return uint32(shifted)
}

func buildRuntimeTrustedMemrtGateV1(
	contract runtimeabi.MemoryRuntimeV2SymbolContract,
	profile uint32,
) ([]byte, uint32, []uint32, []RuntimeTrustedSiteV1, error) {
	return buildRuntimeTrustedMemrtGateWithActorTaskV2(contract, profile, false)
}

func buildRuntimeTrustedMemrtGateWithActorTaskV2(
	contract runtimeabi.MemoryRuntimeV2SymbolContract,
	profile uint32,
	actorTaskV2 bool,
) ([]byte, uint32, []uint32, []RuntimeTrustedSiteV1, error) {
	emitter := runtimeTrustedGateEmitterV1{
		labels: make(map[string]int), actorTaskV2: actorTaskV2,
	}
	emitter.code = append(emitter.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0) // lea r11,[rip+authority]
	emitter.code = append(emitter.code, 0x4d, 0x8b, 0x13)             // mov r10,[r11]
	if contract.Name == runtimeabi.MemoryRuntimeInitV2Symbol {
		return buildRuntimeTrustedMemrtInitGateV1(emitter, contract, profile)
	}
	if contract.Name == runtimeabi.MemoryRuntimeShutdownV2Symbol {
		return buildRuntimeTrustedMemrtShutdownGateV1(emitter, contract)
	}

	allowed := []uint64{runtimeTrustedMemrtControlActiveV1}
	notInitialized := []uint64{runtimeTrustedMemrtControlUnclaimedV1}
	shutdown := []uint64{
		runtimeTrustedMemrtControlQuiescingV1,
		runtimeTrustedMemrtControlFreezingV1,
		runtimeTrustedMemrtControlFrozenV1,
		runtimeTrustedMemrtControlMemrtTeardownV1,
		runtimeTrustedMemrtControlRootCommitV1,
		runtimeTrustedMemrtControlRootGoneV1,
		runtimeTrustedMemrtControlExternalTeardownV1,
		runtimeTrustedMemrtControlEvidenceV1,
		runtimeTrustedMemrtControlSealedV1,
		runtimeTrustedMemrtControlInitializationAbort,
	}
	for _, word := range allowed {
		emitter.cmpR10Imm32(word)
		emitter.je("success")
	}
	for _, word := range notInitialized {
		emitter.cmpR10Imm32(word)
		emitter.je("not_initialized")
	}
	for _, word := range shutdown {
		emitter.cmpR10Imm32(word)
		emitter.je("shut_down")
	}

	emitter.label("fatal")
	diagnosticPatchAt := uint32(emitter.appendFatalV1())
	emitter.label("not_initialized")
	emitter.appendStatusReturnV1(contract, runtimeabi.MemoryRuntimeV2StatusNotInitialized, false)
	emitter.label("shut_down")
	emitter.appendStatusReturnV1(contract, runtimeabi.MemoryRuntimeV2StatusShutDown, true)
	emitter.label("success")
	if err := emitter.patch(); err != nil {
		return nil, 0, nil, nil, err
	}
	return emitter.code, diagnosticPatchAt, emitter.rootSlotPatchAt, emitter.sites, nil
}

func buildRuntimeTrustedMemrtInitGateV1(
	emitter runtimeTrustedGateEmitterV1,
	contract runtimeabi.MemoryRuntimeV2SymbolContract,
	profile uint32,
) ([]byte, uint32, []uint32, []RuntimeTrustedSiteV1, error) {
	var sha256Code []byte
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		var err error
		sha256Code, err = buildRuntimeTrustedSHA256V1()
		if err != nil {
			return nil, 0, nil, nil, err
		}
	}
	emitter.cmpR10Imm32(runtimeTrustedMemrtControlActiveV1)
	emitter.je("active_call")
	switch profile {
	case RuntimeTrustedProfileStandaloneV1:
		emitter.cmpR10Imm32(runtimeTrustedMemrtControlUnclaimedV1)
		emitter.je("standalone_claim")
		emitter.cmpR10Imm32(runtimeTrustedMemrtControlClaimingV1)
		emitter.je("standalone_handoff")
	case RuntimeTrustedProfileKernelCombinedV1:
		emitter.cmpR10Imm32(runtimeTrustedMemrtControlClaimingV1)
		emitter.je("combined_handoff")
	default:
		return nil, 0, nil, nil, fmt.Errorf(
			"runtime trusted memrt gate has unknown profile %d",
			profile,
		)
	}
	for _, word := range []uint64{
		runtimeTrustedMemrtControlQuiescingV1,
		runtimeTrustedMemrtControlFreezingV1,
		runtimeTrustedMemrtControlFrozenV1,
		runtimeTrustedMemrtControlMemrtTeardownV1,
		runtimeTrustedMemrtControlRootCommitV1,
		runtimeTrustedMemrtControlRootGoneV1,
		runtimeTrustedMemrtControlExternalTeardownV1,
		runtimeTrustedMemrtControlEvidenceV1,
		runtimeTrustedMemrtControlSealedV1,
		runtimeTrustedMemrtControlInitializationAbort,
	} {
		emitter.cmpR10Imm32(word)
		emitter.je("shut_down")
	}
	emitter.label("fatal")
	diagnosticPatchAt := uint32(emitter.appendFatalV1())
	emitter.label("shut_down")
	emitter.appendStatusReturnV1(contract, runtimeabi.MemoryRuntimeV2StatusShutDown, true)

	// The full Memory provider owns every control-word transition of the
	// initialization chain: UNCLAIMED -> CLAIMING -> INITIALIZING -> ACTIVE, and
	// the INITIALIZING -> CLAIMING and CLAIMING -> INIT_ABORTED unwinds. The gate
	// classifies the entry state, supplies the root mapping and the bootstrap
	// identity this profile requires, and reports the provider's own result.
	if profile == RuntimeTrustedProfileStandaloneV1 {
		emitter.label("standalone_claim")
		emitter.label("standalone_handoff")
		emitter.saveAuthorityV1()
		emitter.appendRequireBootstrapZeroV1()
		emitter.ensureRootMappingV1()
		emitter.call("provider_body")
		emitter.appendInitResultV1(profile)
	} else {
		emitter.label("combined_handoff")
		emitter.saveAuthorityV1()
		emitter.appendCombinedBootstrapValidationV1()
		emitter.ensureRootMappingV1()
		emitter.call("provider_body")
		emitter.appendInitResultV1(profile)
	}

	emitter.label("active_call")
	emitter.saveAuthorityV1()
	emitter.call("provider_body")
	emitter.restoreAuthorityAndReturnV1()
	if len(sha256Code) != 0 {
		emitter.label("init_sha256")
		emitter.code = append(emitter.code, sha256Code...)
	}
	emitter.label("provider_body")
	if err := emitter.patch(); err != nil {
		return nil, 0, nil, nil, err
	}
	return emitter.code, diagnosticPatchAt, emitter.rootSlotPatchAt, emitter.sites, nil
}

func buildRuntimeTrustedMemrtShutdownGateV1(
	emitter runtimeTrustedGateEmitterV1,
	contract runtimeabi.MemoryRuntimeV2SymbolContract,
) ([]byte, uint32, []uint32, []RuntimeTrustedSiteV1, error) {
	emitter.cmpR10Imm32(runtimeTrustedMemrtControlFrozenV1)
	emitter.je("shutdown_handoff")
	emitter.cmpR10Imm32(runtimeTrustedMemrtControlUnclaimedV1)
	emitter.je("not_initialized")
	for _, word := range []uint64{
		runtimeTrustedMemrtControlRootGoneV1,
		runtimeTrustedMemrtControlExternalTeardownV1,
		runtimeTrustedMemrtControlEvidenceV1,
		runtimeTrustedMemrtControlSealedV1,
		runtimeTrustedMemrtControlInitializationAbort,
	} {
		emitter.cmpR10Imm32(word)
		emitter.je("shut_down")
	}
	emitter.label("fatal")
	diagnosticPatchAt := uint32(emitter.appendFatalV1())
	emitter.label("not_initialized")
	emitter.appendStatusReturnV1(contract, runtimeabi.MemoryRuntimeV2StatusNotInitialized, false)
	emitter.label("shut_down")
	emitter.appendStatusReturnV1(contract, runtimeabi.MemoryRuntimeV2StatusShutDown, true)
	// The full Memory provider owns the teardown transaction: it takes
	// FROZEN -> TEARDOWN itself, replays its own plan and publishes the
	// terminal control word. The gate only authenticates the entry state and
	// hands the frozen process to it.
	emitter.label("shutdown_handoff")
	emitter.saveAuthorityV1()
	emitter.call("provider_body")
	emitter.restoreAuthorityAndReturnV1()
	emitter.label("provider_body")
	if err := emitter.patch(); err != nil {
		return nil, 0, nil, nil, err
	}
	return emitter.code, diagnosticPatchAt, emitter.rootSlotPatchAt, emitter.sites, nil
}

func (emitter *runtimeTrustedGateEmitterV1) cmpR10Imm32(word uint64) {
	if word > uint64(^uint32(0)) {
		panic("runtime trusted lifecycle word exceeds imm32")
	}
	emitter.code = append(emitter.code, 0x49, 0x81, 0xfa)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, uint32(word))
}

func (emitter *runtimeTrustedGateEmitterV1) je(label string) {
	emitter.code = append(emitter.code, 0x0f, 0x84, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) jne(label string) {
	emitter.code = append(emitter.code, 0x0f, 0x85, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) js(label string) {
	emitter.code = append(emitter.code, 0x0f, 0x88, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) jb(label string) {
	emitter.code = append(emitter.code, 0x0f, 0x82, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) ja(label string) {
	emitter.code = append(emitter.code, 0x0f, 0x87, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) jmp(label string) {
	emitter.code = append(emitter.code, 0xe9, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) call(label string) {
	emitter.code = append(emitter.code, 0xe8, 0, 0, 0, 0)
	emitter.patches = append(emitter.patches, runtimeTrustedGatePatchV1{
		at: len(emitter.code) - 4, label: label,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) label(name string) {
	if _, duplicate := emitter.labels[name]; duplicate {
		panic("duplicate runtime trusted gate label")
	}
	emitter.labels[name] = len(emitter.code)
}

func (emitter *runtimeTrustedGateEmitterV1) appendFatalV1() int {
	return emitter.appendFatalBytesV1(len(runtimeTrustedMemrtControlDiagnosticV1))
}

func (emitter *runtimeTrustedGateEmitterV1) appendFatalBytesV1(diagnosticBytes int) int {
	emitter.code = append(emitter.code, 0xb8, 1, 0, 0, 0) // SYS_write
	emitter.code = append(emitter.code, 0xbf, 2, 0, 0, 0) // stderr
	emitter.code = append(emitter.code, 0x48, 0x8d, 0x35, 0, 0, 0, 0)
	diagnosticPatchAt := len(emitter.code) - 4
	emitter.code = append(emitter.code, 0xba)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, uint32(diagnosticBytes))
	emitter.code = append(emitter.code, 0x0f, 0x05)
	emitter.code = append(emitter.code, 0xb8, 231, 0, 0, 0) // SYS_exit_group
	emitter.code = append(emitter.code, 0xbf, 70, 0, 0, 0)
	emitter.code = append(emitter.code, 0x0f, 0x05, 0x0f, 0x0b)
	return diagnosticPatchAt
}

func (emitter *runtimeTrustedGateEmitterV1) saveAuthorityV1() {
	emitter.code = append(emitter.code, 0x41, 0x54)       // push r12
	emitter.code = append(emitter.code, 0x4d, 0x89, 0xdc) // mov r12,r11
}

func (emitter *runtimeTrustedGateEmitterV1) controlCASV1(expected, desired uint64) {
	if expected > uint64(^uint32(0)) || desired > uint64(^uint32(0)) {
		panic("runtime trusted lifecycle word exceeds imm32")
	}
	emitter.code = append(emitter.code, 0xb8)
	emitter.code = binary.LittleEndian.AppendUint32(
		emitter.code,
		uint32(expected),
	) // mov eax,expected
	emitter.code = append(emitter.code, 0x41, 0xbb)
	emitter.code = binary.LittleEndian.AppendUint32(
		emitter.code,
		uint32(desired),
	) // mov r11d,desired
	emitter.code = append(
		emitter.code,
		0xf0,
		0x4d,
		0x0f,
		0xb1,
		0x1c,
		0x24,
	) // lock cmpxchg [r12],r11
	emitter.jne("fatal")
}

func (emitter *runtimeTrustedGateEmitterV1) appendInitResultV1(profile uint32) {
	emitter.saveProviderResultV1()
	emitter.code = append(emitter.code, 0x85, 0xc0) // test eax,eax
	emitter.jne("init_failure_with_root")
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		emitter.appendCombinedBootstrapSuccessV1()
	} else {
		emitter.appendRequireBootstrapZeroV1()
	}
	// The provider publishes the root's lifecycle mirrors and takes the process
	// ACTIVE itself. The owner masks and the Island digests come from the
	// teardown configuration, which is this lane's region, so the gate still
	// validates that record against the root and publishes it.
	emitter.appendRootLifecycleConfigurationBindingV1(profile)
	emitter.restoreProviderResultAndReturnV1()
	emitter.label("init_failure_with_root")
	emitter.cleanupRootMappingV1()
	emitter.label("init_failure_saved")
	if profile == RuntimeTrustedProfileKernelCombinedV1 {
		emitter.appendScrubBootstrapV1()
	} else {
		emitter.appendRequireBootstrapZeroV1()
	}
	emitter.restoreProviderResultAndReturnV1()
}

func (emitter *runtimeTrustedGateEmitterV1) appendRootLifecycleConfigurationBindingV1(
	profile uint32,
) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.rootSlotAddressV1()
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R8V1, emitter)
	emitter.privilegedLEAV1(2, 0, 2, 512)
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 3},
		{4, 512},
		{8, 1},
		{12, 4096},
		{432, profile},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R11V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootExpectedBoundMaskOffsetV1,
		0,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootExpectedPresentMaskOffsetV1,
		0,
		emitter,
	)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandProviderDigestOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		emitter,
	)

	switch profile {
	case RuntimeTrustedProfileStandaloneV1:
		x64.load64(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationBoundMaskOffsetV1,
		)
		appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
		emitter.je("init_root_configuration_owner_island_absent")
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, 1<<2)
		emitter.jne("fatal")
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationPresentMaskOffsetV1,
			1<<3,
			emitter,
		)
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R11V1,
			472,
			1<<32,
			emitter,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandProviderOffsetV1,
			emitter,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandLayoutOffsetV1,
			emitter,
		)
		emitter.jmp("init_root_configuration_publish")
		emitter.label("init_root_configuration_owner_island_absent")
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationPresentMaskOffsetV1,
			0,
			emitter,
		)
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 472)
		appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
		emitter.je("init_root_configuration_island_backing_absent")
		appendRuntimeTrustedRequireRegisterQwordV1(
			x64,
			runtimeTrustedX64RAXV1,
			1<<32,
			emitter,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandProviderOffsetV1,
			emitter,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandLayoutOffsetV1,
			emitter,
		)
		emitter.jmp("init_root_configuration_publish")
		emitter.label("init_root_configuration_island_backing_absent")
		appendRuntimeTrustedRequireDigestZeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandProviderOffsetV1,
			emitter,
		)
		appendRuntimeTrustedRequireDigestZeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandLayoutOffsetV1,
			emitter,
		)
	case RuntimeTrustedProfileKernelCombinedV1:
		boundMask, presentMask := uint64(0x0e), uint64(0x1c)
		if emitter.actorTaskV2 {
			boundMask, presentMask = 0x0f, 0x1e
		}
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationBoundMaskOffsetV1,
			boundMask,
			emitter,
		)
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationPresentMaskOffsetV1,
			presentMask,
			emitter,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandProviderOffsetV1,
			emitter,
		)
		appendRuntimeTrustedRequireDigestNonzeroV1(
			x64,
			runtimeTrustedX64R11V1,
			runtimeTrustedConfigurationIslandLayoutOffsetV1,
			emitter,
		)
	default:
		panic("runtime trusted root configuration has unknown profile")
	}

	emitter.label("init_root_configuration_publish")
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationBoundMaskOffsetV1,
	)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootExpectedBoundMaskOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationPresentMaskOffsetV1,
	)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootExpectedPresentMaskOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandProviderDigestOffsetV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandProviderOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
	)
	for _, field := range []struct {
		root          int
		configuration int
	}{
		{runtimeTrustedRootExpectedBoundMaskOffsetV1, runtimeTrustedConfigurationBoundMaskOffsetV1},
		{runtimeTrustedRootExpectedPresentMaskOffsetV1, runtimeTrustedConfigurationPresentMaskOffsetV1},
	} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, field.root)
		x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, field.configuration)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		emitter.jne("fatal")
	}
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandProviderDigestOffsetV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandProviderOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootIslandLayoutDigestOffsetV1,
		runtimeTrustedX64R11V1,
		runtimeTrustedConfigurationIslandLayoutOffsetV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R8V1, runtimeTrustedX64R8V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedGateEmitterV1) appendCombinedBootstrapValidationV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.sub64Imm32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationStackBytesV1,
	)
	x64.store64(
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationOutputV1,
		runtimeTrustedX64RDIV1,
	)

	// The locked lifecycle handoff is the acquire barrier for the exact
	// coordinator payload and its release-published digest.
	emitter.privilegedLEAV1(4, 0, 4, 192)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, emitter)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 4, 128, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 8, 1, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		20,
		RuntimeTrustedProfileKernelCombinedV1,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 24, 1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R11V1, 56, 1, emitter)
	appendRuntimeTrustedRequireDigestValueV1(
		x64,
		runtimeTrustedX64R11V1,
		96,
		runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
		emitter,
	)
	for offset := 160; offset < 192; offset += 8 {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, offset)
		appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	}

	// Hash the immutable profile and the exact 128-byte identity independently.
	emitter.privilegedLEAV1(1, 0, 2, 256)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 0, 1, emitter)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R11V1, 4, 256, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		8,
		RuntimeTrustedProfileKernelCombinedV1,
		emitter,
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 256)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationDigestV1,
	)
	emitter.call("init_sha256")
	emitter.code = append(emitter.code, 0x85, 0xc0)
	emitter.jne("fatal")
	emitter.privilegedLEAV1(4, 0, 4, 192)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		64,
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationDigestV1,
		emitter,
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.mov32Imm(runtimeTrustedX64RSIV1, 128)
	x64.lea64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationDigestV1,
	)
	emitter.call("init_sha256")
	emitter.code = append(emitter.code, 0x85, 0xc0)
	emitter.jne("fatal")
	emitter.privilegedLEAV1(4, 0, 4, 192)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		128,
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationDigestV1,
		emitter,
	)

	// Revalidate the process-main identity against both the payload and the
	// immutable lifecycle authority.
	x64.mov32Imm(runtimeTrustedX64RAXV1, 39) // SYS_getpid
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.js("fatal")
	emitter.je("fatal")
	x64.mov32(runtimeTrustedX64R8V1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RAXV1, 186) // SYS_gettid
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1)
	emitter.jne("fatal")
	x64.mov32(runtimeTrustedX64R8V1, runtimeTrustedX64RAXV1)
	emitter.privilegedLEAV1(4, 0, 4, 192)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 16)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, 8)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R12V1, 16, 192, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R12V1,
		24,
		RuntimeTrustedProfileKernelCombinedV1,
		emitter,
	)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, 28)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64R8V1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R12V1, 32, 1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R12V1, 40, 1, emitter)

	// Resolve the two exact row-zero addresses from the authenticated identity.
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1, 48)
	x64.load64(runtimeTrustedX64R9V1, runtimeTrustedX64R11V1, 32)
	x64.load64(runtimeTrustedX64R10V1, runtimeTrustedX64R11V1, 40)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, emitter)
	emitter.appendRequireAligned64V1(x64, runtimeTrustedX64R8V1)
	x64.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1)
	x64.add64Imm32(
		runtimeTrustedX64RAXV1,
		runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
	)
	emitter.jb("fatal")
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1)
	emitter.jne("fatal")
	x64.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1)
	x64.add64Imm32(
		runtimeTrustedX64RAXV1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	emitter.jb("fatal")
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	emitter.jne("fatal")
	x64.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1)
	x64.add64Imm32(runtimeTrustedX64RAXV1, runtimeabi.KernelRuntimeGlobalBytesV1)
	emitter.jb("fatal")

	// WorkerBinding row zero remains unpublished and has no Memory-owned fields.
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 1},
		{4, runtimeabi.WorkerBindingBytesV1},
		{8, uint32(runtimeabi.WorkerBindingReservedV1)},
		{12, uint32(runtimeabi.WorkerKindMainCPUV1)},
	} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R9V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{16, 0}, {24, 1}, {32, 1}, {40, 0}, {48, 0},
		{64, 0}, {72, 0}, {176, 0}, {184, 0},
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R9V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1, 56)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	emitter.jne("fatal")
	emitter.privilegedLEAV1(1, 0, 2, 256)
	for _, digest := range []struct {
		binding int
		profile int
	}{{80, 48}, {112, 80}, {144, 112}} {
		appendRuntimeTrustedRequireDigestEqualV1(
			x64,
			runtimeTrustedX64R9V1,
			digest.binding,
			runtimeTrustedX64R11V1,
			digest.profile,
			emitter,
		)
	}

	// WorkerLocal is the reciprocal row-zero identity and has no live work.
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{24, 1}, {32, 0}, {40, 0}, {48, 0}, {56, 0}, {64, 1},
		{88, 0}, {96, 0}, {104, 0}, {112, 0}, {120, 0},
		{136, 0}, {144, 0}, {152, 0}, {160, 0}, {168, 0}, {184, 1},
	} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64R10V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	for _, field := range []struct {
		offset int
		value  uint32
	}{{72, 0}, {76, 1}, {80, runtimeabi.WorkerLocalBytesV1}, {84, 0}, {128, 0}, {132, 0}} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64R10V1,
			field.offset,
			field.value,
			emitter,
		)
	}
	for _, reciprocal := range []struct {
		offset int
		value  int
	}{{0, runtimeTrustedX64R10V1}, {8, runtimeTrustedX64R8V1}, {16, runtimeTrustedX64R9V1}} {
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, reciprocal.offset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, reciprocal.value)
		emitter.jne("fatal")
	}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 176)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R8V1, 48)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R8V1, 56, 8192, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R8V1, 64, 1, emitter)

	// Scrub private validation state and restore the original out16 pointer.
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationOutputV1,
	)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64RSPV1)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(
		runtimeTrustedX64RCXV1,
		runtimeTrustedBootstrapValidationStackBytesV1/8,
	)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xab) // rep stosq
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R8V1)
	x64.add64Imm32(
		runtimeTrustedX64RSPV1,
		runtimeTrustedBootstrapValidationStackBytesV1,
	)
}

func (emitter *runtimeTrustedGateEmitterV1) appendRequireAligned64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	register int,
) {
	x64.rex(true, 0, 0, register)
	emitter.code = append(emitter.code, 0xf7)
	x64.modRM(3, 0, register)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, 63)
	emitter.jne("fatal")
}

func (emitter *runtimeTrustedGateEmitterV1) appendRequireBootstrapZeroV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.code = append(emitter.code, 0x57) // push rdi; preserve provider out16
	emitter.privilegedLEAV1(4, 0, 4, 192)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, 24)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xaf) // repe scasq
	emitter.jne("fatal")
	x64.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.code = append(emitter.code, 0x5f) // pop rdi
}

func (emitter *runtimeTrustedGateEmitterV1) appendCombinedBootstrapSuccessV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.rootSlotAddressV1()
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R8V1, emitter)
	emitter.privilegedLEAV1(4, 0, 4, 192)
	appendRuntimeTrustedRequireDigestZeroV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootBootstrapDigestOffsetV1,
		emitter,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootBootstrapDigestOffsetV1,
		runtimeTrustedX64R11V1,
		128,
	)
	emitter.appendScrubBootstrapV1()
}

func (emitter *runtimeTrustedGateEmitterV1) appendScrubBootstrapV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.privilegedLEAV1(4, 0, 4, 192)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RCXV1, 24)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xab) // rep stosq
	x64.xor32(runtimeTrustedX64RDIV1, runtimeTrustedX64RDIV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedGateEmitterV1) appendPlanShutdownV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	for _, register := range []int{
		runtimeTrustedX64RBPV1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64R13V1,
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R15V1,
	} {
		x64.push(register)
	}
	x64.sub64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedShutdownStackBytesV1)
	x64.mov64(runtimeTrustedX64RBPV1, runtimeTrustedX64RSPV1)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownProductiveBatchOffsetV1,
		runtimeTrustedX64RAXV1,
	)

	// Keep the closed root-slot address in r9 so it can be cleared after the
	// root mapping is gone. No post-root instruction dereferences Memory state.
	emitter.rootSlotAddressV1()
	x64.mov64(runtimeTrustedX64R9V1, runtimeTrustedX64R11V1)
	x64.load64(runtimeTrustedX64R8V1, runtimeTrustedX64R11V1, 0)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R8V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R8V1, emitter)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
		runtimeTrustedX64R8V1,
	)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootSlotOffsetV1,
		runtimeTrustedX64R9V1,
	)
	emitter.privilegedLEAV1(6, 0, 9, runtimeTrustedPlanLogicalBytesV1)
	x64.mov64(runtimeTrustedX64R13V1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64R13V1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64R13V1, emitter)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootPlanPointerOffsetV1,
	)
	appendRuntimeTrustedRequireSamePointerV1(
		x64,
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R13V1,
		emitter,
	)
	x64.load32(
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootPlanEntryCountOffsetV1,
	)
	x64.groupImm32(false, 7, runtimeTrustedX64R14V1, 2)
	emitter.jb("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64R14V1, 4_104)
	emitter.ja("fatal")
	emitter.appendShutdownInitialManifestValidationV1()
	x64.xor32(runtimeTrustedX64R15V1, runtimeTrustedX64R15V1)

	emitter.label("plan_shutdown_loop")
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64R15V1, runtimeTrustedX64R14V1)
	emitter.je("fatal")
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64R15V1)
	x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R10V1, runtimeTrustedX64R13V1)
	x64.add64Imm32(runtimeTrustedX64R10V1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 8)
	x64.groupImm32(false, 7, runtimeTrustedX64RDXV1, 8)
	emitter.ja("fatal")
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
		runtimeTrustedX64RDXV1,
	)
	emitter.appendShutdownAdvanceEmptyStagesV1()
	emitter.appendShutdownPrepareTargetManifestV1()
	emitter.label("plan_shutdown_retry")
	emitter.appendShutdownDeadlineCheckV1()
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64R15V1)
	x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R10V1, runtimeTrustedX64R13V1)
	x64.add64Imm32(runtimeTrustedX64R10V1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 8)
	x64.groupImm32(false, 7, runtimeTrustedX64RDXV1, 8)
	emitter.ja("fatal")
	x64.load64(runtimeTrustedX64RDIV1, runtimeTrustedX64R10V1, 16)
	x64.load64(runtimeTrustedX64RSIV1, runtimeTrustedX64R10V1, 24)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDIV1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64RDIV1, emitter)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RSIV1, emitter)
	appendRuntimeTrustedRequirePageAlignedV1(x64, runtimeTrustedX64RSIV1, emitter)
	emitter.appendShutdownAuthenticateFixedTargetV1()
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 8)
	x64.mov32Imm(runtimeTrustedX64RAXV1, 8)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
	emitter.je("plan_shutdown_root")

	x64.mov32Imm(runtimeTrustedX64RAXV1, 11) // SYS_munmap
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("plan_shutdown_nonroot_success")
	emitter.call("shutdown_record_unmap_failure")
	emitter.jmp("plan_shutdown_retry")
	emitter.label("plan_shutdown_nonroot_success")
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RDXV1)
	emitter.jne("plan_shutdown_fixed_success")
	emitter.appendShutdownRetainedSuccessV1()
	emitter.jmp("plan_shutdown_advance")
	emitter.label("plan_shutdown_fixed_success")

	for stage := uint32(1); stage <= 7; stage++ {
		x64.mov32Imm(runtimeTrustedX64RAXV1, stage)
		appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RAXV1)
		emitter.je(fmt.Sprintf("plan_shutdown_clear_%d", stage))
	}
	emitter.jmp("fatal")

	for stage, offset := range []int{
		runtimeTrustedMemrtAuthorityArenaOffsetV1,
		runtimeTrustedRootRemoteArenaOffsetV1,
		runtimeTrustedRootWorkerArenaOffsetV1,
		runtimeTrustedRootDomainArenaOffsetV1,
		runtimeTrustedRootPageMapArenaOffsetV1,
		runtimeTrustedRootDirectMetadataOffsetV1,
		runtimeTrustedRootSpanBlockArenaOffsetV1,
	} {
		emitter.label(fmt.Sprintf("plan_shutdown_clear_%d", stage+1))
		x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
		x64.store64(runtimeTrustedX64R8V1, offset, runtimeTrustedX64RAXV1)
		emitter.jmp("plan_shutdown_advance")
	}

	emitter.label("plan_shutdown_advance")
	emitter.appendShutdownPostSuccessManifestV1()
	x64.add32Imm32(runtimeTrustedX64R15V1, 1)
	emitter.jmp("plan_shutdown_loop")

	emitter.label("plan_shutdown_root")
	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	emitter.jne("fatal")
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RDIV1, runtimeTrustedX64R8V1)
	emitter.jne("fatal")
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RSIV1, runtimeTrustedMemrtRootBytesV1)
	emitter.jne("fatal")
	x64.mov32Imm(runtimeTrustedX64RAXV1, 11) // SYS_munmap
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("plan_shutdown_root_success")
	emitter.call("shutdown_record_unmap_failure")
	emitter.jmp("plan_shutdown_retry")
	emitter.label("plan_shutdown_root_success")
	emitter.appendShutdownRecordBatchSuccessV1("shutdown_root")
	emitter.appendShutdownTerminalManifestV1()

	emitter.controlCASV1(
		runtimeTrustedMemrtControlMemrtTeardownV1,
		runtimeTrustedMemrtControlRootCommitV1,
	)
	emitter.controlCASV1(
		runtimeTrustedMemrtControlRootCommitV1,
		runtimeTrustedMemrtControlRootGoneV1,
	)
	x64.load64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootSlotOffsetV1,
	)
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	x64.store64(runtimeTrustedX64R9V1, 0, runtimeTrustedX64RAXV1)
	x64.mov64(runtimeTrustedX64RDIV1, runtimeTrustedX64RBPV1)
	x64.mov32Imm(
		runtimeTrustedX64RCXV1,
		runtimeTrustedShutdownStackBytesV1/8,
	)
	emitter.code = append(emitter.code, 0xf3, 0x48, 0xab) // rep stosq
	x64.add64Imm32(runtimeTrustedX64RSPV1, runtimeTrustedShutdownStackBytesV1)
	for _, register := range []int{
		runtimeTrustedX64R15V1,
		runtimeTrustedX64R14V1,
		runtimeTrustedX64R13V1,
		runtimeTrustedX64RBXV1,
		runtimeTrustedX64RBPV1,
	} {
		x64.pop(register)
	}
	emitter.restoreAuthorityAndReturnV1()
	emitter.appendShutdownFailureSubroutineV1()
	emitter.appendShutdownPrerootResealSubroutineV1()
}

func (emitter *runtimeTrustedGateEmitterV1) privilegedLEAV1(
	targetKind uint32,
	targetOffset uint64,
	accessClass uint32,
	accessBytes uint32,
) {
	instructionOffset := uint64(len(emitter.code))
	emitter.code = append(emitter.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	emitter.sites = append(emitter.sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(emitter.sites)), PatchKind: RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 3,
		PatchWidth: 4, TargetKind: targetKind, TargetOffset: targetOffset,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	})
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownInitialManifestValidationV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.privilegedLEAV1(4, 0, 5, runtimeTrustedManifestBytesV1)
	x64.mov64(runtimeTrustedX64RBXV1, runtimeTrustedX64R11V1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 8, 3, 8)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireSamePointerV1(
		x64,
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBXV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)

	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64RBXV1, 0, 5, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64RBXV1,
		4,
		runtimeTrustedManifestBytesV1,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 8, 1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 16, 1, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 40, 1, emitter)
	for _, offset := range []int{80, 88, 96} {
		appendRuntimeTrustedRequireQwordV1(
			x64,
			runtimeTrustedX64RBXV1,
			offset,
			0,
			emitter,
		)
	}
	for _, offset := range []int{104, 108, 112} {
		appendRuntimeTrustedRequireDwordV1(
			x64,
			runtimeTrustedX64RBXV1,
			offset,
			0,
			emitter,
		)
	}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 116)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64RBXV1,
		120,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64RBXV1, 152, 0, emitter)

	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64R13V1,
		runtimeTrustedPlanLogicalBytesV1,
		runtimeTrustedShutdownPlanDigestOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64RBXV1,
		48,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownPlanDigestOffsetV1,
		emitter,
	)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootPlanDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownPlanDigestOffsetV1,
		emitter,
	)
	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64RBXV1,
		runtimeTrustedManifestBytesV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	emitter.privilegedLEAV1(
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 48, 3, runtimeTrustedManifestDigestV1)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	appendRuntimeTrustedRequireQwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestGenerationOffsetV1,
		1,
		emitter,
	)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownAdvanceEmptyStagesV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.label("shutdown_empty_stage_loop")
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.load32(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.je("shutdown_empty_stage_done")
	emitter.ja("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 8)
	emitter.ja("fatal")
	x64.mov32(runtimeTrustedX64RCXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RDXV1, 1)
	x64.rex(true, 0, 0, runtimeTrustedX64RDXV1)
	emitter.code = append(emitter.code, 0xd3)
	x64.modRM(3, 4, runtimeTrustedX64RDXV1) // shl rdx,cl
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 80)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x64.store64(runtimeTrustedX64RBXV1, 80, runtimeTrustedX64RAXV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(runtimeTrustedX64RBXV1, 108, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 88, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 0)
	emitter.call("shutdown_manifest_reseal_preroot")
	emitter.jmp("shutdown_empty_stage_loop")
	emitter.label("shutdown_empty_stage_done")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownPrepareTargetManifestV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.load32(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 96)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64RBXV1,
		104,
		0,
		emitter,
	)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.je("shutdown_target_retained")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 8)
	emitter.je("shutdown_target_root")
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 2)
	emitter.jmp("shutdown_target_kind_done")
	emitter.label("shutdown_target_retained")
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 1)
	emitter.jmp("shutdown_target_kind_done")
	emitter.label("shutdown_target_root")
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 3)
	emitter.label("shutdown_target_kind_done")
	emitter.call("shutdown_manifest_reseal_preroot")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownPostSuccessManifestV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64R15V1)
	emitter.jne("shutdown_root_already_retry")
	x64.mov32Imm(runtimeTrustedX64RAXV1, 3)
	x64.mov32Imm(runtimeTrustedX64R10V1, 4)
	appendRuntimeTrustedLockCmpxchgDispV1(
		x64,
		false,
		runtimeTrustedX64R8V1,
		runtimeTrustedX64R10V1,
		runtimeTrustedRootStateOffsetV1,
	)
	emitter.jne("fatal")
	emitter.jmp("shutdown_root_retry_ready")
	emitter.label("shutdown_root_already_retry")
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootStateOffsetV1,
		4,
		emitter,
	)
	emitter.label("shutdown_root_retry_ready")

	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 96)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(runtimeTrustedX64RBXV1, 96, runtimeTrustedX64RAXV1)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 88)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store64(runtimeTrustedX64RBXV1, 88, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 0)
	emitter.appendShutdownRecordBatchSuccessV1("shutdown_nonroot")

	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	emitter.je("fatal")
	x64.mov64(runtimeTrustedX64R10V1, runtimeTrustedX64RAXV1)
	x64.shift64Imm8(runtimeTrustedX64R10V1, 4, 7)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64R10V1, runtimeTrustedX64R13V1)
	x64.add64Imm32(runtimeTrustedX64R10V1, runtimeTrustedPlanHeaderBytesV1)
	x64.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R10V1, 8)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64RBXV1, 108)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RDXV1, runtimeTrustedX64RCXV1)
	emitter.je("shutdown_stage_progress_ready")
	emitter.jb("fatal")
	x64.mov32(runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	x64.mov32(runtimeTrustedX64RCXV1, runtimeTrustedX64RAXV1)
	x64.mov32Imm(runtimeTrustedX64RDXV1, 1)
	x64.rex(true, 0, 0, runtimeTrustedX64RDXV1)
	emitter.code = append(emitter.code, 0xd3)
	x64.modRM(3, 4, runtimeTrustedX64RDXV1) // shl rdx,cl
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 80)
	appendRuntimeTrustedOr64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x64.store64(runtimeTrustedX64RBXV1, 80, runtimeTrustedX64RAXV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 108)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(runtimeTrustedX64RBXV1, 108, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 88, 0)
	emitter.label("shutdown_stage_progress_ready")
	emitter.call("shutdown_manifest_reseal_preroot")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownAuthenticateFixedTargetV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 0, 1, emitter)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R10V1,
		4,
		runtimeTrustedPlanEntryBytesV1,
		emitter,
	)
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 44, 0, emitter)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 8)
	x64.load32(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	x64.add32Imm32(runtimeTrustedX64RCXV1, 1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 40)
	appendRuntimeTrustedCmp32V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jne("fatal")
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R10V1,
		48,
		runtimeTrustedX64R13V1,
		32,
		emitter,
	)
	appendRuntimeTrustedRequireDigestEqualV1(
		x64,
		runtimeTrustedX64R13V1,
		32,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootConfigurationDigestOffsetV1,
		emitter,
	)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTargetStageOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.jne("shutdown_authenticate_fixed")
	emitter.appendShutdownAuthenticateRetainedTargetV1()
	emitter.jmp("shutdown_authenticate_done")
	emitter.label("shutdown_authenticate_fixed")
	appendRuntimeTrustedRequireDwordV1(x64, runtimeTrustedX64R10V1, 12, 0, emitter)
	appendRuntimeTrustedRequireQwordV1(x64, runtimeTrustedX64R10V1, 120, 0, emitter)

	type fixedSource struct {
		stage                     uint32
		pointerOffset             int
		length                    uint32
		rootLengthOffset          int
		generationOffset          int
		generationMayBeZero       bool
		identityOffset            int
		identityValue             uint32
		configurationDigestOffset int
	}
	sources := []fixedSource{
		{
			stage: 1, pointerOffset: runtimeTrustedMemrtAuthorityArenaOffsetV1,
			length:           runtimeTrustedMemrtAuthorityArenaBytesV1,
			rootLengthOffset: runtimeTrustedRootAuthorityArenaBytesOffsetV1,
			generationOffset: runtimeTrustedRootAuthorityGenerationOffsetV1,
			identityOffset:   -1, identityValue: 65_536,
			configurationDigestOffset: runtimeTrustedConfigurationAllocatorLayoutOffsetV1,
		},
		{
			stage: 2, pointerOffset: runtimeTrustedRootRemoteArenaOffsetV1,
			length: 17_825_792, rootLengthOffset: runtimeTrustedRootRemoteArenaBytesOffsetV1,
			generationOffset: runtimeTrustedRootGenerationOffsetV1,
			identityOffset:   -1, identityValue: 17_825_792,
			configurationDigestOffset: runtimeTrustedConfigurationRemoteLayoutOffsetV1,
		},
		{
			stage: 3, pointerOffset: runtimeTrustedRootWorkerArenaOffsetV1,
			length: 8_388_608, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootWorkerGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootWorkerCountOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 4, pointerOffset: runtimeTrustedRootDomainArenaOffsetV1,
			length: 8_392_704, rootLengthOffset: runtimeTrustedRootDomainArenaBytesOffsetV1,
			generationOffset: runtimeTrustedRootDomainGenerationOffsetV1,
			identityOffset:   -1, identityValue: 65_536,
			configurationDigestOffset: runtimeTrustedConfigurationDomainLayoutOffsetV1,
		},
		{
			stage: 5, pointerOffset: runtimeTrustedRootPageMapArenaOffsetV1,
			length: 536_870_912, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootPageMapNodeCountOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 6, pointerOffset: runtimeTrustedRootDirectMetadataOffsetV1,
			length: 4_194_304, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootDirectEpochOffsetV1,
			generationMayBeZero:       true,
			identityOffset:            runtimeTrustedRootDirectIssuedOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 7, pointerOffset: runtimeTrustedRootSpanBlockArenaOffsetV1,
			length: 536_870_912, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootSpanIssuedOffsetV1,
			configurationDigestOffset: -1,
		},
		{
			stage: 8, pointerOffset: -1,
			length: runtimeTrustedMemrtRootBytesV1, rootLengthOffset: -1,
			generationOffset:          runtimeTrustedRootGenerationOffsetV1,
			identityOffset:            runtimeTrustedRootLifecycleGenerationOffsetV1,
			configurationDigestOffset: runtimeTrustedConfigurationProcessLayoutOffsetV1,
		},
	}
	for _, source := range sources {
		x64.load32(
			runtimeTrustedX64RAXV1,
			runtimeTrustedX64RBPV1,
			runtimeTrustedShutdownTargetStageOffsetV1,
		)
		x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, source.stage)
		emitter.je(fmt.Sprintf("shutdown_authenticate_stage_%d", source.stage))
	}
	emitter.jmp("fatal")

	for _, source := range sources {
		emitter.label(fmt.Sprintf("shutdown_authenticate_stage_%d", source.stage))
		if source.pointerOffset < 0 {
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RDIV1, runtimeTrustedX64R8V1)
			emitter.jne("fatal")
		} else {
			x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, source.pointerOffset)
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDIV1)
			emitter.jne("fatal")
		}
		appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RSIV1, source.length)
		emitter.jne("fatal")
		if source.rootLengthOffset >= 0 {
			x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R8V1, source.rootLengthOffset)
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RSIV1)
			emitter.jne("fatal")
		}
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 32)
		x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R8V1, source.generationOffset)
		appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
		emitter.jne("fatal")
		if !source.generationMayBeZero {
			appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
		}
		x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1, 112)
		if source.identityOffset >= 0 {
			x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R8V1, source.identityOffset)
			appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
			emitter.jne("fatal")
		} else {
			appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RAXV1, source.identityValue)
			emitter.jne("fatal")
		}
		if source.configurationDigestOffset >= 0 {
			emitter.privilegedLEAV1(
				2,
				0,
				2,
				512,
			)
			appendRuntimeTrustedRequireDigestEqualV1(
				x64,
				runtimeTrustedX64R10V1,
				80,
				runtimeTrustedX64R11V1,
				source.configurationDigestOffset,
				emitter,
			)
			x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		} else {
			appendRuntimeTrustedRequireDigestEqualV1(
				x64,
				runtimeTrustedX64R10V1,
				80,
				runtimeTrustedX64R13V1,
				32,
				emitter,
			)
		}
		emitter.jmp("shutdown_authenticate_done")
	}
	emitter.label("shutdown_authenticate_done")
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownRecordBatchSuccessV1(
	labelPrefix string,
) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownBatchSuccessOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.jne(labelPrefix + "_batch_active")
	x64.load32(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownProductiveBatchOffsetV1,
	)
	x64.add32Imm32(runtimeTrustedX64RCXV1, 1)
	x64.groupImm32(false, 7, runtimeTrustedX64RCXV1, 17)
	emitter.ja("fatal")
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownProductiveBatchOffsetV1,
		runtimeTrustedX64RCXV1,
	)
	emitter.label(labelPrefix + "_batch_active")
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 256)
	emitter.jb(labelPrefix + "_batch_partial")
	emitter.ja("fatal")
	x64.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	emitter.label(labelPrefix + "_batch_partial")
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownBatchSuccessOffsetV1,
		runtimeTrustedX64RAXV1,
	)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownFailureSubroutineV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.label("shutdown_record_unmap_failure")
	x64.sub64Imm32(runtimeTrustedX64RSPV1, 8)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.js("shutdown_unmap_negative_errno")
	emitter.jmp("fatal")
	emitter.label("shutdown_unmap_negative_errno")
	emitter.code = append(emitter.code, 0xf7, 0xd8) // neg eax
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 4_095)
	emitter.ja("fatal")
	x64.store32(runtimeTrustedX64RBXV1, 104, runtimeTrustedX64RAXV1)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 112)
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 1)
	emitter.jb("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 3)
	emitter.ja("fatal")
	emitter.call("shutdown_manifest_reseal_preroot")

	emitter.privilegedLEAV1(3, 200, 3, 4)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 204, 3, 4)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		64,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 216, 3, 4)
	x64.load32(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 0)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 220, 3, 4)
	appendRuntimeTrustedRequireDwordV1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		64,
		emitter,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
	)
	x64.add32(runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jb("fatal")
	x64.groupImm32(false, 7, runtimeTrustedX64RAXV1, 64)
	emitter.ja("fatal")
	emitter.je("fatal")
	x64.load32(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
	)
	x64.add32Imm32(runtimeTrustedX64RAXV1, 1)
	x64.store32(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownFailureCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.privilegedLEAV1(3, 200, 3, 4)
	x64.store32(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	emitter.call("shutdown_manifest_reseal_preroot")
	x64.add64Imm32(runtimeTrustedX64RSPV1, 8)
	emitter.code = append(emitter.code, 0xc3)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownPrerootResealSubroutineV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	emitter.label("shutdown_manifest_reseal_preroot")
	x64.sub64Imm32(runtimeTrustedX64RSPV1, 8)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 16)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.store64(runtimeTrustedX64RBXV1, 16, runtimeTrustedX64RAXV1)
	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64RBXV1,
		runtimeTrustedManifestBytesV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	emitter.privilegedLEAV1(
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.load64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownRootOffsetV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestDigestOffsetV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 80)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestStageBitmapOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 88)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestCursorOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 96)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestUnmapCountOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 104)
	x64.store32(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestLastErrnoOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 16)
	x64.store64(
		runtimeTrustedX64R8V1,
		runtimeTrustedRootManifestGenerationOffsetV1,
		runtimeTrustedX64RAXV1,
	)
	emitter.privilegedLEAV1(3, 48, 3, runtimeTrustedManifestDigestV1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x64.add64Imm32(runtimeTrustedX64RSPV1, 8)
	emitter.code = append(emitter.code, 0xc3)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownDeadlineCheckV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.mov32Imm(runtimeTrustedX64RAXV1, 228) // SYS_clock_gettime
	x64.mov32Imm(runtimeTrustedX64RDIV1, 1)   // CLOCK_MONOTONIC
	x64.lea64(
		runtimeTrustedX64RSIV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
	)
	emitter.code = append(emitter.code, 0x0f, 0x05)
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
	)
	appendRuntimeTrustedTest64V1(x64, runtimeTrustedX64RAXV1)
	emitter.js("fatal")
	x64.load64(
		runtimeTrustedX64RCXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1+8,
	)
	appendRuntimeTrustedCmp64Imm32V1(x64, runtimeTrustedX64RCXV1, 999_999_999)
	emitter.ja("fatal")
	x64.mov32Imm(runtimeTrustedX64R10V1, 1_000_000_000)
	x64.rex(true, 0, 0, runtimeTrustedX64R10V1)
	emitter.code = append(emitter.code, 0xf7)
	x64.modRM(3, 4, runtimeTrustedX64R10V1) // mul r10 -> rdx:rax
	appendRuntimeTrustedRequireZeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	appendRuntimeTrustedAdd64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jb("fatal")
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
		runtimeTrustedX64RAXV1,
	)

	emitter.privilegedLEAV1(3, 208, 3, 8)
	x64.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RDXV1, emitter)
	x64.store64(
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownDeadlineOffsetV1,
		runtimeTrustedX64RDXV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 224, 3, 8)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 0)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RCXV1, runtimeTrustedX64RDXV1)
	emitter.jne("fatal")
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 232, 3, 8)
	x64.load64(runtimeTrustedX64RCXV1, runtimeTrustedX64R11V1, 0)
	x64.load64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownTimespecOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RCXV1)
	emitter.jb("fatal")
	x64.load64(
		runtimeTrustedX64RDXV1,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownDeadlineOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x64, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.ja("fatal")
	emitter.je("fatal")
	x64.store64(runtimeTrustedX64R11V1, 0, runtimeTrustedX64RAXV1)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownTerminalManifestV1() {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1, 16)
	x64.add64Imm32(runtimeTrustedX64RAXV1, 1)
	appendRuntimeTrustedRequireNonzeroV1(x64, runtimeTrustedX64RAXV1, emitter)
	x64.store64(runtimeTrustedX64RBXV1, 16, runtimeTrustedX64RAXV1)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 80, 0x1ff)
	appendRuntimeTrustedStoreQwordImmV1(x64, runtimeTrustedX64RBXV1, 88, 0)
	x64.store64(runtimeTrustedX64RBXV1, 96, runtimeTrustedX64R14V1)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 104, 0)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 108, 8)
	appendRuntimeTrustedStoreDwordImmV1(x64, runtimeTrustedX64RBXV1, 112, 0)
	emitter.appendShutdownHashToLocalV1(
		runtimeTrustedX64RBXV1,
		runtimeTrustedManifestBytesV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	appendRuntimeTrustedRequireDigestNonzeroV1(
		x64,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
		emitter,
	)
	emitter.privilegedLEAV1(
		4,
		runtimeTrustedManifestBytesV1,
		6,
		runtimeTrustedManifestDigestV1,
	)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	emitter.privilegedLEAV1(3, 48, 3, runtimeTrustedManifestDigestV1)
	appendRuntimeTrustedCopy32V1(
		x64,
		runtimeTrustedX64R11V1,
		0,
		runtimeTrustedX64RBPV1,
		runtimeTrustedShutdownManifestDigestOffsetV1,
	)
	x64.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
}

func (emitter *runtimeTrustedGateEmitterV1) appendShutdownHashToLocalV1(
	base int,
	bytes uint32,
	localOffset int,
) {
	x64 := runtimeTrustedSHA256X64EmitterV1{gate: emitter}
	x64.mov64(runtimeTrustedX64RDIV1, base)
	x64.mov32Imm(runtimeTrustedX64RSIV1, bytes)
	x64.lea64(runtimeTrustedX64RDXV1, runtimeTrustedX64RBPV1, localOffset)
	emitter.call("shutdown_sha256")
	emitter.code = append(emitter.code, 0x85, 0xc0) // test eax,eax
	emitter.jne("fatal")
}

func (emitter *runtimeTrustedGateEmitterV1) rootSlotAddressV1() {
	emitter.code = append(emitter.code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	emitter.rootSlotPatchAt = append(emitter.rootSlotPatchAt, uint32(len(emitter.code)-4))
}

func (emitter *runtimeTrustedGateEmitterV1) ensureRootMappingV1() {
	emitter.code = append(emitter.code, 0x57) // push rdi: preserve init out_binding16
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x49, 0x83, 0x3b, 0) // cmp qword [r11],0
	emitter.jne("fatal")
	emitter.code = append(emitter.code, 0x31, 0xff) // xor edi,edi
	emitter.code = append(emitter.code, 0xbe)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, runtimeTrustedMemrtRootBytesV1)
	emitter.code = append(emitter.code, 0xba, 3, 0, 0, 0)          // PROT_READ|PROT_WRITE
	emitter.code = append(emitter.code, 0x41, 0xba, 0x22, 0, 0, 0) // MAP_PRIVATE|ANONYMOUS
	emitter.code = append(emitter.code, 0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	emitter.code = append(emitter.code, 0x45, 0x31, 0xc9) // xor r9d,r9d
	emitter.code = append(emitter.code, 0xb8, 9, 0, 0, 0, 0x0f, 0x05)
	emitter.code = append(emitter.code, 0x48, 0x85, 0xc0) // test rax,rax
	emitter.js("root_map_failure")
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x49, 0x89, 0x03) // mov [r11],rax
	emitter.code = append(emitter.code, 0x4d, 0x31, 0xdb)
	emitter.code = append(emitter.code, 0x5f) // pop rdi
	emitter.jmp("root_map_ready")
	emitter.label("root_map_failure")
	emitter.code = append(emitter.code, 0x5f)                   // pop rdi
	emitter.code = append(emitter.code, 0xf7, 0xd8)             // neg eax
	emitter.code = append(emitter.code, 0x89, 0xc1)             // mov ecx,eax
	emitter.code = append(emitter.code, 0x48, 0xc1, 0xe1, 0x20) // shl rcx,32
	emitter.code = append(emitter.code, 0x48, 0x81, 0xc9)
	emitter.code = binary.LittleEndian.AppendUint32(
		emitter.code,
		uint32(runtimeabi.MemoryRuntimeV2StatusOSError),
	)
	emitter.code = append(emitter.code, 0x49, 0x89, 0xca) // mov r10,rcx
	emitter.code = append(emitter.code, 0x45, 0x31, 0xc9) // xor r9d,r9d
	emitter.jmp("init_failure_saved")
	emitter.label("root_map_ready")
}

func (emitter *runtimeTrustedGateEmitterV1) cleanupRootMappingV1() {
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x4d, 0x8b, 0x03) // mov r8,[r11]
	emitter.code = append(emitter.code, 0x4d, 0x85, 0xc0)
	emitter.je("fatal")
	emitter.code = append(emitter.code, 0x4c, 0x89, 0xc7) // mov rdi,r8
	emitter.code = append(emitter.code, 0xbe)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, runtimeTrustedMemrtRootBytesV1)
	emitter.code = append(emitter.code, 0xb8, 11, 0, 0, 0, 0x0f, 0x05)
	emitter.code = append(emitter.code, 0x48, 0x85, 0xc0)
	emitter.jne("fatal")
	emitter.clearRootSlotV1()
}

func (emitter *runtimeTrustedGateEmitterV1) clearRootSlotV1() {
	emitter.rootSlotAddressV1()
	emitter.code = append(emitter.code, 0x49, 0xc7, 0x03, 0, 0, 0, 0)
	emitter.code = append(emitter.code, 0x4d, 0x31, 0xdb)
}

func appendRuntimeTrustedAdd64V1(
	x64 runtimeTrustedSHA256X64EmitterV1,
	destination int,
	source int,
) {
	x64.rex(true, source, 0, destination)
	x64.gate.code = append(x64.gate.code, 0x01)
	x64.modRM(3, source, destination)
}

func (emitter *runtimeTrustedGateEmitterV1) saveProviderResultV1() {
	emitter.code = append(emitter.code, 0x49, 0x89, 0xc2) // mov r10,rax
	emitter.code = append(emitter.code, 0x49, 0x89, 0xd1) // mov r9,rdx
}

func (emitter *runtimeTrustedGateEmitterV1) restoreProviderResultAndReturnV1() {
	emitter.code = append(emitter.code, 0x4c, 0x89, 0xd0) // mov rax,r10
	emitter.code = append(emitter.code, 0x4c, 0x89, 0xca) // mov rdx,r9
	emitter.restoreAuthorityAndReturnV1()
}

func (emitter *runtimeTrustedGateEmitterV1) restoreAuthorityAndReturnV1() {
	emitter.code = append(emitter.code, 0x41, 0x5c, 0xc3) // pop r12; ret
}

func (emitter *runtimeTrustedGateEmitterV1) appendStatusReturnV1(
	contract runtimeabi.MemoryRuntimeV2SymbolContract,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	zeroOutput bool,
) {
	if zeroOutput {
		switch contract.Name {
		case runtimeabi.MemoryRuntimeInitV2Symbol:
			emitter.zeroRDIQwordsV1(2)
		case runtimeabi.MemoryRuntimeAllocateV2Symbol:
			emitter.zeroRDIQwordsV1(5)
		case runtimeabi.MemoryRuntimeDomainOpenV2Symbol:
			emitter.code = append(emitter.code, 0x4c, 0x8b, 0x54, 0x24, 0x10) // mov r10,[rsp+16]
			emitter.code = append(emitter.code, 0x4d, 0x85, 0xd2)             // test r10,r10
			emitter.code = append(emitter.code, 0x74, 0x0f)
			emitter.code = append(emitter.code, 0x49, 0xc7, 0x02, 0, 0, 0, 0)
			emitter.code = append(emitter.code, 0x49, 0xc7, 0x42, 0x08, 0, 0, 0, 0)
		}
	}
	if contract.ReturnSlots == 2 {
		emitter.code = append(emitter.code, 0x31, 0xd2) // xor edx,edx
	}
	emitter.code = append(emitter.code, 0xb8)
	emitter.code = binary.LittleEndian.AppendUint32(emitter.code, uint32(status))
	emitter.code = append(emitter.code, 0xc3)
}

func (emitter *runtimeTrustedGateEmitterV1) zeroRDIQwordsV1(count int) {
	emitter.code = append(emitter.code, 0x48, 0x85, 0xff) // test rdi,rdi
	storeBytes := count * 8
	if count > 0 {
		storeBytes--
	}
	emitter.code = append(emitter.code, 0x74, byte(storeBytes))
	for index := 0; index < count; index++ {
		offset := byte(index * 8)
		if offset == 0 {
			emitter.code = append(emitter.code, 0x48, 0xc7, 0x07, 0, 0, 0, 0)
		} else {
			emitter.code = append(emitter.code, 0x48, 0xc7, 0x47, offset, 0, 0, 0, 0)
		}
	}
}

func (emitter *runtimeTrustedGateEmitterV1) patch() error {
	for _, patch := range emitter.patches {
		target, ok := emitter.labels[patch.label]
		if !ok || patch.at < 0 || patch.at+4 > len(emitter.code) {
			return fmt.Errorf("runtime trusted gate label %q is absent", patch.label)
		}
		delta := int64(target) - int64(patch.at+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			return fmt.Errorf("runtime trusted gate branch exceeds rel32")
		}
		binary.LittleEndian.PutUint32(emitter.code[patch.at:patch.at+4], uint32(int32(delta)))
	}
	return nil
}

func runtimeTrustedMemrtDataTargetNameV1(offset uint32) string {
	return fmt.Sprintf("__rtm_memrt_data_%08x", offset)
}

func runtimeTrustedMemrtRDataTargetNameV1(offset uint32) string {
	return fmt.Sprintf("__rtm_memrt_rdata_%08x", offset)
}

// runtimeTrustedMemrtInternalCallV1 is a call the producer resolves itself.
// Both offsets are already final unit Code offsets.
type runtimeTrustedMemrtInternalCallV1 struct {
	at     uint32
	target uint32
}

// Lifecycle region offsets inside the linker-synthesized NOBITS region, as
// docs/architecture/execution_kernel_memrt_binding_v1.md fixes them. The full
// Memory provider addends carry exactly these four values.
// runtimeTrustedMemrtIsRecordLoadV1 reports whether an RData reference names a
// link-time lifecycle record through the privileged `lea r11` template. Every
// other read-only reference is provider-private table data.
func runtimeTrustedMemrtIsRecordLoadV1(code []byte, at uint32, addend uint32) bool {
	if addend != runtimeTrustedMemrtRecordProfileV1 &&
		addend != runtimeTrustedMemrtRecordConfigurationV1 {
		return false
	}
	return at >= 3 && bytes.Equal(code[at-3:at], []byte{0x4c, 0x8d, 0x1d})
}

const (
	runtimeTrustedMemrtRecordProfileV1       uint32 = 0
	runtimeTrustedMemrtRecordConfigurationV1 uint32 = 256

	runtimeTrustedMemrtRegionAuthorityV1 uint32 = 0
	runtimeTrustedMemrtRegionMutableV1   uint32 = 256
	runtimeTrustedMemrtRegionEvidenceV1  uint32 = 4096
	runtimeTrustedMemrtRegionPlanV1      uint32 = 8192
)

// runtimeTrustedMemrtLifecycleSiteV1 converts one NOBITS displacement into the
// privileged site that replaces it. The instruction must be the exact `lea r11`
// template, which is the only shape a declared site may carry, and the region
// the addend names fixes the privileged target and the access the provider is
// permitted to make through it.
// runtimeTrustedMemrtRecordSiteV1 declares one privileged read of a link-time
// lifecycle record. The provider hashes each record whole, so the only shape it
// declares is the record base with its exact extent.
func runtimeTrustedMemrtRecordSiteV1(
	code []byte,
	at uint32,
	record uint32,
) (RuntimeTrustedSiteV1, error) {
	site, err := runtimeTrustedMemrtPrivilegedSiteV1(code, at)
	if err != nil {
		return RuntimeTrustedSiteV1{}, err
	}
	switch record {
	case runtimeTrustedMemrtRecordProfileV1:
		site.TargetKind = runtimeTrustedTargetLifecycleProfileV1
		site.AccessBytes = 256
	case runtimeTrustedMemrtRecordConfigurationV1:
		site.TargetKind = runtimeTrustedTargetTeardownConfigurationV1
		site.AccessBytes = 512
	default:
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt record %d is not privileged",
			record,
		)
	}
	site.AccessClass = runtimeTrustedAccessImmutableHashReadV1
	return site, nil
}

// runtimeTrustedMemrtPrivilegedSiteV1 recognises the `lea r11` template every
// privileged site patch is written over.
func runtimeTrustedMemrtPrivilegedSiteV1(
	code []byte,
	at uint32,
) (RuntimeTrustedSiteV1, error) {
	if at < 3 {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt privileged load at %d has no instruction prefix",
			at,
		)
	}
	instruction := at - 3
	if !bytes.Equal(code[instruction:instruction+3], []byte{0x4c, 0x8d, 0x1d}) {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt privileged load at %d is not lea r11",
			instruction,
		)
	}
	return RuntimeTrustedSiteV1{
		PatchKind:         RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: uint64(instruction),
		PatchOffset:       uint64(at),
		PatchWidth:        4, TargetOffset: 0,
		InstructionBytes: 7, DisplacementOffset: 3,
	}, nil
}

// runtimeTrustedMemrtPlanSealTemplateV1 is the only instruction sequence a
// class-10 site may carry: the privileged register hands the plan base to an
// inline mprotect of the exact page extent with PROT_READ. No memory of the
// region is touched, so the seal reads nothing and writes nothing.
func runtimeTrustedMemrtPlanSealTemplateV1() []byte {
	template := []byte{0x4c, 0x89, 0xdf, 0xbe} // mov rdi,r11; mov esi,imm32
	template = binary.LittleEndian.AppendUint32(template, runtimeTrustedPlanPageExtentV1)
	template = append(template, 0xba, 1, 0, 0, 0)  // mov edx,PROT_READ
	template = append(template, 0xb8, 10, 0, 0, 0) // mov eax,SYS_mprotect
	return append(template, 0x0f, 0x05)            // syscall
}

// runtimeTrustedMemrtIsPlanSealV1 reports whether the plan-region load at the
// given displacement opens the whole-VMA seal instead of ordinary plan
// construction. Both start from the same region base, so the shape that follows
// is what separates them.
func runtimeTrustedMemrtIsPlanSealV1(code []byte, at uint32) bool {
	template := runtimeTrustedMemrtPlanSealTemplateV1()
	start := int(at) + 4
	if start+len(template) > len(code) {
		return false
	}
	return bytes.Equal(code[start:start+len(template)], template)
}

func runtimeTrustedMemrtLifecycleSiteV1(
	code []byte,
	at uint32,
	region uint32,
) (RuntimeTrustedSiteV1, error) {
	if at < 3 {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt lifecycle load at %d has no instruction prefix",
			at,
		)
	}
	instruction := at - 3
	if !bytes.Equal(code[instruction:instruction+3], []byte{0x4c, 0x8d, 0x1d}) {
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt lifecycle load at %d is not lea r11",
			instruction,
		)
	}
	var targetKind, accessClass, accessBytes uint32
	switch region {
	case runtimeTrustedMemrtRegionAuthorityV1:
		targetKind = runtimeTrustedTargetLifecycleAuthorityV1
		accessClass = runtimeTrustedAccessAuthorityRecordBaseV1
		accessBytes = 256
	case runtimeTrustedMemrtRegionMutableV1:
		targetKind = runtimeTrustedTargetLifecycleMutableV1
		accessClass = runtimeTrustedAccessMutableBootstrapRWV1
		accessBytes = 192
	case runtimeTrustedMemrtRegionEvidenceV1:
		targetKind = runtimeTrustedTargetLifecycleEvidenceV1
		accessClass = runtimeTrustedAccessEvidenceRecordRWV1
		accessBytes = 128
	case runtimeTrustedMemrtRegionPlanV1:
		targetKind = runtimeTrustedTargetTeardownPlanV1
		accessClass = runtimeTrustedAccessPlanBuildRWV1
		accessBytes = runtimeTrustedPlanLogicalBytesV1
		if runtimeTrustedMemrtIsPlanSealV1(code, at) {
			accessClass = runtimeTrustedAccessWholeVMAMprotectReadV1
			accessBytes = runtimeTrustedPlanPageExtentV1
		}
	default:
		return RuntimeTrustedSiteV1{}, fmt.Errorf(
			"runtime trusted memrt lifecycle region %d is not privileged",
			region,
		)
	}
	return RuntimeTrustedSiteV1{
		PatchKind:         RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: uint64(instruction),
		PatchOffset:       uint64(at),
		PatchWidth:        4, TargetKind: targetKind, TargetOffset: 0,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	}, nil
}

func runtimeTrustedProviderEntryDigestsV1() ([32]byte, [32]byte) {
	return sha256.Sum256([]byte("tetra.runtime-trusted.memrt-provider-entry.contract.v1\n")),
		sha256.Sum256([]byte("tetra.runtime-trusted.memrt-provider-entry.call-abi.v1\n"))
}

func runtimeTrustedMemrtSymbolCallABIDigestV1(symbol tobj.Symbol) [32]byte {
	return sha256.Sum256([]byte(fmt.Sprintf(
		"schema=tetra.runtime-trusted.memrt-sysv-call-abi.v1\n"+
			"target=linux-x64\n"+
			"name=%s\n"+
			"param_slots=%d\n"+
			"return_slots=%d\n"+
			"calling_convention=sysv-amd64\n",
		symbol.Name,
		symbol.ParamSlots,
		symbol.ReturnSlots,
	)))
}

func runtimeTrustedCoordinatorEntryDigestsV1() ([32]byte, [32]byte) {
	return sha256.Sum256([]byte("tetra.runtime-trusted.lifecycle-coordinator-entry.contract.v1\n")),
		sha256.Sum256([]byte("tetra.runtime-trusted.lifecycle-coordinator-entry.call-abi.v1\n"))
}

func sortRuntimeTrustedClosedTargetsV1(rows []RuntimeTrustedClosedTargetV1) {
	sort.Slice(rows, func(left, right int) bool {
		if rows[left].Namespace != rows[right].Namespace {
			return rows[left].Namespace < rows[right].Namespace
		}
		if compared := bytes.Compare([]byte(rows[left].Name), []byte(rows[right].Name)); compared != 0 {
			return compared < 0
		}
		if rows[left].UseMask != rows[right].UseMask {
			return rows[left].UseMask < rows[right].UseMask
		}
		return rows[left].RelocKindMask < rows[right].RelocKindMask
	})
}
