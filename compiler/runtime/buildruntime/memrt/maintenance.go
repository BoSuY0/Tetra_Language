package memrt

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

const maintenanceOSErrorDiagnosticV1 = "memrt_maintenance_os_error"

const maintenanceOSErrorRelocationCountV1 = 6

const (
	maintenanceUnionClassRelocationCountV1   = 5
	maintenanceSurfaceClassRelocationCountV1 = 2
	maintenanceActorClassRelocationCountV1   = 3
)

type maintenanceRuntimeEmitterV1 struct {
	e           *x64.Emitter
	relocations *[]tobj.Reloc
	surface     bool
	actors      bool
	islandOnly  bool
	hosted      bool
}

var (
	linuxX64MaintenanceObject             = cacheLinuxX64Maintenance(false, false)
	linuxX64SurfaceMaintenanceObject      = cacheLinuxX64Maintenance(true, false)
	linuxX64ActorMaintenanceObject        = cacheLinuxX64Maintenance(false, true)
	linuxX64SurfaceActorMaintenanceObject = cacheLinuxX64Maintenance(true, true)
)

func cacheLinuxX64Maintenance(surface, actors bool) func() (*tobj.Object, error) {
	return tobj.CacheObject(func() (*tobj.Object, error) {
		return buildLinuxX64MaintenanceObject(surface, actors)
	})
}

// BuildLinuxX64MaintenanceObject builds only the separately selected Kernel
// extension namespace.  It never changes the frozen eighteen-symbol provider
// set selected by the __tetra_memory_ prefix.
func BuildLinuxX64MaintenanceObject() (*tobj.Object, error) {
	return linuxX64MaintenanceObject()
}

// BuildLinuxX64SurfaceMaintenanceObject builds the same closed maintenance
// provider with the two linker-sealed Surface owner classes enabled.
func BuildLinuxX64SurfaceMaintenanceObject() (*tobj.Object, error) {
	return linuxX64SurfaceMaintenanceObject()
}

// BuildLinuxX64ActorMaintenanceObject enables the authenticated ACTOR_TASK
// binder. Domain and activation support remain separate provider contracts.
func BuildLinuxX64ActorMaintenanceObject(surface bool) (*tobj.Object, error) {
	if surface {
		return linuxX64SurfaceActorMaintenanceObject()
	}
	return linuxX64ActorMaintenanceObject()
}

func buildLinuxX64MaintenanceObject(surface, actors bool) (*tobj.Object, error) {
	contracts := runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(contracts) != 2 {
		return nil, fmt.Errorf("MEMRT3001 maintenance contract must contain two symbols")
	}
	emitter := &x64.Emitter{}
	symbols := make([]tobj.Symbol, 0, len(contracts))
	classRelocationCount := maintenanceUnionClassRelocationCountV1
	if surface {
		classRelocationCount += maintenanceSurfaceClassRelocationCountV1
	}
	if actors {
		classRelocationCount += maintenanceActorClassRelocationCountV1
	}
	relocations := make(
		[]tobj.Reloc,
		0,
		len(contracts)+maintenanceOSErrorRelocationCountV1+
			classRelocationCount,
	)
	ctx := maintenanceRuntimeEmitterV1{
		e: emitter, relocations: &relocations, surface: surface, actors: actors,
	}
	for _, contract := range contracts {
		if !contract.HasExactABI() {
			return nil, fmt.Errorf("MEMRT3002 maintenance contract %q is not exact", contract.Name)
		}
		symbols = append(symbols, tobj.Symbol{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(emitter.Buf)), HasSignature: true,
			ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
		})
		var rootRelocAt int
		switch contract.Name {
		case runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol:
			rootRelocAt = emitMemoryRuntimeWorkerMaintenanceV1(ctx)
		case runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol:
			rootRelocAt = emitMemoryRuntimeTypedOwnerBindV1(ctx)
		default:
			return nil, fmt.Errorf("MEMRT3003 unknown maintenance symbol %q", contract.Name)
		}
		relocations = append(relocations, tobj.Reloc{
			Kind: tobj.RelocDataDisp32, At: uint32(rootRelocAt),
			Name: runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1,
		})
	}
	requirements := tobj.ObjectRequirementKernelMemrtV1
	if surface {
		requirements |= tobj.ObjectRequirementOwnerSurfaceRenderV1 |
			tobj.ObjectRequirementOwnerSurfaceTextV1
	}
	if actors {
		requirements |= tobj.ObjectRequirementOwnerActorTaskV1
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: runtimeabi.MemoryRuntimeMaintenanceModuleV1,
		Code: emitter.Buf, RData: []byte(maintenanceOSErrorDiagnosticV1),
		Symbols: symbols, Relocs: relocations,
		RequirementProfile: &profile,
	}
	if err := ValidateMaintenanceObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

const (
	workerMaintenanceLocalTLS int32 = -8 * (iota + 1)
	workerMaintenanceLocalMaxItems
	workerMaintenanceLocalFlags
	workerMaintenanceLocalRoot
	workerMaintenanceLocalRoute
	workerMaintenanceLocalShard
	workerMaintenanceLocalHandle
	workerMaintenanceLocalCurrentFS
	workerMaintenanceLocalLane
	workerMaintenanceLocalHead
	workerMaintenanceLocalTail
	workerMaintenanceLocalStub
	workerMaintenanceLocalNode
	workerMaintenanceLocalNext
	workerMaintenanceLocalPageBase
	workerMaintenanceLocalMetadata
	workerMaintenanceLocalRequested
	workerMaintenanceLocalUsable
	workerMaintenanceLocalDomain
	workerMaintenanceLocalAuthority
	workerMaintenanceLocalDomainSlot
	workerMaintenanceLocalStartDrainEpoch
	workerMaintenanceLocalDrained
	workerMaintenanceLocalRoundDrained
	workerMaintenanceLocalLanesRemaining
	workerMaintenanceLocalCursor
	workerMaintenanceLocalParkStart
	workerMaintenanceLocalSawMore
	workerMaintenanceLocalSpanBlockTable
	workerMaintenanceLocalSpanRecord
	workerMaintenanceLocalSpanBase
	workerMaintenanceLocalSpanMapping
	workerMaintenanceLocalSpanBlockSize
	workerMaintenanceLocalSpanStride
	workerMaintenanceLocalSpanBlockCount
	workerMaintenanceLocalSpanCursor
	workerMaintenanceLocalSpanEnd
	workerMaintenanceLocalAuthoritySlot
	workerMaintenanceLocalSpanClassIndex
	workerMaintenanceLocalCacheBytesNew
	workerMaintenanceLocalCacheMappingsNew
	workerMaintenanceLocalCacheShardBytesNew
	workerMaintenanceFrameBytes = 336
)

// The public companion authenticates the current worker, its typed route and
// the linker-bound process root before it inspects remote work. A later helper
// below performs the bounded owner-only reclamation; an empty route completes
// without acquiring the provider's registry lock.
func emitMemoryRuntimeWorkerMaintenanceV1(ctx maintenanceRuntimeEmitterV1) int {
	e := ctx.e
	e.Emit(0xfc) // cld
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(workerMaintenanceFrameBytes)
	e.MovMem64RbpDispRdi(workerMaintenanceLocalTLS)
	e.MovMem64RbpDispRsi(workerMaintenanceLocalMaxItems)
	e.MovMem64RbpDispRdx(workerMaintenanceLocalFlags)
	e.TestRdiRdi()
	invalidPatches := []int{e.JzRel32()}
	e.Emit(0x48, 0xf7, 0xc7, 0xff, 0x01, 0x00, 0x00) // test rdi, 511
	invalidPatches = append(invalidPatches, e.JnzRel32())
	e.CmpRsiImm32(1)
	invalidPatches = append(invalidPatches, e.JlRel32())
	e.CmpRsiImm32(64)
	invalidPatches = append(invalidPatches, e.JgRel32())
	e.CmpRdxImm32(1)
	invalidPatches = append(invalidPatches, e.JaRel32())
	notAttachedPatches := make([]int, 0, 16)
	var rootRelocAt int
	if ctx.hosted {
		rootRelocAt = emitLinuxX64MemoryRootAddress(e)
		e.MovRaxRdi()
		e.MovMem64RbpDispRax(workerMaintenanceLocalRoot)
	}
	emitWorkerReadBinding(e, workerMaintenanceLocalRoot, workerMaintenanceLocalCurrentFS, ctx.hosted)
	fsReadAt := e.JgeRel32()
	notAttachedPatches = append(notAttachedPatches, e.JmpRel32())
	patchMemoryRuntimeJump(e, fsReadAt, len(e.Buf))
	e.MovRaxFromRbpDisp(workerMaintenanceLocalCurrentFS)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTLS)
	e.Emit(0x48, 0x39, 0xd0) // cmp current fs, tls_base
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	if !ctx.hosted {
		emitWorkerLoadFSQword(e, linuxX64MemoryWorkerSelfOffset)
		emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTLS)
		e.Emit(0x48, 0x39, 0xd0) // cmp rax, tls_base
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTLS)
	e.Emit(0x48, 0x39, 0xd0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	e.TestRdxRdx()
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.Emit(0x83, 0xe0, 0x03) // and eax, state mask
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStateActive))
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())

	if ctx.hosted {
		emitWorkerLoadRootToRdi(e, workerMaintenanceLocalRoot)
	} else {
		rootRelocAt = emitLinuxX64MemoryRootAddress(e)
		e.MovRaxRdi()
		e.MovMem64RbpDispRax(workerMaintenanceLocalRoot)
	}
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryRootABIVersionOffset, 2},
		{linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes},
		{linuxX64MemoryRootStateOffset, int32(linuxX64MemoryLifecycleActive)},
	} {
		e.MovEaxFromRdiDisp(check.offset)
		e.CmpEaxImm32(check.value)
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.TestRaxRax()
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteArenaBytesOffset)
	e.CmpRaxImm32(linuxX64MemoryRemoteArenaBytes)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	digest := runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1()
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(linuxX64MemoryRootRemoteRouteLayoutDigestOffset + int32(word*8))
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}

	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerOwnerRouteHandleOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalHandle)
	e.MovEdxEax()
	e.TestEdxEdx()
	notAttachedPatches = append(notAttachedPatches, e.JzRel32())
	e.CmpEdxImm32(linuxX64MemoryRemoteRouteCount)
	notAttachedPatches = append(notAttachedPatches, emitAllocateJaRel32(e))
	e.MovEaxEdx()
	e.AddRaxImm32(-1)
	e.ShlRaxImm8(linuxX64MemoryRemoteRouteShift)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoot)
	e.MovRdiRax()
	e.MovRdxFromRdiDisp(linuxX64MemoryRootRemoteArenaOffset)
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, route byte offset
	e.AddRaxRdx()
	e.MovMem64RbpDispRax(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteWordOffset)
	emitDomainMovRdxImm64(e, linuxX64MemoryRemoteRouteReservedMask)
	e.Emit(0x48, 0x85, 0xd0) // test rax, rdx
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryRemoteRoutePublisherMask))
	e.CmpEdxImm32(63 << 2)
	publishersAt := emitAllocateJbeRel32(e)
	emitWorkerRemoteFatal(e)
	patchMemoryRuntimeJump(e, publishersAt, len(e.Buf))
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalHandle)
	// Compare generations without trusting the route-handle ordinal as a pointer.
	e.Emit(0x48, 0x89, 0xc1)       // mov rcx, rax
	e.Emit(0x48, 0xc1, 0xe9, 0x20) // shr rcx, 32
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.Emit(0x48, 0x39, 0xd1)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.Emit(0x83, 0xe0, 0x03)
	e.CmpEaxImm32(int32(linuxX64MemoryRemoteRouteStateOpen))
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())

	e.MovRaxFromRbpDisp(workerMaintenanceLocalRoute)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteOwnerTLSOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalTLS)
	e.Emit(0x48, 0x39, 0xd0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRoutePhysicalIDOffset)
	e.MovR8Rax()
	e.MovRaxFromRbpDisp(workerMaintenanceLocalTLS)
	emitRemoteMovRaxFromRaxDisp(e, linuxX64MemoryWorkerIDOffset)
	e.Emit(0x4c, 0x39, 0xc0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteRouteShardOffset)
	e.MovMem64RbpDispRax(workerMaintenanceLocalShard)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardRouteHandleOffset)
	emitWorkerMovRdxFromRbpDisp(e, workerMaintenanceLocalHandle)
	e.Emit(0x48, 0x39, 0xd0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardPhysicalIDOffset)
	e.Emit(0x4c, 0x39, 0xc0)
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(linuxX64MemoryRemoteShardDigestOffset + int32(word*8))
		emitDomainMovRdxImm64(
			e,
			binary.LittleEndian.Uint64(digest[word*8:(word+1)*8]),
		)
		e.Emit(0x48, 0x39, 0xd0)
		notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	}

	e.MovRaxFromRbpDisp(workerMaintenanceLocalFlags)
	e.TestRaxRax()
	noDrainAt := e.JzRel32()
	emitMemoryRuntimeWorkerMaintenanceDrainV1(ctx)

	noDrainOff := len(e.Buf)
	emitMemoryWorkerMaintenanceReturn(e, runtimeabi.MemoryRuntimeV2StatusOK, 0)

	notAttachedOff := len(e.Buf)
	emitMemoryWorkerMaintenanceReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached,
		0,
	)

	invalidOff := len(e.Buf)
	emitMemoryWorkerMaintenanceReturn(
		e,
		runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		0,
	)
	patchMemoryRuntimeJump(e, noDrainAt, noDrainOff)
	for _, at := range invalidPatches {
		patchMemoryRuntimeJump(e, at, invalidOff)
	}
	for _, at := range notAttachedPatches {
		patchMemoryRuntimeJump(e, at, notAttachedOff)
	}
	return rootRelocAt
}

func emitMemoryWorkerMaintenanceReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
	progress uint64,
) {
	e.MovEaxImm32(uint32(status))
	if progress == 0 {
		e.XorEdxEdx()
	} else {
		emitDomainMovRdxImm64(e, progress)
	}
	e.Leave()
	e.Ret()
}

const (
	typedOwnerBindCopyBase              int32 = -96
	typedOwnerBindLocalRoot                   = -104
	typedOwnerBindLocalDirectory              = -112
	typedOwnerBindLocalEntry                  = -120
	typedOwnerBindLocalBit                    = -128
	typedOwnerBindLocalDescriptorDigest       = -136
	typedOwnerBindLocalHeaderDigest           = -144
	typedOwnerBindFrameBytes                  = 144
)

// typed_owner_bind copies the caller's descriptor exactly once, admits one
// directory operation, validates the closed class shape, and publishes one
// immutable entry. The private root relocation is resolved only by linkcore to
// the authenticated full provider in the same final image.
func emitMemoryRuntimeTypedOwnerBindV1(ctx maintenanceRuntimeEmitterV1) int {
	e := ctx.e
	e.Emit(0xfc) // cld
	e.TestRdiRdi()
	invalidPatches := []int{e.JzRel32()}
	e.Emit(0x48, 0xf7, 0xc7, 0x07, 0x00, 0x00, 0x00) // test rdi, 7
	invalidPatches = append(invalidPatches, e.JnzRel32())
	e.CmpRsiImm32(96)
	invalidPatches = append(invalidPatches, e.JnzRel32())
	e.PushRbp()
	e.MovRbpRsp()
	frameBytes := int32(typedOwnerBindFrameBytes)
	if ctx.actors {
		frameBytes = typedOwnerBindActorFrameBytes
	}
	e.SubRspImm32(frameBytes)
	for offset := int32(0); offset < 96; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.MovMem64RbpDispRax(typedOwnerBindCopyBase + offset)
	}
	rootRelocAt := emitLinuxX64MemoryRootAddress(e)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(typedOwnerBindLocalRoot)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(typedOwnerBindLocalDirectory)
	emitMemoryTypedOwnerBindAcquireDirectoryOperation(e)
	emitMemoryTypedOwnerBindValidateRootAndDirectory(e)
	emitMemoryTypedOwnerBindValidateDescriptor(ctx)
	if ctx.actors {
		emitWorkerAcquireRegistryLock(e, typedOwnerBindLocalRoot)
		emitMemoryTypedOwnerBindValidateActorRuntime(ctx)
	}
	emitMemoryTypedOwnerBindReserveEntry(e, ctx.actors)
	emitMemoryTypedOwnerBindPublishEntry(e)
	if ctx.actors {
		emitWorkerReleaseRegistryLock(e, typedOwnerBindLocalRoot)
	}
	emitMemoryTypedOwnerBindReleaseDirectoryOperation(e)
	emitMemoryTypedOwnerBindFrameReturn(e, runtimeabi.MemoryRuntimeV2StatusOK)

	invalidOff := len(e.Buf)
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	e.Ret()
	for _, at := range invalidPatches {
		patchMemoryRuntimeJump(e, at, invalidOff)
	}
	return rootRelocAt
}

func emitMemoryTypedOwnerBindAcquireDirectoryOperation(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(typedOwnerBindLocalDirectory)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryControlOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32
	e.CmpEdxImm32(1)
	generationAt := e.JzRel32()
	emitMemoryTypedOwnerBindFrameReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	e.Emit(0xa9, 0x00, 0xfc, 0xff, 0xff) // test eax, reserved bits 10..31
	reservedAt := e.JzRel32()
	emitMemoryTypedOwnerBindFrameReturn(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0x83, 0xe2, 0x03) // and edx, state mask
	e.CmpEdxImm32(1)
	activeAt := e.JzRel32()
	emitMemoryTypedOwnerBindFrameReturn(e, runtimeabi.MemoryRuntimeV2StatusShutDown)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
	e.MovEdxEax()
	e.Emit(0xc1, 0xea, 0x02)          // shr edx, operation shift
	e.Emit(0x81, 0xe2, 0xff, 0, 0, 0) // and edx, 255
	e.CmpEdxImm32(255)
	capacityAt := e.JnzRel32()
	emitMemoryTypedOwnerBindFrameReturn(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, capacityAt, len(e.Buf))
	e.MovR8Rax()
	e.AddR8Imm32(4)
	e.LockCmpxchgMem64RdiPtrR8()
	acquiredAt := e.JzRel32()
	e.Emit(0xf3, 0x90) // pause after CAS loss
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, acquiredAt, len(e.Buf))
}

func emitMemoryTypedOwnerBindValidateRootAndDirectory(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(typedOwnerBindLocalRoot)
	e.MovRdiRax()
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryRootABIVersionOffset, 2},
		{linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes},
	} {
		e.MovEaxFromRdiDisp(check.offset)
		emitMemoryTypedOwnerBindRequireEAX(
			e,
			check.value,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
	}
	e.MovEaxFromRdiDisp(linuxX64MemoryRootStateOffset)
	emitMemoryTypedOwnerBindRequireEAX(
		e,
		int32(linuxX64MemoryLifecycleActive),
		runtimeabi.MemoryRuntimeV2StatusShutDown,
	)

	e.MovRaxFromRbpDisp(typedOwnerBindLocalDirectory)
	e.MovRdiRax()
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{linuxX64MemoryTypedDirectoryABIOffset, 2},
		{linuxX64MemoryTypedDirectoryBytesOffset, linuxX64MemoryTypedDirectoryBytes},
		{linuxX64MemoryTypedDirectoryEntryCountOffset, linuxX64MemoryTypedDirectoryEntryCount},
		{linuxX64MemoryTypedDirectoryEntryBytesOffset, linuxX64MemoryTypedDirectoryEntryBytes},
	} {
		e.MovEaxFromRdiDisp(check.offset)
		emitMemoryTypedOwnerBindRequireEAX(
			e,
			check.value,
			runtimeabi.MemoryRuntimeV2StatusStaleHandle,
		)
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.MovRdxRax()
	e.Emit(0x48, 0xc1, 0xea, 0x06) // shr rdx, entry count
	e.TestRdxRdx()
	boundMaskAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, boundMaskAt, len(e.Buf))
	for offset := int32(32); offset < linuxX64MemoryTypedDirectoryEntriesOffset; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		zeroAt := e.JzRel32()
		emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	}
}

func emitMemoryTypedOwnerBindValidateDescriptor(ctx maintenanceRuntimeEmitterV1) {
	e := ctx.e
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{0, runtimeabi.MemoryTypedOwnerDirectoryABIVersionV2},
		{4, runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2},
	} {
		e.MovEaxFromRbpDisp(typedOwnerBindCopyBase + check.offset)
		emitMemoryTypedOwnerBindRequireEAX(
			e,
			check.value,
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		)
	}

	selectedJumps := make([]int, 0, linuxX64MemoryTypedDirectoryEntryCount)
	seen := make(map[runtimeabi.MemoryTypedOwnerResolverClassV2]bool)
	for _, shape := range domainOwnerShapes() {
		if ctx.islandOnly && shape.class != runtimeabi.MemoryTypedOwnerResolverIslandV2 {
			continue
		}
		if seen[shape.class] {
			continue
		}
		seen[shape.class] = true
		descriptorKind, headerKind, supported := memoryTypedOwnerBindContractKindsV1(
			shape.class, ctx.surface,
		)
		if ctx.actors && shape.class == runtimeabi.MemoryTypedOwnerResolverActorTaskV2 {
			descriptorKind = tobj.ObjectContractActorTaskCompositeLayoutV1
			supported = true
		}
		if !supported {
			continue
		}
		e.MovEaxFromRbpDisp(typedOwnerBindCopyBase + 8)
		e.CmpEaxImm32(int32(shape.class))
		nextAt := e.JnzRel32()
		emitMemoryTypedOwnerBindValidateShape(ctx, shape, descriptorKind, headerKind)
		selectedJumps = append(selectedJumps, e.JmpRel32())
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	selectedAt := len(e.Buf)
	for _, jump := range selectedJumps {
		patchMemoryRuntimeJump(e, jump, selectedAt)
	}
}

func emitMemoryTypedOwnerBindValidateShape(
	ctx maintenanceRuntimeEmitterV1,
	shape domainOwnerShape,
	descriptorKind tobj.ObjectContractKindV1,
	headerKind tobj.ObjectContractKindV1,
) {
	e := ctx.e
	for _, check := range []struct {
		offset int32
		value  uint32
	}{
		{12, shape.descriptor.OwnerKindMask},
		{32, shape.descriptor.ArenaBytes},
		{36, shape.descriptor.RowBytes},
		{40, shape.descriptor.RowCount},
		{44, shape.descriptor.StateOffset},
		{48, shape.descriptor.GenerationOffset},
		{52, shape.descriptor.DomainOffset},
		{56, shape.descriptor.AuthorityOffset},
		{60, shape.descriptor.ResolverProfile},
	} {
		e.MovEaxFromRbpDisp(typedOwnerBindCopyBase + check.offset)
		emitMemoryTypedOwnerBindRequireEAX(
			e,
			int32(check.value),
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		)
	}
	e.MovRaxFromRbpDisp(typedOwnerBindCopyBase + 16)
	e.TestRaxRax()
	baseAt := e.JnzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, baseAt, len(e.Buf))
	e.Emit(0x48, 0xa9, 0x3f, 0x00, 0x00, 0x00) // test rax, 63
	alignedAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	e.MovRdxRax()
	e.AddRaxImm32(int32(shape.descriptor.ArenaBytes))
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
	extentAt := e.JaeRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, extentAt, len(e.Buf))

	e.MovRaxFromRbpDisp(typedOwnerBindCopyBase + 24)
	var generationAt int
	if shape.class == runtimeabi.MemoryTypedOwnerResolverActorTaskV2 {
		// Its incarnation comes from Runtime handle 3, not the process root.
		// Authenticate that complete owner and pair under the registry lock.
		e.TestRaxRax()
		generationAt = e.JnzRel32()
	} else {
		e.MovRdxRax()
		e.MovRaxFromRbpDisp(typedOwnerBindLocalRoot)
		e.MovRdiRax()
		e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
		e.Emit(0x48, 0x39, 0xd0) // cmp rax, descriptor generation
		generationAt = e.JzRel32()
	}
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))

	emitMemoryTypedOwnerBindDigestAddressV1(
		ctx,
		descriptorKind,
		typedOwnerBindLocalDescriptorDigest,
	)
	for word := 0; word < 4; word++ {
		e.MovRaxFromRbpDisp(typedOwnerBindCopyBase + 64 + int32(word*8))
		emitMemoryTypedOwnerBindLoadDigestWordV1(
			e,
			typedOwnerBindLocalDescriptorDigest,
			word,
		)
		e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx
		digestAt := e.JzRel32()
		emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}
	if shape.class == runtimeabi.MemoryTypedOwnerResolverRequestV2 ||
		shape.class == runtimeabi.MemoryTypedOwnerResolverIslandV2 {
		emitMemoryTypedOwnerBindValidateDynamicHeader(ctx, shape, headerKind)
	}

	e.MovRaxFromRbpDisp(typedOwnerBindLocalDirectory)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	e.MovRdxRax()
	e.MovRaxImm64(uint64(1) << shape.ordinal)
	e.Emit(0x48, 0x85, 0xd0) // test rax, rdx
	unboundAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, unboundAt, len(e.Buf))
	e.MovMem64RbpDispRax(typedOwnerBindLocalBit)
	e.MovRaxFromRbpDisp(typedOwnerBindLocalDirectory)
	e.AddRaxImm32(
		linuxX64MemoryTypedDirectoryEntriesOffset +
			int32(shape.ordinal)*linuxX64MemoryTypedDirectoryEntryBytes,
	)
	e.MovMem64RbpDispRax(typedOwnerBindLocalEntry)
}

func emitMemoryTypedOwnerBindValidateDynamicHeader(
	ctx maintenanceRuntimeEmitterV1,
	shape domainOwnerShape,
	headerKind tobj.ObjectContractKindV1,
) {
	e := ctx.e
	e.MovRaxFromRbpDisp(typedOwnerBindCopyBase + 16)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0x00, 0x00) // test rax, 4095
	pageAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, pageAt, len(e.Buf))
	e.CmpRaxImm32(4096)
	rangeAt := e.JaeRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, rangeAt, len(e.Buf))
	e.AddRaxImm32(-4096)
	e.MovRdiRax()
	for _, check := range []struct {
		offset int32
		value  int32
	}{
		{0, 1},
		{4, 4096},
		{8, int32(shape.class)},
		{12, int32(shape.descriptor.RowBytes)},
		{16, int32(shape.descriptor.RowCount)},
		{64, int32(dynamicOwnerFreeNextOffset(shape.class))},
		{68, 0},
	} {
		e.MovEaxFromRdiDisp(check.offset)
		emitMemoryTypedOwnerBindRequireEAX(
			e,
			check.value,
			runtimeabi.MemoryRuntimeV2StatusInvalidArgument,
		)
	}
	e.MovRaxFromRdiDisp(56)
	e.MovRdxRax()
	e.MovRaxFromRbpDisp(typedOwnerBindCopyBase + 24)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, header generation
	generationAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, generationAt, len(e.Buf))
	emitMemoryTypedOwnerBindDigestAddressV1(
		ctx,
		headerKind,
		typedOwnerBindLocalHeaderDigest,
	)
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(72 + int32(word*8))
		emitMemoryTypedOwnerBindLoadDigestWordV1(
			e,
			typedOwnerBindLocalHeaderDigest,
			word,
		)
		e.Emit(0x48, 0x39, 0xd0)
		digestAt := e.JzRel32()
		emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
		patchMemoryRuntimeJump(e, digestAt, len(e.Buf))
	}
	e.AddRdiImm32(104)
	e.MovEcxImm32((4096 - 104) / 8)
	reservedLoopAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	zeroAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, zeroAt, len(e.Buf))
	e.AddRdiImm32(8)
	e.Emit(0x83, 0xe9, 0x01) // sub ecx, 1
	moreAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, moreAt, reservedLoopAt)
}

func memoryTypedOwnerBindContractKindsV1(
	class runtimeabi.MemoryTypedOwnerResolverClassV2,
	surface bool,
) (
	descriptorKind tobj.ObjectContractKindV1,
	headerKind tobj.ObjectContractKindV1,
	ok bool,
) {
	switch class {
	case runtimeabi.MemoryTypedOwnerResolverRequestV2:
		return tobj.ObjectContractRequestOwnerLayoutV1,
			tobj.ObjectContractRequestOwnerLayoutV1,
			true
	case runtimeabi.MemoryTypedOwnerResolverIslandV2:
		return tobj.ObjectContractIslandOwnerLayoutV1,
			tobj.ObjectContractIslandLayoutV1,
			true
	case runtimeabi.MemoryTypedOwnerResolverRuntimeV2:
		return tobj.ObjectContractRuntimeOwnerLayoutV1, 0, true
	case runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2,
		runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2:
		return tobj.ObjectContractSurfaceOwnerLayoutV1, 0, surface
	default:
		return 0, 0, false
	}
}

func emitMemoryTypedOwnerBindDigestAddressV1(
	ctx maintenanceRuntimeEmitterV1,
	kind tobj.ObjectContractKindV1,
	local int32,
) {
	at := ctx.e.LeaRdxRipDisp()
	*ctx.relocations = append(*ctx.relocations, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32,
		At:   uint32(at),
		Name: tobj.ObjectContractKindSymbolV1(kind),
	})
	ctx.e.MovMem64RbpDispRdx(local)
}

func emitMemoryTypedOwnerBindLoadDigestWordV1(
	e *x64.Emitter,
	local int32,
	word int,
) {
	emitWorkerMovRdxFromRbpDisp(e, local)
	e.Emit(0x48, 0x8b, 0x92) // mov rdx, [rdx+disp32]
	emitWorkerUint32(e, word*8)
}

func dynamicOwnerFreeNextOffset(class runtimeabi.MemoryTypedOwnerResolverClassV2) uint32 {
	if class == runtimeabi.MemoryTypedOwnerResolverRequestV2 {
		return 16
	}
	return 96
}

func emitMemoryTypedOwnerBindReserveEntry(e *x64.Emitter, locked bool) {
	fail := func(status runtimeabi.MemoryRuntimeV2StatusCode) {
		if locked {
			emitWorkerReleaseRegistryLock(e, typedOwnerBindLocalRoot)
		}
		emitMemoryTypedOwnerBindFailure(e, status)
	}
	e.MovRaxFromRbpDisp(typedOwnerBindLocalEntry)
	e.MovRdiRax()
	classifyAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	emitDomainMovRdxImm64(e, uint64(1)<<32)
	e.Emit(0x48, 0x39, 0xd0)
	emptyAt := e.JzRel32()
	emitDomainMovRdxImm64(e, uint64(1)<<32|1)
	e.Emit(0x48, 0x39, 0xd0)
	notBindingAt := e.JnzRel32()
	fail(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, notBindingAt, len(e.Buf))
	for _, word := range []uint64{uint64(1)<<32 | 2, uint64(1)<<32 | 3} {
		emitDomainMovRdxImm64(e, word)
		e.Emit(0x48, 0x39, 0xd0)
		nextAt := e.JnzRel32()
		fail(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	fail(runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	patchMemoryRuntimeJump(e, emptyAt, len(e.Buf))
	emitDomainMovRdxImm64(e, uint64(1)<<32|1)
	e.MovR8Rdx()
	e.LockCmpxchgMem64RdiPtrR8()
	reservedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryAt, classifyAt)
	patchMemoryRuntimeJump(e, reservedAt, len(e.Buf))
}

func emitMemoryTypedOwnerBindPublishEntry(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(typedOwnerBindLocalEntry)
	e.MovRdiRax()
	for offset := int32(8); offset < 96; offset += 8 {
		e.MovRaxFromRbpDisp(typedOwnerBindCopyBase + offset)
		e.MovMem64RdiDispRax(offset)
	}
	e.MovRaxImm64(uint64(1)<<32 | 2)
	e.MovMem64RdiDispRax(linuxX64MemoryTypedEntryControlOffset)

	e.MovRaxFromRbpDisp(typedOwnerBindLocalDirectory)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryBoundMaskOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	emitDomainMovRdxFromRbp(e, typedOwnerBindLocalBit)
	e.Emit(0x49, 0x09, 0xd0) // or r8, rdx
	e.LockCmpxchgMem64RdiPtrR8()
	publishedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, publishedAt, len(e.Buf))
}

func emitMemoryTypedOwnerBindRequireEAX(
	e *x64.Emitter,
	want int32,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	e.CmpEaxImm32(want)
	matchedAt := e.JzRel32()
	emitMemoryTypedOwnerBindFailure(e, status)
	patchMemoryRuntimeJump(e, matchedAt, len(e.Buf))
}

func emitMemoryTypedOwnerBindFailure(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryTypedOwnerBindReleaseDirectoryOperation(e)
	emitMemoryTypedOwnerBindFrameReturn(e, status)
}

func emitMemoryTypedOwnerBindReleaseDirectoryOperation(e *x64.Emitter) {
	e.MovRaxFromRbpDisp(typedOwnerBindLocalDirectory)
	e.MovRdiRax()
	e.AddRdiImm32(linuxX64MemoryTypedDirectoryControlOffset)
	retryAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovR8Rax()
	e.AddR8Imm32(-4)
	e.LockCmpxchgMem64RdiPtrR8()
	releasedAt := e.JzRel32()
	e.Emit(0xf3, 0x90)
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)
	patchMemoryRuntimeJump(e, releasedAt, len(e.Buf))
}

func emitMemoryTypedOwnerBindFrameReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	e.MovEaxImm32(uint32(status))
	e.Leave()
	e.Ret()
}

func ValidateMaintenanceObject(object *tobj.Object) error {
	if object == nil || object.Target != "linux-x64" ||
		object.Module != runtimeabi.MemoryRuntimeMaintenanceModuleV1 {
		return fmt.Errorf("MEMRT3004 invalid maintenance object identity")
	}
	contracts := runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(object.Symbols) != len(contracts) || len(object.Code) == 0 {
		return fmt.Errorf("MEMRT3005 maintenance object is not the exact two-symbol provider")
	}
	for index, contract := range contracts {
		symbol := object.Symbols[index]
		if symbol.Name != contract.Name || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			return fmt.Errorf(
				"MEMRT3006 maintenance symbol %q does not match its exact ABI",
				contract.Name,
			)
		}
	}
	if object.RequirementProfile == nil ||
		!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
		return fmt.Errorf("MEMRT3007 maintenance object lacks its typed Kernel memrt requirement")
	}
	if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
		return fmt.Errorf("MEMRT3007 maintenance requirement profile: %w", err)
	}
	surface := object.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerSurfaceRenderV1)
	actors := object.RequirementProfile.HasRequirement(tobj.ObjectRequirementOwnerActorTaskV1)
	requirements := tobj.ObjectRequirementKernelMemrtV1
	if surface {
		requirements |= tobj.ObjectRequirementOwnerSurfaceRenderV1 |
			tobj.ObjectRequirementOwnerSurfaceTextV1
	}
	if actors {
		requirements |= tobj.ObjectRequirementOwnerActorTaskV1
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		return err
	}
	if object.RequirementProfile.Requirements != profile.Requirements {
		return fmt.Errorf("MEMRT3007 maintenance object has a noncanonical requirement closure")
	}
	if !bytes.Equal(object.RData, []byte(maintenanceOSErrorDiagnosticV1)) {
		return fmt.Errorf("MEMRT3008 maintenance object lacks its fixed OS-error diagnostic")
	}
	classRelocationCount := maintenanceUnionClassRelocationCountV1
	if surface {
		classRelocationCount += maintenanceSurfaceClassRelocationCountV1
	}
	if actors {
		classRelocationCount += maintenanceActorClassRelocationCountV1
	}
	if len(object.Relocs) != len(contracts)+maintenanceOSErrorRelocationCountV1+
		classRelocationCount {
		return fmt.Errorf("MEMRT3008 maintenance object has a noncanonical relocation set")
	}
	rootSeen := make([]bool, len(contracts))
	osErrorRelocations := 0
	classRelocations := map[string]int{
		tobj.ObjectContractKindSymbolV1(tobj.ObjectContractRequestOwnerLayoutV1): 2,
		tobj.ObjectContractKindSymbolV1(tobj.ObjectContractIslandOwnerLayoutV1):  1,
		tobj.ObjectContractKindSymbolV1(tobj.ObjectContractRuntimeOwnerLayoutV1): 1,
		tobj.ObjectContractKindSymbolV1(tobj.ObjectContractIslandLayoutV1):       1,
	}
	if surface {
		classRelocations[tobj.ObjectContractKindSymbolV1(
			tobj.ObjectContractSurfaceOwnerLayoutV1,
		)] = maintenanceSurfaceClassRelocationCountV1
	}
	if actors {
		classRelocations[tobj.ObjectContractKindSymbolV1(tobj.ObjectContractRuntimeOwnerLayoutV1)]++
		for _, kind := range []tobj.ObjectContractKindV1{
			tobj.ObjectContractActorTaskCompositeLayoutV1,
			tobj.ObjectContractActorRuntimeIntegratedV1,
		} {
			classRelocations[tobj.ObjectContractKindSymbolV1(kind)] = 1
		}
	}
	for index, relocation := range object.Relocs {
		if relocation.At < 3 || int(relocation.At)+4 > len(object.Code) {
			return fmt.Errorf("MEMRT3008 maintenance relocation %d is out of bounds", index)
		}
		switch relocation.Kind {
		case tobj.RelocDataDisp32:
			if relocation.Name != runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 ||
				relocation.Addend != 0 || object.Code[relocation.At-3] != 0x48 ||
				object.Code[relocation.At-2] != 0x8d ||
				object.Code[relocation.At-1] != 0x3d {
				return fmt.Errorf("MEMRT3008 maintenance private root binding %d is invalid", index)
			}
			owner := -1
			for symbolIndex := range object.Symbols {
				start := object.Symbols[symbolIndex].Offset
				end := uint32(len(object.Code))
				if symbolIndex+1 < len(object.Symbols) {
					end = object.Symbols[symbolIndex+1].Offset
				}
				if relocation.At >= start && relocation.At < end {
					owner = symbolIndex
					break
				}
			}
			if owner < 0 || rootSeen[owner] {
				return fmt.Errorf(
					"MEMRT3008 maintenance private root binding %d has the wrong owner",
					index,
				)
			}
			rootSeen[owner] = true
		case tobj.RelocRDataDisp32:
			workerEnd := uint32(len(object.Code))
			if len(object.Symbols) > 1 {
				workerEnd = object.Symbols[1].Offset
			}
			if relocation.Name == "" {
				if relocation.Addend != 0 ||
					relocation.At < object.Symbols[0].Offset || relocation.At >= workerEnd ||
					object.Code[relocation.At-3] != 0x48 ||
					object.Code[relocation.At-2] != 0x8d ||
					object.Code[relocation.At-1] != 0x35 {
					return fmt.Errorf("MEMRT3008 maintenance OS-error binding %d is invalid", index)
				}
				osErrorRelocations++
				continue
			}
			remaining, expected := classRelocations[relocation.Name]
			if !expected || remaining == 0 || relocation.Addend != 0 ||
				relocation.At < object.Symbols[1].Offset ||
				object.Code[relocation.At-3] != 0x48 ||
				object.Code[relocation.At-2] != 0x8d ||
				object.Code[relocation.At-1] != 0x15 {
				return fmt.Errorf("MEMRT3008 maintenance union-class binding %d is invalid", index)
			}
			classRelocations[relocation.Name] = remaining - 1
		default:
			return fmt.Errorf("MEMRT3008 maintenance relocation %d has an invalid kind", index)
		}
	}
	for index, seen := range rootSeen {
		if !seen {
			return fmt.Errorf(
				"MEMRT3008 maintenance symbol %d lacks its private root binding",
				index,
			)
		}
	}
	if osErrorRelocations != maintenanceOSErrorRelocationCountV1 {
		return fmt.Errorf("MEMRT3008 maintenance object lacks its OS-error bindings")
	}
	for name, remaining := range classRelocations {
		if remaining != 0 {
			return fmt.Errorf("MEMRT3008 maintenance object lacks union-class binding %q", name)
		}
	}
	return nil
}
