package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeabi"
)

const lifecycleAuthorityProbeSymbolForTest = "__memrt_candidate_lifecycle_authority_probe_v2"

func TestLinuxX64LifecycleBindingOffsetsMatchLeafV1(t *testing.T) {
	schema := runtimeabi.MemrtSuccessorLifecycleBindingSchemaV1
	rows := []struct {
		record string
		name   string
		offset int
	}{
		{"profile_layout", "abi_u32_1", linuxX64MemoryLifecycleProfileABIVersionOffset},
		{"profile_layout", "bytes_u32_256", linuxX64MemoryLifecycleProfileBytesOffset},
		{"profile_layout", "profile_u32", linuxX64MemoryLifecycleProfileKindOffset},
		{"profile_layout", "reserved_zero_u32", linuxX64MemoryLifecycleProfileReservedZeroOffset},
		{
			"profile_layout",
			"lifecycle_binding_digest_bytes32",
			linuxX64MemoryLifecycleProfileBindingDigestOffset,
		},
		{
			"profile_layout",
			"memory_full_provider_digest_bytes32",
			linuxX64MemoryLifecycleProfileProviderDigestOffset,
		},
		{
			"profile_layout",
			"maintenance_provider_digest_bytes32_zero_standalone",
			linuxX64MemoryLifecycleProfileMaintenanceDigestOffset,
		},
		{
			"profile_layout",
			"kernel_combined_digest_bytes32_zero_standalone",
			linuxX64MemoryLifecycleProfileKernelDigestOffset,
		},
		{
			"profile_layout",
			"capability_union_digest_bytes32",
			linuxX64MemoryLifecycleProfileCapabilityUnionDigestOffset,
		},
		{
			"profile_layout",
			"object_contract_registry_schema_digest_bytes32",
			linuxX64MemoryLifecycleProfileRegistryDigestOffset,
		},
		{
			"profile_layout",
			"expected_directory_bound_mask_u32",
			linuxX64MemoryLifecycleProfileExpectedBoundMaskOffset,
		},
		{
			"profile_layout",
			"expected_external_class_mask_u32",
			linuxX64MemoryLifecycleProfileExpectedExternalMaskOffset,
		},
		{
			"profile_layout",
			"status_abi_digest_bytes32",
			linuxX64MemoryLifecycleProfileStatusDigestOffset,
		},
		{"profile_layout", "reserved_zero_bytes8", linuxX64MemoryLifecycleProfileTailZeroOffset},
		{"authority_layout", "control_atomic_u64", linuxX64MemoryLifecycleAuthorityControlOffset},
		{
			"authority_layout",
			"storage_base_u64_exact___tetra_memrt_lifecycle_mutable_v2",
			linuxX64MemoryLifecycleAuthorityStorageBaseOffset,
		},
		{
			"authority_layout",
			"storage_bytes_u64_192",
			linuxX64MemoryLifecycleAuthorityStorageBytesOffset,
		},
		{"authority_layout", "profile_u32", linuxX64MemoryLifecycleAuthorityProfileOffset},
		{"authority_layout", "main_tid_u32", linuxX64MemoryLifecycleAuthorityMainTIDOffset},
		{
			"authority_layout",
			"kernel_main_handle_u64",
			linuxX64MemoryLifecycleAuthorityKernelHandleOffset,
		},
		{
			"authority_layout",
			"root_generation_u64",
			linuxX64MemoryLifecycleAuthorityRootGenerationOffset,
		},
		{
			"authority_layout",
			"manifest_digest_bytes32",
			linuxX64MemoryLifecycleAuthorityManifestDigestOffset,
		},
		{
			"authority_layout",
			"freeze_set_digest_bytes32",
			linuxX64MemoryLifecycleAuthorityFreezeSetDigestOffset,
		},
		{
			"authority_layout",
			"external_plan_digest_bytes32",
			linuxX64MemoryLifecycleAuthorityExternalPlanOffset,
		},
		{
			"authority_layout",
			"external_progress_digest_bytes32",
			linuxX64MemoryLifecycleAuthorityExternalProgressOffset,
		},
		{
			"authority_layout",
			"external_cursor_u32",
			linuxX64MemoryLifecycleAuthorityExternalCursorOffset,
		},
		{
			"authority_layout",
			"external_state_u32",
			linuxX64MemoryLifecycleAuthorityExternalStateOffset,
		},
		{
			"authority_layout",
			"external_last_errno_u32",
			linuxX64MemoryLifecycleAuthorityExternalErrnoOffset,
		},
		{
			"authority_layout",
			"external_unmap_count_u32",
			linuxX64MemoryLifecycleAuthorityExternalUnmapOffset,
		},
		{
			"authority_layout",
			"evidence_sequence_atomic_u64",
			linuxX64MemoryLifecycleAuthorityEvidenceSequenceOffset,
		},
		{
			"authority_layout",
			"pre_retry_count_u32",
			linuxX64MemoryLifecycleAuthorityPreRetryCountOffset,
		},
		{
			"authority_layout",
			"pre_retry_max_u32_64",
			linuxX64MemoryLifecycleAuthorityPreRetryMaxOffset,
		},
		{
			"authority_layout",
			"pre_deadline_ns_u64",
			linuxX64MemoryLifecycleAuthorityPreDeadlineOffset,
		},
		{
			"authority_layout",
			"post_retry_count_u32",
			linuxX64MemoryLifecycleAuthorityPostRetryCountOffset,
		},
		{
			"authority_layout",
			"post_retry_max_u32_64",
			linuxX64MemoryLifecycleAuthorityPostRetryMaxOffset,
		},
		{
			"authority_layout",
			"post_deadline_ns_u64",
			linuxX64MemoryLifecycleAuthorityPostDeadlineOffset,
		},
		{
			"authority_layout",
			"last_clock_ns_u64",
			linuxX64MemoryLifecycleAuthorityLastClockOffset,
		},
		{"authority_layout", "last_status_u32", linuxX64MemoryLifecycleAuthorityLastStatusOffset},
		{
			"authority_layout",
			"reserved_zero_bytes12",
			linuxX64MemoryLifecycleAuthorityReservedZeroOffset,
		},
	}
	for _, row := range rows {
		field, ok := runtimeabi.MemrtSuccessorFieldV3(schema, row.record, row.name)
		if !ok {
			t.Fatalf("leaf field %s/%s missing", row.record, row.name)
		}
		if field.Offset != row.offset {
			t.Fatalf(
				"leaf field %s/%s offset = %d, emitter uses %d",
				row.record, row.name, field.Offset, row.offset,
			)
		}
	}
}

func TestLinuxX64LifecycleControlTuplesMatchLeafV1(t *testing.T) {
	tuple := func(state, writer uint64) uint64 {
		return state | writer<<linuxX64MemoryLifecycleAuthorityWriterShift |
			uint64(linuxX64MemoryLifecycleAuthorityGenerationInitial)<<
				linuxX64MemoryLifecycleAuthorityGenerationShift
	}
	cases := []struct {
		name string
		got  uint64
		want uint64
	}{
		{"unclaimed", linuxX64MemoryLifecycleControlUnclaimed, 0},
		{"claiming", linuxX64MemoryLifecycleControlClaiming, tuple(1, 1)},
		{"initializing", linuxX64MemoryLifecycleControlInitializing, tuple(2, 2)},
		{"active", linuxX64MemoryLifecycleControlActive, tuple(3, 0)},
		{"quiescing", linuxX64MemoryLifecycleControlQuiescing, tuple(4, 1)},
		{"freezing", linuxX64MemoryLifecycleControlFreezing, tuple(5, 1)},
		{"frozen", linuxX64MemoryLifecycleControlFrozen, tuple(6, 1)},
		{"teardown", linuxX64MemoryLifecycleControlTeardown, tuple(7, 2)},
		{"root_commit", linuxX64MemoryLifecycleControlRootCommit, tuple(8, 2)},
		{"root_gone", linuxX64MemoryLifecycleControlRootGone, tuple(9, 1)},
		{"external_teardown", linuxX64MemoryLifecycleControlExternalTeardown, tuple(10, 1)},
		{"evidence", linuxX64MemoryLifecycleControlEvidence, tuple(11, 3)},
		{"sealed", linuxX64MemoryLifecycleControlSealed, 0x1000c},
		{"init_aborted", linuxX64MemoryLifecycleControlInitAborted, tuple(13, 0)},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Fatalf("%s control = %#x, want %#x", c.name, c.got, c.want)
		}
		if c.got&linuxX64MemoryLifecycleAuthorityReservedMask != 0 {
			t.Fatalf("%s control %#x sets reserved bits", c.name, c.got)
		}
	}
	shutDown := memoryRuntimeLifecycleShutDownControls()
	wantShutDown := []uint64{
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
	if len(shutDown) != len(wantShutDown) {
		t.Fatalf("shut-down controls = %d entries, want %d", len(shutDown), len(wantShutDown))
	}
	for i, want := range wantShutDown {
		if shutDown[i] != want {
			t.Fatalf("shut-down control[%d] = %#x, want %#x", i, shutDown[i], want)
		}
	}
}

func TestLinuxX64LifecycleRegionGeometryMatchesLeafV1(t *testing.T) {
	if linuxX64MemoryLifecycleRDataBytes !=
		linuxX64MemoryLifecycleProfileBytes+linuxX64MemoryLifecycleConfigurationBytes+
			linuxX64MemorySha256TableBytes {
		t.Fatalf("rdata bytes = %d", linuxX64MemoryLifecycleRDataBytes)
	}
	if linuxX64MemoryLifecycleAuthorityBytes+linuxX64MemoryLifecycleMutableBytes >
		linuxX64MemoryLifecycleControlPageBytes {
		t.Fatalf("authority+mutable exceed the dedicated control page")
	}
	if linuxX64MemoryLifecycleMutableOffset != linuxX64MemoryLifecycleAuthorityBytes {
		t.Fatalf("mutable offset = %d", linuxX64MemoryLifecycleMutableOffset)
	}
	if linuxX64MemoryLifecycleEvidenceOffset != linuxX64MemoryLifecycleControlPageBytes {
		t.Fatalf("evidence offset = %d", linuxX64MemoryLifecycleEvidenceOffset)
	}
	if linuxX64MemoryLifecycleEvidenceBytes > linuxX64MemoryLifecycleEvidencePageBytes {
		t.Fatalf("evidence record exceeds its page")
	}
	if linuxX64MemoryLifecyclePlanOffset !=
		linuxX64MemoryLifecycleEvidenceOffset+linuxX64MemoryLifecycleEvidencePageBytes {
		t.Fatalf("plan offset = %d", linuxX64MemoryLifecyclePlanOffset)
	}
	wantPlanPage := (linuxX64MemoryLifecyclePlanBytes + 4095) &^ 4095
	if linuxX64MemoryLifecyclePlanPageBytes != wantPlanPage {
		t.Fatalf("plan page = %d, want %d", linuxX64MemoryLifecyclePlanPageBytes, wantPlanPage)
	}
	wantPlanBytes := linuxX64MemoryLifecycleConfigurationPlanCapacity*
		linuxX64MemoryLifecycleConfigurationPlanEntryBytes + 64
	if linuxX64MemoryLifecyclePlanBytes != wantPlanBytes {
		t.Fatalf("plan bytes = %d, want %d", linuxX64MemoryLifecyclePlanBytes, wantPlanBytes)
	}
	if linuxX64MemoryLifecycleBSSBytes !=
		linuxX64MemoryLifecyclePlanOffset+linuxX64MemoryLifecyclePlanPageBytes {
		t.Fatalf("bss bytes = %d", linuxX64MemoryLifecycleBSSBytes)
	}
}

func lifecycleLeafDigestForTest(t *testing.T, schema string) [32]byte {
	t.Helper()
	for _, leaf := range runtimeabi.MemrtSuccessorContractLeavesV3() {
		if leaf.Schema != schema {
			continue
		}
		raw, err := hex.DecodeString(leaf.LeafSHA256)
		if err != nil || len(raw) != 32 {
			t.Fatalf("leaf %s digest %q is not sha256 hex", schema, leaf.LeafSHA256)
		}
		var out [32]byte
		copy(out[:], raw)
		return out
	}
	t.Fatalf("leaf %s missing from the successor contract", schema)
	return [32]byte{}
}

func TestLinuxX64LifecycleRegionsPublishStandaloneRecords(t *testing.T) {
	digests, err := resolveMemoryRootLeafDigests()
	if err != nil {
		t.Fatalf("resolveMemoryRootLeafDigests: %v", err)
	}
	regions := linuxX64MemoryLifecycleRegions(digests)
	if len(regions.rdata) != linuxX64MemoryLifecycleRDataBytes {
		t.Fatalf("rdata len = %d", len(regions.rdata))
	}
	profile := regions.rdata[:linuxX64MemoryLifecycleProfileBytes]
	configuration := regions.rdata[linuxX64MemoryLifecycleConfigurationOffset:]
	configuration = configuration[:linuxX64MemoryLifecycleConfigurationBytes]
	if sha256.Sum256(profile) != regions.profileDigest {
		t.Fatalf("profile digest mismatch")
	}
	if sha256.Sum256(configuration) != regions.configurationDigest {
		t.Fatalf("configuration digest mismatch")
	}
	u32 := func(rec []byte, off int) uint32 { return binary.LittleEndian.Uint32(rec[off:]) }
	u64 := func(rec []byte, off int) uint64 { return binary.LittleEndian.Uint64(rec[off:]) }
	digest := func(rec []byte, off int) [32]byte {
		var out [32]byte
		copy(out[:], rec[off:off+32])
		return out
	}
	binding := lifecycleLeafDigestForTest(t, runtimeabi.MemrtSuccessorLifecycleBindingSchemaV1)
	if binding != digests.lifecycleBinding {
		t.Fatalf("resolved lifecycle-binding digest differs from the leaf table")
	}
	if hex.EncodeToString(binding[:]) != runtimeabi.MemrtSuccessorLifecycleBindingSHA256V1 {
		t.Fatalf("lifecycle-binding digest constant drifted")
	}
	status := lifecycleLeafDigestForTest(t, runtimeabi.MemrtSuccessorStatusABISchemaV2)
	if hex.EncodeToString(status[:]) != runtimeabi.MemrtSuccessorStatusABISHA256V2 {
		t.Fatalf("status ABI digest constant drifted")
	}
	provider := runtimeabi.MemoryRuntimeV2FullProviderDigest()

	profileChecks := []struct {
		name string
		got  uint32
		want uint32
	}{
		{"abi", u32(profile, linuxX64MemoryLifecycleProfileABIVersionOffset), 1},
		{"bytes", u32(profile, linuxX64MemoryLifecycleProfileBytesOffset), 256},
		{"profile", u32(profile, linuxX64MemoryLifecycleProfileKindOffset), 1},
		{"reserved", u32(profile, linuxX64MemoryLifecycleProfileReservedZeroOffset), 0},
		{"bound_mask", u32(profile, linuxX64MemoryLifecycleProfileExpectedBoundMaskOffset), 0},
		{
			"external_mask",
			u32(profile, linuxX64MemoryLifecycleProfileExpectedExternalMaskOffset),
			0,
		},
	}
	for _, c := range profileChecks {
		if c.got != c.want {
			t.Fatalf("profile %s = %d, want %d", c.name, c.got, c.want)
		}
	}
	profileDigests := []struct {
		name string
		off  int
		want [32]byte
	}{
		{"binding", linuxX64MemoryLifecycleProfileBindingDigestOffset, binding},
		{"provider", linuxX64MemoryLifecycleProfileProviderDigestOffset, provider},
		{"maintenance", linuxX64MemoryLifecycleProfileMaintenanceDigestOffset, [32]byte{}},
		{"kernel", linuxX64MemoryLifecycleProfileKernelDigestOffset, [32]byte{}},
		{"status", linuxX64MemoryLifecycleProfileStatusDigestOffset, status},
	}
	for _, c := range profileDigests {
		if digest(profile, c.off) != c.want {
			t.Fatalf("profile %s digest mismatch", c.name)
		}
	}
	if !bytes.Equal(profile[linuxX64MemoryLifecycleProfileTailZeroOffset:], make([]byte, 8)) {
		t.Fatalf("profile tail is not zero")
	}

	configurationChecks := []struct {
		name string
		got  uint32
		want uint32
	}{
		{"abi", u32(configuration, linuxX64MemoryLifecycleConfigurationABIVersionOffset), 3},
		{"bytes", u32(configuration, linuxX64MemoryLifecycleConfigurationBytesOffset), 512},
		{"target", u32(configuration, linuxX64MemoryLifecycleConfigurationTargetIDOffset), 1},
		{"page", u32(configuration, linuxX64MemoryLifecycleConfigurationPageBytesOffset), 4096},
		{"profile", u32(configuration, linuxX64MemoryLifecycleConfigurationProfileOffset), 1},
		{
			"cached_mapping_cap",
			u32(configuration, linuxX64MemoryLifecycleConfigurationCachedMappingCapOffset),
			8192,
		},
		{
			"retained_island_cap",
			u32(configuration, linuxX64MemoryLifecycleConfigurationRetainedIslandCapOffset),
			4096,
		},
		{
			"plan_capacity",
			u32(configuration, linuxX64MemoryLifecycleConfigurationPlanCapacityOffset),
			4104,
		},
		{
			"max_live",
			u32(configuration, linuxX64MemoryLifecycleConfigurationMaxLiveEntriesOffset),
			4104,
		},
		{
			"external_capacity",
			u32(configuration, linuxX64MemoryLifecycleConfigurationExternalCapacityOffset),
			5,
		},
		{
			"root_bytes",
			u32(configuration, linuxX64MemoryLifecycleConfigurationRootBytesOffset),
			uint32(linuxX64MemoryRootBytes),
		},
		{
			"plan_entry_bytes",
			u32(configuration, linuxX64MemoryLifecycleConfigurationPlanEntryBytesOffset),
			128,
		},
	}
	for _, c := range configurationChecks {
		if c.got != c.want {
			t.Fatalf("configuration %s = %d, want %d", c.name, c.got, c.want)
		}
	}
	if got := u64(configuration, linuxX64MemoryLifecycleConfigurationProcessLiveCapOffset); got !=
		linuxX64MemoryLifecycleConfigurationProcessLiveCap {
		t.Fatalf("configuration process_live_cap = %d", got)
	}
	for _, off := range []int{
		linuxX64MemoryLifecycleConfigurationIslandVirtualCapOffset,
		linuxX64MemoryLifecycleConfigurationExpectedPresentMaskOffset,
		linuxX64MemoryLifecycleConfigurationExpectedBoundMaskOffset,
	} {
		if got := u64(configuration, off); got != 0 {
			t.Fatalf("configuration qword at %d = %d, want 0", off, got)
		}
	}
	configurationDigests := []struct {
		name string
		off  int
		want [32]byte
	}{
		{"binding", linuxX64MemoryLifecycleConfigurationBindingDigestOffset, binding},
		{"provider", linuxX64MemoryLifecycleConfigurationProviderDigestOffset, provider},
		{"status", linuxX64MemoryLifecycleConfigurationStatusDigestOffset, status},
		{
			"process_root",
			linuxX64MemoryLifecycleConfigurationProcessRootDigestOffset,
			digests.processRoot,
		},
		{
			"domain_owner",
			linuxX64MemoryLifecycleConfigurationDomainOwnerDigestOffset,
			digests.domainOwner,
		},
		{
			"allocator",
			linuxX64MemoryLifecycleConfigurationAllocatorDigestOffset,
			digests.allocatorAuthority,
		},
		{
			"directory",
			linuxX64MemoryLifecycleConfigurationDirectoryDigestOffset,
			digests.typedOwnerDirectory,
		},
		{"remote_route", linuxX64MemoryLifecycleConfigurationRemoteRouteDigestOffset, [32]byte{}},
		{"island_layout", linuxX64MemoryLifecycleConfigurationIslandLayoutDigestOffset, [32]byte{}},
		{
			"island_provider",
			linuxX64MemoryLifecycleConfigurationIslandProviderDigestOffset,
			[32]byte{},
		},
		{"kernel", linuxX64MemoryLifecycleConfigurationKernelDigestOffset, [32]byte{}},
		{"registry", linuxX64MemoryLifecycleConfigurationRegistryDigestOffset, [32]byte{}},
		{
			"capability_union",
			linuxX64MemoryLifecycleConfigurationCapabilityUnionDigestOffset,
			[32]byte{},
		},
	}
	for _, c := range configurationDigests {
		if digest(configuration, c.off) != c.want {
			t.Fatalf("configuration %s digest mismatch", c.name)
		}
	}
	tail := configuration[linuxX64MemoryLifecycleConfigurationExpectedBoundMaskOffset+8:]
	if !bytes.Equal(tail, make([]byte, len(tail))) {
		t.Fatalf("configuration tail is not zero")
	}
}

func lifecycleBSSRelocsForTest(t *testing.T, obj *tobj.Object) []tobj.Reloc {
	t.Helper()
	var out []tobj.Reloc
	for _, reloc := range obj.Relocs {
		if reloc.Kind != tobj.RelocBSSDisp32 {
			continue
		}
		if reloc.Name != "" {
			t.Fatalf("bss reloc at %d names %q", reloc.At, reloc.Name)
		}
		if reloc.Addend >= obj.BSSBytes {
			t.Fatalf("bss reloc at %d addend %d exceeds %d", reloc.At, reloc.Addend, obj.BSSBytes)
		}
		if reloc.Addend != linuxX64MemoryLifecycleAuthorityOffset &&
			reloc.Addend != linuxX64MemoryLifecycleMutableOffset &&
			reloc.Addend != linuxX64MemoryLifecycleEvidenceOffset &&
			reloc.Addend != linuxX64MemoryLifecyclePlanOffset {
			t.Fatalf("bss reloc at %d targets unexpected offset %d", reloc.At, reloc.Addend)
		}
		if int(reloc.At)+4 > len(obj.Code) {
			t.Fatalf("bss reloc at %d exceeds code", reloc.At)
		}
		out = append(out, reloc)
	}
	return out
}

func TestLinuxX64LifecycleObjectsCarryLeafRegions(t *testing.T) {
	regions := lifecycleRegionsForTest()
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64LifecycleCandidateObject: %v", err)
	}
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	for _, obj := range []*tobj.Object{candidate, full} {
		if !bytes.Equal(obj.RData, regions.rdata) {
			t.Fatalf("object rdata differs from the lifecycle regions")
		}
		if obj.RDataAlign != linuxX64MemoryLifecycleRDataAlign {
			t.Fatalf("rdata align = %d", obj.RDataAlign)
		}
		if obj.BSSBytes != linuxX64MemoryLifecycleBSSBytes {
			t.Fatalf("bss bytes = %d", obj.BSSBytes)
		}
		if obj.BSSAlign != linuxX64MemoryLifecycleBSSAlign {
			t.Fatalf("bss align = %d", obj.BSSAlign)
		}
	}
	for _, obj := range []*tobj.Object{candidate, full} {
		hidden := 0
		for _, symbol := range obj.Symbols {
			if symbol.Name != linuxX64MemorySha256Symbol {
				continue
			}
			hidden++
			if !symbol.HasSignature || symbol.ParamSlots != 3 || symbol.ReturnSlots != 0 ||
				symbol.HasContractDigest || symbol.HasCallABIDigest {
				t.Fatalf("sha256 symbol = %+v, want hidden 3-argument routine", symbol)
			}
			if strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
				t.Fatalf("sha256 symbol %q is not hidden from the provider prefix", symbol.Name)
			}
		}
		if hidden != 1 {
			t.Fatalf("sha256 symbol appears %d times", hidden)
		}
	}
	if got := lifecycleBSSRelocsForTest(t, candidate); len(got) < 4 {
		t.Fatalf("lifecycle candidate carries %d bss relocs", len(got))
	}
	// Init publishes the plan pointer once; the hidden freeze transaction
	// resolves the plan twice — once to build it and once more for the
	// whole-VMA seal, which must reach the region through its own privileged
	// site — and the evidence page and the mutable storage once each; the
	// hidden coordinator resolves the evidence page and the plan once; the
	// plan-driven shutdown resolves the plan and the mutable storage once; the
	// hidden seal coordinator resolves all three once.
	fullRelocs := lifecycleBSSRelocsForTest(t, full)
	byOffset := map[uint32]int{}
	for _, reloc := range fullRelocs {
		byOffset[reloc.Addend]++
	}
	if byOffset[linuxX64MemoryLifecyclePlanOffset] != 6 ||
		byOffset[linuxX64MemoryLifecycleEvidenceOffset] != 3 ||
		byOffset[linuxX64MemoryLifecycleMutableOffset] != 3 {
		t.Fatalf("plan/evidence/mutable relocs = %v, want 6/3/3", byOffset)
	}
	// entry_lifecycle_first: every v2 extension symbol acquire-loads the
	// authority control before touching the root; the v1 backend symbols
	// stay outside the lifecycle contract and carry no authority reloc.
	gated := map[string]bool{}
	for _, name := range runtimeabi.RequiredMemoryRuntimeV2Symbols() {
		gated[name] = true
	}
	for _, name := range runtimeabi.RequiredMemoryBackendSymbols() {
		if gated[name] {
			t.Fatalf("symbol %s is both a v1 backend and a v2 extension symbol", name)
		}
		gated[name] = false
	}
	for name, want := range gated {
		got := lifecycleSymbolAuthorityRelocsForTest(t, full, fullRelocs, name)
		if want && got == 0 {
			t.Fatalf("v2 symbol %s enters without an authority gate", name)
		}
		if !want && got != 0 {
			t.Fatalf("v1 symbol %s carries %d authority relocs", name, got)
		}
	}
}

// lifecycleSymbolAuthorityRelocsForTest counts authority relocs inside the
// code range owned by name (from its offset to the next symbol offset).
func lifecycleSymbolAuthorityRelocsForTest(
	t *testing.T,
	obj *tobj.Object,
	relocs []tobj.Reloc,
	name string,
) int {
	t.Helper()
	start, end := -1, len(obj.Code)
	for _, symbol := range obj.Symbols {
		if symbol.Name == name {
			start = int(symbol.Offset)
		}
	}
	if start < 0 {
		t.Fatalf("symbol %s missing from the full provider", name)
	}
	for _, symbol := range obj.Symbols {
		if int(symbol.Offset) > start && int(symbol.Offset) < end {
			end = int(symbol.Offset)
		}
	}
	count := 0
	for _, reloc := range relocs {
		if reloc.Addend != linuxX64MemoryLifecycleAuthorityOffset {
			continue
		}
		if int(reloc.At) >= start && int(reloc.At) < end {
			count++
		}
	}
	return count
}

func TestLinuxX64LifecycleCandidateLinksReadOnlyDataAndNOBITS(t *testing.T) {
	regions := lifecycleRegionsForTest()
	candidate, err := buildLinuxX64LifecycleCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64LifecycleCandidateObject: %v", err)
	}
	image, err := linker.LinkLinuxX64(
		[]*tobj.Object{
			lifecycleCandidateReferenceMainForTest(),
			addLifecycleRootProbeForTest(candidate),
		},
		"main",
	)
	if err != nil {
		t.Fatalf("LinkLinuxX64: %v", err)
	}
	// TOBJ v9 links the object contract union table at read-only data offset
	// zero, so the provider regions are the tail of the linked section and the
	// candidate contributes nothing else.
	base := len(image.RData) - len(regions.rdata)
	if base < 0 || !bytes.Equal(image.RData[base:], regions.rdata) {
		t.Fatalf("linked rdata does not end with the lifecycle regions")
	}
	if image.RDataAlign != linuxX64MemoryLifecycleRDataAlign {
		t.Fatalf("linked rdata align = %d", image.RDataAlign)
	}
	if image.BSSSize != linuxX64MemoryLifecycleBSSBytes {
		t.Fatalf("linked bss size = %d", image.BSSSize)
	}
	if image.BSSAlign != linuxX64MemoryLifecycleBSSAlign {
		t.Fatalf("linked bss align = %d", image.BSSAlign)
	}
}

// addLifecycleAuthorityProbeForTest appends a hidden probe symbol that
// returns the lifecycle authority address through a BSS relocation.
func addLifecycleAuthorityProbeForTest(candidate *tobj.Object) *tobj.Object {
	clone := *candidate
	clone.Code = append([]byte(nil), candidate.Code...)
	clone.Symbols = append([]tobj.Symbol(nil), candidate.Symbols...)
	clone.Relocs = append([]tobj.Reloc(nil), candidate.Relocs...)
	emitter := &x64.Emitter{Buf: clone.Code}
	clone.Symbols = append(clone.Symbols, tobj.Symbol{
		Name:         lifecycleAuthorityProbeSymbolForTest,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(len(emitter.Buf)),
		HasSignature: true,
		ReturnSlots:  1,
	})
	emitMemoryRuntimeLifecycleAuthorityToRax(emitter, &clone.Relocs)
	emitter.Ret()
	clone.Code = emitter.Buf
	return &clone
}
