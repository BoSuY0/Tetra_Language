package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func memrtContractDir() string {
	return filepath.Join("..", "..", "..", "docs", "contracts", "memory")
}

func TestMemoryRuntimeV2ContractGenTableIsInternallyConsistent(t *testing.T) {
	if err := ValidateMemrtSuccessorContractV3(); err != nil {
		t.Fatal(err)
	}
	if got := len(MemrtSuccessorSymbolContractsV3()); got != 18 {
		t.Fatalf("successor symbol count = %d, want 18", got)
	}
	digest := MemrtSuccessorFullProviderDigestV3()
	if hex.EncodeToString(digest[:]) != MemrtSuccessorFullProviderSHA256V3 {
		t.Fatalf("aggregate digest = %x", digest)
	}
}

func TestMemoryRuntimeV2ContractGenProjectionsMatchProductFiles(t *testing.T) {
	seen := 0
	for _, leaf := range MemrtSuccessorContractLeavesV3() {
		if leaf.ProjectionFile == "" {
			continue
		}
		seen++
		raw, err := os.ReadFile(filepath.Join(memrtContractDir(), leaf.ProjectionFile))
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) != leaf.ProjectionBytes {
			t.Fatalf("%s: projection bytes = %d, want %d", leaf.ProjectionFile, len(raw),
				leaf.ProjectionBytes)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != leaf.ProjectionSHA256 {
			t.Fatalf("%s: projection digest = %x", leaf.ProjectionFile, sum)
		}
		var value struct {
			Schema        string `json:"schema"`
			CanonicalLeaf struct {
				Schema      string   `json:"schema"`
				SHA256      string   `json:"sha256"`
				SourceLines []string `json:"source_lines"`
			} `json:"canonical_leaf"`
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatalf("%s: %v", leaf.ProjectionFile, err)
		}
		if value.Schema != "tetra.memory.contract-projection.v1" ||
			value.CanonicalLeaf.Schema != leaf.Schema ||
			value.CanonicalLeaf.SHA256 != leaf.LeafSHA256 ||
			len(value.CanonicalLeaf.SourceLines) != leaf.Lines {
			t.Fatalf("%s: projection identity differs from generated table", leaf.ProjectionFile)
		}
		reconstructed := strings.Join(value.CanonicalLeaf.SourceLines, "\n") + "\n"
		leafSum := sha256.Sum256([]byte(reconstructed))
		if hex.EncodeToString(leafSum[:]) != leaf.LeafSHA256 {
			t.Fatalf("%s: reconstructed leaf digest = %x", leaf.ProjectionFile, leafSum)
		}
	}
	if seen != 7 {
		t.Fatalf("projected leaves = %d, want 7", seen)
	}
}

func TestMemoryRuntimeV2ContractGenProviderOrderIsSixPrefixTwelveExtension(t *testing.T) {
	order := MemrtSuccessorProviderOrderV3()
	want := append(append([]string(nil), RequiredMemoryBackendSymbols()...),
		RequiredMemoryRuntimeV2Symbols()...)
	if len(order) != 18 || len(want) != 18 {
		t.Fatalf("order lengths = %d/%d", len(order), len(want))
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("provider order[%d] = %q, want %q", i, order[i], want[i])
		}
	}
	contracts := MemrtSuccessorSymbolContractsV3()
	for i, contract := range contracts {
		wantSchema := "tetra.memrt.symbol-contract.v1"
		if i >= MemrtSuccessorProviderV1PrefixSymbolCountV3 {
			wantSchema = MemoryRuntimeV2ContractSchema
		}
		if contract.Schema != wantSchema {
			t.Fatalf("%s schema = %q, want %q", contract.Name, contract.Schema, wantSchema)
		}
	}
	// A reordered table must fail before any runtime-object selection.
	swapped := append([]MemrtSuccessorSymbolContractV3(nil), memrtSuccessorSymbolContractsV3...)
	swapped[0], swapped[1] = swapped[1], swapped[0]
	original := memrtSuccessorSymbolContractsV3
	memrtSuccessorSymbolContractsV3 = swapped
	defer func() { memrtSuccessorSymbolContractsV3 = original }()
	err := ValidateMemrtSuccessorContractV3()
	if err == nil || !strings.Contains(err.Error(), "MEMRT1008") {
		t.Fatalf("reordered successor table error = %v", err)
	}
}

func TestMemoryRuntimeV2ContractGenLiveProviderHasNoDrift(t *testing.T) {
	// Every executable provider row carries the successor semantics and the
	// aggregate digest equals the generated full-provider digest, so the
	// explicit drift report is empty. A future row change must reappear here
	// as an explicit drift line, never as a silent digest change.
	if drift := MemrtLiveProviderSuccessorDriftV3(); len(drift) != 0 {
		t.Fatalf("drift = %v, want none", drift)
	}
	for _, contract := range memoryRuntimeV2SymbolContracts {
		successor, ok := MemrtSuccessorSymbolContractV3ForName(contract.Name)
		if !ok {
			t.Fatalf("%s missing from successor table", contract.Name)
		}
		if successor.Semantics != contract.Semantics ||
			successor.ParamSlots != contract.ParamSlots ||
			successor.ReturnSlots != contract.ReturnSlots {
			t.Fatalf("%s: live row differs from the successor row", contract.Name)
		}
	}
	live := MemoryRuntimeV2FullProviderDigest()
	if hex.EncodeToString(live[:]) != MemrtSuccessorFullProviderSHA256V3 {
		t.Fatalf("full provider digest = %x, want %s", live, MemrtSuccessorFullProviderSHA256V3)
	}
}

func TestMemoryRuntimeV2ContractGenStatusCodesMatchLiveEnum(t *testing.T) {
	codes := MemrtSuccessorStatusCodesV2()
	want := []string{
		"OK", "INVALID_ARGUMENT", "SIZE_OVERFLOW", "UNSUPPORTED_ALIGNMENT",
		"RESOURCE_EXHAUSTED", "BUDGET_EXCEEDED", "NOT_INITIALIZED", "SHUT_DOWN",
		"WORKER_ALREADY_ATTACHED", "WORKER_NOT_ATTACHED", "STALE_HANDLE",
		"DOMAIN_CLOSED", "DOMAIN_NOT_EMPTY", "DOMAIN_MISMATCH", "BUFFER_TOO_SMALL",
		"BUSY", "OS_ERROR",
	}
	if len(codes) != len(want) {
		t.Fatalf("status codes = %d, want %d", len(codes), len(want))
	}
	for i, code := range codes {
		if code.Name != want[i] || int(code.Code) != i {
			t.Fatalf("status code %d = %+v, want %s", i, code, want[i])
		}
	}
	if MemoryRuntimeV2StatusOSError != MemoryRuntimeV2StatusCode(codes[16].Code) {
		t.Fatal("live OS_ERROR code differs from the successor status ABI")
	}
}

func TestMemoryRuntimeV2ContractGenAllocatorAuthorityLayout(t *testing.T) {
	const leaf = "tetra.memrt.allocator-authority-layout.v1"
	record, ok := MemrtSuccessorRecordV3(leaf, "MemrtAllocatorAuthorityV1")
	if !ok || record.Size != 64 || record.Align != 64 {
		t.Fatalf("allocator authority record = %+v", record)
	}
	fields := []struct {
		name   string
		offset int
		typ    string
	}{
		{"control", 0, "atomic_u64"},
		{"domain_handle", 8, "u64"},
		{"provider_id", 16, "u32=2"},
		{"abi_major", 20, "u16=2"},
		{"flags", 22, "u16=0"},
		{"issuer_epoch", 24, "u64"},
		{"memory_runtime_full_provider_digest", 32, "u8[32]"},
	}
	for _, want := range fields {
		field, ok := MemrtSuccessorFieldV3(leaf, "", want.name)
		if !ok || field.Offset != want.offset || field.Type != want.typ {
			t.Fatalf("field %s = %+v, want offset %d type %s", want.name, field, want.offset,
				want.typ)
		}
	}
	states := []string{"EMPTY", "ISSUING", "ACTIVE", "REVOKING", "REVOKED", "RETIRED"}
	for value, name := range states {
		got, ok := MemrtSuccessorEnumV3(leaf, "control_state", name)
		if !ok || got != value {
			t.Fatalf("control_state %s = %d (%v), want %d", name, got, ok, value)
		}
	}
	digestField, _ := MemrtSuccessorFieldV3(leaf, "", "memory_runtime_full_provider_digest")
	if digestField.Offset+32 != record.Size {
		t.Fatalf("provider digest field must end the 64-byte authority record")
	}
}

func TestMemoryRuntimeV2ContractGenDomainBindingLayout(t *testing.T) {
	const leaf = "tetra.memory.domain-binding.v1"
	record, ok := MemrtSuccessorRecordV3(leaf, "MemoryDomainBindingV1")
	if !ok || record.Size != 16 || record.Align != 8 {
		t.Fatalf("domain binding record = %+v", record)
	}
	domain, ok := MemrtSuccessorFieldV3(leaf, "", "domain_handle")
	if !ok || domain.Offset != 0 || domain.Type != "u64" || domain.Rest != "nonzero_ACTIVE" {
		t.Fatalf("domain_handle = %+v", domain)
	}
	authority, ok := MemrtSuccessorFieldV3(leaf, "", "allocator_authority")
	if !ok || authority.Offset != 8 || authority.Type != "u64" {
		t.Fatalf("allocator_authority = %+v", authority)
	}
	if MemoryDomainBindingBytesV1 != record.Size {
		t.Fatalf("MemoryDomainBindingBytesV1 = %d, want %d", MemoryDomainBindingBytesV1,
			record.Size)
	}
}

func TestMemoryRuntimeV2ContractGenProcessRootAndOwnerLayouts(t *testing.T) {
	root := "tetra.memrt.process-root-layout.v2"
	record, ok := MemrtSuccessorRecordV3(root, root)
	if !ok || record.Size != 16384 || record.Align != 64 {
		t.Fatalf("process root record = %+v", record)
	}
	for _, want := range []struct {
		name   string
		offset int
	}{
		{"abi_version", 0}, {"root_bytes", 4}, {"state", 8}, {"process_domain_handle", 16},
		{"memory_v2_full_provider_digest", 24}, {"root_generation", 120},
		{"worker_count", 128}, {"nonprocess_domain_count", 168},
	} {
		field, ok := MemrtSuccessorFieldV3(root, "", want.name)
		if !ok || field.Offset != want.offset {
			t.Fatalf("process root %s = %+v, want offset %d", want.name, field, want.offset)
		}
	}
	owner := "tetra.memory.domain-owner-layout.v1"
	header, ok := MemrtSuccessorRecordV3(owner, "MemoryDomainArenaHeaderV2")
	if !ok || header.Size != 4096 || header.Align != 4096 {
		t.Fatalf("domain arena header = %+v", header)
	}
	for name, want := range map[string]int{
		"PROCESS": 1, "TASK": 2, "ACTOR": 3, "ISLAND": 4, "REQUEST": 5, "EXTERNAL": 6,
		"SURFACE_RENDER": 7, "SURFACE_TEXT": 8,
	} {
		got, ok := MemrtSuccessorEnumV3(owner, "domain_kind", name)
		if !ok || got != want {
			t.Fatalf("domain_kind %s = %d (%v), want %d", name, got, ok, want)
		}
	}
	for name, want := range map[string]int{
		"PROCESS": 1, "TASK": 2, "ACTOR": 3, "REQUEST": 4, "ISLAND": 5, "RUNTIME": 6,
		"SURFACE_RENDER": 7, "SURFACE_TEXT": 8,
	} {
		got, ok := MemrtSuccessorEnumV3(owner, "owner_kind", name)
		if !ok || got != want {
			t.Fatalf("owner_kind %s = %d (%v), want %d", name, got, ok, want)
		}
	}
	directory := "tetra.memrt.typed-owner-directory-layout.v2"
	dir, ok := MemrtSuccessorRecordV3(directory, "MemoryTypedOwnerDirectoryV2")
	if !ok || dir.Size != 704 || dir.Align != 64 {
		t.Fatalf("typed owner directory = %+v", dir)
	}
	entry, ok := MemrtSuccessorRecordV3(directory, "MemoryTypedOwnerDirectoryEntryV2")
	if !ok || entry.Size != 96 {
		t.Fatalf("typed owner directory entry = %+v", entry)
	}
	lifecycle := "tetra.memrt.lifecycle-binding.v1"
	control, ok := MemrtSuccessorFieldV3(lifecycle, "authority_layout", "control_atomic_u64")
	if !ok || control.Offset != 0 {
		t.Fatalf("lifecycle authority control = %+v", control)
	}
	profile, ok := MemrtSuccessorFieldV3(lifecycle, "profile_layout",
		"memory_full_provider_digest_bytes32")
	if !ok || profile.Offset != 48 {
		t.Fatalf("lifecycle profile provider digest = %+v", profile)
	}
}

func TestMemoryRuntimeV2ContractGenAccessorsReturnCopies(t *testing.T) {
	symbols := MemrtSuccessorSymbolContractsV3()
	symbols[0].Name = "mutated"
	if memrtSuccessorSymbolContractsV3[0].Name == "mutated" {
		t.Fatal("symbol accessor aliases the generated table")
	}
	fields := MemrtSuccessorFieldsV3()
	fields[0].Offset = 12345
	if memrtSuccessorFieldsV3[0].Offset == 12345 {
		t.Fatal("field accessor aliases the generated table")
	}
}
