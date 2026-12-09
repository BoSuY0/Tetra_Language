package physicalabi

import "fmt"

const (
	StructuredScopePhysicalABISchemaV1 = "tetra.actor.structured-scope.physical-abi.v1"
	StructuredScopePhysicalABIDigestV1 = "09bf882f9b35f6001fa138e33b21ab97" +
		"54c8fd8f11ce827e20e6d47ade253736"
	StructuredScopeObjectContractDigestV1 = "202fe4dbeafe1daa895b06502d604616" +
		"73892ed1df6229a06533e330dbd5eb89"
	StructuredScopeRuntimeSourceAPIDigestV1 = "0fd516062ea487887cfbf2e5482d90b2" +
		"7158c43478272b373cc4b391edb09bb9"
	StructuredScopeTransferPlanDigestV1 = "95c141978ce84dbd869dcfd70cbd4a3e" +
		"d28e6786d759e7e4e8890b832ebd0b20"
	StructuredScopeMaxTransferEntriesV1 = 256
	StructuredScopeMaxTransferBytesV1   = 8 * 1024 * 1024
)

type StructuredScopeTaskHandleV1 struct {
	TaskSlot       uint32
	RouteZero      uint32
	FullGeneration uint64
}

func (handle StructuredScopeTaskHandleV1) IsZero() bool {
	return handle.TaskSlot == 0 && handle.RouteZero == 0 && handle.FullGeneration == 0
}

type StructuredScopeAcquireOutcomeV1 uint32

const (
	StructuredScopeAcquireCompletedV1 StructuredScopeAcquireOutcomeV1 = iota
	StructuredScopeAcquirePendingV1
	StructuredScopeAcquireTimedOutV1
	StructuredScopeAcquireTransferBlockedV1
	StructuredScopeAcquireWaitResourceExhaustedV1
)

type StructuredScopeTransferFailureV1 uint32

const (
	StructuredScopeTransferNoneV1 StructuredScopeTransferFailureV1 = iota
	StructuredScopeTransferDestinationBudgetV1
	StructuredScopeTransferDestinationBusyV1
)

const (
	StructuredScopeAcquireHasTaskV1            uint32 = 1
	StructuredScopeAcquireHasResultV1          uint32 = 2
	StructuredScopeAcquireHasTransferFailureV1 uint32 = 4
)

type StructuredScopeAcquireHeaderV1 struct {
	Outcome         StructuredScopeAcquireOutcomeV1
	Flags           uint32
	Detail          int32
	TransferFailure StructuredScopeTransferFailureV1
	Task            StructuredScopeTaskHandleV1
	ResultOffset    uint32
	TotalBytes      uint32
}

// ValidateStructuredScopeP24V1 enforces the owner-return mapping from P24.
// Every recoverable non-completed result owns the byte-identical input Task.
func ValidateStructuredScopeP24V1(
	header StructuredScopeAcquireHeaderV1,
	input StructuredScopeTaskHandleV1,
) error {
	if input.IsZero() || input.RouteZero != 0 {
		return fmt.Errorf("structured scope P24: input Task handle is stale or malformed")
	}
	sameTask := header.Task == input
	switch header.Outcome {
	case StructuredScopeAcquireCompletedV1:
		if header.Flags != StructuredScopeAcquireHasResultV1 || !header.Task.IsZero() ||
			header.TransferFailure != StructuredScopeTransferNoneV1 ||
			header.ResultOffset == 0 {
			return fmt.Errorf("structured scope P24: completed mapping is invalid")
		}
	case StructuredScopeAcquirePendingV1, StructuredScopeAcquireTimedOutV1,
		StructuredScopeAcquireWaitResourceExhaustedV1:
		if header.Flags != StructuredScopeAcquireHasTaskV1 || !sameTask ||
			header.TransferFailure != StructuredScopeTransferNoneV1 ||
			header.ResultOffset != 0 || header.Detail != 0 {
			return fmt.Errorf("structured scope P24: recoverable mapping did not return the same Task")
		}
	case StructuredScopeAcquireTransferBlockedV1:
		if header.Flags != StructuredScopeAcquireHasTaskV1|
			StructuredScopeAcquireHasTransferFailureV1 || !sameTask ||
			header.ResultOffset != 0 {
			return fmt.Errorf("structured scope P24: transfer backpressure did not return the same Task")
		}
		switch header.TransferFailure {
		case StructuredScopeTransferDestinationBudgetV1:
			if header.Detail <= 0 {
				return fmt.Errorf("structured scope P24: destination budget detail is not logical bytes")
			}
		case StructuredScopeTransferDestinationBusyV1:
			if header.Detail != 0 {
				return fmt.Errorf("structured scope P24: destination busy detail is nonzero")
			}
		default:
			return fmt.Errorf("structured scope P24: unknown transfer failure")
		}
	default:
		return fmt.Errorf("structured scope P24: unknown acquire outcome %d", header.Outcome)
	}
	return nil
}

type StructuredScopeProviderStatusV1 uint32

const (
	StructuredScopeProviderOKV1 StructuredScopeProviderStatusV1 = iota
	StructuredScopeProviderBudgetExceededV1
	StructuredScopeProviderBusyV1
	StructuredScopeProviderResourceExhaustedV1
)

func MapStructuredScopeTransferFailureV1(
	status StructuredScopeProviderStatusV1,
	logicalBytes int32,
	input StructuredScopeTaskHandleV1,
) (StructuredScopeAcquireHeaderV1, error) {
	header := StructuredScopeAcquireHeaderV1{
		Outcome: StructuredScopeAcquireTransferBlockedV1,
		Flags: StructuredScopeAcquireHasTaskV1 |
			StructuredScopeAcquireHasTransferFailureV1,
		Task: input,
	}
	switch status {
	case StructuredScopeProviderBudgetExceededV1:
		if logicalBytes <= 0 || logicalBytes > StructuredScopeMaxTransferBytesV1 {
			return StructuredScopeAcquireHeaderV1{}, fmt.Errorf(
				"structured scope P24: invalid logical byte count",
			)
		}
		header.TransferFailure = StructuredScopeTransferDestinationBudgetV1
		header.Detail = logicalBytes
	case StructuredScopeProviderBusyV1:
		header.TransferFailure = StructuredScopeTransferDestinationBusyV1
	case StructuredScopeProviderResourceExhaustedV1:
		return StructuredScopeAcquireHeaderV1{}, fmt.Errorf(
			"structured scope P24: RESOURCE_EXHAUSTED for a capped plan is corruption",
		)
	default:
		return StructuredScopeAcquireHeaderV1{}, fmt.Errorf(
			"structured scope P24: provider status %d is not recoverable",
			status,
		)
	}
	if err := ValidateStructuredScopeP24V1(header, input); err != nil {
		return StructuredScopeAcquireHeaderV1{}, err
	}
	return header, nil
}
