//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

const (
	tswnPageV1       = 4096
	tswnCellV1       = 5 * tswnPageV1
	tswnRowCellV1    = 2 * tswnPageV1
	tswnSlotCellV1   = 3 * tswnPageV1
	tswnAuthCellV1   = 4 * tswnPageV1
	tswnSlotOffsetV1 = 64
	tswnAuthOffsetV1 = 64
	tswnArgsOffsetV1 = 384
	tswnSlotPageV1   = uint64(0x15000000)
	tswnAuthPageV1   = uint64(0x14000000)
	tswnSlotAddrV1   = tswnSlotPageV1 + tswnSlotOffsetV1
	tswnAuthAddrV1   = tswnAuthPageV1 + tswnAuthOffsetV1
	tswnArgsAddrV1   = tswnAuthPageV1 + tswnArgsOffsetV1
	tswnBatchV1      = 128

	tswnArmV1    = 0
	tswnParkV1   = 1
	tswnNotifyV1 = 2
	tswnClearV1  = 3
)

// The four entries have separate baselines. Cell bytes are the registry and
// owner pages, selected scope page, ActorSlot page, and authority/args page.
type tswnCaseV1 struct {
	name  string
	entry int
	cell  []byte
	args  [6]uint64
	force *[2]uint64
}

type tswnOutcomeV1 struct {
	result [2]uint64
	cell   []byte
}

type tswnFixtureV1 struct {
	ad     *tsadFixtureV1
	kernel *TaskScopeKernelRuntimeV1
	actor  *ActorSlotV1
	image  []byte
	slot   []byte
	clean  []byte
}

func tswnNewFixtureV1(t *testing.T) *tswnFixtureV1 {
	t.Helper()
	ad := tsadNewFixtureV1(t)
	f := &tswnFixtureV1{
		ad: ad, kernel: &TaskScopeKernelRuntimeV1{scopes: ad.runtime},
		actor: newScopeWaitActorForTestV1(t, 501),
	}
	f.image = unsafe.Slice((*byte)(unsafe.Pointer(ad.runtime.mapping)),
		execkernel.TaskScopeWaitNativeMappingBytesV1)
	f.slot = unsafe.Slice((*byte)(unsafe.Pointer(f.actor)),
		execkernel.TaskScopeWaitNativeSlotBytesV1)
	f.clean = make([]byte, tswnCellV1)
	copy(f.clean[:tswnRowCellV1], f.image[:tswnRowCellV1])
	rowOffset := int(tsadRowPageV1 - tsadBaseV1)
	copy(f.clean[tswnRowCellV1:tswnSlotCellV1], f.image[rowOffset:rowOffset+tswnPageV1])
	copy(f.clean[tswnSlotCellV1+tswnSlotOffsetV1:], f.slot)
	copy(f.clean[tswnAuthCellV1+tswnAuthOffsetV1:], tsadAuthorityV1(ad.clean))
	return f
}

func tswnTargetV1(raw []byte) ActorWaitTargetV1 {
	return ActorWaitTargetV1{
		TargetPlusOne:    binary.LittleEndian.Uint32(raw),
		TargetKind:       binary.LittleEndian.Uint32(raw[4:]),
		TargetGeneration: acndGetV1(raw, 8), WaiterGeneration: acndGetV1(raw, 16),
		ObservedEpoch: acndGetV1(raw, 24),
	}
}

func tswnPutTargetV1(raw []byte, target ActorWaitTargetV1) {
	binary.LittleEndian.PutUint32(raw, target.TargetPlusOne)
	binary.LittleEndian.PutUint32(raw[4:], target.TargetKind)
	acndPutV1(raw, 8, target.TargetGeneration)
	acndPutV1(raw, 16, target.WaiterGeneration)
	acndPutV1(raw, 24, target.ObservedEpoch)
}

func (f *tswnFixtureV1) base(entry int) tswnCaseV1 {
	cell := acndCloneV1(f.clean)
	args := tswnAuthCellV1 + tswnArgsOffsetV1
	acndPutV1(cell, args, tsadOwnerGenV1)
	acndPutV1(cell, args+8, 501)
	target := ActorWaitTargetV1{
		TargetPlusOne: f.ad.ref.OwnerMajorOrdinalPlusOne,
		TargetKind:    uint32(ActorWaitTaskScopeV1), TargetGeneration: f.ad.ref.Generation,
		WaiterGeneration: 2, ObservedEpoch: 0,
	}
	tswTarget := cell[args+24 : args+56]
	tswnPutTargetV1(tswTarget, target)
	slot := tswnSlotCellV1 + tswnSlotOffsetV1
	row := tswnRowCellV1 + int(tsadRowAddrV1-tsadRowPageV1)
	switch entry {
	case tswnArmV1:
		acndPutV1(cell, slot+ActorSlotWaiterWordOffsetV1, 0x10)
	case tswnParkV1, tswnNotifyV1, tswnClearV1:
		word := uint64(0x2d)
		if entry == tswnClearV1 {
			word = 0x2f
		}
		acndPutV1(cell, slot+ActorSlotWaiterWordOffsetV1, word)
		copy(cell[slot+ActorSlotWaitTargetOffsetV1:], tswTarget)
		acndPutV1(cell, args+16, word)
		if entry != tswnParkV1 {
			acndPutV1(cell, row+TaskScopeRowV1CompletionEpochOffsetV1, 1)
		}
	}
	return tswnCaseV1{
		entry: entry, cell: cell,
		args: [6]uint64{tsadBaseV1, tswnSlotAddrV1, tsadRefWordV1(f.ad.ref),
			f.ad.ref.Generation, tswnAuthAddrV1, tswnArgsAddrV1},
	}
}

func (f *tswnFixtureV1) load(cell []byte) {
	copy(f.image[:tswnRowCellV1], cell[:tswnRowCellV1])
	rowOffset := int(tsadRowPageV1 - tsadBaseV1)
	copy(f.image[rowOffset:rowOffset+tswnPageV1], cell[tswnRowCellV1:tswnSlotCellV1])
	copy(f.slot, cell[tswnSlotCellV1+tswnSlotOffsetV1:][:len(f.slot)])
}

func (f *tswnFixtureV1) save(cell []byte) []byte {
	out := acndCloneV1(cell)
	copy(out[:tswnRowCellV1], f.image[:tswnRowCellV1])
	rowOffset := int(tsadRowPageV1 - tsadBaseV1)
	copy(out[tswnRowCellV1:tswnSlotCellV1], f.image[rowOffset:rowOffset+tswnPageV1])
	copy(out[tswnSlotCellV1+tswnSlotOffsetV1:], f.slot)
	return out
}

func tswnReasonV1(err error) uint64 {
	switch {
	case errors.Is(err, ErrStructuredScopeInvalidV1):
		return execkernel.TaskScopeWaitNativeReasonInvalidV1
	case errors.Is(err, ErrStructuredScopeStaleV1):
		return execkernel.TaskScopeWaitNativeReasonStaleV1
	case errors.Is(err, ErrStructuredScopeCorruptV1):
		return execkernel.TaskScopeWaitNativeReasonCorruptV1
	case errors.Is(err, ErrStructuredScopeNotReadyV1):
		return execkernel.TaskScopeWaitNativeReasonNotReadyV1
	case errors.Is(err, ErrStructuredScopeResourceExhaustedV1):
		return execkernel.TaskScopeWaitNativeReasonExhaustedV1
	default:
		return ^uint64(0)
	}
}

// tswnModelV1 invokes the real model. The force field covers native-only
// authority and pointer refusals; it never changes the model's input image.
func tswnModelV1(t *testing.T, f *tswnFixtureV1, item tswnCaseV1) tswnOutcomeV1 {
	t.Helper()
	if item.force != nil {
		return tswnOutcomeV1{result: *item.force, cell: acndCloneV1(item.cell)}
	}
	f.load(item.cell)
	args := item.cell[tswnAuthCellV1+tswnArgsOffsetV1:]
	target := tswnTargetV1(args[24:56])
	ownerGen, actorGen, expected := acndGetV1(args, 0), acndGetV1(args, 8),
		acndGetV1(args, 16)
	ref := ScopeRefV1{
		OwnerMajorOrdinalPlusOne: uint32(item.args[2]),
		ReservedZero:             uint32(item.args[2] >> 32), Generation: item.args[3],
	}
	var word uint64
	var err error
	switch item.entry {
	case tswnArmV1:
		word, _, err = f.kernel.ArmActorScopeWaitV1(f.actor, actorGen, ref, ownerGen)
	case tswnParkV1:
		word, err = f.kernel.ParkActorScopeWaitV1(f.actor, expected, target, ownerGen)
	case tswnNotifyV1:
		err = f.kernel.NotifyActorScopeWaitV1(f.actor, target, ownerGen)
		word = f.actor.WaiterWord.Load()
	case tswnClearV1:
		err = f.kernel.ClearActorScopeWaitV1(f.actor, expected, target)
		word = f.actor.WaiterWord.Load()
	default:
		t.Fatalf("unknown entry %d", item.entry)
	}
	out := tswnOutcomeV1{cell: f.save(item.cell)}
	if err == nil {
		out.result = [2]uint64{execkernel.TaskScopeWaitNativeAppliedV1, word}
	} else {
		out.result = [2]uint64{execkernel.TaskScopeWaitNativeRefusedV1, tswnReasonV1(err)}
	}
	return out
}

func tswnCodeV1(t *testing.T) (execkernel.TaskScopeWaitNativeCodeV1, []uint32) {
	t.Helper()
	code, err := execkernel.BuildTaskScopeWaitNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateTaskScopeWaitNativeCodeV1(code); err != nil {
		t.Fatal(err)
	}
	return code, []uint32{code.ArmOffset, code.ParkOffset, code.NotifyOffset, code.ClearOffset}
}

func tswnExecV1(t *testing.T, elf []byte, timeout time.Duration) []byte {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "task-scope-wait-elf-*")
	if err != nil {
		t.Fatal(err)
	}
	path := file.Name()
	if _, err := file.Write(elf); err != nil {
		t.Fatal(err)
	}
	if err := file.Chmod(0o755); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("native fixture: %v timeout=%v stderr=%q", err, ctx.Err(), stderr.String())
	}
	return stdout.Bytes()
}

func tswnBuildBatchV1(t *testing.T, cases []tswnCaseV1) ([]byte, int) {
	t.Helper()
	code, entries := tswnCodeV1(t)
	a := &acndAsmV1{}
	a.movabs(rR11, acndControlV1)
	a.store(rR11, 0, 4)
	for _, reg := range acndCalleeV1 {
		a.movabs(reg, acndMagicV1(reg))
	}
	arena := make([]byte, tswnCellV1*len(cases))
	pages := []uint64{tsadBaseV1, tsadBaseV1 + tswnPageV1, tsadRowPageV1,
		tswnSlotPageV1, tswnAuthPageV1}
	for index, item := range cases {
		copy(arena[index*tswnCellV1:], item.cell)
		cell := acndArenaV1 + uint64(index*tswnCellV1)
		for page, address := range pages {
			tsadCopyV1(a, address, cell+uint64(page*tswnPageV1), tswnPageV1)
		}
		for arg, reg := range []int{rRDI, rRSI, rRDX, rRCX, rR8, rR9} {
			a.movabs(reg, item.args[arg])
		}
		a.callEntry(item.entry)
		a.movabs(rR11, acndResultsV1+uint64(index)*16)
		a.store(rR11, 0, rRAX)
		a.store(rR11, 8, rRDX)
		for page, address := range pages {
			tsadCopyV1(a, cell+uint64(page*tswnPageV1), address, tswnPageV1)
		}
	}
	for _, reg := range acndCalleeV1 {
		a.movabs(rR11, acndMagicV1(reg))
		a.rr(0x39, reg, rR11)
		a.jcc(ccJNE, "fail")
	}
	a.movabs(rR11, acndControlV1)
	a.cmpRM(4, rR11, 0)
	a.jcc(ccJNE, "fail")
	results := make([]byte, 16*len(cases))
	dumps := []acndRegionV1{{acndArenaV1, len(arena), arena},
		{acndResultsV1, len(results), results}}
	acndDumpV1(a, dumps, "fail")
	a.exit(0)
	a.label("fail")
	a.exit(99)
	linked := a.link(t, code.Code, entries)
	regions := []acndRegionV1{
		{acndControlV1, 4096, nil}, {acndArenaV1, len(arena), arena},
		{acndResultsV1, len(results), results}, {tsadBaseV1, 8192, nil},
		{tswnSlotPageV1, tswnPageV1, nil}, {tswnAuthPageV1, tswnPageV1, nil},
	}
	elf := acndELFV1(linked, regions)
	// The mapping segment has a zero-filled 46 MiB extent. Other possible
	// mutated scope references can be read safely without mapping extra files.
	mappingHeader := 64 + 4*56
	binary.LittleEndian.PutUint64(elf[mappingHeader+40:],
		uint64(execkernel.TaskScopeWaitNativeMappingBytesV1))
	return elf, len(linked) - len(code.Code)
}

func tswnRunBatchV1(t *testing.T, cases []tswnCaseV1) []tswnOutcomeV1 {
	t.Helper()
	elf, _ := tswnBuildBatchV1(t, cases)
	arenaBytes := tswnCellV1 * len(cases)
	resultBytes := 16 * len(cases)
	out := tswnExecV1(t, elf, 90*time.Second)
	if len(out) != arenaBytes+resultBytes {
		t.Fatalf("native dump %d bytes, want %d", len(out), arenaBytes+resultBytes)
	}
	got := make([]tswnOutcomeV1, len(cases))
	for index := range cases {
		got[index] = tswnOutcomeV1{
			result: [2]uint64{acndGetV1(out[arenaBytes:], index*16),
				acndGetV1(out[arenaBytes:], index*16+8)},
			cell: acndCloneV1(out[index*tswnCellV1:][:tswnCellV1]),
		}
	}
	return got
}

func tswnDiffBatchV1(t *testing.T, f *tswnFixtureV1, cases []tswnCaseV1) (int, int) {
	t.Helper()
	got := tswnRunBatchV1(t, cases)
	applied, refused := 0, 0
	for index, item := range cases {
		want := tswnModelV1(t, f, item)
		if got[index].result != want.result {
			t.Fatalf("%s entry %d: native %v model %v", item.name, item.entry,
				got[index].result, want.result)
		}
		if !bytes.Equal(got[index].cell, want.cell) {
			for offset := range want.cell {
				if got[index].cell[offset] == want.cell[offset] {
					continue
				}
				t.Fatalf("%s entry %d byte %d: native %#x model %#x", item.name,
					item.entry, offset,
					got[index].cell[offset], want.cell[offset])
			}
		}
		if got[index].result[0] == execkernel.TaskScopeWaitNativeRefusedV1 {
			refused++
			if !bytes.Equal(got[index].cell, item.cell) {
				t.Fatalf("%s entry %d: refusal wrote", item.name, item.entry)
			}
		} else if got[index].result[0] == execkernel.TaskScopeWaitNativeAppliedV1 {
			applied++
		} else {
			t.Fatalf("%s entry %d: unexpected status %v", item.name, item.entry,
				got[index].result)
		}
	}
	return applied, refused
}

func tswnForcedV1(status, reason uint64) *[2]uint64 { return &[2]uint64{status, reason} }

func tswnNameV1(entry, offset int, mask byte) string {
	return fmt.Sprintf("entry %d offset %d mask %#x", entry, offset, mask)
}

type tswnTraceChangeV1 struct {
	address       uint64
	before, after uint64
}

// tswnTraceAtV1 restores the original instruction before execution resumes.
func tswnTraceAtV1(t *testing.T, item tswnCaseV1, offset uint32,
	changes []tswnTraceChangeV1,
) []byte {
	t.Helper()
	elf, codeStart := tswnBuildBatchV1(t, []tswnCaseV1{item})
	breakpoint := acndCodeV1 + uint64(codeStart) + uint64(offset)
	dir := t.TempDir()
	file, err := os.CreateTemp(dir, "trace-elf-*")
	if err != nil {
		t.Fatal(err)
	}
	path := file.Name()
	if _, err := file.Write(elf); err != nil {
		t.Fatal(err)
	}
	if err := file.Chmod(0o755); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.CreateTemp(dir, "trace-output-*")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	command := exec.Command(path)
	command.Stdout = output
	command.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := command.Start(); err != nil {
		t.Fatalf("controlled tracing unavailable: %v", err)
	}
	pid := command.Process.Pid
	reaped := false
	defer func() {
		if !reaped {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(pid, &status, 0, nil)
		}
	}()
	waitStop := func() syscall.WaitStatus {
		var status syscall.WaitStatus
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
			t.Fatalf("controlled ARM trace wait: %v", err)
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
			t.Fatalf("controlled ARM trace stop=%v", status)
		}
		return status
	}
	waitStop()
	original := make([]byte, 8)
	n, err := syscall.PtracePeekText(pid, uintptr(breakpoint), original)
	if err != nil || n != 8 {
		t.Fatalf("controlled ARM trace peek: n=%d err=%v", n, err)
	}
	trap := acndCloneV1(original)
	trap[0] = 0xcc
	if n, err := syscall.PtracePokeText(pid, uintptr(breakpoint), trap); err != nil || n != 8 {
		t.Fatalf("controlled ARM trace breakpoint: n=%d err=%v", n, err)
	}
	if err := syscall.PtraceCont(pid, 0); err != nil {
		t.Fatal(err)
	}
	waitStop()
	var regs syscall.PtraceRegs
	if err := syscall.PtraceGetRegs(pid, &regs); err != nil || regs.Rip != breakpoint+1 {
		t.Fatalf("controlled ARM trace pc=%#x want=%#x err=%v", regs.Rip, breakpoint+1, err)
	}
	var raw [8]byte
	for _, change := range changes {
		n, err := syscall.PtracePeekData(pid, uintptr(change.address), raw[:])
		if err != nil || n != 8 || binary.LittleEndian.Uint64(raw[:]) != change.before {
			t.Fatalf("controlled trace address=%#x value=%#x want=%#x n=%d err=%v",
				change.address, binary.LittleEndian.Uint64(raw[:]),
				change.before, n, err)
		}
		binary.LittleEndian.PutUint64(raw[:], change.after)
		n, err = syscall.PtracePokeData(pid, uintptr(change.address), raw[:])
		if err != nil || n != 8 {
			t.Fatalf("controlled trace write address=%#x n=%d err=%v",
				change.address, n, err)
		}
	}
	n, err = syscall.PtracePokeText(pid, uintptr(breakpoint), original)
	if err != nil || n != 8 {
		t.Fatalf("controlled ARM trace restore: n=%d err=%v", n, err)
	}
	regs.Rip = breakpoint
	if err := syscall.PtraceSetRegs(pid, &regs); err != nil {
		t.Fatal(err)
	}
	if err := syscall.PtraceCont(pid, 0); err != nil {
		t.Fatal(err)
	}
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil || !status.Exited() ||
		status.ExitStatus() != 0 {
		t.Fatalf("controlled ARM trace exit=%v err=%v", status, err)
	}
	reaped = true
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(output.Name())
	if err != nil || len(out) != tswnCellV1+16 {
		t.Fatalf("controlled ARM output bytes=%d err=%v", len(out), err)
	}
	return out
}

// The model's ARM and notification helper provide the oracle for the two
// externally controlled interleavings inside the ARM epoch recheck.
func tswnTraceArmRecheckV1(t *testing.T, f *tswnFixtureV1) {
	t.Helper()
	code, _ := tswnCodeV1(t)
	arm := code.Code[code.ArmOffset:code.ParkOffset]
	load := []byte{0x49, 0x8b, 0x83, 0xb0, 0, 0, 0}
	index := bytes.Index(arm, load)
	if index < 0 || bytes.Count(arm, load) != 1 {
		t.Fatalf("ARM second epoch load count=%d", bytes.Count(arm, load))
	}
	for _, conflict := range []bool{false, true} {
		item := f.base(tswnArmV1)
		changes := []tswnTraceChangeV1{
			{tsadRowAddrV1 + TaskScopeRowV1CompletionEpochOffsetV1, 0, 1},
		}
		if conflict {
			waiter := tswnSlotAddrV1 + ActorSlotWaiterWordOffsetV1
			changes = append(changes, tswnTraceChangeV1{waiter, 0x2d, 0x2f})
		}
		out := tswnTraceAtV1(t, item, code.ArmOffset+uint32(index), changes)
		wantResult := [2]uint64{execkernel.TaskScopeWaitNativeAppliedV1, 0x2f}
		if conflict {
			wantResult = [2]uint64{execkernel.TaskScopeWaitNativePostwriteCorruptV1,
				execkernel.TaskScopeWaitNativeReasonCorruptV1}
		}
		gotResult := [2]uint64{acndGetV1(out, tswnCellV1), acndGetV1(out, tswnCellV1+8)}
		if gotResult != wantResult {
			t.Fatalf("controlled ARM conflict=%v result=%v want=%v",
				conflict, gotResult, wantResult)
		}
		f.load(item.cell)
		word, target, err := f.kernel.ArmActorScopeWaitV1(
			f.actor, 501, f.ad.ref, tsadOwnerGenV1)
		if err != nil || word != 0x2d || target.ObservedEpoch != 0 {
			t.Fatalf("model ARM=(%#x, %+v, %v)", word, target, err)
		}
		f.ad.runtime.scopeRows[tsadOwnerV1][tsadLocalV1].CompletionEpoch.Store(1)
		if conflict {
			f.actor.WaiterWord.Store(0x2f)
		}
		err = notifyActorScopeWaitWordV1(f.actor, word, target)
		if conflict && !errors.Is(err, ErrStructuredScopeStaleV1) ||
			!conflict && err != nil {
			t.Fatalf("controlled ARM helper conflict=%v err=%v", conflict, err)
		}
		want := f.save(item.cell)
		if !bytes.Equal(out[:tswnCellV1], want) || f.actor.WaiterWord.Load() != 0x2f ||
			bytes.Equal(want, item.cell) {
			t.Fatalf("ARM conflict=%v: image or publication differs", conflict)
		}
	}
	t.Log("controlled ARM: changed epoch -> 0x2f; conflict -> POSTWRITE_CORRUPT with target")
}

func tswnTraceNotifyRetryV1(t *testing.T, f *tswnFixtureV1) {
	t.Helper()
	code, _ := tswnCodeV1(t)
	notify := code.Code[code.NotifyOffset:code.ClearOffset]
	cas := []byte{0xf0, 0x4c, 0x0f, 0xb1, 0x96, 0x60, 0, 0, 0}
	index := bytes.Index(notify, cas)
	if index < 0 || bytes.Count(notify, cas) != 2 {
		t.Fatalf("NOTIFY CAS sites=%d", bytes.Count(notify, cas))
	}
	item := f.base(tswnNotifyV1)
	changes := []tswnTraceChangeV1{
		{tswnSlotAddrV1 + ActorSlotWaiterWordOffsetV1, 0x2d, 0x2e},
	}
	out := tswnTraceAtV1(t, item, code.NotifyOffset+uint32(index), changes)
	model := item
	model.cell = acndCloneV1(item.cell)
	acndPutV1(model.cell, tswnSlotCellV1+tswnSlotOffsetV1+ActorSlotWaiterWordOffsetV1, 0x2e)
	want := tswnModelV1(t, f, model)
	got := [2]uint64{acndGetV1(out, tswnCellV1), acndGetV1(out, tswnCellV1+8)}
	if got != [2]uint64{execkernel.TaskScopeWaitNativeAppliedV1, 0x2f} ||
		got != want.result || !bytes.Equal(out[:tswnCellV1], want.cell) {
		t.Fatalf("bounded notify retry native=%v model=%v imageEqual=%v",
			got, want.result, bytes.Equal(out[:tswnCellV1], want.cell))
	}
	t.Log("controlled NOTIFY CAS loss: ARMING -> PARKED -> NOTIFIED; model image equal")
}
