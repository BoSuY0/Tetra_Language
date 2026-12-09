package actorsrt

import (
	"sync/atomic"
	"unsafe"
)

const (
	ActorTerminalInventoryEntryBytesV1       = 128
	ActorTerminalCensusRecordBytesV1         = 128
	ActorTerminalUnmapReceiptBytesV1         = 128
	ActorTerminalGroupReceiptBytesV1         = 128
	ActorTerminalRuntimeHandleReceiptBytesV1 = 128
	ActorTerminalProofBytesV1                = 192
	ActorTerminalRawReceiptBytesV1           = 128
	ActorTerminalProofScratchBytesV1         = 16_384
	ActorTerminalSidecarControlOffsetV1      = 13_504
	ActorTerminalSidecarControlBytesV1       = 64
	ActorTerminalRequiredZeroTailOffsetV1    = 13_568
	ActorTerminalRequiredZeroTailBytesV1     = 2_816
	ActorTerminalSidecarExtentV1             = 262_144
)

// ActorTerminalInventoryEntryV1 is the fixed envelope for one ordered group
// inventory row.
type ActorTerminalInventoryEntryV1 struct {
	ABIVersion           uint32
	EntryBytes           uint32
	GroupRank            uint32
	EntryKind            uint32
	Ordinal              uint32
	Flags                uint32
	Generation           uint64
	Base                 uint64
	Extent               uint64
	LayoutDigest         [32]byte
	TerminalCensusDigest [32]byte
	LiveCount            uint32
	PendingCount         uint32
	NonzeroPairCount     uint32
	TerminalState        uint32
}

// ActorTerminalCensusRecordV1 binds one stable source row to its terminal
// projection.
type ActorTerminalCensusRecordV1 struct {
	ABIVersion         uint32
	RecordBytes        uint32
	GroupRank          uint32
	EntryKind          uint32
	SourceOrdinal      uint64
	SourceRecordBytes  uint32
	TerminalVariant    uint32
	SourceLayoutDigest [32]byte
	SourceRecordDigest [32]byte
	SnapshotGeneration uint64
	LiveCount          uint64
	PendingCount       uint64
	NonzeroPairCount   uint64
}

// ActorTerminalUnmapReceiptV1 remains invalid until TerminalState is written
// last after one successful raw munmap.
type ActorTerminalUnmapReceiptV1 struct {
	ABIVersion            uint32
	ReceiptBytes          uint32
	GroupRank             uint32
	EntryKind             uint32
	LifecycleGeneration   uint64
	MappingGeneration     uint64
	OriginalBase          uint64
	OriginalExtent        uint64
	LayoutDigest          [32]byte
	TerminalContentDigest [32]byte
	LiveCount             uint32
	PendingCount          uint32
	NonzeroPairCount      uint32
	TerminalState         uint32
}

// ActorTerminalGroupReceiptV1 is the exact ACTOR_TASK terminal group receipt.
type ActorTerminalGroupReceiptV1 struct {
	ABIVersion          uint32
	ReceiptBytes        uint32
	OwnerClass          uint32
	GroupRank           uint32
	LifecycleGeneration uint64
	MappingGeneration   uint64
	ScannedRecordCount  uint32
	TerminalState       uint32
	LiveCount           uint64
	PendingCount        uint64
	NonzeroPairCount    uint64
	InventoryRoot       [32]byte
	GroupContractDigest [32]byte
}

// ActorTerminalRuntimeHandleReceiptV1 binds one present Runtime handle to its
// already published subsystem proof.
type ActorTerminalRuntimeHandleReceiptV1 struct {
	ABIVersion               uint32
	ReceiptBytes             uint32
	HandleOrdinal            uint32
	ObjectKind               uint32
	LifecycleGeneration      uint64
	RuntimeMappingGeneration uint64
	SlotGeneration           uint64
	State                    uint32
	Flags                    uint32
	DomainHandle             uint64
	AllocatorAuthority       uint64
	SubsystemContractDigest  [32]byte
	TerminalProofDigest      [32]byte
}

// ActorTerminalProofV1 is the shared 192-byte Memory terminal proof for the
// ACTOR_TASK external owner.
type ActorTerminalProofV1 struct {
	ABIVersion             uint32
	ProofBytes             uint32
	OwnerClass             uint32
	Flags                  uint32
	LifecycleGeneration    uint64
	MappingGeneration      uint64
	MappingBase            uint64
	MappingBytes           uint64
	LayoutDigest           [32]byte
	MappingContentDigest   [32]byte
	ChildReceiptMerkleRoot [32]byte
	SemanticContractDigest [32]byte
	LiveCount              uint32
	PendingCount           uint32
	NonzeroPairCount       uint32
	ChildReceiptCount      uint32
}

// ActorTerminalRawReceiptV1 is the fixed ACTOR_TASK raw receipt stored in the
// Memory freeze set.
type ActorTerminalRawReceiptV1 struct {
	ABIVersion          uint32
	ReceiptBytes        uint32
	OwnerClass          uint32
	TerminalState       uint32
	ReceiptGeneration   uint64
	MappingGeneration   uint64
	Base                uint64
	Bytes               uint64
	LayoutDigest        [32]byte
	TerminalProofDigest [32]byte
	LiveCount           uint32
	PendingCount        uint32
	NonzeroPairCount    uint32
	Flags               uint32
}

// ActorSidecarTeardownControlV1 is the single-use control at scratch offset
// 13,504. Control stores state in bits 0..7 and generation in bits 8..63.
type ActorSidecarTeardownControlV1 struct {
	Control           atomic.Uint64
	SidecarBase       uint64
	SidecarExtent     uint64
	MappingGeneration uint64
	LayoutDigest      [32]byte
}

// ActorTerminalProofScratchV1 is the one fixed coordinator pool. The working
// area holds bounded hash states and counters. It is never a second pool.
type ActorTerminalProofScratchV1 struct {
	Inventory        [37]ActorTerminalInventoryEntryV1
	UnmapReceipts    [6]ActorTerminalUnmapReceiptV1
	GroupReceipts    [6]ActorTerminalGroupReceiptV1
	Proof            ActorTerminalProofV1
	RawReceipt       ActorTerminalRawReceiptV1
	SourceRowScratch [4_096]byte
	CensusScratch    ActorTerminalCensusRecordV1
	HashWorking      [2_688]byte
	SidecarControl   ActorSidecarTeardownControlV1
	RequiredZeroTail [ActorTerminalRequiredZeroTailBytesV1]byte
}

const (
	actorTerminalRuntimeReceiptSizeV1 = int(
		unsafe.Sizeof(ActorTerminalRuntimeHandleReceiptV1{}),
	)
	actorTerminalSidecarScratchOffsetV1 = int(
		unsafe.Offsetof(ActorTerminalProofScratchV1{}.SidecarControl),
	)
	actorTerminalZeroTailScratchOffsetV1 = int(
		unsafe.Offsetof(ActorTerminalProofScratchV1{}.RequiredZeroTail),
	)
)

var (
	_ [ActorTerminalInventoryEntryBytesV1 - int(unsafe.Sizeof(ActorTerminalInventoryEntryV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalInventoryEntryV1{})) - ActorTerminalInventoryEntryBytesV1]byte
	_ [ActorTerminalCensusRecordBytesV1 - int(unsafe.Sizeof(ActorTerminalCensusRecordV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalCensusRecordV1{})) - ActorTerminalCensusRecordBytesV1]byte
	_ [ActorTerminalUnmapReceiptBytesV1 - int(unsafe.Sizeof(ActorTerminalUnmapReceiptV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalUnmapReceiptV1{})) - ActorTerminalUnmapReceiptBytesV1]byte
	_ [ActorTerminalGroupReceiptBytesV1 - int(unsafe.Sizeof(ActorTerminalGroupReceiptV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalGroupReceiptV1{})) - ActorTerminalGroupReceiptBytesV1]byte
	_ [ActorTerminalRuntimeHandleReceiptBytesV1 - actorTerminalRuntimeReceiptSizeV1]byte
	_ [actorTerminalRuntimeReceiptSizeV1 - ActorTerminalRuntimeHandleReceiptBytesV1]byte
	_ [ActorTerminalProofBytesV1 - int(unsafe.Sizeof(ActorTerminalProofV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalProofV1{})) - ActorTerminalProofBytesV1]byte
	_ [ActorTerminalRawReceiptBytesV1 - int(unsafe.Sizeof(ActorTerminalRawReceiptV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalRawReceiptV1{})) - ActorTerminalRawReceiptBytesV1]byte
	_ [ActorTerminalSidecarControlBytesV1 - int(unsafe.Sizeof(ActorSidecarTeardownControlV1{}))]byte
	_ [int(unsafe.Sizeof(ActorSidecarTeardownControlV1{})) - ActorTerminalSidecarControlBytesV1]byte
	_ [ActorTerminalProofScratchBytesV1 - int(unsafe.Sizeof(ActorTerminalProofScratchV1{}))]byte
	_ [int(unsafe.Sizeof(ActorTerminalProofScratchV1{})) - ActorTerminalProofScratchBytesV1]byte
	_ [ActorTerminalSidecarControlOffsetV1 - actorTerminalSidecarScratchOffsetV1]byte
	_ [actorTerminalSidecarScratchOffsetV1 - ActorTerminalSidecarControlOffsetV1]byte
	_ [ActorTerminalRequiredZeroTailOffsetV1 - actorTerminalZeroTailScratchOffsetV1]byte
	_ [actorTerminalZeroTailScratchOffsetV1 - ActorTerminalRequiredZeroTailOffsetV1]byte
)
