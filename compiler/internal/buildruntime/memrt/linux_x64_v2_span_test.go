package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64SpanMetadataLayoutIsSeparateAndBounded(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryRootSpanBlockArenaOffset != 168 ||
		linuxX64MemoryRootSpanIssuedOffset != 176 ||
		linuxX64MemoryRootBytes != 11520 {
		t.Fatalf(
			"span root = blocks:%d issued:%d bytes:%d",
			linuxX64MemoryRootSpanBlockArenaOffset,
			linuxX64MemoryRootSpanIssuedOffset,
			linuxX64MemoryRootBytes,
		)
	}
	if linuxX64MemorySpanBlockRecordBytes != 8 ||
		linuxX64MemorySpanBlockRecordsPerSpan != 4096 ||
		linuxX64MemorySpanBlockSlotBytes != 131072 ||
		linuxX64MemorySpanBlockSlotShift != 17 ||
		linuxX64MemorySpanCount != 4096 ||
		linuxX64MemorySpanBlockArenaBytes != 512*1024*1024 {
		t.Fatal("span block-state arena layout changed")
	}
	if linuxX64MemoryMetadataKindMask != 0xff00 ||
		linuxX64MemoryMetadataKindDirect != 0 ||
		linuxX64MemoryMetadataKindSpan != 0x0100 ||
		linuxX64MemoryMetadataStateMask != 0x00ff {
		t.Fatal("metadata kind/state encoding changed")
	}
}

func TestLinuxX64SpanCandidateRemainsPartialAndFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64SpanCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64SpanCandidateObject: %v", err)
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("span candidate validation = %v, want MEMRT1003", err)
	}
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeAllocateV2Symbol)
	e.XorEaxEax()
	e.Ret()
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{memoryRuntimeMainObjectForTest(e.Buf, relocs), candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("span candidate entered production selection: %v", err)
	}
}
