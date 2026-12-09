package actorsrt

import (
	"encoding/binary"
	"fmt"
	"strings"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/internal/surfaceipc"
)

func emitSurfaceOpen(e *x64.Emitter) error {
	// memfd_create("", 0) gives the Surface host an owned kernel handle without
	// exposing toolkit widgets or filesystem sidecars to Tetra code.
	e.Emit(0x6A, 0x00) // push 0; empty C string on stack
	emitMovRdiRsp(e)
	emitXorEsiEsi(e)
	e.MovEaxImm32(linuxSysMemfdCreate)
	e.Syscall()
	e.AddRspImm32(8)
	e.Ret()
	return nil
}

func emitSurfaceOpenHostIPC(e *x64.Emitter, opt SurfaceHostIPCOptions) error {
	// Host-required Surface mode starts from an AF_UNIX SOCK_SEQPACKET socket. The socket path
	// is validated and embedded by the builder before this runtime object is
	// linked; later requests speak tetra.surface.host-ipc.v1 over this fd.
	const (
		afUnix                  = 1
		sockSeqpacket           = 5
		sockCloexec             = 0x80000
		surfaceHostStackLen     = 128
		surfaceHostHeaderOff    = 0
		surfaceHostResponseOff  = 40
		surfaceHostTitlePtrOff  = 88
		surfaceHostTitleLenOff  = 96
		surfaceHostOpenWidthOff = 104
		surfaceHostOpenHgtOff   = 108
		surfaceHostFDSpill      = 112
	)
	path := strings.TrimSpace(opt.SocketPath)
	if path == "" {
		return fmt.Errorf("surface host IPC socket path is required")
	}
	if strings.ContainsRune(path, '\x00') {
		return fmt.Errorf("surface host IPC socket path must not contain NUL")
	}
	pathBytes := []byte(path)
	if len(pathBytes) > 107 {
		return fmt.Errorf(
			"surface host IPC socket path too long: %d bytes",
			len(pathBytes),
		)
	}
	sockaddr := make([]byte, 2+len(pathBytes)+1)
	binary.LittleEndian.PutUint16(sockaddr[0:2], afUnix)
	copy(sockaddr[2:], pathBytes)

	var failReturnJumps []int
	var failCloseJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(surfaceHostStackLen)
	emitMovMem64RspDispRdi(e, surfaceHostTitlePtrOff)
	emitMovMem64RspDispRsi(e, surfaceHostTitleLenOff)
	emitMovMem32RspDispEdx(e, surfaceHostOpenWidthOff)
	emitMovMem32RspDispEcx(e, surfaceHostOpenHgtOff)

	e.MovEdiImm32(afUnix)
	e.MovEsiImm32(sockSeqpacket | sockCloexec)
	e.MovEdxImm32(0)
	e.MovEaxImm32(linuxSysSocket)
	e.Syscall()
	e.TestEaxEax()
	socketOK := e.JgeRel32()
	failReturnJumps = append(failReturnJumps, e.JmpRel32())
	socketOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, socketOK, socketOKTo); err != nil {
		return err
	}
	e.Emit(0x89, 0x44, 0x24, surfaceHostFDSpill) // fd spill

	e.Emit(0x8B, 0x7C, 0x24, surfaceHostFDSpill) // fd
	sockaddrLeaAt := e.LeaRsiRipDisp()
	e.MovEdxImm32(uint32(len(sockaddr)))
	e.MovEaxImm32(linuxSysConnect)
	e.Syscall()
	e.TestEaxEax()
	connectOK := e.JgeRel32()
	failCloseJumps = append(failCloseJumps, e.JmpRel32())
	connectOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, connectOK, connectOKTo); err != nil {
		return err
	}
	emitSurfaceHostAuthenticatePeer(e, surfaceHostFDSpill, surfaceHostResponseOff, &failCloseJumps)
	e.MovRdxFromRspDisp(surfaceHostTitleLenOff)
	emitSurfaceHostCheckPayloadSize(e, &failCloseJumps)

	emitSurfaceHostInitRequestHeader(e, surfaceHostHeaderOff, surfaceHostOpOpen)
	e.MovEaxFromRspDisp(surfaceHostOpenWidthOff)
	e.MovMem32RspDispEax(surfaceHostHeaderOff + 16)
	e.MovEaxFromRspDisp(surfaceHostOpenHgtOff)
	e.MovMem32RspDispEax(surfaceHostHeaderOff + 20)
	e.MovEaxFromRspDisp(surfaceHostTitleLenOff)
	e.MovMem32RspDispEax(surfaceHostHeaderOff + 28)
	if err := emitSurfaceHostWriteStack(
		e,
		surfaceHostFDSpill,
		surfaceHostHeaderOff,
		surfaceHostRequestHeaderSize,
		&failCloseJumps,
	); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(surfaceHostFDSpill)
	e.MovRdiRax()
	emitMovRsiFromRspDisp(e, surfaceHostTitlePtrOff)
	e.MovRdxFromRspDisp(surfaceHostTitleLenOff)
	if err := emitSurfaceHostIOFull(e, linuxSysSendto, &failCloseJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(
		e,
		surfaceHostFDSpill,
		surfaceHostResponseOff,
		&failCloseJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(
		e,
		surfaceHostResponseOff,
		&failCloseJumps,
	); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(surfaceHostFDSpill)
	e.Leave()
	e.Ret()

	failCloseTo := len(e.Buf)
	for _, at := range failCloseJumps {
		if err := x64.PatchRel32(e.Buf, at, failCloseTo); err != nil {
			return err
		}
	}
	e.MovEaxFromRspDisp(surfaceHostFDSpill)
	e.MovRdiRax()
	e.MovEaxImm32(linuxSysClose)
	e.Syscall()

	failReturnTo := len(e.Buf)
	for _, at := range failReturnJumps {
		if err := x64.PatchRel32(e.Buf, at, failReturnTo); err != nil {
			return err
		}
	}
	e.MovEaxImm32(0xFFFFFFFF)
	e.Leave()
	e.Ret()

	sockaddrOffset := len(e.Buf)
	e.Emit(sockaddr...)
	if err := x64.PatchRel32(e.Buf, sockaddrLeaAt, sockaddrOffset); err != nil {
		return err
	}
	return nil
}

func emitSurfaceCloseHostIPC(e *x64.Emitter) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		stackLen    = 96
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpClose)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	e.MovEaxImm32(linuxSysClose)
	e.Syscall()
	e.XorEaxEax()
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	e.MovEaxImm32(linuxSysClose)
	e.Syscall()
	e.MovEaxImm32(1)
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfaceSimpleHostIPC(e *x64.Emitter, op uint32) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		stackLen    = 96
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, op)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxImm32(1)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfaceNowMSHostIPC(e *x64.Emitter) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		stackLen    = 96
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpNowMS)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 16)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfaceMonotonicNowMS(e *x64.Emitter) error {
	const (
		linuxClockMonotonic  = 1
		linuxSysClockGettime = 228
	)

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(16) // struct timespec { i64 seconds; i64 nanoseconds }
	e.MovEdiImm32(linuxClockMonotonic)
	e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi, [rsp]
	e.MovEaxImm32(linuxSysClockGettime)
	e.Syscall()
	e.TestEaxEax()
	failAt := e.JlRel32()

	e.Emit(0x4c, 0x8b, 0x04, 0x24)                   // mov r8, [rsp]
	e.Emit(0x4d, 0x69, 0xc0, 0xe8, 0x03, 0x00, 0x00) // imul r8, r8, 1000
	e.Emit(0x48, 0x8b, 0x44, 0x24, 0x08)             // mov rax, [rsp+8]
	e.Emit(0x31, 0xd2)                               // xor edx, edx
	e.Emit(0xb9, 0x40, 0x42, 0x0f, 0x00)             // mov ecx, 1000000
	e.Emit(0x48, 0xf7, 0xf1)                         // div rcx
	e.Emit(0x4c, 0x01, 0xc0)                         // add rax, r8
	e.CmpRaxImm32(0x7fffffff)
	clampAt := e.JaRel32()
	e.Leave()
	e.Ret()

	clampTo := len(e.Buf)
	e.MovEaxImm32(0x7fffffff)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	if err := x64.PatchRel32(e.Buf, clampAt, clampTo); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, failAt, failTo)
}

func emitSurfacePresentRGBAHostIPC(e *x64.Emitter) error {
	const (
		headerOff    = 0
		responseOff  = 40
		fdOff        = 80
		pixelsPtrOff = 88
		pixelsLenOff = 96
		stackLen     = 128
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitMovMem64RspDispRsi(e, pixelsPtrOff)
	emitMovMem64RspDispRdx(e, pixelsLenOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpPresentRGBA)
	emitMovMem32RspDispEdi(e, headerOff+12)
	emitMovMem32RspDispEcx(e, headerOff+16)
	emitMovMem32RspDispR8d(e, headerOff+20)
	emitMovMem32RspDispR9d(e, headerOff+24)
	emitMovMem32RspDispEdx(e, headerOff+28)
	emitSurfaceHostCheckPayloadSize(e, &failJumps)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitMovRsiFromRspDisp(e, pixelsPtrOff)
	e.MovRdxFromRspDisp(pixelsLenOff)
	if err := emitSurfaceHostIOFull(e, linuxSysSendto, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxImm32(1)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfacePollEventSlotHostIPC(e *x64.Emitter, slot int32) error {
	if slot < 0 || slot >= surfaceHostEventSlots {
		return fmt.Errorf("surface host event slot out of range: %d", slot)
	}
	const (
		headerOff   = 0
		responseOff = 40
		eventOff    = 80
		fdOff       = 120
		stackLen    = 136
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpPollEventInto)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 32)
	e.CmpEaxImm32(surfaceHostEventPayloadSize)
	payloadSizeOK := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	payloadSizeOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, payloadSizeOK, payloadSizeOKTo); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitLeaRsiRspDisp(e, eventOff)
	e.MovEdxImm32(surfaceHostEventPayloadSize)
	if err := emitSurfaceHostIOFull(e, linuxSysRecvfrom, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(eventOff + slot*4)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfacePollEventIntoHostIPC(e *x64.Emitter) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		outPtrOff   = 88
		stackLen    = 112
	)
	var failJumps []int

	e.CmpEdxImm32(surfaceHostEventSlots)
	copyAt := e.JgeRel32()
	e.XorEaxEax()
	e.Ret()
	copyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
		return err
	}

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitMovMem64RspDispRsi(e, outPtrOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpPollEventInto)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 32)
	e.CmpEaxImm32(surfaceHostEventPayloadSize)
	payloadSizeOK := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	payloadSizeOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, payloadSizeOK, payloadSizeOKTo); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitMovRsiFromRspDisp(e, outPtrOff)
	e.MovEdxImm32(surfaceHostEventPayloadSize)
	if err := emitSurfaceHostIOFull(e, linuxSysRecvfrom, &failJumps); err != nil {
		return err
	}
	e.MovEaxImm32(surfaceHostEventSlots)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfacePollEventTextLenHostIPC(e *x64.Emitter) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		stackLen    = 96
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpPollEventTextInto)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 16)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfacePayloadIntoHostIPC(e *x64.Emitter, op uint32, minSlots int32) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		outPtrOff   = 88
		outLenOff   = 96
		stackLen    = 112
	)
	var failJumps []int

	if minSlots > 0 {
		e.CmpEdxImm32(minSlots)
		copyAt := e.JgeRel32()
		e.XorEaxEax()
		e.Ret()
		copyTo := len(e.Buf)
		if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
			return err
		}
	}

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitMovMem64RspDispRsi(e, outPtrOff)
	emitMovMem32RspDispEdx(e, outLenOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, op)
	emitMovMem32RspDispEdi(e, headerOff+12)
	emitMovMem32RspDispEdx(e, headerOff+16)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 32)
	e.MovEdxFromRspDisp(outLenOff)
	e.CmpEaxEdx()
	payloadFitsAt := e.JlRel32()
	payloadEqualAt := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	payloadFitsTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, payloadFitsAt, payloadFitsTo); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, payloadEqualAt, payloadFitsTo); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitMovRsiFromRspDisp(e, outPtrOff)
	e.MovEdxFromRspDisp(responseOff + 32)
	if err := emitSurfaceHostIOFull(e, linuxSysRecvfrom, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 32)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfaceClipboardWriteTextHostIPC(e *x64.Emitter) error {
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		textPtrOff  = 88
		textLenOff  = 96
		stackLen    = 112
	)
	var failJumps []int

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitMovMem64RspDispRsi(e, textPtrOff)
	emitMovMem64RspDispRdx(e, textLenOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpClipboardWriteText)
	emitMovMem32RspDispEdi(e, headerOff+12)
	emitMovMem32RspDispEdx(e, headerOff+28)
	emitSurfaceHostCheckPayloadSize(e, &failJumps)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}

	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitMovRsiFromRspDisp(e, textPtrOff)
	e.MovRdxFromRspDisp(textLenOff)
	if err := emitSurfaceHostIOFull(e, linuxSysSendto, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 16)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfacePollCompositionIntoHostIPC(e *x64.Emitter) error {
	const surfaceHostCompositionPayloadSize = 16
	const (
		headerOff   = 0
		responseOff = 40
		fdOff       = 80
		outPtrOff   = 88
		stackLen    = 104
	)
	var failJumps []int

	e.CmpEdxImm32(4)
	copyAt := e.JgeRel32()
	e.XorEaxEax()
	e.Ret()
	copyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
		return err
	}

	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(stackLen)
	emitMovMem32RspDispEdi(e, fdOff)
	emitMovMem64RspDispRsi(e, outPtrOff)
	emitSurfaceHostInitRequestHeader(e, headerOff, surfaceHostOpPollCompositionInto)
	emitMovMem32RspDispEdi(e, headerOff+12)
	if err := emitSurfaceHostWriteStack(
		e,
		fdOff,
		headerOff,
		surfaceHostRequestHeaderSize,
		&failJumps,
	); err != nil {
		return err
	}
	if err := emitSurfaceHostReadResponse(e, fdOff, responseOff, &failJumps); err != nil {
		return err
	}
	if err := emitSurfaceHostRequireResponseOK(e, responseOff, &failJumps); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 32)
	e.CmpEaxImm32(surfaceHostCompositionPayloadSize)
	payloadSizeOK := e.JzRel32()
	failJumps = append(failJumps, e.JmpRel32())
	payloadSizeOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, payloadSizeOK, payloadSizeOKTo); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitMovRsiFromRspDisp(e, outPtrOff)
	e.MovEdxImm32(surfaceHostCompositionPayloadSize)
	if err := emitSurfaceHostIOFull(e, linuxSysRecvfrom, &failJumps); err != nil {
		return err
	}
	e.MovEaxImm32(4)
	e.Leave()
	e.Ret()

	failTo := len(e.Buf)
	for _, at := range failJumps {
		if err := x64.PatchRel32(e.Buf, at, failTo); err != nil {
			return err
		}
	}
	e.XorEaxEax()
	e.Leave()
	e.Ret()
	return nil
}

func emitSurfaceHostAuthenticatePeer(e *x64.Emitter, fdOff, credOff int32, failJumps *[]int) {
	const solSocket, soPeercred, ucredBytes = 1, 17, 12
	sizeOff, uidOff := credOff+ucredBytes, credOff+ucredBytes+4
	e.MovEaxImm32(linuxSysGeteuid)
	e.Syscall()
	e.MovMem32RspDispEax(uidOff)
	emitMovMem32RspDispImm32(e, byte(sizeOff), ucredBytes)
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	e.MovEsiImm32(solSocket)
	e.MovEdxImm32(soPeercred)
	e.Emit(0x4C, 0x8D, 0x54, 0x24, byte(credOff)) // lea r10, [rsp + credOff]
	e.LeaR8RspDisp(sizeOff)
	e.MovEaxImm32(linuxSysGetSockOpt)
	e.Syscall()
	e.TestEaxEax()
	*failJumps = append(*failJumps, e.JnzRel32())
	e.MovEaxFromRspDisp(sizeOff)
	e.CmpEaxImm32(ucredBytes)
	*failJumps = append(*failJumps, e.JnzRel32())
	e.MovEaxFromRspDisp(credOff)
	e.TestEaxEax()
	*failJumps = append(*failJumps, e.JleRel32())
	e.MovEaxFromRspDisp(credOff + 4)
	e.MovEdxFromRspDisp(uidOff)
	e.CmpEaxEdx()
	*failJumps = append(*failJumps, e.JnzRel32())
}

func emitSurfaceHostCheckPayloadSize(e *x64.Emitter, failJumps *[]int) {
	e.CmpRdxImm32(surfaceipc.MaxFrameBytes)
	*failJumps = append(*failJumps, e.JaRel32())
}

func emitSurfaceHostInitRequestHeader(e *x64.Emitter, headerOff int32, op uint32) {
	emitMovMem32RspDispImm32(e, byte(headerOff+0), surfaceHostMagic)
	emitMovMem32RspDispImm32(e, byte(headerOff+4), op)
	emitMovMem32RspDispImm32(e, byte(headerOff+8), 0)
	emitMovMem32RspDispImm32(e, byte(headerOff+12), 0)
	emitMovMem32RspDispImm32(e, byte(headerOff+16), 0)
	emitMovMem32RspDispImm32(e, byte(headerOff+20), 0)
	emitMovMem32RspDispImm32(e, byte(headerOff+24), 0)
	emitMovMem32RspDispImm32(e, byte(headerOff+28), 0)
}

func emitSurfaceHostWriteStack(
	e *x64.Emitter,
	fdOff int32,
	bufOff int32,
	size uint32,
	failJumps *[]int,
) error {
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitLeaRsiRspDisp(e, byte(bufOff))
	e.MovEdxImm32(size)
	return emitSurfaceHostIOFull(e, linuxSysSendto, failJumps)
}

func emitSurfaceHostReadResponse(
	e *x64.Emitter,
	fdOff int32,
	responseOff int32,
	failJumps *[]int,
) error {
	e.MovEaxFromRspDisp(fdOff)
	e.MovRdiRax()
	emitLeaRsiRspDisp(e, byte(responseOff))
	e.MovEdxImm32(surfaceHostResponseSize)
	if err := emitSurfaceHostIOFull(e, linuxSysRecvfrom, failJumps); err != nil {
		return err
	}
	e.MovEdxFromRspDisp(responseOff + 32)
	emitSurfaceHostCheckPayloadSize(e, failJumps)
	return nil
}

func emitSurfaceHostIOFull(e *x64.Emitter, syscall uint32, failJumps *[]int) error {
	const msgTrunc, msgNoSignal = 0x20, 0x4000
	flags := uint32(msgNoSignal)
	if syscall == linuxSysRecvfrom {
		flags = msgTrunc // Return the full record length, even if it exceeds the buffer.
	}
	e.MovR10dImm32(flags)
	e.MovR8dImm32(0) // No address.
	e.MovR9dImm32(0)

	loopAt := len(e.Buf)
	e.MovRaxRdx()
	e.TestRaxRax()
	doneAt := e.JzRel32()
	e.PushRdx()
	e.CmpRdxImm32(surfaceipc.RecordBytes + 1)
	sizeAt := e.JbRel32()
	e.MovEdxImm32(surfaceipc.RecordBytes)
	retryTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, sizeAt, retryTo); err != nil {
		return err
	}
	e.MovEaxImm32(syscall)
	e.Syscall()
	e.CmpEaxImm32(-4)
	retryInterruptedAt := e.JzRel32()
	e.CmpRaxRdx()
	e.PopRdx() // Restore the remaining length without changing the flags.
	*failJumps = append(*failJumps, e.JnzRel32())
	e.Emit(0x48, 0x01, 0xC6) // add rsi, rax
	e.Emit(0x48, 0x29, 0xC2) // sub rdx, rax
	backAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, backAt, loopAt); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, retryInterruptedAt, retryTo); err != nil {
		return err
	}
	doneTo := len(e.Buf)
	return x64.PatchRel32(e.Buf, doneAt, doneTo)
}

func emitSurfaceHostRequireResponseOK(
	e *x64.Emitter,
	responseOff int32,
	failJumps *[]int,
) error {
	e.MovEaxFromRspDisp(responseOff + 0)
	e.CmpEaxImm32(surfaceHostMagic)
	magicOK := e.JzRel32()
	*failJumps = append(*failJumps, e.JmpRel32())
	magicOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, magicOK, magicOKTo); err != nil {
		return err
	}
	e.MovEaxFromRspDisp(responseOff + 12)
	e.TestEaxEax()
	statusOK := e.JzRel32()
	*failJumps = append(*failJumps, e.JmpRel32())
	statusOKTo := len(e.Buf)
	return x64.PatchRel32(e.Buf, statusOK, statusOKTo)
}

func emitSurfaceClose(e *x64.Emitter) error {
	e.MovEaxImm32(linuxSysClose)
	e.Syscall()
	e.Ret()
	return nil
}

func emitSurfacePresentRGBA(e *x64.Emitter) error {
	// ABI slots already match Linux write(fd, buf, count):
	// rdi=surface fd, rsi=pixels ptr, rdx=pixels len.
	e.PushRsi()
	e.PushRdx()
	emitXorEsiEsi(e)
	e.MovEdxImm32(1)
	e.MovEaxImm32(linuxSysLseek)
	e.Syscall()
	e.PushRax()
	emitXorEsiEsi(e)
	e.MovEdxImm32(0)
	e.MovEaxImm32(linuxSysLseek)
	e.Syscall()
	e.PopR8()
	e.PopRdx()
	e.PopRsi()
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.PushRax()
	e.PushR8()
	e.PopRsi()
	e.MovEdxImm32(0)
	e.MovEaxImm32(linuxSysLseek)
	e.Syscall()
	e.PopRax()
	e.TestRaxRax()
	okAt := e.JgeRel32()
	e.MovEaxImm32(1)
	e.Ret()
	okTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, okAt, okTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitSurfacePollEventInto(e *x64.Emitter) error {
	e.CmpEdxImm32(9)
	copyAt := e.JgeRel32()
	e.XorEaxEax()
	e.Ret()
	copyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
		return err
	}

	e.PushRsi()
	emitXorEsiEsi(e)
	e.MovEdxImm32(1)
	e.MovEaxImm32(linuxSysLseek)
	e.Syscall()
	e.PopRsi()
	e.TestRaxRax()
	cursorOKAt := e.JgeRel32()
	e.XorEaxEax()
	cursorOKTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, cursorOKAt, cursorOKTo); err != nil {
		return err
	}

	e.PushRsi()
	e.PushRax()
	e.AddRaxImm32(1)
	e.MovRsiRax()
	e.MovEdxImm32(0)
	e.MovEaxImm32(linuxSysLseek)
	e.Syscall()
	e.PopRax()
	e.PopRsi()

	e.CmpRaxImm32(0)
	pointerAt := e.JzRel32()
	e.CmpRaxImm32(1)
	keyAt := e.JzRel32()
	e.CmpRaxImm32(2)
	resizeAt := e.JzRel32()
	e.CmpRaxImm32(3)
	textAt := e.JzRel32()
	e.CmpRaxImm32(4)
	closeAt := e.JzRel32()
	emitSurfaceEventRecord(e, 0, 0, 0, 0, 0, 400, 240, 5, 0)
	e.MovEaxImm32(9)
	e.Ret()

	pointerTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, pointerAt, pointerTo); err != nil {
		return err
	}
	emitSurfaceEventRecord(e, 5, 48, 96, 1, 0, 320, 200, 0, 0)
	e.MovEaxImm32(9)
	e.Ret()

	keyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, keyAt, keyTo); err != nil {
		return err
	}
	emitSurfaceEventRecord(e, 6, 0, 0, 0, 32, 320, 200, 1, 0)
	e.MovEaxImm32(9)
	e.Ret()

	resizeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, resizeAt, resizeTo); err != nil {
		return err
	}
	emitSurfaceEventRecord(e, 2, 0, 0, 0, 0, 400, 240, 2, 0)
	e.MovEaxImm32(9)
	e.Ret()

	textTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, textAt, textTo); err != nil {
		return err
	}
	emitSurfaceEventRecord(e, 8, 0, 0, 0, 0, 400, 240, 3, 2)
	e.MovEaxImm32(9)
	e.Ret()

	closeTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, closeAt, closeTo); err != nil {
		return err
	}
	emitSurfaceEventRecord(e, 1, 0, 0, 0, 0, 400, 240, 4, 0)
	e.MovEaxImm32(9)
	e.Ret()
	return nil
}

func emitSurfacePollEventTextInto(e *x64.Emitter) error {
	e.CmpEdxImm32(2)
	copyAt := e.JgeRel32()
	e.XorEaxEax()
	e.Ret()
	copyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
		return err
	}
	e.Emit(0xC6, 0x06, 'O')       // mov byte ptr [rsi], 'O'
	e.Emit(0xC6, 0x46, 0x01, 'K') // mov byte ptr [rsi+1], 'K'
	e.MovEaxImm32(2)
	e.Ret()
	return nil
}

func emitSurfaceClipboardWriteText(e *x64.Emitter) error {
	e.MovEaxEdx()
	e.Ret()
	return nil
}

func emitSurfaceClipboardReadTextInto(e *x64.Emitter) error {
	e.CmpEdxImm32(3)
	copyAt := e.JgeRel32()
	e.XorEaxEax()
	e.Ret()
	copyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
		return err
	}
	e.Emit(0xC6, 0x06, 'T')       // mov byte ptr [rsi], 'T'
	e.Emit(0xC6, 0x46, 0x01, 'e') // mov byte ptr [rsi+1], 'e'
	e.Emit(0xC6, 0x46, 0x02, 't') // mov byte ptr [rsi+2], 't'
	e.MovEaxImm32(3)
	e.Ret()
	return nil
}

func emitSurfacePollCompositionInto(e *x64.Emitter) error {
	e.CmpEdxImm32(4)
	copyAt := e.JgeRel32()
	e.XorEaxEax()
	e.Ret()
	copyTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, copyAt, copyTo); err != nil {
		return err
	}
	emitMovMem32RsiDispImm(e, 0, 1)
	emitMovMem32RsiDispImm(e, 4, 1)
	emitMovMem32RsiDispImm(e, 8, 1)
	emitMovMem32RsiDispImm(e, 12, 1)
	e.MovEaxImm32(4)
	e.Ret()
	return nil
}

func emitMovMem32RsiDispImm(e *x64.Emitter, disp byte, imm uint32) {
	if disp == 0 {
		e.Emit(0xC7, 0x06)
	} else {
		e.Emit(0xC7, 0x46, disp)
	}
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], imm)
	e.Emit(buf[:]...)
}

func emitSurfaceEventRecord(
	e *x64.Emitter,
	kind, x, y, button, key, width, height, timestamp, textLen uint32,
) {
	emitMovMem32RsiDispImm(e, 0, kind)
	emitMovMem32RsiDispImm(e, 4, x)
	emitMovMem32RsiDispImm(e, 8, y)
	emitMovMem32RsiDispImm(e, 12, button)
	emitMovMem32RsiDispImm(e, 16, key)
	emitMovMem32RsiDispImm(e, 20, width)
	emitMovMem32RsiDispImm(e, 24, height)
	emitMovMem32RsiDispImm(e, 28, timestamp)
	emitMovMem32RsiDispImm(e, 32, textLen)
}

func emitSurfaceOK(e *x64.Emitter) error {
	e.XorEaxEax()
	e.Ret()
	return nil
}

func emitSurfaceConst(e *x64.Emitter, value uint32) error {
	e.MovEaxImm32(value)
	e.Ret()
	return nil
}

func emitMovRdiRsp(e *x64.Emitter) {
	e.Emit(0x48, 0x89, 0xE7)
}

func emitXorEsiEsi(e *x64.Emitter) {
	e.Emit(0x31, 0xF6)
}

func clearCurrentActorWakeAt(e *x64.Emitter) {
	e.PushRdi()
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWakeAtPtrFromEaxToRdi(e)
	e.XorEaxEax()
	e.MovMem32RdiDispEax(0)
	e.PopRdi()
}

func setCurrentActorWakeAtFromR13(e *x64.Emitter) {
	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedCurrentIdxOff)
	actorWakeAtPtrFromEaxToRdi(e)
	e.MovEaxR13d()
	e.MovMem32RdiDispEax(0)
}

func emitRecv(e *x64.Emitter, callPatches *[]callPatch) error {
	loopStart := len(e.Buf)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	actorPtrInRax(e)
	e.MovRdxRax() // actorPtr in rdx

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorMailboxHeadOff) // nodePtr in rax
	e.TestRaxRax()
	haveMsgAt := e.JnzRel32()

	// Empty: block and yield.
	if err := emitFutureReceiveCanceled(e, false); err != nil {
		return err
	}
	clearCurrentActorWakeAt(e)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindUser)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	jmpAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jmpAt, loopStart); err != nil {
		return err
	}

	// haveMsg:
	haveMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveMsgAt, haveMsgTo); err != nil {
		return err
	}

	// Preserve node fields before unlinking the mailbox entry.
	e.PushRax() // nodePtr
	e.MovRdiRax()
	emitRememberMessageSenderHigh(e)
	e.MovEaxFromRdiDisp(msgValueOff)
	e.PushRax()
	e.MovEaxFromRdiDisp(msgSenderOff)
	e.PushRax()

	// next = node.next
	e.MovRaxFromRspDisp(16)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(msgNextOff)
	e.MovRcxRax() // next in rcx

	// actor.mailboxHead = next
	e.MovRdiRdx()
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.TestRaxRax()
	skipClearAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	skipClearTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipClearAt, skipClearTo); err != nil {
		return err
	}
	emitDecrementMailboxCount(e)
	emitAccountMailboxDequeueInRdi(e)
	emitRecycleMessageNodeFromRspDisp(e, 16)

	e.PopRax()
	e.MovRdiRdx()
	e.MovMem32RdiDispEax(actorLastSenderOff)

	e.PopRax()
	e.AddRspImm32(8)
	e.Ret()
	return nil
}

func emitRecvMsg(e *x64.Emitter, callPatches *[]callPatch) error {
	loopStart := len(e.Buf)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	actorPtrInRax(e)
	e.MovRdxRax() // actorPtr in rdx

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorMailboxHeadOff) // nodePtr in rax
	e.TestRaxRax()
	haveMsgAt := e.JnzRel32()

	// Empty: block and yield.
	if err := emitFutureReceiveCanceled(e, true); err != nil {
		return err
	}
	clearCurrentActorWakeAt(e)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindUser)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	jmpAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jmpAt, loopStart); err != nil {
		return err
	}

	// haveMsg:
	haveMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveMsgAt, haveMsgTo); err != nil {
		return err
	}

	// Preserve node fields before unlinking the mailbox entry.
	e.PushRax() // nodePtr
	e.MovRdiRax()
	emitRememberMessageSenderHigh(e)
	e.MovEaxFromRdiDisp(msgTagOff)
	e.PushRax()
	e.MovEaxFromRdiDisp(msgValueOff)
	e.PushRax()
	e.MovEaxFromRdiDisp(msgSenderOff)
	e.PushRax()

	// next = node.next
	e.MovRaxFromRspDisp(24)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(msgNextOff)
	e.MovRcxRax() // next in rcx

	// actor.mailboxHead = next
	e.MovRdiRdx()
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.TestRaxRax()
	skipClearAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	skipClearTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipClearAt, skipClearTo); err != nil {
		return err
	}
	emitDecrementMailboxCount(e)
	emitAccountMailboxDequeueInRdi(e)
	emitRecycleMessageNodeFromRspDisp(e, 24)

	e.PopRax()
	e.MovRdiRdx()
	e.MovMem32RdiDispEax(actorLastSenderOff)

	// value/tag
	e.PopRax()
	e.PopRdx()
	e.AddRspImm32(8)
	e.Ret()
	return nil
}

func emitFutureReceiveCanceled(e *x64.Emitter, message bool) error {
	e.MovEaxFromRdiDisp(actorFutureCanceledOff)
	e.TestEaxEax()
	pending := e.JzRel32()
	e.XorEaxEax()
	if message {
		e.XorEdxEdx()
	}
	e.Ret()
	return x64.PatchRel32(e.Buf, pending, len(e.Buf))
}

func emitRecvPoll(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)

	actorPtrInRax(e)
	e.MovRdxRax()

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorMailboxHeadOff)
	e.TestRaxRax()
	haveMsgAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovEdxImm32(2)
	e.Ret()

	haveMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveMsgAt, haveMsgTo); err != nil {
		return err
	}
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_recv"})
	e.MovEdxImm32(0)
	e.Ret()
	return nil
}

func emitRecvUntil(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	if err := clampEdiNonNegativeIntoEcx(e); err != nil {
		return err
	}
	e.MovR13Rcx()

	loopStart := len(e.Buf)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	actorPtrInRax(e)
	e.MovRdxRax()

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorMailboxHeadOff)
	e.TestRaxRax()
	haveMsgAt := e.JnzRel32()

	if err := emitCurrentTaskGroupCanceledCheck(e, func() {
		e.XorEaxEax()
		e.MovEdxImm32(1)
		e.Ret()
	}); err != nil {
		return err
	}

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.MovEcxR13d()
	e.CmpEaxEcx()
	timeoutAt := e.JaeRel32()

	setCurrentActorWakeAtFromR13(e)
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindUser)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	jmpAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jmpAt, loopStart); err != nil {
		return err
	}

	haveMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveMsgAt, haveMsgTo); err != nil {
		return err
	}
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_recv"})
	e.MovEdxImm32(0)
	e.Ret()

	timeoutTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, timeoutAt, timeoutTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.MovEdxImm32(2)
	e.Ret()
	return nil
}

func emitRecvMsgUntil(e *x64.Emitter, callPatches *[]callPatch) error {
	if callPatches == nil {
		return fmt.Errorf("missing callPatches")
	}
	if err := clampEdiNonNegativeIntoEcx(e); err != nil {
		return err
	}
	e.MovR13Rcx()

	loopStart := len(e.Buf)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	actorPtrInRax(e)
	e.MovRdxRax()

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorMailboxHeadOff)
	e.TestRaxRax()
	haveMsgAt := e.JnzRel32()

	if err := emitCurrentTaskGroupCanceledCheck(e, func() {
		e.XorEaxEax()
		e.MovEdxImm32(0)
		e.MovR8dImm32(1)
		e.Ret()
	}); err != nil {
		return err
	}

	e.MovRdiR15()
	e.MovEaxFromRdiDisp(schedTimeMsOff)
	e.MovEcxR13d()
	e.CmpEaxEcx()
	timeoutAt := e.JaeRel32()

	setCurrentActorWakeAtFromR13(e)
	actorPtrInRax(e)
	e.MovRdiRax()
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindUser)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	jmpAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jmpAt, loopStart); err != nil {
		return err
	}

	haveMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveMsgAt, haveMsgTo); err != nil {
		return err
	}
	at = e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_recv_msg"},
	)
	e.MovR8dImm32(0)
	e.Ret()

	timeoutTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, timeoutAt, timeoutTo); err != nil {
		return err
	}
	e.XorEaxEax()
	e.MovEdxImm32(0)
	e.MovR8dImm32(2)
	e.Ret()
	return nil
}

func emitRecvBegin(e *x64.Emitter, callPatches *[]callPatch) error {
	loopStart := len(e.Buf)
	at := e.CallRel32()
	*callPatches = append(
		*callPatches,
		callPatch{at: at, name: "__tetra_actor_net_pump"},
	)
	actorPtrInRax(e)
	e.MovRdxRax()

	e.MovRdiRdx()
	e.MovRaxFromRdiDisp(actorMailboxHeadOff)
	e.TestRaxRax()
	haveMsgAt := e.JnzRel32()

	clearCurrentActorWakeAt(e)
	e.MovMem32RdiDispImm32(actorWaitKindOff, actorWaitKindUser)
	e.MovMem32RdiDispImm32(actorStatusOff, statusBlocked)
	at = e.CallRel32()
	*callPatches = append(*callPatches, callPatch{at: at, name: "__tetra_actor_yield"})
	jmpAt := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, jmpAt, loopStart); err != nil {
		return err
	}

	haveMsgTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, haveMsgAt, haveMsgTo); err != nil {
		return err
	}

	emitSendTypedOwnedRecvTransferV2(e) // preserve private owner metadata before typed receive recycle
	e.PushRax()
	e.MovRdiRax()
	emitRememberMessageSenderHigh(e)
	e.MovEaxFromRdiDisp(msgTagOff)
	e.PushRax()
	e.MovEaxFromRdiDisp(msgSenderOff)
	e.PushRax()
	emitCopyMessageNodeToRecvScratchFromRspDisp(e, 16)

	e.MovRaxFromRspDisp(16)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(msgNextOff)
	e.MovRcxRax()

	e.MovRdiRdx()
	e.MovRaxRcx()
	e.MovMem64RdiDispRax(actorMailboxHeadOff)
	e.TestRaxRax()
	skipClearAt := e.JnzRel32()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(actorMailboxTailOff)
	skipClearTo := len(e.Buf)
	if err := x64.PatchRel32(e.Buf, skipClearAt, skipClearTo); err != nil {
		return err
	}
	emitDecrementMailboxCount(e)
	emitAccountMailboxDequeueInRdi(e)
	emitRecycleMessageNodeFromRspDisp(e, 16)

	e.PopRax()
	e.MovRdiRdx()
	e.MovMem32RdiDispEax(actorLastSenderOff)

	e.PopRax()
	e.AddRspImm32(8)
	e.Ret()
	return nil
}

func emitRecvSlot(e *x64.Emitter) error {
	// Args: rdi=index.
	e.MovRaxRdi()
	e.ShlRaxImm8(3)
	e.AddRaxImm32(msgPayload0)
	e.MovRdiR15()
	e.MovRdxRax()
	e.MovRaxFromRdiDisp(schedPendingMsgOff)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.Ret()
	return nil
}

func emitRecvCount(e *x64.Emitter) error {
	e.MovRdiR15()
	e.MovRaxFromRdiDisp(schedPendingMsgOff)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(msgCountOff)
	e.Ret()
	return nil
}

func emitClearActorSystemRecvScratchInRdi(e *x64.Emitter, status int32) {
	e.MovMem32RdiDispImm32(actorSystemRecvScratchStatusOff, status)
	e.MovMem32RdiDispImm32(actorSystemRecvScratchCountOff, 0)
	e.XorEaxEax()
	for slot := 0; slot < 7; slot++ {
		e.MovMem64RdiDispRax(actorSystemRecvScratch0Off + int32(slot*8))
	}
}

func emitStoreSystemEventU64FieldToScratch(
	e *x64.Emitter,
	eventStackDisp int32,
	eventOff int32,
	scratchSlot int,
) {
	e.MovRaxFromRspDisp(eventStackDisp)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(eventOff)
	e.MovRdiRdx()
	e.MovMem64RdiDispRax(actorSystemRecvScratch0Off + int32(scratchSlot*8))
}

func emitStoreSystemEventU32FieldToScratch(
	e *x64.Emitter,
	eventStackDisp int32,
	eventOff int32,
	scratchSlot int,
) {
	e.MovRaxFromRspDisp(eventStackDisp)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(eventOff)
	e.MovRdiRdx()
	e.MovMem64RdiDispRax(actorSystemRecvScratch0Off + int32(scratchSlot*8))
}
