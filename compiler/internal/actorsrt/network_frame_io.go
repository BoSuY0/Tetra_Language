package actorsrt

import "tetra_language/compiler/internal/backend/x64"

const actorFrameIOTimeoutMs = 5000

// emitActorFrameIO transfers exactly one legacy frame from a caller-stack buffer.
// Socket operations are nonblocking and one monotonic deadline bounds the whole
// frame, including partial progress and EINTR. Success returns FrameSize, failure
// returns -1. A failed registered-stream operation disconnects it: continuing
// after an incomplete write would make later frames ambiguous to the peer.
func emitActorFrameIO(
	e *x64.Emitter, frameOff, fdOff byte, writing, registered bool,
) error {
	e.MovEaxFromRspDisp(int32(fdOff))
	emitLeaRsiRspDisp(e, frameOff)
	e.SubRspImm32(64)
	emitMovMem32RspDispEax(e, 0) // fd
	e.MovRaxRsi()
	e.MovMem64RspDispRax(8)           // frame pointer
	emitMovMem32RspDispImm32(e, 4, 0) // transferred bytes
	var failed []int
	emitActorMonotonicMillis(e, &failed)
	e.AddRaxImm32(actorFrameIOTimeoutMs)
	e.MovMem64RspDispRax(16) // absolute deadline

	loop := len(e.Buf)
	emitActorMonotonicMillis(e, &failed)
	e.MovRcxRax()
	e.MovRaxFromRspDisp(16)
	e.Emit(0x48, 0x29, 0xC8) // sub rax, rcx: remaining milliseconds
	e.TestRaxRax()
	failed = append(failed, e.JzRel32(), e.JlRel32())
	emitMovMem32RspDispEax(e, 24) // poll timeout

	e.MovEaxFromRspDisp(4)
	e.MovEcxEax()
	e.MovRaxFromRspDisp(8)
	e.Emit(0x48, 0x01, 0xC8) // add rax, rcx: advance frame pointer
	e.MovRsiRax()
	e.MovEdxImm32(actorWireFrameSize)
	e.Emit(0x29, 0xCA) // sub edx, ecx: remaining bytes
	e.MovEaxFromRspDisp(0)
	e.MovEdiEax()
	flags := uint32(0x40) // MSG_DONTWAIT
	syscall := uint32(linuxSysRecvfrom)
	if writing {
		flags |= 0x4000 // MSG_NOSIGNAL: EPIPE must not terminate the process
		syscall = linuxSysSendto
	}
	e.MovR10dImm32(flags)
	e.Emit(0x45, 0x31, 0xC0, 0x45, 0x31, 0xC9) // null sockaddr and address length
	e.MovEaxImm32(syscall)
	e.Syscall()
	e.CmpEaxImm32(-4)
	retrySignal := e.JzRel32()
	e.CmpEaxImm32(-11)
	waitAt := e.JzRel32()
	e.CmpEaxImm32(1)
	failed = append(failed, e.JlRel32()) // EOF or a fatal socket error
	e.MovEcxEax()
	e.MovEaxFromRspDisp(4)
	e.AddEaxEcx()
	emitMovMem32RspDispEax(e, 4)
	e.CmpEaxImm32(actorWireFrameSize)
	completeAt := e.JzRel32()
	retryPartial := e.JmpRel32()
	for _, at := range []int{retrySignal, retryPartial} {
		if err := x64.PatchRel32(e.Buf, at, loop); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, waitAt, len(e.Buf)); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(0)
	emitMovMem32RspDispEax(e, 48) // pollfd
	events := uint16(1)           // POLLIN
	if writing {
		events = 4 // POLLOUT
	}
	emitMovMem16RspDispImm16(e, 52, events)
	emitMovMem16RspDispImm16(e, 54, 0)
	emitLeaRdiRspDisp(e, 48)
	e.MovEsiImm32(1)
	e.MovEdxFromRspDisp(24)
	e.MovEaxImm32(linuxSysPoll)
	e.Syscall()
	e.CmpEaxImm32(-4)
	retryPollSignal := e.JzRel32()
	e.CmpEaxImm32(1)
	failed = append(failed, e.JlRel32()) // timeout or fatal poll error
	retryReady := e.JmpRel32()
	for _, at := range []int{retryPollSignal, retryReady} {
		if err := x64.PatchRel32(e.Buf, at, loop); err != nil {
			return err
		}
	}
	for _, at := range failed {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			return err
		}
	}
	if registered {
		emitActorNetDisconnect(e)
	}
	e.MovEaxImm32(0xFFFFFFFF)
	doneAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, completeAt, len(e.Buf)); err != nil {
		return err
	}
	e.MovEaxImm32(actorWireFrameSize)
	if err := x64.PatchRel32(e.Buf, doneAt, len(e.Buf)); err != nil {
		return err
	}
	e.AddRspImm32(64)
	return nil
}

// Scratch timespec occupies rsp+32..47 in emitActorFrameIO. Linux supplies a
// normalized CLOCK_MONOTONIC timespec; conversion does not use wall-clock time.
func emitActorMonotonicMillis(e *x64.Emitter, failed *[]int) {
	e.MovEdiImm32(1) // CLOCK_MONOTONIC
	emitLeaRsiRspDisp(e, 32)
	e.MovEaxImm32(228) // clock_gettime
	e.Syscall()
	e.TestEaxEax()
	*failed = append(*failed, e.JnzRel32())
	e.MovRaxFromRspDisp(32)
	e.Emit(0x48, 0x69, 0xC0, 0xE8, 0x03, 0, 0) // imul rax, rax, 1000
	e.Emit(0x49, 0x89, 0xC0)                   // mov r8, rax
	e.MovRaxFromRspDisp(40)
	e.XorEdxEdx()
	e.MovEcxImm32(1000000)
	e.Emit(0x48, 0xF7, 0xF1) // div rcx: nanoseconds to milliseconds
	e.Emit(0x4C, 0x01, 0xC0) // add rax, r8
}

// A loopback listener can stop accepting even though its port exists. Bound
// connect independently of SYN retry policy and verify SO_ERROR after POLLOUT.
func emitActorConnectWait(e *x64.Emitter, fdOff byte) error {
	e.MovEaxFromRspDisp(int32(fdOff))
	e.SubRspImm32(64)
	emitMovMem32RspDispEax(e, 0)
	var failed []int
	emitActorMonotonicMillis(e, &failed)
	e.AddRaxImm32(actorFrameIOTimeoutMs)
	e.MovMem64RspDispRax(16)
	loop := len(e.Buf)
	emitActorMonotonicMillis(e, &failed)
	e.MovRcxRax()
	e.MovRaxFromRspDisp(16)
	e.Emit(0x48, 0x29, 0xC8) // sub rax, rcx
	e.TestRaxRax()
	failed = append(failed, e.JzRel32(), e.JlRel32())
	e.MovEdxEax()
	e.MovEaxFromRspDisp(0)
	emitMovMem32RspDispEax(e, 48)
	emitMovMem16RspDispImm16(e, 52, 4) // POLLOUT
	emitMovMem16RspDispImm16(e, 54, 0)
	emitLeaRdiRspDisp(e, 48)
	e.MovEsiImm32(1)
	e.MovEaxImm32(linuxSysPoll)
	e.Syscall()
	e.CmpEaxImm32(-4)
	retryAt := e.JzRel32()
	if err := x64.PatchRel32(e.Buf, retryAt, loop); err != nil {
		return err
	}
	e.CmpEaxImm32(1)
	failed = append(failed, e.JlRel32())
	emitMovMem32RspDispImm32(e, 32, 0) // SO_ERROR result
	emitMovMem32RspDispImm32(e, 40, 4) // socklen_t
	e.MovEaxFromRspDisp(0)
	e.MovEdiEax()
	e.MovEsiImm32(1)                     // SOL_SOCKET
	e.MovEdxImm32(4)                     // SO_ERROR
	e.Emit(0x4C, 0x8D, 0x54, 0x24, 0x20) // lea r10, [rsp+32]
	e.Emit(0x4C, 0x8D, 0x44, 0x24, 0x28) // lea r8, [rsp+40]
	e.MovEaxImm32(55)                    // getsockopt
	e.Syscall()
	e.TestEaxEax()
	failed = append(failed, e.JnzRel32())
	e.MovEaxFromRspDisp(32)
	e.TestEaxEax()
	failed = append(failed, e.JnzRel32())
	doneAt := e.JmpRel32()
	for _, at := range failed {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			return err
		}
	}
	e.MovEaxImm32(0xFFFFFFFF)
	if err := x64.PatchRel32(e.Buf, doneAt, len(e.Buf)); err != nil {
		return err
	}
	e.AddRspImm32(64)
	return nil
}
