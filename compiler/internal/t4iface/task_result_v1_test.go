package t4iface

import (
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/semantics/model"
)

func TestT4V6BindsEachTaskOwnerReturnSumToSourceAndCallABIV3Identity(t *testing.T) {
	resultTypes := []string{
		"TaskJoinResult<app.Error>",
		"TaskJoinUntilResult<app.Error>",
		"TaskPollResult<app.Error>",
	}
	report := InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV6,
		Module:                "app.tasks",
		ReleaseABI:            "tetra.release-abi.v1",
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: emptyReleasePoolForT4ITest(),
	}
	logicalIdentities := make(map[string]struct{}, len(resultTypes))
	for index, resultType := range resultTypes {
		name := "app.tasks.acquire_" + string(rune('a'+index))
		contract, err := model.ProjectFunctionContractV1(name, model.FuncSig{
			Public:              true,
			ParamNames:          []string{"task"},
			ParamTypes:          []string{"Task<app.Error>"},
			ParamOwnership:      []string{"consume"},
			ParamSlots:          2,
			ReturnType:          resultType,
			ReturnSlots:         6,
			ReturnRegionParam:   model.SummaryParamNone,
			ReturnResourceParam: model.SummaryParamNone,
			Effects:             []string{"mem"},
		})
		if err != nil {
			t.Fatalf("project %s: %v", resultType, err)
		}
		if contract.ActorTask == nil ||
			contract.ActorTask.SourceAPISchema != model.ActorTaskSourceAPISchemaV1 ||
			contract.ActorTask.SourceAPIDigest != model.ActorTaskSourceAPIDigestV1 {
			t.Fatalf("%s source identity = %#v", resultType, contract.ActorTask)
		}
		logical, err := callabi.DeriveLogicalCallABIDigestV3(
			callabi.LogicalCallABIRequestV3{
				FunctionContractDigest: contract.Digest,
				RequiresMemDomain:      true,
			},
		)
		if err != nil {
			t.Fatalf("derive %s logical CallABI: %v", resultType, err)
		}
		if _, duplicate := logicalIdentities[logical]; duplicate {
			t.Fatalf("Task owner-return sums share logical CallABI identity %q", logical)
		}
		logicalIdentities[logical] = struct{}{}
		report.Functions = append(report.Functions, InterfaceFunctionContractV1{
			Name:                 name,
			Digest:               contract.Digest,
			RequiresMemDomain:    true,
			LogicalCallABIDigest: logical,
			Contract:             contract,
		})
	}
	block, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("encode Task result T4 v6: %v", err)
	}
	decoded, err := DecodeInterfaceContractBlock(block)
	if err != nil {
		t.Fatalf("decode Task result T4 v6: %v", err)
	}
	if len(decoded.Functions) != len(resultTypes) {
		t.Fatalf("Task result T4 function count = %d, want %d", len(decoded.Functions), len(resultTypes))
	}

	tampered := decoded
	tampered.Functions = append([]InterfaceFunctionContractV1(nil), decoded.Functions...)
	tampered.Functions[0].Contract.Result.Type = "TaskPollResult<app.Error>"
	if err := ValidateInterfaceContractBlock(tampered); err == nil {
		t.Fatal("T4 v6 accepted a substituted Task owner-return sum identity")
	}
}
