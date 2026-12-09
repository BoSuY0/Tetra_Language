package releasecontract

const (
	ReleaseDescriptorSchemaV1     = "tetra.release-descriptor.v1"
	ReleaseDescriptorPoolSchemaV1 = "tetra.release-descriptor-pool.v1"
	ReleaseBindingSchemaV1        = "tetra.release-binding.v1"
	ReleaseABIV1                  = "tetra.release-abi.v1"

	ReleaseDescriptorDigestPrefix     = "release:sha256:"
	ReleaseDescriptorPoolDigestPrefix = "release-pool:sha256:"
	ReleaseBindingDigestPrefix        = "release-binding:sha256:"
	ReleaseShapeDigestPrefix          = "shape:sha256:"
)

type ReleaseDescriptorRefKind string

const (
	DescriptorRefConcrete  ReleaseDescriptorRefKind = "concrete"
	DescriptorRefTypeParam ReleaseDescriptorRefKind = "type_param"

	ReleaseDescriptorRefConcrete  = DescriptorRefConcrete
	ReleaseDescriptorRefTypeParam = DescriptorRefTypeParam
)

type ReleaseDescriptorRefV1 struct {
	Kind           ReleaseDescriptorRefKind `json:"kind"`
	DescriptorID   string                   `json:"descriptor_id,omitempty"`
	TypeParamIndex *int                     `json:"type_param_index,omitempty"`
}

type ReleaseSignatureRefsV1 struct {
	Params []ReleaseDescriptorRefV1 `json:"params"`
	Result *ReleaseDescriptorRefV1  `json:"result,omitempty"`
	Throws *ReleaseDescriptorRefV1  `json:"throws,omitempty"`
}

type ReleaseOwnershipClass string

const (
	ReleaseSemanticOwned ReleaseOwnershipClass = "semantic_owned"
	ReleaseRuntimeOwned  ReleaseOwnershipClass = "runtime_owned"
)

type ReleaseLayoutKind string

const (
	ReleaseLayoutAllocation ReleaseLayoutKind = "allocation"
	ReleaseLayoutSlice      ReleaseLayoutKind = "slice"
	ReleaseLayoutStruct     ReleaseLayoutKind = "struct"
	ReleaseLayoutEnum       ReleaseLayoutKind = "enum"
	ReleaseLayoutOptional   ReleaseLayoutKind = "optional"
	ReleaseLayoutArray      ReleaseLayoutKind = "array"
	ReleaseLayoutIsland     ReleaseLayoutKind = "island"
	ReleaseLayoutRuntime    ReleaseLayoutKind = "runtime"
)

type ReleaseLayoutShapeV1 struct {
	Kind    ReleaseLayoutKind `json:"kind"`
	ShapeID string            `json:"shape_id"`
	Arity   uint32            `json:"arity,omitempty"`
	Length  uint32            `json:"length,omitempty"`
}

type ReleaseActionKind string

const (
	ReleaseActionChildren       ReleaseActionKind = "children"
	ReleaseActionAllocation     ReleaseActionKind = "release_allocation"
	ReleaseActionIsland         ReleaseActionKind = "release_island"
	ReleaseActionRuntimeBuiltin ReleaseActionKind = "runtime_builtin"
)

type ReleaseActionV1 struct {
	Kind            ReleaseActionKind `json:"kind"`
	RuntimeActionID string            `json:"runtime_action_id,omitempty"`
}

type ReleaseGuardKind string

const (
	ReleaseGuardEnumTagEq       ReleaseGuardKind = "enum_tag_eq"
	ReleaseGuardOptionalPresent ReleaseGuardKind = "optional_present"
	ReleaseGuardDropFlagSet     ReleaseGuardKind = "drop_flag_set"
)

type ReleaseGuardV1 struct {
	ID              string           `json:"id"`
	Kind            ReleaseGuardKind `json:"kind"`
	ValuePath       string           `json:"value_path,omitempty"`
	ExpectedOrdinal *int32           `json:"expected_ordinal,omitempty"`
	FlagID          string           `json:"flag_id,omitempty"`
}

type ReleaseRepeatV1 struct {
	Count   uint32 `json:"count"`
	Reverse bool   `json:"reverse"`
}

type ReleaseChildV1 struct {
	Path           string           `json:"path"`
	DescriptorID   string           `json:"descriptor_id,omitempty"`
	TypeParamIndex *int             `json:"type_param_index,omitempty"`
	Guards         []ReleaseGuardV1 `json:"guards"`
	Repeat         *ReleaseRepeatV1 `json:"repeat,omitempty"`
}

type ReleaseDescriptorV1 struct {
	Schema           string                `json:"schema"`
	ID               string                `json:"id"`
	OwnershipClass   ReleaseOwnershipClass `json:"ownership_class"`
	Layout           ReleaseLayoutShapeV1  `json:"layout"`
	Action           ReleaseActionV1       `json:"action"`
	Guards           []ReleaseGuardV1      `json:"guards"`
	Children         []ReleaseChildV1      `json:"children"`
	EarlyReleaseSafe bool                  `json:"early_release_safe"`
}

type ReleaseDescriptorPoolV1 struct {
	Schema      string                `json:"schema"`
	Digest      string                `json:"digest"`
	Descriptors []ReleaseDescriptorV1 `json:"descriptors"`
}

type ReleaseAllocationRefKind string

const (
	ReleaseAllocationIntent    ReleaseAllocationRefKind = "alloc_intent"
	ReleaseAllocationInherited ReleaseAllocationRefKind = "inherited_token"
)

type ReleaseAllocationRefV1 struct {
	Kind              ReleaseAllocationRefKind `json:"kind"`
	AllocationValueID string                   `json:"allocation_value_id,omitempty"`
}

type ReleaseTokenBindingV1 struct {
	LeafPath     string                 `json:"leaf_path"`
	TokenOrdinal uint32                 `json:"token_ordinal"`
	TokenValueID string                 `json:"token_value_id"`
	Allocation   ReleaseAllocationRefV1 `json:"allocation"`
}

type ReleaseDropFlagMode string

const (
	ReleaseDropFlagAlwaysSet   ReleaseDropFlagMode = "always_set"
	ReleaseDropFlagAlwaysClear ReleaseDropFlagMode = "always_clear"
	ReleaseDropFlagBitset      ReleaseDropFlagMode = "bitset"
)

type ReleaseDropFlagBindingV1 struct {
	ValuePath    string              `json:"value_path"`
	FlagID       string              `json:"flag_id"`
	Mode         ReleaseDropFlagMode `json:"mode"`
	StateValueID string              `json:"state_value_id,omitempty"`
	WordIndex    uint32              `json:"word_index,omitempty"`
	BitIndex     uint8               `json:"bit_index,omitempty"`
}

type ReleaseBindingV1 struct {
	Schema       string                     `json:"schema"`
	ID           string                     `json:"id"`
	Digest       string                     `json:"digest"`
	FunctionID   string                     `json:"function_id"`
	ValueID      string                     `json:"value_id"`
	BirthID      string                     `json:"birth_id"`
	TypeName     string                     `json:"type_name"`
	DescriptorID string                     `json:"descriptor_id"`
	Tokens       []ReleaseTokenBindingV1    `json:"tokens"`
	DropFlags    []ReleaseDropFlagBindingV1 `json:"drop_flags"`
}
