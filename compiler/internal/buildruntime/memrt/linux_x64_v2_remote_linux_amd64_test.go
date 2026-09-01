//go:build linux && amd64

package memrt

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64RemoteCandidateRejectsForgedOwnerRoute(t *testing.T) {
	candidate, err := buildLinuxX64RemoteCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64RemoteCandidateObject: %v", err)
	}
	for _, row := range []struct {
		name          string
		validOtherTLS bool
	}{
		{"out-of-range", false},
		{"valid-other-tls", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				remoteForgedOwnerRouteObjectForTest(row.validOtherTLS),
				"remote-forged-owner-route-"+row.name,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("forged route run = %v, output=%q", runErr, output)
			}
			want, _ := runtimeabi.MemoryRuntimeV2FatalMessage("MEMRT2008")
			if string(output) != want {
				t.Fatalf("forged route output = %q, want %q", output, want)
			}
		})
	}
}

func remoteForgedOwnerRouteObjectForTest(validOtherTLS bool) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 12)
	doneJumps := make([]int, 0, 16)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 120, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 2001, 0x3303, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 121, &doneJumps)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 122, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 123, &doneJumps)
	if validOtherTLS {
		emitWorkerAttachForTest(e, &relocs, 2002, 0x4404, 0, 2)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 124, &doneJumps)
		e.MovRaxRdx()
	} else {
		e.MovEaxImm32(1)
	}
	e.Emit(0x49, 0x89, 0xc0) // forged route -> r8
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootRemoteArenaOffset))
	e.MovRdiRax()
	e.MovMem64RdiDispR8(0)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleFailureForTest(e, 124, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func TestLinuxX64RemoteCandidateEnqueuesAndOwnerDrainsSpan(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteLifecycleObjectForTest(17, true, false, false, false),
		"remote-span-owner-drain",
	)
	for round := 0; round < 100; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64RemoteCandidateEnqueuesAndOwnerDrainsDirect(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteLifecycleObjectForTest(32769, false, false, false, false),
		"remote-direct-owner-drain",
	)
	for round := 0; round < 50; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64RemoteCandidateOwnerDetachDrainsPendingSpan(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteLifecycleObjectForTest(17, false, true, false, false),
		"remote-span-detach-rejects-pending",
	)
	for round := 0; round < 50; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64RemoteCandidateRejectsDoubleRemoteFinish(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteLifecycleObjectForTest(17, false, false, true, false),
		"remote-double-finish",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("double finish run = %v, output=%q", runErr, output)
	}
	want, _ := runtimeabi.MemoryRuntimeV2FatalMessage("MEMRT2006")
	if string(output) != want {
		t.Fatalf("double finish output = %q, want %q", output, want)
	}
}

func TestLinuxX64RemoteCandidateToleratesFutexWakeFailure(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteLifecycleObjectForTest(17, true, false, false, true),
		"remote-futex-wake-eio",
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func linkRemoteMaintenanceBinaryForTest(
	t *testing.T,
	mainObject *tobj.Object,
	name string,
) string {
	t.Helper()
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	return linkRemoteMaintenanceObjectsForTest(
		t, mainObject, full, maintenance, name,
	)
}

func linkRemoteMaintenanceRootProbeBinaryForTest(
	t *testing.T,
	mainObjectForRootProbe func(maintenanceRootProbeForTest) *tobj.Object,
	name string,
) string {
	t.Helper()
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	mainObject := mainObjectForRootProbe(
		maintenanceExactRootProbeForTest(t, full),
	)
	for _, relocation := range mainObject.Relocs {
		if relocation.Name == lifecycleRootProbeSymbolForTest {
			t.Fatalf(
				"exact-root maintenance main retains candidate probe at %d; relocs=%+v",
				relocation.At,
				mainObject.Relocs,
			)
		}
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	return linkRemoteMaintenanceObjectsForTest(
		t, mainObject, full, maintenance, name,
	)
}

func linkRemoteMaintenanceObjectsForTest(
	t *testing.T,
	mainObject, full, maintenance *tobj.Object,
	name string,
) string {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("remote maintenance profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	return linkMemoryRuntimeObjectsForTest(
		t,
		name,
		mainObject,
		full,
		maintenance,
	)
}

func TestLinuxX64RemoteCandidateDrainsDepth64Batch(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteDepth64LifecycleObjectForTest(),
		"remote-depth-64",
	)
	for round := 0; round < 10; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64RemoteCandidateRunsFourDistinctWorkers(t *testing.T) {
	path := linkRemoteMaintenanceBinaryForTest(
		t,
		remoteFourWorkerLifecycleObjectForTest(),
		"remote-four-workers",
	)
	for round := 0; round < 50; round++ {
		runLifecycleConcurrentRoundForTest(t, path, round)
	}
}

func TestLinuxX64RemoteCandidateRejectsForgedLaneHeadBeforeLookup(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	mainObject := remoteForgedLaneLifecycleObjectForTest(
		maintenanceExactRootProbeForTest(t, full),
	)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("forged lane profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"remote-forged-lane-head",
		mainObject,
		full,
		maintenance,
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("forged lane run = %v, output=%q", runErr, output)
	}
	if len(output) != 0 {
		t.Fatalf("forged lane output = %q, want empty", output)
	}
}

func remoteForgedLaneLifecycleObjectForTest(
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 16)
	doneJumps := make([]int, 0, 24)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 110, &doneJumps)
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, exact root
	emitWorkerAttachForTest(e, &relocs, 1901, 0x2202, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 111, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 112, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitRemoteLoadOwnerLaneZeroForTest(e)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneCountOffset)
	e.MovEaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneHeadOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneTailOffset)
	e.MovEaxImm32(20)
	e.MovMem64RdiDispRax(linuxX64MemoryRemoteLaneLogicalBytesOffset)
	e.Emit(0x48, 0x89, 0xdf)
	e.MovEsiImm32(1)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleFailureForTest(e, 113, &doneJumps)
	emitDirectAllocationTestEpilogue(e, doneJumps, 48)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitRemoteLoadOwnerLaneZeroForTest(e *x64.Emitter) {
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootRemoteArenaOffset))
	e.AddRaxImm32(
		linuxX64MemoryRemoteOwnerRouteBytes +
			linuxX64MemoryRemoteShardLanesOffset,
	)
	e.MovRdiRax()
}

func remoteFourWorkerLifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 48)
	doneJumps := make([]int, 0, 48)
	childJumps := make([]int, 0, 3)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 70, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1801, 0x1101, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 71, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 72, &doneJumps)
	e.MovR15Rax()
	for index := 0; index < 3; index++ {
		emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 73, &doneJumps)
		emitRemoteStoreSharedRecordForTest(e, index)
	}
	for index := 0; index < 3; index++ {
		emitWorkerAttachForTest(
			e, &relocs, uint32(1802+index), uint32(0x1202+index), 0, 2,
		)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 74, &doneJumps)
		e.Emit(0x49, 0x89, 0xd5)
		emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
		emitLifecycleMmapCheckForTest(e, 75, &doneJumps)
		e.Emit(0x49, 0x89, 0xc6)
		childJumps = append(childJumps, emitWorkerCloneSetTLSForTest(e, 76, &doneJumps))
	}
	e.Emit(0x41, 0xc7, 0x87, 0x80, 0, 0, 0, 1, 0, 0, 0)
	for index := 0; index < 3; index++ {
		emitRemoteWaitChildForTest(e, 77, &doneJumps)
	}
	emitMaintenanceRootCountersViaTelemetryForTest(
		e, &relocs, 3, 3, 78, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, owner TLS
	e.MovEsiImm32(3)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 84, &doneJumps)
	e.CmpRdxImm32(3)
	progressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 85, &doneJumps)
	patchRuntimeJumpForTest(e, progressAt)
	emitMaintenanceRootCountersZeroViaTelemetryForTest(
		e, &relocs, 86, &doneJumps,
	)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 92, &doneJumps)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 93, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 94, &doneJumps)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 95, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 96, &doneJumps)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(48)
	emitWorkerTestRestoreAndReturn(e)

	for index, jump := range childJumps {
		childTarget := len(e.Buf)
		patchMemoryRuntimeJump(e, jump, childTarget)
		emitRemoteFourWorkerChildForTest(e, &relocs, index)
	}
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitRemoteFourWorkerChildForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	index int,
) {
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0xbf, 0x80, 0, 0, 0, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	workerID := uint32(1802 + index)
	scheduler := uint32(0x1202 + index)
	emitWorkerAttachForTest(e, relocs, workerID, scheduler, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 90)
	emitWorkerFSSelfCheckForChildForTest(e, 91)
	emitWorkerTLSLayoutCheckForChildForTest(e, workerID, scheduler, 92)
	e.Emit(0x4c, 0x89, 0xeb)
	emitRemoteLoadSharedRecordForTest(e, index)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 100)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 101)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 102)
	emitWorkerChildExitForTest(e, 0)
}

func remoteDepth64LifecycleObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 160)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 40, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1701, 0xee66, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 41, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 42, &doneJumps)
	e.MovR15Rax()
	for index := 0; index < 64; index++ {
		emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 43, &doneJumps)
		emitRemoteStoreSharedRecordForTest(e, index)
	}
	emitWorkerAttachForTest(e, &relocs, 1702, 0xff77, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 44, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5)
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 45, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 46, &doneJumps)
	e.Emit(0x41, 0xc7, 0x87, 0x00, 0x08, 0x00, 0x00, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 47, &doneJumps)
	emitMaintenanceRootCountersViaTelemetryForTest(
		e, &relocs, 64, 64, 48, &doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, owner TLS
	e.MovEsiImm32(64)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 54, &doneJumps)
	e.CmpRdxImm32(64)
	progressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 55, &doneJumps)
	patchRuntimeJumpForTest(e, progressAt)
	emitMaintenanceRootCountersZeroViaTelemetryForTest(
		e, &relocs, 56, &doneJumps,
	)
	emitDirectAllocateForTest(e, &relocs, 17, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 62, &doneJumps)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x49, 0x8b, 0x17)
	e.Emit(0x48, 0x39, 0xd0)
	reusedAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 63, &doneJumps)
	patchRuntimeJumpForTest(e, reusedAt)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24)
	e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 64, &doneJumps)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 65, &doneJumps)
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 66, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 67, &doneJumps)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8)
	e.AddRspImm32(48)
	emitWorkerTestRestoreAndReturn(e)

	childTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, childAt, childTarget)
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0xbf, 0x00, 0x08, 0x00, 0x00, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, &relocs, 1702, 0xff77, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60)
	e.Emit(0x4c, 0x89, 0xeb)
	for index := 0; index < 64; index++ {
		emitRemoteLoadSharedRecordForTest(e, index)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 62)
	}
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 63)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitRemoteStoreSharedRecordForTest(e *x64.Emitter, index int) {
	disp := uint32(index * 16)
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x49, 0x89, 0x87)
	emitWorkerUint32ForTest(e, disp)
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x49, 0x89, 0x87)
	emitWorkerUint32ForTest(e, disp+8)
}

func emitRemoteLoadSharedRecordForTest(e *x64.Emitter, index int) {
	disp := uint32(index * 16)
	e.Emit(0x4d, 0x8b, 0xaf)
	emitWorkerUint32ForTest(e, disp)
	e.Emit(0x4d, 0x8b, 0xb7)
	emitWorkerUint32ForTest(e, disp+8)
}

func remoteLifecycleObjectForTest(
	requested uint32,
	expectReuse bool,
	detachDrain bool,
	doubleFinish bool,
	futexFault bool,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &doneJumps)
	emitWorkerAttachForTest(e, &relocs, 1601, 0xcc44, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &doneJumps)
	e.Emit(0x48, 0x89, 0xd3) // owner TLS
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &doneJumps)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 4, &doneJumps)
	e.MovR15Rax()
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x49, 0x89, 0x07) // shared payload
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x49, 0x89, 0x47, 0x08) // shared token

	emitWorkerAttachForTest(e, &relocs, 1602, 0xdd55, 0, 2)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 5, &doneJumps)
	e.Emit(0x49, 0x89, 0xd5) // prepared TLS
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 6, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 7, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 8, &doneJumps)
	emitMaintenanceRootCountersViaTelemetryForTest(
		e, &relocs, 1, 1, 9, &doneJumps,
	)
	if detachDrain {
		e.Emit(0x48, 0x89, 0xdf)
		e.Emit(0xbe)
		emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusBusy, 15, &doneJumps)
	}
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, owner TLS
	e.MovEsiImm32(1)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 16, &doneJumps)
	e.CmpRdxImm32(1)
	progressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 17, &doneJumps)
	patchRuntimeJumpForTest(e, progressAt)
	emitMaintenanceRootCountersZeroViaTelemetryForTest(
		e, &relocs, 18, &doneJumps,
	)
	if detachDrain {
		e.Emit(0x48, 0x89, 0xdf)
		e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 24, &doneJumps)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 25, &doneJumps)
	} else {
		emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 24, &doneJumps)
		emitMaintenanceRootCountersViaTelemetryForTest(
			e, &relocs, 0, 1, 25, &doneJumps,
		)
		if expectReuse {
			e.Emit(0x48, 0x8b, 0x04, 0x24)
			e.Emit(0x49, 0x8b, 0x17)
			e.Emit(0x48, 0x39, 0xd0)
			reusedAt := e.JzRel32()
			emitLifecycleFailureForTest(e, 31, &doneJumps)
			patchRuntimeJumpForTest(e, reusedAt)
		}
		e.Emit(0x4c, 0x8b, 0x2c, 0x24)
		e.Emit(0x4c, 0x8b, 0x74, 0x24, 0x08)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 32, &doneJumps)
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33, &doneJumps)
		e.Emit(0x48, 0x89, 0xdf)
		e.Emit(0xbe)
		emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 34, &doneJumps)
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 35, &doneJumps)
	}
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitDirectMunmapSharedPointerForTest(e, 0x18, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8) // mov eax, ebx
	e.AddRspImm32(48)
	emitWorkerTestRestoreAndReturn(e)

	childTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, childAt, childTarget)
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, &relocs, 1602, 0xdd55, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30)
	if futexFault {
		emitDirectInstallSyscallErrnoFilterForTest(e, linuxSysFutex, 5, 34)
	}
	e.Emit(0x4c, 0x89, 0xeb) // preserve child TLS
	e.Emit(0x4d, 0x8b, 0x2f)
	e.Emit(0x4d, 0x8b, 0x77, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 31)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 32)
	if doubleFinish {
		emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	}
	e.Emit(0x48, 0x89, 0xdf)
	e.Emit(0xbe)
	emitWorkerUint32ForTest(e, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 33)
	emitWorkerChildExitForTest(e, 0)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func emitRemoteWaitChildForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitLifecycleWait4ForTest(e)
	e.TestRaxRax()
	waitedAt := e.JgRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, waitedAt)
	e.MovEaxFromRspDisp(0)
	e.Emit(0x89, 0xc2)
	e.Emit(0xc1, 0xe8, 0x08)
	e.Emit(0x25, 0xff, 0, 0, 0)
	e.TestEaxEax()
	exitedAt := e.JnzRel32()
	e.Emit(0x83, 0xe2, 0x7f)
	e.TestEdxEdx()
	okAt := e.JzRel32()
	e.MovEaxEdx()
	*doneJumps = append(*doneJumps, e.JmpRel32())
	patchMemoryRuntimeJump(e, exitedAt, len(e.Buf))
	*doneJumps = append(*doneJumps, e.JmpRel32())
	patchMemoryRuntimeJump(e, okAt, len(e.Buf))
}
