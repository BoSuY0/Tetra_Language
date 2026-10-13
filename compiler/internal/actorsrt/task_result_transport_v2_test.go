//go:build linux && amd64

package actorsrt

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

// The native harness links the transport functions, the owner digest, the
// owner terminal, the activation, the legacy consume and the owner fatal
// exactly as the owner-memory runtime emits them (the fatal behind a stub that
// can write the fixture out first), with a hand-written main and recording
// Memory provider stubs. main maps a fixed 64 KiB fixture, reads it from
// stdin, binds the arena and scheduler cells, runs the fixture's op list and
// writes the fixture back to stdout.
const (
	trFixtureBaseV2  = uint64(0x200000000000)
	trFixtureBytesV2 = 65536

	trOpCountV2      = 0
	trArenaPtrV2     = 8
	trSchedPtrV2     = 16
	trBeginStatusV2  = 24
	trFinishStatusV2 = 32
	trBeginCallsV2   = 40
	trFinishCallsV2  = 48
	trBeginArgsV2    = 64
	trFinishArgsV2   = 96
	trFinishSeenV2   = 128
	trMoveStatusV2   = 136
	trMoveCallsV2    = 144
	trMoveArgsV2     = 152 // rsi..r9 and the stack flags: 6 words
	trCurrentV2      = 200 // __tetra_actor_current_record_v1 result
	trReclaimCallsV2 = 208
	trHeapNextV2     = 216
	trAllocCallsV2   = 224
	trAllocBytesV2   = 232 // requested bytes of up to 2 allocations
	trDumpOnFatalV2  = 248 // nonzero: the owner fatal writes the fixture out first
	trOpsV2          = 256
	trOpBytesV2      = 96
	trSchedV2        = 4096
	trActorsV2       = 8192
	trArenaV2        = 16384
	trPayloadV2      = 20480
	trResultV2       = 24576
	trEntryDataV2    = 12288 // two nested allocations: 256 bytes each
	trOutputV2       = 28672
	trMoveLogV2      = 32768 // DomainMoveEntryV2 table seen by domain_move
	trBeginLogV2     = 40960 // drop_begin pointers in call order
	trFinishLogV2    = 41984
	trCloseCallsV2   = 43008 // domain_close calls
	trCloseArgsV2    = 43016 // last domain_close rdi, rsi, rdx, rcx, r8
	trHeapV2         = 45056

	trSlotV2       = 1
	trGenerationV2 = uint64(0x100000002)
	trDomainV2     = uint64(0x5100000007)
	trAuthorityV2  = uint64(0x6100000009)
	trPayloadTokV2 = uint64(0x70000001)
	trResultTokV2  = uint64(0x70000002)
	trResultCapV2  = 4096
	trSpanFillV2   = 0x5a

	trOpBeginV2        = 1
	trOpEntryV2        = 2
	trOpPublishV2      = 3
	trOpJoinV2         = 4
	trOpDropV2         = 5
	trOpTerminalV2     = 6
	trOpActivateV2     = 7
	trOpConsumeV2      = 8
	trOpValueCreateV2  = 9
	trOpCallerDropV2   = 10
	trOpStopV2         = 11
	trOpContextV2      = 12
	trOpAbortV2        = 13
	trOpSlicePublishV2 = 14
	trOpOwnedJoinV2    = 15
	trOpOwnedDropV2    = 16
	trOpOwnedSpawnV2   = 17
	trOpOwnedValueV2   = 18
	trOpRunV2          = 19
	trOpAcquireV2      = 20
	trOpEmptyValueV2   = 21
	trHandleV2         = trOutputV2 + 256
	trBirthLogV2       = 44032 // three 48-byte native allocation records
	trBeginTuplesV2    = 43200 // pointer, token, domain, authority for each release
	trFinishTuplesV2   = 43520
	trTokenHighV2      = 44480 // optional high token bits in the full-carrier tests
)

const trReclaimStubV2 = "task_result_v2_reclaim_stub"
const (
	trFatalStubV2 = "task_result_v2_fatal_stub"
	trRealFatalV2 = "task_result_v2_real_fatal"
)

type trOpV2 struct {
	kind uint64
	args [6]uint64
}

func trRowV2() int { return trArenaV2 + trSlotV2*rowBytesV1 }

func trPutV2(fixture []byte, at int, value uint64) {
	binary.LittleEndian.PutUint64(fixture[at:], value)
}

func trGetV2(fixture []byte, at int) uint64 {
	return binary.LittleEndian.Uint64(fixture[at:])
}

// trFixtureV2 is one Task in TASK_OWNED(epoch 1) on legacy slot 1 with a
// live 8-byte payload and a 4096-byte result envelope.
func trFixtureV2(ops []trOpV2) []byte {
	fixture := make([]byte, trFixtureBytesV2)
	base := trFixtureBaseV2
	trPutV2(fixture, trOpCountV2, uint64(len(ops)))
	trPutV2(fixture, trArenaPtrV2, base+trArenaV2)
	trPutV2(fixture, trSchedPtrV2, base+trSchedV2)
	for index, op := range ops {
		at := trOpsV2 + index*trOpBytesV2
		trPutV2(fixture, at, op.kind)
		for arg, value := range op.args {
			trPutV2(fixture, at+8+8*arg, value)
		}
	}
	trPutV2(fixture, trHeapNextV2, base+trHeapV2)
	trPutV2(fixture, trSchedV2+schedActorsPtrOff, base+trActorsV2)
	binary.LittleEndian.PutUint32(fixture[trSchedV2+schedCurrentIdxOff:], trSlotV2)
	record := trActorsV2 + trSlotV2<<actorSizeShift
	row := trRowV2()
	trPutV2(fixture, record+ownerRecordRowOffV1, base+uint64(row))
	trPutV2(fixture, record+ownerRecordDomainOffV1, trDomainV2)
	trPutV2(fixture, record+ownerRecordAuthorityOffV1, trAuthorityV2)
	trPutV2(fixture, record+ownerRecordGenerationOffV1, trGenerationV2)
	binary.LittleEndian.PutUint32(fixture[record+ownerRecordKindOffV1:], 2)
	binary.LittleEndian.PutUint32(fixture[record+ownerRecordPhaseOffV1:], 1)
	trPutV2(fixture, row+rowGenerationV1, trGenerationV2)
	trPutV2(fixture, row+rowLifecycleV1, 2<<16|lcRunningV1)
	trPutV2(fixture, row+rowSlotFlagsV1, 1)
	trPutV2(fixture, row+rowMemoryDomainV2, trDomainV2)
	trPutV2(fixture, row+rowMemoryAuthV2, trAuthorityV2)
	completion, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitIdleV1, 1)
	trPutV2(fixture, row+rowCompletionV1, completion)
	control, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedTaskOwnedV1, 1)
	trPutV2(fixture, row+rowOwnedControlV1, control)
	trPutV2(fixture, row+rowOwnedGenV1, trGenerationV2)
	trPutV2(fixture, row+rowOwnedRefV1, trSlotV2<<16|3)
	trPutV2(fixture, row+rowTaskPayloadLenV1, 8)
	trPutV2(fixture, row+rowTaskResultLenV1, trResultCapV2)
	for _, allocation := range []struct {
		at, ptr, token, usable uint64
	}{
		{rowTaskPayloadV1, base + trPayloadV2, trPayloadTokV2, 64},
		{rowTaskResultV1, base + trResultV2, trResultTokV2, trResultCapV2},
	} {
		at := row + int(allocation.at)
		for index, value := range []uint64{
			allocation.ptr, allocation.token, allocation.usable, trDomainV2, trAuthorityV2,
		} {
			trPutV2(fixture, at+8*index, value)
		}
	}
	// Payload/result descriptor and transfer-plan digests (region 128..223).
	for index := 0; index < 96; index++ {
		fixture[row+rowOwnedControlV1+128+index] = byte(0x80 + index)
	}
	for index := 0; index < 64; index++ {
		fixture[trPayloadV2+index] = byte(0x10 + index)
	}
	for index := 0; index < trResultCapV2; index++ {
		fixture[trResultV2+index] = trSpanFillV2
	}
	return fixture
}

// trProgramV2 emits the harness image and returns its path.
func trProgramV2(t *testing.T) string {
	t.Helper()
	e := &x64.Emitter{}
	var calls []callPatch
	b := newOwnerMemoryEmitterV1(e, &calls)
	offsets := map[string]int{}
	function := func(name string, emit func()) {
		offsets[name] = len(e.Buf)
		emit()
	}
	exit := func(code uint32) {
		b.imm32(oRdi, code)
		b.imm32(oRax, 231)
		b.e.Syscall()
	}
	transfer := func(syscall uint32, fd uint32, loop string) {
		b.imm64(oR12, trFixtureBaseV2)
		b.imm32(oR13, trFixtureBytesV2)
		b.label(loop)
		b.imm32(oRdi, fd)
		b.mov(oRsi, oR12)
		b.mov(oRdx, oR13)
		b.imm32(oRax, syscall)
		b.e.Syscall()
		b.test(oRax)
		b.jump("fail", 0x8e) // jle
		b.rr(0x01, oR12, oRax)
		b.rr(0x29, oR13, oRax)
		b.jump(loop, ccNE)
	}
	function("main", func() {
		b.fn("main")
		b.prologue()
		b.imm64(oRdi, trFixtureBaseV2)
		b.imm32(oRsi, trFixtureBytesV2)
		b.imm32(oRdx, 3)
		b.imm32(10, 0x100022) // MAP_PRIVATE|MAP_ANONYMOUS|MAP_FIXED_NOREPLACE
		b.imm64(oR8, ^uint64(0))
		b.rr(0x31, oR9, oR9)
		b.imm32(oRax, 9)
		b.e.Syscall()
		b.imm64(oRcx, trFixtureBaseV2)
		b.rr(0x39, oRax, oRcx)
		b.jump("fail", ccNE)
		transfer(0, 0, "read")
		b.imm64(oRbx, trFixtureBaseV2)
		b.load(oRax, oRbx, trArenaPtrV2)
		b.leaData(oRcx, 0)
		b.store(oRcx, 0, oRax)
		b.load(oRax, oRbx, trSchedPtrV2)
		b.storeSched(oRax)
		b.load(oR13, oRbx, trOpCountV2)
		b.lea(oR12, oRbx, trOpsV2)
		b.label("op")
		b.test(oR13)
		b.jump("done", ccE)
		b.load(oRdi, oR12, 8)
		b.load(oRsi, oR12, 16)
		b.load(oRdx, oR12, 24)
		b.load(oRcx, oR12, 32)
		b.load(oR8, oR12, 40)
		b.load(oR9, oR12, 48)
		for kind, name := range map[int32]string{
			trOpBeginV2:        runtimeabi.TaskResultBeginV2Symbol,
			trOpEntryV2:        runtimeabi.TaskResultEntryV2Symbol,
			trOpPublishV2:      runtimeabi.TaskResultPublishV2Symbol,
			trOpJoinV2:         runtimeabi.TaskResultJoinV2Symbol,
			trOpDropV2:         runtimeabi.TaskResultDropV2Symbol,
			trOpTerminalV2:     ownerTerminalSymbolV1,
			trOpActivateV2:     ownerActivateSymbolV1,
			trOpConsumeV2:      ownerConsumeSymbolV1,
			trOpValueCreateV2:  "task_result_v2_fixture_value_create",
			trOpCallerDropV2:   "task_result_v2_fixture_caller_drop",
			trOpStopV2:         "task_result_v2_fixture_stop",
			trOpContextV2:      runtimeabi.TaskOwnedContextV2Symbol,
			trOpAbortV2:        runtimeabi.TaskResultAbortV2Symbol,
			trOpSlicePublishV2: runtimeabi.TaskOwnedPublishSliceV2Symbol,
			trOpOwnedJoinV2:    runtimeabi.TaskOwnedJoinV2Symbol,
			trOpOwnedDropV2:    runtimeabi.TaskOwnedDropV2Symbol,
			trOpOwnedSpawnV2:   runtimeabi.TaskOwnedSpawnV2Symbol,
			trOpOwnedValueV2:   "task_result_v2_fixture_owned_value",
			trOpRunV2:          ownerRunSymbolV1,
			trOpAcquireV2:      runtimeabi.TaskOwnedAcquireSliceV2Symbol,
			trOpEmptyValueV2:   "task_result_v2_fixture_owned_empty_value",
		} {
			skip := b.fresh()
			b.cmpImm(oR12, 0, kind)
			b.jump(skip, ccNE)
			b.call(name)
			b.jump("stored", 0)
			b.label(skip)
		}
		b.jump("fail", 0)
		b.label("stored")
		b.store(oR12, 64, oRax)
		b.store(oR12, 72, oRdx)
		acquireStored := b.fresh()
		b.cmpImm(oR12, 0, trOpAcquireV2)
		b.jump(acquireStored, ccNE)
		b.store(oR12, 80, oR8)
		b.store(oR12, 88, oR9)
		b.label(acquireStored)
		abortStored := b.fresh()
		b.cmpImm(oR12, 0, trOpAbortV2)
		b.jump(abortStored, ccNE)
		b.imm64(oRax, trFixtureBaseV2)
		b.load(oRdx, oRax, trFinishCallsV2)
		b.store(oR12, 80, oRdx)
		b.load(oRdx, oRax, int32(trRowV2()+rowLifecycleV1))
		b.store(oR12, 88, oRdx)
		b.label(abortStored)
		b.ri(0, oR12, trOpBytesV2)
		b.ri(5, oR13, 1)
		b.jump("op", 0)
		b.label("done")
		transfer(1, 1, "write")
		exit(0)
		b.label("fail")
		exit(90)
	})
	// Drop stubs record the last four-tuple, count calls, log each pointer in
	// call order and, for drop_finish, the first payload word it sees.
	stub := func(name string, args, calls, status, seen, log int32) {
		function(name, func() {
			b.fn(name)
			b.imm64(oRax, trFixtureBaseV2)
			for index, reg := range []int{oRdi, oRsi, oRdx, oRcx} {
				b.store(oRax, args+int32(8*index), reg)
			}
			b.load(11, oRax, calls)
			b.shift(4, 11, 3)
			b.rr(0x01, 11, oRax)
			b.store(11, log, oRdi)
			b.load(11, oRax, calls)
			b.imul3(11, 11, 32)
			b.rr(0x01, 11, oRax)
			tuples := int32(trBeginTuplesV2)
			if log == trFinishLogV2 {
				tuples = trFinishTuplesV2
			}
			for index, reg := range []int{oRdi, oRsi, oRdx, oRcx} {
				b.store(11, tuples+int32(8*index), reg)
			}
			b.mem(true, []byte{0xff}, 0, oRax, calls) // inc qword
			if seen != 0 {
				b.load(11, oRdi, 0)
				b.store(oRax, seen, 11)
			}
			b.load(oRax, oRax, status)
			b.e.Ret()
		})
	}
	stub(runtimeabi.MemoryRuntimeDropBeginV2Symbol, trBeginArgsV2, trBeginCallsV2,
		trBeginStatusV2, 0, trBeginLogV2)
	stub(runtimeabi.MemoryRuntimeDropFinishV2Symbol, trFinishArgsV2, trFinishCallsV2,
		trFinishStatusV2, trFinishSeenV2, trFinishLogV2)
	// domain_move copies the entry table it is given, records rsi..r9 and the
	// stack flags word, and returns the fixture's status.
	function(runtimeabi.MemoryRuntimeDomainMoveV2Symbol, func() {
		b.fn(runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
		b.imm64(oRax, trFixtureBaseV2)
		b.mem(true, []byte{0xff}, 0, oRax, trMoveCallsV2)
		for index, reg := range []int{oRsi, oRdx, oRcx, oR8, oR9} {
			b.store(oRax, trMoveArgsV2+int32(8*index), reg)
		}
		b.load(11, oRsp, 8)
		b.store(oRax, trMoveArgsV2+40, 11)
		b.mov(oRcx, oRsi)
		b.shift(4, oRcx, 2) // 32 bytes = 4 words per entry
		b.mov(oRsi, oRdi)
		b.lea(oRdi, oRax, trMoveLogV2)
		b.e.Emit(0xf3, 0x48, 0xa5) // rep movsq
		b.load(oRax, oRax, trMoveStatusV2)
		b.e.Ret()
	})
	counter := func(name string, calls int32, value int32) {
		function(name, func() {
			b.fn(name)
			b.imm64(oRax, trFixtureBaseV2)
			if calls != 0 {
				b.mem(true, []byte{0xff}, 0, oRax, calls)
			}
			b.load(oRax, oRax, value)
			b.e.Ret()
		})
	}
	counter(currentRecordSymbolV1, 0, trCurrentV2)
	// The linker reserves the reclaim provider's name for the exact memrt
	// object, so its stub is local and its calls are patched to it.
	counter(trReclaimStubV2, trReclaimCallsV2, trBeginStatusV2)
	// domain_close counts calls, records rdi..r8 of the last call and returns
	// the fixture's status.
	function(runtimeabi.MemoryRuntimeDomainCloseV2Symbol, func() {
		b.fn(runtimeabi.MemoryRuntimeDomainCloseV2Symbol)
		b.imm64(oRax, trFixtureBaseV2)
		b.mem(true, []byte{0xff}, 0, oRax, trCloseCallsV2)
		for index, reg := range []int{oRdi, oRsi, oRdx, oRcx, oR8} {
			b.store(oRax, trCloseArgsV2+int32(8*index), reg)
		}
		b.load(oRax, oRax, trBeginStatusV2)
		b.e.Ret()
	})
	// domain_open writes the test pair to out16 ([rsp+16]) and binds it on the
	// test row, as the provider binds the ActorSlot pair.
	function(runtimeabi.MemoryRuntimeDomainOpenV2Symbol, func() {
		b.fn(runtimeabi.MemoryRuntimeDomainOpenV2Symbol)
		b.load(11, oRsp, 16)
		b.imm64(oRax, trDomainV2)
		b.store(11, 0, oRax)
		b.imm64(oRax, trFixtureBaseV2+uint64(trRowV2()))
		b.imm64(oRcx, trDomainV2)
		b.store(oRax, rowMemoryDomainV2, oRcx)
		b.imm64(oRcx, trAuthorityV2)
		b.store(11, 8, oRcx)
		b.store(oRax, rowMemoryAuthV2, oRcx)
		b.rr(0x31, oRax, oRax)
		b.e.Ret()
	})
	// allocate is a 16-byte bump allocator over the fixture heap.
	function(runtimeabi.MemoryRuntimeAllocateV2Symbol, func() {
		b.fn(runtimeabi.MemoryRuntimeAllocateV2Symbol)
		b.imm64(oRax, trFixtureBaseV2)
		b.load(11, oRax, trAllocCallsV2)
		b.ri(7, 11, 2)
		sizeRecorded := b.fresh()
		b.jump(sizeRecorded, ccAE)
		b.shift(4, 11, 3)
		b.rr(0x01, 11, oRax)
		b.store(11, trAllocBytesV2, oRdi)
		b.label(sizeRecorded)
		b.mem(true, []byte{0xff}, 0, oRax, trAllocCallsV2)
		b.load(11, oRax, trHeapNextV2)
		b.store(oR8, 0, 11)
		b.load(10, oRax, trAllocCallsV2)
		b.load(9, oRax, trTokenHighV2)
		b.rr(0x09, 10, 9)
		b.ri(1, 10, 0x7100)
		b.store(oR8, 8, 10)
		b.store(oR8, 16, oRdi)
		b.store(oR8, 24, oRdx)
		b.store(oR8, 32, oRcx)
		// Log each actual native allocate invocation, including its token and
		// owner pair. Fixture initialization is not counted as an allocation.
		b.load(9, oRax, trAllocCallsV2)
		b.ri(5, 9, 1)
		b.imul3(9, 9, 48)
		b.rr(0x01, 9, oRax)
		for word, reg := range []int{11, 10, oRdi, oRdx, oRcx} {
			b.store(9, trBirthLogV2+int32(word*8), reg)
		}
		b.ri(0, oRdi, 15)
		b.ri(4, oRdi, -16)
		b.rr(0x01, 11, oRdi)
		b.store(oRax, trHeapNextV2, 11)
		b.rr(0x31, oRax, oRax)
		b.e.Ret()
	})
	function("task_result_v2_fixture_value_create", func() {
		b.fn("task_result_v2_fixture_value_create")
		b.prologue()
		b.currentTransport()
		b.imm32(oRdi, 64)
		b.imm32(oRsi, 16)
		b.load(oRdx, oR12, rowMemoryDomainV2)
		b.load(oRcx, oR12, rowMemoryAuthV2)
		b.mov(oR8, oRsp)
		b.call(runtimeabi.MemoryRuntimeAllocateV2Symbol)
		b.test(oRax)
		b.jump("raw", ccNE)
		b.imm32(oRdi, 0)
		b.load(oRsi, oRsp, 8)
		b.load(oRdx, oRsp, 0)
		b.imm32(oRcx, 64)
		b.imm32(oR8, 0)
		b.call(runtimeabi.TaskResultEntryV2Symbol)
		b.test(oRax)
		b.jump("raw", ccNE)
		b.load(oRdx, oR14, hdrSpanV2)
		b.rr(0x01, oRdx, oR14)
		b.load(oRax, oRsp, 0)
		b.store(oRdx, 0, oRax)
		b.storeImm(oRdx, 8, 64)
		b.load(oRax, oRsp, 8)
		b.store(oRdx, 16, oRax)
		b.rr(0x31, oRax, oRax)
		b.label("raw")
		b.rr(0x31, oRdx, oRdx)
		b.jump("out", 0)
		b.statusExits()
	})
	function("task_result_v2_fixture_caller_drop", func() {
		b.fn("task_result_v2_fixture_caller_drop")
		b.prologue()
		b.imm64(oR12, trFixtureBaseV2+trOutputV2)
		for step, symbol := range []string{
			runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
		} {
			if step == 1 {
				b.load(oRdi, oR12, 0)
				b.load(oRcx, oR12, 8)
				b.rr(0x31, oRax, oRax)
				b.e.Emit(0xf3, 0xaa)
			}
			b.load(oRdi, oR12, 0)
			b.load(oRsi, oR12, 16)
			b.imm64(oRdx, runtimeabi.MemoryProcessRootDomainHandleV2)
			b.imm64(oRcx, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
			b.call(symbol)
			b.test(oRax)
			b.failIf(ccNE, 0xf1+uint32(step))
		}
		b.rr(0x31, oRax, oRax)
		b.rr(0x31, oRdx, oRdx)
		b.epilogue()
	})
	function("task_result_v2_fixture_stop", func() {
		b.fn("task_result_v2_fixture_stop")
		b.imm32(oRax, 39) // getpid
		b.e.Syscall()
		b.mov(oRdi, oRax)
		b.imm32(oRsi, uint32(syscall.SIGSTOP))
		b.imm32(oRax, 62) // kill only this fixture process
		b.e.Syscall()
		b.rr(0x31, oRdx, oRdx)
		b.e.Ret()
	})
	function(runtimeabi.TaskResultBeginV2Symbol, b.emitTaskResultBeginV2)
	function(runtimeabi.TaskResultEntryV2Symbol, b.emitTaskResultEntryV2)
	function(runtimeabi.TaskResultPublishV2Symbol, b.emitTaskResultPublishV2)
	function(runtimeabi.TaskResultJoinV2Symbol, b.emitTaskResultJoinV2)
	function(runtimeabi.TaskResultDropV2Symbol, b.emitTaskResultDropV2)
	function(runtimeabi.TaskResultAbortV2Symbol, b.emitTaskResultAbortV2)
	function(runtimeabi.TaskOwnedContextV2Symbol, b.emitTaskOwnedContextV2)
	function(runtimeabi.TaskOwnedReleaseValueV2Symbol, b.emitTaskOwnedReleaseValueV2)
	function(runtimeabi.TaskOwnedPublishSliceV2Symbol, b.emitTaskOwnedPublishSliceV2)
	function(runtimeabi.TaskOwnedJoinV2Symbol, b.emitTaskOwnedJoinV2)
	function(runtimeabi.TaskOwnedAcquireSliceV2Symbol, b.emitTaskOwnedAcquireSliceV2)
	function(runtimeabi.TaskOwnedDropV2Symbol, b.emitTaskOwnedDropV2)
	function(runtimeabi.TaskOwnedSpawnV2Symbol, b.emitTaskOwnedSpawnV2)
	// This stub tests capability minting only. It does not spawn a worker or
	// authenticate the missing main scheduler/provider construction.
	function(runtimeabi.TaskSpawnOwnerSizedV2Symbol, func() {
		b.imm64(oRcx, trRecordV2())
		b.load(oRax, oRcx, ownerRecordGenerationOffV1)
		b.store(oRcx, ownerRecordResultCarrierGenerationOffV2, oRax)
		b.e.MovEaxImm32(trSlotV2<<16 | 3)
		b.e.Ret()
	})
	for _, value := range []struct {
		name          string
		bytes, length uint32
	}{
		{"task_result_v2_fixture_owned_value", 64, 64},
		{"task_result_v2_fixture_owned_empty_value", 1, 0},
	} {
		function(value.name, func() {
			b.fn(value.name)
			b.prologue()
			b.imm32(oRdi, value.bytes)
			b.imm32(oRsi, 16)
			b.imm64(oRdx, trDomainV2)
			b.imm64(oRcx, trAuthorityV2)
			b.mov(oR8, oRsp)
			b.call(runtimeabi.MemoryRuntimeAllocateV2Symbol)
			b.test(oRax)
			b.failIf(ccNE, 0xf3)
			b.imm32(oRdi, trSlotV2)
			b.imm64(oRsi, trGenerationV2)
			b.load(oRdx, oRsp, 0)
			b.imm32(oRcx, value.length)
			b.load(oR8, oRsp, 8)
			b.call(runtimeabi.TaskOwnedPublishSliceV2Symbol)
			b.epilogue()
		})
	}
	function(taskOwnedDigestSymbolV2, b.emitTaskOwnedDigestV2)
	function(ownerTerminalSymbolV1, b.emitTerminal)
	function(ownerRunSymbolV1, b.emitRun)
	function(ownerActivateSymbolV1, b.emitActivate)
	// The owner fatal first writes the fixture to stdout when the fixture
	// asks for it, so a fatal test can compare the state at the fatal.
	function(ownerFatalSymbolV1, func() {
		b.fn(trFatalStubV2)
		b.e.Emit(0x57) // push rdi
		b.imm64(oRax, trFixtureBaseV2)
		b.cmpImm(oRax, trDumpOnFatalV2, 0)
		b.jump("real", ccE)
		transfer(1, 1, "dump")
		b.label("real")
		b.e.Emit(0x5f) // pop rdi
		b.call(trRealFatalV2)
		b.label("fail")
		exit(91)
	})
	function(trRealFatalV2, b.emitFatal)
	function(ownerConsumeSymbolV1, b.emitConsume)
	if err := b.resolve(); err != nil {
		t.Fatal(err)
	}
	for _, patch := range calls {
		name := patch.name
		if name == OwnerMemoryDomainReclaimSymbolV1 {
			name = trReclaimStubV2
		}
		target, ok := offsets[name]
		if !ok {
			t.Fatalf("harness call target %q is undefined", patch.name)
		}
		if err := x64.PatchRel32(e.Buf, patch.at, target); err != nil {
			t.Fatal(err)
		}
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "task-result-transport-v2", Code: e.Buf,
		Data: make([]byte, ownerDataBytesV1), Relocs: b.relocations(),
		RequirementProfile: &profile,
	}
	for name, offset := range offsets {
		symbol := tobj.Symbol{
			Name: name, Offset: uint32(offset), Section: tobj.SymbolSectionCodeV1,
		}
		if name == "main" {
			symbol.HasSignature, symbol.ReturnSlots = true, 1
		}
		object.Symbols = append(object.Symbols, symbol)
	}
	image, err := linker.LinkLinuxX64([]*tobj.Object{object}, "main")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if root := os.Getenv("GOTMPDIR"); root != "" {
		dir, err = os.MkdirTemp(root, "task-result-v2-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
	}
	path := filepath.Join(dir, "task-result-transport-v2")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	return path
}

// trRunV2 runs the harness under a 10 s limit.
func trRunV2(t *testing.T, path string, fixture []byte) (int, []byte, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	command := exec.CommandContext(ctx, "bash", "-c",
		`ulimit -v 1600000; exec "$1"`, "task-result-v2", path)
	command.Stdin = bytes.NewReader(fixture)
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	var err error
wait:
	for {
		select {
		case err = <-done:
			break wait
		case <-ticker.C:
			status, readErr := os.ReadFile(filepath.Join("/proc",
				strconv.Itoa(command.Process.Pid), "status"))
			if readErr == nil && strings.Contains(string(status), "State:\tT ") {
				_ = command.Process.Signal(syscall.SIGCONT)
			}
		}
	}
	if ctx.Err() != nil {
		t.Fatalf("harness timed out: %v", ctx.Err())
	}
	exit := 0
	if err != nil {
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		exit = exitErr.ExitCode()
	}
	return exit, stdout.Bytes(), stderr.String()
}

func trRunOKV2(t *testing.T, path string, fixture []byte) []byte {
	t.Helper()
	exit, out, stderr := trRunV2(t, path, fixture)
	if exit != 0 || len(out) != trFixtureBytesV2 || stderr != "" {
		t.Fatalf("exit=%d stdout=%d bytes stderr=%q", exit, len(out), stderr)
	}
	return out
}

func trStatusV2(out []byte, op int) (uint64, uint64) {
	at := trOpsV2 + op*trOpBytesV2
	return trGetV2(out, at+64), trGetV2(out, at+72)
}

// trUnchangedV2 requires every fixture byte except the op results to be the
// input's.
func trUnchangedV2(t *testing.T, in, out []byte, ops int) {
	t.Helper()
	masked := append([]byte(nil), out...)
	for op := 0; op < ops; op++ {
		at := trOpsV2 + op*trOpBytesV2 + 64
		copy(masked[at:at+16], in[at:at+16])
	}
	if !bytes.Equal(masked, in) {
		for index := range in {
			if masked[index] != in[index] {
				t.Fatalf("fixture changed first at offset %d: %#x -> %#x",
					index, in[index], masked[index])
			}
		}
	}
}

// This campaign executes the ported native activation, publication, join/drop
// and physical-close functions. Its Memory provider is a recording fixture,
// not the real memrt provider; it is not compiled source-Task acceptance.
func TestTaskResultTransportBirthReleaseCampaignNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, scenario := range []struct {
		name    string
		join    bool
		cancel  uint64
		failure uint32
		cycles  int
	}{
		{"join_fixture_1000", true, 0, 0, 1000},
		{"unjoined_fixture", false, 0, 0, 1},
		{"cancelled_terminal_fixture", false, 1, 0, 1},
		{"failed_terminal_fixture", false, 0, 7, 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var totalBirths, totalReleases uint64
			for cycle := 0; cycle < scenario.cycles; cycle++ {
				ops := []trOpV2{
					{kind: trOpActivateV2, args: [6]uint64{trRecordV2(), trSlotV2, 1, 0, 136}},
					{kind: trOpOwnedSpawnV2, args: [6]uint64{runtimeabi.MemoryProcessRootDomainHandleV2,
						runtimeabi.MemoryProcessRootAllocatorAuthorityV1, 123, trFixtureBaseV2 + trHandleV2}},
					{kind: trOpBeginV2, args: [6]uint64{trSlotV2, 1, 1, 24}},
					{kind: trOpValueCreateV2},
					{kind: trOpPublishV2},
					{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2, scenario.cancel}},
				}
				if cycle == 0 {
					ops = append([]trOpV2{{kind: trOpStopV2}}, ops...)
				}
				if scenario.join {
					ops = append(ops, trJoinOpV2(1, 64))
				} else if scenario.cancel == 0 && scenario.failure == 0 {
					ops = append(ops, trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, 1}})
				}
				ops = append(ops, trConsumeOpV2(ownerConsumeDropV1))
				if scenario.join {
					ops = append(ops, trOpV2{kind: trOpCallerDropV2})
				}
				ops = append(ops, trConsumeOpV2(ownerConsumeDropV1))
				fresh := trFixtureV2(ops)
				in := make([]byte, trFixtureBytesV2)
				copy(in[:trSchedV2], fresh[:trSchedV2])
				trPutV2(in, trSchedV2+schedActorsPtrOff, trFixtureBaseV2+trActorsV2)
				binary.LittleEndian.PutUint32(in[trSchedV2+schedCurrentIdxOff:], trSlotV2)
				record := int(trRecordV2() - trFixtureBaseV2)
				binary.LittleEndian.PutUint32(in[record+actorExitCodeOff:], scenario.failure)
				out := trRunOKV2(t, path, in)
				trAllOKV2(t, out, len(ops))
				births, begins, finishes := trGetV2(out, trAllocCallsV2),
					trGetV2(out, trBeginCallsV2), trGetV2(out, trFinishCallsV2)
				if births != 3 || begins != births || finishes != births {
					t.Fatalf("cycle %d: native births=%d drop_begin=%d drop_finish=%d",
						cycle, births, begins, finishes)
				}
				for allocation := 0; allocation < 3; allocation++ {
					at := trBirthLogV2 + allocation*48
					ptr, token := trGetV2(out, at), trGetV2(out, at+8)
					if ptr == 0 || token != uint64(0x7101+allocation) ||
						trGetV2(out, at+24) != trDomainV2 || trGetV2(out, at+32) != trAuthorityV2 {
						t.Fatalf("cycle %d: birth %d has an invalid tuple", cycle, allocation)
					}
					var beginCount, finishCount int
					for release := 0; release < 3; release++ {
						if trGetV2(out, trBeginLogV2+8*release) == ptr {
							beginCount++
						}
						if trGetV2(out, trFinishLogV2+8*release) == ptr {
							finishCount++
						}
					}
					if beginCount != 1 || finishCount != 1 {
						t.Fatalf("cycle %d: birth %d released %d/%d times",
							cycle, allocation, beginCount, finishCount)
					}
				}
				wantMoves := uint64(0)
				if scenario.join {
					wantMoves = 1
				}
				if trGetV2(out, trMoveCallsV2) != wantMoves ||
					trGetV2(out, trCloseCallsV2) != 1 || trGetV2(out, trReclaimCallsV2) != 0 ||
					trGetV2(out, trRowV2()+rowOwnedControlV1)&255 != 0 ||
					trGetV2(out, trRowV2()+rowMemoryDomainV1) != 0 ||
					trGetV2(out, trRowV2()+rowMemoryAuthorityV1) != 0 ||
					trGetV2(out, record+ownerRecordRowOffV1) != 0 ||
					binary.LittleEndian.Uint32(out[trActorsV2+ownerRecordChildrenOffV1:]) != 0 {
					t.Fatalf("cycle %d: owner teardown or move count is incorrect", cycle)
				}
				if scenario.join && (trGetV2(out, trFinishArgsV2+16) !=
					runtimeabi.MemoryProcessRootDomainHandleV2 || trGetV2(out, trFinishArgsV2+24) !=
					runtimeabi.MemoryProcessRootAllocatorAuthorityV1) {
					t.Fatal("caller did not release the joined value with its own owner pair")
				}
				totalBirths += births
				totalReleases += finishes
			}
			t.Logf("native fixture cycles=%d allocation births=%d releases=%d "+
				"result births=%d result releases=%d",
				scenario.cycles, totalBirths, totalReleases, scenario.cycles, scenario.cycles)
		})
	}
}

func TestTaskResultTransportPhysicalCloseRetryNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := append(trChainV2(trEntriesV2(), 24),
		trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}})
	consumed := trRunOKV2(t, path, trFixtureV2(ops))
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusBusy, runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty,
	} {
		t.Run(strconv.Itoa(int(status)), func(t *testing.T) {
			in := append([]byte(nil), consumed...)
			clear(in[trOpsV2 : trOpsV2+trOpBytesV2])
			trPutV2(in, trOpCountV2, 1)
			trPutV2(in, trOpsV2, trOpConsumeV2)
			trPutV2(in, trOpsV2+8, trRecordV2())
			trPutV2(in, trOpsV2+16, ownerConsumeDropV1)
			trPutV2(in, trBeginStatusV2, uint64(status))
			out := trRunOKV2(t, path, in)
			got, _ := trStatusV2(out, 0)
			row := trRowV2()
			if got != uint64(status) ||
				trGetV2(out, row+rowOwnedControlV1) != trGetV2(in, row+rowOwnedControlV1) ||
				trGetV2(out, row+rowCompletionV1) != trGetV2(in, row+rowCompletionV1) ||
				!bytes.Equal(out[row+rowGenerationV1:row+rowOwnedControlV1],
					in[row+rowGenerationV1:row+rowOwnedControlV1]) ||
				!bytes.Equal(out[row+rowOwnedGenV1:row+rowBytesV1], in[row+rowOwnedGenV1:row+rowBytesV1]) ||
				trGetV2(out, trActorsV2+ownerRecordLeaseOffV1) != 0 ||
				trGetV2(out, trReclaimCallsV2) != 0 {
				t.Fatal("recoverable physical close changed the retained owner, " +
					"reclaimed storage, or held its lease")
			}
			trPutV2(out, trBeginStatusV2, 0)
			closed := trRunOKV2(t, path, out)
			if got, _ := trStatusV2(closed, 0); got != 0 ||
				trGetV2(closed, row+rowOwnedControlV1)&255 != 0 || trGetV2(closed, trCloseCallsV2) != 2 {
				t.Fatal("physical close did not retry the same retained Task")
			}
		})
	}
}

func trBornOwnedFixtureV2(ops []trOpV2, failure uint32) []byte {
	fresh := trFixtureV2(ops)
	in := make([]byte, trFixtureBytesV2)
	copy(in[:trSchedV2], fresh[:trSchedV2])
	trPutV2(in, trSchedV2+schedActorsPtrOff, trFixtureBaseV2+trActorsV2)
	binary.LittleEndian.PutUint32(in[trSchedV2+schedCurrentIdxOff:], trSlotV2)
	trPutV2(in, trRowV2()+rowGenerationV1, trGenerationV2-1)
	trPutV2(in, trTokenHighV2, 1<<40)
	record := int(trRecordV2() - trFixtureBaseV2)
	binary.LittleEndian.PutUint32(in[record+actorExitCodeOff:], failure)
	return in
}

func trOwnedBornOpsV2() []trOpV2 {
	return []trOpV2{
		{kind: trOpActivateV2, args: [6]uint64{trRecordV2(), trSlotV2, 1, 0, 136}},
		{kind: trOpRunV2, args: [6]uint64{trRecordV2()}},
		{kind: trOpOwnedSpawnV2, args: [6]uint64{runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryProcessRootAllocatorAuthorityV1, 123, trFixtureBaseV2 + trHandleV2}},
		{kind: trOpContextV2, args: [6]uint64{trDomainV2, trAuthorityV2, trSlotV2, trGenerationV2}},
		{kind: trOpOwnedValueV2},
	}
}

func trAssertBornReleaseTuplesV2(t *testing.T, out []byte, moved bool) {
	t.Helper()
	if trGetV2(out, trAllocCallsV2) != 3 || trGetV2(out, trBeginCallsV2) != 3 ||
		trGetV2(out, trFinishCallsV2) != 3 {
		t.Fatalf("births/begins/finishes=%d/%d/%d", trGetV2(out, trAllocCallsV2),
			trGetV2(out, trBeginCallsV2), trGetV2(out, trFinishCallsV2))
	}
	for birth := 0; birth < 3; birth++ {
		at := trBirthLogV2 + 48*birth
		ptr, token := trGetV2(out, at), trGetV2(out, at+8)
		if ptr == 0 || token <= 0xffffffff {
			t.Fatalf("birth %d missing physical token", birth)
		}
		domain, auth := trDomainV2, trAuthorityV2
		if birth == 2 && moved {
			domain, auth = runtimeabi.MemoryProcessRootDomainHandleV2,
				runtimeabi.MemoryProcessRootAllocatorAuthorityV1
		}
		for _, log := range []int{trBeginTuplesV2, trFinishTuplesV2} {
			count := 0
			for release := 0; release < 3; release++ {
				row := log + 32*release
				if trGetV2(out, row) != ptr {
					continue
				}
				count++
				if trGetV2(out, row+8) != token || trGetV2(out, row+16) != domain ||
					trGetV2(out, row+24) != auth {
					t.Fatalf("birth %d released with a substituted tuple", birth)
				}
			}
			if count != 1 {
				t.Fatalf("birth %d released %d times in log %d", birth, count, log)
			}
		}
	}
	if trGetV2(out, trCloseCallsV2) != 1 || trGetV2(out, trReclaimCallsV2) != 0 ||
		trGetV2(out, trRowV2()+rowSlotFlagsV1) != 0 {
		t.Fatal("owner close did not follow exact releases")
	}
}

// Native component evidence only: the recording provider and sized-spawn
// stub do not stand in for compiled Tasks on the real provider.
func TestTaskOwnedEntryAndFullHandleNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, scenario := range []struct {
		name    string
		join    bool
		cancel  uint64
		failure uint32
	}{
		{"joined", true, 0, 0}, {"unjoined", false, 0, 0},
		{"cancelled_constructed", false, 1, 0}, {"failed_constructed", false, 0, 7},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ops := trOwnedBornOpsV2()
			ops = append(ops, trOpV2{kind: trOpStopV2},
				trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2, scenario.cancel}})
			if scenario.join {
				ops = append(ops, trOpV2{kind: trOpOwnedJoinV2, args: [6]uint64{
					runtimeabi.MemoryProcessRootDomainHandleV2, runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
					trFixtureBaseV2 + trHandleV2, trFixtureBaseV2 + trOutputV2, 24}})
			} else if scenario.cancel == 0 && scenario.failure == 0 {
				ops = append(ops, trOpV2{kind: trOpOwnedDropV2, args: [6]uint64{
					runtimeabi.MemoryProcessRootDomainHandleV2, runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
					trFixtureBaseV2 + trHandleV2}})
			}
			ops = append(ops, trConsumeOpV2(ownerConsumeDropV1))
			if scenario.join {
				ops = append(ops, trOpV2{kind: trOpCallerDropV2})
			}
			ops = append(ops, trConsumeOpV2(ownerConsumeDropV1))
			out := trRunOKV2(t, path, trBornOwnedFixtureV2(ops, scenario.failure))
			trAllOKV2(t, out, len(ops))
			trAssertBornReleaseTuplesV2(t, out, scenario.join)
			if scenario.cancel == 0 && scenario.failure == 0 &&
				(trGetV2(out, trHandleV2) != 0 || trGetV2(out, trHandleV2+8) != 0) {
				t.Fatal("committed join/drop did not consume both full handle words")
			}
			t.Log("component births=3 releases=3; result birth=1 release=1; SIGSTOP resumed before teardown")
		})
	}
}

func TestTaskOwnedContextRefusesSubstitutionNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, test := range []struct {
		name   string
		args   [6]uint64
		status uint64
	}{
		{"process_pair", [6]uint64{
			runtimeabi.MemoryProcessRootDomainHandleV2,
			runtimeabi.MemoryProcessRootAllocatorAuthorityV1, trSlotV2, trGenerationV2,
		}, uint64(transportInvalidV2)},
		{"high_generation", [6]uint64{
			trDomainV2, trAuthorityV2, trSlotV2, trGenerationV2 & 0xffffffff,
		}, uint64(transportStaleV2)},
		{"high_slot", [6]uint64{
			trDomainV2, trAuthorityV2, 1<<32 | trSlotV2, trGenerationV2,
		}, uint64(transportInvalidV2)},
		{"wrong_pair", [6]uint64{
			trDomainV2, trAuthorityV2 + 1, trSlotV2, trGenerationV2,
		}, uint64(transportInvalidV2)},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := trFixtureV2([]trOpV2{{kind: trOpContextV2, args: test.args}})
			out := trRunOKV2(t, path, in)
			if status, _ := trStatusV2(out, 0); status != test.status {
				t.Fatalf("status=%d want=%d", status, test.status)
			}
			trUnchangedV2(t, in, out, 1)
		})
	}
}

func TestTaskOwnedAcquireRefusalAndAffineConsumptionNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, test := range []struct {
		name                   string
		generation, moveStatus uint64
		want                   uint64
	}{
		{"commit", trGenerationV2, 0, 0},
		{"same_low_generation", trGenerationV2 & 0xffffffff, 0, uint64(transportStaleV2)},
		{"busy", trGenerationV2,
			uint64(runtimeabi.MemoryRuntimeV2StatusBusy), uint64(runtimeabi.MemoryRuntimeV2StatusBusy)},
		{"budget", trGenerationV2,
			uint64(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded),
			uint64(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)},
	} {
		t.Run(test.name, func(t *testing.T) {
			ops := trOwnedBornOpsV2()
			ops = append(ops, trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}})
			ready := trRunOKV2(t, path, trBornOwnedFixtureV2(ops, 0))
			trPutV2(ready, trHandleV2+8, test.generation)
			trPutV2(ready, trMoveStatusV2, test.moveStatus)
			clear(ready[trOpsV2 : trOpsV2+len(ops)*trOpBytesV2])
			trPutV2(ready, trOpCountV2, 1)
			trPutV2(ready, trOpsV2, trOpAcquireV2)
			trPutV2(ready, trOpsV2+8, runtimeabi.MemoryProcessRootDomainHandleV2)
			trPutV2(ready, trOpsV2+16, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
			trPutV2(ready, trOpsV2+24, trFixtureBaseV2+trHandleV2)
			out := trRunOKV2(t, path, ready)
			if trGetV2(out, trOpsV2+88) != test.want {
				t.Fatalf("acquire status=%d want=%d", trGetV2(out, trOpsV2+88), test.want)
			}
			if test.want != 0 {
				for _, offset := range []int{64, 72, 80} {
					if trGetV2(out, trOpsV2+offset) != 0 {
						t.Fatal("refused acquire exposed a caller result owner")
					}
				}
				if !bytes.Equal(ready[trHandleV2:trHandleV2+16], out[trHandleV2:trHandleV2+16]) {
					t.Fatal("refused acquire consumed the handle")
				}
				return
			}
			if trGetV2(out, trOpsV2+64) != trGetV2(out, trBirthLogV2+96) || trGetV2(out, trOpsV2+72) != 64 ||
				trGetV2(out, trOpsV2+80) != trGetV2(out, trBirthLogV2+104) {
				t.Fatal("committed acquire lost the physical token")
			}
			if trGetV2(out, trHandleV2) != 0 || trGetV2(out, trHandleV2+8) != 0 {
				t.Fatal("acquire retained a consumed handle")
			}
			again := trRunOKV2(t, path, out)
			if trGetV2(again, trOpsV2+88) != uint64(transportInvalidV2) ||
				trGetV2(again, trMoveCallsV2) != 1 ||
				trGetV2(again, trBeginCallsV2) != trGetV2(out, trBeginCallsV2) {
				t.Fatal("second acquire reused a consumed handle")
			}
		})
	}
}

func TestTaskOwnedOpenAndEmptyFailureCleanupNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, test := range []struct {
		name  string
		empty bool
	}{{"open_constructed", false}, {"empty_result_refused", true}} {
		t.Run(test.name, func(t *testing.T) {
			ops := trOwnedBornOpsV2()[:4]
			if test.empty {
				ops = append(ops, trOpV2{kind: trOpEmptyValueV2})
			} else {
				ops = append(ops,
					trOpV2{kind: trOpBeginV2, args: [6]uint64{trSlotV2, trGenerationV2, 1, 24}},
					trOpV2{kind: trOpValueCreateV2},
					trOpV2{kind: trOpAbortV2, args: [6]uint64{trSlotV2, trGenerationV2}})
			}
			cleanup := len(ops) - 1
			ops = append(ops, trOpV2{kind: trOpStopV2},
				trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}},
				trConsumeOpV2(ownerConsumeDropV1), trConsumeOpV2(ownerConsumeDropV1))
			out := trRunOKV2(t, path, trBornOwnedFixtureV2(ops, 7))
			for index := range ops {
				want := uint64(0)
				if index == cleanup && test.empty {
					want = uint64(transportInvalidV2)
				}
				if status, _ := trStatusV2(out, index); status != want {
					t.Fatalf("operation %d status=%d want=%d", index, status, want)
				}
			}
			trAssertBornReleaseTuplesV2(t, out, false)
			if !test.empty && (trGetV2(out, trOpsV2+cleanup*trOpBytesV2+80) != 3 ||
				trGetV2(out, trOpsV2+cleanup*trOpBytesV2+88)&0xffff != lcRunningV1) {
				t.Fatal("constructed result was not released before terminal lifecycle teardown")
			}
		})
	}
}

func TestTaskOwnedDropConsumesFullHandleOnceNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := trOwnedBornOpsV2()
	ops = append(ops, trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}})
	drop := trOpV2{kind: trOpOwnedDropV2, args: [6]uint64{runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryProcessRootAllocatorAuthorityV1, trFixtureBaseV2 + trHandleV2}}
	first := len(ops)
	ops = append(ops, drop, drop, trConsumeOpV2(ownerConsumeDropV1))
	out := trRunOKV2(t, path, trBornOwnedFixtureV2(ops, 0))
	for index := range ops {
		want := uint64(0)
		if index == first+1 {
			want = uint64(transportInvalidV2)
		}
		if got, _ := trStatusV2(out, index); got != want {
			t.Fatalf("operation %d status=%d want=%d", index, got, want)
		}
	}
	trAssertBornReleaseTuplesV2(t, out, false)
}

func TestTaskOwnedAbortRejectsHiddenPublishedEntryNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := trOwnedBornOpsV2()
	ready := trRunOKV2(t, path, trBornOwnedFixtureV2(ops, 0))
	result := int(trGetV2(ready, trRowV2()+rowTaskResultV1) - trFixtureBaseV2)
	binary.LittleEndian.PutUint32(ready[result+hdrNextV2:], 0)
	clear(ready[trOpsV2 : trOpsV2+len(ops)*trOpBytesV2])
	trPutV2(ready, trOpCountV2, 1)
	trPutV2(ready, trOpsV2, trOpAbortV2)
	trPutV2(ready, trOpsV2+8, trSlotV2)
	trPutV2(ready, trOpsV2+16, trGenerationV2)
	out := trRunOKV2(t, path, ready)
	if status, _ := trStatusV2(out, 0); status != uint64(transportStaleV2) {
		t.Fatalf("abort status=%d", status)
	}
	for _, span := range [][2]int{{trRowV2(), trRowV2() + rowBytesV1}, {result, result + 136}} {
		if !bytes.Equal(ready[span[0]:span[1]], out[span[0]:span[1]]) {
			t.Fatal("malformed publication was claimed or released")
		}
	}
	if trGetV2(out, trFinishCallsV2) != trGetV2(ready, trFinishCallsV2) {
		t.Fatal("corrupt entry count hid an owner from release")
	}
}

func trEntriesV2() []TaskResultTransferEntryV1 {
	return []TaskResultTransferEntryV1{
		{AllocationToken: 0xa1, PayloadPointer: trFixtureBaseV2 + trEntryDataV2,
			SourceDomain: trDomainV2, SourceAuthority: trAuthorityV2, LogicalBytes: 100},
		{AllocationToken: 0xa2, PayloadPointer: trFixtureBaseV2 + trEntryDataV2 + 256,
			SourceDomain: trDomainV2, SourceAuthority: trAuthorityV2, LogicalBytes: 200},
	}
}

// (1) A two-entry result reaches TASK_RESULT_OWNED and RESULT_READY, and the
// published state is the Go model's for the same inputs.
func TestTaskResultTransportPublishNativeV2(t *testing.T) {
	const resultBytes = 24
	entries := trEntriesV2()
	ops := []trOpV2{{kind: trOpBeginV2, args: [6]uint64{trSlotV2, trGenerationV2, 2, resultBytes}}}
	for index, entry := range entries {
		ops = append(ops, trOpV2{kind: trOpEntryV2, args: [6]uint64{
			uint64(index), entry.AllocationToken, entry.PayloadPointer, entry.LogicalBytes,
		}})
	}
	ops = append(ops, trOpV2{kind: trOpPublishV2})
	in := trFixtureV2(ops)
	out := trRunOKV2(t, trProgramV2(t), in)
	base, row := trFixtureBaseV2, trRowV2()
	span := runtimeabi.TaskResultTransportV2SpanOffsetFor(2)
	for op := range ops {
		status, rdx := trStatusV2(out, op)
		want := uint64(0)
		if op == 0 {
			want = base + trResultV2 + span
		}
		if status != 0 || rdx != want {
			t.Fatalf("op %d: status=%d rdx=%#x, want 0 and %#x", op, status, rdx, want)
		}
	}
	// Owned region: the Go region model after the same transitions.
	var region ActorTaskOwnedRegionV1
	region.Control.Store(trGetV2(in, row+rowOwnedControlV1))
	copy(region.Payload[:], in[row+rowOwnedControlV1+8:row+rowOwnedControlV1+256])
	for _, step := range [][2]ActorTaskOwnedStateV1{
		{ActorTaskOwnedTaskOwnedV1, ActorTaskOwnedTaskFinalizingV1},
		{ActorTaskOwnedTaskFinalizingV1, ActorTaskOwnedTaskResultOwnedV1},
	} {
		if err := region.CompareAndSwapOwnedStateV1(step[0], step[1], 1); err != nil {
			t.Fatal(err)
		}
	}
	copy(region.Payload[24:32], make([]byte, 8))  // payload_bytes
	copy(region.Payload[40:80], make([]byte, 40)) // payload allocation record
	digest, err := ActorTaskOwnedDigestV1(&region, ActorSlotKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	copy(region.Payload[216:248], digest[:])
	var want [256]byte
	binary.LittleEndian.PutUint64(want[:8], region.Control.Load())
	copy(want[8:], region.Payload[:])
	if got := out[row+rowOwnedControlV1 : row+rowOwnedControlV1+256]; !bytes.Equal(got, want[:]) {
		t.Fatalf("owned region\n got %x\nwant %x", got, want)
	}
	if trGetV2(out, row+rowTypedStateRootV2) != base+trResultV2 {
		t.Fatal("ActorSlot root alias does not name the result allocation")
	}
	// Completion word and counts: the structured Go model's snapshot.
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	generation := admitStructuredTestTaskV1(t, runtime, root, trSlotV2, false)
	if err := runtime.PublishTaskTerminalWorkV1(trSlotV2, generation); err != nil {
		t.Fatal(err)
	}
	builder, err := runtime.BeginTaskTerminalPublicationV1(TaskTerminalPublicationV1{
		TaskSlot: trSlotV2, TaskGeneration: generation,
		ResultBytes: make([]byte, resultBytes), TransferEntries: entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskResultReadyV1(builder); err != nil {
		t.Fatal(err)
	}
	model, err := runtime.TaskResultSnapshotV1(trSlotV2, generation)
	if err != nil {
		t.Fatal(err)
	}
	state, wait, epoch, ok := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if !ok || state != model.ResultState || wait != model.WaitState ||
		epoch != model.CompletionEpoch {
		t.Fatalf("completion %v/%v/%d, model %+v", state, wait, epoch, model)
	}
	header := out[trResultV2:]
	if binary.LittleEndian.Uint32(header[0:]) != runtimeabi.TaskResultTransportV2StatePublished ||
		uint32(model.TransferEntryCount) != binary.LittleEndian.Uint32(header[4:]) ||
		binary.LittleEndian.Uint32(header[8:]) != 2 ||
		trGetV2(header, 16) != model.ResultBytes ||
		trGetV2(header, 24) != model.TransferLogicalBytes ||
		trGetV2(header, 32) != trGenerationV2 || trGetV2(header, 40) != span {
		t.Fatalf("header %x, model %+v", header[:64], model)
	}
	for index, entry := range entries {
		at := runtimeabi.TaskResultTransportV2HeaderBytes + index*48
		got := []uint64{
			trGetV2(header, at), trGetV2(header, at+8), trGetV2(header, at+16),
			trGetV2(header, at+24), trGetV2(header, at+32), trGetV2(header, at+40),
		}
		wantEntry := []uint64{entry.AllocationToken, entry.PayloadPointer,
			entry.SourceDomain, entry.SourceAuthority, entry.LogicalBytes, 0}
		for field := range got {
			if got[field] != wantEntry[field] {
				t.Fatalf("entry %d = %#x, want %#x", index, got, wantEntry)
			}
		}
	}
	for index := int(span); index < trResultCapV2; index++ {
		if header[index] != trSpanFillV2 {
			t.Fatalf("result span byte %d changed", index)
		}
	}
	// Payload: drop_begin, scrub, drop_finish with its own four-tuple.
	tuple := []uint64{base + trPayloadV2, trPayloadTokV2, trDomainV2, trAuthorityV2}
	for index, value := range tuple {
		if trGetV2(out, trBeginArgsV2+8*index) != value ||
			trGetV2(out, trFinishArgsV2+8*index) != value {
			t.Fatalf("drop four-tuple field %d differs", index)
		}
	}
	if trGetV2(out, trBeginCallsV2) != 1 || trGetV2(out, trFinishCallsV2) != 1 ||
		trGetV2(out, trFinishSeenV2) != 0 {
		t.Fatal("payload was not scrubbed between drop_begin and drop_finish once")
	}
	if !bytes.Equal(out[trPayloadV2:trPayloadV2+8], make([]byte, 8)) ||
		!bytes.Equal(out[trPayloadV2+8:trPayloadV2+64], in[trPayloadV2+8:trPayloadV2+64]) {
		t.Fatal("payload scrub is not exactly max(1, payload_bytes)")
	}
}

// (2) begin on a region that is not TASK_OWNED is refused, state unchanged.
func TestTaskResultTransportBeginRefusesNonOwnedNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, scenario := range []struct {
		name  string
		state ActorTaskOwnedStateV1
		gen   uint64
	}{
		{"finalizing", ActorTaskOwnedTaskFinalizingV1, trGenerationV2},
		{"result-owned", ActorTaskOwnedTaskResultOwnedV1, trGenerationV2},
		{"both-allocated", ActorTaskOwnedTaskBothAllocatedV1, trGenerationV2},
		{"stale-generation", ActorTaskOwnedTaskOwnedV1, trGenerationV2 + 1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			in := trFixtureV2([]trOpV2{{kind: trOpBeginV2,
				args: [6]uint64{trSlotV2, scenario.gen, 0, 8}}})
			control, _ := EncodeActorTaskOwnedControlV1(scenario.state, 1)
			trPutV2(in, trRowV2()+rowOwnedControlV1, control)
			out := trRunOKV2(t, path, in)
			status, _ := trStatusV2(out, 0)
			if status != uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
				t.Fatalf("status %d", status)
			}
			trUnchangedV2(t, in, out, 1)
		})
	}
}

// (3) entry_count 257 and result_bytes 8,388,609 are refused (:450-452).
func TestTaskResultTransportBeginRefusesPlanBoundsNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, scenario := range []struct {
		name          string
		count, result uint64
		status        runtimeabi.MemoryRuntimeV2StatusCode
	}{
		{"entries-257", 257, 8, runtimeabi.MemoryRuntimeV2StatusResourceExhausted},
		{"bytes-8388609", 0, 8388609, runtimeabi.MemoryRuntimeV2StatusInvalidArgument},
		{"envelope-too-small", 1, trResultCapV2, runtimeabi.MemoryRuntimeV2StatusBufferTooSmall},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			in := trFixtureV2([]trOpV2{{kind: trOpBeginV2,
				args: [6]uint64{trSlotV2, trGenerationV2, scenario.count, scenario.result}}})
			out := trRunOKV2(t, path, in)
			status, _ := trStatusV2(out, 0)
			if status != uint64(scenario.status) {
				t.Fatalf("status %d, want %d", status, scenario.status)
			}
			trUnchangedV2(t, in, out, 1)
		})
	}
}

// (4) A duplicate token is refused (nonalias, :464), as are a duplicate
// pointer and an out-of-order index; the refused entry changes nothing.
func TestTaskResultTransportEntryRefusesDuplicateTokenNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, scenario := range []struct {
		name   string
		second [6]uint64
	}{
		{"duplicate-token", [6]uint64{1, 0xa1, 0x7000200, 200}},
		{"duplicate-pointer", [6]uint64{1, 0xa2, 0x7000100, 200}},
		{"duplicate-index", [6]uint64{0, 0xa2, 0x7000200, 200}},
		{"out-of-order", [6]uint64{2, 0xa2, 0x7000200, 200}},
		{"interior-flag", [6]uint64{1, 0xa2, 0x7000200, 200, 1}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ops := []trOpV2{
				{kind: trOpBeginV2, args: [6]uint64{trSlotV2, trGenerationV2, 3, 8}},
				{kind: trOpEntryV2, args: [6]uint64{0, 0xa1, 0x7000100, 100}},
				{kind: trOpEntryV2, args: scenario.second},
			}
			first := trRunOKV2(t, path, trFixtureV2(ops[:2]))
			out := trRunOKV2(t, path, trFixtureV2(ops))
			status, _ := trStatusV2(out, 2)
			if status != uint64(runtimeabi.MemoryRuntimeV2StatusInvalidArgument) {
				t.Fatalf("status %d", status)
			}
			// Only the third op's result differs from the two-op run.
			masked := append([]byte(nil), out...)
			copy(masked[trOpsV2+2*trOpBytesV2:], make([]byte, trOpBytesV2))
			masked[trOpCountV2] = 2
			if !bytes.Equal(masked, first) {
				t.Fatal("a refused entry changed the transport")
			}
		})
	}
}

// (5) A raw drop_begin failure leaves TASK_FINALIZING with the payload
// byte-identical and returns the raw status (the note's publish rule, as
// task_scope_result_v1.go:244-258 returns with BUILDING). A drop_finish failure
// comes after the scrub and is an owner fatal: exit 70, site b9.
func TestTaskResultTransportPublishDropFailureNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := []trOpV2{
		{kind: trOpBeginV2, args: [6]uint64{trSlotV2, trGenerationV2, 0, 8}},
		{kind: trOpPublishV2},
	}
	in := trFixtureV2(ops)
	busy := uint64(runtimeabi.MemoryRuntimeV2StatusBusy)
	trPutV2(in, trBeginStatusV2, busy)
	out := trRunOKV2(t, path, in)
	if status, _ := trStatusV2(out, 1); status != busy {
		t.Fatalf("publish status %d", status)
	}
	row := trRowV2()
	state, epoch, ok := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, valid := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if !ok || state != ActorTaskOwnedTaskFinalizingV1 || epoch != 1 || !valid ||
		result != TaskResultBuildingV1 {
		t.Fatalf("state %v epoch %d completion %v", state, epoch, result)
	}
	if !bytes.Equal(out[trPayloadV2:trPayloadV2+64], in[trPayloadV2:trPayloadV2+64]) ||
		!bytes.Equal(out[row+rowTaskPayloadLenV1:row+rowTaskResultV1],
			in[row+rowTaskPayloadLenV1:row+rowTaskResultV1]) ||
		trGetV2(out, trFinishCallsV2) != 0 || trGetV2(out, row+rowTypedStateRootV2) != 0 ||
		binary.LittleEndian.Uint32(out[trResultV2:]) != runtimeabi.TaskResultTransportV2StateOpen {
		t.Fatal("a failed payload drop did not retain the payload")
	}
	fatal := trFixtureV2(ops)
	trPutV2(fatal, trFinishStatusV2, busy)
	exit, stdout, stderr := trRunV2(t, path, fatal)
	if exit != 70 || len(stdout) != 0 || stderr != OwnerMemoryFatalMarkerV1+"B9\n" {
		t.Fatalf("drop_finish failure: exit=%d stdout=%d stderr=%q", exit, len(stdout), stderr)
	}
}

func trRecordV2() uint64 {
	return trFixtureBaseV2 + trActorsV2 + trSlotV2<<actorSizeShift
}

// trChainV2 is begin, the given entries in order, publish and the owner
// terminal of the published Task, which retains it CLOSED.
func trChainV2(entries []TaskResultTransferEntryV1, resultBytes uint64) []trOpV2 {
	ops := []trOpV2{{kind: trOpBeginV2, args: [6]uint64{
		trSlotV2, trGenerationV2, uint64(len(entries)), resultBytes,
	}}}
	for index, entry := range entries {
		ops = append(ops, trOpV2{kind: trOpEntryV2, args: [6]uint64{
			uint64(index), entry.AllocationToken, entry.PayloadPointer, entry.LogicalBytes,
		}})
	}
	return append(ops, trOpV2{kind: trOpPublishV2},
		trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}})
}

// trJoinOpV2 joins from main with the process pair into the output area.
func trJoinOpV2(generation, capacity uint64) trOpV2 {
	return trOpV2{kind: trOpJoinV2, args: [6]uint64{
		runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		trSlotV2, generation, trFixtureBaseV2 + trOutputV2, capacity,
	}}
}

// trValueV2 is the result value the Task constructs in its span.
func trValueV2(fixture []byte, entries int, size int) []byte {
	value := make([]byte, size)
	for index := range value {
		value[index] = byte(0xc0 + index)
	}
	span := trResultV2 + int(runtimeabi.TaskResultTransportV2SpanOffsetFor(uint64(entries)))
	copy(fixture[span:], value)
	return value
}

// trAllOKV2 requires every op but the listed ones to return OK.
func trAllOKV2(t *testing.T, out []byte, ops int, except ...int) {
	t.Helper()
	for op := 0; op < ops; op++ {
		skip := false
		for _, index := range except {
			skip = skip || index == op
		}
		if status, _ := trStatusV2(out, op); !skip && status != 0 {
			t.Fatalf("op %d status %d", op, status)
		}
	}
}

// trConsumedRegionV2 is the Go region model after publish and consumption:
// the published region, DROPPING, DOMAIN_CLOSE_REQUESTED, the result
// envelope record and bytes cleared and a fresh owner digest.
func trConsumedRegionV2(t *testing.T, in []byte) [256]byte {
	t.Helper()
	row := trRowV2()
	var region ActorTaskOwnedRegionV1
	region.Control.Store(trGetV2(in, row+rowOwnedControlV1))
	copy(region.Payload[:], in[row+rowOwnedControlV1+8:row+rowOwnedControlV1+256])
	for _, step := range [][2]ActorTaskOwnedStateV1{
		{ActorTaskOwnedTaskOwnedV1, ActorTaskOwnedTaskFinalizingV1},
		{ActorTaskOwnedTaskFinalizingV1, ActorTaskOwnedTaskResultOwnedV1},
		{ActorTaskOwnedTaskResultOwnedV1, ActorTaskOwnedDroppingV1},
		{ActorTaskOwnedDroppingV1, ActorTaskOwnedDomainCloseRequestedV1},
	} {
		if err := region.CompareAndSwapOwnedStateV1(step[0], step[1], 1); err != nil {
			t.Fatal(err)
		}
	}
	copy(region.Payload[24:32], make([]byte, 8))   // payload_bytes
	copy(region.Payload[32:40], make([]byte, 8))   // result_bytes
	copy(region.Payload[40:120], make([]byte, 80)) // both allocation records
	digest, err := ActorTaskOwnedDigestV1(&region, ActorSlotKindTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	copy(region.Payload[216:248], digest[:])
	var want [256]byte
	binary.LittleEndian.PutUint64(want[:8], region.Control.Load())
	copy(want[8:], region.Payload[:])
	return want
}

// trModelJoinV2 runs the structured Go model to the same join.
func trModelJoinV2(
	t *testing.T, value []byte, entries []TaskResultTransferEntryV1, drop bool,
) ([]byte, TaskResultSnapshotV1) {
	t.Helper()
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	generation := admitStructuredTestTaskV1(t, runtime, root, trSlotV2, drop)
	if err := runtime.PublishTaskTerminalWorkV1(trSlotV2, generation); err != nil {
		t.Fatal(err)
	}
	if err := runtime.PublishTaskTerminalV1(TaskTerminalPublicationV1{
		TaskSlot: trSlotV2, TaskGeneration: generation,
		ResultBytes: value, TransferEntries: entries,
	}); err != nil {
		t.Fatal(err)
	}
	output := make([]byte, len(value))
	var err error
	if drop {
		err = runtime.DropTaskResultV1(trSlotV2, generation)
	} else {
		err = runtime.JoinTaskResultV1(trSlotV2, generation, output, TaskResultTransferOKV1)
	}
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := runtime.TaskResultSnapshotV1(trSlotV2, generation)
	if err != nil {
		t.Fatal(err)
	}
	return output, snapshot
}

// trConsumedStateV2 compares the native end state with the Go models.
func trConsumedStateV2(t *testing.T, in, out []byte, model TaskResultSnapshotV1) {
	t.Helper()
	row := trRowV2()
	want := trConsumedRegionV2(t, in)
	if got := out[row+rowOwnedControlV1 : row+rowOwnedControlV1+256]; !bytes.Equal(got, want[:]) {
		t.Fatalf("owned region\n got %x\nwant %x", got, want)
	}
	state, wait, epoch, ok := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if !ok || state != TaskResultConsumedV1 || state != model.ResultState ||
		wait != model.WaitState || epoch != model.CompletionEpoch {
		t.Fatalf("completion %v/%v/%d, model %+v", state, wait, epoch, model)
	}
	if trGetV2(out, row+rowTypedStateRootV2) != 0 {
		t.Fatal("the root alias still names the result allocation")
	}
	// The result envelope was scrubbed between drop_begin and drop_finish.
	if !bytes.Equal(out[trResultV2:trResultV2+trResultCapV2], make([]byte, trResultCapV2)) ||
		trGetV2(out, trFinishSeenV2) != 0 ||
		trGetV2(out, trBeginLogV2+8*(int(trGetV2(out, trBeginCallsV2))-1)) !=
			trFixtureBaseV2+trResultV2 ||
		trGetV2(out, trFinishLogV2+8*(int(trGetV2(out, trFinishCallsV2))-1)) !=
			trFixtureBaseV2+trResultV2 {
		t.Fatal("the result envelope was not dropped, scrubbed and finished last")
	}
	if lifecycle := trGetV2(out, row+rowLifecycleV1) & 0xffff; lifecycle != lcClosedV1 {
		t.Fatalf("lifecycle %#x", lifecycle)
	}
}

// (6) A two-entry join moves exactly the two nested allocations to the
// joiner's pair, copies the value and ends as the Go models do.
func TestTaskResultTransportJoinNativeV2(t *testing.T) {
	entries := trEntriesV2()
	ops := append(trChainV2(entries, 24), trJoinOpV2(trGenerationV2, 64))
	in := trFixtureV2(ops)
	value := trValueV2(in, len(entries), 24)
	out := trRunOKV2(t, trProgramV2(t), in)
	trAllOKV2(t, out, len(ops))
	if _, rdx := trStatusV2(out, len(ops)-1); rdx != 24 {
		t.Fatalf("join returned %d result bytes", rdx)
	}
	output, model := trModelJoinV2(t, value, entries, false)
	if got := out[trOutputV2 : trOutputV2+24]; !bytes.Equal(got, output) ||
		!bytes.Equal(got, value) {
		t.Fatalf("output %x, model %x", got, output)
	}
	trConsumedStateV2(t, in, out, model)
	// One domain_move: the stack DomainMoveEntryV2 table, the process pair,
	// TASK_RESULT, the plan's logical bytes and flags zero.
	args := []uint64{2, runtimeabi.MemoryProcessRootDomainHandleV2,
		runtimeabi.MemoryProcessRootAllocatorAuthorityV1,
		uint64(runtimeabi.MemoryTransferTaskResultV2), 300, 0}
	for index, value := range args {
		if trGetV2(out, trMoveArgsV2+8*index) != value {
			t.Fatalf("domain_move argument %d = %#x, want %#x",
				index, trGetV2(out, trMoveArgsV2+8*index), value)
		}
	}
	if trGetV2(out, trMoveCallsV2) != 1 {
		t.Fatal("domain_move was not called exactly once")
	}
	for index, entry := range entries {
		at := trMoveLogV2 + index*runtimeabi.MemoryMoveEntryV2Size
		got := runtimeabi.MemoryMoveEntryV2{
			Pointer: trGetV2(out, at), Token: trGetV2(out, at+8),
			SourceDomain: trGetV2(out, at+16), SourceAuthority: trGetV2(out, at+24),
		}
		want := runtimeabi.MemoryMoveEntryV2{
			Pointer: entry.PayloadPointer, Token: entry.AllocationToken,
			SourceDomain: entry.SourceDomain, SourceAuthority: entry.SourceAuthority,
		}
		if got != want {
			t.Fatalf("move entry %d = %+v, want %+v", index, got, want)
		}
	}
	// Join moves nested allocations; it never drops them.
	if trGetV2(out, trBeginCallsV2) != 2 || trGetV2(out, trFinishCallsV2) != 2 ||
		!bytes.Equal(out[trEntryDataV2:trEntryDataV2+512], in[trEntryDataV2:trEntryDataV2+512]) {
		t.Fatal("join dropped or scrubbed a moved allocation")
	}
}

// (7) A zero-entry plan skips the Memory move provider (:465).
func TestTaskResultTransportJoinZeroEntrySkipsMoveNativeV2(t *testing.T) {
	ops := append(trChainV2(nil, 16), trJoinOpV2(trGenerationV2, 16))
	in := trFixtureV2(ops)
	value := trValueV2(in, 0, 16)
	out := trRunOKV2(t, trProgramV2(t), in)
	trAllOKV2(t, out, len(ops))
	if trGetV2(out, trMoveCallsV2) != 0 {
		t.Fatal("a zero-entry join called domain_move")
	}
	output, model := trModelJoinV2(t, value, nil, false)
	if !bytes.Equal(out[trOutputV2:trOutputV2+16], output) {
		t.Fatal("zero-entry join output differs from the model")
	}
	trConsumedStateV2(t, in, out, model)
}

// (8) drop releases the plan's entries in reverse index order, each scrubbed
// between drop_begin and drop_finish, and never calls domain_move.
func TestTaskResultTransportDropReverseOrderNativeV2(t *testing.T) {
	entries := trEntriesV2()
	ops := append(trChainV2(entries, 24),
		trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}})
	in := trFixtureV2(ops)
	for index := 0; index < 512; index++ {
		in[trEntryDataV2+index] = 0xee
	}
	value := trValueV2(in, len(entries), 24)
	out := trRunOKV2(t, trProgramV2(t), in)
	trAllOKV2(t, out, len(ops))
	payload := trFixtureBaseV2 + trPayloadV2
	result := trFixtureBaseV2 + trResultV2
	order := []uint64{payload, entries[1].PayloadPointer, entries[0].PayloadPointer, result}
	for _, log := range []int{trBeginLogV2, trFinishLogV2} {
		for index, want := range order {
			if got := trGetV2(out, log+8*index); got != want {
				t.Fatalf("release %d at log %d = %#x, want %#x", index, log, got, want)
			}
		}
	}
	if trGetV2(out, trBeginCallsV2) != 4 || trGetV2(out, trFinishCallsV2) != 4 ||
		trGetV2(out, trMoveCallsV2) != 0 {
		t.Fatal("drop call counts differ")
	}
	for index, entry := range entries {
		at := int(entry.PayloadPointer - trFixtureBaseV2)
		scrubbed := int(entry.LogicalBytes)
		if !bytes.Equal(out[at:at+scrubbed], make([]byte, scrubbed)) ||
			!bytes.Equal(out[at+scrubbed:at+256], in[at+scrubbed:at+256]) {
			t.Fatalf("entry %d scrub is not exactly its logical bytes", index)
		}
	}
	_, model := trModelJoinV2(t, value, entries, true)
	model.ResultState = TaskResultConsumedV1
	trConsumedStateV2(t, in, out, model)
}

// trPrefixV2 requires out to equal the run of ops[:len-1] except the last
// op's record and the op count.
func trPrefixV2(t *testing.T, path string, ops []trOpV2, out []byte) {
	t.Helper()
	prefix := trFixtureV2(ops[:len(ops)-1])
	trValueV2(prefix, 2, 24)
	first := trRunOKV2(t, path, prefix)
	masked := append([]byte(nil), out...)
	last := trOpsV2 + (len(ops)-1)*trOpBytesV2
	copy(masked[last:last+trOpBytesV2], make([]byte, trOpBytesV2))
	trPutV2(masked, trOpCountV2, uint64(len(ops)-1))
	if !bytes.Equal(masked, first) {
		for index := range first {
			if masked[index] != first[index] {
				t.Fatalf("refused op changed offset %d: %#x -> %#x",
					index, first[index], masked[index])
			}
		}
	}
}

// (9) Output capacity below result_bytes is refused with BufferTooSmall
// before the claim; state and bytes stay the published ones.
func TestTaskResultTransportJoinRefusesCapacityNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 23))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	out := trRunOKV2(t, path, in)
	if status, _ := trStatusV2(out, len(ops)-1); status !=
		uint64(runtimeabi.MemoryRuntimeV2StatusBufferTooSmall) {
		t.Fatalf("status %d", status)
	}
	trPrefixV2(t, path, ops, out)
}

// (10) A stale generation is refused for join and drop, nothing written.
func TestTaskResultTransportJoinRefusesStaleGenerationNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, last := range []trOpV2{
		trJoinOpV2(trGenerationV2+1, 64),
		{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2 + 1}},
	} {
		ops := append(trChainV2(trEntriesV2(), 24), last)
		in := trFixtureV2(ops)
		trValueV2(in, 2, 24)
		out := trRunOKV2(t, path, in)
		if status, _ := trStatusV2(out, len(ops)-1); status !=
			uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
			t.Fatalf("op %d status %d", last.kind, status)
		}
		trPrefixV2(t, path, ops, out)
	}
}

// (11) A second join or a drop after CONSUMED is refused, nothing written.
func TestTaskResultTransportJoinAfterConsumedNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, last := range []trOpV2{
		trJoinOpV2(trGenerationV2, 64),
		{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}},
	} {
		ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 64), last)
		in := trFixtureV2(ops)
		trValueV2(in, 2, 24)
		out := trRunOKV2(t, path, in)
		trAllOKV2(t, out, len(ops)-1)
		if status, _ := trStatusV2(out, len(ops)-1); status !=
			uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
			t.Fatalf("op %d status %d", last.kind, status)
		}
		trPrefixV2(t, path, ops, out)
	}
}

// (12) The activation sizes the result envelope from the per-task-type
// constant: 3 entries and 200 bytes begin OK where the legacy 40-byte
// envelope returns BufferTooSmall.
func TestTaskResultTransportSpawnSizedEnvelopeNativeV2(t *testing.T) {
	path := trProgramV2(t)
	size, err := runtimeabi.TaskResultEnvelopeBytesV2(3, 200)
	if err != nil || size != 64+3*48+200 {
		t.Fatalf("envelope bytes %d, %v", size, err)
	}
	for _, scenario := range []struct {
		name     string
		envelope uint64
		status   runtimeabi.MemoryRuntimeV2StatusCode
		usable   uint64
	}{
		{"sized", uint64(size), runtimeabi.MemoryRuntimeV2StatusOK, uint64(size)},
		{"legacy", 0, runtimeabi.MemoryRuntimeV2StatusBufferTooSmall, ownerResultBytesV1},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			ops := []trOpV2{
				{kind: trOpActivateV2, args: [6]uint64{trRecordV2(), trSlotV2, 1, 0,
					scenario.envelope}},
				{kind: trOpBeginV2, args: [6]uint64{trSlotV2, 1, 3, 200}},
			}
			in := make([]byte, trFixtureBytesV2)
			fresh := trFixtureV2(ops)
			copy(in[:trSchedV2], fresh[:trSchedV2])
			trPutV2(in, trSchedV2+schedActorsPtrOff, trFixtureBaseV2+trActorsV2)
			binary.LittleEndian.PutUint32(in[trSchedV2+schedCurrentIdxOff:], trSlotV2)
			out := trRunOKV2(t, path, in)
			if status, _ := trStatusV2(out, 0); status != 0 {
				t.Fatalf("activation status %d", status)
			}
			row := trRowV2()
			if got := trGetV2(out, row+rowTaskResultLenV1); got != scenario.usable ||
				trGetV2(out, trAllocBytesV2+8) != scenario.usable ||
				trGetV2(out, row+rowResultUsableV2) != scenario.usable {
				t.Fatalf("result envelope %d bytes, want %d", got, scenario.usable)
			}
			if status, _ := trStatusV2(out, 1); status != uint64(scenario.status) {
				t.Fatalf("begin status %d, want %d", status, scenario.status)
			}
		})
	}
}

// (13) A v2-published Task passes the legacy terminal block without owner
// fatal 78 and without the worker-return reclaim; a Task whose header is zero
// still runs the legacy block.
func TestTaskResultTransportLegacyTerminalGateNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	ops := trChainV2(trEntriesV2(), 24)
	in := trFixtureV2(ops)
	out := trRunOKV2(t, path, in)
	trAllOKV2(t, out, len(ops))
	row := trRowV2()
	state, _, _ := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	record := int(trRecordV2() - trFixtureBaseV2)
	if state != ActorTaskOwnedTaskResultOwnedV1 || result != TaskResultReadyV1 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcClosedV1 ||
		binary.LittleEndian.Uint32(out[record+ownerRecordPhaseOffV1:]) != 2 ||
		trGetV2(out, trReclaimCallsV2) != 0 ||
		binary.LittleEndian.Uint32(out[trResultV2:]) !=
			runtimeabi.TaskResultTransportV2StatePublished {
		t.Fatalf("gated terminal: state %v completion %v reclaim %d", state, result,
			trGetV2(out, trReclaimCallsV2))
	}
	legacy := trFixtureV2([]trOpV2{terminal})
	out = trRunOKV2(t, path, legacy)
	state, _, _ = DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, _ = DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if state != ActorTaskOwnedTaskResultOwnedV1 || result != TaskResultReadyV1 ||
		trGetV2(out, trReclaimCallsV2) != 1 {
		t.Fatalf("legacy terminal: state %v completion %v reclaim %d", state, result,
			trGetV2(out, trReclaimCallsV2))
	}
}

// (14) The sized spawn wrapper hands its esi envelope bytes to activation in
// r8d; every other spawn wrapper hands 0, which activation maps to the legacy
// 40 bytes (actor_runtime_v1.md:431-433, :450-452).
func TestTaskResultTransportSpawnWrapperEnvelopeArgV2(t *testing.T) {
	for _, scenario := range []struct {
		task, typed, sized bool
		want               []byte
	}{
		{true, false, true, []byte{0x44, 0x8b, 0x44, 0x24, 0x10}}, // mov r8d,[rsp+16]
		{true, false, false, []byte{0x45, 0x31, 0xc0}},            // xor r8d,r8d
		{false, true, false, []byte{0x45, 0x31, 0xc0}},
	} {
		e := &x64.Emitter{}
		var calls []callPatch
		b := newOwnerMemoryEmitterV1(e, &calls)
		b.emitSpawnWrapper("wrapper", scenario.task, scenario.typed, scenario.sized)
		found := false
		for _, patch := range calls {
			if patch.name != ownerActivateSymbolV1 {
				continue
			}
			found = true
			start := patch.at - 1 - len(scenario.want)
			if start < 0 {
				t.Fatalf("%+v: activate call at %d", scenario, patch.at)
			}
			if !bytes.Equal(e.Buf[start:patch.at-1], scenario.want) ||
				e.Buf[patch.at-1] != 0xe8 {
				t.Fatalf("%+v: bytes before activate % x, want % x", scenario,
					e.Buf[start:patch.at], scenario.want)
			}
		}
		if !found {
			t.Fatalf("%+v: no activate call", scenario)
		}
	}
}

// trConsumeOpV2 runs the legacy __tetra_task_owner_consume_v1 on the test
// record in the given mode.
func trConsumeOpV2(mode uint64) trOpV2 {
	return trOpV2{kind: trOpConsumeV2, args: [6]uint64{trRecordV2(), mode}}
}

// (15) Legacy consume in DROP mode on a v2-published Task delegates to
// __tetra_task_result_drop_v2: the same end state as the direct drop, no
// reclaim and no legacy slot copy into the record.
func TestTaskResultTransportLegacyConsumeDropDelegatesNativeV2(t *testing.T) {
	path := trProgramV2(t)
	entries := trEntriesV2()
	var outs [2][]byte
	for index, last := range []trOpV2{
		{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}},
		trConsumeOpV2(ownerConsumeDropV1),
	} {
		ops := append(trChainV2(entries, 24), last)
		in := trFixtureV2(ops)
		for at := 0; at < 512; at++ {
			in[trEntryDataV2+at] = 0xee
		}
		trValueV2(in, len(entries), 24)
		out := trRunOKV2(t, path, in)
		trAllOKV2(t, out, len(ops))
		// Mask the last op's kind and arguments; everything else must agree.
		at := trOpsV2 + (len(ops)-1)*trOpBytesV2
		copy(out[at:at+64], make([]byte, 64))
		outs[index] = out
	}
	if !bytes.Equal(outs[0], outs[1]) {
		for index := range outs[0] {
			if outs[0][index] != outs[1][index] {
				t.Fatalf("consume DROP differs from drop_v2 at offset %d: %#x -> %#x",
					index, outs[0][index], outs[1][index])
			}
		}
	}
	out := outs[1]
	record := int(trRecordV2() - trFixtureBaseV2)
	payload := trFixtureBaseV2 + trPayloadV2
	result := trFixtureBaseV2 + trResultV2
	order := []uint64{payload, entries[1].PayloadPointer, entries[0].PayloadPointer, result}
	for index, want := range order {
		if got := trGetV2(out, trBeginLogV2+8*index); got != want {
			t.Fatalf("release %d = %#x, want %#x", index, got, want)
		}
	}
	state, _, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, trRowV2()+rowCompletionV1))
	if state != TaskResultConsumedV1 || trGetV2(out, trReclaimCallsV2) != 0 ||
		!bytes.Equal(out[record+ownerLegacyExitOffV1:record+ownerLegacySlotsOffV1+
			4*maxActorStateSlots], make([]byte, ownerLegacySlotsOffV1+
			4*maxActorStateSlots-ownerLegacyExitOffV1)) {
		t.Fatalf("completion %v reclaim %d or legacy slots written", state,
			trGetV2(out, trReclaimCallsV2))
	}
}

// (16) Legacy consume in JOIN mode on a v2-published Task is owner fatal C7
// before any mutation: the state at the fatal is the published one.
func TestTaskResultTransportLegacyConsumeJoinFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	ops := append(trChainV2(trEntriesV2(), 24), trConsumeOpV2(ownerConsumeJoinV1))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	trPutV2(in, trDumpOnFatalV2, 1)
	exit, out, stderr := trRunV2(t, path, in)
	if exit != 70 || stderr != OwnerMemoryFatalMarkerV1+"C7\n" || len(out) != trFixtureBytesV2 {
		t.Fatalf("exit=%d stdout=%d bytes stderr=%q", exit, len(out), stderr)
	}
	published := trFixtureV2(ops[:len(ops)-1])
	trValueV2(published, 2, 24)
	trPutV2(published, trDumpOnFatalV2, 1)
	first := trRunOKV2(t, path, published)
	row := trRowV2()
	record := int(trRecordV2() - trFixtureBaseV2)
	for _, span := range [][2]int{
		{row, row + rowBytesV1}, {record, record + 1<<actorSizeShift},
		{trResultV2, trResultV2 + trResultCapV2}, {trEntryDataV2, trEntryDataV2 + 512},
		{trBeginCallsV2, trBeginCallsV2 + 16}, {trReclaimCallsV2, trReclaimCallsV2 + 8},
	} {
		if !bytes.Equal(out[span[0]:span[1]], first[span[0]:span[1]]) {
			t.Fatalf("consume JOIN changed [%d,%d) before the fatal", span[0], span[1])
		}
	}
}

// (17) A legacy Task (no v2 header) consumed in DROP mode keeps the old path:
// the worker-return reclaim runs, as in the legacy half of the gate test.
func TestTaskResultTransportLegacyConsumeUntouchedNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	ops := []trOpV2{terminal, trConsumeOpV2(ownerConsumeDropV1)}
	out := trRunOKV2(t, path, trFixtureV2(ops))
	trAllOKV2(t, out, len(ops))
	// The terminal's worker-return reclaim is 1; the legacy consume adds its
	// own, then frees the slot.
	row := trRowV2()
	if calls := trGetV2(out, trReclaimCallsV2); calls != 2 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcFreeV1 ||
		trGetV2(out, row+rowSlotFlagsV1) != 0 || trGetV2(out, trMoveCallsV2) != 0 {
		t.Fatalf("legacy consume: reclaim calls %d lifecycle %#x", calls,
			trGetV2(out, row+rowLifecycleV1))
	}
}

// trClosedAfterV2 runs the published chain, the given v2 consume and then two
// legacy DROP consumes: the first is the physical close by the cleanup owner
// (actor_runtime_v1.md:470-480), the second takes the out exit.
func trClosedAfterV2(t *testing.T, consumed trOpV2) {
	t.Helper()
	path := trProgramV2(t)
	ops := append(trChainV2(trEntriesV2(), 24), consumed)
	before := trFixtureV2(ops)
	trValueV2(before, 2, 24)
	consumedOut := trRunOKV2(t, path, before)
	trAllOKV2(t, consumedOut, len(ops))
	ops = append(ops, trConsumeOpV2(ownerConsumeDropV1), trConsumeOpV2(ownerConsumeDropV1))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	out := trRunOKV2(t, path, in)
	trAllOKV2(t, out, len(ops))
	row := trRowV2()
	record := int(trRecordV2() - trFixtureBaseV2)
	scope := trActorsV2 // scope owner index 0
	state, _, ok := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	if !ok || state != ActorTaskOwnedEmptyV1 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcFreeV1 ||
		trGetV2(out, row+rowSlotFlagsV1) != 0 {
		t.Fatalf("row after close: owned %v lifecycle %#x flags %d", state,
			trGetV2(out, row+rowLifecycleV1), trGetV2(out, row+rowSlotFlagsV1))
	}
	wantClose := []uint64{trDomainV2, trAuthorityV2,
		uint64(runtimeabi.MemoryDomainOwnerTaskV2), trSlotV2 + 1, trGenerationV2}
	for index, want := range wantClose {
		if got := trGetV2(out, trCloseArgsV2+8*index); got != want {
			t.Fatalf("domain_close arg %d = %#x, want %#x", index, got, want)
		}
	}
	if trGetV2(out, trCloseCallsV2) != 1 || trGetV2(out, trReclaimCallsV2) != 0 ||
		trGetV2(out, scope+ownerRecordLeaseOffV1) != 0 ||
		trGetV2(out, record+ownerRecordRowOffV1) != 0 ||
		!bytes.Equal(out[record+ownerRecordRowOffV1:record+ownerRecordLeaseOffV1],
			make([]byte, ownerRecordLeaseOffV1-ownerRecordRowOffV1)) {
		t.Fatalf("close calls %d reclaim %d lease %#x or record not cleared",
			trGetV2(out, trCloseCallsV2), trGetV2(out, trReclaimCallsV2),
			trGetV2(out, scope+ownerRecordLeaseOffV1))
	}
	// The consume itself released and dropped nothing more.
	for _, cell := range []int{trBeginCallsV2, trFinishCallsV2, trMoveCallsV2} {
		if trGetV2(out, cell) != trGetV2(consumedOut, cell) {
			t.Fatalf("consume changed the call counter at %d", cell)
		}
	}
	// Owned DOMAIN_CLOSE_REQUESTED without CONSUMED is not the consumed case:
	// it keeps the legacy path, which fails at union(10, 11) (owner fatal 88).
	other := append([]byte(nil), consumedOut...)
	copy(other[trOpsV2:trOpsV2+2*trOpBytesV2], make([]byte, 2*trOpBytesV2))
	trPutV2(other, trOpCountV2, 1)
	consume := trConsumeOpV2(ownerConsumeDropV1)
	trPutV2(other, trOpsV2, consume.kind)
	trPutV2(other, trOpsV2+8, consume.args[0])
	trPutV2(other, trOpsV2+16, consume.args[1])
	word := trGetV2(other, row+rowCompletionV1)
	trPutV2(other, row+rowCompletionV1, word&^7|uint64(TaskResultReadyV1))
	if exit, _, stderr := trRunV2(t, path, other); exit != 70 ||
		stderr != OwnerMemoryFatalMarkerV1+"88\n" {
		t.Fatalf("owned 13 with READY: exit=%d stderr=%q", exit, stderr)
	}
}

// (18) After drop_v2, the legacy DROP consume physically closes the Task.
func TestTaskResultTransportLegacyConsumeClosesAfterDropNativeV2(t *testing.T) {
	trClosedAfterV2(t, trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}})
}

// (19) After join_v2, the legacy DROP consume physically closes the Task.
func TestTaskResultTransportLegacyConsumeClosesAfterJoinNativeV2(t *testing.T) {
	trClosedAfterV2(t, trJoinOpV2(trGenerationV2, 64))
}

// (20) After drop_v2, a legacy JOIN consume is owner fatal C7 before any
// mutation: the state at the fatal is the consumed one.
func TestTaskResultTransportLegacyConsumeJoinAfterConsumedFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	drop := trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}}
	ops := append(trChainV2(trEntriesV2(), 24), drop, trConsumeOpV2(ownerConsumeJoinV1))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	trPutV2(in, trDumpOnFatalV2, 1)
	exit, out, stderr := trRunV2(t, path, in)
	if exit != 70 || stderr != OwnerMemoryFatalMarkerV1+"C7\n" || len(out) != trFixtureBytesV2 {
		t.Fatalf("exit=%d stdout=%d bytes stderr=%q", exit, len(out), stderr)
	}
	consumed := trFixtureV2(ops[:len(ops)-1])
	trValueV2(consumed, 2, 24)
	trPutV2(consumed, trDumpOnFatalV2, 1)
	first := trRunOKV2(t, path, consumed)
	row := trRowV2()
	record := int(trRecordV2() - trFixtureBaseV2)
	for _, span := range [][2]int{
		{row, row + rowBytesV1}, {record, record + 1<<actorSizeShift},
		{trActorsV2, trActorsV2 + 1<<actorSizeShift}, {trCloseCallsV2, trCloseCallsV2 + 8},
		{trBeginCallsV2, trBeginCallsV2 + 16}, {trReclaimCallsV2, trReclaimCallsV2 + 8},
	} {
		if !bytes.Equal(out[span[0]:span[1]], first[span[0]:span[1]]) {
			t.Fatalf("consume JOIN changed [%d,%d) before the fatal", span[0], span[1])
		}
	}
}

// trFatalV2 runs fixture and requires owner fatal site (two hex digits).
func trFatalV2(t *testing.T, path string, fixture []byte, site string) []byte {
	t.Helper()
	exit, out, stderr := trRunV2(t, path, fixture)
	if exit != 70 || stderr != OwnerMemoryFatalMarkerV1+site+"\n" {
		t.Fatalf("want fatal %s: exit=%d stdout=%d bytes stderr=%q", site, exit, len(out),
			stderr)
	}
	return out
}

// trAfterV2 is the output of ops as a new fixture that runs only next.
func trAfterV2(t *testing.T, path string, ops []trOpV2, next trOpV2) []byte {
	t.Helper()
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	out := trRunOKV2(t, path, in)
	trAllOKV2(t, out, len(ops))
	fixture := append([]byte(nil), out...)
	copy(fixture[trOpsV2:trOpsV2+len(ops)*trOpBytesV2], make([]byte, len(ops)*trOpBytesV2))
	trPutV2(fixture, trOpCountV2, 1)
	trPutV2(fixture, trOpsV2, next.kind)
	for arg, value := range next.args {
		trPutV2(fixture, trOpsV2+8+8*arg, value)
	}
	return fixture
}

// trLegacyExitTwoV2 is a legacy Task: a 40-byte result envelope and exit
// code 2, which the legacy terminal copies to result+0.
func trLegacyExitTwoV2(ops []trOpV2) []byte {
	in := trFixtureV2(ops)
	trPutV2(in, trRowV2()+rowTaskResultLenV1, ownerResultBytesV1)
	record := int(trRecordV2() - trFixtureBaseV2)
	binary.LittleEndian.PutUint32(in[record+ownerLegacyExitOffV1:], 2)
	return in
}

// (21) A legacy Task that exits 2 holds 2 at result+0, the PUBLISHED value of
// a v2 header; its 40-byte envelope keeps consume DROP on the legacy path.
func TestTaskResultTransportLegacyExitTwoConsumeNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	ops := []trOpV2{terminal, trConsumeOpV2(ownerConsumeDropV1)}
	out := trRunOKV2(t, path, trLegacyExitTwoV2(ops))
	trAllOKV2(t, out, len(ops))
	row := trRowV2()
	// The terminal's worker-return reclaim is 1; the legacy consume adds one.
	if calls := trGetV2(out, trReclaimCallsV2); calls != 2 ||
		trGetV2(out, row+rowLifecycleV1)&0xffff != lcFreeV1 ||
		trGetV2(out, row+rowSlotFlagsV1) != 0 || trGetV2(out, trMoveCallsV2) != 0 ||
		binary.LittleEndian.Uint32(out[trResultV2:]) != 2 {
		t.Fatalf("exit-2 legacy consume: reclaim calls %d lifecycle %#x", calls,
			trGetV2(out, row+rowLifecycleV1))
	}
}

// (22) The same legacy Task through the terminal runs the legacy publication
// (it is TASK_OWNED there). The gate's envelope-size term is pinned by an
// owned-10 row with a 40-byte envelope and 2 at result+0: it is not a v2
// transport, so the legacy block runs and fails at union(8, 9) (fatal 78).
func TestTaskResultTransportLegacyExitTwoTerminalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	out := trRunOKV2(t, path, trLegacyExitTwoV2([]trOpV2{terminal}))
	trAllOKV2(t, out, 1)
	row := trRowV2()
	state, _, _ := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
	result, _, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
	if state != ActorTaskOwnedTaskResultOwnedV1 || result != TaskResultReadyV1 ||
		trGetV2(out, trReclaimCallsV2) != 1 || binary.LittleEndian.Uint32(out[trResultV2:]) != 2 {
		t.Fatalf("exit-2 legacy terminal: state %v completion %v reclaim %d", state, result,
			trGetV2(out, trReclaimCallsV2))
	}
	gate := trLegacyExitTwoV2([]trOpV2{terminal})
	control, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedTaskResultOwnedV1, 1)
	trPutV2(gate, row+rowOwnedControlV1, control)
	binary.LittleEndian.PutUint32(gate[trResultV2:], 2)
	trFatalV2(t, path, gate, "78")
}

// (23) publish turns a PARKED waiter into SNAPSHOTTING with RESULT_READY, as
// PublishTaskResultReadyV1 does (task_scope_result_v1.go:259-262).
func TestTaskResultTransportPublishParkedSnapshotsNativeV2(t *testing.T) {
	ops := trChainV2(trEntriesV2(), 24)
	ops = ops[:len(ops)-1]
	in := trFixtureV2(ops)
	parked, _ := EncodeTaskCompletionWordV1(TaskResultEmptyV1, TaskWaitParkedV1, 1)
	trPutV2(in, trRowV2()+rowCompletionV1, parked)
	out := trRunOKV2(t, trProgramV2(t), in)
	trAllOKV2(t, out, len(ops))
	state, wait, epoch, ok := DecodeTaskCompletionWordV1(trGetV2(out, trRowV2()+rowCompletionV1))
	if !ok || state != TaskResultReadyV1 || wait != TaskWaitSnapshottingV1 || epoch != 1 {
		t.Fatalf("completion %v/%v/%d, want READY/SNAPSHOTTING/1", state, wait, epoch)
	}
}

// (24) domain_move BUSY or BUDGET_EXCEEDED restores RESULT_READY and returns
// the raw status: nothing is claimed, dropped or copied.
func TestTaskResultTransportJoinMoveRefusalRestoresNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, status := range []runtimeabi.MemoryRuntimeV2StatusCode{
		runtimeabi.MemoryRuntimeV2StatusBusy, runtimeabi.MemoryRuntimeV2StatusBudgetExceeded,
	} {
		ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 64))
		in := trFixtureV2(ops)
		trValueV2(in, 2, 24)
		trPutV2(in, trMoveStatusV2, uint64(status))
		out := trRunOKV2(t, path, in)
		trAllOKV2(t, out, len(ops)-1)
		row := trRowV2()
		got, rdx := trStatusV2(out, len(ops)-1)
		result, wait, _, _ := DecodeTaskCompletionWordV1(trGetV2(out, row+rowCompletionV1))
		state, _, _ := DecodeActorTaskOwnedControlV1(trGetV2(out, row+rowOwnedControlV1))
		if got != uint64(status) || rdx != 0 || result != TaskResultReadyV1 ||
			wait != TaskWaitIdleV1 || state != ActorTaskOwnedTaskResultOwnedV1 ||
			trGetV2(out, trMoveCallsV2) != 1 || trGetV2(out, trBeginCallsV2) != 1 ||
			!bytes.Equal(out[trOutputV2:trOutputV2+64], in[trOutputV2:trOutputV2+64]) {
			t.Fatalf("status %d: got %d rdx %d completion %v owned %v", status, got, rdx,
				result, state)
		}
	}
}

// (25) Any other domain_move status is owner fatal c0.
func TestTaskResultTransportJoinMoveRawFatalNativeV2(t *testing.T) {
	ops := append(trChainV2(trEntriesV2(), 24), trJoinOpV2(trGenerationV2, 64))
	in := trFixtureV2(ops)
	trValueV2(in, 2, 24)
	trPutV2(in, trMoveStatusV2, uint64(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	trFatalV2(t, trProgramV2(t), in, "C0")
}

// (26) Activation refuses an envelope size below the v2 header or above the
// v2 maximum with owner fatal 07 before any mutation.
func TestTaskResultTransportActivateSizeFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, size := range []uint64{63, ownerResultEnvelopeMaxV2 + 1} {
		in := trFixtureV2([]trOpV2{{kind: trOpActivateV2,
			args: [6]uint64{trRecordV2(), trSlotV2, 1, 0, size}}})
		trPutV2(in, trDumpOnFatalV2, 1)
		if out := trFatalV2(t, path, in, "07"); !bytes.Equal(out, in) {
			t.Fatalf("size %d: activation mutated the fixture before fatal 07", size)
		}
	}
}

// (27) An unmarked predecessor result keeps its original publication gate.
// Missing storage or an OPEN header cannot be mistaken for a ready result.
func TestTaskResultTransportTerminalGateTermsNativeV2(t *testing.T) {
	path := trProgramV2(t)
	terminal := trOpV2{kind: trOpTerminalV2, args: [6]uint64{trRecordV2(), trSlotV2}}
	row := trRowV2()
	control, _ := EncodeActorTaskOwnedControlV1(ActorTaskOwnedTaskResultOwnedV1, 1)
	noResult := trFixtureV2([]trOpV2{terminal})
	trPutV2(noResult, row+rowOwnedControlV1, control)
	trPutV2(noResult, row+rowTaskResultV1, 0)
	trFatalV2(t, path, noResult, "78")
	open := trFixtureV2([]trOpV2{terminal})
	trPutV2(open, row+rowOwnedControlV1, control)
	binary.LittleEndian.PutUint32(open[trResultV2:], runtimeabi.TaskResultTransportV2StateOpen)
	trFatalV2(t, path, open, "78")
}

// (28) A non-zero drop_v2 status under consume DROP is owner fatal c8: the
// published header's generation no longer matches, so drop_v2 returns Stale.
func TestTaskResultTransportLegacyConsumeDropStatusFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	fixture := trAfterV2(t, path, trChainV2(trEntriesV2(), 24), trConsumeOpV2(ownerConsumeDropV1))
	trPutV2(fixture, trResultV2+32, trGenerationV2+1)
	trFatalV2(t, path, fixture, "C8")
}

// (29) Owned DOMAIN_CLOSE_REQUESTED and CONSUMED with a result record still
// set is not the v2-consumed case: the legacy DROP path runs and fails at
// completion READY -> DROP_CLAIMED (fatal 87).
func TestTaskResultTransportLegacyConsumeClosedNeedsNoResultNativeV2(t *testing.T) {
	path := trProgramV2(t)
	drop := trOpV2{kind: trOpDropV2, args: [6]uint64{trSlotV2, trGenerationV2}}
	fixture := trAfterV2(t, path, append(trChainV2(trEntriesV2(), 24), drop),
		trConsumeOpV2(ownerConsumeDropV1))
	trPutV2(fixture, trRowV2()+rowTaskResultV1, trFixtureBaseV2+trResultV2)
	trFatalV2(t, path, fixture, "87")
}

// (30) begin refuses a TASK_OWNED region whose completion is not EMPTY.
func TestTaskResultTransportBeginRefusesNonEmptyCompletionNativeV2(t *testing.T) {
	in := trFixtureV2([]trOpV2{{kind: trOpBeginV2,
		args: [6]uint64{trSlotV2, trGenerationV2, 0, 8}}})
	ready, _ := EncodeTaskCompletionWordV1(TaskResultReadyV1, TaskWaitIdleV1, 1)
	trPutV2(in, trRowV2()+rowCompletionV1, ready)
	out := trRunOKV2(t, trProgramV2(t), in)
	if status, _ := trStatusV2(out, 0); status !=
		uint64(runtimeabi.MemoryRuntimeV2StatusStaleHandle) {
		t.Fatalf("status %d", status)
	}
	trUnchangedV2(t, in, out, 1)
}

// (31) A consume mode other than JOIN_CLAIMED or DROP_CLAIMED is owner fatal
// c9 at entry, so the internal 0x106 marker cannot come from a caller.
func TestTaskResultTransportLegacyConsumeModeFatalNativeV2(t *testing.T) {
	path := trProgramV2(t)
	for _, mode := range []uint64{0x100 | ownerConsumeDropV1, 0} {
		in := trFixtureV2([]trOpV2{trConsumeOpV2(mode)})
		trPutV2(in, trDumpOnFatalV2, 1)
		if out := trFatalV2(t, path, in, "C9"); !bytes.Equal(out, in) {
			t.Fatalf("mode %#x: consume mutated the fixture before fatal c9", mode)
		}
	}
}
