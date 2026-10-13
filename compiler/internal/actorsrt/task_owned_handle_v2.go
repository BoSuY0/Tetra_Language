package actorsrt

import "tetra_language/compiler/internal/runtimeabi"

// These full-generation adapters are unselected. Their handle spans are
// compiler-owned 16-byte storage, not source raw pointers or legacy i32 refs.
// The complete successor still needs a scheduler and retained-scope permit.
func (b *ownerMemoryEmitterV1) taskOwnedHandleSpanV2(pointer int) {
	b.test(pointer)
	b.jump("invalid", ccE)
	b.mov(oRax, pointer)
	b.ri(4, oRax, 7)
	b.jump("invalid", ccNE)
	b.mov(oRax, pointer)
	b.ri(0, oRax, runtimeabi.TaskOwnedHandleV2Bytes)
	b.jump("invalid", 0x82)
}

func (b *ownerMemoryEmitterV1) readTaskOwnedHandleV2(pointer int) {
	b.taskOwnedHandleSpanV2(pointer)
	b.load(oR13, pointer, 0)
	b.test(oR13)
	b.jump("invalid", ccE)
	b.ri(7, oR13, maxActors)
	b.jump("invalid", ccAE)
	b.load(oRax, pointer, 8)
	b.test(oRax)
	b.jump("invalid", ccE)
	b.store(oRsp, joinGenV2, oRax)
}

// Require the closed []u8 plan and its pointer/length/token correspondence.
// The generic transport alone cannot prove which result descriptor was used.
func (b *ownerMemoryEmitterV1) taskOwnedSliceIdentityV2() {
	b.consumeIdentity()
	b.requireTaskOwnedCarrierV2()
	b.cmp32Imm(oR14, hdrCountV2, 1)
	b.jump("stale", ccNE)
	b.cmpImm(oR14, hdrResultV2, runtimeabi.TaskOwnedSliceV2Bytes)
	b.jump("stale", ccNE)
	b.lea(oRdx, oR14, hdrBytesV2+entryBytesV2)
	for _, field := range []struct{ value, entry int32 }{
		{0, runtimeabi.TaskResultTransportV2EntryPointerOffset},
		{8, runtimeabi.TaskResultTransportV2EntryLogicalOffset},
		{16, runtimeabi.TaskResultTransportV2EntryTokenOffset},
	} {
		b.load(oRax, oRdx, field.value)
		b.mem(true, []byte{0x3b}, oRax, oR14, hdrBytesV2+field.entry)
		b.jump("stale", ccNE)
	}
}

// Authenticate the caller pair saved at rsp+0/8. The external current-record
// supplier must itself be constructor-bound before executable selection.
func (b *ownerMemoryEmitterV1) taskOwnedCallingPairV2() {
	b.call(currentRecordSymbolV1)
	actor, done := b.fresh(), b.fresh()
	b.test(oRax)
	b.jump(actor, ccNE)
	for _, field := range []struct {
		local int32
		value uint64
	}{
		{0, runtimeabi.MemoryProcessRootDomainHandleV2},
		{8, runtimeabi.MemoryProcessRootAllocatorAuthorityV1},
	} {
		b.imm64(oRcx, field.value)
		b.mem(true, []byte{0x3b}, oRcx, oRsp, field.local)
		b.jump("invalid", ccNE)
	}
	b.jump(done, 0)
	b.label(actor)
	for _, field := range []struct{ record, local int32 }{
		{ownerRecordDomainOffV1, 0}, {ownerRecordAuthorityOffV1, 8},
	} {
		b.load(oRcx, oRax, field.record)
		b.test(oRcx)
		b.jump("invalid", ccE)
		b.mem(true, []byte{0x3b}, oRcx, oRsp, field.local)
		b.jump("invalid", ccNE)
	}
	b.label(done)
}

// caller pair, entry ID, out_handle16 -> status. Only this adapter mints the successor
// capability. The legacy sized spawn's packed ref is private and never
// returned to a source program as the successor handle.
func (b *ownerMemoryEmitterV1) emitTaskOwnedSpawnV2() {
	b.fn(runtimeabi.TaskOwnedSpawnV2Symbol)
	b.prologue()
	b.store(oRsp, 0, oRdi)
	b.store(oRsp, 8, oRsi)
	b.store(oRsp, 16, oRdx)
	b.store(oRsp, 24, oRcx)
	b.taskOwnedHandleSpanV2(oRcx)
	b.taskOwnedCallingPairV2()
	b.load(oRdi, oRsp, 16)
	b.imm32(oRsi, 136)
	b.call(runtimeabi.TaskSpawnOwnerSizedV2Symbol)
	b.e.CmpEaxImm32(-1)
	b.jump("exhausted", ccE)
	b.mov(oR13, oRax)
	b.shift(5, oR13, 16)
	b.test(oR13)
	b.failIf(ccE, 0xdc)
	b.ri(7, oR13, maxActors)
	b.failIf(ccAE, 0xdc)
	b.recordFromIndex(oRbx, oR13)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.failIf(ccNE, 0xdc)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.failIf(ccNE, 0xdc)
	b.load(oR12, oRbx, ownerRecordRowOffV1)
	b.test(oR12)
	b.failIf(ccE, 0xdc)
	b.load(oRax, oRbx, ownerRecordGenerationOffV1)
	b.test(oRax)
	b.failIf(ccE, 0xdc)
	b.mem(true, []byte{0x3b}, oRax, oR12, rowGenerationV1)
	b.failIf(ccNE, 0xdc)
	b.mem(true, []byte{0x3b}, oRax, oR12, rowOwnedGenV1)
	b.failIf(ccNE, 0xdc)
	b.mem(true, []byte{0x3b}, oRax, oRbx, ownerRecordResultCarrierGenerationOffV2)
	b.failIf(ccNE, 0xdc)
	b.load(oRdx, oRsp, 24)
	b.store(oRdx, 0, oR13)
	b.store(oRdx, 8, oRax)
	b.rr(0x31, oRax, oRax)
	b.jump("out", 0)
	b.statusExits()
}

// caller pair, handle16, result24, capacity -> status/result_bytes. Refusal,
// BUSY and BUDGET leave the affine handle unchanged. The raw join commits the
// move before the handle is cleared and before the caller may create a birth.
func (b *ownerMemoryEmitterV1) emitTaskOwnedJoinV2() {
	b.fn(runtimeabi.TaskOwnedJoinV2Symbol)
	b.prologue()
	b.ri(5, oRsp, 16)
	for _, field := range []struct {
		reg   int
		local int32
	}{
		{oRdi, 0}, {oRsi, 8}, {oRdx, 16}, {oRcx, 24}, {oR8, 40},
	} {
		b.store(oRsp, field.local, field.reg)
	}
	b.readTaskOwnedHandleV2(oRdx)
	// The output cannot overlap the handle that is cleared after commit.
	b.load(oR8, oRsp, 16)
	b.lea(oR9, oR8, runtimeabi.TaskOwnedHandleV2Bytes)
	b.load(oRax, oRsp, 24)
	b.test(oRax)
	b.jump("invalid", ccE)
	b.mov(oRdx, oRax)
	b.ri(0, oRdx, runtimeabi.TaskOwnedSliceV2Bytes)
	b.jump("invalid", 0x82)
	b.disjoint(oRax, oRdx, oR8, oR9, "invalid")
	b.taskOwnedSliceIdentityV2()
	b.load(oRdi, oRsp, 0)
	b.load(oRsi, oRsp, 8)
	b.mov(oRdx, oR13)
	b.load(oRcx, oRsp, 32)
	b.load(oR8, oRsp, 24)
	b.load(oR9, oRsp, 40)
	b.call(runtimeabi.TaskResultJoinV2Symbol)
	b.test(oRax)
	b.jump("out", ccNE)
	b.load(oRcx, oRsp, 16)
	b.storeImm(oRcx, 0, 0)
	b.storeImm(oRcx, 8, 0)
	b.jump("out", 0)
	b.statusExits()
}

// caller pair, handle16 -> status. A retained, completed Task may be consumed once.
// Waiting/cancelling a still-running Task and the exact retained scope's
// physical-close retry remain separate scheduler obligations.
func (b *ownerMemoryEmitterV1) emitTaskOwnedDropV2() {
	b.fn(runtimeabi.TaskOwnedDropV2Symbol)
	b.prologue()
	b.store(oRsp, 0, oRdi)
	b.store(oRsp, 8, oRsi)
	b.store(oRsp, 16, oRdx)
	b.taskOwnedCallingPairV2()
	b.load(oRdx, oRsp, 16)
	b.readTaskOwnedHandleV2(oRdx)
	b.taskOwnedSliceIdentityV2()
	b.mov(oRdi, oR13)
	b.load(oRsi, oRsp, 32)
	b.call(runtimeabi.TaskResultDropV2Symbol)
	b.test(oRax)
	b.jump("out", ccNE)
	b.load(oRcx, oRsp, 16)
	b.storeImm(oRcx, 0, 0)
	b.storeImm(oRcx, 8, 0)
	b.jump("out", 0)
	b.statusExits()
}

// caller pair, handle16 -> pointer, length, token, status. The private 24-byte
// output is read only after the raw join returned OK. Every other outcome
// returns zero physical value words, so it cannot create a caller owner.
func (b *ownerMemoryEmitterV1) emitTaskOwnedAcquireSliceV2() {
	b.fn(runtimeabi.TaskOwnedAcquireSliceV2Symbol)
	b.prologue()
	b.ri(5, oRsp, 32)
	b.lea(oRcx, oRsp, 48)
	b.imm32(oR8, runtimeabi.TaskOwnedSliceV2Bytes)
	b.call(runtimeabi.TaskOwnedJoinV2Symbol)
	b.mov(oR9, oRax) // fourth Tetra return register, after rax/rdx/r8
	b.test(oRax)
	failure, done := b.fresh(), b.fresh()
	b.jump(failure, ccNE)
	b.load(oRax, oRsp, 48)
	b.load(oRdx, oRsp, 56)
	b.load(oR8, oRsp, 64)
	b.jump(done, 0)
	b.label(failure)
	b.rr(0x31, oRax, oRax)
	b.rr(0x31, oRdx, oRdx)
	b.rr(0x31, oR8, oR8)
	b.label(done)
	b.epilogue()
}
