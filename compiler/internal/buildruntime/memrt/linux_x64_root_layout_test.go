package memrt

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

// linuxX64MemoryRootLeafFieldOffsets binds every process-root-layout.v2 field
// name to the emitter constant that addresses it. The map must stay closed:
// a leaf field without a constant, or a constant without a leaf field, fails.
var linuxX64MemoryRootLeafFieldOffsets = map[string]int{
	"abi_version":                          linuxX64MemoryRootABIVersionOffset,
	"root_bytes":                           linuxX64MemoryRootBytesOffset,
	"state":                                linuxX64MemoryRootStateOffset,
	"flags":                                linuxX64MemoryRootFlagsOffset,
	"process_domain_handle":                linuxX64MemoryRootProcessHandleOffset,
	"memory_v2_full_provider_digest":       linuxX64MemoryRootProviderDigestOffset,
	"maintenance_provider_digest":          linuxX64MemoryRootMaintenanceProviderDigestOffset,
	"kernel_combined_digest":               linuxX64MemoryRootKernelCombinedDigestOffset,
	"root_generation":                      linuxX64MemoryRootGenerationOffset,
	"worker_count":                         linuxX64MemoryRootWorkerCountOffset,
	"live_count":                           linuxX64MemoryRootLiveCountOffset,
	"live_logical_bytes":                   linuxX64MemoryRootLiveLogicalBytesOffset,
	"remote_count":                         linuxX64MemoryRootRemoteCountOffset,
	"remote_logical_bytes":                 linuxX64MemoryRootRemoteLogicalBytesOffset,
	"nonprocess_domain_count":              linuxX64MemoryRootNonprocessCountOffset,
	"telemetry_sequence":                   linuxX64MemoryRootTelemetrySequenceOffset,
	"worker_registry_lock":                 linuxX64MemoryRootWorkerRegistryLockOffset,
	"reserved_zero0":                       linuxX64MemoryRootReservedZero0Offset,
	"worker_generation":                    linuxX64MemoryRootWorkerGenerationOffset,
	"worker_arena":                         linuxX64MemoryRootWorkerArenaOffset,
	"domain_arena_generation":              linuxX64MemoryRootDomainArenaGenerationOffset,
	"domain_arena":                         linuxX64MemoryRootDomainArenaOffset,
	"direct_issued":                        linuxX64MemoryRootDirectIssuedOffset,
	"direct_epoch":                         linuxX64MemoryRootDirectEpochOffset,
	"direct_metadata":                      linuxX64MemoryRootDirectMetadataOffset,
	"page_map_arena":                       linuxX64MemoryRootPageMapArenaOffset,
	"page_map_node_count":                  linuxX64MemoryRootPageMapNodeCountOffset,
	"span_block_arena":                     linuxX64MemoryRootSpanBlockArenaOffset,
	"span_issued":                          linuxX64MemoryRootSpanIssuedOffset,
	"remote_arena":                         linuxX64MemoryRootRemoteArenaOffset,
	"remote_arena_bytes":                   linuxX64MemoryRootRemoteArenaBytesOffset,
	"remote_route_layout_digest":           linuxX64MemoryRootRemoteRouteLayoutDigestOffset,
	"cached_virtual_bytes":                 linuxX64MemoryRootCachedVirtualBytesOffset,
	"cached_mapping_count":                 linuxX64MemoryRootCachedMappingCountOffset,
	"cached_virtual_peak":                  linuxX64MemoryRootCachedVirtualPeakOffset,
	"cached_mapping_peak":                  linuxX64MemoryRootCachedMappingPeakOffset,
	"cache_rejection_count":                linuxX64MemoryRootCacheRejectionCountOffset,
	"cache_eviction_count":                 linuxX64MemoryRootCacheEvictionCountOffset,
	"cached_virtual_cap":                   linuxX64MemoryRootCachedVirtualCapOffset,
	"cached_mapping_cap":                   linuxX64MemoryRootCachedMappingCapOffset,
	"max_live_count":                       linuxX64MemoryRootMaxLiveCountOffset,
	"max_live_logical_bytes":               linuxX64MemoryRootMaxLiveLogicalBytesOffset,
	"reserved_zero_teardown_legacy":        linuxX64MemoryRootReservedZeroTeardownLegacyOffset,
	"teardown_stage":                       linuxX64MemoryRootTeardownStageOffset,
	"teardown_cursor_kind":                 linuxX64MemoryRootTeardownCursorKindOffset,
	"teardown_manifest_digest":             linuxX64MemoryRootTeardownManifestDigestOffset,
	"telemetry_storage":                    linuxX64MemoryRootTelemetryStorageOffset,
	"allocator_authority_arena":            linuxX64MemoryRootAllocatorAuthorityArenaOffset,
	"allocator_authority_arena_bytes":      linuxX64MemoryRootAllocatorAuthorityArenaBytesOffset,
	"allocator_authority_count":            linuxX64MemoryRootAllocatorAuthorityCountOffset,
	"reserved_zero2":                       linuxX64MemoryRootReservedZero2Offset,
	"allocator_authority_arena_generation": linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset,
	"teardown_stage_bitmap":                linuxX64MemoryRootTeardownStageBitmapOffset,
	"teardown_cursor":                      linuxX64MemoryRootTeardownCursorOffset,
	"teardown_unmap_count":                 linuxX64MemoryRootTeardownUnmapCountOffset,
	"teardown_last_errno":                  linuxX64MemoryRootTeardownLastErrnoOffset,
	"reserved_zero3":                       linuxX64MemoryRootReservedZero3Offset,
	"configuration_digest":                 linuxX64MemoryRootConfigurationDigestOffset,
	"allocator_authority_layout_digest":    linuxX64MemoryRootAllocatorAuthorityLayoutDigestOffset,
	"process_root_layout_digest":           linuxX64MemoryRootProcessRootLayoutDigestOffset,
	"teardown_plan_digest":                 linuxX64MemoryRootTeardownPlanDigestOffset,
	"teardown_plan_ptr":                    linuxX64MemoryRootTeardownPlanPtrOffset,
	"teardown_plan_bytes":                  linuxX64MemoryRootTeardownPlanBytesOffset,
	"teardown_plan_entry_count":            linuxX64MemoryRootTeardownPlanEntryCountOffset,
	"teardown_plan_serialized_bytes":       linuxX64MemoryRootTeardownPlanSerializedBytesOffset,
	"lifecycle_generation":                 linuxX64MemoryRootLifecycleGenerationOffset,
	"teardown_manifest_generation":         linuxX64MemoryRootTeardownManifestGenerationOffset,
	"process_allocator_authority":          linuxX64MemoryRootProcessAllocatorAuthorityOffset,
	"domain_owner_layout_digest":           linuxX64MemoryRootDomainOwnerLayoutDigestOffset,
	"domain_arena_bytes":                   linuxX64MemoryRootDomainArenaBytesOffset,
	"lifecycle_authority_ptr":              linuxX64MemoryRootLifecycleAuthorityPtrOffset,
	"lifecycle_authority_bytes":            linuxX64MemoryRootLifecycleAuthorityBytesOffset,
	"lifecycle_mutable_bytes":              linuxX64MemoryRootLifecycleMutableBytesOffset,
	"reserved_zero_freeze_external":        linuxX64MemoryRootReservedZeroFreezeExternalOffset,
	"bootstrap_identity_digest":            linuxX64MemoryRootBootstrapIdentityDigestOffset,
	"lifecycle_profile_digest":             linuxX64MemoryRootLifecycleProfileDigestOffset,
	"expected_directory_bound_mask":        linuxX64MemoryRootExpectedDirectoryBoundMaskOffset,
	"expected_external_present_mask":       linuxX64MemoryRootExpectedExternalPresentMaskOffset,
	"coordinator_main_tid":                 linuxX64MemoryRootCoordinatorMainTIDOffset,
	"reserved_zero4a":                      linuxX64MemoryRootReservedZero4aOffset,
	"kernel_main_handle":                   linuxX64MemoryRootKernelMainHandleOffset,
	"reserved_zero4":                       linuxX64MemoryRootReservedZero4Offset,
	"typed_owner_directory":                linuxX64MemoryRootTypedOwnerDirectoryOffset,
	"process_authority_record":             linuxX64MemoryRootProcessAuthorityRecordOffset,
	"island_debug_reserved_virtual_bytes":  linuxX64MemoryRootIslandDebugReservedVirtualBytesOffset,
	"island_debug_reserved_mapping_count":  linuxX64MemoryRootIslandDebugReservedMappingCountOffset,
	"island_debug_retained_virtual_bytes":  linuxX64MemoryRootIslandDebugRetainedVirtualBytesOffset,
	"island_debug_retained_mapping_count":  linuxX64MemoryRootIslandDebugRetainedMappingCountOffset,
	"island_debug_virtual_cap":             linuxX64MemoryRootIslandDebugVirtualCapOffset,
	"island_debug_mapping_cap":             linuxX64MemoryRootIslandDebugMappingCapOffset,
	"island_debug_retention_sequence":      linuxX64MemoryRootIslandDebugRetentionSequenceOffset,
	"island_backing_provider_digest":       linuxX64MemoryRootIslandBackingProviderDigestOffset,
	"island_layout_digest":                 linuxX64MemoryRootIslandLayoutDigestOffset,
	"reserved_zero5":                       linuxX64MemoryRootReservedZero5Offset,
}

func TestLinuxX64MemoryRootLayoutMatchesProcessRootLeafV2(t *testing.T) {
	if err := validateLinuxX64MemoryRootLayout(); err != nil {
		t.Fatalf("validateLinuxX64MemoryRootLayout: %v", err)
	}
	const schema = runtimeabi.MemrtSuccessorProcessRootLayoutSchemaV2
	record, ok := runtimeabi.MemrtSuccessorRecordV3(schema, schema)
	if !ok {
		t.Fatalf("process-root record is absent from the successor table")
	}
	// The leaf states the minimum record alignment; the emitter places the
	// root on a page because the root is a teardown extent of its own
	// (teardown_plan_entry_extent: base page aligned, exact 16384 bytes).
	if record.Size != linuxX64MemoryRootBytes || record.Align <= 0 ||
		linuxX64MemoryRootAlignment%record.Align != 0 ||
		linuxX64MemoryRootAlignment%linuxX64MemoryLifecycleEvidencePageBytes != 0 {
		t.Fatalf(
			"process-root record = size:%d align:%d, emitter = size:%d align:%d",
			record.Size, record.Align,
			linuxX64MemoryRootBytes, linuxX64MemoryRootAlignment,
		)
	}
	seen := make(map[string]bool, len(linuxX64MemoryRootLeafFieldOffsets))
	leafFields := 0
	for _, field := range runtimeabi.MemrtSuccessorFieldsV3() {
		if field.Leaf != schema {
			continue
		}
		leafFields++
		if field.Record != "" {
			t.Fatalf("process-root field %q carries record %q", field.Name, field.Record)
		}
		offset, ok := linuxX64MemoryRootLeafFieldOffsets[field.Name]
		if !ok {
			t.Fatalf("process-root leaf field %q has no emitter constant", field.Name)
		}
		if offset != field.Offset {
			t.Fatalf(
				"process-root field %q: emitter offset %d, leaf offset %d",
				field.Name, offset, field.Offset,
			)
		}
		if seen[field.Name] {
			t.Fatalf("process-root leaf field %q is duplicated", field.Name)
		}
		seen[field.Name] = true
	}
	if leafFields == 0 {
		t.Fatalf("successor table has no process-root fields")
	}
	if leafFields != len(linuxX64MemoryRootLeafFieldOffsets) {
		for name := range linuxX64MemoryRootLeafFieldOffsets {
			if !seen[name] {
				t.Errorf("emitter constant %q has no process-root leaf field", name)
			}
		}
		t.Fatalf(
			"process-root leaf fields = %d, emitter constants = %d",
			leafFields, len(linuxX64MemoryRootLeafFieldOffsets),
		)
	}
	for _, enum := range []struct {
		group string
		name  string
		want  int
	}{
		{"root_state", "UNINITIALIZED", int(linuxX64MemoryLifecycleUninitialized)},
		{"root_state", "INITIALIZING", int(linuxX64MemoryLifecycleInitializing)},
		{"root_state", "ACTIVE", int(linuxX64MemoryLifecycleActive)},
	} {
		value, ok := runtimeabi.MemrtSuccessorEnumV3(schema, enum.group, enum.name)
		if !ok || value != enum.want {
			t.Fatalf("%s.%s = %d (present=%v), emitter %d", enum.group, enum.name, value, ok, enum.want)
		}
	}
}

func TestLinuxX64MemoryRootLeafDigestsBindTheCompiledLeaves(t *testing.T) {
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		t.Fatalf("resolveMemoryRootLeafDigests: %v", err)
	}
	var zero [32]byte
	for name, digest := range map[string][32]byte{
		"allocator_authority": digests.allocatorAuthority,
		"process_root":        digests.processRoot,
		"domain_owner":        digests.domainOwner,
	} {
		if digest == zero {
			t.Fatalf("%s leaf digest is zero", name)
		}
	}
	if digests.allocatorAuthority == digests.processRoot ||
		digests.processRoot == digests.domainOwner {
		t.Fatalf("leaf digests must be distinct")
	}
}

func TestLinuxX64AllocatorAuthorityRecordMatchesLeafV1(t *testing.T) {
	schema := runtimeabi.MemrtSuccessorAllocatorAuthorityLayoutSchemaV1
	record, ok := runtimeabi.MemrtSuccessorRecordV3(schema, "MemrtAllocatorAuthorityV1")
	if !ok {
		t.Fatalf("successor table has no MemrtAllocatorAuthorityV1 record")
	}
	if record.Size != linuxX64MemoryAllocatorAuthorityRecordBytes || record.Align != 64 {
		t.Fatalf("record size/align = %d/%d", record.Size, record.Align)
	}
	for _, field := range []struct {
		name string
		want int
	}{
		{"control", linuxX64MemoryAllocatorAuthorityControlOffset},
		{"domain_handle", linuxX64MemoryAllocatorAuthorityDomainHandleOffset},
		{"provider_id", linuxX64MemoryAllocatorAuthorityProviderIDOffset},
		{"abi_major", linuxX64MemoryAllocatorAuthorityABIMajorOffset},
		{"flags", linuxX64MemoryAllocatorAuthorityFlagsOffset},
		{"issuer_epoch", linuxX64MemoryAllocatorAuthorityIssuerEpochOffset},
		{
			"memory_runtime_full_provider_digest",
			linuxX64MemoryAllocatorAuthorityDigestOffset,
		},
	} {
		leaf, ok := runtimeabi.MemrtSuccessorFieldV3(schema, "", field.name)
		if !ok || leaf.Offset != field.want {
			t.Fatalf(
				"%s offset = %d (present=%v), emitter %d",
				field.name, leaf.Offset, ok, field.want,
			)
		}
	}
	for _, enum := range []struct {
		group string
		name  string
		want  int
	}{
		{"control_state", "EMPTY", linuxX64MemoryAllocatorAuthorityStateEmpty},
		{"control_state", "ISSUING", linuxX64MemoryAllocatorAuthorityStateIssuing},
		{"control_state", "ACTIVE", linuxX64MemoryAllocatorAuthorityStateActive},
		{"control_state", "REVOKING", linuxX64MemoryAllocatorAuthorityStateRevoking},
		{"control_state", "REVOKED", linuxX64MemoryAllocatorAuthorityStateRevoked},
		{"control_state", "RETIRED", linuxX64MemoryAllocatorAuthorityStateRetired},
	} {
		value, ok := runtimeabi.MemrtSuccessorEnumV3(schema, enum.group, enum.name)
		if !ok || value != enum.want {
			t.Fatalf("%s.%s = %d (present=%v), emitter %d", enum.group, enum.name, value, ok, enum.want)
		}
	}
	rootSchema := runtimeabi.MemrtSuccessorProcessRootLayoutSchemaV2
	for _, flag := range []struct {
		name string
		want int
	}{
		{"KERNEL_BOUND", linuxX64MemoryRootFlagKernelBound},
		{"REMOTE_READY", linuxX64MemoryRootFlagRemoteReady},
		{"CACHE_GOVERNOR_READY", linuxX64MemoryRootFlagCacheGovernorReady},
		{"AUTHORITY_READY", linuxX64MemoryRootFlagAuthorityReady},
	} {
		// TEARDOWN_MANIFEST_FROZEN=16 and OWNER_DIRECTORY_READY=32 share one
		// multi-assignment leaf line that the projection generators do not
		// expand into the enum table yet.

		value, ok := runtimeabi.MemrtSuccessorEnumV3(rootSchema, "root_flag", flag.name)
		if !ok || value != flag.want {
			t.Fatalf("root_flag.%s = %d (present=%v), emitter %d", flag.name, value, ok, flag.want)
		}
	}
	handle := uint64(linuxX64MemoryProcessAllocatorAuthorityHandle)
	if handle>>32 != 1 || uint32(handle) != 1 {
		t.Fatalf("process authority handle must be generation 1, slot_plus_one 1")
	}
}

func TestLinuxX64TypedOwnerDirectoryMatchesLeafV2(t *testing.T) {
	schema := runtimeabi.MemrtSuccessorTypedOwnerDirectorySchemaV2
	directory, ok := runtimeabi.MemrtSuccessorRecordV3(schema, "MemoryTypedOwnerDirectoryV2")
	if !ok || directory.Size != linuxX64MemoryRootTypedOwnerDirectoryBytes ||
		directory.Align != 64 {
		t.Fatalf("MemoryTypedOwnerDirectoryV2 = %+v, %v", directory, ok)
	}
	entry, ok := runtimeabi.MemrtSuccessorRecordV3(schema, "MemoryTypedOwnerDirectoryEntryV2")
	if !ok || entry.Size != linuxX64MemoryTypedOwnerDirectoryEntryBytes || entry.Align != 8 {
		t.Fatalf("MemoryTypedOwnerDirectoryEntryV2 = %+v, %v", entry, ok)
	}
	if linuxX64MemoryTypedOwnerDirectoryEntriesOffset+
		linuxX64MemoryTypedOwnerDirectoryEntryCount*linuxX64MemoryTypedOwnerDirectoryEntryBytes !=
		linuxX64MemoryRootTypedOwnerDirectoryBytes ||
		linuxX64MemoryRootTypedOwnerDirectoryOffset%64 != 0 {
		t.Fatal("typed-owner directory extent is inconsistent")
	}
	for name, offset := range map[string]int{
		"abi_version":     linuxX64MemoryTypedOwnerDirectoryABIVersionOffset,
		"directory_bytes": linuxX64MemoryTypedOwnerDirectoryBytesOffset,
		"control":         linuxX64MemoryTypedOwnerDirectoryControlOffset,
		"entry_count":     linuxX64MemoryTypedOwnerDirectoryEntryCountOffset,
		"entry_bytes":     linuxX64MemoryTypedOwnerDirectoryEntryBytesOffset,
		"bound_mask":      linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset,
		"reserved_zero0":  linuxX64MemoryTypedOwnerDirectoryReservedZeroOffset,
	} {
		field, ok := runtimeabi.MemrtSuccessorFieldV3(schema, "directory", name)
		if !ok || field.Offset != offset {
			t.Fatalf("directory field %s = %+v, %v, want offset %d", name, field, ok, offset)
		}
	}
	reserved, _ := runtimeabi.MemrtSuccessorFieldV3(schema, "directory", "reserved_zero0")
	if reserved.Type != "u8[96]" ||
		linuxX64MemoryTypedOwnerDirectoryReservedZeroOffset+96 !=
			linuxX64MemoryTypedOwnerDirectoryEntriesOffset {
		t.Fatalf("reserved_zero0 = %+v", reserved)
	}
	// Leaf lines: directory_control|state|bits=0..1|INITIALIZING=0|ACTIVE=1|
	// QUIESCING=2, operation_count bits 2..9, generation bits 32..63. The
	// generators do not expand these control lines into the enum table.
	if linuxX64MemoryTypedOwnerDirectoryStateInitializing != 0 ||
		linuxX64MemoryTypedOwnerDirectoryStateActive != 1 ||
		linuxX64MemoryTypedOwnerDirectoryStateQuiescing != 2 ||
		linuxX64MemoryTypedOwnerDirectoryStateMask != 0x3 ||
		linuxX64MemoryTypedOwnerDirectoryOperationMask != 0x3fc ||
		linuxX64MemoryTypedOwnerDirectoryGenerationShift != 32 ||
		linuxX64MemoryTypedOwnerDirectoryActiveControl != 0x0000000100000001 ||
		linuxX64MemoryTypedOwnerDirectoryQuiescingControl != 0x0000000100000002 {
		t.Fatal("typed-owner directory control encoding changed")
	}
	for name, want := range map[string]int{
		"ACTOR_TASK": 1, "REQUEST": 2, "ISLAND": 3, "RUNTIME": 4,
		"SURFACE_RENDER": 5, "SURFACE_TEXT": 6,
	} {
		got, ok := runtimeabi.MemrtSuccessorEnumV3(schema, "resolver_profile", name)
		if !ok || got != want {
			t.Fatalf("resolver_profile %s = %d, %v, want %d", name, got, ok, want)
		}
	}
}
