//go:build linux && amd64

package memrt

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type actorTaskProducerCaseV2 uint8

const (
	actorTaskProducerSuccessV2 actorTaskProducerCaseV2 = iota
	actorTaskProducerStaleGenerationV2
	actorTaskProducerInactiveRuntimeV2
)

// The producer owns the Actor mmap and descriptor. The existing test-only
// root probe and Runtime-row setup create independent Memory prerequisites;
// they are not a production Runtime owner producer or admission proof.
func TestLinuxX64ActorTaskOwnerBootstrapV2RealMemoryBinding(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	producer, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, task := range []bool{false, true} {
		t.Run(fmt.Sprintf("task-%v", task), func(t *testing.T) {
			main := actorTaskProducerRealMemoryMainV2(
				t, root, actorTaskProducerSuccessV2, task,
			)
			path := linkMemoryRuntimeObjectsForTest(
				t, "actor-task-producer-real", main, full, maintenance, query, producer,
			)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

// Each failure executes the actual Memory binder after the producer's mmap.
// Ptrace proves that the rollback syscall receives the same base and exact
// 3,670,016-byte original length, and the native main checks no Actor entry
// was published. A rejected first attempt permanently burns the guard.
func TestLinuxX64ActorTaskOwnerBootstrapV2RealMemoryRollback(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	producer, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	for _, test := range []struct {
		name string
		mode actorTaskProducerCaseV2
	}{
		{"stale-full-generation", actorTaskProducerStaleGenerationV2},
		{"inactive-runtime-row", actorTaskProducerInactiveRuntimeV2},
	} {
		t.Run(test.name, func(t *testing.T) {
			main := actorTaskProducerRealMemoryMainV2(t, root, test.mode, false)
			path := linkMemoryRuntimeObjectsForTest(
				t, "actor-task-producer-rollback", main, full, maintenance, producer,
			)
			traceActorTaskProducerRollbackV2(t, path)
		})
	}
}

func actorTaskProducerRealMemoryMainV2(
	t *testing.T, root maintenanceRootProbeForTest,
	mode actorTaskProducerCaseV2, task bool,
) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitMaintenanceLoadExactRootForTest(e, &relocs, root)
	emitTestMovRegReg(e, testRegR15, testRegRax)
	runtimeShape, _ := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
	)
	emitLifecycleMmapForTest(e, runtimeShape.ArenaBytes)
	emitLifecycleMmapCheckForTest(e, 2, &done)
	emitTestMovRegReg(e, testRegR12, testRegRax)
	emitActorBindDescriptorForTest(e, runtimeShape, testRegR12, 1)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &done)
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.AddRdiImm32(128)
	e.MovRaxImm64(uint64(2)<<32 | 1)
	e.MovMem64RdiDispRax(0)
	e.MovRaxImm64(actorBindGenerationForTest)
	e.MovMem64RdiDispRax(8)
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range profile.Rows {
		if row.Kind == tobj.ObjectContractActorRuntimeIntegratedV1 {
			emitMemoryRuntimeDigestAtRdi(e, row.Digest, 32)
		}
	}
	emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegImm64(e, testRegRsi, linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainExternalV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	emitTestMovRegImm64(e, testRegR8, 3)
	emitTestMovRegImm64(e, testRegR9, actorBindGenerationForTest)
	emitDomainOpenStackTailForTest(e, &relocs, 536870912)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &done)
	emitTestMovRegReg(e, testRegR14, testRegRdx)
	emitTestMovRegReg(e, testRegRbx, testRegRcx)
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	rowState := int32(2) // ACTIVE Runtime owner row
	if mode == actorTaskProducerInactiveRuntimeV2 {
		rowState = 1 // INITIALIZING, independently rejected by Memory
	}
	e.MovMem32RdiDispImm32(128, rowState)
	producerGeneration := actorBindGenerationForTest
	if mode == actorTaskProducerStaleGenerationV2 {
		producerGeneration = actorBindGenerationForTest & 0xffff_ffff
	}
	emitTestMovRegImm64(e, testRegRdi, producerGeneration)
	emitRuntimeCallForTest(e, &relocs, trustedunits.ActorTaskOwnerBootstrapSymbolV2)
	if mode != actorTaskProducerSuccessV2 {
		e.TestRaxRax()
		zero := e.JzRel32()
		emitLifecycleFailureForTest(e, 5, &done)
		patchMemoryRuntimeJump(e, zero, len(e.Buf))
		emitActorBindPublicationCheckForTest(e, false, &done)
		// The one-shot failure must not allocate or attempt a second bind.
		emitTestMovRegImm64(e, testRegRdi, actorBindGenerationForTest)
		emitRuntimeCallForTest(e, &relocs, trustedunits.ActorTaskOwnerBootstrapSymbolV2)
		e.TestRaxRax()
		stillZero := e.JzRel32()
		emitLifecycleFailureForTest(e, 6, &done)
		patchMemoryRuntimeJump(e, stillZero, len(e.Buf))
		emitActorBindPublicationCheckForTest(e, false, &done)
	} else {
		e.TestRaxRax()
		nonzero := e.JnzRel32()
		emitLifecycleFailureForTest(e, 7, &done)
		patchMemoryRuntimeJump(e, nonzero, len(e.Buf))
		emitTestMovRegReg(e, testRegR13, testRegRax)
		actorShape, _ := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
			runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
			actorBindGenerationForTest,
		)
		emitActorBindDescriptorForTest(e, actorShape, testRegR13, actorBindGenerationForTest)
		emitActorBindPublicationCheckForTest(e, true, &done)
		// Check both boundary rows before any Actor/Task child is constructed.
		for _, ordinal := range []uint32{0, 4095} {
			emitActorDomainRowAddressForTest(e, ordinal)
			e.MovRaxFromRdiDisp(512)
			e.CmpRaxImm32(1)
			matched := e.JzRel32()
			emitLifecycleFailureForTest(e, 8, &done)
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
		const ordinal = uint32(127)
		emitActorQuerySetupForTest(e, &relocs, &done, task, ordinal)
		emitActorQueryCallForTest(e, &relocs, task, ordinal, nil)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 9, &done)
		emitActorQuerySnapshotForTest(e, ordinal, false, &done)
		emitActorDomainUnlockedForTest(e, &done)
		emitActorDomainCloseForTest(e, &relocs, task, ordinal)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 10, &done)
		emitActorQueryCallForTest(e, &relocs, task, ordinal, nil)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 11, &done)
		emitActorDomainUnlockedForTest(e, &done)
	}
	emitMaintenanceTestEpilogue(e, done)
	main := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	main.RequirementProfile = &profile
	return main
}

func traceActorTaskProducerRollbackV2(t *testing.T, path string) {
	t.Helper()
	// Every ptrace request must come from the thread that started the tracee.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	command.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer command.Process.Release()
	pid := command.Process.Pid
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil || !status.Stopped() {
		t.Fatalf("initial ptrace stop: %v, status %v", err, status)
	}
	if err := syscall.PtraceSetOptions(pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	entry := true
	var actorBase uint64
	actorMmapCount, actorUnmapCount := 0, 0
	for {
		if err := syscall.PtraceSyscall(pid, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() {
			if status.ExitStatus() != 0 {
				t.Fatalf("native rollback exit status %d", status.ExitStatus())
			}
			break
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP|0x80 {
			t.Fatalf("unexpected native rollback stop %v", status)
		}
		var regs syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
			t.Fatal(err)
		}
		if entry && regs.Orig_rax == syscall.SYS_MMAP && regs.Rsi == 3_670_016 {
			if regs.Rdi != 0 || regs.Rdx != syscall.PROT_READ|syscall.PROT_WRITE ||
				regs.R10 != syscall.MAP_PRIVATE|syscall.MAP_ANON ||
				regs.R8 != ^uint64(0) || regs.R9 != 0 {
				t.Fatalf("Actor mmap arguments: %+v", regs)
			}
			actorMmapCount++
		}
		if !entry && regs.Orig_rax == syscall.SYS_MMAP && regs.Rsi == 3_670_016 {
			actorBase = regs.Rax
		}
		if entry && regs.Orig_rax == syscall.SYS_MUNMAP && regs.Rsi == 3_670_016 {
			if actorBase == 0 || regs.Rdi != actorBase {
				t.Fatalf("Actor rollback unmap base = %#x, want %#x", regs.Rdi, actorBase)
			}
			actorUnmapCount++
		}
		entry = !entry
	}
	if ctx.Err() != nil {
		t.Fatalf("native rollback timeout: %v", ctx.Err())
	}
	if actorMmapCount != 1 || actorUnmapCount != 1 {
		t.Fatalf("Actor rollback syscalls mmap=%d munmap=%d, want one each",
			actorMmapCount, actorUnmapCount)
	}
}
