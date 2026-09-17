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

func TestLinuxX64WorkerCandidateExtendsLifecycleWithoutAdvertisingV2(
	t *testing.T,
) {
	candidate, err := buildLinuxX64WorkerCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64WorkerCandidateObject: %v", err)
	}
	v1Count := len(runtimeabi.MemoryRuntimeV1SymbolContracts())
	wantV2 := runtimeabi.MemoryRuntimeV2SymbolContracts()[:4]
	if len(providerSymbolsForTest(candidate)) != v1Count+len(wantV2) {
		t.Fatalf("candidate symbols = %d, want v1 plus four v2", len(providerSymbolsForTest(candidate)))
	}
	for i, contract := range wantV2 {
		symbol := providerSymbolsForTest(candidate)[v1Count+i]
		if symbol.Name != contract.Name || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots {
			t.Fatalf("candidate v2 symbol %d = %+v, want %+v", i, symbol, contract)
		}
		if !symbol.HasContractDigest || symbol.ContractDigest != contract.Digest {
			t.Fatalf("candidate v2 symbol %q has wrong digest", symbol.Name)
		}
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("worker candidate validation = %v, want MEMRT1003", err)
	}

	mainObject := workerCandidateReferenceMainForTest()
	selected, err := SelectProvider("linux-x64", []*tobj.Object{mainObject})
	if err != nil || len(selected) != 2 {
		t.Fatalf("production worker selection = %#v, error = %v", selected, err)
	}
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{mainObject, candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("worker candidate entered compiler selection: %v", err)
	}

	path := filepath.Join(t.TempDir(), "memrt-worker-candidate.tobj")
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
		t.Fatal("worker candidate TOBJ round trip changed executable object")
	}
}

func TestLinuxX64WorkerRootAndTLSLayoutsAreBounded(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryWorkerTLSBytes != 64 ||
		linuxX64MemoryWorkerSlotBytes != 512 ||
		linuxX64MemoryWorkerSlotCount != 16384 ||
		linuxX64MemoryWorkerArenaBytes != 8*1024*1024 {
		t.Fatalf(
			"worker arena = tls:%d slot:%d count:%d bytes:%d",
			linuxX64MemoryWorkerTLSBytes,
			linuxX64MemoryWorkerSlotBytes,
			linuxX64MemoryWorkerSlotCount,
			linuxX64MemoryWorkerArenaBytes,
		)
	}
	wantOffsets := []int{0, 8, 16, 24, 32, 40}
	gotOffsets := []int{
		linuxX64MemoryWorkerSelfOffset,
		linuxX64MemoryWorkerShardOffset,
		linuxX64MemoryWorkerIDOffset,
		linuxX64MemoryWorkerDomainOffset,
		linuxX64MemoryWorkerSchedulerOffset,
		linuxX64MemoryWorkerTelemetryOffset,
	}
	for i := range wantOffsets {
		if gotOffsets[i] != wantOffsets[i] {
			t.Fatalf("worker TLS offset %d = %d, want %d", i, gotOffsets[i], wantOffsets[i])
		}
	}
	if linuxX64MemoryWorkerPreviousFSOffset != 48 ||
		linuxX64MemoryWorkerControlOffset != 56 ||
		linuxX64MemoryWorkerShardStorageOffset != linuxX64MemoryWorkerTLSBytes ||
		linuxX64MemoryWorkerShardStorageBytes != 64 ||
		linuxX64MemoryWorkerTelemetryStorageOffset != 128 ||
		linuxX64MemoryWorkerTelemetryStorageBytes != 240 ||
		1<<linuxX64MemoryWorkerSlotShift != linuxX64MemoryWorkerSlotBytes ||
		linuxX64MemoryWorkerTelemetryStorageOffset+
			linuxX64MemoryWorkerTelemetryStorageBytes >
			linuxX64MemoryWorkerSlotBytes {
		t.Fatal("worker hidden TLS or per-slot storage layout changed")
	}
	if linuxX64MemoryRootWorkerRegistryLockOffset%4 != 0 ||
		linuxX64MemoryRootWorkerGenerationOffset%8 != 0 ||
		linuxX64MemoryRootWorkerArenaOffset%8 != 0 {
		t.Fatal("worker root fields are misaligned")
	}
}

func workerCandidateReferenceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol)
	e.XorEaxEax()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
