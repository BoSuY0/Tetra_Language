package linker

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

type runtimeTrustEntryStubV1 struct {
	code                   []byte
	mainCallAt             int
	coordinatorEnterAt     int
	coordinatorShutdownAt  int
	kernelInitAt           int
	kernelShutdownAt       int
	workerAttachAt         int
	workerDetachAt         int
	profileAddressAt       int
	configurationAddressAt int
	runtimeGlobalAt        int
	typedOwnerBindAt       [3]int
	typedOwnerDigestAt     [5]int
	shutdownOwnerBaseAt    [3]int
	domainOpenAt           int
	domainCloseAt          int
	privacyContextAt       int
	standaloneIsland       bool
}

func emitEntryStubSysVUnixX64(sysExit uint32) ([]byte, int) {
	emitter, callAt := buildEntryStubSysVUnixX64(sysExit)
	return emitter.Buf, callAt
}

func emitEntryStubSysVUnixX64WithMemoryBinding(
	sysExit uint32,
	binding *callabi.MemoryDomainBindingV1,
) ([]byte, int) {
	emitter, callAt := buildEntryStubSysVUnixX64WithMemoryBinding(
		sysExit,
		binding,
	)
	return emitter.Buf, callAt
}

func buildEntryStubSysVUnixX64(sysExit uint32) (*x64.Emitter, int) {
	return buildEntryStubSysVUnixX64WithMemoryBinding(sysExit, nil)
}

func buildEntryStubSysVUnixX64WithMemoryBinding(
	sysExit uint32,
	binding *callabi.MemoryDomainBindingV1,
) (*x64.Emitter, int) {
	e := &x64.Emitter{}
	return e, emitSysVExitAfterMain(e, sysExit, binding)
}

func emitSysVExitAfterMain(
	e *x64.Emitter, sysExit uint32, binding *callabi.MemoryDomainBindingV1,
) int {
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
	return callAt
}

func emitRuntimeTrustEntryStubSysVUnixX64(
	sysExit uint32,
	mainParamSlots int,
	profile runtimeobjecttrust.ProfileV1,
) (runtimeTrustEntryStubV1, error) {
	return emitRuntimeTrustEntryStubSysVUnixX64WithKernelConfig(
		sysExit,
		mainParamSlots,
		profile,
		defaultKernelMemrtEntryConfigV1(),
	)
}

func emitRuntimeTrustEntryStubSysVUnixX64WithKernelConfig(
	sysExit uint32,
	mainParamSlots int,
	profile runtimeobjecttrust.ProfileV1,
	kernelConfig kernelMemrtEntryConfigV1,
) (runtimeTrustEntryStubV1, error) {
	if profile == runtimeobjecttrust.ProfileKernelCombined {
		return emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
			sysExit,
			mainParamSlots,
			kernelConfig,
		)
	}
	if profile != runtimeobjecttrust.ProfileStandalone {
		return runtimeTrustEntryStubV1{}, fmt.Errorf(
			"runtime trust entry profile is %d, want standalone or kernel-combined",
			profile,
		)
	}
	if mainParamSlots != 0 && mainParamSlots != 2 {
		return runtimeTrustEntryStubV1{}, fmt.Errorf(
			"runtime trust standalone main ABI arity is %d, want 0 or 2",
			mainParamSlots,
		)
	}
	e := &x64.Emitter{}
	e.SubRspImm32(32)              // out binding16, saved result, alignment
	e.MovEdiImm32(1)               // coordinator enter
	e.Emit(0x48, 0x8d, 0x34, 0x24) // lea rsi,[rsp]
	coordinatorEnterAt := e.CallRel32()
	e.Emit(0x85, 0xc0) // test eax,eax
	enterFailedAt := e.JnzRel32()
	if mainParamSlots == 2 {
		e.Emit(0x48, 0x8b, 0x3c, 0x24)       // mov rdi,[rsp]
		e.Emit(0x48, 0x8b, 0x74, 0x24, 0x08) // mov rsi,[rsp+8]
	}
	mainCallAt := e.CallRel32()
	e.Emit(0x48, 0x89, 0x44, 0x24, 0x10) // mov [rsp+16],rax
	e.MovEdiImm32(2)                     // coordinator shutdown
	e.Emit(0x31, 0xf6)                   // xor esi,esi
	coordinatorShutdownAt := e.CallRel32()
	e.Emit(0x85, 0xc0) // test eax,eax
	shutdownFailedAt := e.JnzRel32()
	e.Emit(0x48, 0x8b, 0x7c, 0x24, 0x10) // mov rdi,[rsp+16]
	e.MovEaxImm32(sysExit)
	e.Syscall()
	fatalAt := len(e.Buf)
	e.MovEdiImm32(70)
	e.MovEaxImm32(sysExit)
	e.Syscall()
	for _, at := range []int{enterFailedAt, shutdownFailedAt} {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return runtimeTrustEntryStubV1{}, err
		}
	}
	return runtimeTrustEntryStubV1{
		code:                  e.Buf,
		mainCallAt:            mainCallAt,
		coordinatorEnterAt:    coordinatorEnterAt,
		coordinatorShutdownAt: coordinatorShutdownAt,
	}, nil
}

func emitEntryStubWin64X64() ([]byte, int, int) {
	emitter, callMainAt, callExitAt := buildEntryStubWin64X64()
	return emitter.Buf, callMainAt, callExitAt
}

func buildEntryStubWin64X64() (*x64.Emitter, int, int) {
	e := &x64.Emitter{}
	e.SubRspImm32(40) // home space and call alignment at the PE entry point
	callMainAt := e.CallRel32()
	e.MovEcxEax()
	callExitAt := e.CallRipDisp32()
	e.Emit(0x0f, 0x0b) // ExitProcess must not return
	return e, callMainAt, callExitAt
}
