package runtimeabi

import (
	"bytes"
	"testing"
)

func TestAsyncFrameResultV3CellIsAdditiveAfterEntries(t *testing.T) {
	for _, entries := range []uint32{0, 1, 3, AsyncFrameNativeMaxEntriesV3} {
		contract, err := BuildAsyncFrameNativeContractV3(asyncFrameNativeProofForTestV3(entries))
		if err != nil {
			t.Fatal(err)
		}
		frameBytes := AsyncFrameNativeHeaderBytesV3 + entries*AsyncFrameNativeEntryBytesV3
		if contract.FrameBytesV3() != frameBytes ||
			contract.ResultCellOffsetV3() != frameBytes ||
			contract.AllocationBytesV3() != frameBytes+AsyncFrameResultCellBytesV3 {
			t.Fatalf("entries=%d result cell is not additive", entries)
		}
		last, _ := AsyncFrameNativeEntryOffsetV3(AsyncFrameNativeMaxEntriesV3 - 1)
		if last+AsyncFrameNativeEntryBytesV3 > AsyncFrameNativeHeaderBytesV3+
			AsyncFrameNativeMaxEntriesV3*AsyncFrameNativeEntryBytesV3 {
			t.Fatal("entry table overlaps the result cell")
		}
	}
	if AsyncFrameResultValueOffsetV3 != 0 || AsyncFrameResultCommitOffsetV3 != 8 ||
		AsyncFrameResultCellBytesV3 != 16 || AsyncFrameResultReturnSlotV3 != 3 ||
		AsyncFrameNativeResumeReturnsV3 != AsyncFrameResultReturnSlotV3+1 {
		t.Fatal("async frame result v3 layout changed")
	}
	if (AsyncFrameNativeContractV3{}).AllocationBytesV3() != 0 {
		t.Fatal("zero contract reports an allocation size")
	}
}

func TestAsyncFrameResultV3CanonicalBindsCell(t *testing.T) {
	contract, err := BuildAsyncFrameNativeContractV3(asyncFrameNativeProofForTestV3(2))
	if err != nil {
		t.Fatal(err)
	}
	var tail bytes.Buffer
	asyncFrameResultCanonicalV3(&tail, contract.FrameBytesV3())
	if !bytes.HasSuffix(contract.CanonicalBytesV3(), tail.Bytes()) {
		t.Fatal("contract canonical bytes do not end with the result cell")
	}
	if !bytes.Contains(contract.CanonicalBytesV3(), []byte(AsyncFrameResultSchemaV3)) {
		t.Fatal("result schema is not bound")
	}
}
