//go:build linux && amd64

package actorsrt

import (
	"encoding/binary"
	"fmt"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

const (
	tswnRaceWinsV1     = 0x100
	tswnRaceParkedV1   = 0x108
	tswnRaceCorruptV1  = 0x110
	tswnRaceForcedV1   = 0x118
	tswnRaceVerifiedV1 = 0x120
	tswnRaceSamplesV1  = 0x128
)

type tswnRaceV1 struct {
	a    *acndAsmV1
	f    *tswnFixtureV1
	next int
}

func (r *tswnRaceV1) label(tag string) string {
	r.next++
	return fmt.Sprintf("%s_%d", tag, r.next)
}

func (r *tswnRaceV1) failIf(cc byte) {
	ok := r.label("ok")
	r.a.jcc(cc^1, ok)
	raceSetFail(r.a)
	r.a.label(ok)
}

func (r *tswnRaceV1) call(entry int) {
	args := r.f.base(entry).args
	for index, reg := range []int{rRDI, rRSI, rRDX, rRCX, rR8, rR9} {
		r.a.movabs(reg, args[index])
	}
	r.a.callEntry(entry)
	raceMagicCheck(r.a, r.label("magic"))
}

func (r *tswnRaceV1) word(low int32) {
	r.a.rr(0x89, rR10, rR13)
	r.a.ri(0, rR10, 2)
	r.a.shift(4, rR10, 4)
	r.a.ri(1, rR10, low)
}

func (r *tswnRaceV1) sample() {
	a := r.a
	a.movabs(rR11, tswnSlotAddrV1)
	a.load(rRDX, rR11, ActorSlotWaiterWordOffsetV1)
	ok := r.label("sample_ok")
	for _, low := range []int32{0xd, 0xe, 0xf} {
		r.word(low)
		a.rr(0x39, rRDX, rR10)
		a.jcc(ccJE, ok)
	}
	raceSetFail(a)
	a.label(ok)
	raceLockInc(a, tswnRaceSamplesV1)
}

func (r *tswnRaceV1) notify() {
	a := r.a
	r.sample()
	r.call(tswnNotifyV1)
	applied, done := r.label("notify_applied"), r.label("notify_done")
	a.ri(7, rRAX, execkernel.TaskScopeWaitNativeAppliedV1)
	a.jcc(ccJE, applied)
	a.ri(7, rRAX, execkernel.TaskScopeWaitNativeRefusedV1)
	r.failIf(ccJNE)
	a.ri(7, rRDX, execkernel.TaskScopeWaitNativeReasonStaleV1)
	r.failIf(ccJNE)
	a.jmp(done)
	a.label(applied)
	r.word(0xf)
	a.rr(0x39, rRDX, rR10)
	r.failIf(ccJNE)
	raceLockInc(a, tswnRaceWinsV1)
	a.label(done)
	r.sample()
}

func (r *tswnRaceV1) park() {
	a := r.a
	r.sample()
	r.call(tswnParkV1)
	applied, parked, done := r.label("park_applied"), r.label("parked"), r.label("park_done")
	a.ri(7, rRAX, execkernel.TaskScopeWaitNativeAppliedV1)
	a.jcc(ccJE, applied)
	a.ri(7, rRAX, execkernel.TaskScopeWaitNativeRefusedV1)
	r.failIf(ccJNE)
	a.ri(7, rRDX, execkernel.TaskScopeWaitNativeReasonCorruptV1)
	r.failIf(ccJNE)
	raceLockInc(a, tswnRaceCorruptV1)
	// In even rounds NOTIFY completed before PARK began.
	a.rr(0x89, rR10, rR13)
	a.ri(4, rR10, 1)
	odd := r.label("park_odd")
	a.jcc(ccJNE, odd)
	raceLockInc(a, tswnRaceForcedV1)
	a.label(odd)
	a.jmp(done)
	a.label(applied)
	// Even rounds must observe the already-notified word as CORRUPT.
	a.rr(0x89, rR10, rR13)
	a.ri(4, rR10, 1)
	r.failIf(ccJE)
	r.word(0xe)
	a.rr(0x39, rRDX, rR10)
	a.jcc(ccJE, parked)
	r.word(0xf)
	a.rr(0x39, rRDX, rR10)
	r.failIf(ccJNE)
	raceLockInc(a, tswnRaceWinsV1)
	a.jmp(done)
	a.label(parked)
	raceLockInc(a, tswnRaceParkedV1)
	a.label(done)
	r.sample()
}

func (r *tswnRaceV1) advanceEpoch() {
	a := r.a
	a.movabs(rR11, tsadRowAddrV1)
	a.load(rRAX, rR11, TaskScopeRowV1CompletionEpochOffsetV1)
	a.ri(0, rRAX, 1)
	a.store(rR11, TaskScopeRowV1CompletionEpochOffsetV1, rRAX)
}

func (r *tswnRaceV1) arm() {
	a := r.a
	r.call(tswnArmV1)
	a.ri(7, rRAX, execkernel.TaskScopeWaitNativeAppliedV1)
	r.failIf(ccJNE)
	r.word(0xd)
	a.rr(0x39, rRDX, rR10)
	r.failIf(ccJNE)
	a.movabs(rR11, tswnArgsAddrV1)
	a.store(rR11, 16, rRDX)
	a.movabs(rR10, tswnSlotAddrV1)
	for offset := int32(0); offset < 32; offset += 8 {
		a.load(rRAX, rR10, ActorSlotWaitTargetOffsetV1+offset)
		a.store(rR11, 24+offset, rRAX)
	}
}

func (r *tswnRaceV1) verifyAndClear() {
	a := r.a
	raceLdCtrl(a, rRAX, tswnRaceWinsV1)
	a.rr(0x89, rRCX, rR13)
	a.ri(0, rRCX, 1)
	a.rr(0x39, rRAX, rRCX)
	r.failIf(ccJNE)
	r.sample()
	r.word(0xf)
	a.movabs(rR11, tswnSlotAddrV1)
	a.cmpRM(rR10, rR11, ActorSlotWaiterWordOffsetV1)
	r.failIf(ccJNE)
	a.movabs(rR11, tswnArgsAddrV1)
	a.store(rR11, 16, rR10)
	r.call(tswnClearV1)
	a.ri(7, rRAX, execkernel.TaskScopeWaitNativeAppliedV1)
	r.failIf(ccJNE)
	r.word(0)
	a.rr(0x39, rRDX, rR10)
	r.failIf(ccJNE)
	a.movabs(rR11, tswnSlotAddrV1)
	for offset := int32(0); offset < 32; offset += 8 {
		a.load(rRAX, rR11, ActorSlotWaitTargetOffsetV1+offset)
		a.rr(0x85, rRAX, rRAX)
		r.failIf(ccJNE)
	}
	raceLockInc(a, tswnRaceVerifiedV1)
}

func tswnBuildRaceV1(t *testing.T, f *tswnFixtureV1, threads, rounds int) []byte {
	t.Helper()
	code, entries := tswnCodeV1(t)
	a := &acndAsmV1{}
	r := &tswnRaceV1{a: a, f: f}
	tsadCopyV1(a, tsadRowPageV1, acndArenaV1, tswnPageV1)
	a.movabs(rR12, 1)
	a.label("spawn")
	a.ri(7, rR12, int32(threads))
	a.jcc(ccJAE, "parent_run")
	a.rr(0x89, rRSI, rR12)
	a.ri(0, rRSI, 1)
	a.shift(4, rRSI, 16)
	a.ri(0, rRSI, int32(raceStackBaseV1))
	a.movabs(rRAX, 56)
	a.movabs(rRDI, 0x50f00)
	a.movabs(rRDX, 0)
	a.movabs(rR10, 0)
	a.movabs(rR8, 0)
	a.syscall()
	a.rr(0x85, rRAX, rRAX)
	a.jcc(ccJE, "child")
	a.jcc(0x8, "dump_fail")
	a.ri(0, rR12, 1)
	a.jmp("spawn")
	a.label("child")
	a.movabs(rRAX, 1)
	a.movabs(rR11, acndControlV1)
	a.lockXadd(rR11, offSpawn, rRAX)
	a.rr(0x89, rR12, rRAX)
	a.jmp("thread_main")
	a.label("parent_run")
	a.movabs(rR12, 0)
	a.label("thread_main")
	for _, reg := range []int{rRBX, rRBP, rR15} {
		a.movabs(reg, acndMagicV1(reg))
	}
	a.movabs(rR14, 0)
	a.movabs(rR13, 0)
	a.label("loop")
	a.ri(7, rR13, int32(rounds))
	a.jcc(ccJAE, "exit")
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "armed")
	r.arm()
	a.label("armed")
	raceBarrier(a, threads, "b1")
	// Even rounds publish epoch before the first notification.
	a.rr(0x89, rR10, rR13)
	a.ri(4, rR10, 1)
	a.jcc(ccJNE, "epoch_even_done")
	a.ri(7, rR12, 1)
	a.jcc(ccJNE, "epoch_even_done")
	r.advanceEpoch()
	a.label("epoch_even_done")
	raceBarrier(a, threads, "b2")
	// A completed notification is forced between ARM and PARK in even rounds.
	a.rr(0x89, rR10, rR13)
	a.ri(4, rR10, 1)
	a.jcc(ccJNE, "forced_notify_done")
	a.ri(7, rR12, 1)
	a.jcc(ccJNE, "forced_notify_done")
	r.notify()
	a.label("forced_notify_done")
	raceBarrier(a, threads, "b3")
	a.rr(0x89, rR10, rR13)
	a.ri(4, rR10, 1)
	a.jcc(ccJE, "even_contenders")
	// Odd rounds race PARK with the epoch publisher and two notifiers.
	a.ri(7, rR12, 1)
	a.jcc(ccJNE, "odd_second")
	r.advanceEpoch()
	r.notify()
	a.jmp("contenders_done")
	a.label("odd_second")
	a.ri(7, rR12, 2)
	a.jcc(ccJNE, "odd_park")
	a.label("epoch_spin")
	a.pause()
	a.movabs(rR11, tsadRowAddrV1)
	a.load(rRAX, rR11, TaskScopeRowV1CompletionEpochOffsetV1)
	a.movabs(rR11, tswnArgsAddrV1)
	a.cmpRM(rRAX, rR11, 48)
	a.jcc(ccJE, "epoch_spin")
	r.notify()
	a.jmp("contenders_done")
	a.label("odd_park")
	a.ri(7, rR12, 3)
	a.jcc(ccJNE, "contenders_done")
	r.park()
	a.jmp("contenders_done")
	a.label("even_contenders")
	a.ri(7, rR12, 2)
	a.jcc(ccJNE, "even_park")
	r.notify()
	a.jmp("contenders_done")
	a.label("even_park")
	a.ri(7, rR12, 3)
	a.jcc(ccJNE, "contenders_done")
	r.park()
	a.label("contenders_done")
	raceBarrier(a, threads, "b4")
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "verified")
	r.verifyAndClear()
	a.label("verified")
	raceBarrier(a, threads, "b5")
	a.ri(0, rR13, 1)
	a.jmp("loop")
	a.label("exit")
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "worker_exit")
	acndDumpV1(a, []acndRegionV1{{acndControlV1, 4096, nil}}, "dump_fail")
	a.exit(0)
	a.label("dump_fail")
	a.exit(99)
	a.label("worker_exit")
	a.movabs(rRAX, 60)
	a.movabs(rRDI, 0)
	a.syscall()

	base := f.base(tswnArmV1).cell
	ctrl := make([]byte, 4096)
	ctrl[offSpawn] = 1
	regions := []acndRegionV1{
		{acndControlV1, 4096, ctrl}, {raceStackBaseV1, threads * raceStackSizeV1, nil},
		{acndArenaV1, tswnPageV1, base[tswnRowCellV1:tswnSlotCellV1]},
		{tsadBaseV1, 8192, base[:tswnRowCellV1]},
		{tswnSlotPageV1, tswnPageV1, base[tswnSlotCellV1:tswnAuthCellV1]},
		{tswnAuthPageV1, tswnPageV1, base[tswnAuthCellV1:]},
	}
	linked := a.link(t, code.Code, entries)
	elf := acndELFV1(linked, regions)
	mappingHeader := 64 + 4*56
	binary.LittleEndian.PutUint64(elf[mappingHeader+40:],
		uint64(execkernel.TaskScopeWaitNativeMappingBytesV1))
	return elf
}

func TestTaskScopeWaitNativeV1ArmNotifyRace(t *testing.T) {
	start := time.Now()
	const threads, rounds = 4, 10000
	f := tswnNewFixtureV1(t)
	elf := tswnBuildRaceV1(t, f, threads, rounds)
	out := tswnExecV1(t, elf, 10*time.Minute)
	if len(out) != 4096 {
		t.Fatalf("race control bytes=%d", len(out))
	}
	get := func(offset int) uint64 { return acndGetV1(out, offset) }
	if get(offFail) != 0 || get(tswnRaceWinsV1) != rounds ||
		get(tswnRaceVerifiedV1) != rounds || get(tswnRaceForcedV1) != rounds/2 ||
		get(tswnRaceSamplesV1) < rounds*4 {
		t.Fatalf("race fail=%#x wins=%d verified=%d forced=%d samples=%d",
			get(offFail), get(tswnRaceWinsV1), get(tswnRaceVerifiedV1),
			get(tswnRaceForcedV1), get(tswnRaceSamplesV1))
	}
	t.Logf("threads=%d rounds=%d notified=%d forced=%d parked=%d corrupt=%d "+
		"samples=%d elapsed=%s", threads, rounds, get(tswnRaceWinsV1),
		get(tswnRaceForcedV1), get(tswnRaceParkedV1), get(tswnRaceCorruptV1),
		get(tswnRaceSamplesV1), time.Since(start))
}
