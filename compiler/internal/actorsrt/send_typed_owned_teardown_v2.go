package actorsrt

import "tetra_language/compiler/internal/backend/x64"

// Preserve the predecessor register/flag state at shared runtime boundaries.
// A default-lane mailbox has no root configuration or private release row.
func emitSendTypedOwnedBoundaryV2(e *x64.Emitter, name string, argument int) {
	value, found := ownedMailboxEmittersV2.Load(e)
	if !found {
		return
	}
	c := value.(*ownedMailboxEmitterV2)
	c.e.Emit(0x9c)
	registers := []int{0, 1, 2, 6, 7, 8, 9, 10, 11}
	for _, reg := range registers {
		c.rex(false, 0, reg)
		c.e.Emit(0x50 | byte(reg&7))
	}
	if argument >= 0 {
		c.mov(7, argument)
	}
	c.call(name)
	for index := len(registers) - 1; index >= 0; index-- {
		reg := registers[index]
		c.rex(false, 0, reg)
		c.e.Emit(0x58 | byte(reg&7))
	}
	c.e.Emit(0x9d)
}

func emitSendTypedOwnedRecycleV2(e *x64.Emitter) {
	emitSendTypedOwnedBoundaryV2(e, "__tetra_actor_owned_recycle_v2", 0)
}

func emitSendTypedOwnedStoppingDrainV2(e *x64.Emitter) {
	emitSendTypedOwnedBoundaryV2(e, "__tetra_actor_owned_drain_actor_v2", 7)
}

func emitSendTypedOwnedProcessDrainV2(e *x64.Emitter) {
	emitSendTypedOwnedBoundaryV2(e, "__tetra_actor_owned_drain_all_v2", -1)
}

func (c *ownedMailboxEmitterV2) recycle() {
	c.frame(32)
	c.store(5, -8, 7)
	c.call("__tetra_actor_owned_row_v2")
	c.load(1, 0, ownedRowTypeV2)
	c.bin(0x85, 1, 1)
	owns := c.e.JnzRel32()
	// A cleared row cannot retain an allocation token.
	for slot := 0; slot < 8; slot++ {
		c.load(1, 0, ownedRowTokenV2+int32(slot*8))
		c.bin(0x85, 1, 1)
		c.requireEqual()
	}
	c.e.XorEaxEax()
	c.ret()
	c.patch(owns)
	c.mov(7, 0)
	c.load(6, 5, -8)
	c.e.AddRsiImm32(msgPayload0)
	c.call("__tetra_actor_owned_release_row_v2")
	c.ret()
}

func (c *ownedMailboxEmitterV2) drainActor() {
	c.frame(32)
	c.store(5, -8, 7)
	c.metadata(10, 0)
	c.load(0, 10, ownedRootDomainV2)
	c.bin(0x85, 0, 0)
	defaultLane := c.e.JzRel32()
	c.load(7, 5, -8)
	emitDrainActorMailboxInRdi(c.e)
	// Stop/cancel can end a blocked receive without returning to its stack.
	// Clear that actor's intent before the predecessor can reuse its slot.
	c.load(0, 5, -8)
	c.load(1, 15, schedActorsPtrOff)
	c.bin(0x29, 0, 1)
	c.rex(true, 0, 0)
	c.e.Emit(0xc1, 0xe8, actorSizeShift)
	c.imm(1, maxActors)
	c.bin(0x39, 0, 1)
	ok := c.e.JbRel32()
	c.call("__tetra_actor_owned_fatal_v2")
	c.patch(ok)
	c.shl(0, 3)
	c.metadata(10, ownedRecvIntentV2)
	c.bin(0x01, 10, 0)
	c.e.XorEaxEax()
	c.store(10, 0, 0)
	c.patch(defaultLane)
	c.e.XorEaxEax()
	c.ret()
}

func (c *ownedMailboxEmitterV2) drainAll() {
	c.frame(32)
	c.metadata(10, 0)
	c.load(0, 10, ownedRootDomainV2)
	c.bin(0x85, 0, 0)
	defaultLane := c.e.JzRel32()
	c.load(0, 10, ownedSendActiveV2)
	c.bin(0x85, 0, 0)
	c.requireEqual()
	c.load(0, 10, ownedRecvActorV2)
	c.bin(0x85, 0, 0)
	c.requireEqual()
	c.e.XorEaxEax()
	c.store(5, -8, 0)
	loop := len(c.e.Buf)
	c.load(0, 5, -8)
	c.imm(1, maxActors)
	c.bin(0x39, 0, 1)
	done := c.e.JaeRel32()
	c.shl(0, actorSizeShift)
	c.load(7, 15, schedActorsPtrOff)
	c.bin(0x01, 7, 0)
	c.call("__tetra_actor_owned_drain_actor_v2")
	c.load(0, 5, -8)
	c.e.AddRaxImm32(1)
	c.store(5, -8, 0)
	at := c.e.JmpRel32()
	if err := x64.PatchRel32(c.e.Buf, at, loop); err != nil {
		panic(err)
	}
	c.patch(done)
	c.patch(defaultLane)
	c.e.XorEaxEax()
	c.ret()
}
