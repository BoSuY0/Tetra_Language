package t4iface

import (
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/semantics/model"
)

const StructuredScopeInterfaceSchemaV1 = "tetra.interface.structured-scope.v1"

const (
	structuredScopePhysicalABISchemaV1 = "tetra.actor.structured-scope.physical-abi.v1"
	structuredScopePhysicalABIDigestV1 = "09bf882f9b35f6001fa138e33b21ab97" +
		"54c8fd8f11ce827e20e6d47ade253736"
	structuredScopeTransferPlanDigestV1 = "95c141978ce84dbd869dcfd70cbd4a3e" +
		"d28e6786d759e7e4e8890b832ebd0b20"
)

type StructuredScopeIdentityV1 struct {
	Schema               string `json:"schema"`
	SourceAPISchema      string `json:"source_api_schema"`
	SourceAPIDigest      string `json:"source_api_sha256"`
	PhysicalABISchema    string `json:"physical_abi_schema"`
	PhysicalABIDigest    string `json:"physical_abi_sha256"`
	ObjectContractDigest string `json:"object_contract_sha256"`
	TransferPlanDigest   string `json:"transfer_plan_sha256"`
	RequirementBit       uint32 `json:"requirement_bit"`
	ObjectKind           uint32 `json:"object_kind"`
}

type StructuredScopeInterfaceIdentityV1 = StructuredScopeIdentityV1
type scopeIDV1 = StructuredScopeIdentityV1

func CurrentStructuredScopeInterfaceIdentityV1() StructuredScopeIdentityV1 {
	return StructuredScopeIdentityV1{
		Schema:               StructuredScopeInterfaceSchemaV1,
		SourceAPISchema:      model.ActorTaskSourceAPISchemaV1,
		SourceAPIDigest:      model.ActorTaskSourceAPIDigestV1,
		PhysicalABISchema:    structuredScopePhysicalABISchemaV1,
		PhysicalABIDigest:    structuredScopePhysicalABIDigestV1,
		ObjectContractDigest: tobj.StructuredScopeObjectDigestV1,
		TransferPlanDigest:   structuredScopeTransferPlanDigestV1,
		RequirementBit:       tobj.StructuredScopeRequirementBitV1,
		ObjectKind:           tobj.StructuredScopeObjectKindV1,
	}
}

func BindStructuredScopeInterfaceIdentityV1(report *InterfaceFunctionContractsV1) {
	if report == nil {
		return
	}
	identity := CurrentStructuredScopeInterfaceIdentityV1()
	report.StructuredScope = &identity
}

func CloneStructuredScopeInterfaceIdentityV1(
	identity *StructuredScopeInterfaceIdentityV1,
) *StructuredScopeInterfaceIdentityV1 {
	if identity == nil {
		return nil
	}
	clone := *identity
	return &clone
}

func ValidateStructuredScopeInterfaceIdentityV1(
	identity *StructuredScopeInterfaceIdentityV1,
) error {
	if identity == nil {
		return nil
	}
	want := CurrentStructuredScopeInterfaceIdentityV1()
	if *identity != want {
		return fmt.Errorf(
			"interface structured-scope identity is stale or incomplete",
		)
	}
	return nil
}
