package plir

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	corerangeproof "tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/opt/layoutopt"
	"tetra_language/compiler/runtime/jsonexact"
	"tetra_language/compiler/sema/semantics"
)

const (
	PLIRSchemaV2                = "tetra.plir.v2"
	PLIRSchemaV3                = "tetra.plir.v3"
	MemoryCallABIContractV3     = callabi.MemoryCallABIContractDigestV3
	AsyncSuspendPointSchemaV1   = "tetra.plir.async-suspend-point.v1"
	AsyncResumeOwnerSourceV1    = "generation_checked_execution_owner"
	AsyncFrameTerminalPolicyV1  = "prepare_commit_resume_or_cancel_destroy_once"
	AsyncFrameBindingCaptureV1  = "capture_live_owner"
	AsyncFrameBindingAdoptV1    = "adopt_result_on_resume"
	AsyncFrameBindingTransferV1 = "transfer_argument_on_commit"
)

type ReleaseDescriptorPoolV1 = releasecontract.ReleaseDescriptorPoolV1
type ReleaseBindingV1 = releasecontract.ReleaseBindingV1
type ReleaseDescriptorRefV1 = releasecontract.ReleaseDescriptorRefV1
type ReleaseUnsupportedV1 = ReleaseLifecycleUnsupportedV1
type ActorSendableRegistryV1 = semantics.ActorSendableRegistryV1

type Program struct {
	Schema                string                  `json:"schema,omitempty"`
	MemoryCallABI         string                  `json:"memory_call_abi"`
	ReleaseABI            string                  `json:"release_abi,omitempty"`
	ReleaseDescriptorPool ReleaseDescriptorPoolV1 `json:"release_descriptor_pool,omitempty"`
	ActorSendableRegistry ActorSendableRegistryV1 `json:"actor_sendable_registry,omitempty"`
	Funcs                 []Function              `json:"funcs"`
}

type ResourceProvenanceSummary = map[string][]ResourceProvenance
type InoutSliceOwnerSummary = map[int]ResourceProvenanceSummary

type Function struct {
	Name                   string                  `json:"name"`
	Module                 string                  `json:"module,omitempty"`
	Summary                *FunctionSummary        `json:"summary,omitempty"`
	ReleaseUnsupported     *ReleaseUnsupportedV1   `json:"release_lifecycle_unsupported,omitempty"`
	ReleaseBindings        []ReleaseBindingV1      `json:"release_bindings,omitempty"`
	LoopCurrentOwnerPhisV1 []LoopCurrentOwnerPhiV1 `json:"loop_current_owner_phis_v1,omitempty"`
	// line-length: ignore-next-line
	GuardedViewPatternAliasesV3 []GuardedViewPatternAliasV3 `json:"guarded_view_pattern_aliases_v3,omitempty"`
	CleanupPlan                 []CleanupAction             `json:"cleanup_plan,omitempty"`
	CleanupDigest               string                      `json:"cleanup_digest,omitempty"`
	Values                      []Value                     `json:"values,omitempty"`
	Ops                         []Operation                 `json:"ops,omitempty"`
	Facts                       []Fact                      `json:"facts,omitempty"`
	Blocks                      []BasicBlock                `json:"blocks,omitempty"`
	Dominators                  []DominatorRow              `json:"dominators,omitempty"`
	ProofGuards                 []ProofGuard                `json:"proof_guards,omitempty"`
	ProofUses                   []ProofUse                  `json:"proof_uses,omitempty"`
	ProofTerms                  []ProofTerm                 `json:"proof_terms,omitempty"`
	RangeFacts                  []RangeFact                 `json:"range_facts,omitempty"`

	ExplicitMemoryRuntimeV2 bool `json:"explicit_memory_runtime_v2,omitempty"`

	IslandConsumedParamsV2 []IslandConsumedParamProofV2 `json:"island_consumed_params_v2,omitempty"`
}

// GuardedViewPatternAliasV3 records one checked, scoped optional-enum pattern
// binder. It is source lineage only; it cannot authorize a physical read.
type GuardedViewPatternAliasV3 struct {
	RootParam              string `json:"root_param"`
	RootType               string `json:"root_type"`
	OptionalBinder         string `json:"optional_binder"`
	RootDefinitionV3       string `json:"root_definition_v3"`
	OptionalDefinitionV3   string `json:"optional_definition_v3"`
	OptionalSource         string `json:"optional_source"`
	OptionalGuardOperation string `json:"optional_guard_operation"`
	OptionalThenBlock      string `json:"optional_then_block"`
	EnumType               string `json:"enum_type"`
	CaseName               string `json:"case_name"`
	CaseOrdinal            int32  `json:"case_ordinal"`
	CaseSource             string `json:"case_source"`
	CaseBlock              string `json:"case_block"`
	CaseTestOperation      string `json:"case_test_operation,omitempty"`
	OwnerLocal             string `json:"owner_local"`
	OwnerDefinitionV3      string `json:"owner_definition_v3"`
	PayloadIndex           int    `json:"payload_index"`
	PayloadPath            string `json:"payload_path"`
	IslandBindingID        string `json:"island_binding_id"`
	IslandBirthID          string `json:"island_birth_id"`
	IslandDescriptorID     string `json:"island_descriptor_id"`
}

type CleanupAction struct {
	Kind                string   `json:"kind"`
	OwnerPath           string   `json:"owner_path,omitempty"`
	Source              string   `json:"source"`
	Order               int      `json:"order"`
	ReleaseBindingID    string   `json:"release_binding_id,omitempty"`
	ReleaseDescriptorID string   `json:"release_descriptor_id,omitempty"`
	GuardIDs            []string `json:"guard_ids,omitempty"`
	Block               string   `json:"block,omitempty"`
	AfterOp             string   `json:"after_op,omitempty"`
	DeferredSource      string   `json:"deferred_source,omitempty"`
	DeferredArm         string   `json:"deferred_arm,omitempty"`
	DeferredConditionOp string   `json:"deferred_condition_op,omitempty"`
}

// DeferredExitInputV1 names an evaluated exit value that must survive cleanup.
// It is a value copy, never an ownership transfer or a release exemption.
type DeferredExitInputV1 struct {
	Index    int    `json:"index"`
	Original string `json:"original"`
	Staged   string `json:"staged"`
	StageOp  string `json:"stage_op"`
}

type FunctionSummary struct {
	ContractSchema         string                        `json:"contract_schema,omitempty"`
	ContractDigest         string                        `json:"contract_digest,omitempty"`
	SemanticContract       *semantics.FunctionContractV1 `json:"semantic_contract,omitempty"`
	RequiresMemDomain      bool                          `json:"requires_mem_domain"`
	MemoryCallABIContract  string                        `json:"memory_call_abi_contract"`
	RequiresPrivacyContext bool                          `json:"requires_privacy_context,omitempty"`
	PrivacyCallABIContract string                        `json:"privacy_call_abi_contract,omitempty"`
	LogicalCallABIDigest   string                        `json:"logical_call_abi_digest,omitempty"`
	Generic                bool                          `json:"generic,omitempty"`
	GenericArity           int                           `json:"generic_arity,omitempty"`
	Public                 bool                          `json:"public,omitempty"`
	Async                  bool                          `json:"async,omitempty"`
	ParamNames             []string                      `json:"param_names,omitempty"`
	ParamTypes             []string                      `json:"param_types,omitempty"`
	ParamOwnership         []string                      `json:"param_ownership,omitempty"`
	ReturnType             string                        `json:"return_type,omitempty"`
	ReturnOwnership        string                        `json:"return_ownership,omitempty"`
	ThrowsType             string                        `json:"throws_type,omitempty"`
	Effects                []string                      `json:"effects,omitempty"`
	TouchesMutableGlobals  bool                          `json:"touches_mutable_globals,omitempty"`

	ReleaseLifecycleUnsupported string `json:"release_lifecycle_unsupported,omitempty"`

	ReturnRegionUnknown     bool                      `json:"return_region_unknown,omitempty"`
	ReturnRegionSummary     map[string]int            `json:"return_region_summary,omitempty"`
	ReturnResourceUnknown   bool                      `json:"return_resource_unknown,omitempty"`
	ReturnResourceSummary   ResourceProvenanceSummary `json:"return_resource_summary,omitempty"`
	ReturnOwnerSummary      ResourceProvenanceSummary `json:"return_owner_summary,omitempty"`
	ThrowResourceSummary    ResourceProvenanceSummary `json:"throw_resource_summary,omitempty"`
	InoutSliceOwnerSummary  InoutSliceOwnerSummary    `json:"inout_slice_owner_summary,omitempty"`
	ParamReleaseDescriptors []*ReleaseDescriptorRefV1 `json:"param_release_descriptors,omitempty"`
	ReturnReleaseDescriptor *ReleaseDescriptorRefV1   `json:"return_release_descriptor,omitempty"`
	ThrowReleaseDescriptor  *ReleaseDescriptorRefV1   `json:"throw_release_descriptor,omitempty"`
}

type ResourceProvenance struct {
	ParamIndex int    `json:"param_index"`
	ParamPath  string `json:"param_path,omitempty"`
}

func FunctionSummaryFromFuncSig(
	functionName string,
	sig semantics.FuncSig,
) (*FunctionSummary, error) {
	contract, err := semantics.ProjectFunctionContractV1(functionName, sig)
	if err != nil {
		return nil, err
	}
	return functionSummaryFromSemanticContract(contract)
}

func functionSummaryFromSemanticContract(
	contract semantics.FunctionContractV1,
) (*FunctionSummary, error) {
	contractCopy := contract
	summary := &FunctionSummary{
		ContractSchema:        contract.Schema,
		ContractDigest:        contract.Digest,
		SemanticContract:      &contractCopy,
		MemoryCallABIContract: callabi.MemoryCallABIContractDigestV3,
		Generic:               contract.Generic,
		GenericArity:          contract.GenericArity,
		Public:                contract.Public,
		Async:                 contract.Async,
		ParamNames:            make([]string, 0, len(contract.Params)),
		ParamTypes:            make([]string, 0, len(contract.Params)),
		ParamOwnership:        make([]string, 0, len(contract.Params)),
		ReturnType:            contract.Result.Type,
		ReturnOwnership:       contract.Result.Ownership,
		ReturnRegionUnknown:   contract.Result.RegionUnknown,
		ReturnRegionSummary: cloneContractRegionSummary(
			contract.Result.RegionSummary,
		),
		ReturnResourceUnknown: contract.Result.ResourceUnknown,
		ReturnResourceSummary: cloneContractResourceSummary(
			contract.Result.ResourceSummary,
		),
		ReturnOwnerSummary: cloneContractResourceSummary(
			contract.Result.OwnerSummary,
		),
		InoutSliceOwnerSummary: cloneContractInoutSliceOwnerSummary(
			contract.InoutSliceOwnerSummary,
		),
		ParamReleaseDescriptors: cloneReleaseDescriptorRefs(
			contractParamReleaseDescriptors(contract.Params),
		),
		ReturnReleaseDescriptor: cloneReleaseDescriptorRef(
			contract.Result.ReleaseDescriptor,
		),
		Effects:                     append([]string(nil), contract.Effects...),
		TouchesMutableGlobals:       contract.TouchesMutableGlobals,
		ReleaseLifecycleUnsupported: contract.ReleaseLifecycleUnsupported,
	}
	for _, effect := range contract.Effects {
		switch effect {
		case "mem":
			summary.RequiresMemDomain = true
		case "privacy":
			summary.RequiresPrivacyContext = true
			summary.PrivacyCallABIContract = callabi.PrivacyCallABIContractDigestV1
		}
	}
	if summary.RequiresMemDomain || summary.RequiresPrivacyContext {
		logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(
			callabi.LogicalCallABIRequestV3{
				FunctionContractDigest: contract.Digest,
				RequiresMemDomain:      summary.RequiresMemDomain,
				RequiresPrivacyContext: summary.RequiresPrivacyContext,
			},
		)
		if err != nil {
			return nil, fmt.Errorf(
				"PLIR function contract %q logical CallABI: %w",
				contract.Name,
				err,
			)
		}
		summary.LogicalCallABIDigest = logicalDigest
	}
	for _, param := range contract.Params {
		summary.ParamNames = append(summary.ParamNames, param.Name)
		summary.ParamTypes = append(summary.ParamTypes, param.Type)
		summary.ParamOwnership = append(summary.ParamOwnership, param.Ownership)
	}
	if contract.Throws != nil {
		summary.ThrowsType = contract.Throws.Type
		summary.ThrowReleaseDescriptor = cloneReleaseDescriptorRef(
			contract.Throws.ReleaseDescriptor,
		)
		summary.ThrowResourceSummary = cloneContractResourceSummary(
			contract.Throws.ResourceSummary,
		)
	}
	return summary, nil
}

func contractParamReleaseDescriptors(
	params []semantics.ParamContractV1,
) []*releasecontract.ReleaseDescriptorRefV1 {
	refs := make([]*releasecontract.ReleaseDescriptorRefV1, len(params))
	for index := range params {
		refs[index] = params[index].ReleaseDescriptor
	}
	return refs
}

func validateFunctionSummarySemanticContract(
	functionName string,
	summary *FunctionSummary,
) error {
	if summary == nil {
		return nil
	}
	if summary.SemanticContract == nil {
		return fmt.Errorf(
			"function summary %q is missing authenticated semantic contract",
			functionName,
		)
	}
	contract := *summary.SemanticContract
	if err := semantics.ValidateFunctionContractV1(contract); err != nil {
		return fmt.Errorf(
			"function summary %q semantic contract: %w",
			functionName,
			err,
		)
	}
	if contract.Name != functionName {
		return fmt.Errorf(
			"function summary %q semantic contract names %q",
			functionName,
			contract.Name,
		)
	}
	expected, err := functionSummaryFromSemanticContract(contract)
	if err != nil {
		return fmt.Errorf("function summary %q: %w", functionName, err)
	}
	actualProjection := *summary
	expectedProjection := *expected
	actualProjection.SemanticContract = nil
	expectedProjection.SemanticContract = nil
	return compareFunctionSummaryTexts(functionName, &actualProjection, &expectedProjection)
}

// summaryTexts holds the buffers compareFunctionSummaryTexts writes into.
var summaryTexts = sync.Pool{New: func() any { return new([]byte) }}

// compareFunctionSummaryTexts reports a summary whose JSON text is not the
// text of the summary its semantic contract gives. Both texts are written
// into one buffer, one after the other, and the buffer is kept for the next
// call.
func compareFunctionSummaryTexts(
	functionName string,
	actual *FunctionSummary,
	expected *FunctionSummary,
) error {
	held := summaryTexts.Get().(*[]byte)
	defer summaryTexts.Put(held)
	text, err := jsonexact.Append((*held)[:0], actual)
	if err != nil {
		return fmt.Errorf(
			"function summary %q projection: %w",
			functionName,
			err,
		)
	}
	*held = text[:0]
	actualLength := len(text)
	text, err = jsonexact.Append(text, expected)
	if err != nil {
		return fmt.Errorf(
			"function summary %q semantic projection: %w",
			functionName,
			err,
		)
	}
	*held = text[:0]
	if string(text[:actualLength]) != string(text[actualLength:]) {
		return fmt.Errorf(
			("function summary %q does not match its authenticated semantic " +
				"contract"),
			functionName,
		)
	}
	return nil
}

func cloneReleaseDescriptorRef(
	ref *releasecontract.ReleaseDescriptorRefV1,
) *releasecontract.ReleaseDescriptorRefV1 {
	if ref == nil {
		return nil
	}
	out := *ref
	if ref.TypeParamIndex != nil {
		index := *ref.TypeParamIndex
		out.TypeParamIndex = &index
	}
	return &out
}

func cloneReleaseDescriptorRefs(
	refs []*releasecontract.ReleaseDescriptorRefV1,
) []*releasecontract.ReleaseDescriptorRefV1 {
	if refs == nil {
		return nil
	}
	out := make([]*releasecontract.ReleaseDescriptorRefV1, len(refs))
	for i := range refs {
		out[i] = cloneReleaseDescriptorRef(refs[i])
	}
	return out
}

func cloneContractRegionSummary(in map[string]int) map[string]int {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneContractResourceSummary(
	in map[string][]semantics.ResourceProvenance,
) map[string][]ResourceProvenance {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]ResourceProvenance, len(in))
	for leaf, provenances := range in {
		for _, provenance := range provenances {
			out[leaf] = append(out[leaf], ResourceProvenance{
				ParamIndex: provenance.ParamIndex,
				ParamPath:  provenance.ParamPath,
			})
		}
	}
	return out
}

func cloneContractInoutSliceOwnerSummary(
	in map[int]semantics.ReturnResourceSummary,
) map[int]map[string][]ResourceProvenance {
	if len(in) == 0 {
		return nil
	}
	out := make(map[int]map[string][]ResourceProvenance, len(in))
	for destination, summary := range in {
		out[destination] = cloneContractResourceSummary(summary)
	}
	return out
}

func (f Function) HasFact(kind FactKind) bool {
	for _, fact := range f.Facts {
		if fact.Kind == kind {
			return true
		}
	}
	return false
}

type Value struct {
	ID          string       `json:"id"`
	Kind        ValueKind    `json:"kind,omitempty"`
	Type        string       `json:"type"`
	Source      string       `json:"source,omitempty"`
	Region      string       `json:"region,omitempty"`
	Alloc       *AllocIntent `json:"alloc,omitempty"`
	Provenance  Provenance   `json:"provenance"`
	UnsafeClass UnsafeClass  `json:"unsafe_class,omitempty"`
	Lifetime    Lifetime     `json:"lifetime,omitempty"`
	Borrow      BorrowKind   `json:"borrow,omitempty"`
	Mutable     bool         `json:"mutable,omitempty"`
	Escape      EscapeState  `json:"escape,omitempty"`
}

type AllocIntent struct {
	ElementType            string `json:"element_type"`
	ElementSize            int    `json:"element_size"`
	LengthExpr             string `json:"length_expr,omitempty"`
	LengthConstKnown       bool   `json:"length_const_known,omitempty"`
	LengthConst            int64  `json:"length_const,omitempty"`
	ZeroGuardStatus        string `json:"zero_guard_status,omitempty"`
	NegativeGuardStatus    string `json:"negative_guard_status,omitempty"`
	OverflowGuardStatus    string `json:"overflow_guard_status,omitempty"`
	Builtin                string `json:"builtin,omitempty"`
	Source                 string `json:"source,omitempty"`
	RawPointerBoundsStatus string `json:"raw_pointer_bounds_status,omitempty"`
	RawPointerBaseID       string `json:"raw_pointer_base_id,omitempty"`
	RawPointerBaseBytes    int64  `json:"raw_pointer_base_bytes,omitempty"`
	RawPointerOffsetBytes  int64  `json:"raw_pointer_offset_bytes,omitempty"`
	RawSlicePolicy         string `json:"raw_slice_policy,omitempty"`
}

type ValueKind string

const (
	ValueParam       ValueKind = "param"
	ValueLocal       ValueKind = "local"
	ValueLoopIndex   ValueKind = "loop_index"
	ValueAllocIntent ValueKind = "alloc_intent"
	ValueView        ValueKind = "view"
	ValueOwnerToken  ValueKind = "owner_token"
	ValueDropState   ValueKind = "drop_state"
)

type Provenance struct {
	Kind ProvenanceKind `json:"kind"`
	Root string         `json:"root,omitempty"`
}

type ProvenanceKind string

const (
	ProvenanceAllocation    ProvenanceKind = "allocation"
	ProvenanceIsland        ProvenanceKind = "island"
	ProvenanceStack         ProvenanceKind = "stack"
	ProvenanceLiteral       ProvenanceKind = "literal"
	ProvenanceExternal      ProvenanceKind = "external"
	ProvenanceUnknown       ProvenanceKind = "unknown"
	ProvenanceActorTransfer ProvenanceKind = "actor_transfer"
	ProvenanceParam         ProvenanceKind = "param"
)

type UnsafeClass string

const (
	UnsafeSafe         UnsafeClass = "safe"
	UnsafeUnknown      UnsafeClass = "unsafe_unknown"
	UnsafeChecked      UnsafeClass = "unsafe_checked"
	UnsafeVerifiedRoot UnsafeClass = "unsafe_verified_root"
)

type Lifetime struct {
	Birth string `json:"birth,omitempty"`
	Death string `json:"death,omitempty"`
	Owner string `json:"owner,omitempty"`
}

type BorrowKind string

const (
	BorrowNone BorrowKind = ""
	BorrowImm  BorrowKind = "immutable"
	BorrowMut  BorrowKind = "mutable"
	BorrowMove BorrowKind = "moved"
)

type EscapeState string

const (
	EscapeUnknown      EscapeState = ""
	EscapeNoEscape     EscapeState = "no_escape"
	EscapeReturn       EscapeState = "escapes_return"
	EscapeGlobal       EscapeState = "escapes_global"
	EscapeCallUnknown  EscapeState = "escapes_call_unknown"
	EscapeActor        EscapeState = "escapes_actor"
	EscapeTask         EscapeState = "escapes_task"
	EscapeUnsafe       EscapeState = "escapes_unsafe"
	EscapeClosure      EscapeState = "escapes_closure"
	EscapeAggregate    EscapeState = "escapes_aggregate"
	EscapeConservative EscapeState = "unknown"
)

type Operation struct {
	ID                           string        `json:"id"`
	Kind                         OperationKind `json:"kind"`
	Block                        string        `json:"block,omitempty"`
	Source                       string        `json:"source,omitempty"`
	Inputs                       []string      `json:"inputs,omitempty"`
	DeferredExitOriginalV1       string        `json:"deferred_exit_original_v1,omitempty"`
	DeferredExitStagedV1         string        `json:"deferred_exit_staged_v1,omitempty"`
	DeferredExitStageOpV1        string        `json:"deferred_exit_stage_op_v1,omitempty"`
	DeferredReleaseReplayV2      bool          `json:"deferred_release_replay_v2,omitempty"`
	GuardedViewOwnerDefinitionV3 string        `json:"guarded_view_owner_definition_v3,omitempty"`

	GuardedThrowCaseV3 *GuardedThrowCaseV3 `json:"guarded_throw_case_v3,omitempty"`

	ThrowingHeapConsumeDirectV3 bool `json:"throwing_heap_consume_direct_v3,omitempty"`

	// Exact source argument positions for the guarded consumed-parameter
	// grammar. An empty entry is an argument that is not a direct local name.
	// This slice is absent for ordinary calls and grants no release authority.
	CallArgDirectLocalsV2  []string                   `json:"call_arg_direct_locals_v2,omitempty"`
	GuardedCallExplicitV2  bool                       `json:"guarded_call_explicit_v2,omitempty"`
	NamedNestedIslandV12   bool                       `json:"named_nested_island_v12,omitempty"`
	Outputs                []string                   `json:"outputs,omitempty"`
	CallDispatch           CallDispatch               `json:"call_dispatch,omitempty"`
	CallNoUnwind           bool                       `json:"call_no_unwind,omitempty"`
	CallTarget             string                     `json:"call_target,omitempty"`
	CallContractDigest     string                     `json:"call_contract_digest,omitempty"`
	RequiresMemDomain      bool                       `json:"requires_mem_domain,omitempty"`
	MemoryCallABIContract  string                     `json:"memory_call_abi_contract,omitempty"`
	RequiresPrivacyContext bool                       `json:"requires_privacy_context,omitempty"`
	PrivacyCallABIContract string                     `json:"privacy_call_abi_contract,omitempty"`
	LogicalCallABIDigest   string                     `json:"logical_call_abi_digest,omitempty"`
	UnsafeClass            UnsafeClass                `json:"unsafe_class,omitempty"`
	Note                   string                     `json:"note,omitempty"`
	ReleaseUses            []ReleaseUseV1             `json:"release_uses,omitempty"`
	SendTypedOwnedV2       *SendTypedOwnedOperationV2 `json:"send_typed_owned_v2,omitempty"`

	// line-length: ignore-next-line
	RuntimeCallbackTransferV12 *RuntimeCallbackTransferProofV12 `json:"runtime_callback_transfer_v12,omitempty"`

	CollectionElementReadV2 *CollectionElementReadV2 `json:"collection_element_read_v2,omitempty"`

	CollectionOptionalMoveOutV4 *CollectionOptionalMoveOutV4 `json:"optional_move_out_v4,omitempty"`

	CollectionElementStoreV2 *CollectionElementStoreV2 `json:"collection_element_store_v2,omitempty"`
	CollectionEnumBirthV8    *CollectionEnumBirthV8    `json:"collection_enum_birth_v8,omitempty"`
	// line-length: ignore-next-line
	IslandCollectionTransportV12 *IslandCollectionTransportV12 `json:"island_collection_transport_v12,omitempty"`

	AsyncSuspendPoint *AsyncSuspendPointV1 `json:"async_suspend_point,omitempty"`

	ConsumeArgTemporariesV2 []string `json:"consume_arg_temporaries_v2,omitempty"`
}

// GuardedThrowCaseV3 records the case resolved in the checked throw expression.
// It is retained only for the two-view guarded consumed-parameter grammar.
type GuardedThrowCaseV3 struct {
	Type    string `json:"type"`
	Case    string `json:"case"`
	Ordinal int32  `json:"ordinal"`
}

type AsyncSuspendPointV1 struct {
	Schema                        string `json:"schema"`
	ResumeOwnerSource             string `json:"resume_owner_source"`
	FrameStoresMemoryBinding      bool   `json:"frame_stores_memory_binding"`
	ResumeReacquiresMemoryBinding bool   `json:"resume_reacquires_memory_binding"`
	MemoryProviderDigest          string `json:"memory_provider_digest,omitempty"`
	CallerLogicalCallABIDigest    string `json:"caller_logical_call_abi_digest,omitempty"`
	AwaitedLogicalCallABIDigest   string `json:"awaited_logical_call_abi_digest,omitempty"`
	FrameLayoutDigest             string `json:"frame_layout_digest"`
	CleanupDigest                 string `json:"cleanup_digest,omitempty"`
	ResumeEdgeID                  string `json:"resume_edge_id"`
	CancelEdgeID                  string `json:"cancel_edge_id"`
	DestroyEdgeID                 string `json:"destroy_edge_id"`
	TerminalPolicy                string `json:"terminal_policy"`

	ReleaseBindings []AsyncFrameReleaseBindingV1 `json:"release_bindings,omitempty"`
}

type AsyncFrameReleaseBindingV1 struct {
	BindingID         string   `json:"binding_id"`
	ValueID           string   `json:"value_id"`
	DescriptorID      string   `json:"descriptor_id"`
	Role              string   `json:"role"`
	TokenValueIDs     []string `json:"token_value_ids"`
	LiveStateValueIDs []string `json:"live_state_value_ids,omitempty"`
	TokenIsLiveState  bool     `json:"token_is_live_state,omitempty"`
}

func AsyncFrameLayoutDigestV1(point AsyncSuspendPointV1) (string, error) {
	point.FrameLayoutDigest = ""
	digest, err := jsonexact.SHA256("", &point)
	if err != nil {
		return "", err
	}
	return "async-frame:sha256:" + hex.EncodeToString(digest[:]), nil
}

type ReleaseUseRole string

const (
	ReleaseUseProduce  ReleaseUseRole = "produce"
	ReleaseUseConsume  ReleaseUseRole = "consume"
	ReleaseUseTransfer ReleaseUseRole = "transfer"
	ReleaseUseDrop     ReleaseUseRole = "drop"
)

type ReleaseUseV1 struct {
	Role         ReleaseUseRole `json:"role"`
	BindingID    string         `json:"binding_id"`
	DescriptorID string         `json:"descriptor_id"`
	GuardIDs     []string       `json:"guard_ids,omitempty"`
}

type CallDispatch string

const (
	CallDispatchDirect   CallDispatch = "direct"
	CallDispatchIndirect CallDispatch = "indirect"
	CallDispatchExternal CallDispatch = "external"
)

type BasicBlock struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind,omitempty"`
	Entry  bool     `json:"entry,omitempty"`
	Exit   bool     `json:"exit,omitempty"`
	Preds  []string `json:"preds,omitempty"`
	Succs  []string `json:"succs,omitempty"`
	Ops    []string `json:"ops,omitempty"`
	Source string   `json:"source,omitempty"`
}

type DominatorRow struct {
	Block      string   `json:"block"`
	Dominators []string `json:"dominators"`
}

type ProofGuard struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Block     string     `json:"block"`
	OpID      string     `json:"op_id,omitempty"`
	Condition string     `json:"condition,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	Dominates []ProofUse `json:"dominates,omitempty"`
}

type ProofUse struct {
	ProofID string `json:"proof_id"`
	Block   string `json:"block"`
	OpID    string `json:"op_id,omitempty"`
	UseKind string `json:"use_kind"`
	Source  string `json:"source,omitempty"`
}

type ProofTerm struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	SubjectBaseID string   `json:"subject_base_id,omitempty"`
	IndexValueID  string   `json:"index_value_id,omitempty"`
	Operation     string   `json:"operation,omitempty"`
	Range         string   `json:"range,omitempty"`
	IslandID      string   `json:"island_id,omitempty"`
	Epoch         int      `json:"epoch,omitempty"`
	BaseID        string   `json:"base_id,omitempty"`
	Source        string   `json:"source,omitempty"`
	FactsUsed     []string `json:"facts_used,omitempty"`
}

type RangeFact struct {
	Value          string   `json:"value"`
	Lower          Bound    `json:"lower"`
	Upper          Bound    `json:"upper"`
	InclusiveLower bool     `json:"inclusive_lower"`
	InclusiveUpper bool     `json:"inclusive_upper"`
	Source         string   `json:"source"`
	ProofID        string   `json:"proof_id,omitempty"`
	Reason         string   `json:"reason,omitempty"`
	Derivation     []string `json:"derivation,omitempty"`
}

type BoundKind string

const (
	BoundUnknown     BoundKind = "unknown"
	BoundConst       BoundKind = "const"
	BoundSymbol      BoundKind = "symbol"
	BoundSymbolMinus BoundKind = "symbol_minus"
)

type Bound struct {
	Kind   BoundKind `json:"kind"`
	Symbol string    `json:"symbol,omitempty"`
	Const  int64     `json:"const,omitempty"`
}

type OperationKind string

const (
	OpAllocIntent OperationKind = "alloc_intent"
	OpAggregate   OperationKind = "aggregate"
	OpAssign      OperationKind = "assign"
	OpActorSend   OperationKind = "actor_send"
	OpCall        OperationKind = "call"
	OpClosure     OperationKind = "closure_capture"
	// OpControlFlowBoundary records source control flow whose CFG is not yet
	// materialized in PLIR. Analyses must not treat such functions as linear.
	OpControlFlowBoundary OperationKind = "control_flow_boundary"
	OpForSlice            OperationKind = "for_slice"
	OpGlobalStore         OperationKind = "global_store"
	OpGuard               OperationKind = "guard"
	OpIndexLoad           OperationKind = "index_load"
	OpIndexStore          OperationKind = "index_store"
	OpPrint               OperationKind = "print"
	OpRelease             OperationKind = "release"
	OpReturn              OperationKind = "return"
	OpThrow               OperationKind = "throw"
	OpSliceWindow         OperationKind = "slice_window"
	OpUnsafe              OperationKind = "unsafe_boundary"
)

type FactKind int

const (
	FactLenStable FactKind = iota
	FactIndexInRange
	FactRegionAlive
	FactNoEscape
	FactNoAlias
	FactNonNull
	FactMaybeNull
	FactAligned
	FactProvenanceKnown
	FactProvenanceUnknown
	FactOwned
	FactBorrowedImm
	FactBorrowedMut
	FactMoved
	FactPureCall
	FactNoHeapAllocation
	FactNoMemWrite
	FactNoActorSend
	FactNoUnknownEscape
	FactDerivedWindow
	FactIslandEpochAdvanced
)

func (k FactKind) String() string {
	switch k {
	case FactLenStable:
		return "len_stable"
	case FactIndexInRange:
		return "index_in_range"
	case FactRegionAlive:
		return "region_alive"
	case FactNoEscape:
		return "no_escape"
	case FactNoAlias:
		return "no_alias"
	case FactNonNull:
		return "non_null"
	case FactMaybeNull:
		return "maybe_null"
	case FactAligned:
		return "aligned"
	case FactProvenanceKnown:
		return "provenance_known"
	case FactProvenanceUnknown:
		return "provenance_unknown"
	case FactOwned:
		return "owned"
	case FactBorrowedImm:
		return "borrowed_imm"
	case FactBorrowedMut:
		return "borrowed_mut"
	case FactMoved:
		return "moved"
	case FactPureCall:
		return "pure_call"
	case FactNoHeapAllocation:
		return "no_heap_allocation"
	case FactNoMemWrite:
		return "no_mem_write"
	case FactNoActorSend:
		return "no_actor_send"
	case FactNoUnknownEscape:
		return "no_unknown_escape"
	case FactDerivedWindow:
		return "derived_window"
	case FactIslandEpochAdvanced:
		return "island_epoch_advanced"
	default:
		return fmt.Sprintf("fact_%d", int(k))
	}
}

func (k FactKind) MarshalJSON() ([]byte, error) {
	return json.Marshal(k.String())
}

// The text of a fact kind depends on its number alone, so the digest encoder
// may keep it.
func init() { jsonexact.KeepTexts[FactKind]() }

type Fact struct {
	ID       string   `json:"id"`
	Kind     FactKind `json:"kind"`
	ValueID  string   `json:"value_id,omitempty"`
	IslandID string   `json:"island_id,omitempty"`
	Epoch    int      `json:"epoch,omitempty"`
	BaseID   string   `json:"base_id,omitempty"`
	Region   string   `json:"region,omitempty"`
	Range    string   `json:"range,omitempty"`
	ProofID  string   `json:"proof_id,omitempty"`
	Source   string   `json:"source,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Uses     []string `json:"uses,omitempty"`
}

func FromCheckedProgram(checked *semantics.CheckedProgram) (*Program, error) {
	return FromCheckedProgramIncremental(checked, nil, nil)
}

// FromCheckedProgramIncremental reuses immutable PLIR functions only for
// modules whose source and public dependency contracts were verified unchanged
// by the caller. Changed functions use the exact full-build builder below.
func FromCheckedProgramIncremental(
	checked *semantics.CheckedProgram,
	previous *Program,
	changedModules map[string]bool,
) (*Program, error) {
	if checked == nil {
		return nil, fmt.Errorf("plir: missing checked program")
	}
	out := &Program{
		Schema:        PLIRSchemaV3,
		MemoryCallABI: callabi.MemoryCallABIContractDigestV3,
		Funcs:         make([]Function, 0, len(checked.Funcs)),
	}
	if previous != nil && (previous.Schema != PLIRSchemaV3 ||
		previous.MemoryCallABI != callabi.MemoryCallABIContractDigestV3) {
		return nil, fmt.Errorf(
			"plir: stale incremental program schema/Memory CallABI; rebuild with %s",
			PLIRSchemaV3,
		)
	}
	context, err := newCanonicalBuilderContextV1(checked)
	if err != nil {
		return nil, err
	}
	out.ReleaseABI = context.releaseABI
	out.ReleaseDescriptorPool = context.releasePool
	out.ActorSendableRegistry = context.actorRegistry
	previousByName := make(map[string]Function)
	if previous != nil {
		for _, fn := range previous.Funcs {
			previousByName[fn.Name] = fn
		}
	}
	for _, fn := range checked.Funcs {
		loopCandidate, checkedLoopCandidate :=
			semantics.CheckedLoopCurrentOwnerCandidateV1(fn, checked.Types)
		if previous != nil && !changedModules[fn.Module] && !checkedLoopCandidate {
			cached, ok := previousByName[fn.Name]
			if !ok || cached.Module != fn.Module {
				return nil, fmt.Errorf(
					"plir: verified unchanged module %q is missing cached function %q",
					fn.Module, fn.Name,
				)
			}
			if len(cached.LoopCurrentOwnerPhisV1) != 0 {
				return nil, fmt.Errorf("plir: cached function %q has a stale loop-current row", fn.Name)
			}
			out.Funcs = append(out.Funcs, cached)
			continue
		}
		plirFn, err := context.buildFunctionV1(fn, loopCandidate, checkedLoopCandidate)
		if err != nil {
			return nil, err
		}
		out.Funcs = append(out.Funcs, plirFn)
	}
	if _, err := CheckedLoopCurrentOwnerPhisV1(out); err != nil {
		return nil, err
	}
	propagateReleaseOptimizationInvalidation(out)
	if _, err := CheckedCollectionFieldCleanupLayoutsV1(checked, out); err != nil {
		return nil, err
	}
	return out, nil
}

type canonicalBuilderContextV1 struct {
	checked             *semantics.CheckedProgram
	releaseABI          string
	releasePool         ReleaseDescriptorPoolV1
	actorRegistry       semantics.ActorSendableRegistryV1
	callBoundaryProofs  map[string]corerangeproof.CallBoundaryLenProof
	helperSummaryProofs map[string]corerangeproof.HelperSummaryProof
	helperOffsetProofs  map[string]corerangeproof.HelperOffsetProof
	ownedCtorCallsV12   map[string]ownedCtorCallProofV12
}

// The normal build and source replay use one canonical metadata setup.
// Shared checked source is read-only; each function owns its builder state.
func newCanonicalBuilderContextV1(
	checked *semantics.CheckedProgram,
) (*canonicalBuilderContextV1, error) {
	if checked == nil {
		return nil, fmt.Errorf("plir: missing checked program")
	}
	context := &canonicalBuilderContextV1{checked: checked}
	if checked.ReleaseABI != "" {
		if checked.ReleaseABI != releasecontract.ReleaseABIV1 {
			return nil, fmt.Errorf(
				"plir: release ABI %q, want %q",
				checked.ReleaseABI,
				releasecontract.ReleaseABIV1,
			)
		}
		pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
			checked.ReleaseDescriptors,
		)
		if err != nil {
			return nil, fmt.Errorf("plir: release descriptor pool: %w", err)
		}
		context.releaseABI = checked.ReleaseABI
		context.releasePool = pool
	}
	if checked.ActorSendableRegistry.Schema != "" {
		if err := semantics.ValidateActorSendableRegistryV1(
			checked.ActorSendableRegistry,
		); err != nil {
			return nil, fmt.Errorf("plir: Actor Sendable registry: %w", err)
		}
		if context.releasePool.Schema == "" ||
			checked.ActorSendableRegistry.ReleasePoolDigest !=
				context.releasePool.Digest {
			return nil, fmt.Errorf(
				"plir: Actor Sendable registry release pool binding mismatch",
			)
		}
		context.actorRegistry = semantics.CloneActorSendableRegistryV1(
			checked.ActorSendableRegistry,
		)
	}
	context.callBoundaryProofs = corerangeproof.CollectCallBoundaryLenProofs(checked)
	context.helperSummaryProofs = corerangeproof.CollectHelperSummaryProofs(checked)
	context.helperOffsetProofs = corerangeproof.CollectHelperOffsetProofs(checked)
	context.ownedCtorCallsV12 =
		collectInstantiatedOwnedConstructorCallsV12(checked)
	return context, nil
}

func (c *canonicalBuilderContextV1) buildFunctionV1(
	fn semantics.CheckedFunc,
	loopCandidate semantics.LoopCurrentOwnerCandidateV1,
	checkedLoopCandidate bool,
) (Function, error) {
	fn = semantics.BorrowArgTemporaryStorageV2(fn)
	l := &builder{
		fn:                      fn,
		funcs:                   c.checked.FuncSigs,
		globals:                 c.checked.GlobalsByModule[fn.Module],
		types:                   c.checked.Types,
		values:                  map[string]Value{},
		valueSeq:                0,
		factSeq:                 0,
		opSeq:                   0,
		blockIndex:              map[string]int{},
		zeroLocals:              map[string]bool{},
		constIntLocals:          map[string]int64{},
		lenBoundLocals:          map[string]string{},
		externalLocals:          map[string]bool{},
		invalidLocals:           map[string]bool{},
		rawExposedRoots:         map[string]bool{},
		noAliasInvalidatedRoots: map[string]string{},
		islandTokens:            map[string]islandTokenState{},
		rawPointerRoots:         map[string]string{},
		rawPointerBytes:         map[string]int64{},
		rawPointerOffsets:       map[string]int64{},
		rawOwnerBytes:           map[string]int64{},
		callBoundaryLenProof:    c.callBoundaryProofs[fn.Name],
		helperSummaryProof:      c.helperSummaryProofs[fn.Name],
		helperOffsetProof:       c.helperOffsetProofs[fn.Name],
		stableIndexProofs:       corerangeproof.CollectStableIndexProofs(fn, c.checked.Types),
		activeProof:             nil,
		releasePool:             c.releasePool,
		releaseBindingByValue:   map[string]string{},
		releaseLeafByValue:      map[string]string{},
		releaseBindingByID:      map[string]ReleaseBindingV1{},
		releaseBirthByOwner:     map[string][]string{},
		releaseExpectedByValue:  map[string]string{},
		ownedCtorCallsV12:       c.ownedCtorCallsV12,
	}
	if fn.ExplicitMemoryRuntimeV2 {
		shape, ok := semantics.NominalOptionalCollectionSourceV4(
			fn.Decl, l.types, fn.Module, fn.Imports,
		)
		if ok {
			l.nominalOptionalV4 = shape
		}
	}
	l.closedMemoryRawReleaseV1 =
		semantics.CheckedFunctionHasClosedMemoryRawReleaseLifecycleV1(
			fn,
			c.checked.FuncSigs,
			c.checked.Types,
		)
	if err := l.build(); err != nil {
		return Function{}, err
	}
	plirFn, err := l.function()
	if err != nil {
		return Function{}, err
	}
	if checkedLoopCandidate {
		initialSource, _, _, checkedInitial :=
			loopCurrentIslandNewFactV1(loopCandidate.Initial.Value)
		if len(plirFn.LoopCurrentOwnerPhisV1) != 1 ||
			!checkedInitial ||
			plirFn.LoopCurrentOwnerPhisV1[0].WhileSource != sourceString(loopCandidate.While.At) ||
			plirFn.LoopCurrentOwnerPhisV1[0].InitialSource != initialSource ||
			plirFn.LoopCurrentOwnerPhisV1[0].RootName != loopCandidate.RootName ||
			plirFn.LoopCurrentOwnerPhisV1[0].RootType != loopCandidate.RootType {
			return Function{}, fmt.Errorf(
				"plir: checked loop-current source %q lacks its exact phi row",
				fn.Name,
			)
		}
	} else if len(plirFn.LoopCurrentOwnerPhisV1) != 0 {
		return Function{}, fmt.Errorf("plir: unproved loop-current phi row in %q", fn.Name)
	}
	return plirFn, nil
}

func propagateReleaseOptimizationInvalidation(prog *Program) {
	if prog == nil || len(prog.Funcs) == 0 {
		return
	}
	known := make(map[string]struct{}, len(prog.Funcs))
	releases := make(map[string]bool, len(prog.Funcs))
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		known[fn.Name] = struct{}{}
		for position := range fn.Ops {
			if fn.Ops[position].Kind == OpRelease {
				releases[fn.Name] = true
				break
			}
		}
	}
	changed := true
	for changed {
		changed = false
		for i := range prog.Funcs {
			fn := &prog.Funcs[i]
			if releases[fn.Name] {
				continue
			}
			for position := range fn.Ops {
				op := &fn.Ops[position]
				if op.Kind != OpCall {
					continue
				}
				if op.CallDispatch == CallDispatchIndirect ||
					op.CallDispatch == CallDispatchExternal {
					releases[fn.Name] = true
					changed = true
					break
				}
				target := op.CallTarget
				if target == "" {
					target = operationCallTarget(op.Note)
				}
				_, targetKnown := known[target]
				if !targetKnown || releases[target] {
					releases[fn.Name] = true
					changed = true
					break
				}
			}
		}
	}
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		if !releases[fn.Name] {
			continue
		}
		facts := fn.Facts[:0]
		for _, fact := range fn.Facts {
			if fact.Kind == FactPureCall || fact.Kind == FactNoMemWrite {
				continue
			}
			facts = append(facts, fact)
		}
		fn.Facts = facts
	}
}

func operationCallTarget(note string) string {
	fields := strings.Fields(note)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

type builder struct {
	nominalOptionalV4            semantics.NominalOptionalCollectionV4
	fn                           semantics.CheckedFunc
	funcs                        map[string]semantics.FuncSig
	globals                      map[string]semantics.GlobalInfo
	types                        map[string]*semantics.TypeInfo
	values                       map[string]Value
	valueSeq                     int
	factSeq                      int
	opSeq                        int
	blockSeq                     int
	blockIndex                   map[string]int
	current                      string
	ops                          []Operation
	facts                        []Fact
	blocks                       []BasicBlock
	proofGuards                  []ProofGuard
	proofUses                    []ProofUse
	proofTerms                   []ProofTerm
	rangeFacts                   []RangeFact
	activeProof                  []rangeProof
	zeroLocals                   map[string]bool
	constIntLocals               map[string]int64
	lenBoundLocals               map[string]string
	externalLocals               map[string]bool
	invalidLocals                map[string]bool
	rawExposedRoots              map[string]bool
	noAliasInvalidatedRoots      map[string]string
	islandTokens                 map[string]islandTokenState
	rawPointerRoots              map[string]string
	rawPointerBytes              map[string]int64
	rawPointerOffsets            map[string]int64
	rawOwnerBytes                map[string]int64
	callBoundaryLenProof         corerangeproof.CallBoundaryLenProof
	helperSummaryProof           corerangeproof.HelperSummaryProof
	helperOffsetProof            corerangeproof.HelperOffsetProof
	stableIndexProofs            corerangeproof.StableIndexProofs
	releasePool                  ReleaseDescriptorPoolV1
	releaseBindings              []ReleaseBindingV1
	guardedViewPatternAliasesV3  []GuardedViewPatternAliasV3
	loopCurrentOwnerPhiV1        *LoopCurrentOwnerPhiV1
	guardedViewIfLetV3           *guardedViewIfLetContextV3
	guardedViewDefinitionsV3     map[string]string
	releaseBindingByValue        map[string]string
	releaseLeafByValue           map[string]string
	releaseBindingByID           map[string]ReleaseBindingV1
	releaseBirthByOwner          map[string][]string
	releaseExpectedByValue       map[string]string
	releaseErr                   error
	releaseCleanupPoints         map[frontend.Stmt]releaseCleanupPointV1
	releaseArmCleanupPoints      map[frontend.Stmt][]releaseCleanupPointV1
	releaseStatementBindings     map[frontend.Stmt][]string
	conditionalDeferredSourcesV1 map[string]conditionalDeferredRegistrationV1
	deferredReleaseFramesV2      []deferredReleaseFrameV2
	deferredReleaseOpsV2         map[string]bool
	collectionTakeExprs          map[*frontend.IndexExpr]bool
	callABIErr                   error
	closedMemoryRawReleaseV1     bool
	ownedCtorCallsV12            map[string]ownedCtorCallProofV12

	consumeArgPendingV2       []string
	consumeArgErrorCleanupsV2 []CleanupAction
	borrowArgCleanupsV2       []CleanupAction
}

type islandTokenState struct {
	IslandID string
	Epoch    int
	BaseID   string
}

func (b *builder) bindOperationMemoryCallABI(op *Operation) {
	if b == nil || op == nil || op.Kind != OpCall || b.callABIErr != nil {
		return
	}
	target := op.CallTarget
	if target == "" {
		target = operationCallTarget(op.Note)
	}
	sig, ok := b.funcs[target]
	if !ok {
		contractDigest, requiresMemDomain, requiresPrivacyContext, found, err :=
			b.callableTypeCallABIContractDigest(target)
		if err != nil {
			b.callABIErr = err
			return
		}
		if !found || !requiresMemDomain && !requiresPrivacyContext {
			return
		}
		b.bindOperationCallABIDigest(
			op,
			contractDigest,
			requiresMemDomain,
			requiresPrivacyContext,
		)
		return
	}
	if b.fn.ThrowsType != "" && op.CallDispatch == CallDispatchDirect {
		op.CallNoUnwind = sig.ThrowsType == "" && !sig.Async
	}
	requiresMemDomain := funcSigRequiresMemoryDomain(sig)
	requiresPrivacyContext := funcSigRequiresPrivacyContext(sig)
	if !requiresMemDomain && !requiresPrivacyContext {
		return
	}
	contract, err := semantics.ProjectFunctionContractV1(target, sig)
	if err != nil {
		b.callABIErr = fmt.Errorf(
			"plir: call target %q semantic contract: %w",
			target,
			err,
		)
		return
	}
	op.CallTarget = target
	b.bindOperationCallABIDigest(
		op,
		contract.Digest,
		requiresMemDomain,
		requiresPrivacyContext,
	)
}

func (b *builder) bindOperationCallABIDigest(
	op *Operation,
	contractDigest string,
	requiresMemDomain bool,
	requiresPrivacyContext bool,
) {
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: contractDigest,
			RequiresMemDomain:      requiresMemDomain,
			RequiresPrivacyContext: requiresPrivacyContext,
		},
	)
	if err != nil {
		b.callABIErr = fmt.Errorf(
			"plir: call target %q logical CallABI: %w",
			op.CallTarget,
			err,
		)
		return
	}
	if op.CallDispatch == "" {
		op.CallDispatch = CallDispatchDirect
	}
	op.CallContractDigest = contractDigest
	op.RequiresMemDomain = requiresMemDomain
	if requiresMemDomain {
		op.MemoryCallABIContract = callabi.MemoryCallABIContractDigestV3
	}
	op.RequiresPrivacyContext = requiresPrivacyContext
	if requiresPrivacyContext {
		op.PrivacyCallABIContract = callabi.PrivacyCallABIContractDigestV1
	}
	op.LogicalCallABIDigest = logicalDigest
}

func (b *builder) callableTypeCallABIContractDigest(
	name string,
) (string, bool, bool, bool, error) {
	if b == nil || name == "" {
		return "", false, false, false, nil
	}
	if local, ok := b.fn.Locals[name]; ok {
		requiresMemDomain := effectsRequireMemoryDomain(local.FunctionEffects)
		requiresPrivacyContext := effectsRequirePrivacyContext(local.FunctionEffects)
		if !local.FunctionTypeValue && local.FunctionValue == "" {
			return "", false, false, false, nil
		}
		digest, err := callabi.DeriveCallableTypeContractDigestV3(
			callabi.CallableTypeContractRequestV3{
				ParamTypes:      local.FunctionParamTypes,
				ParamOwnership:  local.FunctionParamOwnership,
				ReturnType:      local.FunctionReturnType,
				ReturnOwnership: local.FunctionReturnOwnership,
				ThrowsType:      local.FunctionThrowsType,
				Effects:         local.FunctionEffects,
			},
		)
		if err != nil {
			return "", false, false, true, fmt.Errorf(
				"plir: indirect callable %q CallABI contract: %w",
				name,
				err,
			)
		}
		return digest, requiresMemDomain, requiresPrivacyContext, true, nil
	}
	if global, ok := b.globals[name]; ok {
		requiresMemDomain := effectsRequireMemoryDomain(global.FunctionEffects)
		requiresPrivacyContext := effectsRequirePrivacyContext(global.FunctionEffects)
		if !global.FunctionTypeValue && global.FunctionValue == "" {
			return "", false, false, false, nil
		}
		digest, err := callabi.DeriveCallableTypeContractDigestV3(
			callabi.CallableTypeContractRequestV3{
				ParamTypes:      global.FunctionParamTypes,
				ParamOwnership:  global.FunctionParamOwnership,
				ReturnType:      global.FunctionReturnType,
				ReturnOwnership: global.FunctionReturnOwnership,
				ThrowsType:      global.FunctionThrowsType,
				Effects:         global.FunctionEffects,
			},
		)
		if err != nil {
			return "", false, false, true, fmt.Errorf(
				"plir: indirect global callable %q CallABI contract: %w",
				name,
				err,
			)
		}
		return digest, requiresMemDomain, requiresPrivacyContext, true, nil
	}
	return "", false, false, false, nil
}

func funcSigRequiresMemoryDomain(sig semantics.FuncSig) bool {
	return effectsRequireMemoryDomain(sig.Effects)
}

func funcSigRequiresPrivacyContext(sig semantics.FuncSig) bool {
	return effectsRequirePrivacyContext(sig.Effects)
}

func effectsRequireMemoryDomain(effects []string) bool {
	for _, effect := range effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

func effectsRequirePrivacyContext(effects []string) bool {
	for _, effect := range effects {
		if effect == "privacy" {
			return true
		}
	}
	return false
}

func (b *builder) build() error {
	b.current = b.newBlock("entry", b.fn.Decl.Pos, true)
	b.addEffectOptimizationFacts()
	localNames := make([]string, 0, len(b.fn.Locals))
	for name := range b.fn.Locals {
		localNames = append(localNames, name)
	}
	sort.Strings(localNames)
	for _, name := range localNames {
		info := b.fn.Locals[name]
		kind := ValueLocal
		prov := Provenance{Kind: ProvenanceStack, Root: "local:" + name}
		borrow := BorrowNone
		for _, param := range b.fn.Decl.Params {
			if param.Name != name {
				continue
			}
			kind = ValueParam
			prov = Provenance{Kind: ProvenanceParam, Root: "param:" + name}
			switch param.Ownership {
			case "inout":
				borrow = BorrowMut
			case "consume":
				borrow = BorrowMove
			default:
				borrow = BorrowImm
			}
			break
		}
		id := valueID(kind, name)
		value := Value{
			ID:         id,
			Kind:       kind,
			Type:       info.TypeName,
			Source:     sourceString(b.fn.Decl.Pos),
			Region:     "fn:" + b.fn.Name,
			Provenance: prov,
			Lifetime:   Lifetime{Birth: "entry", Death: "return", Owner: name},
			Borrow:     borrow,
			Mutable:    info.Mutable,
			Escape:     EscapeConservative,
		}
		b.addValue(value)
		if info.TypeName == "island" {
			b.rememberIslandToken(name, islandTokenState{
				IslandID: "island:" + name,
				Epoch:    1,
				BaseID:   "token:" + name,
			})
		}
		if isMemoryBackedType(info.TypeName) {
			b.addFact(
				Fact{
					Kind:    FactProvenanceKnown,
					ValueID: id,
					Reason:  "checked parameter/local memory value",
				},
			)
			b.addFact(
				Fact{
					Kind:    FactRegionAlive,
					ValueID: id,
					Region:  value.Region,
					Reason:  "function region is alive",
				},
			)
			if kind == ValueParam {
				b.addFact(
					Fact{
						Kind:    FactLenStable,
						ValueID: id,
						Reason:  "safe code cannot mutate slice/string metadata",
					},
				)
			}
			if borrow == BorrowImm {
				b.addFact(Fact{Kind: FactBorrowedImm, ValueID: id})
			}
			if borrow == BorrowMut {
				b.addFact(Fact{Kind: FactBorrowedMut, ValueID: id})
			}
		}
	}
	if err := b.initializeParamReleaseBindings(); err != nil {
		return err
	}
	b.walkBlockInLoop(b.fn.Decl.Body, nil)
	if b.closedMemoryRawReleaseV1 && b.hasMaterializedReleaseLifecycle() &&
		b.releaseLifecycleHasControlFlow() {
		b.addControlFlowBoundary(
			b.fn.Decl.Pos,
			memoryRawReleaseLifecycleAuthorityV1,
		)
	}
	if b.releaseErr != nil {
		return b.releaseErr
	}
	if b.callABIErr != nil {
		return b.callABIErr
	}
	b.addExclusiveInoutNoAliasFacts()
	b.markExit(b.current)
	return nil
}

func (b *builder) addExclusiveInoutNoAliasFacts() {
	for _, param := range b.fn.Decl.Params {
		if param.Ownership != "inout" {
			continue
		}
		id := valueID(ValueParam, param.Name)
		value, ok := b.values[id]
		if !ok || !isMemoryBackedType(value.Type) {
			continue
		}
		if b.rawExposedRoots[param.Name] {
			continue
		}
		if b.noAliasInvalidatedRoots[param.Name] != "" {
			continue
		}
		if value.Kind != ValueParam || value.Borrow != BorrowMut ||
			value.Provenance.Kind != ProvenanceParam {
			continue
		}
		if value.Lifetime.Birth == "" || value.Lifetime.Death == "" ||
			value.Lifetime.Owner == "" {
			continue
		}
		if b.hasFactForValue(FactProvenanceUnknown, id) ||
			!b.hasFactForValue(FactBorrowedMut, id) ||
			!b.hasFactForValue(FactRegionAlive, id) {
			continue
		}
		if b.hasFactForValue(FactNoAlias, id) {
			continue
		}
		b.addFact(Fact{
			Kind:    FactNoAlias,
			ValueID: id,
			Region:  value.Region,
			Reason:  "inout parameter has exclusive mutable access for call duration",
			Uses: []string{
				"active_borrow_graph",
				"lifetime:return",
				"provenance:param",
			},
		})
	}
}

func (b *builder) addEffectOptimizationFacts() {
	facts := layoutopt.EffectFactsFromEnforcedEffectsOpt(
		b.fn.Effects,
		layoutopt.EffectFactOptions{
			TouchesMutableGlobals: b.fn.TouchesMutableGlobals,
			ReleasesMemory:        stmtListContainsDrop(b.fn.Decl.Body),
		},
	)
	for _, name := range facts {
		kind, ok := effectOptimizationFactKind(name)
		if !ok {
			continue
		}
		b.addFact(Fact{
			Kind:   kind,
			Source: sourceString(b.fn.Decl.Pos),
			Reason: "semantics checker enforced declared effects",
			Uses:   append([]string(nil), b.fn.Effects...),
		})
	}
}

func effectOptimizationFactKind(name string) (FactKind, bool) {
	switch name {
	case "pure_call":
		return FactPureCall, true
	case "no_heap_allocation":
		return FactNoHeapAllocation, true
	case "no_mem_write":
		return FactNoMemWrite, true
	case "no_actor_send":
		return FactNoActorSend, true
	case "no_unknown_escape":
		return FactNoUnknownEscape, true
	default:
		return 0, false
	}
}

func (b *builder) function() (Function, error) {
	var releaseUnsupported *ReleaseUnsupportedV1
	if sig, ok := b.funcs[b.fn.Name]; ok &&
		sig.ReleaseLifecycleUnsupported != "" {
		var err error
		switch sig.ReleaseLifecycleUnsupported {
		case ReleaseLifecycleUnsupportedControlFlowReasonV1:
			releaseUnsupported, err =
				NewReleaseLifecycleUnsupportedControlFlowV1()
		case ReleaseLifecycleUnsupportedAggregateTransferReasonV1:
			releaseUnsupported, err =
				NewReleaseLifecycleUnsupportedAggregateTransferV1()
		case ReleaseLifecycleUnsupportedCleanupFrameReasonV1:
			releaseUnsupported, err =
				NewReleaseLifecycleUnsupportedCleanupFrameV1()
		default:
			err = fmt.Errorf(
				"plir: unsupported release lifecycle reason %q",
				sig.ReleaseLifecycleUnsupported,
			)
		}
		if err != nil {
			return Function{}, err
		}
	} else if b.releaseLifecycleHasControlFlow() &&
		b.hasMaterializedReleaseLifecycle() &&
		!semantics.CheckedFunctionHasClosedMemoryRawReleaseLifecycleV1(
			b.fn,
			b.funcs,
			b.types,
		) &&
		!semantics.CheckedFunctionCanUseReleaseDataflowV1(b.fn, b.funcs, b.types) &&
		!semantics.CheckedFunctionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
			b.fn,
			b.funcs,
			b.types,
		) && !b.instantiatedOwnedConstructorControlFlowV12() &&
		!b.guardedStructMatchConsumeV15() &&
		// The escape carve-out is a default-lane proof; the canonical
		// lane decides aggregate escapes through the release dataflow.
		(b.fn.CanonicalAggregateReleaseV1 ||
			!semantics.CheckedFunctionHasCanonicalAggregateEscapeV1(
				b.fn,
				b.funcs,
				b.types,
			)) {
		return Function{}, fmt.Errorf(
			("plir: %s materialized control-flow release lifecycle lacks " +
				"semantic quarantine"),
			b.fn.Name,
		)
	}
	if releaseUnsupported != nil {
		b.clearNonLinearReleaseLifecycle()
	}
	values := make([]Value, 0, len(b.values))
	for _, value := range b.values {
		values = append(values, value)
	}
	sort.Slice(values, func(i, j int) bool { return values[i].ID < values[j].ID })
	summary, err := b.functionSummary()
	if err != nil {
		return Function{}, err
	}
	if releaseUnsupported != nil {
		if summary == nil || summary.ReleaseLifecycleUnsupported == "" {
			return Function{}, fmt.Errorf(
				("plir: %s release lifecycle quarantine is missing from the " +
					"authenticated semantic summary"),
				b.fn.Name,
			)
		}
		releaseUnsupported, err = BindReleaseLifecycleUnsupportedV1(
			releaseUnsupported,
			b.fn.Name,
			summary.ContractDigest,
		)
		if err != nil {
			return Function{}, err
		}
	}
	cleanupPlan := []CleanupAction(nil)
	if releaseUnsupported == nil {
		cleanupPlan = b.cleanupPlan()
		// checked predecessor selects the bare loop exit owner
		cleanupPlan, err = b.bindLiteralIslandLoopCleanupV2(cleanupPlan)
		if err != nil {
			return Function{}, err
		}
		cleanupPlan = b.appendIslandReplacementCleanupV2(cleanupPlan)
		cleanupPlan = b.appendIslandTryReplacementCleanupV2(cleanupPlan)
		cleanupPlan = b.appendConsumeArgTemporaryCleanupV2(cleanupPlan)
		cleanupPlan = b.appendBorrowArgTemporaryCleanupV2(cleanupPlan)
		// Bind each exceptional occurrence before cleanup splitting. Otherwise
		// unrelated try exits still share the planner's empty placement.
		if err := b.materializeTryErrorCleanupV1(cleanupPlan); err != nil {
			return Function{}, err
		}
		if err := b.materializeConditionalDeferredOwnedSlicesV1(cleanupPlan); err != nil {
			return Function{}, err
		}
	}
	cleanupDigest, err := CleanupPlanDigest(cleanupPlan)
	if err != nil {
		return Function{}, err
	}
	if err := b.materializeAsyncCleanupFramesV1(cleanupDigest); err != nil {
		return Function{}, err
	}
	if len(b.conditionalDeferredSourcesV1) != 0 {
		values = make([]Value, 0, len(b.values))
		for _, value := range b.values {
			values = append(values, value)
		}
		sort.Slice(values, func(i, j int) bool { return values[i].ID < values[j].ID })
	}
	guardedViewPatternAliasesV3 := b.finalizeGuardedViewPatternAliasesV3(releaseUnsupported)
	loopCurrentOwnerPhisV1 := []LoopCurrentOwnerPhiV1(nil)
	if b.loopCurrentOwnerPhiV1 != nil {
		row := CloneLoopCurrentOwnerPhiV1(*b.loopCurrentOwnerPhiV1)
		if !strings.HasPrefix(row.ExitCleanupSource, "return@") {
			return Function{}, fmt.Errorf("plir: loop-current exit cleanup source is missing")
		}
		returnSource := strings.TrimPrefix(row.ExitCleanupSource, "return@")
		for _, op := range b.ops {
			if op.Kind != OpReturn || op.Source != returnSource {
				continue
			}
			if row.ExitReturnOpID != "" {
				return Function{}, fmt.Errorf("plir: duplicate loop-current exit return")
			}
			row.ExitReturnOpID = op.ID
		}
		if row.ExitReturnOpID == "" {
			return Function{}, fmt.Errorf("plir: loop-current exit return is missing")
		}
		loopCurrentOwnerPhisV1 = []LoopCurrentOwnerPhiV1{row}
	}
	fn := Function{
		Name:                        b.fn.Name,
		Module:                      b.fn.Module,
		Summary:                     summary,
		ReleaseUnsupported:          releaseUnsupported,
		ReleaseBindings:             cloneReleaseBindings(b.releaseBindings),
		LoopCurrentOwnerPhisV1:      loopCurrentOwnerPhisV1,
		GuardedViewPatternAliasesV3: guardedViewPatternAliasesV3,
		CleanupPlan:                 cleanupPlan,
		CleanupDigest:               cleanupDigest,
		Values:                      values,
		Ops:                         b.ops,
		Facts:                       b.facts,
		Blocks:                      b.blocks,
		ProofGuards:                 b.proofGuards,
		ProofUses:                   b.proofUses,
		ProofTerms:                  b.proofTerms,
		RangeFacts:                  b.rangeFacts,
		ExplicitMemoryRuntimeV2:     b.fn.ExplicitMemoryRuntimeV2,
	}
	if err := b.bindIslandConsumedParamProofsV2(&fn); err != nil {
		return Function{}, err
	}
	if err := b.bindNominalOptionalRetirementV4(&fn); err != nil {
		return Function{}, err
	}
	if err := b.bindNominalOptionalMoveOutV4(&fn); err != nil {
		return Function{}, err
	}
	b.attachProofUses(&fn)
	fn.Dominators = DominatorRows(fn)
	return fn, nil
}

func (b *builder) hasMaterializedReleaseLifecycle() bool {
	if b == nil {
		return false
	}
	if len(b.releaseBindings) != 0 {
		return true
	}
	for _, op := range b.ops {
		if len(op.ReleaseUses) != 0 {
			return true
		}
	}
	return false
}

func (b *builder) clearNonLinearReleaseLifecycle() {
	if b == nil {
		return
	}
	b.releaseBindings = nil
	b.releaseBindingByValue = map[string]string{}
	b.releaseLeafByValue = map[string]string{}
	b.releaseBindingByID = map[string]ReleaseBindingV1{}
	b.releaseBirthByOwner = map[string][]string{}
	b.releaseExpectedByValue = map[string]string{}
	for index := range b.ops {
		b.ops[index].ReleaseUses = nil
	}
	for id, value := range b.values {
		if value.Kind == ValueOwnerToken || value.Kind == ValueDropState {
			delete(b.values, id)
		}
	}
}

func cloneReleaseBindings(
	bindings []releasecontract.ReleaseBindingV1,
) []releasecontract.ReleaseBindingV1 {
	if bindings == nil {
		return nil
	}
	out := make([]releasecontract.ReleaseBindingV1, len(bindings))
	for i := range bindings {
		out[i] = releasecontract.CanonicalReleaseBindingV1(bindings[i])
	}
	return out
}

func (b *builder) functionSummary() (*FunctionSummary, error) {
	if b == nil || b.funcs == nil {
		return nil, nil
	}
	sig, ok := b.funcs[b.fn.Name]
	if !ok {
		return nil, nil
	}
	summary, err := FunctionSummaryFromFuncSig(b.fn.Name, sig)
	if err != nil {
		return nil, fmt.Errorf("plir: function summary %q: %w", b.fn.Name, err)
	}
	return summary, nil
}
