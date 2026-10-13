//go:build linux && amd64

package execkernel

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/runtimeabi"
)

// Fixed fixture placement. Every region owns whole pages, so each one is an
// independent RW PT_LOAD and no fixture byte aliases another.
const (
	turnTestCodeV2    = uint64(0x401000)
	turnTestMessageV2 = uint64(0x0e000000)
	turnTestControlV2 = uint64(0x0f000000)
	turnTestMappingV2 = uint64(0x10000000)
	turnTestArenaV2   = uint64(0x20000000)
	turnTestWorkerV2  = uint64(0x30000000)
	turnTestStackV2   = uint64(0x40000000)
	turnTestFrameV2   = turnTestStackV2 + kernelActorStackBytesV2/2
	turnTestSlotGenV2 = uint64(1)<<52 + 17
	turnTestEntryV2   = 0x1400
)

const (
	turnTestPublishV2 = 1
	turnTestClaimV2   = 2
	turnTestStoreV2   = 3
)

type turnTestRegionV2 struct {
	base uint64
	data []byte
}

type turnTestStepV2 struct {
	op   int
	args [7]uint64
}

type turnTestRunV2 struct {
	status  int
	results [][2]uint64
	regions [][]byte
}

func turnTestPutV2(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:offset+8], value)
}

func turnTestGetV2(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset : offset+8])
}

func turnTestControlWordV2(state runtimeabi.ActivationTicketStateV1, generation uint32) uint64 {
	return uint64(generation)<<32 | uint64(state)<<16 | uint64(runtimeabi.TicketKindActivationV1)
}

// runKernelTurnNativeV2 executes the constructor Code from a static ELF. The
// driver performs the steps, checks the SysV callee-saved registers, RSP and
// DF, then writes every region and the step results to stdout. The turn FATAL
// rel32 is bound to the exact P68 FATAL role, which exits 70 on stderr.
func runKernelTurnNativeV2(
	t *testing.T, regions []turnTestRegionV2, steps []turnTestStepV2,
) turnTestRunV2 {
	t.Helper()
	turn, err := BuildKernelActorTurnCodeV2()
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) == 0 || len(steps) > 64 {
		t.Fatal("fixture step count is outside the control page")
	}
	callee := []int{3, tRBP, 12, 13, 14, 15}
	magic := func(reg int) uint64 { return 0x5a17c0de00000000 + uint64(reg)<<8 }
	e := &kernelTurnEmitterV2{}
	e.imm64(tR11, turnTestControlV2)
	e.store(tR11, 0, tRSP)
	for _, reg := range callee {
		e.imm64(reg, magic(reg))
	}
	for index, step := range steps {
		switch step.op {
		case turnTestPublishV2, turnTestClaimV2:
			if step.op == turnTestClaimV2 {
				e.arith(5, true, tRSP, 8)
				e.imm64(tRAX, step.args[6])
				e.emit(0x50) // the seventh SysV argument
			}
			for arg, reg := range []int{tRDI, tRSI, tRDX, tRCX, tR8, tR9} {
				e.imm64(reg, step.args[arg])
			}
			if step.op == turnTestPublishV2 {
				e.call("publish")
			} else {
				e.call("claim")
				e.arith(0, true, tRSP, 16)
			}
			e.imm64(tR11, turnTestControlV2+64+uint64(index)*16)
			e.store(tR11, 0, tRAX)
			e.store(tR11, 8, tRDX)
		case turnTestStoreV2:
			e.imm64(tR11, step.args[0])
			e.imm64(tRAX, step.args[1])
			e.store(tR11, 0, tRAX)
		default:
			t.Fatalf("unknown fixture step %d", step.op)
		}
	}
	for _, reg := range callee {
		e.imm64(tR11, magic(reg))
		e.regOp(0x39, true, reg, tR11)
		e.jcc(ccNE, "failure")
	}
	e.imm64(tR11, turnTestControlV2)
	e.cmpRegMem(tRSP, tR11, 0)
	e.jcc(ccNE, "failure")
	e.emit(0x9c, 0x58) // pushfq; pop rax
	e.arith(4, false, tRAX, 0x400)
	e.jcc(ccNE, "failure")
	dumps := append([]turnTestRegionV2(nil), regions...)
	dumps = append(dumps, turnTestRegionV2{turnTestControlV2 + 64, make([]byte, 16*len(steps))})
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
	turnStart := len(e.code)
	e.label("publish")
	e.labels["claim"] = turnStart + int(turn.ClaimOffset)
	e.code = append(e.code, turn.Code...)
	e.align16()
	fatalStart := len(e.code)
	fatal, err := actorprogramrt.BuildFatalV2(turnTestCodeV2+uint64(fatalStart), turnTestMessageV2)
	if err != nil {
		t.Fatal(err)
	}
	e.code = append(e.code, fatal.Code...)
	code, err := e.finish()
	if err != nil {
		t.Fatal(err)
	}
	at := turnStart + int(turn.FatalRel32)
	binary.LittleEndian.PutUint32(code[at:], uint32(int32(fatalStart-(at+4))))
	data := append([]turnTestRegionV2{{turnTestControlV2, make([]byte, 4096)}}, regions...)
	image := turnTestELFV2(t, code, data, turnTestRegionV2{turnTestMessageV2, fatal.Message})
	path := filepath.Join(t.TempDir(), "turn")
	if err := os.WriteFile(path, image, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, path)
	command.Stdout, command.Stderr = &stdout, &stderr
	run := turnTestRunV2{}
	if err := command.Run(); err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok || ctx.Err() != nil {
			t.Fatalf("native turn fixture: %v (timeout %v)", err, ctx.Err())
		}
		run.status = exit.ExitCode()
	}
	switch run.status {
	case 0:
		if stderr.Len() != 0 {
			t.Fatalf("successful native turn wrote stderr %q", stderr.Bytes())
		}
	case 70:
		if stdout.Len() != 0 || !bytes.Equal(stderr.Bytes(), fatal.Message) {
			t.Fatalf("FATAL output stdout=%d stderr=%q", stdout.Len(), stderr.Bytes())
		}
		return run
	default:
		t.Fatalf("native turn fixture exited %d, stderr %q", run.status, stderr.Bytes())
	}
	out := stdout.Bytes()
	for _, dump := range dumps {
		if len(out) < len(dump.data) {
			t.Fatal("native turn fixture dump is short")
		}
		run.regions = append(run.regions, append([]byte(nil), out[:len(dump.data)]...))
		out = out[len(dump.data):]
	}
	if len(out) != 0 {
		t.Fatal("native turn fixture dump is long")
	}
	results := run.regions[len(run.regions)-1]
	run.regions = run.regions[:len(run.regions)-1]
	for index := range steps {
		run.results = append(run.results, [2]uint64{
			turnTestGetV2(results, index*16), turnTestGetV2(results, index*16+8),
		})
	}
	return run
}

func turnTestELFV2(
	t *testing.T, code []byte, data []turnTestRegionV2, message turnTestRegionV2,
) []byte {
	t.Helper()
	image := make([]byte, 4096+len(code))
	copy(image[4096:], code)
	type segment struct {
		flags                uint32
		offset, base, nbytes uint64
	}
	segments := []segment{{5, 0, 0x400000, uint64(len(image))}}
	pages := map[uint64]bool{}
	for index, region := range append(append([]turnTestRegionV2(nil), data...), message) {
		for page := region.base &^ 4095; page < region.base+uint64(len(region.data)); page += 4096 {
			if pages[page] || page < 0x1000000 {
				t.Fatalf("fixture region %#x shares page %#x", region.base, page)
			}
			pages[page] = true
		}
		offset := ((len(image) + 4095) &^ 4095) + int(region.base&4095)
		image = append(image, make([]byte, offset-len(image)+len(region.data))...)
		copy(image[offset:], region.data)
		flags := uint32(6) // fixture-only RW data, never executable
		if index == len(data) {
			flags = 4
		}
		segments = append(segments,
			segment{flags, uint64(offset), region.base, uint64(len(region.data))})
	}
	copy(image[:16], []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:18], 2)
	binary.LittleEndian.PutUint16(image[18:20], 62)
	binary.LittleEndian.PutUint32(image[20:24], 1)
	binary.LittleEndian.PutUint64(image[24:32], turnTestCodeV2)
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

// turnTestWorldV2 is one Actor slot, its activation ticket, the workers and
// the page of the normal stack that holds a saved context frame.
type turnTestWorldV2 struct {
	ordinal uint64
	slot    []byte
	ticket  []byte
	workers [][]byte
	frame   []byte
}

func newTurnTestWorldV2(
	ordinal, low16, generation uint64, ticket uint32, physical ...uint64,
) *turnTestWorldV2 {
	w := &turnTestWorldV2{
		ordinal: ordinal, slot: make([]byte, 896), ticket: make([]byte, 192),
		frame: make([]byte, 4096),
	}
	n := ordinal + 1
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{0, turnTestSlotGenV2}, {8, generation<<16 | low16}, {24, turnTestStackV2},
		{32, kernelActorStackBytesV2}, {176, uint64(ticket)<<32 | n}, {200, n << 32},
		{216, turnTestEntryV2}, {464, 3<<32 | 4}, {472, 5<<32 | 6},
	} {
		turnTestPutV2(w.slot, field.offset, field.value)
	}
	turnTestPutV2(w.ticket, 0, turnTestControlWordV2(runtimeabi.ActivationTicketDormantV1, ticket))
	turnTestPutV2(w.ticket, 16, 3<<32|4)
	turnTestPutV2(w.ticket, 24, turnTestSlotGenV2)
	digest := runtimeabi.ActivationDescriptorDigestBytesV1()
	copy(w.ticket[32:64], digest[:])
	turnTestPutV2(w.ticket, 168, uint64(ticket)<<32)
	for index, id := range physical {
		worker := make([]byte, 192)
		turnTestPutV2(worker, 0, w.workerAddress(index))
		turnTestPutV2(worker, 24, id)
		turnTestPutV2(worker, 136, 5) // HandoffEpoch
		turnTestPutV2(worker, 176, 0x7000_0000_0000+id*64)
		w.workers = append(w.workers, worker)
	}
	return w
}

func (w *turnTestWorldV2) clone() *turnTestWorldV2 {
	c := &turnTestWorldV2{
		ordinal: w.ordinal, slot: append([]byte(nil), w.slot...),
		ticket: append([]byte(nil), w.ticket...), frame: append([]byte(nil), w.frame...),
	}
	for _, worker := range w.workers {
		c.workers = append(c.workers, append([]byte(nil), worker...))
	}
	return c
}

func (w *turnTestWorldV2) slotAddress() uint64   { return turnTestMappingV2 + w.ordinal*896 }
func (w *turnTestWorldV2) ticketAddress() uint64 { return turnTestArenaV2 + w.ordinal*192 }
func (w *turnTestWorldV2) handle() uint64        { return turnTestGetV2(w.slot, 176) }
func (w *turnTestWorldV2) generation() uint64    { return turnTestGetV2(w.slot, 8) >> 16 }

func (w *turnTestWorldV2) workerAddress(index int) uint64 {
	return turnTestWorkerV2 + uint64(index)*0x1000
}

func (w *turnTestWorldV2) regions() []turnTestRegionV2 {
	regions := []turnTestRegionV2{
		{w.slotAddress(), w.slot}, {w.ticketAddress(), w.ticket}, {turnTestFrameV2, w.frame},
	}
	for index, worker := range w.workers {
		regions = append(regions, turnTestRegionV2{w.workerAddress(index), worker})
	}
	return regions
}

func (w *turnTestWorldV2) setLow16(low16 uint64) {
	turnTestPutV2(w.slot, 8, w.generation()<<16|low16)
}

// resumable records a saved context for the current lifecycle generation,
// as a handoff does before it republishes the Actor.
func (w *turnTestWorldV2) resumable(rip uint64) {
	turnTestPutV2(w.slot, 16, turnTestFrameV2)
	turnTestPutV2(w.slot, 448, w.generation())
	turnTestPutV2(w.slot, 264, 1)
	turnTestPutV2(w.frame, 40, rip)
}

// publish applies the exact Go-model publication of the current ticket.
func (w *turnTestWorldV2) publish(low16, kind, flags, sequence uint64) {
	g := w.handle() >> 32
	w.setLow16(low16)
	turnTestPutV2(w.slot, 432, sequence)
	binary.LittleEndian.PutUint32(w.slot[440:], 0)
	binary.LittleEndian.PutUint32(w.slot[444:], uint32(kind))
	turnTestPutV2(w.ticket, 0, turnTestControlWordV2(runtimeabi.ActivationTicketPublishedV1,
		uint32(g)))
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{64, kernelActorDescriptorHdrV2}, {72, w.slotAddress()}, {80, turnTestSlotGenV2},
		{88, w.generation()}, {96, w.handle()}, {104, 0},
		{112, uint64(binary.LittleEndian.Uint32(w.slot[216:]))<<32 | flags}, {120, g},
	} {
		turnTestPutV2(w.ticket, field.offset, field.value)
	}
}

// consume applies the PUBLISHED to CLAIMED step and the RUNNING-side CAS.
func (w *turnTestWorldV2) consume(target uint64) {
	g := uint32(w.handle() >> 32)
	turnTestPutV2(w.ticket, 0, turnTestControlWordV2(runtimeabi.ActivationTicketClaimedV1, g))
	binary.LittleEndian.PutUint32(w.slot[440:], 0)
	binary.LittleEndian.PutUint32(w.slot[444:], 0)
	turnTestPutV2(w.slot, 8, (w.generation()+1)<<16|target)
}

// recycle completes a CLAIMED ticket to DORMANT(g+1).
func (w *turnTestWorldV2) recycle() {
	g := uint32(w.handle() >> 32)
	copy(w.ticket[64:160], make([]byte, 96))
	turnTestPutV2(w.ticket, 168, uint64(g+1)<<32)
	turnTestPutV2(w.ticket, 0, turnTestControlWordV2(runtimeabi.ActivationTicketDormantV1, g+1))
	turnTestPutV2(w.slot, 176, uint64(g+1)<<32|(w.ordinal+1))
}

func (w *turnTestWorldV2) running(worker int, run uint64) {
	turnTestPutV2(w.slot, 256, 0)
	turnTestPutV2(w.slot, 272, run)
	turnTestPutV2(w.workers[worker], 40, w.slotAddress())
}

func (w *turnTestWorldV2) cleanupHandoff(worker int) {
	turnTestPutV2(w.workers[worker], 112, w.slotAddress())
	turnTestPutV2(w.workers[worker], 120, turnTestGetV2(w.slot, 8))
	binary.LittleEndian.PutUint32(w.workers[worker][128:], 4)
	turnTestPutV2(w.workers[worker], 136, turnTestGetV2(w.workers[worker], 136)+1)
}

func (w *turnTestWorldV2) publishStep(source, kind, sequence, worker uint64) turnTestStepV2 {
	return turnTestStepV2{op: turnTestPublishV2, args: [7]uint64{
		turnTestMappingV2, turnTestArenaV2, w.ordinal, sequence, source | kind<<8, worker,
	}}
}

func (w *turnTestWorldV2) claimStep(worker int, kind, run, ready uint64) turnTestStepV2 {
	return turnTestStepV2{op: turnTestClaimV2, args: [7]uint64{
		w.workerAddress(worker), w.handle(), turnTestMappingV2, turnTestArenaV2, kind, run, ready,
	}}
}

func (w *turnTestWorldV2) storeStep(address, value uint64) turnTestStepV2 {
	return turnTestStepV2{op: turnTestStoreV2, args: [7]uint64{address, value}}
}

func requireTurnWorldV2(t *testing.T, run turnTestRunV2, want *turnTestWorldV2) {
	t.Helper()
	if run.status != 0 {
		t.Fatalf("native turn exited %d", run.status)
	}
	for index, region := range want.regions() {
		got := run.regions[index]
		for offset := 0; offset < len(region.data); offset += 8 {
			a, b := turnTestGetV2(got, offset), turnTestGetV2(region.data, offset)
			if a != b {
				t.Fatalf("region %#x offset %d = %#x, want %#x", region.base, offset, a, b)
			}
		}
	}
}

func requireTurnResultsV2(t *testing.T, run turnTestRunV2, want ...[2]uint64) {
	t.Helper()
	if len(run.results) != len(want) {
		t.Fatalf("results %d, want %d", len(run.results), len(want))
	}
	for index := range want {
		if run.results[index] != want[index] {
			t.Fatalf("step %d returned %#x, want %#x", index, run.results[index], want[index])
		}
	}
}

func TestKernelActorTurnV2NativeFreshPublishClaimAndDoubleClaim(t *testing.T) {
	for _, ordinal := range []uint64{0, 4095} {
		for _, physical := range []uint64{1, 64} {
			t.Run(fmt.Sprintf("slot%d_worker%d", ordinal, physical), func(t *testing.T) {
				w := newTurnTestWorldV2(ordinal, 0x02, 1<<40+9, 77, physical, 33)
				handle := w.handle()
				steps := []turnTestStepV2{
					w.publishStep(KernelActorPublishInitialReadyV2, KernelActorQueueGlobalV2, 5, 0),
					w.claimStep(0, KernelActorQueueGlobalV2, 7, 6),
					w.claimStep(1, KernelActorQueueGlobalV2, 8, 6),
				}
				run := runKernelTurnNativeV2(t, w.regions(), steps)
				want := w.clone()
				want.publish(0x13, KernelActorQueueGlobalV2, 1, 5)
				want.consume(physical<<9 | 4)
				want.running(0, 7)
				// FRESH keeps dispatch_count 0 and the ticket CLAIMED for the validator.
				requireTurnResultsV2(t, run, [2]uint64{handle, 0},
					[2]uint64{KernelActorTurnFreshV2, 0}, [2]uint64{})
				requireTurnWorldV2(t, run, want)
			})
		}
	}
}

func TestKernelActorTurnV2NativeResumeRoutes(t *testing.T) {
	const rip = 0x4000_1000
	for _, vector := range []struct {
		name                string
		low16, source, kind uint64
		publisher           uint64
		flags               uint64
	}{
		{"reschedule_local_pending", 3<<9 | 0x24, KernelActorPublishRescheduleV2,
			KernelActorQueueLocalV2, 3, 1},
		{"reschedule_global", 3<<9 | 4, KernelActorPublishRescheduleV2,
			KernelActorQueueGlobalV2, 3, 1},
		{"external_wake", 0x05, KernelActorPublishExternalWakeV2, KernelActorQueueGlobalV2, 0, 5},
		{"reactor_wake", 0x05, KernelActorPublishReactorWakeV2, KernelActorQueueGlobalV2, 0, 5},
	} {
		t.Run(vector.name, func(t *testing.T) {
			w := newTurnTestWorldV2(4095, vector.low16, 1<<40+10, 78, 3, 64)
			w.resumable(rip)
			turnTestPutV2(w.slot, 256, 9) // stale safe-point count
			steps := []turnTestStepV2{
				w.publishStep(vector.source, vector.kind, 11, vector.publisher),
				w.claimStep(1, vector.kind, 12, 13),
			}
			run := runKernelTurnNativeV2(t, w.regions(), steps)
			want := w.clone()
			want.publish(0x13, vector.kind, vector.flags, 11)
			want.consume(64<<9 | 4)
			want.recycle()
			want.running(1, 12)
			requireTurnResultsV2(t, run, [2]uint64{w.handle(), 0},
				[2]uint64{KernelActorTurnResumeV2, rip})
			requireTurnWorldV2(t, run, want)
		})
	}
}

func TestKernelActorTurnV2NativeCleanupRoutes(t *testing.T) {
	for _, ticket := range []uint32{79, runtimeabi.ActivationTerminalFirstV1 + 5, 0xfffffffe} {
		t.Run(fmt.Sprintf("waiting_cleanup_%x", ticket), func(t *testing.T) {
			w := newTurnTestWorldV2(0, 0xc5, 1<<40+11, ticket, 7)
			w.resumable(0x4000_2000)
			steps := []turnTestStepV2{
				w.publishStep(KernelActorPublishNonRunningCleanupV2, KernelActorQueueGlobalV2, 3, 0),
				w.claimStep(0, KernelActorQueueGlobalV2, 4, 5),
			}
			run := runKernelTurnNativeV2(t, w.regions(), steps)
			want := w.clone()
			want.publish(0xd6, KernelActorQueueGlobalV2, 6, 3)
			want.consume(7<<9 | 0x1c7)
			want.recycle()
			want.cleanupHandoff(0)
			requireTurnResultsV2(t, run, [2]uint64{w.handle(), 0},
				[2]uint64{KernelActorTurnCleanupV2, 0})
			requireTurnWorldV2(t, run, want)
		})
	}
	// A termination request ORs CANCEL|TERMINAL into a SCHEDULED Actor. Its
	// ordinary ticket is then claimed as CLEANUP below the terminal bound.
	for _, ticket := range []uint32{80, uint32(kernelActorTerminalLimitV2 - 1)} {
		t.Run(fmt.Sprintf("terminal_normal_%x", ticket), func(t *testing.T) {
			w := newTurnTestWorldV2(4095, 0x02, 1<<40+12, ticket, 2)
			w.publish(0xd3, KernelActorQueueGlobalV2, 1, 3)
			turnTestPutV2(w.slot, 352, 1)
			binary.LittleEndian.PutUint32(w.slot[208:], 2)
			run := runKernelTurnNativeV2(t, w.regions(),
				[]turnTestStepV2{w.claimStep(0, KernelActorQueueGlobalV2, 4, 5)})
			want := w.clone()
			want.consume(2<<9 | 0x1c7)
			want.recycle()
			want.cleanupHandoff(0)
			requireTurnResultsV2(t, run, [2]uint64{KernelActorTurnCleanupV2, 0})
			requireTurnWorldV2(t, run, want)
		})
	}
}

func TestKernelActorTurnV2NativeRedirectPublishesRunningCleanup(t *testing.T) {
	for _, reason := range []uint32{0, 3, 7} {
		t.Run(fmt.Sprint(reason), func(t *testing.T) {
			w := newTurnTestWorldV2(4095, 0x02, 1<<40+13, 81, 5)
			w.publish(0x13, KernelActorQueueLocalV2, 1, 3)
			turnTestPutV2(w.slot, 352, 1)
			binary.LittleEndian.PutUint32(w.slot[208:], reason)
			first := w.claimStep(0, KernelActorQueueLocalV2, 4, 9)
			want := w.clone()
			want.consume(5<<9 | 4)
			want.recycle()
			want.setLow16(5<<9 | 0xe4)
			if reason == 0 {
				binary.LittleEndian.PutUint32(want.slot[208:], 1)
			}
			want.publish(0xd6, KernelActorQueueGlobalV2, 6, 9)
			redirected := want.clone()
			second := want.claimStep(0, KernelActorQueueGlobalV2, 10, 11)
			want.consume(5<<9 | 0x1c7)
			want.recycle()
			want.cleanupHandoff(0)
			run := runKernelTurnNativeV2(t, w.regions(), []turnTestStepV2{first, second})
			requireTurnResultsV2(t, run,
				[2]uint64{KernelActorTurnRedirectV2, redirected.handle()},
				[2]uint64{KernelActorTurnCleanupV2, 0})
			requireTurnWorldV2(t, run, want)
		})
	}
}

// Every claim refusal happens before the PUBLISHED to CLAIMED CAS and must
// leave every slot, ticket, frame and WorkerLocal byte unchanged.
func TestKernelActorTurnV2NativeClaimRefusalsLeaveStateUnchanged(t *testing.T) {
	type mutation struct {
		name string
		edit func(w *turnTestWorldV2, step *turnTestStepV2)
	}
	slotWord := func(offset int, value uint64) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(w *turnTestWorldV2, _ *turnTestStepV2) { turnTestPutV2(w.slot, offset, value) }
	}
	ticketWord := func(offset int, value uint64) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(w *turnTestWorldV2, _ *turnTestStepV2) { turnTestPutV2(w.ticket, offset, value) }
	}
	ticketFlip := func(offset int) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(w *turnTestWorldV2, _ *turnTestStepV2) { w.ticket[offset] ^= 1 }
	}
	workerWord := func(offset int, value uint64) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(w *turnTestWorldV2, _ *turnTestStepV2) { turnTestPutV2(w.workers[0], offset, value) }
	}
	arg := func(index int, value func(w *turnTestWorldV2) uint64) func(*turnTestWorldV2,
		*turnTestStepV2) {
		return func(w *turnTestWorldV2, step *turnTestStepV2) { step.args[index] = value(w) }
	}
	literal := func(value uint64) func(*turnTestWorldV2) uint64 {
		return func(*turnTestWorldV2) uint64 { return value }
	}
	g := uint64(77)
	n := uint64(4096)
	fresh := []mutation{
		{"worker_null", arg(0, literal(0))},
		{"worker_misaligned", arg(0, func(w *turnTestWorldV2) uint64 { return w.workerAddress(0) + 8 })},
		{"worker_self", workerWord(0, 0)},
		{"worker_physical_zero", workerWord(24, 0)},
		{"worker_physical_65", workerWord(24, 65)},
		{"worker_current", workerWord(40, turnTestMappingV2)},
		{"worker_handoff", workerWord(112, turnTestMappingV2)},
		{"run_zero", arg(5, literal(0))},
		{"ready_zero", arg(6, literal(0))},
		{"kind_zero", arg(4, literal(0))},
		{"kind_three", arg(4, literal(3))},
		{"kind_other_queue", arg(4, literal(KernelActorQueueLocalV2))},
		{"mapping_zero", arg(2, literal(0))},
		{"mapping_unaligned", arg(2, literal(turnTestMappingV2+64))},
		{"mapping_carry", arg(2, literal(^uint64(0)&^4095))},
		{"arena_unaligned", arg(3, literal(turnTestArenaV2+64))},
		{"arena_carry", arg(3, literal(^uint64(0)&^4095))},
		{"handle_ordinal_zero", arg(1, literal(g<<32))},
		{"handle_ordinal_4097", arg(1, literal(g<<32|4097))},
		{"handle_generation_zero", arg(1, literal(n))},
		{"handle_generation_final", arg(1, literal(0xffffffff<<32|n))},
		{"handle_stale", arg(1, literal((g-1)<<32|n))},
		{"handle_other_slot", arg(1, literal(g<<32|(n-1)))},
		{"slot_generation_zero", slotWord(0, 0)},
		{"slot_ordinal", slotWord(200, (n+1)<<32)},
		{"slot_entry", slotWord(216, turnTestEntryV2+1)},
		{"slot_ready_ticket", slotWord(176, (g+1)<<32|n)},
		{"slot_queue_kind", slotWord(440, uint64(KernelActorQueueLocalV2)<<32)},
		{"slot_stack_bytes", slotWord(32, 4096)},
		{"fresh_dispatched", slotWord(264, 1)},
		{"fresh_context_generation_only", slotWord(448, 1<<40+9)},
		{"lifecycle_generation", slotWord(8, (1<<40+10)<<16|0x13)},
		{"lifecycle_pending", slotWord(8, (1<<40+9)<<16|0x33)},
		{"lifecycle_running", slotWord(8, (1<<40+9)<<16|64<<9|4)},
		{"lifecycle_cleanup_scheduled", slotWord(8, (1<<40+9)<<16|0xd6)},
		{"ticket_dormant", ticketWord(0, turnTestControlWordV2(runtimeabi.ActivationTicketDormantV1,
			uint32(g)))},
		{"ticket_claimed", ticketWord(0, turnTestControlWordV2(runtimeabi.ActivationTicketClaimedV1,
			uint32(g)))},
		{"ticket_word8", ticketWord(8, 1)},
		{"ticket_domain", ticketFlip(16)},
		{"ticket_slot_generation", ticketFlip(24)},
		{"ticket_digest", ticketFlip(40)},
		{"ticket_flags160", ticketWord(160, 1)},
		{"ticket_cancel", ticketWord(168, (g+1)<<32)},
		{"ticket_word176", ticketWord(176, 1)},
		{"ticket_word184", ticketWord(184, 1)},
		{"descriptor_header", ticketFlip(64)},
		{"descriptor_slot", ticketWord(72, turnTestMappingV2)},
		{"descriptor_slot_generation", ticketFlip(80)},
		{"descriptor_preclaim", ticketFlip(88)},
		{"descriptor_handle", ticketFlip(100)},
		{"descriptor_reserved", ticketWord(104, 1)},
		{"descriptor_flags_unknown", ticketFlip(113)},
		{"descriptor_flags_cleanup", ticketWord(112, turnTestEntryV2<<32|6)},
		{"descriptor_entry", ticketFlip(116)},
		{"descriptor_generation", ticketFlip(120)},
		{"descriptor_tail128", ticketWord(128, 1)},
		{"descriptor_tail152", ticketWord(152, 1)},
	}
	for _, m := range fresh {
		t.Run(m.name, func(t *testing.T) {
			w := newTurnTestWorldV2(4095, 0x02, 1<<40+9, uint32(g), 64)
			w.publish(0x13, KernelActorQueueGlobalV2, 1, 3)
			step := w.claimStep(0, KernelActorQueueGlobalV2, 4, 5)
			m.edit(w, &step)
			run := runKernelTurnNativeV2(t, w.regions(), []turnTestStepV2{step})
			requireTurnResultsV2(t, run, [2]uint64{})
			requireTurnWorldV2(t, run, w)
		})
	}
	resume := []mutation{
		{"resume_dispatch_zero", slotWord(264, 0)},
		{"resume_dispatch_two", slotWord(264, 2)},
		{"resume_generation_skipped", slotWord(448, 1<<40+8)},
		{"resume_generation_ahead", slotWord(448, 1<<40+10)},
		{"resume_rip_zero", func(w *turnTestWorldV2, _ *turnTestStepV2) {
			turnTestPutV2(w.frame, 40, 0)
		}},
		{"resume_rsp_zero", slotWord(16, 0)},
		{"resume_rsp_misaligned", slotWord(16, turnTestFrameV2+4)},
		{"resume_rsp_below", slotWord(16, turnTestStackV2-8)},
		{"resume_rsp_frame_overrun", slotWord(16, turnTestStackV2+kernelActorStackBytesV2-40)},
		{"resume_stack_carry", func(w *turnTestWorldV2, _ *turnTestStepV2) {
			turnTestPutV2(w.slot, 24, ^uint64(0)-0x8000+1)
			turnTestPutV2(w.slot, 16, ^uint64(0)-0x8000+9)
		}},
	}
	for _, m := range resume {
		t.Run(m.name, func(t *testing.T) {
			w := newTurnTestWorldV2(0, 3<<9|4, 1<<40+9, uint32(g), 64)
			w.resumable(0x4000_1000)
			w.publish(0x13, KernelActorQueueLocalV2, 1, 3)
			step := w.claimStep(0, KernelActorQueueLocalV2, 4, 5)
			m.edit(w, &step)
			run := runKernelTurnNativeV2(t, w.regions(), []turnTestStepV2{step})
			requireTurnResultsV2(t, run, [2]uint64{})
			requireTurnWorldV2(t, run, w)
		})
	}
}

func TestKernelActorTurnV2NativePublishRefusalsLeaveStateUnchanged(t *testing.T) {
	type vector struct {
		name   string
		low16  uint64
		ticket uint32
		source uint64
		kind   uint64
		worker uint64
		edit   func(w *turnTestWorldV2, step *turnTestStepV2)
	}
	none := func(*turnTestWorldV2, *turnTestStepV2) {}
	slotWord := func(offset int, value uint64) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(w *turnTestWorldV2, _ *turnTestStepV2) { turnTestPutV2(w.slot, offset, value) }
	}
	ticketFlip := func(offset int) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(w *turnTestWorldV2, _ *turnTestStepV2) { w.ticket[offset] ^= 1 }
	}
	arg := func(index int, value uint64) func(*turnTestWorldV2, *turnTestStepV2) {
		return func(_ *turnTestWorldV2, step *turnTestStepV2) { step.args[index] = value }
	}
	initial := func(name string, edit func(*turnTestWorldV2, *turnTestStepV2)) vector {
		return vector{name: name, low16: 0x02, ticket: 77, source: 1, kind: 2, edit: edit}
	}
	vectors := []vector{
		initial("route_initial_local", arg(4, 0x101)),
		initial("route_no_kind", arg(4, 0x001)),
		initial("route_unknown_source", arg(4, 0x207)),
		initial("route_zero_source", arg(4, 0x200)),
		initial("route_third_queue", arg(4, 0x301)),
		initial("route_high_bits", arg(4, 1<<32|0x201)),
		initial("ordinal_4096", arg(2, 4096)),
		initial("ordinal_high", arg(2, 1<<32)),
		initial("sequence_zero", arg(3, 0)),
		initial("initial_with_worker", arg(5, 1)),
		initial("mapping_zero", arg(0, 0)),
		initial("mapping_unaligned", arg(0, turnTestMappingV2+8)),
		initial("mapping_carry", arg(0, ^uint64(0)&^4095)),
		initial("arena_unaligned", arg(1, turnTestArenaV2+8)),
		initial("lifecycle_scheduled", slotWord(8, 9<<16|0x13)),
		initial("lifecycle_pending", slotWord(8, 9<<16|0x22)),
		initial("lifecycle_generation_zero", slotWord(8, 0x02)),
		initial("slot_generation_zero", slotWord(0, 0)),
		initial("slot_ordinal", slotWord(200, 2<<32)),
		initial("slot_entry_low", slotWord(216, 0x0fff)),
		initial("slot_entry_high", slotWord(216, 0x2000)),
		initial("slot_queue_kind", slotWord(440, 1<<32)),
		initial("slot_ready_ticket", slotWord(176, 78<<32|1)),
		initial("slot_ready_ticket_slot", slotWord(176, 77<<32|2)),
		initial("slot_domain", slotWord(464, 0)),
		initial("ticket_reserving", func(w *turnTestWorldV2, _ *turnTestStepV2) {
			turnTestPutV2(w.ticket, 0,
				turnTestControlWordV2(runtimeabi.ActivationTicketReservingV1, 77))
		}),
		initial("ticket_published", func(w *turnTestWorldV2, _ *turnTestStepV2) {
			turnTestPutV2(w.ticket, 0,
				turnTestControlWordV2(runtimeabi.ActivationTicketPublishedV1, 77))
		}),
		initial("ticket_word8", ticketFlip(8)),
		initial("ticket_domain", ticketFlip(16)),
		initial("ticket_slot_generation", ticketFlip(24)),
		initial("ticket_digest", ticketFlip(63)),
		initial("ticket_descriptor64", ticketFlip(64)),
		initial("ticket_descriptor100", ticketFlip(100)),
		initial("ticket_descriptor159", ticketFlip(159)),
		initial("ticket_flags160", ticketFlip(160)),
		initial("ticket_cancel", ticketFlip(172)),
		initial("ticket_word176", ticketFlip(176)),
		initial("ticket_word184", ticketFlip(184)),
		{name: "initial_terminal_reserve", low16: 0x02,
			ticket: runtimeabi.ActivationTerminalFirstV1, source: 1, kind: 2, edit: none},
		{name: "wake_running", low16: 3<<9 | 4, ticket: 77, source: 2, kind: 2, edit: none},
		{name: "wake_waiting_terminal", low16: 0xc5, ticket: 77, source: 3, kind: 2, edit: none},
		{name: "wake_local", low16: 0x05, ticket: 77, source: 2, kind: 1, edit: none},
		{name: "reschedule_worker_zero", low16: 4, ticket: 77, source: 4, kind: 1, edit: none},
		{name: "reschedule_worker_65", low16: 65<<9&0xfe00 | 4, ticket: 77, source: 4, kind: 1,
			worker: 65, edit: none},
		{name: "reschedule_other_worker", low16: 3<<9 | 4, ticket: 77, source: 4, kind: 1,
			worker: 4, edit: none},
		{name: "reschedule_cancel", low16: 3<<9 | 0x44, ticket: 77, source: 4, kind: 1,
			worker: 3, edit: none},
		{name: "reschedule_waiting", low16: 3<<9 | 5, ticket: 77, source: 4, kind: 1,
			worker: 3, edit: none},
		{name: "waiting_cleanup_without_intent", low16: 0x45, ticket: 77, source: 5, kind: 2,
			edit: none},
		{name: "waiting_cleanup_final_ticket", low16: 0xc5, ticket: 0xffffffff, source: 5,
			kind: 2, edit: none},
		{name: "waiting_cleanup_worker", low16: 0xc5, ticket: 77, source: 5, kind: 2, worker: 1,
			edit: none},
		{name: "running_cleanup_without_cancel", low16: 3<<9 | 0x84, ticket: 77, source: 6,
			kind: 2, worker: 3, edit: none},
		{name: "running_cleanup_other_worker", low16: 3<<9 | 0xc4, ticket: 77, source: 6,
			kind: 2, worker: 2, edit: none},
		{name: "running_cleanup_local", low16: 3<<9 | 0xc4, ticket: 77, source: 6, kind: 1,
			worker: 3, edit: none},
		{name: "running_cleanup_bound", low16: 3<<9 | 0xc4,
			ticket: uint32(kernelActorTerminalLimitV2), source: 6, kind: 2, worker: 3, edit: none},
	}
	for _, v := range vectors {
		t.Run(v.name, func(t *testing.T) {
			w := newTurnTestWorldV2(0, v.low16, 9, v.ticket, 3)
			step := w.publishStep(v.source, v.kind, 5, v.worker)
			v.edit(w, &step)
			run := runKernelTurnNativeV2(t, w.regions(), []turnTestStepV2{step})
			requireTurnResultsV2(t, run, [2]uint64{})
			requireTurnWorldV2(t, run, w)
		})
	}
	// The accepted edge of each bound publishes, so the refusals above are
	// not caused by an unrelated fixture defect.
	for _, v := range []struct {
		name          string
		low16, source uint64
		ticket        uint32
		worker, flags uint64
		target        uint64
	}{
		{"running_cleanup_last", 3<<9 | 0xe4, 6, uint32(kernelActorTerminalLimitV2 - 1), 3, 6,
			0xd6},
		{"waiting_cleanup_last", 0xc5, 5, 0xfffffffe, 0, 6, 0xd6},
		{"initial_last", 0x02, 1, runtimeabi.ActivationTerminalFirstV1 - 1, 0, 1, 0x13},
	} {
		t.Run(v.name, func(t *testing.T) {
			w := newTurnTestWorldV2(0, v.low16, 9, v.ticket, 3)
			run := runKernelTurnNativeV2(t, w.regions(),
				[]turnTestStepV2{w.publishStep(v.source, 2, 5, v.worker)})
			want := w.clone()
			want.publish(v.target, 2, v.flags, 5)
			requireTurnResultsV2(t, run, [2]uint64{w.handle(), 0})
			requireTurnWorldV2(t, run, want)
		})
	}
}

// After the PUBLISHED to CLAIMED CAS the popped queue cell is gone, so a
// failed successor has no recoverable state and must take the FATAL role.
func TestKernelActorTurnV2NativePostConsumptionFailuresAreFatal(t *testing.T) {
	for _, vector := range []struct {
		name   string
		low16  uint64
		ticket uint32
		reason uint32
	}{
		{"terminal_normal_bound", 0xd3, uint32(kernelActorTerminalLimitV2), 1},
		{"redirect_reason_outside_enum", 0x13, 82, 8},
		{"redirect_cleanup_publication_refused", 0x13,
			uint32(kernelActorTerminalLimitV2 - 1), 1},
	} {
		t.Run(vector.name, func(t *testing.T) {
			w := newTurnTestWorldV2(4095, 0x02, 1<<40+14, vector.ticket, 6)
			w.publish(vector.low16, KernelActorQueueGlobalV2, 1, 3)
			turnTestPutV2(w.slot, 352, 1)
			binary.LittleEndian.PutUint32(w.slot[208:], vector.reason)
			run := runKernelTurnNativeV2(t, w.regions(),
				[]turnTestStepV2{w.claimStep(0, KernelActorQueueGlobalV2, 4, 5)})
			if run.status != 70 {
				t.Fatalf("post-consumption failure exited %d, want FATAL 70", run.status)
			}
		})
	}
}

func TestKernelActorTurnV2FixtureControlWordMatchesABI(t *testing.T) {
	for _, state := range []runtimeabi.ActivationTicketStateV1{
		runtimeabi.ActivationTicketDormantV1, runtimeabi.ActivationTicketPublishedV1,
		runtimeabi.ActivationTicketClaimedV1,
	} {
		want, ok := runtimeabi.PackKernelTicketControlV1(runtimeabi.TicketKindActivationV1,
			state, 77)
		if !ok || want != turnTestControlWordV2(state, 77) {
			t.Fatalf("fixture control word for state %d differs from the ABI", state)
		}
	}
}
