package linker

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// The standalone entry owns one canonical Island arena. Its private binder has
// no Kernel dependency and can be called only from this generated entry.
func emitStandaloneIslandRuntimeTrustEntrySysVUnixX64(
	sysExit uint32, mainParamSlots int,
) (runtimeTrustEntryStubV1, error) {
	if mainParamSlots != 0 && mainParamSlots != 2 {
		return runtimeTrustEntryStubV1{}, fmt.Errorf("standalone Island main requires 0 or 2 slots")
	}
	owner, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2, 1,
	)
	if !ok {
		return runtimeTrustEntryStubV1{}, fmt.Errorf("standalone Island owner shape is absent")
	}
	const (
		frame      = 352
		binding    = 0
		result     = 16
		priorFS    = 24
		tls        = 32
		scratch    = 40
		mapping    = 48
		descriptor = 64
		handoff    = 160
	)
	e := &x64.Emitter{}
	e.SubRspImm32(frame)
	e.Emit(0x48, 0x83, 0xe4, 0xf0) // align the non-returning process frame
	e.XorEaxEax()
	e.Emit(0x48, 0x89, 0xe7)
	e.MovEcxImm32(frame / 8)
	e.Emit(0xfc, 0xf3, 0x48, 0xab)
	var fatal []int
	requireOK := func() {
		e.TestRaxRax()
		fatal = append(fatal, e.JnzRel32())
	}
	e.MovEdiImm32(1)
	emitKernelMemrtLeaRspV1(e, 6, binding)
	enterAt := e.CallRel32()
	requireOK()
	emitKernelMemrtOwnerMappingV1(e, &fatal, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2, mapping)
	headerDigestAt := emitKernelMemrtDynamicOwnerHeaderV1(e, mapping, owner, 96)
	bindAt, ownerDigestAt := emitKernelMemrtOwnerDescriptorCallV1(e, descriptor, mapping, 4096, owner)
	requireOK()

	// CURRENT_MAIN must receive the captured FS base, even when it is zero.
	e.MovEdiImm32(0x1003)
	emitKernelMemrtLeaRspV1(e, 6, priorFS)
	e.MovEaxImm32(158)
	e.Syscall()
	requireOK()
	e.MovEdiImm32(1)
	e.MovRsiFromRspDisp(binding)
	e.XorEdxEdx() // no Execution scheduler record in standalone
	e.MovRcxFromRspDisp(priorFS)
	e.MovR8dImm32(1)
	attachAt := e.CallRel32()
	requireOK()
	e.TestRdxRdx()
	fatal = append(fatal, e.JzRel32())
	emitKernelMemrtStoreRdxRspV1(e, tls)
	if mainParamSlots == 2 {
		e.MovRaxFromRspDisp(binding)
		e.MovRdiRax()
		e.MovRsiFromRspDisp(binding + 8)
	}
	mainAt := e.CallRel32()
	e.MovMem64RspDispRax(result)
	e.MovRaxFromRspDisp(tls)
	e.MovRdiRax()
	e.MovEsiImm32(1)
	detachAt := e.CallRel32()
	requireOK()
	e.MovEdiImm32(0x1003)
	emitKernelMemrtLeaRspV1(e, 6, scratch)
	e.MovEaxImm32(158)
	e.Syscall()
	requireOK()
	e.MovRaxFromRspDisp(scratch)
	e.MovRcxFromRspDisp(priorFS)
	e.CmpRaxRcx()
	fatal = append(fatal, e.JnzRel32())

	emitKernelMemrtStore32ImmV1(e, handoff, 1)
	emitKernelMemrtStore32ImmV1(e, handoff+4, 192)
	emitKernelMemrtStore64Imm32V1(e, handoff+8, 4)
	emitKernelMemrtStore64Imm32V1(e, handoff+16, 8)
	e.MovRaxFromRspDisp(mapping)
	e.MovMem64RspDispRax(handoff + 48)
	emitKernelMemrtStore64Imm32V1(e, handoff+56, runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	emitKernelMemrtStore64Imm32V1(e, handoff+64, 1)
	for offset := int32(0); offset < 32; offset += 8 {
		e.MovRaxFromRspDisp(descriptor + 64 + offset)
		e.MovMem64RspDispRax(handoff + 128 + offset)
	}
	e.MovEdiImm32(2)
	emitKernelMemrtLeaRspV1(e, 6, handoff)
	shutdownAt := e.CallRel32()
	requireOK()
	e.MovRaxFromRspDisp(result)
	e.MovRdiRax()
	e.MovEaxImm32(sysExit)
	e.Syscall()
	fatalAt := len(e.Buf)
	e.MovEdiImm32(70)
	e.MovEaxImm32(sysExit)
	e.Syscall()
	for _, at := range fatal {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return runtimeTrustEntryStubV1{}, err
		}
	}
	return runtimeTrustEntryStubV1{
		code: e.Buf, mainCallAt: mainAt, coordinatorEnterAt: enterAt,
		coordinatorShutdownAt: shutdownAt, standaloneIsland: true,
		workerAttachAt: attachAt, workerDetachAt: detachAt,
		typedOwnerBindAt:   [3]int{0, bindAt, 0},
		typedOwnerDigestAt: [5]int{0, headerDigestAt, 0, ownerDigestAt, 0},
	}, nil
}
