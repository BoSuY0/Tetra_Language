package linkcore

import (
	"crypto/sha256"
	"fmt"
	"math"
	"sync/atomic"

	buildruntime "tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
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
	ControlVAddr  uint64
	EvidenceVAddr uint64
	PlanVAddr     uint64

	CapabilityUnionDigest [32]byte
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
	state              atomic.Uint32
}

func PrepareRuntimeTrustPlanV1(
	profile runtimeobjecttrust.ProfileV1,
) (*RuntimeTrustPlanV1, error) {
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

	produced, err := buildruntime.BuildRuntimeTrustedUnitsV1()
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
				fmt.Errorf("RTM1004 entry_missing_or_duplicate: generated role %d profile %d", role, profile)
		}
		selected = unit
	}
	if selected == nil || selected.Object == nil || selected.Object.RequirementProfile == nil {
		return buildruntime.RuntimeTrustedUnitV1{}, runtimeobjecttrust.RuntimeTrustDeclarationV1{},
			fmt.Errorf("RTM1004 entry_missing_or_duplicate: generated role %d profile %d", role, profile)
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
			return nil, fmt.Errorf("RTM1015 declaration_or_union_mismatch: entry %d: %w", index, err)
		}
		if uint64(profile.Requirements) != declaration.RequirementBits {
			return nil, fmt.Errorf("RTM1015 declaration_or_union_mismatch: entry %d requirement bits", index)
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
		return RuntimeTrustSectionLayoutV1{}, fmt.Errorf("RTM1002 origin_missing: runtime trust plan is absent")
	}
	if codeBytes < 0 || rdataBytes < 0 || dataBytes < 0 ||
		len(profileBytes) != 256 || len(configurationBytes) != 512 {
		return RuntimeTrustSectionLayoutV1{}, fmt.Errorf("RTM1019 lifecycle_target_or_seal_violation: section or record extent")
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
	layout.CodeBytes, err = addRuntimeTrustIntV1(layout.CoordinatorCodeOffset, len(plan.coordinator.Code))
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
		return output, fmt.Errorf("RTM1015 declaration_or_union_mismatch: zero capability union digest")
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
		runtimeobjecttrust.TargetLifecycleProfileV1:      input.RDataVAddr + uint64(layout.ProfileRDataOffset),
		runtimeobjecttrust.TargetTeardownConfigurationV1: input.RDataVAddr + uint64(layout.ConfigurationRDataOffset),
		runtimeobjecttrust.TargetLifecycleAuthorityV1:    input.ControlVAddr,
		runtimeobjecttrust.TargetLifecycleMutableV1:      input.ControlVAddr + 256,
		runtimeobjecttrust.TargetLifecycleEvidenceV1:     input.EvidenceVAddr,
		runtimeobjecttrust.TargetTeardownPlanV1:          input.PlanVAddr,
		runtimeobjecttrust.TargetPrivateFreezeHelperCodeV1: input.CodeVAddr +
			uint64(layout.ProviderCodeOffset) + plan.providerFreezeCode,
	}
	providerFacts, err := plan.provider.patchPrivilegedSitesV1(
		input.CodeVAddr+uint64(layout.ProviderCodeOffset),
		targetBases,
	)
	if err != nil {
		return output, err
	}
	coordinatorFacts, err := plan.coordinator.patchPrivilegedSitesV1(
		input.CodeVAddr+uint64(layout.CoordinatorCodeOffset),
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
	}
	success = true
	return output, nil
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
