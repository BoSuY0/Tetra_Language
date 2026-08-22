package surfaceplan

import (
	"crypto/sha256"
	"math"
	"reflect"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestKernelDomainSurfaceABIRecordsV1(t *testing.T) {
	for name, size := range map[string]struct {
		got  uintptr
		want uintptr
	}{
		"SurfaceBatchJobV1":                {unsafe.Sizeof(SurfaceBatchJobV1{}), 256},
		"SurfaceLaneViewV1":                {unsafe.Sizeof(SurfaceLaneViewV1{}), 128},
		"SurfaceCompletionV1":              {unsafe.Sizeof(SurfaceCompletionV1{}), 128},
		"SurfaceCoordinatorContinuationV1": {unsafe.Sizeof(SurfaceCoordinatorContinuationV1{}), 128},
		"SurfaceFrameLeaseV1":              {unsafe.Sizeof(SurfaceFrameLeaseV1{}), 128},
	} {
		if size.got != size.want {
			t.Fatalf("%s bytes = %d, want %d", name, size.got, size.want)
		}
	}
	if SurfaceBatchJobAlignV1 != 64 || SurfaceLaneViewAlignV1 != 64 ||
		SurfaceCompletionAlignV1 != 64 || SurfaceCoordinatorContinuationAlignV1 != 64 ||
		SurfaceFrameLeaseAlignV1 != 64 {
		t.Fatal("Surface execution ABI alignment changed")
	}
}

func TestKernelDomainSurfaceStatusMappingIsClosedV1(t *testing.T) {
	want := []runtimeabi.ExecStatusV1{
		runtimeabi.ExecStatusOKV1,
		runtimeabi.ExecStatusInvalidArgumentV1,
		runtimeabi.ExecStatusResourceExhaustedV1,
		runtimeabi.ExecStatusResourceExhaustedV1,
		runtimeabi.ExecStatusResourceExhaustedV1,
		runtimeabi.ExecStatusWorkerFailedV1,
		runtimeabi.ExecStatusWorkerFailedV1,
		runtimeabi.ExecStatusResourceExhaustedV1,
		runtimeabi.ExecStatusDomainClosedV1,
		runtimeabi.ExecStatusABIMismatchV1,
		runtimeabi.ExecStatusStaleHandleV1,
		runtimeabi.ExecStatusCanceledV1,
		runtimeabi.ExecStatusDeadlineExceededV1,
		runtimeabi.ExecStatusUnsupportedV1,
		runtimeabi.ExecStatusCorruptV1,
		runtimeabi.ExecStatusInvalidArgumentV1,
		runtimeabi.ExecStatusOSErrorV1,
	}
	for surface, expected := range want {
		got, err := SurfaceStatusToExecStatusV1(SurfaceStatusV1(surface))
		if err != nil || got != expected {
			t.Fatalf("Surface status %d -> %d, %v; want %d", surface, got, err, expected)
		}
	}
	if _, err := SurfaceStatusToExecStatusV1(SurfaceStatusV1(len(want))); err == nil {
		t.Fatal("accepted an unknown Surface status")
	}
}

func TestKernelDomainDeterministicLaneAssignmentsAtP1P2P64V1(t *testing.T) {
	tests := []struct {
		p     uint32
		lanes uint32
		want  []uint32
	}{
		{p: 1, lanes: 1, want: []uint32{1}},
		{p: 2, lanes: 2, want: []uint32{1, 2}},
		{p: 64, lanes: 4, want: []uint32{1, 2, 3, 4}},
	}
	for _, test := range tests {
		got, err := SurfaceLaneWorkerAssignmentsV1(test.p, test.lanes)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("P=%d lanes=%d assignments=%v error=%v", test.p, test.lanes, got, err)
		}
	}
	for _, bad := range [][2]uint32{{0, 1}, {1, 0}, {1, 2}, {64, 5}, {65, 1}} {
		if _, err := SurfaceLaneWorkerAssignmentsV1(bad[0], bad[1]); err == nil {
			t.Fatalf("accepted P=%d lanes=%d", bad[0], bad[1])
		}
	}
}

func TestKernelDomainContinuationRejectsWorkerEpochAndDoubleJoinV1(t *testing.T) {
	digest := sha256.Sum256([]byte("plan"))
	lifecycle, err := NewSurfaceBatchLifecycleV1(SurfaceBatchLifecycleConfigV1{
		Generation: 7, Epoch: 3, DomainHandle: 0x100000001, TicketHandle: 0x100001001,
		BatchID: 4, TerminalPassID: 2, PlanDigest: digest, FrameLeaseHandle: 0x100000001,
		LaneWorkers: []uint32{1, 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	state, epoch, ok := UnpackSurfaceContinuationControlV1(
		lifecycle.SnapshotV1().Control,
	)
	if !ok || state != SurfaceContinuationParkedV1 || epoch != 3 {
		t.Fatalf("initial continuation = state %d epoch %d ok %v", state, epoch, ok)
	}
	if err := lifecycle.StartLaneV1(0, 2, 3); !IsSurfaceFatalCorruptionV1(err) {
		t.Fatalf("worker substitution error = %v", err)
	}
	if err := lifecycle.StartLaneV1(0, 1, 2); err == nil {
		t.Fatal("accepted stale continuation epoch")
	}
	if err := lifecycle.StartLaneV1(0, 1, 3); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.StartLaneV1(1, 2, 3); err != nil {
		t.Fatal(err)
	}
	lane0 := SurfaceLaneResultV1{
		Status: SurfaceStatusOKV1, WrittenBytes: 4096, CompletedNodes: 1,
		OutputDigest: sha256.Sum256([]byte("lane0")),
	}
	if err := lifecycle.CompleteLaneV1(0, 1, 3, lane0); err != nil {
		t.Fatal(err)
	}
	if lifecycle.SnapshotV1().WakeCount != 0 {
		t.Fatal("woke coordinator before the final lane")
	}
	lane1 := SurfaceLaneResultV1{
		Status: SurfaceStatusOKV1, WrittenBytes: 4096, CompletedNodes: 1,
		OutputDigest: sha256.Sum256([]byte("lane1")),
	}
	if err := lifecycle.CompleteLaneV1(1, 2, 3, lane1); err != nil {
		t.Fatal(err)
	}
	if lifecycle.SnapshotV1().WakeCount != 1 {
		t.Fatal("final lane did not wake worker 1 exactly once")
	}
	if err := lifecycle.JoinV1(2, 3); err == nil {
		t.Fatal("helper joined the Surface ticket")
	}
	if err := lifecycle.JoinV1(1, 3); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.JoinV1(1, 3); err == nil {
		t.Fatal("accepted a second Surface join")
	}
	if err := lifecycle.RecycleV1(1, 3); err != nil {
		t.Fatal(err)
	}
	state, epoch, ok = UnpackSurfaceContinuationControlV1(lifecycle.SnapshotV1().Control)
	if !ok || state != SurfaceContinuationIdleV1 || epoch != 4 {
		t.Fatalf("recycled continuation = state %d epoch %d ok %v", state, epoch, ok)
	}
}

func TestKernelDomainCancelMakesEveryLaneTerminalBeforeJoinV1(t *testing.T) {
	lifecycle, err := NewSurfaceBatchLifecycleV1(SurfaceBatchLifecycleConfigV1{
		Generation: 9, Epoch: 8, DomainHandle: 0x100000001, TicketHandle: 0x100001001,
		LaneWorkers: []uint32{1, 2, 3, 4},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.StartLaneV1(0, 1, 8); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.CancelV1(9, 8, SurfaceCancelShutdownV1); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.CancelV1(8, 8, SurfaceCancelShutdownV1); err == nil {
		t.Fatal("accepted stale cancel generation")
	}
	canceled := SurfaceLaneResultV1{Status: SurfaceStatusCanceledV1}
	if err := lifecycle.CompleteLaneV1(0, 1, 8, canceled); err != nil {
		t.Fatal(err)
	}
	snapshot := lifecycle.SnapshotV1()
	if snapshot.TerminalLanes != 4 || snapshot.WakeCount != 1 ||
		snapshot.CancelState != uint32(SurfaceCancelShutdownV1) {
		t.Fatalf("canceled lifecycle = %#v", snapshot)
	}
	if err := lifecycle.JoinV1(1, 8); err != nil {
		t.Fatal(err)
	}
}

func TestKernelDomainNestedRangesAndCoordinatorOnlyCommitV1(t *testing.T) {
	valid := []SurfaceNestedRangeV1{
		{Address: 0x1000, Bytes: 4096, Kind: SurfaceRangePlanV1, ReadOnly: true, OwnerLane: NoneIDV1},
		{
			Address: 0x1000, Bytes: 4096, Kind: SurfaceRangeImmutableInputV1,
			ReadOnly: true, OwnerLane: NoneIDV1,
		},
		{Address: 0x3000, Bytes: 4096, Kind: SurfaceRangeLaneOutputV1, OwnerLane: 0, Guarded: true},
		{Address: 0x5000, Bytes: 4096, Kind: SurfaceRangeCompletionV1, OwnerLane: 0},
	}
	if err := ValidateSurfaceNestedRangesV1(valid, 1); err != nil {
		t.Fatal(err)
	}
	overlap := append([]SurfaceNestedRangeV1(nil), valid...)
	overlap[3].Address = 0x3800
	if err := ValidateSurfaceNestedRangesV1(overlap, 1); err == nil {
		t.Fatal("accepted writable nested-range overlap")
	}
	overflow := append([]SurfaceNestedRangeV1(nil), valid...)
	overflow[2].Address = math.MaxUint64 - 8
	if err := ValidateSurfaceNestedRangesV1(overflow, 1); err == nil {
		t.Fatal("accepted overflowing nested range")
	}
	unguarded := append([]SurfaceNestedRangeV1(nil), valid...)
	unguarded[2].Guarded = false
	if err := ValidateSurfaceNestedRangesV1(unguarded, 1); err == nil {
		t.Fatal("accepted an unguarded lane output")
	}
	overBudget := []SurfaceNestedRangeV1{{
		Address: 0x1000,
		Bytes:   SurfaceScratchMaximumV1 + SurfacePageBytesV1,
		Kind:    SurfaceRangeLaneScratchV1,
		Guarded: true,
	}}
	if err := ValidateSurfaceNestedRangesV1(overBudget, 1); err == nil {
		t.Fatal("accepted Surface scratch above the domain cap")
	}

	source := make([]byte, 32)
	for index := range source {
		source[index] = byte(index + 1)
	}
	destination := make([]byte, 32)
	coordinator := NewSurfaceCoordinatorV1()
	if err := coordinator.CopyRowsV1(2, source, destination, 8, 8, 4); err == nil {
		t.Fatal("helper copied a frame destination")
	}
	if err := coordinator.CopyRowsV1(1, source, destination, 8, 8, 4); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(source, destination) {
		t.Fatal("coordinator copy did not commit exact rows")
	}
	if err := coordinator.CopyRowsV1(1, source, destination, 9, 8, 4); err == nil {
		t.Fatal("accepted an out-of-span row copy")
	}
}

func TestKernelDomainFrameLeaseControlRejectsFlagAndGenerationSubstitutionV1(t *testing.T) {
	free, ok := PackSurfaceFrameLeaseControlV1(SurfaceFrameLeaseFreeV1, 0, 1)
	if !ok {
		t.Fatal("cannot pack canonical FREE frame lease")
	}
	building, ok := PackSurfaceFrameLeaseControlV1(
		SurfaceFrameLeaseBuildingV1,
		SurfaceFrameLeaseWriteMappingOwnedV1|SurfaceFrameLeaseScrubRequiredV1,
		1,
	)
	if !ok || !ValidSurfaceFrameLeaseTransitionV1(free, building) {
		t.Fatal("canonical FREE -> BUILDING transition rejected")
	}
	badFlags, ok := PackSurfaceFrameLeaseControlV1(SurfaceFrameLeaseBuildingV1, 0, 1)
	if ok || ValidSurfaceFrameLeaseTransitionV1(free, badFlags) {
		t.Fatal("accepted BUILDING without write/scrub flags")
	}
	stale, ok := PackSurfaceFrameLeaseControlV1(
		SurfaceFrameLeaseBuildingV1,
		SurfaceFrameLeaseWriteMappingOwnedV1|SurfaceFrameLeaseScrubRequiredV1,
		2,
	)
	if !ok || ValidSurfaceFrameLeaseTransitionV1(free, stale) {
		t.Fatal("accepted a substituted frame generation")
	}
}

func TestKernelDomainContinuationEpochExhaustionRetiresV1(t *testing.T) {
	control, ok := PackSurfaceContinuationControlV1(SurfaceContinuationClosedV1, (uint64(1)<<48)-1)
	if !ok {
		t.Fatal("cannot pack maximum continuation epoch")
	}
	next, ok := RecycleSurfaceContinuationControlV1(control)
	if !ok {
		t.Fatal("cannot retire exhausted continuation")
	}
	state, epoch, valid := UnpackSurfaceContinuationControlV1(next)
	if !valid || state != SurfaceContinuationRetiredV1 || epoch != (uint64(1)<<48)-1 {
		t.Fatalf("retired control = state %d epoch %d valid %v", state, epoch, valid)
	}
}
