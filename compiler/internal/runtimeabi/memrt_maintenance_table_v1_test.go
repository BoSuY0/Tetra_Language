package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestMemoryRuntimeMaintenanceTableHoldsThePreimageDigestsV1(t *testing.T) {
	want := []struct {
		name               string
		params, returns    int
		contract, physical string
		contractHex        string
		physicalHex        string
	}{
		{
			MemoryRuntimeWorkerMaintenanceV1Symbol, 3, 2,
			memoryRuntimeWorkerMaintenanceContractPreimageV1,
			memoryRuntimeWorkerMaintenancePhysicalPreimageV1,
			MemoryRuntimeWorkerMaintenanceContractDigestV1Hex,
			MemoryRuntimeWorkerMaintenancePhysicalDigestV1Hex,
		},
		{
			MemoryRuntimeTypedOwnerBindV1Symbol, 2, 1,
			memoryRuntimeTypedOwnerBindContractPreimageV1,
			memoryRuntimeTypedOwnerBindPhysicalPreimageV1,
			MemoryRuntimeTypedOwnerBindContractDigestV1Hex,
			MemoryRuntimeTypedOwnerBindPhysicalDigestV1Hex,
		},
	}
	contracts := MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(contracts) != len(want) {
		t.Fatalf("table holds %d contracts, want %d", len(contracts), len(want))
	}
	for index, expected := range want {
		got := contracts[index]
		if got.Target != "linux-x64" || got.Module != MemoryRuntimeMaintenanceModuleV1 ||
			got.Name != expected.name || got.ParamSlots != expected.params ||
			got.ReturnSlots != expected.returns {
			t.Fatalf("contract %d = %+v", index, got)
		}
		if got.Digest != sha256.Sum256([]byte(expected.contract)) ||
			hex.EncodeToString(got.Digest[:]) != expected.contractHex {
			t.Fatalf("%s: contract digest %x", expected.name, got.Digest)
		}
		if got.PhysicalDigest != sha256.Sum256([]byte(expected.physical)) ||
			hex.EncodeToString(got.PhysicalDigest[:]) != expected.physicalHex {
			t.Fatalf("%s: physical digest %x", expected.name, got.PhysicalDigest)
		}
		if !got.HasExactABI() {
			t.Fatalf("%s: table entry is not an exact ABI", expected.name)
		}
		found, ok := MemoryRuntimeMaintenanceSymbolContractForNameV1(expected.name)
		if !ok || found != got {
			t.Fatalf("%s: lookup returned %+v found %t", expected.name, found, ok)
		}
	}
}

// The table is shared by every lookup, so a caller must not be able to reach it.
func TestMemoryRuntimeMaintenanceTableIsNotReachableByCallersV1(t *testing.T) {
	pristine := MemoryRuntimeMaintenanceSymbolContractsV1()
	handed := MemoryRuntimeMaintenanceSymbolContractsV1()
	for index := range handed {
		handed[index].Name = "forged"
		handed[index].ParamSlots = 99
		handed[index].Digest[0] ^= 0xff
		handed[index].PhysicalDigest[31] ^= 0xff
		if handed[index].HasExactABI() {
			t.Fatalf("forged contract %d is an exact ABI", index)
		}
	}
	if _, ok := MemoryRuntimeMaintenanceSymbolContractForNameV1("forged"); ok {
		t.Fatal("lookup found a forged name")
	}
	for index, want := range pristine {
		if got := MemoryRuntimeMaintenanceSymbolContractsV1()[index]; got != want {
			t.Fatalf("contract %d changed to %+v", index, got)
		}
		found, ok := MemoryRuntimeMaintenanceSymbolContractForNameV1(want.Name)
		if !ok || found != want || !found.HasExactABI() {
			t.Fatalf("%s: lookup returned %+v found %t", want.Name, found, ok)
		}
		found.Digest[0] ^= 0xff
		if again, _ := MemoryRuntimeMaintenanceSymbolContractForNameV1(want.Name); again != want {
			t.Fatalf("%s: lookup result aliases the table", want.Name)
		}
	}
}

// The IR verifier asks this question for every call instruction of every build.
func TestMemoryRuntimeMaintenanceLookupDoesNotAllocateV1(t *testing.T) {
	allocations := testing.AllocsPerRun(100, func() {
		hit, ok := MemoryRuntimeMaintenanceSymbolContractForNameV1(MemoryRuntimeTypedOwnerBindV1Symbol)
		if !ok || !hit.HasExactABI() {
			t.Fatal("lookup answer changed")
		}
		if _, ok := MemoryRuntimeMaintenanceSymbolContractForNameV1("__tetra_absent"); ok {
			t.Fatal("lookup answer changed")
		}
	})
	if allocations != 0 {
		t.Fatalf("lookup allocates %.0f times per call set", allocations)
	}
}
