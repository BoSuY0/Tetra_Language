package runtimeabi

import "testing"

func FuzzMemoryAllocationLifecycle(f *testing.F) {
	f.Add([]byte{1, 16, 2, 1, 0, 0, 5, 3})
	f.Add([]byte{0, 16, 255, 16, 1, 32})
	f.Fuzz(func(t *testing.T, operations []byte) {
		allocator := NewMemoryAllocatorV2()
		root, status := allocator.InitV2()
		if status != MemoryRuntimeV2StatusOK {
			t.Fatalf("initialize: %v", status)
		}
		var live []MemoryRawAllocationV1
		drop := func(allocation MemoryRawAllocationV1) {
			ptr, token := allocation.PayloadPtr, allocation.Token
			if status, err := allocator.DropBeginV2(
				ptr, token, root.DomainHandle, root.AllocatorAuthority,
			); err != nil || status != MemoryRuntimeV2StatusOK {
				t.Fatalf("begin drop: %v, %v", status, err)
			}
			if status, err := allocator.DropFinishV2(
				ptr, token, root.DomainHandle, root.AllocatorAuthority,
			); err != nil || status != MemoryRuntimeV2StatusOK {
				t.Fatalf("finish drop: %v, %v", status, err)
			}
		}
		for i := 0; i+1 < min(128, len(operations)); i += 2 {
			size := uint64(operations[i])
			alignment := uint64(operations[i+1]) % 33
			if size == 0 && len(live) > 0 {
				last := len(live) - 1
				drop(live[last])
				live = live[:last]
				continue
			}
			allocation, status := allocator.AllocateV2(size, alignment, root)
			if status != MemoryRuntimeV2StatusOK || size == 0 {
				if allocation != (MemoryRawAllocationV1{}) {
					t.Fatal("a request without storage returned an allocation")
				}
				continue
			}
			if alignment == 0 || allocation.PayloadPtr == 0 || allocation.Token == 0 ||
				allocation.UsableBytes < size || allocation.PayloadPtr%alignment != 0 {
				t.Fatalf("invalid successful allocation: %#v", allocation)
			}
			for _, other := range live {
				if other.PayloadPtr == allocation.PayloadPtr || other.Token == allocation.Token {
					t.Fatal("a live allocation identity was reused")
				}
			}
			live = append(live, allocation)
		}
		for _, allocation := range live {
			drop(allocation)
		}
		state, ok := allocator.DomainSnapshotV2(root)
		if !ok || state.LiveBlocks != 0 || state.LiveLogicalBytes != 0 ||
			state.OperationPins != 0 {
			t.Fatalf("allocation authority did not return to its empty state: %#v", state)
		}
	})
}
