package physicalabi

import (
	"strings"
	"testing"
)

func TestStructuredScopeP24ReturnsExactTaskOnRecoverableOutcomes(t *testing.T) {
	task := StructuredScopeTaskHandleV1{TaskSlot: 9, FullGeneration: 41}
	for _, tc := range []struct {
		status StructuredScopeProviderStatusV1
		detail int32
		want   StructuredScopeTransferFailureV1
	}{
		{StructuredScopeProviderBudgetExceededV1, 4096, StructuredScopeTransferDestinationBudgetV1},
		{StructuredScopeProviderBusyV1, 0, StructuredScopeTransferDestinationBusyV1},
	} {
		header, err := MapStructuredScopeTransferFailureV1(tc.status, tc.detail, task)
		if err != nil {
			t.Fatalf("MapStructuredScopeTransferFailureV1: %v", err)
		}
		if header.Task != task || header.TransferFailure != tc.want {
			t.Fatalf("owner return = %#v", header)
		}
	}
	for _, outcome := range []StructuredScopeAcquireOutcomeV1{
		StructuredScopeAcquirePendingV1,
		StructuredScopeAcquireTimedOutV1,
		StructuredScopeAcquireWaitResourceExhaustedV1,
	} {
		header := StructuredScopeAcquireHeaderV1{
			Outcome: outcome, Flags: StructuredScopeAcquireHasTaskV1, Task: task,
		}
		if err := ValidateStructuredScopeP24V1(header, task); err != nil {
			t.Fatalf("outcome %d: %v", outcome, err)
		}
	}
}

func TestStructuredScopeP24RejectsReplacementAndResourceExhausted(t *testing.T) {
	task := StructuredScopeTaskHandleV1{TaskSlot: 9, FullGeneration: 41}
	replacement := task
	replacement.FullGeneration++
	err := ValidateStructuredScopeP24V1(StructuredScopeAcquireHeaderV1{
		Outcome: StructuredScopeAcquirePendingV1,
		Flags:   StructuredScopeAcquireHasTaskV1,
		Task:    replacement,
	}, task)
	if err == nil || !strings.Contains(err.Error(), "same Task") {
		t.Fatalf("replacement error = %v", err)
	}
	_, err = MapStructuredScopeTransferFailureV1(
		StructuredScopeProviderResourceExhaustedV1, 0, task,
	)
	if err == nil || !strings.Contains(err.Error(), "corruption") {
		t.Fatalf("RESOURCE_EXHAUSTED error = %v", err)
	}
}
