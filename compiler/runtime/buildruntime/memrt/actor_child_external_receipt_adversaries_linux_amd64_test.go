//go:build linux && amd64

package memrt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const actorChildAllSixChargedBytesV1 = 132_964_352

func actorChildEmitSixInitializedForReceiptTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	beforeMark func(*x64.Emitter, *[]tobj.Reloc, int),
) {
	emitActorChildInjectRootPhaseForTest(e, relocs)
	for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
		emitActorChildCreateKindForTest(e, relocs, kind,
			runtimeabi.MemoryActorChildCreateV1Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(310+kind), done)
		if beforeMark != nil {
			beforeMark(e, relocs, kind)
		}
		emitActorChildTokenCallForTest(e, relocs, kind,
			runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
			uint32(320+kind), done)
	}
	emitTestMovRegReg(e, testRegRdi, testRegR14)
	emitTestMovRegReg(e, testRegRsi, testRegRbx)
	emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildrenCommitV1Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 330, done)
	emitWorkerAttachForTest(e, relocs, 7310, 0, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 331, done)
	emitTestMovRspReg(e, 80, testRegRdx)
	emitActorChildDomainCountersForTest(e, actorChildAllSixChargedBytesV1, 6, 332, done)
}

func actorChildEmitDetachCloseForReceiptTest(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
	emitTestMovRegRsp(e, testRegRdi, 80)
	e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 390, done)
	emitActorChildCloseAfterAbortForTest(e, relocs, done)
}

func actorChildRunFatalReceiptTest(t *testing.T, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("native Actor child fatal path timed out: %v", ctx.Err())
	}
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) ||
		string(output) != "actor_child_external_state_error\n" {
		t.Fatalf("native Actor child fatal path: exit=%v output=%q", err, output)
	}
}

func actorChildPrepareOneForReceiptTest(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
	emitActorChildPrepareForTest(e, relocs, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 340, done)
	emitActorChildDomainCountersForTest(e, actorChildAllSixChargedBytesV1, 6, 341, done)
}

// The source fixture injects root, ACTIVE phase and main TID. It uses the real
// Memory root/domain, six native charged mmap calls and the real SHA routine.
// No selected Actor caller or post-join authority is inferred from this run.
func TestLinuxX64ActorChildNonzeroWholeImageDigestAndReceiptReplay(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	fullBefore, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	actorChildZeroReceiptDataForTest(t, child)
	var image [262_144]byte
	binary.LittleEndian.PutUint32(image[0:4], 0x12345678)
	binary.LittleEndian.PutUint32(image[len(image)-4:], 0x9abcdef0)
	digest := sha256.Sum256(image[:])
	copy(child.Data[actorChildFixtureDigestOffsetV1:actorChildFixtureDigestOffsetV1+32], digest[:])
	copy(
		child.Data[actorChildFixtureReceiptOffsetV1+80:actorChildFixtureReceiptOffsetV1+112],
		digest[:],
	)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			actorChildEmitSixInitializedForReceiptTest(e, relocs, done,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, kind int) {
					if kind != 1 {
						return
					}
					emitActorChildOutAddressForTest(e, relocs, 1)
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutBaseOffsetV1)
					e.MovRdiRax()
					e.MovMem32RdiDispImm32(0, 0x12345678)
					e.MovMem32RdiDispImm32(int32(len(image)-4), -1698898192)
				})
			charged := uint32(actorChildAllSixChargedBytesV1)
			for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
				descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
					runtimeabi.MemoryActorChildKindV1(kind))
				emitActorChildPrepareForTest(e, relocs, kind)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(350+kind), done)
				emitActorChildTokenCallForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildUnmapOnceV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(360+kind), done)
				emitActorChildRequireRawUnmapForTest(e, relocs, kind, done)
				emitActorChildDomainCountersForTest(e, charged,
					uint32(runtimeabi.MemoryActorChildCountV1-kind+1),
					uint32(370+kind), done)
				emitActorChildFinalizeReceiptForTest(e, relocs, kind)
				emitActorChildReleaseForTest(e, relocs, kind)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(380+kind), done)
				charged -= uint32(descriptor.Extent)
				emitActorChildDomainCountersForTest(e, charged,
					uint32(runtimeabi.MemoryActorChildCountV1-kind),
					uint32(400+kind), done)
				if kind == 1 {
					emitActorChildReleaseForTest(e, relocs, 1)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
						411, done)
					emitActorChildDomainCountersForTest(e, charged, 5, 412, done)
				}
			}
			actorChildEmitDetachCloseForReceiptTest(e, relocs, done)
		})
	fullAfter, err := tobj.MarshalObject(full)
	if err != nil || !bytes.Equal(fullBefore, fullAfter) {
		t.Fatal("nonzero receipt fixture modified the full Memory provider")
	}
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-nonzero-hash",
		main, full, maintenance, child)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

// The expected zero-image digest cannot authorize a VMA with a nonzero final
// word. The mismatch is found at prepare, before any unmap or charge release.
func TestLinuxX64ActorChildNonzeroContentHashMismatchFailsClosed(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	actorChildZeroReceiptDataForTest(t, child)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			actorChildEmitSixInitializedForReceiptTest(e, relocs, done,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, kind int) {
					if kind != 1 {
						return
					}
					emitActorChildOutAddressForTest(e, relocs, 1)
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutBaseOffsetV1)
					e.MovRdiRax()
					e.MovMem32RdiDispImm32(262_144-4, 1)
				})
			emitActorChildPrepareForTest(e, relocs, 1)
			emitLifecycleFailureForTest(e, 413, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-bad-content-hash",
		main, full, maintenance, child)
	actorChildRunFatalReceiptTest(t, path)
}

// A precomputed receipt hash cannot make a wrong rank match the protected row.
// Native counters and a raw-unmap probe run before the fatal release attempt.
// The child process exits on corruption, so no post-exit counter is claimed.
func TestLinuxX64ActorChildMalformedReceiptRetainsChargeUntilFatal(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	actorChildZeroReceiptDataForTest(t, child)
	binary.LittleEndian.PutUint32(child.Data[actorChildFixtureReceiptOffsetV1+8:], 99)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			actorChildEmitSixInitializedForReceiptTest(e, relocs, done, nil)
			actorChildPrepareOneForReceiptTest(e, relocs, done)
			emitActorChildTokenCallForTest(e, relocs, 1,
				runtimeabi.MemoryActorChildUnmapOnceV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 420, done)
			emitActorChildRequireRawUnmapForTest(e, relocs, 1, done)
			emitActorChildDomainCountersForTest(e, actorChildAllSixChargedBytesV1, 6, 421, done)
			emitActorChildFinalizeReceiptForTest(e, relocs, 1)
			emitActorChildReleaseForTest(e, relocs, 1)
			emitLifecycleFailureForTest(e, 422, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-bad-receipt",
		main, full, maintenance, child)
	actorChildRunFatalReceiptTest(t, path)
}

// Whole-VMA PROT_READ is an actual Linux protection boundary. This fixture
// makes no new mprotect call after prepare; the direct write must signal.
func TestLinuxX64ActorChildPostPrepareWriteFaults(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	actorChildZeroReceiptDataForTest(t, child)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			actorChildEmitSixInitializedForReceiptTest(e, relocs, done, nil)
			actorChildPrepareOneForReceiptTest(e, relocs, done)
			// The expected SIGSEGV must not wait for a host core dump of the six
			// mappings. Change only this probe and require the kernel to accept it.
			e.MovEaxImm32(syscall.SYS_PRCTL)
			e.MovEdiImm32(syscall.PR_SET_DUMPABLE)
			e.MovEsiImm32(0)
			e.XorEdxEdx()
			e.MovR10dImm32(0)
			e.MovR8dImm32(0)
			e.Syscall()
			emitLifecycleStatusCheckForTest(e, 0, 429, done)
			emitActorChildOutAddressForTest(e, relocs, 1)
			e.MovRdiRax()
			e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildOutBaseOffsetV1)
			e.MovRdiRax()
			e.MovMem32RdiDispImm32(0, 0x12345678)
			emitLifecycleFailureForTest(e, 430, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-readonly-write",
		main, full, maintenance, child)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("post-prepare native write timed out: %v", ctx.Err())
	}
	exit, ok := err.(*exec.ExitError)
	if !ok || !exit.Sys().(syscall.WaitStatus).Signaled() ||
		exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGSEGV {
		t.Fatalf("post-prepare direct write did not fault: exit=%v output=%q", err, output)
	}
}

// Only the unmap_once entry's one raw syscall is replaced with a failing
// return. This is a test oracle, not evidence that Linux returned EBADF.
func actorChildInjectUnmapFailureForTest(t *testing.T, child *tobj.Object) {
	t.Helper()
	var start, end uint32
	for _, symbol := range child.Symbols {
		switch symbol.Name {
		case runtimeabi.MemoryActorChildUnmapOnceV1Symbol:
			start = symbol.Offset
		case runtimeabi.MemoryActorChildReleaseChargeV1Symbol:
			end = symbol.Offset
		}
	}
	if start == 0 || end <= start || int(end) > len(child.Code) {
		t.Fatal("unmap_once instruction bounds are not exact")
	}
	entry := child.Code[start:end]
	needle := []byte{0xb8, byte(linuxSysMunmap), 0, 0, 0, 0x0f, 0x05}
	if bytes.Count(entry, needle) != 1 {
		t.Fatal("unmap_once does not contain exactly one raw munmap site")
	}
	at := bytes.Index(entry, needle)
	copy(entry[at:at+len(needle)], []byte{0x48, 0xc7, 0xc0, 0xf7, 0xff, 0xff, 0xff})
}

func TestLinuxX64ActorChildUnmapFailureIsFatalBeforeDebit(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	actorChildInjectUnmapFailureForTest(t, child)
	actorChildZeroReceiptDataForTest(t, child)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			actorChildEmitSixInitializedForReceiptTest(e, relocs, done, nil)
			actorChildPrepareOneForReceiptTest(e, relocs, done)
			emitActorChildTokenCallForTest(e, relocs, 1,
				runtimeabi.MemoryActorChildUnmapOnceV1Symbol)
			emitLifecycleFailureForTest(e, 440, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-unmap-failure-oracle",
		main, full, maintenance, child)
	actorChildRunFatalReceiptTest(t, path)
}
