package runtimeabi_test

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestMemrtBindingTypedOwnerArenaExtentsAndDirectoryPublication(t *testing.T) {
	wants := []struct {
		class      runtimeabi.MemoryTypedOwnerResolverClassV2
		arenaBytes uint32
		rowBytes   uint32
		rowCount   uint32
	}{
		{runtimeabi.MemoryTypedOwnerResolverRequestV2, 4_194_304, 64, 65_536},
		{runtimeabi.MemoryTypedOwnerResolverIslandV2, 8_388_608, 128, 65_536},
		{runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 320, 64, 5},
	}
	for _, want := range wants {
		descriptor, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(want.class, 1)
		if !ok || descriptor.ArenaBytes != want.arenaBytes ||
			descriptor.RowBytes != want.rowBytes || descriptor.RowCount != want.rowCount {
			t.Fatalf("class %d descriptor = %#v", want.class, descriptor)
		}
	}
	if runtimeabi.MemoryTypedOwnerRequestMappingBytesV2 != 4_198_400 ||
		runtimeabi.MemoryTypedOwnerIslandMappingBytesV2 != 8_392_704 ||
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 != 4_096 {
		t.Fatal("typed-owner dedicated mapping extents are not exact")
	}

	memory := runtimeabi.NewMemoryAllocatorV2()
	root, status := memory.InitV2()
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("InitV2 = %d", status)
	}
	requestArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRequestV2,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	islandArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	runtimeArena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, arena := range []*runtimeabi.MemoryTypedOwnerArenaV2{
		requestArena, islandArena, runtimeArena,
	} {
		if status := memory.BindTypedOwnerArenaV2(arena); status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("BindTypedOwnerArenaV2 = %d", status)
		}
	}
	snapshot := memory.TypedOwnerDirectorySnapshotV2()
	if !snapshot.Active || snapshot.Generation != 1 || snapshot.OperationCount != 0 ||
		snapshot.BoundMask != 0x0e {
		t.Fatalf("typed-owner snapshot = %#v", snapshot)
	}

	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRuntimeV2, Handle: 1, Generation: 1,
	}
	contract, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(1)
	if !ok {
		t.Fatal("runtime handle one contract is absent")
	}
	if status := runtimeArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: owner,
		Parent: runtimeabi.MemoryDomainOwnerIdentityV1{
			Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
		},
		ContractDigest: contract,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerV2 = %d", status)
	}
	binding, status := memory.DomainOpenV2(runtimeabi.MemoryDomainOpenRequestV2{
		Parent: root,
		Kind:   runtimeabi.MemoryDomainExternalV2,
		Owner:  owner,
		Budget: runtimeabi.MemoryRuntimeKernelBudgetBytesV2,
	})
	if status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DomainOpenV2 = %d", status)
	}
	activateStatus := runtimeArena.ActivateOwnerV2(owner, binding)
	if activateStatus != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("ActivateOwnerV2 = %d", activateStatus)
	}
	if _, ok := memory.DomainSnapshotV2(binding); !ok {
		t.Fatal("published runtime domain is not resolvable")
	}
	bindStatus := memory.BindTypedOwnerArenaV2(runtimeArena)
	if bindStatus != runtimeabi.MemoryRuntimeV2StatusStaleHandle {
		t.Fatalf("duplicate runtime arena bind = %d", bindStatus)
	}
}
