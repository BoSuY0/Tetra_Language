package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const memoryRuntimeV2ArchitectureForTest = "../../../docs/architecture/execution_kernel_memrt_binding_v1.md"

type memoryRuntimeV2ArtifactForTest struct {
	Schema        string `json:"schema"`
	SchemaVersion int    `json:"schema_version"`
	Target        string `json:"target"`
	Authority     struct {
		Source          string `json:"source"`
		Selector        string `json:"selector"`
		CanonicalSHA256 string `json:"canonical_sha256"`
	} `json:"authority"`
	CanonicalPreimage struct {
		Encoding   string   `json:"encoding"`
		LineEnding string   `json:"line_ending"`
		TerminalLF bool     `json:"terminal_lf"`
		Lines      []string `json:"lines"`
	} `json:"canonical_preimage"`
}

func TestMemoryRuntimeV2ContractGeneratorsReproduceExactArtifacts(t *testing.T) {
	architecture := readMemoryRuntimeV2ArchitectureForTest(t)
	primary, err := GenerateMemoryRuntimeV2ContractArtifacts(architecture)
	if err != nil {
		t.Fatalf("primary generator: %v", err)
	}
	independent, err := IndependentlyGenerateMemoryRuntimeV2ContractArtifacts(architecture)
	if err != nil {
		t.Fatalf("independent generator: %v", err)
	}
	if !reflect.DeepEqual(primary, independent) {
		t.Fatal("independent generator bytes differ from primary generator bytes")
	}
	if err := ValidateMemoryRuntimeV2ContractArtifacts(architecture, primary); err != nil {
		t.Fatalf("ValidateMemoryRuntimeV2ContractArtifacts: %v", err)
	}

	wantLocators := []string{
		"docs/contracts/memory/memory-domain-binding-layout.v1.json",
		"docs/contracts/memory/memory-domain-owner-layout.v1.json",
		"docs/contracts/memory/memory-runtime-v2-full-provider.v1.json",
		"docs/contracts/memory/memrt-allocator-authority-layout.v1.json",
		"docs/contracts/memory/memrt-lifecycle-binding.v1.json",
		"docs/contracts/memory/memrt-process-root-layout.v2.json",
		"docs/contracts/memory/memrt-typed-owner-directory-layout.v2.json",
	}
	if got := MemoryRuntimeV2ContractArtifactLocators(); !reflect.DeepEqual(got, wantLocators) {
		t.Fatalf("artifact locators = %#v, want %#v", got, wantLocators)
	}
	for _, locator := range wantLocators {
		generated, ok := primary[locator]
		if !ok {
			t.Fatalf("primary generator omitted %s", locator)
		}
		committed, err := os.ReadFile(filepath.Join("../../..", locator))
		if err != nil {
			t.Fatalf("read committed %s: %v", locator, err)
		}
		if !bytes.Equal(generated, committed) {
			t.Fatalf("committed %s differs from both generators", locator)
		}
		var document memoryRuntimeV2ArtifactForTest
		if err := json.Unmarshal(generated, &document); err != nil {
			t.Fatalf("decode %s: %v", locator, err)
		}
		if document.Schema == "" || document.SchemaVersion != 1 ||
			document.Target != "linux-x64" ||
			document.Authority.Source != "docs/architecture/execution_kernel_memrt_binding_v1.md" ||
			document.Authority.Selector != "schema="+document.Schema ||
			document.CanonicalPreimage.Encoding != "UTF-8" ||
			document.CanonicalPreimage.LineEnding != "LF" ||
			!document.CanonicalPreimage.TerminalLF {
			t.Fatalf("noncanonical generated document %s: %+v", locator, document)
		}
		preimage := strings.Join(append(document.CanonicalPreimage.Lines, ""), "\n")
		digest := sha256.Sum256([]byte(preimage))
		if hex.EncodeToString(digest[:]) != document.Authority.CanonicalSHA256 {
			t.Fatalf("%s canonical digest = %x, document = %s",
				locator, digest, document.Authority.CanonicalSHA256)
		}
	}
}

func TestMemoryRuntimeV2ProviderOrderAndDigestAreExact(t *testing.T) {
	contracts := MemoryRuntimeV2SymbolContracts()
	if err := ValidateMemoryRuntimeV2ProviderOrder(contracts); err != nil {
		t.Fatalf("ValidateMemoryRuntimeV2ProviderOrder: %v", err)
	}
	wantNames := []string{
		MemoryRuntimeInitV2Symbol,
		MemoryRuntimeShutdownV2Symbol,
		MemoryRuntimeWorkerAttachV2Symbol,
		MemoryRuntimeWorkerDetachV2Symbol,
		MemoryRuntimeAllocateV2Symbol,
		MemoryRuntimeDropBeginV2Symbol,
		MemoryRuntimeDropFinishV2Symbol,
		MemoryRuntimeDomainOpenV2Symbol,
		MemoryRuntimeDomainMoveV2Symbol,
		MemoryRuntimeDomainCloseV2Symbol,
		MemoryRuntimeTrimV2Symbol,
		MemoryRuntimeTelemetrySnapshotV2Symbol,
	}
	if got := contractNamesV2(contracts); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("v2 extension order = %#v, want %#v", got, wantNames)
	}
	if len(RequiredMemoryBackendSymbols()) != 6 || len(contracts) != 12 ||
		len(RequiredMemoryRuntimeV2FullProviderSymbols()) != 18 {
		t.Fatalf("provider terminology/counts are not exact 6/12/18")
	}
	if got := MemoryRuntimeV2FullProviderDigest(); hex.EncodeToString(
		got[:],
	) != MemoryRuntimeV2FullProviderDigestHex {
		t.Fatalf("full provider digest = %x, want %s", got, MemoryRuntimeV2FullProviderDigestHex)
	}

	permuted := append([]MemoryRuntimeV2SymbolContract(nil), contracts...)
	permuted[0], permuted[1] = permuted[1], permuted[0]
	if err := ValidateMemoryRuntimeV2ProviderOrder(permuted); err == nil {
		t.Fatal("permuted provider order accepted")
	}
	omitted := append([]MemoryRuntimeV2SymbolContract(nil), contracts[:len(contracts)-1]...)
	if err := ValidateMemoryRuntimeV2ProviderOrder(omitted); err == nil {
		t.Fatal("omitted provider slot accepted")
	}
}

func TestMemoryRuntimeV2AllocatorAuthorityLayoutIsExact(t *testing.T) {
	document := generatedMemoryRuntimeV2ArtifactForTest(
		t,
		"docs/contracts/memory/memrt-allocator-authority-layout.v1.json",
	)
	requireMemoryRuntimeV2CanonicalLinesForTest(t, document,
		"arena_bytes=4194304",
		"slot_count=65536",
		"MemrtAllocatorAuthorityV1|size=64|align=64",
		"32|memory_runtime_full_provider_digest|u8[32]",
		"memory_runtime_full_provider_sha256|"+MemoryRuntimeV2FullProviderDigestHex,
	)
}

func TestMemoryRuntimeV2DomainBindingLayoutIsExact(t *testing.T) {
	document := generatedMemoryRuntimeV2ArtifactForTest(
		t,
		"docs/contracts/memory/memory-domain-binding-layout.v1.json",
	)
	requireMemoryRuntimeV2CanonicalLinesForTest(t, document,
		"MemoryDomainBindingV1|size=16|align=8",
		"0|domain_handle|u64|nonzero_ACTIVE",
		"8|allocator_authority|u64|nonzero_ACTIVE",
		"invalid|exactly_one_zero|stale_generation|revoked|cross_domain_authority",
	)
}

func TestMemoryRuntimeV2ContractLifecycleAndOwnerLayoutsAreExact(t *testing.T) {
	want := map[string][]string{
		"docs/contracts/memory/memrt-lifecycle-binding.v1.json": {
			"profile_symbol=__tetra_memrt_lifecycle_profile_v1|hidden|RData|size=256|align=64",
			"authority_symbol=__tetra_memrt_lifecycle_authority_v1|hidden|size=256|align=64",
			"memory_plan=MemoryTeardownPlanV5|abi5|symbol___tetra_memrt_teardown_plan_v5|capacity_entries4104_equal_retained_Island4096_plus_fixed8|entry_bytes128|capacity_bytes525376|max_live_entries4104|header64_plus_exact_MemrtTeardownEntryIdentityV1_rows|cached_span_or_direct_row_forbidden_after_final_trim|full_capacity_digest_including_unused_zero_rows|R_NX_no_writable_alias_after_builder|immutable_through_SEALED_and_exit",
			"freeze_set=bytes_832|align64|header192|raw_receipts_5x128_fixed_order_SURFACE_ACTOR_TASK_RUNTIME_ISLAND_REQUEST|absent_slots_exact_zero|sha256_exact_all832",
			"external_plan=bytes_384|header_64|capacity_5x64|entry_count_0_to_5|unused_entries_exact_zero|sha256_exact_all_bytes|immutable_through_SEALED_and_exit",
			"terminal_mapping_proof=MemrtExternalOwnerTerminalProofV1_bytes192_align8|abi_u32_1@0|proof_bytes_u32_192@4|class_u32@8|flags_u32_READ_ONLY_SEALED1@12|lifecycle_generation_u64_1@16|mapping_generation_u64@24|mapping_base_u64@32|mapping_bytes_u64_exact_original_length@40|layout_digest_bytes32@48|mapping_content_digest_bytes32_sha256_exact_original_length_after_PROT_READ@80|child_receipt_merkle_root_bytes32_zero_iff_no_children@112|semantic_contract_digest_bytes32_exact_class_terminal_contract@144|live_count_u32_0@176|pending_count_u32_0@180|nonzero_pair_count_u32_0@184|child_receipt_count_u32_exact_class_order_count@188",
		},
		"docs/contracts/memory/memory-domain-owner-layout.v1.json": {
			"arena_bytes=8392704",
			"slot_count=65536",
			"MemoryDomainSlotV2|size=128|align=64",
			"DomainMoveEntryV2|size=32|align=8",
		},
		"docs/contracts/memory/memrt-typed-owner-directory-layout.v2.json": {
			"MemoryTypedOwnerDirectoryV2|size=704|align=64",
			"MemoryTypedOwnerDirectoryEntryV2|size=96|align=8|count=6",
		},
		"docs/contracts/memory/memrt-process-root-layout.v2.json": {
			"size=16384",
			"alignment=64",
			"teardown_plan|MemoryTeardownPlanV5|profile_neutral_static_full_capacity|capacity_entries=4104|capacity_bytes=525376|page_extent=528384|max_live_entries=4104|entry_bytes=128|unused_rows_exact_zero|immutable_R_NX_through_SEALED_and_process_exit",
		},
	}
	for locator, lines := range want {
		document := generatedMemoryRuntimeV2ArtifactForTest(t, locator)
		requireMemoryRuntimeV2CanonicalLinesForTest(t, document, lines...)
	}
}

func TestMemoryRuntimeV2ContractGeneratorRejectsMutatedArtifact(t *testing.T) {
	architecture := readMemoryRuntimeV2ArchitectureForTest(t)
	artifacts, err := GenerateMemoryRuntimeV2ContractArtifacts(architecture)
	if err != nil {
		t.Fatalf("generate artifacts: %v", err)
	}
	mutated := make(map[string][]byte, len(artifacts))
	for locator, raw := range artifacts {
		mutated[locator] = append([]byte(nil), raw...)
	}
	locator := "docs/contracts/memory/memrt-process-root-layout.v2.json"
	mutated[locator] = bytes.Replace(
		mutated[locator], []byte(`"size=16384"`), []byte(`"size=16385"`), 1,
	)
	if err := ValidateMemoryRuntimeV2ContractArtifacts(architecture, mutated); err == nil {
		t.Fatal("mutated process-root layout accepted")
	}
}

func readMemoryRuntimeV2ArchitectureForTest(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(memoryRuntimeV2ArchitectureForTest)
	if err != nil {
		t.Fatalf("read architecture: %v", err)
	}
	return raw
}

func generatedMemoryRuntimeV2ArtifactForTest(
	t *testing.T,
	locator string,
) memoryRuntimeV2ArtifactForTest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../../..", locator))
	if err != nil {
		t.Fatalf("read %s: %v", locator, err)
	}
	var document memoryRuntimeV2ArtifactForTest
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatalf("decode %s: %v", locator, err)
	}
	return document
}

func requireMemoryRuntimeV2CanonicalLinesForTest(
	t *testing.T,
	document memoryRuntimeV2ArtifactForTest,
	want ...string,
) {
	t.Helper()
	seen := make(map[string]bool, len(document.CanonicalPreimage.Lines))
	for _, line := range document.CanonicalPreimage.Lines {
		seen[line] = true
	}
	for _, line := range want {
		if !seen[line] {
			t.Fatalf("canonical preimage %q omits %q", document.Schema, line)
		}
	}
}
