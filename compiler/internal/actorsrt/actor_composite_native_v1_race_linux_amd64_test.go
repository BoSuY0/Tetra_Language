//go:build linux && amd64

package actorsrt

import (
	"fmt"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/buildruntime/execkernel"
)

// This file drives the unselected native composite Code from many cloned
// threads on one shared record (ordinal 4095) and asserts that each round has
// exactly one JOIN_CLAIM CLEARING winner and one OWNED_STATE CAS winner, that
// no word is ever observed torn, and that exactly one of many racing
// JOIN_FINISH calls on the published CLEARING lease wins. No thread advances
// the result during the finish race, so finish-vs-advancer is not covered
// here. The stale-armer test shows that a replayed generation is
// neither refused nor diverges from the Go model, so the layout relies on the
// contract's single-waiter linearity, not on a native guard.

// General-purpose register ordinals used by the hand-written driver.
const (
	rRAX = 0
	rRCX = 1
	rRDX = 2
	rRBX = 3
	rRSI = 6
	rRDI = 7
	rR8  = 8
	rR9  = 9
	rR10 = 10
	rR11 = 11
	rR12 = 12 // tid
	rR13 = 13 // round
	rR14 = 14 // barrier sense
	rRBP = 5
	rR15 = 15
)

// Condition codes for jcc (the low nibble of 0x0f 0x8x).
const (
	ccJE  = 0x4
	ccJNE = 0x5
	ccJB  = 0x2
	ccJAE = 0x3
	ccJA  = 0x7
)

// Shared control-page layout (CTRL base acndControlV1).
const (
	offCount    = 0x00
	offSense    = 0x08
	offClaim    = 0x10
	offOwned    = 0x18
	offTorn     = 0x20
	offFail     = 0x28
	offNotified = 0x38
	offClearing = 0x40
	offFromCtl  = 0x48
	offToCtl    = 0x50
	offFrom     = 0x58
	offTo       = 0x60
	offEpoch    = 0x68
	offSpawn    = 0x70
	offVerified = 0x78
	offIdx      = 0x80
	offFinish   = 0x88
	offTable    = 0x100
)

const (
	raceBaseV1       = uint64(0x4000000)
	raceOrdinalV1    = 4095
	raceStackBaseV1  = uint64(0x5000000)
	raceStackSizeV1  = 0x10000
	raceRecordAddrV1 = raceBaseV1 + raceOrdinalV1*acndRecordV1
	raceCompAddrV1   = raceRecordAddrV1 + acndCompV1
	raceJoinAddrV1   = raceRecordAddrV1 + acndJoinV1
	raceCtrlAddrV1   = raceRecordAddrV1 + acndOwnedV1
)

// raceEdgesV1 are the 18 non-EMPTY-target owned transitions. The leader walks
// them so OWNED_STATE exercises every edge the single-threaded differential
// already proved, now under contention.
var raceEdgesV1 = [][2]byte{
	{1, 2}, {2, 3}, {2, 12}, {3, 4}, {3, 12}, {4, 5}, {4, 12}, {5, 11}, {6, 7},
	{7, 8}, {7, 12}, {8, 9}, {9, 10}, {9, 11}, {10, 11}, {11, 13}, {12, 13}, {13, 14},
}

func raceLdCtrl(a *acndAsmV1, dst int, off int32) {
	a.movabs(rR11, acndControlV1)
	a.load(dst, rR11, off)
}

func raceStCtrl(a *acndAsmV1, off int32, src int) {
	a.movabs(rR11, acndControlV1)
	a.store(rR11, off, src)
}

func raceLockInc(a *acndAsmV1, off int32) {
	a.movabs(rR11, acndControlV1)
	a.lockInc(rR11, off)
}

func raceSetFail(a *acndAsmV1) {
	a.movabs(rR11, acndControlV1)
	a.movabs(rR9, 0xbad)
	a.store(rR11, offFail, rR9)
}

// raceBarrier uses CTRL count/sense and the per-thread sense in R14. Keep a
// short spin for simultaneous arrivals, then park so a delayed thread can run.
func raceBarrier(a *acndAsmV1, threads int, tag string) {
	const futexWaitPrivate, futexWakePrivate = 128, 129
	a.ri(6, rR14, 1) // xor r14, 1
	a.movabs(rR11, acndControlV1)
	a.movabs(rRAX, 1)
	a.lockXadd(rR11, offCount, rRAX) // rax = old count
	a.ri(0, rRAX, 1)                 // arrived = old + 1
	a.ri(7, rRAX, int32(threads))    // cmp arrived, T
	a.jcc(ccJNE, tag+"_wait")
	a.movabs(rR9, 0)
	a.store(rR11, offCount, rR9)  // reset count
	a.store(rR11, offSense, rR14) // publish sense
	a.movabs(rRDI, acndControlV1+offSense)
	a.movabs(rRSI, futexWakePrivate)
	a.movabs(rRDX, uint64(threads-1))
	a.movabs(rRAX, syscall.SYS_FUTEX)
	a.syscall()
	a.jmp(tag + "_done")
	a.label(tag + "_wait")
	a.movabs(rR8, 64)
	a.label(tag + "_spin")
	a.pause()
	a.load(rRAX, rR11, offSense)
	a.rr(0x39, rRAX, rR14) // cmp sense, local
	a.jcc(ccJE, tag+"_done")
	a.ri(5, rR8, 1)
	a.jcc(ccJNE, tag+"_spin")
	a.movabs(rRDI, acndControlV1+offSense)
	a.movabs(rRSI, futexWaitPrivate)
	a.movabs(rR10, 0) // no per-park timeout; the fixture has its own deadline
	a.label(tag + "_park")
	a.load(rRDX, rRDI, 0)
	a.rr(0x39, rRDX, rR14)
	a.jcc(ccJE, tag+"_done")
	a.movabs(rRAX, syscall.SYS_FUTEX)
	a.syscall() // wait only if the sense is still the value we read
	a.jmp(tag + "_park")
	a.label(tag + "_done")
}

// raceMagicCheck sets the fail flag if the entry clobbered a callee-saved
// register. It leaves RAX (the route) untouched.
func raceMagicCheck(a *acndAsmV1, tag string) {
	for index, reg := range []int{rRBX, rRBP, rR15} {
		ok := fmt.Sprintf("%s_m%d", tag, index)
		a.movabs(rR11, acndMagicV1(reg))
		a.rr(0x39, reg, rR11)
		a.jcc(ccJE, ok)
		raceSetFail(a)
		a.label(ok)
	}
}

func raceSetupV1(a *acndAsmV1) {
	// from/to from edge table at index [CTRL+offIdx].
	a.movabs(rR11, acndControlV1)
	a.load(rR8, rR11, offIdx)
	a.rr(0x89, rRCX, rR8)
	a.shift(4, rRCX, 3) // idx*8
	a.movabs(rR9, acndControlV1+offTable)
	a.rr(0x01, rR9, rRCX) // r9 = table + idx*8
	a.load(rRDX, rR9, 0)
	a.rr(0x89, rR8, rRDX)
	a.ri(4, rR8, 0xff) // from
	a.rr(0x89, rR9, rRDX)
	a.shift(5, rR9, 8)
	a.ri(4, rR9, 0xff) // to
	// e = round + 1.
	a.rr(0x89, rRAX, rR13)
	a.ri(0, rRAX, 1)
	raceStCtrl(a, offFrom, rR8)
	raceStCtrl(a, offTo, rR9)
	raceStCtrl(a, offEpoch, rRAX)
	// fromCtl / toCtl = e<<8 | state.
	a.rr(0x89, rRCX, rRAX)
	a.shift(4, rRCX, 8)
	a.rr(0x09, rRCX, rR8)
	raceStCtrl(a, offFromCtl, rRCX)
	a.rr(0x89, rRCX, rRAX)
	a.shift(4, rRCX, 8)
	a.rr(0x09, rRCX, rR9)
	raceStCtrl(a, offToCtl, rRCX)
	// notified = e<<8 | NOTIFIED<<3; clearing = e<<8 | CLEARING<<3.
	a.rr(0x89, rRCX, rRAX)
	a.shift(4, rRCX, 8)
	a.ri(1, rRCX, 0x18)
	raceStCtrl(a, offNotified, rRCX)
	a.rr(0x89, rRCX, rRAX)
	a.shift(4, rRCX, 8)
	a.ri(1, rRCX, 0x38)
	raceStCtrl(a, offClearing, rRCX)
	// Publish the record start image for the round.
	a.movabs(rR10, raceCompAddrV1)
	raceLdCtrl(a, rRAX, offNotified)
	a.store(rR10, 0, rRAX)
	a.movabs(rR10, raceCtrlAddrV1)
	raceLdCtrl(a, rRAX, offFromCtl)
	a.store(rR10, 0, rRAX)
	a.movabs(rR10, raceJoinAddrV1)
	a.movabs(rR9, 1)
	a.store(rR10, 0, rR9) // join generation = 1
	a.movabs(rR9, 0)
	for word := 1; word < 16; word++ {
		a.store(rR10, int32(word*8), rR9) // scrub join payload 8..127
	}
	raceStCtrl(a, offClaim, rR9)
	raceStCtrl(a, offOwned, rR9)
	raceStCtrl(a, offTorn, rR9)
	raceStCtrl(a, offFinish, rR9)
	// idx = (idx + 1) mod 18.
	a.movabs(rR11, acndControlV1)
	a.load(rR8, rR11, offIdx)
	a.ri(0, rR8, 1)
	a.ri(7, rR8, int32(len(raceEdgesV1)))
	a.jcc(ccJNE, "idx_store")
	a.ri(5, rR8, int32(len(raceEdgesV1)))
	a.label("idx_store")
	a.movabs(rR11, acndControlV1)
	a.store(rR11, offIdx, rR8)
}

func racePhaseOneV1(a *acndAsmV1) {
	// JOIN_CLAIM(expected = NOTIFIED word).
	a.movabs(rRDI, raceBaseV1)
	a.movabs(rRSI, raceOrdinalV1)
	raceLdCtrl(a, rRDX, offNotified)
	a.callEntry(acndClaimV1)
	raceMagicCheck(a, "mcc")
	a.ri(7, rRAX, 1)
	a.jcc(ccJNE, "claim_notwin")
	raceLockInc(a, offClaim)
	a.label("claim_notwin")
	// OWNED_STATE(from, to, e).
	a.movabs(rRDI, raceBaseV1)
	a.movabs(rRSI, raceOrdinalV1)
	raceLdCtrl(a, rRDX, offFrom)
	raceLdCtrl(a, rRCX, offTo)
	raceLdCtrl(a, rR8, offEpoch)
	a.callEntry(acndStateV1)
	raceMagicCheck(a, "mco")
	a.ri(7, rRAX, 1)
	a.jcc(ccJNE, "owned_notwin")
	raceLockInc(a, offOwned)
	a.label("owned_notwin")
	// Torn-word checks: the completion is NOTIFIED or CLEARING; the control is
	// from@e or to@e. Any other value is a torn observation.
	a.movabs(rR10, raceCompAddrV1)
	a.load(rR9, rR10, 0)
	raceLdCtrl(a, rRAX, offNotified)
	a.rr(0x39, rR9, rRAX)
	a.jcc(ccJE, "torn_c_ok")
	raceLdCtrl(a, rRAX, offClearing)
	a.rr(0x39, rR9, rRAX)
	a.jcc(ccJE, "torn_c_ok")
	raceLockInc(a, offTorn)
	a.label("torn_c_ok")
	a.movabs(rR10, raceCtrlAddrV1)
	a.load(rR9, rR10, 0)
	raceLdCtrl(a, rRAX, offFromCtl)
	a.rr(0x39, rR9, rRAX)
	a.jcc(ccJE, "torn_o_ok")
	raceLdCtrl(a, rRAX, offToCtl)
	a.rr(0x39, rR9, rRAX)
	a.jcc(ccJE, "torn_o_ok")
	raceLockInc(a, offTorn)
	a.label("torn_o_ok")
}

func racePhaseTwoV1(a *acndAsmV1) {
	// Every thread races JOIN_FINISH on the one CLEARING lease the claim winner
	// published. Exactly one CAS to IDLE wins; the rest lose and refuse.
	a.movabs(rRDI, raceBaseV1)
	a.movabs(rRSI, raceOrdinalV1)
	raceLdCtrl(a, rRDX, offClearing)
	a.callEntry(acndFinishV1)
	raceMagicCheck(a, "mcf")
	a.ri(7, rRAX, 1)
	a.jcc(ccJNE, "finish_notwin")
	raceLockInc(a, offFinish)
	a.label("finish_notwin")
}

func racePhaseThreeV1(a *acndAsmV1) {
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "verify_done")
	raceLdCtrl(a, rRAX, offClaim)
	a.ri(7, rRAX, 1)
	a.jcc(ccJE, "v_c")
	raceSetFail(a)
	a.label("v_c")
	raceLdCtrl(a, rRAX, offOwned)
	a.ri(7, rRAX, 1)
	a.jcc(ccJE, "v_o")
	raceSetFail(a)
	a.label("v_o")
	raceLdCtrl(a, rRAX, offFinish)
	a.ri(7, rRAX, 1)
	a.jcc(ccJE, "v_f")
	raceSetFail(a)
	a.label("v_f")
	raceLdCtrl(a, rRAX, offTorn)
	a.rr(0x85, rRAX, rRAX)
	a.jcc(ccJE, "v_t")
	raceSetFail(a)
	a.label("v_t")
	// completion wait axis must be IDLE and epoch must match.
	a.movabs(rR10, raceCompAddrV1)
	a.load(rR9, rR10, 0)
	a.rr(0x89, rRAX, rR9)
	a.shift(5, rRAX, 3)
	a.ri(4, rRAX, 7)
	a.rr(0x85, rRAX, rRAX)
	a.jcc(ccJE, "v_w")
	raceSetFail(a)
	a.label("v_w")
	a.rr(0x89, rRAX, rR9)
	a.shift(5, rRAX, 8)
	raceLdCtrl(a, rRCX, offEpoch)
	a.rr(0x39, rRAX, rRCX)
	a.jcc(ccJE, "v_e")
	raceSetFail(a)
	a.label("v_e")
	// Join payload bytes 8..127 are scrubbed.
	a.movabs(rR10, raceJoinAddrV1)
	for word := 1; word < 16; word++ {
		ok := fmt.Sprintf("v_p%d", word)
		a.load(rRAX, rR10, int32(word*8))
		a.rr(0x85, rRAX, rRAX)
		a.jcc(ccJE, ok)
		raceSetFail(a)
		a.label(ok)
	}
	a.movabs(rR11, acndControlV1)
	a.load(rRAX, rR11, offVerified)
	a.ri(0, rRAX, 1)
	a.store(rR11, offVerified, rRAX)
	a.label("verify_done")
}

// acndBuildRaceV1 assembles the clone-thread driver and links the composite
// Code after it.
func acndBuildRaceV1(t *testing.T, threads, rounds int) []byte {
	t.Helper()
	composite, entries := acndCompositeV1(t)
	a := &acndAsmV1{}
	// Spawn threads 1..T-1, then run as thread 0.
	a.movabs(rR12, 1)
	a.label("spawn")
	a.ri(7, rR12, int32(threads))
	a.jcc(ccJAE, "parent_run")
	a.rr(0x89, rRSI, rR12)
	a.ri(0, rRSI, 1)
	a.shift(4, rRSI, 16) // (i+1) * stack size
	a.ri(0, rRSI, int32(raceStackBaseV1))
	a.movabs(rRAX, 56) // clone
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
	a.lockXadd(rR11, offSpawn, rRAX) // rax = tid
	a.rr(0x89, rR12, rRAX)
	a.jmp("thread_main")
	a.label("parent_run")
	a.movabs(rR12, 0)
	a.label("thread_main")
	a.movabs(rRBX, acndMagicV1(rRBX))
	a.movabs(rRBP, acndMagicV1(rRBP))
	a.movabs(rR15, acndMagicV1(rR15))
	a.movabs(rR14, 0)
	a.movabs(rR13, 0)
	a.label("loop")
	a.ri(7, rR13, int32(rounds))
	a.jcc(ccJAE, "exit")
	a.ri(7, rR12, 0)
	a.jcc(ccJNE, "after_setup")
	raceSetupV1(a)
	a.label("after_setup")
	raceBarrier(a, threads, "b1")
	racePhaseOneV1(a)
	raceBarrier(a, threads, "b2")
	racePhaseTwoV1(a)
	raceBarrier(a, threads, "b3")
	racePhaseThreeV1(a)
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
	a.exit(0) // exit_group(0)
	a.label("worker_exit")
	a.movabs(rRAX, 60) // exit(0) for this thread only
	a.movabs(rRDI, 0)
	a.syscall()

	ctrl := make([]byte, 4096)
	ctrl[offSpawn] = 1
	for index, edge := range raceEdgesV1 {
		ctrl[offTable+index*8] = edge[0]
		ctrl[offTable+index*8+1] = edge[1]
	}
	linked := a.link(t, composite.Code, entries)
	if acndCodeV1+uint64(len(linked)) > acndControlV1 {
		t.Fatal("race driver overlaps the control page")
	}
	regions := []acndRegionV1{
		{acndControlV1, 4096, ctrl},
		{raceBaseV1, acndExtentV1, nil},
		{raceStackBaseV1, threads * raceStackSizeV1, nil},
	}
	return acndELFV1(linked, regions)
}

func TestActorCompositeNativeV1RaceHasOneWinner(t *testing.T) {
	const rounds = 12000
	for _, threads := range []int{4, 8} {
		elf := acndBuildRaceV1(t, threads, rounds)
		out := acndExecV1(t, fmt.Sprintf("actor-composite-race-%d", threads), elf, 120*time.Second)
		if len(out) < 4096 {
			t.Fatalf("race t%d: short dump %d bytes", threads, len(out))
		}
		if fail := acndGetV1(out, offFail); fail != 0 {
			t.Fatalf("race t%d: fail flag %#x set (one-winner, torn, finish or callee check)",
				threads, fail)
		}
		if verified := acndGetV1(out, offVerified); verified != uint64(rounds) {
			t.Fatalf("race t%d: verified %d of %d rounds", threads, verified, rounds)
		}
		t.Logf("race t%d: %d rounds, exactly one claim and one owned winner each, no torn word",
			threads, rounds)
	}
}

func TestActorCompositeNativeV1StaleArmerInterleaving(t *testing.T) {
	epoch := acndArmEpochV1
	idle := acndWordV1(0, 0, epoch)
	arming := acndWordV1(0, 1, epoch)
	clearing := acndWordV1(0, 7, epoch)
	flags := uint64(execkernel.KernelActorJoinArmRecoverableV1)
	image := acndImageV1()
	acndSetJoinGenV1(image, 1)
	acndSetCompletionV1(image, idle)
	words := acndDescWordsV1(epoch)
	words[3] = 77
	words[9] = flags
	acndPutDescV1(image, words)
	// Arm, run a full rival cleanup cycle, then replay the arm with the
	// generation value that was loaded before the cycle (RCX = 1).
	cases := []acndCaseV1{{
		name:  "stale armer replay",
		image: image,
		steps: []acndStepV1{
			{entry: acndArmV1, desc: true},
			{entry: acndClaimV1, args: [7]uint64{0, 0, arming}},
			{entry: acndFinishV1, args: [7]uint64{0, 0, clearing}},
			{entry: acndArmResumeV1, desc: true, args: [7]uint64{0, 0, 0, 1, flags}},
		},
	}}
	got, counts := acndDiffV1(t, cases)
	results := got[0].results
	if results[0][0] != acndDoneV1 || results[0][1] != 2 {
		t.Fatalf("first arm = %v, want DONE gen 2", results[0])
	}
	if results[3][0] != acndDoneV1 || results[3][1] != 2 {
		t.Fatalf("stale replay = %v, want DONE gen 2 (repeated, not refused)", results[3])
	}
	// Both the native Code and the Go model re-use generation 2. Neither
	// rejects the repeat, so correctness rests on the contract: task_join takes
	// consume_Task, so only one armer can ever hold the Task, and only the exact
	// resumed owner cleans up. The repeat is unreachable, not guarded.
	t.Logf("stale armer: replay reproduces generation 2 in native and model, %s", counts)
}
