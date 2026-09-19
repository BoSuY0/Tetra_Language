package memrt

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DirectAllocationLayoutIsBoundedAndSeparate(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryRootDirectIssuedOffset != 224 ||
		linuxX64MemoryRootDirectEpochOffset != 232 ||
		linuxX64MemoryRootDirectMetadataOffset != 240 ||
		linuxX64MemoryRootBytes != 16384 {
		t.Fatalf(
			"direct root layout = issued:%d epoch:%d metadata:%d bytes:%d",
			linuxX64MemoryRootDirectIssuedOffset,
			linuxX64MemoryRootDirectEpochOffset,
			linuxX64MemoryRootDirectMetadataOffset,
			linuxX64MemoryRootBytes,
		)
	}
	if linuxX64MemoryDirectMetadataSlotBytes != 64 ||
		linuxX64MemoryDirectMetadataSlotShift != 6 ||
		linuxX64MemoryDirectMetadataSlotCount != 65536 ||
		linuxX64MemoryDirectMetadataArenaBytes != 4*1024*1024 {
		t.Fatal("direct metadata arena layout changed")
	}
	wantOffsets := []int32{0, 8, 16, 24, 32, 40, 48, 56}
	gotOffsets := []int32{
		linuxX64MemoryDirectControlOffset,
		linuxX64MemoryDirectTokenOffset,
		linuxX64MemoryDirectPayloadOffset,
		linuxX64MemoryDirectMappingBytesOffset,
		linuxX64MemoryDirectRequestedBytesOffset,
		linuxX64MemoryDirectUsableBytesOffset,
		linuxX64MemoryDirectDomainOffset,
		linuxX64MemoryDirectOwnerRouteHandleOffset,
	}
	if !reflect.DeepEqual(gotOffsets, wantOffsets) {
		t.Fatalf("direct metadata offsets = %v, want %v", gotOffsets, wantOffsets)
	}
}

func TestLinuxX64DirectAllocationCandidateIsExactAndFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64DirectAllocationCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectAllocationCandidateObject: %v", err)
	}
	v1Count := len(runtimeabi.MemoryRuntimeV1SymbolContracts())
	v2 := runtimeabi.MemoryRuntimeV2SymbolContracts()
	wantV2 := []runtimeabi.MemoryRuntimeV2SymbolContract{
		v2[0], v2[1], v2[2], v2[3], v2[7], v2[9], v2[4],
	}
	if len(providerSymbolsForTest(candidate)) != v1Count+len(wantV2) {
		t.Fatalf("candidate symbols = %d, want v1 plus seven v2", len(providerSymbolsForTest(candidate)))
	}
	for index, contract := range wantV2 {
		symbol := providerSymbolsForTest(candidate)[v1Count+index]
		if symbol.Name != contract.Name || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			t.Fatalf("candidate symbol %d = %+v, want %+v", index, symbol, contract)
		}
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("direct candidate validation = %v, want MEMRT1003", err)
	}
	mainObject := directAllocationCandidateReferenceMainForTest()
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{mainObject, candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("direct candidate entered production selection: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt-direct-allocation-candidate.tobj")
	if err := tobj.WriteObject(path, candidate); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	roundTripped, err := tobj.ReadObject(path)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	if !reflect.DeepEqual(roundTripped.Symbols, candidate.Symbols) ||
		!reflect.DeepEqual(roundTripped.Relocs, candidate.Relocs) ||
		!reflect.DeepEqual(roundTripped.Code, candidate.Code) ||
		!reflect.DeepEqual(roundTripped.Data, candidate.Data) {
		t.Fatal("direct allocation candidate TOBJ round trip changed the object")
	}
}

func directAllocationCandidateReferenceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
	e.XorEaxEax()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
