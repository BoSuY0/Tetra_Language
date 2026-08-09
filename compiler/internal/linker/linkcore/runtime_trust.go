package linkcore

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"tetra_language/compiler/internal/runtimeobjecttrust"
)

const (
	originRegistryOpenV1   uint32 = 1
	originRegistryClosedV1 uint32 = 2

	rolePermitNewV1      uint32 = 1
	rolePermitConsumedV1 uint32 = 2
	rolePermitRevokedV1  uint32 = 3

	unitUnplacedV1 uint32 = 1
	unitPlacedV1   uint32 = 2

	outputUnpatchedV1 uint32 = 1
	outputPatchedV1   uint32 = 2
)

// noCopyV1 makes go vet -copylocks reject by-value copies of capability and
// placement state. The methods intentionally do no runtime locking.
type noCopyV1 struct{}

func (*noCopyV1) Lock()   {}
func (*noCopyV1) Unlock() {}

type originMarkerV1 struct {
	nonzero [1]byte
}

type rolePermitV1 struct {
	noCopy noCopyV1

	invocation *linkInvocationV1
	marker     *originMarkerV1
	target     runtimeobjecttrust.TargetIDV1
	profile    runtimeobjecttrust.ProfileV1
	role       runtimeobjecttrust.RoleV1
	entryIndex uint32
	state      atomic.Uint32
}

type linkInvocationV1 struct {
	noCopy noCopyV1
	mu     sync.Mutex

	marker            *originMarkerV1
	target            runtimeobjecttrust.TargetIDV1
	profile           runtimeobjecttrust.ProfileV1
	manifest          runtimeobjecttrust.ManifestV1
	manifestDigest    [32]byte
	providerPermit    *rolePermitV1
	coordinatorPermit *rolePermitV1
	state             atomic.Uint32
	placedUnits       atomic.Uint32
}

type trustedRuntimeUnitV1 struct {
	noCopy noCopyV1

	invocation  *linkInvocationV1
	marker      *originMarkerV1
	entry       runtimeobjecttrust.ManifestEntryV1
	entryIndex  uint32
	privateWire []byte
	declaration runtimeobjecttrust.RuntimeTrustDeclarationV1
	sites       []runtimeobjecttrust.PrivilegedSiteV1
	verified    runtimeobjecttrust.VerifiedPreimageV1
	placement   atomic.Uint32
}

type placedRuntimeUnitV1 struct {
	noCopy noCopyV1

	invocation *linkInvocationV1
	entry      runtimeobjecttrust.ManifestEntryV1
	entryIndex uint32
	sites      []runtimeobjecttrust.PrivilegedSiteV1
	Code       []byte
	RData      []byte
	Data       []byte
	patchState atomic.Uint32
}

type privilegedPatchFactV1 struct {
	EntryIndex             uint32
	SiteOrdinal            uint32
	FinalPatchLinkVAddr    uint64
	FinalTargetLinkVAddr   uint64
	EncodedI32             uint32
	DecodedTargetLinkVAddr uint64
	TargetKind             runtimeobjecttrust.PrivilegedTargetKindV1
	TargetOffset           uint64
	AccessClass            runtimeobjecttrust.AccessClassV1
	AccessBytes            uint32
}

func newLinkInvocationV1(
	manifest runtimeobjecttrust.ManifestV1,
	profile runtimeobjecttrust.ProfileV1,
) (*linkInvocationV1, error) {
	raw, err := runtimeobjecttrust.MarshalManifestV1(manifest)
	if err != nil {
		return nil, err
	}
	verifiedManifest, err := runtimeobjecttrust.ParseManifestV1(raw)
	if err != nil {
		return nil, err
	}
	if verifiedManifest.Target != runtimeobjecttrust.TargetLinuxX64 {
		return nil, fmt.Errorf("RTM1011 unsupported_target_privilege: target %d", verifiedManifest.Target)
	}
	if profile != runtimeobjecttrust.ProfileStandalone && profile != runtimeobjecttrust.ProfileKernelCombined {
		return nil, fmt.Errorf("RTM1004 entry_missing_or_duplicate: profile %d", profile)
	}
	providerIndex, coordinatorIndex := -1, -1
	for index, entry := range verifiedManifest.Entries {
		if entry.Profile != profile {
			continue
		}
		switch entry.Role {
		case runtimeobjecttrust.RoleMemrtProvider:
			if providerIndex != -1 {
				return nil, fmt.Errorf("RTM1004 entry_missing_or_duplicate: provider")
			}
			providerIndex = index
		case runtimeobjecttrust.RoleLifecycleCoordinator:
			if coordinatorIndex != -1 {
				return nil, fmt.Errorf("RTM1004 entry_missing_or_duplicate: coordinator")
			}
			coordinatorIndex = index
		}
	}
	if providerIndex == -1 || coordinatorIndex == -1 {
		return nil, fmt.Errorf("RTM1004 entry_missing_or_duplicate: selected profile")
	}
	invocation := &linkInvocationV1{
		marker:         &originMarkerV1{nonzero: [1]byte{1}},
		target:         runtimeobjecttrust.TargetLinuxX64,
		profile:        profile,
		manifest:       verifiedManifest,
		manifestDigest: sha256.Sum256(raw),
	}
	invocation.state.Store(originRegistryOpenV1)
	invocation.providerPermit = newRolePermitV1(
		invocation,
		runtimeobjecttrust.RoleMemrtProvider,
		uint32(providerIndex),
	)
	invocation.coordinatorPermit = newRolePermitV1(
		invocation,
		runtimeobjecttrust.RoleLifecycleCoordinator,
		uint32(coordinatorIndex),
	)
	return invocation, nil
}

func newRolePermitV1(
	invocation *linkInvocationV1,
	role runtimeobjecttrust.RoleV1,
	entryIndex uint32,
) *rolePermitV1 {
	permit := &rolePermitV1{
		invocation: invocation,
		marker:     invocation.marker,
		target:     invocation.target,
		profile:    invocation.profile,
		role:       role,
		entryIndex: entryIndex,
	}
	permit.state.Store(rolePermitNewV1)
	return permit
}

func newTrustedRuntimeUnitV1(
	invocation *linkInvocationV1,
	permit *rolePermitV1,
	producerWire []byte,
	declaration runtimeobjecttrust.RuntimeTrustDeclarationV1,
) (*trustedRuntimeUnitV1, error) {
	if invocation == nil || permit == nil {
		return nil, fmt.Errorf("RTM1002 origin_missing: exact role permit is required")
	}
	invocation.mu.Lock()
	defer invocation.mu.Unlock()
	if invocation.state.Load() != originRegistryOpenV1 {
		return nil, permitReuseV1("origin registry is closed")
	}
	if permit.invocation != invocation || permit.marker != invocation.marker ||
		permit.target != invocation.target || permit.profile != invocation.profile ||
		permit.entryIndex >= uint32(len(invocation.manifest.Entries)) {
		return nil, permitReuseV1("permit invocation binding mismatch")
	}
	wantPermit := invocation.permitForRoleV1(permit.role)
	if wantPermit == nil || permit != wantPermit {
		return nil, permitReuseV1("permit pointer is not the exact invocation role slot")
	}
	if permit.state.Load() != rolePermitNewV1 {
		return nil, permitReuseV1("role permit is not NEW")
	}
	entry := invocation.manifest.Entries[permit.entryIndex]
	if entry.Role != permit.role || entry.Profile != permit.profile || entry.Target != permit.target {
		return nil, permitReuseV1("permit manifest entry binding mismatch")
	}
	if len(producerWire) == 0 || len(producerWire) > 64<<20 || uint64(len(producerWire)) != entry.PreinjectionWireBytes {
		return nil, fmt.Errorf("RTM1005 content_digest_mismatch: producer wire extent mismatch")
	}
	// This is the sole producer-alias break. The producer slice is never retained.
	privateWire := make([]byte, len(producerWire))
	copy(privateWire, producerWire)
	privateDeclaration := cloneDeclarationV1(declaration)
	siteEnd := uint64(entry.PrivilegedSiteFirst) + uint64(entry.PrivilegedSiteCount)
	if siteEnd > uint64(len(invocation.manifest.Sites)) {
		return nil, fmt.Errorf("RTM1006 site_set_mismatch: entry site partition is out of range")
	}
	sites := append(
		[]runtimeobjecttrust.PrivilegedSiteV1(nil),
		invocation.manifest.Sites[entry.PrivilegedSiteFirst:uint32(siteEnd)]...,
	)
	verified, err := runtimeobjecttrust.VerifyPreinjectionV1(
		privateWire,
		privateDeclaration,
		entry,
		sites,
	)
	if err != nil {
		return nil, err
	}
	if !permit.state.CompareAndSwap(rolePermitNewV1, rolePermitConsumedV1) {
		return nil, permitReuseV1("role permit consumption CAS failed")
	}
	unit := &trustedRuntimeUnitV1{
		invocation:  invocation,
		marker:      invocation.marker,
		entry:       entry,
		entryIndex:  permit.entryIndex,
		privateWire: privateWire,
		declaration: privateDeclaration,
		sites:       sites,
		verified:    verified,
	}
	unit.placement.Store(unitUnplacedV1)
	return unit, nil
}

func (invocation *linkInvocationV1) permitForRoleV1(
	role runtimeobjecttrust.RoleV1,
) *rolePermitV1 {
	switch role {
	case runtimeobjecttrust.RoleMemrtProvider:
		return invocation.providerPermit
	case runtimeobjecttrust.RoleLifecycleCoordinator:
		return invocation.coordinatorPermit
	default:
		return nil
	}
}

func (unit *trustedRuntimeUnitV1) placeV1() (*placedRuntimeUnitV1, error) {
	if unit == nil || unit.invocation == nil || unit.marker != unit.invocation.marker {
		return nil, permitReuseV1("trusted unit origin binding is invalid")
	}
	unit.invocation.mu.Lock()
	defer unit.invocation.mu.Unlock()
	if unit.invocation.state.Load() != originRegistryOpenV1 {
		return nil, permitReuseV1("origin registry is closed")
	}
	if unit.placement.Load() != unitUnplacedV1 {
		return nil, permitReuseV1("trusted unit is not UNPLACED")
	}
	verified, err := runtimeobjecttrust.VerifyPreinjectionV1(
		unit.privateWire,
		unit.declaration,
		unit.entry,
		unit.sites,
	)
	if err != nil {
		return nil, fmt.Errorf("RTM1009 post_lto_mutation: %w", err)
	}
	if verified.PreinjectionWireHash != unit.verified.PreinjectionWireHash ||
		verified.ObjectTableImageHash != unit.verified.ObjectTableImageHash ||
		verified.OrdinaryRelocationHash != unit.verified.OrdinaryRelocationHash {
		return nil, fmt.Errorf("RTM1009 post_lto_mutation: private preimage facts changed")
	}
	if !unit.placement.CompareAndSwap(unitUnplacedV1, unitPlacedV1) {
		return nil, permitReuseV1("trusted unit placement CAS failed")
	}
	if count := unit.invocation.placedUnits.Add(1); count > 2 {
		return nil, permitReuseV1("more than two trusted units were placed")
	}
	placed := &placedRuntimeUnitV1{
		invocation: unit.invocation,
		entry:      unit.entry,
		entryIndex: unit.entryIndex,
		sites:      append([]runtimeobjecttrust.PrivilegedSiteV1(nil), unit.sites...),
		Code:       append([]byte(nil), verified.Object.Code...),
		RData:      append([]byte(nil), verified.Object.RData...),
		Data:       append([]byte(nil), verified.Object.Data...),
	}
	placed.patchState.Store(outputUnpatchedV1)
	return placed, nil
}

func (unit *placedRuntimeUnitV1) patchPrivilegedSitesV1(
	codeBase uint64,
	targetBases map[runtimeobjecttrust.PrivilegedTargetKindV1]uint64,
) ([]privilegedPatchFactV1, error) {
	if unit == nil || unit.invocation == nil || unit.patchState.Load() != outputUnpatchedV1 {
		return nil, permitReuseV1("placed output is not UNPATCHED")
	}
	if !unit.patchState.CompareAndSwap(outputUnpatchedV1, outputPatchedV1) {
		return nil, permitReuseV1("placed output patch CAS failed")
	}
	facts := make([]privilegedPatchFactV1, 0, len(unit.sites))
	for index, site := range unit.sites {
		base, ok := targetBases[site.TargetKind]
		if !ok {
			return nil, fmt.Errorf("RTM1019 lifecycle_target_or_seal_violation: site %d target %d is absent", index, site.TargetKind)
		}
		patchEnd := site.PatchOffset + uint64(site.PatchWidth)
		if patchEnd > uint64(len(unit.Code)) {
			return nil, fmt.Errorf("RTM1017 instruction_or_taint_violation: site %d patch is outside Code", index)
		}
		for _, value := range unit.Code[site.PatchOffset:patchEnd] {
			if value != 0 {
				return nil, fmt.Errorf("RTM1007 placeholder_mismatch: site %d", index)
			}
		}
		if codeBase > math.MaxUint64-site.PatchOffset {
			return nil, relocationOverflowV1("patch link address overflow")
		}
		patchLinkVAddr := codeBase + site.PatchOffset
		displacement, err := checkedPrivilegedDisplacementV1(base, site.TargetOffset, patchLinkVAddr)
		if err != nil {
			return nil, err
		}
		binary.LittleEndian.PutUint32(
			unit.Code[site.PatchOffset:patchEnd],
			uint32(displacement),
		)
		if base > math.MaxUint64-site.TargetOffset {
			return nil, relocationOverflowV1("target link address overflow")
		}
		target := base + site.TargetOffset
		facts = append(facts, privilegedPatchFactV1{
			EntryIndex:             unit.entryIndex,
			SiteOrdinal:            site.SiteOrdinal,
			FinalPatchLinkVAddr:    patchLinkVAddr,
			FinalTargetLinkVAddr:   target,
			EncodedI32:             uint32(displacement),
			DecodedTargetLinkVAddr: target,
			TargetKind:             site.TargetKind,
			TargetOffset:           site.TargetOffset,
			AccessClass:            site.AccessClass,
			AccessBytes:            site.AccessBytes,
		})
	}
	return facts, nil
}

func checkedPrivilegedDisplacementV1(
	targetBase uint64,
	targetOffset uint64,
	patchLinkVAddr uint64,
) (int32, error) {
	if targetBase > math.MaxUint64-targetOffset {
		return 0, relocationOverflowV1("target address overflow")
	}
	target := targetBase + targetOffset
	if patchLinkVAddr > math.MaxUint64-4 {
		return 0, relocationOverflowV1("patch next address overflow")
	}
	next := patchLinkVAddr + 4
	if target >= next {
		delta := target - next
		if delta > math.MaxInt32 {
			return 0, relocationOverflowV1("positive displacement exceeds i32")
		}
		return int32(delta), nil
	}
	magnitude := next - target
	if magnitude > uint64(math.MaxInt32)+1 {
		return 0, relocationOverflowV1("negative displacement exceeds i32")
	}
	if magnitude == uint64(math.MaxInt32)+1 {
		return math.MinInt32, nil
	}
	return -int32(magnitude), nil
}

func (invocation *linkInvocationV1) closeSuccessV1() error {
	if invocation == nil {
		return permitReuseV1("nil invocation")
	}
	invocation.mu.Lock()
	defer invocation.mu.Unlock()
	if invocation.state.Load() != originRegistryOpenV1 {
		return permitReuseV1("origin registry is not OPEN")
	}
	if invocation.providerPermit.state.Load() != rolePermitConsumedV1 ||
		invocation.coordinatorPermit.state.Load() != rolePermitConsumedV1 ||
		invocation.placedUnits.Load() != 2 {
		return permitReuseV1("two consumed permits and two placements are required")
	}
	if !invocation.state.CompareAndSwap(originRegistryOpenV1, originRegistryClosedV1) {
		return permitReuseV1("origin registry close CAS failed")
	}
	return nil
}

func (invocation *linkInvocationV1) closeFailureV1() {
	if invocation == nil {
		return
	}
	invocation.mu.Lock()
	defer invocation.mu.Unlock()
	if invocation.providerPermit != nil {
		invocation.providerPermit.state.CompareAndSwap(rolePermitNewV1, rolePermitRevokedV1)
	}
	if invocation.coordinatorPermit != nil {
		invocation.coordinatorPermit.state.CompareAndSwap(rolePermitNewV1, rolePermitRevokedV1)
	}
	invocation.state.CompareAndSwap(originRegistryOpenV1, originRegistryClosedV1)
}

func cloneDeclarationV1(
	declaration runtimeobjecttrust.RuntimeTrustDeclarationV1,
) runtimeobjecttrust.RuntimeTrustDeclarationV1 {
	declaration.ObjectTableImage = append([]byte(nil), declaration.ObjectTableImage...)
	declaration.ClosedTargets = append(
		[]runtimeobjecttrust.ClosedTargetV1(nil),
		declaration.ClosedTargets...,
	)
	return declaration
}

func permitReuseV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1018 permit_or_placement_reuse: "+format, arguments...)
}

func relocationOverflowV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1008 relocation_overflow: "+format, arguments...)
}
