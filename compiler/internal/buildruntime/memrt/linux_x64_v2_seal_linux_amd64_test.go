//go:build linux && amd64

package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const linuxSysGetpidForTest = 39
const linuxSysProcessVmWritevForTest = 311

func TestLinuxX64SealCoordinatorSealsControlPage(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	const name = "lifecycle-seal-dump"
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		sealDumpObjectForTest(),
		name,
	)
	output, runErr := exec.Command(path).Output()
	if runErr != nil {
		t.Fatalf("%s run = %v (exit code is the native failure code)", name, runErr)
	}
	if len(output) != teardownDumpBytes {
		t.Fatalf("dump = %d bytes, want %d", len(output), teardownDumpBytes)
	}
	page := output[16:][:linuxX64MemoryLifecycleControlPageBytes]
	authority := page[:linuxX64MemoryLifecycleAuthorityBytes]
	mutable := page[linuxX64MemoryLifecycleMutableOffset:][:linuxX64MemoryLifecycleMutableBytes]
	evidence := output[16+linuxX64MemoryLifecycleControlPageBytes:]
	evidence = evidence[:linuxX64MemoryLifecycleEvidenceBytes]
	plan := output[len(output)-linuxX64MemoryLifecyclePlanBytes:]
	u32 := func(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	u64 := func(b []byte, off int) uint64 { return binary.LittleEndian.Uint64(b[off:]) }
	if got := u64(authority, linuxX64MemoryLifecycleAuthorityControlOffset); got !=
		linuxX64MemoryLifecycleControlSealed {
		t.Fatalf("authority control = %#x, want SEALED_NONE1", got)
	}
	// COMPLETE progress for the empty external plan under an even sequence.
	if u64(authority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset) !=
		linuxX64MemoryEvidenceSequenceComplete ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalStateOffset) !=
			linuxX64MemoryExternalStateComplete ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalCursorOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalUnmapOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityLastStatusOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityPostRetryCountOffset) != 0 {
		t.Fatalf("external progress = %x", authority[176:244])
	}
	record := make([]byte, linuxX64MemoryExternalProgressBytes)
	binary.LittleEndian.PutUint32(record[linuxX64MemoryExternalProgressABIOffset:], 1)
	binary.LittleEndian.PutUint32(
		record[linuxX64MemoryExternalProgressBytesOffset:], linuxX64MemoryExternalProgressBytes,
	)
	binary.LittleEndian.PutUint64(record[linuxX64MemoryExternalProgressLifecycleOffset:], 1)
	copy(
		record[linuxX64MemoryExternalProgressPlanDigestOffset:],
		authority[linuxX64MemoryLifecycleAuthorityExternalPlanOffset:][:32],
	)
	binary.LittleEndian.PutUint32(
		record[linuxX64MemoryExternalProgressStateOffset:], linuxX64MemoryExternalStateComplete,
	)
	binary.LittleEndian.PutUint64(
		record[linuxX64MemoryExternalProgressSequenceOffset:],
		linuxX64MemoryEvidenceSequenceComplete,
	)
	binary.LittleEndian.PutUint64(
		record[linuxX64MemoryExternalProgressMainTIDOffset:],
		uint64(u32(authority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)),
	)
	progressDigest := sha256.Sum256(record)
	if !bytes.Equal(
		authority[linuxX64MemoryLifecycleAuthorityExternalProgressOffset:][:32], progressDigest[:],
	) {
		t.Fatal("external progress digest is not the COMPLETE record digest")
	}
	// The memrt terminal manifest and the immutable evidence are untouched.
	planDigest := sha256.Sum256(plan)
	manifestDigest := sha256.Sum256(mutable[:linuxX64MemoryManifestBytes])
	freezeSet := sha256.Sum256(evidence[linuxX64MemoryFreezeSetOffset:][:linuxX64MemoryFreezeSetBytes])
	externalPlan := evidence[linuxX64MemoryExternalPlanOffset:][:linuxX64MemoryExternalPlanBytes]
	externalPlanDigest := sha256.Sum256(externalPlan)
	if u32(mutable, linuxX64MemoryManifestStageOffset) != linuxX64MemoryTeardownStageRoot ||
		u64(mutable, linuxX64MemoryManifestStageBitmapOffset) !=
			linuxX64MemoryManifestStageBitmapTerminal ||
		u32(mutable, linuxX64MemoryManifestCursorKindOffset) != linuxX64MemoryTeardownCursorKindNone ||
		u64(mutable, linuxX64MemoryManifestUnmapCountOffset) !=
			uint64(u32(mutable, linuxX64MemoryManifestEntryCountOffset)) ||
		!bytes.Equal(mutable[linuxX64MemoryManifestDigestMutableOffset:][:32], manifestDigest[:]) ||
		!bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityManifestDigestOffset:][:32],
			manifestDigest[:]) ||
		!bytes.Equal(mutable[linuxX64MemoryManifestPlanDigestOffset:][:32], planDigest[:]) ||
		!bytes.Equal(evidence[linuxX64MemoryFreezeReceiptPlanDigestOffset:][:32], planDigest[:]) ||
		!bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset:][:32],
			freezeSet[:]) ||
		!bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityExternalPlanOffset:][:32],
			externalPlanDigest[:]) ||
		u32(externalPlan, linuxX64MemoryExternalPlanEntryCountOffset) != 0 {
		t.Fatal("terminal manifest or evidence digests changed under the seal")
	}
}

func TestLinuxX64SealCoordinatorRefusesEarlyAndForgedEntry(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	for _, tc := range []struct {
		name  string
		forge bool
	}{
		{"seal-at-frozen", false},
		{"seal-forged-root-gone", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
				sealFatalObjectForTest(tc.forge),
				"lifecycle-"+tc.name,
			)
			output, runErr := exec.Command(path).CombinedOutput()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
				t.Fatalf("fatal run = %v, output=%q", runErr, output)
			}
			if string(output) != runtimeabi.MemoryRuntimeV2LifecycleSealFatalMessage {
				t.Fatalf("fatal output = %q", output)
			}
		})
	}
}

// sealDumpObjectForTest drives the whole standalone lifecycle to SEALED:
// init, trim, quiesce CAS, freeze, coordinator, plan-driven shutdown, seal.
// It then proves the control page is read-only even for the kernel
// (process_vm_writev into the authority answers EFAULT while the same call
// into the stack succeeds), that every provider entry still answers
// SHUT_DOWN without touching the sealed page, and dumps the control page,
// the evidence and the plan in the teardown dump layout.
func sealDumpObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 10)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 240, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 241, &doneJumps)
	emitFreezeCoordinatorCASForTest(e, 242, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 243, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeCoordinatorSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 244, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 245, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlRootGone, 246, &doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemorySealCoordinatorSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 247, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlSealed, 248, &doneJumps,
	)
	// process_vm_writev(getpid(), lvec=[rsp+32,8], 1, rvec=[r13,8], 1, 0)
	// must answer -EFAULT: the sealed page has no writable mapping at all.
	e.SubRspImm32(64)
	e.Emit(0x48, 0x8d, 0x44, 0x24, 0x20) // lea rax, [rsp+32]
	e.Emit(0x48, 0x89, 0x04, 0x24)       // mov [rsp], rax
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x08) // mov qword [rsp+8], 8
	emitMemoryRuntimeUint32(e, 8)
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x10) // mov [rsp+16], r13
	e.Emit(0x48, 0xc7, 0x44, 0x24, 0x18) // mov qword [rsp+24], 8
	emitMemoryRuntimeUint32(e, 8)
	e.MovEaxImm32(linuxSysGetpidForTest)
	e.Syscall()
	e.Emit(0x48, 0x89, 0xc7)             // mov rdi, rax
	e.Emit(0x48, 0x89, 0xe6)             // mov rsi, rsp
	e.MovEdxImm32(1)                     // liovcnt
	e.Emit(0x4c, 0x8d, 0x54, 0x24, 0x10) // lea r10, [rsp+16]
	e.Emit(0x41, 0xb8)                   // mov r8d, 1 (riovcnt)
	emitMemoryRuntimeUint32(e, 1)
	e.Emit(0x45, 0x31, 0xc9) // xor r9d, r9d (flags)
	e.MovEaxImm32(linuxSysProcessVmWritevForTest)
	e.Syscall()
	e.Emit(0x48, 0x83, 0xf8, 0xf2) // cmp rax, -EFAULT
	emitWorkerCurrentFlagsCheckForTest(e, 249, &doneJumps)
	// Positive control: the same call into the stack transfers 8 bytes.
	e.Emit(0x48, 0x8d, 0x44, 0x24, 0x28) // lea rax, [rsp+40]
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x10) // mov [rsp+16], rax
	e.MovEaxImm32(linuxSysProcessVmWritevForTest)
	e.Syscall()
	e.Emit(0x48, 0x83, 0xf8, 0x08) // cmp rax, 8
	emitWorkerCurrentFlagsCheckForTest(e, 250, &doneJumps)
	e.AddRspImm32(64)
	// Provider entries gate on the sealed control without writing to it.
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 251, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 252, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 253, &doneJumps)
	e.Emit(0x4c, 0x89, 0x24, 0x24)       // mov [rsp], r12
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8], r13
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x48, 0x89, 0xe3) // mov rbx, rsp
	}, 16, 254, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x4c, 0x89, 0xeb) // mov rbx, r13
	}, linuxX64MemoryLifecycleControlPageBytes, 255, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x49, 0x8d, 0x9d) // lea rbx, [r13+evidence]
		emitRootDisp32ForTest(e, linuxX64MemoryLifecycleEvidenceOffset)
	}, linuxX64MemoryLifecycleEvidenceBytes, 256, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x49, 0x8d, 0x9d) // lea rbx, [r13+plan]
		emitRootDisp32ForTest(e, linuxX64MemoryLifecyclePlanOffset)
	}, linuxX64MemoryLifecyclePlanBytes, 257, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// sealFatalObjectForTest calls the seal coordinator too early (at FROZEN,
// the ROOT_GONE claim fails) or after forging ROOT_GONE_COORDINATOR1 from
// ACTIVE without any freeze (the claim succeeds, authentication fails).
func sealFatalObjectForTest(forgeRootGone bool) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 260, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 261, &doneJumps)
	if forgeRootGone {
		e.Emit(0x48, 0xb8) // movabs rax, active
		emitWorkerUint64ForTest(e, linuxX64MemoryLifecycleControlActive)
		e.Emit(0x48, 0xb9) // movabs rcx, root gone
		emitWorkerUint64ForTest(e, linuxX64MemoryLifecycleControlRootGone)
		e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x4d, 0x00) // lock cmpxchg [r13], rcx
		emitWorkerCurrentFlagsCheckForTest(e, 262, &doneJumps)
	} else {
		emitFreezeCoordinatorCASForTest(e, 263, &doneJumps)
		emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
		emitWorkerPackedStatusCheckForTest(e, 0, 264, &doneJumps)
		emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeCoordinatorSymbol)
		emitWorkerPackedStatusCheckForTest(e, 0, 265, &doneJumps)
	}
	emitRuntimeCallForTest(e, &relocs, linuxX64MemorySealCoordinatorSymbol)
	emitLifecycleFailureForTest(e, 266, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
