package main

import (
	"path/filepath"
	"testing"
)

func TestValidateCurrentEvidenceAndRejectMissingPassingGate(t *testing.T) {
	repo := filepath.Join("..", "..", "..")
	report := filepath.Join("reports", "toon-v33-conformance", "report.json")
	if err := validate(repo, report); err != nil {
		t.Fatal(err)
	}
	if err := validateClaimResults(nil); err == nil {
		t.Fatal("accepted conformance claim without every passing result")
	}
}

func TestDirtyOutsideEvidenceAllowsOnlyEvidenceAndGeneratedDumps(t *testing.T) {
	if dirtyOutsideAllowedPaths([]byte(" M reports/toon-v33-conformance/report.json\n D dumps/generated.md\n"), "reports/toon-v33-conformance") {
		t.Fatal("evidence-only update was treated as implementation dirtiness")
	}
	if !dirtyOutsideAllowedPaths([]byte(" M internal/toon/toon.go\n"), "reports/toon-v33-conformance") {
		t.Fatal("implementation dirtiness was ignored")
	}
	if pathsOutsideEvidence([]byte("reports/toon-v33-conformance/report.json\n"), "reports/toon-v33-conformance") {
		t.Fatal("evidence-only commit was rejected")
	}
}
