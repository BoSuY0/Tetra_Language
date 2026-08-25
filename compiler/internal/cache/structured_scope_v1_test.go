package cache

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestStructuredScopeCacheAndLTOPreserveExactIdentity(t *testing.T) {
	profile, err := tobj.StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := BuildStructuredScopeCacheIdentityV1(profile)
	if err != nil {
		t.Fatalf("BuildStructuredScopeCacheIdentityV1: %v", err)
	}
	if identity.Kind26Digest != "sha256:"+tobj.StructuredScopeObjectDigestV1 ||
		identity.ObjectTableHash == "" {
		t.Fatalf("structured cache identity = %#v", identity)
	}
	summary, err := BuildIncrementalModuleSummary(IncrementalModuleSummaryInput{
		Module: "lib.structured", Target: "linux-x64",
		Source: []byte("structured"), PublicAPIHash: "sha256:" + strings.Repeat("0", 64),
		RequirementProfile: profile,
	})
	if err != nil {
		t.Fatalf("BuildIncrementalModuleSummary: %v", err)
	}
	if err := ValidateStructuredScopeIncrementalSummaryV1(summary); err != nil {
		t.Fatalf("ValidateStructuredScopeIncrementalSummaryV1: %v", err)
	}
}

func TestStructuredScopeCacheRejectsMissingBitAndStaleKind26(t *testing.T) {
	plain, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildStructuredScopeCacheIdentityV1(plain); err == nil ||
		!strings.Contains(err.Error(), "missing bit") {
		t.Fatalf("missing requirement error = %v", err)
	}
	profile, err := tobj.StructuredScopeRequirementProfileV1("linux-x64")
	if err != nil {
		t.Fatal(err)
	}
	summary, err := BuildIncrementalModuleSummary(IncrementalModuleSummaryInput{
		Module: "lib.structured", Target: "linux-x64", Source: []byte("x"),
		PublicAPIHash: "sha256:" + strings.Repeat("0", 64), RequirementProfile: profile,
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range summary.ObjectContractRows {
		if summary.ObjectContractRows[i].Kind == uint32(tobj.ObjectContractActorStructuredScopeV1) {
			summary.ObjectContractRows[i].Digest = "sha256:" + strings.Repeat("0", 64)
		}
	}
	if err := ValidateStructuredScopeIncrementalSummaryV1(summary); err == nil ||
		!strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale summary error = %v", err)
	}
}
