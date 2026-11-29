package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sync/atomic"

	buildruntime "tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

const (
	runtimeTrustPlanReadyV1  uint32 = 1
	runtimeTrustPlanLinkedV1 uint32 = 2
	runtimeTrustPlanFailedV1 uint32 = 3
)

// RuntimeTrustSectionLayoutV1 is the deterministic post-ordinary placement
// layout used before final ELF virtual addresses are known.
type RuntimeTrustSectionLayoutV1 struct {
	ProviderCodeOffset       int
	CoordinatorCodeOffset    int
	ProviderRDataOffset      int
	CoordinatorRDataOffset   int
	ProviderDataOffset       int
	CoordinatorDataOffset    int
	ProfileRDataOffset       int
	ConfigurationRDataOffset int
	CodeBytes                int
	RDataBytes               int
	DataBytes                int
}

type RuntimeTrustLinkInputV1 struct {
	Code               []byte
	RData              []byte
	Data               []byte
	ProfileBytes       []byte
	ConfigurationBytes []byte

	CodeVAddr     uint64
	RDataVAddr    uint64
	DataVAddr     uint64
	ControlVAddr  uint64
	EvidenceVAddr uint64
	PlanVAddr     uint64

	CapabilityUnionDigest [32]byte
	OrdinaryResult        *Result
	EntryStubPatches      *RuntimeTrustEntryStubPatchesV1
}

// RuntimeTrustEntryStubPatchesV1 binds ordinary entry-stub calls and addresses
// to the selected authenticated lifecycle units and the exact ordinary Kernel
// symbols. Offsets identify four-byte placeholders, not instruction opcodes.
type RuntimeTrustEntryStubPatchesV1 struct {
	EnterAt                int
	ShutdownAt             int
	KernelInitAt           int
	KernelShutdownAt       int
	WorkerAttachAt         int
	WorkerDetachAt         int
	ProfileAddressAt       int
	ConfigurationAddressAt int
	RuntimeGlobalAt        int
	TypedOwnerBindAt       [3]int
	TypedOwnerDigestAt     [5]int
	DomainOpenAt           int
	DomainCloseAt          int
	PrivacyContextAt       int
	StandaloneIsland       bool
}

type RuntimeTrustSelectedEntryFactV1 struct {
	EntryIndex        uint32
	Role              runtimeobjecttrust.RoleV1
	Profile           runtimeobjecttrust.ProfileV1
	Module            string
	Entry             runtimeobjecttrust.ManifestEntryV1
	Declaration       runtimeobjecttrust.RuntimeTrustDeclarationV1
	CodeOffset        int
	RDataOffset       int
	DataOffset        int
	PatchedCodeDigest [32]byte
	PermitConsumed    bool
	PlacementConsumed bool
}

type RuntimeTrustPatchFactV1 struct {
	EntryIndex             uint32
	SiteOrdinal            uint32
	Site                   runtimeobjecttrust.PrivilegedSiteV1
	FinalPatchLinkVAddr    uint64
	FinalTargetLinkVAddr   uint64
	EncodedI32             uint32
	DecodedTargetLinkVAddr uint64
	TargetKind             runtimeobjecttrust.PrivilegedTargetKindV1
	TargetOffset           uint64
	AccessClass            runtimeobjecttrust.AccessClassV1
	AccessBytes            uint32
}

type RuntimeTrustLinkOutputV1 struct {
	Code                   []byte
	RData                  []byte
	Data                   []byte
	Layout                 RuntimeTrustSectionLayoutV1
	Profile                runtimeobjecttrust.ProfileV1
	Manifest               runtimeobjecttrust.ManifestV1
	ManifestBytes          []byte
	ManifestDigest         [32]byte
	CapabilityUnionDigest  [32]byte
	FreezeHelperCodeOffset int
	SelectedEntries        []RuntimeTrustSelectedEntryFactV1
	InjectionSites         []RuntimeTrustPatchFactV1
	OriginRegistryClosed   bool
	p68FinalRXOriginV3     *p68FinalRXOriginV3
}

// RuntimeTrustPlanV1 retains the two opaque, authenticated post-LTO units.
// Its capability-bearing fields stay unexported and cannot be serialized.
type RuntimeTrustPlanV1 struct {
	noCopy noCopyV1

	invocation         *linkInvocationV1
	profile            runtimeobjecttrust.ProfileV1
	manifestBytes      []byte
	manifestDigest     [32]byte
	provider           *placedRuntimeUnitV1
	coordinator        *placedRuntimeUnitV1
	providerDecl       runtimeobjecttrust.RuntimeTrustDeclarationV1
	coordinatorDecl    runtimeobjecttrust.RuntimeTrustDeclarationV1
	providerFreezeCode uint64
	ordinaryBinding    *runtimeTrustOrdinaryBindingV1
	state              atomic.Uint32
}

func PrepareRuntimeTrustPlanV1(
	profile runtimeobjecttrust.ProfileV1,
	providerSourceObject *tobj.Object,
) (*RuntimeTrustPlanV1, error) {
	if providerSourceObject == nil {
		return nil, fmt.Errorf(
			"RTM1015 declaration_or_union_mismatch: exact full Memory provider is absent",
		)
	}
	bundle, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(
		runtimeobjecttrust.TargetLinuxX64,
	)
	if err != nil {
		return nil, err
	}
	invocation, err := newLinkInvocationV1(bundle.Manifest, profile)
	if err != nil {
		return nil, err
	}
	fail := true
	defer func() {
		if fail {
			invocation.closeFailureV1()
		}
	}()

	produced, err := buildruntime.BuildRuntimeTrustedUnitsV1(providerSourceObject)
	if err != nil {
		return nil, err
	}
	providerSource, providerDecl, err := selectedRuntimeUnitV1(
		produced,
		buildruntime.RuntimeTrustedRoleProviderV1,
		uint32(profile),
	)
	if err != nil {
		return nil, err
	}
	coordinatorSource, coordinatorDecl, err := selectedRuntimeUnitV1(
		produced,
		buildruntime.RuntimeTrustedRoleCoordinatorV1,
		uint32(profile),
	)
	if err != nil {
		return nil, err
	}
	providerWire, err := tobj.MarshalObject(providerSource.Object)
	if err != nil {
		return nil, err
	}
	coordinatorWire, err := tobj.MarshalObject(coordinatorSource.Object)
	if err != nil {
		return nil, err
	}
	providerTrusted, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.providerPermit,
		providerWire,
		providerDecl,
	)
	if err != nil {
		return nil, err
	}
	coordinatorTrusted, err := newTrustedRuntimeUnitV1(
		invocation,
		invocation.coordinatorPermit,
		coordinatorWire,
		coordinatorDecl,
	)
	if err != nil {
		return nil, err
	}
	provider, err := providerTrusted.placeV1()
	if err != nil {
		return nil, err
	}
	coordinator, err := coordinatorTrusted.placeV1()
	if err != nil {
		return nil, err
	}
	plan := &RuntimeTrustPlanV1{
		invocation: invocation, profile: profile,
		manifestBytes:  append([]byte(nil), bundle.ManifestBytes...),
		manifestDigest: bundle.ManifestDigest,
		provider:       provider, coordinator: coordinator,
		providerDecl:       cloneDeclarationV1(providerDecl),
		coordinatorDecl:    cloneDeclarationV1(coordinatorDecl),
		providerFreezeCode: providerSource.FreezeHelperCodeOffset,
	}
	plan.state.Store(runtimeTrustPlanReadyV1)
	fail = false
	return plan, nil
}

func selectedRuntimeUnitV1(
	units []buildruntime.RuntimeTrustedUnitV1,
	role uint32,
	profile uint32,
) (buildruntime.RuntimeTrustedUnitV1, runtimeobjecttrust.RuntimeTrustDeclarationV1, error) {
	var selected *buildruntime.RuntimeTrustedUnitV1
	for index := range units {
		unit := &units[index]
		if unit.Role != role || unit.Profile != profile ||
			unit.Target != buildruntime.RuntimeTrustedTargetLinuxX64V1 {
			continue
		}
		if selected != nil {
			return buildruntime.RuntimeTrustedUnitV1{}, runtimeobjecttrust.RuntimeTrustDeclarationV1{},
				fmt.Errorf(
					"RTM1004 entry_missing_or_duplicate: generated role %d profile %d",
					role,
					profile,
				)
		}
		selected = unit
	}
	if selected == nil || selected.Object == nil || selected.Object.RequirementProfile == nil {
		return buildruntime.RuntimeTrustedUnitV1{}, runtimeobjecttrust.RuntimeTrustDeclarationV1{},
			fmt.Errorf(
				"RTM1004 entry_missing_or_duplicate: generated role %d profile %d",
				role,
				profile,
			)
	}
	table, err := tobj.ObjectContractTableBytesV1(*selected.Object.RequirementProfile)
	if err != nil {
		return buildruntime.RuntimeTrustedUnitV1{}, runtimeobjecttrust.RuntimeTrustDeclarationV1{}, err
	}
	closed := make([]runtimeobjecttrust.ClosedTargetV1, len(selected.ClosedTargets))
	for index, target := range selected.ClosedTargets {
		closed[index] = runtimeobjecttrust.ClosedTargetV1{
			Namespace: target.Namespace, RelocKindMask: target.RelocKindMask,
			Name: target.Name, UseMask: target.UseMask,
			ContractDigest: target.ContractDigest, CallABIDigest: target.CallABIDigest,
		}
	}
	declaration := runtimeobjecttrust.RuntimeTrustDeclarationV1{
		Role:             runtimeobjecttrust.RoleV1(selected.Role),
		Profile:          runtimeobjecttrust.ProfileV1(selected.Profile),
		Target:           runtimeobjecttrust.TargetIDV1(selected.Target),
		GeneratorVersion: selected.GeneratorVersion,
		RequirementBits:  uint64(selected.Object.RequirementProfile.Requirements),
		ObjectTableImage: table,
		ClosedTargets:    closed,
	}
	return *selected, declaration, nil
}

func (plan *RuntimeTrustPlanV1) RequirementRootsV1() ([]tobj.ObjectRequirementProfileV1, error) {
	if plan == nil || plan.provider == nil || plan.coordinator == nil {
		return nil, fmt.Errorf("RTM1002 origin_missing: runtime trust plan is absent")
	}
	declarations := []runtimeobjecttrust.RuntimeTrustDeclarationV1{
		plan.providerDecl,
		plan.coordinatorDecl,
	}
	roots := make([]tobj.ObjectRequirementProfileV1, len(declarations))
	for index, declaration := range declarations {
		profile, err := tobj.ParseObjectContractTableBytesV1(
			"linux-x64",
			declaration.ObjectTableImage,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: entry %d: %w",
				index,
				err,
			)
		}
		if uint64(profile.Requirements) != declaration.RequirementBits {
			return nil, fmt.Errorf(
				"RTM1015 declaration_or_union_mismatch: entry %d requirement bits",
				index,
			)
		}
		roots[index] = profile
	}
	return roots, nil
}

// AbortV1 closes an unused plan and revokes both permits. It is idempotent
// after a link attempt and never reopens a closed registry.
func (plan *RuntimeTrustPlanV1) AbortV1() {
	if plan == nil || plan.invocation == nil {
		return
	}
	if plan.state.CompareAndSwap(runtimeTrustPlanReadyV1, runtimeTrustPlanFailedV1) {
		plan.invocation.closeFailureV1()
	}
}

func (plan *RuntimeTrustPlanV1) SectionLayoutV1(
	codeBytes int,
	rdataBytes int,
	dataBytes int,
	profileBytes []byte,
	configurationBytes []byte,
) (RuntimeTrustSectionLayoutV1, error) {
	if plan == nil || plan.provider == nil || plan.coordinator == nil {
		return RuntimeTrustSectionLayoutV1{}, fmt.Errorf(
			"RTM1002 origin_missing: runtime trust plan is absent",
		)
	}
	if codeBytes < 0 || rdataBytes < 0 || dataBytes < 0 ||
		len(profileBytes) != 256 || len(configurationBytes) != 512 {
		return RuntimeTrustSectionLayoutV1{}, fmt.Errorf(
			"RTM1019 lifecycle_target_or_seal_violation: section or record extent",
		)
	}
	layout := RuntimeTrustSectionLayoutV1{}
	var err error
	layout.ProviderCodeOffset, err = alignRuntimeTrustIntV1(codeBytes, objectCodeAlignment)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	codeEnd, err := addRuntimeTrustIntV1(layout.ProviderCodeOffset, len(plan.provider.Code))
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.CoordinatorCodeOffset, err = alignRuntimeTrustIntV1(codeEnd, objectCodeAlignment)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.CodeBytes, err = addRuntimeTrustIntV1(
		layout.CoordinatorCodeOffset,
		len(plan.coordinator.Code),
	)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}

	layout.ProviderRDataOffset, rdataBytes, err = appendRuntimeTrustExtentV1(
		rdataBytes, len(plan.provider.RData), objectRDataAlignment,
	)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.CoordinatorRDataOffset, rdataBytes, err = appendRuntimeTrustExtentV1(
		rdataBytes, len(plan.coordinator.RData), objectRDataAlignment,
	)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.ProfileRDataOffset, err = alignRuntimeTrustIntV1(rdataBytes, 64)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	rdataBytes, err = addRuntimeTrustIntV1(layout.ProfileRDataOffset, len(profileBytes))
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.ConfigurationRDataOffset, err = alignRuntimeTrustIntV1(rdataBytes, 64)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.RDataBytes, err = addRuntimeTrustIntV1(
		layout.ConfigurationRDataOffset,
		len(configurationBytes),
	)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}

	layout.ProviderDataOffset, dataBytes, err = appendRuntimeTrustExtentV1(
		dataBytes, len(plan.provider.Data), objectDataAlignment,
	)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	layout.CoordinatorDataOffset, layout.DataBytes, err = appendRuntimeTrustExtentV1(
		dataBytes, len(plan.coordinator.Data), objectDataAlignment,
	)
	if err != nil {
		return RuntimeTrustSectionLayoutV1{}, err
	}
	return layout, nil
}

func (plan *RuntimeTrustPlanV1) LinkV1(
	input RuntimeTrustLinkInputV1,
) (output RuntimeTrustLinkOutputV1, err error) {
	if plan == nil || plan.invocation == nil ||
		!plan.state.CompareAndSwap(runtimeTrustPlanReadyV1, runtimeTrustPlanLinkedV1) {
		return output, permitReuseV1("runtime trust plan is not READY")
	}
	success := false
	defer func() {
		if !success {
			plan.state.Store(runtimeTrustPlanFailedV1)
			plan.invocation.closeFailureV1()
		}
	}()
	layout, err := plan.SectionLayoutV1(
		len(input.Code), len(input.RData), len(input.Data),
		input.ProfileBytes, input.ConfigurationBytes,
	)
	if err != nil {
		return output, err
	}
	if input.CapabilityUnionDigest == ([32]byte{}) {
		return output, fmt.Errorf(
			"RTM1015 declaration_or_union_mismatch: zero capability union digest",
		)
	}
	if err := plan.validateRuntimeTrustOrdinaryInputV1(input); err != nil {
		return output, err
	}
	finalRXOrigin, err := captureP68FinalRXOriginV3(plan, input)
	if err != nil {
		return output, err
	}
	code := make([]byte, layout.CodeBytes)
	copy(code, input.Code)
	rdata := make([]byte, layout.RDataBytes)
	copy(rdata, input.RData)
	data := make([]byte, layout.DataBytes)
	copy(data, input.Data)
	copy(rdata[layout.ProviderRDataOffset:], plan.provider.RData)
	copy(rdata[layout.CoordinatorRDataOffset:], plan.coordinator.RData)
	copy(rdata[layout.ProfileRDataOffset:], input.ProfileBytes)
	copy(rdata[layout.ConfigurationRDataOffset:], input.ConfigurationBytes)
	copy(data[layout.ProviderDataOffset:], plan.provider.Data)
	copy(data[layout.CoordinatorDataOffset:], plan.coordinator.Data)

	targetBases := map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64{
		runtimeobjecttrust.TargetLifecycleProfileV1: input.RDataVAddr + uint64(
			layout.ProfileRDataOffset,
		),
		runtimeobjecttrust.TargetTeardownConfigurationV1: input.RDataVAddr + uint64(
			layout.ConfigurationRDataOffset,
		),
		runtimeobjecttrust.TargetLifecycleAuthorityV1: input.ControlVAddr,
		runtimeobjecttrust.TargetLifecycleMutableV1:   input.ControlVAddr + 256,
		runtimeobjecttrust.TargetLifecycleEvidenceV1:  input.EvidenceVAddr,
		runtimeobjecttrust.TargetTeardownPlanV1:       input.PlanVAddr,
		runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1: input.CodeVAddr +
			uint64(layout.ProviderCodeOffset) + plan.providerFreezeCode,
	}
	ordinaryLink := runtimeTrustOrdinaryLinkV1{
		Provider: runtimeTrustUnitLocationV1{
			Unit:       plan.provider,
			CodeVAddr:  input.CodeVAddr + uint64(layout.ProviderCodeOffset),
			RDataVAddr: input.RDataVAddr + uint64(layout.ProviderRDataOffset),
			DataVAddr:  input.DataVAddr + uint64(layout.ProviderDataOffset),
		},
		Coordinator: runtimeTrustUnitLocationV1{
			Unit:       plan.coordinator,
			CodeVAddr:  input.CodeVAddr + uint64(layout.CoordinatorCodeOffset),
			RDataVAddr: input.RDataVAddr + uint64(layout.CoordinatorRDataOffset),
			DataVAddr:  input.DataVAddr + uint64(layout.CoordinatorDataOffset),
		},
	}
	if err := plan.patchRuntimeTrustOrdinaryInputV1(input, layout, code); err != nil {
		return output, err
	}
	if err := plan.patchRuntimeTrustEntryStubV1(input, layout, code); err != nil {
		return output, err
	}
	if err := patchRuntimeTrustOrdinaryRelocationsV1(ordinaryLink); err != nil {
		return output, err
	}
	providerFacts, err := plan.provider.patchPrivilegedSitesV1(
		ordinaryLink.Provider.CodeVAddr,
		targetBases,
	)
	if err != nil {
		return output, err
	}
	coordinatorFacts, err := plan.coordinator.patchPrivilegedSitesV1(
		ordinaryLink.Coordinator.CodeVAddr,
		targetBases,
	)
	if err != nil {
		return output, err
	}
	copy(code[layout.ProviderCodeOffset:], plan.provider.Code)
	copy(code[layout.CoordinatorCodeOffset:], plan.coordinator.Code)
	if err := plan.invocation.closeSuccessV1(); err != nil {
		return output, err
	}

	selected := []RuntimeTrustSelectedEntryFactV1{
		selectedRuntimeTrustFactV1(
			plan.provider,
			plan.providerDecl,
			layout.ProviderCodeOffset,
			layout.ProviderRDataOffset,
			layout.ProviderDataOffset,
		),
		selectedRuntimeTrustFactV1(
			plan.coordinator,
			plan.coordinatorDecl,
			layout.CoordinatorCodeOffset,
			layout.CoordinatorRDataOffset,
			layout.CoordinatorDataOffset,
		),
	}
	patches := make([]RuntimeTrustPatchFactV1, 0, len(providerFacts)+len(coordinatorFacts))
	patches = appendRuntimeTrustPatchFactsV1(patches, plan.provider.sites, providerFacts)
	patches = appendRuntimeTrustPatchFactsV1(patches, plan.coordinator.sites, coordinatorFacts)
	output = RuntimeTrustLinkOutputV1{
		Code: code, RData: rdata, Data: data, Layout: layout,
		Profile:                plan.profile,
		Manifest:               plan.invocation.manifest,
		ManifestBytes:          append([]byte(nil), plan.manifestBytes...),
		ManifestDigest:         plan.manifestDigest,
		CapabilityUnionDigest:  input.CapabilityUnionDigest,
		FreezeHelperCodeOffset: layout.ProviderCodeOffset + int(plan.providerFreezeCode),
		SelectedEntries:        selected,
		InjectionSites:         patches,
		OriginRegistryClosed:   true,
		p68FinalRXOriginV3:     finalRXOrigin,
	}
	if err := finalRXOrigin.sealPostPlanV3(output); err != nil {
		return RuntimeTrustLinkOutputV1{}, err
	}
	success = true
	return output, nil
}

func (plan *RuntimeTrustPlanV1) patchRuntimeTrustEntryStubV1(
	input RuntimeTrustLinkInputV1,
	layout RuntimeTrustSectionLayoutV1,
	code []byte,
) error {
	patches := input.EntryStubPatches
	if patches == nil {
		return nil
	}
	if patches.EnterAt == patches.ShutdownAt {
		return fmt.Errorf("RTM1007 placeholder_mismatch: duplicate entry coordinator patch")
	}
	coordinatorOffset := -1
	for _, symbol := range plan.coordinator.symbols {
		if symbol.Name == "__rtm_lifecycle_coordinator_entry_v1" &&
			symbol.Section == tobj.SymbolSectionCodeV1 {
			coordinatorOffset = layout.CoordinatorCodeOffset + int(symbol.Offset)
			break
		}
	}
	if coordinatorOffset < layout.CoordinatorCodeOffset || coordinatorOffset >= layout.CodeBytes {
		return runtimeTrustClosedTargetViolationV1("selected coordinator entry is outside Code")
	}
	for _, at := range []int{patches.EnterAt, patches.ShutdownAt} {
		if at < 1 || at > len(input.Code)-4 || input.Code[at-1] != 0xe8 {
			return fmt.Errorf("RTM1007 placeholder_mismatch: entry coordinator call")
		}
		if err := patchRuntimeTrustDeferredDisp32V1(
			code,
			at,
			input.CodeVAddr,
			input.CodeVAddr,
			uint64(coordinatorOffset),
		); err != nil {
			return err
		}
	}
	if patches.StandaloneIsland {
		return plan.patchStandaloneIslandEntryV1(input, layout, code)
	}

	combined := []int{
		patches.KernelInitAt,
		patches.KernelShutdownAt,
		patches.WorkerAttachAt,
		patches.WorkerDetachAt,
		patches.ProfileAddressAt,
		patches.ConfigurationAddressAt,
		patches.RuntimeGlobalAt,
		patches.DomainOpenAt,
		patches.DomainCloseAt,
	}
	combined = append(combined, patches.TypedOwnerBindAt[:]...)
	combined = append(combined, patches.TypedOwnerDigestAt[:]...)
	if patches.PrivacyContextAt != 0 {
		combined = append(combined, patches.PrivacyContextAt)
	}
	hasCombined := false
	for _, at := range combined {
		if at != 0 {
			hasCombined = true
			break
		}
	}
	if !hasCombined {
		return nil
	}
	if plan.profile != runtimeobjecttrust.ProfileKernelCombined || input.OrdinaryResult == nil {
		return fmt.Errorf(
			"RTM1015 declaration_or_union_mismatch: combined entry patches without combined profile",
		)
	}
	seen := map[int]struct{}{
		patches.EnterAt:    {},
		patches.ShutdownAt: {},
	}
	for _, at := range combined {
		if at <= 0 {
			return fmt.Errorf("RTM1007 placeholder_mismatch: incomplete combined entry patch set")
		}
		if _, duplicate := seen[at]; duplicate {
			return fmt.Errorf("RTM1007 placeholder_mismatch: duplicate combined entry patch")
		}
		seen[at] = struct{}{}
	}

	ordinaryCodeTarget := func(name string) (uint64, error) {
		offset, ok := input.OrdinaryResult.Symbols[name]
		if !ok || offset < 0 || offset >= len(input.Code) {
			return 0, runtimeTrustClosedTargetViolationV1(
				"combined entry target %q is outside ordinary Code",
				name,
			)
		}
		return uint64(offset), nil
	}
	providerCodeTarget := func(name string) (uint64, error) {
		for _, symbol := range plan.provider.symbols {
			if symbol.Name != name || symbol.Section != tobj.SymbolSectionCodeV1 {
				continue
			}
			if uint64(symbol.Offset) >= uint64(len(plan.provider.Code)) {
				break
			}
			return uint64(layout.ProviderCodeOffset) + uint64(symbol.Offset), nil
		}
		return 0, runtimeTrustClosedTargetViolationV1(
			"combined entry provider target %q is outside Code",
			name,
		)
	}
	patchCall := func(at int, targetOffset uint64) error {
		if at < 1 || at+4 > len(input.Code) || input.Code[at-1] != 0xe8 {
			return fmt.Errorf("RTM1007 placeholder_mismatch: combined entry call")
		}
		return patchRuntimeTrustDeferredDisp32V1(
			code,
			at,
			input.CodeVAddr,
			input.CodeVAddr,
			targetOffset,
		)
	}
	for _, target := range []struct {
		at   int
		name string
	}{
		{patches.KernelInitAt, "__tetra_exec_v1_init"},
		{patches.KernelShutdownAt, "__tetra_exec_v1_shutdown"},
		{patches.TypedOwnerBindAt[0], runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol},
		{patches.TypedOwnerBindAt[1], runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol},
		{patches.TypedOwnerBindAt[2], runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol},
	} {
		offset, targetErr := ordinaryCodeTarget(target.name)
		if targetErr != nil {
			return targetErr
		}
		if err := patchCall(target.at, offset); err != nil {
			return err
		}
	}
	if patches.PrivacyContextAt != 0 {
		offset, targetErr := ordinaryCodeTarget(runtimeabi.SurfacePrivacyContextSymbolV1)
		if targetErr != nil {
			return targetErr
		}
		if err := patchCall(patches.PrivacyContextAt, offset); err != nil {
			return err
		}
	}
	for _, target := range []struct {
		at   int
		name string
	}{
		{patches.WorkerAttachAt, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol},
		{patches.WorkerDetachAt, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol},
		{patches.DomainOpenAt, runtimeabi.MemoryRuntimeDomainOpenV2Symbol},
		{patches.DomainCloseAt, runtimeabi.MemoryRuntimeDomainCloseV2Symbol},
	} {
		offset, targetErr := providerCodeTarget(target.name)
		if targetErr != nil {
			return targetErr
		}
		if err := patchCall(target.at, offset); err != nil {
			return err
		}
	}
	patchLEA := func(at int, targetBase, targetOffset uint64) error {
		if at < 3 || at+4 > len(input.Code) ||
			!bytes.Equal(input.Code[at-3:at], []byte{0x48, 0x8d, 0x05}) {
			return fmt.Errorf("RTM1007 placeholder_mismatch: combined entry address")
		}
		return patchRuntimeTrustDeferredDisp32V1(
			code,
			at,
			input.CodeVAddr,
			targetBase,
			targetOffset,
		)
	}
	if err := patchLEA(
		patches.ProfileAddressAt,
		input.RDataVAddr,
		uint64(layout.ProfileRDataOffset),
	); err != nil {
		return err
	}
	if err := patchLEA(
		patches.ConfigurationAddressAt,
		input.RDataVAddr,
		uint64(layout.ConfigurationRDataOffset),
	); err != nil {
		return err
	}
	if len(input.RData) < 16 {
		return runtimeTrustClosedTargetViolationV1(
			"combined entry object-contract table is outside ordinary RData",
		)
	}
	rowCount := int(binary.LittleEndian.Uint32(input.RData[:4]))
	if rowCount > 64 || rowCount > (len(input.RData)-16)/40 {
		return runtimeTrustClosedTargetViolationV1(
			"combined entry object-contract table extent is invalid",
		)
	}
	tableBytes := 16 + rowCount*40
	union, err := tobj.ParseObjectContractTableBytesV1(
		"linux-x64",
		input.RData[:tableBytes],
	)
	if err != nil {
		return runtimeTrustClosedTargetViolationV1(
			"combined entry object-contract table is invalid: %v",
			err,
		)
	}
	for _, target := range []struct {
		at   int
		kind tobj.ObjectContractKindV1
	}{
		{patches.TypedOwnerDigestAt[0], tobj.ObjectContractRequestOwnerLayoutV1},
		{patches.TypedOwnerDigestAt[1], tobj.ObjectContractIslandLayoutV1},
		{patches.TypedOwnerDigestAt[2], tobj.ObjectContractRequestOwnerLayoutV1},
		{patches.TypedOwnerDigestAt[3], tobj.ObjectContractIslandOwnerLayoutV1},
		{patches.TypedOwnerDigestAt[4], tobj.ObjectContractRuntimeOwnerLayoutV1},
	} {
		rowOffset := -1
		for index, row := range union.Rows {
			if row.Kind == target.kind {
				rowOffset = 16 + index*40 + 8
				break
			}
		}
		name := tobj.ObjectContractKindSymbolV1(target.kind)
		symbolOffset, ok := input.OrdinaryResult.RDataSymbols[name]
		if rowOffset < 0 || !ok || symbolOffset != rowOffset ||
			rowOffset+32 > tableBytes {
			return runtimeTrustClosedTargetViolationV1(
				"combined entry class row %q is not the sealed ordinary union row",
				name,
			)
		}
		if err := patchLEA(
			target.at,
			input.RDataVAddr,
			uint64(symbolOffset),
		); err != nil {
			return err
		}
	}
	runtimeGlobal, ok := input.OrdinaryResult.DataSymbols["__tetra_kernel_runtime_global_v1"]
	if !ok || runtimeGlobal < 0 || runtimeGlobal >= len(input.Data) {
		return runtimeTrustClosedTargetViolationV1(
			"combined entry RuntimeGlobal is outside ordinary Data",
		)
	}
	if err := patchLEA(
		patches.RuntimeGlobalAt,
		input.DataVAddr,
		uint64(runtimeGlobal),
	); err != nil {
		return err
	}
	return nil
}

func (plan *RuntimeTrustPlanV1) validateRuntimeTrustOrdinaryInputV1(
	input RuntimeTrustLinkInputV1,
) error {
	binding := plan.ordinaryBinding
	if binding == nil {
		if input.OrdinaryResult != nil {
			return fmt.Errorf("RTM1018 permit_or_placement_reuse: unexpected ordinary binding")
		}
		return nil
	}
	result := input.OrdinaryResult
	if result == nil || result.runtimeTrustOrdinary != binding || binding.plan != plan ||
		!bytes.Equal(input.Code, result.Text) || !bytes.Equal(input.RData, result.RData) ||
		!bytes.Equal(
			input.Data,
			result.Data,
		) || input.CapabilityUnionDigest != result.CapabilityUnionDigest ||
		sha256.Sum256(result.Text) != binding.textDigest ||
		sha256.Sum256(result.RData) != binding.rdataDigest ||
		sha256.Sum256(result.Data) != binding.dataDigest {
		return fmt.Errorf("RTM1009 post_lto_mutation: ordinary runtime-trust input changed")
	}
	return nil
}

func (plan *RuntimeTrustPlanV1) patchRuntimeTrustOrdinaryInputV1(
	input RuntimeTrustLinkInputV1,
	layout RuntimeTrustSectionLayoutV1,
	code []byte,
) error {
	binding := plan.ordinaryBinding
	if binding == nil {
		return nil
	}
	for index, relocation := range binding.deferredCalls {
		symbol, ok := binding.providerSymbols[relocation.Name]
		if !ok {
			return runtimeTrustClosedTargetViolationV1(
				"ordinary provider relocation %d target %q is absent",
				index,
				relocation.Name,
			)
		}
		targetOffset := uint64(layout.ProviderCodeOffset) + uint64(symbol.Offset)
		if targetOffset >= uint64(layout.CodeBytes) {
			return runtimeTrustClosedTargetViolationV1(
				"ordinary provider relocation %d target is outside Code",
				index,
			)
		}
		if err := patchRuntimeTrustDeferredDisp32V1(
			code,
			relocation.At,
			input.CodeVAddr,
			input.CodeVAddr,
			targetOffset,
		); err != nil {
			return err
		}
	}
	for index, at := range binding.deferredPrivateRoots {
		if layout.ProviderDataOffset < 0 || layout.ProviderDataOffset >= layout.DataBytes {
			return runtimeTrustClosedTargetViolationV1(
				"private root relocation %d target is outside Data",
				index,
			)
		}
		const rootLoadBytes = runtimeabi.MemoryRuntimePrivateProcessRootLoadBytesV1
		start := at - 3
		end := start + rootLoadBytes
		canonical := runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()
		if start < 0 || end > len(input.Code) ||
			!bytes.Equal(input.Code[start:end], canonical) {
			return fmt.Errorf(
				"RTM1007 placeholder_mismatch: private root load %d",
				index,
			)
		}
		replacement := make([]byte, rootLoadBytes)
		copy(replacement, []byte{0x48, 0x8b, 0x3d, 0, 0, 0, 0})
		for offset := 7; offset < len(replacement); offset++ {
			replacement[offset] = 0x90
		}
		copy(code[start:end], replacement)
		if err := patchRuntimeTrustDeferredDisp32V1(
			code,
			at,
			input.CodeVAddr,
			input.DataVAddr,
			uint64(layout.ProviderDataOffset),
		); err != nil {
			return err
		}
	}
	return nil
}

func patchRuntimeTrustDeferredDisp32V1(
	code []byte,
	at int,
	codeVAddr uint64,
	targetBase uint64,
	targetOffset uint64,
) error {
	if at < 0 || at > len(code)-4 {
		return runtimeTrustClosedTargetViolationV1("deferred ordinary patch is outside Code")
	}
	for _, value := range code[at : at+4] {
		if value != 0 {
			return fmt.Errorf("RTM1007 placeholder_mismatch: deferred ordinary patch")
		}
	}
	if codeVAddr > math.MaxUint64-uint64(at) {
		return relocationOverflowV1("deferred ordinary patch link address overflow")
	}
	displacement, err := checkedPrivilegedDisplacementV1(
		targetBase,
		targetOffset,
		codeVAddr+uint64(at),
	)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(displacement))
	return nil
}

func selectedRuntimeTrustFactV1(
	unit *placedRuntimeUnitV1,
	declaration runtimeobjecttrust.RuntimeTrustDeclarationV1,
	codeOffset int,
	rdataOffset int,
	dataOffset int,
) RuntimeTrustSelectedEntryFactV1 {
	return RuntimeTrustSelectedEntryFactV1{
		EntryIndex: unit.entryIndex, Role: unit.entry.Role, Profile: unit.entry.Profile,
		Module: unit.entry.Module, Entry: unit.entry,
		Declaration: cloneDeclarationV1(declaration),
		CodeOffset:  codeOffset, RDataOffset: rdataOffset, DataOffset: dataOffset,
		PatchedCodeDigest: sha256.Sum256(unit.Code),
		PermitConsumed:    true, PlacementConsumed: true,
	}
}

func appendRuntimeTrustPatchFactsV1(
	destination []RuntimeTrustPatchFactV1,
	sites []runtimeobjecttrust.PrivilegedSiteV1,
	facts []privilegedPatchFactV1,
) []RuntimeTrustPatchFactV1 {
	for index, fact := range facts {
		destination = append(destination, RuntimeTrustPatchFactV1{
			EntryIndex: fact.EntryIndex, SiteOrdinal: fact.SiteOrdinal,
			Site:                   sites[index],
			FinalPatchLinkVAddr:    fact.FinalPatchLinkVAddr,
			FinalTargetLinkVAddr:   fact.FinalTargetLinkVAddr,
			EncodedI32:             fact.EncodedI32,
			DecodedTargetLinkVAddr: fact.DecodedTargetLinkVAddr,
			TargetKind:             fact.TargetKind, TargetOffset: fact.TargetOffset,
			AccessClass: fact.AccessClass, AccessBytes: fact.AccessBytes,
		})
	}
	return destination
}

func appendRuntimeTrustExtentV1(
	current int,
	extent int,
	alignment int,
) (offset int, next int, err error) {
	if extent == 0 {
		return current, current, nil
	}
	offset, err = alignRuntimeTrustIntV1(current, alignment)
	if err != nil {
		return 0, 0, err
	}
	next, err = addRuntimeTrustIntV1(offset, extent)
	return offset, next, err
}

func alignRuntimeTrustIntV1(value int, alignment int) (int, error) {
	if value < 0 || alignment <= 0 || alignment&(alignment-1) != 0 {
		return 0, fmt.Errorf("RTM1013 malformed_manifest: invalid section alignment")
	}
	mask := alignment - 1
	if value > math.MaxInt-mask {
		return 0, fmt.Errorf("RTM1008 relocation_overflow: section alignment")
	}
	return (value + mask) &^ mask, nil
}

func addRuntimeTrustIntV1(left int, right int) (int, error) {
	if left < 0 || right < 0 || left > math.MaxInt-right {
		return 0, fmt.Errorf("RTM1008 relocation_overflow: section extent")
	}
	return left + right, nil
}
