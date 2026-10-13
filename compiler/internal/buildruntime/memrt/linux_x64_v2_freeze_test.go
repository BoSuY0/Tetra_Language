package memrt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// lifecycleLeafRowsForTest reads the compiled lifecycle leaf projection,
// verifies it reconstructs the generated leaf digest, and returns every
// "name@offset" field of the named record. The generated table projects
// only the profile, authority and bootstrap records, so the plan, manifest
// and receipt rows are read from the leaf text itself.
func lifecycleLeafRowsForTest(t *testing.T, record string) map[string]int {
	t.Helper()
	rows := map[string]int{}
	for _, line := range lifecycleLeafLinesForTest(t) {
		if !strings.HasPrefix(line, record+"=") {
			continue
		}
		for _, field := range strings.Split(line[len(record)+1:], "|") {
			at := strings.LastIndex(field, "@")
			if at < 0 {
				continue
			}
			offset, err := strconv.Atoi(field[at+1:])
			if err != nil {
				continue
			}
			rows[field[:at]] = offset
		}
	}
	if len(rows) == 0 {
		t.Fatalf("record %s has no offset rows", record)
	}
	return rows
}

// lifecycleLeafLinesForTest reads the compiled lifecycle leaf projection and
// verifies it reconstructs the generated leaf digest.
func lifecycleLeafLinesForTest(t *testing.T) []string {
	t.Helper()
	return contractLeafLinesForTest(t, runtimeabi.MemrtSuccessorLifecycleBindingSchemaV1)
}

// contractLeafLinesForTest reads the compiled projection of one successor
// leaf and verifies it reconstructs the generated leaf digest.
func contractLeafLinesForTest(t *testing.T, schema string) []string {
	t.Helper()
	var leaf runtimeabi.MemrtContractLeafV1
	for _, candidate := range runtimeabi.MemrtSuccessorContractLeavesV3() {
		if candidate.Schema == schema {
			leaf = candidate
		}
	}
	if leaf.ProjectionFile == "" {
		t.Fatalf("leaf %s has no projection file", schema)
	}
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "..", "docs", "contracts", "memory", leaf.ProjectionFile,
	))
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		CanonicalLeaf struct {
			SourceLines []string `json:"source_lines"`
		} `json:"canonical_leaf"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(strings.Join(value.CanonicalLeaf.SourceLines, "\n") + "\n"))
	if hex.EncodeToString(sum[:]) != leaf.LeafSHA256 {
		t.Fatalf("projection %s does not reconstruct the compiled leaf", leaf.ProjectionFile)
	}
	return value.CanonicalLeaf.SourceLines
}

// lifecycleLeafLineForTest returns the exact leaf line of one record.
func lifecycleLeafLineForTest(t *testing.T, record string) string {
	t.Helper()
	for _, line := range lifecycleLeafLinesForTest(t) {
		if strings.HasPrefix(line, record+"=") {
			return line
		}
	}
	t.Fatalf("record %s is missing from the lifecycle leaf", record)
	return ""
}

// TestLinuxX64FreezeOffsetsMatchLeafV1 pins every plan, entry, manifest and
// receipt constant of the freeze transaction to the compiled lifecycle leaf.
func TestLinuxX64FreezeOffsetsMatchLeafV1(t *testing.T) {
	rows := []struct {
		record string
		name   string
		offset int
	}{
		{"memory_plan_header", "abi_u32_5", linuxX64MemoryPlanHeaderABIOffset},
		{"memory_plan_header", "bytes_u32_525376", linuxX64MemoryPlanHeaderBytesOffset},
		{
			"memory_plan_header",
			"entry_count_u32_equal_manifest_entry_count_2_to_4104",
			linuxX64MemoryPlanHeaderEntryCountOffset,
		},
		{
			"memory_plan_header",
			"serialized_bytes_u32_equal64_plus_entry_count_times128",
			linuxX64MemoryPlanHeaderSerializedOffset,
		},
		{"memory_plan_header", "root_generation_u64", linuxX64MemoryPlanHeaderRootGenOffset},
		{
			"memory_plan_header", "lifecycle_generation_u64",
			linuxX64MemoryPlanHeaderLifecycleOffset,
		},
		{
			"memory_plan_header", "configuration_digest_bytes32",
			linuxX64MemoryPlanHeaderConfigOffset,
		},
		{"memory_plan_entry", "abi_u32_1", linuxX64MemoryPlanEntryABIOffset},
		{"memory_plan_entry", "bytes_u32_128", linuxX64MemoryPlanEntryBytesOffset},
		{"memory_plan_entry", "stage_u32", linuxX64MemoryPlanEntryStageOffset},
		{"memory_plan_entry", "ordinal_u32", linuxX64MemoryPlanEntryOrdinalOffset},
		{"memory_plan_entry", "base_u64", linuxX64MemoryPlanEntryBaseOffset},
		{"memory_plan_entry", "length_u64", linuxX64MemoryPlanEntryLengthOffset},
		{"memory_plan_entry", "generation_u64", linuxX64MemoryPlanEntryGenerationOffset},
		{"memory_plan_entry", "source_kind_u32", linuxX64MemoryPlanEntrySourceKindOffset},
		{"memory_plan_entry", "reserved_zero_u32", linuxX64MemoryPlanEntryReservedOffset},
		{
			"memory_plan_entry", "configuration_digest_bytes32",
			linuxX64MemoryPlanEntryConfigDigestOffset,
		},
		{
			"memory_plan_entry", "source_contract_digest_bytes32",
			linuxX64MemoryPlanEntrySourceDigestOffset,
		},
		{"memory_plan_entry", "source_identity0_u64", linuxX64MemoryPlanEntryIdentity0Offset},
		{"memory_plan_entry", "source_identity1_u64", linuxX64MemoryPlanEntryIdentity1Offset},
		{"manifest_layout", "abi_u32_5", linuxX64MemoryManifestABIOffset},
		{"manifest_layout", "bytes_u32_160", linuxX64MemoryManifestBytesOffset},
		{"manifest_layout", "lifecycle_generation_u64", linuxX64MemoryManifestLifecycleGenOffset},
		{"manifest_layout", "manifest_generation_u64", linuxX64MemoryManifestGenerationOffset},
		{"manifest_layout", "main_tid_u32", linuxX64MemoryManifestMainTIDOffset},
		{"manifest_layout", "profile_u32", linuxX64MemoryManifestProfileOffset},
		{"manifest_layout", "kernel_main_handle_u64", linuxX64MemoryManifestKernelHandleOffset},
		{"manifest_layout", "root_generation_u64", linuxX64MemoryManifestRootGenOffset},
		{"manifest_layout", "memory_plan_digest_bytes32", linuxX64MemoryManifestPlanDigestOffset},
		{"manifest_layout", "stage_bitmap_u64", linuxX64MemoryManifestStageBitmapOffset},
		{"manifest_layout", "cursor_u64", linuxX64MemoryManifestCursorOffset},
		{"manifest_layout", "unmap_count_u64", linuxX64MemoryManifestUnmapCountOffset},
		{"manifest_layout", "last_errno_u32", linuxX64MemoryManifestLastErrnoOffset},
		{"manifest_layout", "stage_u32", linuxX64MemoryManifestStageOffset},
		{"manifest_layout", "cursor_kind_u32", linuxX64MemoryManifestCursorKindOffset},
		{"manifest_layout", "entry_count_u32_2_to_4104", linuxX64MemoryManifestEntryCountOffset},
		{
			"manifest_layout", "remote_route_layout_digest_bytes32",
			linuxX64MemoryManifestRouteDigestOffset,
		},
		{"manifest_layout", "reserved_zero_bytes8", linuxX64MemoryManifestReservedOffset},
		{"freeze_transaction_receipt", "abi_u32_1", linuxX64MemoryFreezeReceiptABIOffset},
		{
			"freeze_transaction_receipt", "receipt_bytes_u32_128",
			linuxX64MemoryFreezeReceiptBytesOffset,
		},
		{
			"freeze_transaction_receipt", "lifecycle_generation_u64_1",
			linuxX64MemoryFreezeReceiptLifecycleOffset,
		},
		{
			"freeze_transaction_receipt", "root_generation_u64_1",
			linuxX64MemoryFreezeReceiptRootGenOffset,
		},
		{
			"freeze_transaction_receipt", "entry_count_u32_2_to4104",
			linuxX64MemoryFreezeReceiptEntryCountOffset,
		},
		{
			"freeze_transaction_receipt",
			"serialized_bytes_u32_equal64_plus_entry_count_times128",
			linuxX64MemoryFreezeReceiptSerializedOffset,
		},
		{
			"freeze_transaction_receipt", "plan_digest_bytes32",
			linuxX64MemoryFreezeReceiptPlanDigestOffset,
		},
		{
			"freeze_transaction_receipt", "configuration_digest_bytes32",
			linuxX64MemoryFreezeReceiptConfigOffset,
		},
		{
			"freeze_transaction_receipt", "plan_base_u64_exact___tetra_memrt_teardown_plan_v5",
			linuxX64MemoryFreezeReceiptPlanBaseOffset,
		},
		{
			"freeze_transaction_receipt", "logical_bytes_u64_525376",
			linuxX64MemoryFreezeReceiptLogicalOffset,
		},
		{
			"freeze_transaction_receipt", "page_extent_u64_528384",
			linuxX64MemoryFreezeReceiptExtentOffset,
		},
		{
			"freeze_transaction_receipt", "flags_u32_READ_ONLY_SEALED1",
			linuxX64MemoryFreezeReceiptFlagsOffset,
		},
		{
			"freeze_transaction_receipt", "reserved_zero_u32",
			linuxX64MemoryFreezeReceiptReservedOffset,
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
	root := runtimeabi.MemrtSuccessorProcessRootLayoutSchemaV2
	for name, want := range map[string]int{
		"ALLOCATOR_AUTHORITY_ARENA": linuxX64MemoryTeardownStageAllocatorAuthority,
		"REMOTE_ARENA":              linuxX64MemoryTeardownStageRemoteArena,
		"WORKER_ARENA":              linuxX64MemoryTeardownStageWorkerArena,
		"DOMAIN_ARENA":              linuxX64MemoryTeardownStageDomainArena,
		"PAGE_MAP_ARENA":            linuxX64MemoryTeardownStagePageMapArena,
		"DIRECT_METADATA_ARENA":     linuxX64MemoryTeardownStageDirectMetadata,
		"SPAN_BLOCK_ARENA":          linuxX64MemoryTeardownStageSpanBlockArena,
		"ROOT_MAPPING":              linuxX64MemoryTeardownStageRoot,
	} {
		stage, ok := runtimeabi.MemrtSuccessorEnumV3(root, "teardown_stage", name)
		if !ok || stage != want {
			t.Fatalf("teardown_stage %s = %d/%v, want %d", name, stage, ok, want)
		}
		kindName := name
		if name == "ROOT_MAPPING" {
			kindName = "ROOT"
		}
		kind, ok := runtimeabi.MemrtSuccessorEnumV3(root, "teardown_source_kind", kindName)
		if !ok || kind != want+linuxX64MemoryPlanEntrySourceKindStageDelta {
			t.Fatalf("teardown_source_kind %s = %d/%v", name, kind, ok)
		}
	}
	if linuxX64MemoryPlanHeaderBytes+linuxX64MemoryLifecycleConfigurationPlanCapacity*
		linuxX64MemoryPlanEntryBytes != linuxX64MemoryLifecyclePlanBytes {
		t.Fatalf("plan capacity does not cover %d bytes", linuxX64MemoryLifecyclePlanBytes)
	}
	if linuxX64MemoryFreezeReceiptBytes+832+384 != linuxX64MemoryLifecycleEvidenceBytes {
		t.Fatalf("evidence layout does not sum to %d", linuxX64MemoryLifecycleEvidenceBytes)
	}
}

// TestLinuxX64FreezePlanSourcesFollowStageOrder pins the fixed stage table:
// numeric stage order, source kind = stage + 1, both mandatory rows and the
// contract digests each row publishes.
func TestLinuxX64FreezePlanSourcesFollowStageOrder(t *testing.T) {
	sources := freezePlanEntrySources()
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != linuxX64MemoryTeardownStageRoot {
		t.Fatalf("stage table has %d rows, want %d", len(sources), linuxX64MemoryTeardownStageRoot)
	}
	mandatory := 0
	for i, source := range sources {
		if source.stage != i+1 {
			t.Fatalf("row %d carries stage %d", i, source.stage)
		}
		if source.mandatory {
			mandatory++
		}
		if source.length == 0 || source.length%4096 != 0 {
			t.Fatalf("stage %d length %d is not a page multiple", source.stage, source.length)
		}
		if source.pointerOffset < 0 && source.stage != linuxX64MemoryTeardownStageRoot {
			t.Fatalf("stage %d has no root pointer", source.stage)
		}
		if !source.mandatory && len(source.absentZero) == 0 {
			t.Fatalf("optional stage %d has no absent predicate", source.stage)
		}
		if !source.digestFromRoot {
			digest := source.digest(digests, memoryRuntimeLifecycleRegions{})
			if digest == [32]byte{} {
				t.Fatalf("stage %d has no source contract digest", source.stage)
			}
			if source.stage == linuxX64MemoryTeardownStageRemoteArena &&
				digest != runtimeabi.MemoryRuntimeRemoteRouteLayoutDigestV1() {
				t.Fatal("remote arena teardown does not bind the remote-route contract")
			}
		}
	}
	if mandatory != linuxX64MemoryPlanMandatoryEntryCount {
		t.Fatalf("mandatory rows = %d, want %d", mandatory, linuxX64MemoryPlanMandatoryEntryCount)
	}
	if !sources[0].mandatory || sources[len(sources)-1].pointerOffset != -1 {
		t.Fatal("allocator authority and root rows must be the mandatory rows")
	}
}

func TestEmitFreezeRequirePlanExtentRejectsUnencodableLength(t *testing.T) {
	for _, length := range []uint64{0, 1 << 31, ^uint64(0)} {
		t.Run(strconv.FormatUint(length, 10), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("length %d did not fail generation", length)
				}
			}()
			emitFreezeRequirePlanExtent(&x64.Emitter{}, length, new([]int))
		})
	}

	// MaxInt32 remains encodable as the positive imm32 used for candidateEnd.
	emitFreezeRequirePlanExtent(&x64.Emitter{}, 1<<31-1, new([]int))
}
