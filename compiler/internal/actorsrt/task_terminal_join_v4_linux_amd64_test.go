package actorsrt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"

	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	taskTerminalPrepareTransitionFaultV4 = "__test_task_terminal_prepare_transition_fault_v4"
	taskTerminalPrepareBusyOnceV4        = "__test_task_terminal_prepare_busy_once_v4"
	taskTerminalPrepareBusyStateV4       = "__test_task_terminal_prepare_busy_state_v4"
)

func TestTaskTerminalJoinV4NativePositiveAndCancellation(t *testing.T) {
	for _, test := range []struct {
		name       string
		cancel     bool
		wantBirths uint64
	}{
		{"positive", false, 3},
		{"cancellation", true, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
			producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
			if err != nil {
				t.Fatal(err)
			}
			join, err := execkernel.BuildTaskTerminalJoinObjectV3()
			if err != nil {
				t.Fatal(err)
			}
			main := taskTerminalNativeJoinMainV4(t, test.cancel)
			objects := []*tobj.Object{main, producer, join}
			objects = append(objects, ownerObjects[:]...)
			image, err := linker.LinkLinuxX64(objects, "main")
			if err != nil {
				t.Fatal(err)
			}
			taskTerminalPatchPrivateSitesV4(
				t,
				image,
				main,
				ownerObjects,
				objects,
				constructor.PrivateBindingSitesV3(),
			)
			path := filepath.Join(t.TempDir(), "task-terminal-native-v4")
			if err := elf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command(path).Output()
			if err != nil {
				if failure, ok := err.(*exec.ExitError); ok {
					t.Fatalf("native terminal join: %v, stderr %q", err, failure.Stderr)
				}
				t.Fatal(err)
			}
			if len(output) != runtimeabi.TaskTerminalFrozenRecordBytesV3 {
				t.Fatalf("native terminal record has %d bytes", len(output))
			}
			record, err := runtimeabi.ParseTaskTerminalFrozenRecordV3(output)
			if err != nil {
				t.Fatal(err)
			}
			construction := record.OwnerConstructionRecordV3().IdentityV3()
			census := record.CensusRecordV3().IdentityV3()
			producerRecord := record.ProducerRecordV4()
			if construction.AllocationBirths != test.wantBirths ||
				construction.AllocationReleases != test.wantBirths ||
				census.AllocationBirths != test.wantBirths ||
				census.AllocationReleases != test.wantBirths ||
				producerRecord.LeaseEpochV4()+3 != census.LeaseEpoch ||
				census.LeaseEpoch+1 != construction.LeaseEpoch {
				t.Fatal("native terminal identity or lease order differs")
			}
			rows := producerRecord.ChildRowsV4()
			for index := range rows {
				parsed, err := runtimeabi.ParseTaskOwnerChildIdentityRecordV3(
					runtimeabi.MemoryActorChildKindV1(index+1),
					rows[index][:],
				)
				if err != nil || parsed.IdentityV3().State !=
					runtimeabi.MemoryActorChildRowChargeReleasedV1 {
					t.Fatalf("native terminal child %d differs: %v", index+1, err)
				}
			}
		})
	}
}

func TestTaskTerminalJoinV4NativeConstructionRollbackRefusal(t *testing.T) {
	constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
	schedulerRole := runtimeabi.TaskOwnerObjectSchedulerV3 - 1
	wire, err := tobj.MarshalObject(ownerObjects[schedulerRole])
	if err != nil {
		t.Fatal(err)
	}
	faultScheduler, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	changed := 0
	for index := range faultScheduler.Relocs {
		if faultScheduler.Relocs[index].Name ==
			runtimeabi.TaskOwnerActivationPublishV3Symbol {
			faultScheduler.Relocs[index].Name = taskOwnerRollbackFaultSymbolV3
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("terminal rollback fault sites=%d, want one", changed)
	}
	ownerObjects[schedulerRole] = faultScheduler
	producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	join, err := execkernel.BuildTaskTerminalJoinObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	main := taskTerminalNativeRollbackJoinMainV4(t)
	objects := []*tobj.Object{main, producer, join}
	objects = append(objects, ownerObjects[:]...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskTerminalPatchPrivateSitesV4(
		t,
		image,
		main,
		ownerObjects,
		objects,
		constructor.PrivateBindingSitesV3(),
	)
	path := filepath.Join(t.TempDir(), "task-terminal-rollback-v4")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			t.Fatalf("native terminal rollback: %v, stderr %q", err, failure.Stderr)
		}
		t.Fatal(err)
	}
	if len(output) != runtimeabi.TaskOwnerNativeStateBytesV3 {
		t.Fatalf("native terminal rollback state has %d bytes", len(output))
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"phase", runtimeabi.TaskOwnerRecordPhaseOffsetV3,
			uint64(runtimeabi.TaskOwnerPhaseRolledBackV3)},
		{"births", runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3, 2},
		{"releases", runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3, 2},
		{"rollback", runtimeabi.TaskOwnerRecordRollbackCountOffsetV3, 1},
		{"executed", townStateExecutedMaskV3, 0},
	} {
		if got := binary.LittleEndian.Uint64(output[field.offset:]); got != field.want {
			t.Fatalf("native terminal rollback %s=%d, want %d", field.name, got, field.want)
		}
	}
}

func TestTaskTerminalProducerV4NativeRefusalAndSingleUseEdges(t *testing.T) {
	constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
	producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	main := taskTerminalNativeProducerRefusalMainV4(t, false)
	objects := []*tobj.Object{main, producer}
	objects = append(objects, ownerObjects[:]...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskTerminalPatchPrivateSitesV4(
		t,
		image,
		main,
		ownerObjects,
		objects,
		constructor.PrivateBindingSitesV3(),
	)
	path := filepath.Join(t.TempDir(), "task-terminal-producer-refusals-v4")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			t.Fatalf("native terminal producer refusals: %v, stderr %q", err, failure.Stderr)
		}
		t.Fatal(err)
	}
	producerRecord, err := runtimeabi.ParseTaskTerminalProducerRecordV4(output)
	if err != nil {
		t.Fatal(err)
	}
	if producerRecord.LeaseEpochV4() == 0 {
		t.Fatal("native terminal producer did not retain the operation-6 epoch")
	}
}

func TestTaskTerminalJoinV4NativeUnjoinedCandidateRefusal(t *testing.T) {
	constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
	producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	join, err := execkernel.BuildTaskTerminalJoinObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	main := taskTerminalNativeUnjoinedMainV4(t)
	objects := []*tobj.Object{main, producer, join}
	objects = append(objects, ownerObjects[:]...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskTerminalPatchPrivateSitesV4(
		t,
		image,
		main,
		ownerObjects,
		objects,
		constructor.PrivateBindingSitesV3(),
	)
	path := filepath.Join(t.TempDir(), "task-terminal-unjoined-v4")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			t.Fatalf("native terminal unjoined: %v, stderr %q", err, failure.Stderr)
		}
		t.Fatal(err)
	}
	if len(output) != runtimeabi.TaskOwnerNativeStateBytesV3 {
		t.Fatalf("native terminal unjoined state has %d bytes", len(output))
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"phase", runtimeabi.TaskOwnerRecordPhaseOffsetV3,
			uint64(runtimeabi.TaskOwnerPhaseActivatedV3)},
		{"births", runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3, 2},
		{"releases", runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3, 0},
		{"rollback", runtimeabi.TaskOwnerRecordRollbackCountOffsetV3, 0},
		{"executed", townStateExecutedMaskV3, 0},
	} {
		if got := binary.LittleEndian.Uint64(output[field.offset:]); got != field.want {
			t.Fatalf("native terminal unjoined %s=%d, want %d", field.name, got, field.want)
		}
	}
}

func TestTaskTerminalProducerV4NativeRowRefusals(t *testing.T) {
	rowOne := int32(runtimeabi.MemoryActorChildHeaderBytesV1)
	rowTwo := rowOne + runtimeabi.MemoryActorChildRowBytesV1
	tests := []struct {
		name       string
		wantStatus uint32
		mutate     func(*taskOwnerNativeEmitterV3, int)
	}{
		{"wrong-generation", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowMappingGenerationV1,
					7,
				)
			}},
		{"wrong-rank", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm32(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowRankOffsetV1,
					6,
				)
			}},
		{"wrong-extent", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowExtentOffsetV1,
					4_096,
				)
			}},
		{"misaligned-base", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.load(
					townAX,
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowBaseOffsetV1,
				)
				e.opImm(townAX, 0, 1)
				e.store(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowBaseOffsetV1,
					townAX,
				)
			}},
		{"range-overflow", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowBaseOffsetV1,
					^uint64(4_095),
				)
			}},
		{"reserved", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm32(ledger, rowOne+76, 1)
			}},
		{"layout", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
					1,
				)
			}},
		{"initial-content", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowContentDigestOffsetV1,
					1,
				)
			}},
		{"initial-lifecycle", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.storeImm(
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowLifecycleGenerationV1,
					1,
				)
			}},
		{"overlap", uint32(runtimeabi.TaskOwnerStatusCorruptV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.load(
					townAX,
					ledger,
					rowOne+runtimeabi.MemoryActorChildRowBaseOffsetV1,
				)
				e.store(
					ledger,
					rowTwo+runtimeabi.MemoryActorChildRowBaseOffsetV1,
					townAX,
				)
			}},
		{"mixed-ledger", uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
			func(e *taskOwnerNativeEmitterV3, ledger int) {
				e.load(
					townAX,
					ledger,
					rowTwo+runtimeabi.MemoryActorChildRowDomainOffsetV1,
				)
				e.opImm(townAX, 0, 1)
				e.store(
					ledger,
					rowTwo+runtimeabi.MemoryActorChildRowDomainOffsetV1,
					townAX,
				)
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
			producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
			if err != nil {
				t.Fatal(err)
			}
			main := taskTerminalNativeProducerRowRefusalMainV4(
				t,
				test.wantStatus,
				test.mutate,
			)
			objects := []*tobj.Object{main, producer}
			objects = append(objects, ownerObjects[:]...)
			image, err := linker.LinkLinuxX64(objects, "main")
			if err != nil {
				t.Fatal(err)
			}
			taskTerminalPatchPrivateSitesV4(
				t,
				image,
				main,
				ownerObjects,
				objects,
				constructor.PrivateBindingSitesV3(),
			)
			path := filepath.Join(t.TempDir(), "task-terminal-row-refusal-v4")
			if err := elf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			if output, err := exec.Command(path).CombinedOutput(); err != nil {
				t.Fatalf("native producer row refusal: %v, output %q", err, output)
			}
		})
	}
}

func TestTaskTerminalProducerV4NativeTransitionIdentityRefusal(t *testing.T) {
	constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
	producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	producer = taskTerminalRedirectFirstPrepareV4(
		t,
		producer,
		taskTerminalPrepareTransitionFaultV4,
	)
	main := taskTerminalNativeProducerRowRefusalMainV4(
		t,
		uint32(runtimeabi.TaskOwnerStatusCorruptV3),
		func(*taskOwnerNativeEmitterV3, int) {},
	)
	fault := taskTerminalNativePrepareTransitionFaultV4(t)
	objects := []*tobj.Object{main, producer, fault}
	objects = append(objects, ownerObjects[:]...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskTerminalPatchPrivateSitesV4(
		t,
		image,
		main,
		ownerObjects,
		objects,
		constructor.PrivateBindingSitesV3(),
	)
	path := filepath.Join(t.TempDir(), "task-terminal-transition-refusal-v4")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("native producer transition refusal: %v, output %q", err, output)
	}
}

func TestTaskTerminalProducerV4NativeBusyResumesSameLease(t *testing.T) {
	constructor, ownerObjects := taskOwnerNativeConstructorV3(t)
	producer, err := trustedunits.BuildTaskTerminalProducerObjectV4()
	if err != nil {
		t.Fatal(err)
	}
	producer = taskTerminalRedirectFirstPrepareV4(
		t,
		producer,
		taskTerminalPrepareBusyOnceV4,
	)
	main := taskTerminalNativeProducerRefusalMainV4(t, true)
	fault := taskTerminalNativePrepareBusyOnceV4(t)
	objects := []*tobj.Object{main, producer, fault}
	objects = append(objects, ownerObjects[:]...)
	image, err := linker.LinkLinuxX64(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskTerminalPatchPrivateSitesV4(
		t,
		image,
		main,
		ownerObjects,
		objects,
		constructor.PrivateBindingSitesV3(),
	)
	path := filepath.Join(t.TempDir(), "task-terminal-producer-busy-v4")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			t.Fatalf("native producer busy resume: %v, stderr %q", err, failure.Stderr)
		}
		t.Fatal(err)
	}
	if _, err := runtimeabi.ParseTaskTerminalProducerRecordV4(output); err != nil {
		t.Fatal(err)
	}
}

func taskTerminalNativeJoinMainV4(t *testing.T, cancel bool) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x34424e494f4a5454)
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	failures := make([]string, 0, 8)
	callOK := func(symbol string) {
		e.externalCall(symbol)
		e.test(townAX)
		label := fmt.Sprintf("terminal_join_failure_%d", len(failures)+1)
		failures = append(failures, label)
		e.branch(label, 0x0f, 0x85)
	}
	callOK(runtimeabi.TaskOwnerConstructV3Symbol)
	e.namedData(townBX, runtimeabi.TaskOwnerNativeStateSymbolV3)
	if cancel {
		e.imm64(townDI, 0x43414e43454c0001)
		callOK(runtimeabi.TaskOwnerCancelV3Symbol)
	} else {
		e.load(townDI, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
		e.load(townR11, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
		e.load(townSI, townR11, 176)
		e.load(townDX, townBX, runtimeabi.TaskOwnerRecordMappingBaseOffsetV3)
		e.load(townCX, townBX, runtimeabi.TaskOwnerRecordTicketArenaOffsetV3)
		e.imm32(townR8, 2)
		e.imm32(townR9, 2)
		e.mov(townR14, townSP)
		e.load(townAX, townBX, townStateSchedulerStackV3)
		e.opImm(townAX, 0, runtimeabi.TaskOwnerSchedulerStackBytesV3)
		e.andImm(townAX, ^uint32(15))
		e.mov(townSP, townAX)
		e.opImm(townSP, 5, 8)
		e.imm32(townAX, 1)
		e.emit(0x50)
		e.externalCall(runtimeabi.TaskOwnerProtectedEntryV3Symbol)
		e.opImm(townSP, 0, 16)
		e.mov(townSP, townR14)
		e.test(townAX)
		label := fmt.Sprintf("terminal_join_failure_%d", len(failures)+1)
		failures = append(failures, label)
		e.branch(label, 0x0f, 0x85)
	}
	callOK(execkernel.TaskTerminalJoinV3Symbol)
	taskOwnerNativeOwnBSSV3(e, townDI, 0)
	callOK(execkernel.TaskTerminalFrozenGetV3Symbol)
	e.externalCall(execkernel.TaskTerminalJoinV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	staleFailure := fmt.Sprintf("terminal_join_failure_%d", len(failures)+1)
	failures = append(failures, staleFailure)
	e.branch(staleFailure, 0x0f, 0x85)
	e.imm32(townAX, 1)
	e.imm32(townDI, 1)
	taskOwnerNativeOwnBSSV3(e, townSI, 0)
	e.imm32(townDX, runtimeabi.TaskTerminalFrozenRecordBytesV3)
	e.emit(0x0f, 0x05)
	e.cmpImm(townAX, runtimeabi.TaskTerminalFrozenRecordBytesV3)
	writeFailure := fmt.Sprintf("terminal_join_failure_%d", len(failures)+1)
	failures = append(failures, writeFailure)
	e.branch(writeFailure, 0x0f, 0x85)
	e.xor(townAX, townAX)
	e.branch("terminal_join_return", 0xe9)
	for index, label := range failures {
		e.label(label)
		e.imm32(townAX, uint32(40+index))
		e.branch("terminal_join_return", 0xe9)
	}
	e.label("terminal_join_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_terminal_native_main_v4",
		CompilerVersion:    "task-terminal-native-main-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		BSSBytes:           runtimeabi.TaskTerminalFrozenRecordBytesV3,
		BSSAlign:           64,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: e.relocs,
	}
}

func taskTerminalNativeRollbackJoinMainV4(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x3442524a4e545454)
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	e.externalCall(runtimeabi.TaskOwnerConstructV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.TaskOwnerStatusAllocationFailedV3))
	e.branch("terminal_rollback_failure", 0x0f, 0x85)
	e.namedData(townBX, runtimeabi.TaskOwnerNativeStateSymbolV3)
	e.externalCall(execkernel.TaskTerminalJoinV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.TaskOwnerStatusInvalidStateV3))
	e.branch("terminal_rollback_failure", 0x0f, 0x85)
	taskOwnerNativeOwnBSSV3(e, townDI, 0)
	e.externalCall(execkernel.TaskTerminalFrozenGetV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	e.branch("terminal_rollback_failure", 0x0f, 0x85)
	e.imm32(townAX, 1)
	e.imm32(townDI, 1)
	e.mov(townSI, townBX)
	e.imm32(townDX, runtimeabi.TaskOwnerNativeStateBytesV3)
	e.emit(0x0f, 0x05)
	e.cmpImm(townAX, runtimeabi.TaskOwnerNativeStateBytesV3)
	e.branch("terminal_rollback_failure", 0x0f, 0x85)
	e.xor(townAX, townAX)
	e.branch("terminal_rollback_return", 0xe9)
	e.label("terminal_rollback_failure")
	e.imm32(townAX, 71)
	e.label("terminal_rollback_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	faultAt := uint32(len(e.code))
	e.xor(townAX, townAX)
	e.emit(0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_terminal_rollback_main_v4",
		CompilerVersion:    "task-terminal-rollback-main-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		BSSBytes:           runtimeabi.TaskTerminalFrozenRecordBytesV3,
		BSSAlign:           64,
		Symbols: []tobj.Symbol{
			{Name: "main", Section: tobj.SymbolSectionCodeV1},
			{Name: taskOwnerRollbackFaultSymbolV3,
				Section: tobj.SymbolSectionCodeV1, Offset: faultAt},
		},
		Relocs: e.relocs,
	}
}

func taskTerminalNativeProducerRefusalMainV4(t *testing.T, busyFirst bool) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x34524650544e5454)
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	failures := make([]string, 0, 24)
	callStatus := func(symbol string, status uint32) {
		e.externalCall(symbol)
		e.cmpImm(townAX, status)
		label := fmt.Sprintf("terminal_producer_failure_%d", len(failures)+1)
		failures = append(failures, label)
		e.branch(label, 0x0f, 0x85)
	}
	callOK := func(symbol string) { callStatus(symbol, 0) }
	callOK(runtimeabi.TaskOwnerConstructV3Symbol)
	e.imm64(townDI, 0x43414e43454c0001)
	callOK(runtimeabi.TaskOwnerCancelV3Symbol)
	callOK(runtimeabi.TaskOwnerRetainedFinalizeV3Symbol)
	emitOperation := func(
		operation runtimeabi.TaskOwnerLeaseOperationV3,
		endpoint string,
		output int32,
	) {
		e.imm32(townDI, uint32(operation))
		callOK(runtimeabi.TaskOwnerLeaseClaimV3Symbol)
		e.mov(townR12, townDX)
		e.mov(townR13, townR8)
		e.mov(townR14, townR9)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		if output >= 0 {
			taskOwnerNativeOwnBSSV3(e, townCX, uint32(output))
		}
		callOK(endpoint)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		callOK(runtimeabi.TaskOwnerLeaseReleaseV3Symbol)
	}
	emitOperation(
		runtimeabi.TaskOwnerLeaseScopeDrainV3,
		runtimeabi.TaskOwnerScopeDrainV3Symbol,
		-1,
	)
	e.imm32(townDI, uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	callOK(runtimeabi.TaskOwnerLeaseClaimV3Symbol)
	e.mov(townR12, townDX)
	e.mov(townR13, townR8)
	e.mov(townR14, townR9)
	e.xor(townDI, townDI)
	e.xor(townSI, townSI)
	e.mov(townDX, townR14)
	callStatus(
		runtimeabi.TaskTerminalProducerV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	e.opImm(townDX, 0, 1)
	callStatus(
		runtimeabi.TaskTerminalProducerV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	e.mov(townDI, townR12)
	e.opImm(townDI, 0, 1)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callStatus(
		runtimeabi.TaskTerminalProducerV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	if busyFirst {
		e.externalCall(runtimeabi.TaskTerminalProducerV4Symbol)
		e.imm64(
			townR11,
			uint64(0x55)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusBusy),
		)
		e.cmp(townAX, townR11)
		label := fmt.Sprintf("terminal_producer_failure_%d", len(failures)+1)
		failures = append(failures, label)
		e.branch(label, 0x0f, 0x85)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
	}
	callOK(runtimeabi.TaskTerminalProducerV4Symbol)
	e.xor(townDI, townDI)
	callStatus(
		runtimeabi.TaskTerminalProducerFrozenGetV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	taskOwnerNativeOwnBSSV3(e, townDI, 1)
	callStatus(
		runtimeabi.TaskTerminalProducerFrozenGetV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	e.namedData(townDI, runtimeabi.TaskTerminalProducerStateV4Symbol)
	callStatus(
		runtimeabi.TaskTerminalProducerFrozenGetV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidArgumentV3),
	)
	taskOwnerNativeOwnBSSV3(e, townDI, 0)
	callOK(runtimeabi.TaskTerminalProducerFrozenGetV4Symbol)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callStatus(
		runtimeabi.TaskTerminalProducerV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusStaleLeaseV3),
	)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callOK(runtimeabi.TaskOwnerLeaseReleaseV3Symbol)
	emitOperation(
		runtimeabi.TaskOwnerLeaseWorkerJoinV3,
		runtimeabi.TaskOwnerWorkerJoinV3Symbol,
		-1,
	)
	emitOperation(
		runtimeabi.TaskOwnerLeaseDomainCloseV3,
		runtimeabi.TaskOwnerDomainCloseV3Symbol,
		-1,
	)
	emitOperation(
		runtimeabi.TaskOwnerLeaseCensusReadV3,
		runtimeabi.TaskOwnerCensusGetV3Symbol,
		runtimeabi.TaskTerminalProducerRecordBytesV4,
	)
	emitOperation(
		runtimeabi.TaskOwnerLeaseConstructionReadV3,
		runtimeabi.TaskOwnerConstructionGetV3Symbol,
		runtimeabi.TaskTerminalProducerRecordBytesV4+
			runtimeabi.TaskOwnerCensusRecordBytesV3,
	)
	e.imm32(townAX, 1)
	e.imm32(townDI, 1)
	taskOwnerNativeOwnBSSV3(e, townSI, 0)
	e.imm32(townDX, runtimeabi.TaskTerminalProducerRecordBytesV4)
	e.emit(0x0f, 0x05)
	e.cmpImm(townAX, runtimeabi.TaskTerminalProducerRecordBytesV4)
	writeFailure := fmt.Sprintf("terminal_producer_failure_%d", len(failures)+1)
	failures = append(failures, writeFailure)
	e.branch(writeFailure, 0x0f, 0x85)
	e.xor(townAX, townAX)
	e.branch("terminal_producer_return", 0xe9)
	for index, label := range failures {
		e.label(label)
		e.imm32(townAX, uint32(80+index))
		e.branch("terminal_producer_return", 0xe9)
	}
	e.label("terminal_producer_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_terminal_producer_refusal_main_v4",
		CompilerVersion:    "task-terminal-producer-refusal-main-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		BSSBytes: runtimeabi.TaskTerminalProducerRecordBytesV4 +
			runtimeabi.TaskOwnerCensusRecordBytesV3 +
			runtimeabi.TaskOwnerConstructionRecordBytesV3,
		BSSAlign: 64,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: e.relocs,
	}
}

func taskTerminalNativeUnjoinedMainV4(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x344a4e554e545454)
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	e.externalCall(runtimeabi.TaskOwnerConstructV3Symbol)
	e.test(townAX)
	e.branch("terminal_unjoined_failure", 0x0f, 0x85)
	e.namedData(townBX, runtimeabi.TaskOwnerNativeStateSymbolV3)
	e.externalCall(execkernel.TaskTerminalJoinV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.TaskOwnerStatusInvalidStateV3))
	e.branch("terminal_unjoined_failure", 0x0f, 0x85)
	taskOwnerNativeOwnBSSV3(e, townDI, 0)
	e.externalCall(execkernel.TaskTerminalFrozenGetV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
	e.branch("terminal_unjoined_failure", 0x0f, 0x85)
	e.imm32(townAX, 1)
	e.imm32(townDI, 1)
	e.mov(townSI, townBX)
	e.imm32(townDX, runtimeabi.TaskOwnerNativeStateBytesV3)
	e.emit(0x0f, 0x05)
	e.cmpImm(townAX, runtimeabi.TaskOwnerNativeStateBytesV3)
	e.branch("terminal_unjoined_failure", 0x0f, 0x85)
	e.xor(townAX, townAX)
	e.branch("terminal_unjoined_return", 0xe9)
	e.label("terminal_unjoined_failure")
	e.imm32(townAX, 72)
	e.label("terminal_unjoined_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_terminal_unjoined_main_v4",
		CompilerVersion:    "task-terminal-unjoined-main-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		BSSBytes:           runtimeabi.TaskTerminalFrozenRecordBytesV3,
		BSSAlign:           64,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: e.relocs,
	}
}

func taskTerminalNativeProducerRowRefusalMainV4(
	t *testing.T,
	wantStatus uint32,
	mutate func(*taskOwnerNativeEmitterV3, int),
) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x34575250544e5454)
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	failures := make([]string, 0, 10)
	callStatus := func(symbol string, status uint32) {
		e.externalCall(symbol)
		e.cmpImm(townAX, status)
		label := fmt.Sprintf("terminal_row_failure_%d", len(failures)+1)
		failures = append(failures, label)
		e.branch(label, 0x0f, 0x85)
	}
	callOK := func(symbol string) { callStatus(symbol, 0) }
	callOK(runtimeabi.TaskOwnerConstructV3Symbol)
	e.imm64(townDI, 0x43414e43454c0001)
	callOK(runtimeabi.TaskOwnerCancelV3Symbol)
	callOK(runtimeabi.TaskOwnerRetainedFinalizeV3Symbol)
	e.imm32(townDI, uint32(runtimeabi.TaskOwnerLeaseScopeDrainV3))
	callOK(runtimeabi.TaskOwnerLeaseClaimV3Symbol)
	e.mov(townR12, townDX)
	e.mov(townR13, townR8)
	e.mov(townR14, townR9)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callOK(runtimeabi.TaskOwnerScopeDrainV3Symbol)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callOK(runtimeabi.TaskOwnerLeaseReleaseV3Symbol)
	e.imm32(townDI, uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	callOK(runtimeabi.TaskOwnerLeaseClaimV3Symbol)
	e.mov(townR12, townDX)
	e.mov(townR13, townR8)
	e.mov(townR14, townR9)
	e.namedData(townR15, runtimeabi.TaskOwnerChildLedgerV3Symbol)
	mutate(e, townR15)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callStatus(runtimeabi.TaskTerminalProducerV4Symbol, wantStatus)
	taskOwnerNativeOwnBSSV3(e, townDI, 0)
	callStatus(
		runtimeabi.TaskTerminalProducerFrozenGetV4Symbol,
		uint32(runtimeabi.TaskOwnerStatusInvalidStateV3),
	)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callOK(runtimeabi.TaskOwnerLeaseReleaseV3Symbol)
	e.xor(townAX, townAX)
	e.branch("terminal_row_return", 0xe9)
	for index, label := range failures {
		e.label(label)
		e.imm32(townAX, uint32(100+index))
		e.branch("terminal_row_return", 0xe9)
	}
	e.label("terminal_row_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_terminal_row_refusal_main_v4",
		CompilerVersion:    "task-terminal-row-refusal-main-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		BSSBytes:           runtimeabi.TaskTerminalProducerRecordBytesV4,
		BSSAlign:           64,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: e.relocs,
	}
}

func taskTerminalRedirectFirstPrepareV4(
	t *testing.T,
	producer *tobj.Object,
	target string,
) *tobj.Object {
	t.Helper()
	wire, err := tobj.MarshalObject(producer)
	if err != nil {
		t.Fatal(err)
	}
	result, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	changed := 0
	for index := range result.Relocs {
		if result.Relocs[index].Kind != tobj.RelocCallRel32 ||
			result.Relocs[index].Name != runtimeabi.TaskOwnerChildPrepareV3Symbol {
			continue
		}
		result.Relocs[index].Name = target
		changed++
		break
	}
	if changed != 1 {
		t.Fatalf("terminal prepare redirect sites=%d, want one", changed)
	}
	return result
}

func taskTerminalNativePrepareTransitionFaultV4(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.emit(0x53) // push rbx and align the nested call
	e.externalCall(runtimeabi.TaskOwnerChildPrepareV3Symbol)
	e.test(townAX)
	e.branch("terminal_transition_fault_return", 0x0f, 0x85)
	e.namedData(townBX, runtimeabi.TaskOwnerChildLedgerV3Symbol)
	row := int32(runtimeabi.MemoryActorChildHeaderBytesV1)
	e.load(townAX, townBX, row+runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.opImm(townAX, 0, 4_096)
	e.store(townBX, row+runtimeabi.MemoryActorChildRowBaseOffsetV1, townAX)
	e.xor(townAX, townAX)
	e.label("terminal_transition_fault_return")
	e.emit(0x5b, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__test_task_terminal_prepare_transition_fault_v4",
		CompilerVersion:    "task-terminal-prepare-transition-fault-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		Symbols: []tobj.Symbol{{
			Name:    taskTerminalPrepareTransitionFaultV4,
			Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: e.relocs,
	}
}

func taskTerminalNativePrepareBusyOnceV4(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.emit(0x53) // push rbx and align the nested call
	e.namedData(townBX, taskTerminalPrepareBusyStateV4)
	e.load(townAX, townBX, 0)
	e.test(townAX)
	e.branch("terminal_prepare_busy_delegate", 0x0f, 0x85)
	e.imm64(townAX, 1)
	e.store(townBX, 0, townAX)
	e.imm64(
		townAX,
		uint64(0x55)<<32|uint64(runtimeabi.MemoryRuntimeV2StatusBusy),
	)
	e.branch("terminal_prepare_busy_return", 0xe9)
	e.label("terminal_prepare_busy_delegate")
	e.externalCall(runtimeabi.TaskOwnerChildPrepareV3Symbol)
	e.label("terminal_prepare_busy_return")
	e.emit(0x5b, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__test_task_terminal_prepare_busy_once_v4",
		CompilerVersion:    "task-terminal-prepare-busy-once-v4",
		RequirementProfile: &profile,
		Code:               e.code,
		Data:               make([]byte, 8),
		Symbols: []tobj.Symbol{
			{Name: taskTerminalPrepareBusyOnceV4, Section: tobj.SymbolSectionCodeV1},
			{Name: taskTerminalPrepareBusyStateV4, Section: tobj.SymbolSectionDataV1},
		},
		Relocs: e.relocs,
	}
}

func taskTerminalPatchPrivateSitesV4(
	t *testing.T,
	image *elf.Image,
	main *tobj.Object,
	ownerObjects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
	linkedObjects []*tobj.Object,
	sites []runtimeabi.TaskOwnerPrivateBindingSiteV3,
) {
	t.Helper()
	all := append([]*tobj.Object(nil), linkedObjects...)
	sort.Slice(all, func(left, right int) bool {
		return all[left].Module < all[right].Module
	})
	if all[0] != main {
		t.Fatal("native terminal main no longer has the first module placement")
	}
	mainBase := bytes.Index(image.Code, main.Code[:10])
	if mainBase < 0 || bytes.Index(image.Code[mainBase+1:], main.Code[:10]) >= 0 {
		t.Fatal("native terminal main placement is not unique")
	}
	codeBases := make(map[*tobj.Object]int, len(all))
	nextCode := mainBase
	for _, object := range all {
		nextCode = taskOwnerAlignNativeV3(nextCode, 16)
		codeBases[object] = nextCode
		nextCode += len(object.Code)
	}
	if nextCode != len(image.Code) {
		t.Fatalf("native terminal Code ended at %d, image has %d", nextCode, len(image.Code))
	}
	bssBases := make(map[*tobj.Object]int)
	nextBSS := 0
	for _, object := range all {
		if object.BSSBytes == 0 {
			continue
		}
		alignment, err := tobj.SectionAlignment(object.BSSAlign)
		if err != nil {
			t.Fatal(err)
		}
		nextBSS = taskOwnerAlignNativeV3(nextBSS, alignment)
		bssBases[object] = nextBSS
		nextBSS += int(object.BSSBytes)
	}
	if nextBSS != image.BSSSize {
		t.Fatalf("native terminal BSS ended at %d, image has %d", nextBSS, image.BSSSize)
	}
	layout := elf.LinuxX64LayoutV8(
		len(image.Code),
		len(image.RData),
		len(image.Data),
		false,
		elf.NOBITSRequest{Size: image.BSSSize, Align: image.BSSAlign},
	)
	rdataFromCode := layout.RDataOffset - layout.CodeOffset
	bssFromCode := layout.BSSOffset - layout.CodeOffset
	for _, site := range sites {
		source := ownerObjects[site.SourceRole-1]
		target := ownerObjects[site.TargetRole-1]
		sourceAt := codeBases[source] + int(site.SourceOffset)
		var targetAt int
		switch site.Kind {
		case runtimeabi.TaskOwnerPrivateLocatorV3,
			runtimeabi.TaskOwnerPrivateProviderBSSV3:
			targetAt = bssFromCode + bssBases[target] + int(site.TargetOffset)
		case runtimeabi.TaskOwnerPrivateReturnGateV3:
			targetAt = codeBases[target] + int(site.TargetOffset)
		case runtimeabi.TaskOwnerPrivateSourceRegistryV4:
			targetRDataAt := bytes.Index(image.RData, target.RData)
			if targetRDataAt < 0 ||
				bytes.Index(image.RData[targetRDataAt+1:], target.RData) >= 0 {
				t.Fatal("native terminal source RData placement is not unique")
			}
			targetAt = rdataFromCode + targetRDataAt + int(site.TargetOffset)
		default:
			t.Fatalf("private terminal site kind %d is invalid", site.Kind)
		}
		if sourceAt < 3 || sourceAt+4 > len(image.Code) ||
			!bytes.Equal(image.Code[sourceAt:sourceAt+4], []byte{0, 0, 0, 0}) {
			t.Fatalf("private terminal source field %#x is not virgin", sourceAt)
		}
		delta := int64(targetAt) - int64(sourceAt+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			t.Fatalf("private terminal site exceeds rel32: %d", delta)
		}
		binary.LittleEndian.PutUint32(
			image.Code[sourceAt:sourceAt+4],
			uint32(int32(delta)),
		)
	}
}
