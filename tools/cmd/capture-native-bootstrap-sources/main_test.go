package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsLiveCaptureWithoutCapability(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"--mode", "live", "--site", "intel"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "CAPABILITY_RECEIPT_REQUIRED") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunFixtureProducesNonPromotingReceipt(t *testing.T) {
	root := filepath.Join("testdata", "valid")
	out := filepath.Join(t.TempDir(), "capture.json")
	var stdout, stderr bytes.Buffer
	err := run([]string{
		"--mode", "fixture", "--site", "intel",
		"--source-lock", filepath.Join(root, "source-lock.json"),
		"--capability-receipt", filepath.Join(root, "capability-intel.json"),
		"--fixture-root", root, "--out", out,
	}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"promotion_eligible":false`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRunRejectsCredentialAndAuthenticationDowngradeFixtures(t *testing.T) {
	root := filepath.Join("testdata", "valid")
	negative := filepath.Join("testdata", "negative")
	for _, testCase := range []struct {
		name     string
		extra    []string
		expected string
	}{
		{"credential", []string{"--capability-receipt", filepath.Join(negative, "capability-credential.json")}, "CAPABILITY_SCOPE_INVALID"},
		{"authentication", []string{"--authentication-matrix", filepath.Join(negative, "authentication-mode-downgrade.json")}, "SOURCE_ATTESTATION_INVALID"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			args := []string{
				"--mode", "fixture", "--site", "intel",
				"--source-lock", filepath.Join(root, "source-lock.json"),
				"--capability-receipt", filepath.Join(root, "capability-intel.json"),
				"--authentication-matrix", filepath.Join(root, "authentication-matrix.json"),
				"--fixture-root", root, "--out", filepath.Join(t.TempDir(), "capture.json"),
			}
			args = append(args, testCase.extra...)
			var stdout, stderr bytes.Buffer
			err := run(args, &stdout, &stderr)
			if err == nil || !strings.Contains(err.Error(), testCase.expected) {
				t.Fatalf("error = %v, want %s", err, testCase.expected)
			}
		})
	}
}
