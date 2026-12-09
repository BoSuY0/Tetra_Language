package runtimeabi

import "unsafe"

func (runtime *MemoryAllocatorV2) WriteAllocationV2(
	record MemoryRawAllocationV1,
	offset uint64,
	data []byte,
) MemoryRuntimeV2StatusCode {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status
	}
	allocation, status := runtime.allocationForAccessLockedV2(record, false)
	if status != MemoryRuntimeV2StatusOK {
		return status
	}
	start, end, status := allocationStorageRangeV2(allocation, offset, uint64(len(data)))
	if status != MemoryRuntimeV2StatusOK {
		return status
	}
	copy(allocation.storage[start:end], data)
	return MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) ReadAllocationV2(
	record MemoryRawAllocationV1,
	offset uint64,
	bytes uint64,
) ([]byte, MemoryRuntimeV2StatusCode) {
	if runtime == nil {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	allocation, status := runtime.allocationForAccessLockedV2(record, false)
	if status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	start, end, status := allocationStorageRangeV2(allocation, offset, bytes)
	if status != MemoryRuntimeV2StatusOK {
		return nil, status
	}
	out := make([]byte, end-start)
	copy(out, allocation.storage[start:end])
	return out, MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) ZeroDroppingAllocationV2(
	record MemoryRawAllocationV1,
	bytes uint64,
) MemoryRuntimeV2StatusCode {
	return runtime.ZeroDroppingAllocationRangeV2(record, 0, bytes)
}

func (runtime *MemoryAllocatorV2) ZeroDroppingAllocationRangeV2(
	record MemoryRawAllocationV1,
	offset uint64,
	bytes uint64,
) MemoryRuntimeV2StatusCode {
	if runtime == nil {
		return MemoryRuntimeV2StatusInvalidArgument
	}
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	if status := runtime.lifecycleStatusLocked(); status != MemoryRuntimeV2StatusOK {
		return status
	}
	allocation, status := runtime.allocationForAccessLockedV2(record, true)
	if status != MemoryRuntimeV2StatusOK {
		return status
	}
	start, end, status := allocationStorageRangeV2(allocation, offset, bytes)
	if status != MemoryRuntimeV2StatusOK {
		return status
	}
	for index := start; index < end; index++ {
		allocation.storage[index] = 0
	}
	return MemoryRuntimeV2StatusOK
}

func (runtime *MemoryAllocatorV2) allocationForAccessLockedV2(
	record MemoryRawAllocationV1,
	dropping bool,
) (*memoryAllocationRuntimeV2, MemoryRuntimeV2StatusCode) {
	if err := ValidateMemoryAllocationIdentityV2(record.PayloadPtr, record.Token); err != nil ||
		record.DomainHandle == 0 || record.AllocatorAuthority == 0 {
		return nil, MemoryRuntimeV2StatusInvalidArgument
	}
	allocation := runtime.allocations[memoryAllocationIdentityV2{
		pointer: record.PayloadPtr,
		token:   record.Token,
	}]
	if allocation == nil {
		return nil, MemoryRuntimeV2StatusStaleHandle
	}
	wantState := memoryAllocationLiveV2
	if dropping {
		wantState = memoryAllocationDroppingV2
	}
	if allocation.state != wantState || allocation.record != record {
		return nil, MemoryRuntimeV2StatusDomainMismatch
	}
	return allocation, MemoryRuntimeV2StatusOK
}

func allocationStorageRangeV2(
	allocation *memoryAllocationRuntimeV2,
	offset uint64,
	bytes uint64,
) (int, int, MemoryRuntimeV2StatusCode) {
	if allocation == nil || len(allocation.storage) == 0 ||
		offset > allocation.requested || bytes > allocation.requested-offset {
		return 0, 0, MemoryRuntimeV2StatusInvalidArgument
	}
	base := uint64(uintptr(unsafe.Pointer(&allocation.storage[0])))
	if allocation.record.PayloadPtr < base {
		return 0, 0, MemoryRuntimeV2StatusDomainMismatch
	}
	payloadOffset := allocation.record.PayloadPtr - base
	if payloadOffset > uint64(len(allocation.storage)) ||
		offset > uint64(len(allocation.storage))-payloadOffset ||
		bytes > uint64(len(allocation.storage))-payloadOffset-offset {
		return 0, 0, MemoryRuntimeV2StatusDomainMismatch
	}
	start := int(payloadOffset + offset)
	return start, start + int(bytes), MemoryRuntimeV2StatusOK
}
