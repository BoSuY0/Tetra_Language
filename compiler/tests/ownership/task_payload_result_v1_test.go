package compiler_test

import (
	"testing"

	"tetra_language/compiler/internal/physicalabi"
)

func TestTaskPayloadP24ReturnsSameFullGenerationTask(t *testing.T) {
	input := physicalabi.StructuredScopeTaskHandleV1{
		TaskSlot:       17,
		FullGeneration: 0x1_0000_0001,
	}
	for _, tc := range []struct {
		status physicalabi.StructuredScopeProviderStatusV1
		bytes  int32
	}{
		{physicalabi.StructuredScopeProviderBudgetExceededV1, 8192},
		{physicalabi.StructuredScopeProviderBusyV1, 0},
	} {
		header, err := physicalabi.MapStructuredScopeTransferFailureV1(
			tc.status,
			tc.bytes,
			input,
		)
		if err != nil {
			t.Fatalf("MapStructuredScopeTransferFailureV1: %v", err)
		}
		if header.Task != input {
			t.Fatalf("returned Task = %#v, want %#v", header.Task, input)
		}
	}
}

func TestTaskTransferResourceExhaustedIsRawCorruption(t *testing.T) {
	input := physicalabi.StructuredScopeTaskHandleV1{TaskSlot: 1, FullGeneration: 1}
	if _, err := physicalabi.MapStructuredScopeTransferFailureV1(
		physicalabi.StructuredScopeProviderResourceExhaustedV1,
		0,
		input,
	); err == nil {
		t.Fatalf("RESOURCE_EXHAUSTED was exposed as a public owner-return result")
	}
}
