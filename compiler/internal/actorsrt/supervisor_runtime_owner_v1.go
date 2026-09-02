package actorsrt

import (
	"encoding/binary"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SupervisorRuntimeOwnerHandleV1  uint64 = 5
	SupervisorRuntimeOwnerOrdinalV1 uint32 = 4
)

var SupervisorRuntimeOwnerContractDigestV1 = mustActorRuntimeDigestV1(
	runtimeabi.SupervisorFactoryRuntimeOwnerSHA256V1,
)

type SupervisorRuntimeOwnerConfigV1 struct {
	ObjectContractUnion tobj.ObjectRequirementProfileV1
	RuntimeOwnerMapping []byte
	MappingGeneration   uint64
}

type SupervisorRuntimeOwnerSnapshotV1 struct {
	State                   runtimeabi.RuntimeDomainOwnerStateV1
	Ordinal                 uint32
	Generation              uint64
	DomainHandle            uint64
	AllocatorAuthority      uint64
	SubsystemContractDigest [32]byte
	OwnerHandle             uint64
	BudgetBytes             uint64
	PairActive              bool
}

// SupervisorRuntimeOwnerV1 owns Runtime handle five and its Memory pair.
// Supervisor and child state domains remain direct children of the process
// pair; the Runtime pair owns only the fixed supervisor-factory subsystem.
type SupervisorRuntimeOwnerV1 struct {
	mu sync.Mutex

	runtimeOwnerMapping []byte
	mappingGeneration   uint64
	allocator           *runtimeabi.MemoryAllocatorV2
	processRoot         runtimeabi.MemoryDomainBindingV1
	runtimeArena        *runtimeabi.MemoryTypedOwnerArenaV2
	runtimeIdentity     runtimeabi.MemoryDomainOwnerIdentityV1
	runtimePair         runtimeabi.MemoryDomainBindingV1
}

func OpenSupervisorRuntimeOwnerV1(
	config SupervisorRuntimeOwnerConfigV1,
) (*SupervisorRuntimeOwnerV1, error) {
	if err := validateSupervisorRuntimeObjectUnionV1(config.ObjectContractUnion); err != nil {
		return nil, err
	}
	if len(config.RuntimeOwnerMapping) != runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 ||
		config.MappingGeneration != 1 || len(config.RuntimeOwnerMapping) == 0 ||
		uintptr(unsafe.Pointer(&config.RuntimeOwnerMapping[0]))%
			runtimeabi.RuntimeDomainOwnerSlotBytesV1 != 0 {
		return nil, fmt.Errorf("Supervisor Runtime owner mapping identity is invalid")
	}
	for ordinal := uint32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		start := int(ordinal) * runtimeabi.RuntimeDomainOwnerSlotBytesV1
		if err := runtimeabi.ValidateRuntimeDomainOwnerFreeRowV1(
			config.RuntimeOwnerMapping[start:start+runtimeabi.RuntimeDomainOwnerSlotBytesV1],
			ordinal,
		); err != nil {
			return nil, err
		}
	}
	offset := int(SupervisorRuntimeOwnerOrdinalV1) * runtimeabi.RuntimeDomainOwnerSlotBytesV1
	row := config.RuntimeOwnerMapping[offset : offset+runtimeabi.RuntimeDomainOwnerSlotBytesV1]
	state := (*atomic.Uint32)(unsafe.Pointer(&row[0]))
	if !state.CompareAndSwap(
		uint32(runtimeabi.RuntimeDomainOwnerFreeV1),
		uint32(runtimeabi.RuntimeDomainOwnerInitializingV1),
	) {
		return nil, fmt.Errorf("Supervisor Runtime owner FREE-to-INITIALIZING CAS lost")
	}
	owner := &SupervisorRuntimeOwnerV1{
		runtimeOwnerMapping: config.RuntimeOwnerMapping,
		mappingGeneration:   config.MappingGeneration,
	}
	if err := owner.bootstrapAfterSupervisorRuntimeClaimV1(row, state); err != nil {
		owner.retireFailedSupervisorRuntimeOwnerV1(row, state)
		return nil, err
	}
	return owner, nil
}

func (owner *SupervisorRuntimeOwnerV1) bootstrapAfterSupervisorRuntimeClaimV1(
	row []byte,
	state *atomic.Uint32,
) error {
	owner.allocator = runtimeabi.NewMemoryAllocatorV2()
	processRoot, status := owner.allocator.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("initialize Supervisor Memory v2", status)
	}
	owner.processRoot = processRoot
	runtimeArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		owner.mappingGeneration,
	)
	if err != nil {
		return fmt.Errorf("create Supervisor Runtime typed-owner arena: %w", err)
	}
	if status = owner.allocator.BindTypedOwnerArenaV2(runtimeArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("bind Supervisor Runtime typed-owner arena", status)
	}
	owner.runtimeArena = runtimeArena
	owner.runtimeIdentity = runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerRuntimeV2,
		Handle:     SupervisorRuntimeOwnerHandleV1,
		Generation: owner.mappingGeneration,
	}
	contractDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(SupervisorRuntimeOwnerHandleV1)
	if !ok || contractDigest != SupervisorRuntimeOwnerContractDigestV1 {
		return fmt.Errorf("Supervisor Runtime contract digest is unavailable")
	}
	if status = runtimeArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: owner.runtimeIdentity,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
		ContractDigest: contractDigest,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("begin Runtime owner handle 5", status)
	}
	pair, status := owner.allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: owner.processRoot,
		Kind:   runtimeabi.MemoryDomainExternalV2,
		Owner:  owner.runtimeIdentity,
		Budget: runtimeabi.MemoryRuntimeSupervisorFactoryBudgetBytesV2,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK || pair == (runtimeabi.MemoryDomainBindingV1{}) {
		return actorRuntimeMemoryStatusV1("open Runtime owner handle 5", status)
	}
	if status = runtimeArena.ActivateOwnerV2(owner.runtimeIdentity, pair); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return actorRuntimeMemoryStatusV1("activate Runtime owner handle 5", status)
	}
	owner.runtimePair = pair
	binary.LittleEndian.PutUint64(row[8:16], owner.mappingGeneration)
	binary.LittleEndian.PutUint64(row[16:24], pair.DomainHandle)
	binary.LittleEndian.PutUint64(row[24:32], pair.AllocatorAuthority)
	copy(row[32:64], contractDigest[:])
	state.Store(uint32(runtimeabi.RuntimeDomainOwnerActiveV1))
	return nil
}

func (owner *SupervisorRuntimeOwnerV1) retireFailedSupervisorRuntimeOwnerV1(
	row []byte,
	state *atomic.Uint32,
) {
	if len(row) != runtimeabi.RuntimeDomainOwnerSlotBytesV1 || state == nil {
		return
	}
	current := runtimeabi.RuntimeDomainOwnerStateV1(state.Load())
	if current == runtimeabi.RuntimeDomainOwnerActiveV1 && owner.runtimeArena != nil &&
		owner.runtimePair != (runtimeabi.MemoryDomainBindingV1{}) {
		_ = owner.runtimeArena.BeginOwnerCloseV2(owner.runtimeIdentity)
		_, _ = owner.allocator.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
			Binding: owner.runtimePair, Owner: owner.runtimeIdentity,
		})
		_ = owner.runtimeArena.FinishOwnerCloseV2(owner.runtimeIdentity)
	}
	for index := 8; index < len(row); index++ {
		row[index] = 0
	}
	state.Store(uint32(runtimeabi.RuntimeDomainOwnerRetiredV1))
}

func validateSupervisorRuntimeObjectUnionV1(profile tobj.ObjectRequirementProfileV1) error {
	if err := tobj.ValidateObjectRequirementProfileV1(profile); err != nil {
		return fmt.Errorf("Supervisor Runtime final object-contract union: %w", err)
	}
	if profile.Target != "linux-x64" ||
		!profile.HasRequirement(tobj.ObjectRequirementRuntimeHandle5V1) {
		return fmt.Errorf("Supervisor Runtime final union lacks Runtime handle 5")
	}
	wantSchema := mustActorRuntimeDigestV1(tobj.ObjectContractRegistrySchemaDigestV1)
	foundSchema := false
	foundSupervisor := false
	for _, row := range profile.Rows {
		switch row.Kind {
		case tobj.ObjectContractRegistrySchemaV1:
			foundSchema = row.Digest == wantSchema
		case tobj.ObjectContractSupervisorFactoryV1:
			foundSupervisor = row.Digest == SupervisorRuntimeOwnerContractDigestV1
		}
	}
	if !foundSchema || !foundSupervisor {
		return fmt.Errorf("Supervisor Runtime final union schema or kind-25 digest mismatch")
	}
	return nil
}

func (owner *SupervisorRuntimeOwnerV1) SnapshotV1() SupervisorRuntimeOwnerSnapshotV1 {
	if owner == nil || len(owner.runtimeOwnerMapping) == 0 {
		return SupervisorRuntimeOwnerSnapshotV1{}
	}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	offset := int(SupervisorRuntimeOwnerOrdinalV1) * runtimeabi.RuntimeDomainOwnerSlotBytesV1
	row := owner.runtimeOwnerMapping[offset : offset+runtimeabi.RuntimeDomainOwnerSlotBytesV1]
	var digest [32]byte
	copy(digest[:], row[32:64])
	snapshot, ok := owner.allocator.DomainSnapshotV2(owner.runtimePair)
	return SupervisorRuntimeOwnerSnapshotV1{
		State: runtimeabi.RuntimeDomainOwnerStateV1(
			(*atomic.Uint32)(unsafe.Pointer(&row[0])).Load(),
		),
		Ordinal:                 binary.LittleEndian.Uint32(row[4:8]),
		Generation:              binary.LittleEndian.Uint64(row[8:16]),
		DomainHandle:            binary.LittleEndian.Uint64(row[16:24]),
		AllocatorAuthority:      binary.LittleEndian.Uint64(row[24:32]),
		SubsystemContractDigest: digest,
		OwnerHandle:             owner.runtimeIdentity.Handle,
		BudgetBytes:             snapshot.BudgetBytes,
		PairActive: ok && snapshot.State == runtimeabi.MemoryDomainOpenStateV2 &&
			snapshot.Kind == runtimeabi.MemoryDomainExternalV2 &&
			snapshot.Owner == owner.runtimeIdentity && snapshot.Parent == owner.processRoot,
	}
}
