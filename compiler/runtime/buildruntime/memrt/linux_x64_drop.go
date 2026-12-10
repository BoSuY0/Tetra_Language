package memrt

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	dropLocalPointer int32 = -8 * (iota + 1)
	dropLocalToken
	dropLocalDomain
	dropLocalRoot
	dropLocalMetadata
	dropLocalPageMap
	dropLocalNode
	dropLocalErrno
	dropLocalPayload
	dropLocalUsable
	dropLocalSpanBlockTable
	dropLocalSpanBlockRecord
	dropLocalSpanBlockSize
	dropLocalSpanStride
	dropLocalSpanBlockCount
	dropLocalSpanMapping
	dropLocalSpanCursor
	dropLocalSpanEnd
	dropLocalRemoteArena
	dropLocalOwnerTLS
	dropLocalCurrentTLS
	dropLocalRemoteLane
	dropLocalRemoteLogical
	dropLocalSpanClassIndex
	dropLocalSpanCacheShard
	dropLocalRequested
	dropLocalAuthority
	// Domain, authority and remote-route scratch owned by the maintenance lane.
	dropLocalDomainArena
	dropLocalAuthorityArena
	dropLocalDomainSlot
	dropLocalAuthoritySlot
	dropLocalDomainOrdinal
	dropLocalDomainPage
	dropLocalOwnerRouteHandle
	dropLocalRemoteRoute
	dropLocalRemoteShard
	dropLocalRemotePreviousTail
	dropLocalRemoteOwnerTLS
	dropLocalDomainOperationAcquired
	dropLocalSpanReader
	dropFrameBytes = 352
)

type memoryRuntimeDropEmitter struct {
	e            *x64.Emitter
	relocs       *[]tobj.Reloc
	fatalOffsets map[string]uint32
	hosted       bool
}

func buildLinuxX64DirectDropCandidateObject() (*tobj.Object, error) {
	obj, err := buildLinuxX64DirectAllocationCandidateObject()
	if err != nil {
		return nil, err
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Data = append([]byte(nil), obj.Data...)
	fatalOffsets := appendMemoryRuntimeFatalMessages(&obj.Data)
	ctx := memoryRuntimeDropEmitter{
		e: emitter, relocs: &obj.Relocs, fatalOffsets: fatalOffsets,
	}
	for _, name := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(name)
		if !ok || contract.ParamSlots != 4 || contract.ReturnSlots != 1 {
			return nil, fmt.Errorf("memory runtime v2 drop contract changed")
		}
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name:              contract.Name,
			Section:           tobj.SymbolSectionCodeV1,
			Offset:            uint32(len(emitter.Buf)),
			HasSignature:      true,
			ParamSlots:        contract.ParamSlots,
			ReturnSlots:       contract.ReturnSlots,
			HasContractDigest: true,
			ContractDigest:    contract.Digest,
		})
		rootRelocAt := emitMemoryRuntimeDirectDropV2(
			ctx,
			name == runtimeabi.MemoryRuntimeDropFinishV2Symbol,
			false,
			false,
		)
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32,
			At:   uint32(rootRelocAt),
		})
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func (b memoryProviderBuilder) addDropCandidate(
	obj *tobj.Object,
	spanEnabled bool,
	remoteEnabled bool,
) (*tobj.Object, error) {
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	obj.Data = append([]byte(nil), obj.Data...)
	fatalOffsets := appendMemoryRuntimeFatalMessages(&obj.Data)
	ctx := memoryRuntimeDropEmitter{
		e: emitter, relocs: &obj.Relocs, fatalOffsets: fatalOffsets, hosted: b.hosted,
	}
	for _, name := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(name)
		if !ok || contract.ParamSlots != 4 || contract.ReturnSlots != 1 {
			return nil, fmt.Errorf("memory runtime v2 drop contract changed")
		}
		obj.Symbols = append(obj.Symbols, tobj.Symbol{
			Name: name, Offset: uint32(len(emitter.Buf)), HasSignature: true,
			Section:    tobj.SymbolSectionCodeV1,
			ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
		})
		rootRelocAt := emitMemoryRuntimeDirectDropV2(
			ctx,
			name == runtimeabi.MemoryRuntimeDropFinishV2Symbol,
			spanEnabled,
			remoteEnabled,
		)
		obj.Relocs = append(obj.Relocs, tobj.Reloc{
			Kind: tobj.RelocDataDisp32, At: uint32(rootRelocAt),
		})
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func appendMemoryRuntimeFatalMessages(data *[]byte) map[string]uint32 {
	offsets := make(map[string]uint32)
	for _, diagnostic := range runtimeabi.MemoryRuntimeV2FatalDiagnostics() {
		message, ok := runtimeabi.MemoryRuntimeV2FatalMessage(diagnostic.Code)
		if !ok {
			panic("memory runtime fatal registry is internally inconsistent")
		}
		offsets[diagnostic.Code] = uint32(len(*data))
		*data = append(*data, message...)
	}
	return offsets
}

func emitMemoryRuntimeDirectDropV2(
	ctx memoryRuntimeDropEmitter,
	finish bool,
	spanEnabled bool,
	remoteEnabled bool,
) int {
	e := ctx.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(dropFrameBytes)
	e.MovMem64RbpDispRdi(dropLocalPointer)
	e.MovMem64RbpDispRsi(dropLocalToken)
	e.MovMem64RbpDispRdx(dropLocalDomain)
	e.MovMem64RbpDispRcx(dropLocalAuthority)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
	e.MovMem64RbpDispRax(dropLocalSpanReader)
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(dropLocalRoot)
	// The hidden lifecycle control is acquired before the inputs are judged.
	emitWorkerRequireActiveLifecycle(e, dropLocalRoot, false, false, ctx.relocs)
	emitDropValidateIdentityPair(ctx)
	var alreadyAdmitted int
	if spanEnabled && remoteEnabled {
		alreadyAdmitted = emitTryDropSpanReader(e)
	}
	writerAt := len(e.Buf)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(dropLocalSpanReader)
	emitWorkerAcquireRegistryLock(e, dropLocalRoot)
	emitWorkerRequireActiveLifecycle(e, dropLocalRoot, true, false, nil)
	if spanEnabled && remoteEnabled {
		patchMemoryRuntimeJump(e, alreadyAdmitted, len(e.Buf))
	}
	emitDropValidateExpectedAuthority(ctx)
	// A failed close leaves an already-live allocation ACTIVE while its
	// domain is CLOSING. Both halves of the drop pair must still pin that
	// domain so the allocation can be released and a close retry can finish.
	emitDropAcquireDomainOperation(ctx, true)
	emitDropLookupMetadata(ctx)
	if spanEnabled {
		emitDropSpanAware(ctx, finish, remoteEnabled, writerAt)
	} else {
		emitDropValidateMetadata(ctx, finish, remoteEnabled)
		if finish {
			emitDropFinishCommit(ctx, false)
		} else {
			emitDropBeginCommit(ctx, remoteEnabled)
		}
	}
	return rootRelocAt
}

func emitTryDropSpanReader(e *x64.Emitter) int {
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.CmpRaxRdx()
	childDomain := e.JnzRel32()
	writerPresent := emitTryRegistryReader(e, dropLocalRoot)
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	notActive := e.JnzRel32()
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(dropLocalSpanReader)
	ready := e.JmpRel32()
	patchMemoryRuntimeJump(e, notActive, len(e.Buf))
	emitReleaseRegistryReader(e, dropLocalRoot)
	patchMemoryRuntimeJump(e, childDomain, len(e.Buf))
	patchMemoryRuntimeJump(e, writerPresent, len(e.Buf))
	return ready
}

func emitDropReleaseAdmission(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(dropLocalSpanReader)
	e.TestRaxRax()
	writer := e.JzRel32()
	emitReleaseRegistryReader(e, dropLocalRoot)
	done := e.JmpRel32()
	patchMemoryRuntimeJump(e, writer, len(e.Buf))
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	patchMemoryRuntimeJump(e, done, len(e.Buf))
}

// emitDropValidateExpectedAuthority proves the caller's (expected_domain,
// expected_authority) pair names one ACTIVE allocator authority before any
// page-map or metadata access: the authority ordinal selects the arena slot,
// the slot must be ACTIVE, bound to the expected domain, and carry the
// authority generation. Its issuer epoch, provider, ABI, flags and full digest
// must also match before metadata access. Every mismatch is fatal MEMRT2015.
func emitDropValidateExpectedAuthority(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	var fatalAt []int
	e.MovRaxFromRbpDisp(dropLocalDomain)
	e.TestRaxRax()
	fatalAt = append(fatalAt, e.JzRel32())
	emitWorkerMovRdxFromRbpDisp(e, dropLocalAuthority)
	e.Emit(0x89, 0xd0) // mov eax, edx: authority ordinal plus one
	e.TestEaxEax()
	fatalAt = append(fatalAt, e.JzRel32())
	e.SubEaxImm32(1)
	e.CmpEaxImm32(int32(linuxX64MemoryDomainSlotCount))
	e.Emit(0x0f, 0x83, 0, 0, 0, 0) // jae fatal
	fatalAt = append(fatalAt, len(e.Buf)-4)
	e.Emit(0x89, 0xc0) // mov eax, eax
	e.ShlRaxImm8(6)
	e.MovRdiFromRbpDisp(dropLocalRoot)
	e.Emit(0x48, 0x3b, 0x97) // cmp rdx, [rdi+process_allocator_authority]
	emitWorkerUint32(e, int(linuxX64MemoryRootProcessAllocatorAuthorityOffset))
	arenaAt := e.JnzRel32()
	// The process authority record is embedded in the root; arena ordinal 0
	// belongs to the first child domain of a later generation.
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	recordAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.Emit(0x48, 0x8b, 0x8f) // mov rcx, [rdi+allocator_authority_arena]
	emitWorkerUint32(e, int(linuxX64MemoryRootAllocatorAuthorityArenaOffset))
	e.Emit(0x48, 0x01, 0xc1) // add rcx, rax
	e.MovRdiRcx()
	patchMemoryRuntimeJump(e, recordAt, len(e.Buf))
	e.MovEaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryAllocatorAuthorityStateActive))
	fatalAt = append(fatalAt, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalDomain)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	fatalAt = append(fatalAt, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	emitWorkerMovRdxFromRbpDisp(e, dropLocalAuthority)
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0x39, 0xd0)       // cmp rax, rdx
	fatalAt = append(fatalAt, e.JnzRel32())
	fatalAt = append(fatalAt,
		emitAllocatorAuthorityIdentityChecks(e, dropLocalRoot, dropLocalAuthority)...)
	okAt := e.JmpRel32()
	for _, at := range fatalAt {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	emitDropFatal(ctx, "MEMRT2015")
	patchMemoryRuntimeJump(e, okAt, len(e.Buf))
}

// emitDropAcquireDomainOperation pins the caller's child domain for the whole
// call so a concurrent close cannot retire the slot while this drop still
// reads its counters. The process root domain owns no arena slot and therefore
// takes no pin; emitDropReleaseDomainOperation is then a no-op. A drop_finish
// may pin a CLOSING domain because its matching drop_begin already did.
func emitDropAcquireDomainOperation(ctx memoryRuntimeDropEmitter, allowClosing bool) {
	e := ctx.e
	// The process root domain keeps no operation pin, so the release counter
	// must start at zero before the handle is classified: the frame is never
	// zeroed and a stale word would release a pin this call never took.
	e.XorEaxEax()
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:       dropLocalDomain,
		root:         dropLocalRoot,
		arena:        dropLocalDomainArena,
		slot:         dropLocalDomainSlot,
		ordinal:      dropLocalDomainOrdinal,
		allowClosing: allowClosing,
	})
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	lockClearAt := e.JgeRel32()
	emitDomainLockedReturn(
		e, dropLocalRoot, 0, runtimeabi.MemoryRuntimeV2StatusBusy,
	)
	patchMemoryRuntimeJump(e, lockClearAt, len(e.Buf))
	emitDomainMovRdxImm64(e, math.MaxInt64)
	e.Emit(0x48, 0x39, 0xd0)
	pinsAt := emitWorkerJbRel32(e)
	emitDomainLockedReturn(
		e, dropLocalRoot, 0, runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, pinsAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitDropValidateIdentityPair(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalPointer)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	e.Emit(0x48, 0x09, 0xd1) // or rcx, rdx
	e.TestRcxRcx()
	nonemptyAt := e.JnzRel32()
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	patchMemoryRuntimeJump(e, nonemptyAt, len(e.Buf))
	e.TestRaxRax()
	pointerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, pointerAt, len(e.Buf))
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	tokenAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, tokenAt, len(e.Buf))
	e.Emit(0x89, 0xd0) // mov eax, edx
	e.TestEaxEax()
	generationAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xd0)       // mov rax, rdx
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32
	e.TestRaxRax()
	epochAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2003")
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
}

func emitDropLookupMetadata(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapArenaOffset)
	e.TestRaxRax()
	pageMapAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2001")
	patchMemoryRuntimeJump(e, pageMapAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalPageMap)
	emitDropPageMapNode(ctx, dropLocalPageMap, 36)
	emitDropPageMapNode(ctx, dropLocalNode, 24)
	emitDropPageMapLeaf(ctx, dropLocalNode)
}

func emitDropPageMapNode(
	ctx memoryRuntimeDropEmitter,
	baseLocal int32,
	shift byte,
) {
	e := ctx.e
	emitDropPageMapEntryAddress(e, baseLocal, shift)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	nodeAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2001")
	patchMemoryRuntimeJump(e, nodeAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalNode)
	emitDropValidatePageMapNode(ctx)
}

func emitDropValidatePageMapNode(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalNode)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalPageMap)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.CmpRaxImm32(linuxX64MemoryPageMapNodeBytes)
	notRootAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, notRootAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x7f, 0, 0)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootPageMapNodeCountOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	nodeCountAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nodeCountAt, len(e.Buf))
	e.Emit(0x48, 0x81, 0xfa)
	emitWorkerUint32(e, linuxX64MemoryPageMapNodeCount)
	nodeBoundAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, nodeBoundAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe2, byte(linuxX64MemoryPageMapNodeShift))
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
}

func emitDropPageMapLeaf(ctx memoryRuntimeDropEmitter, baseLocal int32) {
	e := ctx.e
	emitDropPageMapEntryAddress(e, baseLocal, 12)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	metadataAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2001")
	patchMemoryRuntimeJump(e, metadataAt, len(e.Buf))
	e.MovMem64RbpDispRax(dropLocalMetadata)
}

func emitDropPageMapEntryAddress(
	e *x64.Emitter,
	baseLocal int32,
	shift byte,
) {
	e.MovRaxFromRbpDisp(dropLocalPointer)
	e.Emit(0x48, 0xc1, 0xe8, shift)
	e.Emit(0x48, 0x25, 0xff, 0x0f, 0, 0)
	e.ShlRaxImm8(3)
	emitWorkerMovRdxFromRbpDisp(e, baseLocal)
	e.AddRaxRdx()
}

func emitDropValidateMetadata(
	ctx memoryRuntimeDropEmitter,
	finish bool,
	remoteEnabled bool,
) {
	e := ctx.e
	emitDropValidateMetadataPointer(ctx)
	emitDropValidateDirectShape(ctx)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalPointer)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	pointerAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2002")
	patchMemoryRuntimeJump(e, pointerAt, len(e.Buf))
	emitDropValidateToken(ctx)
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectDomainOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalDomain)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	domainAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, domainAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.MovEdxEax()
	want := linuxX64MemoryDirectStateLive
	if finish {
		want = linuxX64MemoryDirectStateDropping
	}
	e.CmpEdxImm32(int32(want))
	statePatches := []int{e.JzRel32()}
	// A foreign drop_begin publishes DROPPING|REMOTE_LEASED; the matching
	// drop_finish must still recognize its own allocation.
	if finish && remoteEnabled {
		e.CmpEdxImm32(int32(want | linuxX64MemoryDirectStateRemoteLeased))
		statePatches = append(statePatches, e.JzRel32())
	}
	emitDropFatal(ctx, "MEMRT2006")
	for _, stateAt := range statePatches {
		patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	}
}

func emitDropValidateDirectShape(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.TestRaxRax()
	payloadAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, payloadAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0, 0xff, 0x0f, 0, 0)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.WorkerSpanHeapV2SpanMaxBytes))
	directAt := emitAllocateJaRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, directAt, len(e.Buf))
	// The remote lane credits and rolls back the logical reservation before
	// the local finish path runs, so the requested size must be resolved here.
	e.MovMem64RbpDispRax(dropLocalRequested)
	emitDropMovRdxImm64(e, uint64(math.MaxInt64)-15)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	boundedAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.AddRaxImm32(15)
	e.Emit(0x48, 0x83, 0xe0, 0xf0)
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	usableAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, usableAt, len(e.Buf))
	e.MovRaxRcx()
	e.AddRaxImm32((1 << linuxX64MemoryPageShift) - 1)
	e.Emit(0x48, 0xc1, 0xe8, byte(linuxX64MemoryPageShift))
	e.CmpRaxImm32(linuxX64MemoryPageMapMaxExtentPages)
	pageBoundAt := emitAllocateJbeRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, pageBoundAt, len(e.Buf))
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.TestRaxRax()
	workerAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, workerAt, len(e.Buf))
}

func emitDropValidateMetadataPointer(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDirectMetadataOffset)
	e.Emit(0x48, 0x85, 0xd2)
	arenaAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, arenaAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	startAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, startAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.Emit(0x48, 0xf7, 0xc0, 0x3f, 0, 0, 0)
	alignedAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.Emit(0x48, 0x89, 0xc1) // mov rcx, rax
	emitWorkerLoadRootToRdi(e, dropLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.Emit(0x48, 0xc1, 0xe2, byte(linuxX64MemoryDirectMetadataSlotShift))
	e.Emit(0x48, 0x39, 0xd1) // cmp rcx, rdx
	endAt := emitWorkerJbRel32(e)
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, endAt, len(e.Buf))
}

func emitDropValidateToken(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectTokenOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalToken)
	e.Emit(0x48, 0x89, 0xc1)       // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	e.Emit(0x49, 0x89, 0xd0)       // mov r8, rdx
	e.Emit(0x49, 0xc1, 0xe8, 0x20) // shr r8, 32
	e.Emit(0x4c, 0x39, 0xc1)       // cmp rcx, r8
	epochAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2004")
	patchMemoryRuntimeJump(e, epochAt, len(e.Buf))
	e.Emit(0x39, 0xd0) // cmp eax, edx
	generationAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2005")
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.Emit(0x48, 0x39, 0xc8) // cmp rax, rcx
	controlAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, controlAt, len(e.Buf))
}

func emitDropBeginCommit(ctx memoryRuntimeDropEmitter, remoteEnabled bool) {
	e := ctx.e
	emitDropLoadCurrentTLSForTelemetry(ctx)
	if remoteEnabled {
		emitDropBeginRemoteOrContinue(ctx, false)
	}
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan))
	spanAt := e.JzRel32()
	emitTelemetryDirectDropBegin(e)
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateDropping))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitDropFinishCommit(ctx memoryRuntimeDropEmitter, cacheEnabled bool) {
	emitDropLoadCurrentTLSForTelemetry(ctx)
	if cacheEnabled {
		emitDropFinishCachedDirect(ctx)
		return
	}
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovMem64RbpDispRax(dropLocalPayload)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.MovMem64RbpDispRax(dropLocalUsable)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
	e.MovMem64RbpDispRax(dropLocalSpanBlockSize)
	e.MovMem64RbpDispRax(dropLocalRequested)
	e.MovRaxFromRbpDisp(dropLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(dropLocalUsable)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	e.MovRaxFromRbpDisp(dropLocalMetadata)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateFree))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	emitDropDebitOwnerLive(ctx)
	emitTelemetryDirectDropComplete(e, false)
	emitDropDebitCurrentDomain(ctx, false)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
	emitDropReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
}

func emitDropDebitCurrentDomain(ctx memoryRuntimeDropEmitter, span bool) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomain)
	emitDomainMovRdxImm64(e, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.Emit(0x48, 0x39, 0xd0)
	processAt := e.JzRel32()
	// The child slot is already resolved and pinned by
	// emitDropAcquireDomainOperation. Re-resolving it here would clobber the
	// remote lane's arena and owner locals, which the caching and queue paths
	// still hold.
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	emitDropSubDomainCounter(
		ctx, linuxX64MemoryDomainRequestedBytesOffset, dropLocalRequested,
	)
	usableLocal := dropLocalUsable
	if span {
		usableLocal = dropLocalSpanBlockSize
	}
	emitDropSubDomainCounter(
		ctx, linuxX64MemoryDomainUsableBytesOffset, usableLocal,
	)
	emitDropSubDomainCounter(
		ctx, linuxX64MemoryDomainLiveBytesOffset, usableLocal,
	)
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainLiveBlocksOffset)
	e.TestRaxRax()
	liveAt := e.JnzRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, liveAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xe8, 0x01)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainLiveBlocksOffset)
	patchMemoryRuntimeJump(e, processAt, len(e.Buf))
}

func emitDropSubDomainCounter(
	ctx memoryRuntimeDropEmitter,
	offset int32,
	valueLocal int32,
) {
	e := ctx.e
	e.Emit(0x49, 0x89, 0xf8) // mov r8, rdi
	e.MovRaxFromRdiDisp(offset)
	emitWorkerMovRdxFromRbpDisp(e, valueLocal)
	e.Emit(0x48, 0x39, 0xd0)
	enoughAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x4c, 0x89, 0xc7) // mov rdi, r8
	e.MovMem64RdiDispRax(offset)
}

func emitDropLoadCurrentTLSForTelemetry(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	emitWorkerReadBinding(e, dropLocalRoot, dropLocalCurrentTLS, ctx.hosted)
	currentFSAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitDropReleaseAdmission(e)
	emitWorkerPackedOSError(e, dropLocalErrno, false)
	patchMemoryRuntimeJump(e, currentFSAt, len(e.Buf))
	emitDropValidateRemoteCurrent(ctx)
}

func emitDropReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	e.Leave()
	e.Ret()
}

func emitDropFatal(ctx memoryRuntimeDropEmitter, code string) {
	e := ctx.e
	offset, ok := ctx.fatalOffsets[code]
	if !ok {
		panic("unknown memory runtime fatal code " + code)
	}
	message, ok := runtimeabi.MemoryRuntimeV2FatalMessage(code)
	if !ok {
		panic("unknown memory runtime fatal message " + code)
	}
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalRawWriteFD))
	relocAt := e.LeaRsiRipDisp()
	*ctx.relocs = append(*ctx.relocs, tobj.Reloc{
		Kind:   tobj.RelocDataDisp32,
		At:     uint32(relocAt),
		Addend: offset,
	})
	e.MovEdxImm32(uint32(len(message)))
	e.MovEaxImm32(linuxSysWrite)
	e.Syscall()
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
	e.MovEaxImm32(linuxSysExitGroup)
	e.Syscall()
	e.Emit(0x0f, 0x0b)
}

func emitDropMovRdxImm64(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xba)
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}
