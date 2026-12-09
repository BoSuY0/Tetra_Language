package memrt

import "testing"

// TestLinuxX64CoordinatorOffsetsMatchLeafV1 pins the freeze set, external
// plan and external progress constants to the compiled lifecycle leaf.
func TestLinuxX64CoordinatorOffsetsMatchLeafV1(t *testing.T) {
	rows := []struct {
		record string
		name   string
		offset int
	}{
		{"freeze_set_header", "abi_u32_1", linuxX64MemoryFreezeSetABIOffset},
		{"freeze_set_header", "set_bytes_u32_832", linuxX64MemoryFreezeSetBytesOffset},
		{"freeze_set_header", "header_bytes_u32_192", linuxX64MemoryFreezeSetHeaderBytesOffset},
		{"freeze_set_header", "receipt_bytes_u32_128", linuxX64MemoryFreezeSetReceiptBytesOffset},
		{
			"freeze_set_header", "set_generation_u64_equal_authority_generation",
			linuxX64MemoryFreezeSetGenerationOffset,
		},
		{
			"freeze_set_header", "directory_control_generation_u64_nonzero",
			linuxX64MemoryFreezeSetDirectoryGenOffset,
		},
		{
			"freeze_set_header", "memory_root_generation_u64",
			linuxX64MemoryFreezeSetRootGenerationOffset,
		},
		{"freeze_set_header", "bound_mask_u64", linuxX64MemoryFreezeSetBoundMaskOffset},
		{
			"freeze_set_header", "present_mask_u64_bits0_to4",
			linuxX64MemoryFreezeSetPresentMaskOffset,
		},
		{
			"freeze_set_header", "receipt_count_u32_popcount_present",
			linuxX64MemoryFreezeSetReceiptCountOffset,
		},
		{"freeze_set_header", "profile_u32", linuxX64MemoryFreezeSetProfileOffset},
		{
			"freeze_set_header", "capability_union_digest_bytes32",
			linuxX64MemoryFreezeSetCapabilityUnionOffset,
		},
		{
			"freeze_set_header", "typed_owner_directory_layout_digest_bytes32_nonzero",
			linuxX64MemoryFreezeSetDirectoryDigestOffset,
		},
		{
			"freeze_set_header", "object_contract_registry_schema_digest_bytes32",
			linuxX64MemoryFreezeSetRegistryDigestOffset,
		},
		{
			"freeze_set_header", "memory_plan_digest_bytes32",
			linuxX64MemoryFreezeSetPlanDigestOffset,
		},
		{"external_plan_header", "abi_u32_1", linuxX64MemoryExternalPlanABIOffset},
		{"external_plan_header", "bytes_u32_384", linuxX64MemoryExternalPlanBytesOffset},
		{
			"external_plan_header", "entry_count_u32_0_to_5",
			linuxX64MemoryExternalPlanEntryCountOffset,
		},
		{"external_plan_header", "entry_bytes_u32_64", linuxX64MemoryExternalPlanEntryBytesOffset},
		{
			"external_plan_header", "lifecycle_generation_u64",
			linuxX64MemoryExternalPlanLifecycleOffset,
		},
		{
			"external_plan_header", "memory_root_generation_u64",
			linuxX64MemoryExternalPlanRootGenerationOffset,
		},
		{
			"external_plan_header", "freeze_set_digest_bytes32",
			linuxX64MemoryExternalPlanFreezeSetDigestOffset,
		},
		{"external_progress", "abi_u32_1", linuxX64MemoryExternalProgressABIOffset},
		{"external_progress", "bytes_u32_96", linuxX64MemoryExternalProgressBytesOffset},
		{
			"external_progress", "lifecycle_generation_u64_exact1",
			linuxX64MemoryExternalProgressLifecycleOffset,
		},
		{
			"external_progress", "external_plan_digest_bytes32",
			linuxX64MemoryExternalProgressPlanDigestOffset,
		},
		{"external_progress", "cursor_u32", linuxX64MemoryExternalProgressCursorOffset},
		{"external_progress", "state_u32", linuxX64MemoryExternalProgressStateOffset},
		{"external_progress", "last_errno_u32", linuxX64MemoryExternalProgressErrnoOffset},
		{"external_progress", "unmap_count_u32", linuxX64MemoryExternalProgressUnmapOffset},
		{
			"external_progress", "snapshot_even_sequence_u64",
			linuxX64MemoryExternalProgressSequenceOffset,
		},
		{
			"external_progress",
			"coordinator_main_tid_u64_high32_zero_equal_authority_main_tid",
			linuxX64MemoryExternalProgressMainTIDOffset,
		},
		{
			"external_progress", "reserved_zero_bytes16",
			linuxX64MemoryExternalProgressReservedOffset,
		},
	}
	records := map[string]map[string]int{}
	for _, row := range rows {
		fields, ok := records[row.record]
		if !ok {
			fields = lifecycleLeafRowsForTest(t, row.record)
			records[row.record] = fields
		}
		offset, ok := fields[row.name]
		if !ok {
			t.Fatalf("leaf row %s.%s is missing", row.record, row.name)
		}
		if offset != row.offset {
			t.Fatalf("%s.%s offset = %d, want %d", row.record, row.name, offset, row.offset)
		}
	}
	const setEnd = linuxX64MemoryFreezeSetOffset + linuxX64MemoryFreezeSetBytes
	if setEnd != linuxX64MemoryExternalPlanOffset ||
		linuxX64MemoryExternalPlanOffset+linuxX64MemoryExternalPlanBytes !=
			linuxX64MemoryLifecycleEvidenceBytes {
		t.Fatal("evidence layout is not receipt, freeze set, external plan")
	}
	line := lifecycleLeafLineForTest(t, "external_progress_state")
	want := "external_progress_state=NOT_BUILT0|FROZEN1|UNMAPPING2|RETRY3|COMPLETE4|other_fatal"
	if line != want {
		t.Fatalf("external progress states = %q", line)
	}
	if linuxX64MemoryExternalStateNotBuilt != 0 || linuxX64MemoryExternalStateFrozen != 1 ||
		linuxX64MemoryExternalStateUnmapping != 2 || linuxX64MemoryExternalStateRetry != 3 ||
		linuxX64MemoryExternalStateComplete != 4 {
		t.Fatal("external progress state constants differ from the leaf")
	}
}
