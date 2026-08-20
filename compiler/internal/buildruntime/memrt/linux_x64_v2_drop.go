package memrt

import (
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	dropLocalPointer int32 = -8 * (iota + 1)
	dropLocalToken
	dropLocalDomain
	dropLocalAuthority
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
	dropLocalOwnerRouteHandle
	dropLocalCurrentTLS
	dropLocalRemoteLane
	dropLocalRemoteLogical
	dropLocalSpanClassIndex
	dropLocalSpanCacheShard
	dropLocalRequested
	dropLocalDomainArena
	dropLocalAuthorityArena
	dropLocalDomainSlot
	dropLocalAuthoritySlot
	dropLocalDomainOrdinal
	dropLocalDomainPage
	dropLocalDomainOperationAcquired
	dropLocalRemoteRoute
	dropLocalRemoteShard
	dropLocalRemotePreviousTail
	dropLocalRemoteOwnerTLS
	dropLocalCacheBytesNew
	dropLocalCacheMappingsNew
	dropLocalCacheShardBytesNew
	dropFrameBytes = 352
)

type memoryRuntimeDropEmitter struct {
	e            *x64.Emitter
	relocs       *[]tobj.Reloc
	fatalOffsets map[string]uint32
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

func addLinuxX64DropCandidate(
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
			Name: name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(emitter.Buf)), HasSignature: true,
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
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(dropLocalRoot)
	emitWorkerRequireActiveLifecycle(e, dropLocalRoot, false, false)
	emitDropValidateIdentityPair(ctx)
	emitWorkerAcquireRegistryLock(e, dropLocalRoot)
	emitWorkerRequireActiveLifecycle(e, dropLocalRoot, true, false)
	emitDropResolveExpectedBinding(e, finish)
	emitDropLookupMetadata(ctx)
	if spanEnabled {
		emitDropSpanAware(ctx, finish, remoteEnabled)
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

func emitDropResolveExpectedBinding(e *x64.Emitter, allowClosing bool) {
	emitDomainLoadArenas(
		e,
		dropLocalRoot,
		dropLocalDomainArena,
		dropLocalAuthorityArena,
		false,
	)
	emitDomainResolveOpenHandle(e, domainHandleLocals{
		handle:         dropLocalDomain,
		authority:      dropLocalAuthority,
		root:           dropLocalRoot,
		arena:          dropLocalDomainArena,
		authorityArena: dropLocalAuthorityArena,
		slot:           dropLocalDomainSlot,
		authoritySlot:  dropLocalAuthoritySlot,
		ordinal:        dropLocalDomainOrdinal,
		page:           dropLocalDomainPage,
		allowClosing:   allowClosing,
	})
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDomainOperationPinsOffset)
	e.TestRaxRax()
	lockClearAt := e.JgeRel32()
	emitDomainLockedReturn(
		e, dropLocalRoot, false,
		runtimeabi.MemoryRuntimeV2StatusBusy,
	)
	patchMemoryRuntimeJump(e, lockClearAt, len(e.Buf))
	emitDomainMovRdxImm64(e, math.MaxInt64)
	e.Emit(0x48, 0x39, 0xd0)
	pinsAt := emitWorkerJbRel32(e)
	emitDomainLockedReturn(
		e, dropLocalRoot, false,
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted,
	)
	patchMemoryRuntimeJump(e, pinsAt, len(e.Buf))
	e.AddRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryDomainOperationPinsOffset)
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
}

func emitDropReleaseDomainOperation(ctx memoryRuntimeDropEmitter) {
	e := ctx.e
	e.MovRaxFromRbpDisp(dropLocalDomainOperationAcquired)
	e.TestRaxRax()
	doneAt := e.JzRel32()
	e.MovR9Rax()
	e.XorEaxEax()
	e.MovMem64RbpDispRax(dropLocalDomainOperationAcquired)
	e.MovRaxFromRbpDisp(dropLocalDomainSlot)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryDomainOperationPinsOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.Emit(0x4c, 0x39, 0xc8) // cmp rax, release count
	enoughAt := e.JaeRel32()
	emitDropFatal(ctx, "MEMRT2008")
	patchMemoryRuntimeJump(e, enoughAt, len(e.Buf))
	e.MovR8Rax()
	e.Emit(0x4d, 0x29, 0xc8) // sub r8, r9
	e.LockCmpxchgMem64RdiPtrR8()
	releasedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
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
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectAuthorityOffset)
	emitWorkerMovRdxFromRbpDisp(e, dropLocalAuthority)
	e.Emit(0x48, 0x39, 0xd0)
	authorityAt := e.JzRel32()
	emitDropFatal(ctx, "MEMRT2007")
	patchMemoryRuntimeJump(e, authorityAt, len(e.Buf))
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
		ctx, linuxX64MemoryDomainLiveBytesOffset, dropLocalRequested,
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
	emitWorkerArchGetFS(e, dropLocalCurrentTLS)
	currentFSAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(dropLocalErrno)
	emitDropReleaseDomainOperation(ctx)
	emitWorkerReleaseRegistryLock(e, dropLocalRoot)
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
