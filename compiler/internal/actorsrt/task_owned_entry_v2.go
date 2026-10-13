package actorsrt

import "tetra_language/compiler/internal/runtimeabi"

// authenticateCurrentTaskV2 joins the complete supplied identity to the
// current scheduler record, canonical composite row and its exact ACTIVE pair.
// r13 is the full slot, [rsp+32] the full generation; rbx/r12 receive the
// record/row. The private scheduler cell still needs authenticated construction
// before this unselected component can be used by a source program.
func (b *ownerMemoryEmitterV1) authenticateCurrentTaskV2() {
	b.test(oR13)
	b.jump("invalid", ccE)
	b.ri(7, oR13, maxActors)
	b.jump("invalid", ccAE)
	b.cmpImm(oRsp, 32, 0)
	b.jump("invalid", ccE)
	b.sched(oRax)
	b.test(oRax)
	b.jump("stale", ccE)
	b.load32(oRcx, oRax, schedCurrentIdxOff)
	b.rr(0x39, oRcx, oR13)
	b.jump("stale", ccNE)
	b.load(oRcx, oRax, schedActorsPtrOff)
	b.test(oRcx)
	b.jump("stale", ccE)
	b.recordFromIndex(oRbx, oR13)
	b.cmp32Imm(oRbx, ownerRecordKindOffV1, 2)
	b.jump("stale", ccNE)
	b.cmp32Imm(oRbx, ownerRecordPhaseOffV1, 1)
	b.jump("stale", ccNE)
	b.leaData(oRax, 0)
	b.load(oRdx, oRax, 0)
	b.test(oRdx)
	b.jump("stale", ccE)
	b.imul3(oR12, oR13, rowBytesV1)
	b.rr(0x01, oR12, oRdx)
	b.mem(true, []byte{0x3b}, oR12, oRbx, ownerRecordRowOffV1)
	b.jump("stale", ccNE)
	b.load(oRax, oRsp, 32)
	for _, field := range []struct{ base, offset int }{
		{oRbx, ownerRecordGenerationOffV1}, {oR12, rowGenerationV1}, {oR12, rowOwnedGenV1},
	} {
		b.mem(true, []byte{0x3b}, oRax, field.base, int32(field.offset))
		b.jump("stale", ccNE)
	}
	b.cmpImm(oR12, rowSlotFlagsV1, 1)
	b.jump("stale", ccNE)
	for _, field := range []struct{ row, record int32 }{
		{rowMemoryDomainV2, ownerRecordDomainOffV1}, {rowMemoryAuthV2, ownerRecordAuthorityOffV1},
	} {
		b.load(oRax, oR12, field.row)
		b.test(oRax)
		b.jump("stale", ccE)
		b.mem(true, []byte{0x3b}, oRax, oRbx, field.record)
		b.jump("stale", ccNE)
	}
	// The worker must own execution, either running or on its finalizer.
	b.load(oRax, oR12, rowLifecycleV1)
	b.mov(oRcx, oRax)
	b.shift(5, oRcx, 9)
	b.ri(4, oRcx, 0x7f)
	b.ri(7, oRcx, ownerWorkerHandleV1)
	b.jump("stale", ccNE)
	b.ri(4, oRax, 0xf)
	b.ri(7, oRax, 4)
	ready := b.fresh()
	b.jump(ready, ccE)
	b.ri(7, oRax, 10)
	b.jump("stale", ccNE)
	b.label(ready)
}

func (b *ownerMemoryEmitterV1) requireTaskOwnedCarrierV2() {
	b.load(oRax, oRbx, ownerRecordGenerationOffV1)
	b.mem(true, []byte{0x3b}, oRax, oRbx, ownerRecordResultCarrierGenerationOffV2)
	b.jump("stale", ccNE)
}

// domain, authority, slot, generation -> status. This is the entry adapter's
// first operation, before its worker can allocate or return an owner.
func (b *ownerMemoryEmitterV1) emitTaskOwnedContextV2() {
	b.fn(runtimeabi.TaskOwnedContextV2Symbol)
	b.prologue()
	b.store(oRsp, 0, oRdi)
	b.store(oRsp, 8, oRsi)
	b.store(oRsp, 32, oRcx)
	b.mov(oR13, oRdx)
	b.authenticateCurrentTaskV2()
	for _, field := range []struct{ row, argument int32 }{
		{rowMemoryDomainV2, 0}, {rowMemoryAuthV2, 8},
	} {
		b.load(oRax, oR12, field.row)
		b.mem(true, []byte{0x3b}, oRax, oRsp, field.argument)
		b.jump("invalid", ccNE)
	}
	b.requireTaskOwnedCarrierV2()
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportOwnedV2)
	b.jump("stale", ccNE)
	b.rr(0x31, oRax, oRax)
	b.jump("out", 0)
	b.statusExits()
}

// The exact ACTIVE pair, pointer, logical length and physical token -> status.
// It is used only while the entry adapter still owns an unregistered result.
func (b *ownerMemoryEmitterV1) emitTaskOwnedReleaseValueV2() {
	b.fn(runtimeabi.TaskOwnedReleaseValueV2Symbol)
	b.prologue()
	for index, reg := range []int{oRdi, oRsi, oRdx, oRcx, oR8} {
		b.store(oRsp, int32(8*index), reg)
	}
	// Zero length is a refused successful result, but a constructed empty
	// allocation still needs its exact token released. Its physical minimum
	// is one byte under the allocation protocol, so scrub max(1, logical).
	for _, offset := range []int32{0, 8, 16, 32} {
		b.cmpImm(oRsp, offset, 0)
		b.failIf(ccE, 0xd0)
	}
	for step, name := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		if step == 1 {
			b.load(oRdi, oRsp, 16)
			b.load(oRcx, oRsp, 24)
			positive := b.fresh()
			b.test(oRcx)
			b.jump(positive, ccNE)
			b.imm32(oRcx, 1)
			b.label(positive)
			b.rr(0x31, oRax, oRax)
			b.e.Emit(0xf3, 0xaa)
		}
		for _, field := range []struct {
			reg   int
			local int32
		}{{oRdi, 16}, {oRsi, 32}, {oRdx, 0}, {oRcx, 8}} {
			b.load(field.reg, oRsp, field.local)
		}
		b.call(name)
		b.test(oRax)
		b.failIf(ccNE, 0xd1+uint32(step))
	}
	b.rr(0x31, oRax, oRax)
	b.epilogue()
}

// slot, generation -> status. The current Task drops a constructed OPEN or
// PUBLISHED result before terminal teardown. Only registered entries transfer
// to this finalizer; an unregistered value remains the entry adapter's owner.
func (b *ownerMemoryEmitterV1) emitTaskResultAbortV2() {
	b.fn(runtimeabi.TaskResultAbortV2Symbol)
	b.prologue()
	b.mov(oR13, oRdi)
	b.store(oRsp, 32, oRsi)
	b.authenticateCurrentTaskV2()
	b.requireTaskOwnedCarrierV2()
	b.cmpImm(oR12, rowTaskResultLenV1, hdrBytesV2)
	b.jump("invalid", 0x82)
	b.load(oR14, oR12, rowTaskResultV1)
	b.test(oR14)
	b.jump("stale", ccE)
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportOwnedV2)
	b.jump("not_started", ccE)
	b.ri(7, oRax, transportFinalV2)
	b.jump("open", ccE)
	b.ri(7, oRax, transportResultV2)
	b.jump("stale", ccNE)
	b.cmp32Imm(oR14, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	b.jump("stale", ccNE)
	b.imm32(oRax, completionReadyV2)
	b.store(oRsp, 0, oRax)
	b.jump("header", 0)
	b.label("open")
	b.cmp32Imm(oR14, hdrStateV2, runtimeabi.TaskResultTransportV2StateOpen)
	b.jump("stale", ccNE)
	b.imm32(oRax, 1)
	b.store(oRsp, 0, oRax)
	b.label("header")
	b.load(oRax, oRsp, 32)
	b.mem(true, []byte{0x3b}, oRax, oR14, hdrGenV2)
	b.jump("stale", ccNE)
	b.load32(oRcx, oR14, hdrCountV2)
	b.ri(7, oRcx, runtimeabi.TaskResultTransportV2MaxEntries)
	b.jump("stale", 0x87)
	b.load32(oRdx, oR14, hdrNextV2)
	b.rr(0x39, oRdx, oRcx)
	b.jump("stale", 0x87)
	// An OPEN result may have a partial entry table. Publication requires
	// the full table; a corrupted PUBLISHED count must not hide an owner.
	b.cmp32Imm(oR14, hdrStateV2, runtimeabi.TaskResultTransportV2StatePublished)
	partial := b.fresh()
	b.jump(partial, ccNE)
	b.rr(0x39, oRdx, oRcx)
	b.jump("stale", ccNE)
	b.label(partial)
	b.load(oRax, oR14, hdrLogicalV2)
	b.ri(7, oRax, runtimeabi.TaskResultTransportV2MaxBytes)
	b.jump("stale", 0x87)
	b.load(oRax, oR14, hdrResultV2)
	b.ri(7, oRax, runtimeabi.TaskResultTransportV2MaxBytes)
	b.jump("stale", 0x87)
	b.store(oRsp, 40, oRdx)
	b.imul3(oRdx, oRcx, entryBytesV2)
	b.ri(0, oRdx, hdrBytesV2)
	b.mem(true, []byte{0x3b}, oRdx, oR14, hdrSpanV2)
	b.jump("stale", ccNE)
	b.mem(true, []byte{0x03}, oRdx, oR14, hdrResultV2)
	b.mem(true, []byte{0x3b}, oRdx, oR12, rowResultUsableV2)
	b.jump("stale", 0x87)
	b.load(oRax, oR12, rowOwnedControlV1)
	b.ri(4, oRax, 0xff)
	b.ri(7, oRax, transportResultV2)
	b.jump("claim_open", ccNE)
	b.completionTry(completionReadyV2, completionDropV2, "stale")
	b.union(transportResultV2, transportDroppingV2, 0xd3)
	b.jump("release_entries", 0)
	b.label("claim_open")
	b.completionTry(1, completionDropV2, "stale")
	b.union(transportFinalV2, transportDroppingV2, 0xd4)
	b.jump("release_entries", 0)
	b.label("not_started")
	b.completionTry(0, completionDropV2, "stale")
	b.union(transportOwnedV2, transportDroppingV2, 0xd5)
	b.storeImm(oRsp, 40, 0)
	b.label("release_entries")
	b.load(oRcx, oRsp, 40)
	b.test(oRcx)
	b.jump("payload", ccE)
	b.label("entry")
	b.ri(5, oRcx, 1)
	b.store(oRsp, 40, oRcx)
	b.imul3(oR13, oRcx, entryBytesV2)
	b.ri(0, oR13, hdrBytesV2)
	b.rr(0x01, oR13, oR14)
	for step, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		if step == 1 {
			b.load(oRdi, oR13, runtimeabi.TaskResultTransportV2EntryPointerOffset)
			b.load(oRcx, oR13, runtimeabi.TaskResultTransportV2EntryLogicalOffset)
			b.rr(0x31, oRax, oRax)
			b.e.Emit(0xf3, 0xaa)
		}
		for _, field := range []struct {
			reg    int
			offset int32
		}{
			{oRdi, runtimeabi.TaskResultTransportV2EntryPointerOffset},
			{oRsi, runtimeabi.TaskResultTransportV2EntryTokenOffset},
			{oRdx, runtimeabi.TaskResultTransportV2EntryDomainOffset},
			{oRcx, runtimeabi.TaskResultTransportV2EntryAuthorityOffset},
		} {
			b.load(field.reg, oR13, field.offset)
		}
		b.call(symbol)
		b.test(oRax)
		b.failIf(ccNE, 0xd6+uint32(step))
	}
	b.load(oRcx, oRsp, 40)
	b.test(oRcx)
	b.jump("entry", ccNE)
	b.label("payload")
	// A PUBLISHED result has already dropped the payload. OPEN/absent
	// results still own it. Release and scrub before clearing its record.
	b.cmpImm(oR12, rowTaskPayloadV1, 0)
	b.jump("tail", ccE)
	for step, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		if step == 1 {
			b.load(oRdi, oR12, rowTaskPayloadV1)
			b.load(oRcx, oR12, rowTaskPayloadLenV1)
			b.test(oRcx)
			positive := b.fresh()
			b.jump(positive, ccNE)
			b.imm32(oRcx, 1)
			b.label(positive)
			b.rr(0x31, oRax, oRax)
			b.e.Emit(0xf3, 0xaa)
		}
		for _, field := range []struct {
			reg    int
			offset int32
		}{
			{oRdi, 0}, {oRsi, 8}, {oRdx, 24}, {oRcx, 32},
		} {
			b.load(field.reg, oR12, rowTaskPayloadV1+field.offset)
		}
		b.call(symbol)
		b.test(oRax)
		b.failIf(ccNE, 0xd8+uint32(step))
	}
	b.zero(oR12, rowTaskPayloadV1, rowTaskPayloadV1+40)
	b.storeImm(oR12, rowTaskPayloadLenV1, 0)
	b.label("tail")
	b.consumeTail(completionDropV2)
	b.rr(0x31, oRax, oRax)
	b.jump("out", 0)
	b.statusExits()
}

// slot, generation, pointer, logical length, physical token -> status.
// This closed slice adapter owns the returned token after identity joins.
// A contradictory execution identity is fatal with the owner retained.
// Any publication refusal releases the token before the Task can tear down.
func (b *ownerMemoryEmitterV1) emitTaskOwnedPublishSliceV2() {
	b.fn(runtimeabi.TaskOwnedPublishSliceV2Symbol)
	b.prologue()
	// A 32-byte extension keeps the identity, carrier, span and status intact
	// across calls. epilogue restores rsp from rbp, not a fixed local size.
	b.ri(5, oRsp, 32)
	for index, reg := range []int{oRdi, oRsi, oRdx, oRcx, oR8} {
		b.store(oRsp, int32(8*index), reg)
	}
	b.mov(oR13, oRdi)
	b.store(oRsp, 64, oR8)
	b.store(oRsp, 32, oRsi)
	b.authenticateCurrentTaskV2()
	b.requireTaskOwnedCarrierV2()
	b.load(oRax, oRsp, 64)
	b.store(oRsp, 32, oRax)
	for _, offset := range []int32{16, 32} {
		b.cmpImm(oRsp, offset, 0)
		b.failIf(ccE, 0xda)
	}
	b.cmpImm(oRsp, 24, 0)
	b.jump("bad_length", ccE)
	b.load(oRax, oRsp, 24)
	b.ri(7, oRax, runtimeabi.TaskResultTransportV2MaxBytes)
	b.jump("bad_length", 0x87)
	b.load(oRdi, oRsp, 0)
	b.load(oRsi, oRsp, 8)
	b.imm32(oRdx, 1)
	b.imm32(oRcx, runtimeabi.TaskOwnedSliceV2Bytes)
	b.call(runtimeabi.TaskResultBeginV2Symbol)
	b.store(oRsp, 40, oRdx)
	b.test(oRax)
	b.jump("unregistered", ccNE)
	b.imm32(oRdi, 0)
	b.load(oRsi, oRsp, 32)
	b.load(oRdx, oRsp, 16)
	b.load(oRcx, oRsp, 24)
	b.imm32(oR8, 0)
	b.call(runtimeabi.TaskResultEntryV2Symbol)
	b.test(oRax)
	b.jump("unregistered", ccNE)
	b.load(oRdx, oRsp, 40)
	for index, local := range []int32{16, 24, 32} {
		b.load(oRax, oRsp, local)
		b.store(oRdx, int32(8*index), oRax)
	}
	b.call(runtimeabi.TaskResultPublishV2Symbol)
	b.test(oRax)
	b.jump("out", ccE)
	b.store(oRsp, 48, oRax)
	b.jump("abort", 0)
	b.label("bad_length")
	b.imm32(oRax, transportInvalidV2)
	b.label("unregistered")
	b.store(oRsp, 48, oRax)
	b.load(oRdi, oR12, rowMemoryDomainV2)
	b.load(oRsi, oR12, rowMemoryAuthV2)
	b.load(oRdx, oRsp, 16)
	b.load(oRcx, oRsp, 24)
	b.load(oR8, oRsp, 32)
	b.call(runtimeabi.TaskOwnedReleaseValueV2Symbol)
	b.label("abort")
	b.load(oRdi, oRsp, 0)
	b.load(oRsi, oRsp, 8)
	b.call(runtimeabi.TaskResultAbortV2Symbol)
	b.test(oRax)
	b.failIf(ccNE, 0xdb)
	b.load(oRax, oRsp, 48)
	b.jump("out", 0)
	for _, refusal := range []struct {
		label string
		site  uint32
	}{{"invalid", 0xe0}, {"stale", 0xe1}} {
		b.label(refusal.label)
		b.imm32(oRdi, refusal.site)
		b.call(ownerFatalSymbolV1)
	}
	b.label("out")
	b.epilogue()
}
