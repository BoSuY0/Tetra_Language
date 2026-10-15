package memrt

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// Lifecycle state is the first aligned dword in the private root. Transitional
// states are admission barriers: later worker/domain/allocator operations must
// enter only while ACTIVE and recheck ACTIVE after publishing their counters.
const (
	linuxX64MemoryLifecycleUninitialized uint32 = iota
	linuxX64MemoryLifecycleInitializing
	linuxX64MemoryLifecycleActive
	linuxX64MemoryLifecycleShuttingDown
	linuxX64MemoryLifecycleShutDown
	// Once any unmap succeeds, rollback to ACTIVE would expose dismantled
	// metadata. Only shutdown retries may enter this state, under the lock.
	linuxX64MemoryLifecycleShutdownPending
)

// buildLinuxX64LifecycleCandidateObject is deliberately package-private. It
// emits executable init_v2 and shutdown_v2 beside the exact v1 provider, but it
// remains an invalid partial provider until every frozen v2 function exists.
func buildLinuxX64LifecycleCandidateObject() (*tobj.Object, error) {
	obj, err := BuildLinuxX64Object()
	if err != nil {
		return nil, err
	}
	emitter := &x64.Emitter{Buf: append([]byte(nil), obj.Code...)}
	obj.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	obj.Relocs = append([]tobj.Reloc(nil), obj.Relocs...)
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		return nil, err
	}
	regions := linuxX64MemoryLifecycleRegions(digests)
	attachLinuxX64LifecycleRegions(obj, regions)
	ctx := memoryRuntimeLifecycleEmitter{
		e: emitter, relocs: &obj.Relocs, digests: digests, regions: regions,
	}
	contracts := runtimeabi.MemoryRuntimeV2SymbolContracts()
	if len(contracts) < 2 ||
		contracts[0].Name != runtimeabi.MemoryRuntimeInitV2Symbol ||
		contracts[1].Name != runtimeabi.MemoryRuntimeShutdownV2Symbol {
		return nil, fmt.Errorf("memory runtime v2 lifecycle contract order changed")
	}
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:         linuxX64MemorySha256Symbol,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ParamSlots:   3,
	})
	emitMemoryRuntimeSha256(ctx)
	for _, contract := range contracts[:2] {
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
		switch contract.Name {
		case runtimeabi.MemoryRuntimeInitV2Symbol:
			emitMemoryRuntimeInitV2(ctx)
		case runtimeabi.MemoryRuntimeShutdownV2Symbol:
			emitMemoryRuntimeShutdownV2(ctx)
		default:
			return nil, fmt.Errorf(
				"unsupported memory runtime lifecycle symbol %q",
				contract.Name,
			)
		}
	}
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:         linuxX64MemoryFreezeTeardownPlanSymbol,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ReturnSlots:  1,
	})
	emitMemoryRuntimeFreezeTeardownPlanV5(ctx)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:         linuxX64MemoryFreezeCoordinatorSymbol,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ReturnSlots:  1,
	})
	emitMemoryRuntimeFreezeCoordinatorV1(ctx)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:         linuxX64MemorySealCoordinatorSymbol,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ReturnSlots:  1,
	})
	emitMemoryRuntimeSealCoordinatorV1(ctx)
	obj.Symbols = append(obj.Symbols, tobj.Symbol{
		Name:         linuxX64MemoryExitCoordinatorSymbol,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ReturnSlots:  1,
	})
	emitMemoryRuntimeExitCoordinatorV1(ctx)
	obj.Code = emitter.Buf
	return obj, nil
}

func emitLinuxX64MemoryRootAddress(e *x64.Emitter) int {
	e.Emit(0x48, 0x8d, 0x3d, 0, 0, 0, 0) // lea rdi, [rip+object_data]
	relocAt := len(e.Buf) - 4
	e.AddRdiImm32(linuxX64MemoryRootAlignment - 1)
	e.AndRdiImm32(-linuxX64MemoryRootAlignment)
	return relocAt
}

// emitMemoryRuntimeInitV2 implements the successor init(out16) contract:
// rdi is the caller's 16-byte MemoryDomainBindingV1 record and rax the only
// return. The record is validated without dereference, the body claims the
// hidden lifecycle control before any root access, and only then is out16
// written: the exact process (domain, authority) pair on OK, zero on every
// other status. ACTIVE re-entry returns the original binding from the root.
func emitMemoryRuntimeInitV2(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	e.PushRbx()
	e.Emit(0x48, 0x89, 0xfb) // mov rbx, rdi
	e.Emit(0x48, 0x85, 0xff) // test rdi, rdi
	nonzeroAt := e.JnzRel32()
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	e.PopRbx()
	e.Ret()
	patchMemoryRuntimeJump(e, nonzeroAt, len(e.Buf))
	e.Emit(0x40, 0xf6, 0xc7, 0x07) // test dil, 7
	alignedAt := e.JzRel32()
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	e.PopRbx()
	e.Ret()
	patchMemoryRuntimeJump(e, alignedAt, len(e.Buf))
	bodyCallAt := e.CallRel32()
	e.TestEaxEax()
	failAt := e.JnzRel32()
	// OK: rdx is the process domain handle. The body does not preserve rdi,
	// so the wrapper resolves the root itself before reading the authority.
	e.Emit(0x48, 0x89, 0x13) // mov [rbx], rdx
	emitMemoryRuntimeRootReloc(ctx.relocs, emitLinuxX64MemoryRootAddress(e))
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	e.Emit(0x48, 0x89, 0x43, 0x08) // mov [rbx+8], rax
	e.XorEaxEax()
	e.PopRbx()
	e.Ret()
	patchMemoryRuntimeJump(e, failAt, len(e.Buf))
	e.Emit(0x48, 0xc7, 0x03, 0, 0, 0, 0)       // mov qword [rbx], 0
	e.Emit(0x48, 0xc7, 0x43, 0x08, 0, 0, 0, 0) // mov qword [rbx+8], 0
	e.PopRbx()
	e.Ret()
	patchMemoryRuntimeJump(e, bodyCallAt, len(e.Buf))
	emitMemoryRuntimeInitBodyV2(ctx)
}

// emitMemoryRuntimeInitBodyV2 is the init subroutine behind the out16
// wrapper: rax=status and rdx=process-root handle on OK. The hidden
// lifecycle authority is claimed before the first root access; an authority
// that is already ACTIVE_NONE1 re-enters through the root path.
func emitMemoryRuntimeInitBodyV2(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	claimActiveAt := emitMemoryRuntimeInitLifecycleClaim(ctx)
	patchMemoryRuntimeJump(e, claimActiveAt, len(e.Buf))
	emitMemoryRuntimeRootReloc(ctx.relocs, emitLinuxX64MemoryRootAddress(e))
	retryAt := len(e.Buf)
	e.XorEaxEax()
	e.MovR8dImm32(linuxX64MemoryLifecycleInitializing)
	emitMemoryRuntimeLockCmpxchgRootState(e)
	initializeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleActive))
	activeAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleInitializing))
	waitInitializingAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShuttingDown))
	waitShutdownAt := e.JzRel32()
	e.CmpEaxImm32(int32(linuxX64MemoryLifecycleShutdownPending))
	notPendingAt := e.JnzRel32()
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	e.XorEdxEdx()
	e.Ret()
	patchMemoryRuntimeJump(e, notPendingAt, len(e.Buf))

	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusShutDown)
	e.XorEdxEdx()
	e.Ret()

	waitAt := len(e.Buf)
	patchMemoryRuntimeJump(e, waitInitializingAt, waitAt)
	patchMemoryRuntimeJump(e, waitShutdownAt, waitAt)
	e.Emit(0xf3, 0x90) // pause
	retryJumpAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, retryJumpAt, retryAt)

	initializeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, initializeAt, initializeTarget)
	emitMemoryRuntimeInitAllocatorAuthorityArena(ctx)
	emitMemoryRuntimeProcessHandle(e)
	e.MovMem64RdiDispRax(linuxX64MemoryRootProcessHandleOffset)
	emitMemoryRuntimeRootDigest(
		e,
		linuxX64MemoryRootProviderDigestOffset,
		runtimeabi.MemoryRuntimeV2FullProviderDigest(),
	)
	emitMemoryRuntimeRootConstants(e, ctx.digests)
	emitMemoryRuntimeRootCacheGovernorCaps(e)
	emitMemoryRuntimeInitLifecycleRoot(ctx)
	emitMemoryRuntimeInitProcessAuthority(e)
	emitMemoryRuntimeInitTypedOwnerDirectory(e)
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleActive)
	emitMemoryRuntimeInitLifecyclePublishActive(ctx)

	activeTarget := len(e.Buf)
	patchMemoryRuntimeJump(e, activeAt, activeTarget)
	emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusOK)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	e.Ret()
}

// emitMemoryRuntimeShutdownV2 is __tetra_memory_shutdown_v2 on the successor
// contract: one generated call from FROZEN_COORDINATOR1 runs the plan-driven
// teardown to ROOT_GONE_COORDINATOR1 and returns OK from registers only.
// UNCLAIMED answers NOT_INITIALIZED and every terminal tuple answers
// SHUT_DOWN without touching the root. ACTIVE (direct shutdown without the
// frozen proof), the bootstrap and quiesce tuples and an in-progress teardown
// (duplicate signal or reentry) are fatal70; shutdown never returns BUSY.
func emitMemoryRuntimeShutdownV2(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	e.PushR12()
	e.PushR13()
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	e.Emit(0x48, 0x8b, 0x00) // mov rax, [rax]: acquire load of the control word
	e.CmpRaxImm32(int32(linuxX64MemoryLifecycleControlFrozen))
	frozenAt := e.JzRel32()
	e.TestRaxRax()
	claimedAt := e.JnzRel32()
	emitMemoryRuntimeShutdownReturn(e, runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, claimedAt, len(e.Buf))
	for _, control := range memoryRuntimeLifecycleTerminalControls() {
		e.CmpRaxImm32(int32(control))
		nextAt := e.JnzRel32()
		emitMemoryRuntimeShutdownReturn(e, runtimeabi.MemoryRuntimeV2StatusShutDown)
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitWorkerFatalDiagnostic(
		e,
		runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
	patchMemoryRuntimeJump(e, frozenAt, len(e.Buf))
	emitMemoryRuntimeShutdownFrozenPlan(ctx)
}

func emitMemoryRuntimeRootReloc(relocs *[]tobj.Reloc, at int) {
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: uint32(at),
	})
}

// emitMemoryRuntimeInitAllocatorAuthorityArena maps the allocator authority
// arena while the root is INITIALIZING and before any other root field is
// written. rdi holds the private root and survives the syscall. When mmap
// fails the root returns to UNINITIALIZED, the lifecycle authority seals
// INIT_ABORTED_NONE1, and the call returns OS_ERROR with the errno detail and
// a zero handle.
func emitMemoryRuntimeInitAllocatorAuthorityArena(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	e.PushRdi()
	e.Emit(0x31, 0xff) // xor edi, edi
	e.Emit(0xbe)       // mov esi, imm32
	emitMemoryRuntimeUint32(e, linuxX64MemoryRootAllocatorAuthorityArenaSize)
	e.MovEdxImm32(3)                                 // PROT_READ | PROT_WRITE
	e.MovR10dImm32(0x22)                             // MAP_PRIVATE | MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d, r9d
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.PopRdi()
	e.TestRaxRax()
	mappedAt := e.JgeRel32()
	e.NegEax()
	e.MovEcxEax()
	emitMemoryRuntimeAtomicState(e, linuxX64MemoryLifecycleUninitialized)
	e.MovRaxRcx()
	e.ShlRaxImm8(32)
	e.MovEcxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.Emit(0x48, 0x09, 0xc8) // or rax, rcx
	emitMemoryRuntimeInitLifecycleAbort(ctx)
	patchMemoryRuntimeJump(e, mappedAt, len(e.Buf))
	e.MovMem64RdiDispRax(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
}

// emitMemoryRuntimeInitProcessAuthority publishes the arena generation, the
// process authority handle and the embedded process authority record, then
// raises AUTHORITY_READY. rdi holds the private root; the process handle is
// already stored in the root.
func emitMemoryRuntimeInitProcessAuthority(e *x64.Emitter) {
	record := linuxX64MemoryRootProcessAuthorityRecordOffset
	emitMemoryRuntimeStoreRootQword(
		e,
		linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset,
		linuxX64MemoryAllocatorAuthorityArenaGenerationInitial,
	)
	emitMemoryRuntimeStoreRootQword(
		e,
		linuxX64MemoryRootProcessAllocatorAuthorityOffset,
		linuxX64MemoryProcessAllocatorAuthorityHandle,
	)
	emitMemoryRuntimeStoreRootQword(
		e,
		record+linuxX64MemoryAllocatorAuthorityControlOffset,
		uint64(linuxX64MemoryProcessAllocatorAuthorityHandle>>32)<<
			linuxX64MemoryAllocatorAuthorityGenerationShift|
			linuxX64MemoryAllocatorAuthorityStateActive,
	)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	e.MovMem64RdiDispRax(
		int32(record + linuxX64MemoryAllocatorAuthorityDomainHandleOffset),
	)
	emitMemoryRuntimeStoreRootDword(
		e,
		record+linuxX64MemoryAllocatorAuthorityProviderIDOffset,
		linuxX64MemoryAllocatorAuthorityProviderID,
	)
	// abi_major (u16) followed by the zero flags (u16) share one dword.
	emitMemoryRuntimeStoreRootDword(
		e,
		record+linuxX64MemoryAllocatorAuthorityABIMajorOffset,
		linuxX64MemoryAllocatorAuthorityABIMajor,
	)
	// The issuer epoch is the root generation that issued the authority.
	emitMemoryRuntimeStoreRootQword(
		e,
		record+linuxX64MemoryAllocatorAuthorityIssuerEpochOffset,
		linuxX64MemoryRootGenerationInitial,
	)
	emitMemoryRuntimeRootDigest(
		e,
		record+linuxX64MemoryAllocatorAuthorityDigestOffset,
		runtimeabi.MemoryRuntimeV2FullProviderDigest(),
	)
	emitMemoryRuntimeOrRootDword(
		e,
		linuxX64MemoryRootFlagsOffset,
		linuxX64MemoryRootFlagAuthorityReady,
	)
}

// emitMemoryRuntimeInitTypedOwnerDirectory initializes the embedded
// MemoryTypedOwnerDirectoryV2: header constants, zero bound mask, six zero
// entries and zero reserved bytes, then releases the directory ACTIVE with
// generation 1 and raises OWNER_DIRECTORY_READY before the root turns
// ACTIVE. The standalone profile expects no bound owner class. rdi holds
// the private root.
func emitMemoryRuntimeInitTypedOwnerDirectory(e *x64.Emitter) {
	directory := linuxX64MemoryRootTypedOwnerDirectoryOffset
	emitMemoryRuntimeStoreRootDword(
		e,
		directory+linuxX64MemoryTypedOwnerDirectoryABIVersionOffset,
		linuxX64MemoryTypedOwnerDirectoryABIVersion,
	)
	emitMemoryRuntimeStoreRootDword(
		e,
		directory+linuxX64MemoryTypedOwnerDirectoryBytesOffset,
		linuxX64MemoryRootTypedOwnerDirectoryBytes,
	)
	emitMemoryRuntimeStoreRootDword(
		e,
		directory+linuxX64MemoryTypedOwnerDirectoryEntryCountOffset,
		linuxX64MemoryTypedOwnerDirectoryEntryCount,
	)
	emitMemoryRuntimeStoreRootDword(
		e,
		directory+linuxX64MemoryTypedOwnerDirectoryEntryBytesOffset,
		linuxX64MemoryTypedOwnerDirectoryEntryBytes,
	)
	emitMemoryRuntimeStoreRootQword(
		e, directory+linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset, 0,
	)
	emitMemoryRuntimeStoreRootQword(
		e, linuxX64MemoryRootExpectedDirectoryBoundMaskOffset, 0,
	)
	// Zero reserved_zero0 and the six entries in one pass: 672 bytes.
	zeroFrom := directory + linuxX64MemoryTypedOwnerDirectoryReservedZeroOffset
	zeroQwords := (linuxX64MemoryRootTypedOwnerDirectoryBytes -
		linuxX64MemoryTypedOwnerDirectoryReservedZeroOffset) / 8
	e.PushRdi()
	e.Emit(0x48, 0x8d, 0xbf) // lea rdi, [rdi+disp32]
	emitMemoryRuntimeUint32(e, uint32(zeroFrom))
	e.XorEaxEax()
	e.MovEcxImm32(uint32(zeroQwords))
	e.Emit(0xf3, 0x48, 0xab) // rep stosq
	e.PopRdi()
	// An entry is EMPTY at generation one, never all-zero: the binder CASes
	// EMPTY to BINDING on the full control word, so a zero generation would
	// reject every first binding.
	for entry := 0; entry < linuxX64MemoryTypedOwnerDirectoryEntryCount; entry++ {
		emitMemoryRuntimeStoreRootQword(
			e,
			directory+linuxX64MemoryTypedOwnerDirectoryEntriesOffset+
				entry*linuxX64MemoryTypedOwnerDirectoryEntryBytes+
				linuxX64MemoryTypedOwnerEntryControlOffset,
			uint64(linuxX64MemoryTypedOwnerDirectoryGenerationInitial)<<
				linuxX64MemoryTypedOwnerDirectoryGenerationShift|
				linuxX64MemoryTypedOwnerEntryStateEmpty,
		)
	}
	emitMemoryRuntimeStoreRootQword(
		e,
		directory+linuxX64MemoryTypedOwnerDirectoryControlOffset,
		linuxX64MemoryTypedOwnerDirectoryActiveControl,
	)
	emitMemoryRuntimeOrRootDword(
		e,
		linuxX64MemoryRootFlagsOffset,
		linuxX64MemoryRootFlagOwnerDirectoryReady,
	)
}

func emitMemoryRuntimeShutdownReturn(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	emitMemoryRuntimeV2Status(e, status)
	e.PopR13()
	e.PopR12()
	e.Ret()
}

// emitMemoryRuntimeAtomicState publishes the root lifecycle dword with rdi
// holding the private root base.
func emitMemoryRuntimeAtomicState(e *x64.Emitter, state uint32) {
	e.MovR8dImm32(state)
	e.Emit(0x44, 0x87, 0x47, linuxX64MemoryRootStateOffset) // xchg [rdi+state], r8d
}

// emitMemoryRuntimeLockCmpxchgRootState compares eax with the root lifecycle
// dword and stores r8d on match, with rdi holding the private root base.
func emitMemoryRuntimeLockCmpxchgRootState(e *x64.Emitter) {
	e.Emit(0xf0, 0x44, 0x0f, 0xb1, 0x47, linuxX64MemoryRootStateOffset)
}

func emitMemoryRuntimeUint32(e *x64.Emitter, value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	e.Emit(raw[:]...)
}

func emitMemoryRuntimeV2Status(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	word := runtimeabi.PackMemoryRuntimeV2Status(status, 0)
	if word > uint64(^uint32(0)) {
		panic("memory runtime v2 status does not fit the frozen zero-detail word")
	}
	e.MovEaxImm32(uint32(word))
}

func emitMemoryRuntimeRootDigest(e *x64.Emitter, offset int, digest [32]byte) {
	for word := 0; word < len(digest)/8; word++ {
		emitMemoryRuntimeMovabsRax(e, binary.LittleEndian.Uint64(digest[word*8:]))
		e.MovMem64RdiDispRax(int32(offset + word*8))
	}
}

func emitMemoryRuntimeMovabsRax(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xb8) // movabs rax, imm64
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.Emit(raw[:]...)
}

func emitMemoryRuntimeStoreRootQword(e *x64.Emitter, offset int, value uint64) {
	emitMemoryRuntimeMovabsRax(e, value)
	e.MovMem64RdiDispRax(int32(offset))
}

func emitMemoryRuntimeStoreRootDword(e *x64.Emitter, offset int, value uint32) {
	e.Emit(0xc7, 0x87) // mov dword [rdi+disp32], imm32
	emitMemoryRuntimeUint32(e, uint32(offset))
	emitMemoryRuntimeUint32(e, value)
}

func emitMemoryRuntimeOrRootDword(e *x64.Emitter, offset int, mask uint32) {
	e.Emit(0x81, 0x8f) // or dword [rdi+disp32], imm32
	emitMemoryRuntimeUint32(e, uint32(offset))
	emitMemoryRuntimeUint32(e, mask)
}

func emitMemoryRuntimeAndRootDword(e *x64.Emitter, offset int, mask uint32) {
	e.Emit(0x81, 0xa7) // and dword [rdi+disp32], imm32
	emitMemoryRuntimeUint32(e, uint32(offset))
	emitMemoryRuntimeUint32(e, mask)
}

// memoryRootLeafDigests carries the layout digests that init publishes into
// the process root. Each one is the SHA-256 of the compiled successor leaf.
type memoryRootLeafDigests struct {
	allocatorAuthority  [32]byte
	processRoot         [32]byte
	domainOwner         [32]byte
	typedOwnerDirectory [32]byte
	lifecycleBinding    [32]byte
	statusABI           [32]byte
}

func resolveMemoryRootLeafDigests() (memoryRootLeafDigests, error) {
	var out memoryRootLeafDigests
	targets := []struct {
		schema string
		into   *[32]byte
	}{
		{runtimeabi.MemrtSuccessorAllocatorAuthorityLayoutSchemaV1, &out.allocatorAuthority},
		{runtimeabi.MemrtSuccessorProcessRootLayoutSchemaV2, &out.processRoot},
		{runtimeabi.MemrtSuccessorDomainOwnerLayoutSchemaV1, &out.domainOwner},
		{runtimeabi.MemrtSuccessorTypedOwnerDirectorySchemaV2, &out.typedOwnerDirectory},
		{runtimeabi.MemrtSuccessorLifecycleBindingSchemaV1, &out.lifecycleBinding},
		{runtimeabi.MemrtSuccessorStatusABISchemaV2, &out.statusABI},
	}
	leaves := runtimeabi.MemrtSuccessorContractLeavesV3()
	for _, target := range targets {
		found := false
		for _, leaf := range leaves {
			if leaf.Schema != target.schema {
				continue
			}
			raw, err := hex.DecodeString(leaf.LeafSHA256)
			if err != nil || len(raw) != 32 {
				return out, fmt.Errorf("memory runtime leaf %q digest is malformed", leaf.Schema)
			}
			copy(target.into[:], raw)
			found = true
			break
		}
		if !found {
			return out, fmt.Errorf("memory runtime leaf %q is absent", target.schema)
		}
	}
	return out, nil
}

// emitMemoryRuntimeRootConstants publishes every leaf-declared constant field of
// tetra.memrt.process-root-layout.v2 while rdi holds the private root base and
// the root is still INITIALIZING. Fields owned by later successor steps stay
// zero: teardown, lifecycle, island, kernel and maintenance digests.
func emitMemoryRuntimeRootConstants(e *x64.Emitter, digests memoryRootLeafDigests) {
	emitMemoryRuntimeStoreRootDword(
		e, linuxX64MemoryRootABIVersionOffset, linuxX64MemoryRootABIVersion,
	)
	emitMemoryRuntimeStoreRootDword(
		e, linuxX64MemoryRootBytesOffset, linuxX64MemoryRootBytes,
	)
	for _, field := range []struct {
		offset int
		value  uint64
	}{
		{linuxX64MemoryRootGenerationOffset, linuxX64MemoryRootGenerationInitial},
		{linuxX64MemoryRootRemoteArenaBytesOffset, linuxX64MemoryRemoteArenaBytes},
		{linuxX64MemoryRootMaxLiveCountOffset, linuxX64MemoryRootMaxLiveCount},
		{linuxX64MemoryRootMaxLiveLogicalBytesOffset, linuxX64MemoryRootMaxLiveLogicalBytes},
		{linuxX64MemoryRootAllocatorAuthorityArenaBytesOffset,
			linuxX64MemoryRootAllocatorAuthorityArenaSize},
		{linuxX64MemoryRootTeardownPlanBytesOffset, linuxX64MemoryRootTeardownPlanSize},
		{linuxX64MemoryRootDomainArenaBytesOffset, linuxX64MemoryDomainArenaBytes},
		{linuxX64MemoryRootIslandDebugVirtualCapOffset, linuxX64MemoryRootIslandDebugVirtualCap},
		{linuxX64MemoryRootIslandDebugMappingCapOffset, linuxX64MemoryRootIslandDebugMappingCap},
	} {
		emitMemoryRuntimeStoreRootQword(e, field.offset, field.value)
	}
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{linuxX64MemoryRootAllocatorAuthorityCountOffset,
			linuxX64MemoryRootAllocatorAuthorityCount},
		{linuxX64MemoryRootLifecycleAuthorityBytesOffset,
			linuxX64MemoryRootLifecycleAuthoritySize},
		{linuxX64MemoryRootLifecycleMutableBytesOffset,
			linuxX64MemoryRootLifecycleMutableSize},
	} {
		emitMemoryRuntimeStoreRootDword(e, field.offset, field.value)
	}
	emitMemoryRuntimeRootDigest(
		e, linuxX64MemoryRootAllocatorAuthorityLayoutDigestOffset, digests.allocatorAuthority,
	)
	emitMemoryRuntimeRootDigest(
		e, linuxX64MemoryRootProcessRootLayoutDigestOffset, digests.processRoot,
	)
	emitMemoryRuntimeRootDigest(
		e, linuxX64MemoryRootDomainOwnerLayoutDigestOffset, digests.domainOwner,
	)
	// The maintenance and remote-route lane re-derives MemrtRemoteRouteV1 from
	// the root and refuses to touch the arena unless this digest already
	// matches, so the root must carry it before it leaves INITIALIZING.
	emitMemoryRuntimeRootDigest(
		e,
		linuxX64MemoryRootRemoteRouteLayoutDigestOffset,
		runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1(),
	)
}

// emitMemoryRuntimeRootCacheGovernorCaps publishes the two process-wide cache
// caps while rdi holds the private root base. The layout leaf leaves both
// fields unvalued because they scale with the worker count; the standalone
// profile runs one execution worker, so P=1 fixes them at build time. The
// cache governor and the maintenance drain lane both refuse to admit a
// reservation against a zero cap, so they must be published before the root
// leaves INITIALIZING.
func emitMemoryRuntimeRootCacheGovernorCaps(e *x64.Emitter) {
	emitMemoryRuntimeStoreRootQword(
		e,
		linuxX64MemoryRootCachedVirtualCapOffset,
		linuxX64MemoryProcessCacheVirtualPerWorker,
	)
	emitMemoryRuntimeStoreRootQword(
		e,
		linuxX64MemoryRootCachedMappingCapOffset,
		linuxX64MemoryProcessCacheMappingPerWorker,
	)
}

func emitMemoryRuntimeProcessHandle(e *x64.Emitter) {
	e.Emit(0x48, 0xb8) // movabs rax, frozen process root domain handle
	var raw [8]byte
	binary.LittleEndian.PutUint64(
		raw[:],
		runtimeabi.MemoryProcessRootDomainHandleV2,
	)
	e.Emit(raw[:]...)
}
