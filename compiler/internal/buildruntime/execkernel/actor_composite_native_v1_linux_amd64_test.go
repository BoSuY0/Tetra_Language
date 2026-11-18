//go:build linux && amd64

package execkernel

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Fixture placement for the composite Code. The record region covers only the
// pages of the one record under test.
const (
	compositeTestDescV1    = uint64(0x0d000000)
	compositeTestMessageV1 = uint64(0x0e000000)
	compositeTestControlV1 = uint64(0x0f000000)
	compositeTestMappingV1 = uint64(0x10000000)
	compositeTestSnapsV1   = uint64(0x50000000)
)

const (
	compositeTestStoreV1 = -1
	compositeTestInitV1  = iota
	compositeTestArmV1
	compositeTestClaimV1
	compositeTestFinishV1
	compositeTestReserveV1
	compositeTestRollbackV1
	compositeTestStateV1
)

type compositeTestStepV1 struct {
	op   int
	args [5]uint64
}

type compositeTestRunV1 struct {
	results [][2]uint64
	rows    [][]byte
}

func compositeTestRecordV1(ordinal uint64) uint64 {
	return compositeTestMappingV1 + ordinal*896
}

// runKernelCompositeNativeV1 executes the composite Code from a static ELF on
// one record. After every call it checks RBX, RBP, R12..R15, RSP and DF, saves
// RAX/RDX and snapshots the 896-byte record.
func runKernelCompositeNativeV1(
	t *testing.T, ordinal uint64, row []byte, descriptors []byte,
	steps []compositeTestStepV1,
) compositeTestRunV1 {
	t.Helper()
	composite, err := BuildKernelActorCompositeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	if len(row) != 896 || len(steps) == 0 || len(steps) > 200 {
		t.Fatal("composite fixture shape is invalid")
	}
	entries := map[int]uint32{
		compositeTestInitV1:     composite.JoinInitOffset,
		compositeTestArmV1:      composite.JoinArmOffset,
		compositeTestClaimV1:    composite.JoinClaimOffset,
		compositeTestFinishV1:   composite.JoinFinishOffset,
		compositeTestReserveV1:  composite.OwnedReserveOffset,
		compositeTestRollbackV1: composite.OwnedRollbackOffset,
		compositeTestStateV1:    composite.OwnedStateOffset,
	}
	record := compositeTestRecordV1(ordinal)
	callee := []int{3, tRBP, 12, 13, 14, 15}
	magic := func(reg int) uint64 { return 0x3c17c0de00000000 + uint64(reg)<<8 }
	e := &kernelTurnEmitterV2{}
	e.imm64(tR11, compositeTestControlV1)
	e.store(tR11, 0, tRSP)
	for index, step := range steps {
		if step.op == compositeTestStoreV1 {
			e.imm64(tR11, step.args[0])
			e.imm64(tRAX, step.args[1])
			e.store(tR11, 0, tRAX)
		} else {
			if _, ok := entries[step.op]; !ok {
				t.Fatalf("unknown composite step %d", step.op)
			}
			for _, reg := range callee {
				e.imm64(reg, magic(reg))
			}
			for arg, reg := range []int{tRDI, tRSI, tRDX, tRCX, tR8} {
				e.imm64(reg, step.args[arg])
			}
			e.imm64(tR9, 0x9999999999999999)
			e.call("entry_" + string(rune('a'+step.op)))
			e.imm64(tR11, compositeTestControlV1+64+uint64(index)*16)
			e.store(tR11, 0, tRAX)
			e.store(tR11, 8, tRDX)
			for _, reg := range callee {
				e.imm64(tR11, magic(reg))
				e.regOp(0x39, true, reg, tR11)
				e.jcc(ccNE, "failure")
			}
			e.imm64(tR11, compositeTestControlV1)
			e.cmpRegMem(tRSP, tR11, 0)
			e.jcc(ccNE, "failure")
			e.emit(0x9c, 0x58) // pushfq; pop rax
			e.arith(4, false, tRAX, 0x400)
			e.jcc(ccNE, "failure")
		}
		// Snapshot the record: rep movsb with RSI=record, RDI=snapshot.
		e.imm64(tRSI, record)
		e.imm64(tRDI, compositeTestSnapsV1+uint64(index)*896)
		e.imm32(tRCX, 896)
		e.emit(0xf3, 0xa4)
	}
	snaps := make([]byte, 896*len(steps))
	results := make([]byte, 16*len(steps))
	dumps := []turnTestRegionV2{
		{compositeTestSnapsV1, snaps}, {compositeTestControlV1 + 64, results},
	}
	for _, dump := range dumps {
		e.imm32(tRAX, 1)
		e.imm32(tRDI, 1)
		e.imm64(tRSI, dump.base)
		e.imm32(tRDX, uint32(len(dump.data)))
		e.emit(0x0f, 0x05)
		e.imm64(tR11, uint64(len(dump.data)))
		e.regOp(0x39, true, tRAX, tR11)
		e.jcc(ccNE, "failure")
	}
	e.imm32(tRAX, 231)
	e.imm32(tRDI, 0)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.label("failure")
	e.imm32(tRAX, 231)
	e.imm32(tRDI, 99)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	e.align16()
	start := len(e.code)
	for op, offset := range entries {
		e.labels["entry_"+string(rune('a'+op))] = start + int(offset)
	}
	e.code = append(e.code, composite.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	page := record &^ 4095
	recordPages := make([]byte, ((record+896+4095)&^4095)-page)
	copy(recordPages[record-page:], row)
	if len(descriptors) == 0 {
		descriptors = make([]byte, 80)
	}
	data := []turnTestRegionV2{
		{compositeTestControlV1, make([]byte, 4096)},
		{compositeTestDescV1, append([]byte(nil), descriptors...)},
		{page, recordPages},
		{compositeTestSnapsV1, make([]byte, len(snaps))},
	}
	image := turnTestELFV2(t, code, data, turnTestRegionV2{compositeTestMessageV1, []byte{0}})
	path := filepath.Join(t.TempDir(), "composite")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, path)
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("native composite fixture: %v (stderr %q, timeout %v)", err,
			stderr.Bytes(), ctx.Err())
	}
	out := stdout.Bytes()
	if len(out) != len(snaps)+len(results) || stderr.Len() != 0 {
		t.Fatalf("native composite dump %d bytes, stderr %q", len(out), stderr.Bytes())
	}
	run := compositeTestRunV1{}
	for index := range steps {
		run.rows = append(run.rows, append([]byte(nil), out[index*896:(index+1)*896]...))
		at := len(snaps) + index*16
		run.results = append(run.results, [2]uint64{
			binary.LittleEndian.Uint64(out[at:]), binary.LittleEndian.Uint64(out[at+8:]),
		})
	}
	return run
}

func compositeTestCallV1(op int, ordinal uint64, args ...uint64) compositeTestStepV1 {
	step := compositeTestStepV1{op: op}
	step.args[0], step.args[1] = compositeTestMappingV1, ordinal
	copy(step.args[2:], args)
	return step
}

func compositeTestWordV1(row []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(row[offset:])
}

func compositeTestRequireV1(
	t *testing.T, run compositeTestRunV1, index int, route, value uint64,
) {
	t.Helper()
	if got := run.results[index]; got != [2]uint64{route, value} {
		t.Fatalf("step %d returned %#x/%#x, want %#x/%#x", index, got[0], got[1],
			route, value)
	}
}

func compositeTestUnchangedV1(t *testing.T, before, after []byte, index int) {
	t.Helper()
	if !bytes.Equal(before, after) {
		t.Fatalf("refused step %d changed the record", index)
	}
}

func TestKernelActorCompositeNativeV1JoinLifecycle(t *testing.T) {
	const ordinal = 4095
	record := compositeTestRecordV1(ordinal)
	epoch := uint64(0x123456)
	idle := epoch << 8
	descriptors := make([]byte, 3*80)
	for word, value := range []uint64{
		0x7000, 9, epoch, 1_000_000, 0x8000, 3, 0x42, 0x9000, 24,
		KernelActorJoinArmRecoverableV1,
	} {
		binary.LittleEndian.PutUint64(descriptors[word*8:], value)
	}
	copy(descriptors[80:160], descriptors[:80])
	binary.LittleEndian.PutUint64(descriptors[80+72:], 4) // unknown flag bit
	copy(descriptors[160:240], descriptors[:80])
	binary.LittleEndian.PutUint64(descriptors[160+72:], KernelActorJoinArmTerminalV1)
	row := make([]byte, 896)
	binary.LittleEndian.PutUint64(row[360:], idle)
	steps := []compositeTestStepV1{
		compositeTestCallV1(compositeTestInitV1, ordinal),
		compositeTestCallV1(compositeTestInitV1, ordinal),
		compositeTestCallV1(compositeTestArmV1, ordinal, compositeTestDescV1+80),
		compositeTestCallV1(compositeTestArmV1, ordinal, compositeTestDescV1+160),
		compositeTestCallV1(compositeTestArmV1, 4096, compositeTestDescV1),
		{op: compositeTestArmV1, args: [5]uint64{compositeTestMappingV1 + 8, ordinal,
			compositeTestDescV1}},
		compositeTestCallV1(compositeTestArmV1, ordinal, compositeTestDescV1),
		compositeTestCallV1(compositeTestClaimV1, ordinal, idle|0x08|0x10),
		{op: compositeTestStoreV1, args: [5]uint64{record + 360, idle | 3<<3}},
		compositeTestCallV1(compositeTestFinishV1, ordinal, idle|3<<3),
		compositeTestCallV1(compositeTestClaimV1, ordinal, idle|3<<3),
		compositeTestCallV1(compositeTestClaimV1, ordinal, idle|3<<3),
		compositeTestCallV1(compositeTestFinishV1, ordinal, idle|7<<3),
		compositeTestCallV1(compositeTestFinishV1, ordinal, idle|7<<3),
	}
	run := runKernelCompositeNativeV1(t, ordinal, row, descriptors, steps)
	compositeTestRequireV1(t, run, 0, KernelActorCompositeDoneV1, 1)
	for _, index := range []int{1, 2, 3, 4, 5} {
		compositeTestRequireV1(t, run, index, KernelActorCompositeRefusedV1, 0)
		compositeTestUnchangedV1(t, run.rows[0], run.rows[index], index)
	}
	compositeTestRequireV1(t, run, 6, KernelActorCompositeDoneV1, 2)
	armed := run.rows[6]
	if compositeTestWordV1(armed, 360) != idle|0x08 || compositeTestWordV1(armed, 512) != 2 {
		t.Fatalf("armed completion %#x generation %d", compositeTestWordV1(armed, 360),
			compositeTestWordV1(armed, 512))
	}
	if !bytes.Equal(armed[520:592], descriptors[:72]) ||
		!bytes.Equal(armed[592:640], make([]byte, 48)) {
		t.Fatal("armed payload differs from the descriptor or reserved bytes are dirty")
	}
	compositeTestRequireV1(t, run, 7, KernelActorCompositeRefusedV1, 0)
	compositeTestRequireV1(t, run, 9, KernelActorCompositeRefusedV1, 0)
	compositeTestRequireV1(t, run, 10, KernelActorCompositeDoneV1, idle|7<<3)
	compositeTestRequireV1(t, run, 11, KernelActorCompositeRefusedV1, 0)
	compositeTestUnchangedV1(t, run.rows[10], run.rows[11], 11)
	compositeTestRequireV1(t, run, 12, KernelActorCompositeDoneV1, 1)
	compositeTestRequireV1(t, run, 13, KernelActorCompositeRefusedV1, 0)
	final := run.rows[13]
	if compositeTestWordV1(final, 360) != idle || compositeTestWordV1(final, 512) != 2 ||
		!bytes.Equal(final[520:640], make([]byte, 120)) {
		t.Fatal("cleanup did not publish IDLE over a zero payload with the generation kept")
	}
	if !bytes.Equal(final[:360], row[:360]) || !bytes.Equal(final[368:512], row[368:512]) ||
		!bytes.Equal(final[640:], row[640:]) {
		t.Fatal("join Code wrote outside its two authorities")
	}
}

func TestKernelActorCompositeNativeV1OwnedLifecycle(t *testing.T) {
	const ordinal = 0
	record := compositeTestRecordV1(ordinal)
	owned := func(state, epoch uint64) uint64 { return epoch<<8 | state }
	row := make([]byte, 896)
	maxEpoch := uint64(1)<<56 - 1
	steps := []compositeTestStepV1{
		compositeTestCallV1(compositeTestReserveV1, ordinal, 1, 77),
		compositeTestCallV1(compositeTestReserveV1, ordinal, 1, 78),
		compositeTestCallV1(compositeTestStateV1, ordinal, 6, 0, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 6, 7, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 7, 8, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 8, 10, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 8, 9, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 9, 11, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 11, 13, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 13, 14, 1),
		compositeTestCallV1(compositeTestStateV1, ordinal, 14, 0, 1),
		{op: compositeTestStoreV1, args: [5]uint64{record + 640, owned(0, 1)}},
		{op: compositeTestStoreV1, args: [5]uint64{record + 648, 0}},
		compositeTestCallV1(compositeTestReserveV1, ordinal, 0, 5),
		compositeTestCallV1(compositeTestRollbackV1, ordinal, 1),
		compositeTestCallV1(compositeTestRollbackV1, ordinal, 0),
		{op: compositeTestStoreV1, args: [5]uint64{record + 640, owned(0, maxEpoch)}},
		compositeTestCallV1(compositeTestReserveV1, ordinal, 1, 9),
		compositeTestCallV1(compositeTestStateV1, ordinal, 1, 2, maxEpoch+1),
	}
	run := runKernelCompositeNativeV1(t, ordinal, row, nil, steps)
	compositeTestRequireV1(t, run, 0, KernelActorCompositeDoneV1, owned(6, 1))
	if compositeTestWordV1(run.rows[0], 648) != 77 {
		t.Fatal("reserve did not store the Task generation")
	}
	for _, index := range []int{1, 2, 5} {
		compositeTestRequireV1(t, run, index, KernelActorCompositeRefusedV1, 0)
	}
	want := []uint64{0, 0, 0, owned(7, 1), owned(8, 1), 0, owned(9, 1), owned(11, 1),
		owned(13, 1), owned(14, 1)}
	for index := 3; index <= 9; index++ {
		if index != 5 {
			compositeTestRequireV1(t, run, index, KernelActorCompositeDoneV1, want[index])
		}
	}
	compositeTestRequireV1(t, run, 10, KernelActorCompositeRefusedV1, 0)
	compositeTestRequireV1(t, run, 13, KernelActorCompositeDoneV1, owned(1, 2))
	compositeTestRequireV1(t, run, 14, KernelActorCompositeRefusedV1, 0)
	compositeTestRequireV1(t, run, 15, KernelActorCompositeDoneV1, owned(0, 2))
	if !bytes.Equal(run.rows[15][648:896], make([]byte, 248)) {
		t.Fatal("rollback left owned payload bytes")
	}
	compositeTestRequireV1(t, run, 17, KernelActorCompositeRetiredV1, owned(15, maxEpoch))
	compositeTestRequireV1(t, run, 18, KernelActorCompositeRefusedV1, 0)
	if !bytes.Equal(run.rows[18][:640], row[:640]) {
		t.Fatal("owned-region Code wrote outside its component")
	}
	if maxEpoch != math.MaxUint64>>8 {
		t.Fatal("owned epoch bound changed")
	}
}
