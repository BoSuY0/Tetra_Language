package runtimeobjecttrustvalidate

type InputV1 struct {
	InventoryBytes []byte
	BinaryBytes    []byte
	Profile        string
	Commit         string
	Dirty          bool

	RepositoryRoot        string
	InventoryPath         string
	BinaryLabel           string
	ValidatorSourceDigest [32]byte
	ValidatorCommand      string
	ValidatorInputs       []EvidenceInputV1
}

type EvidenceInputV1 struct {
	Path   string `json:"path"`
	Class  string `json:"class"`
	SHA256 string `json:"sha256"`
}

type inventoryV1 struct {
	Schema                             string                   `json:"schema"`
	Target                             string                   `json:"target"`
	TargetID                           int                      `json:"target_id"`
	ManifestBytes                      int                      `json:"manifest_bytes"`
	ManifestSHA256                     string                   `json:"manifest_sha256"`
	ToolchainContractSHA256            string                   `json:"toolchain_contract_sha256"`
	RTMArchitectureContractSHA256      string                   `json:"rtm_architecture_contract_sha256"`
	ObjectContractRegistrySchemaSHA256 string                   `json:"object_contract_registry_schema_sha256"`
	ProducerSetSHA256                  string                   `json:"producer_set_sha256"`
	Entries                            []inventoryEntryV1       `json:"entries"`
	Declarations                       []inventoryDeclarationV1 `json:"declarations"`
	SiteCount                          int                      `json:"site_count"`
	DenialManifests                    []inventoryDenialV1      `json:"denial_manifests"`
	Generator                          inventoryGeneratorV1     `json:"generator"`
	Inputs                             []EvidenceInputV1        `json:"inputs"`
}

type inventoryEntryV1 struct {
	Role                      int    `json:"role"`
	Profile                   int    `json:"profile"`
	TargetID                  int    `json:"target_id"`
	ObjectFormatID            int    `json:"object_format_id"`
	ModuleNameBytes           int    `json:"module_name_bytes"`
	Module                    string `json:"module"`
	GeneratorVersion          uint32 `json:"generator_version"`
	TransformVersion          uint32 `json:"transform_version"`
	Flags                     uint32 `json:"flags"`
	CodeBytes                 uint32 `json:"code_bytes"`
	RDataBytes                uint32 `json:"rdata_bytes"`
	DataBytes                 uint32 `json:"data_bytes"`
	ObjectTableImageBytes     uint32 `json:"object_table_image_bytes"`
	OrdinaryRelocCount        uint32 `json:"ordinary_reloc_count"`
	PrivilegedSiteFirst       uint32 `json:"privileged_site_first"`
	PrivilegedSiteCount       uint32 `json:"privileged_site_count"`
	AllowedTargetCount        uint32 `json:"allowed_target_count"`
	RequirementBits           string `json:"requirement_bits"`
	PreinjectionWireBytes     uint64 `json:"preinjection_wire_bytes"`
	CanonicalRelocBytes       uint64 `json:"canonical_reloc_bytes"`
	CodeSHA256                string `json:"code_sha256"`
	RDataSHA256               string `json:"rdata_sha256"`
	DataSHA256                string `json:"data_sha256"`
	ObjectTableImageSHA256    string `json:"object_table_image_sha256"`
	OrdinaryRelocSHA256       string `json:"ordinary_reloc_sha256"`
	PrivilegedSiteSHA256      string `json:"privileged_site_sha256"`
	PreinjectionWireSHA256    string `json:"preinjection_wire_sha256"`
	AllowedTargetSetSHA256    string `json:"allowed_target_set_sha256"`
	DeclarationSHA256         string `json:"declaration_sha256"`
	EvidenceStopSyscallOffset uint64 `json:"evidence_stop_syscall_offset"`
}

type inventoryDeclarationV1 struct {
	EntryIndex             int                       `json:"entry_index"`
	DeclarationSHA256      string                    `json:"declaration_sha256"`
	RequirementBits        string                    `json:"requirement_bits"`
	ObjectTableImageSHA256 string                    `json:"object_table_image_sha256"`
	ObjectContractRows     []inventoryContractRowV1  `json:"object_contract_rows"`
	ClosedTargets          []inventoryClosedTargetV1 `json:"closed_targets"`
}

type inventoryContractRowV1 struct {
	Kind   uint32 `json:"kind"`
	Flags  uint32 `json:"flags"`
	Digest string `json:"digest"`
}

type inventoryClosedTargetV1 struct {
	Namespace      uint32 `json:"namespace"`
	RelocKindMask  uint32 `json:"reloc_kind_mask"`
	Name           string `json:"name"`
	UseMask        uint32 `json:"use_mask"`
	ContractSHA256 string `json:"contract_sha256"`
	CallABISHA256  string `json:"call_abi_sha256"`
}

type inventoryDenialV1 struct {
	Target         string `json:"target"`
	TargetID       int    `json:"target_id"`
	ManifestBytes  int    `json:"manifest_bytes"`
	ManifestSHA256 string `json:"manifest_sha256"`
	EntryCount     int    `json:"entry_count"`
	SiteCount      int    `json:"site_count"`
}

type inventoryGeneratorV1 struct {
	Name              string `json:"name"`
	SemanticVersion   string `json:"semantic_version"`
	SourceSHA256      string `json:"source_sha256"`
	ProducerSetSHA256 string `json:"producer_set_sha256"`
	Command           string `json:"command"`
}

type selectedEntryFactV1 struct {
	EntryIndex                int    `json:"entry_index"`
	Role                      int    `json:"role"`
	Profile                   int    `json:"profile"`
	Module                    string `json:"module"`
	GeneratorVersion          uint32 `json:"generator_version"`
	TransformVersion          uint32 `json:"transform_version"`
	RequirementBits           string `json:"requirement_bits"`
	WireBytes                 uint64 `json:"wire_bytes"`
	CodeBytes                 uint32 `json:"code_bytes"`
	RDataBytes                uint32 `json:"rdata_bytes"`
	DataBytes                 uint32 `json:"data_bytes"`
	ObjectTableImageBytes     uint32 `json:"object_table_image_bytes"`
	OrdinaryRelocCount        uint32 `json:"ordinary_reloc_count"`
	OrdinaryRelocBytes        uint64 `json:"ordinary_reloc_bytes"`
	AllowedTargetCount        uint32 `json:"allowed_target_count"`
	PrivilegedSiteCount       uint32 `json:"privileged_site_count"`
	CodeSHA256                string `json:"code_sha256"`
	RDataSHA256               string `json:"rdata_sha256"`
	DataSHA256                string `json:"data_sha256"`
	ObjectTableImageSHA256    string `json:"object_table_image_sha256"`
	OrdinaryRelocSHA256       string `json:"ordinary_reloc_sha256"`
	PrivilegedSiteSHA256      string `json:"privileged_site_sha256"`
	PreinjectionWireSHA256    string `json:"preinjection_wire_sha256"`
	AllowedTargetSetSHA256    string `json:"allowed_target_set_sha256"`
	DeclarationSHA256         string `json:"declaration_sha256"`
	PatchedCodeSHA256         string `json:"patched_code_sha256"`
	Origin                    string `json:"origin"`
	PermitConsumed            bool   `json:"permit_consumed"`
	PlacementConsumed         bool   `json:"placement_consumed"`
	EvidenceStopSyscallOffset uint64 `json:"evidence_stop_syscall_offset"`
}

type resolvedClosedTargetFactV1 struct {
	EntryIndex          int    `json:"entry_index"`
	TargetOrdinal       int    `json:"target_ordinal"`
	Namespace           uint32 `json:"namespace"`
	Name                string `json:"name"`
	RelocKindMask       uint32 `json:"reloc_kind_mask"`
	UseMask             uint32 `json:"use_mask"`
	ContractSHA256      string `json:"contract_sha256"`
	CallABISHA256       string `json:"call_abi_sha256"`
	ResolvedProvenance  string `json:"resolved_provenance"`
	ResolvedEntryIndex  int    `json:"resolved_entry_index"`
	ResolvedLinkVAddr   string `json:"resolved_link_vaddr"`
	RelocationCount     int    `json:"relocation_count"`
	PreLTORootPreserved bool   `json:"pre_lto_root_preserved"`
}

type injectionSiteFactV1 struct {
	EntryIndex                uint32 `json:"entry_index"`
	SiteOrdinal               uint32 `json:"site_ordinal"`
	SourceSection             uint32 `json:"source_section"`
	PatchKind                 uint32 `json:"patch_kind"`
	InstructionOffset         uint64 `json:"instruction_offset"`
	PatchOffset               uint64 `json:"patch_offset"`
	PatchWidth                uint32 `json:"patch_width"`
	TargetKind                uint32 `json:"target_kind"`
	TargetOffset              uint64 `json:"target_offset"`
	Formula                   uint32 `json:"formula"`
	InstructionBytes          uint32 `json:"instruction_bytes"`
	DisplacementOffset        uint32 `json:"displacement_offset"`
	AccessClass               uint32 `json:"access_class"`
	AccessBytes               uint32 `json:"access_bytes"`
	InstructionTemplateSHA256 string `json:"instruction_template_sha256"`
	PlaceholderVerified       bool   `json:"placeholder_verified"`
	FinalPatchLinkVAddr       string `json:"final_patch_link_vaddr"`
	FinalTargetLinkVAddr      string `json:"final_target_link_vaddr"`
	EncodedI32                string `json:"encoded_i32"`
	DecodedTargetLinkVAddr    string `json:"decoded_target_link_vaddr"`
}
