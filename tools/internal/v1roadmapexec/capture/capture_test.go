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
