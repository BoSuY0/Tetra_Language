package physicalabi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/semantics"
)

const MemoryLanguagePhysicalABIPreimageV1 = "schema=tetra.memory.language.physical-abi.v1\n" +
	"target=linux-x64-sysv\n" +
	"endian=little\n" +
	"scope=Memory_value_layouts_only\n" +
	"source_api_sha256=adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634\n" +
	"scalar_physical_sha256=8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521\n" +
	"domain_binding_sha256=6d939bb4dc0bd3e41fd4c0c9b8c28c21fa6d564f93f9c0f427c7d78750a9d3df\n" +
	"dependency_boundary|provider_kind7_owner_topology_kind9_directory_kind12_not_embedded\n" +
	"compatibility|pre_release_draft_digest_rejected|no_adapter|clean_TOBJv8_cache_LTO_rebuild\n" +
	"raw.Allocator|size=16|align=8|bytes_equal_MemoryDomainBindingV1\n" +
	"raw.Layout|size=16|align=8\n" +
	"raw.Layout|0|requested_bytes|u64\n" +
	"raw.Layout|8|alignment|u32\n" +
	"raw.Layout|12|reserved_zero|u32\n" +
	"MemoryRawAllocationV1|size=40|align=8\n" +
	"MemoryRawAllocationV1|0|payload_ptr|u64\n" +
	"MemoryRawAllocationV1|8|allocation_token|u64\n" +
	"MemoryRawAllocationV1|16|usable_bytes|u64\n" +
	"MemoryRawAllocationV1|24|domain_handle|u64\n" +
	"MemoryRawAllocationV1|32|allocator_authority|u64\n" +
	"MemoryRawAllocationV1|empty=all_zero|live=all_five_fields_validated\n" +
	"raw.FreeResult|size=48|align=8\n" +
	"raw.FreeResult|0|tag|u32|FREED=0,REJECTED=1\n" +
	"raw.FreeResult|4|error|u32|NONE=0,CAPABILITY_DENIED=1\n" +
	"raw.FreeResult|8|allocation|MemoryRawAllocationV1\n" +
	"DomainMoveEntryV2|size=32|align=8\n" +
	"DomainMoveEntryV2|0|payload_ptr|u64\n" +
	"DomainMoveEntryV2|8|allocation_token|u64\n" +
	"DomainMoveEntryV2|16|source_domain|u64\n" +
	"DomainMoveEntryV2|24|source_authority|u64\n"

type MemoryValueFieldV1 struct {
	Name   string
	Offset int
	Size   int
}

type MemoryValueLayoutV1 struct {
	Name      string
	Size      int
	Alignment int
	Fields    []MemoryValueFieldV1
}

type MemoryLanguagePhysicalContractV1 struct {
	Schema          string
	Digest          string
	SourceAPIDigest string
	Target          string
	Endian          string
	Layouts         []MemoryValueLayoutV1
}

func FrozenMemoryLanguagePhysicalContractV1() MemoryLanguagePhysicalContractV1 {
	return MemoryLanguagePhysicalContractV1{
		Schema:          semantics.MemoryLanguagePhysicalABISchemaV1,
		Digest:          semantics.MemoryLanguagePhysicalABIDigestV1,
		SourceAPIDigest: semantics.MemoryLanguageSourceAPIDigestV1,
		Target:          "linux-x64-sysv",
		Endian:          "little",
		Layouts: []MemoryValueLayoutV1{
			{
				Name: "raw.Allocator", Size: 16, Alignment: 8,
				Fields: []MemoryValueFieldV1{
					{Name: "domain_handle", Offset: 0, Size: 8},
					{Name: "allocator_authority", Offset: 8, Size: 8},
				},
			},
			{
				Name: "raw.Layout", Size: 16, Alignment: 8,
				Fields: []MemoryValueFieldV1{
					{Name: "requested_bytes", Offset: 0, Size: 8},
					{Name: "alignment", Offset: 8, Size: 4},
					{Name: "reserved_zero", Offset: 12, Size: 4},
				},
			},
			{
				Name: "MemoryRawAllocationV1", Size: 40, Alignment: 8,
				Fields: []MemoryValueFieldV1{
					{Name: "payload_ptr", Offset: 0, Size: 8},
					{Name: "allocation_token", Offset: 8, Size: 8},
					{Name: "usable_bytes", Offset: 16, Size: 8},
					{Name: "domain_handle", Offset: 24, Size: 8},
					{Name: "allocator_authority", Offset: 32, Size: 8},
				},
			},
			{
				Name: "raw.FreeResult", Size: 48, Alignment: 8,
				Fields: []MemoryValueFieldV1{
					{Name: "tag", Offset: 0, Size: 4},
					{Name: "error", Offset: 4, Size: 4},
					{Name: "allocation", Offset: 8, Size: 40},
				},
			},
		},
	}
}

func ValidateMemoryLanguagePhysicalContractV1(
	contract MemoryLanguagePhysicalContractV1,
) error {
	digest := sha256.Sum256([]byte(MemoryLanguagePhysicalABIPreimageV1))
	if hex.EncodeToString(digest[:]) != semantics.MemoryLanguagePhysicalABIDigestV1 {
		return fmt.Errorf(
			"Memory language physical ABI preimage digest mismatch: got %x, want %s",
			digest,
			semantics.MemoryLanguagePhysicalABIDigestV1,
		)
	}
	want := FrozenMemoryLanguagePhysicalContractV1()
	if !reflect.DeepEqual(contract, want) {
		return fmt.Errorf("Memory language physical ABI contract does not match frozen v1 layout")
	}
	return nil
}
