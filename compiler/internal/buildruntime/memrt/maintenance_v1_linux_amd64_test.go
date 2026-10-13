//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64TypedOwnerMaintenanceBindsCanonicalDescriptorOnce(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	mainObject := typedOwnerMaintenanceNativeMainForTest(t)
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"typed-owner-maintenance-bind",
		mainObject,
		full,
		maintenance,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64TypedOwnerMaintenanceUsesDistinctIslandHeaderDigest(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	mainObject := typedOwnerIslandMaintenanceNativeMainForTest(t)
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"typed-owner-maintenance-island-digest",
		mainObject,
		full,
		maintenance,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64WorkerMaintenanceValidatesBoundsAndEmptyRemoteDrain(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	mainObject := workerMaintenanceEmptyDrainMainForTest(t)
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"worker-maintenance-empty-drain",
		mainObject,
		full,
		maintenance,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64WorkerMaintenanceDrainsForeignDirectDrop(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	mainObject := workerMaintenanceRemoteDropMainForTest(t, 32769)
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"worker-maintenance-remote-direct",
		mainObject,
		full,
		maintenance,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64WorkerMaintenanceDrainsForeignSpanDrop(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	mainObject := workerMaintenanceRemoteDropMainForTest(t, 20)
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"worker-maintenance-remote-span",
		mainObject,
		full,
		maintenance,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64WorkerMaintenanceRejectsForgedProcessAuthorityDigest(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	rootProbe := maintenanceExactRootProbeForTest(t, full)
	mainObject := workerMaintenanceRemoteDropMainForTest(t, 32769, rootProbe)
	path := linkMemoryRuntimeObjectsForTest(
		t,
		"worker-maintenance-forged-process-authority",
		mainObject,
		full,
		maintenance,
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("forged authority run = %v, output=%q", runErr, output)
	}
	if len(output) != 0 {
		t.Fatalf("forged authority output = %q, want empty", output)
	}
}

func TestLinuxX64WorkerMaintenanceRawOSErrorRetainsNodeAndCountersBeforeFixedFatal(
	t *testing.T,
) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	maintenance, err := BuildLinuxX64MaintenanceObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64MaintenanceObject: %v", err)
	}
	rootProbe := maintenanceExactRootProbeForTest(t, full)
	for _, round := range []struct {
		name           string
		requested      uint32
		failingSyscall uint32
	}{
		{"madvise", 32769, linuxSysMadvise},
		{"mprotect", 32769, linuxSysMprotect},
		{"munmap", linuxX64MemoryLargeCacheMaxBytes + 4096, linuxSysMunmap},
	} {
		t.Run(round.name, func(t *testing.T) {
			mainObject := workerMaintenanceRemoteDropMainWithOptionsForTest(
				t,
				round.requested,
				workerMaintenanceRemoteDropOptionsForTest{
					rootProbe:                 &rootProbe,
					maintenanceOSErrorSyscall: round.failingSyscall,
				},
			)
			path := linkMemoryRuntimeObjectsForTest(
				t,
				"worker-maintenance-os-error-"+round.name,
				mainObject,
				full,
				maintenance,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("run = %v, output=%q", runErr, output)
			}
			const want = "memrt_maintenance_os_error"
			if string(output) != want {
				t.Fatalf("output = %q, want %q", output, want)
			}
		})
	}
}

type maintenanceRootProbeForTest struct {
	symbol     string
	relocDelta int32
}

func maintenanceExactRootProbeForTest(
	t *testing.T,
	full *tobj.Object,
) maintenanceRootProbeForTest {
	t.Helper()
	var start uint32
	end := uint32(len(full.Code))
	found := false
	for _, symbol := range full.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeInitV2Symbol {
			start = symbol.Offset
			found = true
			break
		}
	}
	if !found {
		t.Fatal("exact full provider lacks init_v2")
	}
	for _, symbol := range full.Symbols {
		if symbol.Offset > start && symbol.Offset < end {
			end = symbol.Offset
		}
	}
	for _, reloc := range full.Relocs {
		if reloc.Kind == tobj.RelocDataDisp32 && reloc.At >= start && reloc.At < end {
			return maintenanceRootProbeForTest{
				symbol:     runtimeabi.MemoryRuntimeInitV2Symbol,
				relocDelta: int32(reloc.At - start),
			}
		}
	}
	t.Fatal("exact full provider init_v2 lacks its private-root relocation")
	return maintenanceRootProbeForTest{}
}

func workerMaintenanceRemoteDropMainForTest(
	t *testing.T,
	requested uint32,
	rootProbe ...maintenanceRootProbeForTest,
) *tobj.Object {
	t.Helper()
	if len(rootProbe) > 1 {
		t.Fatal("worker maintenance test accepts at most one root probe")
	}
	options := workerMaintenanceRemoteDropOptionsForTest{}
	if len(rootProbe) == 1 {
		options.rootProbe = &rootProbe[0]
		options.forgeProcessAuthority = true
	}
	return workerMaintenanceRemoteDropMainWithOptionsForTest(t, requested, options)
}

type workerMaintenanceRemoteDropOptionsForTest struct {
	rootProbe                 *maintenanceRootProbeForTest
	forgeProcessAuthority     bool
	maintenanceOSErrorSyscall uint32
}

type maintenanceSignalPatchesForTest struct {
	handler  int
	restorer int
}

func workerMaintenanceRemoteDropMainWithOptionsForTest(
	t *testing.T,
	requested uint32,
	options workerMaintenanceRemoteDropOptionsForTest,
) *tobj.Object {
	t.Helper()
	if (options.forgeProcessAuthority || options.maintenanceOSErrorSyscall != 0) &&
		options.rootProbe == nil {
		t.Fatal("worker maintenance intrusive test requires the exact root probe")
	}
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 24)
	doneJumps := make([]int, 0, 32)
	var signalPatches maintenanceSignalPatchesForTest
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		40,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 3201, 0x8811, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		41,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx (owner TLS)
	emitDirectAllocateForTest(e, &relocs, requested, 16, 0)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		42,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 43, &doneJumps)
	e.MovR15Rax()
	e.Emit(0x48, 0x8b, 0x04, 0x24)
	e.Emit(0x49, 0x89, 0x07) // shared payload
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)
	e.Emit(0x49, 0x89, 0x47, 0x08) // shared token

	emitWorkerAttachForTest(e, &relocs, 3202, 0x8822, 0, 2)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		44,
		&doneJumps,
	)
	e.Emit(0x49, 0x89, 0xd5) // prepared TLS
	emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
	emitLifecycleMmapCheckForTest(e, 45, &doneJumps)
	e.Emit(0x49, 0x89, 0xc6)
	childAt := emitWorkerCloneSetTLSForTest(e, 46, &doneJumps)
	e.Emit(0x41, 0xc7, 0x47, 0x20, 1, 0, 0, 0)
	emitRemoteWaitChildForTest(e, 47, &doneJumps)
	if options.maintenanceOSErrorSyscall != 0 {
		emitMaintenanceLoadExactRootForTest(e, &relocs, *options.rootProbe)
		e.Emit(0x49, 0x89, 0xc4) // mov r12, rax (exact process root)
		e.Emit(0x4d, 0x8b, 0x2f) // mov r13, [r15] (queued payload)
		signalPatches = emitMaintenanceInstallSIGSYSHandlerForTest(e)
		emitMaintenanceInstallOSErrorFilterForTest(
			e,
			options.maintenanceOSErrorSyscall,
			84,
		)
	}
	if options.forgeProcessAuthority {
		emitMaintenanceForgeProcessAuthorityDigestForTest(
			e,
			&relocs,
			*options.rootProbe,
		)
	}

	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(1)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		48,
		&doneJumps,
	)
	e.CmpRdxImm32(1)
	progressAt := e.JzRel32()
	emitLifecycleFailureForTest(e, 49, &doneJumps)
	patchRuntimeJumpForTest(e, progressAt)

	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		50,
		&doneJumps,
	)
	// Shutdown is reachable only from FROZEN; the exit coordinator runs the
	// whole trim/freeze/shutdown/seal sequence the binding contract requires.
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		51,
		&doneJumps,
	)
	e.XorEaxEax()
	parentDoneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, parentDoneAt)
	}
	e.Emit(0x89, 0xc3)
	emitDirectMunmapSharedPointerForTest(e, 0x18, lifecycleChildStackBytes)
	e.MovRdiR15()
	e.MovEsiImm32(lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Emit(0x89, 0xd8) // mov eax, ebx
	e.AddRspImm32(112)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()

	patchMemoryRuntimeJump(e, childAt, len(e.Buf))
	waitAt := len(e.Buf)
	e.Emit(0x41, 0x83, 0x7f, 0x20, 0)
	startedAt := e.JnzRel32()
	e.Emit(0xf3, 0x90)
	waitJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, waitJumpAt, waitAt)
	patchRuntimeJumpForTest(e, startedAt)
	emitWorkerAttachForTest(e, &relocs, 3202, 0x8822, 13, 3)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 60)
	e.Emit(0x4c, 0x89, 0xeb) // preserve child TLS
	e.Emit(0x4d, 0x8b, 0x2f)
	e.Emit(0x4d, 0x8b, 0x77, 0x08)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 61)
	emitDirectDropCallForTest(e, &relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 62)
	e.Emit(0x48, 0x89, 0xdf)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 63)
	emitWorkerChildExitForTest(e, 0)

	if options.maintenanceOSErrorSyscall != 0 {
		handlerAt := len(e.Buf)
		emitMaintenanceOSErrorSIGSYSHandlerForTest(e, requested)
		restorerAt := len(e.Buf)
		e.MovEaxImm32(15) // rt_sigreturn
		e.Syscall()
		e.Emit(0x0f, 0x0b)
		patchMemoryRuntimeJump(e, signalPatches.handler, handlerAt)
		patchMemoryRuntimeJump(e, signalPatches.restorer, restorerAt)
	}

	mainObject := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("worker maintenance remote main profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	return mainObject
}

func emitMaintenanceInstallSIGSYSHandlerForTest(
	e *x64.Emitter,
) maintenanceSignalPatchesForTest {
	const (
		linuxSysRtSigaction = 13
		linuxSIGSYS         = 31
		linuxSARestorer     = 0x04000000
	)
	e.SubRspImm32(32)
	handlerAt := e.LeaRaxRipDisp()
	e.MovMem64RspDispRax(0)
	e.MovRaxImm64(linuxSARestorer)
	e.MovMem64RspDispRax(8)
	restorerAt := e.LeaRaxRipDisp()
	e.MovMem64RspDispRax(16)
	e.XorEaxEax()
	e.MovMem64RspDispRax(24)
	e.MovEdiImm32(linuxSIGSYS)
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.XorEdxEdx()
	e.Emit(0x41, 0xba, 0x08, 0x00, 0x00, 0x00) // mov r10d, 8
	e.MovEaxImm32(linuxSysRtSigaction)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, 82)
	e.AddRspImm32(32)
	return maintenanceSignalPatchesForTest{handler: handlerAt, restorer: restorerAt}
}

func emitMaintenanceInstallOSErrorFilterForTest(
	e *x64.Emitter,
	failingSyscall uint32,
	failureCode uint32,
) {
	const (
		prctlSyscall       = 157
		prSetSeccomp       = 22
		prSetNoNewPrivs    = 38
		seccompModeFilter  = 2
		bpfLoadWordAbs     = 0x20
		bpfJumpEqual       = 0x15
		bpfReturn          = 0x06
		seccompReturnTrap  = 0x00030000
		seccompReturnErrno = 0x00050000
		seccompReturnAllow = 0x7fff0000
	)
	filters := []uint64{
		bpfLoadWordAbs,
		uint64(failingSyscall)<<32 | 1<<24 | bpfJumpEqual,
		uint64(seccompReturnErrno|5)<<32 | bpfReturn,
		uint64(linuxSysExitGroup)<<32 | 1<<24 | bpfJumpEqual,
		uint64(seccompReturnTrap)<<32 | bpfReturn,
		uint64(seccompReturnAllow)<<32 | bpfReturn,
	}
	e.SubRspImm32(64)
	for index, filter := range filters {
		emitDomainStoreRspQwordForTest(e, byte(index*8), filter)
	}
	emitDomainStoreRspQwordForTest(e, 48, uint64(len(filters)))
	e.Emit(0x48, 0x8d, 0x04, 0x24) // lea rax, [rsp]
	e.MovMem64RspDispRax(56)
	e.MovEdiImm32(prSetNoNewPrivs)
	e.MovEsiImm32(1)
	e.XorEdxEdx()
	e.Emit(0x45, 0x31, 0xd2) // xor r10d, r10d
	e.Emit(0x45, 0x31, 0xc0) // xor r8d, r8d
	e.MovEaxImm32(prctlSyscall)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, failureCode)
	e.MovEdiImm32(prSetSeccomp)
	e.MovEsiImm32(seccompModeFilter)
	e.Emit(0x48, 0x8d, 0x54, 0x24, 0x30) // lea rdx, [rsp+48]
	e.Emit(0x45, 0x31, 0xd2)
	e.Emit(0x45, 0x31, 0xc0)
	e.MovEaxImm32(prctlSyscall)
	e.Syscall()
	emitDomainChildRequireZeroForTest(e, failureCode+1)
	e.AddRspImm32(64)
}

func emitMaintenanceOSErrorSIGSYSHandlerForTest(e *x64.Emitter, requested uint32) {
	// The fatal path must reach exit_group with the current queue node still
	// linked and all ownership counters unchanged. The SIGSYS trap replaces
	// only that final exit_group so this handler can inspect the native state.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12 (exact root)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRdxRdx()
	arenaAt := e.JnzRel32()
	emitWorkerChildExitForTest(e, 90)
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx (owner TLS)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.MovEaxEax()
	e.TestRaxRax()
	handleAt := e.JnzRel32()
	emitWorkerChildExitForTest(e, 91)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.AddRaxImm32(-1)
	e.CmpRaxImm32(linuxX64MemoryRemoteRouteCount - 1)
	boundedAt := emitAllocateJbeRel32(e)
	emitWorkerChildExitForTest(e, 92)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.AddRaxRdx()
	e.Emit(0x49, 0x89, 0xc0) // mov r8, rax (route)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	e.TestRaxRax()
	shardAt := e.JnzRel32()
	emitWorkerChildExitForTest(e, 93)
	patchMemoryRuntimeJump(e, shardAt, len(e.Buf))
	e.AddRaxImm32(
		linuxX64MemoryRemoteShardLanesOffset +
			8*linuxX64MemoryRemoteLaneBytes,
	)
	e.Emit(0x49, 0x89, 0xc1) // mov r9, rax (direct lane)
	e.Emit(0x4c, 0x89, 0xcf) // mov rdi, r9
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteLaneHeadOffset)
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax, r13 (queued payload)
	headAt := e.JzRel32()
	emitWorkerChildExitForTest(e, 94)
	patchMemoryRuntimeJump(e, headAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xef) // mov rdi, r13
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x4c, 0x89, 0xca) // mov rdx, r9
	e.AddRdxImm32(linuxX64MemoryRemoteLaneStubOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	nextAt := e.JzRel32()
	emitWorkerChildExitForTest(e, 105)
	patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	e.Emit(0x4c, 0x89, 0xcf) // mov rdi, r9
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRemoteLaneCountOffset, 1, 95,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRemoteLaneLogicalBytesOffset, uint64(requested), 96,
	)
	e.Emit(0x4c, 0x89, 0xc7) // mov rdi, r8
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRemoteRoutePendingCountOffset, 1, 97,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRemoteRoutePendingLogicalOffset, uint64(requested), 98,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRemoteRouteOwnerLiveCountOffset, 1, 99,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRemoteRouteOwnerLiveLogicalOffset, uint64(requested), 100,
	)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRootRemoteCountOffset, 1, 101,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRootRemoteLogicalBytesOffset, uint64(requested), 102,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRootLiveCountOffset, 1, 103,
	)
	emitMaintenanceSignalRequireQwordForTest(
		e, linuxX64MemoryRootLiveLogicalBytesOffset, uint64(requested), 104,
	)
	emitWorkerChildExitForTest(e, uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
}

func emitMaintenanceSignalRequireQwordForTest(
	e *x64.Emitter,
	offset int32,
	want uint64,
	failureCode uint32,
) {
	e.MovRaxFromRdiDisp(offset)
	emitDomainMovRdxImm64(e, want)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	matchedAt := e.JzRel32()
	emitWorkerChildExitForTest(e, failureCode)
	patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
}

func emitMaintenanceForgeProcessAuthorityDigestForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	rootProbe maintenanceRootProbeForTest,
) {
	emitMaintenanceLoadExactRootForTest(e, relocs, rootProbe)
	e.MovRdiRax()
	e.AddRdiImm32(
		linuxX64MemoryRootProcessAuthorityRecordOffset +
			linuxX64MemoryAuthorityProviderDigestOffset,
	)
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x48, 0x83, 0xf0, 0x01) // xor rax, 1
	e.MovMem64RdiDispRax(0)
}

func emitMaintenanceLoadExactRootForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	rootProbe maintenanceRootProbeForTest,
) {
	functionAt := e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocFuncAddrDisp32,
		At:   uint32(functionAt),
		Name: rootProbe.symbol,
	})
	e.AddRaxImm32(rootProbe.relocDelta)
	e.Emit(0x48, 0x63, 0x10)             // movsxd rdx, dword ptr [rax]
	e.Emit(0x48, 0x8d, 0x44, 0x10, 0x04) // lea rax, [rax+rdx+4]
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryRootAlignment - 1)
	e.AndRdiImm32(-linuxX64MemoryRootAlignment)
	e.MovRaxRdi()
}

func workerMaintenanceEmptyDrainMainForTest(t *testing.T) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 16)
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		20,
		&doneJumps,
	)
	emitWorkerAttachForTest(e, &relocs, 3101, 0x7711, 0, 1)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		21,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xd3) // mov rbx, rdx (current TLS)

	for _, row := range []struct {
		maxItems uint32
		flags    uint32
		want     runtimeabi.MemoryRuntimeV2StatusCode
		failure  uint32
	}{
		{0, 1, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 22},
		{65, 1, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 23},
		{1, 2, runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 24},
		{1, 0, runtimeabi.MemoryRuntimeV2StatusOK, 25},
		{1, 1, runtimeabi.MemoryRuntimeV2StatusOK, 26},
	} {
		e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
		e.MovEsiImm32(row.maxItems)
		e.MovEdxImm32(row.flags)
		emitRuntimeCallForTest(
			e,
			&relocs,
			runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
		)
		emitLifecycleStatusCheckForTest(e, row.want, row.failure, &doneJumps)
		e.TestRdxRdx()
		zeroProgressAt := e.JzRel32()
		emitLifecycleFailureForTest(e, row.failure+20, &doneJumps)
		patchRuntimeJumpForTest(e, zeroProgressAt)
	}

	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		27,
		&doneJumps,
	)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(1)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e,
		&relocs,
		runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		28,
		&doneJumps,
	)
	// Shutdown is reachable only from FROZEN; the exit coordinator runs the
	// whole trim/freeze/shutdown/seal sequence the binding contract requires.
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		29,
		&doneJumps,
	)
	emitMaintenanceTestEpilogue(e, doneJumps)

	mainObject := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("worker maintenance main profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	return mainObject
}

func typedOwnerMaintenanceNativeMainForTest(t *testing.T) *tobj.Object {
	t.Helper()
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		1,
	)
	if !ok {
		t.Fatal("Runtime typed-owner descriptor is unavailable")
	}

	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 8)
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		1,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, shape.ArenaBytes)
	emitLifecycleMmapCheckForTest(e, 2, &doneJumps)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax

	emitMaintenanceDescriptorQword(e, 0, uint64(96)<<32|2)
	emitMaintenanceDescriptorQword(
		e,
		8,
		uint64(shape.OwnerKindMask)<<32|uint64(shape.ResolverClass),
	)
	e.Emit(0x4c, 0x89, 0xe0) // mov rax, r12
	e.MovMem64RspDispRax(16)
	emitMaintenanceDescriptorQword(e, 24, 1)
	emitMaintenanceDescriptorQword(
		e,
		32,
		uint64(shape.RowBytes)<<32|uint64(shape.ArenaBytes),
	)
	emitMaintenanceDescriptorQword(
		e,
		40,
		uint64(shape.StateOffset)<<32|uint64(shape.RowCount),
	)
	emitMaintenanceDescriptorQword(
		e,
		48,
		uint64(shape.DomainOffset)<<32|uint64(shape.GenerationOffset),
	)
	emitMaintenanceDescriptorQword(
		e,
		56,
		uint64(shape.ResolverProfile)<<32|uint64(shape.AuthorityOffset),
	)
	for word := 0; word < 4; word++ {
		emitMaintenanceDescriptorQword(
			e,
			int32(64+word*8),
			binary.LittleEndian.Uint64(shape.LayoutDigest[word*8:(word+1)*8]),
		)
	}

	// An invalid copied descriptor must not reserve or publish its entry.
	e.MovRaxFromRspDisp(64)
	e.Emit(0x48, 0x83, 0xf0, 0x01) // xor rax, 1
	e.MovMem64RspDispRax(64)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		3,
		&doneJumps,
	)
	e.MovRaxFromRspDisp(64)
	e.Emit(0x48, 0x83, 0xf0, 0x01) // xor rax, 1
	e.MovMem64RspDispRax(64)

	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		4,
		&doneJumps,
	)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		5,
		&doneJumps,
	)
	emitLifecycleMunmapIfMappedForTest(e, 12, shape.ArenaBytes)
	emitMaintenanceTestEpilogue(e, doneJumps)

	mainObject := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("typed-owner maintenance main profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	return mainObject
}

func typedOwnerIslandMaintenanceNativeMainForTest(
	t *testing.T,
	exercises ...func(*x64.Emitter, *[]tobj.Reloc, *[]int),
) *tobj.Object {
	t.Helper()
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		1,
	)
	if !ok {
		t.Fatal("Island typed-owner descriptor is unavailable")
	}
	islandProfile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementIslandBackingV1,
	)
	if err != nil {
		t.Fatalf("Island requirement profile: %v", err)
	}
	var islandLayoutDigest [32]byte
	for _, row := range islandProfile.Rows {
		if row.Kind == tobj.ObjectContractIslandLayoutV1 {
			islandLayoutDigest = row.Digest
			break
		}
	}
	if islandLayoutDigest == ([32]byte{}) || islandLayoutDigest == shape.LayoutDigest {
		t.Fatal("Island header and owner-descriptor digests are not distinct")
	}

	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 8)
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		1,
		&doneJumps,
	)
	emitLifecycleMmapForTest(e, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	emitLifecycleMmapCheckForTest(e, 2, &doneJumps)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax: complete Island mapping

	// Publish the exact dynamic header except for a deliberately substituted
	// owner-descriptor digest. The binder must reject it without reserving the
	// directory entry.
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, uint64(4096)<<32 | 1},
		{8, uint64(shape.RowBytes)<<32 | uint64(shape.ResolverClass)},
		{16, uint64(shape.RowCount)},
		{56, 1},
		{64, 96},
	} {
		emitDomainMovRdxImm64(e, field.value)
		e.MovMem64RdiDispRdx(field.offset)
	}
	for word := 0; word < 4; word++ {
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(shape.LayoutDigest[word*8:(word+1)*8]),
		)
		e.MovMem64RdiDispRdx(72 + int32(word*8))
	}

	emitMaintenanceDescriptorQword(e, 0, uint64(96)<<32|2)
	emitMaintenanceDescriptorQword(
		e,
		8,
		uint64(shape.OwnerKindMask)<<32|uint64(shape.ResolverClass),
	)
	e.Emit(0x4c, 0x89, 0xe0) // mov rax, r12
	e.AddRaxImm32(4096)
	e.MovMem64RspDispRax(16)
	emitMaintenanceDescriptorQword(e, 24, 1)
	emitMaintenanceDescriptorQword(
		e,
		32,
		uint64(shape.RowBytes)<<32|uint64(shape.ArenaBytes),
	)
	emitMaintenanceDescriptorQword(
		e,
		40,
		uint64(shape.StateOffset)<<32|uint64(shape.RowCount),
	)
	emitMaintenanceDescriptorQword(
		e,
		48,
		uint64(shape.DomainOffset)<<32|uint64(shape.GenerationOffset),
	)
	emitMaintenanceDescriptorQword(
		e,
		56,
		uint64(shape.ResolverProfile)<<32|uint64(shape.AuthorityOffset),
	)
	for word := 0; word < 4; word++ {
		emitMaintenanceDescriptorQword(
			e,
			int32(64+word*8),
			binary.LittleEndian.Uint64(shape.LayoutDigest[word*8:(word+1)*8]),
		)
	}

	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		3,
		&doneJumps,
	)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi, r12
	for word := 0; word < 4; word++ {
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(islandLayoutDigest[word*8:(word+1)*8]),
		)
		e.MovMem64RdiDispRdx(72 + int32(word*8))
	}
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		4,
		&doneJumps,
	)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		5,
		&doneJumps,
	)
	for _, exercise := range exercises {
		exercise(e, &relocs, &doneJumps)
	}
	emitLifecycleMunmapIfMappedForTest(
		e,
		12,
		runtimeabi.MemoryTypedOwnerIslandMappingBytesV2,
	)
	emitMaintenanceTestEpilogue(e, doneJumps)

	mainObject := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("typed-owner Island maintenance main profile: %v", err)
	}
	mainObject.RequirementProfile = &profile
	return mainObject
}

func emitMaintenanceDescriptorQword(e *x64.Emitter, offset int32, value uint64) {
	e.MovRaxImm64(value)
	e.MovMem64RspDispRax(offset)
}

func emitMaintenanceTypedOwnerBindCallForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
) {
	e.Emit(0x48, 0x89, 0xe7)             // mov rdi, rsp
	e.Emit(0xbe, 0x60, 0x00, 0x00, 0x00) // mov esi, 96
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol)
}

func emitMaintenanceTestPrologue(e *x64.Emitter) {
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.PushR15()
	e.SubRspImm32(112)
}

func emitMaintenanceTestEpilogue(e *x64.Emitter, doneJumps []int) {
	e.XorEaxEax()
	doneAt := len(e.Buf)
	for _, jump := range doneJumps {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
	e.AddRspImm32(112)
	e.PopR15()
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.Ret()
}
