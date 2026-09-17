package memrt

import (
	"crypto/sha256"
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// tetra.memrt.lifecycle-binding.v1 hidden regions. The read-only section
// carries the lifecycle profile and the teardown configuration record; the
// NOBITS section carries the authority+mutable control page, the evidence page
// and the teardown plan. Every offset is an object-local section offset that
// the linker resolves through RelocRDataDisp32 and RelocBSSDisp32.
const (
	linuxX64MemoryLifecycleRDataAlign          = 64
	linuxX64MemoryLifecycleProfileOffset       = 0
	linuxX64MemoryLifecycleProfileBytes        = 256
	linuxX64MemoryLifecycleConfigurationOffset = 256
	linuxX64MemoryLifecycleConfigurationBytes  = 512
	linuxX64MemoryLifecycleRDataBytes          = 1056

	linuxX64MemoryLifecycleBSSAlign          = 4096
	linuxX64MemoryLifecycleAuthorityOffset   = 0
	linuxX64MemoryLifecycleAuthorityBytes    = 256
	linuxX64MemoryLifecycleMutableOffset     = 256
	linuxX64MemoryLifecycleMutableBytes      = 192
	linuxX64MemoryLifecycleControlPageBytes  = 4096
	linuxX64MemoryLifecycleEvidenceOffset    = 4096
	linuxX64MemoryLifecycleEvidenceBytes     = 1344
	linuxX64MemoryLifecycleEvidencePageBytes = 4096
	linuxX64MemoryLifecyclePlanOffset        = 8192
	linuxX64MemoryLifecyclePlanBytes         = 525376
	linuxX64MemoryLifecyclePlanPageBytes     = 528384
	linuxX64MemoryLifecycleBSSBytes          = 536576
)

// Lifecycle profile record (profile_layout, 256 bytes, RData).
const (
	linuxX64MemoryLifecycleProfileABIVersionOffset            = 0
	linuxX64MemoryLifecycleProfileBytesOffset                 = 4
	linuxX64MemoryLifecycleProfileKindOffset                  = 8
	linuxX64MemoryLifecycleProfileReservedZeroOffset          = 12
	linuxX64MemoryLifecycleProfileBindingDigestOffset         = 16
	linuxX64MemoryLifecycleProfileProviderDigestOffset        = 48
	linuxX64MemoryLifecycleProfileMaintenanceDigestOffset     = 80
	linuxX64MemoryLifecycleProfileKernelDigestOffset          = 112
	linuxX64MemoryLifecycleProfileCapabilityUnionDigestOffset = 144
	linuxX64MemoryLifecycleProfileRegistryDigestOffset        = 176
	linuxX64MemoryLifecycleProfileExpectedBoundMaskOffset     = 208
	linuxX64MemoryLifecycleProfileExpectedExternalMaskOffset  = 212
	linuxX64MemoryLifecycleProfileStatusDigestOffset          = 216
	linuxX64MemoryLifecycleProfileTailZeroOffset              = 248

	linuxX64MemoryLifecycleProfileABIVersion     = 1
	linuxX64MemoryLifecycleProfileStandalone     = 1
	linuxX64MemoryLifecycleProfileKernelCombined = 2
)

// Teardown configuration record v3 (512 bytes, RData). The memrt builder is
// the link-time producer of this record for the standalone profile.
const (
	linuxX64MemoryLifecycleConfigurationABIVersionOffset            = 0
	linuxX64MemoryLifecycleConfigurationBytesOffset                 = 4
	linuxX64MemoryLifecycleConfigurationTargetIDOffset              = 8
	linuxX64MemoryLifecycleConfigurationPageBytesOffset             = 12
	linuxX64MemoryLifecycleConfigurationBindingDigestOffset         = 16
	linuxX64MemoryLifecycleConfigurationProviderDigestOffset        = 48
	linuxX64MemoryLifecycleConfigurationStatusDigestOffset          = 80
	linuxX64MemoryLifecycleConfigurationProcessRootDigestOffset     = 112
	linuxX64MemoryLifecycleConfigurationDomainOwnerDigestOffset     = 144
	linuxX64MemoryLifecycleConfigurationAllocatorDigestOffset       = 176
	linuxX64MemoryLifecycleConfigurationDirectoryDigestOffset       = 208
	linuxX64MemoryLifecycleConfigurationRemoteRouteDigestOffset     = 240
	linuxX64MemoryLifecycleConfigurationIslandLayoutDigestOffset    = 272
	linuxX64MemoryLifecycleConfigurationIslandProviderDigestOffset  = 304
	linuxX64MemoryLifecycleConfigurationKernelDigestOffset          = 336
	linuxX64MemoryLifecycleConfigurationRegistryDigestOffset        = 368
	linuxX64MemoryLifecycleConfigurationCapabilityUnionDigestOffset = 400
	linuxX64MemoryLifecycleConfigurationProfileOffset               = 432
	linuxX64MemoryLifecycleConfigurationCachedMappingCapOffset      = 436
	linuxX64MemoryLifecycleConfigurationRetainedIslandCapOffset     = 440
	linuxX64MemoryLifecycleConfigurationPlanCapacityOffset          = 444
	linuxX64MemoryLifecycleConfigurationMaxLiveEntriesOffset        = 448
	linuxX64MemoryLifecycleConfigurationExternalCapacityOffset      = 452
	linuxX64MemoryLifecycleConfigurationRootBytesOffset             = 456
	linuxX64MemoryLifecycleConfigurationPlanEntryBytesOffset        = 460
	linuxX64MemoryLifecycleConfigurationProcessLiveCapOffset        = 464
	linuxX64MemoryLifecycleConfigurationIslandVirtualCapOffset      = 472
	linuxX64MemoryLifecycleConfigurationExpectedPresentMaskOffset   = 480
	linuxX64MemoryLifecycleConfigurationExpectedBoundMaskOffset     = 488

	linuxX64MemoryLifecycleConfigurationABIVersion       = 3
	linuxX64MemoryLifecycleConfigurationTargetID         = 1
	linuxX64MemoryLifecycleConfigurationPageBytes        = 4096
	linuxX64MemoryLifecycleConfigurationCachedMappingCap = 8192
	linuxX64MemoryLifecycleConfigurationRetainedIsland   = 4096
	linuxX64MemoryLifecycleConfigurationPlanCapacity     = 4104
	linuxX64MemoryLifecycleConfigurationExternalCapacity = 5
	linuxX64MemoryLifecycleConfigurationPlanEntryBytes   = 128
	linuxX64MemoryLifecycleConfigurationProcessLiveCap   = 4294967296
)

// Lifecycle authority record (authority_layout, 256 bytes, NOBITS).
const (
	linuxX64MemoryLifecycleAuthorityControlOffset          = 0
	linuxX64MemoryLifecycleAuthorityStorageBaseOffset      = 8
	linuxX64MemoryLifecycleAuthorityStorageBytesOffset     = 16
	linuxX64MemoryLifecycleAuthorityProfileOffset          = 24
	linuxX64MemoryLifecycleAuthorityMainTIDOffset          = 28
	linuxX64MemoryLifecycleAuthorityKernelHandleOffset     = 32
	linuxX64MemoryLifecycleAuthorityRootGenerationOffset   = 40
	linuxX64MemoryLifecycleAuthorityManifestDigestOffset   = 48
	linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset  = 80
	linuxX64MemoryLifecycleAuthorityExternalPlanOffset     = 112
	linuxX64MemoryLifecycleAuthorityExternalProgressOffset = 144
	linuxX64MemoryLifecycleAuthorityExternalCursorOffset   = 176
	linuxX64MemoryLifecycleAuthorityExternalStateOffset    = 180
	linuxX64MemoryLifecycleAuthorityExternalErrnoOffset    = 184
	linuxX64MemoryLifecycleAuthorityExternalUnmapOffset    = 188
	linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset = 192
	linuxX64MemoryLifecycleAuthorityPreRetryCountOffset    = 200
	linuxX64MemoryLifecycleAuthorityPreRetryMaxOffset      = 204
	linuxX64MemoryLifecycleAuthorityPreDeadlineOffset      = 208
	linuxX64MemoryLifecycleAuthorityPostRetryCountOffset   = 216
	linuxX64MemoryLifecycleAuthorityPostRetryMaxOffset     = 220
	linuxX64MemoryLifecycleAuthorityPostDeadlineOffset     = 224
	linuxX64MemoryLifecycleAuthorityLastClockOffset        = 232
	linuxX64MemoryLifecycleAuthorityLastStatusOffset       = 240
	linuxX64MemoryLifecycleAuthorityReservedZeroOffset     = 244

	linuxX64MemoryLifecycleAuthorityRootGenerationInitial = 1
)

// Authority control word: state bits 0..7, writer bits 8..9, reserved bits
// 10..15 zero, generation bits 16..63 (exactly 1 after the only claim).
const (
	linuxX64MemoryLifecycleAuthorityStateMask         = 0xff
	linuxX64MemoryLifecycleAuthorityWriterShift       = 8
	linuxX64MemoryLifecycleAuthorityWriterMask        = 0x3 << 8
	linuxX64MemoryLifecycleAuthorityReservedMask      = 0xfc00
	linuxX64MemoryLifecycleAuthorityGenerationShift   = 16
	linuxX64MemoryLifecycleAuthorityGenerationInitial = 1

	linuxX64MemoryLifecycleStateUnclaimed        = 0
	linuxX64MemoryLifecycleStateClaiming         = 1
	linuxX64MemoryLifecycleStateInitializing     = 2
	linuxX64MemoryLifecycleStateAuthorityActive  = 3
	linuxX64MemoryLifecycleStateQuiescing        = 4
	linuxX64MemoryLifecycleStateFreezing         = 5
	linuxX64MemoryLifecycleStateFrozen           = 6
	linuxX64MemoryLifecycleStateTeardown         = 7
	linuxX64MemoryLifecycleStateRootCommit       = 8
	linuxX64MemoryLifecycleStateRootGone         = 9
	linuxX64MemoryLifecycleStateExternalTeardown = 10
	linuxX64MemoryLifecycleStateEvidence         = 11
	linuxX64MemoryLifecycleStateSealed           = 12
	linuxX64MemoryLifecycleStateInitAborted      = 13

	linuxX64MemoryLifecycleWriterNone        = 0
	linuxX64MemoryLifecycleWriterCoordinator = 1
	linuxX64MemoryLifecycleWriterMemrt       = 2
	linuxX64MemoryLifecycleWriterEvidence    = 3
)

// Exact control tuples of the standalone lifecycle at generation 1.
const (
	linuxX64MemoryLifecycleControlUnclaimed = 0
	linuxX64MemoryLifecycleControlClaiming  = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterCoordinator<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateClaiming
	linuxX64MemoryLifecycleControlInitializing = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterMemrt<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateInitializing
	linuxX64MemoryLifecycleControlActive = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleStateAuthorityActive
	linuxX64MemoryLifecycleControlQuiescing = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterCoordinator<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateQuiescing
	linuxX64MemoryLifecycleControlFreezing = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterCoordinator<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateFreezing
	linuxX64MemoryLifecycleControlFrozen = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterCoordinator<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateFrozen
	linuxX64MemoryLifecycleControlTeardown = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterMemrt<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateTeardown
	linuxX64MemoryLifecycleControlRootCommit = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterMemrt<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateRootCommit
	linuxX64MemoryLifecycleControlRootGone = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterCoordinator<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateRootGone
	linuxX64MemoryLifecycleControlExternalTeardown = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterCoordinator<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateExternalTeardown
	linuxX64MemoryLifecycleControlEvidence = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleWriterEvidence<<linuxX64MemoryLifecycleAuthorityWriterShift |
		linuxX64MemoryLifecycleStateEvidence
	linuxX64MemoryLifecycleControlSealed = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleStateSealed
	linuxX64MemoryLifecycleControlInitAborted = uint64(
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)<<linuxX64MemoryLifecycleAuthorityGenerationShift |
		linuxX64MemoryLifecycleStateInitAborted
)

const linuxSysGettid = 186

// memoryRuntimeLifecycleRegions carries the link-time read-only records of the
// lifecycle binding and their digests. The profile digest and the
// configuration digest are the SHA-256 of the exact record bytes.
type memoryRuntimeLifecycleRegions struct {
	rdata               []byte
	profileDigest       [32]byte
	configurationDigest [32]byte
}

// memoryRuntimeLifecycleEmitter binds the init/shutdown emitters to the
// relocation sink of the provider object and to the lifecycle records.
type memoryRuntimeLifecycleEmitter struct {
	e       *x64.Emitter
	relocs  *[]tobj.Reloc
	digests memoryRootLeafDigests
	regions memoryRuntimeLifecycleRegions
}

// linuxX64MemoryLifecycleRegions builds the standalone profile and the
// teardown configuration record from the compiled successor leaves.
//
// Standalone limits: the maintenance and kernel digests are zero by contract.
// The capability-union, object-contract-registry, remote-route and island
// digests are zero because no compiled leaf publishes them yet; the digests
// over the record bytes are therefore digests of this partial record.
func linuxX64MemoryLifecycleRegions(
	digests memoryRootLeafDigests,
) memoryRuntimeLifecycleRegions {
	rdata := make([]byte, linuxX64MemoryLifecycleRDataBytes)
	profile := rdata[linuxX64MemoryLifecycleProfileOffset:][:linuxX64MemoryLifecycleProfileBytes]
	provider := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	putU32 := func(buf []byte, offset int, value uint32) {
		binary.LittleEndian.PutUint32(buf[offset:], value)
	}
	putU64 := func(buf []byte, offset int, value uint64) {
		binary.LittleEndian.PutUint64(buf[offset:], value)
	}
	putU32(profile, linuxX64MemoryLifecycleProfileABIVersionOffset,
		linuxX64MemoryLifecycleProfileABIVersion)
	putU32(profile, linuxX64MemoryLifecycleProfileBytesOffset,
		linuxX64MemoryLifecycleProfileBytes)
	putU32(profile, linuxX64MemoryLifecycleProfileKindOffset,
		linuxX64MemoryLifecycleProfileStandalone)
	copy(profile[linuxX64MemoryLifecycleProfileBindingDigestOffset:],
		digests.lifecycleBinding[:])
	copy(profile[linuxX64MemoryLifecycleProfileProviderDigestOffset:], provider[:])
	copy(profile[linuxX64MemoryLifecycleProfileStatusDigestOffset:], digests.statusABI[:])

	configuration := rdata[linuxX64MemoryLifecycleConfigurationOffset:]
	configuration = configuration[:linuxX64MemoryLifecycleConfigurationBytes]
	putU32(configuration, linuxX64MemoryLifecycleConfigurationABIVersionOffset,
		linuxX64MemoryLifecycleConfigurationABIVersion)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationBytesOffset,
		linuxX64MemoryLifecycleConfigurationBytes)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationTargetIDOffset,
		linuxX64MemoryLifecycleConfigurationTargetID)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationPageBytesOffset,
		linuxX64MemoryLifecycleConfigurationPageBytes)
	for _, digest := range []struct {
		offset int
		value  [32]byte
	}{
		{linuxX64MemoryLifecycleConfigurationBindingDigestOffset, digests.lifecycleBinding},
		{linuxX64MemoryLifecycleConfigurationProviderDigestOffset, provider},
		{linuxX64MemoryLifecycleConfigurationStatusDigestOffset, digests.statusABI},
		{linuxX64MemoryLifecycleConfigurationProcessRootDigestOffset, digests.processRoot},
		{linuxX64MemoryLifecycleConfigurationDomainOwnerDigestOffset, digests.domainOwner},
		{linuxX64MemoryLifecycleConfigurationAllocatorDigestOffset,
			digests.allocatorAuthority},
		{linuxX64MemoryLifecycleConfigurationDirectoryDigestOffset,
			digests.typedOwnerDirectory},
	} {
		copy(configuration[digest.offset:], digest.value[:])
	}
	putU32(configuration, linuxX64MemoryLifecycleConfigurationProfileOffset,
		linuxX64MemoryLifecycleProfileStandalone)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationCachedMappingCapOffset,
		linuxX64MemoryLifecycleConfigurationCachedMappingCap)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationRetainedIslandCapOffset,
		linuxX64MemoryLifecycleConfigurationRetainedIsland)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationPlanCapacityOffset,
		linuxX64MemoryLifecycleConfigurationPlanCapacity)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationMaxLiveEntriesOffset,
		linuxX64MemoryLifecycleConfigurationPlanCapacity)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationExternalCapacityOffset,
		linuxX64MemoryLifecycleConfigurationExternalCapacity)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationRootBytesOffset,
		linuxX64MemoryRootBytes)
	putU32(configuration, linuxX64MemoryLifecycleConfigurationPlanEntryBytesOffset,
		linuxX64MemoryLifecycleConfigurationPlanEntryBytes)
	putU64(configuration, linuxX64MemoryLifecycleConfigurationProcessLiveCapOffset,
		linuxX64MemoryLifecycleConfigurationProcessLiveCap)

	linuxX64MemorySha256Tables(rdata)
	return memoryRuntimeLifecycleRegions{
		rdata:               rdata,
		profileDigest:       sha256.Sum256(profile),
		configurationDigest: sha256.Sum256(configuration),
	}
}

// attachLinuxX64LifecycleRegions declares the lifecycle read-only and NOBITS
// sections on a provider object.
func attachLinuxX64LifecycleRegions(
	obj *tobj.Object,
	regions memoryRuntimeLifecycleRegions,
) {
	obj.RData = append([]byte(nil), regions.rdata...)
	obj.RDataAlign = linuxX64MemoryLifecycleRDataAlign
	obj.BSSBytes = linuxX64MemoryLifecycleBSSBytes
	obj.BSSAlign = linuxX64MemoryLifecycleBSSAlign
}

func emitMemoryRuntimeBSSReloc(relocs *[]tobj.Reloc, at int, offset uint32) {
	*relocs = append(*relocs, tobj.Reloc{
		Kind: tobj.RelocBSSDisp32, At: uint32(at), Addend: offset,
	})
}

// emitMemoryRuntimeLifecycleAuthorityToRsi loads the hidden authority
// record address into rsi (RIP-relative, hidden symbol lookup only).
func emitMemoryRuntimeLifecycleAuthorityToRsi(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitMemoryRuntimeBSSReloc(relocs, e.LeaRsiRipDisp(), linuxX64MemoryLifecycleAuthorityOffset)
}

func emitMemoryRuntimeLifecycleAuthorityToRax(e *x64.Emitter, relocs *[]tobj.Reloc) {
	emitMemoryRuntimeBSSReloc(relocs, e.LeaRaxRipDisp(), linuxX64MemoryLifecycleAuthorityOffset)
}

// emitMemoryRuntimeLifecycleLockCmpxchgRsi compares rax with the authority
// control at [rsi] and stores rcx on match (full-word release CAS).
func emitMemoryRuntimeLifecycleLockCmpxchgRsi(e *x64.Emitter) {
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0e) // lock cmpxchg [rsi], rcx
}

func emitMemoryRuntimeLifecycleStoreRsiQword(e *x64.Emitter, offset int, value uint32) {
	e.Emit(0x48, 0xc7, 0x86) // mov qword [rsi+disp32], simm32
	emitMemoryRuntimeUint32(e, uint32(offset))
	emitMemoryRuntimeUint32(e, value)
}

func emitMemoryRuntimeLifecycleStoreRsiDword(e *x64.Emitter, offset int, value uint32) {
	e.Emit(0xc7, 0x86) // mov dword [rsi+disp32], imm32
	emitMemoryRuntimeUint32(e, uint32(offset))
	emitMemoryRuntimeUint32(e, value)
}

// emitMemoryRuntimeLifecycleFatal terminates the process with the lifecycle
// authority diagnostic (fatal70).
func emitMemoryRuntimeLifecycleFatal(e *x64.Emitter) {
	emitWorkerFatalDiagnostic(
		e,
		runtimeabi.MemoryRuntimeV2LifecycleAuthorityFatalDiagnosticCode,
		runtimeabi.MemoryRuntimeV2LifecycleFatalMessage,
	)
}

// memoryRuntimeLifecycleTerminalControls lists the terminal tuples that
// answer shutdown and the exit coordinator with SHUT_DOWN and no mutation:
// INIT_ABORTED_NONE1 and every tuple at or after ROOT_GONE_COORDINATOR1.
func memoryRuntimeLifecycleTerminalControls() []uint64 {
	return []uint64{
		linuxX64MemoryLifecycleControlInitAborted,
		linuxX64MemoryLifecycleControlRootGone,
		linuxX64MemoryLifecycleControlExternalTeardown,
		linuxX64MemoryLifecycleControlEvidence,
		linuxX64MemoryLifecycleControlSealed,
	}
}

// memoryRuntimeLifecycleShutDownControls lists the exact tuples that answer
// every provider entry with SHUT_DOWN and no mutation: quiescing, freezing,
// frozen, teardown in progress and every terminal state.
func memoryRuntimeLifecycleShutDownControls() []uint64 {
	return []uint64{
		linuxX64MemoryLifecycleControlQuiescing,
		linuxX64MemoryLifecycleControlFreezing,
		linuxX64MemoryLifecycleControlFrozen,
		linuxX64MemoryLifecycleControlTeardown,
		linuxX64MemoryLifecycleControlRootCommit,
		linuxX64MemoryLifecycleControlRootGone,
		linuxX64MemoryLifecycleControlExternalTeardown,
		linuxX64MemoryLifecycleControlEvidence,
		linuxX64MemoryLifecycleControlSealed,
		linuxX64MemoryLifecycleControlInitAborted,
	}
}

// emitMemoryRuntimeLifecycleGate is the entry_lifecycle_first acquire load of
// the hidden authority control that every v2 extension symbol performs before
// it dereferences the root. rax is clobbered; ret emits the caller's status
// return. UNCLAIMED answers NOT_INITIALIZED, ACTIVE_NONE1 proceeds, the
// shutdown tuples answer SHUT_DOWN and any other word is fatal70.
//
// CLAIMING_COORDINATOR1 and MEMRT_INITIALIZING_MEMRT1 are fatal70: only the
// claiming init owns those tuples, so any other caller observing them races
// the generated bootstrap and must not wait for it.
func emitMemoryRuntimeLifecycleGate(
	e *x64.Emitter,
	relocs *[]tobj.Reloc,
	ret func(status runtimeabi.MemoryRuntimeV2StatusCode),
) {
	emitMemoryRuntimeLifecycleAuthorityToRax(e, relocs)
	e.Emit(0x48, 0x8b, 0x00) // mov rax, [rax]: acquire load of the control word
	e.CmpRaxImm32(int32(linuxX64MemoryLifecycleControlActive))
	activeAt := e.JzRel32()
	e.TestRaxRax()
	claimedAt := e.JnzRel32()
	ret(runtimeabi.MemoryRuntimeV2StatusNotInitialized)
	patchMemoryRuntimeJump(e, claimedAt, len(e.Buf))
	for _, control := range memoryRuntimeLifecycleShutDownControls() {
		e.CmpRaxImm32(int32(control))
		nextAt := e.JnzRel32()
		ret(runtimeabi.MemoryRuntimeV2StatusShutDown)
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitMemoryRuntimeLifecycleFatal(e)
	patchMemoryRuntimeJump(e, activeAt, len(e.Buf))
}

// emitMemoryRuntimeInitLifecycleClaim performs the standalone claim
// UNCLAIMED_NONE0 -> CLAIMING_COORDINATOR1 -> MEMRT_INITIALIZING_MEMRT1 and
// writes the claim fields before the release CAS. It returns the jump to
// patch for an authority that is already ACTIVE_NONE1 (re-entry through the
// root path). A second init that observes CLAIMING_COORDINATOR1 or
// MEMRT_INITIALIZING_MEMRT1 is fatal70; only a lost claim CAS retries.
// rax, rcx, rdx and rsi are clobbered; rdi is untouched.
func emitMemoryRuntimeInitLifecycleClaim(ctx memoryRuntimeLifecycleEmitter) int {
	e := ctx.e
	retryAt := len(e.Buf)
	emitMemoryRuntimeLifecycleAuthorityToRsi(e, ctx.relocs)
	e.Emit(0x48, 0x8b, 0x06) // mov rax, [rsi]: acquire load of the control word
	e.CmpRaxImm32(int32(linuxX64MemoryLifecycleControlActive))
	activeAt := e.JzRel32()
	e.TestRaxRax()
	claimedAt := e.JnzRel32()
	e.MovEcxImm32(uint32(linuxX64MemoryLifecycleControlClaiming))
	emitMemoryRuntimeLifecycleLockCmpxchgRsi(e)
	lostAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, lostAt, retryAt)
	e.Emit(0x48, 0x8d, 0x86) // lea rax, [rsi+mutable]
	emitMemoryRuntimeUint32(
		e,
		uint32(linuxX64MemoryLifecycleMutableOffset-linuxX64MemoryLifecycleAuthorityOffset),
	)
	e.Emit(0x48, 0x89, 0x86) // mov [rsi+storage_base], rax
	emitMemoryRuntimeUint32(e, linuxX64MemoryLifecycleAuthorityStorageBaseOffset)
	emitMemoryRuntimeLifecycleStoreRsiQword(
		e, linuxX64MemoryLifecycleAuthorityStorageBytesOffset, linuxX64MemoryLifecycleMutableBytes,
	)
	emitMemoryRuntimeLifecycleStoreRsiDword(
		e, linuxX64MemoryLifecycleAuthorityProfileOffset, linuxX64MemoryLifecycleProfileStandalone,
	)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	e.Emit(0x89, 0x86) // mov [rsi+main_tid], eax
	emitMemoryRuntimeUint32(e, linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	emitMemoryRuntimeLifecycleStoreRsiQword(
		e,
		linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		linuxX64MemoryLifecycleAuthorityRootGenerationInitial,
	)
	emitMemoryRuntimeLifecycleTransition(
		e, linuxX64MemoryLifecycleControlClaiming, linuxX64MemoryLifecycleControlInitializing,
	)
	doneAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, claimedAt, len(e.Buf))
	for _, control := range memoryRuntimeLifecycleShutDownControls() {
		e.CmpRaxImm32(int32(control))
		nextAt := e.JnzRel32()
		emitMemoryRuntimeV2Status(e, runtimeabi.MemoryRuntimeV2StatusShutDown)
		e.XorEdxEdx()
		e.Ret()
		patchMemoryRuntimeJump(e, nextAt, len(e.Buf))
	}
	emitMemoryRuntimeLifecycleFatal(e)
	patchMemoryRuntimeJump(e, doneAt, len(e.Buf))
	return activeAt
}

// emitMemoryRuntimeLifecycleTransition performs one exact full-word CAS on
// the authority control at [rsi]. A mismatch means the tuple this call owns
// was rewritten by someone else, which is fatal70.
func emitMemoryRuntimeLifecycleTransition(e *x64.Emitter, from, to uint64) {
	e.MovEaxImm32(uint32(from))
	e.MovEcxImm32(uint32(to))
	emitMemoryRuntimeLifecycleLockCmpxchgRsi(e)
	okAt := e.JzRel32()
	emitMemoryRuntimeLifecycleFatal(e)
	patchMemoryRuntimeJump(e, okAt, len(e.Buf))
}

// emitMemoryRuntimeInitLifecycleRoot publishes the lifecycle mirrors of the
// process root while rdi holds the private root and the root is still
// INITIALIZING: authority pointer, plan pointer, lifecycle generation, the
// profile digest and the configuration digest. The bootstrap identity digest
// stays zero for the standalone profile.
func emitMemoryRuntimeInitLifecycleRoot(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	emitMemoryRuntimeLifecycleAuthorityToRax(e, ctx.relocs)
	e.MovMem64RdiDispRax(linuxX64MemoryRootLifecycleAuthorityPtrOffset)
	emitMemoryRuntimeBSSReloc(ctx.relocs, e.LeaRaxRipDisp(), linuxX64MemoryLifecyclePlanOffset)
	e.MovMem64RdiDispRax(linuxX64MemoryRootTeardownPlanPtrOffset)
	emitMemoryRuntimeStoreRootQword(
		e,
		linuxX64MemoryRootLifecycleGenerationOffset,
		linuxX64MemoryLifecycleAuthorityGenerationInitial,
	)
	emitMemoryRuntimeRootDigest(
		e, linuxX64MemoryRootLifecycleProfileDigestOffset, ctx.regions.profileDigest,
	)
	emitMemoryRuntimeRootDigest(
		e, linuxX64MemoryRootConfigurationDigestOffset, ctx.regions.configurationDigest,
	)
}

// emitMemoryRuntimeInitLifecyclePublishActive releases
// MEMRT_INITIALIZING_MEMRT1 -> ACTIVE_NONE1 after the root published ACTIVE.
func emitMemoryRuntimeInitLifecyclePublishActive(ctx memoryRuntimeLifecycleEmitter) {
	emitMemoryRuntimeLifecycleAuthorityToRsi(ctx.e, ctx.relocs)
	emitMemoryRuntimeLifecycleTransition(
		ctx.e, linuxX64MemoryLifecycleControlInitializing, linuxX64MemoryLifecycleControlActive,
	)
}

// emitMemoryRuntimeInitLifecycleAbort handles a pre-ACTIVE init failure with
// rax holding the packed status that init returns. memrt releases the claim
// back to CLAIMING_COORDINATOR1; the standalone coordinator handoff stores
// last_status (and the errno for OS_ERROR) and seals INIT_ABORTED_NONE1.
// Nothing was written to the mutable storage, so it stays zero.
func emitMemoryRuntimeInitLifecycleAbort(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	e.PushRax()
	emitMemoryRuntimeLifecycleAuthorityToRsi(e, ctx.relocs)
	emitMemoryRuntimeLifecycleTransition(
		e, linuxX64MemoryLifecycleControlInitializing, linuxX64MemoryLifecycleControlClaiming,
	)
	e.Emit(0x48, 0x8b, 0x04, 0x24) // mov rax, [rsp]
	e.Emit(0x89, 0x86)             // mov [rsi+last_status], eax
	emitMemoryRuntimeUint32(e, linuxX64MemoryLifecycleAuthorityLastStatusOffset)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // shr rax, 32: status detail
	e.Emit(0x89, 0x86)             // mov [rsi+external_last_errno], eax
	emitMemoryRuntimeUint32(e, linuxX64MemoryLifecycleAuthorityExternalErrnoOffset)
	emitMemoryRuntimeLifecycleTransition(
		e, linuxX64MemoryLifecycleControlClaiming, linuxX64MemoryLifecycleControlInitAborted,
	)
	e.PopRax()
	e.XorEdxEdx()
	e.Ret()
}
