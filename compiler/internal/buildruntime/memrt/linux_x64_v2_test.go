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

func TestLinuxX64MemoryRuntimeDataReservesAlignedPrivateRoot(t *testing.T) {
	obj, err := BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	if linuxX64MemoryRootAlignment != 64 {
		t.Fatalf("root alignment = %d, want 64", linuxX64MemoryRootAlignment)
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
	if len(candidate.Symbols) != v1Count+2 {
		t.Fatalf("candidate symbols = %d, want v1 plus init/shutdown", len(candidate.Symbols))
	}
	wantV2 := runtimeabi.MemoryRuntimeV2SymbolContracts()[:2]
	for i, contract := range wantV2 {
		symbol := candidate.Symbols[v1Count+i]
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
	candidate = addLifecycleRootProbeForTest(candidate)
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
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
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

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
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
	for index, check := range []struct {
		offset int
		value  uint64
	}{
		{13056, 0},
		{13064, 0},
		{13072, 0},
		{13080, 0},
		{13088, 1 << 32},
		{13096, 4096},
		{13104, 0},
		{13112, 0},
		{13120, 0},
		{13128, 0},
		{13136, 0},
		{13144, 0},
		{13152, 0},
		{13160, 0},
		{13168, 0},
	} {
		emitLifecycleRootExactQwordCheckForTest(
			e,
			check.offset,
			check.value,
			uint32(76+index),
			&doneJumps,
		)
	}

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		57,
		&doneJumps,
	)
	emitLifecycleReturnedHandleCheckForTest(e, 58, &doneJumps)

	emitBlockedShutdownCaseForTest(
		e,
		&relocs,
		linuxX64MemoryRootWorkerCountOffset,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		59,
		&doneJumps,
	)
	emitBlockedShutdownCaseForTest(
		e,
		&relocs,
		linuxX64MemoryRootLiveCountOffset,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		62,
		&doneJumps,
	)
	emitBlockedShutdownCaseForTest(
		e,
		&relocs,
		linuxX64MemoryRootRemoteCountOffset,
		runtimeabi.MemoryRuntimeV2StatusBusy,
		65,
		&doneJumps,
	)
	emitBlockedShutdownCaseForTest(
		e,
		&relocs,
		linuxX64MemoryRootNonprocessCountOffset,
		runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
		68,
		&doneJumps,
	)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusOK,
		71,
		&doneJumps,
	)
	emitLifecycleStateCheckForTest(
		e,
		linuxX64MemoryLifecycleShutDown,
		72,
		&doneJumps,
	)

	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(
		e,
		runtimeabi.MemoryRuntimeV2StatusShutDown,
		73,
		&doneJumps,
	)
	emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeInitV2Symbol)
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

func addLifecycleRootProbeForTest(candidate *tobj.Object) *tobj.Object {
	clone := *candidate
	clone.Code = append([]byte(nil), candidate.Code...)
	clone.Symbols = append([]tobj.Symbol(nil), candidate.Symbols...)
	clone.Relocs = append([]tobj.Reloc(nil), candidate.Relocs...)
	emitter := &x64.Emitter{Buf: clone.Code}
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
		0x41, 0x83, 0x7c, 0x24,
		byte(linuxX64MemoryRootStateOffset), byte(state),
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
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(offset))
	e.Emit(raw[:]...)
	e.Emit(byte(want))
	ok := e.JzRel32()
	emitLifecycleFailureForTest(e, uint32(failureCode), doneJumps)
	patchRuntimeJumpForTest(e, ok)
}

func emitLifecycleRootExactQwordCheckForTest(
	e *x64.Emitter,
	offset int,
	want uint64,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x48, 0xb8) // movabs rax, want
	var value [8]byte
	binary.LittleEndian.PutUint64(value[:], want)
	e.Emit(value[:]...)
	e.Emit(0x49, 0x39, 0x84, 0x24) // cmp [r12+disp32], rax
	var displacement [4]byte
	binary.LittleEndian.PutUint32(displacement[:], uint32(offset))
	e.Emit(displacement[:]...)
	matched := e.JzRel32()
	emitLifecycleFailureForTest(e, failureCode, doneJumps)
	patchRuntimeJumpForTest(e, matched)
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
		e.Emit(0x49, 0x39, 0x44, 0x24, byte(offset)) // cmp [r12+offset], rax
		matched := e.JzRel32()
		emitLifecycleFailureForTest(e, uint32(53+word), doneJumps)
		patchRuntimeJumpForTest(e, matched)
	}
}

func emitBlockedShutdownCaseForTest(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	counterOffset int,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	failureCode uint32,
	doneJumps *[]int,
) {
	e.Emit(0x49, 0xc7, 0x84, 0x24) // mov qword [r12+disp32], 1
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], uint32(counterOffset))
	e.Emit(raw[:]...)
	e.Emit(0x01, 0x00, 0x00, 0x00)
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeShutdownV2Symbol)
	emitLifecycleStatusCheckForTest(e, status, failureCode, doneJumps)
	emitLifecycleStateCheckForTest(
		e,
		linuxX64MemoryLifecycleActive,
		failureCode+1,
		doneJumps,
	)
	emitLifecycleRootQwordCheckForTest(
		e,
		counterOffset,
		1,
		int(failureCode+2),
		doneJumps,
	)
	e.Emit(0x49, 0xc7, 0x84, 0x24) // mov qword [r12+disp32], 0
	e.Emit(raw[:]...)
	e.Emit(0x00, 0x00, 0x00, 0x00)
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
	prepareMemoryRuntimeObjectsV8ForTest(t, mainObject, candidate, preceding)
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
