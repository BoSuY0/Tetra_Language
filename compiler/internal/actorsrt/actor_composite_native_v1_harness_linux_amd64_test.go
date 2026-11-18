//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// This harness runs the unselected V1-063A/B composite native Code
// (execkernel.BuildKernelActorCompositeCodeV1) in static ELF executables and
// the Go models of TaskJoinWaiterV1 and ActorTaskOwnedRegionV1 on a copy of
// the same start image. Each case owns one 1024-byte cell: the 896-byte
// composite record and a 128-byte tail that holds the JOIN_ARM descriptor and
// must never change.
const (
	acndCodeV1      = uint64(0x401000)
	acndControlV1   = uint64(0x1000000)
	acndArenaV1     = uint64(0x2000000)
	acndResultsV1   = uint64(0x3000000)
	acndBatchCaseV1 = 4096
	acndBatchStepV1 = 8192
	acndCellV1      = 1024
	acndRecordV1    = 896
	acndExtentV1    = acndRecordV1 * 4096
	acndCompV1      = 360
	acndJoinV1      = TaskJoinWaiterOffsetV1
	acndOwnedV1     = ActorTaskOwnedRegionOffsetV1
	acndDescV1      = 912
	acndOwnedMaxV1  = uint64(1)<<56 - 1
)

// Entry indices. acndArmResumeV1 enters JOIN_ARM right after its join
// generation load, with RCX, R8, R9 and R10 preset (stale-armer replay).
const (
	acndInitV1 = iota
	acndArmV1
	acndClaimV1
	acndFinishV1
	acndReserveV1
	acndRollbackV1
	acndStateV1
	acndArmResumeV1
)

var acndEntryNamesV1 = []string{
	"JOIN_INIT", "JOIN_ARM", "JOIN_CLAIM", "JOIN_FINISH",
	"OWNED_RESERVE", "OWNED_ROLLBACK", "OWNED_STATE", "JOIN_ARM_RESUME",
}

// Native routes.
const (
	acndRefusedV1 = execkernel.KernelActorCompositeRefusedV1
	acndDoneV1    = execkernel.KernelActorCompositeDoneV1
	acndCorruptV1 = execkernel.KernelActorCompositeCorruptV1
	acndRetiredV1 = execkernel.KernelActorCompositeRetiredV1
)

// acndStepV1 args are RDI, RSI, RDX, RCX, R8, R9, R10. Unless raw is set the
// runner sets RDI/RSI to the cell's base and ordinal; desc sets RDX to the
// cell's descriptor address. JOIN_ARM_RESUME also gets R9=descriptor and
// R10=record.
type acndStepV1 struct {
	entry int
	raw   bool
	desc  bool
	args  [7]uint64
}

type acndCaseV1 struct {
	name  string
	image []byte
	steps []acndStepV1
}

type acndOutcomeV1 struct {
	image   []byte
	results [][2]uint64
}

func acndPutV1(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:], value)
}

func acndGetV1(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset:])
}

// acndWordV1 encodes a raw completion word without validation.
func acndWordV1(result, wait, epoch uint64) uint64 { return epoch<<8 | wait<<3 | result }

// acndImageV1 returns a cell with nonzero noise in the ActorSlot bytes and in
// the tail, a zero join component and a zero owned region.
func acndImageV1() []byte {
	raw := make([]byte, acndCellV1)
	for offset := range raw {
		if offset < acndJoinV1 || offset >= acndRecordV1 {
			raw[offset] = byte(offset*29 + 7)
		}
	}
	return raw
}

func acndCloneV1(raw []byte) []byte { return append([]byte(nil), raw...) }

// acndDescWordsV1 is a valid recoverable timed arm for epoch.
func acndDescWordsV1(epoch uint64) [10]uint64 {
	return [10]uint64{
		0x7000_1000, 3, epoch, 77, 0x7000_2000, 5, 9, 0x7000_3000, 64,
		execkernel.KernelActorJoinArmRecoverableV1,
	}
}

func acndPutDescV1(raw []byte, words [10]uint64) {
	for index, value := range words {
		acndPutV1(raw, acndDescV1+index*8, value)
	}
}

// acndOrdinalV1 picks an ordinal in 0..4095 whose 4096-aligned base places
// the record of cell index at arena+index*1024.
func acndOrdinalV1(index int) uint64 {
	return uint64((24*index)%32 + 32*((index*37)%128))
}

// acndAsmV1 is a small x86-64 encoder for the fixture drivers.
type acndAsmV1 struct {
	code   []byte
	labels map[string]int
	fixups []acndFixupV1
	calls  [][2]int
}

type acndFixupV1 struct {
	at    int
	label string
}

func (a *acndAsmV1) emit(raw ...byte) { a.code = append(a.code, raw...) }

func (a *acndAsmV1) u32(value uint32) {
	a.code = binary.LittleEndian.AppendUint32(a.code, value)
}

func (a *acndAsmV1) label(name string) {
	if a.labels == nil {
		a.labels = map[string]int{}
	}
	if _, ok := a.labels[name]; ok {
		panic("duplicate label " + name)
	}
	a.labels[name] = len(a.code)
}

func (a *acndAsmV1) rel(label string) {
	a.fixups = append(a.fixups, acndFixupV1{len(a.code), label})
	a.u32(0)
}

func (a *acndAsmV1) jcc(cc byte, label string) { a.emit(0x0f, 0x80|cc); a.rel(label) }
func (a *acndAsmV1) jmp(label string)          { a.emit(0xe9); a.rel(label) }
func (a *acndAsmV1) callLabel(label string)    { a.emit(0xe8); a.rel(label) }
func (a *acndAsmV1) syscall()                  { a.emit(0x0f, 0x05) }
func (a *acndAsmV1) pause()                    { a.emit(0xf3, 0x90) }

func (a *acndAsmV1) callEntry(entry int) {
	a.emit(0xe8)
	a.calls = append(a.calls, [2]int{len(a.code), entry})
	a.u32(0)
}

func (a *acndAsmV1) movabs(reg int, value uint64) {
	a.emit(0x48|byte(reg>>3), 0xb8|byte(reg&7))
	a.code = binary.LittleEndian.AppendUint64(a.code, value)
}

// rr emits op r/m64(dst), r64(src): 0x89 mov, 0x01 add, 0x29 sub, 0x39 cmp,
// 0x21 and, 0x09 or, 0x31 xor, 0x85 test.
func (a *acndAsmV1) rr(op byte, dst, src int) {
	a.emit(0x48|byte(src>>3)<<2|byte(dst>>3), op, 0xc0|byte(src&7)<<3|byte(dst&7))
}

// ri emits 81 /ext dst, imm32: 0 add, 1 or, 4 and, 5 sub, 7 cmp.
func (a *acndAsmV1) ri(ext byte, dst int, imm int32) {
	a.emit(0x48|byte(dst>>3), 0x81, 0xc0|ext<<3|byte(dst&7))
	a.u32(uint32(imm))
}

// shift emits C1 /ext dst, n: 4 shl, 5 shr.
func (a *acndAsmV1) shift(ext byte, dst int, n byte) {
	a.emit(0x48|byte(dst>>3), 0xc1, 0xc0|ext<<3|byte(dst&7), n)
}

func (a *acndAsmV1) mem(prefix byte, op []byte, reg, base int, disp int32) {
	if prefix != 0 {
		a.emit(prefix)
	}
	a.emit(0x48 | byte(reg>>3)<<2 | byte(base>>3))
	a.emit(op...)
	a.emit(0x80 | byte(reg&7)<<3 | byte(base&7))
	if base&7 == 4 {
		a.emit(0x24)
	}
	a.u32(uint32(disp))
}

func (a *acndAsmV1) load(dst, base int, disp int32) {
	a.mem(0, []byte{0x8b}, dst, base, disp)
}

func (a *acndAsmV1) store(base int, disp int32, src int) {
	a.mem(0, []byte{0x89}, src, base, disp)
}

// cmpRM emits cmp reg, [base+disp].
func (a *acndAsmV1) cmpRM(reg, base int, disp int32) {
	a.mem(0, []byte{0x3b}, reg, base, disp)
}

func (a *acndAsmV1) lockCmpxchg(base int, disp int32, src int) {
	a.mem(0xf0, []byte{0x0f, 0xb1}, src, base, disp)
}

func (a *acndAsmV1) lockInc(base int, disp int32) {
	a.mem(0xf0, []byte{0xff}, 0, base, disp)
}

func (a *acndAsmV1) lockXadd(base int, disp int32, src int) {
	a.mem(0xf0, []byte{0x0f, 0xc1}, src, base, disp)
}

func (a *acndAsmV1) exit(status uint32) {
	a.emit(0xb8, 0xe7, 0, 0, 0, 0xbf)
	a.u32(status)
	a.emit(0x0f, 0x05, 0x0f, 0x0b)
}

// link appends the composite Code and resolves labels and entry calls.
func (a *acndAsmV1) link(t *testing.T, code []byte, entries []uint32) []byte {
	t.Helper()
	for len(a.code)%16 != 0 {
		a.emit(0xcc)
	}
	start := len(a.code)
	out := append(acndCloneV1(a.code), code...)
	for _, call := range a.calls {
		target := start + int(entries[call[1]])
		binary.LittleEndian.PutUint32(out[call[0]:], uint32(int32(target-call[0]-4)))
	}
	for _, fix := range a.fixups {
		target, ok := a.labels[fix.label]
		if !ok {
			t.Fatalf("fixture label %q is undefined", fix.label)
		}
		binary.LittleEndian.PutUint32(out[fix.at:], uint32(int32(target-fix.at-4)))
	}
	return out
}

var acndCalleeV1 = []int{3, 5, 12, 13, 14, 15}

func acndMagicV1(reg int) uint64 { return 0x5c17c0de00000000 + uint64(reg)<<8 }

type acndRegionV1 struct {
	base uint64
	size int
	data []byte
}

func acndELFV1(code []byte, regions []acndRegionV1) []byte {
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags                uint32
		offset, base, nbytes uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	for _, region := range regions {
		offset := (len(image) + 4095) &^ 4095
		image = append(image, make([]byte, offset-len(image)+region.size)...)
		copy(image[offset:], region.data)
		segments = append(segments,
			segment{6, uint64(offset), region.base, uint64(region.size)})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], acndCodeV1)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	for index, segment := range segments {
		ph := image[64+index*56:][:56]
		binary.LittleEndian.PutUint32(ph[0:4], 1)
		binary.LittleEndian.PutUint32(ph[4:8], segment.flags)
		binary.LittleEndian.PutUint64(ph[8:16], segment.offset)
		binary.LittleEndian.PutUint64(ph[16:24], segment.base)
		binary.LittleEndian.PutUint64(ph[24:32], segment.base)
		binary.LittleEndian.PutUint64(ph[32:40], segment.nbytes)
		binary.LittleEndian.PutUint64(ph[40:48], segment.nbytes)
		binary.LittleEndian.PutUint64(ph[48:56], 4096)
	}
	return image
}

var acndExecutablesV1 int

// acndExecV1 runs one static ELF under a 1.6 GB address-space cap and a
// timeout and returns its stdout.
func acndExecV1(t *testing.T, name string, elf []byte, timeout time.Duration) []byte {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, elf, 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, "/bin/sh", "-c", `ulimit -v 1600000 && exec "$0"`, path)
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = stdout, &stderr
	if err := command.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("native %s: %v (timeout %v) stderr %q", name, err, ctx.Err(), stderr.String())
	}
	acndExecutablesV1++
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// acndDumpV1 writes each region to stdout and jumps to fail on a short write.
func acndDumpV1(a *acndAsmV1, dumps []acndRegionV1, fail string) {
	for _, dump := range dumps {
		a.emit(0xb8, 1, 0, 0, 0, 0xbf, 1, 0, 0, 0)
		a.movabs(6, dump.base)
		a.emit(0xba)
		a.u32(uint32(dump.size))
		a.syscall()
		a.emit(0x48, 0x3d)
		a.u32(uint32(dump.size))
		a.jcc(0x5, fail)
	}
}

// acndCompositeV1 builds and validates the closed Code and returns it with
// the entry table, including the JOIN_ARM resume point after the one
// "mov rcx,[r10+512]" generation load.
func acndCompositeV1(t *testing.T) (execkernel.KernelActorCompositeCodeV1, []uint32) {
	t.Helper()
	code, err := execkernel.BuildKernelActorCompositeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if err := execkernel.ValidateKernelActorCompositeCodeV1(code); err != nil {
		t.Fatal(err)
	}
	arm := code.Code[code.JoinArmOffset:code.JoinClaimOffset]
	load := []byte{0x49, 0x8b, 0x8a, 0x00, 0x02, 0x00, 0x00}
	at := bytes.Index(arm, load)
	if at < 0 || bytes.Count(arm, load) != 1 {
		t.Fatalf("JOIN_ARM has %d join generation loads, want 1", bytes.Count(arm, load))
	}
	return code, []uint32{
		code.JoinInitOffset, code.JoinArmOffset, code.JoinClaimOffset,
		code.JoinFinishOffset, code.OwnedReserveOffset, code.OwnedRollbackOffset,
		code.OwnedStateOffset, code.JoinArmOffset + uint32(at+len(load)),
	}
}

// acndRunBatchV1 places case i at arena+i*1024, calls every step from one
// thread, checks RBX, RBP, R12..R15, RSP and DF, and dumps the arena and the
// per-step RAX/RDX.
func acndRunBatchV1(
	t *testing.T, code []byte, entries []uint32, cases []acndCaseV1,
) []acndOutcomeV1 {
	t.Helper()
	a := &acndAsmV1{}
	a.movabs(11, acndControlV1)
	a.store(11, 0, 4)
	for _, reg := range acndCalleeV1 {
		a.movabs(reg, acndMagicV1(reg))
	}
	arena := make([]byte, acndCellV1*len(cases))
	step := 0
	for index, item := range cases {
		if len(item.image) != acndCellV1 {
			t.Fatalf("%s: image is %d bytes", item.name, len(item.image))
		}
		copy(arena[index*acndCellV1:], item.image)
		record := acndArenaV1 + uint64(index*acndCellV1)
		ordinal := acndOrdinalV1(index)
		base := record - ordinal*acndRecordV1
		if base%4096 != 0 {
			t.Fatalf("cell %d base %#x is not aligned", index, base)
		}
		for _, call := range item.steps {
			args := call.args
			if !call.raw {
				args[0], args[1] = base, ordinal
			}
			if call.desc {
				args[2] = record + acndDescV1
			}
			if call.entry == acndArmResumeV1 {
				args[5], args[6] = record+acndDescV1, record
			}
			for arg, reg := range []int{7, 6, 2, 1, 8, 9, 10} {
				a.movabs(reg, args[arg])
			}
			a.callEntry(call.entry)
			a.movabs(11, acndResultsV1+uint64(step)*16)
			a.store(11, 0, 0)
			a.store(11, 8, 2)
			step++
		}
	}
	for _, reg := range acndCalleeV1 {
		a.movabs(11, acndMagicV1(reg))
		a.rr(0x39, reg, 11)
		a.jcc(0x5, "fail")
	}
	a.movabs(11, acndControlV1)
	a.cmpRM(4, 11, 0)
	a.jcc(0x5, "fail")
	a.emit(0x9c, 0x58, 0x25, 0x00, 0x04, 0x00, 0x00) // pushfq; pop rax; and eax, DF
	a.jcc(0x5, "fail")
	results := make([]byte, 16*step)
	dumps := []acndRegionV1{
		{acndArenaV1, len(arena), arena},
		{acndResultsV1, len(results), results},
	}
	acndDumpV1(a, dumps, "fail")
	a.exit(0)
	a.label("fail")
	a.exit(99)
	if acndArenaV1+uint64(len(arena)) > acndResultsV1 {
		t.Fatal("fixture arena overlaps the results")
	}
	linked := a.link(t, code, entries)
	if acndCodeV1+uint64(len(linked)) > acndControlV1 {
		t.Fatal("fixture code overlaps the control page")
	}
	regions := append([]acndRegionV1{{acndControlV1, 4096, nil}}, dumps...)
	out := acndExecV1(t, "actor-composite-diff", acndELFV1(linked, regions), 60*time.Second)
	if len(out) != len(arena)+len(results) {
		t.Fatalf("native composite dump = %d bytes, want %d", len(out), len(arena)+len(results))
	}
	gotArena, gotResults := out[:len(arena)], out[len(arena):]
	outcomes := make([]acndOutcomeV1, len(cases))
	step = 0
	for index, item := range cases {
		outcomes[index].image = acndCloneV1(gotArena[index*acndCellV1:][:acndCellV1])
		for range item.steps {
			outcomes[index].results = append(outcomes[index].results, [2]uint64{
				acndGetV1(gotResults, step*16), acndGetV1(gotResults, step*16+8),
			})
			step++
		}
	}
	return outcomes
}

func acndRunNativeV1(t *testing.T, cases []acndCaseV1) []acndOutcomeV1 {
	t.Helper()
	composite, entries := acndCompositeV1(t)
	var outcomes []acndOutcomeV1
	for start := 0; start < len(cases); {
		end, steps := start, 0
		for end < len(cases) && end-start < acndBatchCaseV1 &&
			steps+len(cases[end].steps) <= acndBatchStepV1 {
			steps += len(cases[end].steps)
			end++
		}
		outcomes = append(outcomes, acndRunBatchV1(t, composite.Code, entries, cases[start:end])...)
		start = end
	}
	return outcomes
}

// acndModelV1 views one cell copy as the Go model components.
type acndModelV1 struct {
	words      []uint64
	raw        []byte
	completion *atomic.Uint64
	waiter     *TaskJoinWaiterV1
	region     *ActorTaskOwnedRegionV1
}

func acndNewModelV1(image []byte) *acndModelV1 {
	words := make([]uint64, acndCellV1/8)
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), acndCellV1)
	copy(raw, image)
	return &acndModelV1{
		words:      words,
		raw:        raw,
		completion: (*atomic.Uint64)(unsafe.Pointer(&words[acndCompV1/8])),
		waiter:     (*TaskJoinWaiterV1)(unsafe.Pointer(&words[acndJoinV1/8])),
		region:     (*ActorTaskOwnedRegionV1)(unsafe.Pointer(&words[acndOwnedV1/8])),
	}
}

// acndArmFromDescV1 decodes the descriptor words. Flag bits other than
// RECOVERABLE and TERMINAL have no TaskJoinArmV1 form and refuse.
func acndArmFromDescV1(raw []byte) (TaskJoinArmV1, uint64, bool) {
	word := func(index int) uint64 { return acndGetV1(raw, acndDescV1+index*8) }
	flags := word(9)
	arm := TaskJoinArmV1{
		TaskSlotPtr: word(0), TaskGeneration: word(1), CompletionEpoch: word(2),
		DeadlineNS: word(3), OwnerActorSlotPtr: word(4), OwnerActorGeneration: word(5),
		OwnerWorkerHandle: word(6), ResultPtr: word(7), ResultBytes: word(8),
		Recoverable:      flags&execkernel.KernelActorJoinArmRecoverableV1 != 0,
		TerminalBlocking: flags&execkernel.KernelActorJoinArmTerminalV1 != 0,
	}
	known := uint64(execkernel.KernelActorJoinArmRecoverableV1 |
		execkernel.KernelActorJoinArmTerminalV1)
	return arm, flags, flags&^known == 0
}

func acndRouteV1(err error, value uint64) [2]uint64 {
	if err != nil {
		return [2]uint64{acndRefusedV1, 0}
	}
	return [2]uint64{acndDoneV1, value}
}

// acndModelStepV1 runs one step on the Go model. Address preconditions (raw
// base/ordinal steps, a null descriptor) have no model input and refuse.
func acndModelStepV1(t *testing.T, m *acndModelV1, step acndStepV1) [2]uint64 {
	t.Helper()
	args := step.args
	refused := [2]uint64{acndRefusedV1, 0}
	if step.raw {
		return refused
	}
	switch step.entry {
	case acndInitV1:
		return acndRouteV1(InitializeTaskJoinWaiterV1(m.waiter), 1)
	case acndArmV1, acndArmResumeV1:
		if !step.desc {
			return refused
		}
		arm, flags, ok := acndArmFromDescV1(m.raw)
		if !ok {
			return refused
		}
		if step.entry == acndArmResumeV1 {
			if args[4] != flags {
				t.Fatal("resume flags differ from the descriptor")
			}
			// The stale armer loaded args[3] before the rival cycle; the model
			// reads the generation once, before its completion CAS.
			m.waiter.JoinGeneration.Store(args[3])
		}
		generation, err := m.waiter.ArmTaskJoinWaiterV1(m.completion, arm)
		return acndRouteV1(err, generation)
	case acndClaimV1:
		clearing, err := m.waiter.ClaimTaskJoinCleanupV1(m.completion, args[2])
		return acndRouteV1(err, clearing)
	case acndFinishV1:
		return acndRouteV1(m.waiter.FinishTaskJoinCleanupV1(m.completion, args[2]), 1)
	case acndReserveV1:
		reserved := ActorTaskOwnedEmptyV1
		switch args[2] {
		case uint64(ActorSlotKindActorV1):
			reserved = ActorTaskOwnedActorReservedV1
		case uint64(ActorSlotKindTaskV1):
			reserved = ActorTaskOwnedTaskReservedV1
		}
		before := m.region.Control.Load()
		err := m.region.reserveOwnedRegionV1(reserved, args[3])
		after := m.region.Control.Load()
		if err != nil && after != before {
			if after&0xff != uint64(ActorTaskOwnedRetiredV1) {
				t.Fatalf("model reserve error changed control to %#x", after)
			}
			return [2]uint64{acndRetiredV1, after}
		}
		return acndRouteV1(err, after)
	case acndRollbackV1:
		err := m.region.RollbackReservedOwnedRegionV1(ActorSlotKindV1(args[2]))
		return acndRouteV1(err, m.region.Control.Load())
	case acndStateV1:
		if args[2] > 0xff || args[3] > 0xff {
			return refused
		}
		err := m.region.CompareAndSwapOwnedStateV1(
			ActorTaskOwnedStateV1(args[2]), ActorTaskOwnedStateV1(args[3]), args[4])
		return acndRouteV1(err, m.region.Control.Load())
	}
	t.Fatalf("model step %d", step.entry)
	return refused
}

// acndRunModelV1 runs every case on the Go model and requires that every
// model refusal leaves the cell unchanged.
func acndRunModelV1(t *testing.T, cases []acndCaseV1) []acndOutcomeV1 {
	t.Helper()
	out := make([]acndOutcomeV1, len(cases))
	for index, item := range cases {
		m := acndNewModelV1(item.image)
		for _, step := range item.steps {
			before := acndCloneV1(m.raw)
			result := acndModelStepV1(t, m, step)
			if result[0] == acndRefusedV1 && !bytes.Equal(before, m.raw) {
				t.Fatalf("%s: model refusal of %s changed the cell", item.name,
					acndEntryNamesV1[step.entry])
			}
			out[index].results = append(out[index].results, result)
		}
		out[index].image = acndCloneV1(m.raw)
	}
	return out
}

// acndCountsV1 holds REFUSED, DONE, CORRUPT and RETIRED step counts.
type acndCountsV1 [4]int

func (c acndCountsV1) String() string {
	return fmt.Sprintf("refused=%d done=%d corrupt=%d retired=%d", c[0], c[1], c[2], c[3])
}

// acndDiffV1 runs the cases natively and on the Go model and requires equal
// cells (record and tail) and equal (route, value) for every step. A refused
// step returns zero, and a one-step refusal leaves the native cell unchanged.
func acndDiffV1(t *testing.T, cases []acndCaseV1) ([]acndOutcomeV1, acndCountsV1) {
	t.Helper()
	got := acndRunNativeV1(t, cases)
	want := acndRunModelV1(t, cases)
	var counts acndCountsV1
	for index, item := range cases {
		if !bytes.Equal(want[index].image, got[index].image) {
			for offset := range want[index].image {
				if want[index].image[offset] != got[index].image[offset] {
					t.Fatalf("%s: cell byte %d native %#x, model %#x", item.name, offset,
						got[index].image[offset], want[index].image[offset])
				}
			}
		}
		for step, call := range item.steps {
			native := got[index].results[step]
			if native != want[index].results[step] {
				t.Fatalf("%s: step %d %s native %#x, model %#x", item.name, step,
					acndEntryNamesV1[call.entry], native, want[index].results[step])
			}
			if native[0] > acndRetiredV1 {
				t.Fatalf("%s: route %d", item.name, native[0])
			}
			counts[native[0]]++
			if native[0] == acndRefusedV1 && (native[1] != 0 ||
				(len(item.steps) == 1 && !bytes.Equal(item.image, got[index].image))) {
				t.Fatalf("%s: refusal returned a value or changed the cell", item.name)
			}
		}
	}
	return got, counts
}

// acndFlipCasesV1 derives 0x01 and 0x80 flips of every record byte (and of
// extra cell offsets) from one base case.
func acndFlipCasesV1(base acndCaseV1, extra ...int) []acndCaseV1 {
	var cases []acndCaseV1
	offsets := make([]int, 0, acndRecordV1+len(extra))
	for offset := 0; offset < acndRecordV1; offset++ {
		offsets = append(offsets, offset)
	}
	offsets = append(offsets, extra...)
	for _, offset := range offsets {
		for _, mask := range []byte{0x01, 0x80} {
			image := acndCloneV1(base.image)
			image[offset] ^= mask
			cases = append(cases, acndCaseV1{
				name:  fmt.Sprintf("%s flip %d^%#x", base.name, offset, mask),
				image: image,
				steps: base.steps,
			})
		}
	}
	return cases
}

// acndAddressCasesV1 are native-only address refusals of entry: unaligned,
// null and overflowing bases and ordinal 4096. The Go model takes no address.
func acndAddressCasesV1(base acndCaseV1) []acndCaseV1 {
	step := base.steps[0]
	var cases []acndCaseV1
	for _, address := range [][2]uint64{
		{acndArenaV1 + 8, 0}, {0, 0}, {^uint64(0) &^ 4095, 0}, {acndArenaV1, 4096},
		{acndArenaV1 - acndExtentV1, 1 << 32},
	} {
		raw := step
		raw.raw = true
		raw.args[0], raw.args[1] = address[0], address[1]
		cases = append(cases, acndCaseV1{
			name:  fmt.Sprintf("%s base %#x ordinal %d", base.name, address[0], address[1]),
			image: base.image,
			steps: []acndStepV1{raw},
		})
	}
	return cases
}
