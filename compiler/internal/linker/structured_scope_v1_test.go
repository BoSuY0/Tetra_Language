package linker

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
)

func TestStructuredScopeLinkerRejectsMissingKind26BeforeCodeSelection(t *testing.T) {
	profile, err := tobj.StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "structured", RequirementProfile: &profile,
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32,
			Name: "__tetra_task_join_scoped_v1",
		}},
	}
	err = linkcore.ValidateStructuredScopeObjectV1(obj)
	if err == nil || !strings.Contains(err.Error(), "reserved k26") {
		t.Fatalf("missing k26 error = %v", err)
	}
	obj.Relocs = append(obj.Relocs, tobj.StructuredScopeContractRelocationV1(0))
	if err := linkcore.ValidateStructuredScopeObjectV1(obj); err != nil {
		t.Fatalf("valid structured object: %v", err)
	}
}
