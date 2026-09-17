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

// freezeDumpLayout is the byte layout the native main writes to stdout after
// the freeze transaction returned OK: root address, authority address, the
// root, the authority control page, the evidence page and the whole plan.
const freezeDumpBytes = 16 + linuxX64MemoryRootBytes + linuxX64MemoryLifecycleControlPageBytes +
	linuxX64MemoryLifecycleEvidenceBytes + linuxX64MemoryLifecyclePlanBytes

// TestLinuxX64FreezeTransactionCallsSha256WithSysVStackAlignment installs a
// SHA-256 callee that checks for rsp % 16 == 8, the SysV AMD64 callee-entry
// requirement. A bad caller executes ud2 in the instrumented callee.
func TestLinuxX64FreezeTransactionCallsSha256WithSysVStackAlignment(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	replaceFreezeSha256WithAlignedCalleeForTest(t, full)

	output := freezeDumpForTest(t, full, false)
	if len(output) != freezeDumpBytes {
		t.Fatalf("dump = %d bytes, want %d", len(output), freezeDumpBytes)
	}
	root := output[16 : 16+linuxX64MemoryRootBytes]
	if !bytes.Equal(
		root[linuxX64MemoryRootTeardownPlanDigestOffset:][:32],
		make([]byte, 32),
	) {
		t.Fatal("instrumented SHA-256 callee did not supply the expected zero digest")
	}
}

func replaceFreezeSha256WithAlignedCalleeForTest(t *testing.T, object *tobj.Object) {
	t.Helper()
	var start, end uint32
	found := false
	for _, symbol := range object.Symbols {
		if symbol.Name == linuxX64MemorySha256Symbol {
			start = symbol.Offset
			found = true
			continue
		}
		if found && symbol.Offset > start && (end == 0 || symbol.Offset < end) {
			end = symbol.Offset
		}
	}
	if !found || end <= start {
		t.Fatalf("SHA-256 symbol bounds = %d..%d", start, end)
	}

	// Check rsp % 16 == 8; ud2 otherwise; write a zero digest; ret.
	// The test must fail if the caller presents a non-SysV callee entry stack.
	callee := []byte{
		0x48, 0x89, 0xe0, // mov rax, rsp
		0x83, 0xe0, 0x0f, // and eax, 15
		0x83, 0xf8, 0x08, // cmp eax, 8
		0x74, 0x02, // je aligned
		0x0f, 0x0b, // ud2
		0x66, 0x0f, 0xef, 0xc0,
		0xf3, 0x0f, 0x7f, 0x02,
		0xf3, 0x0f, 0x7f, 0x42, 0x10,
		0xc3,
	}
	if uint64(end-start) < uint64(len(callee)) {
		t.Fatalf("SHA-256 body = %d bytes, need %d", end-start, len(callee))
	}
	for _, reloc := range object.Relocs {
		if reloc.At >= start && reloc.At < start+uint32(len(callee)) {
			t.Fatalf("SHA-256 test callee overlaps relocation at %d", reloc.At)
		}
	}
	copy(object.Code[start:], callee)
}

func TestLinuxX64FreezeTransactionPublishesPlanManifestAndReceipt(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		t.Fatalf("resolveMemoryRootLeafDigests: %v", err)
	}
	regions := linuxX64MemoryLifecycleRegions(digests)
	output := freezeDumpForTest(t, full, false)
	rootBase := binary.LittleEndian.Uint64(output[0:])
	authorityBase := binary.LittleEndian.Uint64(output[8:])
	root := output[16 : 16+linuxX64MemoryRootBytes]
	page := output[16+linuxX64MemoryRootBytes:]
	authority := page[:linuxX64MemoryLifecycleAuthorityBytes]
	mutable := page[linuxX64MemoryLifecycleMutableOffset:][:linuxX64MemoryLifecycleMutableBytes]
	evidence := page[linuxX64MemoryLifecycleControlPageBytes:][:linuxX64MemoryLifecycleEvidenceBytes]
	plan := output[len(output)-linuxX64MemoryLifecyclePlanBytes:]
	u32 := func(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	u64 := func(b []byte, off int) uint64 { return binary.LittleEndian.Uint64(b[off:]) }
	planBase := authorityBase + linuxX64MemoryLifecyclePlanOffset
	planDigest := sha256.Sum256(plan)
	manifestDigest := sha256.Sum256(mutable[:linuxX64MemoryManifestBytes])

	// Authority: FREEZING_COORDINATOR1, one clock sample, 30 s deadlines.
	if got := u64(authority, linuxX64MemoryLifecycleAuthorityControlOffset); got !=
		linuxX64MemoryLifecycleControlFreezing {
		t.Fatalf("authority control = %#x", got)
	}
	last := u64(authority, linuxX64MemoryLifecycleAuthorityLastClockOffset)
	pre := u64(authority, linuxX64MemoryLifecycleAuthorityPreDeadlineOffset)
	post := u64(authority, linuxX64MemoryLifecycleAuthorityPostDeadlineOffset)
	if last == 0 || pre != post || pre-last != linuxX64MemoryLifecycleDeadlineNanoseconds {
		t.Fatalf("clock/deadlines = %d/%d/%d", last, pre, post)
	}
	for _, offset := range []int{
		linuxX64MemoryLifecycleAuthorityPreRetryMaxOffset,
		linuxX64MemoryLifecycleAuthorityPostRetryMaxOffset,
	} {
		if got := u32(authority, offset); got != linuxX64MemoryLifecycleRetryMax {
			t.Fatalf("retry max @%d = %d", offset, got)
		}
	}
	for _, offset := range []int{
		linuxX64MemoryLifecycleAuthorityPreRetryCountOffset,
		linuxX64MemoryLifecycleAuthorityPostRetryCountOffset,
		linuxX64MemoryLifecycleAuthorityLastStatusOffset,
		linuxX64MemoryLifecycleAuthorityExternalStateOffset,
	} {
		if got := u32(authority, offset); got != 0 {
			t.Fatalf("authority dword @%d = %d, want 0", offset, got)
		}
	}
	if got := u64(authority, linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset); got != 0 {
		t.Fatalf("evidence sequence = %d", got)
	}
	if !bytes.Equal(
		authority[linuxX64MemoryLifecycleAuthorityManifestDigestOffset:][:32], manifestDigest[:],
	) {
		t.Fatal("authority manifest digest is not sha256(manifest)")
	}
	if !bytes.Equal(mutable[linuxX64MemoryManifestDigestMutableOffset:][:32], manifestDigest[:]) {
		t.Fatal("mutable manifest digest is not sha256(manifest)")
	}
	if !bytes.Equal(root[linuxX64MemoryRootTeardownManifestDigestOffset:][:32], manifestDigest[:]) {
		t.Fatal("root manifest digest mirror is not sha256(manifest)")
	}
	for _, offset := range []int{
		linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset,
		linuxX64MemoryLifecycleAuthorityExternalPlanOffset,
		linuxX64MemoryLifecycleAuthorityExternalProgressOffset,
	} {
		if !bytes.Equal(authority[offset:][:32], make([]byte, 32)) {
			t.Fatalf("authority digest @%d is not zero before the coordinator", offset)
		}
	}

	// Root: QUIESCING3, manifest frozen flag, directory quiescing, mirrors.
	if got := u32(root, linuxX64MemoryRootStateOffset); got != linuxX64MemoryLifecycleShuttingDown {
		t.Fatalf("root state = %d", got)
	}
	flags := u32(root, linuxX64MemoryRootFlagsOffset)
	if flags&linuxX64MemoryRootFlagTeardownManifestFrozen == 0 {
		t.Fatalf("root flags = %#x, manifest frozen flag missing", flags)
	}
	if got := u64(root, linuxX64MemoryRootTypedOwnerDirectoryOffset+
		linuxX64MemoryTypedOwnerDirectoryControlOffset); got !=
		linuxX64MemoryTypedOwnerDirectoryQuiescingControl {
		t.Fatalf("directory control = %#x", got)
	}
	if !bytes.Equal(root[linuxX64MemoryRootTeardownPlanDigestOffset:][:32], planDigest[:]) {
		t.Fatal("root plan digest is not sha256(plan)")
	}
	if got := u64(root, linuxX64MemoryRootTeardownPlanPtrOffset); got != planBase {
		t.Fatalf("root plan ptr = %#x, want %#x", got, planBase)
	}
	if got := u64(root, linuxX64MemoryRootTeardownPlanBytesOffset); got !=
		linuxX64MemoryLifecyclePlanBytes {
		t.Fatalf("root plan bytes = %d", got)
	}
	if got := u64(root, linuxX64MemoryRootTeardownManifestGenerationOffset); got != 1 {
		t.Fatalf("root manifest generation = %d", got)
	}
	for _, offset := range []int{
		linuxX64MemoryRootTeardownStageBitmapOffset,
		linuxX64MemoryRootTeardownCursorOffset,
		linuxX64MemoryRootTeardownUnmapCountOffset,
	} {
		if got := u64(root, offset); got != 0 {
			t.Fatalf("root teardown progress @%d = %d", offset, got)
		}
	}
	entryCount := u32(root, linuxX64MemoryRootTeardownPlanEntryCountOffset)
	serialized := u32(root, linuxX64MemoryRootTeardownPlanSerializedBytesOffset)
	if entryCount < 2 || serialized != 64+entryCount*128 {
		t.Fatalf("root entry count/serialized = %d/%d", entryCount, serialized)
	}

	// Plan header and rows.
	if u32(plan, 0) != linuxX64MemoryPlanABIVersion ||
		u32(plan, 4) != linuxX64MemoryLifecyclePlanBytes ||
		u32(plan, 8) != entryCount || u32(plan, 12) != serialized ||
		u64(plan, 16) != 1 || u64(plan, 24) != 1 {
		t.Fatalf("plan header = %x", plan[:32])
	}
	if !bytes.Equal(plan[32:64], regions.configurationDigest[:]) ||
		!bytes.Equal(root[linuxX64MemoryRootConfigurationDigestOffset:][:32], plan[32:64]) {
		t.Fatal("plan configuration digest differs from the root and the regions")
	}
	if !bytes.Equal(plan[serialized:], make([]byte, len(plan)-int(serialized))) {
		t.Fatal("unused plan rows are not zero")
	}
	type extent struct{ base, length uint64 }
	var extents []extent
	sources := freezePlanEntrySources()
	next := 0
	for _, source := range sources {
		present := source.pointerOffset < 0 || u64(root, source.pointerOffset) != 0
		if !present {
			for _, offset := range source.absentZero {
				if got := u64(root, offset); got != 0 {
					t.Fatalf("stage %d absent but root @%d = %d", source.stage, offset, got)
				}
			}
			continue
		}
		if next >= int(entryCount) {
			t.Fatalf("stage %d present but the plan has only %d rows", source.stage, entryCount)
		}
		row := plan[64+next*128:][:128]
		next++
		base := rootBase
		if source.pointerOffset >= 0 {
			base = u64(root, source.pointerOffset)
		}
		generation := u64(root, linuxX64MemoryRootGenerationOffset)
		if source.generation >= 0 {
			generation = u64(root, source.generation)
		}
		identity := source.identity0Imm
		if source.identity0 >= 0 {
			identity = u64(root, source.identity0)
		}
		if u32(row, 0) != 1 || u32(row, 4) != 128 || u32(row, 8) != uint32(source.stage) ||
			u32(row, 12) != 0 || u64(row, 16) != base || u64(row, 24) != source.length ||
			u64(row, 32) != generation || u32(row, 40) != uint32(source.stage+1) ||
			u32(row, 44) != 0 || u64(row, 112) != identity || u64(row, 120) != 0 {
			t.Fatalf("stage %d row = %x", source.stage, row)
		}
		want := source.digest(digests, regions)
		if !bytes.Equal(row[48:80], regions.configurationDigest[:]) ||
			!bytes.Equal(row[80:112], want[:]) {
			t.Fatalf("stage %d digests = %x", source.stage, row[48:112])
		}
		for _, offset := range source.presentNonzero {
			if u64(root, offset) == 0 {
				t.Fatalf("stage %d present but root @%d is zero", source.stage, offset)
			}
		}
		if base%4096 != 0 || base+source.length < base {
			t.Fatalf("stage %d extent %#x+%d is invalid", source.stage, base, source.length)
		}
		extents = append(extents, extent{base, source.length})
	}
	if next != int(entryCount) {
		t.Fatalf("plan rows = %d, present stages = %d", entryCount, next)
	}
	extents = append(extents,
		extent{authorityBase, linuxX64MemoryLifecycleControlPageBytes},
		extent{authorityBase + linuxX64MemoryLifecycleEvidenceOffset,
			linuxX64MemoryLifecycleEvidencePageBytes},
		extent{planBase, linuxX64MemoryLifecyclePlanPageBytes},
	)
	for i := range extents {
		for j := range extents {
			if i == j {
				continue
			}
			a, b := extents[i], extents[j]
			if a.base < b.base+b.length && b.base < a.base+a.length {
				t.Fatalf("extents %#x+%d and %#x+%d overlap", a.base, a.length, b.base, b.length)
			}
		}
	}

	// Manifest.
	if u32(mutable, 0) != 5 || u32(mutable, 4) != 160 || u64(mutable, 8) != 1 ||
		u64(mutable, 16) != 1 || u32(mutable, 24) !=
		u32(authority, linuxX64MemoryLifecycleAuthorityMainTIDOffset) ||
		u32(mutable, 28) != 1 || u64(mutable, 32) != 0 || u64(mutable, 40) != 1 {
		t.Fatalf("manifest head = %x", mutable[:48])
	}
	if !bytes.Equal(mutable[48:80], planDigest[:]) {
		t.Fatal("manifest plan digest is not sha256(plan)")
	}
	if !bytes.Equal(mutable[80:116], make([]byte, 36)) || u32(mutable, 116) != entryCount ||
		!bytes.Equal(mutable[120:152], root[linuxX64MemoryRootRemoteRouteLayoutDigestOffset:][:32]) ||
		!bytes.Equal(mutable[152:160], make([]byte, 8)) {
		t.Fatalf("manifest tail = %x", mutable[80:160])
	}

	// Receipt and the untouched evidence tail.
	receipt := evidence[:linuxX64MemoryFreezeReceiptBytes]
	if u32(receipt, 0) != 1 || u32(receipt, 4) != 128 || u64(receipt, 8) != 1 ||
		u64(receipt, 16) != 1 || u32(receipt, 24) != entryCount || u32(receipt, 28) != serialized ||
		u64(receipt, 96) != planBase || u64(receipt, 104) != linuxX64MemoryLifecyclePlanBytes ||
		u64(receipt, 112) != linuxX64MemoryLifecyclePlanPageBytes ||
		u32(receipt, 120) != linuxX64MemoryFreezeReceiptFlagReadOnly || u32(receipt, 124) != 0 {
		t.Fatalf("receipt = %x", receipt)
	}
	if !bytes.Equal(receipt[32:64], planDigest[:]) ||
		!bytes.Equal(receipt[64:96], regions.configurationDigest[:]) {
		t.Fatal("receipt digests differ from the plan and configuration")
	}
	if !bytes.Equal(evidence[128:], make([]byte, len(evidence)-128)) {
		t.Fatal("freeze set and external plan slots are not zero before the coordinator")
	}
}

func TestLinuxX64FreezeTransactionWithoutQuiescingIsFatal(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(full),
		freezeWithoutQuiescingObjectForTest(),
		"lifecycle-freeze-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

func TestLinuxX64FreezeTransactionRejectsAliasedPlanExtents(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		freezeAliasedExtentObjectForTest(),
		"lifecycle-freeze-aliased-extent-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

func TestLinuxX64FreezeTransactionRejectsWrappedPlanExtent(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		freezeWrappedExtentObjectForTest(),
		"lifecycle-freeze-wrapped-extent-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

func TestLinuxX64FreezeTransactionRejectsLifecycleExtentAlias(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		freezeLifecycleAliasedExtentObjectForTest(),
		"lifecycle-freeze-lifecycle-extent-fatal",
	)
	output, runErr := exec.Command(path).CombinedOutput()
	exitErr, ok := runErr.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
		t.Fatalf("fatal run = %v, output=%q", runErr, output)
	}
	if string(output) != runtimeabi.MemoryRuntimeV2LifecycleFreezeFatalMessage {
		t.Fatalf("fatal output = %q", output)
	}
}

func TestLinuxX64FreezeTransactionAllowsAdjacentPlanExtents(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		freezeAdjacentExtentObjectForTest(),
		"lifecycle-freeze-adjacent-extent",
	)
	if output, runErr := exec.Command(path).CombinedOutput(); runErr != nil {
		t.Fatalf("adjacent extent run = %v, output=%q", runErr, output)
	}
}

// freezeDumpForTest links and runs the dump main; withCoordinator also runs
// the standalone coordinator after the freeze transaction.
func freezeDumpForTest(t *testing.T, full *tobj.Object, withCoordinator bool) []byte {
	t.Helper()
	name := "lifecycle-freeze-dump"
	if withCoordinator {
		name = "lifecycle-coordinator-dump"
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(full)),
		freezeDumpObjectForTest(withCoordinator),
		name,
	)
	output, runErr := exec.Command(path).Output()
	if runErr != nil {
		t.Fatalf("%s run = %v (exit code is the native failure code)", name, runErr)
	}
	if len(output) != freezeDumpBytes {
		t.Fatalf("dump = %d bytes, want %d", len(output), freezeDumpBytes)
	}
	return output
}

// emitFreezeCoordinatorCASForTest performs the coordinator release CAS
// ACTIVE_NONE1 -> QUIESCING_COORDINATOR1 on the authority at r13.
func emitFreezeCoordinatorCASForTest(e *x64.Emitter, failureCode uint32, doneJumps *[]int) {
	e.Emit(0x48, 0xb8) // movabs rax, active
	emitWorkerUint64ForTest(e, linuxX64MemoryLifecycleControlActive)
	e.Emit(0x48, 0xb9) // movabs rcx, quiescing
	emitWorkerUint64ForTest(e, linuxX64MemoryLifecycleControlQuiescing)
	e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x4d, 0x00) // lock cmpxchg [r13], rcx
	emitWorkerCurrentFlagsCheckForTest(e, failureCode, doneJumps)
}

// emitFreezeWriteAllForTest writes r14 bytes from rbx to stdout, looping on
// short writes; any error or zero-length write fails with failureCode.
func emitFreezeWriteAllForTest(e *x64.Emitter, failureCode uint32, doneJumps *[]int) {
	loopAt := len(e.Buf)
	e.MovEdiImm32(1)
	e.Emit(0x48, 0x89, 0xde) // mov rsi, rbx
	e.Emit(0x4c, 0x89, 0xf2) // mov rdx, r14
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.TestRaxRax()
	progressed := e.JgRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, progressed)
	e.Emit(0x48, 0x01, 0xc3) // add rbx, rax
	e.Emit(0x49, 0x29, 0xc6) // sub r14, rax
	e.Emit(0x0f, 0x85)       // jnz loop
	e.Emit(0, 0, 0, 0)
	patchMemoryRuntimeJump(e, len(e.Buf)-4, loopAt)
}

func emitFreezeDumpRegionForTest(
	e *x64.Emitter, load func(), length uint32, failureCode uint32, doneJumps *[]int,
) {
	load()
	e.Emit(0x41, 0xbe) // mov r14d, length
	emitRootDisp32ForTest(e, int(length))
	emitFreezeWriteAllForTest(e, failureCode, doneJumps)
}

// freezeDumpObjectForTest inits, trims, releases the coordinator CAS, calls
// the freeze transaction, checks the gate answers SHUT_DOWN afterwards and
// dumps the root, the control page, the evidence page and the plan.
func freezeDumpObjectForTest(withCoordinator bool) *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 32)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 180, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 181, &doneJumps)
	emitFreezeCoordinatorCASForTest(e, 182, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 183, &doneJumps)
	expectedControl := uint64(linuxX64MemoryLifecycleControlFreezing)
	if withCoordinator {
		emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeCoordinatorSymbol)
		emitWorkerPackedStatusCheckForTest(e, 0, 197, &doneJumps)
		expectedControl = linuxX64MemoryLifecycleControlFrozen
	}
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityControlOffset, expectedControl, 184, &doneJumps,
	)
	// Direct shutdown at FREEZING or FROZEN is not exercised here: FREEZING
	// is fatal70 (MEMRT2013) and FROZEN runs the plan-driven teardown, which
	// the teardown dump covers on its own.
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 186, &doneJumps)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown, 187, &doneJumps)
	emitLifecycleR13QwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityControlOffset, expectedControl, 188, &doneJumps,
	)
	// Dump: [r12, r13] from the 16-byte frame, then the four regions.
	e.Emit(0x4c, 0x89, 0x24, 0x24)       // mov [rsp], r12
	e.Emit(0x4c, 0x89, 0x6c, 0x24, 0x08) // mov [rsp+8], r13
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x48, 0x89, 0xe3) // mov rbx, rsp
	}, 16, 189, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x4c, 0x89, 0xe3) // mov rbx, r12
	}, linuxX64MemoryRootBytes, 190, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x4c, 0x89, 0xeb) // mov rbx, r13
	}, linuxX64MemoryLifecycleControlPageBytes, 191, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x49, 0x8d, 0x9d) // lea rbx, [r13+evidence]
		emitRootDisp32ForTest(e, linuxX64MemoryLifecycleEvidenceOffset)
	}, linuxX64MemoryLifecycleEvidenceBytes, 192, &doneJumps)
	emitFreezeDumpRegionForTest(e, func() {
		e.Emit(0x49, 0x8d, 0x9d) // lea rbx, [r13+plan]
		emitRootDisp32ForTest(e, linuxX64MemoryLifecyclePlanOffset)
	}, linuxX64MemoryLifecyclePlanBytes, 193, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// freezeWithoutQuiescingObjectForTest calls the freeze transaction while the
// authority is still ACTIVE_NONE1: the transaction must exit fatally.
func freezeWithoutQuiescingObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 4)
	doneJumps := make([]int, 0, 4)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 195, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitLifecycleFailureForTest(e, 196, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// freezeAliasedExtentObjectForTest makes direct metadata alias the required
// allocator-authority arena after final trim. Both pointers remain page
// aligned and satisfy the optional-membership predicate, so only the freeze
// extent invariant can reject this forged state.
func freezeAliasedExtentObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 198, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 199, &doneJumps)
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+allocator authority arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootAllocatorAuthorityArenaOffset))
	e.Emit(0x49, 0x89, 0x84, 0x24) // mov [r12+direct metadata], rax
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	emitFreezeCoordinatorCASForTest(e, 200, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitLifecycleFailureForTest(e, 201, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// freezeWrappedExtentObjectForTest replaces direct metadata with an aligned
// base whose fixed extent wraps uintptr arithmetic.
func freezeWrappedExtentObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 202, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 203, &doneJumps)
	e.Emit(0x48, 0xb8) // movabs rax, max page base
	emitWorkerUint64ForTest(e, ^uint64(linuxX64MemoryLifecycleEvidencePageBytes-1))
	e.Emit(0x49, 0x89, 0x84, 0x24) // mov [r12+direct metadata], rax
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	emitFreezeCoordinatorCASForTest(e, 204, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitLifecycleFailureForTest(e, 205, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// freezeLifecycleAliasedExtentObjectForTest makes direct metadata overlap the
// evidence page, which remains live throughout teardown.
func freezeLifecycleAliasedExtentObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 210, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 211, &doneJumps)
	e.Emit(0x4c, 0x89, 0xe8) // mov rax, r13
	e.AddRaxImm32(linuxX64MemoryLifecycleEvidenceOffset)
	e.Emit(0x49, 0x89, 0x84, 0x24) // mov [r12+direct metadata], rax
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	emitFreezeCoordinatorCASForTest(e, 212, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitLifecycleFailureForTest(e, 213, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// freezeAdjacentExtentObjectForTest places direct metadata directly after the
// allocator-authority arena. This synthetic mapping has a shared endpoint but
// no shared byte, so the freeze transaction must accept it.
func freezeAdjacentExtentObjectForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 8)
	doneJumps := make([]int, 0, 8)
	emitWorkerTestPrologue(e)
	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	emitRuntimeCallForTest(e, &relocs, lifecycleAuthorityProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc5) // mov r13, rax
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 206, &doneJumps)
	emitLifecycleTrimCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 207, &doneJumps)
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+allocator authority arena]
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootAllocatorAuthorityArenaOffset))
	e.AddRaxImm32(linuxX64MemoryRootAllocatorAuthorityArenaSize)
	e.Emit(0x49, 0x89, 0x84, 0x24) // mov [r12+direct metadata], rax
	emitWorkerUint32ForTest(e, uint32(linuxX64MemoryRootDirectMetadataOffset))
	emitFreezeCoordinatorCASForTest(e, 208, &doneJumps)
	emitRuntimeCallForTest(e, &relocs, linuxX64MemoryFreezeTeardownPlanSymbol)
	emitWorkerPackedStatusCheckForTest(e, 0, 209, &doneJumps)
	emitWorkerTestEpilogue(e, doneJumps)
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}
