package ir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/debuginfo"
)

type IRProgram struct {
	Funcs     []IRFunc
	MainIndex int
	MainName  string
}

// RejectSynchronousAsyncFallbackV1 prevents a target backend from treating an
// authenticated suspend point as an ordinary direct call. A backend can stop
// calling this guard only after it has an activated native suspend/resume
// adapter for the exact target ABI.
func RejectSynchronousAsyncFallbackV1(target string, fn IRFunc) error {
	for _, instr := range fn.Instrs {
		if !instr.HasAsyncSuspendPoint {
			continue
		}
		return fmt.Errorf(
			("ASYNCV1001 target %q has no authenticated suspend/resume adapter " +
				"for async call %q in function %q; synchronous await lowering is forbidden"),
			target,
			instr.Name,
			fn.Name,
		)
	}
	return nil
}

type IRFunc struct {
	Name                    string
	Debug                   *debuginfo.Source         `json:"-"`
	Driver                  frontend.DriverAttributes `json:",omitzero"`
	ExportName              string
	ExportABI               *CCallABI `json:",omitempty"`
	CExportTarget           string    `json:",omitempty"`
	ParamSlots              int
	LocalSlots              int
	ReturnSlots             int
	ContractDigest          string
	RequiresContractDigest  bool
	CallABIDigest           string
	RequiresCallABIDigest   bool
	LogicalCallABIDigest    string
	RequiresMemDomain       bool
	MemoryDomainLocal       int
	AllocatorAuthorityLocal int
	RequiresPrivacyContext  bool   `json:",omitempty"`
	PrivacyContextBaseLocal int    `json:",omitempty"`
	PrivacyContextDigest    string `json:",omitempty"`
	SourceValueBaseLocal    int
	ParamScalarKinds        []IRScalarKindV1
	LocalScalarKinds        []IRScalarKindV1
	ReturnScalarKinds       []IRScalarKindV1
	// NoAliasSliceParams identifies the base slots of verified exclusive
	// inout slice parameters. The length is in the next slot.
	NoAliasSliceParams []int `json:",omitempty"`
	OwnedParams        []IROwnedParam
	Policy             IRPolicy
	Instrs             []IRInstr

	// NativeIslandCapabilityV2 selects the canonical Linux x64 capability lane.
	// Legacy pointer-shaped Island IR must never use the native consumer.
	NativeIslandCapabilityV2 bool
	// ExplicitMemoryRuntimeV2 carries the checked selection, independently of
	// native capability authority. Auto never selects successor emissions.
	ExplicitMemoryRuntimeV2 bool `json:",omitempty"`
}

type IRScalarKindV1 uint8

// RawSliceInputSlots distinguishes an unsafe typed pointer view from a
// Memory view, which also consumes a capability operand.
func (instr IRInstr) RawSliceInputSlots() int {
	if instr.ArgSlots == 2 {
		return 2
	}
	return 3
}

const (
	IRScalarI32V1 IRScalarKindV1 = iota
	IRScalarI64V1
	IRScalarU32V1
)

type IROwnedParam struct {
	Local           int
	LayoutID        string
	OwnershipDomain IROwnershipDomain
	ReleaseKind     IRReleaseKind
	ReleaseBinding  IRReleaseBindingRefV1
	OwnerTokenLocal int
	HasOwnerToken   bool
	// A guarded entry is only a possible owner. The checked root and each
	// discriminator must agree before its payload can be read or released.
	GuardedRootLocal      int
	GuardedRootDescriptor string
	GuardedParamIndex     int
	Guards                []IRIslandResultGuardV2
}

// IRGuardedConsumeTransportV2 identifies the checked aggregate root whose
// physical slots are passed to one consumed guarded parameter. The verifier
// must still prove each loaded call operand came from this root.
type IRGuardedConsumeTransportV2 struct {
	CallIndex       int
	ParamIndex      int
	SourceRootName  string
	SourceRootType  string
	SourceRootLocal int
	SourceLoadIndex int
	RootSlots       int
	ArgRootSlot     int
	RootDescriptor  string
	Tokens          []IRGuardedConsumeTokenV2
}

type IRGuardedConsumeTokenV2 struct {
	Slot        int
	SourceLocal int
	Zero        bool
	BindingID   string
}

type IRReleaseBindingRefV1 struct {
	BindingID     string
	BindingDigest string
	DescriptorID  string
	LeafPath      string
}

// IRIslandResultPlanV2 authenticates one capability in a result value.
// Slot is a physical IR result slot; Island values have no heap token sidecar.
type IRIslandResultPlanV2 struct {
	Slot int
	Plan IRReleasePlanRefV1
	// A nonzero StatusSlot names the final physical throwing-result slot.
	// This capability exists only when that slot is zero.
	StatusSlot int `json:",omitempty"`
	// Guards describe the checked sum cases in which this capability exists.
	// They do not replace the release plan or a conditional lifetime proof.
	Guards []IRIslandResultGuardV2 `json:",omitempty"`
}

type IRReleasePlanRefV1 struct {
	PlanID           string
	PlanDigest       string
	ActionID         string
	ActionSource     string
	Role             string
	BindingID        string
	BindingDigest    string
	DescriptorID     string
	DescriptorAction string
	EarlyReleaseSafe bool
}

type IRPolicy struct {
	HasBudget    bool
	Budget       int32
	BudgetLocal  int
	HasConsent   bool
	ConsentLocal int
	FailLabel    int
}

type IRInstrKind int

const (
	IRWrite IRInstrKind = iota
	IRStrLit
	IRConstI32
	IRLoadLocal
	IRStoreLocal
	IRLoadGlobal
	IRStoreGlobal
	IRAddI32
	IRSubI32
	IRNegI32
	IRCmpEqI32
	IRCmpLtI32
	IRMulI32
	IRDivI32
	IRModI32
	IRCmpGtI32
	IRCmpGeI32
	IRCmpLeI32
	IRCmpNeI32
	IRCall
	IRLabel
	IRJmp
	IRJmpIfZero
	IRReturn
	IRAllocBytes
	IRMakeSliceU8
	IRMakeSliceU16
	IRMakeSliceI32
	IRStackSliceU8
	IRStackSliceU16
	IRStackSliceI32
	IRRegionEnter
	IRRegionMakeSliceU8
	IRRegionMakeSliceU16
	IRRegionMakeSliceI32
	IRRegionReset
	IRRawSliceFromParts
	IRSliceWindow
	IRSlicePrefix
	IRSliceSuffix
	IRIndexLoadI32
	IRIndexLoadI32Unchecked
	IRIndexStoreI32
	IRIndexLoadU8
	IRIndexLoadU8Unchecked
	IRIndexStoreU8
	IRIndexLoadU16
	IRIndexLoadU16Unchecked
	IRIndexStoreU16
	// Canonical linux-x64 collection element operations. These instructions
	// carry a checked physical record layout and never appear on the default
	// lane.
	IRCollectionMakeV1
	IRCollectionLoadV1
	IRCollectionTakeV1
	IRCollectionPutV1
	// Islands memory model
	IRIslandNew
	IRIslandMakeSliceU8
	IRIslandMakeSliceU16
	IRIslandMakeSliceI32
	IRIslandFree
	IRIslandReset
	// Owned-value destruction model
	IRDropOwned
	IRReleaseAllocation
	// Capabilities + MMIO
	IRCapIO
	IRCapMem
	IRMemReadI32
	IRMemWriteI32
	IRMemReadU8
	IRMemWriteU8
	IRMemReadPtr
	IRMemWritePtr
	IRMemWriteArchPtr
	IRMemReadI32Offset
	IRMemWriteI32Offset
	IRMemReadU8Offset
	IRMemWriteU8Offset
	IRMemReadPtrOffset
	IRMemWritePtrOffset
	IRMemWriteArchPtrOffset
	IRPtrAdd
	IRMmioReadI32
	IRMmioWriteI32
	IRSymAddr
	IRCtxSwitch
	IRShadowStackToken
	IRAtomicLoadPtr
	IRAtomicStorePtr
	IRAtomicExchangePtr
	IRAtomicFetchAddPtr
	IRAtomicFetchSubPtr
	IRAtomicFetchAndPtr
	IRAtomicFetchOrPtr
	IRAtomicFetchXorPtr
	IRAtomicCompareExchangePtr
	IRAtomicFenceSeqCst
	IRAtomicFenceRelaxed
	IRAtomicFenceAcquire
	IRAtomicFenceRelease
	IRAtomicFenceAcqRel
	IRAtomicLoadI32
	IRAtomicStoreI32
	IRAtomicExchangeI32
	IRAtomicCompareExchangeI32
	IRAtomicFetchAddI32
	IRAtomicFetchSubI32
	IRAtomicFetchAndI32
	IRAtomicFetchOrI32
	IRAtomicFetchXorI32
	IRAtomicLoadI64
	IRAtomicStoreI64
	IRAtomicExchangeI64
	IRAtomicCompareExchangeI64
	IRAtomicFetchAddI64
	IRAtomicFetchSubI64
	IRAtomicFetchAndI64
	IRAtomicFetchOrI64
	IRAtomicFetchXorI64
	IRAtomicLoadI8
	IRAtomicStoreI8
	IRAtomicExchangeI8
	IRAtomicCompareExchangeI8
	IRAtomicFetchAddI8
	IRAtomicFetchSubI8
	IRAtomicFetchAndI8
	IRAtomicFetchOrI8
	IRAtomicFetchXorI8
	IRAtomicLoadI16
	IRAtomicStoreI16
	IRAtomicExchangeI16
	IRAtomicCompareExchangeI16
	IRAtomicFetchAddI16
	IRAtomicFetchSubI16
	IRAtomicFetchAndI16
	IRAtomicFetchOrI16
	IRAtomicFetchXorI16
	// IRCmpEqI64 compares the complete 64-bit contents of two stack slots.
	IRCmpEqI64
	// IRTestBitI64 pops one u64 and pushes 1 iff the immediate bit is set.
	IRTestBitI64
	// Full-v1 source scalar instructions. These are appended so the stable
	// numeric identities of the pre-v1 IR instructions do not change.
	IRConstI64
	IRConstU32
	IRAddI64
	IRSubI64
	IRNegI64
	IRMulI64
	IRDivI64
	IRModI64
	IRCmpLtI64
	IRCmpGtI64
	IRCmpGeI64
	IRCmpLeI64
	IRCmpNeI64
	IRAddU32
	IRSubU32
	IRMulU32
	IRDivU32
	IRModU32
	IRCmpEqU32
	IRCmpLtU32
	IRCmpGtU32
	IRCmpGeU32
	IRCmpLeU32
	IRCmpNeU32
	IRI64FromI32
	IRI64FromU32
	IRI32FromI64Optional
	IRI32FromU32Optional
	IRU32FromI32Optional
	IRU32FromI64Optional
	// Linux-x64 Memory language/runtime integration instructions. These remain
	// distinct from generic calls so the backend can enforce the provider's
	// commit and owner-return boundaries without an out-buffer ABI adapter.
	IRLocalAddr
	IRMemoryRawAllocatorV1
	IRMemoryRawAllocatorDropV1
	IRMemoryRawAllocateV1
	// IRMemoryRawBorrowV1 authenticates the complete five-qword owner record,
	// snapshots its immutable base/usable bounds into compiler-owned locals,
	// and projects the lexical pointer without a provider call.
	IRMemoryRawBorrowV1
	// IRMemorySliceU8BorrowV1 snapshots the pointer and byte length of an
	// existing language []u8 value into compiler-owned locals. It is emitted
	// only when an unsafe raw access starts from that slice's .ptr field.
	IRMemorySliceU8BorrowV1
	IRMemoryRawFreeV1
	// IRMemoryRawFreeErrorV1 extracts the high-u32 FreeError lane from the
	// frozen raw.FreeResult packed header. It is deliberately distinct from a
	// generic scalar shift so owner-return pattern lowering cannot silently
	// depend on a target-sized arithmetic representation.
	IRMemoryRawFreeErrorV1
	IRMemoryRawDropV1
	// IRMemoryV2Init calls the memory runtime v2 init symbol with the address
	// of the object-private 16-byte process binding record and pushes the
	// status. Only the generated memory runtime entry object may emit it.
	IRMemoryV2Init
	// IRMemoryV2ProcessBinding pushes the object-private process binding as
	// (domain_handle, allocator_authority) with the authority on top.
	IRMemoryV2ProcessBinding
	// IRScalar carries a checked scalar operation. See DecodeScalar.
	IRScalar
	// IRRawLoad and IRRawStore are emitted within a checked unsafe boundary.
	// Imm is the byte width (negative for a signed narrow load), and Imm64
	// is the nonnegative byte offset.
	IRRawLoad
	IRRawStore
	// IRRawCopy moves Imm bytes between possibly overlapping raw addresses.
	IRRawCopy
	// IRTrap terminates execution when a runtime invariant fails.
	IRTrap
	IRInlineAssembly
	IRDeviceOperation
	// IRCollectionSwap exchanges two initialized records, including their owner tokens.
	IRCollectionSwap
	// IRCollectionTransfer takes initialized records into vacant, disjoint storage.
	IRCollectionTransfer
	// IRCollectionDropPrefix retires a bounds-checked prefix without freeing its backing.
	IRCollectionDropPrefix
	// IRCollectionSlotLive tests whether all owner records in a checked slot are live.
	IRCollectionSlotLive
	// IRColumnVectorPrefix updates full vectors of independent rows. It consumes
	// the backing pointer and row count and returns the start of the scalar tail.
	IRColumnVectorPrefix
	// IRVectorBinary combines two by-value vectors in lane order.
	IRVectorBinary
	// The Wasm materializer emits these only after verifying scoped ownership.
	// A release must follow the reverse of the allocation order.
	IRScopedBufferAlloc
	IRScopedBufferDrop
	// IRZeroize consumes a writable pointer and a byte count. This is an
	// observable write even when no subsequent load can see the old value.
	IRZeroize
	// IRInstrKindCount is a sentinel for exhaustive IR kind coverage checks.
	IRInstrKindCount
)

// IRBulkCopyV1 is a target-late primitive copy operation. Its canonical stack
// proof loop remains in IR through the existing bounds, lifetime and optimizer
// validators. A backend may replace only that exact, unobserved loop with this
// operation. ElementShift admits u8, u16 and i32/Bool, never owned elements.
type IRBulkCopyV1 struct {
	SourcePointerLocal      int
	SourceLengthLocal       int
	DestinationPointerLocal int
	DestinationLengthLocal  int
	IndexLocal              int
	ValueLocal              int
	StartLabel              int
	EndLabel                int
	ElementShift            int32
	ProofID                 string
	Pos                     frontend.Position
}

// Stack effects:
// STRLIT -> push2
// CONST/LOAD -> push
// STORE -> pop
// WRITE -> pop2
// ADD/SUB/CMP -> pop2 push1
// MUL/DIV/MOD -> pop2 push1
// CMP_GT/GE/LE/NE -> pop2 push1
// CMP_EQ_I64 -> pop2 push1
// NEG -> pop1 push1
// CALL -> popN pushRet
// JMP_IF_ZERO -> pop1
// RET -> popRet
// ALLOC -> pop1 push1
// MAKE_SLICE -> pop1 push2
// STACK_SLICE -> pop1 push2
// REGION_ENTER -> no stack effect
// REGION_MAKE_SLICE -> pop1 push2
// REGION_RESET -> no stack effect
// RAW_SLICE_FROM_PARTS -> pop3 push2
// SLICE_WINDOW -> pop4 push2 (ptr, len, start, count -> ptr+start*elem, count)
// SLICE_PREFIX/SUFFIX -> pop3 push2
// INDEX_LOAD -> pop3 push1
// INDEX_LOAD_UNCHECKED -> pop3 push1 (requires ProofID)
// INDEX_STORE -> pop4
// ISLAND_NEW -> pop1 push1
// ISLAND_MAKE_SLICE -> pop2 push2
// ISLAND_FREE -> pop1
// DROP_OWNED -> pop1 push1 (release token)
// RELEASE_ALLOCATION -> pop1
// CAP -> push1
// MEM_READ -> pop2 push1
// MEM_WRITE -> pop3 push1
// MEM_READ_U8 -> pop2 push1
// MEM_WRITE_U8 -> pop3 push1
// MEM_READ_PTR -> pop2 push1
// MEM_WRITE_PTR -> pop3 push1
// MEM_WRITE_ARCH_PTR -> pop3 push1
// MEM_READ_I32_OFFSET -> pop3 push1
// MEM_WRITE_I32_OFFSET -> pop4 push1
// MEM_READ_U8_OFFSET -> pop3 push1
// MEM_WRITE_U8_OFFSET -> pop4 push1
// MEM_READ_PTR_OFFSET -> pop3 push1
// MEM_WRITE_PTR_OFFSET -> pop4 push1
// MEM_WRITE_ARCH_PTR_OFFSET -> pop4 push1
// PTR_ADD -> pop3 push1
// MMIO_READ -> pop2 push1
// MMIO_WRITE -> pop3 push1
// SYM_ADDR -> push1
// CTX_SWITCH -> pop3 push1
// ATOMIC_LOAD_PTR -> pop2 push1
// ATOMIC_STORE_PTR -> pop3 push1
// ATOMIC_EXCHANGE_PTR -> pop3 push1
// ATOMIC_FETCH_ADD_PTR -> pop3 push1
// ATOMIC_FETCH_SUB_PTR -> pop3 push1
// ATOMIC_FETCH_AND_PTR -> pop3 push1
// ATOMIC_FETCH_OR_PTR -> pop3 push1
// ATOMIC_FETCH_XOR_PTR -> pop3 push1
// ATOMIC_COMPARE_EXCHANGE_PTR -> pop4 push1
// ATOMIC_FENCE_SEQ_CST -> no stack effect
// ATOMIC_FENCE_RELAXED/ACQUIRE/RELEASE/ACQ_REL -> no stack effect
// ATOMIC_LOAD_I32 -> pop2 push1
// ATOMIC_STORE_I32 -> pop3 push1
// ATOMIC_EXCHANGE_I32 -> pop3 push1
// ATOMIC_COMPARE_EXCHANGE_I32 -> pop4 push1
// ATOMIC_FETCH_*_I32 -> pop3 push1
// ATOMIC_LOAD_I64 -> pop2 push1
// ATOMIC_STORE_I64 -> pop3 push1
// ATOMIC_EXCHANGE_I64 -> pop3 push1
// ATOMIC_COMPARE_EXCHANGE_I64 -> pop4 push1
// ATOMIC_FETCH_*_I64 -> pop3 push1
// ATOMIC_LOAD_I8/I16 -> pop2 push1
// ATOMIC_STORE_I8/I16 -> pop3 push1
// ATOMIC_EXCHANGE_I8/I16 -> pop3 push1
// ATOMIC_COMPARE_EXCHANGE_I8/I16 -> pop4 push1
// ATOMIC_FETCH_*_I8/I16 -> pop3 push1

type IRInstr struct {
	Kind                               IRInstrKind
	CABI                               *CCallABI         `json:",omitempty"`
	CAddress                           bool              `json:",omitempty"`
	Assembly                           *InlineAssembly   `json:",omitempty"`
	ColumnVector                       *ColumnVectorLoop `json:",omitempty"`
	Volatile                           bool              `json:",omitempty"`
	Imm                                int32
	Imm64                              uint64
	Local                              int
	Label                              int
	Name                               string
	ArgSlots                           int
	RetSlots                           int
	CallABIDigest                      string
	LogicalCallABIDigest               string
	RequiresMemDomain                  bool
	MemoryDomainLocal                  int
	AllocatorAuthorityLocal            int
	RequiresPrivacyContext             bool   `json:",omitempty"`
	PrivacyContextBaseLocal            int    `json:",omitempty"`
	PrivacyContextDigest               string `json:",omitempty"`
	PrivacyTemplateOrdinal             uint32 `json:",omitempty"`
	HasPrivacyTemplateOrdinal          bool   `json:",omitempty"`
	ReacquiresProcessRootMemoryBinding bool
	// MemoryRawBaseLocal and MemoryRawUsableLocal identify the immutable
	// compiler-owned snapshot produced by IRMemoryRawBorrowV1 or
	// IRMemorySliceU8BorrowV1. Generic raw pointer IR must not set
	// HasMemoryRawBounds; annotated offset accesses are accepted only when the
	// verifier finds their exact borrow producer.
	MemoryRawBaseLocal     int
	MemoryRawUsableLocal   int
	HasMemoryRawBounds     bool
	OwnedReturnSlot        int
	OwnedReturnConditional bool
	OwnsErrorSlot          bool
	OwnedErrorSlot         int
	ProofID                string
	// BoundsProven is set for an index store only after validating its proof.
	BoundsProven                 bool `json:",omitempty"`
	LayoutID                     string
	OwnershipDomain              IROwnershipDomain
	ReleaseKind                  IRReleaseKind
	ReleasePlan                  IRReleasePlanRefV1
	ReleaseLeafPath              string
	ReleaseLeafDescriptor        string
	ReleaseConsumePlan           IRReleasePlanRefV1
	ReleaseProducePlan           IRReleasePlanRefV1
	ReleaseTransferPlan          IRReleasePlanRefV1
	HasGuardedConsumeTransportV2 bool
	GuardedConsumeTransportV2    IRGuardedConsumeTransportV2
	IslandResultPlansV2          []IRIslandResultPlanV2 `json:",omitempty"`
	OwnerTokenLocal              int
	HasOwnerToken                bool
	ConsumeOwnerTokenLocal       int
	HasConsumeOwnerToken         bool
	CollectionStride             uint32
	CollectionSlotOffsets        []uint32
	CollectionValueOffsets       []uint32
	CollectionTokenOffsets       []uint32
	CollectionLiveOffsets        []uint32
	CollectionIslandLeavesV12    []bool `json:",omitempty"`
	CollectionValueLocals        []int
	CollectionTokenLocals        []int
	CollectionLengthLocal        int
	CollectionBaseLocal          int
	CollectionIndexLocal         int
	CollectionAddressLocal       int
	CollectionPutEmptyOnly       bool
	CollectionOptionalV4         *CollectionOptionalElementV4 `json:",omitempty"`
	CollectionNestedV7           *CollectionNestedElementV7   `json:",omitempty"`
	CollectionEnumV7             *CollectionEnumElementV7     `json:",omitempty"`
	Str                          []byte
	BlobStorage                  IRBlobStorageV1
	Pos                          frontend.Position
	RequirementUses              IRRequirementUseV1
	SurfaceTextIntrinsicV1       *IRSurfaceTextIntrinsicV1 `json:",omitempty"`
	HasAsyncSuspendPoint         bool
	AsyncSuspendPoint            IRAsyncSuspendPointV1
}

const (
	IRAsyncSuspendPointSchemaV1   = "tetra.ir.async-suspend-point.v1"
	IRAsyncResumeOwnerSourceV1    = "generation_checked_execution_owner"
	IRAsyncFrameTerminalPolicyV1  = "prepare_commit_resume_or_cancel_destroy_once"
	IRAsyncFrameBindingCaptureV1  = "capture_live_owner"
	IRAsyncFrameBindingAdoptV1    = "adopt_result_on_resume"
	IRAsyncFrameBindingTransferV1 = "transfer_argument_on_commit"
)

type IRAsyncSuspendPointV1 struct {
	Schema                        string
	ResumeOwnerSource             string
	FrameStoresMemoryBinding      bool
	ResumeReacquiresMemoryBinding bool
	MemoryProviderDigest          [32]byte
	CallerLogicalCallABIDigest    string
	CallerPhysicalCallABIDigest   string
	LogicalFrameLayoutDigest      string
	PhysicalFrameLayoutDigest     string
	CleanupDigest                 string
	ResumeEdgeID                  string
	CancelEdgeID                  string
	DestroyEdgeID                 string
	TerminalPolicy                string
	ReleaseBindings               []IRAsyncFrameReleaseBindingV1
}

type IRAsyncFrameReleaseBindingV1 struct {
	BindingID        string
	ValueID          string
	DescriptorID     string
	Role             string
	TokenLocals      []int
	LiveStateLocals  []int
	TokenIsLiveState bool
}

func AsyncPhysicalFrameLayoutDigestV1(
	point IRAsyncSuspendPointV1,
) (string, error) {
	point.PhysicalFrameLayoutDigest = ""
	data, err := json.Marshal(point)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return "async-ir-frame:sha256:" + hex.EncodeToString(digest[:]), nil
}

type IRBlobStorageV1 uint8

const (
	IRBlobStorageImmutableV1 IRBlobStorageV1 = iota
	IRBlobStorageMutableV1
)

type IRRequirementUseV1 uint64

const (
	IRRequirementNoneV1       IRRequirementUseV1 = 0
	IRRequirementUsesMemoryV1 IRRequirementUseV1 = 1 << (iota - 1)
	IRRequirementKernelMemrtV1
	IRRequirementTaskResultV1
	IRRequirementOwnerActorTaskV1
	IRRequirementOwnerRequestV1
	IRRequirementOwnerIslandV1
	IRRequirementOwnerRuntimeV1
	IRRequirementOwnerSurfaceRenderV1
	IRRequirementOwnerSurfaceTextV1
	IRRequirementRuntimeHandle1V1
	IRRequirementRuntimeHandle2V1
	IRRequirementRuntimeHandle3V1
	IRRequirementRuntimeHandle4V1
	IRRequirementRuntimeHandle5V1
	IRRequirementStructuredScopeV1
	IRRequirementIslandBackingV1
	IRRequirementActorEntryABIV1
	IRRequirementActorRuntimeIntegratedV1
)

const IRRequirementActorTaskOperation = IRRequirementActorRuntimeIntegratedV1

type IROwnershipDomain string

const (
	IROwnershipDomainHeap   IROwnershipDomain = "heap"
	IROwnershipDomainRegion IROwnershipDomain = "region"
	IROwnershipDomainIsland IROwnershipDomain = "island"
	IROwnershipDomainTask   IROwnershipDomain = "task"
	IROwnershipDomainActor  IROwnershipDomain = "actor"
)

type IRReleaseKind string

const (
	IRReleaseKindLinuxMmap             IRReleaseKind = "linux_mmap"
	IRReleaseKindProcessBumpNoRelease  IRReleaseKind = "process_bump_no_release"
	IRReleaseKindScopedSingleMappingV0 IRReleaseKind = "scoped_single_mapping_v0"
	IRReleaseKindIslandMappingV1       IRReleaseKind = "island_mapping_v1"
	IRReleaseKindWorkerSpanHeapV2      IRReleaseKind = "worker_span_heap_v2"
	IRReleaseKindMemoryRuntimeV2       IRReleaseKind = "memory_runtime_v2"
)
