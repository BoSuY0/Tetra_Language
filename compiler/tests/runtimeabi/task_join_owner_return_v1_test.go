package runtimeabi_test

import (
	"bytes"
	"errors"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func TestTaskAcquireRecoverableOutcomesReturnSameFullGenerationOwner(t *testing.T) {
	original := runtimeabi.TaskHandleV1{TaskSlot: 17, Generation: 0x0102030405060708}
	tests := []struct {
		name      string
		operation runtimeabi.TaskAcquireOperationV1
		outcome   runtimeabi.TaskAcquireOutcomeV1
		failure   runtimeabi.TaskTransferFailureV1
		detail    int32
		bytes     uint64
	}{
		{
			"join budget", runtimeabi.TaskAcquireJoinV1,
			runtimeabi.TaskAcquireTransferBlockedV1,
			runtimeabi.TaskTransferDestinationBudgetV1, 4096, 4096,
		},
		{
			"join busy", runtimeabi.TaskAcquireJoinV1,
			runtimeabi.TaskAcquireTransferBlockedV1,
			runtimeabi.TaskTransferDestinationBusyV1, 0, 4096,
		},
		{
			"join-until timeout", runtimeabi.TaskAcquireJoinUntilV1,
			runtimeabi.TaskAcquireTimedOutV1, runtimeabi.TaskTransferNoneV1, 0, 0,
		},
		{
			"join-until wait pressure", runtimeabi.TaskAcquireJoinUntilV1,
			runtimeabi.TaskAcquireWaitResourceExhaustedV1,
			runtimeabi.TaskTransferNoneV1, 0, 0,
		},
		{
			"poll pending", runtimeabi.TaskAcquirePollV1,
			runtimeabi.TaskAcquirePendingV1, runtimeabi.TaskTransferNoneV1, 0, 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			header, err := runtimeabi.NewTaskRecoverableAcquireResultV1(
				tc.operation, tc.outcome, tc.failure, tc.detail, tc.bytes, original,
			)
			if err != nil {
				t.Fatalf("new recoverable result: %v", err)
			}
			wire, err := runtimeabi.EncodeTaskAcquireResultHeaderV1(header)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			decoded, err := runtimeabi.DecodeTaskAcquireResultHeaderV1(wire)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if decoded.Task != original {
				t.Fatalf("owner changed: got %#v, want %#v", decoded.Task, original)
			}
			originalWire, _ := runtimeabi.EncodeTaskHandleV1(original)
			returnedWire, _ := runtimeabi.EncodeTaskHandleV1(decoded.Task)
			if !bytes.Equal(originalWire, returnedWire) {
				t.Fatalf("owner wire changed: got %x, want %x", returnedWire, originalWire)
			}
			if err := runtimeabi.ValidateTaskAcquireResultV1(
				tc.operation,
				original,
				tc.bytes,
				decoded,
			); err != nil {
				t.Fatalf("validate: %v", err)
			}
		})
	}
}

func TestTaskAcquireCompletedConsumesTaskAndReturnsOnlyExactResultRecord(t *testing.T) {
	original := runtimeabi.TaskHandleV1{TaskSlot: 19, Generation: 29}
	result := runtimeabi.TaskResultHeaderV1{
		Terminal: runtimeabi.TaskTerminalSuccessV1,
		Value:    31, TotalBytes: runtimeabi.TaskResultHeaderSizeV1,
	}
	header, err := runtimeabi.NewTaskCompletedAcquireResultV1(
		runtimeabi.TaskAcquireJoinV1,
		original,
		result,
		0,
	)
	if err != nil {
		t.Fatalf("new completed result: %v", err)
	}
	if header.Task != (runtimeabi.TaskHandleV1{}) ||
		header.Flags != runtimeabi.TaskAcquireHasResultV1 {
		t.Fatalf("completed result retained source Task owner: %#v", header)
	}
	if err := runtimeabi.ValidateTaskCompletedAcquireResultV1(
		runtimeabi.TaskAcquireJoinV1,
		original,
		header,
		result,
		0,
	); err != nil {
		t.Fatalf("validate completed result: %v", err)
	}
	for name, mutate := range map[string]func(*runtimeabi.TaskAcquireResultHeaderV1){
		"duplicate owner":     func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task = original },
		"wrong result offset": func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.ResultOffset += 8 },
		"wrong total":         func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.TotalBytes++ },
	} {
		bad := header
		mutate(&bad)
		if err := runtimeabi.ValidateTaskCompletedAcquireResultV1(
			runtimeabi.TaskAcquireJoinV1,
			original,
			bad,
			result,
			0,
		); err == nil {
			t.Fatalf("%s mutation accepted: %#v", name, bad)
		}
	}
}

func TestTaskTransferStatusMappingIsClosedAndResourceExhaustionIsContractFault(t *testing.T) {
	original := runtimeabi.TaskHandleV1{TaskSlot: 9, Generation: 11}
	budget, err := runtimeabi.MapTaskTransferFailureV1(
		runtimeabi.MemoryRuntimeV2StatusBudgetExceeded, 256, 8192, original,
	)
	if err != nil || budget.TransferFailure != runtimeabi.TaskTransferDestinationBudgetV1 ||
		budget.Detail != 8192 || budget.Task != original {
		t.Fatalf("budget mapping = %#v, %v", budget, err)
	}
	busy, err := runtimeabi.MapTaskTransferFailureV1(
		runtimeabi.MemoryRuntimeV2StatusBusy, 256, 8192, original,
	)
	if err != nil || busy.TransferFailure != runtimeabi.TaskTransferDestinationBusyV1 ||
		busy.Detail != 0 || busy.Task != original {
		t.Fatalf("busy mapping = %#v, %v", busy, err)
	}
	if _, err = runtimeabi.MapTaskTransferFailureV1(
		runtimeabi.MemoryRuntimeV2StatusResourceExhausted, 256, 8192, original,
	); err == nil {
		t.Fatal("RESOURCE_EXHAUSTED became a public Task result")
	} else {
		var fault *runtimeabi.TaskResultContractFaultV1
		if !errors.As(err, &fault) || fault.RawStatus != runtimeabi.RawCallStatusCorruptV1 {
			t.Fatalf("RESOURCE_EXHAUSTED error = %T %v", err, err)
		}
	}
	for name, bounds := range map[string][2]uint64{
		"257 plan entries": {257, 8192},
		"8 MiB plus one":   {256, runtimeabi.TaskResultTransferMaxBytesV1 + 1},
	} {
		if _, err := runtimeabi.MapTaskTransferFailureV1(
			runtimeabi.MemoryRuntimeV2StatusBusy,
			uint32(bounds[0]),
			bounds[1],
			original,
		); err == nil {
			t.Fatalf("%s did not become a contract fault", name)
		} else {
			var fault *runtimeabi.TaskResultContractFaultV1
			if !errors.As(err, &fault) || fault.RawStatus != runtimeabi.RawCallStatusCorruptV1 {
				t.Fatalf("%s error = %T %v", name, err, err)
			}
		}
	}
}

func TestEveryRecoverableTaskOwnerReturnMutationRejectsBeforePublication(t *testing.T) {
	original := runtimeabi.TaskHandleV1{TaskSlot: 37, Generation: 0x1122334455667788}
	tests := []struct {
		name      string
		operation runtimeabi.TaskAcquireOperationV1
		outcome   runtimeabi.TaskAcquireOutcomeV1
		failure   runtimeabi.TaskTransferFailureV1
		detail    int32
		bytes     uint64
	}{
		{
			"destination budget", runtimeabi.TaskAcquireJoinV1,
			runtimeabi.TaskAcquireTransferBlockedV1,
			runtimeabi.TaskTransferDestinationBudgetV1, 4096, 4096,
		},
		{
			"destination busy", runtimeabi.TaskAcquireJoinV1,
			runtimeabi.TaskAcquireTransferBlockedV1,
			runtimeabi.TaskTransferDestinationBusyV1, 0, 4096,
		},
		{
			"timeout", runtimeabi.TaskAcquireJoinUntilV1,
			runtimeabi.TaskAcquireTimedOutV1, runtimeabi.TaskTransferNoneV1, 0, 0,
		},
		{
			"pending", runtimeabi.TaskAcquirePollV1,
			runtimeabi.TaskAcquirePendingV1, runtimeabi.TaskTransferNoneV1, 0, 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			valid, err := runtimeabi.NewTaskRecoverableAcquireResultV1(
				tc.operation, tc.outcome, tc.failure, tc.detail, tc.bytes, original,
			)
			if err != nil {
				t.Fatal(err)
			}
			mutations := map[string]func(*runtimeabi.TaskAcquireResultHeaderV1){
				"tag": func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.Outcome = runtimeabi.TaskAcquireCompletedV1
				},
				"flags": func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.Flags |= runtimeabi.TaskAcquireHasResultV1
				},
				"drop owner": func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.Task = runtimeabi.TaskHandleV1{}
				},
				"duplicate owner": func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.Flags |= runtimeabi.TaskAcquireHasResultV1
				},
				"slot substitute":  func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task.TaskSlot++ },
				"route substitute": func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task.RouteZero = 1 },
				"generation":       func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task.Generation++ },
				"result offset": func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.ResultOffset = runtimeabi.TaskAcquireResultHeaderSizeV1
				},
				"total bytes": func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.TotalBytes++ },
				"reserved":    func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.ReservedZero[0] = 1 },
			}
			if tc.failure == runtimeabi.TaskTransferDestinationBudgetV1 {
				mutations["logical bytes"] = func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Detail-- }
				mutations["failure tag"] = func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.TransferFailure = runtimeabi.TaskTransferDestinationBusyV1
				}
			} else if tc.failure == runtimeabi.TaskTransferDestinationBusyV1 {
				mutations["busy detail"] = func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Detail = 1 }
				mutations["failure tag"] = func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.TransferFailure = runtimeabi.TaskTransferDestinationBudgetV1
				}
			} else {
				mutations["detail"] = func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Detail = 1 }
				mutations["failure tag"] = func(h *runtimeabi.TaskAcquireResultHeaderV1) {
					h.TransferFailure = runtimeabi.TaskTransferDestinationBusyV1
				}
			}
			for name, mutate := range mutations {
				bad := valid
				mutate(&bad)
				if err := runtimeabi.ValidateTaskAcquireResultV1(
					tc.operation, original, tc.bytes, bad,
				); err == nil {
					t.Fatalf("accepted %s mutation: %#v", name, bad)
				}
			}
		})
	}
}

func TestTaskResultHeaderContractDigestAndMutationRejection(t *testing.T) {
	contract := runtimeabi.TaskResultHeaderPhysicalABIContractV1()
	if contract.Digest != "591668f1d210e217c10f75cf769453a8b49746b8eceb10d17fc1d10831dcd4aa" ||
		contract.TaskHandleSize != 16 || contract.TaskResultHeaderSize != 32 ||
		contract.TaskAcquireResultHeaderSize != 48 {
		t.Fatalf("Task-result contract = %#v", contract)
	}
	original := runtimeabi.TaskHandleV1{TaskSlot: 3, Generation: 5}
	header, err := runtimeabi.NewTaskRecoverableAcquireResultV1(
		runtimeabi.TaskAcquirePollV1,
		runtimeabi.TaskAcquirePendingV1,
		runtimeabi.TaskTransferNoneV1,
		0,
		0,
		original,
	)
	if err != nil {
		t.Fatal(err)
	}
	mutations := []func(*runtimeabi.TaskAcquireResultHeaderV1){
		func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Flags = 0 },
		func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task.TaskSlot++ },
		func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task.RouteZero = 1 },
		func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Task.Generation++ },
		func(h *runtimeabi.TaskAcquireResultHeaderV1) {
			h.TransferFailure = runtimeabi.TaskTransferDestinationBusyV1
		},
		func(h *runtimeabi.TaskAcquireResultHeaderV1) { h.Detail = 1 },
	}
	for index, mutate := range mutations {
		bad := header
		mutate(&bad)
		if err := runtimeabi.ValidateTaskAcquireResultV1(
			runtimeabi.TaskAcquirePollV1, original, 0, bad,
		); err == nil {
			t.Fatalf("mutation %d accepted: %#v", index, bad)
		}
	}

	budget, err := runtimeabi.NewTaskRecoverableAcquireResultV1(
		runtimeabi.TaskAcquireJoinV1,
		runtimeabi.TaskAcquireTransferBlockedV1,
		runtimeabi.TaskTransferDestinationBudgetV1,
		4096,
		4096,
		original,
	)
	if err != nil {
		t.Fatal(err)
	}
	budget.Detail--
	if err := runtimeabi.ValidateTaskAcquireResultV1(
		runtimeabi.TaskAcquireJoinV1, original, 4096, budget,
	); err == nil {
		t.Fatal("accepted destination_budget detail that did not equal logical bytes")
	}

	maxSlot := runtimeabi.TaskHandleV1{
		TaskSlot: runtimeabi.TaskSlotCountV1, Generation: 1,
	}
	if _, err := runtimeabi.EncodeTaskHandleV1(maxSlot); err != nil {
		t.Fatalf("maximum Task slot rejected: %v", err)
	}
	maxSlot.TaskSlot++
	if _, err := runtimeabi.EncodeTaskHandleV1(maxSlot); err == nil {
		t.Fatal("Task slot above the closed 4,096-row table was accepted")
	}

	overflow := runtimeabi.TaskAcquireResultHeaderV1{
		Outcome:      runtimeabi.TaskAcquireCompletedV1,
		Flags:        runtimeabi.TaskAcquireHasResultV1,
		ResultOffset: ^uint32(0) - 7,
		TotalBytes:   24,
	}
	if err := runtimeabi.ValidateTaskAcquireResultV1(
		runtimeabi.TaskAcquireJoinV1,
		original,
		0,
		overflow,
	); err == nil {
		t.Fatal("overflowing completed Task-result extent was accepted")
	}
}

func TestTaskResultRecordRoundTripsEveryTerminalAndRejectsMalformedLayouts(t *testing.T) {
	tests := []struct {
		name       string
		header     runtimeabi.TaskResultHeaderV1
		errorBytes uint32
	}{
		{
			name: "success",
			header: runtimeabi.TaskResultHeaderV1{
				Terminal: runtimeabi.TaskTerminalSuccessV1,
				Value:    17, TotalBytes: runtimeabi.TaskResultHeaderSizeV1,
			},
		},
		{
			name: "error",
			header: runtimeabi.TaskResultHeaderV1{
				Terminal: runtimeabi.TaskTerminalErrorV1,
				Flags:    runtimeabi.TaskResultHasErrorV1, Value: 23,
				ErrorOffset: runtimeabi.TaskResultHeaderSizeV1,
				TotalBytes:  runtimeabi.TaskResultHeaderSizeV1 + 16,
			},
			errorBytes: 16,
		},
		{
			name: "canceled",
			header: runtimeabi.TaskResultHeaderV1{
				Terminal:    runtimeabi.TaskTerminalCanceledV1,
				CancelCause: runtimeabi.TaskCancelRuntimeShutdownV1,
				TotalBytes:  runtimeabi.TaskResultHeaderSizeV1,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := runtimeabi.EncodeTaskResultHeaderV1(tc.header, tc.errorBytes)
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			decoded, err := runtimeabi.DecodeTaskResultHeaderV1(wire, tc.errorBytes)
			if err != nil {
				t.Fatalf("decode: %v", err)
			}
			if decoded != tc.header {
				t.Fatalf("round trip = %#v, want %#v", decoded, tc.header)
			}
		})
	}

	valid := tests[1].header
	mutations := []func(*runtimeabi.TaskResultHeaderV1){
		func(h *runtimeabi.TaskResultHeaderV1) { h.Terminal = 9 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.Flags = 0 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.CancelCause = runtimeabi.TaskCancelRequestedV1 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.ErrorOffset += 8 },
		func(h *runtimeabi.TaskResultHeaderV1) { h.TotalBytes-- },
		func(h *runtimeabi.TaskResultHeaderV1) { h.ReservedZero[0] = 1 },
	}
	for index, mutate := range mutations {
		bad := valid
		mutate(&bad)
		if err := runtimeabi.ValidateTaskResultHeaderV1(bad, 16); err == nil {
			t.Fatalf("Task result mutation %d accepted: %#v", index, bad)
		}
	}
}

func TestTaskOwnerReturnSumsHaveDistinctSourceLogicalAndPhysicalCallABIV3Identities(t *testing.T) {
	resultTypes := []string{
		"TaskJoinResult<app.Error>",
		"TaskJoinUntilResult<app.Error>",
		"TaskPollResult<app.Error>",
	}
	types := map[string]*semantics.TypeInfo{
		"Task<app.Error>":                {SlotCount: 2},
		"TaskJoinResult<app.Error>":      {SlotCount: 6},
		"TaskJoinUntilResult<app.Error>": {SlotCount: 6},
		"TaskPollResult<app.Error>":      {SlotCount: 6},
	}
	logical := map[string]struct{}{}
	physical := map[string]struct{}{}
	for index, resultType := range resultTypes {
		name := "app.tasks.acquire_" + string(rune('a'+index))
		abi, err := physicalabi.DeriveLinuxX64FunctionV3WithOwnerTokenMode(
			name,
			semantics.FuncSig{
				Public:              true,
				ParamNames:          []string{"task"},
				ParamTypes:          []string{"Task<app.Error>"},
				ParamOwnership:      []string{"consume"},
				ParamSlots:          2,
				ReturnType:          resultType,
				ReturnSlots:         6,
				ReturnRegionParam:   semantics.SummaryParamNone,
				ReturnResourceParam: semantics.SummaryParamNone,
				Effects:             []string{"mem"},
			},
			types,
			nil,
			true,
		)
		if err != nil {
			t.Fatalf("derive %s CallABI v3: %v", resultType, err)
		}
		if abi == nil || abi.Schema != callabi.LinuxX64CallABISchemaV3 ||
			!abi.RequiresMemDomain || abi.SRetFrame != nil ||
			abi.MemoryDomainSlot != 0 || abi.AllocatorAuthoritySlot != 1 ||
			abi.SourceValueBaseSlot != 2 {
			t.Fatalf("%s physical CallABI = %#v", resultType, abi)
		}
		if _, duplicate := logical[abi.LogicalDigest]; duplicate {
			t.Fatalf("%s reused logical CallABI identity %q", resultType, abi.LogicalDigest)
		}
		if _, duplicate := physical[abi.PhysicalDigest]; duplicate {
			t.Fatalf("%s reused physical CallABI identity %q", resultType, abi.PhysicalDigest)
		}
		logical[abi.LogicalDigest] = struct{}{}
		physical[abi.PhysicalDigest] = struct{}{}
	}
}
