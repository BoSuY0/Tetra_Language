//go:build linux && amd64

package execkernel

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// These fixtures run the unselected ActorSlot native Code in static ELF
// executables. Every data region is fixture-only RW memory on its own pages.
const (
	asnTestCodeV1    = uint64(0x401000)
	asnTestControlV1 = uint64(0x1000000)
	asnTestSlotV1    = uint64(0x1100000)
	asnTestLogV1     = uint64(0x1200000)
	asnTestStackV1   = uint64(0x1800000)
	asnTestResultsV1 = uint64(0x1900000)
)

type asnTestRegionV1 struct {
	base uint64
	data []byte
}

func asnTestPutV1(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:], value)
}

func asnTestGetV1(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset:])
}

func asnTestMagicV1(reg int) uint64 { return 0x6b17c0de00000000 + uint64(reg)<<8 }

var asnTestCalleeV1 = []int{3, tRBP, 12, 13, 14, 15}

// asnTestLinkV1 appends the ActorSlot Code after the driver and binds the
// driver's entry labels to it.
func asnTestLinkV1(t *testing.T, e *kernelTurnEmitterV2) []byte {
	t.Helper()
	slot, err := BuildActorSlotNativeCodeV1()
	if err != nil {
		t.Fatal(err)
	}
	e.align16()
	start := len(e.code)
	if e.labels == nil {
		e.labels = map[string]int{}
	}
	for name, offset := range map[string]uint32{
		"asn.lifecycle": slot.LifecycleCASOffset, "asn.retire": slot.RetireOffset,
		"asn.arm": slot.ArmOffset, "asn.park": slot.ParkOffset,
		"asn.notify": slot.NotifyOffset, "asn.clear": slot.ClearOffset,
		"asn.publish": slot.PublishOffset,
	} {
		e.labels[name] = start + int(offset)
	}
	e.code = append(e.code, slot.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// asnTestEpilogueV1 checks the callee-saved registers, RSP and DF, writes
// every dump region to stdout and exits 0; any mismatch exits 99.
func asnTestEpilogueV1(e *kernelTurnEmitterV2, dumps []asnTestRegionV1) {
	for _, reg := range asnTestCalleeV1 {
		e.imm64(tR11, asnTestMagicV1(reg))
		e.regOp(0x39, true, reg, tR11)
		e.jcc(ccNE, "failure")
	}
	e.imm64(tR11, asnTestControlV1)
	e.cmpRegMem(tRSP, tR11, 0)
	e.jcc(ccNE, "failure")
	e.emit(0x9c, 0x58) // pushfq; pop rax
	e.arith(4, false, tRAX, 0x400)
	e.jcc(ccNE, "failure")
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
}

func asnTestELFV1(t *testing.T, code []byte, data []asnTestRegionV1) []byte {
	t.Helper()
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags                uint32
		offset, base, nbytes uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	pages := map[uint64]bool{}
	for _, region := range data {
		for page := region.base &^ 4095; page < region.base+uint64(len(region.data)); page += 4096 {
			if pages[page] || page < 0x1000000 {
				t.Fatalf("fixture region %#x shares page %#x", region.base, page)
			}
			pages[page] = true
		}
		offset := ((len(image) + 4095) &^ 4095) + int(region.base&4095)
		image = append(image, make([]byte, offset-len(image)+len(region.data))...)
		copy(image[offset:], region.data)
		segments = append(segments,
			segment{6, uint64(offset), region.base, uint64(len(region.data))})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], asnTestCodeV1)
	binary.LittleEndian.PutUint64(image[32:40], 64)
	binary.LittleEndian.PutUint16(image[52:54], 64)
	binary.LittleEndian.PutUint16(image[54:56], 56)
	binary.LittleEndian.PutUint16(image[56:58], uint16(len(segments)))
	if 64+len(segments)*56 > 4096 {
		t.Fatal("fixture program headers exceed the first page")
	}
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

// asnTestExecV1 runs the image with stdout on a regular file, so each dump
// write completes in full, and splits the output into the dump regions.
func asnTestExecV1(
	t *testing.T, code []byte, data, dumps []asnTestRegionV1, timeout time.Duration,
) [][]byte {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "actor-slot")
	if err := os.WriteFile(path, asnTestELFV1(t, code, data), 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	var stderr bytes.Buffer
	command.Stdout, command.Stderr = stdout, &stderr
	if err := command.Run(); err != nil || stderr.Len() != 0 {
		t.Fatalf("native ActorSlot fixture: %v (timeout %v) stderr %q",
			err, ctx.Err(), stderr.String())
	}
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	var regions [][]byte
	for _, dump := range dumps {
		if len(out) < len(dump.data) {
			t.Fatal("native ActorSlot dump is short")
		}
		regions = append(regions, out[:len(dump.data)])
		out = out[len(dump.data):]
	}
	if len(out) != 0 {
		t.Fatal("native ActorSlot dump is long")
	}
	return regions
}

type asnTestStepV1 struct {
	entry string
	args  [6]uint64
}

// runActorSlotNativeStepsV1 calls each step in order from one thread and
// returns the dumped regions and each step's RAX and RDX.
func runActorSlotNativeStepsV1(
	t *testing.T, regions []asnTestRegionV1, steps []asnTestStepV1,
) ([][]byte, [][2]uint64) {
	t.Helper()
	e := &kernelTurnEmitterV2{}
	e.imm64(tR11, asnTestControlV1)
	e.store(tR11, 0, tRSP)
	for _, reg := range asnTestCalleeV1 {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	for index, step := range steps {
		for arg, reg := range []int{tRDI, tRSI, tRDX, tRCX, tR8, tR9} {
			e.imm64(reg, step.args[arg])
		}
		e.call(step.entry)
		e.imm64(tR11, asnTestResultsV1+uint64(index)*16)
		e.store(tR11, 0, tRAX)
		e.store(tR11, 8, tRDX)
	}
	results := asnTestRegionV1{asnTestResultsV1, make([]byte, 16*len(steps))}
	dumps := append(append([]asnTestRegionV1(nil), regions...), results)
	asnTestEpilogueV1(e, dumps)
	code := asnTestLinkV1(t, e)
	data := append([]asnTestRegionV1{{asnTestControlV1, make([]byte, 4096)}}, dumps...)
	out := asnTestExecV1(t, code, data, dumps, 10*time.Second)
	var got [][2]uint64
	for index := range steps {
		raw := out[len(out)-1]
		got = append(got, [2]uint64{asnTestGetV1(raw, index*16), asnTestGetV1(raw, index*16+8)})
	}
	return out[:len(out)-1], got
}

func TestActorSlotNativeV1LeafPreservesABIAndRefusesBadBase(t *testing.T) {
	slot := make([]byte, 4096)
	ready := uint64(1)<<16 | 2
	scheduled := uint64(1)<<16 | 0x13
	asnTestPutV1(slot, asnLifecycleV1, ready)
	asnTestPutV1(slot, asnWaiterV1, 5<<4)
	asnTestPutV1(slot, asnCompletionV1, 3<<8|1)
	asnTestPutV1(slot, asnGenerationV1, 7)
	base := asnTestSlotV1
	steps := []asnTestStepV1{
		{"asn.lifecycle", [6]uint64{0, ready, scheduled}},
		{"asn.lifecycle", [6]uint64{base + 8, ready, scheduled}},
		{"asn.lifecycle", [6]uint64{^uint64(0) &^ 63, ready, scheduled}},
		{"asn.lifecycle", [6]uint64{base, ready, scheduled}},
		{"asn.lifecycle", [6]uint64{base, ready, scheduled}},
		{"asn.arm", [6]uint64{base, 1}},
		{"asn.park", [6]uint64{base, 6<<4 | 1<<2 | 1}},
		{"asn.notify", [6]uint64{base, 6<<4 | 1<<2 | 2}},
		{"asn.clear", [6]uint64{base, 6<<4 | 1<<2 | 3}},
		{"asn.publish", [6]uint64{base, 7}},
		{"asn.publish", [6]uint64{base, 7}},
		{"asn.retire", [6]uint64{base, 7}},
	}
	out, results := runActorSlotNativeStepsV1(t,
		[]asnTestRegionV1{{asnTestSlotV1, slot}}, steps)
	want := [][2]uint64{
		{ActorSlotNativeRefusedV1, 0},
		{ActorSlotNativeRefusedV1, 0},
		{ActorSlotNativeRefusedV1, 0},
		{ActorSlotNativeAppliedV1, scheduled},
		{ActorSlotNativeLostV1, scheduled},
		{ActorSlotNativeAppliedV1, 6<<4 | 1<<2 | 1},
		{ActorSlotNativeAppliedV1, 6<<4 | 1<<2 | 2},
		{ActorSlotNativeAppliedV1, 6<<4 | 1<<2 | 3},
		{ActorSlotNativeAppliedV1, 6 << 4},
		{ActorSlotNativeAppliedV1, 3<<8 | 2},
		{ActorSlotNativeRefusedV1, 0},
		{ActorSlotNativeRefusedV1, 0},
	}
	for index := range want {
		if results[index] != want[index] {
			t.Fatalf("step %d = %#x, want %#x", index, results[index], want[index])
		}
	}
	if asnTestGetV1(out[0], asnLifecycleV1) != scheduled ||
		asnTestGetV1(out[0], asnWaiterV1) != 6<<4 ||
		asnTestGetV1(out[0], asnCompletionV1) != 3<<8|2 {
		t.Fatalf("slot words %#x %#x %#x", asnTestGetV1(out[0], asnLifecycleV1),
			asnTestGetV1(out[0], asnWaiterV1), asnTestGetV1(out[0], asnCompletionV1))
	}
}

// Race fixture control page.
const (
	asnRaceReadyV1   = 8
	asnRaceDoneV1    = 16
	asnRaceBadV1     = 24
	asnRaceWinsV1    = 64
	asnRaceLostV1    = 128
	asnRaceTornV1    = 192
	asnRaceRefusedV1 = 256
)

// runActorSlotNativeRaceV1 starts threads native clone threads on one slot.
// Each thread loops: it loads the lifecycle word and, for SCHEDULED(g) with
// g below target, CASes RUNNING(g+1, own worker); for RUNNING(g), it CASes
// SCHEDULED(g). Every winning CAS increments its step's log counter. Any
// word that is neither shape counts as torn and stops the thread.
func runActorSlotNativeRaceV1(t *testing.T, threads int, rounds uint64) [][]byte {
	t.Helper()
	target := rounds + 1
	slot := make([]byte, 4096)
	for offset := 16; offset < ActorSlotNativeSlotBytesV1; offset += 8 {
		asnTestPutV1(slot, offset, 0xa5a5a5a5a5a5a5a5^uint64(offset))
	}
	asnTestPutV1(slot, asnLifecycleV1, 1<<16|0x13)
	steps := 2 * rounds
	log := make([]byte, (steps*8+4095)&^4095)
	e := &kernelTurnEmitterV2{}
	e.imm64(tR11, asnTestControlV1)
	e.store(tR11, 0, tRSP)
	for index := 0; index < threads; index++ {
		e.imm32(12, uint32(index))
		e.imm32(tRAX, 56)
		e.imm32(tRDI, 0x50f00) // VM|FS|FILES|SIGHAND|THREAD|SYSVSEM
		e.imm64(tRSI, asnTestStackV1+uint64(index+1)*4096-64)
		e.imm32(tRDX, 0)
		e.imm32(tR10, 0)
		e.imm32(tR8, 0)
		e.emit(0x0f, 0x05)
		asnTest(e, tRAX)
		e.jcc(ccE, "thread")
		e.jcc(0x8c, "failure") // jl: clone failed
	}
	e.label("wait")
	e.emit(0xf3, 0x90) // pause
	e.imm64(tR11, asnTestControlV1)
	e.cmpMemImm(tR11, asnRaceDoneV1, int32(threads))
	e.jcc(ccNE, "wait")
	// The main thread only ever held magic in no callee-saved register;
	// load it so the shared epilogue checks RSP and DF.
	for _, reg := range asnTestCalleeV1 {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	dumps := []asnTestRegionV1{
		{asnTestControlV1, make([]byte, 4096)},
		{asnTestSlotV1, slot},
		{asnTestLogV1, log},
	}
	asnTestEpilogueV1(e, dumps)

	// Thread: R12 index, R13 own worker bits, R14 step; RBX, RBP and R15
	// hold magic that every call must preserve.
	e.label("thread")
	for _, reg := range []int{3, tRBP, 15} {
		e.imm64(reg, asnTestMagicV1(reg))
	}
	e.movRR(13, 12)
	e.arith(0, true, 13, 1)
	e.shift(4, 13, 9)
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, asnRaceReadyV1)
	e.label("barrier")
	e.emit(0xf3, 0x90)
	e.cmpMemImm(tR11, asnRaceReadyV1, int32(threads))
	e.jcc(ccNE, "barrier")
	e.label("loop")
	e.imm64(tR11, asnTestSlotV1)
	e.load(tRSI, tR11, asnLifecycleV1)
	e.movRR(tRAX, tRSI)
	e.arith(4, true, tRAX, 0xffff)
	e.arith(7, true, tRAX, 0x13)
	e.jcc(ccE, "scheduled")
	// RUNNING(g, worker 1..threads) with 2 <= g <= target.
	e.movRR(tRCX, tRAX)
	e.arith(4, true, tRCX, 0x1ff)
	e.arith(7, true, tRCX, 4)
	e.jcc(ccNE, "torn")
	e.movRR(tRCX, tRAX)
	e.shift(5, tRCX, 9)
	e.arith(5, true, tRCX, 1)
	e.arith(7, true, tRCX, int32(threads-1))
	e.jcc(ccA, "torn")
	e.movRR(14, tRSI)
	e.shift(5, 14, 16)
	e.arith(7, true, 14, 2)
	e.jcc(ccB, "torn")
	e.arith(7, true, 14, int32(target))
	e.jcc(ccA, "torn")
	e.shift(4, 14, 1)
	e.arith(5, true, 14, 3) // step 2g-3
	e.movRR(tRDX, tRSI)
	e.arith(4, true, tRDX, -0x10000)
	e.arith(1, true, tRDX, 0x13)
	e.jmp("try")
	e.label("scheduled")
	e.movRR(14, tRSI)
	e.shift(5, 14, 16)
	e.jcc(ccE, "torn")
	e.arith(7, true, 14, int32(target))
	e.jcc(ccA, "torn")
	e.jcc(ccE, "finish")
	e.movRR(tRDX, 14)
	e.arith(0, true, tRDX, 1)
	e.shift(4, tRDX, 16)
	asnOr(e, tRDX, 13)
	e.arith(1, true, tRDX, 4)
	e.shift(4, 14, 1)
	e.arith(5, true, 14, 2) // step 2g-2
	e.label("try")
	e.imm64(tRDI, asnTestSlotV1)
	e.call("asn.lifecycle")
	for _, reg := range []int{3, tRBP, 15} {
		e.imm64(tR11, asnTestMagicV1(reg))
		e.regOp(0x39, true, reg, tR11)
		e.jcc(ccNE, "bad")
	}
	e.movRR(tRCX, 12)
	e.shift(4, tRCX, 3)
	e.arith(0, true, tRCX, int32(asnTestControlV1))
	e.arith(7, false, tRAX, ActorSlotNativeAppliedV1)
	e.jcc(ccNE, "notwon")
	e.shift(4, 14, 3)
	e.imm64(tR11, asnTestLogV1)
	e.regOp(0x01, true, 14, tR11) // add r14,r11
	e.lockInc(14, 0)
	e.lockInc(tRCX, asnRaceWinsV1)
	e.jmp("loop")
	e.label("notwon")
	e.arith(7, false, tRAX, ActorSlotNativeLostV1)
	e.jcc(ccNE, "refused")
	e.lockInc(tRCX, asnRaceLostV1)
	e.jmp("loop")
	e.label("refused")
	e.lockInc(tRCX, asnRaceRefusedV1)
	e.jmp("finish")
	e.label("torn")
	e.movRR(tRCX, 12)
	e.shift(4, tRCX, 3)
	e.arith(0, true, tRCX, int32(asnTestControlV1))
	e.lockInc(tRCX, asnRaceTornV1)
	e.jmp("finish")
	e.label("bad")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, asnRaceBadV1)
	e.label("finish")
	e.imm64(tR11, asnTestControlV1)
	e.lockInc(tR11, asnRaceDoneV1)
	e.imm32(tRAX, 60) // exit this thread only
	e.imm32(tRDI, 0)
	e.emit(0x0f, 0x05, 0x0f, 0x0b)
	code := asnTestLinkV1(t, e)
	data := append(dumps, asnTestRegionV1{asnTestStackV1, make([]byte, threads*4096)})
	return asnTestExecV1(t, code, data, dumps, 120*time.Second)
}

func TestActorSlotNativeV1RaceHasOneWinner(t *testing.T) {
	for _, threads := range []int{4, 8} {
		const rounds = 20_000
		out := runActorSlotNativeRaceV1(t, threads, rounds)
		control, slot, log := out[0], out[1], out[2]
		var wins, lost uint64
		for index := 0; index < threads; index++ {
			wins += asnTestGetV1(control, asnRaceWinsV1+index*8)
			lost += asnTestGetV1(control, asnRaceLostV1+index*8)
			if torn := asnTestGetV1(control, asnRaceTornV1+index*8); torn != 0 {
				t.Fatalf("%d threads: thread %d observed %d torn words", threads, index, torn)
			}
			if refused := asnTestGetV1(control, asnRaceRefusedV1+index*8); refused != 0 {
				t.Fatalf("%d threads: thread %d was refused %d times", threads, index, refused)
			}
		}
		if bad := asnTestGetV1(control, asnRaceBadV1); bad != 0 {
			t.Fatalf("%d threads: %d calls clobbered a callee-saved register", threads, bad)
		}
		if wins != 2*rounds {
			t.Fatalf("%d threads: %d winning CASes, want %d", threads, wins, 2*rounds)
		}
		for step := 0; step < 2*rounds; step++ {
			if count := asnTestGetV1(log, step*8); count != 1 {
				t.Fatalf("%d threads: step %d has %d winners", threads, step, count)
			}
		}
		if word := asnTestGetV1(slot, asnLifecycleV1); word != (rounds+1)<<16|0x13 {
			t.Fatalf("%d threads: final lifecycle word %#x", threads, word)
		}
		for offset := 16; offset < ActorSlotNativeSlotBytesV1; offset += 8 {
			if asnTestGetV1(slot, offset) != 0xa5a5a5a5a5a5a5a5^uint64(offset) {
				t.Fatalf("%d threads: slot quadword %d changed", threads, offset)
			}
		}
		t.Logf("ActorSlot race: threads=%d rounds=%d CAS_steps=%d winners=%d lost=%d torn=0",
			threads, rounds, 2*rounds, wins, lost)
	}
}
