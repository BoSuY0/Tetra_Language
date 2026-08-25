package tobj

import (
	"encoding/hex"
	"fmt"
)

const (
	StructuredScopeRequirementBitV1 = 14
	StructuredScopeObjectKindV1     = 26
	StructuredScopeObjectDigestV1   = "202fe4dbeafe1daa895b06502d604616" +
		"73892ed1df6229a06533e330dbd5eb89"
)

func StructuredScopeRequirementProfileV1(
	target string,
) (ObjectRequirementProfileV1, error) {
	profile, err := NewObjectRequirementProfileV1(
		target,
		ObjectRequirementStructuredScopeV1,
	)
	if err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	if err := ValidateStructuredScopeRequirementProfileV1(profile); err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	return profile, nil
}

func ValidateStructuredScopeRequirementProfileV1(
	profile ObjectRequirementProfileV1,
) error {
	if err := ValidateObjectRequirementProfileV1(profile); err != nil {
		return err
	}
	required := []ObjectRequirementV1{
		ObjectRequirementUsesMemoryV1,
		ObjectRequirementKernelMemrtV1,
		ObjectRequirementTaskResultV1,
		ObjectRequirementOwnerActorTaskV1,
		ObjectRequirementRuntimeHandle3V1,
		ObjectRequirementRuntimeHandle5V1,
		ObjectRequirementStructuredScopeV1,
		ObjectRequirementActorEntryABIV1,
		ObjectRequirementActorRuntimeIntegratedV1,
	}
	for _, requirement := range required {
		if !profile.HasRequirement(requirement) {
			return fmt.Errorf(
				"structured scope TOBJ v8: requirement closure is missing bit %#x",
				uint64(requirement),
			)
		}
	}
	if !profile.HasRow(ObjectContractActorStructuredScopeV1) {
		return fmt.Errorf("structured scope TOBJ v8: object row kind 26 is missing")
	}
	for _, row := range profile.Rows {
		if row.Kind != ObjectContractActorStructuredScopeV1 {
			continue
		}
		if hex.EncodeToString(row.Digest[:]) != StructuredScopeObjectDigestV1 {
			return fmt.Errorf("structured scope TOBJ v8: object row kind 26 digest is stale")
		}
		return nil
	}
	return fmt.Errorf("structured scope TOBJ v8: object row kind 26 is missing")
}

func StructuredScopeContractRelocationV1(at uint32) Reloc {
	return Reloc{
		Kind: RelocRDataDisp32,
		At:   at,
		Name: ObjectContractKindSymbolV1(ObjectContractActorStructuredScopeV1),
	}
}

func ValidateStructuredScopeContractRelocationV1(reloc Reloc) error {
	if reloc.Kind != RelocRDataDisp32 ||
		reloc.Name != ObjectContractKindSymbolV1(ObjectContractActorStructuredScopeV1) ||
		reloc.Addend != 0 {
		return fmt.Errorf("structured scope TOBJ v8: reserved k26 relocation is missing or malformed")
	}
	return nil
}
