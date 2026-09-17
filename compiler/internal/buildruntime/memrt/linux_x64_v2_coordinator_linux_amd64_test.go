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

func TestLinuxX64FreezeCoordinatorSealsEvidenceAndReachesFrozen(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		t.Fatalf("resolveMemoryRootLeafDigests: %v", err)
	}
	regions := linuxX64MemoryLifecycleRegions(digests)
	output := freezeDumpForTest(t, full, true)
	root := output[16 : 16+linuxX64MemoryRootBytes]
	page := output[16+linuxX64MemoryRootBytes:]
	authority := page[:linuxX64MemoryLifecycleAuthorityBytes]
	evidence := page[linuxX64MemoryLifecycleControlPageBytes:][:linuxX64MemoryLifecycleEvidenceBytes]
	plan := output[len(output)-linuxX64MemoryLifecyclePlanBytes:]
	u32 := func(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	u64 := func(b []byte, off int) uint64 { return binary.LittleEndian.Uint64(b[off:]) }
	planDigest := sha256.Sum256(plan)
	freezeSet := evidence[linuxX64MemoryFreezeSetOffset:][:linuxX64MemoryFreezeSetBytes]
	external := evidence[linuxX64MemoryExternalPlanOffset:][:linuxX64MemoryExternalPlanBytes]
	freezeSetDigest := sha256.Sum256(freezeSet)
	externalDigest := sha256.Sum256(external)

	if got := u64(authority, linuxX64MemoryLifecycleAuthorityControlOffset); got !=
		linuxX64MemoryLifecycleControlFrozen {
		t.Fatalf("authority control = %#x", got)
	}
	// Freeze set header: generation, directory generation, masks, digests.
	directoryControl := u64(root, linuxX64MemoryRootTypedOwnerDirectoryOffset+
		linuxX64MemoryTypedOwnerDirectoryControlOffset)
	if u32(freezeSet, 0) != 1 || u32(freezeSet, 4) != 832 || u32(freezeSet, 8) != 192 ||
		u32(freezeSet, 12) != 128 || u64(freezeSet, 16) != 1 ||
		u64(freezeSet, 24) != directoryControl>>32 || u64(freezeSet, 24) == 0 ||
		u64(freezeSet, 32) != u64(root, linuxX64MemoryRootGenerationOffset) ||
		u64(freezeSet, 40) != 0 || u64(freezeSet, 48) != 0 || u32(freezeSet, 56) != 0 ||
		u32(freezeSet, 60) != 1 {
		t.Fatalf("freeze set header = %x", freezeSet[:64])
	}
	profile := regions.rdata[:linuxX64MemoryLifecycleProfileBytes]
	if !bytes.Equal(freezeSet[64:96],
		profile[linuxX64MemoryLifecycleProfileCapabilityUnionDigestOffset:][:32]) ||
		!bytes.Equal(freezeSet[96:128], digests.typedOwnerDirectory[:]) ||
		!bytes.Equal(freezeSet[128:160],
			profile[linuxX64MemoryLifecycleProfileRegistryDigestOffset:][:32]) ||
		!bytes.Equal(freezeSet[160:192], planDigest[:]) {
		t.Fatalf("freeze set digests = %x", freezeSet[64:192])
	}
	if !bytes.Equal(freezeSet[192:], make([]byte, 640)) {
		t.Fatal("standalone freeze set carries a receipt")
	}
	if !bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset:][:32],
		freezeSetDigest[:]) {
		t.Fatal("authority freeze set digest is not sha256(freeze set)")
	}
	// External plan: zero entries bound to the freeze set.
	if u32(external, 0) != 1 || u32(external, 4) != 384 || u32(external, 8) != 0 ||
		u32(external, 12) != 64 || u64(external, 16) != 1 ||
		u64(external, 24) != u64(root, linuxX64MemoryRootGenerationOffset) ||
		!bytes.Equal(external[32:64], freezeSetDigest[:]) ||
		!bytes.Equal(external[64:], make([]byte, 320)) {
		t.Fatalf("external plan = %x", external[:64])
	}
	if !bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityExternalPlanOffset:][:32],
		externalDigest[:]) {
		t.Fatal("authority external plan digest is not sha256(external plan)")
	}
	// Receipt untouched, tail zero.
	if !bytes.Equal(evidence[32:64], planDigest[:]) ||
		u64(evidence, linuxX64MemoryFreezeReceiptPlanBaseOffset) !=
			binary.LittleEndian.Uint64(output[8:])+linuxX64MemoryLifecyclePlanOffset {
		t.Fatal("freeze receipt changed under the coordinator")
	}
	// Progress snapshot: scalars, sequence 2, digest over the 96-byte record.
	if u32(authority, linuxX64MemoryLifecycleAuthorityExternalCursorOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalStateOffset) !=
			linuxX64MemoryExternalStateFrozen ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset) != 0 ||
		u32(authority, linuxX64MemoryLifecycleAuthorityExternalUnmapOffset) != 0 ||
		u64(authority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset) !=
			linuxX64MemoryEvidenceSequenceFrozen {
		t.Fatalf("progress scalars = %x", authority[176:200])
	}
	progress := make([]byte, linuxX64MemoryExternalProgressBytes)
	binary.LittleEndian.PutUint32(progress[0:], 1)
	binary.LittleEndian.PutUint32(progress[4:], linuxX64MemoryExternalProgressBytes)
	binary.LittleEndian.PutUint64(progress[8:], 1)
	copy(progress[16:], externalDigest[:])
	binary.LittleEndian.PutUint32(progress[52:], linuxX64MemoryExternalStateFrozen)
	binary.LittleEndian.PutUint64(progress[64:], linuxX64MemoryEvidenceSequenceFrozen)
	binary.LittleEndian.PutUint64(progress[72:],
		uint64(u32(authority, linuxX64MemoryLifecycleAuthorityMainTIDOffset)))
	progressDigest := sha256.Sum256(progress)
	if !bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityExternalProgressOffset:][:32],
		progressDigest[:]) {
		t.Fatal("authority progress digest is not sha256(progress record)")
	}
	if u32(authority, linuxX64MemoryLifecycleAuthorityLastStatusOffset) != 0 {
		t.Fatal("last status is not OK")
	}
	// The manifest and root mirrors are untouched by the coordinator.
	manifestDigest := sha256.Sum256(page[linuxX64MemoryLifecycleMutableOffset:][:160])
	if !bytes.Equal(authority[linuxX64MemoryLifecycleAuthorityManifestDigestOffset:][:32],
		manifestDigest[:]) ||
		!bytes.Equal(root[linuxX64MemoryRootTeardownPlanDigestOffset:][:32], planDigest[:]) {
		t.Fatal("manifest or plan digest changed under the coordinator")
	}
}

func TestLinuxX64FreezeCoordinatorBeforeFreezeIsFatal(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		coordinatorBeforeFreezeObjectForTest(),
		"lifecycle-coordinator-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleCoordinatorFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

// coordinatorBeforeFreezeObjectForTest releases ACTIVE -> QUIESCING and
// calls the coordinator without the freeze transaction: fatal MEMRT2012.
func coordinatorBeforeFreezeObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 4)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 200, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 201, &doneJumps)
	emitFreezeCoordinatorCASForTest(e, 202, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeCoordinatorSymbol)
	emitLifecycleFailureForTest(e, 203, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
