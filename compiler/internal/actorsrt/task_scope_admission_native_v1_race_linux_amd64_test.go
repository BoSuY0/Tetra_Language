//go:build linux && amd64

package actorsrt

import (
	"fmt"
	"testing"
	"time"
	"unsafe"
)

// Race control page counters. Offsets 0, 8, 0x28 and offSpawn belong to the
// shared barrier, fail flag and spawn counter.
const (
	tsadRaceAcquiredV1  = 0x100
	tsadRaceReleasedV1  = 0x108
	tsadRaceClosesV1    = 0x110
	tsadRaceExhaustV1   = 0x118
	tsadRaceClosedRefV1 = 0x120
	tsadRaceStaleRefV1  = 0x128
	tsadRaceLostV1      = 0x130
	tsadRaceVerifiedV1  = 0x138
	tsadRaceCloseLateV1 = 0x140
	tsadRacePeerLostV1  = 0x148
	tsadRaceHeldV1      = 0x200

	// Three admissions of headroom. The first round fills them before any close.
	tsadRaceStartV1 = TaskScopeMaxAdmissionCountV1 - 3
	tsadRaceCauseV1 = 3
)

type tsadRaceV1 struct {
	a    *acndAsmV1
	f    *tsadFixtureV1
	next int
}

func (r *tsadRaceV1) label(tag string) string {
	r.next++
	return fmt.Sprintf("%s_%d", tag, r.next)
}

// failIf sets the fail flag when cc holds after the last compare.
func (r *tsadRaceV1) failIf(cc byte) {
	ok := r.label("ok")
	r.a.jcc(cc^1, ok)
	raceSetFail(r.a)
	r.a.label(ok)
}

func (r *tsadRaceV1) inc(offset int32) { raceLockInc(r.a, offset) }

func (r *tsadRaceV1) call(entry int, cause uint64) {
	for arg, reg := range []int{rRDI, rRSI, rRDX, rRCX, rR8, rR9} {
		r.a.movabs(reg, r.f.args(cause)[arg])
	}
	r.a.callEntry(entry)
	raceMagicCheck(r.a, r.label("magic"))
}

// held points R11 at this thread's held admission count.
func (r *tsadRaceV1) held() {
	r.a.movabs(rR11, acndControlV1+tsadRaceHeldV1)
	r.a.rr(0x89, rR10, rR12)
	r.a.shift(4, rR10, 3)
	r.a.rr(0x01, rR11, rR10)
}

// countCheck fails when RDX's admission count exceeds limit or its closed
// bit differs from closed.
func (r *tsadRaceV1) countCheck(limit int32, closed bool) {
	r.a.rr(0x89, rR10, rRDX)
	r.a.ri(4, rR10, 0xffff)
	r.a.ri(7, rR10, limit)
	r.failIf(ccJA)
	r.a.rr(0x89, rR10, rRDX)
	r.a.shift(5, rR10, 63)
	if closed {
		r.failIf(ccJE)
	} else {
		r.failIf(ccJNE)
	}
}

func (r *tsadRaceV1) acquire() {
	a := r.a
	retry, refused, done := r.label("acq"), r.label("acq_ref"), r.label("acq_done")
	a.label(retry)
	r.call(tsadAcquireV1, 0)
	a.ri(7, rRAX, tsadLostV1)
	lost := r.label("acq_lost")
	a.jcc(ccJNE, lost)
	r.inc(tsadRaceLostV1)
	a.jmp(retry)
	a.label(lost)
	a.ri(7, rRAX, tsadAppliedV1)
	a.jcc(ccJNE, refused)
	r.countCheck(TaskScopeMaxAdmissionCountV1, false)
	r.inc(tsadRaceAcquiredV1)
	r.held()
	a.load(rRAX, rR11, 0)
	a.ri(0, rRAX, 1)
	a.store(rR11, 0, rRAX)
	a.jmp(done)
	a.label(refused)
	for _, reason := range []struct {
		value   int32
		counter int32
	}{
		{tsadExhaustV1, tsadRaceExhaustV1},
		{tsadClosedV1, tsadRaceClosedRefV1},
		{tsadStaleV1, tsadRaceStaleRefV1},
	} {
		next := r.label("acq_reason")
		a.ri(7, rRDX, reason.value)
		a.jcc(ccJNE, next)
		r.inc(reason.counter)
		a.jmp(done)
		a.label(next)
	}
	raceSetFail(a)
	a.label(done)
}

// closeBegin retries a lost admission CAS, stops when a peer's closed bit
// is observed, and accepts STALE once a peer published DRAINING.
func (r *tsadRaceV1) closeBegin() {
	a := r.a
	retry, done := r.label("close"), r.label("close_done")
	applied, refused, peer := r.label("close_ok"), r.label("close_ref"), r.label("close_peer")
	a.label(retry)
	r.call(tsadCloseV1, tsadRaceCauseV1)
	a.ri(7, rRAX, tsadAppliedV1)
	a.jcc(ccJE, applied)
	a.ri(7, rRAX, tsadLostV1)
	a.jcc(ccJNE, refused)
	a.rr(0x89, rR10, rRDX)
	a.shift(5, rR10, 63)
	a.jcc(ccJNE, peer)
	r.inc(tsadRaceLostV1)
	a.jmp(retry)
	a.label(peer)
	r.inc(tsadRacePeerLostV1)
	a.jmp(done)
	a.label(refused)
	a.ri(7, rRDX, tsadStaleV1)
	r.failIf(ccJNE)
	r.inc(tsadRaceCloseLateV1)
	a.jmp(done)
	a.label(applied)
	r.countCheck(TaskScopeMaxAdmissionCountV1, true)
	r.inc(tsadRaceClosesV1)
	a.label(done)
}

// release returns every admission this thread holds. It is never refused:
// OPEN, CANCELING and DRAINING all admit a release.
func (r *tsadRaceV1) release() {
	a := r.a
	loop, done := r.label("rel"), r.label("rel_done")
	a.label(loop)
	r.held()
	a.load(rRAX, rR11, 0)
	a.rr(0x85, rRAX, rRAX)
	a.jcc(ccJE, done)
	r.call(tsadReleaseV1, 0)
	a.ri(7, rRAX, tsadLostV1)
	notLost := r.label("rel_applied")
	a.jcc(ccJNE, notLost)
	r.inc(tsadRaceLostV1)
	a.jmp(loop)
	a.label(notLost)
	a.ri(7, rRAX, tsadAppliedV1)
	r.failIf(ccJNE)
	r.countCheck(TaskScopeMaxAdmissionCountV1-1, true)
	r.inc(tsadRaceReleasedV1)
	r.held()
	a.load(rRAX, rR11, 0)
	a.ri(5, rRAX, 1)
	a.store(rR11, 0, rRAX)
	a.jmp(loop)
	a.label(done)
}

// rowWords are the scope row words the leader resets each round and the
// values it requires after every thread finished.
func tsadRaceRowWordsV1(f *tsadFixtureV1) (reset, final [4][2]uint64) {
	row := f.clean[tsadCellRowV1:tsadCellBlockV1]
	control := acndGetV1(row, 0)
	credit := acndGetV1(row, int(unsafe.Offsetof(TaskScopeRowV1{}.TreeCreditWord)))
	epoch := acndGetV1(row, int(unsafe.Offsetof(TaskScopeRowV1{}.CompletionEpoch)))
	offsets := [4]uint64{
		uint64(unsafe.Offsetof(TaskScopeRowV1{}.Control)),
		uint64(unsafe.Offsetof(TaskScopeRowV1{}.Admission)),
		uint64(unsafe.Offsetof(TaskScopeRowV1{}.TreeCreditWord)),
		uint64(unsafe.Offsetof(TaskScopeRowV1{}.CompletionEpoch)),
	}
	resetValues := [4]uint64{control, tsadRaceStartV1, credit, epoch}
	finalValues := [4]uint64{
		control&^0xff | tsadRaceCauseV1<<4 | uint64(TaskScopeDrainingV1),
		tsadRaceStartV1 | tsadClosedBitV1,
		credit | 1<<31,
		epoch + 1,
	}
	for index := range offsets {
		reset[index] = [2]uint64{offsets[index], resetValues[index]}
		final[index] = [2]uint64{offsets[index], finalValues[index]}
	}
	return reset, final
}

func tsadBuildRaceV1(t *testing.T, f *tsadFixtureV1, threads, rounds int) []byte {
	t.Helper()
	code, entries := tsadCodeV1(t)
	a := &acndAsmV1{}
	r := &tsadRaceV1{a: a, f: f}
	reset, final := tsadRaceRowWordsV1(f)
	a.movabs(rR12, 1)
	a.label("spawn")
	a.ri(7, rR12, int32(threads))
	a.jcc(ccJAE, "parent_run")
	a.rr(0x89, rRSI, rR12)
	a.ri(0, rRSI, 1)
	a.shift(4, rRSI, 16)
	a.ri(0, rRSI, int32(raceStackBaseV1))
	a.movabs(rRAX, 56) // clone(CLONE_VM|FS|FILES|SIGHAND|THREAD|SYSVSEM)
	a.movabs(rRDI, 0x50f00)
	a.movabs(rRDX, 0)
	a.movabs(rR10, 0)
	a.movabs(rR8, 0)
	a.syscall()
	a.rr(0x85, rRAX, rRAX)
	a.jcc(ccJE, "child")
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
	a.jcc(ccJNE, "after_setup")
	a.movabs(rR11, tsadRowAddrV1)
	for _, word := range reset {
		a.movabs(rRAX, word[1])
		a.store(rR11, int32(word[0]), rRAX)
	}
	a.label("after_setup")
	raceBarrier(a, threads, "b1")
	r.acquire()
	r.acquire()
	// Cover exhaustion without relying on a close losing the race to acquisition.
	a.ri(7, rR13, 0)
	a.jcc(ccJNE, "close_race")
	raceBarrier(a, threads, "capacity_filled")
	a.label("close_race")
	r.closeBegin()
	r.release()
	raceBarrier(a, threads, "b2")
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "after_verify")
	a.ri(7, rR13, 0)
	a.jcc(ccJNE, "after_capacity")
	raceLdCtrl(a, rRAX, tsadRaceExhaustV1)
	a.ri(7, rRAX, int32(threads*2-3))
	r.failIf(ccJNE)
	a.label("after_capacity")
	// One close per round, every acquire released, and the final row.
	raceLdCtrl(a, rRAX, tsadRaceClosesV1)
	a.rr(0x89, rRCX, rR13)
	a.ri(0, rRCX, 1)
	a.rr(0x39, rRAX, rRCX)
	r.failIf(ccJNE)
	raceLdCtrl(a, rRAX, tsadRaceAcquiredV1)
	raceLdCtrl(a, rRCX, tsadRaceReleasedV1)
	a.rr(0x39, rRAX, rRCX)
	r.failIf(ccJNE)
	for _, word := range final {
		a.movabs(rRCX, word[1])
		a.movabs(rR11, tsadRowAddrV1)
		a.cmpRM(rRCX, rR11, int32(word[0]))
		r.failIf(ccJNE)
	}
	r.inc(tsadRaceVerifiedV1)
	a.label("after_verify")
	raceBarrier(a, threads, "b3")
	a.ri(0, rR13, 1)
	a.jmp("loop")
	a.label("exit")
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "worker_exit")
	a.movabs(rRAX, 1) // write(1, CTRL, 4096)
	a.movabs(rRDI, 1)
	a.movabs(rRSI, acndControlV1)
	a.movabs(rRDX, 4096)
	a.syscall()
	a.exit(0)
	a.label("worker_exit")
	a.movabs(rRAX, 60)
	a.movabs(rRDI, 0)
	a.syscall()

	ctrl := make([]byte, 4096)
	ctrl[offSpawn] = 1
	low := make([]byte, tsadLowBytesV1)
	copy(low, f.clean[:tsadRegBytesV1])
	copy(low[tsadOwnerAddrV1-tsadBaseV1:], f.clean[tsadCellOwnerV1:tsadCellRowV1])
	rowPage := make([]byte, 4096)
	copy(rowPage[tsadRowAddrV1-tsadRowPageV1:], f.clean[tsadCellRowV1:tsadCellBlockV1])
	blockPage := make([]byte, 4096)
	copy(blockPage[tsadBlockV1-tsadBlockPageV1:], f.clean[tsadCellBlockV1:])
	linked := a.link(t, code.Code, entries)
	if acndCodeV1+uint64(len(linked)) > acndControlV1 {
		t.Fatal("race driver overlaps the control page")
	}
	regions := []acndRegionV1{
		{acndControlV1, 4096, ctrl},
		{raceStackBaseV1, threads * raceStackSizeV1, nil},
		{tsadBaseV1, tsadLowBytesV1, low},
		{tsadRowPageV1, 4096, rowPage},
		{tsadBlockPageV1, 4096, blockPage},
	}
	return acndELFV1(linked, regions)
}

// TestTaskScopeAdmissionNativeV1Race uses one capacity round before the races.
// Every round runs on one OPEN row with three admissions of headroom.
func TestTaskScopeAdmissionNativeV1Race(t *testing.T) {
	const raceRounds = 10000
	const rounds = 1 + raceRounds
	f := tsadNewFixtureV1(t)
	for _, threads := range []int{4, 8} {
		elf := tsadBuildRaceV1(t, f, threads, rounds)
		out := acndExecV1(t, fmt.Sprintf("task-scope-admission-race-%d", threads), elf,
			180*time.Second)
		if len(out) != 4096 {
			t.Fatalf("race t%d: dump %d bytes", threads, len(out))
		}
		get := func(offset int) uint64 { return acndGetV1(out, offset) }
		if fail := get(offFail); fail != 0 {
			t.Fatalf("race t%d: fail flag %#x (bound, close, balance, row or callee check)",
				threads, fail)
		}
		if verified := get(tsadRaceVerifiedV1); verified != rounds {
			t.Fatalf("race t%d: verified %d of %d rounds", threads, verified, rounds)
		}
		acquired, released := get(tsadRaceAcquiredV1), get(tsadRaceReleasedV1)
		closes := get(tsadRaceClosesV1)
		exhausted := get(tsadRaceExhaustV1)
		peerCloses := get(tsadRacePeerLostV1) + get(tsadRaceCloseLateV1)
		if acquired != released || closes != rounds || acquired == 0 ||
			exhausted == 0 || peerCloses != uint64((threads-1)*rounds) {
			t.Fatalf("race t%d: acquired %d released %d closes %d exhausted %d peer/late closes %d",
				threads, acquired, released, closes, exhausted, peerCloses)
		}
		for offset := 0; offset < threads; offset++ {
			if held := get(tsadRaceHeldV1 + offset*8); held != 0 {
				t.Fatalf("race t%d: thread %d still holds %d", threads, offset, held)
			}
		}
		t.Logf("race t%d: one capacity round, %d races; acquired %d released %d closes %d "+
			"exhausted %d closed %d stale %d lost %d peer-close %d late-close %d",
			threads, raceRounds, acquired, released, closes, exhausted, get(tsadRaceClosedRefV1),
			get(tsadRaceStaleRefV1), get(tsadRaceLostV1), get(tsadRacePeerLostV1),
			get(tsadRaceCloseLateV1))
	}
}
