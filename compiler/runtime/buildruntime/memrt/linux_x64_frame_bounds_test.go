package memrt

import "testing"

// Stack frames in this package are laid out by hand: locals are negative
// displacements from rbp and the frame size is a separate literal. Nothing in
// the emitters checks that the frame actually covers the locals, so a frame
// that is one slot too small corrupts the caller's stack only at run time, on
// generated machine code, with no Go-level symptom.
//
// These bounds are cheap and catch the mistake at test time instead.
func TestMemoryRuntimeV2StackFramesCoverTheirLocals(t *testing.T) {
	for _, frame := range []struct {
		name         string
		lowestLocal  int32
		frameBytes   int32
		wantMultiple int32
	}{
		{"allocate", allocateLocalRemoteAuthority, allocateFrameBytes, 16},
		{"drop", dropLocalDomainOperationAcquired, dropFrameBytes, 16},
		{"worker_attach", workerAttachLocalRouteHandle, workerAttachFrameBytes, 16},
		{"worker_detach", workerDetachLocalErrno, workerDetachFrameBytes, 16},
	} {
		used := -frame.lowestLocal
		if used <= 0 {
			t.Fatalf("%s: lowest local %d is not a negative rbp displacement",
				frame.name, frame.lowestLocal)
		}
		if frame.frameBytes < used {
			t.Errorf("%s: frame is %d bytes but locals reach %d bytes below rbp",
				frame.name, frame.frameBytes, used)
		}
		if frame.frameBytes%frame.wantMultiple != 0 {
			t.Errorf("%s: frame %d breaks the %d-byte stack alignment the SysV "+
				"ABI requires at a call boundary",
				frame.name, frame.frameBytes, frame.wantMultiple)
		}
	}
}

// Allocation metadata word seven is owner_route_handle, not a physical worker
// ID; the remote route record it names is 64 bytes, not 8. Both facts are
// frozen by docs/architecture/execution_kernel_memrt_binding_v1.md and both
// were contradicted by the pre-integration successor lane, so bind them.
func TestMemoryRuntimeV2OwnerRouteLayoutMatchesContract(t *testing.T) {
	if linuxX64MemoryDirectOwnerRouteHandleOffset != 56 {
		t.Errorf("owner_route_handle offset = %d, want 56",
			linuxX64MemoryDirectOwnerRouteHandleOffset)
	}
	if linuxX64MemoryRemoteRouteBytes != 64 {
		t.Errorf("MemrtRemoteRouteV1 = %d bytes, want 64",
			linuxX64MemoryRemoteRouteBytes)
	}
	if linuxX64MemoryRemoteLaneBytes != 64 {
		t.Errorf("MemrtRemoteLaneV1 = %d bytes, want 64",
			linuxX64MemoryRemoteLaneBytes)
	}
	if linuxX64MemoryRemoteRouteCount != 16384 {
		t.Errorf("route_count = %d, want 16384", linuxX64MemoryRemoteRouteCount)
	}
	if linuxX64MemoryRemoteArenaBytes != 17825792 {
		t.Errorf("remote_arena_bytes = %d, want 17825792",
			linuxX64MemoryRemoteArenaBytes)
	}
}

// The span block slot holds four parallel 4096-entry tables of eight-byte
// records and nothing else; the authority table closes it exactly.
func TestMemoryRuntimeV2SpanBlockTablesFillTheSlot(t *testing.T) {
	tableBytes := linuxX64MemorySpanBlockRecordBytes *
		linuxX64MemorySpanBlockRecordsPerSpan
	if linuxX64MemorySpanAuthorityTableOffset != 3*tableBytes {
		t.Errorf("authority table at %d, want %d",
			linuxX64MemorySpanAuthorityTableOffset, 3*tableBytes)
	}
	if linuxX64MemorySpanAuthorityTableOffset+tableBytes !=
		linuxX64MemorySpanBlockSlotBytes {
		t.Errorf("four tables end at %d, but the block slot is %d bytes",
			linuxX64MemorySpanAuthorityTableOffset+tableBytes,
			linuxX64MemorySpanBlockSlotBytes)
	}
}
