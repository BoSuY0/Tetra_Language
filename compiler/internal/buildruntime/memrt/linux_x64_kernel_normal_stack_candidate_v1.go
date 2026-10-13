package memrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The service is an unselected fragment. Its external root-slot edge and
// lifecycle edges need an authenticated trusted-provider successor before any
// production call is permitted. It never creates a child or proves its exit.
const (
	kernelStackDomainLocalV1 int32 = -8 - 8*iota
	kernelStackAuthorityLocalV1
	kernelStackRowLocalV1
	kernelStackGenerationLocalV1
	kernelStackOutputLocalV1
	kernelStackRootLocalV1
	kernelStackLedgerLocalV1
	kernelStackFSLocalV1
	kernelStackBaseLocalV1
	kernelStackStatusLocalV1
	kernelStackLockedLocalV1
	kernelStackTokenLocalV1
	kernelStackMainTIDLocalV1
)

const kernelStackFrameBytesV1 = 128

const (
	kernelStackLedgerStateOffsetV1      int32 = 0
	kernelStackLedgerRootGenerationV1   int32 = 8
	kernelStackLedgerActivationV1       int32 = 16
	kernelStackLedgerTokenV1            int32 = 24
	kernelStackLedgerMappingBaseV1      int32 = 32
	kernelStackLedgerMappingExtentV1    int32 = 40
	kernelStackLedgerProcessDomainV1    int32 = 48
	kernelStackLedgerProcessAuthorityV1 int32 = 56
	kernelStackLedgerMainTIDV1          int32 = 64
	kernelStackLedgerChargedBytesV1     int32 = 72
	kernelStackLedgerGuardBytesV1       int32 = 80
)

type kernelNormalStackEmitterV1 struct {
	e      *x64.Emitter
	relocs *[]tobj.Reloc
	end    int
}

// BuildLinuxX64KernelNormalStackCandidateV1 returns executable candidate bytes
// for private tests and future whole-image provenance review. Current runtime
// provider selection does not include this object. Reclaim always refuses.
func BuildLinuxX64KernelNormalStackCandidateV1() (*tobj.Object, error) {
	if runtimeabi.KernelNormalStackCandidateReactorRowV1 != 64 ||
		runtimeabi.KernelNormalStackCandidateExtentV1 != 270336 ||
		runtimeabi.KernelNormalStackCandidateLedgerBytesV1 != 128 {
		return nil, fmt.Errorf("kernel normal-stack candidate geometry changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	e := &x64.Emitter{}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "__memrt_kernel_normal_stack_candidate_v1",
		CompilerVersion:    "tetra-memrt-kernel-normal-stack-candidate-v1",
		RequirementProfile: &profile,
		Data:               make([]byte, runtimeabi.KernelNormalStackCandidateDataBytesV1),
		BSSBytes:           linuxX64MemoryLifecycleBSSBytes,
		BSSAlign:           linuxX64MemoryLifecycleBSSAlign,
	}
	for _, symbol := range []struct {
		name   string
		params int
		emit   func(*kernelNormalStackEmitterV1)
	}{
		{
			runtimeabi.KernelNormalStackCandidateCreateSymbolV1,
			5,
			(*kernelNormalStackEmitterV1).emitCreateV1,
		},
		{
			runtimeabi.KernelNormalStackCandidateAbortSymbolV1,
			1,
			(*kernelNormalStackEmitterV1).emitAbortV1,
		},
		{
			runtimeabi.KernelNormalStackCandidateReclaimSymbolV1,
			1,
			(*kernelNormalStackEmitterV1).emitReclaimRefusalV1,
		},
	} {
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name: symbol.name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(e.Buf)), HasSignature: true,
			ParamSlots: symbol.params, ReturnSlots: 1,
		})
		symbol.emit(&kernelNormalStackEmitterV1{e: e, relocs: &obj.Relocs})
	}
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:    runtimeabi.KernelNormalStackCandidateOutputSymbolV1,
		Section: tobj.SymbolSectionDataV1,
		Offset:  runtimeabi.KernelNormalStackCandidateLedgerBytesV1,
	})
	obj.Code = e.Buf
	if _, err := tobj.MarshalObject(obj); err != nil {
		return nil, fmt.Errorf("kernel normal-stack candidate: %w", err)
	}
	return obj, nil
}

func (c *kernelNormalStackEmitterV1) beginV1(save func()) {
	e := c.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(kernelStackFrameBytesV1)
	e.XorEaxEax()
	for _, local := range []int32{kernelStackRootLocalV1, kernelStackLedgerLocalV1,
		kernelStackBaseLocalV1, kernelStackLockedLocalV1, kernelStackFSLocalV1} {
		e.MovMem64RbpDispRax(local)
	}
	save()
	entry := e.JmpRel32()
	c.end = len(e.Buf)
	c.epilogueV1()
	patchMemoryRuntimeJump(e, entry, len(e.Buf))
	// Nothing in the candidate may consume the root slot before this gate.
	emitMemoryRuntimeLifecycleGate(e, c.relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
		c.failV1(status)
	})
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: runtimeabi.KernelNormalStackCandidateRootSlotSymbolV1})
	e.Emit(0x48, 0x8b, 0x00) // mov rax,[root slot]
	c.requireRaxNonzeroV1()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	pageAligned := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, pageAligned, len(e.Buf))
	e.MovMem64RbpDispRax(kernelStackRootLocalV1)
	at = e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at)})
	e.MovMem64RbpDispRax(kernelStackLedgerLocalV1)
	emitWorkerAcquireRegistryLock(e, kernelStackRootLocalV1)
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(kernelStackLockedLocalV1)
	emitDomainRequireActiveLifecycle(e, kernelStackRootLocalV1, true, c.end, nil)
	c.authenticateProcessAndMainV1()
}

func (c *kernelNormalStackEmitterV1) epilogueV1() {
	e := c.e
	e.MovMem64RbpDispRax(kernelStackStatusLocalV1)
	e.MovRaxFromRbpDisp(kernelStackLockedLocalV1)
	e.TestRaxRax()
	unlocked := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, kernelStackRootLocalV1)
	patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	e.MovRaxFromRbpDisp(kernelStackStatusLocalV1)
	e.Leave()
	e.Ret()
}

func (c *kernelNormalStackEmitterV1) failV1(status runtimeabi.MemoryRuntimeV2StatusCode) {
	c.e.MovEaxImm32(uint32(status))
	patchMemoryRuntimeJump(c.e, c.e.JmpRel32(), c.end)
}

func (c *kernelNormalStackEmitterV1) failOSV1() {
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOSError)
}

func (c *kernelNormalStackEmitterV1) fatalV1() {
	emitWorkerFatalDiagnostic(c.e, "KSTACK3001", func(code string) (string, bool) {
		return "kernel_normal_stack_candidate_state_error\n", code == "KSTACK3001"
	})
}

func (c *kernelNormalStackEmitterV1) requireRaxNonzeroV1() {
	c.e.TestRaxRax()
	good := c.e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c *kernelNormalStackEmitterV1) requireRaxEqualsLocalV1(local int32) {
	e := c.e
	emitDomainMovRdxFromRbp(e, local)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
	good := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
}

func (c *kernelNormalStackEmitterV1) requireRaxConstantV1(value uint64) {
	e := c.e
	emitDomainMovRdxImm64(e, value)
	e.Emit(0x48, 0x39, 0xd0)
	good := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
}

func (c *kernelNormalStackEmitterV1) authenticateProcessAndMainV1() {
	e := c.e
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	c.requireRaxNonzeroV1()
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootMaxLiveLogicalBytesOffset)
	c.requireRaxConstantV1(runtimeabi.MemoryDomainProcessLiveCapV2)
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootMaxLiveCountOffset)
	c.requireRaxConstantV1(linuxX64MemoryRootMaxLiveCount)
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerCountOffset)
	c.requireRaxConstantV1(1)
	// The private caller must be the attached main. A reactor has FS=0 and
	// can never pass this path or acquire Memory charge authority.
	emitWorkerArchGetFS(e, kernelStackFSLocalV1)
	fsOK := e.JgeRel32()
	c.failOSV1()
	patchMemoryRuntimeJump(e, fsOK, len(e.Buf))
	e.MovRaxFromRbpDisp(kernelStackFSLocalV1)
	c.requireRaxNonzeroV1()
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x39, 0xd0) // FS equals first/main worker slot
	mainSlot := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, mainSlot, len(e.Buf))
	e.MovRdiRax()
	e.MovR8dImm32(1)
	emitWorkerValidateTLSControlAtRdi(
		e,
		func() { c.failV1(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached) },
	)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	active := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, active, len(e.Buf))
	e.MovRdiFromRbpDisp(kernelStackFSLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	c.requireRaxEqualsLocalV1(kernelStackFSLocalV1)
	e.MovRdiFromRbpDisp(kernelStackFSLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	c.requireRaxConstantV1(1)
	e.MovRdiFromRbpDisp(kernelStackFSLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerDomainOffset)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootDomainHandleV2)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	c.requireRaxNonzeroV1()
	e.MovMem64RbpDispRax(kernelStackMainTIDLocalV1)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	c.requireRaxEqualsLocalV1(kernelStackMainTIDLocalV1)
	// Validate the complete process authority record under the same lock.
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootDomainHandleV2)
	invalid := emitAllocatorAuthorityIdentityChecks(
		e,
		kernelStackRootLocalV1,
		kernelStackAuthorityLocalV1,
	)
	valid := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, valid, len(e.Buf))
}

func (c *kernelNormalStackEmitterV1) preflightAndChargeV1() {
	e := c.e
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.MovRdxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.AddRaxRdx()
	noOverflow := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootMaxLiveLogicalBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	within := emitAllocateJbeRel32(e)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, within, len(e.Buf))
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.AddRaxImm32(1)
	countOK := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countOK, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryRootMaxLiveCountOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
	countWithin := emitAllocateJbeRel32(e)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countWithin, len(e.Buf))
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveCountOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveLogicalBytesOffset)
}

func (c *kernelNormalStackEmitterV1) debitV1() {
	e := c.e
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	enough := e.JaeRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, enough, len(e.Buf))
	e.SubRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.TestRaxRax()
	countPositive := e.JnzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, countPositive, len(e.Buf))
	e.SubRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveCountOffset)
}

func (c *kernelNormalStackEmitterV1) emitCreateV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(kernelStackDomainLocalV1)
		e.MovMem64RbpDispRsi(kernelStackAuthorityLocalV1)
		e.MovMem64RbpDispRdx(kernelStackRowLocalV1)
		e.MovMem64RbpDispRcx(kernelStackGenerationLocalV1)
		e.MovMem64RbpDispR8(kernelStackOutputLocalV1)
	})
	e.MovRaxFromRbpDisp(kernelStackDomainLocalV1)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRaxFromRbpDisp(kernelStackAuthorityLocalV1)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovRaxFromRbpDisp(kernelStackRowLocalV1)
	c.requireRaxConstantV1(runtimeabi.KernelNormalStackCandidateReactorRowV1)
	e.MovRaxFromRbpDisp(kernelStackGenerationLocalV1)
	c.requireRaxNonzeroV1()
	e.MovRaxFromRbpDisp(kernelStackOutputLocalV1)
	c.requireRaxNonzeroV1()
	e.Emit(0x48, 0xa9, 0x07, 0, 0, 0) // test out,7
	aligned := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	// No caller can choose a write target. The output must be this object's
	// single 64-byte Data window, later bound by the same-image linker proof.
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Addend: runtimeabi.KernelNormalStackCandidateLedgerBytesV1})
	c.requireRaxEqualsLocalV1(kernelStackOutputLocalV1)
	e.MovRdiFromRbpDisp(kernelStackLedgerLocalV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerStateOffsetV1)
	c.requireRaxConstantV1(runtimeabi.KernelNormalStackCandidateStateEmptyV1)
	for offset := int32(8); offset < runtimeabi.KernelNormalStackCandidateLedgerBytesV1; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV1(0)
	}
	e.MovRdiFromRbpDisp(kernelStackOutputLocalV1)
	e.XorEaxEax()
	for offset := int32(0); offset < runtimeabi.KernelNormalStackCandidateLeaseBytesV1; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
	c.preflightAndChargeV1()
	// PROT_NONE from origin: neither guard is ever transiently writable.
	e.XorEaxEax()
	e.MovRdiRax()
	e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.XorEdxEdx()
	e.MovR10dImm32(0x22) // MAP_PRIVATE|MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mapped := e.JgeRel32()
	c.debitV1()
	c.failOSV1()
	patchMemoryRuntimeJump(e, mapped, len(e.Buf))
	// The kernel must return one canonical page-aligned extent. If that
	// contract fails, retain the charge and stop rather than publish a bad
	// lease or attempt an unsafe unmap through a changed address.
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	pageAligned := e.JzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, pageAligned, len(e.Buf))
	e.MovRdxImm64(^uint64(0) - runtimeabi.KernelNormalStackCandidateExtentV1)
	e.CmpRaxRdx()
	withinRange := emitAllocateJbeRel32(e)
	c.fatalV1()
	patchMemoryRuntimeJump(e, withinRange, len(e.Buf))
	e.MovMem64RbpDispRax(kernelStackBaseLocalV1)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
	e.MovRdiRax()
	e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateUsableBytesV1))
	e.MovEdxImm32(3) // only the center becomes PROT_READ|PROT_WRITE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protected := e.JzRel32()
	c.unmapOrFatalV1()
	c.debitV1()
	c.failOSV1()
	patchMemoryRuntimeJump(e, protected, len(e.Buf))
	// Store the complete source tuple, then publish LIVE last.
	e.MovRdiFromRbpDisp(kernelStackLedgerLocalV1)
	e.MovRaxFromRbpDisp(kernelStackRootLocalV1)
	e.Emit(0x48, 0x8b, 0x80) // mov rax,[rax+root_generation]
	emitDomainUint32(e, linuxX64MemoryRootGenerationOffset)
	e.MovMem64RdiDispRax(kernelStackLedgerRootGenerationV1)
	e.MovRaxFromRbpDisp(kernelStackGenerationLocalV1)
	e.MovMem64RdiDispRax(kernelStackLedgerActivationV1)
	e.MovMem64RdiDispRax(kernelStackLedgerTokenV1)
	e.MovRaxFromRbpDisp(kernelStackBaseLocalV1)
	e.MovMem64RdiDispRax(kernelStackLedgerMappingBaseV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovMem64RdiDispRax(kernelStackLedgerMappingExtentV1)
	e.MovRaxFromRbpDisp(kernelStackDomainLocalV1)
	e.MovMem64RdiDispRax(kernelStackLedgerProcessDomainV1)
	e.MovRaxFromRbpDisp(kernelStackAuthorityLocalV1)
	e.MovMem64RdiDispRax(kernelStackLedgerProcessAuthorityV1)
	e.MovRaxFromRbpDisp(kernelStackMainTIDLocalV1)
	e.MovMem64RdiDispRax(kernelStackLedgerMainTIDV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovMem64RdiDispRax(kernelStackLedgerChargedBytesV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateGuardBytesV1)
	e.MovMem64RdiDispRax(kernelStackLedgerGuardBytesV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateStateLiveV1)
	e.MovMem64RdiDispRax(kernelStackLedgerStateOffsetV1)
	e.MovRdiFromRbpDisp(kernelStackOutputLocalV1)
	for _, field := range []struct {
		output int32
		local  int32
	}{
		{runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1, kernelStackBaseLocalV1},
		{runtimeabi.KernelNormalStackCandidateGenerationOffsetV1, kernelStackGenerationLocalV1},
		{runtimeabi.KernelNormalStackCandidateTokenOffsetV1, kernelStackGenerationLocalV1},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.output)
	}
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateMapExtentOffsetV1)
	e.MovRaxFromRbpDisp(kernelStackBaseLocalV1)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateUsableOffsetV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateUsableBytesV1)
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateUsableSizeOffsetV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateReactorRowV1)
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateRowOffsetV1)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *kernelNormalStackEmitterV1) unmapOrFatalV1() {
	e := c.e
	e.MovRdiFromRbpDisp(kernelStackBaseLocalV1)
	e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JzRel32()
	c.fatalV1() // exact VMA remains charged; never retry an ambiguous unmap
	patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
}

func (c *kernelNormalStackEmitterV1) emitAbortV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(kernelStackTokenLocalV1)
		e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
		e.MovMem64RbpDispRax(kernelStackDomainLocalV1)
		e.MovRaxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
		e.MovMem64RbpDispRax(kernelStackAuthorityLocalV1)
	})
	e.MovRdiFromRbpDisp(kernelStackLedgerLocalV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerStateOffsetV1)
	c.requireRaxConstantV1(runtimeabi.KernelNormalStackCandidateStateLiveV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerTokenV1)
	c.requireRaxEqualsLocalV1(kernelStackTokenLocalV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerActivationV1)
	c.requireRaxEqualsLocalV1(kernelStackTokenLocalV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerRootGenerationV1)
	e.MovRdiFromRbpDisp(kernelStackRootLocalV1)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	e.Emit(0x48, 0x39, 0xd0)
	rootOK := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rootOK, len(e.Buf))
	e.MovRdiFromRbpDisp(kernelStackLedgerLocalV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerProcessDomainV1)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRaxFromRdiDisp(kernelStackLedgerProcessAuthorityV1)
	c.requireRaxConstantV1(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerMappingExtentV1)
	c.requireRaxConstantV1(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerChargedBytesV1)
	c.requireRaxConstantV1(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerGuardBytesV1)
	c.requireRaxConstantV1(runtimeabi.KernelNormalStackCandidateGuardBytesV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerMainTIDV1)
	c.requireRaxEqualsLocalV1(kernelStackMainTIDLocalV1)
	e.MovRaxFromRdiDisp(kernelStackLedgerMappingBaseV1)
	c.requireRaxNonzeroV1()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	pageAligned := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, pageAligned, len(e.Buf))
	e.MovMem64RbpDispRax(kernelStackBaseLocalV1)
	// This candidate never exposes the lease to a clone site. Once a clone
	// origin exists, abort must also prove it has not started that child.
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateStateRetiredV1)
	e.MovMem64RdiDispRax(kernelStackLedgerStateOffsetV1)
	c.unmapOrFatalV1()
	c.debitV1()
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Addend: runtimeabi.KernelNormalStackCandidateLedgerBytesV1})
	e.MovRdiRax()
	e.XorEaxEax()
	for offset := int32(0); offset < runtimeabi.KernelNormalStackCandidateLeaseBytesV1; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *kernelNormalStackEmitterV1) emitReclaimRefusalV1() {
	// A bare token, caller assertion, or zero TID cannot prove child exit.
	// No native clone provenance is available in this candidate.
	c.e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	c.e.Ret()
}
