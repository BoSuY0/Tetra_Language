package ir

import "tetra_language/compiler/internal/frontend"

type IRProgram struct {
	Funcs     []IRFunc
	MainIndex int
	MainName  string
}

type IRFunc struct {
	Name                   string
	ExportName             string
	ParamSlots             int
	LocalSlots             int
	ReturnSlots            int
	ContractDigest         string
	RequiresContractDigest bool
	CallABIDigest          string
	RequiresCallABIDigest  bool
	// UsesInheritedMemoryBindingV3 records that local slots zero and one hold
	// the inherited memory domain and allocator authority for x64 codegen.
	UsesInheritedMemoryBindingV3 bool
	// The backend passes the canonical aligned SRet frame in implicit ABI slot
	// zero. ParamSlots excludes that pointer; ReturnSlots describes its payload.
	UsesCanonicalSRetV2 bool
	OwnedParams         []IROwnedParam
	Policy              IRPolicy
	Instrs              []IRInstr
}

type IROwnedParam struct {
	Local           int
	LayoutID        string
	OwnershipDomain IROwnershipDomain
	ReleaseKind     IRReleaseKind
	ReleaseBinding  IRReleaseBindingRefV1
	OwnerTokenLocal int
	HasOwnerToken   bool
}

type IRReleaseBindingRefV1 struct {
	BindingID     string
	BindingDigest string
	DescriptorID  string
	LeafPath      string
}

type IRReleasePlanRefV1 struct {
	PlanID           string
	PlanDigest       string
	ActionID         string
	ActionSource     string
	Role             string
	LeafPath         string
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
	// IRConstU64 pushes one complete unsigned 64-bit internal ABI word.
	IRConstU64
	// IRClearBitI64 pops a u64 and pushes it with the immediate bit cleared.
	IRClearBitI64
	// IRMemoryV2Init calls the memory runtime v2 init symbol with the address
	// of the object-private 16-byte process binding record and pushes the
	// status. Only the generated memory runtime entry object may emit it.
	IRMemoryV2Init
	// IRMemoryV2ProcessBinding pushes the object-private process binding as
	// (domain_handle, allocator_authority) with the authority on top.
	IRMemoryV2ProcessBinding
	// IRRawAllocateV1 consumes (bytes, alignment, domain, authority, cap.mem)
	// and pushes (ptr, token, usable, domain, authority, error, detail, status).
	// The last three words are zero on success; status is one on source error.
	IRRawAllocateV1
	// IRRawDropV1 consumes the five opaque allocation words and returns nothing.
	// Its trusted cleanup uses the record's binding, with no capability lookup.
	IRRawDropV1
	// IRRawFreeV1 consumes five allocation words and cap.mem, then pushes the
	// six physical FreeResult words (packed tag/error followed by allocation).
	// Source FreeResult has seven logical slots and requires explicit unpacking.
	IRRawFreeV1
	// IRRawAllocatorV1 consumes cap.mem and copies the inherited binding pair.
	// It is valid only in a function marked UsesInheritedMemoryBindingV3.
	IRRawAllocatorV1
	// IRRawAllocatorDropV1 zeroes and consumes the two affine allocator words.
	// It does not revoke authority, close a domain or call the runtime.
	IRRawAllocatorDropV1
	// Raw scalar access consumes (owner_base, owner_usable, loan_base, cap.mem)
	// for loads, or the same tuple with a scalar before cap.mem for stores.
	// It returns one scalar. Source admission must prove the live opaque owner
	// and the lexical loan; these instructions do not authenticate an arbitrary
	// address supplied by untrusted code.
	IRRawLoadI32V1
	IRRawStoreI32V1
	IRRawLoadU8V1
	IRRawStoreU8V1
	// IRInstrKindCount is a sentinel for exhaustive IR kind coverage checks.
	IRInstrKindCount
)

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
	Kind                   IRInstrKind
	Imm                    int32
	ImmU64                 uint64
	Local                  int
	Label                  int
	Name                   string
	ArgSlots               int
	RetSlots               int
	UsesCanonicalSRetV2    bool
	OwnedReturnSlot        int
	OwnedReturnConditional bool
	OwnsErrorSlot          bool
	OwnedErrorSlot         int
	ProofID                string
	LayoutID               string
	OwnershipDomain        IROwnershipDomain
	ReleaseKind            IRReleaseKind
	ReleasePlan            IRReleasePlanRefV1
	ReleaseLeafPath        string
	ReleaseLeafDescriptor  string
	ReleaseConsumePlan     IRReleasePlanRefV1
	ReleaseConsumePlans    []IRReleasePlanRefV1
	ReleaseProducePlan     IRReleasePlanRefV1
	ReleaseTransferPlan    IRReleasePlanRefV1
	ReleaseInstallSource   string
	// RawLoanGroupV1 binds a lexical loan instruction to an immutable
	// source-derived projection, access or clearing group.
	RawLoanGroupV1         string
	OwnerTokenLocal        int
	HasOwnerToken          bool
	ConsumeOwnerTokenLocal int
	HasConsumeOwnerToken   bool
	Str                    []byte
	Pos                    frontend.Position
}

type IROwnershipDomain string

const (
	IROwnershipDomainHeap   IROwnershipDomain = "heap"
	IROwnershipDomainRegion IROwnershipDomain = "region"
	IROwnershipDomainIsland IROwnershipDomain = "island"
	IROwnershipDomainTask   IROwnershipDomain = "task"
	IROwnershipDomainActor  IROwnershipDomain = "actor"
	IROwnershipDomainRaw    IROwnershipDomain = "raw"
)

type IRReleaseKind string

const (
	IRReleaseKindLinuxMmap             IRReleaseKind = "linux_mmap"
	IRReleaseKindProcessBumpNoRelease  IRReleaseKind = "process_bump_no_release"
	IRReleaseKindScopedSingleMappingV0 IRReleaseKind = "scoped_single_mapping_v0"
	IRReleaseKindIslandMappingV1       IRReleaseKind = "island_mapping_v1"
	IRReleaseKindWorkerSpanHeapV2      IRReleaseKind = "worker_span_heap_v2"
	IRReleaseKindRawAllocatorV1        IRReleaseKind = "raw_allocator_v1"
	IRReleaseKindRawAllocationV1       IRReleaseKind = "raw_allocation_v1"
)
