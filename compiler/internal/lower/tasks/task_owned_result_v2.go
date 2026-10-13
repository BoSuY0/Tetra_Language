package tasks

import (
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

// OwnedResultPlanV2 describes the first closed result carrier. A plan alone
// is not admission: lowering also needs a selected authenticated Task entry,
// one physical result token, and the caller's exact owner pair on join.
type OwnedResultPlanV2 struct {
	ResultType      string
	LogicalWords    uint32
	PhysicalWords   uint32
	TransferEntries uint32
	ResultBytes     uint32
	EnvelopeBytes   uint32
	PointerWord     uint32
	LengthWord      uint32
	TokenWord       uint32
}

func PlanOwnedResultV2(
	typeName, ownership string, explicitV2 bool,
) (OwnedResultPlanV2, error) {
	if !explicitV2 {
		return OwnedResultPlanV2{}, fmt.Errorf(
			"task owned result v2 requires explicit --memory-runtime-v2 on linux-x64")
	}
	if ownership == "borrow" || ownership == "inout" {
		return OwnedResultPlanV2{}, fmt.Errorf("task owned result v2 refuses a borrowed result")
	}
	if ownership != "" && ownership != "owned" && ownership != "consume" {
		return OwnedResultPlanV2{}, fmt.Errorf(
			"task owned result v2: unsupported result ownership %q", ownership)
	}
	if typeName != "[]u8" {
		return OwnedResultPlanV2{}, fmt.Errorf(
			"task owned result v2: result %q is not lowered; "+
				"the first carrier supports only owned []u8", typeName)
	}
	envelope, err := runtimeabi.TaskResultEnvelopeBytesV2(1, 24)
	if err != nil {
		return OwnedResultPlanV2{}, err
	}
	return OwnedResultPlanV2{
		ResultType: typeName, LogicalWords: 2, PhysicalWords: 3,
		TransferEntries: 1, ResultBytes: 24, EnvelopeBytes: envelope,
		PointerWord: 0, LengthWord: 1, TokenWord: 2,
	}, nil
}
