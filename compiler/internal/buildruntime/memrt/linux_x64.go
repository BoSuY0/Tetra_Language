package memrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	linuxSysRead      = 0
	linuxSysWrite     = 1
	linuxSysOpen      = 2
	linuxSysClose     = 3
	linuxSysMmap      = 9
	linuxSysMprotect  = 10
	linuxSysMunmap    = 11
	linuxSysMadvise   = 28
	linuxSysExitGroup = 231
)

// The object data section has no linker-level alignment metadata. Keep one
// complete alignment interval in front of the private root and derive the root
// from the relocated object-local data base at runtime. The root may therefore
// start at any byte in [0, 4095] without depending on module or ELF placement.
const (
	// The private root is a teardown extent of its own (process-root leaf
	// teardown_plan_entry_extent: base page aligned, exact 16384 bytes), so
	// the .data window aligns it to a page; this also satisfies the leaf's
	// minimum alignment of 64.
	linuxX64MemoryRootAlignment = runtimeabi.MemoryRuntimeProcessRootAlignmentV1

	// Private root field offsets follow tetra.memrt.process-root-layout.v2
	// exactly; TestLinuxX64MemoryRootLayoutMatchesProcessRootLeafV2 binds every
	// constant to the compiled successor contract table.
	linuxX64MemoryRootABIVersionOffset                = 0
	linuxX64MemoryRootBytesOffset                     = 4
	linuxX64MemoryRootStateOffset                     = 8
	linuxX64MemoryRootFlagsOffset                     = 12
	linuxX64MemoryRootProcessHandleOffset             = 16
	linuxX64MemoryRootProviderDigestOffset            = 24
	linuxX64MemoryRootMaintenanceProviderDigestOffset = 56
	linuxX64MemoryRootKernelCombinedDigestOffset      = 88
	linuxX64MemoryRootGenerationOffset                = 120
	linuxX64MemoryRootWorkerCountOffset               = 128
	linuxX64MemoryRootLiveCountOffset                 = 136
	linuxX64MemoryRootLiveLogicalBytesOffset          = 144
	linuxX64MemoryRootRemoteCountOffset               = 152
	linuxX64MemoryRootRemoteLogicalBytesOffset        = 160
	linuxX64MemoryRootNonprocessCountOffset           = 168
	linuxX64MemoryRootTelemetrySequenceOffset         = 176
	linuxX64MemoryRootWorkerRegistryLockOffset        = 184
	linuxX64MemoryRootReservedZero0Offset             = 188
	linuxX64MemoryRootWorkerGenerationOffset          = 192
	linuxX64MemoryRootWorkerArenaOffset               = 200
	linuxX64MemoryRootDomainArenaGenerationOffset     = 208
	linuxX64MemoryRootDomainArenaOffset               = 216
	linuxX64MemoryRootDirectIssuedOffset              = 224
	linuxX64MemoryRootDirectEpochOffset               = 232
	linuxX64MemoryRootDirectMetadataOffset            = 240
	linuxX64MemoryRootPageMapArenaOffset              = 248
	linuxX64MemoryRootPageMapNodeCountOffset          = 256
	linuxX64MemoryRootSpanBlockArenaOffset            = 264
	linuxX64MemoryRootSpanIssuedOffset                = 272
	linuxX64MemoryRootRemoteArenaOffset               = 280
	linuxX64MemoryRootRemoteArenaBytesOffset          = 288
	linuxX64MemoryRootRemoteRouteLayoutDigestOffset   = 296
	linuxX64MemoryRootCachedVirtualBytesOffset        = 328
	linuxX64MemoryRootCachedMappingCountOffset        = 336
	linuxX64MemoryRootCachedVirtualPeakOffset         = 344
	linuxX64MemoryRootCachedMappingPeakOffset         = 352
	linuxX64MemoryRootCacheRejectionCountOffset       = 360
	linuxX64MemoryRootCacheEvictionCountOffset        = 368
	linuxX64MemoryRootCachedVirtualCapOffset          = 376
	linuxX64MemoryRootCachedMappingCapOffset          = 384
	linuxX64MemoryRootMaxLiveCountOffset              = 392
	linuxX64MemoryRootMaxLiveLogicalBytesOffset       = 400
	// Transitional: the successor domain arena header owns issue_sequence.
	// Until that rewrite lands, the live bump issuance counter occupies the
	// reserved_zero_teardown_legacy qword, which the successor keeps zero.
	linuxX64MemoryRootReservedZeroTeardownLegacyOffset        = 408
	linuxX64MemoryRootTeardownStageOffset                     = 416
	linuxX64MemoryRootTeardownCursorKindOffset                = 420
	linuxX64MemoryRootTeardownManifestDigestOffset            = 424
	linuxX64MemoryRootTelemetryStorageOffset                  = 456
	linuxX64MemoryRootAllocatorAuthorityArenaOffset           = 11736
	linuxX64MemoryRootAllocatorAuthorityArenaBytesOffset      = 11744
	linuxX64MemoryRootAllocatorAuthorityCountOffset           = 11752
	linuxX64MemoryRootReservedZero2Offset                     = 11756
	linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset = 11760
	linuxX64MemoryRootTeardownStageBitmapOffset               = 11768
	linuxX64MemoryRootTeardownCursorOffset                    = 11776
	linuxX64MemoryRootTeardownUnmapCountOffset                = 11784
	linuxX64MemoryRootTeardownLastErrnoOffset                 = 11792
	linuxX64MemoryRootReservedZero3Offset                     = 11796
	linuxX64MemoryRootConfigurationDigestOffset               = 11800
	linuxX64MemoryRootAllocatorAuthorityLayoutDigestOffset    = 11832
	linuxX64MemoryRootProcessRootLayoutDigestOffset           = 11864
	linuxX64MemoryRootTeardownPlanDigestOffset                = 11896
	linuxX64MemoryRootTeardownPlanPtrOffset                   = 11928
	linuxX64MemoryRootTeardownPlanBytesOffset                 = 11936
	linuxX64MemoryRootTeardownPlanEntryCountOffset            = 11944
	linuxX64MemoryRootTeardownPlanSerializedBytesOffset       = 11948
	linuxX64MemoryRootLifecycleGenerationOffset               = 11952
	linuxX64MemoryRootTeardownManifestGenerationOffset        = 11960
	linuxX64MemoryRootProcessAllocatorAuthorityOffset         = 11968
	linuxX64MemoryRootDomainOwnerLayoutDigestOffset           = 11976
	linuxX64MemoryRootDomainArenaBytesOffset                  = 12008
	linuxX64MemoryRootLifecycleAuthorityPtrOffset             = 12016
	linuxX64MemoryRootLifecycleAuthorityBytesOffset           = 12024
	linuxX64MemoryRootLifecycleMutableBytesOffset             = 12028
	linuxX64MemoryRootReservedZeroFreezeExternalOffset        = 12032
	linuxX64MemoryRootBootstrapIdentityDigestOffset           = 12120
	linuxX64MemoryRootLifecycleProfileDigestOffset            = 12152
	linuxX64MemoryRootExpectedDirectoryBoundMaskOffset        = 12184
	linuxX64MemoryRootExpectedExternalPresentMaskOffset       = 12192
	linuxX64MemoryRootCoordinatorMainTIDOffset                = 12200
	linuxX64MemoryRootReservedZero4aOffset                    = 12204
	linuxX64MemoryRootKernelMainHandleOffset                  = 12208
	linuxX64MemoryRootReservedZero4Offset                     = 12216
	linuxX64MemoryRootTypedOwnerDirectoryOffset               = 12288
	linuxX64MemoryRootProcessAuthorityRecordOffset            = 12992
	linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset   = 13056
	linuxX64MemoryRootIslandDebugReservedMappingCountOffset   = 13064
	linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset   = 13072
	linuxX64MemoryRootIslandDebugRetainedMappingCountOffset   = 13080
	linuxX64MemoryRootIslandDebugVirtualCapOffset             = 13088
	linuxX64MemoryRootIslandDebugMappingCapOffset             = 13096
	linuxX64MemoryRootIslandDebugRetentionSequenceOffset      = 13104
	linuxX64MemoryRootIslandBackingProviderDigestOffset       = 13112
	linuxX64MemoryRootIslandLayoutDigestOffset                = 13144
	linuxX64MemoryRootReservedZero5Offset                     = 13176

	// Leaf-declared root constants that init publishes verbatim.
	linuxX64MemoryRootABIVersion                  = 2
	linuxX64MemoryRootGenerationInitial           = 1
	linuxX64MemoryRootMaxLiveCount                = 16842752
	linuxX64MemoryRootMaxLiveLogicalBytes         = 4294967296
	linuxX64MemoryRootAllocatorAuthorityArenaSize = 4194304
	linuxX64MemoryRootAllocatorAuthorityCount     = 65536
	linuxX64MemoryRootTeardownPlanSize            = 525376
	linuxX64MemoryRootLifecycleAuthoritySize      = 256
	linuxX64MemoryRootLifecycleMutableSize        = 192
	linuxX64MemoryRootIslandDebugVirtualCap       = 4294967296
	linuxX64MemoryRootIslandDebugMappingCap       = 4096
	linuxX64MemoryRootTypedOwnerDirectoryBytes    = 704
	linuxX64MemoryRootProcessAuthorityRecordBytes = 64

	// Root flag bits from the process-root-layout.v2 root_flag group.
	linuxX64MemoryRootFlagKernelBound        = 1
	linuxX64MemoryRootFlagRemoteReady        = 2
	linuxX64MemoryRootFlagCacheGovernorReady = 4
	linuxX64MemoryRootFlagAuthorityReady     = 8
	// Leaf line: root_flag|TEARDOWN_MANIFEST_FROZEN=16|OWNER_DIRECTORY_READY=32.
	linuxX64MemoryRootFlagTeardownManifestFrozen = 16
	linuxX64MemoryRootFlagOwnerDirectoryReady    = 32

	// MemrtAllocatorAuthorityV1 record layout from
	// tetra.memrt.allocator-authority-layout.v1. The process authority record
	// is embedded in the root; every other authority lives in the arena slot
	// that shares the ordinal of its domain slot.
	linuxX64MemoryAllocatorAuthorityRecordBytes            = 64
	linuxX64MemoryAllocatorAuthorityControlOffset          = 0
	linuxX64MemoryAllocatorAuthorityDomainHandleOffset     = 8
	linuxX64MemoryAllocatorAuthorityProviderIDOffset       = 16
	linuxX64MemoryAllocatorAuthorityABIMajorOffset         = 20
	linuxX64MemoryAllocatorAuthorityFlagsOffset            = 22
	linuxX64MemoryAllocatorAuthorityIssuerEpochOffset      = 24
	linuxX64MemoryAllocatorAuthorityDigestOffset           = 32
	linuxX64MemoryAllocatorAuthorityProviderID             = 2
	linuxX64MemoryAllocatorAuthorityABIMajor               = 2
	linuxX64MemoryAllocatorAuthorityStateEmpty             = 0
	linuxX64MemoryAllocatorAuthorityStateIssuing           = 1
	linuxX64MemoryAllocatorAuthorityStateActive            = 2
	linuxX64MemoryAllocatorAuthorityStateRevoking          = 3
	linuxX64MemoryAllocatorAuthorityStateRevoked           = 4
	linuxX64MemoryAllocatorAuthorityStateRetired           = 5
	linuxX64MemoryAllocatorAuthorityGenerationShift        = 32
	linuxX64MemoryAllocatorAuthorityArenaGenerationInitial = 1
	// The process authority mirrors the process domain handle: ordinal 0 with
	// the initial generation, so generation=1 and slot_plus_one=1. The domain
	// arena must therefore never issue slot 0 with generation 1.
	// MemoryTypedOwnerDirectoryV2 from
	// tetra.memrt.typed-owner-directory-layout.v2, embedded in the root at
	// linuxX64MemoryRootTypedOwnerDirectoryOffset.
	linuxX64MemoryTypedOwnerDirectoryABIVersionOffset   = 0
	linuxX64MemoryTypedOwnerDirectoryBytesOffset        = 4
	linuxX64MemoryTypedOwnerDirectoryControlOffset      = 8
	linuxX64MemoryTypedOwnerDirectoryEntryCountOffset   = 16
	linuxX64MemoryTypedOwnerDirectoryEntryBytesOffset   = 20
	linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset    = 24
	linuxX64MemoryTypedOwnerDirectoryReservedZeroOffset = 32
	linuxX64MemoryTypedOwnerDirectoryEntriesOffset      = 128
	linuxX64MemoryTypedOwnerDirectoryABIVersion         = 2
	linuxX64MemoryTypedOwnerDirectoryEntryCount         = 6
	linuxX64MemoryTypedOwnerDirectoryEntryBytes         = 96
	// directory_control: state bits 0..1, operation_count bits 2..9,
	// reserved zero bits 10..31, generation bits 32..63.
	// MemoryTypedOwnerDirectoryEntryV2 fields and entry_control states.
	linuxX64MemoryTypedOwnerEntryControlOffset          = 0
	linuxX64MemoryTypedOwnerEntryResolverClassOffset    = 8
	linuxX64MemoryTypedOwnerEntryOwnerKindMaskOffset    = 12
	linuxX64MemoryTypedOwnerEntryArenaBaseOffset        = 16
	linuxX64MemoryTypedOwnerEntryArenaGenerationOffset  = 24
	linuxX64MemoryTypedOwnerEntryArenaBytesOffset       = 32
	linuxX64MemoryTypedOwnerEntryRowBytesOffset         = 36
	linuxX64MemoryTypedOwnerEntryRowCountOffset         = 40
	linuxX64MemoryTypedOwnerEntryStateOffsetOffset      = 44
	linuxX64MemoryTypedOwnerEntryGenerationOffsetOffset = 48
	linuxX64MemoryTypedOwnerEntryDomainOffsetOffset     = 52
	linuxX64MemoryTypedOwnerEntryAuthorityOffsetOffset  = 56
	linuxX64MemoryTypedOwnerEntryResolverProfileOffset  = 60
	linuxX64MemoryTypedOwnerEntryLayoutDigestOffset     = 64
	linuxX64MemoryTypedOwnerEntryStateEmpty             = 0
	linuxX64MemoryTypedOwnerEntryStateBinding           = 1
	linuxX64MemoryTypedOwnerEntryStateActive            = 2
	linuxX64MemoryTypedOwnerEntryStateRetired           = 3
	linuxX64MemoryTypedOwnerEntryStateMask              = 0x7
	// directory_control operation_count occupies bits 2..9.
	linuxX64MemoryTypedOwnerDirectoryOperationShift = 2
	linuxX64MemoryTypedOwnerDirectoryOperationMax   = 255
	// MemoryDynamicOwnerArenaHeaderV1 precedes the REQUEST and ISLAND rows;
	// the directory arena_base is the row base.
	linuxX64MemoryDynamicOwnerHeaderBytes                 = 4096
	linuxX64MemoryDynamicOwnerHeaderArenaGenerationOffset = 56

	linuxX64MemoryTypedOwnerDirectoryStateInitializing = 0
	linuxX64MemoryTypedOwnerDirectoryStateActive       = 1
	linuxX64MemoryTypedOwnerDirectoryStateQuiescing    = 2
	linuxX64MemoryTypedOwnerDirectoryStateMask         = 0x3
	linuxX64MemoryTypedOwnerDirectoryOperationMask     = 0x3fc
	linuxX64MemoryTypedOwnerDirectoryGenerationShift   = 32
	linuxX64MemoryTypedOwnerDirectoryGenerationInitial = 1
	linuxX64MemoryTypedOwnerDirectoryActiveControl     = uint64(
		linuxX64MemoryTypedOwnerDirectoryGenerationInitial,
	)<<linuxX64MemoryTypedOwnerDirectoryGenerationShift |
		linuxX64MemoryTypedOwnerDirectoryStateActive
	linuxX64MemoryTypedOwnerDirectoryQuiescingControl = uint64(
		linuxX64MemoryTypedOwnerDirectoryGenerationInitial,
	)<<linuxX64MemoryTypedOwnerDirectoryGenerationShift |
		linuxX64MemoryTypedOwnerDirectoryStateQuiescing

	linuxX64MemoryProcessAllocatorAuthorityHandle = uint64(1)<<32 | 1

	linuxX64MemoryTelemetryCounterCount = 30
	linuxX64MemoryTelemetryCounterBytes = 8
	linuxX64MemoryTelemetryScopeBytes   = linuxX64MemoryTelemetryCounterCount *
		linuxX64MemoryTelemetryCounterBytes
	linuxX64MemoryTelemetryProcessScopeCount = 1
	linuxX64MemoryTelemetryClassScopeCount   = 46
	linuxX64MemoryTelemetryStoredScopeCount  = linuxX64MemoryTelemetryProcessScopeCount +
		linuxX64MemoryTelemetryClassScopeCount
	linuxX64MemoryTelemetryStorageBytes = linuxX64MemoryTelemetryStoredScopeCount *
		linuxX64MemoryTelemetryScopeBytes

	linuxX64MemoryRootBytes       = 16384
	linuxX64MemoryRootWindowBytes = linuxX64MemoryRootAlignment - 1 +
		linuxX64MemoryRootBytes
	linuxX64MemoryStatusPathOffset = linuxX64MemoryRootWindowBytes
	linuxX64MemoryStatusPath       = "/proc/self/status\x00"
)

const (
	linuxX64MemoryWorkerSelfOffset       = 0
	linuxX64MemoryWorkerShardOffset      = 8
	linuxX64MemoryWorkerIDOffset         = 16
	linuxX64MemoryWorkerDomainOffset     = 24
	linuxX64MemoryWorkerSchedulerOffset  = 32
	linuxX64MemoryWorkerTelemetryOffset  = 40
	linuxX64MemoryWorkerPreviousFSOffset = 48
	linuxX64MemoryWorkerControlOffset    = runtimeabi.MemrtTLSControlOffsetV1

	linuxX64MemoryWorkerTLSBytes = runtimeabi.MemrtTLSControlOffsetV1 +
		runtimeabi.MemrtTLSControlWordBytesV1
	linuxX64MemoryWorkerShardStorageOffset     = 64
	linuxX64MemoryWorkerShardStorageBytes      = 64
	linuxX64MemoryWorkerTelemetryStorageOffset = 128
	linuxX64MemoryWorkerTelemetryStorageBytes  = linuxX64MemoryTelemetryScopeBytes
	linuxX64MemoryWorkerSlotBytes              = runtimeabi.MemrtTLSSlotBytesV1
	linuxX64MemoryWorkerSlotShift              = 9
	linuxX64MemoryWorkerSlotCount              = runtimeabi.MemrtTLSSlotCountV1
	linuxX64MemoryWorkerArenaBytes             = runtimeabi.MemrtTLSArenaBytesV1
)

func validateLinuxX64MemoryRootLayout() error {
	if linuxX64MemoryRootAlignment <= 0 ||
		linuxX64MemoryRootAlignment&(linuxX64MemoryRootAlignment-1) != 0 {
		return fmt.Errorf("memory runtime root alignment must be a power of two")
	}
	if linuxX64MemoryRootBytes%linuxX64MemoryRootAlignment != 0 {
		return fmt.Errorf("memory runtime root size must preserve root alignment")
	}
	if linuxX64MemoryRootABIVersionOffset != 0 ||
		linuxX64MemoryRootBytesOffset != 4 ||
		linuxX64MemoryRootStateOffset != 8 {
		return fmt.Errorf("memory runtime root header must open with abi, bytes, state")
	}
	if linuxX64MemoryRootTelemetryStorageOffset+linuxX64MemoryTelemetryStorageBytes !=
		linuxX64MemoryRootAllocatorAuthorityArenaOffset {
		return fmt.Errorf("memory runtime telemetry storage must end at the authority arena")
	}
	fields := []struct {
		name      string
		offset    int
		bytes     int
		alignment int
	}{
		{"abi_version", linuxX64MemoryRootABIVersionOffset, 4, 4},
		{"root_bytes", linuxX64MemoryRootBytesOffset, 4, 4},
		{"state", linuxX64MemoryRootStateOffset, 4, 4},
		{"flags", linuxX64MemoryRootFlagsOffset, 4, 4},
		{"process_domain_handle", linuxX64MemoryRootProcessHandleOffset, 8, 8},
		{"memory_v2_full_provider_digest", linuxX64MemoryRootProviderDigestOffset, 32, 8},
		{"maintenance_provider_digest",
			linuxX64MemoryRootMaintenanceProviderDigestOffset, 32, 8},
		{"kernel_combined_digest", linuxX64MemoryRootKernelCombinedDigestOffset, 32, 8},
		{"root_generation", linuxX64MemoryRootGenerationOffset, 8, 8},
		{"worker_count", linuxX64MemoryRootWorkerCountOffset, 8, 8},
		{"live_count", linuxX64MemoryRootLiveCountOffset, 8, 8},
		{"live_logical_bytes", linuxX64MemoryRootLiveLogicalBytesOffset, 8, 8},
		{"remote_count", linuxX64MemoryRootRemoteCountOffset, 8, 8},
		{"remote_logical_bytes", linuxX64MemoryRootRemoteLogicalBytesOffset, 8, 8},
		{"nonprocess_domain_count", linuxX64MemoryRootNonprocessCountOffset, 8, 8},
		{"telemetry_sequence", linuxX64MemoryRootTelemetrySequenceOffset, 8, 8},
		{"worker_registry_lock", linuxX64MemoryRootWorkerRegistryLockOffset, 4, 4},
		{"reserved_zero0", linuxX64MemoryRootReservedZero0Offset, 4, 4},
		{"worker_generation", linuxX64MemoryRootWorkerGenerationOffset, 8, 8},
		{"worker_arena", linuxX64MemoryRootWorkerArenaOffset, 8, 8},
		{"domain_arena_generation", linuxX64MemoryRootDomainArenaGenerationOffset, 8, 8},
		{"domain_arena", linuxX64MemoryRootDomainArenaOffset, 8, 8},
		{"direct_issued", linuxX64MemoryRootDirectIssuedOffset, 8, 8},
		{"direct_epoch", linuxX64MemoryRootDirectEpochOffset, 8, 8},
		{"direct_metadata", linuxX64MemoryRootDirectMetadataOffset, 8, 8},
		{"page_map_arena", linuxX64MemoryRootPageMapArenaOffset, 8, 8},
		{"page_map_node_count", linuxX64MemoryRootPageMapNodeCountOffset, 8, 8},
		{"span_block_arena", linuxX64MemoryRootSpanBlockArenaOffset, 8, 8},
		{"span_issued", linuxX64MemoryRootSpanIssuedOffset, 8, 8},
		{"remote_arena", linuxX64MemoryRootRemoteArenaOffset, 8, 8},
		{"remote_arena_bytes", linuxX64MemoryRootRemoteArenaBytesOffset, 8, 8},
		{"remote_route_layout_digest",
			linuxX64MemoryRootRemoteRouteLayoutDigestOffset, 32, 8},
		{"cached_virtual_bytes", linuxX64MemoryRootCachedVirtualBytesOffset, 8, 8},
		{"cached_mapping_count", linuxX64MemoryRootCachedMappingCountOffset, 8, 8},
		{"cached_virtual_peak", linuxX64MemoryRootCachedVirtualPeakOffset, 8, 8},
		{"cached_mapping_peak", linuxX64MemoryRootCachedMappingPeakOffset, 8, 8},
		{"cache_rejection_count", linuxX64MemoryRootCacheRejectionCountOffset, 8, 8},
		{"cache_eviction_count", linuxX64MemoryRootCacheEvictionCountOffset, 8, 8},
		{"cached_virtual_cap", linuxX64MemoryRootCachedVirtualCapOffset, 8, 8},
		{"cached_mapping_cap", linuxX64MemoryRootCachedMappingCapOffset, 8, 8},
		{"max_live_count", linuxX64MemoryRootMaxLiveCountOffset, 8, 8},
		{"max_live_logical_bytes", linuxX64MemoryRootMaxLiveLogicalBytesOffset, 8, 8},
		{"reserved_zero_teardown_legacy", linuxX64MemoryRootReservedZeroTeardownLegacyOffset, 8, 8},
		{"teardown_stage", linuxX64MemoryRootTeardownStageOffset, 4, 4},
		{"teardown_cursor_kind", linuxX64MemoryRootTeardownCursorKindOffset, 4, 4},
		{"teardown_manifest_digest", linuxX64MemoryRootTeardownManifestDigestOffset, 32, 8},
		{"telemetry_storage", linuxX64MemoryRootTelemetryStorageOffset,
			linuxX64MemoryTelemetryStorageBytes, 8},
		{"allocator_authority_arena",
			linuxX64MemoryRootAllocatorAuthorityArenaOffset, 8, 8},
		{"allocator_authority_arena_bytes",
			linuxX64MemoryRootAllocatorAuthorityArenaBytesOffset, 8, 8},
		{"allocator_authority_count",
			linuxX64MemoryRootAllocatorAuthorityCountOffset, 4, 4},
		{"reserved_zero2", linuxX64MemoryRootReservedZero2Offset, 4, 4},
		{"allocator_authority_arena_generation",
			linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset, 8, 8},
		{"teardown_stage_bitmap", linuxX64MemoryRootTeardownStageBitmapOffset, 8, 8},
		{"teardown_cursor", linuxX64MemoryRootTeardownCursorOffset, 8, 8},
		{"teardown_unmap_count", linuxX64MemoryRootTeardownUnmapCountOffset, 8, 8},
		{"teardown_last_errno", linuxX64MemoryRootTeardownLastErrnoOffset, 4, 4},
		{"reserved_zero3", linuxX64MemoryRootReservedZero3Offset, 4, 4},
		{"configuration_digest", linuxX64MemoryRootConfigurationDigestOffset, 32, 8},
		{"allocator_authority_layout_digest",
			linuxX64MemoryRootAllocatorAuthorityLayoutDigestOffset, 32, 8},
		{"process_root_layout_digest",
			linuxX64MemoryRootProcessRootLayoutDigestOffset, 32, 8},
		{"teardown_plan_digest", linuxX64MemoryRootTeardownPlanDigestOffset, 32, 8},
		{"teardown_plan_ptr", linuxX64MemoryRootTeardownPlanPtrOffset, 8, 8},
		{"teardown_plan_bytes", linuxX64MemoryRootTeardownPlanBytesOffset, 8, 8},
		{"teardown_plan_entry_count",
			linuxX64MemoryRootTeardownPlanEntryCountOffset, 4, 4},
		{"teardown_plan_serialized_bytes",
			linuxX64MemoryRootTeardownPlanSerializedBytesOffset, 4, 4},
		{"lifecycle_generation", linuxX64MemoryRootLifecycleGenerationOffset, 8, 8},
		{"teardown_manifest_generation",
			linuxX64MemoryRootTeardownManifestGenerationOffset, 8, 8},
		{"process_allocator_authority",
			linuxX64MemoryRootProcessAllocatorAuthorityOffset, 8, 8},
		{"domain_owner_layout_digest",
			linuxX64MemoryRootDomainOwnerLayoutDigestOffset, 32, 8},
		{"domain_arena_bytes", linuxX64MemoryRootDomainArenaBytesOffset, 8, 8},
		{"lifecycle_authority_ptr", linuxX64MemoryRootLifecycleAuthorityPtrOffset, 8, 8},
		{"lifecycle_authority_bytes",
			linuxX64MemoryRootLifecycleAuthorityBytesOffset, 4, 4},
		{"lifecycle_mutable_bytes", linuxX64MemoryRootLifecycleMutableBytesOffset, 4, 4},
		{"reserved_zero_freeze_external",
			linuxX64MemoryRootReservedZeroFreezeExternalOffset, 88, 8},
		{"bootstrap_identity_digest",
			linuxX64MemoryRootBootstrapIdentityDigestOffset, 32, 8},
		{"lifecycle_profile_digest", linuxX64MemoryRootLifecycleProfileDigestOffset, 32, 8},
		{"expected_directory_bound_mask",
			linuxX64MemoryRootExpectedDirectoryBoundMaskOffset, 8, 8},
		{"expected_external_present_mask",
			linuxX64MemoryRootExpectedExternalPresentMaskOffset, 8, 8},
		{"coordinator_main_tid", linuxX64MemoryRootCoordinatorMainTIDOffset, 4, 4},
		{"reserved_zero4a", linuxX64MemoryRootReservedZero4aOffset, 4, 4},
		{"kernel_main_handle", linuxX64MemoryRootKernelMainHandleOffset, 8, 8},
		{"reserved_zero4", linuxX64MemoryRootReservedZero4Offset, 72, 8},
		{"typed_owner_directory", linuxX64MemoryRootTypedOwnerDirectoryOffset,
			linuxX64MemoryRootTypedOwnerDirectoryBytes, 64},
		{"process_authority_record", linuxX64MemoryRootProcessAuthorityRecordOffset,
			linuxX64MemoryRootProcessAuthorityRecordBytes, 64},
		{"island_debug_reserved_virtual_bytes",
			linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset, 8, 8},
		{"island_debug_reserved_mapping_count",
			linuxX64MemoryRootIslandDebugReservedMappingCountOffset, 8, 8},
		{"island_debug_retained_virtual_bytes",
			linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset, 8, 8},
		{"island_debug_retained_mapping_count",
			linuxX64MemoryRootIslandDebugRetainedMappingCountOffset, 8, 8},
		{"island_debug_virtual_cap", linuxX64MemoryRootIslandDebugVirtualCapOffset, 8, 8},
		{"island_debug_mapping_cap", linuxX64MemoryRootIslandDebugMappingCapOffset, 8, 8},
		{"island_debug_retention_sequence",
			linuxX64MemoryRootIslandDebugRetentionSequenceOffset, 8, 8},
		{"island_backing_provider_digest",
			linuxX64MemoryRootIslandBackingProviderDigestOffset, 32, 8},
		{"island_layout_digest", linuxX64MemoryRootIslandLayoutDigestOffset, 32, 8},
		{"reserved_zero5", linuxX64MemoryRootReservedZero5Offset, 3208, 8},
	}
	previousEnd := 0
	for _, field := range fields {
		if field.offset < 0 || field.bytes <= 0 ||
			field.offset+field.bytes > linuxX64MemoryRootBytes {
			return fmt.Errorf("memory runtime root field %s is out of bounds", field.name)
		}
		if field.offset%field.alignment != 0 {
			return fmt.Errorf("memory runtime root field %s is misaligned", field.name)
		}
		if field.offset != previousEnd {
			return fmt.Errorf("memory runtime root field %s is not contiguous", field.name)
		}
		previousEnd = field.offset + field.bytes
	}
	if previousEnd != linuxX64MemoryRootBytes {
		return fmt.Errorf("memory runtime root layout has an uncovered tail")
	}
	if linuxX64MemoryRootWindowBytes !=
		linuxX64MemoryRootAlignment-1+linuxX64MemoryRootBytes {
		return fmt.Errorf("memory runtime root alignment window is incomplete")
	}
	if linuxX64MemoryStatusPathOffset < linuxX64MemoryRootWindowBytes {
		return fmt.Errorf("memory runtime status path overlaps the private root")
	}
	workerFields := []struct {
		name   string
		offset int
		size   int
		align  int
	}{
		{"self", linuxX64MemoryWorkerSelfOffset, 8, 8},
		{"shard", linuxX64MemoryWorkerShardOffset, 8, 8},
		{"worker_id", linuxX64MemoryWorkerIDOffset, 8, 8},
		{"domain", linuxX64MemoryWorkerDomainOffset, 8, 8},
		{"scheduler", linuxX64MemoryWorkerSchedulerOffset, 8, 8},
		{"telemetry", linuxX64MemoryWorkerTelemetryOffset, 8, 8},
		{"previous_fs", linuxX64MemoryWorkerPreviousFSOffset, 8, 8},
		{"control", linuxX64MemoryWorkerControlOffset, 8, 8},
	}
	previousEnd = 0
	for _, field := range workerFields {
		if field.offset%field.align != 0 || field.offset != previousEnd ||
			field.offset+field.size > linuxX64MemoryWorkerTLSBytes {
			return fmt.Errorf("memory runtime worker field %q is invalid", field.name)
		}
		previousEnd = field.offset + field.size
	}
	if previousEnd != linuxX64MemoryWorkerTLSBytes {
		return fmt.Errorf("memory runtime worker TLS layout has an uncovered tail")
	}
	if linuxX64MemoryWorkerSlotBytes != 1<<linuxX64MemoryWorkerSlotShift ||
		linuxX64MemoryWorkerControlOffset != runtimeabi.MemrtTLSControlOffsetV1 ||
		linuxX64MemoryWorkerControlOffset%runtimeabi.MemrtTLSControlAlignV1 != 0 ||
		linuxX64MemoryWorkerTLSBytes !=
			runtimeabi.MemrtTLSControlOffsetV1+runtimeabi.MemrtTLSControlWordBytesV1 ||
		linuxX64MemoryWorkerSlotCount != runtimeabi.MemrtTLSSlotCountV1 ||
		linuxX64MemoryWorkerArenaBytes != runtimeabi.MemrtTLSArenaBytesV1 ||
		linuxX64MemoryWorkerSlotBytes%16 != 0 ||
		linuxX64MemoryWorkerShardStorageOffset%16 != 0 ||
		linuxX64MemoryWorkerTelemetryStorageOffset%16 != 0 ||
		linuxX64MemoryWorkerShardStorageOffset != linuxX64MemoryWorkerTLSBytes ||
		linuxX64MemoryWorkerShardStorageOffset+
			linuxX64MemoryWorkerShardStorageBytes !=
			linuxX64MemoryWorkerTelemetryStorageOffset ||
		linuxX64MemoryWorkerTelemetryStorageOffset+
			linuxX64MemoryWorkerTelemetryStorageBytes >
			linuxX64MemoryWorkerSlotBytes ||
		linuxX64MemoryWorkerSlotCount*linuxX64MemoryWorkerSlotBytes !=
			linuxX64MemoryWorkerArenaBytes {
		return fmt.Errorf("memory runtime worker arena layout is inconsistent")
	}
	if err := validateLinuxX64MemoryDomainLayout(); err != nil {
		return err
	}
	return nil
}

func linuxX64MemoryRuntimeData() ([]byte, error) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		return nil, err
	}
	data := make([]byte, linuxX64MemoryStatusPathOffset+len(linuxX64MemoryStatusPath))
	copy(data[linuxX64MemoryStatusPathOffset:], linuxX64MemoryStatusPath)
	return data, nil
}

func BuildLinuxX64Object() (*tobj.Object, error) {
	return linuxX64Object()
}

var linuxX64Object = tobj.CacheObject(buildLinuxX64Object)

func buildLinuxX64Object() (*tobj.Object, error) {
	emitter := &x64.Emitter{}
	symbols := make([]tobj.Symbol, 0, len(runtimeabi.RequiredMemoryBackendSymbols()))
	footprintPathRelocAt := -1
	for _, contract := range runtimeabi.MemoryRuntimeV1SymbolContracts() {
		symbols = append(symbols, tobj.Symbol{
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
		case runtimeabi.MemoryBackendReserveSymbol:
			emitReserve(emitter)
		case runtimeabi.MemoryBackendCommitSymbol:
			emitCommit(emitter)
		case runtimeabi.MemoryBackendDecommitSymbol:
			emitDecommit(emitter)
		case runtimeabi.MemoryBackendReleaseSymbol:
			emitRelease(emitter)
		case runtimeabi.MemoryBackendTrimSymbol:
			emitTrim(emitter)
		case runtimeabi.MemoryBackendFootprintSymbol:
			footprintPathRelocAt = emitFootprint(emitter)
		default:
			return nil, fmt.Errorf("unsupported memory runtime symbol %q", contract.Name)
		}
	}
	data, err := linuxX64MemoryRuntimeData()
	if err != nil {
		return nil, err
	}
	obj := &tobj.Object{
		Target:  "linux-x64",
		Module:  runtimeabi.MemoryRuntimeV1Module,
		Code:    emitter.Buf,
		Data:    data,
		Symbols: symbols,
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		obj.Target,
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		return nil, fmt.Errorf("memory runtime object contract: %w", err)
	}
	obj.RequirementProfile = &profile
	if footprintPathRelocAt >= 0 {
		obj.Relocs = []tobj.Reloc{{
			Kind: tobj.RelocDataDisp32, At: uint32(footprintPathRelocAt),
			Addend: uint32(linuxX64MemoryStatusPathOffset),
		}}
	}
	if err := ValidateObject(obj); err != nil {
		return nil, err
	}
	return obj, nil
}

func emitReserve(e *x64.Emitter) {
	e.MovRsiRdi()
	e.Emit(0x31, 0xff) // xor edi, edi
	e.XorEdxEdx()
	e.MovR10dImm32(0x22)                             // MAP_PRIVATE | MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8, -1
	e.Emit(0x45, 0x31, 0xc9)                         // xor r9d, r9d
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.Ret()
}

func emitCommit(e *x64.Emitter) {
	e.MovEdxImm32(3) // PROT_READ | PROT_WRITE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.Ret()
}

func emitDecommit(e *x64.Emitter) {
	e.MovEdxImm32(4) // MADV_DONTNEED
	e.MovEaxImm32(linuxSysMadvise)
	e.Syscall()
	e.MovR8Rax()
	e.XorEdxEdx() // PROT_NONE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.Emit(0x4d, 0x85, 0xc0) // test r8, r8
	firstSucceededAt := e.JzRel32()
	e.Emit(0x4c, 0x89, 0xc0) // mov rax, r8
	if err := x64.PatchRel32(e.Buf, firstSucceededAt, len(e.Buf)); err != nil {
		panic(err)
	}
	e.Ret()
}

func emitRelease(e *x64.Emitter) {
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.Ret()
}

func emitTrim(e *x64.Emitter) {
	// A v1-only provider owns no v2 heap state. The composed provider replaces
	// this reserved entry with a bridge to executable trim_v2.
	e.XorEaxEax()
	e.Ret()
	for index := 3; index < linuxX64MemoryTrimV1ReserveBytes; index++ {
		e.Emit(0x90)
	}
}

func emitFootprint(e *x64.Emitter) int {
	const bufferBytes = 4096
	failureJumps := make([]int, 0, 4)
	advanceJumps := make([]int, 0, 4)
	successJumps := make([]int, 0, 1)

	e.SubRspImm32(bufferBytes)
	e.Emit(0x48, 0x8d, 0x3d, 0, 0, 0, 0) // lea rdi, [rip+status_path]
	pathRelocAt := len(e.Buf) - 4
	e.Emit(0x31, 0xf6) // xor esi, esi
	e.XorEdxEdx()
	e.MovEaxImm32(linuxSysOpen)
	e.Syscall()
	e.TestRaxRax()
	openedAt := e.JgeRel32()
	failureJumps = append(failureJumps, e.JmpRel32())
	patchMemoryRuntimeJump(e, openedAt, len(e.Buf))

	e.MovRdiRax()
	e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp
	e.MovEdxImm32(bufferBytes - 1)
	e.MovEaxImm32(linuxSysRead)
	e.Syscall()
	e.MovR8Rax()
	e.MovEaxImm32(linuxSysClose)
	e.Syscall()
	e.Emit(0x4d, 0x85, 0xc0) // test r8, r8
	readAt := e.JgRel32()
	failureJumps = append(failureJumps, e.JmpRel32())
	patchMemoryRuntimeJump(e, readAt, len(e.Buf))

	e.Emit(0x49, 0x01, 0xe0)                         // add r8, rsp
	e.Emit(0x48, 0x89, 0xe6)                         // mov rsi, rsp
	e.Emit(0x49, 0xc7, 0xc1, 0xff, 0xff, 0xff, 0xff) // mov r9, -1
	e.Emit(0x49, 0xc7, 0xc2, 0xff, 0xff, 0xff, 0xff) // mov r10, -1

	loopAt := len(e.Buf)
	e.Emit(0x4c, 0x89, 0xc0)       // mov rax, r8
	e.Emit(0x48, 0x29, 0xf0)       // sub rax, rsi
	e.Emit(0x48, 0x83, 0xf8, 0x06) // cmp rax, 6
	failureJumps = append(failureJumps, e.JlRel32())
	e.Emit(0x48, 0x39, 0xe6) // cmp rsi, rsp
	bufferStartAt := e.JzRel32()
	e.Emit(0x80, 0x7e, 0xff, 0x0a) // cmp byte [rsi-1], newline
	advanceJumps = append(advanceJumps, e.JnzRel32())
	patchMemoryRuntimeJump(e, bufferStartAt, len(e.Buf))
	e.Emit(0x81, 0x3e, 0x56, 0x6d, 0x52, 0x53) // cmp dword [rsi], "VmRS"
	checkHWMAt := e.JnzRel32()
	e.Emit(0x66, 0x81, 0x7e, 0x04, 0x53, 0x3a) // cmp word [rsi+4], "S:"
	advanceJumps = append(advanceJumps, e.JnzRel32())
	e.MovEdiImm32(1)
	parseAt := e.JmpRel32()

	patchMemoryRuntimeJump(e, checkHWMAt, len(e.Buf))
	e.Emit(0x81, 0x3e, 0x56, 0x6d, 0x48, 0x57) // cmp dword [rsi], "VmHW"
	advanceJumps = append(advanceJumps, e.JnzRel32())
	e.Emit(0x66, 0x81, 0x7e, 0x04, 0x4d, 0x3a) // cmp word [rsi+4], "M:"
	advanceJumps = append(advanceJumps, e.JnzRel32())
	e.MovEdiImm32(2)
	patchMemoryRuntimeJump(e, parseAt, len(e.Buf))

	e.AddRsiImm32(6)
	skipWhitespaceAt := len(e.Buf)
	e.Emit(0x4c, 0x39, 0xc6) // cmp rsi, r8
	failureJumps = append(failureJumps, e.JaeRel32())
	e.Emit(0x0f, 0xb6, 0x16) // movzx edx, byte [rsi]
	e.Emit(0x80, 0xfa, 0x20) // cmp dl, ' '
	spaceAt := e.JzRel32()
	e.Emit(0x80, 0xfa, 0x09) // cmp dl, tab
	digitStartAt := e.JnzRel32()
	patchMemoryRuntimeJump(e, spaceAt, len(e.Buf))
	e.AddRsiImm32(1)
	whitespaceLoopAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, whitespaceLoopAt, skipWhitespaceAt)
	patchMemoryRuntimeJump(e, digitStartAt, len(e.Buf))

	e.XorEaxEax()
	e.Emit(0x0f, 0xb6, 0x16) // movzx edx, byte [rsi]
	e.Emit(0x83, 0xea, 0x30) // sub edx, '0'
	e.Emit(0x83, 0xfa, 0x09) // cmp edx, 9
	advanceJumps = append(advanceJumps, e.JaRel32())
	digitLoopAt := len(e.Buf)
	e.Emit(0x48, 0x6b, 0xc0, 0x0a) // imul rax, rax, 10
	e.Emit(0x48, 0x01, 0xd0)       // add rax, rdx
	e.AddRsiImm32(1)
	e.Emit(0x4c, 0x39, 0xc6) // cmp rsi, r8
	storeAtEnd := e.JaeRel32()
	e.Emit(0x0f, 0xb6, 0x16) // movzx edx, byte [rsi]
	e.Emit(0x83, 0xea, 0x30) // sub edx, '0'
	e.Emit(0x83, 0xfa, 0x09) // cmp edx, 9
	storeAtNonDigit := e.JaRel32()
	digitLoopJump := e.JmpRel32()
	patchMemoryRuntimeJump(e, digitLoopJump, digitLoopAt)

	storeAt := len(e.Buf)
	patchMemoryRuntimeJump(e, storeAtEnd, storeAt)
	patchMemoryRuntimeJump(e, storeAtNonDigit, storeAt)
	e.Emit(0x48, 0xc1, 0xe0, 0x0a) // shl rax, 10
	e.Emit(0x83, 0xff, 0x01)       // cmp edi, 1
	storeRSSAt := e.JzRel32()
	e.Emit(0x49, 0x89, 0xc2) // mov r10, rax
	checkCompleteAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, storeRSSAt, len(e.Buf))
	e.Emit(0x49, 0x89, 0xc1) // mov r9, rax
	patchMemoryRuntimeJump(e, checkCompleteAt, len(e.Buf))
	e.Emit(0x4d, 0x85, 0xc9) // test r9, r9
	continueAt := e.JlRel32()
	e.Emit(0x4d, 0x85, 0xd2) // test r10, r10
	successJumps = append(successJumps, e.JgeRel32())
	patchMemoryRuntimeJump(e, continueAt, len(e.Buf))
	continueLoopAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, continueLoopAt, loopAt)

	advanceAt := len(e.Buf)
	for _, jump := range advanceJumps {
		patchMemoryRuntimeJump(e, jump, advanceAt)
	}
	e.AddRsiImm32(1)
	advanceLoopAt := e.JmpRel32()
	patchMemoryRuntimeJump(e, advanceLoopAt, loopAt)

	successAt := len(e.Buf)
	for _, jump := range successJumps {
		patchMemoryRuntimeJump(e, jump, successAt)
	}
	e.Emit(0x4c, 0x89, 0xc8) // mov rax, r9
	e.Emit(0x4c, 0x89, 0xd2) // mov rdx, r10
	e.AddRspImm32(bufferBytes)
	e.Ret()

	failureAt := len(e.Buf)
	for _, jump := range failureJumps {
		patchMemoryRuntimeJump(e, jump, failureAt)
	}
	e.XorEaxEax()
	e.XorEdxEdx()
	e.AddRspImm32(bufferBytes)
	e.Ret()
	return pathRelocAt
}

func patchMemoryRuntimeJump(e *x64.Emitter, at, target int) {
	if err := x64.PatchRel32(e.Buf, at, target); err != nil {
		panic(err)
	}
}

// Worker-slot fields owned by the maintenance and remote-route lane.
//
// The 512-byte worker slot is memrt private; the contract freezes only the
// control word at offset 56. Telemetry storage ends at
// linuxX64MemoryWorkerTelemetryStorageOffset+linuxX64MemoryTelemetryScopeBytes
// == 368, so these four words occupy 368..399 without touching any successor
// field.
const (
	linuxX64MemoryWorkerOwnerRouteHandleOffset = 368
	linuxX64MemoryWorkerPublisherRouteOffset   = 376
	linuxX64MemoryWorkerParkEpochOffset        = 384
	linuxX64MemoryWorkerMaintenanceFlagsOffset = 392
)

// Maintenance-lane spellings of the allocator-authority record.
//
// The successor lane spells each field after the contract
// (tetra.memrt.allocator-authority-layout.v1); the maintenance lane uses a
// shorter prefix and folds provider_id:u32@16 and abi_major:u16@20 into one
// "provider ABI" word at the same base. The slot shift is log2 of the 64-byte
// record.
const (
	linuxX64MemoryAuthorityControlOffset        = linuxX64MemoryAllocatorAuthorityControlOffset
	linuxX64MemoryAuthorityDomainOffset         = linuxX64MemoryAllocatorAuthorityDomainHandleOffset
	linuxX64MemoryAuthorityProviderABIOffset    = linuxX64MemoryAllocatorAuthorityProviderIDOffset
	linuxX64MemoryAuthorityProviderDigestOffset = linuxX64MemoryAllocatorAuthorityDigestOffset
	linuxX64MemoryAuthorityStateActive          = linuxX64MemoryAllocatorAuthorityStateActive
	linuxX64MemoryAuthoritySlotShift            = 6
)

// Maintenance-lane spellings of the typed-owner directory.
//
// Same frozen record as tetra.memrt.typed-owner-directory.v2; the maintenance
// lane drops the "Owner" infix. The directory is 704 bytes: 128 bytes of header
// followed by six 96-byte entries.
const (
	linuxX64MemoryTypedDirectoryABIOffset        = linuxX64MemoryTypedOwnerDirectoryABIVersionOffset
	linuxX64MemoryTypedDirectoryBytesOffset      = linuxX64MemoryTypedOwnerDirectoryBytesOffset
	linuxX64MemoryTypedDirectoryControlOffset    = linuxX64MemoryTypedOwnerDirectoryControlOffset
	linuxX64MemoryTypedDirectoryEntryCountOffset = linuxX64MemoryTypedOwnerDirectoryEntryCountOffset
	linuxX64MemoryTypedDirectoryEntryBytesOffset = linuxX64MemoryTypedOwnerDirectoryEntryBytesOffset
	linuxX64MemoryTypedDirectoryBoundMaskOffset  = linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset
	linuxX64MemoryTypedDirectoryEntriesOffset    = linuxX64MemoryTypedOwnerDirectoryEntriesOffset
	linuxX64MemoryTypedDirectoryEntryBytes       = linuxX64MemoryTypedOwnerDirectoryEntryBytes
	linuxX64MemoryTypedDirectoryEntryCount       = linuxX64MemoryTypedOwnerDirectoryEntryCount
	linuxX64MemoryTypedDirectoryBytes            = linuxX64MemoryTypedDirectoryEntriesOffset +
		linuxX64MemoryTypedDirectoryEntryBytes*linuxX64MemoryTypedDirectoryEntryCount
	linuxX64MemoryTypedEntryControlOffset = linuxX64MemoryTypedOwnerEntryControlOffset
)
