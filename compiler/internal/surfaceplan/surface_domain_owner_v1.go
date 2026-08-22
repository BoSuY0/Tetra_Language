package surfaceplan

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	SurfaceDomainOwnerSlotBytesV1  = 64
	SurfaceDomainOwnerSlotAlignV1  = 64
	SurfaceDomainOwnerCountV1      = 14
	SurfaceDomainOwnerArenaBytesV1 = SurfaceDomainOwnerSlotBytesV1 * SurfaceDomainOwnerCountV1

	SurfaceRuntimeOwnerHandleV1    uint64 = 2
	SurfaceRegistryHandleV1        uint64 = 1
	SurfaceRuntimeOwnerOrdinalV1   uint32 = math.MaxUint32
	SurfaceRuntimeBudgetBytesV1    uint64 = runtimeabi.MemoryRuntimeSurfaceBudgetBytesV2
	SurfaceRenderBudgetBytesV1     uint64 = runtimeabi.MemorySurfaceRenderBudgetBytesV2
	SurfaceTextBudgetBytesV1       uint64 = runtimeabi.MemorySurfaceTextBudgetBytesV2
	SurfaceProcessRootGenerationV1        = 1
)

type SurfaceDomainOwnerStateV1 uint32

const (
	SurfaceDomainOwnerFreeV1 SurfaceDomainOwnerStateV1 = iota
	SurfaceDomainOwnerOpeningV1
	SurfaceDomainOwnerActiveV1
	SurfaceDomainOwnerClosingV1
	SurfaceDomainOwnerRetiredV1
)

type SurfaceMemoryStateV1 uint32

const (
	SurfaceMemoryFreeV1 SurfaceMemoryStateV1 = iota
	SurfaceMemoryOpeningV1
	SurfaceMemoryActiveV1
	SurfaceMemoryClosingV1
	SurfaceMemoryRetiredV1
)

// SurfaceDomainOwnerSlotV1 is the exact 64-byte logical owner record. The
// arena that contains these records has the separate 64-byte alignment
// contract declared by SurfaceDomainOwnerSlotAlignV1.
type SurfaceDomainOwnerSlotV1 struct {
	State                     uint32
	Ordinal                   uint32
	Generation                uint64
	RenderDomain              uint64
	RenderAuthority           uint64
	TextDomain                uint64
	TextAuthority             uint64
	SurfaceRegistryHandle     uint64
	SurfaceRegistryGeneration uint64
}

type SurfacePrivacyRegistryV1 struct {
	Digests [SurfaceDomainOwnerCountV1][32]byte
}

type SurfaceRenderOwnerBindingV1 struct {
	Ordinal                 uint32
	RootGeneration          uint64
	OwnerHandle             uint64
	OwnerGeneration         uint64
	RegistryHandle          uint64
	RegistryGeneration      uint64
	PrivacyDescriptorDigest [32]byte
	RenderDomain            uint64
	RenderAuthority         uint64
}

type SurfaceMemoryDomainSnapshotV1 struct {
	State              SurfaceMemoryStateV1
	RootGeneration     uint64
	RuntimeOwnerHandle uint64
	RuntimeDomain      uint64
	RuntimeAuthority   uint64
	Owners             [SurfaceDomainOwnerCountV1]SurfaceDomainOwnerSlotV1
}

type SurfaceMemoryLifecycleActionV1 uint32

const (
	SurfaceMemoryOpenRuntimeV1 SurfaceMemoryLifecycleActionV1 = iota + 1
	SurfaceMemoryOpenRenderV1
	SurfaceMemoryOpenTextV1
	SurfaceMemoryPublishOwnerV1
	SurfaceMemoryPublishRootV1
	SurfaceMemoryCloseTextV1
	SurfaceMemoryCloseRenderV1
	SurfaceMemoryCloseRuntimeV1
)

type SurfaceMemoryLifecycleEventV1 struct {
	Action  SurfaceMemoryLifecycleActionV1
	Ordinal uint32
}

type SurfaceBootstrapStepV1 uint32

const (
	SurfaceBootstrapAfterRenderV1 SurfaceBootstrapStepV1 = iota + 1
	SurfaceBootstrapAfterTextV1
)

type surfaceBootstrapFaultV1 struct {
	Ordinal uint32
	Step    SurfaceBootstrapStepV1
}

func (fault surfaceBootstrapFaultV1) activeV1(ordinal uint32, step SurfaceBootstrapStepV1) bool {
	return fault.Step != 0 && fault.Ordinal == ordinal && fault.Step == step
}

type SurfaceMemoryDomainV1 struct {
	mu sync.Mutex

	state              SurfaceMemoryStateV1
	rootGeneration     uint64
	registry           SurfacePrivacyRegistryV1
	bootstrapAttempted bool
	hostReady          bool
	fault              surfaceBootstrapFaultV1

	allocator    *runtimeabi.MemoryAllocatorV2
	processRoot  runtimeabi.MemoryDomainBindingV1
	runtimeArena *runtimeabi.MemoryTypedOwnerArenaV2
	renderArena  *runtimeabi.MemoryTypedOwnerArenaV2
	textArena    *runtimeabi.MemoryTypedOwnerArenaV2
	runtimeOwner runtimeabi.MemoryDomainOwnerIdentityV1
	runtimePair  runtimeabi.MemoryDomainBindingV1
	owners       [SurfaceDomainOwnerCountV1]SurfaceDomainOwnerSlotV1
	trace        []SurfaceMemoryLifecycleEventV1
	textAllocs   map[surfaceTextAllocationKeyV1]surfaceTextAllocationV1
}

func NewSurfaceMemoryDomainV1(
	rootGeneration uint64,
	registry SurfacePrivacyRegistryV1,
) (*SurfaceMemoryDomainV1, error) {
	root, err := bootstrapSurfaceMemoryDomainV1(rootGeneration, registry, surfaceBootstrapFaultV1{})
	if err != nil {
		return nil, err
	}
	return root, nil
}

func bootstrapSurfaceMemoryDomainV1(
	rootGeneration uint64,
	registry SurfacePrivacyRegistryV1,
	fault surfaceBootstrapFaultV1,
) (*SurfaceMemoryDomainV1, error) {
	root := &SurfaceMemoryDomainV1{
		state:          SurfaceMemoryFreeV1,
		rootGeneration: rootGeneration,
		registry:       registry,
		fault:          fault,
	}
	_, err := root.BootstrapV1()
	return root, err
}

func (root *SurfaceMemoryDomainV1) BootstrapV1() (SurfaceMemoryDomainSnapshotV1, error) {
	if root == nil {
		return SurfaceMemoryDomainSnapshotV1{}, fmt.Errorf("SURFACEOWNER1001 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	if root.bootstrapAttempted || root.state != SurfaceMemoryFreeV1 {
		return root.snapshotLockedV1(), fmt.Errorf("SURFACEOWNER1002 Surface bootstrap is one-shot")
	}
	root.bootstrapAttempted = true
	root.state = SurfaceMemoryOpeningV1
	if err := validateSurfacePrivacyRegistryV1(root.rootGeneration, root.registry); err != nil {
		root.state = SurfaceMemoryRetiredV1
		return root.snapshotLockedV1(), err
	}
	if err := root.openRuntimeOwnerLockedV1(); err != nil {
		root.state = SurfaceMemoryRetiredV1
		return root.snapshotLockedV1(), err
	}
	if err := root.openSurfaceArenasLockedV1(); err != nil {
		rollbackErr := root.rollbackLockedV1(-1)
		return root.snapshotLockedV1(), errors.Join(err, rollbackErr)
	}
	lastTouched := -1
	for ordinal := uint32(0); ordinal < SurfaceDomainOwnerCountV1; ordinal++ {
		lastTouched = int(ordinal)
		if err := root.openOwnerLockedV1(ordinal); err != nil {
			rollbackErr := root.rollbackLockedV1(lastTouched)
			return root.snapshotLockedV1(), errors.Join(err, rollbackErr)
		}
	}
	for ordinal := range root.owners {
		if SurfaceDomainOwnerStateV1(root.owners[ordinal].State) != SurfaceDomainOwnerActiveV1 ||
			root.owners[ordinal].RenderDomain == 0 || root.owners[ordinal].RenderAuthority == 0 ||
			root.owners[ordinal].TextDomain == 0 || root.owners[ordinal].TextAuthority == 0 {
			rollbackErr := root.rollbackLockedV1(SurfaceDomainOwnerCountV1 - 1)
			return root.snapshotLockedV1(), errors.Join(
				fmt.Errorf("SURFACEOWNER1003 incomplete eager Surface owner arena"), rollbackErr,
			)
		}
	}
	root.state = SurfaceMemoryActiveV1
	root.hostReady = true
	root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryPublishRootV1, Ordinal: SurfaceRuntimeOwnerOrdinalV1,
	})
	return root.snapshotLockedV1(), nil
}

func validateSurfacePrivacyRegistryV1(
	rootGeneration uint64,
	registry SurfacePrivacyRegistryV1,
) error {
	// The v1 process root starts at generation one. The Memory v2 typed-owner
	// model retires process-lifetime Runtime rows, so the same process cannot
	// manufacture a later generation or retry this bootstrap.
	if rootGeneration != SurfaceProcessRootGenerationV1 {
		return fmt.Errorf("SURFACEOWNER1004 Surface root generation must be one in v1")
	}
	seen := make(map[[32]byte]struct{}, SurfaceDomainOwnerCountV1)
	for ordinal, digest := range registry.Digests {
		if digest == ([32]byte{}) {
			return fmt.Errorf("SURFACEOWNER1005 privacy digest %d is zero", ordinal)
		}
		if _, exists := seen[digest]; exists {
			return fmt.Errorf("SURFACEOWNER1006 privacy digest %d aliases another ordinal", ordinal)
		}
		seen[digest] = struct{}{}
	}
	return nil
}

func (root *SurfaceMemoryDomainV1) openRuntimeOwnerLockedV1() error {
	root.allocator = runtimeabi.NewMemoryAllocatorV2()
	processRoot, status := root.allocator.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("initialize Memory v2", status)
	}
	root.processRoot = processRoot
	runtimeArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		root.rootGeneration,
	)
	if err != nil {
		return fmt.Errorf("SURFACEOWNER1007 create Runtime typed-owner arena: %w", err)
	}
	if status = root.allocator.BindTypedOwnerArenaV2(runtimeArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("bind Runtime typed-owner arena", status)
	}
	root.runtimeArena = runtimeArena
	root.runtimeOwner = runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerRuntimeV2,
		Handle:     SurfaceRuntimeOwnerHandleV1,
		Generation: root.rootGeneration,
	}
	contractDigest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(SurfaceRuntimeOwnerHandleV1)
	if !ok || contractDigest != DescriptorContractDigestV1 {
		return fmt.Errorf("SURFACEOWNER1008 active Surface Runtime digest is unavailable")
	}
	status = runtimeArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: root.runtimeOwner,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind:       runtimeabi.MemoryDomainOwnerProcessV2,
			Handle:     1,
			Generation: SurfaceProcessRootGenerationV1,
		},
		ContractDigest: contractDigest,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("begin Runtime owner handle 2", status)
	}
	pair, status := root.allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root.processRoot,
		Kind:   runtimeabi.MemoryDomainExternalV2,
		Owner:  root.runtimeOwner,
		Budget: SurfaceRuntimeBudgetBytesV1,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK || pair == (runtimeabi.MemoryDomainBindingV1{}) {
		return surfaceMemoryStatusErrorV1("open Runtime owner handle 2", status)
	}
	if status = runtimeArena.ActivateOwnerV2(root.runtimeOwner, pair); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("activate Runtime owner handle 2", status)
	}
	root.runtimePair = pair
	root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryOpenRuntimeV1, Ordinal: SurfaceRuntimeOwnerOrdinalV1,
	})
	return nil
}

func (root *SurfaceMemoryDomainV1) openSurfaceArenasLockedV1() error {
	renderArena, textArena, err := runtimeabi.NewMemorySurfaceTypedOwnerArenasV2(root.rootGeneration)
	if err != nil {
		return fmt.Errorf("SURFACEOWNER1009 create shared Surface owner arena: %w", err)
	}
	if status := root.allocator.BindTypedOwnerArenaV2(renderArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("bind SURFACE_RENDER owner arena", status)
	}
	if status := root.allocator.BindTypedOwnerArenaV2(textArena); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("bind SURFACE_TEXT owner arena", status)
	}
	root.renderArena = renderArena
	root.textArena = textArena
	return nil
}

func (root *SurfaceMemoryDomainV1) openOwnerLockedV1(ordinal uint32) error {
	row := &root.owners[ordinal]
	*row = SurfaceDomainOwnerSlotV1{
		State:                     uint32(SurfaceDomainOwnerOpeningV1),
		Ordinal:                   ordinal,
		Generation:                1,
		SurfaceRegistryHandle:     SurfaceRegistryHandleV1,
		SurfaceRegistryGeneration: root.rootGeneration,
	}
	// Surface owner pairs are direct process children. Runtime owner handle 2
	// governs only Surface process-global metadata, so child bytes are not
	// charged to it a second time.
	parent := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerProcessV2,
		Handle:     1,
		Generation: SurfaceProcessRootGenerationV1,
	}
	renderOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
		Handle:     uint64(ordinal) + 1,
		Generation: row.Generation,
	}
	if status := root.renderArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: renderOwner, Parent: parent,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1(fmt.Sprintf("begin SURFACE_RENDER owner %d", ordinal), status)
	}
	renderPair, status := root.allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root.processRoot, Kind: runtimeabi.MemoryDomainSurfaceRenderV2,
		Owner: renderOwner, Budget: SurfaceRenderBudgetBytesV1,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK ||
		renderPair == (runtimeabi.MemoryDomainBindingV1{}) {
		return surfaceMemoryStatusErrorV1(fmt.Sprintf("open SURFACE_RENDER owner %d", ordinal), status)
	}
	if status = root.renderArena.ActivateOwnerV2(renderOwner, renderPair); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1(
			fmt.Sprintf("activate SURFACE_RENDER owner %d", ordinal), status,
		)
	}
	row.RenderDomain = renderPair.DomainHandle
	row.RenderAuthority = renderPair.AllocatorAuthority
	root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryOpenRenderV1, Ordinal: ordinal,
	})
	if root.fault.activeV1(ordinal, SurfaceBootstrapAfterRenderV1) {
		return fmt.Errorf("SURFACEOWNER1010 injected failure after SURFACE_RENDER owner %d", ordinal)
	}

	textOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:       runtimeabi.MemoryDomainOwnerSurfaceTextV2,
		Handle:     uint64(ordinal) + 1,
		Generation: row.Generation,
	}
	if status = root.textArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: textOwner, Parent: parent,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1(fmt.Sprintf("begin SURFACE_TEXT owner %d", ordinal), status)
	}
	textPair, status := root.allocator.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root.processRoot, Kind: runtimeabi.MemoryDomainSurfaceTextV2,
		Owner: textOwner, Budget: SurfaceTextBudgetBytesV1,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK ||
		textPair == (runtimeabi.MemoryDomainBindingV1{}) {
		return surfaceMemoryStatusErrorV1(fmt.Sprintf("open SURFACE_TEXT owner %d", ordinal), status)
	}
	if status = root.textArena.ActivateOwnerV2(textOwner, textPair); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1(fmt.Sprintf("activate SURFACE_TEXT owner %d", ordinal), status)
	}
	row.TextDomain = textPair.DomainHandle
	row.TextAuthority = textPair.AllocatorAuthority
	root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryOpenTextV1, Ordinal: ordinal,
	})
	if root.fault.activeV1(ordinal, SurfaceBootstrapAfterTextV1) {
		return fmt.Errorf("SURFACEOWNER1011 injected failure after SURFACE_TEXT owner %d", ordinal)
	}
	row.State = uint32(SurfaceDomainOwnerActiveV1)
	root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryPublishOwnerV1, Ordinal: ordinal,
	})
	return nil
}

func (root *SurfaceMemoryDomainV1) rollbackLockedV1(lastTouched int) error {
	root.hostReady = false
	root.state = SurfaceMemoryClosingV1
	var rollbackErrors []error
	for index := lastTouched; index >= 0; index-- {
		if err := root.closeOwnerLockedV1(uint32(index)); err != nil {
			rollbackErrors = append(rollbackErrors, err)
		}
	}
	if err := root.closeRuntimeLockedV1(); err != nil {
		rollbackErrors = append(rollbackErrors, err)
	}
	root.state = SurfaceMemoryRetiredV1
	return errors.Join(rollbackErrors...)
}

func (root *SurfaceMemoryDomainV1) closeOwnerLockedV1(ordinal uint32) error {
	row := &root.owners[ordinal]
	if row.State == uint32(SurfaceDomainOwnerFreeV1) ||
		row.State == uint32(SurfaceDomainOwnerRetiredV1) {
		return nil
	}
	row.State = uint32(SurfaceDomainOwnerClosingV1)
	var closeErrors []error
	if row.TextDomain != 0 || row.TextAuthority != 0 {
		owner := runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind:       runtimeabi.MemoryDomainOwnerSurfaceTextV2,
			Handle:     uint64(ordinal) + 1,
			Generation: row.Generation,
		}
		pair := runtimeabi.MemoryDomainBindingV1{
			DomainHandle: row.TextDomain, AllocatorAuthority: row.TextAuthority,
		}
		if err := root.closeTypedOwnerPairLockedV1(root.textArena, owner, pair); err != nil {
			closeErrors = append(closeErrors, fmt.Errorf("close SURFACE_TEXT owner %d: %w", ordinal, err))
		} else {
			row.TextDomain = 0
			row.TextAuthority = 0
			root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
				Action: SurfaceMemoryCloseTextV1, Ordinal: ordinal,
			})
		}
	}
	if row.RenderDomain != 0 || row.RenderAuthority != 0 {
		owner := runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind:       runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
			Handle:     uint64(ordinal) + 1,
			Generation: row.Generation,
		}
		pair := runtimeabi.MemoryDomainBindingV1{
			DomainHandle: row.RenderDomain, AllocatorAuthority: row.RenderAuthority,
		}
		if err := root.closeTypedOwnerPairLockedV1(root.renderArena, owner, pair); err != nil {
			closeErrors = append(closeErrors, fmt.Errorf("close SURFACE_RENDER owner %d: %w", ordinal, err))
		} else {
			row.RenderDomain = 0
			row.RenderAuthority = 0
			root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
				Action: SurfaceMemoryCloseRenderV1, Ordinal: ordinal,
			})
		}
	}
	row.State = uint32(SurfaceDomainOwnerRetiredV1)
	return errors.Join(closeErrors...)
}

func (root *SurfaceMemoryDomainV1) closeTypedOwnerPairLockedV1(
	arena *runtimeabi.MemoryTypedOwnerArenaV2,
	owner runtimeabi.MemoryDomainOwnerIdentityV1,
	pair runtimeabi.MemoryDomainBindingV1,
) error {
	if arena == nil || pair.DomainHandle == 0 || pair.AllocatorAuthority == 0 {
		return fmt.Errorf("SURFACEOWNER1012 incomplete typed-owner pair")
	}
	if status := arena.BeginOwnerCloseV2(owner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("begin typed-owner close", status)
	}
	status, err := root.allocator.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: pair,
		Owner:   owner,
	})
	if err != nil {
		return err
	}
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("close typed-owner domain", status)
	}
	if status = arena.FinishOwnerCloseV2(owner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("retire typed owner", status)
	}
	return nil
}

func (root *SurfaceMemoryDomainV1) closeRuntimeLockedV1() error {
	if root.runtimePair == (runtimeabi.MemoryDomainBindingV1{}) {
		return nil
	}
	if err := root.closeTypedOwnerPairLockedV1(
		root.runtimeArena, root.runtimeOwner, root.runtimePair,
	); err != nil {
		return fmt.Errorf("close Surface Runtime owner: %w", err)
	}
	root.runtimePair = runtimeabi.MemoryDomainBindingV1{}
	root.trace = append(root.trace, SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryCloseRuntimeV1, Ordinal: SurfaceRuntimeOwnerOrdinalV1,
	})
	if status := root.allocator.QuiesceTypedOwnerDirectoryV2(); status !=
		runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceMemoryStatusErrorV1("quiesce typed-owner directory", status)
	}
	return nil
}

func surfaceMemoryStatusErrorV1(
	operation string,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) error {
	return fmt.Errorf("SURFACEOWNER1013 %s failed with Memory status %d", operation, status)
}

func (root *SurfaceMemoryDomainV1) HostPublicationReadyV1() bool {
	if root == nil {
		return false
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	return root.hostReady && root.state == SurfaceMemoryActiveV1
}

func (root *SurfaceMemoryDomainV1) SnapshotV1() SurfaceMemoryDomainSnapshotV1 {
	if root == nil {
		return SurfaceMemoryDomainSnapshotV1{}
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	return root.snapshotLockedV1()
}

func (root *SurfaceMemoryDomainV1) snapshotLockedV1() SurfaceMemoryDomainSnapshotV1 {
	return SurfaceMemoryDomainSnapshotV1{
		State:              root.state,
		RootGeneration:     root.rootGeneration,
		RuntimeOwnerHandle: SurfaceRuntimeOwnerHandleV1,
		RuntimeDomain:      root.runtimePair.DomainHandle,
		RuntimeAuthority:   root.runtimePair.AllocatorAuthority,
		Owners:             root.owners,
	}
}

func (root *SurfaceMemoryDomainV1) LifecycleTraceV1() []SurfaceMemoryLifecycleEventV1 {
	if root == nil {
		return nil
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	return append([]SurfaceMemoryLifecycleEventV1(nil), root.trace...)
}

func (root *SurfaceMemoryDomainV1) ResolveRenderOwnerV1(
	ordinal uint32,
	privacyDigest [32]byte,
	rootGeneration uint64,
) (SurfaceRenderOwnerBindingV1, error) {
	if root == nil {
		return SurfaceRenderOwnerBindingV1{}, fmt.Errorf("SURFACEOWNER1014 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	if root.state != SurfaceMemoryActiveV1 || !root.hostReady ||
		rootGeneration != root.rootGeneration {
		return SurfaceRenderOwnerBindingV1{}, fmt.Errorf(
			"SURFACEOWNER1015 Surface root identity is not ACTIVE",
		)
	}
	if ordinal >= SurfaceDomainOwnerCountV1 || privacyDigest == ([32]byte{}) ||
		root.registry.Digests[ordinal] != privacyDigest {
		return SurfaceRenderOwnerBindingV1{}, fmt.Errorf(
			"SURFACEOWNER1016 privacy registry identity mismatch",
		)
	}
	row := root.owners[ordinal]
	if SurfaceDomainOwnerStateV1(row.State) != SurfaceDomainOwnerActiveV1 ||
		row.Ordinal != ordinal || row.Generation == 0 || row.RenderDomain == 0 ||
		row.RenderAuthority == 0 ||
		row.SurfaceRegistryHandle != SurfaceRegistryHandleV1 ||
		row.SurfaceRegistryGeneration != root.rootGeneration {
		return SurfaceRenderOwnerBindingV1{}, fmt.Errorf(
			"SURFACEOWNER1017 Surface owner row is not authenticated ACTIVE",
		)
	}
	return SurfaceRenderOwnerBindingV1{
		Ordinal:                 ordinal,
		RootGeneration:          root.rootGeneration,
		OwnerHandle:             uint64(ordinal) + 1,
		OwnerGeneration:         row.Generation,
		RegistryHandle:          row.SurfaceRegistryHandle,
		RegistryGeneration:      row.SurfaceRegistryGeneration,
		PrivacyDescriptorDigest: privacyDigest,
		RenderDomain:            row.RenderDomain,
		RenderAuthority:         row.RenderAuthority,
	}, nil
}

func (root *SurfaceMemoryDomainV1) ShutdownV1() error {
	if root == nil {
		return fmt.Errorf("SURFACEOWNER1018 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	if root.state != SurfaceMemoryActiveV1 || !root.hostReady {
		return fmt.Errorf("SURFACEOWNER1019 Surface Memory root is not ACTIVE")
	}
	root.hostReady = false
	root.state = SurfaceMemoryClosingV1
	for index := SurfaceDomainOwnerCountV1 - 1; index >= 0; index-- {
		if err := root.closeOwnerLockedV1(uint32(index)); err != nil {
			return err
		}
	}
	if err := root.closeRuntimeLockedV1(); err != nil {
		return err
	}
	root.state = SurfaceMemoryRetiredV1
	return nil
}
