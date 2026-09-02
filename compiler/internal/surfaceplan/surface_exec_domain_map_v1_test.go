package surfaceplan

import (
	"reflect"
	"testing"
	"unsafe"
)

func TestKernelDomainSurfaceExecMapABIContainsNoMemoryTypedOwnerPairV1(t *testing.T) {
	if got := unsafe.Sizeof(SurfaceExecDomainMapV1{}); got != SurfaceExecDomainMapBytesV1 {
		t.Fatalf("SurfaceExecDomainMapV1 bytes = %d, want %d", got, SurfaceExecDomainMapBytesV1)
	}
	if SurfaceExecDomainMapAlignV1 != 64 || SurfaceExecDomainMapCountV1 != 14 ||
		SurfaceExecDomainMapArenaBytesV1 != 1792 {
		t.Fatalf(
			"map ABI = align %d count %d arena %d",
			SurfaceExecDomainMapAlignV1,
			SurfaceExecDomainMapCountV1,
			SurfaceExecDomainMapArenaBytesV1,
		)
	}
	want := []string{
		"State", "ReservedZero0", "ExecDomainHandle", "SurfaceRuntimeRootGeneration",
		"SurfaceOwnerHandle", "SurfaceOwnerGeneration", "PrivacyDescriptorDigest", "ReservedZero1",
	}
	typeOf := reflect.TypeOf(SurfaceExecDomainMapV1{})
	if typeOf.NumField() != len(want) {
		t.Fatalf("map field count = %d", typeOf.NumField())
	}
	for index, name := range want {
		if got := typeOf.Field(index).Name; got != name {
			t.Fatalf("map field %d = %q, want %q", index, got, name)
		}
	}
}

func TestKernelDomainSurfaceExecMapAuthenticatesOwnerAndOpensKernelOnceV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	memory, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := NewSurfaceKernelDomainV1(64, 11)
	if err != nil {
		t.Fatal(err)
	}
	mapping := NewSurfaceExecDomainMapArenaV1()
	handle, err := mapping.ResolveV1(memory, kernel, 3, registry.Digests[3])
	if err != nil {
		t.Fatal(err)
	}
	if handle == 0 {
		t.Fatal("Kernel returned a zero ExecDomain handle")
	}
	row, err := mapping.RowV1(3)
	if err != nil {
		t.Fatal(err)
	}
	owner := memory.SnapshotV1().Owners[3]
	if row.State != uint32(SurfaceExecDomainMapActiveV1) || row.ExecDomainHandle != handle ||
		row.SurfaceRuntimeRootGeneration != 1 || row.SurfaceOwnerHandle != 4 ||
		row.SurfaceOwnerGeneration != owner.Generation ||
		row.PrivacyDescriptorDigest != registry.Digests[3] {
		t.Fatalf("active map row = %#v", row)
	}
	domain, ok := kernel.DomainSnapshotV1(handle)
	if !ok {
		t.Fatal("opened Kernel domain is absent")
	}
	if domain.Config.Kind != SurfaceExecDomainKindV1 ||
		domain.Config.Flags != SurfaceExecDomainFlagsV1 ||
		domain.Config.MaxInflight != 1 || domain.Config.LaneLimit != 4 ||
		domain.Config.ResourceBudget != SurfaceExecDomainResourceBudgetV1 ||
		domain.Config.OwnerGeneration != 1 || domain.Config.ContractDigest != DescriptorContractDigestV1 {
		t.Fatalf("Surface ExecDomain config = %#v", domain.Config)
	}
	again, err := mapping.ResolveV1(memory, kernel, 3, registry.Digests[3])
	if err != nil || again != handle || kernel.OpenCountV1() != 1 {
		t.Fatalf("second resolve = %x, %v; opens=%d", again, err, kernel.OpenCountV1())
	}
}

func TestKernelDomainSurfaceExecMapRejectsSubstitutionBeforeKernelMutationV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	memory, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := NewSurfaceKernelDomainV1(2, 7)
	if err != nil {
		t.Fatal(err)
	}
	mapping := NewSurfaceExecDomainMapArenaV1()
	if _, err := mapping.ResolveV1(memory, kernel, 0, registry.Digests[1]); err == nil {
		t.Fatal("accepted privacy substitution")
	}
	if kernel.OpenCountV1() != 0 {
		t.Fatal("mutated Kernel before owner authentication")
	}
	row, err := mapping.RowV1(0)
	if err != nil {
		t.Fatal(err)
	}
	if row != (SurfaceExecDomainMapV1{}) {
		t.Fatalf("failed open did not restore canonical EMPTY: %#v", row)
	}
	if _, err := mapping.ResolveV1(
		memory, kernel, SurfaceExecDomainMapCountV1, registry.Digests[0],
	); err == nil {
		t.Fatal("accepted out-of-range map row")
	}
}

func TestKernelDomainSurfaceExecMapShutdownClosesDescendingAndCannotReopenV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	memory, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := NewSurfaceKernelDomainV1(64, 9)
	if err != nil {
		t.Fatal(err)
	}
	mapping := NewSurfaceExecDomainMapArenaV1()
	for ordinal := uint32(0); ordinal < SurfaceExecDomainMapCountV1; ordinal++ {
		if _, err := mapping.ResolveV1(memory, kernel, ordinal, registry.Digests[ordinal]); err != nil {
			t.Fatalf("open %d: %v", ordinal, err)
		}
	}
	if err := mapping.ShutdownV1(kernel); err != nil {
		t.Fatal(err)
	}
	wantClose := make([]uint32, SurfaceExecDomainMapCountV1)
	for index := range wantClose {
		wantClose[index] = uint32(SurfaceExecDomainMapCountV1 - 1 - index)
	}
	if got := kernel.CloseOrdinalsV1(); !reflect.DeepEqual(got, wantClose) {
		t.Fatalf("Kernel domain close order = %v, want %v", got, wantClose)
	}
	for ordinal := uint32(0); ordinal < SurfaceExecDomainMapCountV1; ordinal++ {
		row, rowErr := mapping.RowV1(ordinal)
		if rowErr != nil {
			t.Fatal(rowErr)
		}
		if row.State != uint32(SurfaceExecDomainMapClosedV1) || row.ExecDomainHandle != 0 ||
			row.SurfaceRuntimeRootGeneration != 0 || row.SurfaceOwnerHandle != 0 ||
			row.SurfaceOwnerGeneration != 0 || row.PrivacyDescriptorDigest != ([32]byte{}) {
			t.Fatalf("closed row %d = %#v", ordinal, row)
		}
	}
	if _, err := mapping.ResolveV1(memory, kernel, 0, registry.Digests[0]); err == nil {
		t.Fatal("reopened a CLOSED Surface ExecDomain map row")
	}
}

func TestKernelDomainSurfaceExecMapShutdownIsAtomicWithLiveTicketsV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	memory, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := NewSurfaceKernelDomainV1(2, 13)
	if err != nil {
		t.Fatal(err)
	}
	mapping := NewSurfaceExecDomainMapArenaV1()
	handles := make([]uint64, 2)
	for ordinal := uint32(0); ordinal < 2; ordinal++ {
		handles[ordinal], err = mapping.ResolveV1(memory, kernel, ordinal, registry.Digests[ordinal])
		if err != nil {
			t.Fatalf("open %d: %v", ordinal, err)
		}
	}
	if err := kernel.acquireTicketV1(handles[0]); err != nil {
		t.Fatal(err)
	}
	if err := mapping.ShutdownV1(kernel); err == nil {
		t.Fatal("shut down a Surface map with a live ticket")
	}
	if got := kernel.CloseOrdinalsV1(); len(got) != 0 {
		t.Fatalf("partial shutdown closed ordinals %v", got)
	}
	for ordinal, handle := range handles {
		row, rowErr := mapping.RowV1(uint32(ordinal))
		domain, ok := kernel.DomainSnapshotV1(handle)
		if rowErr != nil || !ok || row.State != uint32(SurfaceExecDomainMapActiveV1) ||
			domain.State != SurfaceKernelDomainOpenV1 {
			t.Fatalf("shutdown failure mutated ordinal %d: row=%#v domain=%#v", ordinal, row, domain)
		}
	}
	if err := kernel.releaseTicketV1(handles[0]); err != nil {
		t.Fatal(err)
	}
	if err := mapping.ShutdownV1(kernel); err != nil {
		t.Fatal(err)
	}
	if got, want := kernel.CloseOrdinalsV1(), []uint32{1, 0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("retry close order = %v, want %v", got, want)
	}
}
