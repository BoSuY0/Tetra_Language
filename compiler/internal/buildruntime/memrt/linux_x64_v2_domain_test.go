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

func TestLinuxX64DomainRootArenaAndSlotLayoutsAreBounded(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryRootDomainArenaOffset != 216 ||
		linuxX64MemoryRootAuthorityArenaOffset != 11736 ||
		linuxX64MemoryRootBytes != 16384 {
		t.Fatalf(
			"domain root layout = arena:%d authority:%d bytes:%d",
			linuxX64MemoryRootDomainArenaOffset,
			linuxX64MemoryRootAuthorityArenaOffset,
			linuxX64MemoryRootBytes,
		)
	}
	if linuxX64MemoryDomainHeaderBytes != 4096 ||
		linuxX64MemoryDomainSlotBytes != 128 ||
		linuxX64MemoryDomainSlotCount != 65536 ||
		linuxX64MemoryDomainSlotsPerPage != 32 ||
		linuxX64MemoryDomainPageCount != 2048 ||
		linuxX64MemoryDomainArenaBytes != 8_392_704 {
		t.Fatalf(
			"domain arena = header:%d slot:%d count:%d per_page:%d pages:%d bytes:%d",
			linuxX64MemoryDomainHeaderBytes,
			linuxX64MemoryDomainSlotBytes,
			linuxX64MemoryDomainSlotCount,
			linuxX64MemoryDomainSlotsPerPage,
			linuxX64MemoryDomainPageCount,
			linuxX64MemoryDomainArenaBytes,
		)
	}
	if linuxX64MemoryDomainHeaderABIVersionOffset != 0 ||
		linuxX64MemoryDomainHeaderVirginCursorOffset != 16 ||
		linuxX64MemoryDomainHeaderFreeHeadOffset != 20 ||
		linuxX64MemoryDomainHeaderRetiredCountOffset != 28 ||
		linuxX64MemoryDomainHeaderLiveCountOffset != 32 ||
		linuxX64MemoryDomainHeaderLayoutDigestOffset+32 >
			linuxX64MemoryDomainHeaderBytes {
		t.Fatal("domain arena header layout changed")
	}
	wantSlotOffsets := []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 72, 80, 88, 96, 104, 112, 120}
	gotSlotOffsets := []int{
		linuxX64MemoryDomainControlOffset,
		linuxX64MemoryDomainHandleOffset,
		linuxX64MemoryDomainParentOffset,
		linuxX64MemoryDomainParentAuthorityOffset,
		linuxX64MemoryDomainKindOwnerOffset,
		linuxX64MemoryDomainOwnerHandleOffset,
		linuxX64MemoryDomainOwnerGenerationOffset,
		linuxX64MemoryDomainBudgetOffset,
		linuxX64MemoryDomainOperationPinsOffset,
		linuxX64MemoryDomainLiveBlocksOffset,
		linuxX64MemoryDomainLiveBytesOffset,
		linuxX64MemoryDomainRemotePendingOffset,
		linuxX64MemoryDomainChildCountOffset,
		linuxX64MemoryDomainRequestedBytesOffset,
		linuxX64MemoryDomainUsableBytesOffset,
		linuxX64MemoryDomainPeakLiveBytesOffset,
	}
	if !reflect.DeepEqual(gotSlotOffsets, wantSlotOffsets) {
		t.Fatalf("domain slot offsets = %v, want %v", gotSlotOffsets, wantSlotOffsets)
	}
}

func TestLinuxX64DomainCandidateRemainsPartialAndFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64DomainCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainCandidateObject: %v", err)
	}
	v1Count := len(runtimeabi.MemoryRuntimeV1SymbolContracts())
	v2Contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	wantV2 := []runtimeabi.MemoryRuntimeV2SymbolContract{
		v2Contracts[0],
		v2Contracts[1],
		v2Contracts[2],
		v2Contracts[3],
		v2Contracts[7],
		v2Contracts[9],
	}
	if len(candidate.Symbols) != v1Count+len(wantV2) {
		t.Fatalf("candidate symbols = %d, want v1 plus six v2", len(candidate.Symbols))
	}
	for index, contract := range wantV2 {
		symbol := candidate.Symbols[v1Count+index]
		if symbol.Name != contract.Name || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			t.Fatalf("candidate symbol %d = %+v, want %+v", index, symbol, contract)
		}
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("domain candidate validation = %v, want MEMRT1003", err)
	}
	mainObject := domainCandidateReferenceMainForTest()
	selected, err := SelectProvider("linux-x64", []*tobj.Object{mainObject})
	if err != nil || len(selected) != 2 {
		t.Fatalf("production domain selection = %#v, error = %v", selected, err)
	}
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{mainObject, candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("domain candidate entered production selection: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt-domain-candidate.tobj")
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
		t.Fatal("domain candidate TOBJ round trip changed the object")
	}
}

func domainCandidateReferenceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
	e.XorEaxEax()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
