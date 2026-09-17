package memrt

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64DirectPageMapLayoutIsSparseAndBounded(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryRootPageMapArenaOffset != 248 ||
		linuxX64MemoryRootPageMapNodeCountOffset != 256 ||
		linuxX64MemoryRootBytes != 16384 {
		t.Fatalf(
			"page-map root = arena:%d nodes:%d bytes:%d",
			linuxX64MemoryRootPageMapArenaOffset,
			linuxX64MemoryRootPageMapNodeCountOffset,
			linuxX64MemoryRootBytes,
		)
	}
	if linuxX64MemoryPageMapLevels != 3 ||
		linuxX64MemoryPageMapEntriesPerNode != 4096 ||
		linuxX64MemoryPageMapNodeBytes != 32768 ||
		linuxX64MemoryPageMapNodeShift != 15 ||
		linuxX64MemoryPageMapNodeCount != 16384 ||
		linuxX64MemoryPageMapArenaBytes != 512*1024*1024 ||
		linuxX64MemoryPageMapMaxExtentPages != 1<<20 {
		t.Fatal("page-map node or extent bound changed")
	}
}

func TestLinuxX64DirectDropCandidateIsExactAndFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64DirectDropCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DirectDropCandidateObject: %v", err)
	}
	v1Count := len(runtimeabi.MemoryRuntimeV1SymbolContracts())
	v2 := runtimeabi.MemoryRuntimeV2SymbolContracts()
	wantV2 := []runtimeabi.MemoryRuntimeV2SymbolContract{
		v2[0], v2[1], v2[2], v2[3], v2[7], v2[9], v2[4], v2[5], v2[6],
	}
	if len(providerSymbolsForTest(candidate)) != v1Count+len(wantV2) {
		t.Fatalf("candidate symbols = %d, want v1 plus nine v2", len(providerSymbolsForTest(candidate)))
	}
	for index, contract := range wantV2 {
		symbol := providerSymbolsForTest(candidate)[v1Count+index]
		if symbol.Name != contract.Name || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			t.Fatalf("candidate symbol %d = %+v, want %+v", index, symbol, contract)
		}
	}
	for _, diagnostic := range runtimeabi.MemoryRuntimeV2FatalDiagnostics() {
		message, ok := runtimeabi.MemoryRuntimeV2FatalMessage(diagnostic.Code)
		if !ok || !bytes.Contains(candidate.Data, []byte(message)) {
			t.Fatalf("candidate data lacks exact fatal message %q", message)
		}
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("direct drop candidate validation = %v, want MEMRT1003", err)
	}
	mainObject := directDropCandidateReferenceMainForTest()
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{mainObject, candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("direct drop candidate entered production selection: %v", err)
	}
}

func directDropCandidateReferenceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 2)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	e.XorEaxEax()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
