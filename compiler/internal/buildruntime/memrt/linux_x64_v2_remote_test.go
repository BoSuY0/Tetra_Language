package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64RemoteLaneLayoutIsBoundedAndSeparate(t *testing.T) {
	if linuxX64MemoryRootRemoteArenaOffset != 280 ||
		linuxX64MemoryRemoteOwnerRouteCount != 65536 ||
		linuxX64MemoryRemoteOwnerRouteBytes != 512*1024 ||
		linuxX64MemoryRemoteLaneCount != 9 ||
		linuxX64MemoryRemoteLaneBytes != 32 ||
		linuxX64MemoryRemoteShardBytes != 1024 ||
		linuxX64MemoryRemoteShardShift != 10 ||
		linuxX64MemoryRemoteArenaBytes != 17*1024*1024 {
		t.Fatal("remote owner-route/lane arena layout changed")
	}
	if linuxX64MemoryRemoteLaneLockOffset != 0 ||
		linuxX64MemoryRemoteLaneDepthOffset != 4 ||
		linuxX64MemoryRemoteLaneHeadOffset != 8 ||
		linuxX64MemoryRemoteLaneTailOffset != 16 ||
		linuxX64MemoryRemoteLaneLogicalBytesOffset != 24 {
		t.Fatal("remote lane descriptor layout changed")
	}
}

func TestLinuxX64RemoteCandidateRemainsPartialAndFailClosed(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("remote candidate validation = %v, want MEMRT1003", err)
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
		t.Fatalf("remote candidate entered production selection: %v", err)
	}
}
