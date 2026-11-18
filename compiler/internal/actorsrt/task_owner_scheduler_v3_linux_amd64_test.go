package actorsrt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"syscall"
	"testing"
	"time"

	buildactors "tetra_language/compiler/internal/buildruntime/actors"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const taskOwnerNativeLifecycleOutputBytesV3 = runtimeabi.TaskOwnerCensusRecordBytesV3 +
	runtimeabi.TaskOwnerConstructionRecordBytesV3 +
	runtimeabi.MemoryActorChildCountV1*runtimeabi.TaskOwnerChildIdentityBytesV3

func TestTaskOwnerSchedulerV3NativeConstructIsolated(t *testing.T) {
	constructor, objects := taskOwnerNativeConstructorV3(t)
	main := taskOwnerNativeConstructMainV3(t)
	linkedObjects := []*tobj.Object{main}
	linkedObjects = append(linkedObjects, objects[:]...)
	image, err := linker.LinkLinuxX64(linkedObjects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskOwnerPatchPrivateSitesV3(t, image, main, objects, constructor.PrivateBindingSitesV3())
	path := filepath.Join(t.TempDir(), "task-owner-construct-v3")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).CombinedOutput()
	if err != nil {
		t.Fatalf(
			"isolated native Task owner construction: %v, output %q",
			err,
			output,
		)
	}
}

func TestTaskOwnerSchedulerV3NativeHandoffAndShutdownIsolated(t *testing.T) {
	constructor, objects := taskOwnerNativeConstructorV3(t)
	main := taskOwnerNativeLifecycleMainV3(t, false)
	linkedObjects := []*tobj.Object{main}
	linkedObjects = append(linkedObjects, objects[:]...)
	image, err := linker.LinkLinuxX64(linkedObjects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskOwnerPatchPrivateSitesV3(t, image, main, objects, constructor.PrivateBindingSitesV3())
	path := filepath.Join(t.TempDir(), "task-owner-lifecycle-v4")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			t.Fatalf("isolated native Task owner lifecycle: %v, stderr %q",
				err, failure.Stderr)
		}
		t.Fatal(err)
	}
	if len(output) != taskOwnerNativeLifecycleOutputBytesV3 {
		t.Fatalf("isolated native Task owner output has %d bytes", len(output))
	}
	var census [runtimeabi.TaskOwnerCensusRecordBytesV3]byte
	copy(census[:], output)
	if err := runtimeabi.ValidateTaskOwnerCensusRecordV3(census); err != nil {
		t.Fatal(err)
	}
	var record [runtimeabi.TaskOwnerConstructionRecordBytesV3]byte
	copy(record[:], output[len(census):])
	if err := runtimeabi.ValidateTaskOwnerConstructionRecordV3(record); err != nil {
		t.Fatal(err)
	}
	var children [runtimeabi.MemoryActorChildCountV1][runtimeabi.TaskOwnerChildIdentityBytesV3]byte
	childBase := runtimeabi.TaskOwnerCensusRecordBytesV3 +
		runtimeabi.TaskOwnerConstructionRecordBytesV3
	for index := range children {
		start := childBase + index*runtimeabi.TaskOwnerChildIdentityBytesV3
		copy(children[index][:], output[start:start+runtimeabi.TaskOwnerChildIdentityBytesV3])
	}
	if err := runtimeabi.ValidateTaskOwnerTerminalJoinV3(census, record, children); err != nil {
		t.Fatal(err)
	}
	if phase := binary.LittleEndian.Uint64(
		census[runtimeabi.TaskOwnerCensusPhaseOffsetV3:],
	); phase != uint64(runtimeabi.TaskOwnerPhaseDomainClosedV3) {
		t.Fatalf("isolated native census phase is %d", phase)
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"births", runtimeabi.TaskOwnerCensusAllocationBirthsOffsetV3, 3},
		{"releases", runtimeabi.TaskOwnerCensusAllocationReleasesOffsetV3, 3},
		{"live allocations", runtimeabi.TaskOwnerCensusLiveAllocationsOffsetV3, 0},
		{"live workers", runtimeabi.TaskOwnerCensusLiveWorkersOffsetV3, 0},
		{"live domains", runtimeabi.TaskOwnerCensusLiveDomainsOffsetV3, 0},
		{"active tickets", runtimeabi.TaskOwnerCensusActiveTicketsOffsetV3, 0},
		{"executed operations", runtimeabi.TaskOwnerCensusExecutedMaskOffsetV3, 0x2f},
		{"child terminal mask", runtimeabi.TaskOwnerCensusChildTerminalMaskOffsetV3,
			runtimeabi.MemoryActorChildRequiredMaskV1},
	} {
		if got := binary.LittleEndian.Uint64(census[field.offset:]); got != field.want {
			t.Fatalf("isolated native census %s = %d, want %d", field.name, got, field.want)
		}
	}
	if phase := binary.LittleEndian.Uint64(
		record[runtimeabi.TaskOwnerRecordPhaseOffsetV3:],
	); phase != uint64(runtimeabi.TaskOwnerPhaseFrozenV3) {
		t.Fatalf("isolated native construction phase is %d", phase)
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"births", runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3, 3},
		{"releases", runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3, 3},
		{"queries", runtimeabi.TaskOwnerRecordQueryCountOffsetV3, 1},
		{"entries", runtimeabi.TaskOwnerRecordEntryCountOffsetV3, 1},
		{"handoffs", runtimeabi.TaskOwnerRecordHandoffCountOffsetV3, 1},
		{"cancellations", runtimeabi.TaskOwnerRecordCancelCountOffsetV3, 0},
	} {
		if got := binary.LittleEndian.Uint64(record[field.offset:]); got != field.want {
			t.Fatalf("isolated native construction %s = %d, want %d", field.name, got, field.want)
		}
	}
}

func TestTaskOwnerSchedulerV3NativeCancellationAndShutdownIsolated(t *testing.T) {
	constructor, objects := taskOwnerNativeConstructorV3(t)
	main := taskOwnerNativeLifecycleMainV3(t, true)
	linkedObjects := []*tobj.Object{main}
	linkedObjects = append(linkedObjects, objects[:]...)
	image, err := linker.LinkLinuxX64(linkedObjects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskOwnerPatchPrivateSitesV3(t, image, main, objects, constructor.PrivateBindingSitesV3())
	path := filepath.Join(t.TempDir(), "task-owner-cancellation-v3")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		if failure, ok := err.(*exec.ExitError); ok {
			t.Fatalf("isolated native Task owner cancellation: %v, stderr %q",
				err, failure.Stderr)
		}
		t.Fatal(err)
	}
	if len(output) != taskOwnerNativeLifecycleOutputBytesV3 {
		t.Fatalf("isolated native Task owner cancellation output has %d bytes", len(output))
	}
	var census [runtimeabi.TaskOwnerCensusRecordBytesV3]byte
	copy(census[:], output)
	if err := runtimeabi.ValidateTaskOwnerCensusRecordV3(census); err != nil {
		t.Fatal(err)
	}
	var record [runtimeabi.TaskOwnerConstructionRecordBytesV3]byte
	copy(record[:], output[len(census):])
	if err := runtimeabi.ValidateTaskOwnerConstructionRecordV3(record); err != nil {
		t.Fatal(err)
	}
	var children [runtimeabi.MemoryActorChildCountV1][runtimeabi.TaskOwnerChildIdentityBytesV3]byte
	childBase := runtimeabi.TaskOwnerCensusRecordBytesV3 +
		runtimeabi.TaskOwnerConstructionRecordBytesV3
	for index := range children {
		start := childBase + index*runtimeabi.TaskOwnerChildIdentityBytesV3
		copy(children[index][:], output[start:start+runtimeabi.TaskOwnerChildIdentityBytesV3])
	}
	if err := runtimeabi.ValidateTaskOwnerTerminalJoinV3(census, record, children); err != nil {
		t.Fatal(err)
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"births", runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3, 2},
		{"releases", runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3, 2},
		{"queries", runtimeabi.TaskOwnerRecordQueryCountOffsetV3, 0},
		{"entries", runtimeabi.TaskOwnerRecordEntryCountOffsetV3, 0},
		{"handoffs", runtimeabi.TaskOwnerRecordHandoffCountOffsetV3, 0},
		{"cancellations", runtimeabi.TaskOwnerRecordCancelCountOffsetV3, 1},
	} {
		if got := binary.LittleEndian.Uint64(record[field.offset:]); got != field.want {
			t.Fatalf("isolated native cancellation %s = %d, want %d", field.name, got, field.want)
		}
	}
}

type taskOwnerEntryProbeV3 uint8

const (
	taskOwnerProbeWrongWorkerV3 taskOwnerEntryProbeV3 = iota + 1
	taskOwnerProbeWrongRowV3
	taskOwnerProbeWrongTicketV3
	taskOwnerProbeWrongGenerationV3
	taskOwnerProbeWrongPairV3
	taskOwnerProbeWrongMappingV3
	taskOwnerProbeDuplicateEntryV3
)

func TestTaskOwnerSchedulerV3NativeEntryRefusalsBeforeSourceAllocation(t *testing.T) {
	constructor, objects := taskOwnerNativeConstructorV3(t)
	for _, test := range []struct {
		name  string
		probe taskOwnerEntryProbeV3
	}{
		{"wrong-worker", taskOwnerProbeWrongWorkerV3},
		{"wrong-row", taskOwnerProbeWrongRowV3},
		{"wrong-ticket", taskOwnerProbeWrongTicketV3},
		{"wrong-generation", taskOwnerProbeWrongGenerationV3},
		{"wrong-pair", taskOwnerProbeWrongPairV3},
		{"wrong-mapping", taskOwnerProbeWrongMappingV3},
		{"duplicate-entry", taskOwnerProbeDuplicateEntryV3},
	} {
		t.Run(test.name, func(t *testing.T) {
			main := taskOwnerNativeEntryProbeMainV3(t, test.probe)
			linkedObjects := []*tobj.Object{main}
			linkedObjects = append(linkedObjects, objects[:]...)
			image, err := linker.LinkLinuxX64(linkedObjects, "main")
			if err != nil {
				t.Fatal(err)
			}
			taskOwnerPatchPrivateSitesV3(
				t,
				image,
				main,
				objects,
				constructor.PrivateBindingSitesV3(),
			)
			stateAddress := taskOwnerNativeStateAddressV3(t, image, objects)
			path := filepath.Join(t.TempDir(), "task-owner-entry-probe-v3")
			if err := elf.WriteELF64LinuxX64(path, image); err != nil {
				t.Fatal(err)
			}
			state := taskOwnerTraceFatalEntryStateV3(t, path, stateAddress)
			births := binary.LittleEndian.Uint64(
				state[runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3:],
			)
			queries := binary.LittleEndian.Uint64(
				state[runtimeabi.TaskOwnerRecordQueryCountOffsetV3:],
			)
			entries := binary.LittleEndian.Uint64(
				state[runtimeabi.TaskOwnerRecordEntryCountOffsetV3:],
			)
			if test.probe == taskOwnerProbeDuplicateEntryV3 {
				if births != 3 || queries != 1 || entries != 1 ||
					binary.LittleEndian.Uint64(state[townStateSourcePointerV3:]) == 0 ||
					binary.LittleEndian.Uint64(state[townStateSourceTokenV3:]) == 0 ||
					binary.LittleEndian.Uint64(state[townStateSourceBytesV3:]) == 0 {
					t.Fatal("duplicate entry changed the completed source allocation")
				}
				return
			}
			if births != 2 || queries != 0 || entries != 0 ||
				binary.LittleEndian.Uint64(state[townStateSourcePointerV3:]) != 0 ||
				binary.LittleEndian.Uint64(state[townStateSourceTokenV3:]) != 0 ||
				binary.LittleEndian.Uint64(state[townStateSourceBytesV3:]) != 0 ||
				binary.LittleEndian.Uint64(state[townStateFlagsV3:])&townFlagSourceAllocationV3 != 0 {
				t.Fatal("refused entry reached source allocation")
			}
		})
	}
}

const (
	taskOwnerRollbackFaultSymbolV3       = "__test_task_owner_publish_failure_v3"
	taskOwnerRollbackStatusFaultSymbolV3 = "__test_task_owner_status_failure_v3"
)

func TestTaskOwnerSchedulerV3NativeConstructionFailureRollsBack(t *testing.T) {
	constructor, objects := taskOwnerNativeConstructorV3(t)
	schedulerRole := runtimeabi.TaskOwnerObjectSchedulerV3 - 1
	wire, err := tobj.MarshalObject(objects[schedulerRole])
	if err != nil {
		t.Fatal(err)
	}
	faultScheduler, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	changed := 0
	for index := range faultScheduler.Relocs {
		if faultScheduler.Relocs[index].Name == runtimeabi.TaskOwnerActivationPublishV3Symbol {
			faultScheduler.Relocs[index].Name = taskOwnerRollbackFaultSymbolV3
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("Task owner publish fault sites = %d, want one", changed)
	}
	objects[schedulerRole] = faultScheduler
	main := taskOwnerNativeRollbackMainV3(t)
	linkedObjects := []*tobj.Object{main}
	linkedObjects = append(linkedObjects, objects[:]...)
	image, err := linker.LinkLinuxX64(linkedObjects, "main")
	if err != nil {
		t.Fatal(err)
	}
	// The test changes only one call target to return the normal publish
	// refusal. The production private sites and every cleanup target are intact.
	taskOwnerPatchPrivateSitesV3(t, image, main, objects, constructor.PrivateBindingSitesV3())
	path := filepath.Join(t.TempDir(), "task-owner-construction-rollback-v3")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatal(err)
	}
	const rollbackOutputBytes = runtimeabi.TaskOwnerNativeStateBytesV3 +
		runtimeabi.MemoryActorChildLedgerBytesV1 + runtimeabi.TaskOwnerRowBytesV3
	if len(output) != rollbackOutputBytes {
		t.Fatalf("Task owner rollback output has %d bytes", len(output))
	}
	state := output[:runtimeabi.TaskOwnerNativeStateBytesV3]
	ledgerStart := runtimeabi.TaskOwnerNativeStateBytesV3
	ledgerEnd := ledgerStart + runtimeabi.MemoryActorChildLedgerBytesV1
	ledger := output[ledgerStart:ledgerEnd]
	row := output[ledgerEnd:]
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"phase", runtimeabi.TaskOwnerRecordPhaseOffsetV3,
			uint64(runtimeabi.TaskOwnerPhaseRolledBackV3)},
		{"births", runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3, 2},
		{"releases", runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3, 2},
		{"rollback count", runtimeabi.TaskOwnerRecordRollbackCountOffsetV3, 1},
		{"stack", townStateSchedulerStackV3, 0},
		{"TLS", townStateTLSV3, 0},
		{"locator", townStateLocatorV3, 0},
		{"flags", townStateFlagsV3, townFlagRuntimeMappedV3 | townFlagCompositeMappedV3},
	} {
		if got := binary.LittleEndian.Uint64(state[field.offset:]); got != field.want {
			t.Fatalf("Task owner rollback %s = %#x, want %#x", field.name, got, field.want)
		}
	}
	allocationStart := runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3
	allocationEnd := runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3
	for offset := allocationStart; offset < allocationEnd; offset += 8 {
		if binary.LittleEndian.Uint64(state[offset:]) != 0 {
			t.Fatalf("Task owner rollback allocation field %d is live", offset)
		}
	}
	if binary.LittleEndian.Uint64(ledger[runtimeabi.MemoryActorChildHeaderStateOffsetV1:]) !=
		uint64(runtimeabi.MemoryActorChildLedgerCommittedV1) ||
		binary.LittleEndian.Uint64(
			ledger[runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1:],
		) != 0 ||
		binary.LittleEndian.Uint64(
			ledger[runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1:],
		) != 0 {
		t.Fatal("Task owner rollback child ledger retained a charge")
	}
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		start := runtimeabi.MemoryActorChildHeaderBytesV1 +
			index*runtimeabi.MemoryActorChildRowBytesV1
		parsed, err := runtimeabi.ParseTaskOwnerChildIdentityRecordV3(
			runtimeabi.MemoryActorChildKindV1(index+1),
			ledger[start:start+runtimeabi.MemoryActorChildRowBytesV1],
		)
		if err != nil || parsed.IdentityV3().State !=
			runtimeabi.MemoryActorChildRowChargeReleasedV1 {
			t.Fatalf("Task owner rollback child %d differs: %v", index+1, err)
		}
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"generation", 0, runtimeabi.TaskOwnerTaskGenerationV3},
		{"lifecycle", 8, uint64(4)<<16 | uint64(ActorLifecycleClosedV1)},
		{"result", 360, uint64(1)<<8 | uint64(TaskResultConsumedV1)},
		{"domain", 464, 0},
		{"authority", 472, 0},
		{"owned control", 640,
			uint64(1)<<8 | uint64(ActorTaskOwnedDomainCloseClaimedV1)},
	} {
		if got := binary.LittleEndian.Uint64(row[field.offset:]); got != field.want {
			t.Fatalf("Task owner rollback row %s = %#x, want %#x", field.name, got, field.want)
		}
	}
	for offset := 688; offset < 768; offset += 8 {
		if binary.LittleEndian.Uint64(row[offset:]) != 0 {
			t.Fatalf("Task owner rollback row allocation field %d is live", offset)
		}
	}
}

func TestTaskOwnerSchedulerV3NativePartialChildrenReverseAbort(t *testing.T) {
	constructor, objects := taskOwnerNativeConstructorV3(t)
	schedulerRole := runtimeabi.TaskOwnerObjectSchedulerV3 - 1
	wire, err := tobj.MarshalObject(objects[schedulerRole])
	if err != nil {
		t.Fatal(err)
	}
	faultScheduler, err := tobj.ParseObject(wire)
	if err != nil {
		t.Fatal(err)
	}
	seen, changed := 0, 0
	for index := range faultScheduler.Relocs {
		if faultScheduler.Relocs[index].Name !=
			runtimeabi.MemoryActorChildMarkInitializedV1Symbol {
			continue
		}
		seen++
		if seen == 3 {
			faultScheduler.Relocs[index].Name = taskOwnerRollbackStatusFaultSymbolV3
			changed++
		}
	}
	if seen != runtimeabi.MemoryActorChildCountV1 || changed != 1 {
		t.Fatalf("Task owner child mark fault sites=%d changed=%d", seen, changed)
	}
	objects[schedulerRole] = faultScheduler
	main := taskOwnerNativeRollbackMainV3(t)
	linkedObjects := []*tobj.Object{main}
	linkedObjects = append(linkedObjects, objects[:]...)
	image, err := linker.LinkLinuxX64(linkedObjects, "main")
	if err != nil {
		t.Fatal(err)
	}
	taskOwnerPatchPrivateSitesV3(t, image, main, objects, constructor.PrivateBindingSitesV3())
	path := filepath.Join(t.TempDir(), "task-owner-child-reverse-abort-v3")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatal(err)
	}
	const rollbackOutputBytes = runtimeabi.TaskOwnerNativeStateBytesV3 +
		runtimeabi.MemoryActorChildLedgerBytesV1 + runtimeabi.TaskOwnerRowBytesV3
	if len(output) != rollbackOutputBytes {
		t.Fatalf("Task owner partial rollback output has %d bytes", len(output))
	}
	state := output[:runtimeabi.TaskOwnerNativeStateBytesV3]
	ledgerStart := runtimeabi.TaskOwnerNativeStateBytesV3
	ledger := output[ledgerStart : ledgerStart+runtimeabi.MemoryActorChildLedgerBytesV1]
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"phase", runtimeabi.TaskOwnerRecordPhaseOffsetV3,
			uint64(runtimeabi.TaskOwnerPhaseRolledBackV3)},
		{"births", runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3, 0},
		{"releases", runtimeabi.TaskOwnerRecordAllocationReleasesOffsetV3, 0},
		{"rollback count", runtimeabi.TaskOwnerRecordRollbackCountOffsetV3, 1},
		{"TLS", townStateTLSV3, 0},
		{"flags", townStateFlagsV3, townFlagRuntimeMappedV3 | townFlagCompositeMappedV3},
	} {
		if got := binary.LittleEndian.Uint64(state[field.offset:]); got != field.want {
			t.Fatalf("Task owner partial rollback %s = %#x, want %#x", field.name, got, field.want)
		}
	}
	for _, field := range []struct {
		name   string
		offset int
		want   uint64
	}{
		{"state", runtimeabi.MemoryActorChildHeaderStateOffsetV1,
			uint64(runtimeabi.MemoryActorChildLedgerAbortedV1)},
		{"created", runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1, 0x7},
		{"initialized", runtimeabi.MemoryActorChildHeaderInitializedMaskV1, 0x3},
		{"aborted", runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1, 0x7},
		{"charged bytes", runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, 0},
		{"charged blocks", runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 0},
	} {
		if got := binary.LittleEndian.Uint64(ledger[field.offset:]); got != field.want {
			t.Fatalf("Task owner partial child ledger %s = %#x, want %#x",
				field.name, got, field.want)
		}
	}
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		rowAt := runtimeabi.MemoryActorChildHeaderBytesV1 +
			index*runtimeabi.MemoryActorChildRowBytesV1
		want := uint64(runtimeabi.MemoryActorChildRowEmptyV1)
		if index < 3 {
			want = uint64(runtimeabi.MemoryActorChildRowAbortedV1)
		}
		if got := binary.LittleEndian.Uint64(
			ledger[rowAt+runtimeabi.MemoryActorChildRowStateOffsetV1:],
		); got != want {
			t.Fatalf("Task owner partial child %d state = %d, want %d", index+1, got, want)
		}
	}
}

func taskOwnerNativeConstructorV3(t *testing.T) (
	*buildactors.TaskOwnerConstructorV3,
	[runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
) {
	t.Helper()
	identity, bindings := taskOwnerCatalogsTestV3(t)
	inputs, err := buildactors.BuildTaskOwnerConstructorInputsV3(
		taskOwnerCheckedTestV3(t),
		"worker",
		identity,
		bindings,
	)
	if err != nil {
		t.Fatal(err)
	}
	scheduler, err := BuildTaskOwnerSchedulerV3(inputs)
	if err != nil {
		t.Fatal(err)
	}
	constructor, err := buildactors.BuildTaskOwnerConstructorV3(inputs, scheduler)
	if err != nil {
		t.Fatal(err)
	}
	var objects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object
	for index := range objects {
		objects[index], err = constructor.ObjectV3(runtimeabi.TaskOwnerObjectRoleV3(index + 1))
		if err != nil {
			t.Fatal(err)
		}
	}
	return constructor, objects
}

func taskOwnerNativeConstructMainV3(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	code := []byte{
		0x49, 0xbb, 0x54, 0x4f, 0x57, 0x4e, 0x33, 0x4d, 0x41, 0x49,
		0xe8, 0, 0, 0, 0,
		0xc3,
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_owner_native_main_v3",
		CompilerVersion:    "task-owner-native-main-v3",
		RequirementProfile: &profile,
		Code:               code,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 11, Name: runtimeabi.TaskOwnerConstructV3Symbol,
		}},
	}
}

func taskOwnerNativeLifecycleMainV3(t *testing.T, cancel bool) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x49414d334e574f54)
	// Preserve five callee-saved registers and establish the SysV call alignment.
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	failures := make([]string, 0, 16)
	callOK := func(symbol string) {
		e.externalCall(symbol)
		e.test(townAX)
		label := fmt.Sprintf("native_main_failure_%d", len(failures)+1)
		failures = append(failures, label)
		e.branch(label, 0x0f, 0x85)
	}
	callOK(runtimeabi.TaskOwnerConstructV3Symbol)
	e.namedData(townBX, runtimeabi.TaskOwnerNativeStateSymbolV3)

	if cancel {
		e.imm64(townDI, 0x43414e43454c0001)
		callOK(runtimeabi.TaskOwnerCancelV3Symbol)
	} else {
		// Enter through the exact seven-argument Kernel CLAIM ABI on the retained
		// scheduler stack. The protected caller performs claim, P68/P61 validation,
		// the source leaf, and the separate Kernel handoff.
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
		protectedFailure := fmt.Sprintf("native_main_failure_%d", len(failures)+1)
		failures = append(failures, protectedFailure)
		e.branch(protectedFailure, 0x0f, 0x85)
	}
	callOK(runtimeabi.TaskOwnerRetainedFinalizeV3Symbol)

	type nativeOperationV3 struct {
		operation runtimeabi.TaskOwnerLeaseOperationV3
		endpoint  string
		output    int32
	}
	emitOperation := func(operation nativeOperationV3) {
		e.imm32(townDI, uint32(operation.operation))
		callOK(runtimeabi.TaskOwnerLeaseClaimV3Symbol)
		e.mov(townR12, townDX)
		e.mov(townR13, townR8)
		e.mov(townR14, townR9)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		if operation.output >= 0 {
			taskOwnerNativeOwnBSSV3(e, townCX, uint32(operation.output))
		}
		callOK(operation.endpoint)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		callOK(runtimeabi.TaskOwnerLeaseReleaseV3Symbol)
	}
	emitOperation(nativeOperationV3{
		runtimeabi.TaskOwnerLeaseScopeDrainV3,
		runtimeabi.TaskOwnerScopeDrainV3Symbol,
		-1,
	})

	const (
		childRowsAtV3 = runtimeabi.TaskOwnerCensusRecordBytesV3 +
			runtimeabi.TaskOwnerConstructionRecordBytesV3
		childIdentityAtV3    = taskOwnerNativeLifecycleOutputBytesV3
		childDigestAtV3      = childIdentityAtV3 + runtimeabi.TaskOwnerChildIdentityBytesV3
		childReceiptAtV3     = childDigestAtV3 + 32
		childReceiptHashV3   = childReceiptAtV3 + runtimeabi.MemoryActorChildReceiptBytesV1
		nativeMainBSSBytesV3 = childReceiptHashV3 + 32
	)
	e.imm32(townDI, uint32(runtimeabi.TaskOwnerLeaseChildrenTerminalV3))
	callOK(runtimeabi.TaskOwnerLeaseClaimV3Symbol)
	e.mov(townR12, townDX)
	e.mov(townR13, townR8)
	e.mov(townR14, townR9)
	for kind := uint32(1); kind <= uint32(runtimeabi.TaskOwnerChildCountV3); kind++ {
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		taskOwnerNativeOwnBSSV3(e, townR8, childIdentityAtV3)
		callOK(runtimeabi.TaskOwnerChildIdentityGetV3Symbol)

		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		callOK(runtimeabi.TaskOwnerChildPrepareV3Symbol)

		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		taskOwnerNativeOwnBSSV3(e, townR8, childDigestAtV3)
		callOK(runtimeabi.TaskOwnerChildDigestGetV3Symbol)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		taskOwnerNativeOwnBSSV3(e, townR8, childIdentityAtV3)
		callOK(runtimeabi.TaskOwnerChildIdentityGetV3Symbol)

		taskOwnerNativeOwnBSSV3(e, townR15, childIdentityAtV3)
		taskOwnerNativeOwnBSSV3(e, townR10, childReceiptAtV3)
		e.zero(townR10, 0, runtimeabi.MemoryActorChildReceiptBytesV1)
		e.storeImm(townR10, 0, uint64(runtimeabi.MemoryActorChildReceiptBytesV1)<<32|1)
		e.load32(townAX, townR15, runtimeabi.MemoryActorChildRowRankOffsetV1)
		e.store32(townR10, 8, townAX)
		e.load32(townAX, townR15, runtimeabi.MemoryActorChildRowEntryKindOffsetV1)
		e.store32(townR10, 12, townAX)
		for _, field := range []struct{ receipt, identity int32 }{
			{16, runtimeabi.MemoryActorChildRowLifecycleGenerationV1},
			{24, runtimeabi.MemoryActorChildRowMappingGenerationV1},
			{32, runtimeabi.MemoryActorChildRowBaseOffsetV1},
			{40, runtimeabi.MemoryActorChildRowExtentOffsetV1},
		} {
			e.load(townAX, townR15, field.identity)
			e.store(townR10, field.receipt, townAX)
		}
		e.copy(
			townR10,
			48,
			townR15,
			runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			32,
		)
		taskOwnerNativeOwnBSSV3(e, townR11, childDigestAtV3)
		e.copy(townR10, 80, townR11, 0, 32)
		e.storeImm32(townR10, 124, 2)

		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		callOK(runtimeabi.TaskOwnerChildUnmapOnceV3Symbol)

		taskOwnerNativeOwnBSSV3(e, townDI, childReceiptAtV3)
		e.imm32(townSI, runtimeabi.MemoryActorChildReceiptBytesV1)
		taskOwnerNativeOwnBSSV3(e, townDX, childReceiptHashV3)
		e.call("native_main_sha")
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		taskOwnerNativeOwnBSSV3(e, townR8, childReceiptAtV3)
		taskOwnerNativeOwnBSSV3(e, townR9, childReceiptHashV3)
		callOK(runtimeabi.TaskOwnerChildReleaseV3Symbol)
		e.mov(townDI, townR12)
		e.mov(townSI, townR13)
		e.mov(townDX, townR14)
		e.imm32(townCX, kind)
		taskOwnerNativeOwnBSSV3(
			e,
			townR8,
			childRowsAtV3+(kind-1)*runtimeabi.TaskOwnerChildIdentityBytesV3,
		)
		callOK(runtimeabi.TaskOwnerChildIdentityGetV3Symbol)
	}
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callOK(runtimeabi.TaskOwnerChildrenFreezeV3Symbol)
	e.mov(townDI, townR12)
	e.mov(townSI, townR13)
	e.mov(townDX, townR14)
	callOK(runtimeabi.TaskOwnerLeaseReleaseV3Symbol)

	operations := []nativeOperationV3{
		{runtimeabi.TaskOwnerLeaseWorkerJoinV3, runtimeabi.TaskOwnerWorkerJoinV3Symbol, -1},
		{runtimeabi.TaskOwnerLeaseDomainCloseV3, runtimeabi.TaskOwnerDomainCloseV3Symbol, -1},
		{runtimeabi.TaskOwnerLeaseCensusReadV3, runtimeabi.TaskOwnerCensusGetV3Symbol, 0},
		{runtimeabi.TaskOwnerLeaseConstructionReadV3,
			runtimeabi.TaskOwnerConstructionGetV3Symbol,
			runtimeabi.TaskOwnerCensusRecordBytesV3},
	}
	for _, operation := range operations {
		emitOperation(operation)
	}

	e.imm32(townAX, 1)
	e.imm32(townDI, 1)
	taskOwnerNativeOwnBSSV3(e, townSI, 0)
	e.imm32(townDX, taskOwnerNativeLifecycleOutputBytesV3)
	e.emit(0x0f, 0x05)
	e.cmpImm(townAX, taskOwnerNativeLifecycleOutputBytesV3)
	writeFailure := fmt.Sprintf("native_main_failure_%d", len(failures)+1)
	failures = append(failures, writeFailure)
	e.branch(writeFailure, 0x0f, 0x85)
	e.xor(townAX, townAX)
	e.branch("native_main_return", 0xe9)
	for index, label := range failures {
		e.label(label)
		e.imm32(townAX, uint32(20+index))
		e.branch("native_main_return", 0xe9)
	}
	e.label("native_main_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("native_main_sha")
	shaCode, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		t.Fatal(err)
	}
	e.code = append(e.code, shaCode...)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_owner_native_main_v3",
		CompilerVersion:    "task-owner-native-lifecycle-main-v3",
		RequirementProfile: &profile,
		Code:               e.code,
		BSSBytes:           nativeMainBSSBytesV3,
		BSSAlign:           64,
		Symbols:            []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
		Relocs:             e.relocs,
	}
}

func taskOwnerNativeEntryProbeMainV3(
	t *testing.T,
	probe taskOwnerEntryProbeV3,
) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x504f5242334e574f)
	// Preserve five callee-saved registers and establish the SysV call alignment.
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	e.externalCall(runtimeabi.TaskOwnerConstructV3Symbol)
	e.test(townAX)
	e.branch("entry_probe_construct_failure", 0x0f, 0x85)
	e.namedData(townBX, runtimeabi.TaskOwnerNativeStateSymbolV3)

	loadEntry := func() {
		e.load(townDI, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
		e.load(townR11, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
		e.load(townSI, townR11, 176)
		e.load(townDX, townBX, runtimeabi.TaskOwnerRecordMappingBaseOffsetV3)
		e.load(townCX, townBX, runtimeabi.TaskOwnerRecordTicketArenaOffsetV3)
		e.imm32(townR8, 2)
		e.imm32(townR9, 2)
	}
	callEntry := func() {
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
	}

	loadEntry()
	switch probe {
	case taskOwnerProbeWrongWorkerV3:
		e.xor(townDI, townDI)
	case taskOwnerProbeWrongRowV3:
		e.storeImm32(townR11, 204, 2)
	case taskOwnerProbeWrongTicketV3:
		e.load(townR10, townBX, runtimeabi.TaskOwnerRecordTicketOffsetV3)
		e.storeImm(townR10, 0, 0)
	case taskOwnerProbeWrongGenerationV3:
		e.storeImm(townR11, 0, runtimeabi.TaskOwnerTaskGenerationV3+1)
	case taskOwnerProbeWrongPairV3:
		e.load(townAX, townR11, 464)
		e.opImm(townAX, 0, 1)
		e.store(townR11, 464, townAX)
	case taskOwnerProbeWrongMappingV3:
		e.xor(townDX, townDX)
	case taskOwnerProbeDuplicateEntryV3:
	default:
		t.Fatalf("unknown Task owner entry probe %d", probe)
	}
	callEntry()
	if probe == taskOwnerProbeDuplicateEntryV3 {
		e.test(townAX)
		e.branch("entry_probe_first_call_failure", 0x0f, 0x85)
		loadEntry()
		callEntry()
	}
	// Each probe must terminate through the exact P68 fatal role. Returning from
	// the protected entry is a distinct test failure.
	e.imm32(townAX, 93)
	e.branch("entry_probe_return", 0xe9)
	e.label("entry_probe_construct_failure")
	e.imm32(townAX, 91)
	e.branch("entry_probe_return", 0xe9)
	e.label("entry_probe_first_call_failure")
	e.imm32(townAX, 92)
	e.label("entry_probe_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_owner_native_entry_probe_v3",
		CompilerVersion:    "task-owner-native-entry-probe-v3",
		RequirementProfile: &profile,
		Code:               e.code,
		Symbols:            []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
		Relocs:             e.relocs,
	}
}

func taskOwnerNativeRollbackMainV3(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	e := newTaskOwnerNativeEmitterV3()
	e.imm64(townR11, 0x4b4252334e574f54)
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	e.externalCall(runtimeabi.TaskOwnerConstructV3Symbol)
	e.cmpImm(townAX, uint32(runtimeabi.TaskOwnerStatusAllocationFailedV3))
	e.branch("rollback_main_failure", 0x0f, 0x85)
	e.namedData(townBX, runtimeabi.TaskOwnerNativeStateSymbolV3)
	write := func(pointer int, bytes uint32, failure string) {
		e.imm32(townAX, 1)
		e.imm32(townDI, 1)
		e.mov(townSI, pointer)
		e.imm32(townDX, bytes)
		e.emit(0x0f, 0x05)
		e.cmpImm(townAX, bytes)
		e.branch(failure, 0x0f, 0x85)
	}
	write(townBX, runtimeabi.TaskOwnerNativeStateBytesV3, "rollback_main_state_write")
	e.namedData(townR12, runtimeabi.TaskOwnerChildLedgerV3Symbol)
	write(townR12, runtimeabi.MemoryActorChildLedgerBytesV1, "rollback_main_ledger_write")
	e.load(townR13, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	write(townR13, runtimeabi.TaskOwnerRowBytesV3, "rollback_main_row_write")
	e.xor(townAX, townAX)
	e.branch("rollback_main_return", 0xe9)
	for index, label := range []string{
		"rollback_main_failure",
		"rollback_main_state_write",
		"rollback_main_ledger_write",
		"rollback_main_row_write",
	} {
		e.label(label)
		e.imm32(townAX, uint32(91+index))
		e.branch("rollback_main_return", 0xe9)
	}
	e.label("rollback_main_return")
	e.emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	faultAt := uint32(len(e.code))
	e.xor(townAX, townAX)
	e.emit(0xc3)
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	statusFaultAt := uint32(len(e.code))
	e.imm32(townAX, 1)
	e.emit(0xc3)
	if err := e.finish(); err != nil {
		t.Fatal(err)
	}
	return &tobj.Object{
		Target:             "linux-x64",
		Module:             "__000_task_owner_native_rollback_v3",
		CompilerVersion:    "task-owner-native-rollback-v3",
		RequirementProfile: &profile,
		Code:               e.code,
		Symbols: []tobj.Symbol{
			{Name: "main", Section: tobj.SymbolSectionCodeV1},
			{Name: taskOwnerRollbackFaultSymbolV3,
				Section: tobj.SymbolSectionCodeV1, Offset: faultAt},
			{Name: taskOwnerRollbackStatusFaultSymbolV3,
				Section: tobj.SymbolSectionCodeV1, Offset: statusFaultAt},
		},
		Relocs: e.relocs,
	}
}

func taskOwnerNativeStateAddressV3(
	t *testing.T,
	image *elf.Image,
	objects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
) uintptr {
	t.Helper()
	scheduler := objects[runtimeabi.TaskOwnerObjectSchedulerV3-1]
	if scheduler == nil || len(scheduler.Data) != runtimeabi.TaskOwnerNativeStateBytesV3 {
		t.Fatal("native Task owner state object is absent")
	}
	stateOffset := -1
	for _, symbol := range scheduler.Symbols {
		if symbol.Name == runtimeabi.TaskOwnerNativeStateSymbolV3 &&
			symbol.Section == tobj.SymbolSectionDataV1 {
			stateOffset = int(symbol.Offset)
		}
	}
	if stateOffset < 0 || stateOffset >= len(scheduler.Data) {
		t.Fatal("native Task owner state symbol is absent")
	}
	dataAt := bytes.Index(image.Data, scheduler.Data)
	if dataAt < 0 || bytes.Index(image.Data[dataAt+1:], scheduler.Data) >= 0 {
		t.Fatal("native Task owner Data placement is not unique")
	}
	layout := elf.LinuxX64LayoutV8(
		len(image.Code),
		len(image.RData),
		len(image.Data),
		false,
		elf.NOBITSRequest{Size: image.BSSSize, Align: image.BSSAlign},
	)
	return uintptr(elf.LinuxX64BaseVaddr + layout.DataOffset + dataAt + stateOffset)
}

func taskOwnerTraceFatalEntryStateV3(
	t *testing.T,
	path string,
	stateAddress uintptr,
) [runtimeabi.TaskOwnerNativeStateBytesV3]byte {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Env: os.Environ(),
		Files: []*os.File{
			os.Stdin,
			os.Stdout,
			os.Stderr,
		},
		Sys: &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer process.Release()
	finished := false
	defer func() {
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
	}()
	timer := time.AfterFunc(15*time.Second, func() { _ = process.Kill() })
	defer timer.Stop()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("native entry probe did not stop after exec: %v", status)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	entry, captured := true, false
	var state [runtimeabi.TaskOwnerNativeStateBytesV3]byte
	for {
		if err := syscall.PtraceSyscall(process.Pid, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() {
			finished = true
			if status.ExitStatus() != 70 || !captured {
				t.Fatalf(
					"native entry probe exit=%d captured=%t, want exact fatal 70",
					status.ExitStatus(),
					captured,
				)
			}
			return state
		}
		if status.Signaled() {
			finished = true
			t.Fatalf("native entry probe was signaled: %v", status.Signal())
		}
		if !status.Stopped() ||
			status.StopSignal() != syscall.Signal(int(syscall.SIGTRAP)|0x80) {
			t.Fatalf("unexpected native entry probe stop: %v", status)
		}
		var registers syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
			t.Fatal(err)
		}
		if entry && registers.Orig_rax == syscall.SYS_EXIT_GROUP {
			if registers.Rdi != 70 || captured {
				t.Fatalf("native entry probe fatal status=%d captured=%t", registers.Rdi, captured)
			}
			count, err := syscall.PtracePeekData(process.Pid, stateAddress, state[:])
			if err != nil || count != len(state) {
				t.Fatalf("native entry probe state read=%d: %v", count, err)
			}
			captured = true
		}
		entry = !entry
	}
}

func taskOwnerNativeOwnBSSV3(e *taskOwnerNativeEmitterV3, dst int, addend uint32) {
	e.rex(true, dst, 0)
	e.emit(0x8d, byte(0x05|(dst&7)<<3))
	at := uint32(len(e.code))
	e.u32(0)
	e.relocs = append(e.relocs, tobj.Reloc{Kind: tobj.RelocBSSDisp32, At: at, Addend: addend})
}

func taskOwnerPatchPrivateSitesV3(
	t *testing.T,
	image *elf.Image,
	main *tobj.Object,
	objects [runtimeabi.TaskOwnerObjectRoleCountV3]*tobj.Object,
	sites []runtimeabi.TaskOwnerPrivateBindingSiteV3,
) {
	t.Helper()
	all := make([]*tobj.Object, 0, len(objects)+1)
	all = append(all, main)
	all = append(all, objects[:]...)
	sort.Slice(all, func(left, right int) bool {
		return all[left].Module < all[right].Module
	})
	if all[0] != main {
		t.Fatal("native main no longer has the first module placement")
	}
	mainBase := bytes.Index(image.Code, main.Code[:10])
	if mainBase < 0 || bytes.Index(image.Code[mainBase+1:], main.Code[:10]) >= 0 {
		t.Fatal("native main placement is not unique")
	}
	codeBases := make(map[*tobj.Object]int, len(all))
	nextCode := mainBase
	for _, object := range all {
		nextCode = taskOwnerAlignNativeV3(nextCode, 16)
		codeBases[object] = nextCode
		nextCode += len(object.Code)
	}
	if nextCode != len(image.Code) {
		t.Fatalf("native Code placement ended at %d, image has %d", nextCode, len(image.Code))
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
		t.Fatalf("native BSS placement ended at %d, image has %d", nextBSS, image.BSSSize)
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
		source := objects[site.SourceRole-1]
		target := objects[site.TargetRole-1]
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
				t.Fatal("native source RData placement is not unique")
			}
			targetAt = rdataFromCode + targetRDataAt + int(site.TargetOffset)
		default:
			t.Fatalf("private site kind %d is invalid", site.Kind)
		}
		if sourceAt < 3 || sourceAt+4 > len(image.Code) ||
			!bytes.Equal(image.Code[sourceAt:sourceAt+4], []byte{0, 0, 0, 0}) {
			t.Fatalf("private source field %#x is not virgin", sourceAt)
		}
		delta := int64(targetAt) - int64(sourceAt+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			t.Fatal(fmt.Errorf("private site exceeds rel32: %d", delta))
		}
		binary.LittleEndian.PutUint32(image.Code[sourceAt:sourceAt+4], uint32(int32(delta)))
	}
}

func taskOwnerAlignNativeV3(value, alignment int) int {
	return (value + alignment - 1) & -alignment
}
