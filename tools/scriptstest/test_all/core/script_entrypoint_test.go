package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	harness "tetra_language/tools/scriptstest/test_all/internal/testallharness"
)

func TestTestAllWorkflowLivesInCIEntryPoint(t *testing.T) {
	root := harness.RepoRoot(t)
	ciPath := filepath.Join(root, "scripts", "ci", "test-all.sh")
	harness.AssertLegacyFileRemoved(t, "scripts/test_all.sh", "scripts/ci/test-all.sh")
	ciRaw, err := os.ReadFile(ciPath)
	if err != nil {
		t.Fatalf("read ci test-all: %v", err)
	}
	ciText := string(ciRaw)
	harness.AssertNoLegacyMention(t, ciText, "scripts/test_all.sh", "scripts/ci/test-all.sh help")
	cmd := exec.Command("bash", ciPath, "--help")
	cmd.Dir = root
	helpOut, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("scripts/ci/test-all.sh --help failed: %v\n%s", err, helpOut)
	}
	helpText := string(helpOut)
	harness.AssertNoLegacyMention(t, helpText, "scripts/test_all.sh", "scripts/ci/test-all.sh --help")
	for _, want := range []string{
		"Usage: bash scripts/ci/test-all.sh",
		"--quick",
		"--full",
		"--stabilization",
		"--report-format",
		"release_artifact defaults",
	} {
		if !strings.Contains(helpText, want) {
			t.Fatalf("scripts/ci/test-all.sh --help missing %q", want)
		}
	}
	reportParent := t.TempDir()
	reportDir := filepath.Join(reportParent, "test-all-help-report")
	cmd = exec.Command("bash", ciPath, "--report-dir", reportDir, "--help")
	cmd.Dir = root
	helpOut, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("scripts/ci/test-all.sh --report-dir DIR --help failed: %v\n%s", err, helpOut)
	}
	harness.AssertNoLegacyMention(
		t,
		string(helpOut),
		"scripts/test_all.sh",
		"scripts/ci/test-all.sh --report-dir DIR --help",
	)
	if _, err := os.Stat(reportDir); !os.IsNotExist(err) {
		t.Fatalf("scripts/ci/test-all.sh --help must not create report dir %s: %v", reportDir, err)
	}
	for _, want := range []string{
		"Usage: bash scripts/ci/test-all.sh",
		"source \"$script_dir/test-all/helpers.sh\"",
		"run_step \"bootstrap\"",
	} {
		if !strings.Contains(ciText, want) {
			t.Fatalf("scripts/ci/test-all.sh missing %q", want)
		}
	}
	bundle, err := harness.ReadTestAllScript(t)
	if err != nil {
		t.Fatalf("read test-all bundle: %v", err)
	}
	for _, want := range []string{
		"write_summary()",
		"validate-test-all-summary",
	} {
		if !strings.Contains(string(bundle), want) {
			t.Fatalf("scripts/ci/test-all bundle missing %q", want)
		}
	}
}

func TestTestAllScriptsStayUnderHardCeiling(t *testing.T) {
	root := harness.RepoRoot(t)
	for _, rel := range []string{
		"scripts/ci/test-all.sh",
		"scripts/ci/test-all/helpers.sh",
		"scripts/ci/test-all/reporting.sh",
		"scripts/ci/test-all/core_checks.sh",
		"scripts/ci/test-all/blocker_gates.sh",
		"scripts/ci/test-all/smoke_docs_checks.sh",
		"scripts/ci/test-all/tooling_checks.sh",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		lines := strings.Count(string(raw), "\n")
		if lines > 400 {
			t.Fatalf("%s has %d physical lines, want <= 400", rel, lines)
		}
	}
}
