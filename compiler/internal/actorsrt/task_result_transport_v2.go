package actorsrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/runtimeabi"
)

// Owned task-result transport v2 for the owner-memory runtime only
// (linux-x64 --memory-runtime-v2). It replaces, for that runtime, the legacy
// 32-bit __tetra_task_result_begin/slot/get path; the legacy symbols keep
// their u32[8] slots. The contract note is
// docs/architecture/task_owned_result_successor_v2.md and the order is
// docs/architecture/actor_runtime_v1.md:450-461.
//
// The transport lives in the Task's preallocated result envelope: a 64-byte
// header, entry_count 48-byte TaskResultTransferEntryV1 records and then the
// result value bytes (runtimeabi/task_result_transport_v2.go). The calling
// Task is the scheduler's current record; begin additionally authenticates
// the slot and full generation it is given.

// taskOwnedDigestSymbolV2 is private to publish: it writes the Task
// owner_digest of ActorTaskOwnedDigestV1 at owned-region offset 224.
const taskOwnedDigestSymbolV2 = "__tetra_task_owned_digest_v2"

// Row fields the transport reads (actor_task_composite_layout_v1.md).
const (
	rowTypedStateRootV2 = 40  // ActorSlot typed_state_root, the root alias
	rowMemoryDomainV2   = 464 // ActorSlot ACTIVE Memory pair
	rowMemoryAuthV2     = 472
	rowOwnerDigestV2    = rowOwnedControlV1 + 224
	rowResultUsableV2   = rowTaskResultV1 + 16
	transportStaleV2    = uint32(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	transportInvalidV2  = uint32(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	transportExhaustV2  = uint32(runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	transportSmallV2    = uint32(runtimeabi.MemoryRuntimeV2StatusBufferTooSmall)
	transportOwnedV2    = 8  // TASK_OWNED
	transportFinalV2    = 9  // TASK_FINALIZING
	transportResultV2   = 10 // TASK_RESULT_OWNED
)

const (
	hdrStateV2   = runtimeabi.TaskResultTransportV2StateOffset
	hdrCountV2   = runtimeabi.TaskResultTransportV2CountOffset
	hdrNextV2    = runtimeabi.TaskResultTransportV2NextOffset
	hdrResultV2  = runtimeabi.TaskResultTransportV2ResultOffset
	hdrLogicalV2 = runtimeabi.TaskResultTransportV2LogicalOffset
	hdrGenV2     = runtimeabi.TaskResultTransportV2GenerationOffset
	hdrSpanV2    = runtimeabi.TaskResultTransportV2SpanOffset
	hdrBytesV2   = runtimeabi.TaskResultTransportV2HeaderBytes
	entryBytesV2 = runtimeabi.TaskResultTransportV2EntryBytes
)

// statusExits emits the shared refusal exits of one transport function. Each
// returns its status in eax and zero in rdx.
func (b *ownerMemoryEmitterV1) statusExits() {
	for _, exit := range []struct {
		name   string
		status uint32
	}{
		{"invalid", transportInvalidV2},
		{"stale", transportStaleV2},
		{"exhausted", transportExhaustV2},
		{"small", transportSmallV2},
	} {
		b.label(exit.name)
		b.imm32(oRax, exit.status)
		b.rr(0x31, oRdx, oRdx)
		b.jump("out", 0)
	}
	b.label("out")
	b.epilogue()
}

// imul3 emits dst = src * value.
func (b *ownerMemoryEmitterV1) imul3(dst, src int, value uint32) {
	b.rex(true, dst, src, false)
	b.e.Emit(0x69, byte(0xc0|(dst&7)<<3|src&7))
	b.u32(value)
}

// currentTransport sets rbx = the current Task record, r12 = its row and
// r14 = its OPEN result envelope, or jumps to "invalid"/"stale".
func (b *ownerMemoryEmitterV1) currentTransport() {
	b.sched(oRax)
	b.test(oRax)
	b.jump("invalid", ccE)
	b.load32(oRcx, oRax, schedCurrentIdxOff)
	b.ri(7, oRcx, maxActors)
	b.jump("invalid", ccAE)
	b.recordFromIndex(oRbx, oRcx)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.jump("stale", ccNE)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.jump("stale", ccNE)
	b.load(oR12, oRbx, ownerRecordRowOffV1)
	b.test(oR12)
	b.jump("stale", ccE)
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportFinalV2)
	b.jump("stale", ccNE)
	b.load(oR14, oR12, rowTaskResultV1)
	b.test(oR14)
	b.jump("stale", ccE)
	b.cmp32Imm(oR14, hdrStateV2, runtimeabi.TaskResultTransportV2StateOpen)
	b.jump("stale", ccNE)
	b.load(oRax, oR12, rowGenerationV1)
	b.mem(true, []byte{0x3b}, oRax, oRbx, ownerRecordGenerationOffV1)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oRax, oR14, hdrGenV2)
	b.jump("stale", ccNE)
}

// emitTaskResultBeginV2: edi = task_slot, rsi = task_generation, rdx =
// entry_count, rcx = result_bytes. It authenticates the current Task's row,
// CASes TASK_OWNED -> TASK_FINALIZING (:455) and EMPTY -> BUILDING, and opens
// the header in the preallocated result envelope. Returns eax = status and,
// on OK, rdx = the result span the caller constructs the value in (:456).
// Every refusal precedes the first CAS and leaves the row unchanged.
func (b *ownerMemoryEmitterV1) emitTaskResultBeginV2() {
	b.fn(runtimeabi.TaskResultBeginV2Symbol)
	b.prologue()
	b.e.Emit(0x41, 0x89, 0xfd) // mov r13d,edi
	b.mov(oR14, oRsi)
	b.store(oRsp, 0, oRdx)
	b.store(oRsp, 8, oRcx)
	// Plan bounds (:450-452), in the Go model's order and statuses.
	b.ri(7, oRdx, runtimeabi.TaskResultTransportV2MaxEntries)
	b.jump("exhausted", 0x87)
	b.ri(7, oRcx, runtimeabi.TaskResultTransportV2MaxBytes)
	b.jump("invalid", 0x87)
	b.test(oR13)
	b.jump("invalid", ccE)
	b.ri(7, oR13, rowCountV1)
	b.jump("invalid", ccAE)
	b.test(oR14)
	b.jump("invalid", ccE)
	// The caller is the scheduler's current record for that slot.
	b.sched(oRax)
	b.test(oRax)
	b.jump("invalid", ccE)
	b.load32(oRcx, oRax, schedCurrentIdxOff)
	b.rr(0x39, oRcx, oR13)
	b.jump("stale", ccNE)
	b.recordFromIndex(oRbx, oR13)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.jump("stale", ccNE)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oR14, oRbx, ownerRecordGenerationOffV1)
	b.jump("stale", ccNE)
	// r12 = arena + slot*896 must be the row the record binds.
	b.leaData(oRax, 0)
	b.load(oRdx, oRax, 0)
	b.test(oRdx)
	b.jump("invalid", ccE)
	b.imul3(oR12, oR13, rowBytesV1)
	b.rr(0x01, oR12, oRdx)
	b.mem(true, []byte{0x3b}, oR12, oRbx, ownerRecordRowOffV1)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oR14, oR12, rowGenerationV1)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oR14, oR12, rowOwnedGenV1)
	b.jump("stale", ccNE)
	b.cmpImm(oR12, rowSlotFlagsV1, 1)
	b.jump("stale", ccNE)
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportOwnedV2)
	b.jump("stale", ccNE)
	b.load(oRax, oR12, rowCompletionV1)
	b.ri(4, oRax, 7)
	b.jump("stale", ccNE)
	for _, field := range []int32{
		rowTaskPayloadV1, rowTaskResultV1, rowMemoryDomainV2, rowMemoryAuthV2,
	} {
		b.cmpImm(oR12, field, 0)
		b.jump("stale", ccE)
	}
	// header + entries + result must fit the preallocated envelope.
	b.load(oRax, oRsp, 0)
	b.imul3(oRax, oRax, entryBytesV2)
	b.ri(0, oRax, hdrBytesV2)
	b.store(oRsp, 16, oRax)
	b.mem(true, []byte{0x03}, oRax, oRsp, 8)
	b.mem(true, []byte{0x3b}, oRax, oR12, rowResultUsableV2)
	b.jump("small", 0x87)
	// TASK_OWNED -> TASK_FINALIZING is the only finalizer claim (:455).
	b.load(oRax, oR12, rowOwnedControlV1)
	b.mov(oRcx, oRax)
	b.ri(4, oRcx, ^int32(0xff))
	b.ri(1, oRcx, transportFinalV2)
	b.cas(oR12, rowOwnedControlV1, oRcx)
	b.jump("stale", ccNE)
	b.completion(0, 1, 0xb8)
	// Open the header; the result span stays the caller's.
	b.load(oRdi, oR12, rowTaskResultV1)
	b.load(oRcx, oRsp, 16)
	b.shift(5, oRcx, 3)
	b.rr(0x31, oRax, oRax)
	b.e.Emit(0xf3, 0x48, 0xab) // rep stosq
	b.load(oRdx, oR12, rowTaskResultV1)
	b.store32Imm(oRdx, hdrStateV2, runtimeabi.TaskResultTransportV2StateOpen)
	b.load(oRax, oRsp, 0)
	b.store32(oRdx, hdrCountV2, oRax)
	b.load(oRax, oRsp, 8)
	b.store(oRdx, hdrResultV2, oRax)
	b.store(oRdx, hdrGenV2, oR14)
	b.load(oRax, oRsp, 16)
	b.store(oRdx, hdrSpanV2, oRax)
	b.rr(0x01, oRdx, oRax)
	b.rr(0x31, oRax, oRax)
	b.jump("out", 0)
	b.statusExits()
}

// emitTaskResultEntryV2: rdi = index, rsi = allocation_token, rdx =
// payload_pointer, rcx = logical_bytes, r8 = flags. It fills entry index with
// the Task's own ACTIVE pair as source, in order, refusing a duplicate index,
// token or pointer (nonalias, :464) and the Go model's invalid entries.
func (b *ownerMemoryEmitterV1) emitTaskResultEntryV2() {
	b.fn(runtimeabi.TaskResultEntryV2Symbol)
	b.prologue()
	b.store(oRsp, 0, oRdi)
	b.store(oRsp, 8, oRsi)
	b.store(oRsp, 16, oRdx)
	b.store(oRsp, 24, oRcx)
	b.store(oRsp, 32, oR8)
	b.currentTransport()
	// Interior and envelope entries are refused like every unknown flag.
	b.cmpImm(oRsp, 32, 0)
	b.jump("invalid", ccNE)
	for _, arg := range []int32{8, 16, 24} {
		b.cmpImm(oRsp, arg, 0)
		b.jump("invalid", ccE)
	}
	for _, field := range []int32{rowMemoryDomainV2, rowMemoryAuthV2} {
		b.cmpImm(oR12, field, 0)
		b.jump("stale", ccE)
	}
	// index == next < entry_count.
	b.load32(oRax, oR14, hdrNextV2)
	b.mem(true, []byte{0x3b}, oRax, oRsp, 0)
	b.jump("invalid", ccNE)
	b.load32(oRcx, oR14, hdrCountV2)
	b.rr(0x39, oRax, oRcx)
	b.jump("invalid", ccAE)
	// Nonalias against every filled entry.
	b.load32(oRcx, oR14, hdrNextV2)
	b.test(oRcx)
	b.jump("unique", ccE)
	b.lea(oRdx, oR14, hdrBytesV2)
	b.load(oRax, oRsp, 8)
	b.load(oRsi, oRsp, 16)
	b.label("alias")
	b.mem(true, []byte{0x3b}, oRax, oRdx, 0)
	b.jump("invalid", ccE)
	b.mem(true, []byte{0x3b}, oRsi, oRdx, 8)
	b.jump("invalid", ccE)
	b.ri(0, oRdx, entryBytesV2)
	b.ri(5, oRcx, 1)
	b.jump("alias", ccNE)
	b.label("unique")
	// logical bytes stay within the 8,388,608-byte plan (:451).
	b.imm32(oRax, runtimeabi.TaskResultTransportV2MaxBytes)
	b.mem(true, []byte{0x2b}, oRax, oR14, hdrLogicalV2)
	b.mem(true, []byte{0x3b}, oRax, oRsp, 24)
	b.jump("exhausted", 0x82)
	b.load(oRax, oRsp, 0)
	b.imul3(oRax, oRax, entryBytesV2)
	b.lea(oRdx, oR14, hdrBytesV2)
	b.rr(0x01, oRdx, oRax)
	for _, field := range []struct {
		entry int32
		base  int
		disp  int32
	}{
		{runtimeabi.TaskResultTransportV2EntryTokenOffset, oRsp, 8},
		{runtimeabi.TaskResultTransportV2EntryPointerOffset, oRsp, 16},
		{runtimeabi.TaskResultTransportV2EntryDomainOffset, oR12, rowMemoryDomainV2},
		{runtimeabi.TaskResultTransportV2EntryAuthorityOffset, oR12, rowMemoryAuthV2},
		{runtimeabi.TaskResultTransportV2EntryLogicalOffset, oRsp, 24},
	} {
		b.load(oRax, field.base, field.disp)
		b.store(oRdx, field.entry, oRax)
	}
	b.storeImm(oRdx, runtimeabi.TaskResultTransportV2EntryFlagsOffset, 0)
	b.load(oRax, oRsp, 24)
	b.mem(true, []byte{0x01}, oRax, oR14, hdrLogicalV2)
	b.mem(false, []byte{0xff}, 0, oR14, hdrNextV2) // inc dword [r14+next]
	b.rr(0x31, oRax, oRax)
	b.rr(0x31, oRdx, oRdx)
	b.jump("out", 0)
	b.statusExits()
}

// emitTaskResultPublishV2 runs :456-460 in order on the current Task. The
// result was constructed in the envelope by the caller. A raw drop_begin
// failure returns its status with TASK_FINALIZING and the payload retained,
// as PublishTaskResultReadyV1 returns its errors with completion BUILDING
// (task_scope_result_v1.go:244-258); every later contradiction, drop_finish
// included, is an owner fatal (contracts/task-result-transport-v2.md, publish
// rule).
func (b *ownerMemoryEmitterV1) emitTaskResultPublishV2() {
	b.fn(runtimeabi.TaskResultPublishV2Symbol)
	b.prologue()
	b.currentTransport()
	b.load32(oRax, oR14, hdrNextV2)
	b.mem(false, []byte{0x3b}, oRax, oR14, hdrCountV2)
	b.jump("invalid", ccNE)
	b.load(oRax, oR12, rowCompletionV1)
	b.ri(4, oRax, 7)
	b.ri(7, oRax, 1)
	b.jump("stale", ccNE)
	// Drop the payload allocation with its own recorded four-tuple.
	b.load(oRdi, oR12, rowTaskPayloadV1)
	b.load(oRsi, oR12, rowTaskPayloadV1+8)
	b.load(oRdx, oR12, rowTaskPayloadV1+24)
	b.load(oRcx, oR12, rowTaskPayloadV1+32)
	b.call(runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	b.test(oRax)
	b.jump("raw", ccNE)
	// Scrub max(1, payload_bytes), then drop_finish (:457).
	b.load(oRdi, oR12, rowTaskPayloadV1)
	b.load(oRcx, oR12, rowTaskPayloadLenV1)
	b.test(oRcx)
	nonzero := b.fresh()
	b.jump(nonzero, ccNE)
	b.imm32(oRcx, 1)
	b.label(nonzero)
	b.rr(0x31, oRax, oRax)
	b.e.Emit(0xf3, 0xaa) // rep stosb
	b.load(oRdi, oR12, rowTaskPayloadV1)
	b.load(oRsi, oR12, rowTaskPayloadV1+8)
	b.load(oRdx, oR12, rowTaskPayloadV1+24)
	b.load(oRcx, oR12, rowTaskPayloadV1+32)
	b.call(runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, 0xb9)
	// Clear the payload record, alias the root to the result allocation.
	b.zero(oR12, rowTaskPayloadV1, rowTaskPayloadV1+40)
	b.storeImm(oR12, rowTaskPayloadLenV1, 0)
	b.load(oRax, oR12, rowTaskResultV1)
	b.store(oR12, rowTypedStateRootV2, oRax)
	b.store32Imm(oR14, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	// Fresh owner digest, then TASK_RESULT_OWNED, then RESULT_READY (:458-460).
	b.mov(oRdi, oR12)
	b.call(taskOwnedDigestSymbolV2)
	b.union(transportFinalV2, transportResultV2, 0xba)
	b.load(oRax, oR12, rowCompletionV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 7)
	b.ri(7, oRdx, 1)
	b.failIf(ccNE, 0xbb)
	// PARKED (2) becomes SNAPSHOTTING (6), as PublishTaskResultReadyV1 does.
	b.mov(oRdx, oRax)
	b.shift(5, oRdx, 3)
	b.ri(4, oRdx, 7)
	b.ri(7, oRdx, 2)
	b.mov(oRcx, oRax)
	parked, ready := b.fresh(), b.fresh()
	b.jump(parked, ccE)
	b.ri(4, oRcx, ^int32(7))
	b.jump(ready, 0)
	b.label(parked)
	b.ri(4, oRcx, ^int32(0x3f))
	b.ri(1, oRcx, 6<<3)
	b.label(ready)
	b.ri(1, oRcx, 2)
	b.cas(oR12, rowCompletionV1, oRcx)
	b.failIf(ccNE, 0xbc)
	b.rr(0x31, oRax, oRax)
	b.rr(0x31, oRdx, oRdx)
	b.jump("out", 0)
	b.label("raw")
	b.rr(0x31, oRdx, oRdx)
	b.jump("out", 0)
	b.statusExits()
}

// Consumption states (actor_slot_v1.go TaskResultStateV1, owned region
// ActorTaskOwnedStateV1) and the join/drop owner fatal sites.
const (
	transportDroppingV2  = 11 // DROPPING
	transportCloseReqV2  = 13 // DOMAIN_CLOSE_REQUESTED
	completionReadyV2    = 2  // RESULT_READY
	completionJoinV2     = 3  // JOIN_CLAIMED
	completionConsumedV2 = 4  // CONSUMED
	completionPrepareV2  = 5  // TRANSFER_PREPARING
	completionDropV2     = 6  // DROP_CLAIMED
	moveEntryBytesV2     = runtimeabi.MemoryMoveEntryV2Size
	rowResultLenV2       = rowTaskResultLenV1
	// Locals of join and drop: the caller pair, output span and identity.
	joinDomainV2   = 0
	joinAuthV2     = 8
	joinOutputV2   = 16
	joinCapV2      = 24
	joinGenV2      = 32
	joinScratchV2  = 40
	siteMoveRawV2  = 0xc0 // domain_move returned neither OK nor BUSY/BUDGET
	siteMoveBackV2 = 0xc1 // TRANSFER_PREPARING -> RESULT_READY lost
	siteMoveClmV2  = 0xc2 // TRANSFER_PREPARING -> JOIN_CLAIMED lost
	siteJoinDropV2 = 0xc3 // join: TASK_RESULT_OWNED -> DROPPING lost
	siteDropDropV2 = 0xc4 // drop: TASK_RESULT_OWNED -> DROPPING lost
	siteDropBegV2  = 0xc5 // drop: a nested entry drop_begin not OK
	siteDropFinV2  = 0xc6 // drop: a nested entry drop_finish not OK
	siteTailBegV2  = 0x96 // result envelope drop_begin not OK
	siteTailFinV2  = 0x97 // result envelope drop_finish not OK
	siteTailReqV2  = 0x98 // DROPPING -> DOMAIN_CLOSE_REQUESTED lost
	siteTailConV2  = 0x99 // claimed -> CONSUMED lost
)

// completionTry CASes the completion result bits from -> to, preserving the
// wait state and epoch, or jumps to fail with nothing written.
func (b *ownerMemoryEmitterV1) completionTry(from, to int32, fail string) {
	b.load(oRax, oR12, rowCompletionV1)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 7)
	b.ri(7, oRdx, from)
	b.jump(fail, ccNE)
	b.mov(oRcx, oRax)
	b.ri(4, oRcx, ^int32(7))
	b.ri(1, oRcx, to)
	b.cas(oR12, rowCompletionV1, oRcx)
	b.jump(fail, ccNE)
}

// disjoint jumps to fail unless [a0,a1) and [b0,b1) do not overlap.
func (b *ownerMemoryEmitterV1) disjoint(a0, a1, b0, b1 int, fail string) {
	done := b.fresh()
	b.rr(0x39, a1, b0) // cmp a1,b0
	b.jump(done, 0x86) // jbe
	b.rr(0x39, b1, a0) // cmp b1,a0
	b.jump(done, 0x86)
	b.jump(fail, 0)
	b.label(done)
}

// consumeIdentity authenticates the retained Task of slot r13 and generation
// [rsp+joinGenV2] before any claim: rbx = its record, r12 = its row, r14 =
// its PUBLISHED result envelope. It requires the Task closed and retained
// (emitTerminal), TASK_RESULT_OWNED, RESULT_READY and a header that is
// consistent with the row. Every refusal writes nothing.
func (b *ownerMemoryEmitterV1) consumeIdentity() {
	b.test(oR13)
	b.jump("invalid", ccE)
	b.ri(7, oR13, maxActors)
	b.jump("invalid", ccAE)
	b.cmpImm(oRsp, joinGenV2, 0)
	b.jump("invalid", ccE)
	b.recordFromIndex(oRbx, oR13)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.jump("stale", ccNE)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 2)
	b.jump("stale", ccNE)
	b.load(oRax, oRsp, joinGenV2)
	b.mem(true, []byte{0x3b}, oRax, oRbx, ownerRecordGenerationOffV1)
	b.jump("stale", ccNE)
	// r12 = arena + slot*896 must be the row the record binds.
	b.leaData(oRcx, 0)
	b.load(oRdx, oRcx, 0)
	b.test(oRdx)
	b.jump("invalid", ccE)
	b.imul3(oR12, oR13, rowBytesV1)
	b.rr(0x01, oR12, oRdx)
	b.mem(true, []byte{0x3b}, oR12, oRbx, ownerRecordRowOffV1)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oRax, oR12, rowGenerationV1)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oRax, oR12, rowOwnedGenV1)
	b.jump("stale", ccNE)
	b.cmpImm(oR12, rowSlotFlagsV1, 1)
	b.jump("stale", ccNE)
	b.load(oRcx, oR12, rowLifecycleV1)
	b.ri(4, oRcx, 0xffff)
	b.ri(7, oRcx, lcClosedV1)
	b.jump("stale", ccNE)
	b.load(oRcx, oR12, rowOwnedControlV1)
	b.ri(4, oRcx, 0xff)
	b.ri(7, oRcx, transportResultV2)
	b.jump("stale", ccNE)
	b.load(oRcx, oR12, rowCompletionV1)
	b.ri(4, oRcx, 7)
	b.ri(7, oRcx, completionReadyV2)
	b.jump("stale", ccNE)
	// The PUBLISHED header of this generation, as publish_v2 left it.
	b.load(oR14, oR12, rowTaskResultV1)
	b.test(oR14)
	b.jump("stale", ccE)
	b.cmp32Imm(oR14, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x3b}, oRax, oR14, hdrGenV2)
	b.jump("stale", ccNE)
	b.load32(oRcx, oR14, hdrCountV2)
	b.ri(7, oRcx, runtimeabi.TaskResultTransportV2MaxEntries)
	b.jump("stale", 0x87)
	b.load32(oRdx, oR14, hdrNextV2)
	b.rr(0x39, oRdx, oRcx)
	b.jump("stale", ccNE)
	b.imul3(oRdx, oRcx, entryBytesV2)
	b.ri(0, oRdx, hdrBytesV2)
	b.mem(true, []byte{0x3b}, oRdx, oR14, hdrSpanV2)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x03}, oRdx, oR14, hdrResultV2)
	b.mem(true, []byte{0x3b}, oRdx, oR12, rowResultUsableV2)
	b.jump("stale", 0x87)
}

// consumeTail runs the common end of join and drop on the DROPPING Task
// (actor_runtime_v1.md:467-470): drop_begin, scrub and drop_finish of the
// result envelope, clear its record and the root alias, a fresh owner
// digest, DOMAIN_CLOSE_REQUESTED and last completion claimed -> CONSUMED.
// Past DROPPING there is no rollback, so every contradiction is an owner
// fatal with the owner retained.
func (b *ownerMemoryEmitterV1) consumeTail(claimed int32) {
	b.load(oRdi, oR12, rowTaskResultV1)
	b.load(oRsi, oR12, rowTaskResultV1+8)
	b.load(oRdx, oR12, rowTaskResultV1+24)
	b.load(oRcx, oR12, rowTaskResultV1+32)
	b.call(runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, siteTailBegV2)
	b.load(oRdi, oR12, rowTaskResultV1)
	b.load(oRcx, oR12, rowResultLenV2)
	b.test(oRcx)
	nonzero := b.fresh()
	b.jump(nonzero, ccNE)
	b.imm32(oRcx, 1)
	b.label(nonzero)
	b.rr(0x31, oRax, oRax)
	b.e.Emit(0xf3, 0xaa) // rep stosb
	b.load(oRdi, oR12, rowTaskResultV1)
	b.load(oRsi, oR12, rowTaskResultV1+8)
	b.load(oRdx, oR12, rowTaskResultV1+24)
	b.load(oRcx, oR12, rowTaskResultV1+32)
	b.call(runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, siteTailFinV2)
	b.zero(oR12, rowTaskResultV1, rowTaskResultV1+40)
	b.storeImm(oR12, rowResultLenV2, 0)
	b.storeImm(oR12, rowTypedStateRootV2, 0)
	b.mov(oRdi, oR12)
	b.call(taskOwnedDigestSymbolV2)
	b.union(transportDroppingV2, transportCloseReqV2, siteTailReqV2)
	b.completion(claimed, completionConsumedV2, siteTailConV2)
}

// emitTaskResultJoinV2: rdi = caller domain, rsi = caller authority (the
// CallABI v3 hidden pair, actor_task_entry_abi_v1.md:110-111 and :872), edx =
// task_slot, rcx = task_generation, r8 = output, r9 = output capacity.
// Returns eax = status and, on OK, rdx = result_bytes.
//
// Preflight writes nothing (actor_runtime_v1.md:463-464,
// actor_structured_scope_v1.md:941-946,961-964): identity and descriptor,
// the destination pair (the exact current execution binding, as
// actor_typed_provider_v1.go context(false) checks it), output capacity,
// 16-byte output alignment and output nonalias with the result envelope and
// every entry. A zero-entry plan CASes READY -> JOIN_CLAIMED without the
// provider (:465). Otherwise READY -> TRANSFER_PREPARING, one domain_move of
// the stack DomainMoveEntryV2 table; BUSY or BUDGET_EXCEEDED restore
// RESULT_READY and return that status with no byte changed, as
// JoinTaskResultV1 does; any other non-OK status is an owner fatal
// (actor_structured_scope_v1.md:947-951,966-969). Then JOIN_CLAIMED,
// TASK_RESULT_OWNED -> DROPPING, the inline copy and the common tail.
func (b *ownerMemoryEmitterV1) emitTaskResultJoinV2() {
	b.fn(runtimeabi.TaskResultJoinV2Symbol)
	b.prologue()
	b.store(oRsp, joinDomainV2, oRdi)
	b.store(oRsp, joinAuthV2, oRsi)
	b.store(oRsp, joinGenV2, oRcx)
	b.store(oRsp, joinOutputV2, oR8)
	b.store(oRsp, joinCapV2, oR9)
	b.e.Emit(0x41, 0x89, 0xd5) // mov r13d,edx
	b.cmpImm(oRsp, joinDomainV2, 0)
	b.jump("invalid", ccE)
	b.cmpImm(oRsp, joinAuthV2, 0)
	b.jump("invalid", ccE)
	b.consumeIdentity()
	// Destination: the process pair on main, else the exact current record's
	// pair, which must not be the Task being joined.
	b.call(currentRecordSymbolV1)
	b.test(oRax)
	b.jump("dest_actor", ccNE)
	b.imm64(oRcx, runtimeabi.MemoryProcessRootDomainHandleV2)
	b.mem(true, []byte{0x3b}, oRcx, oRsp, joinDomainV2)
	b.jump("invalid", ccNE)
	b.imm64(oRcx, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	b.mem(true, []byte{0x3b}, oRcx, oRsp, joinAuthV2)
	b.jump("invalid", ccNE)
	b.jump("dest_ok", 0)
	b.label("dest_actor")
	b.rr(0x39, oRax, oRbx)
	b.jump("invalid", ccE)
	b.load(oRcx, oRax, ownerRecordDomainOffV1)
	b.mem(true, []byte{0x3b}, oRcx, oRsp, joinDomainV2)
	b.jump("invalid", ccNE)
	b.load(oRcx, oRax, ownerRecordAuthorityOffV1)
	b.mem(true, []byte{0x3b}, oRcx, oRsp, joinAuthV2)
	b.jump("invalid", ccNE)
	b.label("dest_ok")
	// Output: capacity, alignment, no wrap, nonalias.
	b.load(oRcx, oR14, hdrResultV2)
	b.mem(true, []byte{0x3b}, oRcx, oRsp, joinCapV2)
	b.jump("small", 0x87)
	b.load(oRax, oRsp, joinOutputV2)
	b.test(oRax)
	b.jump("invalid", ccE)
	b.mov(oRdx, oRax)
	b.ri(4, oRdx, 15)
	b.jump("invalid", ccNE)
	b.mov(oRdx, oRax)
	b.rr(0x01, oRdx, oRcx)
	b.jump("invalid", 0x82) // jc
	b.load(oRsi, oR12, rowTaskResultV1)
	b.load(oRdi, oR12, rowResultUsableV2)
	b.rr(0x01, oRdi, oRsi)
	b.disjoint(oRax, oRdx, oRsi, oRdi, "invalid")
	b.load32(oRcx, oR14, hdrCountV2)
	b.test(oRcx)
	b.jump("nonalias", ccE)
	b.lea(oRsi, oR14, hdrBytesV2)
	b.label("alias")
	b.load(oR8, oRsi, runtimeabi.TaskResultTransportV2EntryPointerOffset)
	b.mov(oR9, oR8)
	b.mem(true, []byte{0x03}, oR9, oRsi, runtimeabi.TaskResultTransportV2EntryLogicalOffset)
	b.disjoint(oRax, oRdx, oR8, oR9, "invalid")
	b.ri(0, oRsi, entryBytesV2)
	b.ri(5, oRcx, 1)
	b.jump("alias", ccNE)
	b.label("nonalias")
	// Claim.
	b.cmp32Imm(oR14, hdrCountV2, 0)
	b.jump("moving", ccNE)
	b.completionTry(completionReadyV2, completionJoinV2, "stale")
	b.jump("claimed", 0)
	b.label("moving")
	b.completionTry(completionReadyV2, completionPrepareV2, "stale")
	// Stack DomainMoveEntryV2[count] above the 16-byte flags slot; r13 keeps
	// the locals.
	b.mov(oR13, oRsp)
	b.load32(oRcx, oR14, hdrCountV2)
	b.imul3(oRax, oRcx, moveEntryBytesV2)
	b.ri(0, oRax, 16)
	b.rr(0x29, oRsp, oRax) // sub rsp,rax
	b.lea(oRdi, oRsp, 16)
	b.lea(oRsi, oR14, hdrBytesV2)
	b.label("fill")
	for _, field := range [][2]int32{
		{runtimeabi.MemoryMoveEntryV2PointerOffset, runtimeabi.TaskResultTransportV2EntryPointerOffset},
		{runtimeabi.MemoryMoveEntryV2TokenOffset, runtimeabi.TaskResultTransportV2EntryTokenOffset},
		{runtimeabi.MemoryMoveEntryV2SourceDomainOffset,
			runtimeabi.TaskResultTransportV2EntryDomainOffset},
		{runtimeabi.MemoryMoveEntryV2SourceAuthorityOffset,
			runtimeabi.TaskResultTransportV2EntryAuthorityOffset},
	} {
		b.load(oRax, oRsi, field[1])
		b.store(oRdi, field[0], oRax)
	}
	b.ri(0, oRdi, moveEntryBytesV2)
	b.ri(0, oRsi, entryBytesV2)
	b.ri(5, oRcx, 1)
	b.jump("fill", ccNE)
	// domain_move(entries32, count, destination pair, TASK_RESULT, logical,
	// flags = 0 on the stack).
	b.storeImm(oRsp, 0, 0)
	b.storeImm(oRsp, 8, 0)
	b.lea(oRdi, oRsp, 16)
	b.load32(oRsi, oR14, hdrCountV2)
	b.load(oRdx, oR13, joinDomainV2)
	b.load(oRcx, oR13, joinAuthV2)
	b.imm32(oR8, uint32(runtimeabi.MemoryTransferTaskResultV2))
	b.load(oR9, oR14, hdrLogicalV2)
	b.call(runtimeabi.MemoryRuntimeDomainMoveV2Symbol)
	b.mov(oRsp, oR13)
	b.test(oRax)
	b.jump("moved", ccE)
	b.e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusBusy))
	b.jump("restore", ccE)
	b.e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded))
	b.jump("restore", ccE)
	b.imm32(oRdi, siteMoveRawV2)
	b.call(ownerFatalSymbolV1)
	b.label("restore")
	b.store(oRsp, joinScratchV2, oRax)
	b.completion(completionPrepareV2, completionReadyV2, siteMoveBackV2)
	b.load(oRax, oRsp, joinScratchV2)
	b.rr(0x31, oRdx, oRdx)
	b.jump("out", 0)
	b.label("moved")
	b.completion(completionPrepareV2, completionJoinV2, siteMoveClmV2)
	b.label("claimed")
	b.union(transportResultV2, transportDroppingV2, siteJoinDropV2)
	// The inline value, then the envelope (:466-467).
	b.load(oRdi, oRsp, joinOutputV2)
	b.mov(oRsi, oR14)
	b.mem(true, []byte{0x03}, oRsi, oR14, hdrSpanV2)
	b.load(oRcx, oR14, hdrResultV2)
	b.store(oRsp, joinScratchV2, oRcx)
	b.e.Emit(0xf3, 0xa4) // rep movsb
	b.consumeTail(completionJoinV2)
	b.rr(0x31, oRax, oRax)
	b.load(oRdx, oRsp, joinScratchV2)
	b.jump("out", 0)
	b.statusExits()
}

// emitTaskResultDropV2: edi = task_slot, rsi = task_generation. Task drop
// resolves the stored Task pair and takes no caller pair
// (actor_task_entry_abi_v1.md:337-340). After the same identity preflight it
// CASes READY -> DROP_CLAIMED and TASK_RESULT_OWNED -> DROPPING, then runs the
// reverse release plan: every entry in reverse index order through
// drop_begin, a max(1, logical) scrub and drop_finish with its own recorded
// pair (actor_runtime_v1.md:467), then the common tail. Returns eax = status.
func (b *ownerMemoryEmitterV1) emitTaskResultDropV2() {
	b.fn(runtimeabi.TaskResultDropV2Symbol)
	b.prologue()
	b.store(oRsp, joinGenV2, oRsi)
	b.e.Emit(0x41, 0x89, 0xfd) // mov r13d,edi
	b.consumeIdentity()
	b.completionTry(completionReadyV2, completionDropV2, "stale")
	b.union(transportResultV2, transportDroppingV2, siteDropDropV2)
	b.load32(oRcx, oR14, hdrCountV2)
	b.test(oRcx)
	b.jump("released", ccE)
	b.label("release")
	b.ri(5, oRcx, 1)
	b.store(oRsp, joinScratchV2, oRcx)
	b.imul3(oR13, oRcx, entryBytesV2)
	b.ri(0, oR13, hdrBytesV2)
	b.rr(0x01, oR13, oR14)
	for step, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		if step == 1 {
			b.load(oRdi, oR13, runtimeabi.TaskResultTransportV2EntryPointerOffset)
			b.load(oRcx, oR13, runtimeabi.TaskResultTransportV2EntryLogicalOffset)
			b.rr(0x31, oRax, oRax)
			b.e.Emit(0xf3, 0xaa) // rep stosb; logical bytes are nonzero
		}
		b.load(oRdi, oR13, runtimeabi.TaskResultTransportV2EntryPointerOffset)
		b.load(oRsi, oR13, runtimeabi.TaskResultTransportV2EntryTokenOffset)
		b.load(oRdx, oR13, runtimeabi.TaskResultTransportV2EntryDomainOffset)
		b.load(oRcx, oR13, runtimeabi.TaskResultTransportV2EntryAuthorityOffset)
		b.call(symbol)
		b.test(oRax)
		b.failIf(ccNE, siteDropBegV2+uint32(step))
	}
	b.load(oRcx, oRsp, joinScratchV2)
	b.test(oRcx)
	b.jump("release", ccNE)
	b.label("released")
	b.consumeTail(completionDropV2)
	b.rr(0x31, oRax, oRax)
	b.rr(0x31, oRdx, oRdx)
	b.jump("out", 0)
	b.statusExits()
}

// 32-bit register helpers for the digest.
func (b *ownerMemoryEmitterV1) rr32(op byte, dst, src int) {
	b.rex(false, src, dst, false)
	b.e.Emit(op, byte(0xc0|(src&7)<<3|dst&7))
}

func (b *ownerMemoryEmitterV1) rot32(ext byte, reg int, count byte) {
	b.rex(false, 0, reg, false)
	b.e.Emit(0xc1, 0xc0|ext<<3|byte(reg&7), count)
}

func (b *ownerMemoryEmitterV1) ror32(reg int, count byte) { b.rot32(1, reg, count) }

func (b *ownerMemoryEmitterV1) shr32(reg int, count byte) { b.rot32(5, reg, count) }

func (b *ownerMemoryEmitterV1) bswap32(reg int) {
	b.rex(false, 0, reg, false)
	b.e.Emit(0x0f, byte(0xc8+reg&7))
}

// SHA-256 frame below the prologue's aligned rsp.
const (
	shaMsgV2   = 0   // 320-byte padded message: 5 blocks
	shaWV2     = 320 // W[64]
	shaKV2     = 576 // K[64]
	shaHV2     = 832 // H[8]
	shaVV2     = 864 // a..h
	shaFrameV2 = 896
)

var sha256KV2 = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4,
	0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe,
	0x9bdc06a7, 0xc19bf174, 0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f,
	0x4a7484aa, 0x5cb0a9dc, 0x76f988da, 0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7,
	0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967, 0x27b70a85, 0x2e1b2138, 0x4d2c6dfc,
	0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b,
	0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070, 0x19a4c116,
	0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7,
	0xc67178f2,
}

var sha256IVV2 = [8]uint32{
	0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
	0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
}

// emitTaskOwnedDigestV2: rdi = row. It computes ActorTaskOwnedDigestV1 for
// the Task variant: SHA-256 of "tetra.actor.task-owned-region.v1\x00" and the
// 256-byte region with bytes 0..7 (control) and 224..255 (the digest) zero,
// and stores it at owned-region offset 224.
func (b *ownerMemoryEmitterV1) emitTaskOwnedDigestV2() {
	b.fn(taskOwnedDigestSymbolV2)
	b.prologue()
	b.mov(oR12, oRdi)
	b.ri(5, oRsp, shaFrameV2)
	b.mov(oRdi, oRsp)
	b.imm32(oRcx, 40)
	b.rr(0x31, oRax, oRax)
	b.e.Emit(0xf3, 0x48, 0xab) // rep stosq: zero the message
	domain := "tetra.actor.task-owned-region.v1"
	for at := 0; at < len(domain); at += 8 {
		b.imm64(oRax, binary.LittleEndian.Uint64([]byte(domain[at:at+8])))
		b.store(oRsp, int32(shaMsgV2+at), oRax)
	}
	const regionAt = 33 // after the domain and its NUL
	for at := int32(8); at < 224; at += 8 {
		b.load(oRax, oR12, rowOwnedControlV1+at)
		b.store(oRsp, shaMsgV2+regionAt+at, oRax)
	}
	b.mem(false, []byte{0xc6}, 0, oRsp, shaMsgV2+regionAt+256) // mov byte,0x80
	b.e.Emit(0x80)
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(regionAt+256)*8)
	b.imm64(oRax, binary.LittleEndian.Uint64(length[:]))
	b.store(oRsp, shaMsgV2+312, oRax)
	for index, value := range sha256KV2 {
		b.store32Imm(oRsp, int32(shaKV2+4*index), value)
	}
	for index, value := range sha256IVV2 {
		b.store32Imm(oRsp, int32(shaHV2+4*index), value)
	}
	b.imm32(oRbx, 5)
	b.lea(oR14, oRsp, shaMsgV2)
	b.label("block")
	for t := int32(0); t < 16; t++ {
		b.load32(oRax, oR14, 4*t)
		b.bswap32(oRax)
		b.store32(oRsp, shaWV2+4*t, oRax)
	}
	b.lea(oR8, oRsp, shaWV2+64)
	b.lea(oR9, oRsp, shaKV2)
	b.label("schedule")
	b.load32(oRax, oR8, -60) // W[t-15]
	b.rr32(0x89, oRcx, oRax)
	b.ror32(oRcx, 7)
	b.rr32(0x89, oRdx, oRax)
	b.ror32(oRdx, 18)
	b.rr32(0x31, oRcx, oRdx)
	b.shr32(oRax, 3)
	b.rr32(0x31, oRcx, oRax)
	b.load32(oRax, oR8, -8) // W[t-2]
	b.rr32(0x89, oRdx, oRax)
	b.ror32(oRdx, 17)
	b.rr32(0x89, oRsi, oRax)
	b.ror32(oRsi, 19)
	b.rr32(0x31, oRdx, oRsi)
	b.shr32(oRax, 10)
	b.rr32(0x31, oRdx, oRax)
	b.mem(false, []byte{0x03}, oRcx, oR8, -64) // + W[t-16]
	b.mem(false, []byte{0x03}, oRcx, oR8, -28) // + W[t-7]
	b.rr32(0x01, oRcx, oRdx)
	b.store32(oR8, 0, oRcx)
	b.ri(0, oR8, 4)
	b.rr(0x39, oR8, oR9)
	b.jump("schedule", ccNE)
	for index := int32(0); index < 8; index++ {
		b.load32(oRax, oRsp, shaHV2+4*index)
		b.store32(oRsp, shaVV2+4*index, oRax)
	}
	v := func(index int32) int32 { return shaVV2 + 4*index }
	b.lea(oRdi, oRsp, shaWV2)
	b.lea(oRsi, oRsp, shaKV2)
	b.imm32(oR13, 64)
	b.label("round")
	b.load32(oRax, oRsp, v(4)) // e
	b.rr32(0x89, oRcx, oRax)
	b.ror32(oRcx, 6)
	b.rr32(0x89, oRdx, oRax)
	b.ror32(oRdx, 11)
	b.rr32(0x31, oRcx, oRdx)
	b.rr32(0x89, oRdx, oRax)
	b.ror32(oRdx, 25)
	b.rr32(0x31, oRcx, oRdx) // S1
	b.rr32(0x89, oRdx, oRax)
	b.mem(false, []byte{0x23}, oRdx, oRsp, v(5)) // e & f
	b.rex(false, 0, oRax, false)
	b.e.Emit(0xf7, 0xd0)                         // not eax
	b.mem(false, []byte{0x23}, oRax, oRsp, v(6)) // ~e & g
	b.rr32(0x31, oRdx, oRax)                     // ch
	b.rr32(0x01, oRcx, oRdx)
	b.mem(false, []byte{0x03}, oRcx, oRsp, v(7))
	b.mem(false, []byte{0x03}, oRcx, oRsi, 0)
	b.mem(false, []byte{0x03}, oRcx, oRdi, 0) // temp1
	b.load32(oRax, oRsp, v(0))                // a
	b.rr32(0x89, oRdx, oRax)
	b.ror32(oRdx, 2)
	b.rr32(0x89, oR8, oRax)
	b.ror32(oR8, 13)
	b.rr32(0x31, oRdx, oR8)
	b.rr32(0x89, oR8, oRax)
	b.ror32(oR8, 22)
	b.rr32(0x31, oRdx, oR8) // S0
	b.load32(oR8, oRsp, v(1))
	b.load32(oR9, oRsp, v(2))
	b.rr32(0x89, 10, oRax)
	b.rr32(0x21, 10, oR8)
	b.rr32(0x89, 11, oRax)
	b.rr32(0x21, 11, oR9)
	b.rr32(0x31, 10, 11)
	b.rr32(0x89, 11, oR8)
	b.rr32(0x21, 11, oR9)
	b.rr32(0x31, 10, 11) // maj
	b.rr32(0x01, oRdx, 10)
	for _, move := range [][2]int32{{6, 7}, {5, 6}, {4, 5}} {
		b.load32(10, oRsp, v(move[0]))
		b.store32(oRsp, v(move[1]), 10)
	}
	b.load32(10, oRsp, v(3))
	b.rr32(0x01, 10, oRcx)
	b.store32(oRsp, v(4), 10)
	b.store32(oRsp, v(3), oR9)
	b.store32(oRsp, v(2), oR8)
	b.store32(oRsp, v(1), oRax)
	b.rr32(0x01, oRcx, oRdx)
	b.store32(oRsp, v(0), oRcx)
	b.ri(0, oRdi, 4)
	b.ri(0, oRsi, 4)
	b.ri(5, oR13, 1)
	b.jump("round", ccNE)
	for index := int32(0); index < 8; index++ {
		b.load32(oRax, oRsp, v(index))
		b.mem(false, []byte{0x01}, oRax, oRsp, shaHV2+4*index)
	}
	b.ri(0, oR14, 64)
	b.ri(5, oRbx, 1)
	b.jump("block", ccNE)
	for index := int32(0); index < 8; index++ {
		b.load32(oRax, oRsp, shaHV2+4*index)
		b.bswap32(oRax)
		b.store32(oR12, rowOwnerDigestV2+4*index, oRax)
	}
	b.epilogue()
}
