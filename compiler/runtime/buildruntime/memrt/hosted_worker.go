package memrt

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
)

// Hosted Memory uses the lifecycle owner's Linux thread ID to identify its
// one managed worker. The loader and libraries keep ownership of FS and GS.
// A pthread can run alongside this worker, but it never inherits its authority.
type memoryProviderBuilder struct {
	hosted       bool
	hostedIsland bool
}

var buildHostedMemory = tobj.CacheObject(
	(memoryProviderBuilder{hosted: true}).buildDomainMoveCandidateObject,
)

// BuildLinuxX64HostedObject builds the standalone provider for dynamic Linux
// executables. Its code differs from the exact static runtime-trust provider.
func BuildLinuxX64HostedObject() (*tobj.Object, error) {
	return buildHostedMemory()
}

// emitHostedMainMatch sets ZF when the caller is the lifecycle's main thread.
// The authority record is initialized before any worker can be attached.
func emitHostedMainMatch(e *x64.Emitter, rootLocal int32) {
	emitWorkerLoadRootToRdi(e, rootLocal)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	e.TestRaxRax()
	missing := e.JzRel32()
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.Emit(0x3b, 0x86) // cmp eax, [rsi+main_tid]
	emitWorkerUint32(e, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	compared := e.JmpRel32()
	patchMemoryRuntimeJump(e, missing, len(e.Buf))
	e.CmpEaxImm32(1) // The null authority cannot match.
	patchMemoryRuntimeJump(e, compared, len(e.Buf))
}

// emitWorkerReadBinding has the register and status convention of ARCH_GET_FS.
// Hosted mode reports an unattached worker as a null binding, without reading
// a foreign thread's TLS or dereferencing anything in the worker arena.
func emitWorkerReadBinding(e *x64.Emitter, rootLocal, outputLocal int32, hosted bool) {
	if !hosted {
		emitWorkerArchGetFS(e, outputLocal)
		return
	}
	emitHostedMainMatch(e, rootLocal)
	foreign := e.JnzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerCountOffset)
	e.TestRaxRax()
	detached := e.JzRel32()
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	store := e.JmpRel32()
	patchMemoryRuntimeJump(e, foreign, len(e.Buf))
	patchMemoryRuntimeJump(e, detached, len(e.Buf))
	e.XorEaxEax()
	patchMemoryRuntimeJump(e, store, len(e.Buf))
	e.MovMem64RbpDispRax(outputLocal)
	e.XorEaxEax()
}
