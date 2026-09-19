package memrt

import (
	"bytes"
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const lifecycleRootProbeSymbolForTest = "__memrt_candidate_root_probe_v2"

// lifecycleFreezePlanProbeSymbolForTest reaches the hidden private freeze
// transaction without naming it in a relocation. The probe is appended to the
// memrt candidate object itself, so it jumps to the plan at a fixed intra-
// object displacement; an ordinary object still may not relocate the reserved
// lifecycle symbol.
const lifecycleFreezePlanProbeSymbolForTest = "__memrt_candidate_freeze_plan_probe_v2"

func TestLinuxX64MemoryRuntimeDataReservesAlignedPrivateRoot(t *testing.T) {
	obj, err := BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryRootAlignment != 4096 || linuxX64MemoryRootAlignment%64 != 0 {
		t.Fatalf("root alignment = %d, want a page (multiple of 64)", linuxX64MemoryRootAlignment)
	}
	if linuxX64MemoryRootWindowBytes !=
		linuxX64MemoryRootAlignment-1+linuxX64MemoryRootBytes {
		t.Fatalf(
			"root window = %d, want alignment slack plus %d-byte root",
			linuxX64MemoryRootWindowBytes,
			linuxX64MemoryRootBytes,
		)
	}
	if len(obj.Data) <= linuxX64MemoryRootWindowBytes {
		t.Fatalf("object data bytes = %d, root window is truncated", len(obj.Data))
	}
	if !bytes.Equal(
		obj.Data[:linuxX64MemoryRootWindowBytes],
		make([]byte, linuxX64MemoryRootWindowBytes),
	) {
		t.Fatal("private root window must be zero-initialized")
	}
	if got := string(obj.Data[linuxX64MemoryStatusPathOffset:]); got != linuxX64MemoryStatusPath {
		t.Fatalf("footprint path = %q, want %q", got, linuxX64MemoryStatusPath)
	}
	if len(obj.Relocs) != 1 ||
		obj.Relocs[0].Addend != uint32(linuxX64MemoryStatusPathOffset) {
		t.Fatalf("footprint relocation = %#v", obj.Relocs)
	}

	for precedingBytes := 0; precedingBytes < linuxX64MemoryRootAlignment; precedingBytes++ {
		rootOffset := alignLinuxX64MemoryRootOffsetForTest(precedingBytes)
		if (precedingBytes+rootOffset)%linuxX64MemoryRootAlignment != 0 {
			t.Fatalf("preceding=%d root offset=%d is misaligned", precedingBytes, rootOffset)
		}
		if rootOffset+linuxX64MemoryRootBytes > linuxX64MemoryRootWindowBytes {
			t.Fatalf("preceding=%d root exceeds reserved window", precedingBytes)
		}
	}
}

func alignLinuxX64MemoryRootOffsetForTest(precedingBytes int) int {
	mask := linuxX64MemoryRootAlignment - 1
	return (-precedingBytes) & mask
}

func TestLinuxX64LifecycleCandidateIsExecutableButCannotAdvertiseV2(t *testing.T) {
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64LifecycleCandidateObject: %v", err)
	}
	v1Count := len(runtimeabi.MemoryRuntimeV1SymbolContracts())
	if len(providerSymbolsForTest(candidate)) != v1Count+2 {
		t.Fatalf(
			"candidate symbols = %d, want v1 plus init/shutdown",
			len(providerSymbolsForTest(candidate)),
		)
	}
	wantV2 := runtimeabi.MemoryRuntimeV2SymbolContracts()[:2]
	for i, contract := range wantV2 {
		symbol := providerSymbolsForTest(candidate)[v1Count+i]
		if symbol.Name != contract.Name || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots {
			t.Fatalf("candidate v2 symbol %d = %+v, want %+v", i, symbol, contract)
		}
		if !symbol.HasContractDigest || symbol.ContractDigest != contract.Digest {
			t.Fatalf("candidate v2 symbol %q has wrong digest", symbol.Name)
		}
	}
	if _, err := ValidateProviderObject(candidate); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("partial candidate provider validation = %v, want MEMRT1003", err)
	}

	mainObject := lifecycleCandidateReferenceMainForTest()
	selected, err := SelectProvider("linux-x64", []*tobj.Object{mainObject})
	if err != nil || len(selected) != 2 {
		t.Fatalf("production v2 selection = %#v, error = %v", selected, err)
	}
	if _, err := SelectProvider(
		"linux-x64",
		[]*tobj.Object{mainObject, candidate},
	); err == nil || !strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("candidate entered compiler selection: %v", err)
	}
}

func TestLinuxX64LifecycleCandidateRoundTripsAndExecutesNativeStateMachine(
	t *testing.T,
) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native executable evidence requires linux-x64 host")
	}
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64LifecycleCandidateObject: %v", err)
	}
	candidate = addLifecycleAuthorityProbeForTest(addLifecycleRootProbeForTest(candidate))
	path := filepath.Join(t.TempDir(), "memrt-lifecycle-candidate.tobj")
	if err := tobj.WriteObject(path, candidate); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	roundTripped, err := tobj.ReadObject(path)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	if !bytes.Equal(roundTripped.Data, candidate.Data) ||
		!bytes.Equal(roundTripped.Code, candidate.Code) {
		t.Fatal("candidate TOBJ round trip changed executable payload")
	}
	if !reflect.DeepEqual(roundTripped.Symbols, candidate.Symbols) ||
		!reflect.DeepEqual(roundTripped.Relocs, candidate.Relocs) {
		t.Fatal("candidate TOBJ round trip changed contracts or relocations")
	}
	if _, err := ValidateProviderObject(roundTripped); err == nil ||
		!strings.Contains(err.Error(), "MEMRT1003") {
		t.Fatalf("round-tripped candidate validation = %v, want MEMRT1003", err)
	}

	mainObject := lifecycleStateMachineMainForTest()
	runLifecycleCandidateNativeForTest(t, roundTripped, mainObject, 17)
}

func lifecycleCandidateReferenceMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 1)
	emitInitCallForTest(e, &relocs)
	e.XorEaxEax()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

func lifecycleStateMachineMainForTest() *tobj.Object {
	e := &x64.Emitter{}
	relocs := make([]tobj.Reloc, 0, 13)
	doneJumps := make([]int, 0, 32)
	e.PushR12()

	emitRuntimeCallForTest(e, &relocs, lifecycleRootProbeSymbolForTest)
	e.Emit(0x49, 0x89, 0xc4) // mov r12, rax
	e.Emit(0x4d, 0x85, 0xe4) // test r12, r12
	nonzeroRoot := e.JnzRel32()
	emitLifecycleFailureForTest(e, 40, &doneJumps)
	patchRuntimeJumpForTest(e, nonzeroRoot)
	e.Emit(0x49, 0xf7, 0xc4, 0x3f, 0x00, 0x00, 0x00) // test r12, 63
	alignedRoot := e.JzRel32()
	emitLifecycleFailureForTest(e, 41, &doneJumps)
	patchRuntimeJumpForTest(e, alignedRoot)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusNotInitialized,
		42,
		&doneJumps,
	)

	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		43,
		&doneJumps,
	)
	emitLifecycleReturnedHandleCheckForTest(e, 44, &doneJumps)
	e.Emit(0x4c, 0x39, 0xe2) // cmp rdx, r12
	privateRoot := e.JnzRel32()
	emitLifecycleFailureForTest(e, 45, &doneJumps)
	patchRuntimeJumpForTest(e, privateRoot)

	emitLifecycleStateCheckForTest(
		e,
		linuxX64MemoryLifecycleActive,
		46,
		&doneJumps,
	)
	e.Emit(0x49, 0x8b, 0x54, 0x24, linuxX64MemoryRootProcessHandleOffset)
	emitLifecycleReturnedHandleCheckForTest(e, 47, &doneJumps)

	for i, offset := range []int{
		linuxX64MemoryRootWorkerCountOffset,
		linuxX64MemoryRootLiveCountOffset,
		linuxX64MemoryRootRemoteCountOffset,
		linuxX64MemoryRootNonprocessCountOffset,
		linuxX64MemoryRootTelemetrySequenceOffset,
	} {
		emitLifecycleRootQwordCheckForTest(e, offset, 0, 48+i, &doneJumps)
	}
	emitLifecycleDigestCheckForTest(e, &doneJumps)
	emitLifecycleRootConstantChecksForTest(e, &doneJumps)
	emitLifecycleAuthorityChecksForTest(e, &doneJumps)
	emitLifecycleDirectoryChecksForTest(e, &doneJumps)
	emitLifecycleBindingChecksForTest(e, &doneJumps)

	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		57,
		&doneJumps,
	)
	emitLifecycleReturnedHandleCheckForTest(e, 58, &doneJumps)

	// The successor exit path: final trim, ACTIVE_NONE1 ->
	// QUIESCING_COORDINATOR1, freeze, coordinator, plan-driven shutdown and
	// the post-root seal, all from the generated exit coordinator. The root
	// is a teardown extent and is unmapped afterwards, so every later check
	// reads the sealed authority through the BSS probe.
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		71,
		&doneJumps,
	)
	emitLifecycleSealedCheckForTest(e, &relocs, 72, &doneJumps)
	emitLifecycleExitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		120,
		&doneJumps,
	)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		73,
		&doneJumps,
	)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		74,
		&doneJumps,
	)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	zeroPostShutdownHandle := e.JzRel32()
	emitLifecycleFailureForTest(e, 75, &doneJumps)
	patchRuntimeJumpForTest(e, zeroPostShutdownHandle)
	e.XorEaxEax()

	done := len(e.Buf)
	for _, jump := range doneJumps {
		if err := x64.PatchRel32(e.Buf, jump, done); err != nil {
			panic(err)
		}
	}
	e.PopR12()
	e.Ret()
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// emitLifecycleRootConstantChecksForTest verifies every leaf-declared constant
// that init publishes into the process-root-layout.v2 root. Failure codes 80+
// stay disjoint from the state-machine codes.
func emitLifecycleRootConstantChecksForTest(e *x64.Emitter, doneJumps *[]int) {
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		panic(err)
	}
	emitLifecycleRootDwordCheckForTest(
		e, linuxX64MemoryRootABIVersionOffset, linuxX64MemoryRootABIVersion, 80, doneJumps,
	)
	emitLifecycleRootDwordCheckForTest(
		e, linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes, 81, doneJumps,
	)
	for i, field := range []struct {
		offset int
		want   uint64
	}{
		{linuxX64MemoryRootGenerationOffset, linuxX64MemoryRootGenerationInitial},
		{linuxX64MemoryRootRemoteArenaBytesOffset, 17825792},
		{linuxX64MemoryRootMaxLiveCountOffset, 16842752},
		{linuxX64MemoryRootMaxLiveLogicalBytesOffset, 4294967296},
		{linuxX64MemoryRootAllocatorAuthorityArenaBytesOffset, 4194304},
		{linuxX64MemoryRootTeardownPlanBytesOffset, 525376},
		{linuxX64MemoryRootDomainArenaBytesOffset, 8392704},
		{linuxX64MemoryRootIslandDebugVirtualCapOffset, 4294967296},
		{linuxX64MemoryRootIslandDebugMappingCapOffset, 4096},
		{linuxX64MemoryRootReservedZeroTeardownLegacyOffset, 0},
		{linuxX64MemoryRootTeardownStageBitmapOffset, 0},
		{linuxX64MemoryRootReservedZero5Offset, 0},
	} {
		emitLifecycleRootQword64CheckForTest(
			e, field.offset, field.want, uint32(82+i), doneJumps,
		)
	}
	for i, field := range []struct {
		offset int
		want   uint32
	}{
		{linuxX64MemoryRootFlagsOffset, linuxX64MemoryRootFlagAuthorityReady |
			linuxX64MemoryRootFlagOwnerDirectoryReady},
		{linuxX64MemoryRootAllocatorAuthorityCountOffset, 65536},
		{linuxX64MemoryRootLifecycleAuthorityBytesOffset, 256},
		{linuxX64MemoryRootLifecycleMutableBytesOffset, 192},
	} {
		emitLifecycleRootDwordCheckForTest(
			e, field.offset, field.want, uint32(96+i), doneJumps,
		)
	}
	emitLifecycleRootDigestCheckForTest(
		e,
		linuxX64MemoryRootAllocatorAuthorityLayoutDigestOffset,
		digests.allocatorAuthority,
		99,
		doneJumps,
	)
	emitLifecycleRootDigestCheckForTest(
		e, linuxX64MemoryRootProcessRootLayoutDigestOffset, digests.processRoot, 100, doneJumps,
	)
	emitLifecycleRootDigestCheckForTest(
		e, linuxX64MemoryRootDomainOwnerLayoutDigestOffset, digests.domainOwner, 101, doneJumps,
	)
}

// emitLifecycleAuthorityChecksForTest verifies the allocator authority arena
// mapping and the embedded process authority record after init. Failure
// codes 102..113 stay disjoint from the constant checks.
// emitLifecycleDirectoryChecksForTest verifies the embedded typed-owner
// directory published by init: header constants, empty bound mask, ACTIVE
// control with generation 1 and zero entries.
func emitLifecycleDirectoryChecksForTest(e *x64.Emitter, doneJumps *[]int) {
	directory := linuxX64MemoryRootTypedOwnerDirectoryOffset
	for i, field := range []struct {
		offset int
		want   uint32
	}{
		{linuxX64MemoryTypedOwnerDirectoryABIVersionOffset, 2},
		{linuxX64MemoryTypedOwnerDirectoryBytesOffset, 704},
		{linuxX64MemoryTypedOwnerDirectoryEntryCountOffset, 6},
		{linuxX64MemoryTypedOwnerDirectoryEntryBytesOffset, 96},
	} {
		emitLifecycleRootDwordCheckForTest(
			e, directory+field.offset, field.want, uint32(114+i), doneJumps,
		)
	}
	emitLifecycleRootQword64CheckForTest(
		e, directory+linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset, 0, 118, doneJumps,
	)
	emitLifecycleRootQword64CheckForTest(
		e, linuxX64MemoryRootExpectedDirectoryBoundMaskOffset, 0, 118, doneJumps,
	)
	emitLifecycleRootQword64CheckForTest(
		e,
		directory+linuxX64MemoryTypedOwnerDirectoryControlOffset,
		linuxX64MemoryTypedOwnerDirectoryActiveControl,
		119,
		doneJumps,
	)
	for offset := linuxX64MemoryTypedOwnerDirectoryReservedZeroOffset; offset <
		linuxX64MemoryTypedOwnerDirectoryEntriesOffset; offset += 8 {
		emitLifecycleRootQword64CheckForTest(
			e, directory+offset, 0, 119, doneJumps,
		)
	}
	// Every entry is published EMPTY at generation one; only its payload is
	// zero, because the binder CASes the full control word.
	for entry := 0; entry < linuxX64MemoryTypedOwnerDirectoryEntryCount; entry++ {
		base := directory + linuxX64MemoryTypedOwnerDirectoryEntriesOffset +
			entry*linuxX64MemoryTypedOwnerDirectoryEntryBytes
		emitLifecycleRootQword64CheckForTest(
			e,
			base+linuxX64MemoryTypedOwnerEntryControlOffset,
			uint64(linuxX64MemoryTypedOwnerDirectoryGenerationInitial)<<
				linuxX64MemoryTypedOwnerDirectoryGenerationShift|
				linuxX64MemoryTypedOwnerEntryStateEmpty,
			119,
			doneJumps,
		)
		for offset := 8; offset < linuxX64MemoryTypedOwnerDirectoryEntryBytes; offset += 8 {
			emitLifecycleRootQword64CheckForTest(e, base+offset, 0, 119, doneJumps)
		}
	}
}

func emitLifecycleAuthorityChecksForTest(e *x64.Emitter, doneJumps *[]int) {
	record := linuxX64MemoryRootProcessAuthorityRecordOffset
	emitRootLoadRaxForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.TestRaxRax()
	mapped := e.JnzRel32()
	emitLifecycleFailureForTest(e, 102, doneJumps)
	patchRuntimeJumpForTest(e, mapped)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	aligned := e.JzRel32()
	emitLifecycleFailureForTest(e, 103, doneJumps)
	patchRuntimeJumpForTest(e, aligned)
	e.Emit(0x48, 0x8b, 0x00) // mov rax, [rax]: first slot control
	e.TestRaxRax()
	firstEmpty := e.JzRel32()
	emitLifecycleFailureForTest(e, 104, doneJumps)
	patchRuntimeJumpForTest(e, firstEmpty)
	emitRootLoadRaxForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	e.Emit(0x48, 0x8b, 0x80) // mov rax, [rax+disp32]: last slot control
	emitRootDisp32ForTest(e, linuxX64MemoryRootAllocatorAuthorityArenaSize-
		linuxX64MemoryAllocatorAuthorityRecordBytes)
	e.TestRaxRax()
	lastEmpty := e.JzRel32()
	emitLifecycleFailureForTest(e, 105, doneJumps)
	patchRuntimeJumpForTest(e, lastEmpty)
	for i, field := range []struct {
		offset int
		want   uint64
	}{
		{
			linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset,
			linuxX64MemoryAllocatorAuthorityArenaGenerationInitial,
		},
		{
			linuxX64MemoryRootProcessAllocatorAuthorityOffset,
			linuxX64MemoryProcessAllocatorAuthorityHandle,
		},
		{
			record + linuxX64MemoryAllocatorAuthorityControlOffset,
			uint64(1)<<linuxX64MemoryAllocatorAuthorityGenerationShift |
				linuxX64MemoryAllocatorAuthorityStateActive,
		},
		{
			record + linuxX64MemoryAllocatorAuthorityDomainHandleOffset,
			runtimeabi.MemoryProcessRootDomainHandleV2,
		},
		{
			record + linuxX64MemoryAllocatorAuthorityIssuerEpochOffset,
			linuxX64MemoryRootGenerationInitial,
		},
	} {
		emitLifecycleRootQword64CheckForTest(
			e, field.offset, field.want, uint32(106+i), doneJumps,
		)
	}
	emitLifecycleRootDwordCheckForTest(
		e,
		record+linuxX64MemoryAllocatorAuthorityProviderIDOffset,
		linuxX64MemoryAllocatorAuthorityProviderID,
		111,
		doneJumps,
	)
	// abi_major=2 in the low u16 and zero flags in the high u16.
	emitLifecycleRootDwordCheckForTest(
		e,
		record+linuxX64MemoryAllocatorAuthorityABIMajorOffset,
		linuxX64MemoryAllocatorAuthorityABIMajor,
		112,
		doneJumps,
	)
	emitLifecycleRootDigestCheckForTest(
		e,
		record+linuxX64MemoryAllocatorAuthorityDigestOffset,
		runtimeabi.MemoryRuntimeV2FullProviderDigest(),
		113,
		doneJumps,
	)
}

// addLifecycleRootProbeForTest appends a hidden probe symbol that returns
// the process root address. Candidates below the trim layer also receive a
// test-only __tetra_memory_trim_v2 that answers OK, so the exit coordinator
// they carry can link; the real trim is exercised from the trim candidate up.
func addLifecycleRootProbeForTest(candidate *tobj.Object) *tobj.Object {
	clone := *candidate
	clone.Code = append([]byte(nil), candidate.Code...)
	clone.Symbols = append([]tobj.Symbol(nil), candidate.Symbols...)
	clone.Relocs = append([]tobj.Reloc(nil), candidate.Relocs...)
	emitter := &x64.Emitter{Buf: clone.Code}
	hasTrim := false
	for _, symbol := range clone.Symbols {
		if symbol.Name == runtimeabi.MemoryRuntimeTrimV2Symbol {
			hasTrim = true
		}
	}
	if !hasTrim {
		contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
			runtimeabi.MemoryRuntimeTrimV2Symbol,
		)
		if !ok {
			panic("memory runtime v2 trim contract missing")
		}
		clone.Symbols = append(clone.Symbols, tobj.Symbol{
			Name:              contract.Name,
			Section:           tobj.SymbolSectionCodeV1,
			Offset:            uint32(len(emitter.Buf)),
			HasSignature:      true,
			ParamSlots:        contract.ParamSlots,
			ReturnSlots:       contract.ReturnSlots,
			HasContractDigest: true,
			ContractDigest:    contract.Digest,
		})
		emitter.XorEaxEax()
		emitter.Ret()
	}
	clone.Symbols = append(clone.Symbols, tobj.Symbol{
		Name:         lifecycleRootProbeSymbolForTest,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ReturnSlots:  1,
	})
	relocAt := emitLinuxX64MemoryRootAddress(emitter)
	emitter.MovRaxRdi()
	emitter.Ret()
	clone.Relocs = append(clone.Relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32,
		At:   uint32(relocAt),
	})
	planOffset := -1
	for _, symbol := range clone.Symbols {
		if symbol.Name == linuxX64MemoryFreezeTeardownPlanSymbol {
			planOffset = int(symbol.Offset)
			break
		}
	}
	if planOffset >= 0 {
		clone.Symbols = append(clone.Symbols, tobj.Symbol{
			Name:         lifecycleFreezePlanProbeSymbolForTest,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(len(emitter.Buf)),
			HasSignature: true,
			ReturnSlots:  1,
		})
		planAt := emitter.JmpRel32()
		patchMemoryRuntimeJump(emitter, planAt, planOffset)
	}
	clone.Code = emitter.Buf
	return &clone
}

func emitLifecycleStatusCheckForTest(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.CmpRaxImm32(int32(status))
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleReturnedHandleCheckForTest(
	e *x64.Emitter,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0xb8) // movabs rax, process root domain handle
	var raw [8]byte
	binary.LittleEndian.PutUint64(
		raw[:],
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	e.Emit(raw[:]...)
	e.Emit(0x48, 0x39, 0xc2) // cmp rdx, rax
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
}

func emitLifecycleFailureForTest(
	e *x64.Emitter,
	code uint32,
	doneJumps *[]int,
) {
	e.MovEaxImm32(code)
	*doneJumps = append(*doneJumps, e.JmpRel32())
}

func emitLifecycleStateCheckForTest(
	e *x64.Emitter,
	state uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(
		0x41, 0x83, 0x7c, 0x24, linuxX64MemoryRootStateOffset, byte(state),
	) // cmp dword [r12+state], state
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleRootQwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode int,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0x83, 0xbc, 0x24) // cmp qword [r12+disp32], imm8
	emitRootDisp32ForTest(e, offset)
	e.Emit(byte(want))
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, uint32(failureCode), doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleDigestCheckForTest(e *x64.Emitter, doneJumps *[]int) {
	digest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	for word := 0; word < len(digest)/8; word++ {
		e.Emit(0x48, 0xb8) // movabs rax, expected digest word
		var raw [8]byte
		binary.LittleEndian.PutUint64(
			raw[:],
			binary.LittleEndian.Uint64(digest[word*8:]),
		)
		e.Emit(raw[:]...)
		offset := linuxX64MemoryRootProviderDigestOffset + word*8
		e.Emit(0x49, 0x39, 0x84, 0x24) // cmp [r12+disp32], rax
		emitRootDisp32ForTest(e, offset)
		matched := e.JzRel32()
		emitLifecycleFailureForTest(e, uint32(53+word), doneJumps)
		patchRuntimeJumpForTest(e, matched)
	}
}

func emitRootDisp32ForTest(e *x64.Emitter, offset int) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(offset))
	e.Emit(raw[:]...)
}

// emitRootSetQwordForTest stores a sign-extended imm32 into [r12+offset].
func emitRootSetQwordForTest(e *x64.Emitter, offset int, value int32) {
	e.Emit(0x49, 0xc7, 0x84, 0x24) // mov qword [r12+disp32], imm32
	emitRootDisp32ForTest(e, offset)
	emitRootDisp32ForTest(e, int(value))
}

// emitRootLoadRaxForTest loads rax from [r12+offset].
func emitRootLoadRaxForTest(e *x64.Emitter, offset int) {
	e.Emit(0x49, 0x8b, 0x84, 0x24) // mov rax, [r12+disp32]
	emitRootDisp32ForTest(e, offset)
}

func emitLifecycleRootDwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x41, 0x81, 0xbc, 0x24) // cmp dword [r12+disp32], imm32
	emitRootDisp32ForTest(e, offset)
	emitRootDisp32ForTest(e, int(want))
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleRootQword64CheckForTest(
	e *x64.Emitter,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitMemoryRuntimeMovabsRax(e, want)
	e.Emit(0x49, 0x39, 0x84, 0x24) // cmp [r12+disp32], rax
	emitRootDisp32ForTest(e, offset)
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleRootDigestCheckForTest(
	e *x64.Emitter,
	offset int,
	digest [32]byte,
	failureCode uint32,
	doneJumps *[]int,
) {
	for word := 0; word < len(digest)/8; word++ {
		emitLifecycleRootQword64CheckForTest(
			e,
			offset+word*8,
			binary.LittleEndian.Uint64(digest[word*8:]),
			failureCode,
			doneJumps,
		)
	}
}

func runLifecycleCandidateNativeForTest(
	t *testing.T,
	candidate *tobj.Object,
	mainObject *tobj.Object,
	precedingDataBytes int,
) {
	t.Helper()
	preceding := &tobj.Object{
		Target: "linux-x64",
		Module: "!memrt.preceding-data",
		Data:   make([]byte, precedingDataBytes),
	}
	// TOBJ v9 requires a contract table on every linked object. This padding
	// object only shifts the provider data base and requires nothing.
	precedingProfile, err := tobj.NewObjectRequirementProfileV1(preceding.Target, 0)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	preceding.RequirementProfile = &precedingProfile
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{mainObject, candidate, preceding},
		"main",
	)
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	path := filepath.Join(t.TempDir(), "memrt-lifecycle-native")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("WriteELF64LinuxX64: %v", err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("native lifecycle candidate failed: %v; output=%q", err, output)
	}
}

// lifecycleRegionsForTest resolves the standalone lifecycle profile and
// configuration records exactly as the memrt builder publishes them.
func lifecycleRegionsForTest() memoryRuntimeLifecycleRegions {
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		panic(err)
	}
	return linuxX64MemoryLifecycleRegions(digests)
}

// emitLifecycleAuthorityLoadRaxForTest loads rax with the lifecycle
// authority address published in the process root.
func emitLifecycleAuthorityLoadRaxForTest(e *x64.Emitter) {
	emitRootLoadRaxForTest(e, linuxX64MemoryRootLifecycleAuthorityPtrOffset)
}

// emitLifecycleAuthorityQwordCheckForTest compares the authority qword at
// offset with want through the root-published authority pointer.
func emitLifecycleAuthorityQwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.Emit(0x48, 0x8b, 0x80) // mov rax, [rax+disp32]
	emitRootDisp32ForTest(e, offset)
	e.Emit(0x48, 0xb9) // movabs rcx, want
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], want)
	e.Emit(raw[:]...)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

// emitLifecycleAuthorityDwordCheckForTest compares the authority dword at
// offset with want through the root-published authority pointer.
func emitLifecycleAuthorityDwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint32,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.Emit(0x8b, 0x80) // mov eax, [rax+disp32]
	emitRootDisp32ForTest(e, offset)
	e.Emit(0x3d) // cmp eax, imm32
	emitRootDisp32ForTest(e, int(want))
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

// emitLifecycleAuthorityRelativeCheckForTest checks that the qword at
// [authority+offset] equals authority+delta.
func emitLifecycleAuthorityRelativeCheckForTest(
	e *x64.Emitter,
	offset int,
	delta int,
	failureCode uint32,
	doneJumps *[]int,
) {
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.Emit(0x48, 0x8d, 0x88) // lea rcx, [rax+disp32]
	emitRootDisp32ForTest(e, delta)
	e.Emit(0x48, 0x8b, 0x80) // mov rax, [rax+disp32]
	emitRootDisp32ForTest(e, offset)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

// emitLifecycleBindingChecksForTest verifies the lifecycle-binding leaf
// state after a successful standalone init: the authority record, its
// mutable storage, and the root mirror fields.
func emitLifecycleBindingChecksForTest(e *x64.Emitter, doneJumps *[]int) {
	regions := lifecycleRegionsForTest()
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.TestRaxRax()
	nonZero := e.JnzRel32()
	emitLifecycleFailureForTest(e, 123, doneJumps)
	patchRuntimeJumpForTest(e, nonZero)
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	aligned := e.JzRel32()
	emitLifecycleFailureForTest(e, 124, doneJumps)
	patchRuntimeJumpForTest(e, aligned)
	emitLifecycleAuthorityQwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityControlOffset,
		linuxX64MemoryLifecycleControlActive,
		125,
		doneJumps,
	)
	emitLifecycleAuthorityRelativeCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityStorageBaseOffset,
		linuxX64MemoryLifecycleMutableOffset,
		126,
		doneJumps,
	)
	emitLifecycleAuthorityQwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityStorageBytesOffset,
		linuxX64MemoryLifecycleMutableBytes,
		127,
		doneJumps,
	)
	emitLifecycleAuthorityDwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityProfileOffset,
		linuxX64MemoryLifecycleProfileStandalone,
		128,
		doneJumps,
	)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.Emit(0x89, 0xc1) // mov ecx, eax
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.Emit(0x8b, 0x80) // mov eax, [rax+main_tid]
	emitRootDisp32ForTest(e, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	e.Emit(0x39, 0xc8) // cmp eax, ecx
	tidMatched := e.JzRel32()
	emitLifecycleFailureForTest(e, 129, doneJumps)
	patchRuntimeJumpForTest(e, tidMatched)
	emitLifecycleAuthorityQwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityKernelHandleOffset, 0, 130, doneJumps,
	)
	emitLifecycleAuthorityQwordCheckForTest(
		e,
		linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial,
		131,
		doneJumps,
	)
	emitLifecycleAuthorityDwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityLastStatusOffset, 0, 132, doneJumps,
	)
	emitLifecycleAuthorityDwordCheckForTest(
		e, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset, 0, 132, doneJumps,
	)
	emitLifecycleRootQword64CheckForTest(
		e, linuxX64MemoryRootLifecycleGenerationOffset, 1, 133, doneJumps,
	)
	emitLifecycleAuthorityLoadRaxForTest(e)
	e.Emit(0x48, 0x8d, 0x88) // lea rcx, [rax+plan offset]
	emitRootDisp32ForTest(e, linuxX64MemoryLifecyclePlanOffset)
	emitRootLoadRaxForTest(e, linuxX64MemoryRootTeardownPlanPtrOffset)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	planMatched := e.JzRel32()
	emitLifecycleFailureForTest(e, 134, doneJumps)
	patchRuntimeJumpForTest(e, planMatched)
	emitLifecycleRootDigestCheckForTest(
		e,
		linuxX64MemoryRootLifecycleProfileDigestOffset,
		regions.profileDigest,
		135,
		doneJumps,
	)
	emitLifecycleRootDigestCheckForTest(
		e,
		linuxX64MemoryRootConfigurationDigestOffset,
		regions.configurationDigest,
		136,
		doneJumps,
	)
	for word := 0; word < linuxX64MemoryLifecycleMutableBytes/8; word++ {
		emitLifecycleAuthorityQwordCheckForTest(
			e, linuxX64MemoryLifecycleMutableOffset+word*8, 0, 137, doneJumps,
		)
	}
}

// providerSymbolsForTest returns the advertised provider symbols in object
// order, skipping hidden private routines such as the lifecycle SHA-256.
func providerSymbolsForTest(obj *tobj.Object) []tobj.Symbol {
	out := make([]tobj.Symbol, 0, len(obj.Symbols))
	for _, symbol := range obj.Symbols {
		if strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
			out = append(out, symbol)
		}
	}
	return out
}
