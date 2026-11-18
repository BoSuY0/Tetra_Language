package execkernel

import (
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type taskTerminalNativeCaseV3 struct {
	name             string
	statuses         map[string]runtimeabi.MemoryRuntimeV2StatusCode
	fillCensus       bool
	fillConstruction bool
	fillProducer     bool
	producerBusyOnce bool
	firstStatus      runtimeabi.MemoryRuntimeV2StatusCode
	getterStatus     runtimeabi.MemoryRuntimeV2StatusCode
	secondStatus     runtimeabi.MemoryRuntimeV2StatusCode
	wantRecord       bool
}

func TestTaskTerminalJoinV3NativeLeaseAndFailureBoundaries(t *testing.T) {
	stale := runtimeabi.MemoryRuntimeV2StatusStaleHandle
	busy := runtimeabi.MemoryRuntimeV2StatusBusy
	tests := []taskTerminalNativeCaseV3{
		{
			name:       "success",
			fillCensus: true, fillConstruction: true, fillProducer: true,
			firstStatus: 0, getterStatus: 0, secondStatus: stale, wantRecord: true,
		},
		{
			name:             "producer busy resumes same lease",
			fillCensus:       true,
			fillConstruction: true,
			fillProducer:     true,
			producerBusyOnce: true,
			firstStatus:      busy,
			getterStatus:     stale,
			secondStatus:     0,
			wantRecord:       true,
		},
		{
			name: "domain close busy",
			statuses: map[string]runtimeabi.MemoryRuntimeV2StatusCode{
				taskOwnerDomainCloseV3: busy,
			},
			fillCensus: true, fillConstruction: true, fillProducer: true,
			firstStatus: busy, getterStatus: stale, secondStatus: busy,
		},
		{
			name: "lease release poisons",
			statuses: map[string]runtimeabi.MemoryRuntimeV2StatusCode{
				taskOwnerLeaseReleaseV3: stale,
			},
			fillCensus: true, fillConstruction: true, fillProducer: true,
			firstStatus: stale, getterStatus: stale, secondStatus: stale,
		},
		{
			name:             "empty census poisons",
			fillConstruction: true, fillProducer: true,
			firstStatus: stale, getterStatus: stale, secondStatus: stale,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			image := taskTerminalNativeImageV3(t, test)
			path := filepath.Join(t.TempDir(), "task-terminal-join-v3")
			if err := elf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command(path).CombinedOutput()
			if err != nil {
				t.Fatalf("native retained join: %v, output %q", err, output)
			}
		})
	}
}

type taskTerminalNativeCallV3 struct {
	at     int
	target string
}

func taskTerminalNativeImageV3(
	t *testing.T,
	test taskTerminalNativeCaseV3,
) *elf.Image {
	t.Helper()
	join, err := BuildTaskTerminalJoinObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	code, mainCalls := taskTerminalNativeMainV3(t, test)
	taskTerminalNativeAlignV3(&code)
	joinBase := len(code)
	code = append(code, join.Code...)
	symbols := make(map[string]int)
	for _, symbol := range join.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			symbols[symbol.Name] = joinBase + int(symbol.Offset)
		}
	}
	stubNames := []string{
		taskOwnerFinalizeV3,
		taskOwnerLeaseClaimV3,
		taskOwnerScopeDrainV3,
		taskOwnerWorkerJoinV3,
		taskOwnerDomainCloseV3,
		taskOwnerCensusGetV3,
		taskOwnerConstructionV3,
		taskOwnerLeaseReleaseV3,
		taskTerminalProducerV4,
		taskTerminalProducerGetV4,
	}
	var stubDataPatches []int
	for _, name := range stubNames {
		taskTerminalNativeAlignV3(&code)
		symbols[name] = len(code)
		stub, dataPatches := taskTerminalNativeStubV3(t, name, test)
		stubBase := len(code)
		code = append(code, stub...)
		for _, patch := range dataPatches {
			stubDataPatches = append(stubDataPatches, stubBase+patch)
		}
	}
	for _, call := range mainCalls {
		taskTerminalPatchV3(t, code, call.at, symbols[call.target])
	}
	data := append([]byte(nil), join.Data...)
	if test.producerBusyOnce {
		data = append(data, make([]byte, 8)...)
	}
	layout := elf.LinuxX86LayoutV8(len(code), 0, len(data))
	dataFromCode := layout.DataOffset - layout.CodeOffset
	for _, patch := range stubDataPatches {
		taskTerminalPatchV3(t, code, patch, dataFromCode+len(join.Data))
	}
	for _, reloc := range join.Relocs {
		at := joinBase + int(reloc.At)
		switch reloc.Kind {
		case tobj.RelocCallRel32:
			target, ok := symbols[reloc.Name]
			if !ok {
				t.Fatalf("native stub for %q is absent", reloc.Name)
			}
			taskTerminalPatchV3(t, code, at, target)
		case tobj.RelocDataDisp32:
			if reloc.Name != "" || reloc.Addend != 0 {
				t.Fatal("native join contains a foreign Data origin")
			}
			taskTerminalPatchV3(t, code, at, dataFromCode)
		default:
			t.Fatalf("unexpected native join relocation kind %d", reloc.Kind)
		}
	}
	return &elf.Image{Code: code, Data: data}
}

func taskTerminalNativeMainV3(
	t *testing.T,
	test taskTerminalNativeCaseV3,
) ([]byte, []taskTerminalNativeCallV3) {
	t.Helper()
	e := &x64.Emitter{}
	var calls []taskTerminalNativeCallV3
	var failures []int
	e.SubRspImm32(TaskTerminalFrozenRecordBytesV3)
	first := e.CallRel32()
	calls = append(calls, taskTerminalNativeCallV3{first, TaskTerminalJoinV3Symbol})
	e.CmpEaxImm32(int32(test.firstStatus))
	failures = append(failures, e.JnzRel32())
	e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp
	getter := e.CallRel32()
	calls = append(calls, taskTerminalNativeCallV3{getter, TaskTerminalFrozenGetV3Symbol})
	e.CmpEaxImm32(int32(test.getterStatus))
	failures = append(failures, e.JnzRel32())
	emitRecordChecks := func() {
		for _, check := range []struct {
			offset int32
			value  int32
		}{
			{0, 3},
			{4, TaskTerminalFrozenRecordBytesV3},
			{8, taskTerminalPhaseFrozenV3},
			{16, taskTerminalOperationMask},
			{24, 5},
			{32, 0x11111111},
			{160, 0x22222222},
			{496, 0x33333333},
			{TaskTerminalFrozenRecordBytesV3 - 4, 0},
		} {
			e.MovEaxFromRspDisp(check.offset)
			e.CmpEaxImm32(check.value)
			failures = append(failures, e.JnzRel32())
		}
	}
	if test.wantRecord && !test.producerBusyOnce {
		emitRecordChecks()
	}
	second := e.CallRel32()
	calls = append(calls, taskTerminalNativeCallV3{second, TaskTerminalJoinV3Symbol})
	e.CmpEaxImm32(int32(test.secondStatus))
	failures = append(failures, e.JnzRel32())
	if test.producerBusyOnce {
		e.Emit(0x48, 0x89, 0xe7) // mov rdi,rsp
		resumedGetter := e.CallRel32()
		calls = append(calls, taskTerminalNativeCallV3{
			resumedGetter,
			TaskTerminalFrozenGetV3Symbol,
		})
		e.CmpEaxImm32(0)
		failures = append(failures, e.JnzRel32())
		emitRecordChecks()
		third := e.CallRel32()
		calls = append(calls, taskTerminalNativeCallV3{third, TaskTerminalJoinV3Symbol})
		e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
		failures = append(failures, e.JnzRel32())
	}
	e.MovEdiImm32(0)
	e.MovEaxImm32(60)
	e.Syscall()
	failure := len(e.Buf)
	e.MovEdiImm32(1)
	e.MovEaxImm32(60)
	e.Syscall()
	for _, at := range failures {
		if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
			t.Fatal(err)
		}
	}
	return e.Buf, calls
}

func taskTerminalNativeStubV3(
	t *testing.T,
	name string,
	test taskTerminalNativeCaseV3,
) ([]byte, []int) {
	e := &x64.Emitter{}
	status := test.statuses[name]
	switch name {
	case taskOwnerLeaseClaimV3:
		if test.producerBusyOnce {
			code, patches := taskTerminalNativeBusyClaimStubV3(t, status)
			return code, patches
		}
		e.Emit(0x48, 0x89, 0xfa) // mov rdx,rdi: token low
		e.Emit(0x49, 0x89, 0xf8) // mov r8,rdi: token high
		e.Emit(0x49, 0x89, 0xf9) // mov r9,rdi: epoch
	case taskOwnerCensusGetV3:
		if test.fillCensus && status == 0 {
			taskTerminalNativeFillV3(e, runtimeabi.TaskTerminalOwnerCensusBytesV3, 0x11111111)
			return e.Buf, nil
		}
	case taskOwnerConstructionV3:
		if test.fillConstruction && status == 0 {
			taskTerminalNativeFillV3(
				e,
				runtimeabi.TaskTerminalOwnerConstructBytesV3,
				0x22222222,
			)
			return e.Buf, nil
		}
	case taskTerminalProducerV4:
		if test.producerBusyOnce && status == 0 {
			code, patches := taskTerminalNativeBusyProducerStubV3(t)
			return code, patches
		}
	case taskTerminalProducerGetV4:
		if test.fillProducer && status == 0 {
			taskTerminalNativeFillAtRDIV3(
				e,
				runtimeabi.TaskTerminalProducerRecordBytesV4,
				0x33333333,
			)
			return e.Buf, nil
		}
	}
	e.MovEaxImm32(uint32(status))
	e.Ret()
	return e.Buf, nil
}

func taskTerminalNativeBusyClaimStubV3(
	t *testing.T,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) ([]byte, []int) {
	t.Helper()
	e := &x64.Emitter{}
	e.Emit(0x83, 0xff, byte(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	notChildren := e.JnzRel32()
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+flag]
	dataPatch := len(e.Buf) - 4
	e.Emit(0x49, 0x8b, 0x02) // mov rax,[r10]
	e.Emit(0x48, 0x85, 0xc0)
	firstClaim := e.JzRel32()
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	e.Ret()
	regular := len(e.Buf)
	e.Emit(0x48, 0x89, 0xfa) // mov rdx,rdi: token low
	e.Emit(0x49, 0x89, 0xf8) // mov r8,rdi: token high
	e.Emit(0x49, 0x89, 0xf9) // mov r9,rdi: epoch
	e.MovEaxImm32(uint32(status))
	e.Ret()
	for _, branch := range []int{notChildren, firstClaim} {
		if err := x64.PatchRel32(e.Buf, branch, regular); err != nil {
			t.Fatal(err)
		}
	}
	return e.Buf, []int{dataPatch}
}

func taskTerminalNativeBusyProducerStubV3(t *testing.T) ([]byte, []int) {
	t.Helper()
	e := &x64.Emitter{}
	e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0) // lea r10,[rip+flag]
	dataPatch := len(e.Buf) - 4
	e.Emit(0x49, 0x8b, 0x02) // mov rax,[r10]
	e.Emit(0x48, 0x85, 0xc0)
	resumed := e.JnzRel32()
	e.MovRaxImm64(1)
	e.Emit(0x49, 0x89, 0x02) // mov [r10],rax
	e.MovRaxImm64(
		uint64(0x55)<<32 | uint64(runtimeabi.MemoryRuntimeV2StatusBusy),
	)
	e.Ret()
	success := len(e.Buf)
	e.Emit(0x31, 0xc0)
	e.Ret()
	if err := x64.PatchRel32(e.Buf, resumed, success); err != nil {
		t.Fatal(err)
	}
	return e.Buf, []int{dataPatch}
}

func taskTerminalNativeFillV3(e *x64.Emitter, bytes int, value uint64) {
	e.Emit(0x48, 0x89, 0xcf) // mov rdi,rcx: getter output
	taskTerminalNativeFillAtRDIV3(e, bytes, value)
}

func taskTerminalNativeFillAtRDIV3(e *x64.Emitter, bytes int, value uint64) {
	e.MovEcxImm32(uint32(bytes / 8))
	e.MovRaxImm64(value)
	e.Emit(0xfc, 0xf3, 0x48, 0xab)
	e.Emit(0x31, 0xc0)
	e.Ret()
}

func taskTerminalNativeAlignV3(code *[]byte) {
	for len(*code)%16 != 0 {
		*code = append(*code, 0x90)
	}
}

func taskTerminalPatchV3(t *testing.T, code []byte, at, target int) {
	t.Helper()
	delta := int64(target) - int64(at+4)
	if delta < -1<<31 || delta > 1<<31-1 || at < 0 || at+4 > len(code) {
		t.Fatal("native Task terminal displacement is out of range")
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
}
