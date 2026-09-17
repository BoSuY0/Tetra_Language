package plir

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/layoutopt"
	corerangeproof "tetra_language/compiler/internal/rangeproof"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const PLIRSchemaV2 = "tetra.plir.v2"

type ReleaseDescriptorPoolV1 = releasecontract.ReleaseDescriptorPoolV1
type ReleaseBindingV1 = releasecontract.ReleaseBindingV1
type ReleaseDescriptorRefV1 = releasecontract.ReleaseDescriptorRefV1
type ReleaseUnsupportedV1 = ReleaseLifecycleUnsupportedV1

type Program struct {
	Schema                string                  `json:"schema,omitempty"`
	ReleaseABI            string                  `json:"release_abi,omitempty"`
	ReleaseDescriptorPool ReleaseDescriptorPoolV1 `json:"release_descriptor_pool,omitempty"`
	Funcs                 []Function              `json:"funcs"`
}

type ResourceProvenanceSummary = map[string][]ResourceProvenance
type InoutSliceOwnerSummary = map[int]ResourceProvenanceSummary

type Function struct {
	Name               string                `json:"name"`
	Module             string                `json:"module,omitempty"`
	Summary            *FunctionSummary      `json:"summary,omitempty"`
	ReleaseUnsupported *ReleaseUnsupportedV1 `json:"release_lifecycle_unsupported,omitempty"`
	ReleaseBindings    []ReleaseBindingV1    `json:"release_bindings,omitempty"`
	CleanupPlan        []CleanupAction       `json:"cleanup_plan,omitempty"`
	CleanupDigest      string                `json:"cleanup_digest,omitempty"`
	Values             []Value               `json:"values,omitempty"`
	Ops                []Operation           `json:"ops,omitempty"`
	Facts              []Fact                `json:"facts,omitempty"`
	Blocks             []BasicBlock          `json:"blocks,omitempty"`
	Dominators         []DominatorRow        `json:"dominators,omitempty"`
	ProofGuards        []ProofGuard          `json:"proof_guards,omitempty"`
	ProofUses          []ProofUse            `json:"proof_uses,omitempty"`
	ProofTerms         []ProofTerm           `json:"proof_terms,omitempty"`
	RangeFacts         []RangeFact           `json:"range_facts,omitempty"`
}

type CleanupAction struct {
	Kind                  string                    `json:"kind"`
	OwnerPath             string                    `json:"owner_path,omitempty"`
	Source                string                    `json:"source"`
	Order                 int                       `json:"order"`
	ReleaseBindingID      string                    `json:"release_binding_id,omitempty"`
	ReleaseDescriptorID   string                    `json:"release_descriptor_id,omitempty"`
	GuardIDs              []string                  `json:"guard_ids,omitempty"`
	LeafPath              string                    `json:"leaf_path,omitempty"`
	AggregateFieldCleanup []AggregateRestoreStageV1 `json:"aggregate_field_cleanup,omitempty"`
}

type FunctionSummary struct {
	ContractSchema        string                        `json:"contract_schema,omitempty"`
	ContractDigest        string                        `json:"contract_digest,omitempty"`
	SemanticContract      *semantics.FunctionContractV1 `json:"semantic_contract,omitempty"`
	Generic               bool                          `json:"generic,omitempty"`
	GenericArity          int                           `json:"generic_arity,omitempty"`
	Public                bool                          `json:"public,omitempty"`
	Async                 bool                          `json:"async,omitempty"`
	ParamNames            []string                      `json:"param_names,omitempty"`
	ParamTypes            []string                      `json:"param_types,omitempty"`
	ParamOwnership        []string                      `json:"param_ownership,omitempty"`
	ReturnType            string                        `json:"return_type,omitempty"`
	ReturnOwnership       string                        `json:"return_ownership,omitempty"`
	ThrowsType            string                        `json:"throws_type,omitempty"`
	Effects               []string                      `json:"effects,omitempty"`
	TouchesMutableGlobals bool                          `json:"touches_mutable_globals,omitempty"`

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
	return functionSummaryFromSemanticContract(contract), nil
}

func functionSummaryFromSemanticContract(
	contract semantics.FunctionContractV1,
) *FunctionSummary {
	contractCopy := contract
	summary := &FunctionSummary{
		ContractSchema:      contract.Schema,
		ContractDigest:      contract.Digest,
		SemanticContract:    &contractCopy,
		Generic:             contract.Generic,
		GenericArity:        contract.GenericArity,
		Public:              contract.Public,
		Async:               contract.Async,
		ParamNames:          make([]string, 0, len(contract.Params)),
		ParamTypes:          make([]string, 0, len(contract.Params)),
		ParamOwnership:      make([]string, 0, len(contract.Params)),
		ReturnType:          contract.Result.Type,
		ReturnOwnership:     contract.Result.Ownership,
		ReturnRegionUnknown: contract.Result.RegionUnknown,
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
	return summary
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
	expected := functionSummaryFromSemanticContract(contract)
	actualProjection := *summary
	expectedProjection := *expected
	actualProjection.SemanticContract = nil
	expectedProjection.SemanticContract = nil
	actualJSON, err := json.Marshal(actualProjection)
	if err != nil {
		return fmt.Errorf(
			"function summary %q projection: %w",
			functionName,
			err,
		)
	}
	expectedJSON, err := json.Marshal(expectedProjection)
	if err != nil {
		return fmt.Errorf(
			"function summary %q semantic projection: %w",
			functionName,
			err,
		)
	}
	if string(actualJSON) != string(expectedJSON) {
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
	ID                   string                       `json:"id"`
	Kind                 OperationKind                `json:"kind"`
	Block                string                       `json:"block,omitempty"`
	Source               string                       `json:"source,omitempty"`
	Inputs               []string                     `json:"inputs,omitempty"`
	Outputs              []string                     `json:"outputs,omitempty"`
	CallDispatch         CallDispatch                 `json:"call_dispatch,omitempty"`
	CallTarget           string                       `json:"call_target,omitempty"`
	UnsafeClass          UnsafeClass                  `json:"unsafe_class,omitempty"`
	Note                 string                       `json:"note,omitempty"`
	ReleaseUses          []ReleaseUseV1               `json:"release_uses,omitempty"`
	CallOutcome          *CallOutcomeV1               `json:"call_outcome,omitempty"`
	RawMatch             *RawMatchV1                  `json:"raw_match,omitempty"`
	RawCall              *RawCallV3                   `json:"raw_call,omitempty"`
	RawBorrow            *RawBorrowV1                 `json:"raw_borrow,omitempty"`
	RawAccess            *RawAccessV1                 `json:"raw_access,omitempty"`
	AggregateTransfers   []ReleaseAggregateTransferV1 `json:"aggregate_release_transfers,omitempty"`
	AggregateConstructor []ReleaseAggregateTransferV1 `json:"aggregate_release_construction,omitempty"`
	AggregateOrigin      string                       `json:"aggregate_release_origin,omitempty"`
	AggregateViews       []AggregateViewFieldV1       `json:"aggregate_view_fields,omitempty"`
	InactiveInout        []InactiveInoutArgumentV1    `json:"inactive_inout_arguments,omitempty"`

	AggregateOverwriteOrigin string `json:"aggregate_overwrite_origin,omitempty"`

	AggregateFieldReplacement *AggregateFieldDeltaV1 `json:"aggregate_field_replacement,omitempty"`
	AggregateFieldRestore     *AggregateRestoreV1    `json:"aggregate_field_restore,omitempty"`
	AggregateFieldStage       *AggregateStageV1      `json:"aggregate_field_stage,omitempty"`
	AggregateStageDrop        *AggregateStageDropV1  `json:"aggregate_stage_drop,omitempty"`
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
	LeafPath     string         `json:"leaf_path,omitempty"`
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

// CallOutcomeV1 separates the exceptional edge from successful owner birth.
// A produce use on this call applies only to SuccessBlock. Argument consumes
// precede both edges. FailureBlock must end in authenticated try cleanup.
type CallOutcomeV1 struct {
	TrySource    string `json:"try_source"`
	SuccessBlock string `json:"success_block"`
	FailureBlock string `json:"failure_block"`
}

// RawMatchV1 consumes one raw.FreeResult input before either edge. Outputs
// are the returned raw.Allocation and raw.FreeError, published only on the
// rejected edge. Both case paths must terminate without a join.
type RawMatchV1 struct {
	FreedBlock    string `json:"freed_block"`
	RejectedBlock string `json:"rejected_block"`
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
	OpSliceWindow         OperationKind = "slice_window"
	OpUnsafe              OperationKind = "unsafe_boundary"
	OpScopeExit           OperationKind = "scope_exit"
	OpTryFailure          OperationKind = "try_failure"
	OpRawMatch            OperationKind = "raw_match"
	OpRawFreed            OperationKind = "raw_freed"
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
		Schema: PLIRSchemaV2,
		Funcs:  make([]Function, 0, len(checked.Funcs)),
	}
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
		out.ReleaseABI = checked.ReleaseABI
		out.ReleaseDescriptorPool = pool
	}
	callBoundaryProofs := corerangeproof.CollectHashLookupCallBoundaryLenProofs(checked)
	helperSummaryProofs := corerangeproof.CollectHelperSummaryProofs(checked)
	helperOffsetProofs := corerangeproof.CollectHelperOffsetProofs(checked)
	previousByName := make(map[string]Function)
	if previous != nil {
		for _, fn := range previous.Funcs {
			previousByName[fn.Name] = fn
		}
	}
	for _, fn := range checked.Funcs {
		if previous != nil && !changedModules[fn.Module] {
			cached, ok := previousByName[fn.Name]
			if !ok || cached.Module != fn.Module {
				return nil, fmt.Errorf("plir: verified unchanged module %q is missing cached function %q", fn.Module, fn.Name)
			}
			out.Funcs = append(out.Funcs, cached)
			continue
		}
		l := &builder{
			fn:                      fn,
			funcs:                   checked.FuncSigs,
			globals:                 checked.GlobalsByModule[fn.Module],
			types:                   checked.Types,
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
			callBoundaryLenProof:    callBoundaryProofs[fn.Name],
			helperSummaryProof:      helperSummaryProofs[fn.Name],
			helperOffsetProof:       helperOffsetProofs[fn.Name],
			activeProof:             nil,
			releasePool:             out.ReleaseDescriptorPool,
			releaseBindingByValue:   map[string]string{},
			releaseBindingByID:      map[string]ReleaseBindingV1{},
			releaseBirthByOwner:     map[string][]string{},
			releaseExpectedByValue:  map[string]string{},
		}
		if err := l.build(); err != nil {
			return nil, err
		}
		plirFn, err := l.function()
		if err != nil {
			return nil, err
		}
		out.Funcs = append(out.Funcs, plirFn)
	}
	propagateReleaseOptimizationInvalidation(out)
	return out, nil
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
		for _, op := range fn.Ops {
			if op.Kind == OpRelease {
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
			for _, op := range fn.Ops {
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
	rawBorrowScopes            []string
	rawBorrowValues            map[string]RawBorrowV1
	fn                         semantics.CheckedFunc
	funcs                      map[string]semantics.FuncSig
	globals                    map[string]semantics.GlobalInfo
	types                      map[string]*semantics.TypeInfo
	values                     map[string]Value
	valueSeq                   int
	factSeq                    int
	opSeq                      int
	blockSeq                   int
	blockIndex                 map[string]int
	current                    string
	ops                        []Operation
	facts                      []Fact
	blocks                     []BasicBlock
	proofGuards                []ProofGuard
	proofUses                  []ProofUse
	proofTerms                 []ProofTerm
	rangeFacts                 []RangeFact
	activeProof                []rangeProof
	zeroLocals                 map[string]bool
	constIntLocals             map[string]int64
	lenBoundLocals             map[string]string
	externalLocals             map[string]bool
	invalidLocals              map[string]bool
	rawExposedRoots            map[string]bool
	noAliasInvalidatedRoots    map[string]string
	islandTokens               map[string]islandTokenState
	rawPointerRoots            map[string]string
	rawPointerBytes            map[string]int64
	rawPointerOffsets          map[string]int64
	callBoundaryLenProof       corerangeproof.CallBoundaryLenProof
	helperSummaryProof         corerangeproof.HelperSummaryProof
	helperOffsetProof          corerangeproof.HelperOffsetProof
	releasePool                ReleaseDescriptorPoolV1
	releaseBindings            []ReleaseBindingV1
	releaseBindingByValue      map[string]string
	releaseBindingByID         map[string]ReleaseBindingV1
	releaseBirthByOwner        map[string][]string
	releaseExpectedByValue     map[string]string
	releaseErr                 error
	aggregateReleaseCandidates map[string]aggregateReleaseCandidateV1
	aggregateFieldStages       map[string]map[string]AggregateRestoreStageV1
}

type islandTokenState struct {
	IslandID string
	Epoch    int
	BaseID   string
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
	for _, stmt := range b.fn.Decl.Body {
		b.walkStmt(stmt)
	}
	if b.releaseErr != nil {
		return b.releaseErr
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
		!b.hasCanonicalLoopLocalAllocationDropLifecycle() &&
		!b.hasCanonicalAllocationEarlyReturnV1() && !b.hasCanonicalRawTryReleaseV1() {
		if b.releaseErr != nil {
			return Function{}, b.releaseErr
		}
		return Function{}, fmt.Errorf(
			("plir: %s materialized control-flow release lifecycle lacks " +
				"semantic quarantine"),
			b.fn.Name,
		)
	}
	if releaseUnsupported != nil {
		b.clearNonLinearReleaseLifecycle()
	} else if err := b.verifyLocalAggregateCleanupBindingsV1(); err != nil {
		return Function{}, err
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
		if b.releaseErr != nil {
			return Function{}, b.releaseErr
		}
	}
	cleanupDigest, err := CleanupPlanDigest(cleanupPlan)
	if err != nil {
		return Function{}, err
	}
	fn := Function{
		Name:               b.fn.Name,
		Module:             b.fn.Module,
		Summary:            summary,
		ReleaseUnsupported: releaseUnsupported,
		ReleaseBindings:    cloneReleaseBindings(b.releaseBindings),
		CleanupPlan:        cleanupPlan,
		CleanupDigest:      cleanupDigest,
		Values:             values,
		Ops:                b.ops,
		Facts:              b.facts,
		Blocks:             b.blocks,
		ProofGuards:        b.proofGuards,
		ProofUses:          b.proofUses,
		ProofTerms:         b.proofTerms,
		RangeFacts:         b.rangeFacts,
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

// hasCanonicalLoopLocalAllocationDropLifecycle recognizes the only non-linear
// lifecycle admitted without a semantic unsupported marker. A while header and
// its zero-iteration exit begin with no live owner. Each body traversal creates
// and drops every binding before its backedge, so the same empty state is the
// fixed point at the header.
func (b *builder) hasCanonicalLoopLocalAllocationDropLifecycle() bool {
	if b == nil || len(b.releaseBindings) == 0 {
		return false
	}
	blocks := make(map[string]BasicBlock, len(b.blocks))
	for _, block := range b.blocks {
		blocks[block.ID] = block
	}
	if len(blocks) != 4 {
		return false
	}
	entry := BasicBlock{}
	header := BasicBlock{}
	body := BasicBlock{}
	after := BasicBlock{}
	for _, block := range b.blocks {
		if block.Entry {
			if entry.ID != "" {
				return false
			}
			entry = block
		}
		switch block.Kind {
		case "while_header":
			header = block
		case "while_body":
			body = block
		case "while_after":
			after = block
		}
	}
	if entry.ID == "" || entry.Kind != "entry" || len(entry.Preds) != 0 ||
		header.ID == "" || body.ID == "" || after.ID == "" ||
		!sameUniquePLIRIDs(entry.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(header.Preds, []string{entry.ID, body.ID}) ||
		!sameUniquePLIRIDs(header.Succs, []string{body.ID, after.ID}) ||
		!sameUniquePLIRIDs(body.Preds, []string{header.ID}) ||
		!sameUniquePLIRIDs(body.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(after.Preds, []string{header.ID}) || len(after.Succs) != 0 {
		return false
	}
	uses := make(map[string][]Operation, len(b.releaseBindings))
	roles := make(map[string][]ReleaseUseV1, len(b.releaseBindings))
	for _, op := range b.ops {
		if op.Kind == OpForSlice || op.Kind == OpControlFlowBoundary {
			return false
		}
		if op.Kind == OpGuard {
			block, ok := blocks[op.Block]
			if !ok || block.Kind != "while_header" {
				return false
			}
		}
		for _, use := range op.ReleaseUses {
			uses[use.BindingID] = append(uses[use.BindingID], op)
			roles[use.BindingID] = append(roles[use.BindingID], use)
		}
	}
	for _, binding := range b.releaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			return false
		}
		bindingUses := uses[binding.ID]
		if len(bindingUses) != 2 || len(roles[binding.ID]) != 2 {
			return false
		}
		var bodyID string
		produces, drops := 0, 0
		for index, use := range roles[binding.ID] {
			op := bindingUses[index]
			block, ok := blocks[op.Block]
			if !ok || block.Kind != "while_body" || use.LeafPath != "" {
				return false
			}
			if bodyID == "" {
				bodyID = block.ID
			} else if bodyID != block.ID {
				return false
			}
			switch use.Role {
			case ReleaseUseProduce:
				produces++
			case ReleaseUseDrop:
				drops++
			default:
				return false
			}
		}
		if produces != 1 || drops != 1 || !canonicalWhileBodyBackedge(blocks, bodyID) {
			return false
		}
	}
	for _, binding := range b.releaseBindings {
		value := b.values[binding.ValueID]
		value.Escape = EscapeNoEscape
		value.Borrow = BorrowNone
		b.values[binding.ValueID] = value
	}
	return true
}

func canonicalWhileBodyBackedge(blocks map[string]BasicBlock, bodyID string) bool {
	body, ok := blocks[bodyID]
	if !ok || len(body.Succs) != 1 {
		return false
	}
	header, ok := blocks[body.Succs[0]]
	if !ok || header.Kind != "while_header" ||
		!containsPLIRBlockID(header.Succs, bodyID) || len(header.Succs) != 2 ||
		!containsPLIRBlockID(header.Preds, bodyID) {
		return false
	}
	for _, successor := range header.Succs {
		if successor == bodyID {
			continue
		}
		after, ok := blocks[successor]
		if !ok || after.Kind != "while_after" ||
			!containsPLIRBlockID(after.Preds, header.ID) {
			return false
		}
	}
	return true
}

func containsPLIRBlockID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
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
	b.releaseBindingByID = map[string]ReleaseBindingV1{}
	b.releaseBirthByOwner = map[string][]string{}
	b.releaseExpectedByValue = map[string]string{}
	for index := range b.ops {
		b.ops[index].ReleaseUses = nil
		b.ops[index].AggregateTransfers = nil
		b.ops[index].AggregateConstructor = nil
		b.ops[index].AggregateViews = nil
		b.ops[index].InactiveInout = nil
		b.ops[index].AggregateOrigin = ""
		b.ops[index].AggregateOverwriteOrigin = ""
		b.ops[index].AggregateFieldReplacement = nil
		b.ops[index].AggregateFieldRestore = nil
		b.ops[index].AggregateFieldStage = nil
		b.ops[index].AggregateStageDrop = nil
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
