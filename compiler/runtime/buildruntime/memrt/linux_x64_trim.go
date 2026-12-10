package memrt

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const linuxX64MemoryTrimV1ReserveBytes = 48

func buildLinuxX64TrimCandidateObject() (*tobj.Object, error) {
	return (memoryProviderBuilder{}).buildTrimCandidateObject()
}

func (b memoryProviderBuilder) buildTrimCandidateObject() (*tobj.Object, error) {
	obj, err := b.buildRemoteCandidateObject()
	if err != nil {
		return nil, err
	}
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeTrimV2Symbol,
	)
	if !ok || contract.ParamSlots != 0 || contract.ReturnSlots != 1 {
		return nil, fmt.Errorf("memory runtime v2 trim contract changed")
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name: contract.Name, Offset: uint32(len(emitter.Buf)),
		Section:      tobj.SymbolSectionCodeV1,
		HasSignature: true, ParamSlots: contract.ParamSlots,
		ReturnSlots: contract.ReturnSlots, HasContractDigest: true,
		ContractDigest: contract.Digest,
	})
	obj.Relocs = append(obj.Relocs, emitMemoryRuntimeTrimV2(emitter, b.hosted)...)
	if err := patchLinuxX64TrimV1Bridge(
		emitter,
		obj.Symbols,
		int(obj.Symbols[len(obj.Symbols)-1].Offset),
	); err != nil {
		return nil, err
	}
	obj.Code = emitter.Buf
	return obj, nil
}

func patchLinuxX64TrimV1Bridge(
	e *x64.Emitter,
	symbols []tobj.Symbol,
	v2Offset int,
) error {
	v1Offset := -1
	for _, symbol := range symbols {
		if symbol.Name == runtimeabi.MemoryBackendTrimSymbol {
			v1Offset = int(symbol.Offset)
			break
		}
	}
	if v1Offset < 0 {
		return fmt.Errorf("memory runtime v1 trim symbol missing")
	}
	bridge := &x64.Emitter{}
	callAt := bridge.CallRel32()
	bridge.TestRaxRax()
	okAt := bridge.JzRel32()
	bridge.MovEdxEax()
	bridge.CmpEdxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOSError))
	osErrorAt := bridge.JzRel32()
	bridge.Emit(0x48, 0xc7, 0xc0, 0xfb, 0xff, 0xff, 0xff)
	bridge.Ret()
	patchMemoryRuntimeJump(bridge, osErrorAt, len(bridge.Buf))
	bridge.Emit(0x48, 0xc1, 0xe8, 0x20)
	bridge.NegEax()
	bridge.Emit(0x48, 0x98)
	bridge.Ret()
	patchMemoryRuntimeJump(bridge, okAt, len(bridge.Buf))
	bridge.Ret()
	if len(bridge.Buf) > linuxX64MemoryTrimV1ReserveBytes {
		return fmt.Errorf("memory runtime v1 trim bridge exceeds reserve")
	}
	copy(e.Buf[v1Offset:v1Offset+linuxX64MemoryTrimV1ReserveBytes], bridge.Buf)
	bridgeEnd := v1Offset + linuxX64MemoryTrimV1ReserveBytes
	for index := v1Offset + len(bridge.Buf); index < bridgeEnd; index++ {
		e.Buf[index] = 0x90
	}
	return x64.PatchRel32(e.Buf, v1Offset+callAt, v2Offset)
}

func emitMemoryRuntimeTrimV2(e *x64.Emitter, hosted bool) []tobj.Reloc {
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(allocateFrameBytes)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalSpanReader)
	relocs := []tobj.Reloc{{
		Kind: tobj.RelocDataDisp32, At: uint32(emitLinuxX64MemoryRootAddress(e)),
	}}
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(allocateLocalRoot)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, false, false, &relocs)
	emitWorkerAcquireRegistryLock(e, allocateLocalRoot)
	emitWorkerRequireActiveLifecycle(e, allocateLocalRoot, true, false, nil)
	emitTrimLoadArenasLocked(e)
	emitTrimResolveCurrentWorkerLocked(e, hosted)
	emitTrimDrainAllWorkersLocked(e, &relocs)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteCountOffset)
	e.TestRaxRax()
	remoteEmptyAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, remoteEmptyAt, len(e.Buf))
	emitTrimUnmapCachedMetadataLocked(e)
	emitTrimClearEvictedLeavesLocked(e)
	emitTrimZeroShardCachesLocked(e)
	emitWorkerReleaseRegistryLock(e, allocateLocalRoot)
	emitAllocateReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)
	return relocs
}

func emitTrimLoadArenasLocked(e *x64.Emitter) {
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	for _, field := range []struct {
		offset int32
		local  int32
	}{
		{linuxX64MemoryRootWorkerArenaOffset, allocateLocalSpanBlockSlot},
		{linuxX64MemoryRootRemoteArenaOffset, allocateLocalRemoteArena},
		{linuxX64MemoryRootPageMapArenaOffset, allocateLocalPageMapArena},
		{linuxX64MemoryRootDirectMetadataOffset, allocateLocalMetadataArena},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		e.MovMem64RbpDispRax(field.local)
	}
}

// emitTrimResolveCurrentWorkerLocked records the calling worker's slot, or
// zero when the caller holds no memrt binding.
//
// Trim reports its released bytes in the caller's worker scope. The final
// process trim runs after every worker has detached and a foreign thread
// carries a foreign FS, so the base is authenticated against the worker arena
// and against the slot's own self pointer and control word before it is kept.
// A caller that fails any of those checks simply has no worker scope.
func emitTrimResolveCurrentWorkerLocked(e *x64.Emitter, hosted bool) {
	foreign := make([]int, 0, 8)
	emitWorkerReadBinding(e, allocateLocalRoot, allocateLocalWorkerTLS, hosted)
	foreign = append(foreign, e.JlRel32())
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	foreign = append(foreign, e.JzRel32())
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	foreign = append(foreign, emitWorkerJbRel32(e))
	e.Emit(0x48, 0x29, 0xd0) // sub rax, rdx
	e.CmpRaxImm32(linuxX64MemoryWorkerArenaBytes)
	insideAt := emitWorkerJbRel32(e)
	foreign = append(foreign, e.JmpRel32())
	patchMemoryRuntimeJump(e, insideAt, len(e.Buf))
	e.Emit(0x48, 0xf7, 0xc0)
	emitWorkerUint32(e, linuxX64MemoryWorkerSlotBytes-1)
	foreign = append(foreign, e.JnzRel32())
	e.MovRaxFromRbpDisp(allocateLocalWorkerTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalWorkerTLS)
	e.Emit(0x48, 0x39, 0xd0)
	foreign = append(foreign, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	foreign = append(foreign, e.JnzRel32())
	boundAt := e.JmpRel32()
	foreignAt := len(e.Buf)
	for _, at := range foreign {
		patchMemoryRuntimeJump(e, at, foreignAt)
	}
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalWorkerTLS)
	patchMemoryRuntimeJump(e, boundAt, len(e.Buf))
}

// emitTrimDrainAllWorkersLocked reclaims every open route's remote work.
//
// The trim contract is `quiesce_workers+drain_remote+unmap_caches`, and the
// caller holds the registry lock, so this is the process-wide counterpart of
// the owner's own maintenance call. The sweep is route-driven: routes live in
// the remote arena, while a detached worker's slot must never be read again,
// and a detached route is REVOKED with its work already proven zero. Each
// route is drained in whole quanta until it stops making progress; a route
// that still holds work afterwards leaves the process remote counter nonzero
// and the caller reports it.
func emitTrimDrainAllWorkersLocked(e *x64.Emitter, relocs *[]tobj.Reloc) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteArena)
	e.TestRaxRax()
	noRemoteAt := e.JzRel32()
	e.MovEaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalRequested)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.CmpRaxImm32(linuxX64MemoryRemoteRouteCount)
	doneAt := emitAllocateJaRel32(e)
	routeAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteArena)
	e.AddRaxRdx()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRoutePendingCountOffset)
	e.TestRaxRax()
	emptyAt := e.JzRel32()
	emitTrimDrainRouteLocked(e, relocs, allocateLocalRequested)
	e.Emit(0x89, 0xd2) // mov edx, edx (drained item count)
	e.Emit(0x85, 0xd2) // test edx, edx
	retryAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, retryAt, routeAt)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalRequested)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalRequested)
	nextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nextAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	patchMemoryRuntimeJump(e, noRemoteAt, len(e.Buf))
}

func emitTrimUnmapCachedMetadataLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalMetadataArena)
	e.TestRaxRax()
	noMetadataAt := e.JzRel32()
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataCursor)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataEnd)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanMetadataEnd)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JaeRel32()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataKindMask))
	e.MovMem64RbpDispRdx(allocateLocalAuthority)
	e.Emit(0x25)
	emitWorkerUint32(e, int(linuxX64MemoryMetadataStateMask))
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateDecommitted))
	directAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemorySpanStateDecommitted))
	nextStateAt := e.JnzRel32()
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.CmpEaxImm32(int32(linuxX64MemoryMetadataKindSpan))
	nextKindAt := e.JnzRel32()
	cacheAt := len(e.Buf)
	patchMemoryRuntimeJump(e, directAt, cacheAt)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectPayloadOffset)
	e.MovMem64RbpDispRax(allocateLocalPayload)
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectUsableBytesOffset)
	e.MovMem64RbpDispRax(allocateLocalUsable)
	e.MovMem64RbpDispRax(allocateLocalRemoteMapping)
	// A direct row is exactly its own mapping, so usable_bytes is its length.
	// A span row is not: usable_bytes holds the block count and the length of
	// the whole span mapping lives in mapping_bytes. Releasing a cached span
	// must unmap and report the span, never one block's worth of bytes.
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.TestRaxRax()
	directMappingAt := e.JzRel32()
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectMappingBytesOffset)
	e.MovMem64RbpDispRax(allocateLocalRemoteMapping)
	patchMemoryRuntimeJump(e, directMappingAt, len(e.Buf))
	emitTrimPrepareCacheRemovalLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalPayload)
	e.MovRdiRax()
	e.MovRaxFromRbpDisp(allocateLocalRemoteMapping)
	e.MovRsiRax()
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmappedAt := e.JgeRel32()
	e.NegEax()
	e.MovMem32RbpDispEax(allocateLocalErrno)
	emitAllocateLockedOSError(e)
	patchMemoryRuntimeJump(e, unmappedAt, len(e.Buf))
	emitTrimCommitCacheRemovalLocked(e)
	emitTelemetryTrimRelease(e)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	e.ShlRaxImm8(32)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalAuthority)
	e.Emit(0x48, 0x85, 0xd2)
	directStateAt := e.JzRel32()
	e.Emit(0x48, 0x0d)
	emitWorkerUint32(
		e,
		int(linuxX64MemoryMetadataKindSpan|linuxX64MemorySpanStateEvicted),
	)
	stateReadyAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, directStateAt, len(e.Buf))
	e.Emit(0x48, 0x83, 0xc8, byte(linuxX64MemoryDirectStateEvicted))
	patchMemoryRuntimeJump(e, stateReadyAt, len(e.Buf))
	e.MovMem64RdiDispRax(linuxX64MemoryDirectControlOffset)
	nextTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, nextStateAt, nextTarget)
	patchMemoryRuntimeJump(e, nextKindAt, nextTarget)
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.AddRaxImm32(linuxX64MemoryDirectMetadataSlotBytes)
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataCursor)
	nextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nextAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	patchMemoryRuntimeJump(e, noMetadataAt, len(e.Buf))
}

func emitTrimPrepareCacheRemovalLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryDirectOwnerRouteHandleOffset)
	e.TestRaxRax()
	ownerHandleAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, ownerHandleAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalOwnerRouteHandle)
	emitTrimValidateCacheOwnerLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.TestRaxRax()
	spanAt := e.JnzRel32()
	emitAllocatePrepareLargeCacheRemovalLocked(e)
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	emitTrimSelectSpanCacheClassLocked(e)
	e.MovRaxFromRbpDisp(allocateLocalRemoteMapping)
	e.MovMem64RbpDispRax(allocateLocalSpanBytes)
	emitAllocatePrepareSpanCacheRemovalLocked(e)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitTrimValidateCacheOwnerLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalOwnerRouteHandle)
	e.MovEdxEax()
	e.TestEdxEdx()
	handleAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, handleAt, len(e.Buf))
	e.CmpEdxImm32(linuxX64MemoryRemoteRouteCount)
	boundedAt := emitAllocateJbeRel32(e)
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, boundedAt, len(e.Buf))
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.MovMem64RbpDispRax(allocateLocalSpanBlockCount)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalRemoteRecord)
	e.MovRdiRax()

	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0)
	reservedAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, byte(linuxX64MemoryRemoteRouteStateMask))
	e.TestEdxEdx()
	stateAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, stateAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryRemoteRoutePublisherMask))
	e.TestEdxEdx()
	publishersAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, publishersAt, len(e.Buf))
	e.Emit(0x48, 0xc1, 0xe8, 0x20)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalOwnerRouteHandle)
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.Emit(0x48, 0x39, 0xd0)
	generationAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalRemoteRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	e.TestRaxRax()
	shardAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, shardAt, len(e.Buf))
	e.MovMem64RbpDispRax(allocateLocalRemoteShard)
	e.MovRaxFromRbpDisp(allocateLocalSpanBlockCount)
	e.ShlRaxImm8(linuxX64MemoryRemoteShardShift)
	e.AddRaxImm32(linuxX64MemoryRemoteOwnerRouteBytes)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteArena)
	e.AddRaxRdx()
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteShard)
	e.Emit(0x48, 0x39, 0xd0)
	shardIdentityAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, shardIdentityAt, len(e.Buf))

	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalOwnerRouteHandle)
	e.Emit(0x48, 0x39, 0xd0)
	shardHandleAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, shardHandleAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalRemoteRecord)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRoutePhysicalIDOffset)
	e.TestRaxRax()
	physicalAt := e.JnzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, physicalAt, len(e.Buf))
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(allocateLocalRemoteShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardPhysicalIDOffset)
	e.Emit(0x4c, 0x39, 0xc0)
	shardPhysicalAt := e.JzRel32()
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, shardPhysicalAt, len(e.Buf))
	digest := runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(
			linuxX64MemoryRemoteShardDigestOffset + int32(word*8),
		)
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}
}

func emitTrimCommitCacheRemovalLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalAuthority)
	e.TestRaxRax()
	spanAt := e.JnzRel32()
	emitAllocateCommitLargeCacheRemovalLocked(e)
	doneAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, spanAt, len(e.Buf))
	emitAllocateCommitSpanCacheRemovalLocked(e)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
}

func emitTrimSelectSpanCacheClassLocked(e *x64.Emitter) {
	matched := make([]int, 0, linuxX64MemorySpanCacheClassCount)
	for index, sizeClass := range runtimeabi.WorkerSpanHeapV2SizeClasses() {
		e.MovRaxFromRbpDisp(allocateLocalSpanMetadataCursor)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryDirectRequestedBytesOffset)
		e.CmpRaxImm32(int32(sizeClass))
		nextAt := e.JnzRel32()
		e.MovEaxImm32(uint32(index))
		e.MovMem64RbpDispRax(allocateLocalSpanClassIndex)
		matched = append(matched, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitAllocateLockedReturn(e, runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	doneAt := len(e.Buf)
	for _, jump := range matched {
		patchMemoryRuntimeJump(e, jump, doneAt)
	}
}

func emitTrimClearEvictedLeavesLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalPageMapArena)
	e.TestRaxRax()
	noPageMapAt := e.JzRel32()
	e.MovMem64RbpDispRax(allocateLocalRemoteCursor)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootPageMapNodeCountOffset)
	e.ShlRaxImm8(linuxX64MemoryPageMapNodeShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalPageMapArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalRemoteEnd)
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootDirectIssuedOffset)
	e.ShlRaxImm8(linuxX64MemoryDirectMetadataSlotShift)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalSpanMetadataEnd)
	loopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalRemoteCursor)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteEnd)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JaeRel32()
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	nextEmptyAt := e.JzRel32()
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.Emit(0x48, 0x39, 0xd0)
	nextBelowAt := emitWorkerJbRel32(e)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalSpanMetadataEnd)
	e.Emit(0x48, 0x39, 0xd0)
	nextAboveAt := e.JaeRel32()
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalMetadataArena)
	e.Emit(0x48, 0x29, 0xd0)
	e.Emit(0x48, 0xf7, 0xc0, 0x3f, 0, 0, 0)
	nextAlignedAt := e.JnzRel32()
	e.MovRaxFromRdiDisp(0)
	e.MovRdxRax()
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryDirectControlOffset)
	e.CmpEaxImm32(int32(linuxX64MemoryDirectStateEvicted))
	clearDirectAt := e.JzRel32()
	e.CmpEaxImm32(
		int32(linuxX64MemoryMetadataKindSpan | linuxX64MemorySpanStateEvicted),
	)
	nextStateAt := e.JnzRel32()
	clearAt := len(e.Buf)
	patchMemoryRuntimeJump(e, clearDirectAt, clearAt)
	e.MovRaxFromRbpDisp(allocateLocalRemoteCursor)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	nextTarget := len(e.Buf)
	for _, jump := range []int{
		nextEmptyAt, nextBelowAt, nextAboveAt, nextAlignedAt, nextStateAt,
	} {
		patchMemoryRuntimeJump(e, jump, nextTarget)
	}
	e.MovRaxFromRbpDisp(allocateLocalRemoteCursor)
	e.AddRaxImm32(8)
	e.MovMem64RbpDispRax(allocateLocalRemoteCursor)
	nextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, nextAt, loopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	patchMemoryRuntimeJump(e, noPageMapAt, len(e.Buf))
}

func emitTrimZeroShardCachesLocked(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(allocateLocalRemoteArena)
	e.TestRaxRax()
	noRemoteAt := e.JzRel32()
	emitWorkerLoadRootToRdi(e, allocateLocalRoot)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerGenerationOffset)
	e.MovMem64RbpDispRax(allocateLocalRemoteEnd)
	e.XorEaxEax()
	e.MovMem64RbpDispRax(allocateLocalRemoteCursor)
	workerLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalRemoteCursor)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteEnd)
	e.Emit(0x48, 0x39, 0xd0)
	doneAt := e.JaeRel32()
	e.ShlRaxImm8(linuxX64MemoryRemoteShardShift)
	e.AddRaxImm32(
		linuxX64MemoryRemoteOwnerRouteBytes +
			linuxX64MemorySpanCacheCountsOffset,
	)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteArena)
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(allocateLocalRemoteNode)
	e.AddRaxImm32(
		linuxX64MemoryLargeCacheBytesOffset + 8 -
			linuxX64MemorySpanCacheCountsOffset,
	)
	e.MovMem64RbpDispRax(allocateLocalRemoteNext)
	zeroLoopAt := len(e.Buf)
	e.MovRaxFromRbpDisp(allocateLocalRemoteNode)
	emitWorkerMovRdxFromRbpDisp(e, allocateLocalRemoteNext)
	e.Emit(0x48, 0x39, 0xd0)
	zeroDoneAt := e.JaeRel32()
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(0)
	e.MovRaxFromRbpDisp(allocateLocalRemoteNode)
	e.AddRaxImm32(8)
	e.MovMem64RbpDispRax(allocateLocalRemoteNode)
	zeroNextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, zeroNextAt, zeroLoopAt)
	patchMemoryRuntimeJump(e, zeroDoneAt, len(e.Buf))
	e.MovRaxFromRbpDisp(allocateLocalRemoteCursor)
	e.AddRaxImm32(1)
	e.MovMem64RbpDispRax(allocateLocalRemoteCursor)
	workerNextAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, workerNextAt, workerLoopAt)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	patchMemoryRuntimeJump(e, noRemoteAt, len(e.Buf))
}
