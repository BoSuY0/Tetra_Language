package testall

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullSafetyCoverageRequiresTheCurrentCanonicalSuite(t *testing.T) {
	t.Parallel()
	for _, canonicalPass := range []bool{true, false} {
		name, exit, want := "pass", "0", "pass"
		if !canonicalPass {
			name, exit, want = "fail", "1", "fail"
		}
		t.Run(name, func(t *testing.T) {
			root := testAllFakeRepo(t, false)
			canonicalLog := filepath.Join(root, "canonical.log")
			goLog := filepath.Join(root, "go.log")
			if err := os.WriteFile(filepath.Join(root, "scripts", "ci", "test.sh"),
				shellScript("#!/usr/bin/env bash", "set -euo pipefail",
					`printf 'ran\n' >> canonical.log`, "bash bin/emit-go-events", "exit "+exit),
				0o755); err != nil {
				t.Fatal(err)
			}
			out, err := runTestAll(t, root, []string{"TETRA_FAKE_GO_LOG=" + goLog},
				"--full", "--keep-going", "--json-only", "--report-dir", filepath.Join(root, "report"))
			if (err == nil) != canonicalPass {
				t.Fatalf("full result = %v:\n%s", err, out)
			}
			calls, err := os.ReadFile(canonicalLog)
			if err != nil || string(calls) != "ran\n" {
				t.Fatalf("canonical suite calls = %q, err=%v", calls, err)
			}
			summary := decodeTestAllSummary(t, out)
			found := false
			for _, step := range summary.Steps {
				if step.Name == "safety readiness evidence" {
					found = true
					if step.Status != want {
						t.Fatalf("safety status = %s, want %s", step.Status, want)
					}
				}
			}
			if !found {
				t.Fatal("safety readiness stage is missing")
			}
			calls, err = os.ReadFile(goLog)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(calls), "test ./compiler/... -run Ownership|") {
				t.Fatal("full mode repeated the canonical safety tests")
			}
		})
	}
}
