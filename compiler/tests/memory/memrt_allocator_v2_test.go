package memory_test

import (
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestAllocatorV2ReturnsExactFortyByteRecordsAndZeroesEveryFailure(t *testing.T) {
	t.Parallel()
	if got := unsafe.Sizeof(runtimeabi.MemoryRawAllocationV1{}); got != 40 {
		t.Fatalf("MemoryRawAllocationV1 size = %d, want 40", got)
	}
	runtime, root := newInitializedAllocatorV2ForTest(t)
	arena := bindOwnerArenaV2ForTest(
		t,
		runtime,
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
	)
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerIslandV2, Handle: 1, Generation: 1,
	}
	beginOwnerV2ForTest(t, arena, owner, runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}, 0, 64)
	binding := openOwnedDomainV2ForTest(
		t, runtime, arena, root, runtimeabi.MemoryDomainIslandV2, owner, 64,
	)

	if got, status := runtime.AllocateV2(0, 16, binding); status != runtimeabi.MemoryRuntimeV2StatusOK ||
		got != (runtimeabi.MemoryRawAllocationV1{}) {
		t.Fatalf("zero request = %#v, %v", got, status)
	}
	for _, row := range []struct {
		name      string
		requested uint64
		alignment uint64
		status    runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{"alignment-zero", 1, 0, runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment},
		{"alignment-too-large", 1, 32, runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment},
		{"alignment-not-power-two", 1, 3, runtimeabi.MemoryRuntimeV2StatusUnsupportedAlignment},
		{"cap-plus-one", 65, 16, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, status := runtime.AllocateV2(
				row.requested, row.alignment, binding,
			)
			if status != row.status || got != (runtimeabi.MemoryRawAllocationV1{}) {
				t.Fatalf("AllocateV2 = %#v, %v; want zero, %v", got, status, row.status)
			}
		})
	}

	allocation, status := runtime.AllocateV2(64, 16, binding)
	if status != runtimeabi.MemoryRuntimeV2StatusOK ||
		allocation.PayloadPtr == 0 || allocation.Token == 0 ||
		allocation.UsableBytes < 64 ||
		allocation.PayloadPtr%16 != 0 ||
		allocation.DomainHandle != binding.DomainHandle ||
		allocation.AllocatorAuthority != binding.AllocatorAuthority {
		t.Fatalf("successful allocation = %#v, %v", allocation, status)
	}
	if got, status := runtime.AllocateV2(1, 1, binding); status != runtimeabi.MemoryRuntimeV2StatusBudgetExceeded ||
		got != (runtimeabi.MemoryRawAllocationV1{}) {
		t.Fatalf("post-cap allocation = %#v, %v", got, status)
	}
	if status := arena.BeginOwnerCloseV2(owner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerCloseV2 status = %v", status)
	}
	if status, err := runtime.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: binding,
		Owner:   owner,
	}); err != nil || status != runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty {
		t.Fatalf("first DomainCloseV2 = %v, %v", status, err)
	}
	if status, err := runtime.DropBeginV2(
		allocation.PayloadPtr,
		allocation.Token,
		binding.DomainHandle,
		binding.AllocatorAuthority,
	); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DropBeginV2 = %v, %v", status, err)
	}
	if status, err := runtime.DropFinishV2(
		allocation.PayloadPtr,
		allocation.Token,
		binding.DomainHandle,
		binding.AllocatorAuthority,
	); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DropFinishV2 = %v, %v", status, err)
	}
	if status, err := runtime.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: binding,
		Owner:   owner,
	}); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("second DomainCloseV2 = %v, %v", status, err)
	}
	if status := arena.FinishOwnerCloseV2(owner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("FinishOwnerCloseV2 status = %v", status)
	}
}
