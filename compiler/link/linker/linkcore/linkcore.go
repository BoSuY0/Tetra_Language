package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/codegenvariant"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

type DataDisp32Reloc struct {
	At        int
	TargetOff int
}

type RDataDisp32Reloc struct {
	At        int
	TargetOff int
}

type DataAbs32Reloc struct {
	At        int
	TargetOff int
}

type FuncAbs32Reloc struct {
	At        int
	TargetOff int
}

type DataFuncDisp32Reloc struct {
	At        int
	TargetOff int
}

type DataFuncAbs64Reloc struct {
	At        int
	TargetOff int
}

type DataDataAbs64Reloc struct {
	At        int
	TargetOff int
}

// BSSDisp32Reloc is a PC-relative code reference into the merged NOBITS
// region. The target resolves it once it knows the region's virtual address.
type BSSDisp32Reloc struct {
	At        int
	TargetOff int
}

type IATDisp32Reloc struct {
	At   int
	Name string
}

type ImportCallRel32Reloc struct {
	At   int
	Name string
}

type runtimeTrustDeferredCallV1 struct {
	At   int
	Name string
}

type runtimeTrustOrdinaryBindingV1 struct {
	plan                 *RuntimeTrustPlanV1
	providerSymbols      map[string]tobj.Symbol
	deferredCalls        []runtimeTrustDeferredCallV1
	deferredPrivateRoots []int
	islandBootstrapAt    int
	hasIslandBootstrap   bool
	textDigest           [32]byte
	rdataDigest          [32]byte
	dataDigest           [32]byte
}

type Result struct {
	Text  []byte
	RData []byte
	Data  []byte

	Symbols      map[string]int
	RDataSymbols map[string]int
	DataSymbols  map[string]int
	CExports     map[string]int

	RDataRelocs        []RDataDisp32Reloc
	DataRelocs         []DataDisp32Reloc
	DataAbsRelocs      []DataAbs32Reloc
	FuncAbsRelocs      []FuncAbs32Reloc
	DataFuncDispRelocs []DataFuncDisp32Reloc
	DataFuncAbsRelocs  []DataFuncAbs64Reloc
	DataDataAbsRelocs  []DataDataAbs64Reloc
	IATRelocs          []IATDisp32Reloc
	ImportCalls        []ImportCallRel32Reloc
	cImports           []cImportRelocation
	BSSRelocs          []BSSDisp32Reloc

	// RDataAlign is the alignment the target must give the read-only region,
	// and BSSSize bytes of zero NOBITS memory must follow the writable data at
	// BSSAlign. Both alignments are powers of two; zero means the default.
	RDataAlign int
	BSSSize    int
	BSSAlign   int

	ObjectContractProfile tobj.ObjectRequirementProfileV1
	ObjectContractTable   []byte
	CapabilityUnionDigest [32]byte
	EntryOffset           int

	privateMemrtRootDataOffset int
	hasPrivateMemrtRoot        bool
	hostedIsland               bool
	objectBSSBases             map[*tobj.Object]int
	runtimeTrustOrdinary       *runtimeTrustOrdinaryBindingV1
	p68OriginLedgerV3          *p68OriginLedgerV3
	normalStackOriginLedgerV2  *kernelNormalStackOriginLedgerV2
}

const (
	objectCodeAlignment  = 16
	objectRDataAlignment = 64
	objectDataAlignment  = 64
)

func LinkX64Objects(
	objects []*tobj.Object,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	return linkX64ObjectsV1(
		objects,
		nil,
		nil,
		false,
		mainName,
		entryStub,
		entryStubCallAt,
		entryOffset,
		expectedEntryParamSlots...,
	)
}

// LinkX64HostedIslandObjects places the exact provider and companions in a
// Linux dynamic executable. This product has no static RTM plan or seal.
func LinkX64HostedIslandObjects(
	objects []*tobj.Object, mainName string, entryStub []byte, entryStubCallAt, entryParamSlots int,
) (*Result, error) {
	return linkX64ObjectsWithNormalStackOriginCandidateV2(
		objects, nil, nil, false, false, true, mainName, entryStub, entryStubCallAt, 0,
		entryParamSlots,
	)
}

// LinkX64ObjectsWithRequirementRootsV1 merges authenticated, non-object
// requirement roots into the contract union before code placement and LTO.
// The roots cannot contribute symbols, relocations, or object bytes.
func LinkX64ObjectsWithRequirementRootsV1(
	objects []*tobj.Object,
	requirementRoots []tobj.ObjectRequirementProfileV1,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	return linkX64ObjectsV1(
		objects,
		requirementRoots,
		nil,
		false,
		mainName,
		entryStub,
		entryStubCallAt,
		entryOffset,
		expectedEntryParamSlots...,
	)
}

// LinkX64ObjectsWithRuntimeTrustPlanV1 removes the exact ordinary Memory
// provider from the final image and retains only capability-bound relocations
// to the authenticated provider held by plan. The excluded provider contributes
// its validated requirement profile, but no replaceable Code, RData, or Data.
func LinkX64ObjectsWithRuntimeTrustPlanV1(
	plan *RuntimeTrustPlanV1,
	objects []*tobj.Object,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	if plan == nil || plan.invocation == nil || plan.provider == nil ||
		plan.state.Load() != runtimeTrustPlanReadyV1 {
		return nil, fmt.Errorf("RTM1002 origin_missing: runtime trust plan is not READY")
	}
	if err := validateCodegenVariantSetV1(objects); err != nil {
		return nil, err
	}
	filtered := make([]*tobj.Object, 0, len(objects))
	var provider *tobj.Object
	for _, object := range objects {
		if !isExactMemoryRuntimeV2FullProviderV1(object) {
			filtered = append(filtered, object)
			continue
		}
		if provider != nil {
			return nil, fmt.Errorf("multiple exact full Memory providers")
		}
		provider = object
	}
	if provider == nil {
		return nil, fmt.Errorf(
			"RTM1015 declaration_or_union_mismatch: exact full Memory provider is absent",
		)
	}
	if err := validateObjectBeforeLink(provider, false); err != nil {
		return nil, err
	}
	binding, err := runtimeTrustOrdinaryBindingForProviderV1(plan, provider)
	if err != nil {
		return nil, err
	}
	roots, err := plan.RequirementRootsV1()
	if err != nil {
		return nil, err
	}
	roots = append(roots, tobj.CloneObjectRequirementProfileV1(*provider.RequirementProfile))
	result, err := linkX64ObjectsV1(
		filtered,
		roots,
		binding,
		false,
		mainName,
		entryStub,
		entryStubCallAt,
		entryOffset,
		expectedEntryParamSlots...,
	)
	if err != nil {
		return nil, err
	}
	binding.textDigest = sha256.Sum256(result.Text)
	binding.rdataDigest = sha256.Sum256(result.RData)
	binding.dataDigest = sha256.Sum256(result.Data)
	binding.islandBootstrapAt, binding.hasIslandBootstrap =
		result.Symbols[runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol]
	plan.invocation.mu.Lock()
	defer plan.invocation.mu.Unlock()
	if plan.state.Load() != runtimeTrustPlanReadyV1 || plan.ordinaryBinding != nil {
		return nil, permitReuseV1("runtime trust ordinary binding is not new")
	}
	plan.ordinaryBinding = binding
	return result, nil
}

func runtimeTrustOrdinaryBindingForProviderV1(
	plan *RuntimeTrustPlanV1,
	provider *tobj.Object,
) (*runtimeTrustOrdinaryBindingV1, error) {
	trustedSymbols := make(map[string]tobj.Symbol, len(plan.provider.symbols))
	for _, symbol := range plan.provider.symbols {
		if _, duplicate := trustedSymbols[symbol.Name]; duplicate {
			return nil, fmt.Errorf(
				"RTM1016 closed_target_violation: authenticated provider duplicates %q",
				symbol.Name,
			)
		}
		trustedSymbols[symbol.Name] = symbol
	}
	ordinarySymbols := make(map[string]tobj.Symbol, len(provider.Symbols))
	for _, symbol := range provider.Symbols {
		if _, duplicate := ordinarySymbols[symbol.Name]; duplicate {
			return nil, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: ordinary provider duplicates %q",
				symbol.Name,
			)
		}
		ordinarySymbols[symbol.Name] = symbol
	}
	selected := make(map[string]tobj.Symbol)
	for _, name := range runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols() {
		ordinary, ordinaryOK := ordinarySymbols[name]
		trusted, trustedOK := trustedSymbols[name]
		if !ordinaryOK || !trustedOK || ordinary.Section != tobj.SymbolSectionCodeV1 ||
			trusted.Section != tobj.SymbolSectionCodeV1 || !ordinary.HasSignature ||
			!trusted.HasSignature || ordinary.ParamSlots != trusted.ParamSlots ||
			ordinary.ReturnSlots != trusted.ReturnSlots || !ordinary.HasContractDigest ||
			!trusted.HasContractDigest || ordinary.ContractDigest != trusted.ContractDigest ||
			!trusted.HasCallABIDigest || uint64(trusted.Offset) >= uint64(len(plan.provider.Code)) {
			return nil, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: Memory provider symbol %q",
				name,
			)
		}
		selected[name] = trusted
	}
	return &runtimeTrustOrdinaryBindingV1{
		plan: plan, providerSymbols: selected,
	}, nil
}

func linkX64ObjectsV1(
	objects []*tobj.Object,
	requirementRoots []tobj.ObjectRequirementProfileV1,
	runtimeTrust *runtimeTrustOrdinaryBindingV1,
	runtimeTrustDiscovery bool,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	return linkX64ObjectsWithNormalStackOriginCandidateV2(
		objects, requirementRoots, runtimeTrust, runtimeTrustDiscovery,
		false, false, mainName, entryStub, entryStubCallAt, entryOffset,
		expectedEntryParamSlots...,
	)
}

func linkX64ObjectsWithNormalStackOriginCandidateV2(
	objects []*tobj.Object,
	requirementRoots []tobj.ObjectRequirementProfileV1,
	runtimeTrust *runtimeTrustOrdinaryBindingV1,
	runtimeTrustDiscovery bool,
	captureNormalStackOrigin bool,
	hostedIsland bool,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots ...int,
) (*Result, error) {
	if captureNormalStackOrigin && (runtimeTrust != nil || runtimeTrustDiscovery) {
		return nil, fmt.Errorf("normal-stack candidate origin cannot acquire RTM authority")
	}
	if islandConsumerEntryV2(mainName) || islandBackingEntryV1(mainName) ||
		mainName == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol {
		return nil, fmt.Errorf("ISLANDTRUST3006 private Island entry cannot be the program entry")
	}
	entryParamSlots, err := validateLinkInvocation(
		objects,
		mainName,
		entryStub,
		entryStubCallAt,
		entryOffset,
		expectedEntryParamSlots,
	)
	if err != nil {
		return nil, err
	}
	if err := validateCodegenVariantSetV1(objects); err != nil {
		return nil, err
	}

	objs := append([]*tobj.Object(nil), objects...)
	profiles := make([]tobj.ObjectRequirementProfileV1, 0, len(objs))
	modules := make(map[string]struct{}, len(objs))
	var target string
	for _, obj := range objs {
		if err := validateObjectBeforeLink(obj, hostedIsland); err != nil {
			return nil, err
		}
		if target == "" {
			target = obj.Target
		} else if obj.Target != target {
			return nil, fmt.Errorf(
				"mixed object targets: %q vs %q (module %q)",
				target,
				obj.Target,
				obj.Module,
			)
		}
		if _, exists := modules[obj.Module]; exists {
			return nil, fmt.Errorf("duplicate object module %q", obj.Module)
		}
		modules[obj.Module] = struct{}{}
		profiles = append(profiles, *obj.RequirementProfile)
	}
	if err := validateIslandRuntimeClosureV2(objs, runtimeTrust,
		runtimeTrustDiscovery, hostedIsland); err != nil {
		return nil, err
	}
	for index, root := range requirementRoots {
		if err := tobj.ValidateObjectRequirementProfileV1(root); err != nil {
			return nil, fmt.Errorf("object contract requirement root %d: %w", index, err)
		}
		if root.Target != target {
			return nil, fmt.Errorf(
				"object contract requirement root %d target mismatch %q and %q",
				index,
				target,
				root.Target,
			)
		}
		profiles = append(profiles, tobj.CloneObjectRequirementProfileV1(root))
	}
	sort.Slice(objs, func(i, j int) bool {
		return bytes.Compare([]byte(objs[i].Module), []byte(objs[j].Module)) < 0
	})

	union, err := tobj.MergeObjectRequirementProfilesV1(profiles...)
	if err != nil {
		return nil, fmt.Errorf("object contract union: %w", err)
	}
	table, err := tobj.ObjectContractTableBytesV1(union)
	if err != nil {
		return nil, fmt.Errorf("object contract union: %w", err)
	}
	unionDigest := sha256.Sum256(table)

	textLen, rdataLen, dataLen := linkedSectionLengthsV1(len(entryStub), len(table), objs)
	text := append(linkedSectionBufferV1(textLen), entryStub...)
	rdata := append(linkedSectionBufferV1(rdataLen), table...)
	data := make([]byte, 0, dataLen)
	textBases := make(map[*tobj.Object]int, len(objs))
	rdataBases := make(map[*tobj.Object]int, len(objs))
	dataBases := make(map[*tobj.Object]int, len(objs))
	bssBases := make(map[*tobj.Object]int, len(objs))
	rdataAlign := 0
	bssSize := 0
	bssAlign := 0
	for _, obj := range objs {
		text = appendAlignment(text, objectCodeAlignment)
		textBases[obj] = len(text)
		text = append(text, obj.Code...)

		if len(obj.RData) != 0 {
			rdata = appendAlignment(rdata, objectRDataAlignment)
		}
		rdataBases[obj] = len(rdata)
		rdata = append(rdata, obj.RData...)
		if len(obj.RData) != 0 || obj.RDataAlign != 0 {
			align, err := tobj.SectionAlignment(obj.RDataAlign)
			if err != nil {
				return nil, fmt.Errorf(
					"module %q read-only data: %w", obj.Module, err,
				)
			}
			if align > rdataAlign {
				rdataAlign = align
			}
		}

		if len(obj.Data) != 0 {
			data = appendAlignment(data, objectDataAlignment)
		}
		dataBases[obj] = len(data)
		data = append(data, obj.Data...)

		if obj.BSSBytes > 0 {
			align, err := tobj.SectionAlignment(obj.BSSAlign)
			if err != nil {
				return nil, fmt.Errorf(
					"module %q NOBITS: %w", obj.Module, err,
				)
			}
			if align > bssAlign {
				bssAlign = align
			}
			base := alignUpInt(bssSize, align)
			bssBases[obj] = base
			bssSize = base + int(obj.BSSBytes)
		} else if obj.BSSAlign != 0 {
			return nil, fmt.Errorf(
				"module %q declares a NOBITS alignment without NOBITS bytes",
				obj.Module,
			)
		}
	}

	codeSymbols := make(map[string]int)
	cExports := make(map[string]int)
	rdataSymbols := make(map[string]int, len(union.Rows)+1)
	dataSymbols := make(map[string]int)
	symbolSigs := make(map[string]tobj.Symbol)
	allSymbols := make(map[string]struct{})
	rdataSymbols[tobj.ObjectContractUnionSymbolV1] = 0
	allSymbols[tobj.ObjectContractUnionSymbolV1] = struct{}{}
	for index, row := range union.Rows {
		name := tobj.ObjectContractKindSymbolV1(row.Kind)
		rdataSymbols[name] = 16 + index*40 + 8
		allSymbols[name] = struct{}{}
	}
	for _, obj := range objs {
		for _, sym := range obj.Symbols {
			if runtimeTrust != nil {
				if _, reserved := runtimeTrust.providerSymbols[sym.Name]; reserved {
					return nil, fmt.Errorf(
						"RTM1016 closed_target_violation: ordinary object defines authenticated provider symbol %q",
						sym.Name,
					)
				}
			}
			if _, exists := allSymbols[sym.Name]; exists {
				return nil, fmt.Errorf("duplicate symbol %q", sym.Name)
			}
			allSymbols[sym.Name] = struct{}{}
			switch sym.Section {
			case tobj.SymbolSectionCodeV1:
				codeSymbols[sym.Name] = textBases[obj] + int(sym.Offset)
				if sym.NativeExport {
					cExports[sym.Name] = textBases[obj] + int(sym.Offset)
				}
				if sym.HasSignature {
					symbolSigs[sym.Name] = sym
				}
			case tobj.SymbolSectionRDataV1:
				rdataSymbols[sym.Name] = rdataBases[obj] + int(sym.Offset)
			case tobj.SymbolSectionDataV1:
				dataSymbols[sym.Name] = dataBases[obj] + int(sym.Offset)
			}
		}
	}

	mainOffset, ok := codeSymbols[mainName]
	if !ok {
		return nil, fmt.Errorf("missing entry symbol %q", mainName)
	}
	if sig, ok := symbolSigs[mainName]; ok &&
		(sig.ParamSlots != entryParamSlots || sig.ReturnSlots != 1) {
		return nil, fmt.Errorf(
			"entry symbol %q has incompatible signature params=%d returns=%d",
			mainName,
			sig.ParamSlots,
			sig.ReturnSlots,
		)
	}
	if err := x64.PatchRel32(text, entryStubCallAt, mainOffset); err != nil {
		return nil, err
	}

	result := &Result{
		Text:                  text,
		RData:                 rdata,
		Data:                  data,
		Symbols:               codeSymbols,
		RDataSymbols:          rdataSymbols,
		DataSymbols:           dataSymbols,
		CExports:              cExports,
		ObjectContractProfile: union,
		ObjectContractTable:   append([]byte(nil), table...),
		CapabilityUnionDigest: unionDigest,
		EntryOffset:           entryOffset,
		RDataAlign:            rdataAlign,
		BSSSize:               bssSize,
		BSSAlign:              bssAlign,
		objectBSSBases:        bssBases,
		runtimeTrustOrdinary:  runtimeTrust,
		hostedIsland:          hostedIsland,
	}
	for _, obj := range objs {
		if !isExactMemoryRuntimeV2FullProviderV1(obj) &&
			!(hostedIsland && IsExactHostedIslandMemoryProvider(obj)) {
			continue
		}
		if result.hasPrivateMemrtRoot {
			return nil, fmt.Errorf("multiple exact full Memory providers")
		}
		result.privateMemrtRootDataOffset = dataBases[obj]
		result.hasPrivateMemrtRoot = true
	}
	if runtimeTrust != nil {
		// Capture the actual placement maps from this ordinary RTM link, not
		// offsets later inferred from names or caller-provided image fields.
		// applyObjectRelocations below mutates Result bytes and relocation
		// vectors only; it never changes source TOBJ sections or wire fields.
		placements := make(map[*tobj.Object]p68ObjectPlacementV3, len(objs))
		for _, obj := range objs {
			bssBase := -1
			if obj.BSSBytes != 0 {
				var ok bool
				bssBase, ok = bssBases[obj]
				if !ok {
					return nil, fmt.Errorf("P68 origin: linked NOBITS base is missing")
				}
			}
			placements[obj] = p68ObjectPlacementV3{
				codeBase: textBases[obj], rdataBase: rdataBases[obj],
				dataBase: dataBases[obj], bssBase: bssBase,
			}
		}
		ledger, err := captureP68OriginLedgerV3(result, objs, placements)
		if err != nil {
			return nil, err
		}
		result.p68OriginLedgerV3 = ledger
	}
	for _, obj := range objs {
		if err := applyObjectRelocations(result, obj, textBases, rdataBases, dataBases); err != nil {
			return nil, err
		}
	}
	if captureNormalStackOrigin {
		placements := make(map[*tobj.Object]p68ObjectPlacementV3, len(objs))
		for _, obj := range objs {
			bssBase := -1
			if obj.BSSBytes != 0 {
				var ok bool
				bssBase, ok = bssBases[obj]
				if !ok {
					return nil, fmt.Errorf("normal-stack candidate NOBITS placement is absent")
				}
			}
			placements[obj] = p68ObjectPlacementV3{
				codeBase: textBases[obj], rdataBase: rdataBases[obj],
				dataBase: dataBases[obj], bssBase: bssBase,
			}
		}
		ledger, err := captureKernelNormalStackOriginLedgerV2(result, objs, placements)
		if err != nil {
			return nil, err
		}
		result.normalStackOriginLedgerV2 = ledger
	}
	return result, nil
}

func validateLinkInvocation(
	objects []*tobj.Object,
	mainName string,
	entryStub []byte,
	entryStubCallAt int,
	entryOffset int,
	expectedEntryParamSlots []int,
) (int, error) {
	if mainName == "" {
		return 0, fmt.Errorf("missing main entry name")
	}
	if len(objects) == 0 {
		return 0, fmt.Errorf("no objects to link")
	}
	if entryStubCallAt < 0 || entryStubCallAt+4 > len(entryStub) {
		return 0, fmt.Errorf("entry stub call patch out of range")
	}
	if entryOffset < 0 || entryOffset > len(entryStub) {
		return 0, fmt.Errorf("entry offset out of range")
	}
	if len(expectedEntryParamSlots) > 1 {
		return 0, fmt.Errorf("multiple entry parameter contracts")
	}
	entryParamSlots := 0
	if len(expectedEntryParamSlots) == 1 {
		entryParamSlots = expectedEntryParamSlots[0]
	}
	if entryParamSlots < 0 {
		return 0, fmt.Errorf("negative entry parameter contract")
	}
	return entryParamSlots, nil
}

func validateObjectBeforeLink(obj *tobj.Object, hostedIsland bool) error {
	if obj == nil {
		return fmt.Errorf("nil object")
	}
	if obj.WireVersion() != tobj.CurrentObjectVersion() || obj.RequirementProfile == nil {
		return fmt.Errorf(
			"%s: module %q",
			tobj.StaleObjectRebuildRequiredDiagnosticV1,
			obj.Module,
		)
	}
	if obj.Target == "" {
		return fmt.Errorf("missing object target for module %q", obj.Module)
	}
	if err := tobj.ValidateCodegenCacheVariantAttestation(
		obj.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf(
			"invalid codegen cache variant attestation for module %q: %w",
			obj.Module,
			err,
		)
	}
	if err := codegenvariant.ValidateIntelTargetBinding(
		obj.Target,
		obj.CodegenCacheVariant,
	); err != nil {
		return fmt.Errorf(
			"invalid Intel codegen variant target binding for module %q: %w",
			obj.Module,
			err,
		)
	}
	if err := validateObjectEmittedISARequirement(obj); err != nil {
		return fmt.Errorf(
			"invalid emitted ISA requirement for module %q: %w",
			obj.Module,
			err,
		)
	}
	if !utf8.ValidString(obj.Module) || strings.IndexByte(obj.Module, 0) >= 0 {
		return fmt.Errorf("invalid object module identity")
	}
	if obj.RequirementProfile.Target != obj.Target {
		return fmt.Errorf("object contract table target mismatch for module %q", obj.Module)
	}
	if err := tobj.ValidateObjectRequirementProfileV1(*obj.RequirementProfile); err != nil {
		return fmt.Errorf(
			"%s: module %q: %w",
			tobj.StaleObjectRebuildRequiredDiagnosticV1,
			obj.Module,
			err,
		)
	}
	if err := ValidateStructuredScopeObjectV1(obj); err != nil {
		return fmt.Errorf("module %q: %w", obj.Module, err)
	}
	for _, value := range []string{
		obj.Target,
		obj.Module,
		obj.CompilerVersion,
		obj.PublicAPIHash,
		obj.MemoryPlanSchema,
		obj.MemoryPlanDigest,
		obj.MemoryLoweringSchema,
		obj.MemoryLoweringDigest,
	} {
		if tobj.IsLifecycleReservedSymbolV1(value) &&
			!tobj.MayDefineLifecycleSymbolsV1(obj.Module) {
			return fmt.Errorf("ordinary object names reserved lifecycle symbol %q", value)
		}
	}
	local := make(map[string]struct{}, len(obj.Symbols))
	for _, sym := range obj.Symbols {
		if sym.Name == "" || !utf8.ValidString(sym.Name) || strings.IndexByte(sym.Name, 0) >= 0 {
			return fmt.Errorf("invalid symbol name in module %q", obj.Module)
		}
		if _, exists := local[sym.Name]; exists {
			return fmt.Errorf("duplicate symbol %q inside module %q", sym.Name, obj.Module)
		}
		local[sym.Name] = struct{}{}
		if tobj.IsLifecycleReservedSymbolV1(sym.Name) &&
			!tobj.MayDefineLifecycleSymbolsV1(obj.Module) {
			return fmt.Errorf("ordinary object defines reserved lifecycle symbol %q", sym.Name)
		}
		if sym.Name == tobj.ObjectContractUnionSymbolV1 {
			return fmt.Errorf("ordinary object defines reserved object-contract union symbol")
		}
		if _, reserved := tobj.ParseObjectContractKindSymbolV1(sym.Name); reserved {
			return fmt.Errorf(
				"ordinary object defines reserved object-contract kind symbol %q",
				sym.Name,
			)
		}
		sectionSize := 0
		switch sym.Section {
		case tobj.SymbolSectionCodeV1:
			sectionSize = len(obj.Code)
		case tobj.SymbolSectionRDataV1:
			sectionSize = len(obj.RData)
		case tobj.SymbolSectionDataV1:
			sectionSize = len(obj.Data)
		default:
			return fmt.Errorf("invalid symbol section %d for %q", sym.Section, sym.Name)
		}
		if uint64(sym.Offset) >= uint64(sectionSize) {
			return fmt.Errorf(
				"symbol offset out of range for %q in module %q",
				sym.Name,
				obj.Module,
			)
		}
		if sym.Section != tobj.SymbolSectionCodeV1 &&
			(sym.HasSignature || sym.ParamSlots != 0 || sym.ReturnSlots != 0) {
			return fmt.Errorf("non-Code symbol %q has call signature metadata", sym.Name)
		}
	}
	for _, reloc := range obj.Relocs {
		if !utf8.ValidString(reloc.Name) || strings.IndexByte(reloc.Name, 0) >= 0 {
			return fmt.Errorf("invalid relocation name in module %q", obj.Module)
		}
		if tobj.IsLifecycleReservedSymbolV1(reloc.Name) &&
			!tobj.MayDefineLifecycleSymbolsV1(obj.Module) {
			return fmt.Errorf("ordinary object relocates reserved lifecycle symbol %q", reloc.Name)
		}
		if reloc.Name == runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 &&
			!isExactPrivateMemrtRootOwnerV2(obj, hostedIsland) {
			return fmt.Errorf("private memrt root relocation has an unauthenticated origin")
		}
	}
	return nil
}

func validateCodegenVariantSetV1(objects []*tobj.Object) error {
	var variant string
	var variantModule string
	for _, obj := range objects {
		if obj == nil || obj.CodegenCacheVariant == "" {
			continue
		}
		if variant == "" {
			variant = obj.CodegenCacheVariant
			variantModule = obj.Module
			continue
		}
		if obj.CodegenCacheVariant != variant {
			return fmt.Errorf(
				("mixed codegen cache variants: module %q uses %q; " +
					"module %q uses %q"),
				variantModule,
				variant,
				obj.Module,
				obj.CodegenCacheVariant,
			)
		}
	}
	return nil
}

func validateObjectEmittedISARequirement(obj *tobj.Object) error {
	if obj == nil {
		return fmt.Errorf("missing object")
	}
	if err := tobj.ValidateEmittedISARequirementAttestation(
		obj.EmittedISARequirement,
	); err != nil {
		return err
	}
	return x64.ValidatePersistedEmittedISARequirement(
		obj.EmittedISARequirement,
		obj.CodegenCacheVariant,
	)
}

func applyObjectRelocations(
	result *Result,
	obj *tobj.Object,
	textBases, rdataBases, dataBases map[*tobj.Object]int,
) error {
	textBase := textBases[obj]
	rdataBase := rdataBases[obj]
	dataBase := dataBases[obj]
	for _, reloc := range obj.Relocs {
		if result.runtimeTrustOrdinary != nil {
			if _, trustedTarget := result.runtimeTrustOrdinary.providerSymbols[reloc.Name]; trustedTarget {
				if (reloc.Kind != tobj.RelocCallRel32 && reloc.Kind != tobj.RelocFuncAddrDisp32) ||
					reloc.Addend != 0 {
					return fmt.Errorf(
						"RTM1016 closed_target_violation: ordinary provider relocation kind %d for %q",
						reloc.Kind,
						reloc.Name,
					)
				}
				at, err := checkedPatchOffset(
					textBase,
					reloc.At,
					4,
					len(result.Text),
					"runtime trust provider relocation",
				)
				if err != nil {
					return err
				}
				result.runtimeTrustOrdinary.deferredCalls = append(
					result.runtimeTrustOrdinary.deferredCalls,
					runtimeTrustDeferredCallV1{At: at, Name: reloc.Name},
				)
				continue
			}
			if reloc.Name == runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 {
				if reloc.Kind != tobj.RelocDataDisp32 || reloc.Addend != 0 ||
					!isExactPrivateMemrtRootOwnerV2(obj, false) {
					return fmt.Errorf("private memrt root relocation is invalid")
				}
				at, err := checkedPatchOffset(
					textBase,
					reloc.At,
					4,
					len(result.Text),
					"private memrt root relocation",
				)
				if err != nil {
					return err
				}
				result.runtimeTrustOrdinary.deferredPrivateRoots = append(
					result.runtimeTrustOrdinary.deferredPrivateRoots,
					at,
				)
				continue
			}
		}
		switch reloc.Kind {
		case tobj.RelocCCallRel32, tobj.RelocCGOTDisp32:
			if err := applyInternalCRelocation(result, obj, textBase, reloc); err != nil {
				return err
			}
		case tobj.RelocCallRel32, tobj.RelocFuncAddrDisp32:
			if reloc.Name == "" || reloc.Addend != 0 {
				return fmt.Errorf(
					"code relocation kind %d has invalid name or addend in module %q",
					reloc.Kind,
					obj.Module,
				)
			}
			target, ok := result.Symbols[reloc.Name]
			if !ok {
				return fmt.Errorf("unresolved Code symbol %q", reloc.Name)
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"code relocation",
			)
			if err != nil {
				return err
			}
			if err := x64.PatchRel32(result.Text, at, target); err != nil {
				return err
			}
		case tobj.RelocFuncAddrAbs32:
			if reloc.Name == "" || reloc.Addend != 0 {
				return fmt.Errorf(
					"function address relocation has invalid name or addend in module %q",
					obj.Module,
				)
			}
			target, ok := result.Symbols[reloc.Name]
			if !ok {
				return fmt.Errorf("unresolved Code symbol %q", reloc.Name)
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"function address relocation",
			)
			if err != nil {
				return err
			}
			result.FuncAbsRelocs = append(
				result.FuncAbsRelocs,
				FuncAbs32Reloc{At: at, TargetOff: target},
			)
		case tobj.RelocBSSDisp32:
			if reloc.Name != "" ||
				uint64(reloc.Addend) >= uint64(obj.BSSBytes) {
				return fmt.Errorf(
					"NOBITS relocation out of range in module %q", obj.Module,
				)
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"NOBITS relocation",
			)
			if err != nil {
				return err
			}
			result.BSSRelocs = append(
				result.BSSRelocs,
				BSSDisp32Reloc{
					At:        at,
					TargetOff: result.objectBSSBases[obj] + int(reloc.Addend),
				},
			)
		case tobj.RelocRDataDisp32:
			target, err := resolveRDataTarget(result, obj, rdataBase, reloc)
			if err != nil {
				return err
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"RData relocation",
			)
			if err != nil {
				return err
			}
			result.RDataRelocs = append(
				result.RDataRelocs,
				RDataDisp32Reloc{At: at, TargetOff: target},
			)
		case tobj.RelocDataDisp32:
			target, err := resolveDataTarget(result, obj, dataBase, reloc)
			if err != nil {
				return err
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"Data relocation",
			)
			if err != nil {
				return err
			}
			result.DataRelocs = append(
				result.DataRelocs,
				DataDisp32Reloc{At: at, TargetOff: target},
			)
		case tobj.RelocDataAbs32:
			if reloc.Name != "" || uint64(reloc.Addend) >= uint64(len(obj.Data)) {
				return fmt.Errorf(
					"absolute Data relocation target out of range in module %q",
					obj.Module,
				)
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"absolute Data relocation",
			)
			if err != nil {
				return err
			}
			result.DataAbsRelocs = append(result.DataAbsRelocs, DataAbs32Reloc{
				At: at, TargetOff: dataBase + int(reloc.Addend),
			})
		case tobj.RelocDataFuncDisp32, tobj.RelocDataFuncAbs64:
			width := 4
			if reloc.Kind == tobj.RelocDataFuncAbs64 {
				width = 8
			}
			if reloc.Name != "" || uint64(reloc.Addend) >= uint64(len(obj.Code)) {
				return fmt.Errorf(
					"Data-to-Code relocation target out of range in module %q",
					obj.Module,
				)
			}
			at, err := checkedPatchOffset(
				dataBase,
				reloc.At,
				width,
				len(result.Data),
				"Data-to-Code relocation",
			)
			if err != nil {
				return err
			}
			target := textBase + int(reloc.Addend)
			if reloc.Kind == tobj.RelocDataFuncDisp32 {
				result.DataFuncDispRelocs = append(
					result.DataFuncDispRelocs,
					DataFuncDisp32Reloc{At: at, TargetOff: target},
				)
			} else {
				result.DataFuncAbsRelocs = append(result.DataFuncAbsRelocs, DataFuncAbs64Reloc{At: at, TargetOff: target})
			}
		case tobj.RelocDataDataAbs64:
			if reloc.Name != "" || uint64(reloc.Addend) >= uint64(len(obj.Data)) {
				return fmt.Errorf(
					"Data-to-Data relocation target out of range in module %q",
					obj.Module,
				)
			}
			at, err := checkedPatchOffset(
				dataBase,
				reloc.At,
				8,
				len(result.Data),
				"Data-to-Data relocation",
			)
			if err != nil {
				return err
			}
			result.DataDataAbsRelocs = append(result.DataDataAbsRelocs, DataDataAbs64Reloc{
				At: at, TargetOff: dataBase + int(reloc.Addend),
			})
		case tobj.RelocIATDisp32:
			if reloc.Name == "" || reloc.Addend != 0 {
				return fmt.Errorf(
					"IAT relocation has invalid name or addend in module %q",
					obj.Module,
				)
			}
			at, err := checkedPatchOffset(textBase, reloc.At, 4, len(result.Text), "IAT relocation")
			if err != nil {
				return err
			}
			result.IATRelocs = append(result.IATRelocs, IATDisp32Reloc{At: at, Name: reloc.Name})
		case tobj.RelocDarwinGOTCallDisp32:
			entry, named := strings.CutPrefix(reloc.Name, "_")
			if obj.Target != "macos-x64" || !named || !tobj.ValidCLinkName(entry) ||
				reloc.Addend != 0 {
				return fmt.Errorf("invalid Darwin GOT call relocation in module %q", obj.Module)
			}
			at, err := checkedPatchOffset(textBase, reloc.At, 4, len(result.Text), "GOT call")
			if err != nil {
				return err
			}
			if reloc.At < 2 || result.Text[at-2] != 0xff || result.Text[at-1] != 0x15 {
				return fmt.Errorf("Darwin GOT relocation for %q does not name a call", reloc.Name)
			}
			result.IATRelocs = append(result.IATRelocs, IATDisp32Reloc{At: at, Name: reloc.Name})
		case tobj.RelocImportCallRel32:
			if reloc.Name == "" || reloc.Addend != 0 {
				return fmt.Errorf(
					"dynamic import call has invalid identity or addend in module %q",
					obj.Module,
				)
			}
			at, err := checkedPatchOffset(
				textBase,
				reloc.At,
				4,
				len(result.Text),
				"dynamic import call",
			)
			if err != nil {
				return err
			}
			result.ImportCalls = append(
				result.ImportCalls,
				ImportCallRel32Reloc{At: at, Name: reloc.Name},
			)
		default:
			return fmt.Errorf("unsupported relocation kind %d", reloc.Kind)
		}
	}
	return nil
}

func resolveRDataTarget(
	result *Result,
	obj *tobj.Object,
	rdataBase int,
	reloc tobj.Reloc,
) (int, error) {
	if reloc.Name == "" {
		if uint64(reloc.Addend) >= uint64(len(obj.RData)) {
			return 0, fmt.Errorf("RData relocation target out of range in module %q", obj.Module)
		}
		return rdataBase + int(reloc.Addend), nil
	}
	base, ok := result.RDataSymbols[reloc.Name]
	if !ok {
		return 0, fmt.Errorf("unresolved RData symbol %q", reloc.Name)
	}
	if reloc.Name == tobj.ObjectContractUnionSymbolV1 && reloc.Addend != 0 {
		return 0, fmt.Errorf("fixed object-contract union row addend is forbidden")
	}
	if _, reserved := tobj.ParseObjectContractKindSymbolV1(reloc.Name); reserved &&
		reloc.Addend != 0 {
		return 0, fmt.Errorf("fixed object-contract kind-row addend is forbidden")
	}
	target := uint64(base) + uint64(reloc.Addend)
	if target >= uint64(len(result.RData)) {
		return 0, fmt.Errorf("RData relocation target out of range for %q", reloc.Name)
	}
	return int(target), nil
}

func resolveDataTarget(
	result *Result,
	obj *tobj.Object,
	dataBase int,
	reloc tobj.Reloc,
) (int, error) {
	if reloc.Name == runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 {
		if reloc.Addend != 0 || !isExactPrivateMemrtRootOwnerV2(obj, result.hostedIsland) {
			return 0, fmt.Errorf("private memrt root relocation is invalid")
		}
		if !result.hasPrivateMemrtRoot {
			return 0, fmt.Errorf(
				"private memrt root relocation lacks the exact full Memory provider",
			)
		}
		if result.privateMemrtRootDataOffset < 0 ||
			result.privateMemrtRootDataOffset >= len(result.Data) {
			return 0, fmt.Errorf("private memrt root relocation target is out of range")
		}
		return result.privateMemrtRootDataOffset, nil
	}
	if reloc.Name == "" {
		if uint64(reloc.Addend) >= uint64(len(obj.Data)) {
			return 0, fmt.Errorf("Data relocation target out of range in module %q", obj.Module)
		}
		return dataBase + int(reloc.Addend), nil
	}
	base, ok := result.DataSymbols[reloc.Name]
	if !ok {
		return 0, fmt.Errorf("unresolved Data symbol %q", reloc.Name)
	}
	target := uint64(base) + uint64(reloc.Addend)
	if target >= uint64(len(result.Data)) {
		return 0, fmt.Errorf("Data relocation target out of range for %q", reloc.Name)
	}
	return int(target), nil
}

// The four maintenance providers share one module name, and the wire image
// carries it, so an object under another name has none of their digests. An
// object under that name is marshalled and hashed once, and its one digest is
// compared with all four identities.
func isExactMemoryRuntimeMaintenanceProviderV1(obj *tobj.Object) bool {
	if obj == nil || obj.Module != runtimeabi.MemoryRuntimeMaintenanceModuleV1 {
		return false
	}
	digest, ok := compilerRuntimeObjectDigestV1(obj)
	if !ok {
		return false
	}
	for _, expected := range [...]string{
		exactMemoryRuntimeMaintenanceObjectSHA256V1,
		exactMemoryRuntimeSurfaceMaintenanceObjectSHA256V1,
		exactMemoryRuntimeActorMaintenanceObjectSHA256V1,
		exactMemoryRuntimeActorSurfaceMaintenanceObjectSHA256V1,
	} {
		if digest == expected {
			return true
		}
	}
	return false
}

// The wire image carries the module name, so an object under another name
// cannot have the provider's digest. Checking the name first skips marshalling
// and hashing every other object of a link, such as the execution kernel.
func isExactMemoryRuntimeV2FullProviderV1(obj *tobj.Object) bool {
	return obj != nil && obj.Module == runtimeabi.MemoryRuntimeV2Module &&
		exactCompilerRuntimeObjectV1(obj, exactMemoryRuntimeV2FullObjectSHA256V1)
}

const (
	exactMemoryRuntimeMaintenanceObjectSHA256V1 = "0b446ccb887639d8fb13e5c251a474885" +
		"1916b6782db038ead41cc599b0de490"
	exactMemoryRuntimeSurfaceMaintenanceObjectSHA256V1 = "a965ad13a13d8c70d248ad3251c8b909" +
		"6ca7440f62a69312eaeb0f2da997f374"
	exactMemoryRuntimeActorMaintenanceObjectSHA256V1 = "dbc42794074bce4deb0bed1d1482690c" +
		"0fab38129183e80efe420473a0dfee7f"
	exactMemoryRuntimeActorSurfaceMaintenanceObjectSHA256V1 = "b55a2bbfbe9c55b6af7ba697ff58858c" +
		"5a2d4a3abf7466f387ead4dc6abfe846"
	exactMemoryRuntimeV2FullObjectSHA256V1 = "c58c0dcfc42bb3ef6d7c7f31d5d0d0d2" +
		"481fae943c3166bb1f3153d16efb5b1a"
)

// A digest is 64 hex characters, so an expected value of another length never
// matches.
func exactCompilerRuntimeObjectV1(obj *tobj.Object, expected string) bool {
	if obj == nil || len(expected) != 64 {
		return false
	}
	digest, ok := compilerRuntimeObjectDigestV1(obj)
	return ok && digest == expected
}

// compilerRuntimeObjectDigestV1 returns the lower-case hex SHA-256 of the
// authenticated wire image of obj, which must not be nil.
func compilerRuntimeObjectDigestV1(obj *tobj.Object) (string, bool) {
	// Target-feature attestations describe how the surrounding executable was
	// selected. They do not change this compiler-owned provider's authenticated
	// code, data, symbols, or relocations. Exclude these two envelope fields from
	// the exact provider identity so the same fixed provider can be linked into a
	// portable or an Intel-selected executable without weakening its byte-level
	// authentication.
	authenticated := *obj
	authenticated.CodegenCacheVariant = ""
	authenticated.EmittedISARequirement = ""
	digest, err := tobj.ObjectWireSHA256(&authenticated)
	if err != nil {
		return "", false
	}
	return hex.EncodeToString(digest[:]), true
}

func checkedPatchOffset(base int, offset uint32, width, limit int, label string) (int, error) {
	if base < 0 || width < 0 || limit < 0 {
		return 0, fmt.Errorf("%s out of range", label)
	}
	start := uint64(base) + uint64(offset)
	end := start + uint64(width)
	if end < start || end > uint64(limit) {
		return 0, fmt.Errorf("%s out of range", label)
	}
	return int(start), nil
}

// alignUpInt rounds value up to the next multiple of align, which must be a
// power of two.
func alignUpInt(value, align int) int {
	if align <= 1 {
		return value
	}
	return (value + align - 1) &^ (align - 1)
}

func appendAlignment(raw []byte, alignment int) []byte {
	padding := (-len(raw)) & (alignment - 1)
	return append(raw, make([]byte, padding)...)
}

// linkedSectionLengthsV1 returns the lengths the text, read-only data and
// data sections reach once the placement loop has put every object after the
// entry stub and the contract table. It sizes the section buffers only: the
// placement loop still decides every base and every byte.
func linkedSectionLengthsV1(
	entryStubLen, tableLen int, objs []*tobj.Object,
) (text, rdata, data int) {
	text, rdata = entryStubLen, tableLen
	for _, obj := range objs {
		text += (-text) & (objectCodeAlignment - 1)
		text += len(obj.Code)
		if len(obj.RData) != 0 {
			rdata += (-rdata) & (objectRDataAlignment - 1)
		}
		rdata += len(obj.RData)
		if len(obj.Data) != 0 {
			data += (-data) & (objectDataAlignment - 1)
		}
		data += len(obj.Data)
	}
	return text, rdata, data
}

// linkedSectionBufferV1 returns an empty buffer with room for a section of
// the given length. A section of no bytes stays nil, as it does when it
// grows by append.
func linkedSectionBufferV1(length int) []byte {
	if length == 0 {
		return nil
	}
	return make([]byte, 0, length)
}

func CollectImports(iatRelocs []IATDisp32Reloc, extra []string) []string {
	importSet := make(map[string]struct{}, len(iatRelocs)+len(extra))
	for _, name := range extra {
		importSet[name] = struct{}{}
	}
	for _, reloc := range iatRelocs {
		importSet[reloc.Name] = struct{}{}
	}
	imports := make([]string, 0, len(importSet))
	for name := range importSet {
		imports = append(imports, name)
	}
	sort.Strings(imports)
	return imports
}
