package execkernel

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The result harness extends the async frame harness data above its 704-byte
// layout with race control words, stub expectations and the thread stacks.
const (
	asyncFrameResultGoDataV3           = 704
	asyncFrameResultDoneDataV3         = 712
	asyncFrameResultRoundValueDataV3   = 720
	asyncFrameResultResumeWinsDataV3   = 728
	asyncFrameResultCancelWinsDataV3   = 736
	asyncFrameResultExpectValueDataV3  = 744
	asyncFrameResultExpectCommitDataV3 = 752
	asyncFrameResultReleasesDataV3     = 760
	asyncFrameResultBirthsDataV3       = 768
	asyncFrameResultSlotsDataV3        = 832
	asyncFrameResultSlotBytesV3        = 32
	asyncFrameResultStacksDataV3       = 4096
	asyncFrameResultStackBytesV3       = 16384
	asyncFrameResultWorkersV3          = 4
	asyncFrameResultRestoreBytesV3     = 608
	asyncFrameResultSmallDataBytesV3   = 1024
	asyncFrameResultRaceRoundsV3       = 10000
	asyncFrameResultRaceValueStepV3    = 0x9e3779b97f4a7c15
	asyncFrameResultWrongDomainV3      = 0x999
	asyncFrameResultSentinelValueV3    = 0x5e7715e15e7715e1
	asyncFrameResultSentinelCommitV3   = 0x00c0ffee00c0ffee
	asyncFrameResultSecondValueV3      = 0x7777000000000077
	asyncFrameResultRaceDataBytesV3    = asyncFrameResultStacksDataV3 +
		asyncFrameResultWorkersV3*asyncFrameResultStackBytesV3
	asyncFrameResultCloneThreadFlagsV3  = 0x50f00
	asyncFrameResultCloneSyscallV3      = 56
	asyncFrameResultWriteSyscallV3      = 1
	asyncFrameResultResumeWorkerCountV3 = 2
)

// asyncFrameResultValuesV3 are the awaited Ints every carry test passes.
func asyncFrameResultValuesV3() []int64 {
	return []int64{0, 1, -1, 42, math.MinInt64, math.MaxInt64}
}

func TestAsyncFrameResultV3NativeResumeCarriesInt(t *testing.T) {
	// Return slot 3 of rax, rdx, r8, r9 is r9: the documented result register.
	if runtimeabi.AsyncFrameResultReturnSlotV3 != 3 {
		t.Fatalf("result return slot %d", runtimeabi.AsyncFrameResultReturnSlotV3)
	}
	contract := asyncFrameNativeContractForExecTestV3(t, 3)
	cell := int(contract.ResultCellOffsetV3())
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	values := asyncFrameResultValuesV3()
	for _, signed := range values {
		value := uint64(signed)
		a.resultRestoreV3()
		a.resultStoreDataV3(
			asyncFrameNativeExpectedOpDataV3,
			uint64(runtimeabi.AsyncFrameNativeOperationDestroyV3),
		)
		a.resultStoreDataV3(asyncFrameResultExpectValueDataV3, value)
		a.resultStoreDataV3(asyncFrameResultExpectCommitDataV3, 1)
		a.resultSuspendV3(contract)
		a.claimValueCallV3(
			runtimeabi.AsyncFrameNativeResumeV3Symbol,
			asyncFrameNativeGenerationV3,
			asyncFrameNativeDomainV3,
			value,
		)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectResumeV3(asyncFrameNativeDomainV3, asyncFrameNativeAuthorityV3, value)
		a.resultExpectCellV3(cell, value, 1)
		a.resultExpectStateV3(runtimeabi.AsyncFrameNativeRunningV3, 1)
		a.expectDataV3(
			asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
			0,
		)
		a.claimCallV3(runtimeabi.AsyncFrameNativeDestroyV3Symbol, asyncFrameNativeGenerationV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
		a.expectTerminalV3(3)
		a.resultExpectZeroV3(asyncFrameNativeFrameDataV3, contract.AllocationBytesV3())
	}
	a.expectDataV3(asyncFrameResultBirthsDataV3, uint64(len(values)))
	a.expectDataV3(asyncFrameResultReleasesDataV3, uint64(len(values)))
	a.exitV3()
	asyncFrameResultRunV3(t, contract, a, asyncFrameResultSmallDataBytesV3, 10*time.Second)
}

func TestAsyncFrameResultV3NativeNonOKResumeReadsNoValue(t *testing.T) {
	contract := asyncFrameNativeContractForExecTestV3(t, 3)
	cell := int(contract.ResultCellOffsetV3())
	allocation := contract.AllocationBytesV3()
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	resume := runtimeabi.AsyncFrameNativeResumeV3Symbol
	generation := uint64(asyncFrameNativeGenerationV3)
	a.resultStoreDataV3(
		asyncFrameNativeExpectedOpDataV3,
		uint64(runtimeabi.AsyncFrameNativeOperationDestroyV3),
	)
	a.resultSuspendV3(contract)
	// A sentinel in the cell turns any read of it into Corrupt plus poison, so
	// an unchanged sentinel and a non-Corrupt status prove the cell was unread.
	a.resultStoreCellV3(cell, asyncFrameResultSentinelValueV3, asyncFrameResultSentinelCommitV3)
	a.claimValueCallV3(
		resume, generation+1, asyncFrameNativeDomainV3, asyncFrameNativeResumeValueV3,
	)
	a.expectStatusV3(runtimeabi.AsyncFrameNativeStaleLeaseV3)
	a.expectResumeV3(0, 0, 0)
	a.resultExpectCellV3(cell, asyncFrameResultSentinelValueV3, asyncFrameResultSentinelCommitV3)
	a.resultExpectStateV3(runtimeabi.AsyncFrameNativeSuspendedV3, 0)
	a.expectDataV3(asyncFrameNativeQueryCountDataV3, 1)
	a.claimValueCallV3(resume, generation, asyncFrameResultWrongDomainV3,
		asyncFrameNativeResumeValueV3)
	a.expectStatusV3(runtimeabi.AsyncFrameNativeIdentityMismatchV3)
	a.expectResumeV3(0, 0, 0)
	a.resultExpectCellV3(cell, asyncFrameResultSentinelValueV3, asyncFrameResultSentinelCommitV3)
	a.resultExpectStateV3(runtimeabi.AsyncFrameNativeSuspendedV3, 0)
	a.expectDataV3(
		asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
		uint64(runtimeabi.AsyncFrameNativeIdentityMismatchV3),
	)
	a.expectDataV3(asyncFrameNativeQueryCountDataV3, 1)
	a.resultStoreCellV3(cell, 0, 0)
	a.claimValueCallV3(resume, generation, asyncFrameNativeDomainV3, asyncFrameNativeResumeValueV3)
	a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.expectResumeV3(asyncFrameNativeDomainV3, asyncFrameNativeAuthorityV3,
		asyncFrameNativeResumeValueV3)
	a.expectDataV3(asyncFrameNativeQueryCountDataV3, 2)
	for _, refused := range []struct {
		generation uint64
		status     runtimeabi.AsyncFrameNativeStatusV3
	}{
		{generation, runtimeabi.AsyncFrameNativeInvalidStateV3},
		{generation + 1, runtimeabi.AsyncFrameNativeStaleLeaseV3},
	} {
		a.claimValueCallV3(resume, refused.generation, asyncFrameNativeDomainV3,
			asyncFrameResultSecondValueV3)
		a.expectStatusV3(refused.status)
		a.expectResumeV3(0, 0, 0)
		a.resultExpectCellV3(cell, asyncFrameNativeResumeValueV3, 1)
		a.resultExpectStateV3(runtimeabi.AsyncFrameNativeRunningV3, 1)
		a.expectDataV3(asyncFrameNativeQueryCountDataV3, 2)
	}
	a.resultStoreDataV3(asyncFrameResultExpectValueDataV3, asyncFrameNativeResumeValueV3)
	a.resultStoreDataV3(asyncFrameResultExpectCommitDataV3, 1)
	a.claimCallV3(runtimeabi.AsyncFrameNativeDestroyV3Symbol, generation)
	a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.expectTerminalV3(3)
	for _, name := range []string{resume, runtimeabi.AsyncFrameNativeCancelV3Symbol} {
		a.claimValueCallV3(name, generation, asyncFrameNativeDomainV3,
			asyncFrameResultSecondValueV3)
		a.expectStatusV3(runtimeabi.AsyncFrameNativeInvalidStateV3)
		if name == resume {
			a.expectResumeV3(0, 0, 0)
		}
		a.resultExpectZeroV3(asyncFrameNativeFrameDataV3, allocation)
		a.expectTerminalV3(3)
	}
	a.expectDataV3(asyncFrameResultBirthsDataV3, 1)
	a.expectDataV3(asyncFrameResultReleasesDataV3, 1)
	a.exitV3()
	asyncFrameResultRunV3(t, contract, a, asyncFrameResultSmallDataBytesV3, 10*time.Second)
}

func TestAsyncFrameResultV3NativeCancelDestroyScrubBeforeRelease(t *testing.T) {
	contract := asyncFrameNativeContractForExecTestV3(t, 3)
	cell := int(contract.ResultCellOffsetV3())
	for _, path := range []struct {
		name      string
		resume    bool
		value     int64
		symbol    string
		operation runtimeabi.AsyncFrameNativeOperationV3
		queries   uint64
	}{
		{"cancel", false, 0, runtimeabi.AsyncFrameNativeCancelV3Symbol,
			runtimeabi.AsyncFrameNativeOperationCancelV3, 2},
		{"resume_destroy", true, 42, runtimeabi.AsyncFrameNativeDestroyV3Symbol,
			runtimeabi.AsyncFrameNativeOperationDestroyV3, 3},
		{"resume_fail", true, math.MinInt64, runtimeabi.AsyncFrameNativeFailV3Symbol,
			runtimeabi.AsyncFrameNativeOperationFailV3, 3},
	} {
		t.Run(path.name, func(t *testing.T) {
			a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
			value := uint64(path.value)
			commit := uint64(0)
			a.resultStoreDataV3(asyncFrameNativeExpectedOpDataV3, uint64(path.operation))
			a.resultSuspendV3(contract)
			if path.resume {
				commit = 1
				a.claimValueCallV3(
					runtimeabi.AsyncFrameNativeResumeV3Symbol,
					asyncFrameNativeGenerationV3,
					asyncFrameNativeDomainV3,
					value,
				)
				a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
				a.expectResumeV3(asyncFrameNativeDomainV3, asyncFrameNativeAuthorityV3, value)
			}
			// Cleanup and drop_begin must still see the committed cell; drop_finish
			// must see it zero. The scrub therefore runs between them.
			a.resultExpectCellV3(cell, value, commit)
			a.resultStoreDataV3(asyncFrameResultExpectValueDataV3, value)
			a.resultStoreDataV3(asyncFrameResultExpectCommitDataV3, commit)
			a.claimCallV3(path.symbol, asyncFrameNativeGenerationV3)
			a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
			a.expectTerminalV3(path.queries)
			a.resultExpectZeroV3(asyncFrameNativeFrameDataV3, contract.AllocationBytesV3())
			for _, offset := range []int{
				runtimeabi.AsyncFrameClaimFramePointerOffsetV3,
				runtimeabi.AsyncFrameClaimAllocationTokenOffsetV3,
				runtimeabi.AsyncFrameClaimUsableBytesOffsetV3,
				runtimeabi.AsyncFrameClaimLastStatusOffsetV3,
			} {
				a.expectDataV3(asyncFrameNativeCellDataV3+offset, 0)
			}
			a.expectDataV3(asyncFrameResultBirthsDataV3, 1)
			a.expectDataV3(asyncFrameResultReleasesDataV3, 1)
			a.exitV3()
			asyncFrameResultRunV3(t, contract, a, asyncFrameResultSmallDataBytesV3,
				10*time.Second)
		})
	}
}

func TestAsyncFrameResultV3NativeResumeCancelRace(t *testing.T) {
	contract := asyncFrameNativeContractForExecTestV3(t, 3)
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	workers := a.resultCloneWorkersV3()
	a.resultRaceRoundsV3(contract)
	a.dataAddressV3(asyncFrameResultResumeWinsDataV3, 6)
	a.e.MovEdiImm32(1)
	a.e.MovEdxImm32(16)
	a.e.MovEaxImm32(asyncFrameResultWriteSyscallV3)
	a.e.Syscall()
	a.exitV3()
	for index, at := range workers {
		resultPatchHereV3(a.e, at)
		a.resultRaceWorkerV3(index)
	}
	output := asyncFrameResultRunV3(t, contract, a, asyncFrameResultRaceDataBytesV3,
		120*time.Second)
	if len(output) != 16 {
		t.Fatalf("race output %q", output)
	}
	resumeWins := binary.LittleEndian.Uint64(output[0:8])
	cancelWins := binary.LittleEndian.Uint64(output[8:16])
	t.Logf("native resume/cancel race: %d threads, %d rounds, resume wins %d, cancel wins %d",
		asyncFrameResultWorkersV3, asyncFrameResultRaceRoundsV3, resumeWins, cancelWins)
	if resumeWins == 0 || cancelWins == 0 ||
		resumeWins+cancelWins != asyncFrameResultRaceRoundsV3 {
		t.Fatalf("race wins resume %d cancel %d", resumeWins, cancelWins)
	}
}

// resultCloneWorkersV3 starts the worker threads; each returned displacement
// is the child's branch to its worker loop.
func (a *asyncFrameNativeTestEmitterV3) resultCloneWorkersV3() []int {
	var workers []int
	for index := 0; index < asyncFrameResultWorkersV3; index++ {
		top := asyncFrameResultStacksDataV3 + (index+1)*asyncFrameResultStackBytesV3
		a.dataAddressV3(top, 6)
		a.e.MovEdiImm32(asyncFrameResultCloneThreadFlagsV3)
		a.e.Emit(0x31, 0xd2, 0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0)
		a.e.MovEaxImm32(asyncFrameResultCloneSyscallV3)
		a.e.Syscall()
		a.e.Emit(0x48, 0x85, 0xc0)
		workers = append(workers, a.e.JzRel32())
		a.e.Emit(0x0f, 0x88, 0, 0, 0, 0)
		a.dataFailures = append(a.dataFailures, len(a.e.Buf)-4)
	}
	return workers
}

// resultRaceRoundsV3 runs the rounds. Each round restores a fresh frame,
// suspends it, releases all workers on one go word and waits for all four.
func (a *asyncFrameNativeTestEmitterV3) resultRaceRoundsV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
) {
	cell := int(contract.ResultCellOffsetV3())
	asyncFrameNativeImmV3(a.e, 3, 1)
	loop := len(a.e.Buf)
	a.resultRestoreV3()
	a.resultStoreDataV3(
		asyncFrameNativeExpectedOpDataV3,
		uint64(runtimeabi.AsyncFrameNativeOperationCancelV3),
	)
	a.resultStoreDataV3(asyncFrameResultExpectValueDataV3, 0)
	a.resultStoreDataV3(asyncFrameResultExpectCommitDataV3, 0)
	a.resultSuspendV3(contract)
	asyncFrameNativeMovV3(a.e, 0, 3)
	asyncFrameNativeImmV3(a.e, 1, asyncFrameResultRaceValueStepV3)
	a.e.Emit(0x48, 0x0f, 0xaf, 0xc1)
	a.dataAddressV3(asyncFrameResultRoundValueDataV3, 10)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
	for index := 0; index < asyncFrameResultWorkersV3; index++ {
		for word := 0; word < 4; word++ {
			a.resultStoreDataV3(
				asyncFrameResultSlotsDataV3+index*asyncFrameResultSlotBytesV3+word*8,
				0xdead0000+uint64(index*4+word),
			)
		}
	}
	a.dataAddressV3(asyncFrameResultGoDataV3, 10)
	asyncFrameNativeStoreV3(a.e, 10, 0, 3)
	asyncFrameNativeMovV3(a.e, 15, 3)
	asyncFrameNativeShiftLeftV3(a.e, 15, 2)
	a.dataAddressV3(asyncFrameResultDoneDataV3, 10)
	spin := len(a.e.Buf)
	a.e.Emit(0xf3, 0x90)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeCmpV3(a.e, 0, 15)
	resultPatchToV3(a.e, a.e.JbRel32(), spin)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.resultRaceCheckSlotsV3()
	asyncFrameNativeImmV3(a.e, 0, 1)
	asyncFrameNativeCmpV3(a.e, 13, 0)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	asyncFrameNativeImmV3(a.e, 0, asyncFrameResultResumeWorkerCountV3)
	asyncFrameNativeCmpV3(a.e, 14, 0)
	cancelWon := a.e.JaeRel32()
	// A resume winner holds the committed round value in the cell and Running.
	a.resultExpectStateV3(runtimeabi.AsyncFrameNativeRunningV3, 1)
	a.resultExpectDataEqualV3(asyncFrameNativeFrameDataV3+cell, asyncFrameResultRoundValueDataV3)
	a.expectDataV3(asyncFrameNativeFrameDataV3+cell+8, 1)
	a.resultStoreDataV3(
		asyncFrameNativeExpectedOpDataV3,
		uint64(runtimeabi.AsyncFrameNativeOperationDestroyV3),
	)
	a.resultCopyDataV3(asyncFrameResultExpectValueDataV3, asyncFrameResultRoundValueDataV3)
	a.resultStoreDataV3(asyncFrameResultExpectCommitDataV3, 1)
	a.claimCallV3(runtimeabi.AsyncFrameNativeDestroyV3Symbol, asyncFrameNativeGenerationV3)
	a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.expectDataV3(asyncFrameNativeQueryCountDataV3, 3)
	a.resultIncDataV3(asyncFrameResultResumeWinsDataV3)
	tail := a.e.JmpRel32()
	resultPatchHereV3(a.e, cancelWon)
	a.expectDataV3(asyncFrameNativeQueryCountDataV3, 2)
	a.resultIncDataV3(asyncFrameResultCancelWinsDataV3)
	resultPatchHereV3(a.e, tail)
	// One terminal per round: one release ledger, Released, and a zero frame.
	a.expectDataV3(asyncFrameNativeLedgerDataV3, 5)
	for index, value := range []uint64{3, 2, 1, 100, 101} {
		a.expectDataV3(asyncFrameNativeLedgerDataV3+8+index*8, value)
	}
	a.resultExpectStateV3(runtimeabi.AsyncFrameNativeReleasedV3, 0)
	a.resultExpectZeroV3(asyncFrameNativeFrameDataV3, contract.AllocationBytesV3())
	a.resultExpectDataEqualV3(asyncFrameResultReleasesDataV3, asyncFrameResultBirthsDataV3)
	a.e.Emit(0x48, 0xff, 0xc3)
	asyncFrameNativeImmV3(a.e, 0, asyncFrameResultRaceRoundsV3+1)
	asyncFrameNativeCmpV3(a.e, 3, 0)
	resultPatchToV3(a.e, a.e.JnzRel32(), loop)
	a.resultLoadDataV3(0, asyncFrameResultResumeWinsDataV3)
	a.resultLoadDataV3(1, asyncFrameResultCancelWinsDataV3)
	asyncFrameNativeAddV3(a.e, 0, 1)
	asyncFrameNativeImmV3(a.e, 1, asyncFrameResultRaceRoundsV3)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	a.expectDataV3(asyncFrameResultBirthsDataV3, asyncFrameResultRaceRoundsV3)
}

// resultRaceCheckSlotsV3 counts OK claimants in r13 and records the winner in
// r14. A resume winner returns the pair and the round value; every loser
// returns InvalidState, and a resume loser returns three zero registers.
func (a *asyncFrameNativeTestEmitterV3) resultRaceCheckSlotsV3() {
	a.e.Emit(0x45, 0x31, 0xed)
	asyncFrameNativeImmV3(a.e, 14, 99)
	for index := 0; index < asyncFrameResultWorkersV3; index++ {
		resume := index < asyncFrameResultResumeWorkerCountV3
		a.dataAddressV3(asyncFrameResultSlotsDataV3+index*asyncFrameResultSlotBytesV3, 10)
		asyncFrameNativeLoadV3(a.e, 0, 10, 0)
		a.e.Emit(0x48, 0x85, 0xc0)
		notOK := a.e.JnzRel32()
		a.e.Emit(0x49, 0xff, 0xc5)
		asyncFrameNativeImmV3(a.e, 14, uint64(index))
		if resume {
			for _, check := range [][2]uint64{
				{8, asyncFrameNativeDomainV3},
				{16, asyncFrameNativeAuthorityV3},
			} {
				asyncFrameNativeLoadV3(a.e, 0, 10, int32(check[0]))
				asyncFrameNativeImmV3(a.e, 1, check[1])
				asyncFrameNativeCmpV3(a.e, 0, 1)
				a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
			}
			asyncFrameNativeLoadV3(a.e, 0, 10, 24)
			a.dataAddressV3(asyncFrameResultRoundValueDataV3, 11)
			asyncFrameNativeLoadV3(a.e, 1, 11, 0)
			asyncFrameNativeCmpV3(a.e, 0, 1)
			a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
		}
		next := a.e.JmpRel32()
		resultPatchHereV3(a.e, notOK)
		asyncFrameNativeImmV3(a.e, 1, uint64(runtimeabi.AsyncFrameNativeInvalidStateV3))
		asyncFrameNativeCmpV3(a.e, 0, 1)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
		if resume {
			asyncFrameNativeLoadV3(a.e, 0, 10, 8)
			for _, disp := range []int32{16, 24} {
				asyncFrameNativeLoadV3(a.e, 1, 10, disp)
				a.e.Emit(0x48, 0x09, 0xc8)
			}
			a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
		}
		resultPatchHereV3(a.e, next)
	}
}

// resultRaceWorkerV3 waits for a new go word, staggers by the round so every
// worker leads some rounds, calls its claim op and publishes its returns.
func (a *asyncFrameNativeTestEmitterV3) resultRaceWorkerV3(index int) {
	name := runtimeabi.AsyncFrameNativeCancelV3Symbol
	if index < asyncFrameResultResumeWorkerCountV3 {
		name = runtimeabi.AsyncFrameNativeResumeV3Symbol
	}
	a.e.Emit(0x45, 0x31, 0xe4)
	top := len(a.e.Buf)
	a.dataAddressV3(asyncFrameResultGoDataV3, 10)
	spin := len(a.e.Buf)
	a.e.Emit(0xf3, 0x90)
	asyncFrameNativeLoadV3(a.e, 0, 10, 0)
	asyncFrameNativeCmpV3(a.e, 0, 12)
	resultPatchToV3(a.e, a.e.JzRel32(), spin)
	asyncFrameNativeMovV3(a.e, 12, 0)
	asyncFrameNativeMovV3(a.e, 1, 0)
	a.e.Emit(0x48, 0x83, 0xc1, byte(index))
	a.e.Emit(0x83, 0xe1, 0x03)
	asyncFrameNativeShiftLeftV3(a.e, 1, 6)
	delay := len(a.e.Buf)
	a.e.Emit(0x48, 0x85, 0xc9)
	start := a.e.JzRel32()
	a.e.Emit(0xf3, 0x90, 0x48, 0xff, 0xc9)
	resultPatchToV3(a.e, a.e.JmpRel32(), delay)
	resultPatchHereV3(a.e, start)
	a.resultLoadDataV3(8, asyncFrameResultRoundValueDataV3)
	a.dataAddressV3(asyncFrameNativeCellDataV3, 7)
	asyncFrameNativeImmV3(a.e, 6, asyncFrameNativeGenerationV3)
	asyncFrameNativeImmV3(a.e, 2, asyncFrameNativeDomainV3)
	asyncFrameNativeImmV3(a.e, 1, asyncFrameNativeAuthorityV3)
	a.callV3(name)
	a.dataAddressV3(asyncFrameResultSlotsDataV3+index*asyncFrameResultSlotBytesV3, 10)
	for word, reg := range []int{0, 2, 8, 9} {
		asyncFrameNativeStoreV3(a.e, 10, int32(word*8), reg)
	}
	a.resultIncDataV3(asyncFrameResultDoneDataV3)
	resultPatchToV3(a.e, a.e.JmpRel32(), top)
}

// resultSuspendV3 suspends the frame, requires OK and counts one birth.
func (a *asyncFrameNativeTestEmitterV3) resultSuspendV3(
	contract runtimeabi.AsyncFrameNativeContractV3,
) {
	a.suspendV3(contract.AllocationBytesV3())
	a.expectStatusV3(runtimeabi.AsyncFrameNativeOKV3)
	a.resultIncDataV3(asyncFrameResultBirthsDataV3)
}

// resultRestoreV3 zeroes the claim, frame, ledger and query count, then
// writes the three live entries back.
func (a *asyncFrameNativeTestEmitterV3) resultRestoreV3() {
	a.dataAddressV3(asyncFrameNativeCellDataV3, 7)
	a.e.Emit(0x31, 0xc0)
	a.e.MovEcxImm32(asyncFrameResultRestoreBytesV3)
	a.e.Emit(0xfc, 0xf3, 0xaa)
	for index := uint32(0); index < 3; index++ {
		offset, _ := runtimeabi.AsyncFrameNativeEntryOffsetV3(index)
		base := asyncFrameNativeFrameDataV3 + int(offset)
		for word, value := range []uint64{
			1, uint64(0x600000 + index*16), uint64(21 + index), uint64(31 + index),
		} {
			a.resultStoreDataV3(base+word*8, value)
		}
	}
}

func (a *asyncFrameNativeTestEmitterV3) resultStoreDataV3(target int, value uint64) {
	a.dataAddressV3(target, 10)
	asyncFrameNativeImmV3(a.e, 0, value)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
}

func (a *asyncFrameNativeTestEmitterV3) resultLoadDataV3(reg, target int) {
	a.dataAddressV3(target, 10)
	asyncFrameNativeLoadV3(a.e, reg, 10, 0)
}

func (a *asyncFrameNativeTestEmitterV3) resultCopyDataV3(target, source int) {
	a.resultLoadDataV3(0, source)
	a.dataAddressV3(target, 10)
	asyncFrameNativeStoreV3(a.e, 10, 0, 0)
}

// resultIncDataV3 emits lock inc qword [r10] on one data word.
func (a *asyncFrameNativeTestEmitterV3) resultIncDataV3(target int) {
	a.dataAddressV3(target, 10)
	a.e.Emit(0xf0, 0x49, 0xff, 0x02)
}

func (a *asyncFrameNativeTestEmitterV3) resultStoreCellV3(cell int, value, commit uint64) {
	a.resultStoreDataV3(asyncFrameNativeFrameDataV3+cell, value)
	a.resultStoreDataV3(asyncFrameNativeFrameDataV3+cell+8, commit)
}

func (a *asyncFrameNativeTestEmitterV3) resultExpectCellV3(cell int, value, commit uint64) {
	a.expectDataV3(asyncFrameNativeFrameDataV3+cell, value)
	a.expectDataV3(asyncFrameNativeFrameDataV3+cell+8, commit)
}

func (a *asyncFrameNativeTestEmitterV3) resultExpectStateV3(
	state runtimeabi.AsyncFrameNativeStateV3,
	readers uint32,
) {
	a.expectDataV3(
		asyncFrameNativeCellDataV3+runtimeabi.AsyncFrameClaimStateReadersOffsetV3,
		runtimeabi.PackAsyncFrameNativeStateV3(state, readers),
	)
}

func (a *asyncFrameNativeTestEmitterV3) resultExpectDataEqualV3(left, right int) {
	a.resultLoadDataV3(0, left)
	a.resultLoadDataV3(1, right)
	asyncFrameNativeCmpV3(a.e, 0, 1)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
}

// resultExpectZeroV3 requires every qword of one data range to be zero.
func (a *asyncFrameNativeTestEmitterV3) resultExpectZeroV3(target int, size uint32) {
	a.dataAddressV3(target, 7)
	a.e.Emit(0x31, 0xc0)
	a.e.MovEcxImm32(size / 8)
	a.e.Emit(0xfc, 0xf3, 0x48, 0xaf)
	a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
}

func resultPatchHereV3(e *x64.Emitter, at int) {
	resultPatchToV3(e, at, len(e.Buf))
}

func resultPatchToV3(e *x64.Emitter, at, target int) {
	if err := x64.PatchRel32(e.Buf, at, target); err != nil {
		panic(err)
	}
}

// asyncFrameResultCellPrefixV3 requires the result cell to hold the expected
// value and commit words when cleanup or drop_begin runs, then falls through
// into the standard stub.
func asyncFrameResultCellPrefixV3(cell int32) asyncFrameNativeFragmentV3 {
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	skip := a.e.JmpRel32()
	failure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeCorruptV3))
	a.e.Ret()
	resultPatchHereV3(a.e, skip)
	a.dataAddressV3(asyncFrameResultExpectValueDataV3, 10)
	for word := int32(0); word < 2; word++ {
		asyncFrameNativeLoadV3(a.e, 0, 10, word*8)
		asyncFrameNativeLoadV3(a.e, 11, 7, cell+word*8)
		asyncFrameNativeCmpV3(a.e, 11, 0)
		resultPatchToV3(a.e, a.e.JnzRel32(), failure)
	}
	return asyncFrameNativeFragmentV3{code: a.e.Buf, data: a.data}
}

// asyncFrameResultReleasePrefixV3 requires a zero result cell at frame release
// and counts the release, then falls through into the standard finish stub.
func asyncFrameResultReleasePrefixV3(cell int32) asyncFrameNativeFragmentV3 {
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	skip := a.e.JmpRel32()
	failure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.AsyncFrameNativeCorruptV3))
	a.e.Ret()
	resultPatchHereV3(a.e, skip)
	asyncFrameNativeLoadV3(a.e, 0, 7, cell)
	asyncFrameNativeLoadV3(a.e, 11, 7, cell+8)
	a.e.Emit(0x4c, 0x09, 0xd8)
	resultPatchToV3(a.e, a.e.JnzRel32(), failure)
	a.resultIncDataV3(asyncFrameResultReleasesDataV3)
	return asyncFrameNativeFragmentV3{code: a.e.Buf, data: a.data}
}

func asyncFrameResultJoinV3(prefix, stub asyncFrameNativeFragmentV3) asyncFrameNativeFragmentV3 {
	joined := asyncFrameNativeFragmentV3{
		code:  append(append([]byte(nil), prefix.code...), stub.code...),
		calls: append([]asyncFrameNativeCallPatchV3(nil), prefix.calls...),
		data:  append([]asyncFrameNativeDataPatchV3(nil), prefix.data...),
	}
	for _, call := range stub.calls {
		joined.calls = append(joined.calls, asyncFrameNativeCallPatchV3{
			at: len(prefix.code) + call.at, target: call.target,
		})
	}
	for _, patch := range stub.data {
		joined.data = append(joined.data, asyncFrameNativeDataPatchV3{
			at: len(prefix.code) + patch.at, target: patch.target,
		})
	}
	return joined
}

// asyncFrameResultLinkV3 links main, the real P2 object and the four stubs,
// with the cell-checking prefixes ahead of cleanup, drop_begin and
// drop_finish.
func asyncFrameResultLinkV3(
	t *testing.T,
	contract runtimeabi.AsyncFrameNativeContractV3,
	main asyncFrameNativeFragmentV3,
	data []byte,
) *elf.Image {
	t.Helper()
	object, err := BuildAsyncFrameNativeObjectV3(contract)
	if err != nil {
		t.Fatal(err)
	}
	cell := int32(contract.ResultCellOffsetV3())
	code := append([]byte(nil), main.code...)
	calls := append([]asyncFrameNativeCallPatchV3(nil), main.calls...)
	dataPatches := append([]asyncFrameNativeDataPatchV3(nil), main.data...)
	asyncFrameNativeAlignV3(&code)
	objectBase := len(code)
	code = append(code, object.Code...)
	symbols := make(map[string]int)
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			symbols[symbol.Name] = objectBase + int(symbol.Offset)
		}
	}
	for _, reloc := range object.Relocs {
		if reloc.Kind != tobj.RelocCallRel32 {
			t.Fatalf("native async frame relocation kind %d", reloc.Kind)
		}
		calls = append(calls, asyncFrameNativeCallPatchV3{
			at: objectBase + int(reloc.At), target: reloc.Name,
		})
	}
	stubs := []struct {
		name     string
		fragment asyncFrameNativeFragmentV3
	}{
		{runtimeabi.AsyncFrameNativeTaskOwnerQueryV3Symbol, asyncFrameNativeQueryStubV3()},
		{runtimeabi.AsyncFrameNativeCleanupEntryV3Symbol, asyncFrameResultJoinV3(
			asyncFrameResultCellPrefixV3(cell), asyncFrameNativeCleanupStubV3())},
		{runtimeabi.MemoryRuntimeDropBeginV2Symbol, asyncFrameResultJoinV3(
			asyncFrameResultCellPrefixV3(cell), asyncFrameNativeDropBeginStubV3())},
		{runtimeabi.MemoryRuntimeDropFinishV2Symbol, asyncFrameResultJoinV3(
			asyncFrameResultReleasePrefixV3(cell),
			asyncFrameNativeDropFinishStubV3(contract.AllocationBytesV3()))},
	}
	for _, stub := range stubs {
		asyncFrameNativeAlignV3(&code)
		base := len(code)
		symbols[stub.name] = base
		code = append(code, stub.fragment.code...)
		for _, call := range stub.fragment.calls {
			calls = append(calls, asyncFrameNativeCallPatchV3{
				at: base + call.at, target: call.target,
			})
		}
		for _, patch := range stub.fragment.data {
			dataPatches = append(dataPatches, asyncFrameNativeDataPatchV3{
				at: base + patch.at, target: patch.target,
			})
		}
	}
	for _, call := range calls {
		target, ok := symbols[call.target]
		if !ok {
			t.Fatalf("native async frame target %q is absent", call.target)
		}
		asyncFrameNativePatchRelV3(t, code, call.at, target)
	}
	layout := elf.LinuxX64LayoutV8(len(code), 0, len(data), false)
	dataFromCode := layout.DataOffset - layout.CodeOffset
	for _, patch := range dataPatches {
		asyncFrameNativePatchRelV3(t, code, patch.at, dataFromCode+patch.target)
	}
	return &elf.Image{Code: code, Data: data}
}

// asyncFrameResultRunV3 links and runs one result program and returns its
// stdout. Exit 1 is a data check, 32+status a status check.
func asyncFrameResultRunV3(
	t *testing.T,
	contract runtimeabi.AsyncFrameNativeContractV3,
	a *asyncFrameNativeTestEmitterV3,
	dataBytes int,
	timeout time.Duration,
) []byte {
	t.Helper()
	data := asyncFrameNativeDataV3(dataBytes, 3, 0,
		runtimeabi.AsyncFrameNativeOperationDestroyV3)
	main := asyncFrameNativeFragmentV3{code: a.e.Buf, calls: a.calls, data: a.data}
	image := asyncFrameResultLinkV3(t, contract, main, data)
	return asyncFrameResultExecV3(t, image, timeout)
}

func asyncFrameResultExecV3(t *testing.T, image *elf.Image, timeout time.Duration) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "async-frame-result-v3")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "ulimit -v 1600000; exec \"$1\"", "sh", path)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if command.ProcessState == nil || ctx.Err() != nil || command.ProcessState.ExitCode() != 0 {
		exit := -1
		if command.ProcessState != nil {
			exit = command.ProcessState.ExitCode()
		}
		t.Fatalf("native async frame result program: exit %d, %v/%v, stderr %q",
			exit, err, ctx.Err(), stderr.Bytes())
	}
	return stdout.Bytes()
}

// The exports below let the external Go-model test replay native traces.

// AsyncFrameResultOpV3ForTest is one native claim op. A zero Operation is
// suspend; resume passes Value as the awaited Int.
type AsyncFrameResultOpV3ForTest struct {
	Operation  runtimeabi.AsyncFrameNativeOperationV3
	Generation uint64
	Domain     uint64
	Value      uint64
}

// AsyncFrameResultDumpV3ForTest is the state after one op: rax, rdx, r8 and
// r9 as returned, and the harness data bytes [0, 704).
type AsyncFrameResultDumpV3ForTest struct {
	Status, RDX, R8, R9 uint64
	Data                []byte
}

const (
	AsyncFrameResultClaimDataForTestV3      = asyncFrameNativeCellDataV3
	AsyncFrameResultFrameDataForTestV3      = asyncFrameNativeFrameDataV3
	AsyncFrameResultLedgerDataForTestV3     = asyncFrameNativeLedgerDataV3
	AsyncFrameResultQueryCountDataForTestV3 = asyncFrameNativeQueryCountDataV3
	AsyncFrameResultGenerationForTestV3     = asyncFrameNativeGenerationV3
	AsyncFrameResultTokenForTestV3          = asyncFrameNativeTokenV3
	AsyncFrameResultDomainForTestV3         = asyncFrameNativeDomainV3
	AsyncFrameResultAuthorityForTestV3      = asyncFrameNativeAuthorityV3
	AsyncFrameResultOwnerForTestV3          = asyncFrameNativeOwnerV3
	AsyncFrameResultOwnerGenForTestV3       = asyncFrameNativeOwnerGenV3
	AsyncFrameResultTaskRowForTestV3        = asyncFrameNativeTaskRowV3
	AsyncFrameResultMappingForTestV3        = asyncFrameNativeMappingV3
	AsyncFrameResultWrongDomainForTestV3    = asyncFrameResultWrongDomainV3
)

func AsyncFrameResultContractForTestV3(t *testing.T) runtimeabi.AsyncFrameNativeContractV3 {
	t.Helper()
	return asyncFrameNativeContractForExecTestV3(t, 3)
}

// AsyncFrameResultNativeTraceForTestV3 runs ops on the real emitted Code with
// the standard harness stubs and returns one dump per op.
func AsyncFrameResultNativeTraceForTestV3(
	t *testing.T,
	ops []AsyncFrameResultOpV3ForTest,
) []AsyncFrameResultDumpV3ForTest {
	t.Helper()
	contract := asyncFrameNativeContractForExecTestV3(t, 3)
	a := &asyncFrameNativeTestEmitterV3{e: &x64.Emitter{}}
	names := map[runtimeabi.AsyncFrameNativeOperationV3]string{
		runtimeabi.AsyncFrameNativeOperationResumeV3:  runtimeabi.AsyncFrameNativeResumeV3Symbol,
		runtimeabi.AsyncFrameNativeOperationFailV3:    runtimeabi.AsyncFrameNativeFailV3Symbol,
		runtimeabi.AsyncFrameNativeOperationCancelV3:  runtimeabi.AsyncFrameNativeCancelV3Symbol,
		runtimeabi.AsyncFrameNativeOperationDestroyV3: runtimeabi.AsyncFrameNativeDestroyV3Symbol,
	}
	for _, op := range ops {
		if op.Operation == 0 {
			a.suspendV3(contract.AllocationBytesV3())
		} else {
			name, ok := names[op.Operation]
			if !ok {
				t.Fatalf("native async frame op %d", op.Operation)
			}
			if op.Operation != runtimeabi.AsyncFrameNativeOperationResumeV3 {
				a.e.MovEdiImm32(uint32(op.Operation))
				a.dataAddressV3(asyncFrameNativeExpectedOpDataV3, 10)
				asyncFrameNativeStoreV3(a.e, 10, 0, 7)
			}
			a.claimValueCallV3(name, op.Generation, op.Domain, op.Value)
		}
		a.dataAddressV3(asyncFrameNativeReturnsDataV3, 10)
		for word, reg := range []int{0, 2, 8, 9} {
			asyncFrameNativeStoreV3(a.e, 10, int32(word*8), reg)
		}
		a.dataAddressV3(asyncFrameNativeCellDataV3, 6)
		a.e.MovEdiImm32(1)
		a.e.MovEdxImm32(asyncFrameNativeDataBytesV3)
		a.e.MovEaxImm32(asyncFrameResultWriteSyscallV3)
		a.e.Syscall()
		a.e.CmpEaxImm32(asyncFrameNativeDataBytesV3)
		a.dataFailures = append(a.dataFailures, a.e.JnzRel32())
	}
	a.exitV3()
	data := asyncFrameNativeDataV3(asyncFrameNativeDataBytesV3, 3, 0,
		runtimeabi.AsyncFrameNativeOperationDestroyV3)
	main := asyncFrameNativeFragmentV3{code: a.e.Buf, calls: a.calls, data: a.data}
	output := asyncFrameResultExecV3(t, asyncFrameNativeLinkV3(t, contract, main, data),
		10*time.Second)
	if len(output) != len(ops)*asyncFrameNativeDataBytesV3 {
		t.Fatalf("native trace: %d bytes for %d ops", len(output), len(ops))
	}
	dumps := make([]AsyncFrameResultDumpV3ForTest, len(ops))
	for index := range ops {
		chunk := output[index*asyncFrameNativeDataBytesV3 : (index+1)*asyncFrameNativeDataBytesV3]
		returns := chunk[asyncFrameNativeReturnsDataV3:]
		dumps[index] = AsyncFrameResultDumpV3ForTest{
			Status: binary.LittleEndian.Uint64(returns[0:8]),
			RDX:    binary.LittleEndian.Uint64(returns[8:16]),
			R8:     binary.LittleEndian.Uint64(returns[16:24]),
			R9:     binary.LittleEndian.Uint64(returns[24:32]),
			Data:   append([]byte(nil), chunk...),
		}
	}
	return dumps
}
