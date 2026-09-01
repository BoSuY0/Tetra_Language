package surfaceplan

import (
	"fmt"
	"math"

	"tetra_language/compiler/internal/runtimeabi"
)

type surfaceTextAllocationKeyV1 struct {
	pointer uint64
	token   uint64
}

type surfaceTextAllocationV1 struct {
	rawPointer   uint64
	rawToken     uint64
	rawRequested uint64
	logicalBytes uint64
	offset       uint64
	usableBytes  uint64
}

func (root *SurfaceMemoryDomainV1) AllocateSurfaceTextV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
	requested uint64,
	alignment uint64,
) (uint64, uint64, uint64, error) {
	if root == nil {
		return 0, 0, 0, fmt.Errorf("SURFACETEXTMEM1001 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	pair, err := root.resolveTextPairLockedV1(
		ordinal, ownerHandle, ownerGeneration, rootGeneration, privacyDigest,
	)
	if err != nil {
		return 0, 0, 0, err
	}
	if requested == 0 || alignment != 64 || requested > math.MaxUint64-64 {
		pair = runtimeabi.MemoryDomainBindingV1{}
		return 0, 0, 0, fmt.Errorf("SURFACETEXTMEM1008 invalid Text record allocation shape")
	}
	rawRequested := requested + 64
	allocation, status := root.allocator.AllocateV2(
		rawRequested, runtimeabi.WorkerSpanHeapV2Alignment, pair,
	)
	pair = runtimeabi.MemoryDomainBindingV1{}
	if status != runtimeabi.MemoryRuntimeV2StatusOK || allocation.PayloadPtr == 0 ||
		allocation.Token == 0 {
		return 0, 0, 0, surfaceTextMemoryStatusErrorV1("allocate", status)
	}
	alignedPointer := (allocation.PayloadPtr + 63) &^ uint64(63)
	if alignedPointer < allocation.PayloadPtr || alignedPointer-allocation.PayloadPtr > 63 ||
		requested > rawRequested-(alignedPointer-allocation.PayloadPtr) {
		return 0, 0, 0, fmt.Errorf("SURFACETEXTMEM1009 failed to align Text record")
	}
	if root.textAllocs == nil {
		root.textAllocs = make(map[surfaceTextAllocationKeyV1]surfaceTextAllocationV1)
	}
	key := surfaceTextAllocationKeyV1{pointer: alignedPointer, token: allocation.Token}
	if _, duplicate := root.textAllocs[key]; duplicate {
		return 0, 0, 0, fmt.Errorf("SURFACETEXTMEM1010 duplicate Text allocation identity")
	}
	root.textAllocs[key] = surfaceTextAllocationV1{
		rawPointer: allocation.PayloadPtr, rawToken: allocation.Token,
		rawRequested: rawRequested, logicalBytes: requested,
		offset: alignedPointer - allocation.PayloadPtr, usableBytes: allocation.UsableBytes,
	}
	return alignedPointer, allocation.Token, allocation.UsableBytes, nil
}

func (root *SurfaceMemoryDomainV1) WithSurfaceTextBytesV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
	pointer uint64,
	token uint64,
	requested uint64,
	use func([]byte) error,
) error {
	if root == nil {
		return fmt.Errorf("SURFACETEXTMEM1001 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	pair, err := root.resolveTextPairLockedV1(
		ordinal, ownerHandle, ownerGeneration, rootGeneration, privacyDigest,
	)
	if err != nil {
		return err
	}
	allocation, ok := root.textAllocs[surfaceTextAllocationKeyV1{pointer: pointer, token: token}]
	if !ok || allocation.logicalBytes != requested || allocation.offset > allocation.rawRequested ||
		requested > allocation.rawRequested-allocation.offset {
		pair = runtimeabi.MemoryDomainBindingV1{}
		return fmt.Errorf("SURFACETEXTMEM1002 allocation provenance mismatch")
	}
	status, accessErr := root.allocator.WithAllocationBytesV2(
		allocation.rawPointer,
		allocation.rawToken,
		pair.DomainHandle,
		pair.AllocatorAuthority,
		allocation.rawRequested,
		func(raw []byte) error {
			start := int(allocation.offset)
			end := start + int(allocation.logicalBytes)
			if start < 0 || end > len(raw) {
				return fmt.Errorf("SURFACETEXTMEM1011 aligned Text view is out of range")
			}
			return use(raw[start:end])
		},
	)
	pair = runtimeabi.MemoryDomainBindingV1{}
	if accessErr != nil {
		return accessErr
	}
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceTextMemoryStatusErrorV1("access", status)
	}
	return nil
}

func (root *SurfaceMemoryDomainV1) DropSurfaceTextV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
	pointer uint64,
	token uint64,
	requested uint64,
) error {
	if root == nil {
		return fmt.Errorf("SURFACETEXTMEM1001 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	pair, err := root.resolveTextPairLockedV1(
		ordinal, ownerHandle, ownerGeneration, rootGeneration, privacyDigest,
	)
	if err != nil {
		return err
	}
	key := surfaceTextAllocationKeyV1{pointer: pointer, token: token}
	allocation, ok := root.textAllocs[key]
	if !ok || allocation.logicalBytes != requested || requested == 0 {
		pair = runtimeabi.MemoryDomainBindingV1{}
		return fmt.Errorf("SURFACETEXTMEM1002 allocation provenance mismatch")
	}
	raw, ok := root.allocator.AllocationSnapshotV2(allocation.rawPointer, allocation.rawToken)
	if !ok || raw.DomainHandle != pair.DomainHandle ||
		raw.AllocatorAuthority != pair.AllocatorAuthority {
		pair = runtimeabi.MemoryDomainBindingV1{}
		return fmt.Errorf("SURFACETEXTMEM1002 allocation provenance mismatch")
	}
	status, dropErr := root.allocator.DropBeginV2(
		allocation.rawPointer, allocation.rawToken, pair.DomainHandle, pair.AllocatorAuthority,
	)
	if dropErr == nil && status == runtimeabi.MemoryRuntimeV2StatusOK {
		status, dropErr = root.allocator.DropFinishV2(
			allocation.rawPointer,
			allocation.rawToken,
			pair.DomainHandle,
			pair.AllocatorAuthority,
		)
	}
	pair = runtimeabi.MemoryDomainBindingV1{}
	if dropErr != nil {
		return dropErr
	}
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		return surfaceTextMemoryStatusErrorV1("drop", status)
	}
	delete(root.textAllocs, key)
	return nil
}

func (root *SurfaceMemoryDomainV1) SurfaceTextLiveLogicalBytesV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
) (uint64, error) {
	if root == nil {
		return 0, fmt.Errorf("SURFACETEXTMEM1001 missing Surface Memory root")
	}
	root.mu.Lock()
	defer root.mu.Unlock()
	pair, err := root.resolveTextPairLockedV1(
		ordinal, ownerHandle, ownerGeneration, rootGeneration, privacyDigest,
	)
	if err != nil {
		return 0, err
	}
	snapshot, ok := root.allocator.DomainSnapshotV2(pair)
	pair = runtimeabi.MemoryDomainBindingV1{}
	if !ok {
		return 0, fmt.Errorf("SURFACETEXTMEM1003 TEXT domain snapshot unavailable")
	}
	return snapshot.LiveLogicalBytes, nil
}

func (root *SurfaceMemoryDomainV1) resolveTextPairLockedV1(
	ordinal uint32,
	ownerHandle uint64,
	ownerGeneration uint64,
	rootGeneration uint64,
	privacyDigest [32]byte,
) (runtimeabi.MemoryDomainBindingV1, error) {
	if root.state != SurfaceMemoryActiveV1 || !root.hostReady || root.allocator == nil ||
		rootGeneration != root.rootGeneration || ordinal >= SurfaceDomainOwnerCountV1 ||
		ownerHandle != uint64(ordinal)+1 || ownerGeneration == 0 ||
		privacyDigest == ([32]byte{}) || root.registry.Digests[ordinal] != privacyDigest {
		return runtimeabi.MemoryDomainBindingV1{}, fmt.Errorf(
			"SURFACETEXTMEM1004 Surface TEXT identity is not authenticated ACTIVE",
		)
	}
	row := root.owners[ordinal]
	if SurfaceDomainOwnerStateV1(row.State) != SurfaceDomainOwnerActiveV1 ||
		row.Ordinal != ordinal || row.Generation != ownerGeneration ||
		row.SurfaceRegistryHandle != SurfaceRegistryHandleV1 ||
		row.SurfaceRegistryGeneration != rootGeneration || row.TextDomain == 0 ||
		row.TextAuthority == 0 {
		return runtimeabi.MemoryDomainBindingV1{}, fmt.Errorf(
			"SURFACETEXTMEM1005 Surface TEXT owner row mismatch",
		)
	}
	pair := runtimeabi.MemoryDomainBindingV1{
		DomainHandle: row.TextDomain, AllocatorAuthority: row.TextAuthority,
	}
	snapshot, ok := root.allocator.DomainSnapshotV2(pair)
	if !ok || snapshot.State != runtimeabi.MemoryDomainOpenStateV2 ||
		snapshot.Binding != pair || snapshot.Kind != runtimeabi.MemoryDomainSurfaceTextV2 ||
		snapshot.Owner.Kind != runtimeabi.MemoryDomainOwnerSurfaceTextV2 ||
		snapshot.Owner.Handle != ownerHandle || snapshot.Owner.Generation != ownerGeneration ||
		snapshot.BudgetBytes != SurfaceTextBudgetBytesV1 {
		pair = runtimeabi.MemoryDomainBindingV1{}
		return runtimeabi.MemoryDomainBindingV1{}, fmt.Errorf(
			"SURFACETEXTMEM1006 Memory typed-owner TEXT row mismatch",
		)
	}
	return pair, nil
}

func surfaceTextMemoryStatusErrorV1(
	operation string,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) error {
	return fmt.Errorf("SURFACETEXTMEM1007 %s failed with Memory status %d", operation, status)
}
