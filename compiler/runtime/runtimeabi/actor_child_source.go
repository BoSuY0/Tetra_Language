package runtimeabi

// ActorChildSourceRecordV2 is private coordinator Data. Its first 64 bytes are
// the exact output of MemoryActorChildCreateV1. The record is evidence only
// after the selected caller proves the Code edge, Data origin, live Memory row,
// and six-child transaction. Its bytes do not grant that authority.
type ActorChildSourceRecordV2 struct {
	CreateOutput           [MemoryActorChildOutBytesV1]byte
	Control                uint64
	RuntimeOwnerGeneration uint64
	LayoutDigest           [32]byte
	Reserved               [16]byte
}

const (
	ActorChildSourceRecordBytesV2           = 128
	ActorChildSourceAlignmentV2             = 64
	ActorChildSourceOutputOffsetV2          = 0
	ActorChildSourceControlOffsetV2         = 64
	ActorChildSourceOwnerGenerationOffsetV2 = 72
	ActorChildSourceLayoutDigestOffsetV2    = 80
	ActorChildSourceReservedOffsetV2        = 112
)

type ActorChildSourceStateV2 uint64

const (
	ActorChildSourceVirginV2 ActorChildSourceStateV2 = iota
	ActorChildSourceClaimingV2
	ActorChildSourceCreatedV2
	ActorChildSourceInitializedV2
	ActorChildSourceAbortingV2
	ActorChildSourceAbortedV2
	ActorChildSourceFailedV2
)
