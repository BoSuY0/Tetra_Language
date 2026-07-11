package fuzz

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type assuranceReport struct {
	EvidenceVersion int    `json:"evidence_version"`
	RepoHEAD        string `json:"repo_head"`
	Claim           string `json:"claim"`
	Profile         string `json:"profile"`
	Results         []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"results"`
}

func TestJSONTOONAssuranceRunnerWritesValidatedLiveReport(t *testing.T) {
	report, _, output := runAssuranceWithFakeGo(t, "")
	if report.EvidenceVersion != 2 || report.Claim != "toon-v3.3.0-assurance" ||
		report.Profile != "pr" || len(report.Results) != 9 {
		t.Fatalf("unexpected assurance report: %+v\n%s", report, output)
	}
	for _, result := range report.Results {
		if result.Name == "" || result.Status != "pass" {
			t.Fatalf("unexpected assurance result: %+v", result)
		}
	}
}

func TestJSONTOONAssuranceRunnerPersistsButRejectsFailedEvidence(t *testing.T) {
	report, runErr, output := runAssuranceWithFakeGo(t, "FuzzParseValueView")
	if runErr == nil {
		t.Fatalf("assurance runner accepted a failed required target\n%s", output)
	}
	var sawFailure bool
	for _, result := range report.Results {
		if result.Name == "fuzz-json-view" && result.Status == "fail" {
			sawFailure = true
		}
	}
	if !sawFailure {
		t.Fatalf("failed report did not preserve target failure: %+v\n%s", report, output)
	}
}

func runAssuranceWithFakeGo(t *testing.T, failPattern string) (assuranceReport, error, string) {
	t.Helper()
	root := repoRoot(t)
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeGo := filepath.Join(binDir, "go")
	script := `#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  *validate-toon-v33-conformance*) exec "$ASSURANCE_REAL_GO" "$@" ;;
esac
if [[ -n "${ASSURANCE_FAIL_PATTERN:-}" && "$*" == *"$ASSURANCE_FAIL_PATTERN"* ]]; then
  exit 23
fi
exit 0
`
	if err := os.WriteFile(fakeGo, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	cmd := exec.Command(
		"bash",
		filepath.Join(root, "scripts", "ci", "json-toon-assurance.sh"),
		"--profile", "pr",
		"--out-dir", outDir,
	)
	cmd.Dir = root
	cmd.Env = append(
		os.Environ(),
		"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"ASSURANCE_REAL_GO="+realGo,
		"ASSURANCE_FAIL_PATTERN="+failPattern,
	)
	out, runErr := cmd.CombinedOutput()
	raw, readErr := os.ReadFile(filepath.Join(outDir, "report.json"))
	if readErr != nil {
		t.Fatalf("read assurance report: %v\n%s", readErr, out)
	}
	var report assuranceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("decode assurance report: %v\n%s", err, raw)
	}
	if strings.TrimSpace(report.RepoHEAD) == "" {
		t.Fatalf("assurance report lacks repo head: %s", raw)
	}
	return report, runErr, string(out)
}
