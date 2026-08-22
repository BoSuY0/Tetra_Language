package surfaceplan

import (
	"fmt"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SurfaceExecDomainMapBytesV1      = 128
	SurfaceExecDomainMapAlignV1      = 64
	SurfaceExecDomainMapCountV1      = 14
	SurfaceExecDomainMapArenaBytesV1 = SurfaceExecDomainMapBytesV1 * SurfaceExecDomainMapCountV1

	SurfaceExecDomainKindV1           uint32 = uint32(runtimeabi.ExecDomainKindSurfaceV1)
	SurfaceExecDomainFlagsV1          uint32 = 7
	SurfaceExecDomainMaxInflightV1    uint32 = 1
	SurfaceExecDomainResourceBudgetV1 uint64 = SurfaceScratchMaximumV1
)

type SurfaceExecDomainMapStateV1 uint32

const (
	SurfaceExecDomainMapEmptyV1 SurfaceExecDomainMapStateV1 = iota
	SurfaceExecDomainMapOpeningV1
	SurfaceExecDomainMapActiveV1
	SurfaceExecDomainMapClosingV1
	SurfaceExecDomainMapClosedV1
	SurfaceExecDomainMapRetiredV1
)

type SurfaceExecDomainMapV1 struct {
	State                        uint32
	ReservedZero0                uint32
	ExecDomainHandle             uint64
	SurfaceRuntimeRootGeneration uint64
	SurfaceOwnerHandle           uint64
	SurfaceOwnerGeneration       uint64
	PrivacyDescriptorDigest      [32]byte
	ReservedZero1                [56]byte
}

type SurfaceExecDomainMapArenaV1 struct {
	mu       sync.Mutex
	rows     [SurfaceExecDomainMapCountV1]SurfaceExecDomainMapV1
	shutdown bool
}

func NewSurfaceExecDomainMapArenaV1() *SurfaceExecDomainMapArenaV1 {
	return &SurfaceExecDomainMapArenaV1{}
}

type SurfaceKernelDomainStateV1 uint32

const (
	SurfaceKernelDomainOpenV1 SurfaceKernelDomainStateV1 = iota + 1
	SurfaceKernelDomainClosingV1
	SurfaceKernelDomainClosedV1
)

type SurfaceKernelDomainSnapshotV1 struct {
	State       SurfaceKernelDomainStateV1
	Ordinal     uint32
	Handle      uint64
	Config      runtimeabi.ExecDomainConfigV1
	LiveTickets uint32
}

type SurfaceKernelDomainV1 struct {
	mu sync.Mutex

	pLive              uint32
	topologyGeneration uint64
	domains            [SurfaceExecDomainMapCountV1]SurfaceKernelDomainSnapshotV1
	persistentWorkers  [SurfaceExecDomainMapCountV1]*SurfacePersistentWorkersV1
	openCount          uint32
	closeOrdinals      []uint32
}

func NewSurfaceKernelDomainV1(
	pLive uint32,
	topologyGeneration uint64,
) (*SurfaceKernelDomainV1, error) {
	if pLive == 0 || pLive > SurfaceMaximumWorkersV1 || topologyGeneration == 0 {
		return nil, fmt.Errorf("SURFACEMAP1001 invalid Kernel topology identity")
	}
	return &SurfaceKernelDomainV1{pLive: pLive, topologyGeneration: topologyGeneration}, nil
}

func SurfaceExecDomainConfigV1(
	rootGeneration uint64,
	pLive uint32,
) (runtimeabi.ExecDomainConfigV1, error) {
	if rootGeneration == 0 || pLive == 0 || pLive > SurfaceMaximumWorkersV1 {
		return runtimeabi.ExecDomainConfigV1{}, fmt.Errorf(
			"SURFACEMAP1002 invalid Surface ExecDomain authority",
		)
	}
	laneLimit := pLive
	if laneLimit > SurfaceMaximumLanesV1 {
		laneLimit = SurfaceMaximumLanesV1
	}
	return runtimeabi.ExecDomainConfigV1{
		ABIVersion:      runtimeabi.ExecutionKernelABIVersionV1,
		StructBytes:     runtimeabi.ExecDomainConfigBytesV1,
		Kind:            SurfaceExecDomainKindV1,
		Flags:           SurfaceExecDomainFlagsV1,
		MaxInflight:     SurfaceExecDomainMaxInflightV1,
		LaneLimit:       laneLimit,
		ResourceBudget:  SurfaceExecDomainResourceBudgetV1,
		OwnerGeneration: rootGeneration,
		ContractDigest:  DescriptorContractDigestV1,
	}, nil
}

func validateSurfaceExecDomainConfigV1(
	config runtimeabi.ExecDomainConfigV1,
	rootGeneration uint64,
	pLive uint32,
) error {
	want, err := SurfaceExecDomainConfigV1(rootGeneration, pLive)
	if err != nil {
		return err
	}
	if config != want {
		return fmt.Errorf("SURFACEMAP1003 Surface ExecDomain config substitution")
	}
	return nil
}

func (kernel *SurfaceKernelDomainV1) openDomainV1(
	ordinal uint32,
	config runtimeabi.ExecDomainConfigV1,
) (uint64, error) {
	if kernel == nil {
		return 0, fmt.Errorf("SURFACEMAP1004 missing Surface Kernel")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	if ordinal >= SurfaceExecDomainMapCountV1 {
		return 0, fmt.Errorf("SURFACEMAP1005 ExecDomain ordinal is outside the arena")
	}
	if err := validateSurfaceExecDomainConfigV1(
		config, config.OwnerGeneration, kernel.pLive,
	); err != nil {
		return 0, err
	}
	if kernel.domains[ordinal].State != 0 {
		return 0, fmt.Errorf("SURFACEMAP1006 Surface ExecDomain is already opened or retired")
	}
	handle := runtimeabi.EncodeKernelHandleV1(1, ordinal+1)
	if handle == 0 {
		return 0, fmt.Errorf("SURFACEMAP1007 cannot encode Surface ExecDomain handle")
	}
	kernel.domains[ordinal] = SurfaceKernelDomainSnapshotV1{
		State: SurfaceKernelDomainOpenV1, Ordinal: ordinal, Handle: handle, Config: config,
	}
	kernel.openCount++
	return handle, nil
}

func (kernel *SurfaceKernelDomainV1) DomainSnapshotV1(
	handle uint64,
) (SurfaceKernelDomainSnapshotV1, bool) {
	if kernel == nil {
		return SurfaceKernelDomainSnapshotV1{}, false
	}
	_, slot, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 {
		return SurfaceKernelDomainSnapshotV1{}, false
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	domain := kernel.domains[slot-1]
	if domain.Handle != handle || domain.State == 0 {
		return SurfaceKernelDomainSnapshotV1{}, false
	}
	return domain, true
}

func (kernel *SurfaceKernelDomainV1) acquireTicketV1(handle uint64) error {
	if kernel == nil {
		return fmt.Errorf("SURFACEMAP1008 missing Surface Kernel")
	}
	_, slot, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 {
		return fmt.Errorf("SURFACEMAP1009 stale Surface ExecDomain handle")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	domain := &kernel.domains[slot-1]
	if domain.Handle != handle || domain.State != SurfaceKernelDomainOpenV1 ||
		domain.LiveTickets >= domain.Config.MaxInflight {
		return fmt.Errorf("SURFACEMAP1010 Surface ExecDomain admission is closed or busy")
	}
	domain.LiveTickets++
	return nil
}

func (kernel *SurfaceKernelDomainV1) releaseTicketV1(handle uint64) error {
	if kernel == nil {
		return fmt.Errorf("SURFACEMAP1011 missing Surface Kernel")
	}
	_, slot, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 {
		return fmt.Errorf("SURFACEMAP1012 stale Surface ExecDomain handle")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	domain := &kernel.domains[slot-1]
	if domain.Handle != handle || domain.LiveTickets == 0 {
		return fmt.Errorf("SURFACEMAP1013 Surface ExecDomain ticket underflow")
	}
	domain.LiveTickets--
	return nil
}

func (kernel *SurfaceKernelDomainV1) closeDomainV1(handle uint64) error {
	if kernel == nil {
		return fmt.Errorf("SURFACEMAP1014 missing Surface Kernel")
	}
	_, slot, ok := runtimeabi.DecodeKernelHandleV1(handle)
	if !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 {
		return fmt.Errorf("SURFACEMAP1015 stale Surface ExecDomain handle")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	domain := &kernel.domains[slot-1]
	if domain.Handle != handle || domain.State != SurfaceKernelDomainOpenV1 {
		return fmt.Errorf("SURFACEMAP1016 Surface ExecDomain is not ACTIVE")
	}
	if domain.LiveTickets != 0 {
		return fmt.Errorf("SURFACEMAP1017 Surface ExecDomain has live tickets")
	}
	if kernel.persistentWorkers[slot-1] != nil {
		return fmt.Errorf("SURFACEMAP1017 Surface ExecDomain has persistent workers")
	}
	domain.State = SurfaceKernelDomainClosingV1
	domain.State = SurfaceKernelDomainClosedV1
	kernel.closeOrdinals = append(kernel.closeOrdinals, slot-1)
	return nil
}

type surfaceKernelDomainCloseRequestV1 struct {
	Ordinal uint32
	Handle  uint64
}

func (kernel *SurfaceKernelDomainV1) closeDomainsDescendingV1(
	requests []surfaceKernelDomainCloseRequestV1,
) error {
	if kernel == nil {
		return fmt.Errorf("SURFACEMAP1033 missing Surface Kernel")
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	for index, request := range requests {
		_, slot, ok := runtimeabi.DecodeKernelHandleV1(request.Handle)
		if !ok || slot == 0 || slot > SurfaceExecDomainMapCountV1 ||
			slot-1 != request.Ordinal ||
			(index > 0 && requests[index-1].Ordinal <= request.Ordinal) {
			return fmt.Errorf("SURFACEMAP1034 invalid descending Surface close request")
		}
		domain := kernel.domains[request.Ordinal]
		if domain.Handle != request.Handle || domain.Ordinal != request.Ordinal ||
			domain.State != SurfaceKernelDomainOpenV1 || domain.LiveTickets != 0 ||
			kernel.persistentWorkers[request.Ordinal] != nil {
			return fmt.Errorf("SURFACEMAP1035 Surface ExecDomain is busy or not ACTIVE")
		}
	}
	for _, request := range requests {
		domain := &kernel.domains[request.Ordinal]
		domain.State = SurfaceKernelDomainClosingV1
		domain.State = SurfaceKernelDomainClosedV1
		kernel.closeOrdinals = append(kernel.closeOrdinals, request.Ordinal)
	}
	return nil
}

func (kernel *SurfaceKernelDomainV1) OpenCountV1() uint32 {
	if kernel == nil {
		return 0
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	return kernel.openCount
}

func (kernel *SurfaceKernelDomainV1) CloseOrdinalsV1() []uint32 {
	if kernel == nil {
		return nil
	}
	kernel.mu.Lock()
	defer kernel.mu.Unlock()
	return append([]uint32(nil), kernel.closeOrdinals...)
}

func (kernel *SurfaceKernelDomainV1) PLiveV1() uint32 {
	if kernel == nil {
		return 0
	}
	return kernel.pLive
}

func (kernel *SurfaceKernelDomainV1) TopologyGenerationV1() uint64 {
	if kernel == nil {
		return 0
	}
	return kernel.topologyGeneration
}

func (mapping *SurfaceExecDomainMapArenaV1) ResolveV1(
	memory *SurfaceMemoryDomainV1,
	kernel *SurfaceKernelDomainV1,
	ordinal uint32,
	privacyDigest [32]byte,
) (uint64, error) {
	if mapping == nil || memory == nil || kernel == nil {
		return 0, fmt.Errorf("SURFACEMAP1018 incomplete Surface domain resolver")
	}
	if ordinal >= SurfaceExecDomainMapCountV1 || privacyDigest == ([32]byte{}) {
		return 0, fmt.Errorf("SURFACEMAP1019 invalid Surface domain selector")
	}
	mapping.mu.Lock()
	defer mapping.mu.Unlock()
	if mapping.shutdown {
		return 0, fmt.Errorf("SURFACEMAP1020 Surface ExecDomain admission is shut down")
	}
	row := &mapping.rows[ordinal]
	switch SurfaceExecDomainMapStateV1(row.State) {
	case SurfaceExecDomainMapActiveV1:
		binding, err := memory.ResolveRenderOwnerV1(
			ordinal, privacyDigest, row.SurfaceRuntimeRootGeneration,
		)
		if err != nil || row.ExecDomainHandle == 0 ||
			row.SurfaceOwnerHandle != binding.OwnerHandle ||
			row.SurfaceOwnerGeneration != binding.OwnerGeneration ||
			row.PrivacyDescriptorDigest != privacyDigest {
			return 0, fmt.Errorf("SURFACEMAP1021 ACTIVE Surface map identity mismatch")
		}
		return row.ExecDomainHandle, nil
	case SurfaceExecDomainMapEmptyV1:
		if *row != (SurfaceExecDomainMapV1{}) {
			return 0, fmt.Errorf("SURFACEMAP1022 EMPTY Surface map tuple is nonzero")
		}
	case SurfaceExecDomainMapOpeningV1, SurfaceExecDomainMapClosingV1:
		return 0, fmt.Errorf("SURFACEMAP1023 Surface map transition is already owned")
	case SurfaceExecDomainMapClosedV1, SurfaceExecDomainMapRetiredV1:
		return 0, fmt.Errorf("SURFACEMAP1024 Surface map row cannot reopen")
	default:
		return 0, fmt.Errorf("SURFACEMAP1025 unknown Surface map state")
	}
	row.State = uint32(SurfaceExecDomainMapOpeningV1)
	rootGeneration := memory.SnapshotV1().RootGeneration
	binding, err := memory.ResolveRenderOwnerV1(ordinal, privacyDigest, rootGeneration)
	if err != nil {
		*row = SurfaceExecDomainMapV1{}
		return 0, err
	}
	config, err := SurfaceExecDomainConfigV1(binding.RootGeneration, kernel.pLive)
	if err != nil {
		*row = SurfaceExecDomainMapV1{}
		return 0, err
	}
	handle, err := kernel.openDomainV1(ordinal, config)
	if err != nil || handle == 0 {
		*row = SurfaceExecDomainMapV1{}
		if err == nil {
			err = fmt.Errorf("SURFACEMAP1026 Kernel returned zero on a successful domain open")
		}
		return 0, err
	}
	domain, ok := kernel.DomainSnapshotV1(handle)
	if !ok || domain.Ordinal != ordinal || domain.Config != config ||
		binding.RegistryHandle != SurfaceRegistryHandleV1 ||
		binding.RegistryGeneration != binding.RootGeneration ||
		binding.OwnerHandle != uint64(ordinal)+1 || binding.OwnerGeneration == 0 {
		closeErr := kernel.closeDomainV1(handle)
		*row = SurfaceExecDomainMapV1{}
		if closeErr != nil {
			return 0, fmt.Errorf("SURFACEMAP1027 post-open validation and rollback failed: %v", closeErr)
		}
		return 0, fmt.Errorf("SURFACEMAP1028 post-open Surface identity validation failed")
	}
	*row = SurfaceExecDomainMapV1{
		State:                        uint32(SurfaceExecDomainMapActiveV1),
		ExecDomainHandle:             handle,
		SurfaceRuntimeRootGeneration: binding.RootGeneration,
		SurfaceOwnerHandle:           binding.OwnerHandle,
		SurfaceOwnerGeneration:       binding.OwnerGeneration,
		PrivacyDescriptorDigest:      binding.PrivacyDescriptorDigest,
	}
	return handle, nil
}

func (mapping *SurfaceExecDomainMapArenaV1) RowV1(ordinal uint32) (SurfaceExecDomainMapV1, error) {
	if mapping == nil || ordinal >= SurfaceExecDomainMapCountV1 {
		return SurfaceExecDomainMapV1{}, fmt.Errorf(
			"SURFACEMAP1029 Surface map ordinal is outside the arena",
		)
	}
	mapping.mu.Lock()
	defer mapping.mu.Unlock()
	return mapping.rows[ordinal], nil
}

func (mapping *SurfaceExecDomainMapArenaV1) ShutdownV1(kernel *SurfaceKernelDomainV1) error {
	if mapping == nil || kernel == nil {
		return fmt.Errorf("SURFACEMAP1030 incomplete Surface map shutdown")
	}
	mapping.mu.Lock()
	defer mapping.mu.Unlock()
	if mapping.shutdown {
		return fmt.Errorf("SURFACEMAP1031 Surface map already shut down")
	}
	requests := make([]surfaceKernelDomainCloseRequestV1, 0, SurfaceExecDomainMapCountV1)
	for index := SurfaceExecDomainMapCountV1 - 1; index >= 0; index-- {
		row := &mapping.rows[index]
		if SurfaceExecDomainMapStateV1(row.State) == SurfaceExecDomainMapEmptyV1 {
			if *row != (SurfaceExecDomainMapV1{}) {
				return fmt.Errorf("SURFACEMAP1032 nonzero EMPTY Surface map row during shutdown")
			}
			continue
		}
		if SurfaceExecDomainMapStateV1(row.State) != SurfaceExecDomainMapActiveV1 ||
			row.ExecDomainHandle == 0 {
			return fmt.Errorf("SURFACEMAP1032 transitional Surface map row during shutdown")
		}
		requests = append(requests, surfaceKernelDomainCloseRequestV1{
			Ordinal: uint32(index),
			Handle:  row.ExecDomainHandle,
		})
	}
	if err := kernel.closeDomainsDescendingV1(requests); err != nil {
		return err
	}
	mapping.shutdown = true
	for _, request := range requests {
		row := &mapping.rows[request.Ordinal]
		*row = SurfaceExecDomainMapV1{State: uint32(SurfaceExecDomainMapClosedV1)}
	}
	return nil
}
