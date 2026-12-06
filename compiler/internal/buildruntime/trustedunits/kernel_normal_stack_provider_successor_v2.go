package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"sort"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	kernelNormalFullMemoryWireV2 = "c58c0dcfc42bb3ef6d7c7f31d5d0d0d2481fae943c3166bb1f3153d16efb5b1a"
	kernelNormalServiceWireV2    = "7ee6cda4db6db8b532df50265ae206bfeae38e059a0092518d386f6263b5901f"
)

// BuildRuntimeTrustedKernelNormalStackProviderCandidateV2 appends the exact
// private service to a byte-preserved full-Memory KernelCombined provider.
// The Memory process root, ledger and output are named Data targets. Lifecycle
// reads use the predecessor's single privileged NOBITS authority region; the
// fragment's independent BSS is never emitted. This distinct generator is not
// in a selected RTM manifest and grants no entry or P68 authority.
func BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(
	full, service *tobj.Object,
) (RuntimeTrustedUnitV1, error) {
	if err := kernelNormalPinSourceV2(full, kernelNormalFullMemoryWireV2, "full Memory"); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if err := kernelNormalPinSourceV2(
		service,
		kernelNormalServiceWireV2,
		"normal-stack service",
	); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if service.Module != "__memrt_kernel_normal_stack_candidate_v1" || len(service.Code) != 6579 ||
		len(service.Data) != runtimeabi.KernelNormalStackCandidateDataBytesV1 ||
		service.BSSBytes != 536576 || service.BSSAlign != 4096 ||
		len(service.Relocs) != 10 || len(service.Symbols) != 4 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"normal-stack service source sections changed: code bytes = %d", len(service.Code),
		)
	}
	units, err := BuildRuntimeTrustedUnitsV1(full)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if len(units) != 4 || units[1].Role != RuntimeTrustedRoleProviderV1 ||
		units[1].Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		units[1].GeneratorVersion != 1 || units[1].Object == nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("normal-stack predecessor provider is missing")
	}
	unit := units[1]
	predecessor := unit.Object
	codeBase, err := kernelNormalAppendBaseV2(len(predecessor.Code), len(service.Code), 16)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	dataBase, err := kernelNormalAppendBaseV2(len(predecessor.Data), len(service.Data), 64)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	rootName := runtimeTrustedMemrtDataTargetNameV1(0)
	if rootName != runtimeabi.MemoryActorChildRootSlotV1Symbol ||
		!actorChildExactDataTargetV3(predecessor, rootName, 0) ||
		!actorChildExactClosedDataTargetV3(unit.ClosedTargets, rootName) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"normal-stack process root is not the canonical Memory slot",
		)
	}
	ledgerName := runtimeTrustedMemrtDataTargetNameV1(dataBase)
	outputName := runtimeTrustedMemrtDataTargetNameV1(
		dataBase + runtimeabi.KernelNormalStackCandidateLedgerBytesV1,
	)
	if actorChildSymbolExistsV3(predecessor, ledgerName) ||
		actorChildSymbolExistsV3(predecessor, outputName) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("normal-stack private Data target collides")
	}
	object := *predecessor
	object.CompilerVersion = "tetra-runtime-trusted-kernel-normal-stack-provider-candidate-v2"
	object.Code = append(
		append([]byte(nil), predecessor.Code...),
		make([]byte, int(codeBase)-len(predecessor.Code))...)
	object.Code = append(object.Code, service.Code...)
	object.Data = append(
		append([]byte(nil), predecessor.Data...),
		make([]byte, int(dataBase)-len(predecessor.Data))...)
	object.Data = append(object.Data, service.Data...)
	object.RData = append([]byte(nil), predecessor.RData...)
	object.Symbols = append([]tobj.Symbol(nil), predecessor.Symbols...)
	object.Relocs = append([]tobj.Reloc(nil), predecessor.Relocs...)
	object.BSSBytes, object.BSSAlign = predecessor.BSSBytes, predecessor.BSSAlign
	for _, source := range service.Symbols {
		if actorChildSymbolExistsV3(&object, source.Name) {
			return RuntimeTrustedUnitV1{}, fmt.Errorf(
				"normal-stack service symbol collides: %q",
				source.Name,
			)
		}
		if source.Section == tobj.SymbolSectionCodeV1 {
			source.Offset += codeBase
			if source.HasSignature {
				source.HasCallABIDigest = true
				source.CallABIDigest = runtimeTrustedMemrtSymbolCallABIDigestV1(source)
			}
		} else if source.Section == tobj.SymbolSectionDataV1 {
			source.Offset += dataBase
		} else {
			return RuntimeTrustedUnitV1{}, fmt.Errorf("normal-stack service symbol section changed")
		}
		object.Symbols = append(object.Symbols, source)
	}
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name: ledgerName, Section: tobj.SymbolSectionDataV1, Offset: dataBase,
	})
	unit.ClosedTargets = append([]RuntimeTrustedClosedTargetV1(nil), unit.ClosedTargets...)
	for _, name := range []string{ledgerName, outputName} {
		unit.ClosedTargets = append(unit.ClosedTargets, RuntimeTrustedClosedTargetV1{
			Namespace: 1, RelocKindMask: 1 << 7, Name: name, UseMask: 4,
		})
	}
	sortRuntimeTrustedClosedTargetsV1(unit.ClosedTargets)
	unit.Sites = append([]RuntimeTrustedSiteV1(nil), unit.Sites...)
	var rootCount, ledgerCount, outputCount, lifecycleCount int
	for _, source := range service.Relocs {
		at := codeBase + source.At
		switch {
		case source.Kind == tobj.RelocDataDisp32 &&
			source.Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1 && source.Addend == 0:
			rootCount++
			object.Relocs = append(object.Relocs, tobj.Reloc{Kind: source.Kind, At: at, Name: rootName})
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "" && source.Addend == 0:
			ledgerCount++
			object.Relocs = append(object.Relocs, tobj.Reloc{Kind: source.Kind, At: at, Name: ledgerName})
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "" &&
			source.Addend == runtimeabi.KernelNormalStackCandidateLedgerBytesV1:
			outputCount++
			object.Relocs = append(object.Relocs, tobj.Reloc{Kind: source.Kind, At: at, Name: outputName})
		case source.Kind == tobj.RelocBSSDisp32 && source.Name == "" && source.Addend == 0:
			lifecycleCount++
			site, err := runtimeTrustedMemrtLifecycleSiteV1(
				object.Code,
				at,
				runtimeTrustedMemrtRegionAuthorityV1,
			)
			if err != nil {
				return RuntimeTrustedUnitV1{}, err
			}
			unit.Sites = append(unit.Sites, site)
		default:
			return RuntimeTrustedUnitV1{}, fmt.Errorf(
				"normal-stack service relocation is unsupported: %+v",
				source,
			)
		}
	}
	if rootCount != 2 || ledgerCount != 2 || outputCount != 2 || lifecycleCount != 4 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"normal-stack service relocation inventory changed: root=%d ledger=%d output=%d lifecycle=%d",
			rootCount,
			ledgerCount,
			outputCount,
			lifecycleCount,
		)
	}
	sort.Slice(
		unit.Sites,
		func(i, j int) bool { return unit.Sites[i].PatchOffset < unit.Sites[j].PatchOffset },
	)
	for index := range unit.Sites {
		unit.Sites[index].SiteOrdinal = uint32(index)
		if index != 0 &&
			unit.Sites[index].PatchOffset < unit.Sites[index-1].PatchOffset+uint64(
				unit.Sites[index-1].PatchWidth,
			) {
			return RuntimeTrustedUnitV1{}, fmt.Errorf("normal-stack privileged sites overlap")
		}
	}
	unit.GeneratorVersion = 4 // distinct from the frozen V1 and Actor/Task candidates
	unit.Object = &object
	if _, err := tobj.MarshalObject(unit.Object); err != nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("normal-stack provider candidate: %w", err)
	}
	return unit, nil
}

func kernelNormalPinSourceV2(object *tobj.Object, expected, label string) error {
	if object == nil {
		return fmt.Errorf("normal-stack %s source is absent", label)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(wire)) != expected {
		return fmt.Errorf("normal-stack %s source wire differs from canonical constructor", label)
	}
	return nil
}

func kernelNormalAppendBaseV2(prefix, suffix, alignment int) (uint32, error) {
	if prefix < 0 || suffix <= 0 || alignment <= 0 || alignment&(alignment-1) != 0 {
		return 0, fmt.Errorf("normal-stack appended section is invalid")
	}
	base := (uint64(prefix) + uint64(alignment-1)) &^ uint64(alignment-1)
	if base+uint64(suffix) > math.MaxInt32 {
		return 0, fmt.Errorf("normal-stack appended section exceeds rel32 range")
	}
	return uint32(base), nil
}

// BuildKernelNormalStackOrdinaryProviderCandidateV2 is a testable, unselected
// ordinary-link source. It shares the real full-Memory root Data slot and
// lifecycle BSS with the private service. It does not substitute for the RTM
// provider's privileged-site and final-image proof.
func BuildKernelNormalStackOrdinaryProviderCandidateV2(
	full, service *tobj.Object,
) (*tobj.Object, error) {
	if err := kernelNormalPinSourceV2(full, kernelNormalFullMemoryWireV2, "full Memory"); err != nil {
		return nil, err
	}
	if err := kernelNormalPinSourceV2(
		service,
		kernelNormalServiceWireV2,
		"normal-stack service",
	); err != nil {
		return nil, err
	}
	if full.BSSBytes != service.BSSBytes || full.BSSAlign != service.BSSAlign ||
		full.BSSBytes != 536576 || full.BSSAlign != 4096 {
		return nil, fmt.Errorf("normal-stack ordinary lifecycle extent differs")
	}
	codeBase, err := kernelNormalAppendBaseV2(len(full.Code), len(service.Code), 16)
	if err != nil {
		return nil, err
	}
	dataBase, err := kernelNormalAppendBaseV2(len(full.Data), len(service.Data), 64)
	if err != nil {
		return nil, err
	}
	object := *full
	// The full Memory source contains reserved private lifecycle symbols.
	// TOBJ requires their original module identity; CompilerVersion makes
	// this unselected composite a distinct producer wire.
	object.Module = full.Module
	object.CompilerVersion = "tetra-memrt-kernel-normal-stack-ordinary-candidate-v2"
	object.Code = append(
		append([]byte(nil), full.Code...),
		make([]byte, int(codeBase)-len(full.Code))...)
	object.Code = append(object.Code, service.Code...)
	object.Data = append(
		append([]byte(nil), full.Data...),
		make([]byte, int(dataBase)-len(full.Data))...)
	object.Data = append(object.Data, service.Data...)
	object.RData = append([]byte(nil), full.RData...)
	object.Symbols = append([]tobj.Symbol(nil), full.Symbols...)
	object.Relocs = append([]tobj.Reloc(nil), full.Relocs...)
	for _, source := range service.Symbols {
		if actorChildSymbolExistsV3(&object, source.Name) {
			return nil, fmt.Errorf("normal-stack ordinary symbol collides: %q", source.Name)
		}
		if source.Section == tobj.SymbolSectionCodeV1 {
			source.Offset += codeBase
		} else if source.Section == tobj.SymbolSectionDataV1 {
			source.Offset += dataBase
		} else {
			return nil, fmt.Errorf("normal-stack ordinary symbol section changed")
		}
		object.Symbols = append(object.Symbols, source)
	}
	var rootCount, ownCount, lifecycleCount int
	for _, source := range service.Relocs {
		reloc := source
		reloc.At += codeBase
		switch {
		case source.Kind == tobj.RelocDataDisp32 &&
			source.Name == runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1 && source.Addend == 0:
			rootCount++
			reloc.Name = ""
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "" &&
			(source.Addend == 0 || source.Addend == runtimeabi.KernelNormalStackCandidateLedgerBytesV1):
			ownCount++
			reloc.Addend += dataBase
		case source.Kind == tobj.RelocBSSDisp32 && source.Name == "" && source.Addend == 0:
			lifecycleCount++
		default:
			return nil, fmt.Errorf("normal-stack ordinary relocation changed: %+v", source)
		}
		object.Relocs = append(object.Relocs, reloc)
	}
	if rootCount != 2 || ownCount != 4 || lifecycleCount != 4 {
		return nil, fmt.Errorf("normal-stack ordinary source edges changed")
	}
	if _, err := tobj.MarshalObject(&object); err != nil {
		return nil, err
	}
	return &object, nil
}

// The byte-equality helper is kept local to this candidate's public seam.
func ValidateRuntimeTrustedKernelNormalStackProviderCandidateV2(
	candidate RuntimeTrustedUnitV1,
	full, service *tobj.Object,
) error {
	want, err := BuildRuntimeTrustedKernelNormalStackProviderCandidateV2(full, service)
	if err != nil {
		return err
	}
	if candidate.Role != want.Role || candidate.Profile != want.Profile ||
		candidate.Target != want.Target || candidate.GeneratorVersion != want.GeneratorVersion ||
		candidate.Object == nil || !bytes.Equal(candidate.Object.Code, want.Object.Code) ||
		!bytes.Equal(candidate.Object.Data, want.Object.Data) ||
		!bytes.Equal(candidate.Object.RData, want.Object.RData) {
		return fmt.Errorf("normal-stack provider candidate differs from closed constructor")
	}
	gotWire, err := tobj.MarshalObject(candidate.Object)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want.Object)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("normal-stack provider object wire changed")
	}
	if len(candidate.ClosedTargets) != len(want.ClosedTargets) ||
		len(candidate.Sites) != len(want.Sites) {
		return fmt.Errorf("normal-stack provider site inventory changed")
	}
	for index := range want.ClosedTargets {
		if candidate.ClosedTargets[index] != want.ClosedTargets[index] {
			return fmt.Errorf("normal-stack closed target changed")
		}
	}
	for index := range want.Sites {
		if candidate.Sites[index] != want.Sites[index] {
			return fmt.Errorf("normal-stack privileged site changed")
		}
	}
	return nil
}
