package runtimeabi

import (
	"bytes"
	"sync"
	"testing"
)

func TestKernelMemrtTypedOwnerDirectoryWireAndControlV2(t *testing.T) {
	if MemoryTypedOwnerDirectoryBytesV2 != 704 ||
		MemoryTypedOwnerDirectoryEntryBytesV2 != 96 ||
		MemoryTypedOwnerDirectoryEntryCountV2 != 6 ||
		MemoryTypedOwnerDirectoryRootOffsetV2 != 12_288 {
		t.Fatal("typed-owner directory constants do not match TD-004-I")
	}
	word, ok := EncodeMemoryTypedOwnerDirectoryControlV2(
		MemoryTypedOwnerDirectoryActiveV2,
		255,
		7,
	)
	if !ok {
		t.Fatal("failed to encode the maximum legal directory operation count")
	}
	state, operations, generation, ok := DecodeMemoryTypedOwnerDirectoryControlV2(word)
	if !ok || state != MemoryTypedOwnerDirectoryActiveV2 || operations != 255 || generation != 7 {
		t.Fatalf("directory control round trip = (%d,%d,%d,%v)", state, operations, generation, ok)
	}
	if _, _, _, ok := DecodeMemoryTypedOwnerDirectoryControlV2(word | 1<<10); ok {
		t.Fatal("directory control accepted a reserved bit")
	}

	directory, err := NewMemoryTypedOwnerDirectoryV2(1)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := directory.SnapshotV2()
	if !snapshot.Active || snapshot.Quiescing || snapshot.Generation != 1 ||
		snapshot.OperationCount != 0 || snapshot.EntryCount != 6 || snapshot.BoundMask != 0 {
		t.Fatalf("initial directory snapshot = %#v", snapshot)
	}
	wire, err := directory.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != MemoryTypedOwnerDirectoryBytesV2 {
		t.Fatalf("directory wire bytes = %d", len(wire))
	}
	if err := ValidateMemoryTypedOwnerDirectoryV2(wire); err != nil {
		t.Fatalf("ValidateMemoryTypedOwnerDirectoryV2: %v", err)
	}
}

func TestKernelMemrtTypedOwnerBindValidatesBeforePublicationV2(t *testing.T) {
	valid, err := NewMemoryTypedOwnerBindDescriptorV2(
		MemoryTypedOwnerResolverRequestV2,
		0x0000_0002_0000_1000,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := NewMemoryTypedOwnerDirectoryV2(1)
	if err != nil {
		t.Fatal(err)
	}
	if status := directory.BindV2(valid, 1); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("BindV2(valid) = %d", status)
	}
	entry, ok := directory.EntrySnapshotV2(MemoryTypedOwnerResolverRequestV2)
	if !ok || entry.State != MemoryTypedOwnerDirectoryEntryActiveV2 ||
		entry.Generation != 1 || entry.Descriptor != valid {
		t.Fatalf("published entry = %#v, %v", entry, ok)
	}
	before, _ := directory.MarshalBinary()
	if status := directory.BindV2(valid, 1); status != MemoryRuntimeV2StatusStaleHandle {
		t.Fatalf("duplicate BindV2 = %d", status)
	}
	after, _ := directory.MarshalBinary()
	if !bytes.Equal(before, after) {
		t.Fatal("duplicate bind mutated the directory")
	}

	mutations := []func(*MemoryTypedOwnerBindDescriptorV2){
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.ABIVersion++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.DescriptorBytes-- },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.OwnerKindMask ^= 1 },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.ArenaBase = 0 },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.ArenaBase++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.ArenaGeneration++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.ArenaBytes++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.RowBytes++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.RowCount++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.StateOffset++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.GenerationOffset++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.DomainOffset++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.AuthorityOffset++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.ResolverProfile++ },
		func(value *MemoryTypedOwnerBindDescriptorV2) { value.LayoutDigest[0] ^= 0xff },
	}
	for index, mutate := range mutations {
		candidate := valid
		mutate(&candidate)
		fresh, err := NewMemoryTypedOwnerDirectoryV2(1)
		if err != nil {
			t.Fatal(err)
		}
		pre, _ := fresh.MarshalBinary()
		if status := fresh.BindV2(candidate, 1); status != MemoryRuntimeV2StatusInvalidArgument {
			t.Fatalf("mutation %d status = %d", index, status)
		}
		post, _ := fresh.MarshalBinary()
		if !bytes.Equal(pre, post) {
			t.Fatalf("mutation %d changed the directory before rejection", index)
		}
	}
}

func TestKernelMemrtOwnerDirectoryOperationLimitAndQuiesceV2(t *testing.T) {
	directory, err := NewMemoryTypedOwnerDirectoryV2(9)
	if err != nil {
		t.Fatal(err)
	}
	operations := make([]*MemoryTypedOwnerDirectoryOperationV2, 0, 255)
	for index := 0; index < 255; index++ {
		operation, status := directory.AcquireOperationV2()
		if status != MemoryRuntimeV2StatusOK {
			t.Fatalf("AcquireOperationV2(%d) = %d", index, status)
		}
		operations = append(operations, operation)
	}
	if operation, status := directory.AcquireOperationV2(); operation != nil ||
		status != MemoryRuntimeV2StatusBusy {
		t.Fatalf("operation 256 = (%#v,%d)", operation, status)
	}
	if status := directory.QuiesceV2(); status != MemoryRuntimeV2StatusBusy {
		t.Fatalf("QuiesceV2 with operations = %d", status)
	}
	for _, operation := range operations {
		if status := operation.ReleaseV2(); status != MemoryRuntimeV2StatusOK {
			t.Fatalf("ReleaseV2 = %d", status)
		}
	}
	if status := directory.QuiesceV2(); status != MemoryRuntimeV2StatusOK {
		t.Fatalf("QuiesceV2 = %d", status)
	}
	if operation, status := directory.AcquireOperationV2(); operation != nil ||
		status != MemoryRuntimeV2StatusShutDown {
		t.Fatalf("post-quiesce operation = (%#v,%d)", operation, status)
	}
}

func TestKernelMemrtOwnerDirectoryBindQuiesceRaceIsLinearizedV2(t *testing.T) {
	descriptor, err := NewMemoryTypedOwnerBindDescriptorV2(
		MemoryTypedOwnerResolverRuntimeV2,
		0x0000_0004_0000_0000,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	for iteration := 0; iteration < 64; iteration++ {
		directory, err := NewMemoryTypedOwnerDirectoryV2(1)
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var bindStatus MemoryRuntimeV2StatusCode
		var quiesceStatus MemoryRuntimeV2StatusCode
		var wait sync.WaitGroup
		wait.Add(2)
		go func() {
			defer wait.Done()
			<-start
			bindStatus = directory.BindV2(descriptor, 1)
		}()
		go func() {
			defer wait.Done()
			<-start
			quiesceStatus = directory.QuiesceV2()
		}()
		close(start)
		wait.Wait()
		if quiesceStatus == MemoryRuntimeV2StatusOK {
			if bindStatus != MemoryRuntimeV2StatusOK &&
				bindStatus != MemoryRuntimeV2StatusShutDown {
				t.Fatalf("bind lost quiesce race with status %d", bindStatus)
			}
		} else if quiesceStatus != MemoryRuntimeV2StatusBusy {
			t.Fatalf("quiesce race status = %d", quiesceStatus)
		}
	}
}
