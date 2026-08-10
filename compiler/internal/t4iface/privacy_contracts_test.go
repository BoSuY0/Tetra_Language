package t4iface

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

func TestInterfaceContractV6BindsPrivacySummary(t *testing.T) {
	contract, err := model.ProjectFunctionContractV1(
		"lib.privacy.reveal",
		model.FuncSig{
			Public:              true,
			ParamNames:          []string{"value"},
			ParamTypes:          []string{"secret.i32"},
			ParamSlots:          1,
			ReturnType:          "i32",
			ReturnSlots:         1,
			ReturnRegionParam:   model.SummaryParamNone,
			ReturnResourceParam: model.SummaryParamNone,
			Privacy: &model.FunctionPrivacySummaryV1{
				Result: model.PrivacyValueContractV1{
					Class:            model.PrivacyClassSecretV1,
					PurposeMask:      model.PrivacyAllProductionPurposesV1,
					ParameterSources: []int{0},
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	report := InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV6,
		Module:                "lib.privacy",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: emptyReleasePoolForT4ITest(),
		Functions: []InterfaceFunctionContractV1{{
			Name:     contract.Name,
			Digest:   contract.Digest,
			Contract: contract,
		}},
	}
	raw, err := EncodeInterfaceContractBlock(report)
	if err != nil {
		t.Fatalf("EncodeInterfaceContractBlock: %v", err)
	}
	if !strings.Contains(string(raw), ContractBlockBeginV6) ||
		!strings.Contains(string(raw), ContractBlockEndV6) {
		t.Fatalf("v6 markers missing:\n%s", raw)
	}
	decoded, err := DecodeInterfaceContractBlock(raw)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	privacy := decoded.Functions[0].Contract.Privacy
	if privacy.Digest != contract.Privacy.Digest ||
		privacy.PurposeRegistrySHA256 != model.PrivacyPurposeRegistrySHA256V1 ||
		privacy.SinkPolicySHA256 != model.PrivacySinkPolicySHA256V1 {
		t.Fatalf("decoded privacy summary = %#v", privacy)
	}

	tampered := report
	tampered.Functions = append([]InterfaceFunctionContractV1(nil), report.Functions...)
	tampered.Functions[0].Contract.Privacy.Result.Class = model.PrivacyClassPublicV1
	if _, err := EncodeInterfaceContractBlock(tampered); err == nil ||
		!strings.Contains(err.Error(), "privacy summary digest mismatch") {
		t.Fatalf("tampered privacy error = %v", err)
	}
}

func TestInterfaceContractV6RejectsV5BeforePayloadUse(t *testing.T) {
	report := InterfaceFunctionContractsV1{
		Schema:                InterfaceContractsSchemaV5,
		Module:                "lib.stale",
		ReleaseABI:            releasecontract.ReleaseABIV1,
		OwnerTokenABI:         callabi.OwnerTokenABIContractSchemaV1,
		MemoryCallABI:         callabi.MemoryCallABIContractDigestV3,
		ReleaseDescriptorPool: emptyReleasePoolForT4ITest(),
	}
	if _, err := EncodeInterfaceContractBlock(report); err == nil ||
		!strings.Contains(err.Error(), "stale; regenerate for v6") {
		t.Fatalf("stale v5 error = %v", err)
	}
}
