package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// The gate is one atomic word. Never decrement only its low half: that could
// reopen closed admission or repair a corrupt count. The caller has resolved
// the authoritative row through a held typed-directory operation.
type islandOperationGateEmitterV2 struct {
	e         *x64.Emitter
	row       int32
	pinned    int32
	failAt    int
	corruptAt int
}

func (g islandOperationGateEmitterV2) address() {
	g.e.MovRdiFromRbpDisp(g.row)
	g.e.AddRdiImm32(80)
}

func (g islandOperationGateEmitterV2) acquire() {
	e := g.e
	g.address()
	retry := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	open := e.JgeRel32()
	emitDomainFail(e, g.failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, open, len(e.Buf))
	e.CmpRaxImm32(65535)
	patchMemoryRuntimeJump(e, e.JaRel32(), g.corruptAt)
	space := emitWorkerJbRel32(e)
	emitDomainFail(e, g.failAt, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, space, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xc0, 1) // add r8, 1
	e.LockCmpxchgMem64RdiPtrR8()
	patchMemoryRuntimeJump(e, e.JnzRel32(), retry)
	emitDomainSetFlag(e, g.pinned)
}

// release drops exactly the pin acquired by this invocation. Invalid observed
// values are fatal without a write, including CLOSED|1 and open zero.
func (g islandOperationGateEmitterV2) release() {
	e := g.e
	g.address()
	retry := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JzRel32(), g.corruptAt)
	e.CmpRaxImm32(65535)
	patchMemoryRuntimeJump(e, e.JaRel32(), g.corruptAt)
	e.MovR8Rax()
	e.Emit(0x49, 0x83, 0xe8, 1) // sub r8, 1
	e.LockCmpxchgMem64RdiPtrR8()
	patchMemoryRuntimeJump(e, e.JnzRel32(), retry)
	emitDomainClearFlag(e, g.pinned)
}

// promote consumes the sole owned pin. A failed CAS never retries admission:
// valid contention releases exactly this operation's pin and reports BUSY.
// Corrupt observations leave the entire gate unchanged.
func (g islandOperationGateEmitterV2) promote() {
	e := g.e
	g.address()
	e.MovRaxImm64(uint64(1) << 63)
	e.MovR8Rax()
	e.MovEaxImm32(1)
	e.LockCmpxchgMem64RdiPtrR8()
	exclusive := e.JzRel32()
	e.TestRaxRax()
	patchMemoryRuntimeJump(e, e.JzRel32(), g.corruptAt)
	e.CmpRaxImm32(65535)
	patchMemoryRuntimeJump(e, e.JaRel32(), g.corruptAt)
	g.release()
	emitDomainFail(e, g.failAt, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, exclusive, len(e.Buf))
	emitDomainClearFlag(e, g.pinned)
}
