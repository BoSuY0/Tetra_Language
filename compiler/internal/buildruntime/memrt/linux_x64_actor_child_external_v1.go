package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This is an unselected private companion. A trusted provider successor must
// close its root, lifecycle, SHA-256 and caller edges before it can execute.
// The frozen public V3 provider and its ordinary cache remain unchanged.
const (
	actorChildDomain int32 = -8 - 8*iota
	actorChildAuthority
	actorChildOwnerGeneration
	actorChildKindOrToken
	actorChildOutOrTuple
	actorChildRoot
	actorChildLedger
	actorChildRow
	actorChildDomainSlot
	actorChildExtent
	actorChildBase
	actorChildMappingGeneration
	actorChildMask
	actorChildHeld
	actorChildLocked
	actorChildStatus
	actorChildErrno
	actorChildLifecycleGeneration
	actorChildDigest
	actorChildReceipt
	actorChildReceiptDigest
	actorChildRootSlot
	actorChildOutEnd
)

const (
	actorChildDigestScratch int32 = -224 // 32 bytes, above the auth frame
	actorChildReceiptCopy   int32 = -800 // 128 bytes, below the auth frame
	actorChildFrameBytes          = 832
)

type actorChildExternalEmitterV1 struct {
	e      *x64.Emitter
	relocs *[]tobj.Reloc
	failAt int
}

// BuildLinuxX64ActorChildExternalObjectV1 stays closed until independent
// native entry and same-image origin proofs are complete.
func BuildLinuxX64ActorChildExternalObjectV1() (*tobj.Object, error) {
	return nil, fmt.Errorf("Actor child external VMA service is incomplete")
}

// BuildLinuxX64ActorChildExternalUnselectedFragmentV1 generates only the
// deterministic seven-entry source fragment for a distinct trusted-provider
// successor. It does not authenticate the root, lifecycle storage, callers,
// placement, or a linker permit. In particular, ordinary linking of its BSS
// must not be interpreted as the authenticated RTM lifecycle region. The
// standalone object builder above remains unavailable.
func BuildLinuxX64ActorChildExternalUnselectedFragmentV1() (*tobj.Object, error) {
	return buildLinuxX64ActorChildExternalUnverifiedV1()
}

// buildLinuxX64ActorChildExternalUnverifiedV1 is only a test-fixture source.
// Its bytes do not grant linker permission or startup selection.
func buildLinuxX64ActorChildExternalUnverifiedV1() (*tobj.Object, error) {
	e := &x64.Emitter{}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "__memrt_actor_child_external_v1",
		CompilerVersion:    "tetra-runtime-trusted-actor-child-candidate-v1",
		RequirementProfile: &profile,
		Data:               make([]byte, runtimeabi.MemoryActorChildLedgerBytesV1),
		BSSBytes:           linuxX64MemoryLifecycleBSSBytes,
		BSSAlign:           linuxX64MemoryLifecycleBSSAlign,
	}
	for _, contract := range runtimeabi.MemoryActorChildPrivateSymbolsV1() {
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(e.Buf)), HasSignature: true,
			ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
		})
		c := actorChildExternalEmitterV1{e: e, relocs: &obj.Relocs}
		switch contract.Name {
		case runtimeabi.MemoryActorChildCreateV1Symbol:
			c.emitCreateV1()
		case runtimeabi.MemoryActorChildMarkInitializedV1Symbol:
			c.emitMarkInitializedV1()
		case runtimeabi.MemoryActorChildrenCommitV1Symbol:
			c.emitCommitV1()
		case runtimeabi.MemoryActorChildAbortV1Symbol:
			c.emitAbortV1()
		case runtimeabi.MemoryActorChildPrepareV1Symbol:
			c.emitPrepareV1()
		case runtimeabi.MemoryActorChildUnmapOnceV1Symbol:
			c.emitUnmapOnceV1()
		case runtimeabi.MemoryActorChildReleaseChargeV1Symbol:
			c.emitReleaseChargeV1()
		default:
			return nil, fmt.Errorf("unknown Actor child private entry %q", contract.Name)
		}
	}
	obj.Code = e.Buf
	return obj, nil
}

func (c actorChildExternalEmitterV1) emitCreateV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildDomain)
		e.MovMem64RbpDispRsi(actorChildAuthority)
		e.MovMem64RbpDispRdx(actorChildOwnerGeneration)
		e.MovMem64RbpDispRcx(actorChildKindOrToken)
		e.MovMem64RbpDispR8(actorChildOutOrTuple)
	}, nil)
	c.authenticateRuntimeV1()
	c.zeroCreateOutputV1()
	c.rowForKindV1()
	e.MovRaxFromRbpDisp(actorChildDomain)
	c.requireRaxLocalV1(domainActorRuntimeDomain)
	e.MovRaxFromRbpDisp(actorChildAuthority)
	c.requireRaxLocalV1(domainActorRuntimeAuthority)
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildLedgerEmptyV1))
	initial := e.JzRel32()
	c.requireRaxLiteralV1(uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	c.requireHeaderOwnerV1()
	ready := e.JmpRel32()
	patchMemoryRuntimeJump(e, initial, len(e.Buf))
	// Only kind 1 can open this single-use construction transaction.
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	c.requireRaxLiteralV1(1)
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildHeaderDomainOffsetV1,
		runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1,
		runtimeabi.MemoryActorChildHeaderOwnerGenerationV1,
		runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1,
		runtimeabi.MemoryActorChildHeaderInitializedMaskV1,
		runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1,
		runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1,
		runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1,
	} {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxLiteralV1(0)
	}
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildHeaderDomainOffsetV1, actorChildDomain},
		{runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1, actorChildAuthority},
		{runtimeabi.MemoryActorChildHeaderOwnerGenerationV1, actorChildOwnerGeneration},
	} {
		e.MovRaxFromRbpDisp(pair.local)
		e.MovMem64RdiDispRax(pair.offset)
	}
	e.MovRaxImm64(1 << 32)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	emitDomainLoadRootToRdi(e, actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	c.requireRaxNonzeroV1()
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderRootGenerationV1)
	c.storeStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
	// Construction order fixes one row per kind and forbids duplicates.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x39, 0xd0) // cmp created_mask, kind bit
	less := emitWorkerJbRel32(e)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, less, len(e.Buf))
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x83, 0xea, 0x01) // rdx = all earlier kind bits
	e.Emit(0x48, 0x39, 0xd0)
	ordered := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, ordered, len(e.Buf))
	c.requireStateV1(false, uint64(runtimeabi.MemoryActorChildRowEmptyV1))
	c.preflightChargeV1()
	c.accountChargeV1(true)
	// This raw mmap is the sole native origin for the exact child VMA. It has
	// no public direct-allocation metadata and never enters the remote cache.
	e.XorEaxEax()
	e.MovRdiRax()
	e.Emit(0x48, 0x8b, 0xb5) // mov rsi,[rbp+extent]
	disp := actorChildExtent
	emitDomainUint32(e, uint32(disp))
	e.MovEdxImm32(3)     // PROT_READ|PROT_WRITE
	e.MovR10dImm32(0x22) // MAP_PRIVATE|MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mapped := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(actorChildErrno)
	c.accountChargeV1(false)
	c.osErrorFromLocalV1()
	patchMemoryRuntimeJump(e, mapped, len(e.Buf))
	e.MovMem64RbpDispRax(actorChildBase)
	c.updatePeakAfterMapV1()
	// The mapping generation is full-width and distinct from the Runtime
	// owner generation. Token equality is an identity check, never authority.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderNextGenerationV1)
	e.MovMem64RbpDispRax(actorChildMappingGeneration)
	e.MovRdiFromRbpDisp(actorChildRow)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildRowDomainOffsetV1, actorChildDomain},
		{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, actorChildAuthority},
		{runtimeabi.MemoryActorChildRowOwnerGenerationV1, actorChildOwnerGeneration},
		{runtimeabi.MemoryActorChildRowMappingGenerationV1, actorChildMappingGeneration},
		{runtimeabi.MemoryActorChildRowBaseOffsetV1, actorChildBase},
		{runtimeabi.MemoryActorChildRowExtentOffsetV1, actorChildExtent},
	} {
		e.MovRaxFromRbpDisp(pair.local)
		e.MovMem64RdiDispRax(pair.offset)
	}
	e.MovRaxFromRbpDisp(actorChildMappingGeneration)
	e.ShlRaxImm8(3)
	e.MovRdxFromRbpDisp(actorChildKindOrToken)
	e.Emit(0x48, 0x09, 0xd0) // token = (full mapping generation << 3) | kind
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildRowTokenOffsetV1)
	for index := 1; index <= runtimeabi.MemoryActorChildCountV1; index++ {
		e.MovRdxFromRbpDisp(actorChildKindOrToken)
		e.CmpEdxImm32(int32(index))
		next := e.JnzRel32()
		descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
			runtimeabi.MemoryActorChildKindV1(index))
		e.MovEaxImm32(uint32(index))
		e.MovMem32RdiDispEax(runtimeabi.MemoryActorChildRowKindOffsetV1)
		e.MovEaxImm32(descriptor.GroupRank)
		e.MovMem32RdiDispEax(runtimeabi.MemoryActorChildRowRankOffsetV1)
		e.MovEaxImm32(descriptor.EntryKind)
		e.MovMem32RdiDispEax(runtimeabi.MemoryActorChildRowEntryKindOffsetV1)
		c.storeDigestAtRdiV1(runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			descriptor.LayoutDigest)
		patchMemoryRuntimeJump(e, next, len(e.Buf))
	}
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowConstructingV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	c.publishCreateOutputV1()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildExternalEmitterV1) emitMarkInitializedV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
	}, nil)
	c.rowForTokenV1()
	c.requireStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	c.requireStateV1(false, uint64(runtimeabi.MemoryActorChildRowConstructingV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x85, 0xd0) // test created mask, this kind
	created := e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, created, len(e.Buf))
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	e.Emit(0x48, 0x85, 0xd0)
	notInitialized := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, notInitialized, len(e.Buf))
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowInitializedV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderInitializedMaskV1)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildExternalEmitterV1) emitCommitV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildDomain)
		e.MovMem64RbpDispRsi(actorChildAuthority)
		e.MovMem64RbpDispRdx(actorChildOwnerGeneration)
	}, nil)
	c.authenticateRuntimeV1()
	e.MovRaxFromRbpDisp(actorChildDomain)
	c.requireRaxLocalV1(domainActorRuntimeDomain)
	e.MovRaxFromRbpDisp(actorChildAuthority)
	c.requireRaxLocalV1(domainActorRuntimeAuthority)
	c.requireHeaderOwnerV1()
	c.requireStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerOpenV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1, runtimeabi.MemoryActorChildRequiredMaskV1},
		{runtimeabi.MemoryActorChildHeaderInitializedMaskV1, runtimeabi.MemoryActorChildRequiredMaskV1},
		{runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1, 0},
		{runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, 132_964_352},
		{runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 6},
		{runtimeabi.MemoryActorChildHeaderNextGenerationV1, (1 << 32) + 6},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxLiteralV1(field.value)
	}
	for _, field := range []struct {
		base, offset int32
		value        uint64
	}{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, 132_964_352},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, 132_964_352},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, 132_964_352},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 6},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, 132_964_352},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 6},
	} {
		e.MovRdiFromRbpDisp(field.base)
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxImm64(e, field.value)
		e.Emit(0x48, 0x39, 0xd0)
		enough := e.JaeRel32()
		c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, enough, len(e.Buf))
	}
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		c.rowAtIndexV1(index)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowTokenOffsetV1)
		e.MovMem64RbpDispRax(actorChildKindOrToken)
		c.requireRowOwnerV1()
		c.requireRowDescriptorV1()
		c.requireStateV1(false, uint64(runtimeabi.MemoryActorChildRowInitializedV1))
	}
	for first := 0; first < runtimeabi.MemoryActorChildCountV1; first++ {
		for second := first + 1; second < runtimeabi.MemoryActorChildCountV1; second++ {
			c.requireDistinctCommitRowsV1(first, second)
		}
	}
	// The one release-CAS is the only transition that exposes the set. No
	// row changes from INITIALIZED to LIVE one at a time.
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovEaxImm32(uint32(runtimeabi.MemoryActorChildLedgerOpenV1))
	e.MovR8dImm32(uint32(runtimeabi.MemoryActorChildLedgerCommittedV1))
	e.LockCmpxchgMem64RdiPtrR8()
	committed := e.JzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, committed, len(e.Buf))
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildExternalEmitterV1) emitAbortV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
	}, nil)
	c.rowForTokenV1()
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildLedgerOpenV1))
	opening := e.JzRel32()
	c.requireRaxLiteralV1(uint64(runtimeabi.MemoryActorChildLedgerAbortingV1))
	ready := e.JmpRel32()
	patchMemoryRuntimeJump(e, opening, len(e.Buf))
	c.storeStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerAbortingV1))
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x85, 0xd0)
	created := e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, created, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildRow)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowStateOffsetV1)
	e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildRowConstructingV1))
	constructing := e.JzRel32()
	c.requireRaxLiteralV1(uint64(runtimeabi.MemoryActorChildRowInitializedV1))
	patchMemoryRuntimeJump(e, constructing, len(e.Buf))
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowAbortInflightV1))
	// The in-flight state is stored before the only raw syscall. Even a
	// successful syscall followed by interruption cannot authorize a retry.
	e.MovRdiFromRbpDisp(actorChildBase)
	e.Emit(0x48, 0x8b, 0xb5) // mov rsi,[rbp+extent]
	disp := actorChildExtent
	emitDomainUint32(e, uint32(disp))
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
	c.accountChargeV1(false)
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowAbortedV1))
	e.MovRdiFromRbpDisp(actorChildLedger)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	e.MovRdxFromRbpDisp(actorChildMask)
	e.Emit(0x48, 0x09, 0xd0)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildHeaderAbortedMaskOffsetV1)
	e.MovRdxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
	e.Emit(0x48, 0x39, 0xd0)
	pending := e.JnzRel32()
	c.storeStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerAbortedV1))
	patchMemoryRuntimeJump(e, pending, len(e.Buf))
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildExternalEmitterV1) emitPrepareV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
		e.MovMem64RbpDispRsi(actorChildOutOrTuple)
		e.MovMem64RbpDispRdx(actorChildLifecycleGeneration)
		e.MovMem64RbpDispRcx(actorChildDigest)
	}, nil)
	c.rowForTokenV1()
	c.requireStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerCommittedV1))
	c.requireStateV1(false, uint64(runtimeabi.MemoryActorChildRowInitializedV1))
	c.requireRetainedMainV1()
	c.requirePrepareTupleV1()
	// Both copies of the lifecycle generation must identify the ACTIVE
	// hidden Memory authority, not a caller-selected Actor generation.
	e.MovRaxFromRbpDisp(actorChildLifecycleGeneration)
	c.requireRaxNonzeroV1()
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityRootGenerationOffset)
	c.requireRaxLocalV1(actorChildLifecycleGeneration)
	c.requirePointerV1(actorChildDigest, 7)
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowPreparingV1))
	e.MovRdiFromRbpDisp(actorChildBase)
	emitActorChildMovRsiLocalV1(e, actorChildExtent)
	e.MovEdxImm32(1) // whole VMA becomes PROT_READ
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protected := e.JzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, protected, len(e.Buf))
	e.MovRdiFromRbpDisp(actorChildBase)
	emitActorChildMovRsiLocalV1(e, actorChildExtent)
	emitActorChildLeaRbpV1(e, 0x95, actorChildDigestScratch) // rdx
	at := e.CallRel32()
	*c.relocs = append(*c.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: linuxX64MemorySha256Symbol,
	})
	e.MovRdiFromRbpDisp(actorChildDigest)
	for word := int32(0); word < 32; word += 8 {
		e.MovRaxFromRdiDisp(word)
		e.MovRdxFromRbpDisp(actorChildDigestScratch + word)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV1() // mapping is already read-only; no retry is safe
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildRow)
	for word := int32(0); word < 32; word += 8 {
		e.MovRaxFromRbpDisp(actorChildDigestScratch + word)
		e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildRowContentDigestOffsetV1 + word)
	}
	e.MovRaxFromRbpDisp(actorChildLifecycleGeneration)
	e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildRowLifecycleGenerationV1)
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowPreparedV1))
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c actorChildExternalEmitterV1) emitUnmapOnceV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
	}, nil)
	c.rowForTokenV1()
	c.requireStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerCommittedV1))
	c.requireStateV1(false, uint64(runtimeabi.MemoryActorChildRowPreparedV1))
	c.requireRetainedMainV1()
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowSyscallInflightV1))
	e.MovRdiFromRbpDisp(actorChildBase)
	emitActorChildMovRsiLocalV1(e, actorChildExtent)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JzRel32()
	c.fatalV1() // charge retained, no receipt and no second syscall
	patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowUnmappedChargedV1))
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}
func (c actorChildExternalEmitterV1) emitReleaseChargeV1() {
	e := c.e
	c.beginV1(func() {
		e.MovMem64RbpDispRdi(actorChildKindOrToken)
		e.MovMem64RbpDispRsi(actorChildReceipt)
		e.MovMem64RbpDispRdx(actorChildReceiptDigest)
	}, nil)
	c.rowForTokenV1()
	c.requireStateV1(true, uint64(runtimeabi.MemoryActorChildLedgerCommittedV1))
	c.requireStateV1(false, uint64(runtimeabi.MemoryActorChildRowUnmappedChargedV1))
	c.requireRetainedMainV1()
	c.requireTerminalPointerV1(actorChildReceipt)
	c.requireTerminalPointerV1(actorChildReceiptDigest)
	e.MovRdiFromRbpDisp(actorChildReceipt)
	for word := int32(0); word < runtimeabi.MemoryActorChildReceiptBytesV1; word += 8 {
		e.MovRaxFromRdiDisp(word)
		e.MovMem64RbpDispRax(actorChildReceiptCopy + word)
	}
	c.recheckReceiptCopyV1()
	c.requireReceiptCopyV1()
	emitActorChildLeaRbpV1(e, 0xbd, actorChildReceiptCopy) // rdi
	e.MovEsiImm32(runtimeabi.MemoryActorChildReceiptBytesV1)
	emitActorChildLeaRbpV1(e, 0x95, actorChildDigestScratch) // rdx
	at := e.CallRel32()
	*c.relocs = append(*c.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: linuxX64MemorySha256Symbol,
	})
	c.recheckReceiptCopyV1()
	e.MovRdiFromRbpDisp(actorChildReceiptDigest)
	for word := int32(0); word < 32; word += 8 {
		e.MovRaxFromRdiDisp(word)
		e.MovRdxFromRbpDisp(actorChildDigestScratch + word)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV1()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildRow)
	for word := int32(0); word < 32; word += 8 {
		e.MovRaxFromRbpDisp(actorChildDigestScratch + word)
		e.MovMem64RdiDispRax(runtimeabi.MemoryActorChildRowReceiptDigestOffsetV1 + word)
	}
	// The VMA is already unmapped, but its charge remains live until this
	// complete receipt validation succeeds. Debit exactly once under the lock.
	c.accountChargeV1(false)
	c.storeStateV1(false, uint64(runtimeabi.MemoryActorChildRowChargeReleasedV1))
	c.failV1(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *actorChildExternalEmitterV1) beginV1(save func(), beforeGate func()) {
	e := c.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(actorChildFrameBytes)
	save()
	e.XorEaxEax()
	for _, local := range []int32{actorChildHeld, actorChildLocked, actorChildRoot,
		actorChildRootSlot,
		actorChildLedger, actorChildRow, actorChildDomainSlot} {
		e.MovMem64RbpDispRax(local)
	}
	body := e.JmpRel32()
	c.failAt = len(e.Buf)
	c.epilogueV1()
	patchMemoryRuntimeJump(e, body, len(e.Buf))
	if beforeGate != nil {
		beforeGate()
	}
	// The hidden authority must be ACTIVE before the root slot is read.
	emitMemoryRuntimeLifecycleGate(e, c.relocs, func(status runtimeabi.MemoryRuntimeV2StatusCode) {
		c.failV1(status)
	})
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(at),
		Name: runtimeabi.MemoryActorChildRootSlotV1Symbol,
	})
	e.MovMem64RbpDispRax(actorChildRootSlot)
	e.Emit(0x48, 0x8b, 0x00) // mov rax,[rax]: exact wrapped provider root slot
	e.TestRaxRax()
	good := e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
	e.MovMem64RbpDispRax(actorChildRoot)
	at = e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(at),
	})
	e.MovMem64RbpDispRax(actorChildLedger)
	emitDomainDirectoryOperationAcquire(e, actorChildRoot, c.failAt)
	emitDomainSetFlag(e, actorChildHeld)
	emitWorkerAcquireRegistryLock(e, actorChildRoot)
	emitDomainSetFlag(e, actorChildLocked)
	emitDomainRequireActiveLifecycle(e, actorChildRoot, true, c.failAt, nil)
	// A foreign worker cannot own a constructor or a retained-main teardown.
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	e.TestEaxEax()
	mainPresent := e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, mainPresent, len(e.Buf))
	e.MovMem32RbpDispEax(actorChildStatus)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.MovEcxEax()
	e.MovEaxFromRbpDisp(actorChildStatus)
	e.Emit(0x39, 0xc1) // cmp ecx,eax
	main := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, main, len(e.Buf))
	// The directory address is derived from the authenticated provider root.
	emitDomainLoadRootToRdi(e, actorChildRoot)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainActorDirectory)
}

func (c actorChildExternalEmitterV1) epilogueV1() {
	e := c.e
	e.MovMem64RbpDispRax(actorChildStatus)
	e.MovRaxFromRbpDisp(actorChildLocked)
	e.TestRaxRax()
	unlocked := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, actorChildRoot)
	patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	e.MovRaxFromRbpDisp(actorChildHeld)
	e.TestRaxRax()
	released := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, actorChildRoot)
	patchMemoryRuntimeJump(e, released, len(e.Buf))
	e.MovRaxFromRbpDisp(actorChildStatus)
	e.Leave()
	e.Ret()
}

func (c actorChildExternalEmitterV1) failV1(status runtimeabi.MemoryRuntimeV2StatusCode) {
	emitDomainFail(c.e, c.failAt, status)
}

func (c actorChildExternalEmitterV1) osErrorV1() {
	e := c.e
	e.NegEax()
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8)
	patchMemoryRuntimeJump(e, e.JmpRel32(), c.failAt)
}

func (c actorChildExternalEmitterV1) fatalV1() {
	emitWorkerFatalDiagnostic(c.e, "ACTCHILD3001", func(code string) (string, bool) {
		return "actor_child_external_state_error\n", code == "ACTCHILD3001"
	})
}

func (c actorChildExternalEmitterV1) authenticateRuntimeV1() {
	// The shared authenticator has bare invalid branches. They do not set a
	// status in RAX, so give them one local rejection target before the common
	// epilogue. No caller output is written before this authentication.
	start := c.e.JmpRel32()
	rejected := len(c.e.Buf)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, start, len(c.e.Buf))
	emitActorRuntimeAuthentication(c.e, actorRuntimeAuthLocals{
		root: actorChildRoot, directory: domainActorDirectory,
		generation: actorChildOwnerGeneration,
		entry:      domainActorRuntimeEntry, row: domainActorRuntimeRow,
		domain: domainActorRuntimeDomain, authority: domainActorRuntimeAuthority,
		arena: domainActorRuntimeArena, slot: domainActorRuntimeSlot,
		ordinal: domainActorRuntimeOrdinal, failAt: rejected,
	}, func(kind tobj.ObjectContractKindV1, offset int32, invalid *[]int) {
		var digest [32]byte
		if kind == tobj.ObjectContractRuntimeOwnerLayoutV1 {
			shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
				runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1)
			if !ok {
				panic("missing Runtime owner descriptor")
			}
			digest = shape.LayoutDigest
		} else {
			var ok bool
			digest, ok = runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
			if !ok || kind != tobj.ObjectContractActorRuntimeIntegratedV1 {
				panic("missing Actor Runtime owner contract")
			}
		}
		emitDomainActorDigestLiteral(c.e, offset, digest, invalid)
	})
	c.e.MovRaxFromRbpDisp(domainActorRuntimeSlot)
	c.e.MovMem64RbpDispRax(actorChildDomainSlot)
}

func (c actorChildExternalEmitterV1) requireRaxLocalV1(local int32) {
	emitDomainMovRdxFromRbp(c.e, local)
	c.e.Emit(0x48, 0x39, 0xd0)
	good := c.e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildExternalEmitterV1) requireRaxLiteralV1(value uint64) {
	emitDomainMovRdxImm64(c.e, value)
	c.e.Emit(0x48, 0x39, 0xd0)
	good := c.e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildExternalEmitterV1) requireRaxNonzeroV1() {
	c.e.TestRaxRax()
	good := c.e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildExternalEmitterV1) requirePointerV1(local int32, alignMask uint32) {
	e := c.e
	e.MovRaxFromRbpDisp(local)
	c.requireRaxNonzeroV1()
	e.Emit(0x48, 0xa9) // test rax,imm32
	emitDomainUint32(e, alignMask)
	aligned := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
}

func (c actorChildExternalEmitterV1) requireTerminalPointerV1(local int32) {
	e := c.e
	e.MovRaxFromRbpDisp(local)
	e.TestRaxRax()
	present := e.JnzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, present, len(e.Buf))
	e.Emit(0x48, 0xa9, 0x07, 0, 0, 0)
	aligned := e.JzRel32()
	c.fatalV1()
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
}

func (c actorChildExternalEmitterV1) recheckReceiptCopyV1() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildReceipt)
	for word := int32(0); word < runtimeabi.MemoryActorChildReceiptBytesV1; word += 8 {
		e.MovRaxFromRdiDisp(word)
		e.MovRdxFromRbpDisp(actorChildReceiptCopy + word)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV1()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
}

func (c actorChildExternalEmitterV1) requireReceiptCopyV1() {
	e := c.e
	for _, field := range []struct {
		offset int32
		value  uint32
	}{
		{0, 1}, {4, runtimeabi.MemoryActorChildReceiptBytesV1},
		{112, 0}, {116, 0}, {120, 0}, {124, 2}, // UNMAPPED2 last
	} {
		e.MovEaxFromRbpDisp(actorChildReceiptCopy + field.offset)
		e.CmpEaxImm32(int32(field.value))
		matched := e.JzRel32()
		c.fatalV1()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, field := range []struct{ receipt, row int32 }{
		{8, runtimeabi.MemoryActorChildRowRankOffsetV1},
		{12, runtimeabi.MemoryActorChildRowEntryKindOffsetV1},
	} {
		e.MovEaxFromRbpDisp(actorChildReceiptCopy + field.receipt)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovEdxFromRdiDisp(field.row)
		e.Emit(0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV1()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, field := range []struct{ receipt, row int32 }{
		{16, runtimeabi.MemoryActorChildRowLifecycleGenerationV1},
		{24, runtimeabi.MemoryActorChildRowMappingGenerationV1},
		{32, runtimeabi.MemoryActorChildRowBaseOffsetV1},
		{40, runtimeabi.MemoryActorChildRowExtentOffsetV1},
	} {
		e.MovRaxFromRbpDisp(actorChildReceiptCopy + field.receipt)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovRdxFromRdiDisp(field.row)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.fatalV1()
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for word := int32(0); word < 32; word += 8 {
		for _, field := range []struct{ receipt, row int32 }{
			{48, runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1},
			{80, runtimeabi.MemoryActorChildRowContentDigestOffsetV1},
		} {
			e.MovRaxFromRbpDisp(actorChildReceiptCopy + field.receipt + word)
			e.MovRdiFromRbpDisp(actorChildRow)
			e.MovRdxFromRdiDisp(field.row + word)
			e.Emit(0x48, 0x39, 0xd0)
			matched := e.JzRel32()
			c.fatalV1()
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
	}
}

func (c actorChildExternalEmitterV1) requireRetainedMainV1() {
	c.e.MovRdiFromRbpDisp(actorChildRoot)
	c.e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerCountOffset)
	c.requireRaxLiteralV1(1)
}

func (c actorChildExternalEmitterV1) requirePrepareTupleV1() {
	e := c.e
	c.requirePointerV1(actorChildOutOrTuple, 7)
	for _, field := range []struct{ tuple, row int32 }{
		{runtimeabi.MemoryActorChildOutBaseOffsetV1, runtimeabi.MemoryActorChildRowBaseOffsetV1},
		{runtimeabi.MemoryActorChildOutExtentOffsetV1, runtimeabi.MemoryActorChildRowExtentOffsetV1},
		{
			runtimeabi.MemoryActorChildOutMappingGenerationV1,
			runtimeabi.MemoryActorChildRowMappingGenerationV1,
		},
		{runtimeabi.MemoryActorChildOutTokenOffsetV1, runtimeabi.MemoryActorChildRowTokenOffsetV1},
		{runtimeabi.MemoryActorChildOutDomainOffsetV1, runtimeabi.MemoryActorChildRowDomainOffsetV1},
		{
			runtimeabi.MemoryActorChildOutAuthorityOffsetV1,
			runtimeabi.MemoryActorChildRowAuthorityOffsetV1,
		},
	} {
		e.MovRdiFromRbpDisp(actorChildOutOrTuple)
		e.MovRaxFromRdiDisp(field.tuple)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovRdxFromRdiDisp(field.row)
		e.Emit(0x48, 0x39, 0xd0)
		matched := e.JzRel32()
		c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	for _, field := range []struct{ tuple, row int32 }{
		{runtimeabi.MemoryActorChildOutKindOffsetV1, runtimeabi.MemoryActorChildRowKindOffsetV1},
		{runtimeabi.MemoryActorChildOutRankOffsetV1, runtimeabi.MemoryActorChildRowRankOffsetV1},
		{
			runtimeabi.MemoryActorChildOutEntryKindOffsetV1,
			runtimeabi.MemoryActorChildRowEntryKindOffsetV1,
		},
	} {
		e.MovRdiFromRbpDisp(actorChildOutOrTuple)
		e.MovEaxFromRdiDisp(field.tuple)
		e.MovRdiFromRbpDisp(actorChildRow)
		e.MovEdxFromRdiDisp(field.row)
		e.Emit(0x39, 0xd0)
		matched := e.JzRel32()
		c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, matched, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildOutOrTuple)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildOutReservedOffsetV1)
	c.requireRaxLiteralV1(0)
}

func emitActorChildMovRsiLocalV1(e *x64.Emitter, local int32) {
	e.Emit(0x48, 0x8b, 0xb5) // mov rsi,[rbp+local]
	emitDomainUint32(e, uint32(local))
}

func emitActorChildLeaRbpV1(e *x64.Emitter, modRM byte, local int32) {
	e.Emit(0x48, 0x8d, modRM) // lea register,[rbp+local]
	emitDomainUint32(e, uint32(local))
}

func (c actorChildExternalEmitterV1) requireHeaderOwnerV1() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildHeaderDomainOffsetV1, domainActorRuntimeDomain},
		{runtimeabi.MemoryActorChildHeaderAuthorityOffsetV1, domainActorRuntimeAuthority},
		{runtimeabi.MemoryActorChildHeaderOwnerGenerationV1, actorChildOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(pair.offset)
		c.requireRaxLocalV1(pair.local)
	}
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderRootGenerationV1)
	emitDomainMovRdxFromRbp(e, actorChildRoot)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, linuxX64MemoryRootGenerationOffset)
	e.Emit(0x48, 0x39, 0xd0)
	good := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
}

func (c actorChildExternalEmitterV1) requireRowOwnerV1() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildRow)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildRowDomainOffsetV1, domainActorRuntimeDomain},
		{runtimeabi.MemoryActorChildRowAuthorityOffsetV1, domainActorRuntimeAuthority},
		{runtimeabi.MemoryActorChildRowOwnerGenerationV1, actorChildOwnerGeneration},
	} {
		e.MovRaxFromRdiDisp(pair.offset)
		c.requireRaxLocalV1(pair.local)
	}
}

func (c actorChildExternalEmitterV1) rowForKindV1() {
	e := c.e
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	var at [runtimeabi.MemoryActorChildCountV1]int
	for index := range at {
		e.CmpRaxImm32(int32(index + 1))
		at[index] = e.JzRel32()
	}
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	var done []int
	for index, branch := range at {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
		e.MovRaxFromRbpDisp(actorChildLedger)
		e.AddRaxImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
			int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
		e.MovMem64RbpDispRax(actorChildRow)
		e.MovRaxImm64(uint64(1 << index))
		e.MovMem64RbpDispRax(actorChildMask)
		row, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
			runtimeabi.MemoryActorChildKindV1(index + 1))
		e.MovRaxImm64(row.Extent)
		e.MovMem64RbpDispRax(actorChildExtent)
		done = append(done, e.JmpRel32())
	}
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
}

func (c actorChildExternalEmitterV1) rowForTokenV1() {
	e := c.e
	e.MovRaxFromRbpDisp(actorChildKindOrToken)
	c.requireRaxNonzeroV1()
	var found []int
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		e.MovRdiFromRbpDisp(actorChildLedger)
		e.AddRdiImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
			int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
		e.MovRdxFromRdiDisp(runtimeabi.MemoryActorChildRowTokenOffsetV1)
		e.MovRaxFromRbpDisp(actorChildKindOrToken)
		e.Emit(0x48, 0x39, 0xc2) // cmp rdx,rax
		found = append(found, e.JzRel32())
	}
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	var done []int
	for index, branch := range found {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
		e.MovRaxFromRbpDisp(actorChildLedger)
		e.AddRaxImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
			int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
		e.MovMem64RbpDispRax(actorChildRow)
		e.MovRaxImm64(uint64(1 << index))
		e.MovMem64RbpDispRax(actorChildMask)
		done = append(done, e.JmpRel32())
	}
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
	e.MovRdiFromRbpDisp(actorChildRow)
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowOwnerGenerationV1)
	e.MovMem64RbpDispRax(actorChildOwnerGeneration)
	c.authenticateRuntimeV1()
	c.requireHeaderOwnerV1()
	c.requireRowOwnerV1()
	c.requireRowDescriptorV1()
	c.e.MovRdiFromRbpDisp(actorChildRow)
	c.e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowBaseOffsetV1)
	c.e.MovMem64RbpDispRax(actorChildBase)
	c.e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowExtentOffsetV1)
	c.e.MovMem64RbpDispRax(actorChildExtent)
}

func (c actorChildExternalEmitterV1) rowAtIndexV1(index int) {
	if index < 0 || index >= runtimeabi.MemoryActorChildCountV1 {
		panic("Actor child row index is outside the closed set")
	}
	c.e.MovRaxFromRbpDisp(actorChildLedger)
	c.e.AddRaxImm32(runtimeabi.MemoryActorChildHeaderBytesV1 +
		int32(index)*runtimeabi.MemoryActorChildRowBytesV1)
	c.e.MovMem64RbpDispRax(actorChildRow)
	c.e.MovRaxImm64(uint64(1 << index))
	c.e.MovMem64RbpDispRax(actorChildMask)
}

func (c actorChildExternalEmitterV1) requireDistinctCommitRowsV1(first, second int) {
	e := c.e
	left := int32(runtimeabi.MemoryActorChildHeaderBytesV1 +
		first*runtimeabi.MemoryActorChildRowBytesV1)
	right := int32(runtimeabi.MemoryActorChildHeaderBytesV1 +
		second*runtimeabi.MemoryActorChildRowBytesV1)
	e.MovRdiFromRbpDisp(actorChildLedger)
	for _, offset := range []int32{
		runtimeabi.MemoryActorChildRowMappingGenerationV1,
		runtimeabi.MemoryActorChildRowTokenOffsetV1,
	} {
		e.MovRaxFromRdiDisp(left + offset)
		e.MovRdxFromRdiDisp(right + offset)
		e.Emit(0x48, 0x39, 0xd0)
		distinct := e.JnzRel32()
		c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, distinct, len(e.Buf))
	}
	leftDescriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKindV1(first + 1))
	rightDescriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKindV1(second + 1))
	e.MovRaxFromRdiDisp(left + runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.AddRaxImm32(int32(leftDescriptor.Extent))
	leftEndValid := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, leftEndValid, len(e.Buf))
	e.MovRdxFromRdiDisp(right + runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.Emit(0x48, 0x39, 0xd0)
	leftBefore := emitAllocateJbeRel32(e)
	e.MovRaxRdx()
	e.AddRaxImm32(int32(rightDescriptor.Extent))
	rightEndValid := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rightEndValid, len(e.Buf))
	e.MovRdxFromRdiDisp(left + runtimeabi.MemoryActorChildRowBaseOffsetV1)
	e.Emit(0x48, 0x39, 0xd0)
	rightBefore := emitAllocateJbeRel32(e)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, leftBefore, len(e.Buf))
	patchMemoryRuntimeJump(e, rightBefore, len(e.Buf))
}

func (c actorChildExternalEmitterV1) requireRowDescriptorV1() {
	e := c.e
	var done []int
	for index := 0; index < runtimeabi.MemoryActorChildCountV1; index++ {
		e.MovRaxFromRbpDisp(actorChildMask)
		e.CmpRaxImm32(1 << index)
		next := e.JnzRel32()
		descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
			runtimeabi.MemoryActorChildKindV1(index + 1))
		e.MovRdiFromRbpDisp(actorChildRow)
		for _, field := range []struct {
			offset int32
			value  uint64
		}{
			{runtimeabi.MemoryActorChildRowKindOffsetV1, uint64(index + 1)},
			{runtimeabi.MemoryActorChildRowRankOffsetV1, uint64(descriptor.GroupRank)},
			{runtimeabi.MemoryActorChildRowEntryKindOffsetV1, uint64(descriptor.EntryKind)},
		} {
			e.MovEaxFromRdiDisp(field.offset)
			c.requireRaxLiteralV1(field.value)
		}
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowExtentOffsetV1)
		c.requireRaxLiteralV1(descriptor.Extent)
		c.requireDigestAtRdiV1(runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			descriptor.LayoutDigest)
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowBaseOffsetV1)
		c.requireRaxNonzeroV1()
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // page-aligned base
		aligned := e.JzRel32()
		c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
		e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowMappingGenerationV1)
		c.requireRaxNonzeroV1()
		emitDomainMovRdxImm64(e, 1<<32)
		e.Emit(0x48, 0x39, 0xd0) // lower 32 bits alone never suffice
		wide := e.JaRel32()
		c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, wide, len(e.Buf))
		e.ShlRaxImm8(3)
		e.Emit(0x48, 0x83, 0xc8, byte(index+1)) // or rax, exact kind
		c.requireRaxLocalV1(actorChildKindOrToken)
		done = append(done, e.JmpRel32())
		patchMemoryRuntimeJump(e, next, len(e.Buf))
	}
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	for _, branch := range done {
		patchMemoryRuntimeJump(e, branch, len(e.Buf))
	}
}

func (c actorChildExternalEmitterV1) requireStateV1(header bool, state uint64) {
	e := c.e
	local := actorChildRow
	offset := int32(runtimeabi.MemoryActorChildRowStateOffsetV1)
	if header {
		local = actorChildLedger
		offset = runtimeabi.MemoryActorChildHeaderStateOffsetV1
	}
	e.MovRdiFromRbpDisp(local)
	e.MovRaxFromRdiDisp(offset)
	c.requireRaxLiteralV1(state)
}

func (c actorChildExternalEmitterV1) storeStateV1(header bool, state uint64) {
	local := actorChildRow
	offset := int32(runtimeabi.MemoryActorChildRowStateOffsetV1)
	if header {
		local = actorChildLedger
		offset = runtimeabi.MemoryActorChildHeaderStateOffsetV1
	}
	c.e.MovRdiFromRbpDisp(local)
	c.e.MovRaxImm64(state)
	c.e.MovMem64RdiDispRax(offset)
}

func (c actorChildExternalEmitterV1) requireDigestAtRdiV1(offset int32, digest [32]byte) {
	var mismatch []int
	for word := 0; word < 4; word++ {
		c.e.MovRaxFromRdiDisp(offset + int32(word*8))
		emitDomainMovRdxImm64(c.e, binary.LittleEndian.Uint64(digest[word*8:]))
		c.e.Emit(0x48, 0x39, 0xd0)
		mismatch = append(mismatch, c.e.JnzRel32())
	}
	good := c.e.JmpRel32()
	for _, branch := range mismatch {
		patchMemoryRuntimeJump(c.e, branch, len(c.e.Buf))
	}
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c actorChildExternalEmitterV1) storeDigestAtRdiV1(offset int32, digest [32]byte) {
	for word := 0; word < 4; word++ {
		c.e.MovRaxImm64(binary.LittleEndian.Uint64(digest[word*8:]))
		c.e.MovMem64RdiDispRax(offset + int32(word*8))
	}
}

func (c actorChildExternalEmitterV1) zeroCreateOutputV1() {
	e := c.e
	runtimeArena, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1)
	if !ok {
		panic("missing Runtime owner descriptor")
	}
	e.MovRaxFromRbpDisp(actorChildOutOrTuple)
	e.TestRaxRax()
	nonzero := e.JnzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, nonzero, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0x07, 0, 0, 0) // test rax,7
	aligned := e.JzRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.AddRaxImm32(runtimeabi.MemoryActorChildOutBytesV1)
	bounded := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovMem64RbpDispRax(actorChildOutEnd)
	// All these extents come from the closed provider layout. Authentication
	// precedes them, and no caller output is written until every overlap check
	// succeeds. This does not prove general caller-buffer writability.
	for _, region := range []struct{ local, size int32 }{
		{actorChildRootSlot, 8},
		{actorChildRoot, linuxX64MemoryRootBytes},
		{actorChildLedger, runtimeabi.MemoryActorChildLedgerBytesV1},
	} {
		e.MovRaxFromRbpDisp(region.local)
		c.requireCreateOutputSeparateFromRaxV1(region.size)
	}
	// domainActorRuntimeArena is the domain arena, not the typed-owner arena.
	// The authenticated Runtime directory entry carries the latter base.
	e.MovRdiFromRbpDisp(domainActorRuntimeEntry)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	c.requireCreateOutputSeparateFromRaxV1(int32(runtimeArena.ArenaBytes))
	e.MovRdiFromRbpDisp(actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
	c.requireCreateOutputSeparateFromRaxV1(linuxX64MemoryDomainArenaBytes)
	e.MovRdiFromRbpDisp(actorChildRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
	c.requireCreateOutputSeparateFromRaxV1(linuxX64MemoryRootAllocatorAuthorityArenaSize)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	c.requireCreateOutputSeparateFromRaxV1(linuxX64MemoryLifecycleBSSBytes)
	e.MovRaxFromRbpDisp(actorChildOutOrTuple)
	e.MovRdiRax()
	e.XorEaxEax()
	for offset := int32(0); offset < runtimeabi.MemoryActorChildOutBytesV1; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
}

func (c actorChildExternalEmitterV1) requireCreateOutputSeparateFromRaxV1(size int32) {
	e := c.e
	c.requireRaxNonzeroV1()
	e.MovRdiRax() // protected base
	e.AddRaxImm32(size)
	bounded := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovRdxFromRbpDisp(actorChildOutOrTuple)
	e.Emit(0x48, 0x39, 0xc2) // cmp out,protected_end
	separate := e.JaeRel32()
	e.MovRaxFromRbpDisp(actorChildOutEnd)
	e.Emit(0x48, 0x39, 0xf8) // cmp out_end,protected_base
	before := emitAllocateJbeRel32(e)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, separate, len(e.Buf))
	patchMemoryRuntimeJump(e, before, len(e.Buf))
}

func (c actorChildExternalEmitterV1) publishCreateOutputV1() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildOutOrTuple)
	for _, pair := range []struct{ offset, local int32 }{
		{runtimeabi.MemoryActorChildOutBaseOffsetV1, actorChildBase},
		{runtimeabi.MemoryActorChildOutExtentOffsetV1, actorChildExtent},
		{runtimeabi.MemoryActorChildOutMappingGenerationV1, actorChildMappingGeneration},
		{runtimeabi.MemoryActorChildOutDomainOffsetV1, actorChildDomain},
		{runtimeabi.MemoryActorChildOutAuthorityOffsetV1, actorChildAuthority},
	} {
		e.MovRaxFromRbpDisp(pair.local)
		e.MovMem64RdiDispRax(pair.offset)
	}
	e.Emit(0x48, 0x89, 0xfa) // mov rdx,rdi: out64
	e.MovRaxFromRbpDisp(actorChildRow)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildRowTokenOffsetV1)
	e.Emit(0x48, 0x89, 0x82) // mov [rdx+token],rax
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowKindOffsetV1)
	e.Emit(0x89, 0x82)
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutKindOffsetV1)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowRankOffsetV1)
	e.Emit(0x89, 0x82)
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutRankOffsetV1)
	e.MovEaxFromRdiDisp(runtimeabi.MemoryActorChildRowEntryKindOffsetV1)
	e.Emit(0x89, 0x82)
	emitDomainUint32(e, runtimeabi.MemoryActorChildOutEntryKindOffsetV1)
}

func (c actorChildExternalEmitterV1) osErrorFromLocalV1() {
	e := c.e
	e.MovEaxFromRbpDisp(actorChildErrno)
	e.MovEcxEax()
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8)
	patchMemoryRuntimeJump(e, e.JmpRel32(), c.failAt)
}

func (c actorChildExternalEmitterV1) preflightCounterV1(baseLocal, offset, valueLocal int32) {
	e := c.e
	e.MovRdiFromRbpDisp(baseLocal)
	e.MovRaxFromRdiDisp(offset)
	if valueLocal == 0 {
		e.AddRaxImm32(1)
	} else {
		emitDomainMovRdxFromRbp(e, valueLocal)
		e.AddRaxRdx()
	}
	noOverflow := e.JaeRel32()
	c.failV1(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
}

func (c actorChildExternalEmitterV1) preflightChargeV1() {
	e := c.e
	for _, counter := range []struct{ base, offset, value int32 }{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 0},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, actorChildExtent},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 0},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, actorChildExtent},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 0},
	} {
		c.preflightCounterV1(counter.base, counter.offset, counter.value)
	}
	e.MovRdiFromRbpDisp(actorChildDomainSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	emitDomainMovRdxFromRbp(e, actorChildExtent)
	e.AddRaxRdx()
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainBudgetOffset)
	e.Emit(0x48, 0x39, 0xd0) // exact Runtime handle-3 budget is nonzero
	within := emitAllocateJbeRel32(e)
	c.failV1(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, within, len(e.Buf))
}

func (c actorChildExternalEmitterV1) accountChargeV1(add bool) {
	for _, counter := range []struct{ base, offset, value int32 }{
		{actorChildDomainSlot, linuxX64MemoryDomainRequestedBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainUsableBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBytesOffset, actorChildExtent},
		{actorChildDomainSlot, linuxX64MemoryDomainLiveBlocksOffset, 0},
		{actorChildRoot, linuxX64MemoryRootLiveLogicalBytesOffset, actorChildExtent},
		{actorChildRoot, linuxX64MemoryRootLiveCountOffset, 0},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBytesOffsetV1, actorChildExtent},
		{actorChildLedger, runtimeabi.MemoryActorChildHeaderChargedBlocksOffsetV1, 0},
	} {
		c.accountCounterV1(counter.base, counter.offset, counter.value, add)
	}
}

func (c actorChildExternalEmitterV1) updatePeakAfterMapV1() {
	e := c.e
	e.MovRdiFromRbpDisp(actorChildDomainSlot)
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBytesOffset)
	e.MovRdxFromRdiDisp(linuxX64MemoryDomainPeakLiveBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	notPeak := emitAllocateJbeRel32(e)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainPeakLiveBytesOffset)
	patchMemoryRuntimeJump(e, notPeak, len(e.Buf))
}

func (c actorChildExternalEmitterV1) accountCounterV1(
	baseLocal, offset, valueLocal int32,
	add bool,
) {
	e := c.e
	e.MovRdiFromRbpDisp(baseLocal)
	e.MovRaxFromRdiDisp(offset)
	if valueLocal == 0 {
		e.MovEdxImm32(1)
	} else {
		emitDomainMovRdxFromRbp(e, valueLocal)
	}
	if add {
		e.AddRaxRdx()
	} else {
		e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
		enough := e.JaeRel32()
		c.fatalV1()
		patchMemoryRuntimeJump(e, enough, len(e.Buf))
		e.Emit(0x48, 0x29, 0xd0) // sub rax,rdx
	}
	e.MovMem64RdiDispRax(offset)
}
