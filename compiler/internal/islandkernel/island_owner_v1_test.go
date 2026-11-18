package islandkernel

import (
	"math"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandOwnerSlotV2MatchesTD004ILayout(t *testing.T) {
	var row IslandOwnerSlotV2
	if got := unsafe.Sizeof(row); got != IslandOwnerSlotBytesV2 {
		t.Fatalf("IslandOwnerSlotV2 size = %d, want %d", got, IslandOwnerSlotBytesV2)
	}
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"state", unsafe.Offsetof(row.state), 0},
		{"ordinal", unsafe.Offsetof(row.ordinal), 4},
		{"lifecycle_generation", unsafe.Offsetof(row.lifecycleGeneration), 8},
		{"capability_epoch", unsafe.Offsetof(row.capabilityEpoch), 16},
		{"capacity_bytes", unsafe.Offsetof(row.capacityBytes), 24},
		{"domain_handle", unsafe.Offsetof(row.domainHandle), 32},
		{"allocator_authority", unsafe.Offsetof(row.allocatorAuthority), 40},
		{"backing_base", unsafe.Offsetof(row.backingBase), 48},
		{"backing_bytes", unsafe.Offsetof(row.backingBytes), 56},
		{"allocation_token", unsafe.Offsetof(row.allocationToken), 64},
		{"bump_bytes", unsafe.Offsetof(row.bumpBytes), 72},
		{"operation_gate", unsafe.Offsetof(row.operationGate), 80},
		{"active_header_bytes", unsafe.Offsetof(row.activeHeaderBytes), 88},
		{"backing_flags", unsafe.Offsetof(row.backingFlags), 92},
		{"free_next", unsafe.Offsetof(row.freeNextOrdinalPlusOne), 96},
		{"reserved_zero", unsafe.Offsetof(row.reservedZero0), 100},
		{"retention_sequence", unsafe.Offsetof(row.debugRetentionSequence), 104},
		{"mapped_bytes", unsafe.Offsetof(row.mappedBytes), 112},
		{"last_scrubbed_epoch", unsafe.Offsetof(row.lastScrubbedEpoch), 120},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s offset = %d, want %d", check.name, check.got, check.want)
		}
	}
	if IslandOwnerSlotCountV2*IslandOwnerSlotBytesV2 != IslandOwnerArenaBytesV2 {
		t.Fatalf("owner arena extent is not exactly %d bytes", IslandOwnerArenaBytesV2)
	}
}

func TestIslandCapabilityV2RejectsZeroAndNeverWrapsEpoch(t *testing.T) {
	capability, err := EncodeIslandCapabilityV2(65_535, IslandCapabilityEpochMaxV2)
	if err != nil {
		t.Fatalf("EncodeIslandCapabilityV2: %v", err)
	}
	ordinal, epoch, err := DecodeIslandCapabilityV2(capability)
	if err != nil || ordinal != 65_535 || epoch != IslandCapabilityEpochMaxV2 {
		t.Fatalf("DecodeIslandCapabilityV2 = %d, %d, %v", ordinal, epoch, err)
	}
	for _, input := range []IslandCapabilityV2{0, IslandCapabilityV2(65_535)} {
		if _, _, err := DecodeIslandCapabilityV2(input); err == nil {
			t.Fatalf("DecodeIslandCapabilityV2(%#x) accepted malformed token", input)
		}
	}
	if _, err := EncodeIslandCapabilityV2(65_536, 1); err == nil {
		t.Fatal("EncodeIslandCapabilityV2 accepted slot 65,537")
	}
	if _, ok := NextIslandCapabilityEpochV2(IslandCapabilityEpochMaxV2); ok {
		t.Fatal("capability epoch wrapped")
	}
	if _, ok := NextIslandLifecycleGenerationV2(math.MaxUint64); ok {
		t.Fatal("lifecycle generation wrapped")
	}
}

func TestIslandOperationGateRejectsOverflowAndClosedRelease(t *testing.T) {
	var gate islandOperationGateV2
	gate.word.Store(IslandOperationPinMaxV2)
	if status := gate.acquire(); status != islandGateResourceExhaustedV2 {
		t.Fatalf("acquire at pin cap = %v", status)
	}
	if got := gate.word.Load(); got != IslandOperationPinMaxV2 {
		t.Fatalf("failed acquire mutated gate to %#x", got)
	}
	gate.word.Store(IslandAdmissionClosedV2)
	if status := gate.release(); status != islandGateCorruptV2 {
		t.Fatalf("release closed gate = %v", status)
	}
	if got := gate.word.Load(); got != IslandAdmissionClosedV2 {
		t.Fatalf("closed release mutated gate to %#x", got)
	}
	gate.word.Store(IslandOperationPinMaxV2 + 1)
	if status := gate.acquire(); status != islandGateCorruptV2 {
		t.Fatalf("acquire above pin cap = %v", status)
	}
	if got := gate.word.Load(); got != IslandOperationPinMaxV2+1 {
		t.Fatalf("corrupt acquire mutated gate to %#x", got)
	}
}

func TestIslandOperationGateContentionReleasesOnlyOwnedPin(t *testing.T) {
	var gate islandOperationGateV2
	gate.word.Store(2)
	if status := gate.promoteExclusive(); status != islandGateBusyV2 {
		t.Fatalf("promoteExclusive with a competing pin = %v", status)
	}
	if got := gate.word.Load(); got != 1 {
		t.Fatalf("contended promotion left gate at %d, want one competing pin", got)
	}
	if status := gate.release(); status != islandGateOKV2 {
		t.Fatalf("release competing pin = %v", status)
	}
	if got := gate.word.Load(); got != 0 {
		t.Fatalf("released gate = %d, want 0", got)
	}
}

type islandOwnerLayoutTestDriverV1 struct{}

func (islandOwnerLayoutTestDriverV1) OpenIslandV1(
	IslandOpenRequestV1,
) (IslandOpenResultV1, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	return IslandOpenResultV1{}, runtimeabi.MemoryRuntimeV2StatusOSError, nil
}

func (islandOwnerLayoutTestDriverV1) ScrubIslandV1(IslandScrubRequestV1) error {
	return nil
}

func (islandOwnerLayoutTestDriverV1) CloseIslandV1(
	IslandCloseRequestV1,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	return runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func TestIslandOwnerRowReuseRetiresExhaustedIdentity(t *testing.T) {
	newRuntime := func(t *testing.T) *IslandOwnerRuntimeV1 {
		t.Helper()
		runtime, err := NewIslandOwnerRuntimeV1(
			1,
			runtimeabi.MemoryDomainBindingV1{
				DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
				AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
			},
			islandOwnerLayoutTestDriverV1{},
			IslandProfileNormalV1,
		)
		if err != nil {
			t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
		}
		return runtime
	}

	tests := []struct {
		name   string
		poison func(*IslandOwnerSlotV2)
	}{
		{
			name: "lifecycle generation",
			poison: func(row *IslandOwnerSlotV2) {
				row.lifecycleGeneration.Store(math.MaxUint64)
			},
		},
		{
			name: "capability epoch",
			poison: func(row *IslandOwnerSlotV2) {
				row.capabilityEpoch.Store(IslandCapabilityEpochMaxV2)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runtime := newRuntime(t)
			ordinal, exhausted, generation, epoch, ok := runtime.reserveRowLocked()
			if !ok || ordinal != 0 || exhausted != &runtime.rows[0] ||
				generation != 1 || epoch != 1 {
				t.Fatalf(
					"initial reserveRowLocked = %d, %p, %d, %d, %v",
					ordinal,
					exhausted,
					generation,
					epoch,
					ok,
				)
			}
			test.poison(exhausted)
			runtime.publishFreeOrRetiredLocked(exhausted)
			if state := IslandOwnerStateV2(exhausted.state.Load()); state != IslandOwnerRetiredV2 {
				t.Fatalf("exhausted row state = %v, want RETIRED", state)
			}
			if gate := exhausted.operationGate.word.Load(); gate != IslandAdmissionClosedV2 {
				t.Fatalf("retired row gate = %#x", gate)
			}

			ordinal, row, generation, epoch, ok := runtime.reserveRowLocked()
			if !ok || ordinal != 1 || row != &runtime.rows[1] ||
				generation != 1 || epoch != 1 {
				t.Fatalf(
					"reserveRowLocked = %d, %p, %d, %d, %v",
					ordinal,
					row,
					generation,
					epoch,
					ok,
				)
			}
		})
	}
}

func TestIslandOwnerTransactionsDoNotWrapExhaustedIdentity(t *testing.T) {
	t.Run("reset epoch", func(t *testing.T) {
		driver := &islandOwnerRetentionTestDriverV1{}
		runtime, err := NewIslandOwnerRuntimeV1(
			1,
			runtimeabi.MemoryDomainBindingV1{
				DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
				AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
			},
			driver,
			IslandProfileNormalV1,
		)
		if err != nil {
			t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
		}
		capability, status, err := runtime.NewV1(8)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
		}
		ordinal, _, err := DecodeIslandCapabilityV2(capability)
		if err != nil {
			t.Fatalf("DecodeIslandCapabilityV2: %v", err)
		}
		row := &runtime.rows[ordinal]
		row.capabilityEpoch.Store(IslandCapabilityEpochMaxV2)
		exhaustedCapability, err := EncodeIslandCapabilityV2(
			ordinal,
			IslandCapabilityEpochMaxV2,
		)
		if err != nil {
			t.Fatalf("EncodeIslandCapabilityV2: %v", err)
		}
		before := islandOwnerSnapshotV1(row)

		successor, status, err := runtime.ResetV1(exhaustedCapability, true)
		fatal, fatalOK := err.(*IslandRuntimeFatalErrorV1)
		if successor != 0 || status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted ||
			!fatalOK || fatal.Code != "island_reset_epoch_exhausted" {
			t.Fatalf("ResetV1 at epoch max = %#x, %v, %v", successor, status, err)
		}
		if after := islandOwnerSnapshotV1(row); after != before {
			t.Fatalf("epoch exhaustion mutated row: before=%+v after=%+v", before, after)
		}
		if driver.scrubCalls != 0 {
			t.Fatalf("epoch exhaustion scrub calls = %d, want 0", driver.scrubCalls)
		}
	})

	t.Run("close generation", func(t *testing.T) {
		driver := &islandOwnerRetentionTestDriverV1{}
		runtime, err := NewIslandOwnerRuntimeV1(
			1,
			runtimeabi.MemoryDomainBindingV1{
				DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
				AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
			},
			driver,
			IslandProfileNormalV1,
		)
		if err != nil {
			t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
		}
		capability, status, err := runtime.NewV1(8)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
		}
		ordinal, _, err := DecodeIslandCapabilityV2(capability)
		if err != nil {
			t.Fatalf("DecodeIslandCapabilityV2: %v", err)
		}
		row := &runtime.rows[ordinal]
		row.lifecycleGeneration.Store(math.MaxUint64)

		status, err = runtime.DropV1(capability, true)
		if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropV1 at generation max = %v, %v", status, err)
		}
		if state := IslandOwnerStateV2(row.state.Load()); state != IslandOwnerRetiredV2 {
			t.Fatalf("generation-exhausted row state = %v, want RETIRED", state)
		}
		if generation := row.lifecycleGeneration.Load(); generation != math.MaxUint64 {
			t.Fatalf("retired generation = %d, want max", generation)
		}
		if gate := row.operationGate.word.Load(); gate != IslandAdmissionClosedV2 {
			t.Fatalf("retired gate = %#x, want closed", gate)
		}
		if counts := runtime.ConservationV1(); counts.Retired != 1 || counts.Active != 0 {
			t.Fatalf("generation exhaustion conservation = %+v", counts)
		}
		if err := runtime.ValidateV1(); err != nil {
			t.Fatalf("ValidateV1: %v", err)
		}
	})
}

func TestIslandOwnerSlotExhaustionPrecedesDebugGovernorMutation(t *testing.T) {
	runtime, err := NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		islandOwnerLayoutTestDriverV1{},
		IslandProfileDebugV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	for runtime.freeHead != islandOwnerInvalidFreeOrdinalV2 {
		_, _, _, _, ok := runtime.reserveRowLocked()
		if !ok {
			t.Fatal("reserveRowLocked exhausted before the final owner row")
		}
	}
	runtime.reservedMappings = IslandDebugMappingCapV1
	runtime.reservedVirtualBytes = IslandDebugVirtualCapBytesV1

	capability, status, err := runtime.NewV1(0)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted ||
		capability != 0 {
		t.Fatalf("NewV1 after row exhaustion = %#x, %v, %v", capability, status, err)
	}
	if runtime.reservedMappings != IslandDebugMappingCapV1 ||
		runtime.reservedVirtualBytes != IslandDebugVirtualCapBytesV1 {
		t.Fatalf(
			"row exhaustion mutated debug governor to %d mappings and %d bytes",
			runtime.reservedMappings,
			runtime.reservedVirtualBytes,
		)
	}
}

type islandOwnerRetentionTestDriverV1 struct {
	scrubCalls int
	closeCalls int
	scrubHook  func(IslandScrubRequestV1)
}

func (*islandOwnerRetentionTestDriverV1) OpenIslandV1(
	request IslandOpenRequestV1,
) (IslandOpenResultV1, runtimeabi.MemoryRuntimeV2StatusCode, error) {
	domain, _ := runtimeabi.PackMemoryDomainHandleV2(2, 2)
	authority, _ := runtimeabi.PackMemoryDomainHandleV2(3, 2)
	token, _ := runtimeabi.PackMemoryAllocationTokenV2(1, 1)
	backing := request.CapacityBytes + uint64(request.HeaderBytes)
	mapped := (backing + 4095) &^ uint64(4095)
	return IslandOpenResultV1{
		Binding: runtimeabi.MemoryDomainBindingV1{
			DomainHandle: domain, AllocatorAuthority: authority,
		},
		BackingBase: 0x1000, BackingBytes: backing,
		AllocationToken: token, MappedBytes: mapped,
	}, runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func (driver *islandOwnerRetentionTestDriverV1) ScrubIslandV1(
	request IslandScrubRequestV1,
) error {
	driver.scrubCalls++
	if driver.scrubHook != nil {
		driver.scrubHook(request)
	}
	return nil
}

func (driver *islandOwnerRetentionTestDriverV1) CloseIslandV1(
	IslandCloseRequestV1,
) (runtimeabi.MemoryRuntimeV2StatusCode, error) {
	driver.closeCalls++
	return runtimeabi.MemoryRuntimeV2StatusOK, nil
}

func TestIslandDebugRetentionSequenceExhaustionPrecedesProviderClose(t *testing.T) {
	driver := &islandOwnerRetentionTestDriverV1{}
	runtime, err := NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		IslandProfileDebugV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	capability, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	runtime.retentionSequence = math.MaxUint64
	status, err = runtime.DropV1(capability, true)
	if err == nil || status != runtimeabi.MemoryRuntimeV2StatusOSError {
		t.Fatalf("DropV1 at retention exhaustion = %v, %v", status, err)
	}
	if driver.closeCalls != 0 {
		t.Fatalf("provider close calls = %d, want 0", driver.closeCalls)
	}
	row, ok := runtime.ClosingSnapshotV1(capability)
	if !ok || row.State != IslandOwnerClosingV2 ||
		row.OperationGate != IslandAdmissionClosedV2 {
		t.Fatalf("exhausted close row = %+v, %v", row, ok)
	}
	if err := runtime.ValidateV1(); err != nil {
		t.Fatalf("ValidateV1: %v", err)
	}
}

func TestIslandOwnerNormalClosePublishesFutureIdentityBeforeFree(t *testing.T) {
	driver := &islandOwnerRetentionTestDriverV1{}
	runtime, err := NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	first, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", first, status, err)
	}
	ordinal, firstEpoch, err := DecodeIslandCapabilityV2(first)
	if err != nil {
		t.Fatalf("DecodeIslandCapabilityV2: %v", err)
	}
	firstGeneration := runtime.rows[ordinal].lifecycleGeneration.Load()
	if status, err = runtime.DropV1(first, true); err != nil ||
		status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DropV1 = %v, %v", status, err)
	}
	row := &runtime.rows[ordinal]
	if state := IslandOwnerStateV2(row.state.Load()); state != IslandOwnerFreeV2 {
		t.Fatalf("closed row state = %v, want FREE", state)
	}
	if got := row.lifecycleGeneration.Load(); got != firstGeneration+1 {
		t.Fatalf("FREE lifecycle generation = %d, want %d", got, firstGeneration+1)
	}
	if got := row.capabilityEpoch.Load(); got != firstEpoch+1 {
		t.Fatalf("FREE capability epoch = %d, want %d", got, firstEpoch+1)
	}
	second, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("second NewV1 = %#x, %v, %v", second, status, err)
	}
	secondOrdinal, secondEpoch, err := DecodeIslandCapabilityV2(second)
	if err != nil || secondOrdinal != ordinal || secondEpoch != firstEpoch+1 {
		t.Fatalf(
			"second capability = ordinal %d epoch %d error %v",
			secondOrdinal,
			secondEpoch,
			err,
		)
	}
	if got := runtime.rows[ordinal].lifecycleGeneration.Load(); got != firstGeneration+1 {
		t.Fatalf("second lifecycle generation = %d, want %d", got, firstGeneration+1)
	}
}

func TestIslandOwnerConsumingContentionIsFatalBeforeMutation(t *testing.T) {
	for _, operation := range []string{"reset", "drop"} {
		t.Run(operation, func(t *testing.T) {
			driver := &islandOwnerRetentionTestDriverV1{}
			runtime, err := NewIslandOwnerRuntimeV1(
				1,
				runtimeabi.MemoryDomainBindingV1{
					DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
					AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
				},
				driver,
				IslandProfileNormalV1,
			)
			if err != nil {
				t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
			}
			capability, status, err := runtime.NewV1(8)
			if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
				t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
			}
			ordinal, _, err := DecodeIslandCapabilityV2(capability)
			if err != nil {
				t.Fatalf("DecodeIslandCapabilityV2: %v", err)
			}
			row := &runtime.rows[ordinal]
			before := islandOwnerSnapshotV1(row)
			row.operationGate.word.Store(1) // one competing pin
			switch operation {
			case "reset":
				_, status, err = runtime.ResetV1(capability, true)
			case "drop":
				status, err = runtime.DropV1(capability, true)
			}
			if err == nil || status != runtimeabi.MemoryRuntimeV2StatusBusy {
				t.Fatalf("contended %s = %v, %v", operation, status, err)
			}
			after := islandOwnerSnapshotV1(row)
			if after.State != IslandOwnerActiveV2 || after.BumpBytes != before.BumpBytes ||
				after.CapabilityEpoch != before.CapabilityEpoch || after.OperationGate != 1 {
				t.Fatalf("contended %s mutated row: before=%+v after=%+v", operation, before, after)
			}
			if driver.scrubCalls != 0 || driver.closeCalls != 0 {
				t.Fatalf(
					"contended %s called provider: scrub=%d close=%d",
					operation,
					driver.scrubCalls,
					driver.closeCalls,
				)
			}
		})
	}
}

func TestIslandOwnerMovePinExhaustionDoesNotMutateIdentity(t *testing.T) {
	driver := &islandOwnerRetentionTestDriverV1{}
	runtime, err := NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	capability, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	ordinal, _, err := DecodeIslandCapabilityV2(capability)
	if err != nil {
		t.Fatalf("DecodeIslandCapabilityV2: %v", err)
	}
	row := &runtime.rows[ordinal]
	row.operationGate.word.Store(IslandOperationPinMaxV2)
	before := islandOwnerSnapshotV1(row)

	moved, status := runtime.MoveV1(capability, true)
	if moved != 0 || status != runtimeabi.MemoryRuntimeV2StatusResourceExhausted {
		t.Fatalf("MoveV1 at pin cap = %#x, %v", moved, status)
	}
	if after := islandOwnerSnapshotV1(row); after != before {
		t.Fatalf("MoveV1 at pin cap mutated row: before=%+v after=%+v", before, after)
	}
}

func TestIslandOwnerResetPublishesOnlyTheCurrentToken(t *testing.T) {
	driver := &islandOwnerRetentionTestDriverV1{}
	runtime, err := NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	oldCapability, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", oldCapability, status, err)
	}
	if _, ok := runtime.SnapshotV1(oldCapability); !ok {
		t.Fatal("current token did not resolve before reset")
	}
	ordinal, oldEpoch, err := DecodeIslandCapabilityV2(oldCapability)
	if err != nil {
		t.Fatalf("DecodeIslandCapabilityV2: %v", err)
	}
	duringReset := false
	driver.scrubHook = func(request IslandScrubRequestV1) {
		duringReset = true
		row := &runtime.rows[ordinal]
		if state := IslandOwnerStateV2(row.state.Load()); state != IslandOwnerResettingV2 {
			t.Fatalf("state during scrub = %v, want RESETTING", state)
		}
		if gate := row.operationGate.word.Load(); gate != IslandAdmissionClosedV2 {
			t.Fatalf("gate during scrub = %#x, want closed", gate)
		}
		if epoch := row.capabilityEpoch.Load(); epoch != oldEpoch {
			t.Fatalf("epoch during scrub = %d, want old epoch %d", epoch, oldEpoch)
		}
		_, successorEpoch, decodeErr := DecodeIslandCapabilityV2(request.SuccessorCapability)
		if decodeErr != nil || successorEpoch != oldEpoch+1 {
			t.Fatalf("successor during scrub = %#x, %v", request.SuccessorCapability, decodeErr)
		}
		for name, candidate := range map[string]IslandCapabilityV2{
			"old":       oldCapability,
			"successor": request.SuccessorCapability,
		} {
			resolved, resolveStatus, resolveErr := runtime.acquireActiveRowLocked(candidate)
			if resolved != nil || resolveStatus != runtimeabi.MemoryRuntimeV2StatusStaleHandle ||
				resolveErr != nil {
				t.Fatalf(
					"%s token resolved during RESETTING: row=%p status=%v error=%v",
					name,
					resolved,
					resolveStatus,
					resolveErr,
				)
			}
		}
	}

	successor, status, err := runtime.ResetV1(oldCapability, true)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK || successor == 0 {
		t.Fatalf("ResetV1 = %#x, %v, %v", successor, status, err)
	}
	if !duringReset {
		t.Fatal("reset did not enter the scrub transaction")
	}
	if _, ok := runtime.SnapshotV1(oldCapability); ok {
		t.Fatal("old token resolved after successor publication")
	}
	if _, ok := runtime.SnapshotV1(successor); !ok {
		t.Fatal("successor token did not resolve after ACTIVE publication")
	}
}

func TestIslandOwnerCompleteIdentityCorruptionRejectsBeforeAllocation(t *testing.T) {
	driver := &islandOwnerRetentionTestDriverV1{}
	runtime, err := NewIslandOwnerRuntimeV1(
		1,
		runtimeabi.MemoryDomainBindingV1{
			DomainHandle:       runtimeabi.MemoryProcessRootDomainHandleV2,
			AllocatorAuthority: runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		},
		driver,
		IslandProfileNormalV1,
	)
	if err != nil {
		t.Fatalf("NewIslandOwnerRuntimeV1: %v", err)
	}
	capability, status, err := runtime.NewV1(8)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("NewV1 = %#x, %v, %v", capability, status, err)
	}
	ordinal, _, err := DecodeIslandCapabilityV2(capability)
	if err != nil {
		t.Fatalf("DecodeIslandCapabilityV2: %v", err)
	}
	row := &runtime.rows[ordinal]
	row.backingBytes++
	allocation, status, err := runtime.MakeV1(capability, 1, 1)
	if err == nil || status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch ||
		allocation != (IslandAllocationV1{}) {
		t.Fatalf("MakeV1 after extent corruption = %+v, %v, %v", allocation, status, err)
	}
	if got := row.bumpBytes.Load(); got != 0 {
		t.Fatalf("corrupt make advanced bump to %d", got)
	}
}

func TestTransferRegionsV2MatchesNativeArgumentStatuses(t *testing.T) {
	runtime := runtimeabi.NewMemoryAllocatorV2()
	root, status := runtime.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("InitV2 status = %v", status)
	}
	allocation, status := runtime.AllocateV2(5, 8, root)
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("AllocateV2 status = %v", status)
	}
	entry := runtimeabi.MemoryMoveEntryV2{
		Pointer: allocation.PayloadPtr, Token: allocation.Token,
		SourceDomain: root.DomainHandle, SourceAuthority: root.AllocatorAuthority,
	}
	tooMany := make([]runtimeabi.MemoryMoveEntryV2, RegionTransferMaxEntriesV2+1)
	for index := range tooMany {
		tooMany[index] = entry
	}
	request := func(
		entries []runtimeabi.MemoryMoveEntryV2,
		destination runtimeabi.MemoryDomainBindingV1,
		kind runtimeabi.MemoryTransferKindV2,
		logical uint64,
		borrowsClosed bool,
	) RegionTransferRequestV2 {
		return RegionTransferRequestV2{
			Entries: entries, Destination: destination, TransferKind: kind,
			LogicalBytes: logical, CompilerBorrowsClosed: borrowsClosed,
		}
	}
	actor := runtimeabi.MemoryTransferActorMessageV2
	unbound := runtimeabi.MemoryDomainBindingV1{DomainHandle: root.DomainHandle}
	one := []runtimeabi.MemoryMoveEntryV2{entry}
	tests := []struct {
		name    string
		runtime *runtimeabi.MemoryAllocatorV2
		request RegionTransferRequestV2
		want    runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{"nil runtime", nil, request(one, root, actor, 5, true),
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"257 entries", runtime, request(tooMany, root, actor, 0, true),
			runtimeabi.MemoryRuntimeV2StatusResourceExhausted},
		{"257 entries with live borrow", runtime, request(tooMany, root, actor, 0, false),
			runtimeabi.MemoryRuntimeV2StatusResourceExhausted},
		{"257 entries invalid kind first", runtime,
			request(tooMany, root, runtimeabi.MemoryTransferInvalidV2, 0, true),
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"257 entries zero authority first", runtime, request(tooMany, unbound, actor, 0, true),
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"live compiler borrow", runtime, request(one, root, actor, 5, false),
			runtimeabi.MemoryRuntimeV2StatusBusy},
		{"invalid kind", runtime, request(one, root, runtimeabi.MemoryTransferInvalidV2, 5, true),
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"logical sum mismatch", runtime, request(one, root, actor, 6, true),
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"same domain", runtime, request(one, root, actor, 5, true),
			runtimeabi.MemoryRuntimeV2StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, err := TransferRegionsV2(test.runtime, test.request)
			if err != nil || status != test.want {
				t.Fatalf("TransferRegionsV2 = %v, %v; want %v", status, err, test.want)
			}
			snapshot, ok := runtime.AllocationSnapshotV2(allocation.PayloadPtr, allocation.Token)
			if !ok || snapshot != allocation {
				t.Fatalf("transfer mutated allocation: %+v, %v", snapshot, ok)
			}
		})
	}
}
