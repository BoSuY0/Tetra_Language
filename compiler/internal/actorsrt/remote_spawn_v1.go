package actorsrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/actorremoteabi"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorLanguageSourceAPISHA256V1 = "fef7f0078340c658d53312ce1fbc96fe" +
		"48bfb09e9e1fc390f6ca85d04cf41301"
	ActorLanguagePhysicalABISHA256V1 = "e070852f92905ade5bfc98712c18fa64" +
		"1eec2ebafd4d55c34d3255726428eb24"
	ActorRelationsPhysicalABISHA256V1 = "2f6799bd477f351a531f97122f986914" +
		"1313a87db690dd0ed9e73e201cf7aee4"
	ActorWirePhysicalABISHA256V1 = "2884fb9ef341881805f908f955fb5c71" +
		"07dc6b38d1e9b50ce061591fb65cf9a9"
	ActorDistributionPhysicalABISHA256V1 = "5d8e286ed8f554087e17df0961d73654" +
		"3e05126dda8d370e480b876bb00c7e0f"

	RemoteEntryMinimumV1                 = uint32(0x1000)
	RemoteEntryMaximumV1                 = uint32(0x1fff)
	RemoteEntryLimitV1                   = uint32(4_096)
	RemoteSpawnSupervisorLimitV1         = uint32(4_096)
	RemoteSpawnOwnerLimitV1              = uint32(32)
	RemoteSpawnPeerLimitV1               = uint32(1_024)
	RemoteSpawnPendingLimitV1            = uint32(256)
	RemoteSpawnPendingOwnerLimitV1       = uint32(8)
	RemoteSpawnPendingPeerLimitV1        = uint32(64)
	RemoteSpawnStateByteLimitV1          = uint32(65_136)
	RemoteSpawnQuarantineByteLimitV1     = uint64(16_777_216)
	RemoteSpawnEncodedByteLimitV1        = uint64(16_777_216)
	RemoteSpawnPreparedTimeoutNSV1       = uint64(30_000_000_000)
	RemoteLifecycleRenewPeriodNSV1       = uint64(2_000_000_000)
	RemoteLifecycleLeaseExpiryNSV1       = uint64(10_000_000_000)
	RemoteLifecycleResolutionHorizonNSV1 = uint64(120_000_000_000)
	RemoteLifecycleRenewNodeLimitV1      = uint32(64)
	RemoteLifecycleRenewRowLimitV1       = uint32(36_864)
	RemoteLifecycleRenewRowsPerFrameV1   = uint32(1_023)
	RemoteLifecycleRenewFrameLimitV1     = uint32(99)
)

var (
	ErrRemoteAuthorityV1      = errors.New("remote lifecycle v1 authority is invalid")
	ErrRemoteEntryRegistryV1  = errors.New("remote actor entry registry v1 is invalid")
	ErrRemoteSpawnConfigV1    = errors.New("remote spawn v1 configuration is invalid")
	ErrRemoteSpawnResourceV1  = errors.New("remote spawn v1 resource limit")
	ErrRemoteSpawnStateV1     = errors.New("remote spawn v1 state is invalid")
	ErrRemoteSpawnIdentityV1  = errors.New("remote spawn v1 identity is invalid")
	ErrRemoteSpawnStaleV1     = errors.New("remote spawn v1 handle is stale")
	ErrRemoteSpawnCommittedV1 = errors.New("remote spawn v1 ownership already committed")
)

type RemoteAuthorityV1 struct {
	SourceAPISHA256             string
	ActorPhysicalSHA256         string
	RelationsPhysicalSHA256     string
	WirePhysicalSHA256          string
	DistributionPhysicalSHA256  string
	ExecutableClosureGeneration [32]byte
}

func LoadRemoteAuthorityV1(root string) (RemoteAuthorityV1, error) {
	_, receipt, err := actorremoteabi.ReadAndValidateExecutableClosureV1(root)
	if err != nil {
		return RemoteAuthorityV1{}, err
	}
	authority := RemoteAuthorityV1{
		SourceAPISHA256:             ActorLanguageSourceAPISHA256V1,
		ActorPhysicalSHA256:         ActorLanguagePhysicalABISHA256V1,
		RelationsPhysicalSHA256:     ActorRelationsPhysicalABISHA256V1,
		WirePhysicalSHA256:          ActorWirePhysicalABISHA256V1,
		DistributionPhysicalSHA256:  ActorDistributionPhysicalABISHA256V1,
		ExecutableClosureGeneration: receipt,
	}
	if err := authority.ValidateV1(); err != nil {
		return RemoteAuthorityV1{}, err
	}
	return authority, nil
}

func (authority RemoteAuthorityV1) ValidateV1() error {
	if runtimeabi.ActorStaticABISourceAPISHA256V1 != ActorLanguageSourceAPISHA256V1 ||
		runtimeabi.ActorStaticABIPhysicalSHA256V1 != ActorLanguagePhysicalABISHA256V1 ||
		runtimeabi.ActorRelationsPhysicalABISHA256V1 != ActorRelationsPhysicalABISHA256V1 {
		return ErrRemoteAuthorityV1
	}
	if authority.SourceAPISHA256 != ActorLanguageSourceAPISHA256V1 ||
		authority.ActorPhysicalSHA256 != ActorLanguagePhysicalABISHA256V1 ||
		authority.RelationsPhysicalSHA256 != ActorRelationsPhysicalABISHA256V1 ||
		authority.WirePhysicalSHA256 != ActorWirePhysicalABISHA256V1 ||
		authority.DistributionPhysicalSHA256 != ActorDistributionPhysicalABISHA256V1 ||
		zeroDigestV1(authority.ExecutableClosureGeneration) {
		return ErrRemoteAuthorityV1
	}
	return nil
}

type RemoteActorEntryRowV1 struct {
	EntryID                        uint32
	RemoteSpawnSafe                bool
	EntryLogicalDigest             [32]byte
	StateSchemaDigest              [32]byte
	StateSerializerDigest          [32]byte
	MessageSchemaDigest            [32]byte
	RuntimeConfigDigest            [32]byte
	CapabilityDigest               [32]byte
	ExecutableDigest               [32]byte
	ActorTaskProgramRegistryDigest [32]byte
	SemanticProfileDigest          [32]byte
	EntryContractDigest            [32]byte
	MaxEncodedBytes                uint32
	MaxDecodedOwnedBytes           uint32
}

type RemoteActorEntryRegistryV1 struct {
	authority             RemoteAuthorityV1
	registryDigest        [32]byte
	programRegistryDigest [32]byte
	semanticProfileDigest [32]byte
	rows                  []RemoteActorEntryRowV1
}

type RemoteActorEntryV1 struct {
	entryID      uint32
	reservedZero uint32
}

func NewRemoteActorEntryRegistryV1(
	authority RemoteAuthorityV1,
	programRegistryDigest [32]byte,
	semanticProfileDigest [32]byte,
	rows []RemoteActorEntryRowV1,
) (*RemoteActorEntryRegistryV1, error) {
	if err := authority.ValidateV1(); err != nil || zeroDigestV1(programRegistryDigest) ||
		zeroDigestV1(semanticProfileDigest) || len(rows) > int(RemoteEntryLimitV1) {
		return nil, ErrRemoteEntryRegistryV1
	}
	copyRows := append([]RemoteActorEntryRowV1(nil), rows...)
	previous := uint32(0)
	for index := range copyRows {
		row := &copyRows[index]
		if row.EntryID < RemoteEntryMinimumV1 || row.EntryID > RemoteEntryMaximumV1 ||
			index > 0 && row.EntryID <= previous || !row.RemoteSpawnSafe ||
			row.ActorTaskProgramRegistryDigest != programRegistryDigest ||
			row.SemanticProfileDigest != semanticProfileDigest ||
			row.MaxEncodedBytes > RemoteSpawnStateByteLimitV1 ||
			row.MaxDecodedOwnedBytes > RemoteSpawnStateByteLimitV1 ||
			remoteEntryRowHasZeroDigestV1(*row) ||
			row.EntryContractDigest != remoteEntryContractDigestV1(*row) {
			return nil, ErrRemoteEntryRegistryV1
		}
		previous = row.EntryID
	}
	registryDigest, err := remoteEntryRegistryDigestV1(
		programRegistryDigest,
		semanticProfileDigest,
		copyRows,
	)
	if err != nil || zeroDigestV1(registryDigest) {
		return nil, ErrRemoteEntryRegistryV1
	}
	return &RemoteActorEntryRegistryV1{
		authority:             authority,
		registryDigest:        registryDigest,
		programRegistryDigest: programRegistryDigest,
		semanticProfileDigest: semanticProfileDigest,
		rows:                  copyRows,
	}, nil
}

func (registry *RemoteActorEntryRegistryV1) EntryV1(entryID uint32) (RemoteActorEntryV1, error) {
	if registry == nil || registry.rowV1(entryID) == nil {
		return RemoteActorEntryV1{}, ErrRemoteEntryRegistryV1
	}
	return RemoteActorEntryV1{entryID: entryID}, nil
}

func (registry *RemoteActorEntryRegistryV1) RegistryDigestV1() [32]byte {
	if registry == nil {
		return [32]byte{}
	}
	return registry.registryDigest
}

func (registry *RemoteActorEntryRegistryV1) rowV1(entryID uint32) *RemoteActorEntryRowV1 {
	if registry == nil {
		return nil
	}
	left, right := 0, len(registry.rows)
	for left < right {
		middle := left + (right-left)/2
		if registry.rows[middle].EntryID < entryID {
			left = middle + 1
		} else {
			right = middle
		}
	}
	if left >= len(registry.rows) || registry.rows[left].EntryID != entryID {
		return nil
	}
	return &registry.rows[left]
}

func remoteEntryContractDigestV1(row RemoteActorEntryRowV1) [32]byte {
	digest := sha256.New()
	digest.Write([]byte("tetra.actor.remote-entry.v1\x00"))
	var entryID [4]byte
	binary.BigEndian.PutUint32(entryID[:], row.EntryID)
	digest.Write(entryID[:])
	for _, value := range [][32]byte{
		row.EntryLogicalDigest,
		row.StateSchemaDigest,
		row.StateSerializerDigest,
		row.MessageSchemaDigest,
		row.RuntimeConfigDigest,
		row.CapabilityDigest,
		row.ExecutableDigest,
		row.ActorTaskProgramRegistryDigest,
	} {
		digest.Write(value[:])
	}
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result
}

func remoteEntryRegistryDigestV1(
	programRegistryDigest [32]byte,
	semanticProfileDigest [32]byte,
	rows []RemoteActorEntryRowV1,
) ([32]byte, error) {
	var canonical bytes.Buffer
	canonical.WriteString(`{"actor_task_program_registry_digest":"`)
	canonical.WriteString(hex.EncodeToString(programRegistryDigest[:]))
	canonical.WriteString(`","entries":[`)
	for index, row := range rows {
		if index != 0 {
			canonical.WriteByte(',')
		}
		canonical.WriteString(`{"actor_task_program_registry_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.ActorTaskProgramRegistryDigest[:]))
		canonical.WriteString(`","capability_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.CapabilityDigest[:]))
		canonical.WriteString(`","entry_contract_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.EntryContractDigest[:]))
		canonical.WriteString(`","entry_id":`)
		canonical.WriteString(strconv.FormatUint(uint64(row.EntryID), 10))
		canonical.WriteString(`,"entry_logical_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.EntryLogicalDigest[:]))
		canonical.WriteString(`","executable_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.ExecutableDigest[:]))
		canonical.WriteString(`","max_decoded_owned_bytes":`)
		canonical.WriteString(strconv.FormatUint(uint64(row.MaxDecodedOwnedBytes), 10))
		canonical.WriteString(`,"max_encoded_bytes":`)
		canonical.WriteString(strconv.FormatUint(uint64(row.MaxEncodedBytes), 10))
		canonical.WriteString(`,"message_schema_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.MessageSchemaDigest[:]))
		canonical.WriteString(`","remote_spawn_safe":true,"runtime_config_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.RuntimeConfigDigest[:]))
		canonical.WriteString(`","semantic_profile_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.SemanticProfileDigest[:]))
		canonical.WriteString(`","state_schema_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.StateSchemaDigest[:]))
		canonical.WriteString(`","state_serializer_digest":"`)
		canonical.WriteString(hex.EncodeToString(row.StateSerializerDigest[:]))
		canonical.WriteString(`"}`)
	}
	canonical.WriteString(`],"entry_count":`)
	canonical.WriteString(strconv.Itoa(len(rows)))
	canonical.WriteString(`,"schema":"tetra.actor.generated-remote-entry-registry.v1",`)
	canonical.WriteString(`"schema_version":1,"semantic_profile_digest":"`)
	canonical.WriteString(hex.EncodeToString(semanticProfileDigest[:]))
	canonical.WriteString(`","target_id":1}`)
	digest := sha256.New()
	digest.Write([]byte("tetra.actor.generated-remote-entry-registry.v1\x00"))
	digest.Write(canonical.Bytes())
	var result [32]byte
	copy(result[:], digest.Sum(nil))
	return result, nil
}

func remoteEntryRowHasZeroDigestV1(row RemoteActorEntryRowV1) bool {
	for _, value := range [][32]byte{
		row.EntryLogicalDigest,
		row.StateSchemaDigest,
		row.StateSerializerDigest,
		row.MessageSchemaDigest,
		row.RuntimeConfigDigest,
		row.CapabilityDigest,
		row.ExecutableDigest,
		row.ActorTaskProgramRegistryDigest,
		row.SemanticProfileDigest,
		row.EntryContractDigest,
	} {
		if zeroDigestV1(value) {
			return true
		}
	}
	return false
}

type RemoteLeaseRootV1 struct {
	Control            atomic.Uint64
	OwnerRef           runtimeabi.ActorRefV1
	OwnerCreationEpoch uint64
	LeaseCount         atomic.Uint32
	CleanupCursor      uint32
	HandlesPagePtr     uint64
	WaitEpoch          atomic.Uint64
	AdmissionSequence  uint64
	ReservedZero       [64]byte
}

type RemoteLeaseHandlePageV1 struct {
	Handles [32]atomic.Uint64
}

type RemoteLeaseSupervisorV1 struct {
	Control             atomic.Uint64
	Kind                uint32
	RootIndexSlot       uint32
	SpawnID             [16]byte
	LeaseToken          [32]byte
	SourceRef           runtimeabi.ActorRefV1
	ChildRef            runtimeabi.ActorRefV1
	SourceCreationEpoch uint64
	ChildCreationEpoch  uint64
	PreparedDeadlineNS  uint64
	LeaseDeadlineNS     uint64
	LeaseSequence       uint64
	BrokerObjectHandle  uint64
	EntryContractDigest [32]byte
	EncodedStateDigest  [32]byte
	TerminalReasonKind  uint32
	TerminalReasonCode  int32
	Flags               uint32
	ReservedZero0       uint32
	StateSequence       uint64
	ReservedZero1       [24]byte
}

type RemoteResolutionHandleV1 struct {
	ObjectHandle uint64
	Kind         uint32
	ReservedZero uint32
}

const (
	RemoteResolutionSpawnV1         = uint32(1)
	RemoteResolutionMonitorCreateV1 = uint32(2)
	RemoteResolutionMonitorCancelV1 = uint32(3)
)

type RemoteSpawnSourceStateV1 uint8

const (
	RemoteSpawnSourceFreeV1 RemoteSpawnSourceStateV1 = iota
	RemoteSpawnSourceReservedV1
	RemoteSpawnSourcePrepareHandedOffV1
	RemoteSpawnSourcePreparedV1
	RemoteSpawnSourceClaimHandedOffV1
	RemoteSpawnSourceActiveV1
	RemoteSpawnSourceRevokingV1
	RemoteSpawnSourceTombstoneV1
)

type RemoteStateOwnerV1 struct {
	Bytes []byte
}

type RemoteSpawnRuntimeConfigV1 struct {
	SourceNodeEpoch     uint64
	RootSlots           uint32
	SupervisorSlots     uint32
	PeerRoutes          uint32
	GlobalSupervisors   uint32
	PerOwnerSupervisors uint32
	PerPeerSupervisors  uint32
	PendingGlobal       uint32
	PendingPerOwner     uint32
	PendingPerPeer      uint32
	QuarantineBytes     uint64
	EncodedBytes        uint64
}

func DefaultRemoteSpawnRuntimeConfigV1(sourceNodeEpoch uint64) RemoteSpawnRuntimeConfigV1 {
	return RemoteSpawnRuntimeConfigV1{
		SourceNodeEpoch:     sourceNodeEpoch,
		RootSlots:           runtimeabi.ActorStaticABIActorSlotCountV1,
		SupervisorSlots:     RemoteSpawnSupervisorLimitV1,
		PeerRoutes:          runtimeabi.ActorStaticABIMaxRemoteRoutesV1,
		GlobalSupervisors:   RemoteSpawnSupervisorLimitV1,
		PerOwnerSupervisors: RemoteSpawnOwnerLimitV1,
		PerPeerSupervisors:  RemoteSpawnPeerLimitV1,
		PendingGlobal:       RemoteSpawnPendingLimitV1,
		PendingPerOwner:     RemoteSpawnPendingOwnerLimitV1,
		PendingPerPeer:      RemoteSpawnPendingPeerLimitV1,
		QuarantineBytes:     RemoteSpawnQuarantineByteLimitV1,
		EncodedBytes:        RemoteSpawnEncodedByteLimitV1,
	}
}

type remoteSpawnMetaV1 struct {
	generation     uint32
	state          RemoteSpawnSourceStateV1
	owner          *RelationActorV1
	target         runtimeabi.NodeIdentityV1
	entryID        uint32
	rootIndex      uint32
	rootPageSlot   uint32
	quarantined    []byte
	encoded        []byte
	chargedBytes   uint64
	resolutionLive bool
	firstDataNS    uint64
	horizonNS      uint64
	nextRenewNS    uint64
	controlDurable bool
}

type remoteSpawnUsageV1 struct {
	owner           []uint32
	ownerPending    []uint32
	peer            []uint32
	peerPending     []uint32
	global          uint32
	pending         uint32
	quarantineBytes uint64
	encodedBytes    uint64
}

type RemoteSpawnControlKindV1 uint8

const (
	RemoteSpawnControlNoneV1 RemoteSpawnControlKindV1 = iota
	RemoteSpawnControlClaimV1
	RemoteSpawnControlQueryV1
	RemoteSpawnControlRevokeV1
	RemoteSpawnControlRenewV1
)

type RemoteSpawnControlObligationV1 struct {
	Kind       RemoteSpawnControlKindV1
	Generation uint32
	SpawnID    [16]byte
	LeaseToken [32]byte
	Sequence   uint64
}

type RemoteSpawnRuntimeV1 struct {
	relations       *RelationRuntimeV1
	authority       RemoteAuthorityV1
	registry        *RemoteActorEntryRegistryV1
	config          RemoteSpawnRuntimeConfigV1
	roots           []RemoteLeaseRootV1
	rootGenerations []uint32
	pages           []RemoteLeaseHandlePageV1
	supervisors     []RemoteLeaseSupervisorV1
	meta            []remoteSpawnMetaV1
	controls        []RemoteSpawnControlObligationV1
	usage           remoteSpawnUsageV1
	spawnCounter    uint64
	sequence        uint64
	admissionClosed bool
}

type RemoteLeaseCleanupSinkV1 interface {
	CloseRemoteLeaseRootV1(owner *RelationActorV1) error
}

func NewRemoteSpawnRuntimeV1(
	relations *RelationRuntimeV1,
	authority RemoteAuthorityV1,
	registry *RemoteActorEntryRegistryV1,
	config RemoteSpawnRuntimeConfigV1,
) (*RemoteSpawnRuntimeV1, error) {
	if relations == nil || registry == nil || registry.authority != authority ||
		authority.ValidateV1() != nil || !validRemoteSpawnConfigV1(config) ||
		relations.remoteLeaseSink != nil {
		return nil, ErrRemoteSpawnConfigV1
	}
	runtimeState := &RemoteSpawnRuntimeV1{
		relations:       relations,
		authority:       authority,
		registry:        registry,
		config:          config,
		roots:           make([]RemoteLeaseRootV1, config.RootSlots),
		rootGenerations: make([]uint32, config.RootSlots),
		pages:           make([]RemoteLeaseHandlePageV1, config.RootSlots),
		supervisors:     make([]RemoteLeaseSupervisorV1, config.SupervisorSlots),
		meta:            make([]remoteSpawnMetaV1, config.SupervisorSlots),
		controls:        make([]RemoteSpawnControlObligationV1, config.SupervisorSlots),
	}
	runtimeState.usage.owner = make([]uint32, runtimeabi.ActorStaticABIActorSlotCountV1+1)
	runtimeState.usage.ownerPending = make([]uint32, runtimeabi.ActorStaticABIActorSlotCountV1+1)
	runtimeState.usage.peer = make([]uint32, config.PeerRoutes+1)
	runtimeState.usage.peerPending = make([]uint32, config.PeerRoutes+1)
	for index := range runtimeState.meta {
		runtimeState.meta[index].generation = 1
	}
	for index := range runtimeState.rootGenerations {
		runtimeState.rootGenerations[index] = 1
	}
	relations.remoteLeaseSink = runtimeState
	return runtimeState, nil
}

func validRemoteSpawnConfigV1(config RemoteSpawnRuntimeConfigV1) bool {
	return config.SourceNodeEpoch != 0 && config.RootSlots != 0 &&
		config.RootSlots <= runtimeabi.ActorStaticABIActorSlotCountV1 &&
		config.SupervisorSlots != 0 && config.SupervisorSlots <= RemoteSpawnSupervisorLimitV1 &&
		config.PeerRoutes != 0 && config.PeerRoutes <= runtimeabi.ActorStaticABIMaxRemoteRoutesV1 &&
		config.GlobalSupervisors != 0 && config.GlobalSupervisors <= config.SupervisorSlots &&
		config.GlobalSupervisors <= RemoteSpawnSupervisorLimitV1 &&
		config.PerOwnerSupervisors != 0 && config.PerOwnerSupervisors <= RemoteSpawnOwnerLimitV1 &&
		config.PerPeerSupervisors != 0 && config.PerPeerSupervisors <= RemoteSpawnPeerLimitV1 &&
		config.PendingGlobal != 0 && config.PendingGlobal <= RemoteSpawnPendingLimitV1 &&
		config.PendingGlobal <= config.GlobalSupervisors &&
		config.PendingPerOwner != 0 && config.PendingPerOwner <= RemoteSpawnPendingOwnerLimitV1 &&
		config.PendingPerOwner <= config.PerOwnerSupervisors &&
		config.PendingPerPeer != 0 && config.PendingPerPeer <= RemoteSpawnPendingPeerLimitV1 &&
		config.PendingPerPeer <= config.PerPeerSupervisors &&
		config.QuarantineBytes != 0 && config.QuarantineBytes <= RemoteSpawnQuarantineByteLimitV1 &&
		config.EncodedBytes != 0 && config.EncodedBytes <= RemoteSpawnEncodedByteLimitV1
}

func (runtimeState *RemoteSpawnRuntimeV1) BeginRemoteSpawnV1(
	owner *RelationActorV1,
	target runtimeabi.NodeIdentityV1,
	entry RemoteActorEntryV1,
	state *RemoteStateOwnerV1,
	nowNS uint64,
) (RemoteResolutionHandleV1, error) {
	if runtimeState == nil || owner == nil || state == nil || runtimeState.admissionClosed ||
		owner.Ref.RouteIndex != 0 || owner.Ref.ActorSlot == 0 ||
		owner.Root.CreationEpoch == 0 || entry.reservedZero != 0 ||
		target.RouteIndex == 0 || target.RouteIndex > runtimeState.config.PeerRoutes ||
		target.NodeID == 0 || target.NodeEpoch == 0 || target.RouteGeneration == 0 ||
		target.ReservedZero != 0 {
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnIdentityV1
	}
	row := runtimeState.registry.rowV1(entry.entryID)
	if row == nil || len(state.Bytes) > int(row.MaxEncodedBytes) ||
		len(state.Bytes) > int(row.MaxDecodedOwnedBytes) {
		return RemoteResolutionHandleV1{}, ErrRemoteEntryRegistryV1
	}
	encodedBytes := uint64(len(state.Bytes))
	if !runtimeState.canReserveSourceV1(owner.Ref.ActorSlot, target.RouteIndex, encodedBytes) {
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnResourceV1
	}
	supervisorIndex, ok := runtimeState.freeSupervisorV1()
	if !ok {
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnResourceV1
	}
	rootIndex, rootWasNew, err := runtimeState.rootForOwnerV1(owner)
	if err != nil {
		return RemoteResolutionHandleV1{}, err
	}
	pageSlot, ok := freeLeasePageSlotV1(&runtimeState.pages[rootIndex])
	if !ok {
		if rootWasNew {
			runtimeState.rollbackNewRootV1(owner, rootIndex)
		}
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnResourceV1
	}
	meta := &runtimeState.meta[supervisorIndex]
	handle := encodeRemoteObjectHandleV1(supervisorIndex, meta.generation)
	runtimeState.reserveSourceUsageV1(owner.Ref.ActorSlot, target.RouteIndex, encodedBytes)
	supervisor := &runtimeState.supervisors[supervisorIndex]
	*supervisor = RemoteLeaseSupervisorV1{}
	supervisor.Kind = 1
	supervisor.RootIndexSlot = pageSlot
	supervisor.SourceRef = owner.Ref
	supervisor.SourceCreationEpoch = owner.Root.CreationEpoch
	supervisor.EntryContractDigest = row.EntryContractDigest
	supervisor.EncodedStateDigest = sha256.Sum256(state.Bytes)
	supervisor.StateSequence = runtimeState.nextSequenceV1()
	supervisor.Control.Store(encodeRemoteSpawnControlV1(RemoteSpawnSourceReservedV1, meta.generation))
	page := &runtimeState.pages[rootIndex]
	if !page.Handles[pageSlot].CompareAndSwap(0, handle) {
		runtimeState.rollbackSourceUsageV1(owner.Ref.ActorSlot, target.RouteIndex, encodedBytes)
		if rootWasNew {
			runtimeState.rollbackNewRootV1(owner, rootIndex)
		}
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnStateV1
	}
	runtimeState.roots[rootIndex].LeaseCount.Add(1)
	if runtimeState.spawnCounter == ^uint64(0) {
		runtimeState.admissionClosed = true
		runtimeState.rollbackInsertedSupervisorV1(
			owner, target, rootIndex, pageSlot, supervisorIndex, encodedBytes,
		)
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnResourceV1
	}
	runtimeState.spawnCounter++
	binary.BigEndian.PutUint64(supervisor.SpawnID[0:8], runtimeState.config.SourceNodeEpoch)
	binary.BigEndian.PutUint64(supervisor.SpawnID[8:16], runtimeState.spawnCounter)
	quarantined := state.Bytes
	state.Bytes = nil
	encoded := append([]byte(nil), quarantined...)
	horizon, ok := checkedAddRemoteTimeV1(nowNS, RemoteLifecycleResolutionHorizonNSV1)
	if !ok {
		state.Bytes = quarantined
		runtimeState.rollbackInsertedSupervisorV1(
			owner, target, rootIndex, pageSlot, supervisorIndex, encodedBytes,
		)
		return RemoteResolutionHandleV1{}, ErrRemoteSpawnStateV1
	}
	*meta = remoteSpawnMetaV1{
		generation:     meta.generation,
		state:          RemoteSpawnSourceReservedV1,
		owner:          owner,
		target:         target,
		entryID:        entry.entryID,
		rootIndex:      rootIndex,
		rootPageSlot:   pageSlot,
		quarantined:    quarantined,
		encoded:        encoded,
		chargedBytes:   encodedBytes,
		resolutionLive: true,
		horizonNS:      horizon,
	}
	return RemoteResolutionHandleV1{
		ObjectHandle: handle,
		Kind:         RemoteResolutionSpawnV1,
	}, nil
}

func (runtimeState *RemoteSpawnRuntimeV1) MarkRemoteSpawnPrepareHandoffV1(
	handle RemoteResolutionHandleV1,
	nowNS uint64,
) error {
	meta, supervisor, err := runtimeState.spawnForResolutionV1(handle)
	if err != nil {
		return err
	}
	if meta.state != RemoteSpawnSourceReservedV1 {
		return ErrRemoteSpawnStateV1
	}
	deadline, ok := checkedAddRemoteTimeV1(nowNS, RemoteSpawnPreparedTimeoutNSV1)
	if !ok {
		return ErrRemoteSpawnStateV1
	}
	meta.state = RemoteSpawnSourcePrepareHandedOffV1
	meta.firstDataNS = nowNS
	supervisor.PreparedDeadlineNS = deadline
	supervisor.Control.Store(encodeRemoteSpawnControlV1(meta.state, meta.generation))
	return nil
}

type RemoteSpawnPreparedReceiptV1 struct {
	SpawnID             [16]byte
	EntryContractDigest [32]byte
	EncodedStateDigest  [32]byte
	LeaseToken          [32]byte
	ChildRef            runtimeabi.ActorRefV1
	ChildCreationEpoch  uint64
}

func (runtimeState *RemoteSpawnRuntimeV1) ApplyRemoteSpawnPreparedV1(
	handle RemoteResolutionHandleV1,
	receipt RemoteSpawnPreparedReceiptV1,
) error {
	meta, supervisor, err := runtimeState.spawnForResolutionV1(handle)
	if err != nil {
		return err
	}
	if meta.state != RemoteSpawnSourcePrepareHandedOffV1 || receipt.SpawnID != supervisor.SpawnID ||
		receipt.EntryContractDigest != supervisor.EntryContractDigest ||
		receipt.EncodedStateDigest != supervisor.EncodedStateDigest || zeroDigestV1(receipt.LeaseToken) ||
		receipt.ChildRef.RouteIndex != meta.target.RouteIndex || receipt.ChildRef.ActorSlot == 0 ||
		receipt.ChildRef.Generation == 0 || receipt.ChildCreationEpoch == 0 {
		return ErrRemoteSpawnIdentityV1
	}
	meta.state = RemoteSpawnSourcePreparedV1
	supervisor.LeaseToken = receipt.LeaseToken
	supervisor.ChildRef = receipt.ChildRef
	supervisor.ChildCreationEpoch = receipt.ChildCreationEpoch
	supervisor.Control.Store(encodeRemoteSpawnControlV1(meta.state, meta.generation))
	return nil
}

func (runtimeState *RemoteSpawnRuntimeV1) MarkRemoteSpawnClaimHandoffV1(
	handle RemoteResolutionHandleV1,
) error {
	meta, supervisor, err := runtimeState.spawnForResolutionV1(handle)
	if err != nil {
		return err
	}
	if meta.state != RemoteSpawnSourcePreparedV1 || zeroDigestV1(supervisor.LeaseToken) {
		return ErrRemoteSpawnStateV1
	}
	meta.state = RemoteSpawnSourceClaimHandedOffV1
	runtimeState.controls[handleIndexV1(handle.ObjectHandle)] = RemoteSpawnControlObligationV1{
		Kind:       RemoteSpawnControlClaimV1,
		Generation: meta.generation,
		SpawnID:    supervisor.SpawnID,
		LeaseToken: supervisor.LeaseToken,
		Sequence:   runtimeState.nextSequenceV1(),
	}
	meta.controlDurable = true
	supervisor.Control.Store(encodeRemoteSpawnControlV1(meta.state, meta.generation))
	return nil
}

func (runtimeState *RemoteSpawnRuntimeV1) ApplyRemoteSpawnAckV1(
	handle *RemoteResolutionHandleV1,
	publicationSequence uint64,
	nowNS uint64,
) (runtimeabi.ActorRefV1, error) {
	if handle == nil {
		return runtimeabi.ActorRefV1{}, ErrRemoteSpawnStaleV1
	}
	meta, supervisor, err := runtimeState.spawnForResolutionV1(*handle)
	if err != nil {
		return runtimeabi.ActorRefV1{}, err
	}
	if meta.state != RemoteSpawnSourceClaimHandedOffV1 || publicationSequence == 0 ||
		zeroDigestV1(supervisor.LeaseToken) {
		return runtimeabi.ActorRefV1{}, ErrRemoteSpawnStateV1
	}
	deadline, ok := checkedAddRemoteTimeV1(nowNS, RemoteLifecycleLeaseExpiryNSV1)
	if !ok {
		return runtimeabi.ActorRefV1{}, ErrRemoteSpawnStateV1
	}
	meta.state = RemoteSpawnSourceActiveV1
	meta.nextRenewNS, _ = checkedAddRemoteTimeV1(nowNS, RemoteLifecycleRenewPeriodNSV1)
	meta.resolutionLive = false
	runtimeState.releaseSourceBytesV1(meta.chargedBytes)
	meta.chargedBytes = 0
	zeroBytesV1(meta.quarantined)
	meta.quarantined = nil
	zeroBytesV1(meta.encoded)
	meta.encoded = nil
	runtimeState.releasePendingUsageV1(supervisor.SourceRef.ActorSlot, meta.target.RouteIndex)
	supervisor.LeaseDeadlineNS = deadline
	supervisor.LeaseSequence = publicationSequence
	supervisor.StateSequence = runtimeState.nextSequenceV1()
	supervisor.Control.Store(encodeRemoteSpawnControlV1(meta.state, meta.generation))
	runtimeState.controls[handleIndexV1(handle.ObjectHandle)] = RemoteSpawnControlObligationV1{}
	meta.controlDurable = false
	child := supervisor.ChildRef
	*handle = RemoteResolutionHandleV1{}
	return child, nil
}

type RemoteSpawnNonCommitProofV1 struct {
	SpawnID             [16]byte
	EntryContractDigest [32]byte
	EncodedStateDigest  [32]byte
	LeaseToken          [32]byte
	RetainedUntilNS     uint64
}

func (runtimeState *RemoteSpawnRuntimeV1) ApplyRemoteSpawnNotCommittedV1(
	handle *RemoteResolutionHandleV1,
	proof RemoteSpawnNonCommitProofV1,
	nowNS uint64,
) (RemoteStateOwnerV1, error) {
	if handle == nil {
		return RemoteStateOwnerV1{}, ErrRemoteSpawnStaleV1
	}
	meta, supervisor, err := runtimeState.spawnForResolutionV1(*handle)
	if err != nil {
		return RemoteStateOwnerV1{}, err
	}
	if meta.state == RemoteSpawnSourceActiveV1 || meta.state == RemoteSpawnSourceTombstoneV1 {
		return RemoteStateOwnerV1{}, ErrRemoteSpawnCommittedV1
	}
	if meta.state < RemoteSpawnSourcePrepareHandedOffV1 || proof.SpawnID != supervisor.SpawnID ||
		proof.EntryContractDigest != supervisor.EntryContractDigest ||
		proof.EncodedStateDigest != supervisor.EncodedStateDigest ||
		proof.RetainedUntilNS < meta.horizonNS || nowNS > proof.RetainedUntilNS ||
		(meta.state >= RemoteSpawnSourcePreparedV1 && proof.LeaseToken != supervisor.LeaseToken) {
		return RemoteStateOwnerV1{}, ErrRemoteSpawnIdentityV1
	}
	returned := RemoteStateOwnerV1{Bytes: meta.quarantined}
	meta.quarantined = nil
	zeroBytesV1(meta.encoded)
	meta.encoded = nil
	runtimeState.detachRemoteSupervisorV1(handleIndexV1(handle.ObjectHandle), true)
	*handle = RemoteResolutionHandleV1{}
	return returned, nil
}

type RemoteSpawnResolveStatusV1 uint8

const (
	RemoteSpawnResolvePendingV1 RemoteSpawnResolveStatusV1 = iota + 1
	RemoteSpawnResolveRevokedIndeterminateV1
)

func (runtimeState *RemoteSpawnRuntimeV1) ResolveRemoteSpawnV1(
	handle *RemoteResolutionHandleV1,
	nowNS uint64,
) (RemoteSpawnResolveStatusV1, RemoteResolutionHandleV1, error) {
	if handle == nil {
		return 0, RemoteResolutionHandleV1{}, ErrRemoteSpawnStaleV1
	}
	meta, _, err := runtimeState.spawnForResolutionV1(*handle)
	if err != nil {
		return 0, RemoteResolutionHandleV1{}, err
	}
	old := *handle
	*handle = RemoteResolutionHandleV1{}
	if nowNS < meta.horizonNS {
		runtimeState.queueSpawnControlV1(handleIndexV1(old.ObjectHandle), RemoteSpawnControlQueryV1)
		return RemoteSpawnResolvePendingV1, old, nil
	}
	runtimeState.queueSpawnControlV1(handleIndexV1(old.ObjectHandle), RemoteSpawnControlRevokeV1)
	zeroBytesV1(meta.quarantined)
	meta.quarantined = nil
	zeroBytesV1(meta.encoded)
	meta.encoded = nil
	runtimeState.detachRemoteSupervisorV1(handleIndexV1(old.ObjectHandle), false)
	return RemoteSpawnResolveRevokedIndeterminateV1, RemoteResolutionHandleV1{}, nil
}

func (runtimeState *RemoteSpawnRuntimeV1) DropRemoteResolutionV1(
	handle *RemoteResolutionHandleV1,
) error {
	if handle == nil || handle.Kind != RemoteResolutionSpawnV1 || handle.ReservedZero != 0 {
		return ErrRemoteSpawnStaleV1
	}
	meta, _, err := runtimeState.spawnForResolutionV1(*handle)
	if err != nil {
		return err
	}
	index := handleIndexV1(handle.ObjectHandle)
	runtimeState.queueSpawnControlV1(index, RemoteSpawnControlRevokeV1)
	zeroBytesV1(meta.quarantined)
	meta.quarantined = nil
	zeroBytesV1(meta.encoded)
	meta.encoded = nil
	runtimeState.detachRemoteSupervisorV1(index, false)
	*handle = RemoteResolutionHandleV1{}
	return nil
}

func (runtimeState *RemoteSpawnRuntimeV1) RenewRemoteLeasesV1(nowNS uint64) (RenewalPlanV1, error) {
	if runtimeState == nil {
		return RenewalPlanV1{}, ErrRemoteSpawnConfigV1
	}
	rowsByPeer := make([]uint32, len(runtimeState.usage.peer))
	for index := range runtimeState.meta {
		meta := &runtimeState.meta[index]
		if meta.state != RemoteSpawnSourceActiveV1 || nowNS < meta.nextRenewNS {
			continue
		}
		rowsByPeer[meta.target.RouteIndex]++
	}
	compact := make([]uint32, 0, RemoteLifecycleRenewNodeLimitV1)
	for _, count := range rowsByPeer {
		if count != 0 {
			compact = append(compact, count)
		}
	}
	plan, err := PlanRemoteLifecycleRenewalsV1(compact)
	if err != nil {
		return RenewalPlanV1{}, err
	}
	for index := range runtimeState.meta {
		meta := &runtimeState.meta[index]
		if meta.state == RemoteSpawnSourceActiveV1 && nowNS >= meta.nextRenewNS {
			runtimeState.queueSpawnControlV1(uint32(index), RemoteSpawnControlRenewV1)
			meta.nextRenewNS, _ = checkedAddRemoteTimeV1(nowNS, RemoteLifecycleRenewPeriodNSV1)
		}
	}
	return plan, nil
}

type RenewalPlanV1 struct {
	FrameRows  [RemoteLifecycleRenewFrameLimitV1]uint16
	FrameCount uint32
	RowCount   uint32
	NodeCount  uint32
}

func PlanRemoteLifecycleRenewalsV1(rowsByNode []uint32) (RenewalPlanV1, error) {
	if len(rowsByNode) > int(RemoteLifecycleRenewNodeLimitV1) {
		return RenewalPlanV1{}, ErrRemoteSpawnResourceV1
	}
	var plan RenewalPlanV1
	plan.NodeCount = uint32(len(rowsByNode))
	for _, rows := range rowsByNode {
		if rows == 0 {
			return RenewalPlanV1{}, ErrRemoteSpawnConfigV1
		}
		if plan.RowCount > RemoteLifecycleRenewRowLimitV1-rows {
			return RenewalPlanV1{}, ErrRemoteSpawnResourceV1
		}
		plan.RowCount += rows
		for rows != 0 {
			if plan.FrameCount == RemoteLifecycleRenewFrameLimitV1 {
				return RenewalPlanV1{}, ErrRemoteSpawnResourceV1
			}
			chunk := rows
			if chunk > RemoteLifecycleRenewRowsPerFrameV1 {
				chunk = RemoteLifecycleRenewRowsPerFrameV1
			}
			plan.FrameRows[plan.FrameCount] = uint16(chunk)
			plan.FrameCount++
			rows -= chunk
		}
	}
	return plan, nil
}

func (runtimeState *RemoteSpawnRuntimeV1) CloseRemoteLeaseRootV1(owner *RelationActorV1) error {
	if runtimeState == nil || owner == nil {
		return ErrRemoteSpawnConfigV1
	}
	handle := owner.Root.RemoteLeaseRoot.Load()
	rootIndex, generation, ok := decodeRemoteObjectHandleV1(handle)
	if !ok || rootIndex >= uint32(len(runtimeState.roots)) {
		return ErrRemoteSpawnStateV1
	}
	root := &runtimeState.roots[rootIndex]
	if root.OwnerRef != owner.Ref || root.OwnerCreationEpoch != owner.Root.CreationEpoch ||
		uint32(root.Control.Load()>>32) != generation {
		return ErrRemoteSpawnStaleV1
	}
	root.Control.Store(uint64(generation)<<32 | 2)
	page := &runtimeState.pages[rootIndex]
	for slot := range page.Handles {
		supervisorHandle := page.Handles[slot].Load()
		if supervisorHandle == 0 {
			continue
		}
		index, supervisorGeneration, valid := decodeRemoteObjectHandleV1(supervisorHandle)
		if !valid || index >= uint32(len(runtimeState.meta)) ||
			runtimeState.meta[index].generation != supervisorGeneration ||
			runtimeState.meta[index].owner != owner {
			return ErrRemoteSpawnStateV1
		}
		runtimeState.queueSpawnControlV1(index, RemoteSpawnControlRevokeV1)
		meta := &runtimeState.meta[index]
		zeroBytesV1(meta.quarantined)
		meta.quarantined = nil
		zeroBytesV1(meta.encoded)
		meta.encoded = nil
		runtimeState.detachRemoteSupervisorV1(index, false)
	}
	if root.LeaseCount.Load() != 0 {
		return ErrRemoteSpawnStateV1
	}
	owner.Root.RemoteLeaseRoot.Store(0)
	*root = RemoteLeaseRootV1{}
	return nil
}

func (runtimeState *RemoteSpawnRuntimeV1) canReserveSourceV1(
	ownerSlot uint32,
	routeIndex uint32,
	bytes uint64,
) bool {
	usage := &runtimeState.usage
	config := runtimeState.config
	return bytes <= config.QuarantineBytes && bytes <= config.EncodedBytes &&
		ownerSlot < uint32(len(usage.owner)) && routeIndex < uint32(len(usage.peer)) &&
		usage.global < config.GlobalSupervisors && usage.owner[ownerSlot] < config.PerOwnerSupervisors &&
		usage.peer[routeIndex] < config.PerPeerSupervisors && usage.pending < config.PendingGlobal &&
		usage.ownerPending[ownerSlot] < config.PendingPerOwner &&
		usage.peerPending[routeIndex] < config.PendingPerPeer &&
		usage.quarantineBytes <= config.QuarantineBytes-bytes &&
		usage.encodedBytes <= config.EncodedBytes-bytes
}

func (runtimeState *RemoteSpawnRuntimeV1) reserveSourceUsageV1(owner, peer uint32, bytes uint64) {
	runtimeState.usage.global++
	runtimeState.usage.owner[owner]++
	runtimeState.usage.peer[peer]++
	runtimeState.usage.pending++
	runtimeState.usage.ownerPending[owner]++
	runtimeState.usage.peerPending[peer]++
	runtimeState.usage.quarantineBytes += bytes
	runtimeState.usage.encodedBytes += bytes
}

func (runtimeState *RemoteSpawnRuntimeV1) rollbackSourceUsageV1(owner, peer uint32, bytes uint64) {
	runtimeState.usage.global--
	runtimeState.usage.owner[owner]--
	runtimeState.usage.peer[peer]--
	runtimeState.usage.pending--
	runtimeState.usage.ownerPending[owner]--
	runtimeState.usage.peerPending[peer]--
	runtimeState.usage.quarantineBytes -= bytes
	runtimeState.usage.encodedBytes -= bytes
}

func (runtimeState *RemoteSpawnRuntimeV1) releasePendingUsageV1(owner, peer uint32) {
	if runtimeState.usage.pending != 0 {
		runtimeState.usage.pending--
		runtimeState.usage.ownerPending[owner]--
		runtimeState.usage.peerPending[peer]--
	}
}

func (runtimeState *RemoteSpawnRuntimeV1) releaseSourceBytesV1(bytes uint64) {
	if runtimeState.usage.quarantineBytes >= bytes {
		runtimeState.usage.quarantineBytes -= bytes
	}
	if runtimeState.usage.encodedBytes >= bytes {
		runtimeState.usage.encodedBytes -= bytes
	}
}

func (runtimeState *RemoteSpawnRuntimeV1) freeSupervisorV1() (uint32, bool) {
	for index := range runtimeState.meta {
		if runtimeState.meta[index].state == RemoteSpawnSourceFreeV1 {
			return uint32(index), true
		}
	}
	return 0, false
}

func (runtimeState *RemoteSpawnRuntimeV1) rootForOwnerV1(
	owner *RelationActorV1,
) (uint32, bool, error) {
	existing := owner.Root.RemoteLeaseRoot.Load()
	if existing != 0 {
		index, generation, ok := decodeRemoteObjectHandleV1(existing)
		if !ok || index >= uint32(len(runtimeState.roots)) {
			return 0, false, ErrRemoteSpawnStateV1
		}
		root := &runtimeState.roots[index]
		if root.OwnerRef != owner.Ref || root.OwnerCreationEpoch != owner.Root.CreationEpoch ||
			root.Control.Load() != uint64(generation)<<32|1 {
			return 0, false, ErrRemoteSpawnStaleV1
		}
		return index, false, nil
	}
	for index := range runtimeState.roots {
		root := &runtimeState.roots[index]
		if root.Control.Load() != 0 {
			continue
		}
		generation := runtimeState.rootGenerations[index]
		if generation == 0 {
			continue
		}
		*root = RemoteLeaseRootV1{}
		root.OwnerRef = owner.Ref
		root.OwnerCreationEpoch = owner.Root.CreationEpoch
		root.HandlesPagePtr = uint64(index + 1)
		root.WaitEpoch.Store(1)
		root.AdmissionSequence = runtimeState.nextSequenceV1()
		root.Control.Store(uint64(generation)<<32 | 1)
		handle := encodeRemoteObjectHandleV1(uint32(index), generation)
		if !owner.Root.RemoteLeaseRoot.CompareAndSwap(0, handle) {
			*root = RemoteLeaseRootV1{}
			return 0, false, ErrRemoteSpawnStateV1
		}
		return uint32(index), true, nil
	}
	return 0, false, ErrRemoteSpawnResourceV1
}

func (runtimeState *RemoteSpawnRuntimeV1) rollbackNewRootV1(owner *RelationActorV1, index uint32) {
	owner.Root.RemoteLeaseRoot.Store(0)
	runtimeState.roots[index] = RemoteLeaseRootV1{}
	runtimeState.advanceRootGenerationV1(index)
}

func (runtimeState *RemoteSpawnRuntimeV1) advanceRootGenerationV1(index uint32) {
	if runtimeState.rootGenerations[index] == ^uint32(0) {
		runtimeState.rootGenerations[index] = 0
		runtimeState.admissionClosed = true
		return
	}
	runtimeState.rootGenerations[index]++
}

func (runtimeState *RemoteSpawnRuntimeV1) rollbackInsertedSupervisorV1(
	owner *RelationActorV1,
	target runtimeabi.NodeIdentityV1,
	rootIndex uint32,
	pageSlot uint32,
	supervisorIndex uint32,
	bytes uint64,
) {
	runtimeState.pages[rootIndex].Handles[pageSlot].Store(0)
	runtimeState.roots[rootIndex].LeaseCount.Add(^uint32(0))
	runtimeState.rollbackSourceUsageV1(owner.Ref.ActorSlot, target.RouteIndex, bytes)
	runtimeState.supervisors[supervisorIndex] = RemoteLeaseSupervisorV1{}
	if runtimeState.roots[rootIndex].LeaseCount.Load() == 0 {
		runtimeState.rollbackNewRootV1(owner, rootIndex)
	}
}

func (runtimeState *RemoteSpawnRuntimeV1) detachRemoteSupervisorV1(index uint32, returned bool) {
	meta := &runtimeState.meta[index]
	supervisor := &runtimeState.supervisors[index]
	if meta.state <= RemoteSpawnSourceClaimHandedOffV1 {
		runtimeState.releasePendingUsageV1(supervisor.SourceRef.ActorSlot, meta.target.RouteIndex)
	}
	if runtimeState.usage.global != 0 {
		runtimeState.usage.global--
		runtimeState.usage.owner[supervisor.SourceRef.ActorSlot]--
		runtimeState.usage.peer[meta.target.RouteIndex]--
	}
	runtimeState.releaseSourceBytesV1(meta.chargedBytes)
	root := &runtimeState.roots[meta.rootIndex]
	runtimeState.pages[meta.rootIndex].Handles[meta.rootPageSlot].Store(0)
	root.LeaseCount.Add(^uint32(0))
	if root.LeaseCount.Load() == 0 && meta.owner != nil {
		meta.owner.Root.RemoteLeaseRoot.Store(0)
		runtimeState.roots[meta.rootIndex] = RemoteLeaseRootV1{}
		runtimeState.advanceRootGenerationV1(meta.rootIndex)
	}
	if !returned && runtimeState.controls[index].Kind != RemoteSpawnControlNoneV1 {
		meta.state = RemoteSpawnSourceTombstoneV1
		meta.owner = nil
		meta.quarantined = nil
		meta.encoded = nil
		meta.chargedBytes = 0
		meta.resolutionLive = false
		supervisor.Control.Store(encodeRemoteSpawnControlV1(meta.state, meta.generation))
	} else {
		runtimeState.recycleRemoteSupervisorV1(index)
		runtimeState.controls[index] = RemoteSpawnControlObligationV1{}
	}
}

func (runtimeState *RemoteSpawnRuntimeV1) AcknowledgeRemoteSpawnControlV1(
	obligation RemoteSpawnControlObligationV1,
) error {
	if runtimeState == nil || obligation.Kind == RemoteSpawnControlNoneV1 {
		return ErrRemoteSpawnIdentityV1
	}
	for index := range runtimeState.controls {
		if runtimeState.controls[index] != obligation {
			continue
		}
		if runtimeState.meta[index].state != RemoteSpawnSourceTombstoneV1 ||
			runtimeState.meta[index].generation != obligation.Generation {
			return ErrRemoteSpawnStaleV1
		}
		runtimeState.controls[index] = RemoteSpawnControlObligationV1{}
		runtimeState.recycleRemoteSupervisorV1(uint32(index))
		return nil
	}
	return ErrRemoteSpawnStaleV1
}

func (runtimeState *RemoteSpawnRuntimeV1) recycleRemoteSupervisorV1(index uint32) {
	generation := runtimeState.meta[index].generation
	if generation != ^uint32(0) {
		generation++
	} else {
		runtimeState.admissionClosed = true
	}
	runtimeState.supervisors[index] = RemoteLeaseSupervisorV1{}
	runtimeState.meta[index] = remoteSpawnMetaV1{generation: generation}
}

func (runtimeState *RemoteSpawnRuntimeV1) spawnForResolutionV1(
	handle RemoteResolutionHandleV1,
) (*remoteSpawnMetaV1, *RemoteLeaseSupervisorV1, error) {
	if runtimeState == nil || handle.Kind != RemoteResolutionSpawnV1 ||
		handle.ReservedZero != 0 {
		return nil, nil, ErrRemoteSpawnStaleV1
	}
	index, generation, ok := decodeRemoteObjectHandleV1(handle.ObjectHandle)
	if !ok || index >= uint32(len(runtimeState.meta)) {
		return nil, nil, ErrRemoteSpawnStaleV1
	}
	meta := &runtimeState.meta[index]
	if meta.generation != generation || meta.state == RemoteSpawnSourceFreeV1 ||
		!meta.resolutionLive {
		return nil, nil, ErrRemoteSpawnStaleV1
	}
	return meta, &runtimeState.supervisors[index], nil
}

func (runtimeState *RemoteSpawnRuntimeV1) queueSpawnControlV1(
	index uint32,
	kind RemoteSpawnControlKindV1,
) {
	meta := &runtimeState.meta[index]
	supervisor := &runtimeState.supervisors[index]
	runtimeState.controls[index] = RemoteSpawnControlObligationV1{
		Kind:       kind,
		Generation: meta.generation,
		SpawnID:    supervisor.SpawnID,
		LeaseToken: supervisor.LeaseToken,
		Sequence:   runtimeState.nextSequenceV1(),
	}
	meta.controlDurable = true
}

func (runtimeState *RemoteSpawnRuntimeV1) nextSequenceV1() uint64 {
	if runtimeState.sequence == ^uint64(0) {
		runtimeState.admissionClosed = true
		return 0
	}
	runtimeState.sequence++
	return runtimeState.sequence
}

func freeLeasePageSlotV1(page *RemoteLeaseHandlePageV1) (uint32, bool) {
	for index := range page.Handles {
		if page.Handles[index].Load() == 0 {
			return uint32(index), true
		}
	}
	return 0, false
}

func encodeRemoteObjectHandleV1(index, generation uint32) uint64 {
	return uint64(generation)<<32 | uint64(index+1)
}

func decodeRemoteObjectHandleV1(handle uint64) (uint32, uint32, bool) {
	low := uint32(handle)
	generation := uint32(handle >> 32)
	if low == 0 || generation == 0 {
		return 0, 0, false
	}
	return low - 1, generation, true
}

func handleIndexV1(handle uint64) uint32 {
	index, _, _ := decodeRemoteObjectHandleV1(handle)
	return index
}

func encodeRemoteSpawnControlV1(state RemoteSpawnSourceStateV1, generation uint32) uint64 {
	return uint64(generation)<<32 | uint64(state)
}

func checkedAddRemoteTimeV1(left, right uint64) (uint64, bool) {
	if left > ^uint64(0)-right {
		return 0, false
	}
	return left + right, true
}

func zeroDigestV1(value [32]byte) bool {
	return value == [32]byte{}
}

func zeroBytesV1(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

var (
	_ [8 - int(unsafe.Sizeof(RemoteActorEntryV1{}))]byte
	_ [int(unsafe.Sizeof(RemoteActorEntryV1{})) - 8]byte
	_ [16 - int(unsafe.Sizeof(RemoteResolutionHandleV1{}))]byte
	_ [int(unsafe.Sizeof(RemoteResolutionHandleV1{})) - 16]byte
	_ [128 - int(unsafe.Sizeof(RemoteLeaseRootV1{}))]byte
	_ [int(unsafe.Sizeof(RemoteLeaseRootV1{})) - 128]byte
	_ [256 - int(unsafe.Sizeof(RemoteLeaseHandlePageV1{}))]byte
	_ [int(unsafe.Sizeof(RemoteLeaseHandlePageV1{})) - 256]byte
	_ [256 - int(unsafe.Sizeof(RemoteLeaseSupervisorV1{}))]byte
	_ [int(unsafe.Sizeof(RemoteLeaseSupervisorV1{})) - 256]byte
)

func (authority RemoteAuthorityV1) String() string {
	return fmt.Sprintf(
		"%s/%s/%s/%s/%s",
		authority.SourceAPISHA256,
		authority.ActorPhysicalSHA256,
		authority.RelationsPhysicalSHA256,
		authority.WirePhysicalSHA256,
		authority.DistributionPhysicalSHA256,
	)
}
