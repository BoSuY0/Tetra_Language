package runtimeabi

import (
	"testing"
	"unsafe"
)

func TestActorChildSourceRecordV2ExactWire(t *testing.T) {
	var record ActorChildSourceRecordV2
	if unsafe.Sizeof(record) != ActorChildSourceRecordBytesV2 ||
		unsafe.Offsetof(record.CreateOutput) != ActorChildSourceOutputOffsetV2 ||
		unsafe.Offsetof(record.Control) != ActorChildSourceControlOffsetV2 ||
		unsafe.Offsetof(record.RuntimeOwnerGeneration) != ActorChildSourceOwnerGenerationOffsetV2 ||
		unsafe.Offsetof(record.LayoutDigest) != ActorChildSourceLayoutDigestOffsetV2 ||
		unsafe.Offsetof(record.Reserved) != ActorChildSourceReservedOffsetV2 ||
		ActorChildSourceOutputOffsetV2+MemoryActorChildOutBytesV1 != ActorChildSourceControlOffsetV2 ||
		ActorChildSourceRecordBytesV2%ActorChildSourceAlignmentV2 != 0 ||
		ActorChildSourceFailedV2 != 6 {
		t.Fatal("Actor child source record wire changed")
	}
}
