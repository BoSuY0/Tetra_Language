package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureIdentityIsCompleteAndContainsNoVerdictAuthority(t *testing.T) {
	id := RoleIdentityV1{RoleID: "capture", SourceTreeSHA256: strings.Repeat("1", 64), BuildRecipeSHA256: strings.Repeat("2", 64), ExecutableSHA256: strings.Repeat("3", 64), ProcessIdentity: "pid:1"}
	if err := validateRoleIdentity(id); err != nil {
		t.Fatal(err)
	}
	manifest := RawCaptureV1{Schema: rawCaptureSchema, TaskID: "WK-EXE-03", CaptureIdentity: id}
	encoded, err := canonicalBytes(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "verdict") || strings.Contains(string(encoded), `"pass"`) {
		t.Fatalf("capture gained forbidden verdict authority: %s", encoded)
	}
}

func TestCaptureRejectsRawOrRepositoryAsIdentityOutput(t *testing.T) {
	repo := t.TempDir()
	raw := t.TempDir()
	for _, out := range []string{filepath.Join(repo, "verdict.json"), filepath.Join(raw, "verdict.json")} {
		if err := validateDisjointOutput(repo, raw, out); err == nil {
			t.Fatalf("accepted cross-write output %s", out)
		}
	}
}

func TestProofAuthorityBindingsDecodeSnakeCaseFields(t *testing.T) {
	digest := strings.Repeat("a", 64)
	proof := []byte(`{"proof_profile":{"proof_profile_sha256":"` + digest + `"},"proof_contracts":[{"task_id":"WK-EXE-03","task_semantic_sha256":"` + digest + `"}]}`)
	cases := []byte(`{"task_case_manifests":[{"task_id":"WK-EXE-03","expanded_case_manifest_sha256":"` + digest + `"}]}`)
	semantic, profile, manifest, err := proofAuthorityBindings(proof, cases, "WK-EXE-03")
	if err != nil {
		t.Fatal(err)
	}
	if semantic != digest || profile != digest || manifest != digest {
		t.Fatalf("bindings = %s/%s/%s", semantic, profile, manifest)
	}
}
