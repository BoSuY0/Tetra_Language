package linker

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/callabi"
)

func emitEntryStubSysVUnixX64(sysExit uint32) ([]byte, int) {
	return emitEntryStubSysVUnixX64WithMemoryBinding(sysExit, nil)
}

func emitEntryStubSysVUnixX64WithMemoryBinding(
	sysExit uint32,
	binding *callabi.MemoryDomainBindingV1,
) ([]byte, int) {
	e := &x64.Emitter{}
	if binding != nil {
		e.Emit(0x48, 0xbf) // movabs rdi, domain_handle
		var raw [8]byte
		binary.LittleEndian.PutUint64(raw[:], binding.DomainHandle)
		e.Emit(raw[:]...)
		e.Emit(0x48, 0xbe) // movabs rsi, allocator_authority
		binary.LittleEndian.PutUint64(raw[:], binding.AllocatorAuthority)
		e.Emit(raw[:]...)
	}
	callAt := e.CallRel32()
	e.MovRdiRax()
	e.MovEaxImm32(sysExit)
	e.Syscall()
	return e.Buf, callAt
}

func emitEntryStubWin64X64() ([]byte, int, int) {
	e := &x64.Emitter{}
	e.SubRspImm32(32)
	callMainAt := e.CallRel32()
	e.MovEcxEax()
	callExitAt := e.CallRipDisp32()
	return e.Buf, callMainAt, callExitAt
}
