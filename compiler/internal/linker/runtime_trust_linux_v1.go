package linker

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// LinkLinuxX64RuntimeTrustAutoV1 selects the finite RTM profile only from the
// validated typed requirement closure of ordinary objects. Serialized module
// names and symbol spellings never participate in profile authority.
func LinkLinuxX64RuntimeTrustAutoV1(
	objects []*tobj.Object,
	mainName string,
) (*elf.Image, error) {
	profile := runtimeobjecttrust.ProfileStandalone
	for index, object := range objects {
		if object == nil {
			return nil, fmt.Errorf("nil object")
		}
		if object.RequirementProfile == nil {
			return nil, fmt.Errorf(
				"object %d (%q): %s",
				index,
				object.Module,
				tobj.StaleObjectRebuildRequiredDiagnosticV1,
			)
		}
		if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
			return nil, err
		}
		if object.RequirementProfile.Target != "linux-x64" {
			return nil, fmt.Errorf(
				"linker target mismatch: linux-x64 expects 'linux-x64' requirement profile, got '%s' (module '%s')",
				object.RequirementProfile.Target,
				object.Module,
			)
		}
		if object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
			profile = runtimeobjecttrust.ProfileKernelCombined
		}
	}
	return LinkLinuxX64RuntimeTrustV1(objects, mainName, profile)
}

// LinkLinuxX64RuntimeTrustV1 performs the complete post-LTO RTM selection,
// privileged-site patch and lifecycle-section placement for one static image.
func LinkLinuxX64RuntimeTrustV1(
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
) (*elf.Image, error) {
	return linkLinuxX64RuntimeTrustWithSourceV1(objects, mainName, profile, nil)
}

// LinkLinuxX64RuntimeTrustDebug keeps debug metadata separate from the image
// that was checked for runtime trust. Its addresses refer to the final link.
func LinkLinuxX64RuntimeTrustDebug(
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
) (*elf.Image, *elf.DebugInfo, error) {
	var debug *elf.DebugInfo
	image, err := linkLinuxX64RuntimeTrustWithNOBITSChoiceV3(
		objects, mainName, profile, nil, nil, runtimeTrustRootV1, nil, &debug,
	)
	return image, debug, err
}

func linkLinuxX64RuntimeTrustWithSourceV1(
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
	closedSource *linkcore.ClosedIslandLinkOriginV1,
) (*elf.Image, error) {
	return linkLinuxX64RuntimeTrustWithFrozenV3(objects, mainName, profile, closedSource, nil)
}

// A nonnil frozenOut is used only by the source-bound writer. The nil legacy
// path preserves the existing mutable Image API and emitted bytes.
func linkLinuxX64RuntimeTrustWithFrozenV3(
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
	closedSource *linkcore.ClosedIslandLinkOriginV1,
	frozenOut **elf.FrozenLinuxX64V3,
) (*elf.Image, error) {
	return linkLinuxX64RuntimeTrustWithRootChoiceV2(
		objects, mainName, profile, closedSource, frozenOut, runtimeTrustRootV1,
	)
}

func linkLinuxX64RuntimeTrustWithRootChoiceV2(
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
	closedSource *linkcore.ClosedIslandLinkOriginV1,
	frozenOut **elf.FrozenLinuxX64V3,
	rootChoice runtimeTrustRootChoiceV2,
) (*elf.Image, error) {
	return linkLinuxX64RuntimeTrustWithNOBITSChoiceV3(
		objects, mainName, profile, closedSource, frozenOut, rootChoice, nil,
	)
}

func linkLinuxX64RuntimeTrustWithNOBITSChoiceV3(
	objects []*tobj.Object,
	mainName string,
	profile runtimeobjecttrust.ProfileV1,
	closedSource *linkcore.ClosedIslandLinkOriginV1,
	frozenOut **elf.FrozenLinuxX64V3,
	rootChoice runtimeTrustRootChoiceV2,
	nobitsSelection *runtimeTrustNOBITSSelectionV3,
	debugOut ...**elf.DebugInfo,
) (*elf.Image, error) {
	if nobitsSelection != nil &&
		(closedSource != nil || frozenOut != nil || rootChoice != runtimeTrustRootV1) {
		return nil, fmt.Errorf(
			"RTM1010 output_layout_violation: P68 NOBITS requires the unselected RTM v1 placement route",
		)
	}
	switch rootChoice {
	case runtimeTrustRootV1:
	case runtimeTrustStandaloneStaticV2:
		if profile != runtimeobjecttrust.ProfileStandalone || closedSource == nil || frozenOut == nil {
			return nil, fmt.Errorf("standalone static V2: exact closed Standalone frozen route is required")
		}
	default:
		return nil, fmt.Errorf("runtime trust root choice %d is unknown", rootChoice)
	}
	if closedSource != nil {
		if profile != runtimeobjecttrust.ProfileStandalone {
			return nil, fmt.Errorf("closed Island source requires Standalone RTM")
		}
		if err := linkcore.ValidateClosedIslandInputV1(objects, *closedSource); err != nil {
			return nil, err
		}
	}
	for _, object := range objects {
		if object == nil {
			return nil, fmt.Errorf("nil object")
		}
		if object.Target != "linux-x64" {
			return nil, fmt.Errorf(
				"linker target mismatch: linux-x64 expects 'linux-x64' object, got '%s' (module '%s')",
				object.Target,
				object.Module,
			)
		}
	}
	entryABI, err := resolveLinuxX64EntryCallABIV3(objects, mainName)
	if err != nil {
		return nil, err
	}
	kernelConfig, err := kernelMemrtEntryConfigForObjectsV1(objects)
	if err != nil {
		return nil, err
	}
	stub, err := emitRuntimeTrustEntryStubSysVUnixX64WithKernelConfig(
		60,
		entryABI.paramSlots,
		profile,
		kernelConfig,
	)
	if err != nil {
		return nil, err
	}
	if profile == runtimeobjecttrust.ProfileStandalone {
		for _, object := range objects {
			if object.RequirementProfile != nil &&
				object.RequirementProfile.HasRequirement(tobj.ObjectRequirementIslandBackingV1) {
				stub, err = emitStandaloneIslandRuntimeTrustEntrySysVUnixX64(60, entryABI.paramSlots)
				if err != nil {
					return nil, err
				}
				break
			}
		}
	}
	initAt := -1
	if closedSource == nil && nobitsSelection == nil && linuxFaultEntry(objects) {
		initAt = prependLinuxTrustFaultEntry(&stub)
	}
	ordinary, err := linkcore.InspectX64ObjectsForRuntimeTrustV1(
		objects,
		mainName,
		stub.code,
		stub.mainCallAt,
		0,
		entryABI.paramSlots,
	)
	if err != nil {
		return nil, err
	}
	if initAt >= 0 {
		objects, err = planLinuxTrustTrace(objects, ordinary, mainName)
		if err != nil {
			return nil, err
		}
		if err := patchLinuxFaultEntry(stub.code, ordinary, initAt); err != nil {
			return nil, err
		}
		ordinary, err = linkcore.InspectX64ObjectsForRuntimeTrustV1(
			objects, mainName, stub.code, stub.mainCallAt, 0, entryABI.paramSlots,
		)
		if err != nil {
			return nil, err
		}
	}
	if len(ordinary.IATRelocs) != 0 || len(ordinary.ImportCalls) != 0 {
		return nil, fmt.Errorf("dynamic ELF runtime trust image is not permitted")
	}
	if err := validateRuntimeTrustProfileSelectionV1(profile, ordinary.ObjectContractProfile); err != nil {
		return nil, err
	}
	provider, err := runtimeTrustMemoryProviderSourceV1(objects)
	if err != nil {
		return nil, err
	}

	var plan *linkcore.RuntimeTrustPlanV1
	if rootChoice == runtimeTrustStandaloneStaticV2 {
		plan, err = linkcore.PrepareRuntimeTrustPlanStandaloneStaticV2(provider)
	} else {
		plan, err = linkcore.PrepareRuntimeTrustPlanV1(profile, provider)
	}
	if err != nil {
		return nil, err
	}
	consumed := false
	defer func() {
		if !consumed {
			plan.AbortV1()
		}
	}()
	roots, err := plan.RequirementRootsV1()
	if err != nil {
		return nil, err
	}
	result, err := linkcore.LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan,
		objects,
		mainName,
		stub.code,
		stub.mainCallAt,
		0,
		entryABI.paramSlots,
	)
	if err != nil {
		return nil, err
	}
	if len(result.IATRelocs) != 0 || len(result.ImportCalls) != 0 {
		return nil, fmt.Errorf("dynamic ELF runtime trust image is not permitted")
	}
	if err := validateRuntimeTrustNOBITSSelectionV3(result, nobitsSelection); err != nil {
		return nil, err
	}
	if err := validateRuntimeTrustRootsInUnionV1(roots, result.ObjectContractProfile); err != nil {
		return nil, err
	}
	records, err := BuildRuntimeLifecycleRecordsV1(
		profile,
		ordinary.ObjectContractProfile,
		result.ObjectContractProfile,
	)
	if err != nil {
		return nil, err
	}
	sectionLayout, err := plan.SectionLayoutV1(
		len(result.Text),
		len(result.RData),
		len(result.Data),
		records.ProfileBytes,
		records.ConfigurationBytes,
	)
	if err != nil {
		return nil, err
	}
	imageLayout := elf.LinuxX64LayoutV8(
		sectionLayout.CodeBytes,
		sectionLayout.RDataBytes,
		sectionLayout.DataBytes,
		true,
	)
	linked, err := plan.LinkV1(linkcore.RuntimeTrustLinkInputV1{
		Code: result.Text, RData: result.RData, Data: result.Data,
		ProfileBytes: records.ProfileBytes, ConfigurationBytes: records.ConfigurationBytes,
		CodeVAddr:  uint64(elf.LinuxX64BaseVaddr + imageLayout.CodeOffset),
		RDataVAddr: uint64(elf.LinuxX64BaseVaddr + imageLayout.RDataOffset),
		DataVAddr:  uint64(elf.LinuxX64BaseVaddr + imageLayout.DataOffset),
		ControlVAddr: uint64(
			elf.LinuxX64BaseVaddr + imageLayout.LifecycleControlOffset,
		),
		EvidenceVAddr: uint64(
			elf.LinuxX64BaseVaddr + imageLayout.LifecycleEvidenceOffset,
		),
		PlanVAddr: uint64(
			elf.LinuxX64BaseVaddr + imageLayout.LifecyclePlanOffset,
		),
		CapabilityUnionDigest: result.CapabilityUnionDigest,
		OrdinaryResult:        result,
		EntryStubPatches: &linkcore.RuntimeTrustEntryStubPatchesV1{
			EnterAt: stub.coordinatorEnterAt, ShutdownAt: stub.coordinatorShutdownAt,
			KernelInitAt: stub.kernelInitAt, KernelShutdownAt: stub.kernelShutdownAt,
			WorkerAttachAt: stub.workerAttachAt, WorkerDetachAt: stub.workerDetachAt,
			ProfileAddressAt:       stub.profileAddressAt,
			ConfigurationAddressAt: stub.configurationAddressAt,
			RuntimeGlobalAt:        stub.runtimeGlobalAt,
			TypedOwnerBindAt:       stub.typedOwnerBindAt,
			TypedOwnerDigestAt:     stub.typedOwnerDigestAt,
			DomainOpenAt:           stub.domainOpenAt, DomainCloseAt: stub.domainCloseAt,
			PrivacyContextAt: stub.privacyContextAt,
			StandaloneIsland: stub.standaloneIsland,
		},
	})
	consumed = true
	if err != nil {
		return nil, err
	}
	if linked.Layout != sectionLayout ||
		linked.CapabilityUnionDigest != records.CapabilityUnion {
		return nil, fmt.Errorf("RTM1015 declaration_or_union_mismatch: final link identity")
	}
	if err := applyLinuxX64RuntimeTrustRelocationsV1(linked.Code, linked.RData, linked.Data, result, imageLayout); err != nil {
		return nil, err
	}
	var finalRX *linkcore.P68FinalRXStaticV3
	if closedSource != nil {
		if err := linkcore.ValidateClosedIslandInputV1(objects, *closedSource); err != nil {
			return nil, err
		}
		if err := linkcore.ObserveClosedIslandSourceFinalV1(
			result, &linked, *closedSource,
			uint64(elf.LinuxX64BaseVaddr+imageLayout.CodeOffset),
			uint64(elf.LinuxX64BaseVaddr+imageLayout.RDataOffset),
			uint64(elf.LinuxX64BaseVaddr+imageLayout.DataOffset),
		); err != nil {
			return nil, err
		}
		if frozenOut != nil {
			finalRX, err = linkcore.ObserveP68FinalRXStaticV3(
				result, &linked, *closedSource, stub.code, mainName, stub.mainCallAt,
				uint64(elf.LinuxX64BaseVaddr+imageLayout.CodeOffset),
				uint64(elf.LinuxX64BaseVaddr+imageLayout.RDataOffset),
				uint64(elf.LinuxX64BaseVaddr+imageLayout.DataOffset),
			)
			if err != nil {
				return nil, err
			}
		}
	}
	image := &elf.Image{
		Code: linked.Code, RData: linked.RData, Data: linked.Data,
		LifecycleV1: true,
		Lifecycle: &elf.LifecycleMetadataV1{
			ProfileRDataOffset:       uint64(linked.Layout.ProfileRDataOffset),
			ConfigurationRDataOffset: uint64(linked.Layout.ConfigurationRDataOffset),
			FreezeHelperCodeOffset:   uint64(linked.FreezeHelperCodeOffset),
			ManifestDigest:           linked.ManifestDigest,
			CapabilityUnionDigest:    linked.CapabilityUnionDigest,
		},
		EntryOffset: uint64(result.EntryOffset),
	}
	if err := placeRuntimeTrustNOBITSSelectionV3(result, &linked, image, nobitsSelection); err != nil {
		return nil, err
	}
	if len(debugOut) != 0 {
		debug, err := linkLinuxDebug(objects, result, mainName)
		if err != nil {
			return nil, err
		}
		if debug == nil {
			return nil, fmt.Errorf("runtime-trust debug build has no source locations")
		}
		*debugOut[0] = debug
	}
	if finalRX != nil {
		frozen, err := elf.FreezeLinuxX64V3(image)
		if err != nil {
			return nil, err
		}
		if err := checkRuntimeTrustFrozenRXV3(frozen, image, finalRX); err != nil {
			return nil, err
		}
		if frozenOut != nil {
			*frozenOut = frozen
		}
	}
	return image, nil
}

type kernelMemrtEntryConfigV1 struct {
	CPUCap      uint32
	DomainFlags uint32
}

func defaultKernelMemrtEntryConfigV1() kernelMemrtEntryConfigV1 {
	return kernelMemrtEntryConfigV1{CPUCap: 1}
}

func validateKernelMemrtEntryConfigV1(config kernelMemrtEntryConfigV1) error {
	if config.CPUCap == 0 || config.CPUCap > runtimeabi.MaximumCPUWorkersV1 {
		return fmt.Errorf("runtime trust Kernel CPU cap %d is outside 1..64", config.CPUCap)
	}
	known := uint32(runtimeabi.ExecDomainSurfaceV1 |
		runtimeabi.ExecDomainActorV1 |
		runtimeabi.ExecDomainBlockingIOV1)
	if config.DomainFlags&^known != 0 {
		return fmt.Errorf("runtime trust Kernel domain flags %#x are unknown", config.DomainFlags)
	}
	return nil
}

func kernelMemrtEntryConfigForObjectsV1(
	objects []*tobj.Object,
) (kernelMemrtEntryConfigV1, error) {
	config := defaultKernelMemrtEntryConfigV1()
	var registryObjects int
	var companionObjects int
	for _, object := range objects {
		if object == nil {
			return kernelMemrtEntryConfigV1{}, fmt.Errorf("nil object")
		}
		if object.Module == "__tetra_exec_surface_v1" {
			companionObjects++
		}
		for _, symbol := range object.Symbols {
			if symbol.Name == "__tetra_exec_surface_registry_v1" {
				registryObjects++
			}
		}
	}
	if registryObjects != companionObjects || registryObjects > 1 {
		return kernelMemrtEntryConfigV1{}, fmt.Errorf(
			"runtime trust Surface registry/companion closure mismatch",
		)
	}
	if registryObjects == 1 {
		config.CPUCap = runtimeabi.MaximumSurfaceLanesV1
		config.DomainFlags = uint32(
			runtimeabi.ExecDomainSurfaceV1 | runtimeabi.ExecDomainBlockingIOV1,
		)
	}
	return config, validateKernelMemrtEntryConfigV1(config)
}

func runtimeTrustMemoryProviderSourceV1(objects []*tobj.Object) (*tobj.Object, error) {
	var provider *tobj.Object
	for _, object := range objects {
		for _, symbol := range object.Symbols {
			if symbol.Name != runtimeabi.MemoryRuntimeInitV2Symbol {
				continue
			}
			if provider != nil && provider != object {
				return nil, fmt.Errorf(
					"RTM1015 declaration_or_union_mismatch: multiple Memory providers",
				)
			}
			provider = object
		}
	}
	if provider == nil {
		return nil, fmt.Errorf(
			"RTM1015 declaration_or_union_mismatch: exact full Memory provider is absent",
		)
	}
	return provider, nil
}

func validateRuntimeTrustProfileSelectionV1(
	profile runtimeobjecttrust.ProfileV1,
	ordinary tobj.ObjectRequirementProfileV1,
) error {
	if err := tobj.ValidateObjectRequirementProfileV1(ordinary); err != nil {
		return err
	}
	boundMask, _ := runtimeLifecycleMasksV1(ordinary.Requirements)
	switch profile {
	case runtimeobjecttrust.ProfileStandalone:
		if ordinary.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) ||
			boundMask&^uint64(0x4) != 0 {
			return fmt.Errorf(
				"runtime lifecycle standalone profile conflicts with ordinary closure",
			)
		}
	case runtimeobjecttrust.ProfileKernelCombined:
		if !ordinary.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
			return fmt.Errorf(
				"runtime lifecycle kernel-combined profile lacks an ordinary kernel requirement",
			)
		}
	default:
		return fmt.Errorf("runtime lifecycle unknown profile %d", profile)
	}
	return nil
}

func validateRuntimeTrustRootsInUnionV1(
	roots []tobj.ObjectRequirementProfileV1,
	union tobj.ObjectRequirementProfileV1,
) error {
	for index, root := range roots {
		if root.Target != union.Target || root.Requirements&^union.Requirements != 0 {
			return fmt.Errorf("RTM1015 declaration_or_union_mismatch: root %d bit closure", index)
		}
		for _, rootRow := range root.Rows {
			unionDigest, err := runtimeLifecycleRowDigestV1(union, rootRow.Kind)
			if err != nil || unionDigest != rootRow.Digest {
				return fmt.Errorf(
					"RTM1015 declaration_or_union_mismatch: root %d kind %d",
					index,
					rootRow.Kind,
				)
			}
		}
	}
	return nil
}

func applyLinuxX64RuntimeTrustRelocationsV1(
	code []byte,
	rdata []byte,
	data []byte,
	result *linkcore.Result,
	layout elf.LinuxX64LayoutInfo,
) error {
	codeVAddr := uint64(elf.LinuxX64BaseVaddr + layout.CodeOffset)
	rdataVAddr := uint64(elf.LinuxX64BaseVaddr + layout.RDataOffset)
	dataVAddr := uint64(elf.LinuxX64BaseVaddr + layout.DataOffset)
	for _, reloc := range result.RDataRelocs {
		if reloc.At < 0 || reloc.At+4 > len(code) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.RData) {
			return fmt.Errorf("RData relocation out of range")
		}
		target := int64(rdataVAddr) + int64(reloc.TargetOff)
		if err := patchLinuxX64Disp32V1(code, reloc.At, codeVAddr, target); err != nil {
			return err
		}
	}
	for _, reloc := range result.DataRelocs {
		if reloc.At < 0 || reloc.At+4 > len(code) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Data) {
			return fmt.Errorf("data relocation out of range")
		}
		target := int64(dataVAddr) + int64(reloc.TargetOff)
		if err := patchLinuxX64Disp32V1(code, reloc.At, codeVAddr, target); err != nil {
			return err
		}
	}
	for _, reloc := range result.FuncAbsRelocs {
		if reloc.At < 0 || reloc.At+4 > len(code) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Text) {
			return fmt.Errorf("absolute function address relocation out of range")
		}
		address := codeVAddr + uint64(reloc.TargetOff)
		if address > uint64(^uint32(0)) {
			return fmt.Errorf("absolute function address relocation exceeds 32-bit address range")
		}
		binary.LittleEndian.PutUint32(code[reloc.At:reloc.At+4], uint32(address))
	}
	for _, reloc := range result.DataAbsRelocs {
		if reloc.At < 0 || reloc.At+4 > len(code) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Data) {
			return fmt.Errorf("absolute data relocation out of range")
		}
		address := dataVAddr + uint64(reloc.TargetOff)
		if address > uint64(^uint32(0)) {
			return fmt.Errorf("absolute data relocation target exceeds 32-bit address range")
		}
		binary.LittleEndian.PutUint32(code[reloc.At:reloc.At+4], uint32(address))
	}
	for _, reloc := range result.DataFuncDispRelocs {
		if reloc.At < 0 || reloc.At+4 > len(data) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Text) {
			return fmt.Errorf("data-to-code disp32 relocation out of range")
		}
		source := int64(dataVAddr) + int64(reloc.At) + 4
		target := int64(codeVAddr) + int64(reloc.TargetOff)
		displacement := target - source
		if displacement < -1<<31 || displacement > 1<<31-1 {
			return fmt.Errorf("data-to-code disp32 relocation exceeds signed range")
		}
		binary.LittleEndian.PutUint32(data[reloc.At:reloc.At+4], uint32(int32(displacement)))
	}
	for _, reloc := range result.DataFuncAbsRelocs {
		if reloc.At < 0 || reloc.At+8 > len(data) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Text) {
			return fmt.Errorf("data-to-code abs64 relocation out of range")
		}
		binary.LittleEndian.PutUint64(data[reloc.At:reloc.At+8], codeVAddr+uint64(reloc.TargetOff))
	}
	for _, reloc := range result.DataDataAbsRelocs {
		if reloc.At < 0 || reloc.At+8 > len(data) ||
			reloc.TargetOff < 0 || reloc.TargetOff >= len(result.Data) {
			return fmt.Errorf("data-to-data abs64 relocation out of range")
		}
		binary.LittleEndian.PutUint64(data[reloc.At:reloc.At+8], dataVAddr+uint64(reloc.TargetOff))
	}
	return nil
}

func patchLinuxX64Disp32V1(code []byte, at int, codeVAddr uint64, target int64) error {
	if codeVAddr > uint64(^uint64(0)>>1) {
		return fmt.Errorf("relocation code address exceeds signed range")
	}
	relativeTarget := target - int64(codeVAddr)
	targetOffset := int(relativeTarget)
	if int64(targetOffset) != relativeTarget {
		return fmt.Errorf("rel32 target offset exceeds host integer range")
	}
	return x64.PatchRel32(code, at, targetOffset)
}
