package actorsrt

import "tetra_language/compiler/internal/backend/x64"

// All metadata operations below run on the cooperative process-root worker.
// No send staging or receive claim operation yields. A blocked receive stores
// its intent per actor; its stack retains the exact expected fingerprint.
func (c *ownedMailboxEmitterV2) shl(reg int, bits byte) {
	c.rex(true, 0, reg)
	c.e.Emit(0xc1, byte(0xe0|reg&7), bits)
}

func (c *ownedMailboxEmitterV2) rootRequired() {
	c.metadata(10, 0)
	c.load(0, 10, ownedRootDomainV2)
	c.requireNonzero(0)
}

func (c *ownedMailboxEmitterV2) sendRequired() {
	c.rootRequired()
	c.load(0, 10, ownedSendActiveV2)
	c.imm(1, 1)
	c.bin(0x39, 0, 1)
	c.requireEqual()
}

func (c *ownedMailboxEmitterV2) slotRequired(reg int) {
	c.imm(1, 8)
	c.bin(0x39, reg, 1)
	ok := c.e.JbRel32()
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(ok)
}

func (c *ownedMailboxEmitterV2) recvActorRequired() {
	c.rootRequired()
	c.load32(0, 15, schedCurrentIdxOff)
	c.e.AddRaxImm32(1)
	c.load(1, 10, ownedRecvActorV2)
	c.bin(0x39, 0, 1)
	c.requireEqual()
	c.load(0, 10, ownedRecvRowV2+ownedRowTypeV2)
	c.requireNonzero(0)
}

func (c *ownedMailboxEmitterV2) intent(reg int) {
	c.load32(reg, 15, schedCurrentIdxOff)
	c.imm(1, maxActors)
	c.bin(0x39, reg, 1)
	ok := c.e.JbRel32()
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(ok)
	c.shl(reg, 3)
	c.metadata(1, ownedRecvIntentV2)
	c.bin(0x01, reg, 1)
}

func (c *ownedMailboxEmitterV2) drop() {
	// rdi=payload pointer, rsi=exact allocation token. Empty slices own no
	// allocation and have the exact (0,0) pair.
	c.frame(32)
	c.store(5, -8, 7)
	c.store(5, -16, 6)
	c.bin(0x85, 7, 7)
	allocated := c.e.JnzRel32()
	c.bin(0x85, 6, 6)
	c.requireEqual()
	c.e.XorEaxEax()
	c.ret()
	c.patch(allocated)
	c.requireNonzero(6)
	c.rootRequired()
	c.load(0, 10, ownedRootBindingCallbackV2)
	c.indirect(0)
	c.metadata(10, 0)
	c.load(1, 10, ownedRootDomainV2)
	c.bin(0x39, 0, 1)
	c.requireEqual()
	c.load(1, 10, ownedRootAuthorityV2)
	c.bin(0x39, 2, 1)
	c.requireEqual()
	for _, callback := range []int32{ownedDropBeginCallbackV2, ownedDropFinishCallbackV2} {
		c.metadata(10, 0)
		c.load(7, 5, -8)
		c.load(6, 5, -16)
		c.load(2, 10, ownedRootDomainV2)
		c.load(1, 10, ownedRootAuthorityV2)
		c.load(0, 10, callback)
		c.indirect(0)
		c.bin(0x85, 0, 0)
		c.requireEqual()
	}
	c.e.XorEaxEax()
	c.ret()
}

func (c *ownedMailboxEmitterV2) releaseRow() {
	// rdi=private row, rsi=matching payload slot base. Descriptor leaves are
	// constructed in payload-slot order. Destroy them in reverse order, retiring
	// each token before the frozen callbacks; leave no authority on recycle.
	c.frame(32)
	c.store(5, -8, 7)
	c.store(5, -16, 6)
	for slot := 7; slot >= 0; slot-- {
		c.load(10, 5, -8)
		c.load(6, 10, ownedRowTokenV2+int32(slot*8))
		c.bin(0x85, 6, 6)
		empty := c.e.JzRel32()
		c.e.XorEaxEax()
		c.store(10, ownedRowTokenV2+int32(slot*8), 0)
		c.load(7, 5, -16)
		c.load(7, 7, int32(slot*8))
		c.requireNonzero(7)
		c.call("__tetra_actor_owned_drop_v2")
		c.patch(empty)
	}
	c.load(10, 5, -8)
	c.e.XorEaxEax()
	c.store(10, ownedRowTypeV2, 0)
	c.ret()
}

func (c *ownedMailboxEmitterV2) sendBegin() {
	// Frozen actor ref (low,high), typed tag/count, exact fingerprint pointer.
	c.frame(64)
	for index, reg := range []int{7, 6, 2, 1, 8, 3} {
		c.store(5, -8*int32(index+1), reg)
	}
	c.rootRequired()
	c.load(0, 10, ownedSendActiveV2)
	c.bin(0x85, 0, 0)
	c.requireEqual()
	c.load(0, 5, -32)
	c.requireNonzero(0)
	c.e.SubRaxImm32(1)
	c.slotRequired(0)
	c.load(0, 5, -40)
	c.requireNonzero(0)
	c.load32(0, 5, -16)
	c.imm(1, actorRefLocalHighSlot)
	c.bin(0x39, 0, 1)
	local := c.e.JzRel32()
	// Remote/non-root recipients are not a successor route. The failed send
	// still consumes and drops every staged active owner before commit returns.
	c.e.MovEaxImm32(0xffffffff)
	failed := c.e.JmpRel32()
	c.patch(local)
	for index, reg := range []int{7, 6, 2, 1} {
		c.load(reg, 5, -8*int32(index+1))
	}
	c.call("__tetra_actor_send_begin")
	c.patch(failed)
	c.metadata(10, 0)
	c.store(10, ownedSendStatusV2, 0)
	c.imm(1, 1)
	c.store(10, ownedSendActiveV2, 1)
	c.imm(1, 0)
	c.store(10, ownedSendNodeV2, 1)
	c.bin(0x85, 0, 0)
	notSent := c.e.JnzRel32()
	c.load(7, 15, schedPendingMsgOff)
	c.requireNonzero(7)
	c.store(10, ownedSendNodeV2, 7)
	c.call("__tetra_actor_owned_row_v2")
	for offset := int32(0); offset < ownedRowTokenV2+8*8; offset += 8 {
		c.load(1, 0, offset)
		c.bin(0x85, 1, 1)
		c.requireEqual()
	}
	c.load(1, 5, -40)
	c.store(0, ownedRowTypeV2, 1)
	staged := c.e.JmpRel32()
	c.patch(notSent)
	// A failed send retains every claim until commit. Immediate leaf drops
	// would follow lowering's forward transfer order rather than destruction order.
	c.metadata(0, ownedFailedRowV2)
	for offset := int32(0); offset < ownedRowTokenV2+8*8; offset += 8 {
		c.load(1, 0, offset)
		c.bin(0x85, 1, 1)
		c.requireEqual()
	}
	c.load(1, 5, -40)
	c.store(0, ownedRowTypeV2, 1)
	c.patch(staged)
	c.metadata(10, 0)
	c.load(0, 10, ownedSendStatusV2)
	c.load(3, 5, -48)
	c.ret()
}

func (c *ownedMailboxEmitterV2) sendSlot() {
	c.frame(32)
	c.store(5, -8, 7)
	c.store(5, -16, 6)
	c.sendRequired()
	c.load(0, 5, -8)
	c.slotRequired(0)
	c.load(0, 10, ownedSendStatusV2)
	c.bin(0x85, 0, 0)
	notSent := c.e.JnzRel32()
	c.load(7, 5, -8)
	c.load(6, 5, -16)
	c.call("__tetra_actor_send_slot")
	c.bin(0x85, 0, 0)
	c.requireEqual()
	done := c.e.JmpRel32()
	c.patch(notSent)
	c.load(0, 5, -8)
	c.shl(0, 3)
	c.metadata(10, ownedFailedSlotsV2)
	c.bin(0x01, 10, 0)
	c.load(6, 5, -16)
	c.store(10, 0, 6)
	c.patch(done)
	c.e.XorEaxEax()
	c.ret()
}

func (c *ownedMailboxEmitterV2) sendLeaf() {
	// rdi=payload pointer slot, rsi=pointer, rdx=exact owner token.
	c.frame(48)
	for index, reg := range []int{7, 6, 2} {
		c.store(5, -8*int32(index+1), reg)
	}
	c.sendRequired()
	c.load(0, 5, -8)
	c.slotRequired(0)
	c.load(0, 10, ownedSendStatusV2)
	c.bin(0x85, 0, 0)
	failed := c.e.JnzRel32()
	c.load(7, 10, ownedSendNodeV2)
	c.call("__tetra_actor_owned_row_v2")
	c.metadata(10, 0)
	c.load(10, 10, ownedSendNodeV2)
	c.e.Emit(0x49, 0x81, 0xc2) // add r10,msgPayload0
	c.e.Buf = append(c.e.Buf, byte(msgPayload0), 0, 0, 0)
	rowReady := c.e.JmpRel32()
	c.patch(failed)
	c.metadata(0, ownedFailedRowV2)
	c.metadata(10, ownedFailedSlotsV2)
	c.patch(rowReady)
	c.load(1, 5, -8)
	c.shl(1, 3)
	c.bin(0x01, 0, 1)
	c.load(2, 0, ownedRowTokenV2)
	c.bin(0x85, 2, 2)
	c.requireEqual()
	c.bin(0x01, 10, 1)
	c.load(2, 10, 0)
	c.load(6, 5, -16)
	c.bin(0x39, 2, 6)
	c.requireEqual()
	c.load(2, 5, -24)
	c.bin(0x85, 6, 6)
	empty := c.e.JzRel32()
	c.requireNonzero(2)
	coherent := c.e.JmpRel32()
	c.patch(empty)
	c.bin(0x85, 2, 2)
	c.requireEqual()
	c.patch(coherent)
	c.store(0, ownedRowTokenV2, 2)
	c.e.XorEaxEax()
	c.ret()
}

func (c *ownedMailboxEmitterV2) sendCommit() {
	c.frame(32)
	c.sendRequired()
	c.load(0, 10, ownedSendStatusV2)
	c.store(5, -8, 0)
	c.bin(0x85, 0, 0)
	failed := c.e.JnzRel32()
	c.call("__tetra_actor_send_commit")
	c.bin(0x85, 0, 0)
	c.requireEqual()
	done := c.e.JmpRel32()
	c.patch(failed)
	c.metadata(7, ownedFailedRowV2)
	c.metadata(6, ownedFailedSlotsV2)
	c.call("__tetra_actor_owned_release_row_v2")
	c.metadata(10, ownedFailedSlotsV2)
	c.e.XorEaxEax()
	for slot := 0; slot < 8; slot++ {
		c.store(10, int32(slot*8), 0)
	}
	c.patch(done)
	c.metadata(10, 0)
	c.e.XorEaxEax()
	c.store(10, ownedSendActiveV2, 0)
	c.store(10, ownedSendNodeV2, 0)
	c.load(0, 5, -8)
	c.ret()
}

// The inline hook preserves the predecessor's live registers and flags.
// It runs before the node is copied to receive scratch or recycled.
func emitSendTypedOwnedRecvTransferV2(e *x64.Emitter) {
	value, found := ownedMailboxEmittersV2.Load(e)
	if !found {
		return
	}
	c := value.(*ownedMailboxEmitterV2)
	c.e.Emit(0x9c) // pushfq
	registers := []int{0, 1, 2, 6, 7, 8, 9, 10, 11}
	for _, reg := range registers {
		c.rex(false, 0, reg)
		c.e.Emit(0x50 | byte(reg&7))
	}
	c.mov(7, 0)
	c.call("__tetra_actor_owned_recv_transfer_v2")
	for index := len(registers) - 1; index >= 0; index-- {
		reg := registers[index]
		c.rex(false, 0, reg)
		c.e.Emit(0x58 | byte(reg&7))
	}
	c.e.Emit(0x9d) // popfq
}

func (c *ownedMailboxEmitterV2) recvTransfer() {
	c.frame(48)
	c.store(5, -8, 7)
	c.call("__tetra_actor_owned_row_v2")
	c.store(5, -16, 0)
	c.load(2, 0, ownedRowTypeV2)
	c.store(5, -24, 2)
	c.intent(8)
	c.load(1, 8, 0)
	c.bin(0x85, 2, 2)
	owned := c.e.JnzRel32()
	c.bin(0x85, 1, 1)
	defaultLane := c.e.JzRel32()
	c.call("__tetra_actor_owned_fatal_v2") // No owned sender can supply this birth.
	c.patch(owned)
	c.bin(0x85, 1, 1)
	compatibleIntent := c.e.JnzRel32()
	c.load(7, 5, -16)
	c.load(6, 5, -8)
	c.e.AddRsiImm32(msgPayload0)
	c.call("__tetra_actor_owned_release_row_v2")
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(compatibleIntent)
	c.metadata(10, 0)
	c.load(0, 10, ownedRecvActorV2)
	c.bin(0x85, 0, 0)
	c.requireEqual()
	c.load(0, 10, ownedRecvRowV2)
	c.bin(0x85, 0, 0)
	c.requireEqual()
	c.load(2, 5, -16)
	for offset := int32(0); offset < ownedRowTokenV2+8*8; offset += 8 {
		c.load(0, 2, offset)
		c.store(10, ownedRecvRowV2+offset, 0)
		c.imm(1, 0)
		c.store(2, offset, 1)
	}
	c.load32(0, 15, schedCurrentIdxOff)
	c.e.AddRaxImm32(1)
	c.store(10, ownedRecvActorV2, 0)
	c.e.XorEaxEax()
	c.store(8, 0, 0)
	c.patch(defaultLane)
	c.e.XorEaxEax()
	c.ret()
}

func (c *ownedMailboxEmitterV2) recvDiscard() {
	c.frame(16)
	c.recvActorRequired()
	c.metadata(7, ownedRecvRowV2)
	c.mov(6, 15)
	c.e.AddRsiImm32(schedRecvScratchOff + msgPayload0)
	c.call("__tetra_actor_owned_release_row_v2")
	c.metadata(10, 0)
	c.e.XorEaxEax()
	c.store(10, ownedRecvActorV2, 0)
	c.ret()
}

func (c *ownedMailboxEmitterV2) recvBegin() {
	// rdi=fingerprint, rsi=tag base, rdx=variant count, rcx=payload slots.
	c.frame(64)
	for index, reg := range []int{7, 6, 2, 1, 3} {
		c.store(5, -8*int32(index+1), reg)
	}
	c.rootRequired()
	c.load(0, 5, -8)
	c.requireNonzero(0)
	c.intent(8)
	c.load(1, 8, 0)
	c.bin(0x85, 1, 1)
	c.requireEqual()
	c.store(8, 0, 0)
	c.call("__tetra_actor_recv_begin")
	c.store(5, -48, 0) // preserve tag across checks
	c.recvActorRequired()
	c.load(8, 10, ownedRecvRowV2+ownedRowTypeV2)
	c.load(9, 5, -8)
	var incompatible []int
	for offset := int32(0); offset < 64; offset += 8 {
		c.load(0, 8, offset)
		c.load(1, 9, offset)
		c.bin(0x39, 0, 1)
		incompatible = append(incompatible, c.e.JnzRel32())
	}
	c.load32(0, 15, schedRecvScratchOff+msgCountOff)
	c.load32(1, 5, -32)
	c.bin(0x39, 0, 1)
	incompatible = append(incompatible, c.e.JnzRel32())
	c.load32(0, 5, -48)
	c.load32(1, 5, -16)
	c.rex(false, 1, 0)
	c.e.Emit(0x29, 0xc8) // sub eax,ecx; match the predecessor's u32 tag wrap
	c.load32(1, 5, -24)
	c.bin(0x39, 0, 1)
	incompatible = append(incompatible, c.e.JaeRel32())
	c.load(0, 5, -48)
	c.load(3, 5, -40)
	c.ret()
	for _, at := range incompatible {
		c.patch(at)
	}
	c.call("__tetra_actor_owned_recv_discard_v2")
	c.call("__tetra_actor_owned_fatal_v2")
}

func (c *ownedMailboxEmitterV2) recvToken() {
	c.frame(16)
	c.store(5, -8, 7)
	c.recvActorRequired()
	c.load(0, 5, -8)
	c.slotRequired(0)
	c.shl(0, 3)
	c.metadata(10, ownedRecvRowV2+ownedRowTokenV2)
	c.bin(0x01, 10, 0)
	c.load(0, 10, 0)
	c.imm(1, 0)
	c.store(10, 0, 1)
	c.ret()
}

func (c *ownedMailboxEmitterV2) recvClaim() {
	c.frame(16)
	c.recvActorRequired()
	for slot := 0; slot < 8; slot++ {
		c.load(0, 10, ownedRecvRowV2+ownedRowTokenV2+int32(slot*8))
		c.bin(0x85, 0, 0)
		c.requireEqual()
	}
	c.e.XorEaxEax()
	c.store(10, ownedRecvActorV2, 0)
	c.store(10, ownedRecvRowV2+ownedRowTypeV2, 0)
	c.ret()
}
