package memrt

import (
	"fmt"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (c *kernelNormalStackCloneOwnerEmitterV2) emitAbortV2() {
	e := c.e
	c.beginV2()
	c.requireLedgerStateV2(cloneStackLiveV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	c.requireSourceStateV2(1)
	c.requireNoCloneHistoryV2()
	// A source can fail before or after preparing row64, but never after the
	// irreversible arm. Both valid pre-clone row shapes conserve generations.
	e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
	e.MovRaxFromRdiDisp(56)
	e.TestRaxRax()
	virgin := e.JzRel32()
	c.requirePreparedShadowV2()
	ready := e.JmpRel32()
	patchMemoryRuntimeJump(e, virgin, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
	for offset := int32(0); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
	c.preflightDebitV2()
	c.storeLedgerStateV2(cloneStackAbortInflightV2)
	c.unmapOrFatalV2()
	c.debitV2()
	c.retireOutputV2()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) emitReclaimV2() {
	e := c.e
	c.beginV2()
	c.requireLedgerStateV2(cloneStackRunningV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	c.requireVirginReaderV2()
	c.requireStartupJoinedSourceV2()
	c.requireChildSetV2(false, true)
	c.requireJoinedCloneV2()
	c.requireInternalOwnerRetiredV2()
	c.requireOwnedFDDrainV2()
	c.requireImageResourceV2()
	c.requireFinalReclaimV2()
	c.emitMissingClosureFenceV2()
	c.receiverSite.Final.NextMutationOffset = uint32(len(e.Buf))
	c.preflightDebitV2()
	c.recordStartupJoinedV2()
	c.storeLedgerStateV2(cloneStackJoinedUnmapInflightV2)
	c.unmapOrFatalV2()
	c.debitV2()
	c.retireOutputV2()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}

type kernelNormalStackCloneOwnerJoinKindV3 uint8

const (
	cloneStackCompleteJoinV2 kernelNormalStackCloneOwnerJoinKindV3 = iota
	cloneStackPartialJoinV3
)

func kernelNormalStackCloneOwnerJoinSiteV3(kind kernelNormalStackCloneOwnerJoinKindV3) string {
	switch kind {
	case cloneStackCompleteJoinV2:
		return "__tetra_actor_reactor_join_futex_syscall_candidate_v3"
	case cloneStackPartialJoinV3:
		return "__tetra_actor_reactor_partial_join_futex_syscall_candidate_v4"
	default:
		panic("clone stack: unknown compiler-owned join kind")
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireJoinedCloneV2() {
	c.requireJoinedCloneForKindV3(cloneStackCompleteJoinV2)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireJoinedCloneForKindV3(
	kind kernelNormalStackCloneOwnerJoinKindV3,
) {
	joinSite := kernelNormalStackCloneOwnerJoinSiteV3(kind)
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireReadyRaxConstantV2(5)
	c.requireStartAndCloneArgsV2()
	if c.receiverSite.Final.BeginOffset != 0 {
		c.receiverSite.Final.ShadowOffset = uint32(len(e.Buf))
	}
	c.requireClosedShadowV2()
	c.requireSyscallSiteV2("__tetra_actor_reactor_clone_syscall_candidate_v3", 435)
	c.requireSyscallSiteV2(joinSite, 202)
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	e.MovRaxFromRdiDisp(8)
	e.MovRdxFromRbpDisp(cloneStackLedgerLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(cloneStackLedgerRawCloneResultV2))
	e.CmpRaxRdx()
	clone := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, clone, len(e.Buf))
	c.requireRaxNonzeroV2()
	e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
	for _, offset := range []int32{16, 24, 28} {
		e.MovEaxFromRdiDisp(offset)
		c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
	}
	e.MovEaxFromRdiDisp(20)
	c.requireRaxConstantV2(0) // actual CHILD_CLEARTID clear; never sufficient alone
	e.MovRaxFromRdiDisp(48)
	c.requireRaxConstantV2(2)
	e.MovRaxFromRdiDisp(56)
	c.requireRaxConstantV2(2)
	e.MovRaxFromRbpDisp(cloneStackBaseLocalV2)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1 +
		runtimeabi.KernelNormalStackCandidateUsableBytesV1))
	e.MovRdxFromRdiDisp(32)
	e.CmpRaxRdx()
	rsp := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rsp, len(e.Buf))
	e.MovRaxFromRdiDisp(40)
	c.requireRaxNonzeroV2() // actual child SSP, not a source-authentication Boolean
	c.requireRetainedJoinV2()
}

// This admission is separate from six-child exposure. The main may copy the
// exact committed sources into its own private source, but the child cannot
// acquire them until this protected one-way transition succeeds. The replayed
// reactor constructor must prove the complete pre-bind Code/Data dependency
// closure. A zero field or a caller-written pointer is never that proof.
func (c *kernelNormalStackCloneOwnerEmitterV2) emitBindChildrenV2() {
	e := c.e
	c.beginV2()
	c.requireLedgerStateV2(cloneStackRunningV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	c.requireSourceStateV2(3)
	c.requireStartAndCloneArgsV2()
	c.requireSyscallSiteV2("__tetra_actor_reactor_clone_syscall_candidate_v3", 435)
	c.requireLiveCloneV2()
	c.requireActiveShadowV2()
	c.requireChildSetV2(true, false)
	c.requireReaderPreparingV2()
	c.requireChildCopiesV2()
	c.requireFinalBindV2()
	c.emitMissingClosureFenceV2()
	c.receiverSite.Final.NextMutationOffset = uint32(len(e.Buf))
	// No ordinary caller can clear this protected bit. A later cold join
	// without a distinct committed-reader shutdown producer cannot reclaim.
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.AddRdiImm32(cloneStackLedgerReaderBoundV2)
	e.XorEaxEax()
	e.MovR8dImm32(1)
	e.LockCmpxchgMem64RdiPtrR8()
	bound := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bound, len(e.Buf))
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireReaderPreparingV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackReaderSourceLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(1) // own PREPARING1, not reader authority
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {16, cloneStackCaptureLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(24)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	e.MovRaxFromRdiDisp(32)
	e.MovRdxFromRbpDisp(cloneStackFDSourceLocalV2)
	e.AddRdxImm32(1024)
	e.CmpRaxRdx()
	copies := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, copies, len(e.Buf))
	for _, field := range []struct {
		offset int32
		value  uint64
	}{{40, 768}, {48, 0}, {56, 0}} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireChildCopiesV2() {
	e := c.e
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		at := e.LeaRaxRipDisp()
		*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
			Name: fmt.Sprintf("__rtm_actor_child_source_%02d_v3", index+1)})
		e.MovMem64RbpDispRax(cloneStackChildSourceLocalV2)
		e.MovRaxFromRbpDisp(cloneStackFDSourceLocalV2)
		e.AddRaxImm32(1024 + int32(index)*128)
		e.MovMem64RbpDispRax(cloneStackChildCopyLocalV2)
		for offset := int32(0); offset < 128; offset += 8 {
			e.MovRdiFromRbpDisp(cloneStackChildSourceLocalV2)
			e.MovRaxFromRdiDisp(offset)
			e.MovRdiFromRbpDisp(cloneStackChildCopyLocalV2)
			e.MovRdxFromRdiDisp(offset)
			e.CmpRaxRdx()
			matched := e.JzRel32()
			c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
	}
}

// The registry lock and directory operation acquired by beginV2 stay held
// across every scan/getter and this recheck. Only the common epilogue releases
// them. Their scope protects Memory rows and charges; it does not protect
// Kernel-owned child stores or prove an immutable whole-image writer set.
func (c *kernelNormalStackCloneOwnerEmitterV2) requireFinalProtectedSourceV2() {
	e := c.e
	final := &c.receiverSite.Final
	for _, local := range []int32{cloneStackLockedLocalV2, cloneStackDirectoryHeldLocalV2} {
		e.MovRaxFromRbpDisp(local)
		c.requireRaxConstantV2(1)
	}
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootWorkerRegistryLockOffset)
	c.requireRaxConstantV2(1)
	emitDomainDirectoryControlToRdi(e, cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(0)
	e.MovRcxRax()
	e.Emit(0x83, 0xe1, byte(linuxX64MemoryTypedOwnerDirectoryStateMask))
	e.Emit(0x83, 0xf9, byte(linuxX64MemoryTypedOwnerDirectoryStateActive))
	active := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, active, len(e.Buf))
	e.MovRcxRax()
	e.Emit(0x81, 0xe1)
	emitDomainUint32(e, linuxX64MemoryTypedOwnerDirectoryOperationMask)
	e.TestRcxRcx()
	held := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, held, len(e.Buf))
	emitMemoryRuntimeLifecycleGate(
		e,
		c.relocs,
		func(status runtimeabi.MemoryRuntimeV2StatusCode) { c.failV2(status) },
	)
	emitDomainRequireActiveLifecycle(e, cloneStackRootLocalV2, true, c.end, nil)
	// Do not adopt a changed FS or generation as a new snapshot after a scan.
	emitWorkerArchGetFS(e, cloneStackFinalFSLocalV2)
	fsOK := e.JgeRel32()
	e.MovMem64RbpDispRax(cloneStackOSErrorLocalV2)
	c.failOSV2()
	patchMemoryRuntimeJump(e, fsOK, len(e.Buf))
	e.MovRaxFromRbpDisp(cloneStackFinalFSLocalV2)
	c.requireRaxEqualsLocalV2(cloneStackFSLocalV2)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	c.requireRaxEqualsLocalV2(cloneStackMainTIDLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityControlOffset)
	c.requireRaxEqualsLocalV2(cloneStackAuthorityControlLocalV2)
	c.authenticateProcessAndMainV2()
	at := e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerRootSlotSymbolV2,
		},
	)
	e.Emit(0x48, 0x8b, 0x00)
	c.requireRaxEqualsLocalV2(cloneStackRootLocalV2)
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	c.requireObservedReceiverLiteralV2(
		&final.Capture,
		KernelNormalStackCloneOwnerCaptureSymbolV2,
		0,
		0,
		2,
	)
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackCaptureFrameLocalV2}, {16, cloneStackKernelGlobalLocalV2},
		{48, cloneStackAuthorityControlLocalV2}, {72, cloneStackRuntimeGenerationLocalV2},
		{80, cloneStackDomainLocalV2}, {88, cloneStackAuthorityLocalV2}, {120, cloneStackPIDTIDLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(56)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	e.MovRaxFromRdiDisp(96)
	e.AddRaxImm32(runtimeabi.WorkerShadowReactorRowV1 * runtimeabi.WorkerShadowContextBytesV1)
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	c.requireRaxEqualsLocalV2(cloneStackShadowRowLocalV2)
	e.MovRdiFromRbpDisp(cloneStackKernelGlobalLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(0)
	e.MovEaxImm32(39)
	e.Syscall()
	e.MovRdxFromRbpDisp(cloneStackPIDTIDLocalV2)
	e.Emit(0x89, 0xd2) // mov edx,edx: exact captured PID
	e.CmpRaxRdx()
	pid := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, pid, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackIssuerLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(2)
	for _, field := range []struct {
		offset, local int32
		value         uint64
		site          *KernelNormalStackCloneOwnerReceiverCompareV2
	}{
		{8, cloneStackGenerationLocalV2, cloneStackIssuedActivationGenerationV2, &final.Activation},
		{16, cloneStackContextGenerationLocalV2, cloneStackIssuedContextGenerationV2, &final.Context},
	} {
		c.requireObservedReceiverLiteralV2(
			field.site,
			KernelNormalStackCloneOwnerFDSourceSymbolV2,
			128,
			field.offset,
			field.value,
		)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for _, field := range []struct{ offset, local int32 }{
		{24, cloneStackRuntimeGenerationLocalV2}, {32, cloneStackCaptureLocalV2},
		{40, cloneStackShadowRowLocalV2}, {48, cloneStackPIDTIDLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(56)
	c.requireRaxConstantV2(0)
	final.RuntimeOffset = uint32(len(e.Buf))
	// This uses the original complete Runtime generation and current protected
	// directory/row, not a refreshed source generation or an accepted catalog.
	c.authenticateRuntimeV2()
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireFinalBindV2() {
	e := c.e
	final := &c.receiverSite.Final
	final.BeginOffset = uint32(len(e.Buf))
	final.ChildSetOffset = uint32(len(e.Buf))
	c.requireChildSetV2(true, false)
	final.ReaderOffset = uint32(len(e.Buf))
	c.requireReaderPreparingV2()
	c.requireChildCopiesV2()
	c.requireFinalProtectedSourceV2()
	c.requireLedgerStateV2(cloneStackRunningV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	final.DrainOffset = uint32(len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackFDSourceLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(2) // actual sole-child FD publication, before drain
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {16, cloneStackGenerationLocalV2},
		{24, cloneStackContextGenerationLocalV2}, {32, cloneStackShadowRowLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(800)
	c.requireRaxConstantV2(0) // sole-main cold drain command was not issued
	final.CloneOffset = uint32(len(e.Buf))
	c.requireSourceStateV2(3)
	c.requireStartAndCloneArgsV2()
	c.requireSyscallSiteV2("__tetra_actor_reactor_clone_syscall_candidate_v3", 435)
	c.requireLiveCloneV2()
	final.ShadowOffset = uint32(len(e.Buf))
	c.requireActiveShadowV2()
	c.requireReaderPreparingV2()
	c.requireSourceStateV2(3)
	c.requireLiveCloneV2()
	// These final loads are observations. Real writer exclusion needs the
	// replayed single-main command path, child parked phase, masked signal
	// policy and complete immutable Code/Data dependency closure.
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireFinalReclaimV2() {
	e := c.e
	final := &c.receiverSite.Final
	final.BeginOffset = uint32(len(e.Buf))
	final.ChildSetOffset = uint32(len(e.Buf))
	c.requireChildSetV2(false, true)
	final.ReaderOffset = uint32(len(e.Buf))
	c.requireVirginReaderV2()
	c.requireStartupJoinedSourceV2()
	final.OwnerOffset = uint32(len(e.Buf))
	c.requireInternalOwnerSourceV2()
	final.ResourceOffset = uint32(len(e.Buf))
	c.requireImageResourceSourceV2()
	final.DrainOffset = uint32(len(e.Buf))
	c.requireFDDrainSourceV2()
	e.MovRdiFromRbpDisp(cloneStackFDSourceLocalV2)
	e.MovRaxFromRdiDisp(800)
	c.requireRaxConstantV2(1) // actual sole-main startup drain command
	for _, field := range []struct{ offset, local int32 }{
		{96, cloneStackCapTableLocalV2}, {104, cloneStackRegTableLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	c.requireFinalProtectedSourceV2()
	c.requireLedgerStateV2(cloneStackRunningV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	final.CloneOffset = uint32(len(e.Buf))
	c.requireJoinedCloneV2()
	// Genuine acquired join removes the sole child's stores. It does not
	// authenticate ordinary/static writers, callbacks or the process-image
	// resource row. The final refusal preserves every charge and mapping.
}

func (c *kernelNormalStackCloneOwnerEmitterV2) emitMissingClosureFenceV2() {
	e := c.e
	final := &c.receiverSite.Final
	final.FenceOffset = uint32(len(e.Buf))
	final.FenceTarget = uint32(c.end)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	copy(final.FenceTemplate[:], e.Buf[final.FenceOffset:final.FenceOffset+10])
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireUnboundLedgerV2() {
	c.e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	for offset :=
		cloneStackLedgerReaderBoundV2; offset <= cloneStackLedgerStartupChildMaskV2; offset += 8 {
		c.e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireVirginReaderV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackReaderSourceLocalV2)
	for offset := int32(0); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	// The precommit child cannot read these six private copies either. Their
	// virgin state is checked in addition to the constructor's no-borrow proof.
	e.MovRdiFromRbpDisp(cloneStackFDSourceLocalV2)
	e.AddRdiImm32(1024)
	for offset := int32(0); offset < 768; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireStartupJoinedSourceV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackStartupSourceLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireReadyRaxConstantV2(2)
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {24, cloneStackGenerationLocalV2},
		{32, cloneStackContextGenerationLocalV2}, {40, cloneStackSourceLocalV2},
		{48, cloneStackFDDrainLocalV2}, {56, cloneStackReaderSourceLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(16)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireLiveCloneV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	e.MovRaxFromRdiDisp(8)
	e.TestRaxRax()
	positive := e.JgRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, positive, len(e.Buf))
	e.CmpRaxImm32(0x7fffffff)
	bounded := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
	for _, field := range []int32{cloneStackLedgerPositiveTIDV2, cloneStackLedgerRawCloneResultV2} {
		e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
		e.MovRaxFromRdiDisp(field)
		c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
	}
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	for _, offset := range []int32{16, 20, 24, 28} {
		e.MovEaxFromRdiDisp(offset)
		c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
	}
	e.MovRaxFromRdiDisp(48)
	c.requireRaxConstantV2(2)
	e.MovRaxFromRdiDisp(56)
	c.requireRaxConstantV2(0)
	for offset := int32(256); offset < 384; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0) // absence is observed; writer exclusion is a separate proof
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireActiveShadowV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxEqualsLocalV2(cloneStackGenerationLocalV2)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{8, 0}, {24, runtimeabi.KernelAuxStackBytesV1}, {40, 0},
		{56, uint64(runtimeabi.WorkerShadowActiveNoTokenV1)},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	e.MovRaxFromRdiDisp(48)
	c.requireRaxEqualsLocalV2(cloneStackContextGenerationLocalV2)
	e.MovRaxFromRdiDisp(16)
	c.requireRaxNonzeroV2()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackChildCopyLocalV2)
	e.AddRaxImm32(runtimeabi.KernelAuxStackBytesV1)
	noOverflow := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
	e.MovRdxFromRdiDisp(32)
	e.CmpRaxRdx()
	belowEnd := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, belowEnd, len(e.Buf))
	e.MovRaxRdx()
	e.Emit(0x48, 0xa9, 0x07, 0, 0, 0)
	sspAligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, sspAligned, len(e.Buf))
	e.MovRdxFromRbpDisp(cloneStackChildCopyLocalV2)
	e.CmpRaxRdx()
	aboveBase := e.JaRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aboveBase, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	e.MovRdxFromRdiDisp(40)
	e.CmpRaxRdx()
	actualSSP := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, actualSSP, len(e.Buf))
}

// This routine reads only the protected Memory ledger and fixed initializer
// source records on the main thread. No precommit child receives their pointers.
// All generations and mappings remain immutable in this one construction.
func (c *kernelNormalStackCloneOwnerEmitterV2) requireChildSetV2(committed, startup bool) {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackChildLedgerLocalV2)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	state := uint64(runtimeabi.MemoryActorChildLedgerOpenV1)
	if committed {
		state = uint64(runtimeabi.MemoryActorChildLedgerCommittedV1)
	}
	c.requireRaxConstantV2(state)
	for _, field := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildHeaderDomainOffsetV1, domainActorRuntimeDomain},
		{runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1, domainActorRuntimeAuthority},
		{runtimeabi.MemoryActorChildHeaderOwnerGenerationV1, cloneStackRuntimeGenerationLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderRootGenerationV1)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	var chargedBytes uint64
	for _, descriptor := range c.childDescriptors {
		chargedBytes += descriptor.Extent
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{runtimeabi.MemoryActorChildHeaderNextGenerationV1, (1 << 32) + 6},
		{runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1, runtimeabi.MemoryActorChildRequiredMaskV1},
		{runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1, 0},
		{runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, chargedBytes},
		{runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 6},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	e.MovMem64RbpDispRax(cloneStackChildMaskLocalV2)
	if committed {
		c.requireRaxConstantV2(63)
	} else if !startup {
		c.requireRaxConstantV2(31)
	} else {
		e.CmpRaxImm32(31)
		five := e.JzRel32()
		c.requireRaxConstantV2(63)
		patchMemoryRuntimeJump(e, five, len(e.Buf))
	}
	for offset := int32(88); offset < runtimeabi.MemoryActorChildHeaderBytesV1; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	at := e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: ActorChildNativeCoordinatorSymbolV2},
	)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	coordinator := uint64(actorChildCoordinatorInitializingV2)
	if committed {
		coordinator = 4
	} else if startup {
		coordinator = actorChildCoordinatorAbortingV2
	}
	c.requireRaxConstantV2(coordinator)
	for _, field := range []struct{ offset, local int32 }{
		{
			8,
			cloneStackRuntimeGenerationLocalV2,
		}, {16, domainActorRuntimeDomain}, {24, domainActorRuntimeAuthority},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	c.requireDigestAtRdiV2(32, c.runtimeDigest)
	for index, descriptor := range c.childDescriptors {
		e.MovRaxFromRbpDisp(cloneStackChildLedgerLocalV2)
		e.AddRaxImm32(
			runtimeabi.MemoryActorChildHeaderBytesV1 + int32(index)*runtimeabi.MemoryActorChildRowBytesV1,
		)
		e.MovMem64RbpDispRax(cloneStackChildRowLocalV2)
		e.MovRdiRax()
		if index == 5 && !committed {
			e.MovRaxFromRbpDisp(cloneStackChildMaskLocalV2)
			e.CmpRaxImm32(31)
			created := e.JzRel32()
			e.MovRaxFromRdiDisp(0)
			c.requireRaxConstantV2(uint64(runtimeabi.MemoryActorChildRowInitializedV1))
			rowReady := e.JmpRel32()
			patchMemoryRuntimeJump(e, created, len(e.Buf))
			e.MovRaxFromRdiDisp(0)
			c.requireRaxConstantV2(uint64(runtimeabi.MemoryActorChildRowConstructingV1))
			patchMemoryRuntimeJump(e, rowReady, len(e.Buf))
		} else {
			e.MovRaxFromRdiDisp(0)
			c.requireRaxConstantV2(uint64(runtimeabi.MemoryActorChildRowInitializedV1))
		}
		for _, field := range []struct{ offset, local int32 }{
			{8, domainActorRuntimeDomain}, {16, domainActorRuntimeAuthority}, {
				24,
				cloneStackRuntimeGenerationLocalV2,
			},
		} {
			e.MovRaxFromRdiDisp(field.offset)
			c.requireRaxEqualsLocalV2(field.local)
		}
		for _, field := range []struct {
			offset int32
			value  uint64
		}{
			{32, (1 << 32) + uint64(index+1)}, {48, descriptor.Extent},
			{56, (((1 << 32) + uint64(index+1)) << 3) | uint64(index+1)},
		} {
			e.MovRaxFromRdiDisp(field.offset)
			c.requireRaxConstantV2(field.value)
		}
		for _, field := range []struct {
			offset int32
			value  uint64
		}{
			{64, uint64(index + 1)}, {
				68,
				uint64(descriptor.GroupRank),
			}, {72, uint64(descriptor.EntryKind)}, {76, 0},
		} {
			e.MovEaxFromRdiDisp(field.offset)
			c.requireRaxConstantV2(field.value)
		}
		c.requireDigestAtRdiV2(80, descriptor.LayoutDigest)
		for offset := int32(112); offset < 192; offset += 8 {
			e.MovRaxFromRdiDisp(offset)
			c.requireRaxConstantV2(0)
		}
		e.MovRaxFromRdiDisp(40)
		c.requireRaxNonzeroV2()
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		aligned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
		e.AddRaxImm32(int32(descriptor.Extent))
		bounded := e.JaeRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, bounded, len(e.Buf))
		at = e.LeaRaxRipDisp()
		*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
			Name: fmt.Sprintf("__rtm_actor_child_source_%02d_v3", index+1)})
		e.MovMem64RbpDispRax(cloneStackChildSourceLocalV2)
		for _, field := range []struct{ source, row int32 }{
			{0, 40}, {8, 48}, {16, 32}, {24, 56}, {32, 8}, {40, 16}, {48, 64}, {56, 72},
			{72, 24}, {80, 80}, {88, 88}, {96, 96}, {104, 104},
		} {
			e.MovRdiFromRbpDisp(cloneStackChildSourceLocalV2)
			e.MovRaxFromRdiDisp(field.source)
			e.MovRdiFromRbpDisp(cloneStackChildRowLocalV2)
			e.MovRdxFromRdiDisp(field.row)
			e.CmpRaxRdx()
			matched := e.JzRel32()
			c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
		e.MovRdiFromRbpDisp(cloneStackChildSourceLocalV2)
		for _, offset := range []int32{112, 120} {
			e.MovRaxFromRdiDisp(offset)
			c.requireRaxConstantV2(0)
		}
		if index == 5 && !committed {
			e.MovRaxFromRbpDisp(cloneStackChildMaskLocalV2)
			e.CmpRaxImm32(31)
			created := e.JzRel32()
			e.MovRaxFromRdiDisp(64)
			c.requireRaxConstantV2(uint64(runtimeabi.ActorChildSourceInitializedV2))
			sourceReady := e.JmpRel32()
			patchMemoryRuntimeJump(e, created, len(e.Buf))
			e.MovRaxFromRdiDisp(64)
			c.requireRaxConstantV2(uint64(runtimeabi.ActorChildSourceCreatedV2))
			patchMemoryRuntimeJump(e, sourceReady, len(e.Buf))
		} else {
			e.MovRaxFromRdiDisp(64)
			c.requireRaxConstantV2(uint64(runtimeabi.ActorChildSourceInitializedV2))
		}
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireDigestAtRdiV2(offset int32, digest [32]byte) {
	var invalid []int
	emitDomainActorDigestLiteral(c.e, offset, digest, &invalid)
	valid := c.e.JmpRel32()
	for _, branch := range invalid {
		patchMemoryRuntimeJump(c.e, branch, len(c.e.Buf))
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, valid, len(c.e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) recordStartupJoinedV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	for _, field := range []struct{ offset, local int32 }{
		{cloneStackLedgerStartupChildLedgerV2, cloneStackChildLedgerLocalV2},
		{cloneStackLedgerStartupChildDomainV2, domainActorRuntimeDomain},
		{cloneStackLedgerStartupChildAuthorityV2, domainActorRuntimeAuthority},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxImm64(runtimeabi.MemoryActorChildRequiredMaskV1)
	e.MovMem64RdiDispRax(cloneStackLedgerStartupChildMaskV2)
	e.MovRaxImm64(1)
	e.MovMem64RdiDispRax(cloneStackLedgerStartupJoinedV2)
}

// This noarg getter is ordinary read-only evidence. Its zero expected-return
// gate can be bound only after the final sibling replays the genuine reactor
// wire, actual BSS/ELF extent, nonalias range and canonical static report row.
// It creates no dynamic credit, join certificate or release authority.
func (c *kernelNormalStackCloneOwnerEmitterV2) requireImageResourceV2() {
	e := c.e
	at := e.CallRel32()
	getter, returned := kernelNormalStackCloneOwnerResourceGetterForKindV3(c.resourceKind)
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: getter})
	*c.symbols = append(*c.symbols, tobj.Symbol{Name: returned,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf))})
	e.TestRaxRax()
	available := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, available, len(e.Buf))
	alignmentMask := byte(7)
	if c.resourceKind == cloneStackProcessImageResourceV3 {
		alignmentMask = byte(runtimeabi.RuntimeProcessImageResourceRecordAlignmentV2 - 1)
	}
	e.Emit(0x48, 0xa9, alignmentMask, 0, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackImageResourceLocalV2)
	e.AddRaxImm32(192)
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	c.requireImageResourceSourceV2()
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireImageResourceSourceV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackImageResourceLocalV2)
	fields := kernelNormalStackCloneOwnerResourceFieldsV3(c.resourceKind)
	for _, field := range fields {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	e.Emit(0x31, 0xc9)
	for offset := int32(80); offset < 112; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.Emit(0x48, 0x09, 0xc1) // or rcx,rax: an absent producer wire is refused
	}
	e.MovRaxRcx()
	c.requireRaxNonzeroV2()
	c.requireDigestAtRdiV2(112, c.imageOriginDigest)
	c.requireDigestAtRdiV2(144, c.imagePolicyDigest)
	// Nonzero wire bytes alone are not source-SHA/report/BSS equality. That
	// constructor-derived final binding is still independently required.
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireInternalOwnerRetiredV2() {
	e := c.e
	at := e.CallRel32()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerInternalOwnerGetterSymbolV2,
		},
	)
	// This is the actual getter CALL return, not a function or authority list.
	*c.symbols = append(
		*c.symbols,
		tobj.Symbol{Name: KernelNormalStackCloneOwnerInternalOwnerReturnSymbolV2,
			Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf))},
	)
	e.TestRaxRax()
	available := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, available, len(e.Buf))
	at = e.LeaRdxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerInternalOwnerSymbolV2,
		},
	)
	e.CmpRaxRdx()
	owned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, owned, len(e.Buf))
	e.Emit(0x48, 0xa9, 0x3f, 0, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackInternalOwnerLocalV2)
	c.requireInternalOwnerSourceV2()
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireInternalOwnerSourceV2() {
	e := c.e
	e.MovRaxFromRbpDisp(cloneStackInternalOwnerLocalV2)
	at := e.LeaRdxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(at),
			Name: KernelNormalStackCloneOwnerInternalOwnerSymbolV2,
		},
	)
	e.CmpRaxRdx()
	owned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, owned, len(e.Buf))
	e.MovRdiRax()
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 0x100000005}, {8, 0x444c4e3200000000}, {16, 1}, {24, 1}, {120, 2},
		{128, 0}, {136, 0}, {144, 0}, {152, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	for _, field := range []struct{ offset, local int32 }{
		{32, cloneStackCaptureLocalV2}, {72, cloneStackRuntimeGenerationLocalV2},
		{80, cloneStackPIDTIDLocalV2}, {88, cloneStackIssuerLocalV2},
		{96, cloneStackGenerationLocalV2}, {104, cloneStackContextGenerationLocalV2},
		{112, cloneStackShadowRowLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for _, field := range []struct{ owner, capture int32 }{
		{40, 16}, {48, 48}, {56, 56}, {64, 64},
	} {
		e.MovRdiFromRbpDisp(cloneStackInternalOwnerLocalV2)
		e.MovRaxFromRdiDisp(field.owner)
		e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
		e.MovRdxFromRdiDisp(field.capture)
		e.CmpRaxRdx()
		matched := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	// Recheck current protected Memory authority as well as the immutable
	// capture binding. Matching two mutable source words is insufficient.
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityControlOffset)
	e.MovRdiFromRbpDisp(cloneStackInternalOwnerLocalV2)
	e.MovRdxFromRdiDisp(48)
	e.CmpRaxRdx()
	lifecycle := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, lifecycle, len(e.Buf))
	e.MovRaxFromRdiDisp(56)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	c.requireDigestAtRdiV2(160, c.internalOwnerDigest)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireRetainedJoinV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackJoinLocalV2)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 2}, {40, 0}, {48, 2}, {56, 4}, {88, runtimeabi.KernelNormalStackCandidateExtentV1}, {120, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	for _, field := range []struct{ offset, local int32 }{
		{64, cloneStackGenerationLocalV2}, {72, cloneStackContextGenerationLocalV2},
		{80, cloneStackBaseLocalV2}, {96, cloneStackGenerationLocalV2}, {112, cloneStackPIDTIDLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(8)
	e.MovRdxFromRbpDisp(cloneStackSourceLocalV2)
	e.AddRdxImm32(20)
	e.CmpRaxRdx()
	address := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, address, len(e.Buf))
	e.MovEaxFromRdiDisp(16)
	c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
	e.MovEaxFromRdiDisp(20)
	c.requireRaxConstantV2(0) // genuine shared FUTEX_WAIT, matching kernel clear-TID wake
	e.MovRaxFromRdiDisp(104)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	e.MovRaxFromRdiDisp(24)
	e.TestRaxRax()
	zero := e.JzRel32()
	e.MovRdxImm64(^uint64(0) - 10) // -EAGAIN
	e.CmpRaxRdx()
	again := e.JzRel32()
	e.MovRdxImm64(^uint64(0) - 3) // -EINTR
	e.CmpRaxRdx()
	interrupted := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, branch := range []int{zero, again, interrupted} {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
	// A zero-attempt fast join is admitted only with the complete genuine
	// positive clone, child exit/drain and actual zero-word observation above.
	e.MovRaxFromRdiDisp(32)
	e.TestRaxRax()
	waited := e.JnzRel32()
	e.MovRaxFromRdiDisp(24)
	c.requireRaxConstantV2(0)
	patchMemoryRuntimeJump(e, waited, len(e.Buf))
}

// The distinct reactor constructor must supply real drained owned tables. These
// exact native publications and complete physical census are necessary. They
// do not authenticate ordinary/static writers, the raw epoll origin/filter,
// or the actual process-image resource row. A final full-source recheck and
// explicit refusal follow the census before any admission, unmap or debit.
func (c *kernelNormalStackCloneOwnerEmitterV2) requireOwnedFDDrainV2() {
	e := c.e
	c.requireFDDrainSourceV2()
	// Getters are noarg real own-BSS LEAs from the replayed constructor. No
	// table pointer, header, extent or provenance list is supplied by a caller.
	for _, getter := range []struct {
		name  string
		local int32
	}{
		{"__tetra_actor_reactor_fd_capability_table_get_candidate_v3", cloneStackCapTableLocalV2},
		{"__tetra_actor_reactor_fd_registration_table_get_candidate_v3", cloneStackRegTableLocalV2},
	} {
		at := e.CallRel32()
		*c.relocs = append(
			*c.relocs,
			tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: getter.name},
		)
		e.TestRaxRax()
		available := e.JnzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
		patchMemoryRuntimeJump(e, available, len(e.Buf))
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		aligned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
		e.MovMem64RbpDispRax(getter.local)
	}
	e.MovRaxFromRbpDisp(cloneStackCapTableLocalV2)
	e.AddRaxImm32(4194304)
	regRange := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, regRange, len(e.Buf))
	c.requireRaxEqualsLocalV2(cloneStackRegTableLocalV2)
	e.MovRaxFromRbpDisp(cloneStackCapTableLocalV2)
	e.AddRaxImm32(8425472)
	wholeRange := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, wholeRange, len(e.Buf))
	for _, field := range []struct{ offset, local int32 }{
		{96, cloneStackCapTableLocalV2}, {104, cloneStackRegTableLocalV2},
	} {
		e.MovRdiFromRbpDisp(cloneStackFDSourceLocalV2)
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for _, table := range []struct{ local, rawFD int32 }{
		{cloneStackCapTableLocalV2, 8}, {cloneStackRegTableLocalV2, 16},
	} {
		e.MovRdiFromRbpDisp(table.local)
		for index := 0; index < 2; index++ {
			c.requireDrainedTableRowV2(64, table.rawFD, 2)
			e.AddRdiImm32(64)
		}
		e.MovEcxImm32(65534)
		loop := len(e.Buf)
		c.requireDrainedTableRowV2(64, table.rawFD, 1)
		e.AddRdiImm32(64)
		e.Emit(0x48, 0xff, 0xc9) // dec rcx
		patchMemoryRuntimeJump(e, e.JnzRel32(), loop)
	}
	e.MovRdiFromRbpDisp(cloneStackCapTableLocalV2)
	e.AddRdiImm32(8388608)
	for index := 0; index < 2; index++ {
		c.requireDrainedTableRowV2(128, 48, 2)
		e.AddRdiImm32(128)
	}
	e.MovEcxImm32(254)
	admissionLoop := len(e.Buf)
	c.requireDrainedTableRowV2(128, 48, 1)
	e.AddRdiImm32(128)
	e.Emit(0x48, 0xff, 0xc9)
	patchMemoryRuntimeJump(e, e.JnzRel32(), admissionLoop)
	e.MovEcxImm32(16)
	importLoop := len(e.Buf)
	c.requireDrainedTableRowV2(128, -1, 1)
	e.AddRdiImm32(128)
	e.Emit(0x48, 0xff, 0xc9)
	patchMemoryRuntimeJump(e, e.JnzRel32(), importLoop)
	// Physical padding2048 is owned by this exact final placement, never a
	// borrowed neighbor. Its accounting/lifetime proof is still unavailable.
	e.MovEcxImm32(256)
	tailLoop := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(0)
	e.AddRdiImm32(8)
	e.Emit(0x48, 0xff, 0xc9)
	patchMemoryRuntimeJump(e, e.JnzRel32(), tailLoop)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireFDDrainSourceV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackFDSourceLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireReadyRaxConstantV2(6)
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {16, cloneStackGenerationLocalV2},
		{24, cloneStackContextGenerationLocalV2}, {32, cloneStackShadowRowLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for _, offset := range []int32{40, 48, 56, 64, 112, 120} {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{72, 0xffffffff}, {76, 0xffffffff}, {80, 0xffffffff}, {84, 0x80800},
		{88, 0x40000019}, {92, 0},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	e.MovRdiFromRbpDisp(cloneStackFDDrainLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireReadyRaxConstantV2(2)
	for _, field := range []struct{ offset, local int32 }{
		{8, cloneStackRuntimeGenerationLocalV2}, {16, cloneStackGenerationLocalV2},
		{24, cloneStackContextGenerationLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for offset := int32(32); offset <= 72; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0) // each actual close/disarm/DEL return, no retry
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{80, 0x100000001}, {88, 0x100000002}, {96, 0x100000001}, {104, 0x100000002},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{112, 0x40000019}, {116, 1}, {120, 2}, {124, 0},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireDrainedTableRowV2(
	bytes, rawFD int32,
	generation uint64,
) {
	e := c.e
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(generation << 32) // FREE, full generation retained
	for offset := int32(8); offset < bytes; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		value := uint64(0)
		if offset == rawFD {
			value = 0xffffffff
		}
		c.requireRaxConstantV2(value)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) preflightDebitV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	bytes := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bytes, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.TestRaxRax()
	count := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, count, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) retireOutputV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.XorEaxEax()
	e.MovMem64RdiDispRax(cloneStackLedgerChargedBytesV2)
	c.storeLedgerStateV2(cloneStackRetiredV2)
	e.MovRdiFromRbpDisp(cloneStackOutputLocalV2)
	e.XorEaxEax()
	for offset := int32(0); offset < 64; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
}
