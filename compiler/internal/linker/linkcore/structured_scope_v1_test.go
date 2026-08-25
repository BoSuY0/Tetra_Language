package linkcore

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestStructuredScopeLinkerAcceptsRequirement14Kind26AndRelocation(t *testing.T) {
	profile, err := tobj.StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "structured", RequirementProfile: &profile,
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocCallRel32, Name: "__tetra_task_join_scoped_v1"},
			tobj.StructuredScopeContractRelocationV1(4),
		},
	}
	if err := ValidateStructuredScopeObjectV1(obj); err != nil {
		t.Fatalf("ValidateStructuredScopeObjectV1: %v", err)
	}
}

func TestStructuredScopeLinkerRejectsMissingRequirement14OrKind26(t *testing.T) {
	plain, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "structured", RequirementProfile: &plain,
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, Name: "__tetra_task_join_scoped_v1",
		}},
	}
	if err := ValidateStructuredScopeObjectV1(obj); err == nil ||
		!strings.Contains(err.Error(), "missing bit") {
		t.Fatalf("missing requirement error = %v", err)
	}
	profile, err := tobj.StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	obj.RequirementProfile = &profile
	if err := ValidateStructuredScopeObjectV1(obj); err == nil ||
		!strings.Contains(err.Error(), "reserved k26") {
		t.Fatalf("missing k26 error = %v", err)
	}
}
