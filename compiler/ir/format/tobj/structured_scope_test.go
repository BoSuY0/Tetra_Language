package tobj

import (
	"strings"
	"testing"
)

func TestRequirement14ProjectsKind26AndFullClosure(t *testing.T) {
	profile, err := StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatalf("StructuredScopeRequirementProfileV1: %v", err)
	}
	if uint64(ObjectRequirementStructuredScopeV1) != uint64(1)<<StructuredScopeRequirementBitV1 ||
		uint32(ObjectContractActorStructuredScopeV1) != StructuredScopeObjectKindV1 {
		t.Fatalf("structured bit/kind numbering changed")
	}
	if err := ValidateStructuredScopeRequirementProfileV1(profile); err != nil {
		t.Fatalf("ValidateStructuredScopeRequirementProfileV1: %v", err)
	}
	reloc := StructuredScopeContractRelocationV1(8)
	if err := ValidateStructuredScopeContractRelocationV1(reloc); err != nil {
		t.Fatalf("ValidateStructuredScopeContractRelocationV1: %v", err)
	}
}

func TestRequirement14RejectsMissingKind26AndStaleDigest(t *testing.T) {
	profile, err := StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	missing := CloneObjectRequirementProfileV1(profile)
	for i, row := range missing.Rows {
		if row.Kind == ObjectContractActorStructuredScopeV1 {
			missing.Rows = append(missing.Rows[:i], missing.Rows[i+1:]...)
			break
		}
	}
	if err := ValidateStructuredScopeRequirementProfileV1(missing); err == nil ||
		!strings.Contains(err.Error(), "digest-row identity") {
		t.Fatalf("missing k26 error = %v", err)
	}
	stale := CloneObjectRequirementProfileV1(profile)
	for i := range stale.Rows {
		if stale.Rows[i].Kind == ObjectContractActorStructuredScopeV1 {
			stale.Rows[i].Digest[0] ^= 1
			break
		}
	}
	if err := ValidateStructuredScopeRequirementProfileV1(stale); err == nil {
		t.Fatalf("stale k26 digest accepted")
	}
	badReloc := StructuredScopeContractRelocationV1(8)
	badReloc.Addend = 1
	if err := ValidateStructuredScopeContractRelocationV1(badReloc); err == nil {
		t.Fatalf("k26 relocation addend accepted")
	}
}
