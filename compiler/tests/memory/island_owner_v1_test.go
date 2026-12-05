package memory_test

import (
	"errors"
	"testing"

	"tetra_language/compiler/internal/islandkernel"
	"tetra_language/compiler/internal/runtimeabi"
)

type islandOwnerDriverV1 struct {
	nextBase       uint64
	nextToken      uint64
	openRequests   []islandkernel.IslandOpenRequestV1
	scrubRequests  []islandkernel.IslandScrubRequestV1
	closeRequests  []islandkernel.IslandCloseRequestV1
	failOpen       runtimeabi.MemoryRuntimeV2StatusCode
	failOpenResult islandkernel.IslandOpenResultV1
	failScrub      error
	failClose      runtimeabi.MemoryRuntimeV2StatusCode
	mutateOpen     func(*islandkernel.IslandOpenResultV1)
}

func (driver *islandOwnerDriverV1) OpenIslandV1(
	request islandkernel.IslandOpenRequestV1,
) (islandkernel.IslandOpenResultV1, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	driver.openRequests = append(driver.openRequests, request)
	if driver.failOpen != runtimeabi.MemoryRuntimeV2StatusOK {
		return driver.failOpenResult, driver.failOpen, nil
	}
	if driver.nextBase == 0 {
		driver.nextBase = 0x1000_0000
	}
	if driver.nextToken == 0 {
		driver.nextToken = uint64(1)<<32 | 1
	}
	backingBytes := request.CapacityBytes + uint64(request.HeaderBytes)
	mappedBytes := (backingBytes + 4095) &^ uint64(4095)
	result := islandkernel.IslandOpenResultV1{
		Binding: runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       0x0000_0002_0000_0002 + uint64(len(driver.openRequests)),
			AllocatorAuthority: 0x0000_0003_0000_0002 + uint64(len(driver.openRequests)),
		},
		BackingBase:     driver.nextBase,
		BackingBytes:    backingBytes,
		AllocationToken: driver.nextToken,
		MappedBytes:     mappedBytes,
	}
	if driver.mutateOpen != nil {
		driver.mutateOpen(&result)
	}
	driver.nextBase += mappedBytes + 4096
	driver.nextToken++
	return result, runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func newIslandOwnerRuntimeV1ForTest(
	t *testing.T,
	driver *islandOwnerDriverV1,
	profile islandkernel.IslandProfileV1,
) *islandkernel.IslandOwnerRuntimeV1 {
	t.Helper()
	runtime, err := islandkernel.NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		profile,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	return runtime
}

func (driver *islandOwnerDriverV1) ScrubIslandV1(
	request islandkernel.IslandScrubRequestV1,
) error {
	driver.scrubRequests = append(driver.scrubRequests, request)
	return driver.failScrub
}

func (driver *islandOwnerDriverV1) CloseIslandV1(
	request islandkernel.IslandCloseRequestV1,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	driver.closeRequests = append(driver.closeRequests, request)
	if driver.failClose != runtimeabi.MemoryRuntimeV2StatusOK {
		return driver.failClose, nil
	}
	return runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func TestIslandOwnerV1CreateResetDropConservesIdentityAndBytes(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{}
	runtime, err := islandkernel.NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		islandkernel.IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	capability, status, err := runtime.NewV1(17)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	allocation, status, err := runtime.MakeV1(capability, 9, 8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK ||
		allocation.OffsetBytes != 0 || allocation.SizeBytes != 9 {
		t.Fatalf("MakeV1 = %+v, %v, %v", allocation, status, err)
	}
	old := capability
	capability, status, err = runtime.ResetV1(capability, true)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK || capability == old {
		t.Fatalf("ResetV1 = %#x, %v, %v", capability, status, err)
	}
	if len(driver.scrubRequests) != 1 || driver.scrubRequests[0].UsedBytes != 9 {
		t.Fatalf("scrub requests = %+v, want exact used high-water 9", driver.scrubRequests)
	}
	if driver.scrubRequests[0].Capability != old ||
		driver.scrubRequests[0].SuccessorCapability != capability {
		t.Fatalf(
			"scrub capability transition = %+v, want %#x -> %#x",
			driver.scrubRequests[0],
			old,
			capability,
		)
	}
	if _, ok := runtime.SnapshotV1(old); ok {
		t.Fatal("old capability resolved after reset")
	}
	row, ok := runtime.SnapshotV1(capability)
	if !ok || row.BumpBytes != 0 || row.LastScrubbedEpoch == row.CapabilityEpoch {
		t.Fatalf("successor snapshot = %+v, %v", row, ok)
	}
	status, err = runtime.DropV1(capability, true)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DropV1 = %v, %v", status, err)
	}
	if _, ok := runtime.SnapshotV1(capability); ok {
		t.Fatal("dropped capability still resolves")
	}
	conservation := runtime.ConservationV1()
	if conservation.Total != islandkernel.IslandOwnerSlotCountV2 ||
		conservation.Active != 0 || conservation.Closing != 0 || conservation.Retained != 0 {
		t.Fatalf("owner conservation = %+v", conservation)
	}
	if err := runtime.ValidateV1(); err != nil {
		t.Fatalf("ValidateV1: %v", err)
	}
}

func TestIslandOwnerV1FailuresNeverPublishOrPartiallyDrop(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{failOpen: runtimeabi.MemoryRuntimeV2StatusResourceExhausted}
	runtime, err := islandkernel.NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		islandkernel.IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	capability, status, err := runtime.NewV1(1)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted ||
		capability != 0 {
		t.Fatalf("failed NewV1 = %#x, %v, %v", capability, status, err)
	}
	if got := runtime.ConservationV1(); got.Active != 0 || got.Opening != 0 {
		t.Fatalf("failed create published owner: %+v", got)
	}

	driver.failOpen = runtimeabi.MemoryRuntimeV2StatusOK
	capability, status, err = runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	driver.failClose = runtimeabi.MemoryRuntimeV2StatusOSError
	status, err = runtime.DropV1(capability, true)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOSError {
		t.Fatalf("failed DropV1 = %v, %v", status, err)
	}
	closing, ok := runtime.ClosingSnapshotV1(capability)
	if !ok || closing.State != islandkernel.IslandOwnerClosingV2 ||
		closing.DomainHandle == 0 || closing.AllocatorAuthority == 0 {
		t.Fatalf("failed close lost retry identity: %+v, %v", closing, ok)
	}
	driver.failClose = runtimeabi.MemoryRuntimeV2StatusOK
	if status, err = runtime.RetryDropV1(capability); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("RetryDropV1 = %v, %v", status, err)
	}

	driver.failScrub = errors.New("injected scrub integrity failure")
	capability, status, err = runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("second NewV1 = %#x, %v, %v", capability, status, err)
	}
	if _, status, err = runtime.ResetV1(capability, true); err == nil ||
		status != runtimeabi.MemoryRuntimeV2StatusOSError {
		t.Fatalf("failed ResetV1 = %v, %v", status, err)
	}
	if got := runtime.ConservationV1(); got.Resetting != 1 {
		t.Fatalf("post-exclusive reset failure revived owner: %+v", got)
	}
}

func TestIslandOwnerV1RejectsCapacityPlusOneAndLiveBorrowOperations(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{}
	runtime, err := islandkernel.NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		islandkernel.IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	if capability, status, err := runtime.NewV1(islandkernel.IslandCapacityMaxBytesV2 + 1); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusBudgetExceeded ||
		capability != 0 {
		t.Fatalf("capacity plus one = %#x, %v, %v", capability, status, err)
	}
	capability, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	if _, status, err := runtime.ResetV1(capability, false); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusBusy {
		t.Fatalf("reset with live compiler borrow = %v, %v", status, err)
	}
	if status, err := runtime.DropV1(capability, false); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusBusy {
		t.Fatalf("drop with live compiler borrow = %v, %v", status, err)
	}
	if _, status := runtime.MoveV1(capability, false); status != runtimeabi.MemoryRuntimeV2StatusBusy {
		t.Fatalf("move with live compiler borrow = %v", status)
	}
}

func TestIslandOwnerV1CapacityBoundariesAndExactMappedExtents(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{}
	runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileNormalV1)

	tests := []struct {
		name          string
		capacityBytes uint64
		backingBytes  uint64
		mappedBytes   uint64
	}{
		{name: "zero", capacityBytes: 0, backingBytes: 32, mappedBytes: 4096},
		{name: "one", capacityBytes: 1, backingBytes: 33, mappedBytes: 4096},
		{
			name:          "backing page minus one",
			capacityBytes: 4063,
			backingBytes:  4095,
			mappedBytes:   4096,
		},
		{name: "backing page", capacityBytes: 4064, backingBytes: 4096, mappedBytes: 4096},
		{name: "backing page plus one", capacityBytes: 4065, backingBytes: 4097, mappedBytes: 8192},
		{
			name:          "maximum",
			capacityBytes: islandkernel.IslandCapacityMaxBytesV2,
			backingBytes:  2_147_483_663,
			mappedBytes:   2_147_487_744,
		},
	}
	capabilities := make([]islandkernel.IslandCapabilityV2, 0, len(tests))
	for _, test := range tests {
		capability, status, err := runtime.NewV1(test.capacityBytes)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK || capability == 0 {
			t.Fatalf("%s NewV1 = %#x, %v, %v", test.name, capability, status, err)
		}
		row, ok := runtime.SnapshotV1(capability)
		if !ok || row.CapacityBytes != test.capacityBytes ||
			row.BackingBytes != test.backingBytes || row.MappedBytes != test.mappedBytes {
			t.Fatalf("%s row = %+v, %v", test.name, row, ok)
		}
		capabilities = append(capabilities, capability)
	}
	if len(driver.openRequests) != len(tests) {
		t.Fatalf("open request count = %d, want %d", len(driver.openRequests), len(tests))
	}
	for _, capability := range capabilities {
		status, err := runtime.DropV1(capability, true)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropV1(%#x) = %v, %v", capability, status, err)
		}
	}
	if err := runtime.ValidateV1(); err != nil {
		t.Fatalf("ValidateV1: %v", err)
	}
}

func TestIslandOwnerV1ResetScrubsExactUsedHighWater(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{}
	runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileNormalV1)
	capability, status, err := runtime.NewV1(islandkernel.IslandCapacityMaxBytesV2)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK || capability == 0 {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	highWaters := []uint64{
		0, 1, 7, 8, 9, 15, 16, 17, 4095, 4096, 4097,
		islandkernel.IslandCapacityMaxBytesV2,
	}
	for index, highWater := range highWaters {
		allocation, makeStatus, makeErr := runtime.MakeV1(capability, highWater, 1)
		if makeErr != nil || makeStatus != runtimeabi.MemoryRuntimeV2StatusOK ||
			allocation.OffsetBytes != 0 || allocation.SizeBytes != highWater {
			t.Fatalf(
				"MakeV1[%d](%d) = %+v, %v, %v",
				index,
				highWater,
				allocation,
				makeStatus,
				makeErr,
			)
		}
		oldCapability := capability
		capability, status, err = runtime.ResetV1(oldCapability, true)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK || capability == 0 ||
			capability == oldCapability {
			t.Fatalf("ResetV1[%d] = %#x, %v, %v", index, capability, status, err)
		}
		if len(driver.scrubRequests) != index+1 {
			t.Fatalf("scrub request count = %d, want %d", len(driver.scrubRequests), index+1)
		}
		request := driver.scrubRequests[index]
		if request.UsedBytes != highWater || request.Capability != oldCapability ||
			request.SuccessorCapability != capability {
			t.Fatalf("scrub request[%d] = %+v, want used high-water %d", index, request, highWater)
		}
		row, ok := runtime.SnapshotV1(capability)
		if !ok || row.BumpBytes != 0 || row.LastScrubbedEpoch != request.PriorEpoch {
			t.Fatalf("post-reset row[%d] = %+v, %v", index, row, ok)
		}
	}
	if status, err = runtime.DropV1(capability, true); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DropV1 = %v, %v", status, err)
	}
	if err := runtime.ValidateV1(); err != nil {
		t.Fatalf("ValidateV1: %v", err)
	}
}

func TestIslandOwnerV1DescriptorAndOwnerIdentityRejectSubstitution(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{}
	runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileNormalV1)
	capability, status, err := runtime.NewV1(1)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	row, ok := runtime.SnapshotV1(capability)
	if !ok {
		t.Fatal("active Island row is unavailable")
	}
	descriptor := runtime.DescriptorV2()
	wantDescriptor, descriptorOK := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		descriptor.ArenaGeneration,
	)
	if descriptor.ResolverClass != runtimeabi.MemoryTypedOwnerResolverIslandV2 ||
		descriptor.ArenaBytes != islandkernel.IslandOwnerArenaBytesV2 ||
		descriptor.RowBytes != islandkernel.IslandOwnerSlotBytesV2 ||
		descriptor.RowCount != islandkernel.IslandOwnerSlotCountV2 ||
		descriptor.StateOffset != 0 || descriptor.GenerationOffset != 8 ||
		descriptor.DomainOffset != 32 || descriptor.AuthorityOffset != 40 ||
		!descriptorOK || descriptor != wantDescriptor {
		t.Fatalf("Island descriptor = %+v", descriptor)
	}
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind:   runtimeabi.MemoryDomainOwnerIslandV2,
		Handle: uint64(row.Ordinal) + 1, Generation: row.LifecycleGeneration,
	}
	snapshot, ok := runtime.OwnerSnapshotV2(owner)
	if !ok || snapshot.Owner != owner ||
		snapshot.Binding.DomainHandle != row.DomainHandle ||
		snapshot.Binding.AllocatorAuthority != row.AllocatorAuthority {
		t.Fatalf("OwnerSnapshotV2 = %+v, %v", snapshot, ok)
	}
	for name, wrong := range map[string]runtimeabi.MemoryDomainOwnerIdentityV1{
		"kind":        {Kind: runtimeabi.MemoryDomainOwnerTaskV2, Handle: owner.Handle, Generation: owner.Generation},
		"zero handle": {Kind: owner.Kind, Handle: 0, Generation: owner.Generation},
		"handle":      {Kind: owner.Kind, Handle: islandkernel.IslandOwnerSlotCountV2 + 1, Generation: owner.Generation},
		"generation":  {Kind: owner.Kind, Handle: owner.Handle, Generation: owner.Generation + 1},
	} {
		if got, resolved := runtime.OwnerSnapshotV2(wrong); resolved ||
			got != (runtimeabi.MemoryTypedOwnerSnapshotV2{}) {
			t.Fatalf("%s substitution resolved as %+v, %v", name, got, resolved)
		}
	}
}

func TestIslandOwnerV1MalformedOpenResultNeverPublishes(t *testing.T) {
	t.Parallel()
	mutations := map[string]func(*islandkernel.IslandOpenResultV1){
		"zero domain": func(result *islandkernel.IslandOpenResultV1) {
			result.Binding.DomainHandle = 0
		},
		"zero authority": func(result *islandkernel.IslandOpenResultV1) {
			result.Binding.AllocatorAuthority = 0
		},
		"unaligned base": func(result *islandkernel.IslandOpenResultV1) {
			result.BackingBase++
		},
		"backing extent": func(result *islandkernel.IslandOpenResultV1) {
			result.BackingBytes++
		},
		"mapped extent": func(result *islandkernel.IslandOpenResultV1) {
			result.MappedBytes += 4096
		},
		"allocation token": func(result *islandkernel.IslandOpenResultV1) {
			result.AllocationToken = 0
		},
		"binding pair index": func(result *islandkernel.IslandOpenResultV1) {
			result.Binding.AllocatorAuthority++
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			driver := &islandOwnerDriverV1{mutateOpen: mutate}
			runtime := newIslandOwnerRuntimeV1ForTest(
				t,
				driver,
				islandkernel.IslandProfileNormalV1,
			)
			capability, status, err := runtime.NewV1(8)
			if err == nil || status != runtimeabi.MemoryRuntimeV2StatusInvalidArgument ||
				capability != 0 {
				t.Fatalf("malformed NewV1 = %#x, %v, %v", capability, status, err)
			}
			counts := runtime.ConservationV1()
			if counts.Active != 0 || counts.Opening != 0 || counts.Closing != 0 {
				t.Fatalf("malformed open published owner: %+v", counts)
			}
			if len(driver.closeRequests) != 1 {
				t.Fatalf("rollback close requests = %d, want 1", len(driver.closeRequests))
			}
			if err := runtime.ValidateV1(); err != nil {
				t.Fatalf("ValidateV1: %v", err)
			}
		})
	}
}

func TestIslandOwnerV1FailureWithNonzeroOpenResultIsIntegrityFailure(t *testing.T) {
	t.Parallel()
	domain, _ := runtimeabi.PackMemoryDomainHandleV2(2, 2)
	authority, _ := runtimeabi.PackMemoryDomainHandleV2(3, 2)
	token, _ := runtimeabi.PackMemoryAllocationTokenV2(1, 1)
	driver := &islandOwnerDriverV1{
		failOpen: runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
		failOpenResult: islandkernel.IslandOpenResultV1{
			Binding: runtimeabi.MemoryDomainBindingV1{
				DomainHandle: domain, AllocatorAuthority: authority,
			},
			BackingBase: 0x1000, BackingBytes: 40,
			AllocationToken: token, MappedBytes: 4096,
		},
	}
	runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileNormalV1)
	capability, status, err := runtime.NewV1(8)
	if err == nil || status != runtimeabi.MemoryRuntimeV2StatusInvalidArgument ||
		capability != 0 {
		t.Fatalf("nonzero failed open = %#x, %v, %v", capability, status, err)
	}
	if len(driver.closeRequests) != 1 {
		t.Fatalf("integrity rollback close requests = %d, want 1", len(driver.closeRequests))
	}
	counts := runtime.ConservationV1()
	if counts.Active != 0 || counts.Opening != 0 || counts.Closing != 0 {
		t.Fatalf("nonzero failed open published owner: %+v", counts)
	}
	if err := runtime.ValidateV1(); err != nil {
		t.Fatalf("ValidateV1: %v", err)
	}
}

func TestIslandOwnerV1DebugRetentionAndGovernorBoundaries(t *testing.T) {
	t.Parallel()
	t.Run("two maximum mappings exceed virtual cap", func(t *testing.T) {
		driver := &islandOwnerDriverV1{}
		runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileDebugV1)
		capability, status, err := runtime.NewV1(islandkernel.IslandCapacityMaxBytesV2)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("first maximum NewV1 = %#x, %v, %v", capability, status, err)
		}
		if second, status, err := runtime.NewV1(islandkernel.IslandCapacityMaxBytesV2); err != nil ||
			status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted ||
			second != 0 {
			t.Fatalf("second maximum NewV1 = %#x, %v, %v", second, status, err)
		}
		if status, err = runtime.DropV1(capability, true); err != nil ||
			status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("debug DropV1 = %v, %v", status, err)
		}
		counts := runtime.ConservationV1()
		if counts.Active != 0 || counts.Retained != 1 ||
			counts.ReservedMappings != 1 || counts.RetainedMappings != 1 ||
			counts.ReservedVirtualBytes != 2_147_487_744 ||
			counts.RetainedVirtualBytes != 2_147_487_744 {
			t.Fatalf("debug conservation = %+v", counts)
		}
		if status, err = runtime.DropV1(capability, true); err != nil ||
			status != runtimeabi.MemoryRuntimeV2StatusStaleHandle {
			t.Fatalf("second retained DropV1 = %v, %v", status, err)
		}
		if err := runtime.ValidateV1(); err != nil {
			t.Fatalf("ValidateV1: %v", err)
		}
	})

	t.Run("mapping 4097 is rejected", func(t *testing.T) {
		driver := &islandOwnerDriverV1{}
		runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileDebugV1)
		capabilities := make(
			[]islandkernel.IslandCapabilityV2,
			islandkernel.IslandDebugMappingCapV1,
		)
		for index := range capabilities {
			capability, status, err := runtime.NewV1(0)
			if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
				t.Fatalf("NewV1[%d] = %#x, %v, %v", index, capability, status, err)
			}
			capabilities[index] = capability
		}
		if capability, status, err := runtime.NewV1(0); err != nil ||
			status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted || capability != 0 {
			t.Fatalf("mapping 4097 = %#x, %v, %v", capability, status, err)
		}
		if status, err := runtime.DropV1(capabilities[0], true); err != nil ||
			status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropV1 = %v, %v", status, err)
		}
		if capability, status, err := runtime.NewV1(0); err != nil ||
			status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted || capability != 0 {
			t.Fatalf("post-retention mapping = %#x, %v, %v", capability, status, err)
		}
		counts := runtime.ConservationV1()
		if counts.Active != uint64(islandkernel.IslandDebugMappingCapV1-1) ||
			counts.Retained != 1 ||
			counts.ReservedMappings != islandkernel.IslandDebugMappingCapV1 ||
			counts.RetainedMappings != 1 {
			t.Fatalf("mapping-cap conservation = %+v", counts)
		}
		if err := runtime.ValidateV1(); err != nil {
			t.Fatalf("ValidateV1: %v", err)
		}
	})
}

func TestIslandOwnerV1DebugCloseRetryPreservesExactIdentity(t *testing.T) {
	t.Parallel()
	driver := &islandOwnerDriverV1{}
	runtime := newIslandOwnerRuntimeV1ForTest(t, driver, islandkernel.IslandProfileDebugV1)
	capability, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	driver.failClose = runtimeabi.MemoryRuntimeV2StatusOSError
	if status, err = runtime.DropV1(capability, true); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusOSError {
		t.Fatalf("failed DropV1 = %v, %v", status, err)
	}
	closing, ok := runtime.ClosingSnapshotV1(capability)
	if !ok || closing.DomainHandle == 0 || closing.AllocatorAuthority == 0 ||
		closing.OperationGate != islandkernel.IslandAdmissionClosedV2 {
		t.Fatalf("closing snapshot = %+v, %v", closing, ok)
	}
	driver.failClose = runtimeabi.MemoryRuntimeV2StatusOK
	if status, err = runtime.RetryDropV1(capability); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("RetryDropV1 = %v, %v", status, err)
	}
	counts := runtime.ConservationV1()
	if counts.Closing != 0 || counts.Retained != 1 ||
		counts.ReservedMappings != 1 || counts.RetainedMappings != 1 {
		t.Fatalf("retry conservation = %+v", counts)
	}
	if err := runtime.ValidateV1(); err != nil {
		t.Fatalf("ValidateV1: %v", err)
	}
}
