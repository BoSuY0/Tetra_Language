package actorsrt

import "tetra_language/compiler/internal/backend/x64"

// emitActorNetReadFrame retains a bounded connection-owned prefix between pumps.
// It copies a complete frame to rsp+0 for the existing decoder. Incomplete reads
// branch to the caller's no-work return; EOF and fatal errors close the stream.
func emitActorNetReadFrame(e *x64.Emitter, retJumps, closedJumps *[]int) {
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedNetRecvCountOff)
	e.MovRaxRdi()
	e.AddRaxImm32(schedNetRecvBufferOff)
	e.Emit(0x48, 0x01, 0xC8) // add rax, rcx
	e.MovRsiRax()
	e.MovEdxImm32(actorWireFrameSize)
	e.Emit(0x29, 0xCA) // sub edx, ecx: remaining frame bytes
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.MovEdiEax()
	e.MovR10dImm32(0x40)                       // MSG_DONTWAIT; readiness can change after poll
	e.Emit(0x45, 0x31, 0xC0, 0x45, 0x31, 0xC9) // xor r8d,r8d; xor r9d,r9d
	e.MovEaxImm32(linuxSysRecvfrom)
	e.Syscall()
	e.CmpEaxImm32(-4) // EINTR: preserve prefix and retry on the next pump
	*retJumps = append(*retJumps, e.JzRel32())
	e.CmpEaxImm32(-11) // EAGAIN
	*retJumps = append(*retJumps, e.JzRel32())
	e.CmpEaxImm32(1)
	*closedJumps = append(*closedJumps, e.JlRel32())
	e.MovRdiR15()
	e.MovEcxFromRdiDisp(schedNetRecvCountOff)
	e.AddEaxEcx()
	e.MovMem32RdiDispEax(schedNetRecvCountOff)
	e.CmpEaxImm32(actorWireFrameSize)
	*retJumps = append(*retJumps, e.JnzRel32())
	e.MovMem32RdiDispImm32(schedNetRecvCountOff, 0)
	for offset := 0; offset < actorWireFrameSize; offset += 4 {
		e.MovEaxFromRdiDisp(schedNetRecvBufferOff + int32(offset))
		emitMovMem32RspDispEax(e, byte(offset))
	}
}

// Call only with a live scheduler fd. Clearing it prevents repeated POLLHUP
// wakeups from spinning the scheduler after EOF, including truncated frames.
func emitActorNetDisconnect(e *x64.Emitter) {
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.MovMem32RdiDispImm32(schedNetFDOff, 0)
	e.MovMem32RdiDispImm32(schedNetRecvCountOff, 0)
	e.MovMem32RdiDispImm32(schedNetStatusOff, actorWireStatusDown)
	e.MovEdiEax()
	e.MovEaxImm32(linuxSysClose)
	e.Syscall()
}

// emitActorNetWait is used only by the idle scheduler. Existing logical timers
// have already been processed. Preserve the runtime's main-return shutdown
// boundary: an idle child must not keep a completed main alive indefinitely.
func emitActorNetWait(e *x64.Emitter) error {
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	e.TestEaxEax()
	retJumps := []int{e.JzRel32()}
	e.MovEaxFromRdiDisp(schedRuntimeClosingOff)
	e.TestEaxEax()
	retJumps = append(retJumps, e.JnzRel32())
	e.XorEaxEax()
	actorPtrFromEaxToRdi(e)
	e.MovEaxFromRdiDisp(actorStatusOff)
	for _, status := range []int32{statusDone, statusReclaimable, statusStopping} {
		e.CmpEaxImm32(status)
		retJumps = append(retJumps, e.JzRel32())
	}
	e.XorEcxEcx()
	scan := len(e.Buf)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCountOff)
	e.CmpEaxEcx()
	retJumps = append(retJumps, e.JzRel32())
	e.MovEaxEcx()
	actorPtrFromEaxToRdi(e) // preserves the candidate index in ecx
	e.MovEaxFromRdiDisp(actorStatusOff)
	e.CmpEaxImm32(statusBlocked)
	blockedAt := e.JzRel32()
	e.MovEaxEcx()
	e.AddEaxImm32(1)
	e.MovEcxEax()
	nextAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, nextAt, scan); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, blockedAt, len(e.Buf)); err != nil {
		return err
	}
	e.SubRspImm32(16)
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedNetFDOff)
	emitMovMem32RspDispEax(e, 0)
	emitMovMem16RspDispImm16(e, 4, 1) // POLLIN; poll also reports HUP and ERR
	emitMovMem16RspDispImm16(e, 6, 0)
	emitLeaRdiRspDisp(e, 0)
	e.MovEsiImm32(1)
	e.MovEdxImm32(0xFFFFFFFF) // wait indefinitely; no pending logical deadline
	e.MovEaxImm32(linuxSysPoll)
	e.Syscall()
	e.AddRspImm32(16)
	e.CmpEaxImm32(-4) // EINTR returns control to the scheduler
	retryAt := e.JzRel32()
	e.TestEaxEax()
	readyAt := e.JgeRel32()
	emitActorNetDisconnect(e)
	retryTo := len(e.Buf)
	for _, at := range []int{retryAt, readyAt} {
		if err := x64.PatchRel32(e.Buf, at, retryTo); err != nil {
			return err
		}
	}
	e.MovEaxImm32(1)
	e.Ret()
	for _, at := range retJumps {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}
